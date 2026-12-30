package infrastructure

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	domain "opsagent/Domain"
)

type jwtClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// HS256JWTService signs and verifies JWT tokens containing user_id (sub) and role.
type HS256JWTService struct {
	secret []byte
	ttl    time.Duration
}

// NewHS256JWTService constructs an HS256JWTService.
func NewHS256JWTService(secret string, ttl time.Duration) *HS256JWTService {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &HS256JWTService{
		secret: []byte(secret),
		ttl:    ttl,
	}
}

func (s *HS256JWTService) GenerateToken(user domain.User) (string, error) {
	now := time.Now().UTC()
	claims := jwtClaims{
		Role: user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(s.secret)
}

func (s *HS256JWTService) ParseToken(tokenStr string) (domain.Caller, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &jwtClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.secret, nil
	})
	if err != nil || !tok.Valid {
		return domain.Caller{}, domain.ErrUnauthorized
	}
	claims, ok := tok.Claims.(*jwtClaims)
	if !ok || claims.Subject == "" || claims.Role == "" {
		return domain.Caller{}, domain.ErrUnauthorized
	}
	return domain.Caller{
		UserID: claims.Subject,
		Role:   claims.Role,
	}, nil
}
