package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/github/github-mcp-server/v2/pkg/utils"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingAPIHostResolver struct {
	utils.APIHostResolver
}

func (failingAPIHostResolver) AuthorizationServerURL(context.Context) (*url.URL, error) {
	return nil, errors.New("resolver down")
}

func TestNewAuthHandlerDefaultsNilArguments(t *testing.T) {
	handler, err := NewAuthHandler(nil, nil)
	require.NoError(t, err)
	require.NotNil(t, handler.cfg)
	require.NotNil(t, handler.apiHost)

	r := chi.NewRouter()
	handler.RegisterRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "http://example.com"+OAuthProtectedResourcePrefix, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "http://example.com/", body["resource"])
	assert.Equal(t, []any{defaultAuthorizationServer}, body["authorization_servers"])
}

func TestMetadataHandlerAuthorizationServerResolveError(t *testing.T) {
	handler, err := NewAuthHandler(&Config{}, failingAPIHostResolver{})
	require.NoError(t, err)

	r := chi.NewRouter()
	handler.RegisterRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "http://example.com"+OAuthProtectedResourcePrefix+"/mcp", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "failed to resolve authorization server URL")
	assert.Contains(t, rec.Body.String(), "resolver down")
}

func TestMetadataHandlerConfiguredAuthorizationServerSkipsResolver(t *testing.T) {
	handler, err := NewAuthHandler(&Config{AuthorizationServer: "https://ghes.example.com/login/oauth"}, failingAPIHostResolver{})
	require.NoError(t, err)

	r := chi.NewRouter()
	handler.RegisterRoutes(r)

	req := httptest.NewRequest(http.MethodGet, "http://example.com"+OAuthProtectedResourcePrefix, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, []any{"https://ghes.example.com/login/oauth"}, body["authorization_servers"])
}
