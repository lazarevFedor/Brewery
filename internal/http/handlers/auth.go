package handlers

import (
	"Brewery/internal/apperrors"
	"Brewery/pkg/logger"
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
)

const (
	day = 24 * time.Hour

	// CodeUnauthorized - код ошибки для неверных учетных данных и отсутствующего/невалидного токена.
	CodeUnauthorized = "UNAUTHORIZED"
)

// AuthHandlers определяет интерфейс для обработки HTTP-запросов авторизации пользователей.
type AuthHandlers interface {
	Login(c *gin.Context)
	Register(c *gin.Context)
	Current(context.Context, *AdminClaims) bool
}
type Accounts interface {
	Account(context.Context, string) (int64, string, int64, error)
	Register(context.Context, string, string, string) error
}

// authHandlers реализует интерфейс AuthHandlers.
type authHandlers struct{ accounts Accounts }

// NewAuthHandlers создает новый экземпляр AuthHandlers.
func NewAuthHandlers(accounts Accounts) AuthHandlers {
	return &authHandlers{accounts: accounts}
}

// AdminClaims - данные JWT-токена пользователя.
type AdminClaims struct {
	jwt.RegisteredClaims
	Role       string `json:"role"`
	CustomerID int64  `json:"customer_id,omitempty"`
	Revision   int64  `json:"revision,omitempty"`

	Username string `json:"username"`
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Login обрабатывает POST /login и выдает JWT-токен пользователю.
func (h *authHandlers) Login(c *gin.Context) {
	log, ok := logger.GetLoggerFromCtx(c.Request.Context())
	if !ok {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		return
	}

	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, apperrors.CodeBadRequest, "username and password required")
		log.Warn(c.Request.Context(), "invalid JSON", zap.Error(err))
		return
	}

	adminUser, adminPass := adminLogin()
	name := strings.TrimSpace(req.Username)
	claims := AdminClaims{Username: name, Role: "admin"}
	valid := name == adminUser && req.Password == adminPass
	if name != adminUser {
		id, hash, rev, err := h.accounts.Account(c.Request.Context(), name)
		valid = err == nil && bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) == nil
		claims.Role = "user"
		claims.CustomerID = id
		claims.Revision = rev
	}
	if !valid {
		writeError(c, http.StatusForbidden, CodeUnauthorized, "Unauthorized")
		log.Warn(c.Request.Context(), "invalid credentials")
		return
	}

	token, err := signToken(claims)
	if err != nil {
		writeError(c, http.StatusInternalServerError, apperrors.CodeInternalError, "Unexpected error occurred")
		log.Error(c.Request.Context(), "could not generate token", zap.Error(err))
		return
	}

	c.JSON(http.StatusOK, gin.H{"token": token, "role": claims.Role, "username": name, "customer_id": claims.CustomerID})
}

func signToken(claims AdminClaims) (string, error) {
	now := time.Now()
	claims.RegisteredClaims = jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(now.Add(day)), IssuedAt: jwt.NewNumericDate(now)}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret())
}

// ParseToken проверяет JWT-токен и возвращает его данные.
func ParseToken(tokenStr string) (*AdminClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &AdminClaims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return jwtSecret(), nil
	}, jwt.WithExpirationRequired())
	if err != nil || !token.Valid {
		return nil, errors.New("invalid token")
	}
	claims, ok := token.Claims.(*AdminClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}
	return claims, nil
}

func (h *authHandlers) Current(ctx context.Context, c *AdminClaims) bool {
	admin, _ := adminLogin()
	if c.Role == "admin" {
		return c.Username == admin && c.CustomerID == 0
	}
	if c.Role != "user" || c.CustomerID <= 0 || c.Username == admin {
		return false
	}
	id, _, rev, err := h.accounts.Account(ctx, c.Username)
	return err == nil && id == c.CustomerID && rev == c.Revision
}
func (h *authHandlers) Register(c *gin.Context) {
	var req struct {
		Name     string `json:"name"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Name) == "" {
		writeError(c, 400, "VALIDATION", "Проверьте данные входа")
		return
	}
	admin, _ := adminLogin()
	name := strings.TrimSpace(req.Username)
	if name == "" || name == admin || len(name) > 80 || len([]rune(req.Password)) < 8 || len(req.Password) > 72 {
		writeError(c, 400, "VALIDATION", "Нужен свободный логин и пароль длиной от 8 символов (до 72 байт)")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err == nil {
		err = h.accounts.Register(c.Request.Context(), strings.TrimSpace(req.Name), name, string(hash))
	}
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			if pg.Code == "23505" {
				writeError(c, 409, "CONFLICT", "Логин занят")
				return
			}

		}
		writeError(c, 500, "INTERNAL", "Не удалось сохранить учётную запись")
		return
	}
	c.Status(http.StatusCreated)
}
