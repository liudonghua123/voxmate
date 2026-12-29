// Package auth implements JWT login + tenant-scoped middleware.
package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID   uint   `json:"uid"`
	TenantID uint   `json:"tid"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

func Issue(secret string, userID, tenantID uint, role string, hours int) (string, error) {
	c := Claims{
		UserID: userID, TenantID: tenantID, Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(hours) * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "voxmate",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(secret))
}

// Middleware validates the Bearer token and injects uid/tid into the context.
func Middleware(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
			return
		}
		var claims Claims
		token, err := jwt.ParseWithClaims(strings.TrimPrefix(h, "Bearer "), &claims,
			func(t *jwt.Token) (any, error) { return []byte(secret), nil })
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		c.Set("uid", claims.UserID)
		c.Set("tid", claims.TenantID)
		c.Set("role", claims.Role)
		c.Next()
	}
}

func TenantID(c *gin.Context) uint {
	v, _ := c.Get("tid")
	if id, ok := v.(uint); ok {
		return id
	}
	return 0
}

func UserID(c *gin.Context) uint {
	v, _ := c.Get("uid")
	if id, ok := v.(uint); ok {
		return id
	}
	return 0
}
