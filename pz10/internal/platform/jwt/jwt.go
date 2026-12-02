package jwt

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/Vln4ik/tip-practices/pz10/internal/core"
	jwtv5 "github.com/golang-jwt/jwt/v5"
)

const issuer = "pz10-auth"
const audience = "pz10-clients"

var ErrInvalid = errors.New("invalid_token")

type Claims struct {
	Email   string `json:"email"`
	Role    string `json:"role"`
	Use     string `json:"use"`
	Session string `json:"sid"`
	jwtv5.RegisteredClaims
}
type key struct {
	id      string
	private *rsa.PrivateKey
}
type Manager struct {
	mu               sync.Mutex
	mode             string
	secret           []byte
	active, previous key
	sid              string
	used             map[string]time.Time
	access, refresh  time.Duration
	now              func() time.Time
}

func id() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return hex.EncodeToString(b[:]), nil
}
func New(mode string, secret []byte, access, refresh time.Duration) (*Manager, error) {
	if access <= 0 || refresh < access {
		return nil, errors.New("invalid lifetimes")
	}
	sid, e := id()
	if e != nil {
		return nil, e
	}
	m := &Manager{mode: mode, secret: secret, access: access, refresh: refresh, used: map[string]time.Time{}, sid: sid, now: time.Now}
	switch mode {
	case "HS256":
		if len(secret) < 32 {
			return nil, errors.New("JWT_SECRET requires 32 bytes")
		}
	case "RS256":
		if e = m.Rotate(); e != nil {
			return nil, e
		}
		if e = m.Rotate(); e != nil {
			return nil, e
		}
	default:
		return nil, errors.New("unknown signing method")
	}
	return m, nil
}
func (m *Manager) Rotate() error {
	if m.mode != "RS256" {
		return errors.New("rotation requires RS256")
	}
	k, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		return e
	}
	kid, e := id()
	if e != nil {
		return e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.previous, m.active = m.active, key{kid, k}
	return nil
}
func (m *Manager) signLocked(p core.User, use string, ttl time.Duration) (string, error) {
	nonce, e := id()
	if e != nil {
		return "", e
	}
	now := m.now()
	claims := Claims{
		Email: p.Email, Role: p.Role, Use: use, Session: m.sid,
		RegisteredClaims: jwtv5.RegisteredClaims{
			Subject: p.ID, Issuer: issuer, Audience: jwtv5.ClaimStrings{audience}, ID: nonce,
			IssuedAt:  jwtv5.NewNumericDate(now),
			NotBefore: jwtv5.NewNumericDate(now),
			ExpiresAt: jwtv5.NewNumericDate(now.Add(ttl)),
		},
	}
	if m.mode == "HS256" {
		return jwtv5.NewWithClaims(jwtv5.SigningMethodHS256, claims).SignedString(m.secret)
	}
	t := jwtv5.NewWithClaims(jwtv5.SigningMethodRS256, claims)
	t.Header["kid"] = m.active.id
	return t.SignedString(m.active.private)
}
func (m *Manager) pairLocked(p core.User) (core.TokenPair, error) {
	a, e := m.signLocked(p, "access", m.access)
	if e != nil {
		return core.TokenPair{}, e
	}
	r, e := m.signLocked(p, "refresh", m.refresh)
	if e != nil {
		return core.TokenPair{}, e
	}
	return core.TokenPair{Access: a, Refresh: r, Token: a}, nil
}
func (m *Manager) Issue(p core.User) (core.TokenPair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pairLocked(p)
}
func (m *Manager) parseLocked(raw, use string) (*Claims, error) {
	c := new(Claims)
	t, e := jwtv5.ParseWithClaims(raw, c, func(t *jwtv5.Token) (any, error) {
		if m.mode == "HS256" {
			return m.secret, nil
		}
		kid, _ := t.Header["kid"].(string)
		for _, k := range []key{m.active, m.previous} {
			if k.private != nil && k.id == kid {
				return &k.private.PublicKey, nil
			}
		}
		return nil, ErrInvalid
	}, jwtv5.WithValidMethods([]string{m.mode}), jwtv5.WithIssuer(issuer), jwtv5.WithAudience(audience), jwtv5.WithExpirationRequired(), jwtv5.WithIssuedAt(), jwtv5.WithTimeFunc(m.now))
	if e != nil || !t.Valid || c.Use != use || c.Session != m.sid || c.ID == "" || c.Subject == "" || c.IssuedAt == nil || c.NotBefore == nil {
		return nil, ErrInvalid
	}
	return c, nil
}
func (m *Manager) Access(raw string) (*Claims, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.parseLocked(raw, "access")
}
func (m *Manager) Renew(raw string) (core.TokenPair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, e := m.parseLocked(raw, "refresh")
	if e != nil {
		return core.TokenPair{}, ErrInvalid
	}
	now := m.now()
	for k, exp := range m.used {
		if !exp.After(now) {
			delete(m.used, k)
		}
	}
	if _, revoked := m.used[c.ID]; revoked {
		return core.TokenPair{}, ErrInvalid
	}
	next, e := m.pairLocked(core.User{ID: c.Subject, Email: c.Email, Role: c.Role})
	if e != nil {
		return core.TokenPair{}, e
	}
	m.used[c.ID] = c.ExpiresAt.Time
	return next, nil
}
