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
	"github.com/PlatformSale/platform_sale/internal/platform/i18n"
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
	translations  *i18n.Bundle
	cookieSecure  bool
	templates     map[string]*template.Template
}

func New(registrations RegistrationService, csrfCodec *csrf.Codec, translations *i18n.Bundle, cookieSecure bool) (*Handler, error) {
	if registrations == nil {
		return nil, errors.New("registration service is required")
	}
	if csrfCodec == nil {
		return nil, errors.New("csrf codec is required")
	}
	if translations == nil {
		return nil, errors.New("translations are required")
	}

	templates, err := parseTemplates()
	if err != nil {
		return nil, err
	}

	return &Handler{
		registrations: registrations,
		csrf:          csrfCodec,
		translations:  translations,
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

type pageData struct {
	Lang      string
	localizer *i18n.Localizer
}

func (d pageData) T(messageID string, templateData ...any) string {
	return d.localizer.T(messageID, templateData...)
}

type welcomeErrors struct {
	CompanyName string
	Subdomain   string
	Email       string
}

type welcomeData struct {
	pageData
	Title        string
	CompanyName  string
	Subdomain    string
	Email        string
	Errors       welcomeErrors
	GeneralError string
	CSRFToken    string
}

type messageData struct {
	pageData
	Title    string
	Heading  string
	Message  string
	LinkHref string
	LinkText string
}

type confirmData struct {
	pageData
	Title      string
	Heading    string
	Message    string
	Token      string
	CSRFToken  string
	CanConfirm bool
}

func newPageData(localizer *i18n.Localizer) pageData {
	return pageData{
		Lang:      localizer.Language(),
		localizer: localizer,
	}
}

func (h *Handler) localizer() *i18n.Localizer {
	return h.translations.DefaultLocalizer()
}

func (h *Handler) welcomeForm(c *gin.Context) {
	csrfToken, err := h.issueCSRF(c)
	if err != nil {
		slog.Error("issue csrf token", "error", err)
		h.renderMessage(c, http.StatusInternalServerError, "error.something_went_wrong", "join.welcome.load_error")
		return
	}

	localizer := h.localizer()
	h.render(c, http.StatusOK, "welcome", welcomeData{
		pageData:  newPageData(localizer),
		Title:     localizer.T("join.welcome.title"),
		CSRFToken: csrfToken,
	})
}

func (h *Handler) welcomeSubmit(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		h.renderMessage(c, http.StatusBadRequest, "join.invalid_request.title", "join.invalid_request.message")
		return
	}

	if !h.validateCSRF(c) {
		h.renderMessageWithLink(c, http.StatusForbidden,
			"join.session_expired.title",
			"join.welcome.session_expired.message",
			"/join/welcome",
			"join.welcome.back_to_form",
		)
		return
	}

	localizer := h.localizer()
	input := registration.RegisterInput{
		CompanyName: c.PostForm("company_name"),
		Subdomain:   c.PostForm("subdomain"),
		Email:       c.PostForm("email"),
	}
	csrfToken, _ := c.Cookie(csrfCookieName)

	if _, err := h.registrations.Register(c.Request.Context(), input); err != nil {
		data := welcomeData{
			pageData:    newPageData(localizer),
			Title:       localizer.T("join.welcome.title"),
			CompanyName: input.CompanyName,
			Subdomain:   input.Subdomain,
			Email:       input.Email,
			CSRFToken:   csrfToken,
		}
		status := http.StatusUnprocessableEntity

		switch {
		case errors.Is(err, company.ErrInvalidName):
			data.Errors.CompanyName = localizer.T("join.welcome.error.company_name_invalid")
		case errors.Is(err, company.ErrSubdomainReserved):
			data.Errors.Subdomain = localizer.T("join.welcome.error.subdomain_reserved")
		case errors.Is(err, company.ErrDomainTaken):
			data.Errors.Subdomain = localizer.T("join.welcome.error.subdomain_taken")
		case errors.Is(err, company.ErrInvalidDomain):
			data.Errors.Subdomain = localizer.T("join.welcome.error.subdomain_invalid")
		case errors.Is(err, user.ErrInvalidEmail):
			data.Errors.Email = localizer.T("join.welcome.error.email_invalid")
		default:
			slog.Error("register company", "error", err)
			data.GeneralError = localizer.T("join.welcome.error.generic")
			status = http.StatusInternalServerError
		}

		h.render(c, status, "welcome", data)
		return
	}

	c.Redirect(http.StatusSeeOther, "/join/welcome/sent")
}

func (h *Handler) welcomeSent(c *gin.Context) {
	h.renderMessage(c, http.StatusOK, "join.welcome_sent.heading", "join.welcome_sent.message")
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
		h.renderMessage(c, http.StatusInternalServerError, "error.something_went_wrong", "join.confirm.load_error")
		return
	}

	localizer := h.localizer()
	title := localizer.T("join.confirm.title")
	h.render(c, http.StatusOK, "confirm", confirmData{
		pageData:   newPageData(localizer),
		Title:      title,
		Heading:    title,
		Message:    localizer.T("join.confirm.message"),
		Token:      token,
		CSRFToken:  csrfToken,
		CanConfirm: true,
	})
}

