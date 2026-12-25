package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PlatformSale/platform_sale/internal/company"
	"github.com/PlatformSale/platform_sale/internal/platform/csrf"
	"github.com/PlatformSale/platform_sale/internal/platform/securetoken"
	"github.com/PlatformSale/platform_sale/internal/registration"
	"github.com/PlatformSale/platform_sale/internal/user"
)

const (
	csrfCookieName = "join_csrf"
	csrfFormField  = "csrf_token"
	csrfCookiePath = "/join"
)

type RegistrationService interface {
	Register(ctx context.Context, input registration.RegisterInput) (*registration.RegisterResult, error)
	InspectConfirmToken(token string) error
	Confirm(ctx context.Context, token string) (*registration.ConfirmResult, error)
}

type Handler struct {
	registrations RegistrationService
	csrf          *csrf.Codec
	cookieSecure  bool
	templates     map[string]*template.Template
}

func New(registrations RegistrationService, csrfCodec *csrf.Codec, cookieSecure bool) (*Handler, error) {
	if registrations == nil {
		return nil, errors.New("registration service is required")
	}
	if csrfCodec == nil {
		return nil, errors.New("csrf codec is required")
	}

	templates, err := parseTemplates()
	if err != nil {
		return nil, err
	}

	return &Handler{
		registrations: registrations,
		csrf:          csrfCodec,
		cookieSecure:  cookieSecure,
		templates:     templates,
	}, nil
}

func parseTemplates() (map[string]*template.Template, error) {
	pages := map[string]string{
		"welcome": "templates/welcome.html",
		"message": "templates/message.html",
		"confirm": "templates/confirm.html",
	}

	result := make(map[string]*template.Template, len(pages))
	for name, file := range pages {
		tmpl, err := template.New("layout").ParseFS(assets, "templates/layout.html", file)
		if err != nil {
			return nil, fmt.Errorf("parse %s template: %w", name, err)
		}
		result[name] = tmpl
	}

	return result, nil
}

func (h *Handler) RegisterRoutes(engine *gin.Engine) error {
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return fmt.Errorf("prepare static assets: %w", err)
	}

	engine.StaticFS("/static", http.FS(staticFS))
	engine.GET("/join", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/join/welcome")
	})
	engine.GET("/join/welcome", h.welcomeForm)
	engine.POST("/join/welcome", h.welcomeSubmit)
	engine.GET("/join/welcome/sent", h.welcomeSent)
	engine.GET("/join/confirm", h.confirmPage)
	engine.POST("/join/confirm", h.confirmSubmit)
	engine.GET("/join/confirmed", h.confirmedPage)

	return nil
}

type welcomeErrors struct {
	CompanyName string
	Subdomain   string
	Email       string
}

type welcomeData struct {
	Title        string
	CompanyName  string
	Subdomain    string
	Email        string
	Errors       welcomeErrors
	GeneralError string
	CSRFToken    string
}

type messageData struct {
	Title    string
	Heading  string
	Message  string
	LinkHref string
	LinkText string
}

type confirmData struct {
	Title      string
	Heading    string
	Message    string
	Token      string
	CSRFToken  string
	CanConfirm bool
}

func (h *Handler) welcomeForm(c *gin.Context) {
	csrfToken, err := h.issueCSRF(c)
	if err != nil {
		slog.Error("issue csrf token", "error", err)
		h.renderMessage(c, http.StatusInternalServerError, "Something went wrong", "Could not load the registration form. Please try again.")
		return
	}

	h.render(c, http.StatusOK, "welcome", welcomeData{
		Title:     "Register your company",
		CSRFToken: csrfToken,
	})
}

func (h *Handler) welcomeSubmit(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		h.renderMessage(c, http.StatusBadRequest, "Invalid request", "Could not read the submitted form.")
		return
	}
	if !h.validateCSRF(c) {
		h.render(c, http.StatusForbidden, "message", messageData{
			Title:    "Session expired",
			Heading:  "Session expired",
			Message:  "Please reload the form and try again.",
			LinkHref: "/join/welcome",
			LinkText: "Back to the form",
		})
		return
	}

	input := registration.RegisterInput{
		CompanyName: c.PostForm("company_name"),
		Subdomain:   c.PostForm("subdomain"),
		Email:       c.PostForm("email"),
	}
	csrfToken, _ := c.Cookie(csrfCookieName)

	if _, err := h.registrations.Register(c.Request.Context(), input); err != nil {
		data := welcomeData{
			Title:       "Register your company",
			CompanyName: input.CompanyName,
			Subdomain:   input.Subdomain,
			Email:       input.Email,
			CSRFToken:   csrfToken,
		}
		status := http.StatusUnprocessableEntity

		switch {
		case errors.Is(err, company.ErrInvalidName):
			data.Errors.CompanyName = "Enter a valid company name."
		case errors.Is(err, company.ErrSubdomainReserved):
			data.Errors.Subdomain = "This subdomain is reserved."
		case errors.Is(err, company.ErrDomainTaken):
			data.Errors.Subdomain = "This subdomain is already taken."
		case errors.Is(err, company.ErrInvalidDomain):
			data.Errors.Subdomain = "Use only lowercase letters, digits and hyphens."
		case errors.Is(err, user.ErrInvalidEmail):
			data.Errors.Email = "Enter a valid email address."
		default:
			slog.Error("register company", "error", err)
			data.GeneralError = "Could not create the company. Please try again."
			status = http.StatusInternalServerError
		}

		h.render(c, status, "welcome", data)
		return
	}

	c.Redirect(http.StatusSeeOther, "/join/welcome/sent")
}

