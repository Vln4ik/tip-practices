package token

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"sync"
	"time"
)

const issuer = "pz10-auth"
const audience = "pz10-clients"

var ErrInvalid = errors.New("invalid_token")

type Principal struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}
type Claims struct {
	Email   string `json:"email"`
	Role    string `json:"role"`
	Use     string `json:"use"`
	Session string `json:"sid"`
	jwt.RegisteredClaims
}
type Pair struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
	Token   string `json:"token"`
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
func (m *Manager) signLocked(p Principal, use string, ttl time.Duration) (string, error) {
	nonce, e := id()
	if e != nil {
		return "", e
	}
	now := m.now()
	claims := Claims{Email: p.Email, Role: p.Role, Use: use, Session: m.sid, RegisteredClaims: jwt.RegisteredClaims{Subject: p.ID, Issuer: issuer, Audience: jwt.ClaimStrings{audience}, IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)), ID: nonce}}
	if m.mode == "HS256" {
		return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	}
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	t.Header["kid"] = m.active.id
	return t.SignedString(m.active.private)
}
func (m *Manager) pairLocked(p Principal) (Pair, error) {
	a, e := m.signLocked(p, "access", m.access)
	if e != nil {
		return Pair{}, e
	}
	r, e := m.signLocked(p, "refresh", m.refresh)
	if e != nil {
		return Pair{}, e
	}
	return Pair{a, r, a}, nil
}
func (m *Manager) Issue(p Principal) (Pair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pairLocked(p)
}
func (m *Manager) parseLocked(raw, use string) (*Claims, error) {
	c := new(Claims)
	t, e := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (any, error) {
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
	}, jwt.WithValidMethods([]string{m.mode}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(m.now))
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
func (m *Manager) Renew(raw string) (Pair, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, e := m.parseLocked(raw, "refresh")
	if e != nil {
		return Pair{}, ErrInvalid
	}
	now := m.now()
	for k, exp := range m.used {
		if !exp.After(now) {
			delete(m.used, k)
		}
	}
	if _, revoked := m.used[c.ID]; revoked {
		return Pair{}, ErrInvalid
	}
	next, e := m.pairLocked(Principal{c.Subject, c.Email, c.Role})
	if e != nil {
		return Pair{}, e
	}
	m.used[c.ID] = c.ExpiresAt.Time
	return next, nil
}
