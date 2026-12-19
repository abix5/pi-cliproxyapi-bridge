package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"testing/synctest"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const (
	modelsURL   = "https://daily-cloudcode-pa.googleapis.com/v1internal:fetchAvailableModels"
	projectURL  = "https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuota"
	summaryURL  = "https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary"
	directBody  = `{"models":{"gemini-pro":{"quotaInfo":{"resetTime":"2000-01-01T04:00:00Z"}},"gemini-flash":{"quotaInfo":{"remainingFraction":0.75}}}}`
	projectBody = `{"buckets":[{"modelId":"gemini-flash","remainingFraction":0.4}]}`
)

// Keep the full management request/response path inside synctest's clock.
type quotaTransport func(*http.Request) (any, error)

func (f quotaTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	v, err := f(r)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
}

func weeklyHost(t *testing.T, files []authFile, call func(context.Context, apiCallRequest) apiCallResponse) *pluginState {
	t.Helper()
	resetPaceStore(t)
	cfg := defaultConfig()
	cfg.advanced.ManagementURL = "http://management.test/v0/management"
	t.Setenv(cfg.advanced.ManagementKeyEnv, "test-management")
	saved := httpClient
	t.Cleanup(func() { httpClient = saved })
	httpClient = &http.Client{Timeout: saved.Timeout, Transport: quotaTransport(func(r *http.Request) (any, error) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v0/management/api-keys":
			return json.RawMessage(`{"api-keys":["test-client"]}`), nil
		case "GET /v0/management/auth-files":
			return authFilesResponse{Files: files}, nil
		case "GET /v0/management/routing/strategy":
			return json.RawMessage(`{"strategy":"fill-first"}`), nil
		case "POST /v0/management/api-call":
			var req apiCallRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				return nil, err
			}
			return call(r.Context(), req), nil
		default:
			t.Errorf("unexpected management request: %s %s", r.Method, r.URL)
			return nil, fmt.Errorf("unexpected request")
		}
	})}
	return installState(t, cfg)
}

func usageRoute(t *testing.T, version string, status int) []byte {
	t.Helper()
	h := http.Header{"Authorization": {"Bearer test-client"}}
	if version != "" {
		h.Set(contractHeader, version)
	}
	request, err := json.Marshal(pluginapi.ManagementRequest{Path: routeUsage, Headers: h})
	if err != nil {
		t.Error(err)
		return nil
	}
	raw, err := handleResourceRequest(request)
	var env envelope
	var resp pluginapi.ManagementResponse
	if err != nil || json.Unmarshal(raw, &env) != nil || json.Unmarshal(env.Result, &resp) != nil || resp.StatusCode != status {
		t.Errorf("usage %q: want HTTP %d, got %s (%v)", version, status, raw, err)
		return nil
	}
	return resp.Body
}

func baseResponse(name string, req apiCallRequest) apiCallResponse {
	switch req.URL {
	case modelsURL:
		if name == "direct" {
			return apiCallResponse{200, directBody}
		}
	case projectURL:
		if name == "fallback" {
			return apiCallResponse{200, projectBody}
		}
	}
	return apiCallResponse{403, ""}
}

// Raw HTTP bodies captured on origin/main aa51d92c838009aef9f2fe6fd021f0ace6748f59.
func TestAntigravityUsageV1Bytes(t *testing.T) {
	for _, name := range []string{"direct", "fallback", "error"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				file := authFile{Provider: "antigravity", AuthIndex: "ag"}
				if name != "direct" {
					file.ProjectID = " project-1 "
				}
				weeklyHost(t, []authFile{file}, func(_ context.Context, req apiCallRequest) apiCallResponse {
					return baseResponse(name, req)
				})
				path := "testdata/usage-v1-" + name + ".json"
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				for _, v := range []string{"", "1"} {
					if got := usageRoute(t, v, 200); !bytes.Equal(got, want) {
						t.Errorf("contract %q: got %s, want %s", v, got, want)
					}
				}
			})
		})
	}
}
