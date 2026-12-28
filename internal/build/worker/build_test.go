package worker

import (
	"path/filepath"
	"testing"

	"github.com/primandproper/fijo/internal/config"

	"github.com/primandproper/primitives-go/v3/authentication/tokens"

	"github.com/samber/do/v2"
	"github.com/shoenig/test/must"
)

func TestBuildInjector(T *testing.T) {
	T.Parallel()

	// The platform builds a token issuer at startup because the shared config has
	// a tokens block, so a worker without its keyset does not start.
	T.Run("resolves the token issuer the shared config asks for", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()

		cfg, err := config.LoadFromFile(ctx, filepath.Join("..", "..", "..", "config", "localdev.json"))
		must.NoError(t, err)

		i, err := BuildInjector(ctx, cfg)
		must.NoError(t, err)

		_, err = do.Invoke[tokens.Issuer](i)
		must.NoError(t, err)
	})
}
