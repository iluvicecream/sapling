package tinkcrypto

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tink-crypto/tink-go/v2/aead"
	"github.com/tink-crypto/tink-go/v2/insecurecleartextkeyset"
	"github.com/tink-crypto/tink-go/v2/jwt"
	"github.com/tink-crypto/tink-go/v2/keyset"
	tinkpb "github.com/tink-crypto/tink-go/v2/proto/tink_go_proto"
	"github.com/tink-crypto/tink-go/v2/tink"
)

const jwtIssuer = "milo-server"

// Keyring manages Tink keysets for secret encryption at rest (AEAD) and
// stateless session/token signing (ES256 JWT).
type Keyring struct {
	aeadPrim tink.AEAD
	signer   jwt.Signer
	verifier jwt.Verifier
}

// LoadOrInit loads existing Tink keysets from keysDir or creates fresh ones.
func LoadOrInit(keysDir string) (*Keyring, error) {
	if err := os.MkdirAll(keysDir, 0o700); err != nil {
		return nil, fmt.Errorf("mkdir keys dir: %w", err)
	}

	aeadHandle, err := loadOrCreateKeyset(filepath.Join(keysDir, "aead.keyset.json"), aead.AES256GCMKeyTemplate())
	if err != nil {
		return nil, fmt.Errorf("aead keyset: %w", err)
	}
	aeadPrim, err := aead.New(aeadHandle)
	if err != nil {
		return nil, fmt.Errorf("create aead primitive: %w", err)
	}

	jwtHandle, err := loadOrCreateKeyset(filepath.Join(keysDir, "jwt.keyset.json"), jwt.ES256Template())
	if err != nil {
		return nil, fmt.Errorf("jwt keyset: %w", err)
	}
	signer, err := jwt.NewSigner(jwtHandle)
	if err != nil {
		return nil, fmt.Errorf("create jwt signer: %w", err)
	}
	pubHandle, err := jwtHandle.Public()
	if err != nil {
		return nil, fmt.Errorf("extract jwt public keyset: %w", err)
	}
	verifier, err := jwt.NewVerifier(pubHandle)
	if err != nil {
		return nil, fmt.Errorf("create jwt verifier: %w", err)
	}

	return &Keyring{
		aeadPrim: aeadPrim,
		signer:   signer,
		verifier: verifier,
	}, nil
}

func loadOrCreateKeyset(path string, tmpl *tinkpb.KeyTemplate) (*keyset.Handle, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		reader := keyset.NewJSONReader(bytes.NewReader(raw))
		kh, err := insecurecleartextkeyset.Read(reader)
		if err != nil {
			return nil, fmt.Errorf("read keyset %s: %w", path, err)
		}
		return kh, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("open keyset %s: %w", path, err)
	}

	kh, err := keyset.NewHandle(tmpl)
	if err != nil {
		return nil, fmt.Errorf("generate keyset: %w", err)
	}
	var buf bytes.Buffer
	writer := keyset.NewJSONWriter(&buf)
	if err := insecurecleartextkeyset.Write(kh, writer); err != nil {
		return nil, fmt.Errorf("marshal keyset: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return nil, fmt.Errorf("write keyset %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, fmt.Errorf("rename keyset %s: %w", path, err)
	}
	return kh, nil
}

// Encrypt encrypts plaintext with Tink AES-256-GCM AEAD and associated data.
func (k *Keyring) Encrypt(plaintext, aad []byte) ([]byte, error) {
	return k.aeadPrim.Encrypt(plaintext, aad)
}

// Decrypt decrypts ciphertext with Tink AES-256-GCM AEAD and associated data.
func (k *Keyring) Decrypt(ciphertext, aad []byte) ([]byte, error) {
	return k.aeadPrim.Decrypt(ciphertext, aad)
}

// SignSessionJWT signs a stateless ES256 JWT containing the user's subject and role.
func (k *Keyring) SignSessionJWT(username, role string, ttl time.Duration) (string, time.Time, error) {
	now := time.Now().UTC()
	expires := now.Add(ttl)
	issuer := jwtIssuer
	subject := username

	rawJWT, err := jwt.NewRawJWT(&jwt.RawJWTOptions{
		Issuer:    &issuer,
		Subject:   &subject,
		IssuedAt:  &now,
		ExpiresAt: &expires,
		CustomClaims: map[string]any{
			"role": role,
		},
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("build raw jwt: %w", err)
	}
	compact, err := k.signer.SignAndEncode(rawJWT)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign jwt: %w", err)
	}
	return compact, expires, nil
}

// VerifySessionJWT verifies a Tink-signed session JWT and extracts username, role, and expiry.
func (k *Keyring) VerifySessionJWT(token string) (username, role string, expiresAt time.Time, err error) {
	issuer := jwtIssuer
	validator, err := jwt.NewValidator(&jwt.ValidatorOpts{
		ExpectedIssuer: &issuer,
	})
	if err != nil {
		return "", "", time.Time{}, err
	}
	verified, err := k.verifier.VerifyAndDecode(token, validator)
	if err != nil {
		return "", "", time.Time{}, err
	}
	sub, err := verified.Subject()
	if err != nil {
		return "", "", time.Time{}, err
	}
	r, err := verified.StringClaim("role")
	if err != nil {
		return "", "", time.Time{}, err
	}
	exp, err := verified.ExpiresAt()
	if err != nil {
		return "", "", time.Time{}, err
	}
	return sub, r, exp, nil
}