func (h *Handler) welcomeSent(c *gin.Context) {
	h.renderMessage(c, http.StatusOK, "Check your email", "We sent a confirmation link to your email address. Open it to activate your company.")
}

func (h *Handler) confirmPage(c *gin.Context) {
	token := c.Query("token")
	if token == "" {
		h.renderInvalidConfirm(c, errors.New("missing token"))
		return
	}
	if err := h.registrations.InspectConfirmToken(token); err != nil {
		h.renderInvalidConfirm(c, err)
		return
	}

	csrfToken, err := h.issueCSRF(c)
	if err != nil {
		slog.Error("issue csrf token", "error", err)
		h.renderMessage(c, http.StatusInternalServerError, "Something went wrong", "Could not load the confirmation page. Please try again.")
		return
	}

	h.render(c, http.StatusOK, "confirm", confirmData{
		Title:      "Confirm your email",
		Heading:    "Confirm your email",
		Message:    "Click the button below to activate your company and account.",
		Token:      token,
		CSRFToken:  csrfToken,
		CanConfirm: true,
	})
}

func (h *Handler) confirmSubmit(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		h.renderMessage(c, http.StatusBadRequest, "Invalid request", "Could not read the submitted form.")
		return
	}
	if !h.validateCSRF(c) {
		h.renderMessage(c, http.StatusForbidden, "Session expired", "Please reload the confirmation page from your email and try again.")
		return
	}

	token := c.PostForm("token")
	if token == "" {
		h.renderInvalidConfirm(c, errors.New("missing token"))
		return
	}

	if _, err := h.registrations.Confirm(c.Request.Context(), token); err != nil {
		if isInvalidConfirmToken(err) {
			h.renderInvalidConfirm(c, err)
			return
		}

		slog.Error("confirm registration", "error", err)
		h.renderMessage(c, http.StatusInternalServerError, "Something went wrong", "Could not confirm your email. Please try again later.")
		return
	}

	c.Redirect(http.StatusSeeOther, "/join/confirmed")
}

func (h *Handler) confirmedPage(c *gin.Context) {
	h.renderMessage(c, http.StatusOK, "Email confirmed", "Your company and account are now active.")
}

func (h *Handler) renderInvalidConfirm(c *gin.Context, err error) {
	message := "This confirmation link is invalid."
	if errors.Is(err, securetoken.ErrExpired) {
		message = "This confirmation link has expired."
	}

	h.render(c, http.StatusBadRequest, "confirm", confirmData{
		Title:      "Invalid confirmation link",
		Heading:    "Invalid confirmation link",
		Message:    message,
		CanConfirm: false,
	})
}

func isInvalidConfirmToken(err error) bool {
	return errors.Is(err, securetoken.ErrMalformed) ||
		errors.Is(err, securetoken.ErrInvalidSignature) ||
		errors.Is(err, securetoken.ErrExpired) ||
		errors.Is(err, securetoken.ErrWrongPurpose) ||
		errors.Is(err, registration.ErrInvalidToken)
}

func (h *Handler) issueCSRF(c *gin.Context) (string, error) {
	value, err := h.csrf.Issue()
	if err != nil {
		return "", err
	}

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     csrfCookieName,
		Value:    value,
		Path:     csrfCookiePath,
		MaxAge:   int(h.csrf.TTL().Seconds()),
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})

	return value, nil
}

func (h *Handler) validateCSRF(c *gin.Context) bool {
	cookie, err := c.Cookie(csrfCookieName)
	if err != nil {
		return false
	}

	return h.csrf.Check(cookie, c.PostForm(csrfFormField)) == nil
}

func (h *Handler) renderMessage(c *gin.Context, status int, heading, message string) {
	h.render(c, status, "message", messageData{
		Title:   heading,
		Heading: heading,
		Message: message,
	})
}

func (h *Handler) render(c *gin.Context, status int, page string, data any) {
	tmpl, ok := h.templates[page]
	if !ok {
		slog.Error("render template", "page", page, "error", "template not found")
		c.String(http.StatusInternalServerError, "internal server error")
		return
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout.html", data); err != nil {
		slog.Error("render template", "page", page, "error", err)
		c.String(http.StatusInternalServerError, "internal server error")
		return
	}

	c.Data(status, "text/html; charset=utf-8", buf.Bytes())
}
