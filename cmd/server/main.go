package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/PlatformSale/platform_sale/api/openapi"
	"github.com/PlatformSale/platform_sale/internal/apikey"
	apikeypostgres "github.com/PlatformSale/platform_sale/internal/apikey/postgres"
	"github.com/PlatformSale/platform_sale/internal/audit"
	auditpostgres "github.com/PlatformSale/platform_sale/internal/audit/postgres"
	"github.com/PlatformSale/platform_sale/internal/auth"
	"github.com/PlatformSale/platform_sale/internal/company"
	companypostgres "github.com/PlatformSale/platform_sale/internal/company/postgres"
	"github.com/PlatformSale/platform_sale/internal/customer"
	customerpostgres "github.com/PlatformSale/platform_sale/internal/customer/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/config"
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/platform/i18n"
	"github.com/PlatformSale/platform_sale/internal/platform/logging"
	"github.com/PlatformSale/platform_sale/internal/platform/mail"
	"github.com/PlatformSale/platform_sale/internal/platform/postgres"
	"github.com/PlatformSale/platform_sale/internal/platform/securetoken"
	"github.com/PlatformSale/platform_sale/internal/registration"
	"github.com/PlatformSale/platform_sale/internal/registration/jobs"
	registrationpostgres "github.com/PlatformSale/platform_sale/internal/registration/postgres"
	"github.com/PlatformSale/platform_sale/internal/session"
	sessionpostgres "github.com/PlatformSale/platform_sale/internal/session/postgres"
	userpostgres "github.com/PlatformSale/platform_sale/internal/user/postgres"
	"github.com/PlatformSale/platform_sale/internal/web"
)

const (
	csrfTTL             = 2 * time.Hour
	shutdownTimeout     = 10 * time.Second
	riverMaxWorkers     = 10
	riverSoftStopWindow = 5 * time.Second
)

