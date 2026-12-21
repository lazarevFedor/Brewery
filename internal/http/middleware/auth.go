package middleware

import (
	"Brewery/internal/access"
	"net/http"
	"strings"

	"Brewery/internal/http/handlers"

	"github.com/gin-gonic/gin"
)

// Auth — middleware, проверяет JWT токен в заголовке Authorization
func Auth(auth handlers.AuthHandlers, adminOnly bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":   handlers.CodeUnauthorized,
				"message": "missing token",
			})
			return
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims, err := handlers.ParseToken(tokenStr)
		if err != nil || !auth.Current(c.Request.Context(), claims) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":   handlers.CodeUnauthorized,
				"message": "invalid token",
			})
			return
		}

		if claims.Role == "admin" {
			c.Set("admin", claims.Username)
		} else {
			if adminOnly {
				c.AbortWithStatusJSON(403, gin.H{"error": "FORBIDDEN", "message": "Доступно только администратору"})
				return
			}
			c.Request = c.Request.WithContext(access.WithCustomer(c.Request.Context(), claims.CustomerID))
		}
		c.Set("identity", claims)
		c.Next()
	}
}
