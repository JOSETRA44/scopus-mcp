// Package auth implements a stateless OAuth 2.1 authorization server for
// MCP clients (Claude.ai, ChatGPT, IDEs). The user's own Elsevier key is
// sealed (AES-256-GCM) inside their tokens, so no replica stores keys and any
// replica can serve any user.
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Key is one AES-256 key of the keyring.
type Key struct {
	ID  string
	Key []byte
}

// Keyring seals with the first key and opens with any key, which allows
// rotation: add a new key in front, keep the old one until tokens expire.
type Keyring struct {
	keys []keyEntry
	byID map[string]cipher.AEAD
	now  func() time.Time
}

type keyEntry struct {
	id   string
	aead cipher.AEAD
}

// ErrInvalidToken covers malformed, tampered, expired or wrong-purpose tokens.
var ErrInvalidToken = errors.New("invalid or expired token")

// DeriveKey derives a 32-byte subkey from the server secret.
func DeriveKey(secret []byte, purpose string) []byte {
	k, err := hkdf.Key(sha256.New, secret, nil, "scopus-mcp-server/"+purpose, 32)
	if err != nil {
		panic(err)
	}
	return k
}

// NewKeyring builds a keyring; keys must be 32 bytes, newest first.
func NewKeyring(keys []Key) (*Keyring, error) {
	if len(keys) == 0 {
		return nil, errors.New("keyring needs at least one key")
	}
	kr := &Keyring{byID: map[string]cipher.AEAD{}, now: time.Now}
	for _, k := range keys {
		if len(k.Key) != 32 || k.ID == "" || strings.Contains(k.ID, ".") {
			return nil, errors.New("sealing keys must be 32 bytes with a dot-free id")
		}
		block, err := aes.NewCipher(k.Key)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		if _, dup := kr.byID[k.ID]; dup {
			return nil, errors.New("duplicate sealing key id " + k.ID)
		}
		kr.byID[k.ID] = aead
		kr.keys = append(kr.keys, keyEntry{k.ID, aead})
	}
	return kr, nil
}

// envelope wraps every sealed payload with expiry and purpose binding.
type envelope struct {
	Exp int64           `json:"exp,omitempty"`
	Iat int64           `json:"iat"`
	JTI string          `json:"jti"`
	P   json.RawMessage `json:"p"`
}

// Sealed is metadata of an opened token.
type Sealed struct {
	JTI       string
	IssuedAt  time.Time
	ExpiresAt time.Time // zero means no expiry
}

// Seal encrypts v for purpose. ttl 0 means no expiry.
func (k *Keyring) Seal(purpose string, v any, ttl time.Duration) (string, Sealed, error) {
	p, err := json.Marshal(v)
	if err != nil {
		return "", Sealed{}, err
	}
	now := k.now()
	jti := randomID(16)
	env := envelope{Iat: now.Unix(), JTI: jti, P: p}
	meta := Sealed{JTI: jti, IssuedAt: time.Unix(env.Iat, 0)}
	if ttl > 0 {
		env.Exp = now.Add(ttl).Unix()
		meta.ExpiresAt = time.Unix(env.Exp, 0)
	}
	plain, _ := json.Marshal(env)
	cur := k.keys[0]
	nonce := make([]byte, cur.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", Sealed{}, err
	}
	ct := cur.aead.Seal(nonce, nonce, plain, aad(purpose, cur.id))
	return "v1." + cur.id + "." + base64.RawURLEncoding.EncodeToString(ct), meta, nil
}

// Open decrypts a token sealed for purpose into v.
func (k *Keyring) Open(purpose, token string, v any) (Sealed, error) {
	parts := strings.SplitN(token, ".", 3)
	if len(parts) != 3 || parts[0] != "v1" || len(token) > 8192 {
		return Sealed{}, ErrInvalidToken
	}
	aead, ok := k.byID[parts[1]]
	if !ok {
		return Sealed{}, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(raw) < aead.NonceSize()+aead.Overhead() {
		return Sealed{}, ErrInvalidToken
	}
	plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], aad(purpose, parts[1]))
	if err != nil {
		return Sealed{}, ErrInvalidToken
	}
	var env envelope
	if json.Unmarshal(plain, &env) != nil {
		return Sealed{}, ErrInvalidToken
	}
	meta := Sealed{JTI: env.JTI, IssuedAt: time.Unix(env.Iat, 0)}
	if env.Exp != 0 {
		meta.ExpiresAt = time.Unix(env.Exp, 0)
		if !k.now().Before(meta.ExpiresAt) {
			return Sealed{}, ErrInvalidToken
		}
	}
	if json.Unmarshal(env.P, v) != nil {
		return Sealed{}, ErrInvalidToken
	}
	return meta, nil
}

func aad(purpose, kid string) []byte { return []byte("scopus-mcp-server|" + purpose + "|" + kid) }

func randomID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
