package auth

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func JWTMiddleware() gin.HandlerFunc {
	jwtSecret := strings.TrimSpace(os.Getenv("SUPABASE_JWT_SECRET"))
	jwks := newJWKSCache(os.Getenv("SUPABASE_URL"))
	if jwtSecret == "" && jwks == nil {
		log.Println("auth: neither SUPABASE_JWT_SECRET nor SUPABASE_URL is set; all authenticated requests will be rejected")
	}

	// Signatures are always verified. Legacy Supabase projects sign with the
	// shared HS256 secret; newer ones use asymmetric keys published at JWKS.
	keyFunc := func(parsed *jwt.Token) (any, error) {
		switch parsed.Method.(type) {
		case *jwt.SigningMethodHMAC:
			if jwtSecret == "" {
				return nil, fmt.Errorf("HS256 token but SUPABASE_JWT_SECRET is not set")
			}
			return []byte(jwtSecret), nil
		case *jwt.SigningMethodECDSA, *jwt.SigningMethodRSA:
			if jwks == nil {
				return nil, fmt.Errorf("asymmetric token but SUPABASE_URL is not set")
			}
			kid, _ := parsed.Header["kid"].(string)
			return jwks.key(kid)
		default:
			return nil, fmt.Errorf("unexpected signing method: %s", parsed.Method.Alg())
		}
	}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"HS256", "ES256", "RS256"}),
		jwt.WithExpirationRequired(),
		jwt.WithAudience("authenticated"),
	)

	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
			c.Abort()
			return
		}

		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenString == authHeader {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Bearer token required"})
			c.Abort()
			return
		}

		token, err := parser.Parse(tokenString, keyFunc)
		if err != nil || token == nil || !token.Valid {
			if err != nil {
				log.Printf("auth: rejected token: %v", err)
			}
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token claims"})
			c.Abort()
			return
		}

		// Reject anonymous tokens
		if role, hasRole := claims["role"]; hasRole && role == "anon" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "User authentication required"})
			c.Abort()
			return
		}

		sub, hasSubject := claims["sub"]
		if !hasSubject {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token: missing subject"})
			c.Abort()
			return
		}

		userIDStr := fmt.Sprintf("%v", sub)

		c.Set("user_id", userIDStr)
		if email, hasEmail := claims["email"]; hasEmail {
			c.Set("user_email", fmt.Sprintf("%v", email))
		}
		c.Set("user_claims", claims)

		c.Next()
	}
}

// GetUserFromContext extracts user ID from Gin context
func GetUserFromContext(c *gin.Context) (string, bool) {
	userID, exists := c.Get("user_id")
	if !exists {
		return "", false
	}
	if id, ok := userID.(string); ok {
		return id, true
	}
	return "", false
}

// GetUserEmailFromContext extracts user email from Gin context
func GetUserEmailFromContext(c *gin.Context) (string, bool) {
	userEmail, exists := c.Get("user_email")
	if !exists {
		return "", false
	}
	if email, ok := userEmail.(string); ok {
		return email, true
	}
	return "", false
}
