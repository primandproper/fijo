package config

import (
	"encoding/base64"

	"github.com/primandproper/primitives-go/v3/authentication/tokens"
	primitivesconfig "github.com/primandproper/primitives-go/v3/config"
	platformerrors "github.com/primandproper/primitives-go/v3/errors"
)

// KeysConfig is the key material a serving process needs. The platform's own
// blocks name which key is current and never hold one, so the keys are read
// here and handed to the injector as keysets.
//
// The key is 32 bytes, base64 in the URL alphabet.
type KeysConfig struct {
	_ struct{} `json:"-"`

	TokenSigningKey primitivesconfig.Secret `env:"TOKENS_SIGNING_KEY" json:"tokenSigningKey,omitzero"`
}

// TokenKeyset is the signing key under the ID the tokens block names as current.
func (c *Config) TokenKeyset() (tokens.Keyset, error) {
	key, err := decodeKey(base64.URLEncoding, c.Keys.TokenSigningKey)
	if err != nil {
		return nil, platformerrors.Wrap(err, "reading "+EnvVarPrefix+"TOKENS_SIGNING_KEY")
	}

	return tokens.Keyset{tokens.KeyID(c.Tokens.CurrentKeyID): key}, nil
}

func decodeKey(enc *base64.Encoding, secret primitivesconfig.Secret) ([]byte, error) {
	if secret.Reveal() == "" {
		return nil, platformerrors.Wrap(platformerrors.ErrEmptyInputParameter, "no key is set")
	}

	key, err := enc.DecodeString(secret.Reveal())
	if err != nil {
		// The decoder's error quotes only an offset, never the key.
		return nil, platformerrors.Wrap(err, "decoding the key")
	}

	return key, nil
}
