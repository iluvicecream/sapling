package certs

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"milo/server/internal/tinkcrypto"
)

var caKeyAAD = []byte("milo:ca-key")

// MintedCert holds PEM-encoded materials for a user's mTLS client certificate.
type MintedCert struct {
	Username  string    `json:"username"`
	Subject   string    `json:"subject"`
	ExpiresAt time.Time `json:"expires_at"`
	CertPEM   string    `json:"cert_pem"`
	KeyPEM    string    `json:"key_pem"`
	CAPEM     string    `json:"ca_pem"`
}

// EnsureDevCerts ensures that caPath, encrypted caKeyPath (ca.key.enc), certPath,
// and keyPath exist on disk. If a legacy plaintext ca.key exists alongside ca.crt,
// it is automatically encrypted into caKeyPath with Tink AEAD and removed.
func EnsureDevCerts(kr *tinkcrypto.Keyring, caPath, caKeyPath, certPath, keyPath string) error {
	// Migrate legacy plaintext ca.key if present.
	if !fileExists(caKeyPath) && strings.HasSuffix(caKeyPath, ".enc") {
		legacy := strings.TrimSuffix(caKeyPath, ".enc")
		if fileExists(legacy) && fileExists(caPath) && fileExists(certPath) && fileExists(keyPath) {
			raw, err := os.ReadFile(legacy)
			if err != nil {
				return fmt.Errorf("read legacy CA key: %w", err)
			}
			ct, err := kr.Encrypt(raw, caKeyAAD)
			if err != nil {
				return fmt.Errorf("encrypt legacy CA key: %w", err)
			}
			if err := os.WriteFile(caKeyPath, ct, 0o600); err != nil {
				return fmt.Errorf("write encrypted CA key: %w", err)
			}
			_ = os.Remove(legacy)
			return nil
		}
	}

	if fileExists(caPath) && fileExists(caKeyPath) && fileExists(certPath) && fileExists(keyPath) {
		return nil
	}
	for _, p := range []string{caPath, caKeyPath, certPath, keyPath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fmt.Errorf("mkdir for %s: %w", p, err)
		}
	}

	now := time.Now().Add(-5 * time.Minute)
	expiry := now.Add(365 * 24 * time.Hour)

	// 1. Generate CA key + cert
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate CA key: %w", err)
	}
	caSerial, err := randSerial()
	if err != nil {
		return err
	}
	caTmpl := &x509.Certificate{
		SerialNumber: caSerial,
		Subject: pkix.Name{
			CommonName:   "Milo Dev CA",
			Organization: []string{"Milo"},
		},
		NotBefore:             now,
		NotAfter:              expiry,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return fmt.Errorf("create CA cert: %w", err)
	}
	caKeyDER, err := x509.MarshalPKCS8PrivateKey(caKey)
	if err != nil {
		return fmt.Errorf("marshal CA key: %w", err)
	}
	caKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: caKeyDER})
	caKeyEnc, err := kr.Encrypt(caKeyPEM, caKeyAAD)
	if err != nil {
		return fmt.Errorf("encrypt CA key with Tink: %w", err)
	}

	// 2. Generate Server key + cert signed by CA
	srvKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate server key: %w", err)
	}
	srvSerial, err := randSerial()
	if err != nil {
		return err
	}
	srvTmpl := &x509.Certificate{
		SerialNumber: srvSerial,
		Subject: pkix.Name{
			CommonName:   "localhost",
			Organization: []string{"Milo"},
		},
		NotBefore:   now,
		NotAfter:    expiry,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:    []string{"localhost"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	srvDER, err := x509.CreateCertificate(rand.Reader, srvTmpl, caTmpl, &srvKey.PublicKey, caKey)
	if err != nil {
		return fmt.Errorf("create server cert: %w", err)
	}
	srvKeyDER, err := x509.MarshalPKCS8PrivateKey(srvKey)
	if err != nil {
		return fmt.Errorf("marshal server key: %w", err)
	}

	if err := writePEM(caPath, "CERTIFICATE", caDER, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(caKeyPath, caKeyEnc, 0o600); err != nil {
		return fmt.Errorf("write encrypted CA key: %w", err)
	}
	if err := writePEM(certPath, "CERTIFICATE", srvDER, 0o644); err != nil {
		return err
	}
	if err := writePEM(keyPath, "PRIVATE KEY", srvKeyDER, 0o600); err != nil {
		return err
	}
	return nil
}

// MintClientCert decrypts the Tink-protected CA key in memory and signs a new
// client X.509 certificate with CN=<username>. Mononoke OSS extracts this as
// `X509_SUBJECT_NAME:CN=<username>`.
func MintClientCert(kr *tinkcrypto.Keyring, caPath, caKeyPath, username string, ttl time.Duration) (*MintedCert, error) {
	if ttl <= 0 {
		ttl = 30 * 24 * time.Hour
	}

	caCertPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read CA cert: %w", err)
	}
	caBlock, _ := pem.Decode(caCertPEM)
	if caBlock == nil {
		return nil, fmt.Errorf("invalid CA cert PEM")
	}
	caCert, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse CA cert: %w", err)
	}

	caKeyEnc, err := os.ReadFile(caKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read encrypted CA key: %w", err)
	}
	caKeyPEM, err := kr.Decrypt(caKeyEnc, caKeyAAD)
	if err != nil {
		return nil, fmt.Errorf("decrypt CA key with Tink: %w", err)
	}
	keyBlock, _ := pem.Decode(caKeyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("invalid CA key PEM")
	}
	caKeyAny, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse CA key: %w", err)
	}

	clientKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate client key: %w", err)
	}
	serial, err := randSerial()
	if err != nil {
		return nil, err
	}

	now := time.Now().Add(-2 * time.Minute)
	expires := time.Now().Add(ttl)

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: username,
		},
		NotBefore:   now,
		NotAfter:    expires,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &clientKey.PublicKey, caKeyAny)
	if err != nil {
		return nil, fmt.Errorf("sign client cert: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(clientKey)
	if err != nil {
		return nil, fmt.Errorf("marshal client key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	return &MintedCert{
		Username:  username,
		Subject:   "X509_SUBJECT_NAME:CN=" + username,
		ExpiresAt: expires.UTC(),
		CertPEM:   string(certPEM),
		KeyPEM:    string(keyPEM),
		CAPEM:     string(caCertPEM),
	}, nil
}

func randSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, fmt.Errorf("generate serial: %w", err)
	}
	return n, nil
}

func writePEM(path, blockType string, der []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	if err := pem.Encode(f, &pem.Block{Type: blockType, Bytes: der}); err != nil {
		return fmt.Errorf("encode pem %s: %w", path, err)
	}
	return nil
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
