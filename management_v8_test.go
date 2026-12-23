package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The v8 routes the other fakes do not cover: the key list, an unset routing
// strategy, the version header and the proxy base derived from the default URL.
func TestManagementV8(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v8/management/config/access/api-keys", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["test-client"]`))
	})
	mux.HandleFunc("GET /v8/management/config/routing/strategy", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
	})
	mux.HandleFunc("GET /v8/management/server/latest-version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-CPA-VERSION", "8.1.0")
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	cfg := defaultConfig()
	if got := cfg.publicBaseURL(); got != "http://127.0.0.1:8317/v1" {
		t.Fatalf("default public base URL = %q", got)
	}
	cfg.advanced.ManagementURL = server.URL + "/v8/management"
	t.Setenv(cfg.advanced.ManagementKeyEnv, "test-management")

	ctx := context.Background()
	if keys, err := cfg.fetchAPIKeys(ctx); err != nil || len(keys) != 1 || keys[0] != "test-client" {
		t.Fatalf("keys = %v, %v", keys, err)
	}
	if got := cfg.fetchRoutingStrategy(ctx); got != routingRoundRobin {
		t.Fatalf("unset strategy = %q", got)
	}
	if version, err := cfg.cpaVersion(ctx); err != nil || version != "8.1.0" {
		t.Fatalf("version = %q, %v", version, err)
	}
}
