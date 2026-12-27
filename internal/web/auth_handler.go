package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/PlatformSale/platform_sale/internal/auth"
	"github.com/PlatformSale/platform_sale/internal/session"
	"github.com/PlatformSale/platform_sale/internal/user"
)

type AuthService interface {
	RequestLink(ctx context.Context, input auth.RequestLinkInput) error
	VerifyLink(ctx context.Context, linkToken string, companyID uuid.UUID) (*auth.VerifyLinkResult, error)
}

type SessionLogout interface {
	Logout(ctx context.Context, sessionID uuid.UUID) error
}

type UserGetter interface {
	GetByID(ctx context.Context, id uuid.UUID) (*user.User, error)
}

type AuthHandler struct {
	auth         AuthService
	sessions     SessionLogout
	users        UserGetter
	csrf         *CSRFMiddleware
	cookieSecure bool
}

func NewAuthHandler(
	authService AuthService,
	sessions SessionLogout,
	users UserGetter,
	csrfMiddleware *CSRFMiddleware,
	cookieSecure bool,
) (*AuthHandler, error) {
	if authService == nil {
		return nil, errors.New("auth service is required")
	}
	if sessions == nil {
		return nil, errors.New("session logout service is required")
	}
	if users == nil {
		return nil, errors.New("user getter is required")
	}
	if csrfMiddleware == nil {
		return nil, errors.New("csrf middleware is required")
	}

	return &AuthHandler{
		auth:         authService,
		sessions:     sessions,
		users:        users,
		csrf:         csrfMiddleware,
		cookieSecure: cookieSecure,
	}, nil
}

func (h *AuthHandler) RegisterRoutes(api *gin.RouterGroup, sessionMiddleware *SessionMiddleware) error {
	if api == nil {
		return errors.New("api router group is required")
	}
	if sessionMiddleware == nil {
		return errors.New("session middleware is required")
	}

	group := api.Group("/auth")
	group.POST("/request-link", h.requestLink)
	group.POST("/verify-link", h.verifyLink)
	group.POST("/logout", sessionMiddleware.Require(), h.csrf.Require(), h.logout)
	group.GET("/me", sessionMiddleware.Require(), h.me)

	return nil
}

type requestLinkRequest struct {
	Email string `json:"email"`
}

type verifyLinkRequest struct {
	Token string `json:"token"`
}

type userResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func (h *AuthHandler) requestLink(c *gin.Context) {
	tenant, ok := TenantFromContext(c)
	if !ok {
		slog.Error("request login link", "error", "tenant is missing from context")
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	var req requestLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	ip, _ := netip.ParseAddr(c.ClientIP())
	err := h.auth.RequestLink(c.Request.Context(), auth.RequestLinkInput{
		CompanyID:     tenant.ID,
		CompanyDomain: tenant.Domain,
		Email:         req.Email,
		IP:            ip,
		UserAgent:     c.Request.UserAgent(),
	})
	if err != nil {
		if errors.Is(err, user.ErrInvalidEmail) {
			abortJSON(c, http.StatusUnprocessableEntity, "invalid_email")
			return
		}

		slog.Error("request login link", "company_id", tenant.ID, "error", err)
	}

	c.JSON(http.StatusAccepted, gin.H{"status": "accepted"})
}

func (h *AuthHandler) verifyLink(c *gin.Context) {
	tenant, ok := TenantFromContext(c)
	if !ok {
		slog.Error("verify login link", "error", "tenant is missing from context")
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	var req verifyLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	token := strings.TrimSpace(req.Token)
	if token == "" {
		abortJSON(c, http.StatusBadRequest, "invalid_request")
		return
	}

	result, err := h.auth.VerifyLink(c.Request.Context(), token, tenant.ID)
	if err != nil {
		if errors.Is(err, session.ErrInvalidLink) {
			abortJSON(c, http.StatusBadRequest, "invalid_link")
			return
		}

		slog.Error("verify login link", "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	if err := h.csrf.Ensure(c); err != nil {
		slog.Error("issue csrf cookie", "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	setSessionCookie(c.Writer, result.SessionToken, result.Session.ExpiresAt, h.cookieSecure)

	c.JSON(http.StatusOK, gin.H{"user": userResponse{ID: result.User.ID.String(), Email: result.User.Email}})
}

func (h *AuthHandler) logout(c *gin.Context) {
	current, ok := SessionFromContext(c)
	if !ok {
		abortJSON(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := h.sessions.Logout(c.Request.Context(), current.ID); err != nil {
		slog.Error("logout session", "session_id", current.ID, "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	clearSessionCookie(c.Writer, h.cookieSecure)
	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) me(c *gin.Context) {
	current, ok := SessionFromContext(c)
	if !ok {
		abortJSON(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	u, err := h.users.GetByID(c.Request.Context(), current.UserID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			clearSessionCookie(c.Writer, h.cookieSecure)
			abortJSON(c, http.StatusUnauthorized, "unauthorized")
			return
		}

		slog.Error("get current user", "user_id", current.UserID, "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	if err := h.csrf.Ensure(c); err != nil {
		slog.Error("issue csrf cookie", "error", err)
		abortJSON(c, http.StatusInternalServerError, "internal_error")
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": userResponse{ID: u.ID.String(), Email: u.Email}})
}
