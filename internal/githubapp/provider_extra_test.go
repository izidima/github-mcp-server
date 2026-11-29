package githubapp

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewProviderRejectsInvalidPrivateKey(t *testing.T) {
	cfg := Config{
		AppID:          "123",
		InstallationID: "456",
		PrivateKeyPEM:  []byte("not a pem block"),
		BaseRESTURL:    "https://api.github.com/",
	}

	_, err := NewProvider(cfg, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid GitHub App private key")
}

func TestNewProviderDefaultsLogger(t *testing.T) {
	key := newTestKey(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	provider, err := NewProvider(newTestConfig(key, srv.URL), nil)
	require.NoError(t, err)
	require.NotNil(t, provider.logger, "a nil logger should fall back to slog.Default")

	assert.Empty(t, provider.AccessToken())
}

func TestProviderErrorLoggedAgainAfterRecovery(t *testing.T) {
	key := newTestKey(t)
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusCreated)
		// Expiring inside the refresh buffer forces a re-mint on every call.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token":      "ghs_recovered",
			"expires_at": time.Now().Add(refreshBuffer - time.Minute).UTC().Format(time.RFC3339),
		})
	}))
	t.Cleanup(srv.Close)

	var logBuf bytes.Buffer
	provider, err := NewProvider(newTestConfig(key, srv.URL), slog.New(slog.NewTextHandler(&logBuf, nil)))
	require.NoError(t, err)

	fail.Store(true)
	assert.Empty(t, provider.AccessToken())
	fail.Store(false)
	assert.Equal(t, "ghs_recovered", provider.AccessToken())
	fail.Store(true)
	assert.Empty(t, provider.AccessToken())

	assert.Equal(t, 2, strings.Count(logBuf.String(), "failed to obtain GitHub App installation token"),
		"a failure after a successful fetch should be logged again")
}
