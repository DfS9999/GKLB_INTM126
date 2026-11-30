package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	OrgMSP string `json:"orgMsp"`
	jwt.RegisteredClaims
}

type Manager struct {
	secret []byte
	orgMSP string
	ttl    time.Duration
}

func NewManager(secret, orgMSP string, ttl time.Duration) *Manager {
	return &Manager{
		secret: []byte(secret),
		orgMSP: orgMSP,
		ttl:    ttl,
	}
}

func (m *Manager) IssueToken(username string) (string, error) {
	now := time.Now().UTC()
	claims := Claims{
		OrgMSP: m.orgMSP,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(m.secret)
}

func (m *Manager) VerifyToken(tokenStr string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid token claims")
	}
	if claims.OrgMSP != m.orgMSP {
		return nil, fmt.Errorf("token organization mismatch: got %s, want %s", claims.OrgMSP, m.orgMSP)
	}
	if claims.Subject == "" {
		return nil, errors.New("token subject is empty")
	}
	return claims, nil
}