func (h *Handler) confirmSubmit(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		h.renderMessage(c, http.StatusBadRequest, "join.invalid_request.title", "join.invalid_request.message")
		return
	}
	if !h.validateCSRF(c) {
		h.renderMessage(c, http.StatusForbidden, "join.session_expired.title", "join.confirm.session_expired.message")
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
		h.renderMessage(c, http.StatusInternalServerError, "error.something_went_wrong", "join.confirm.error")
		return
	}

	c.Redirect(http.StatusSeeOther, "/join/confirmed")
}

func (h *Handler) confirmedPage(c *gin.Context) {
	h.renderMessage(c, http.StatusOK, "join.confirmed.heading", "join.confirmed.message")
}

func (h *Handler) renderInvalidConfirm(c *gin.Context, err error) {
	messageID := "join.confirm.invalid.message"
	if errors.Is(err, securetoken.ErrExpired) {
		messageID = "join.confirm.expired.message"
	}

	localizer := h.localizer()
	title := localizer.T("join.confirm.invalid.title")
	h.render(c, http.StatusBadRequest, "confirm", confirmData{
		pageData:   newPageData(localizer),
		Title:      title,
		Heading:    title,
		Message:    localizer.T(messageID),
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
	if cookie, err := c.Cookie(csrfCookieName); err == nil && h.csrf.Verify(cookie) == nil {
		return cookie, nil
	}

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

func (h *Handler) renderMessage(c *gin.Context, status int, titleID, messageID string) {
	h.renderMessageWithLink(c, status, titleID, messageID, "", "")
}

func (h *Handler) renderMessageWithLink(c *gin.Context, status int, titleID, messageID, linkHref, linkTextID string) {
	localizer := h.localizer()
	title := localizer.T(titleID)
	data := messageData{
		pageData: newPageData(localizer),
		Title:    title,
		Heading:  title,
		Message:  localizer.T(messageID),
	}
	if linkHref != "" {
		data.LinkHref = linkHref
		data.LinkText = localizer.T(linkTextID)
	}

	h.render(c, status, "message", data)
}

func (h *Handler) render(c *gin.Context, status int, page string, data any) {
	tmpl, ok := h.templates[page]
	if !ok {
		slog.Error("render template", "page", page, "error", "template not found")
		c.String(http.StatusInternalServerError, h.localizer().T("error.internal"))
		return
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout.html", data); err != nil {
		slog.Error("render template", "page", page, "error", err)
		c.String(http.StatusInternalServerError, h.localizer().T("error.internal"))
		return
	}

	c.Data(status, "text/html; charset=utf-8", buf.Bytes())
}
