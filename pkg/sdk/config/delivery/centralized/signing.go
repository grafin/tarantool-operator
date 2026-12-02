package centralized

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"

	"github.com/tarantool/go-storage/v2/crypto"
)

// SignerFromSecretData loads an RSA-PSS signer from Kubernetes Secret data keys.
// Tries tls.key, signing.key, private.key (PEM PKCS#1 or PKCS#8).
func SignerFromSecretData(data map[string][]byte) (crypto.SignerVerifier, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("integrity signing secret is empty")
	}
	var raw []byte
	for _, k := range []string{"tls.key", "signing.key", "private.key"} {
		if v := data[k]; len(v) > 0 {
			raw = v
			break
		}
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("integrity signing secret: need one of tls.key, signing.key, private.key")
	}
	priv, err := parseRSAPrivateKeyPEM(raw)
	if err != nil {
		return nil, err
	}
	return crypto.NewRSAPSS(*priv), nil
}

func parseRSAPrivateKeyPEM(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("integrity signing secret: invalid PEM")
	}
	switch block.Type {
	case "RSA PRIVATE KEY":
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("integrity signing secret pkcs8: %w", err)
		}
		priv, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("integrity signing secret: expected RSA private key")
		}
		return priv, nil
	default:
		return nil, fmt.Errorf("integrity signing secret: unsupported PEM type %q", block.Type)
	}
}