func main() {
	logging.Setup()

	if err := run(); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := cfg.Server.Validate(); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var poolOpts []postgres.Option
	if cfg.Database.LogQueries {
		poolOpts = append(poolOpts, postgres.WithQueryLogging(slog.Default()))
	}

	pool, err := postgres.NewPool(ctx, cfg.Database.DSN(), poolOpts...)
	if err != nil {
		return err
	}
	defer pool.Close()

	tokens, err := securetoken.New(deriveKeys(cfg.Server, "securetoken"), nil)
	if err != nil {
		return fmt.Errorf("create confirmation token codec: %w", err)
	}

	csrfCodec, err := csrf.New(deriveKeys(cfg.Server, "csrf"), csrfTTL, nil)
	if err != nil {
		return fmt.Errorf("create csrf codec: %w", err)
	}

	sender := mail.NewLogSender(slog.Default())
	workers := river.NewWorkers()
	river.AddWorker(workers, jobs.NewConfirmationEmailWorker(sender))

	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: riverMaxWorkers},
		},
		Workers:         workers,
		SoftStopTimeout: riverSoftStopWindow,
	})
	if err != nil {
		return fmt.Errorf("create river client: %w", err)
	}

	transactor := registrationpostgres.NewTransactor(pool, riverClient)
	translations, err := i18n.New()
	if err != nil {
		return fmt.Errorf("load translations: %w", err)
	}

	registrations, err := registration.NewService(transactor, tokens, registration.Config{
		BaseDomain:   cfg.Server.PlatformDomain,
		BaseURL:      cfg.Server.PublicBaseURL(),
		Translations: translations,
	})
	if err != nil {
		return fmt.Errorf("create registration service: %w", err)
	}

	webHandler, err := web.New(registrations, csrfCodec, translations, cfg.Server.CookieSecure)
	if err != nil {
		return fmt.Errorf("create web handler: %w", err)
	}

	problemWriter := web.NewProblemWriter(cfg.Server.PublicBaseURL())
	docsHandler, err := web.NewOpenAPIDocsHandler(openapi.V1SpecYAML())
	if err != nil {
		return fmt.Errorf("create openapi docs handler: %w", err)
	}

	mainEngine := gin.New()
	mainEngine.Use(web.RequestIDMiddleware())
	mainEngine.Use(web.RecoveryMiddleware(problemWriter))
	if err := docsHandler.RegisterRoutes(mainEngine, false); err != nil {
		return fmt.Errorf("register platform openapi docs routes: %w", err)
	}
	if err := webHandler.RegisterRoutes(mainEngine); err != nil {
		return err
	}
	web.RegisterAPINotFound(mainEngine, problemWriter)

	companies := companypostgres.NewRepository(pool)
	users := userpostgres.NewRepository(pool)
	sessions := sessionpostgres.NewRepository(pool)

	sessionService, err := session.NewService(sessions, session.Config{})
	if err != nil {
		return fmt.Errorf("create session service: %w", err)
	}

	authService, err := auth.NewService(users, sessionService, sender, auth.Config{
		Scheme: schemeFromBaseURL(cfg.Server.PublicBaseURL()),
	})
	if err != nil {
		return fmt.Errorf("create auth service: %w", err)
	}

	csrfMiddleware := web.NewCSRFMiddleware(csrfCodec, cfg.Server.CookieSecure)
	sessionMiddleware := web.NewSessionMiddleware(authService, cfg.Server.CookieSecure)
	authHandler, err := web.NewAuthHandler(authService, sessionService, users, csrfMiddleware, cfg.Server.CookieSecure)
	if err != nil {
		return fmt.Errorf("create auth handler: %w", err)
	}

	customerRepository := customerpostgres.NewRepository(pool)
	customerTransactor := customerpostgres.NewTransactor(pool)
	customerService := customer.NewService(customerRepository, customerTransactor, nil)
	companyTransactor := companypostgres.NewTransactor(pool)
	businessLineService := company.NewBusinessLineService(companies, companyTransactor, nil)
	businessLineHandler, err := web.NewBusinessLineHandler(businessLineService)
	if err != nil {
		return fmt.Errorf("create business line handler: %w", err)
	}
	customerHandler, err := web.NewCustomerHandler(customerService)
	if err != nil {
		return fmt.Errorf("create customer handler: %w", err)
	}

	apiKeyRepository := apikeypostgres.NewRepository(pool)
	apiKeyTransactor := apikeypostgres.NewTransactor(pool)
	apiKeyService, err := apikey.NewService(apiKeyRepository, apiKeyTransactor, apikey.Config{})
	if err != nil {
		return fmt.Errorf("create api key service: %w", err)
	}
	apiKeyHandler, err := web.NewAPIKeyHandler(apiKeyService)
	if err != nil {
		return fmt.Errorf("create api key handler: %w", err)
	}
	apiKeyMiddleware := web.NewAPIKeyMiddleware(apiKeyService, problemWriter)
	externalCustomerHandler, err := web.NewExternalCustomerHandler(customerService, apiKeyMiddleware, problemWriter)
	if err != nil {
		return fmt.Errorf("create external customer handler: %w", err)
	}

	auditRepository := auditpostgres.NewRepository(pool)
	auditLabels, err := audit.NewLabelResolver(users, apiKeyRepository)
	if err != nil {
		return fmt.Errorf("create audit label resolver: %w", err)
	}
	auditService, err := audit.NewService(auditRepository, auditLabels)
	if err != nil {
		return fmt.Errorf("create audit service: %w", err)
	}
	auditHandler, err := web.NewAuditHandler(auditService)
	if err != nil {
		return fmt.Errorf("create audit handler: %w", err)
	}

	tenantEngine := gin.New()
	tenantEngine.Use(web.RequestIDMiddleware())
	tenantEngine.Use(web.RecoveryMiddleware(problemWriter))
	tenantEngine.Use(web.TenantMiddleware(companies, problemWriter))

	officeSPA, err := web.NewSPAHandler(web.OfficeAssets(), "/office")
	if err != nil {
		return fmt.Errorf("create office spa handler: %w", err)
	}
	if err := officeSPA.RegisterRoutes(tenantEngine); err != nil {
		return err
	}
	if err := docsHandler.RegisterRoutes(tenantEngine, true); err != nil {
		return fmt.Errorf("register tenant openapi docs routes: %w", err)
	}
	web.RegisterAPINotFound(tenantEngine, problemWriter)

	api := tenantEngine.Group("/api")
	if err := authHandler.RegisterRoutes(api, sessionMiddleware); err != nil {
		return err
	}
	officeAPI := api.Group("/office")
	if err := businessLineHandler.RegisterRoutes(officeAPI, sessionMiddleware, csrfMiddleware); err != nil {
		return fmt.Errorf("register business line routes: %w", err)
	}
	if err := customerHandler.RegisterRoutes(officeAPI, sessionMiddleware, csrfMiddleware); err != nil {
		return fmt.Errorf("register customer routes: %w", err)
	}
	if err := apiKeyHandler.RegisterRoutes(officeAPI, sessionMiddleware, csrfMiddleware); err != nil {
		return fmt.Errorf("register api key routes: %w", err)
	}
	if err := auditHandler.RegisterRoutes(officeAPI, sessionMiddleware); err != nil {
		return fmt.Errorf("register audit routes: %w", err)
	}

	external := api.Group("/external")
	v1 := external.Group("/v1")
	if err := externalCustomerHandler.RegisterRoutes(v1); err != nil {
		return fmt.Errorf("register external customer routes: %w", err)
	}

	router, err := web.NewHostRouter(cfg.Server.PlatformDomain, mainEngine, tenantEngine)
	if err != nil {
		return fmt.Errorf("create host router: %w", err)
	}

	server := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           router,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	if err := riverClient.Start(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("start river: %w", err)
	}
	stopRiver := func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := riverClient.Stop(stopCtx); err != nil {
			slog.Error("stop river", "error", err)
		}
	}
	defer stopRiver()

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("http server started",
			"addr", cfg.Server.Addr,
			"platform_domain", cfg.Server.PlatformDomain,
		)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve http: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}
	stopRiver()

	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}

	slog.Info("http server stopped")
	return nil
}

func deriveKeys(server config.Server, label string) [][]byte {
	keys := [][]byte{deriveKey(server.TokenSecret, label)}
	if server.TokenSecretOld != "" {
		keys = append(keys, deriveKey(server.TokenSecretOld, label))
	}

	return keys
}

func deriveKey(secret, label string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(label))
	return mac.Sum(nil)
}

func schemeFromBaseURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Scheme != "" {
		return parsed.Scheme
	}

	return auth.DefaultScheme
}
