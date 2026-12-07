package middleware

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

const (
	// CookieTokenName is Botnoi's standard auth cookie name.
	CookieTokenName = "_bn_token"

	// GuardianIDLocalKey is the Fiber locals key holding the authenticated Guardian ID.
	GuardianIDLocalKey = "guardian_id"
)

// GuardianClaims represents the JWT payload for an authenticated Guardian.
type GuardianClaims struct {
	GuardianID string `json:"guardian_id"`
	jwt.RegisteredClaims
}

// GuardianIDFromLocals retrieves the authenticated guardian_id injected by NewJWTMiddleware.
func GuardianIDFromLocals(c *fiber.Ctx) (string, bool) {
	val, ok := c.Locals(GuardianIDLocalKey).(string)
	if !ok || strings.TrimSpace(val) == "" {
		return "", false
	}
	return val, true
}

// SignGuardianToken creates a signed HS256 JWT for a Guardian with the given TTL.
func SignGuardianToken(secret []byte, guardianID string, ttl time.Duration) (string, error) {
	now := time.Now().UTC()
	claims := GuardianClaims{
		GuardianID: guardianID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   guardianID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// NewJWTMiddleware verifies the Guardian's JWT from the `_bn_token` cookie or `Authorization: Bearer` header,
// injects `guardian_id` into Fiber locals, and enforces anti-IDOR checks against any cross-household target
// supplied via header, query parameter, or route parameter.
func NewJWTMiddleware(secret []byte) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rawToken := extractToken(c)
		if rawToken == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "missing authentication token",
				"code":  "UNAUTHORIZED",
			})
		}

		claims := &GuardianClaims{}
		parsed, err := jwt.ParseWithClaims(rawToken, claims, func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errors.New("unexpected signing method")
			}
			return secret, nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg(), jwt.SigningMethodHS384.Alg(), jwt.SigningMethodHS512.Alg()}))

		if err != nil || !parsed.Valid {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid or expired authentication token",
				"code":  "UNAUTHORIZED",
			})
		}

		guardianID := strings.TrimSpace(claims.GuardianID)
		if guardianID == "" {
			guardianID = strings.TrimSpace(claims.Subject)
		}
		if guardianID == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "token missing guardian identity",
				"code":  "UNAUTHORIZED",
			})
		}

		// Anti-IDOR enforcement: reject cross-household targeting via header, query, or route params.
		if target := strings.TrimSpace(c.Get("X-Guardian-ID")); target != "" && target != guardianID {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "cross-household access is forbidden",
				"code":  "FORBIDDEN_HOUSEHOLD",
			})
		}
		if target := strings.TrimSpace(c.Query("guardian_id")); target != "" && target != guardianID {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "cross-household access is forbidden",
				"code":  "FORBIDDEN_HOUSEHOLD",
			})
		}
		if target := strings.TrimSpace(c.Params("guardian_id")); target != "" && target != guardianID {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "cross-household access is forbidden",
				"code":  "FORBIDDEN_HOUSEHOLD",
			})
		}

		c.Locals(GuardianIDLocalKey, guardianID)
		return c.Next()
	}
}

func extractToken(c *fiber.Ctx) string {
	if cookieTok := strings.TrimSpace(c.Cookies(CookieTokenName)); cookieTok != "" {
		return cookieTok
	}

	authHeader := strings.TrimSpace(c.Get("Authorization"))
	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}

	return ""
}
