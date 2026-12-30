package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const nativeTestKey = "native-test-management-key"

// nativeServer builds a management API for native key tests. prefix is the
// management URL path ("/v0/management" or "/v8/management").
func nativeServer(t *testing.T, prefix, files string, routes map[string]http.HandlerFunc) (pluginConfig, *atomic.Int32) {
	t.Helper()
	var apiCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc(prefix+"/auth-files", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(files))
	})
	mux.HandleFunc(prefix+"/routing/strategy", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"strategy": "round-robin"})
	})
	mux.HandleFunc(prefix+"/api-call", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+nativeTestKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		apiCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(apiCallResponse{
			StatusCode: http.StatusOK,
			Body:       xaiPaceBody(10, time.Now().Add(48*time.Hour)),
		})
	})
	for path, handler := range routes {
		mux.HandleFunc(prefix+path, handler)
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	t.Setenv("PI_BRIDGE_NATIVE_TEST_KEY", nativeTestKey)
	blob, err := json.Marshal(map[string]string{
		"management_url":     server.URL + prefix,
		"management_key_env": "PI_BRIDGE_NATIVE_TEST_KEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]string{"advanced": string(blob)})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := parseConfig(raw)
	if err != nil {
		t.Fatalf("parseConfig: %v", err)
	}
	return cfg, &apiCalls
}

func jsonListHandler(t *testing.T, body string) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func nativeRowsByIndex(doc usageDocument) map[string]usageAccount {
	out := map[string]usageAccount{}
	for _, row := range doc.nativeKeys {
		out[row.AuthIndex] = row
	}
	return out
}

func TestNativeKeysV8ListsRows(t *testing.T) {
	codex := `[
		{"name":"team-a","base-url":"https://base.example.test/v1","headers":{"X-Test":"header-secret"},
		 "keys":[{"auth_index":"codex-1","api-key":"sk-codex-secret"}]},
		{"name":"team-b","keys":[{"auth_index":"codex-2"},{"auth_index":"codex-3"}]}
	]`
	claude := `[{"name":"team-c","keys":[{"auth_index":"claude-1"}]}]`
	cfg, _ := nativeServer(t, "/v8/management",
		`{"files":[{"auth_index":"file-1","provider":"other"}]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, codex),
			"/config/api-keys/claude": jsonListHandler(t, claude),
		})

	doc, err := buildUsage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	if len(doc.Accounts) != 1 {
		t.Fatalf("existing rows = %d, want 1", len(doc.Accounts))
	}
	rows := doc.nativeKeys
	if len(rows) != 4 {
		t.Fatalf("native rows = %d, want 4: %+v", len(rows), rows)
	}
	want := []struct {
		provider, index, label string
	}{
		{"codex-api-key", "codex-1", "team-a"},
		{"codex-api-key", "codex-2", "team-b#1"},
		{"codex-api-key", "codex-3", "team-b#2"},
		{"claude-api-key", "claude-1", "team-c"},
	}
	for i, w := range want {
		row := rows[i]
		if row.Provider != w.provider || row.AuthIndex != w.index || row.Account != w.label || row.Label != w.label {
			t.Errorf("row %d = %+v, want provider=%s index=%s label=%s", i, row, w.provider, w.index, w.label)
		}
		if row.Status != "active" || row.Disabled || row.Supported || row.Groups == nil || len(row.Groups) != 0 {
			t.Errorf("row %d shape = %+v", i, row)
		}
	}
}

func TestNativeKeysV0ListsRows(t *testing.T) {
	codex := `{"codex-api-key":[
		{"auth-index":"codex-1","prefix":"team-a","api-key":"sk-codex-secret"},
		{"auth-index":"codex-2","api-key":"sk-codex-secret-2"}
	]}`
	claude := `{"claude-api-key":[
		{"auth-index":"claude-1","prefix":"team@example.test"}
	]}`
	cfg, _ := nativeServer(t, "/v0/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/codex-api-key":  jsonListHandler(t, codex),
			"/claude-api-key": jsonListHandler(t, claude),
		})

	doc, err := buildUsage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	rows := doc.nativeKeys
	if len(rows) != 3 {
		t.Fatalf("native rows = %d, want 3: %+v", len(rows), rows)
	}
	want := []struct {
		provider, index, label string
	}{
		{"codex-api-key", "codex-1", "team-a"},
		{"codex-api-key", "codex-2", "codex-api-key"},
		{"claude-api-key", "claude-1", "t***@example.test"},
	}
	for i, w := range want {
		row := rows[i]
		if row.Provider != w.provider || row.AuthIndex != w.index || row.Label != w.label {
			t.Errorf("row %d = %+v, want %+v", i, row, w)
		}
	}
}

func TestNativeKeysV8Names(t *testing.T) {
	codex := `[
		{"name":"team-a","keys":[{"auth_index":"n1"}]},
		{"name":42,"keys":[{"auth_index":"n2"}]},
		{"keys":[{"auth_index":"n3"}]},
		{"name":"team@example.test","keys":[{"auth_index":"n4"}]}
	]`
	cfg, _ := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, codex),
			"/config/api-keys/claude": jsonListHandler(t, `[]`),
		})
	doc, err := buildUsage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	rows := nativeRowsByIndex(doc)
	want := map[string]string{
		"n1": "team-a",
		"n2": "42",
		"n3": "codex-api-key",
		"n4": "t***@example.test",
	}
	for index, label := range want {
		row, ok := rows[index]
		if !ok {
			t.Fatalf("missing row %s", index)
		}
		if row.Account != label || row.Label != label {
			t.Errorf("%s label = %q/%q, want %q", index, row.Account, row.Label, label)
		}
	}
}

func TestNativeKeysDisabled(t *testing.T) {
	codex := `[
		{"name":"group-disabled","excluded-models":["*"],"keys":[{"auth_index":"d1"}]},
		{"name":"key-disabled","excluded-models":[],"keys":[{"auth_index":"d2","excluded-models":["*"]}]},
		{"name":"key-replaces-group","excluded-models":["*"],"keys":[{"auth_index":"d3","excluded-models":[]}]},
		{"name":"key-replaces-group-other","excluded-models":["*"],"keys":[{"auth_index":"d4","excluded-models":["gpt-5"]}]}
	]`
	cfg, _ := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, codex),
			"/config/api-keys/claude": jsonListHandler(t, `[]`),
		})
	doc, err := buildUsage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	rows := nativeRowsByIndex(doc)
	want := map[string]bool{"d1": true, "d2": true, "d3": false, "d4": false}
	for index, disabled := range want {
		row, ok := rows[index]
		if !ok {
			t.Fatalf("missing row %s", index)
		}
		if row.Disabled != disabled {
			t.Errorf("%s disabled = %v, want %v", index, row.Disabled, disabled)
		}
		if wantStatus := map[bool]string{true: "disabled", false: "active"}[disabled]; row.Status != wantStatus {
			t.Errorf("%s status = %q, want %q", index, row.Status, wantStatus)
		}
	}
}

func TestNativeKeysSkipDuplicateAndMissingAuthIndex(t *testing.T) {
	codex := `[{"name":"team-a","keys":[
		{},
		{"auth_index":"file-1"},
		{"auth_index":"x1"},
		{"auth_index":"x1"},
		{"auth_index":"x2"}
	]}]`
	cfg, _ := nativeServer(t, "/v8/management",
		`{"files":[{"auth_index":"file-1","provider":"other"}]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, codex),
			"/config/api-keys/claude": jsonListHandler(t, `[]`),
		})
	doc, err := buildUsage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	if len(doc.nativeKeys) != 2 {
		t.Fatalf("native rows = %+v, want x1 and x2", doc.nativeKeys)
	}
	if doc.nativeKeys[0].AuthIndex != "x1" || doc.nativeKeys[1].AuthIndex != "x2" {
		t.Fatalf("rows = %+v", doc.nativeKeys)
	}
}

func TestNativeKeysBadGroupAndKeyAreSkippedAlone(t *testing.T) {
	codex := `[
		{"name":"team-a","keys":[{"auth_index":"c1"},{"auth_index":"c2"},"bad-key"]},
		"bad-group",
		{"name":"team-b","keys":[{"auth_index":"c3"}]}
	]`
	cfg, _ := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, codex),
			"/config/api-keys/claude": jsonListHandler(t, `[]`),
		})
	doc, err := buildUsage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	rows := nativeRowsByIndex(doc)
	if len(rows) != 3 {
		t.Fatalf("native rows = %+v, want c1, c2 and c3", doc.nativeKeys)
	}
	for _, index := range []string{"c1", "c2", "c3"} {
		if _, ok := rows[index]; !ok {
			t.Errorf("missing row %s", index)
		}
	}
}

func TestNativeKeysOneList404LeavesTheOther(t *testing.T) {
	claude := `[{"name":"team-c","keys":[{"auth_index":"claude-1"}]}]`
	cfg, _ := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex": func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
			},
			"/config/api-keys/claude": jsonListHandler(t, claude),
		})
	doc, err := buildUsage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	if len(doc.nativeKeys) != 1 || doc.nativeKeys[0].AuthIndex != "claude-1" {
		t.Fatalf("native rows = %+v, want only claude-1", doc.nativeKeys)
	}
}

func TestNativeKeysHangingListIsBounded(t *testing.T) {
	saved := nativeKeysBudget
	nativeKeysBudget = 80 * time.Millisecond
	t.Cleanup(func() { nativeKeysBudget = saved })

	for _, tc := range []struct {
		name         string
		hangCodex    bool
		wantProvider string
		wantIndex    string
	}{
		{"codex hangs", true, "claude-api-key", "claude-1"},
		{"claude hangs", false, "codex-api-key", "codex-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hang := func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
			codex := jsonListHandler(t, `{"codex-api-key":[{"auth-index":"codex-1","prefix":"team-a"}]}`)
			claude := jsonListHandler(t, `{"claude-api-key":[{"auth-index":"claude-1","prefix":"team-c"}]}`)
			if tc.hangCodex {
				codex = hang
			} else {
				claude = hang
			}
			cfg, _ := nativeServer(t, "/v0/management",
				`{"files":[{"auth_index":"xai-1","provider":"xai"}]}`,
				map[string]http.HandlerFunc{
					"/codex-api-key":  codex,
					"/claude-api-key": claude,
				})
			start := time.Now()
			doc, err := buildUsage(context.Background(), cfg)
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("buildUsage: %v", err)
			}
			// Each list gets half of the 80ms test budget (40ms).
			if elapsed < 30*time.Millisecond {
				t.Fatalf("build took %v, shorter than one list deadline", elapsed)
			}
			if elapsed > time.Second {
				t.Fatalf("build took %v, want near the short budget", elapsed)
			}
			if len(doc.Accounts) != 1 || len(doc.Accounts[0].Groups) == 0 {
				t.Fatalf("other quotas missing: %+v", doc.Accounts)
			}
			if len(doc.nativeKeys) != 1 || doc.nativeKeys[0].Provider != tc.wantProvider || doc.nativeKeys[0].AuthIndex != tc.wantIndex {
				t.Fatalf("native rows = %+v, want %s %s", doc.nativeKeys, tc.wantProvider, tc.wantIndex)
			}
		})
	}
}

func TestNativeKeysV1BytesIdenticalWithAndWithout(t *testing.T) {
	resetPaceStore(t)
	with, _ := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, `[{"name":"team-a","keys":[{"auth_index":"c1"}]}]`),
			"/config/api-keys/claude": jsonListHandler(t, `[{"name":"team-c","keys":[{"auth_index":"cl-1"}]}]`),
		})
	without, _ := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, `[]`),
			"/config/api-keys/claude": jsonListHandler(t, `[]`),
		})

	// Build one document with native keys and encode it.
	withDoc, err := buildUsage(context.Background(), with)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	encoded, err := json.Marshal(withDoc)
	if err != nil {
		t.Fatal(err)
	}

	saved := usageBuilder
	usageBuilder = func(context.Context, pluginConfig) (usageDocument, error) { return withDoc, nil }
	t.Cleanup(func() { usageBuilder = saved })
	installState(t, with)
	v1 := serveUsage(t, with, nil, contractV1)
	cached, _, ok := currentState().cache.get("usage")
	if !ok || !bytes.Equal(v1, cached) || !bytes.Equal(v1, encoded) {
		t.Fatalf("v1 is not the encoded cached document:\nv1=%s\ncached=%s\nencoded=%s", v1, cached, encoded)
	}
	shaped := shapeForContract(encoded, contractV1, authenticatedClient{KeyHint: "k"}, time.Now(), time.Minute, usageExtras{usageMetadata: withDoc.usageMetadata})
	if !bytes.Equal(shaped, encoded) {
		t.Fatalf("v1 shaping changed the document:\n%s\n%s", shaped, encoded)
	}
	for _, marker := range []string{"codex-api-key", "claude-api-key", "team-a", "team-c"} {
		if bytes.Contains(v1, []byte(marker)) || bytes.Contains(encoded, []byte(marker)) {
			t.Fatalf("v1 leaked native key marker %q: %s", marker, v1)
		}
	}

	withoutDoc, err := buildUsage(context.Background(), without)
	if err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	withoutDoc.GeneratedAt = withDoc.GeneratedAt
	withoutEncoded, err := json.Marshal(withoutDoc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, withoutEncoded) {
		t.Fatalf("v1 changed with native keys:\n%s\n%s", encoded, withoutEncoded)
	}
}

func TestNativeKeysV2RoutingAndSharesUnchanged(t *testing.T) {
	resetPaceStore(t)
	files := `{"files":[
		{"auth_index":"xai-1","id":"one.json","provider":"xai","priority":100,"weight":3},
		{"auth_index":"xai-2","id":"two.json","provider":"xai","priority":50}]}`
	with, _ := nativeServer(t, "/v8/management", files,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, `[{"name":"team-a","keys":[{"auth_index":"c1"}]}]`),
			"/config/api-keys/claude": jsonListHandler(t, `[{"name":"team-c","keys":[{"auth_index":"cl-1"}]}]`),
		})
	without, _ := nativeServer(t, "/v8/management", files,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, `[]`),
			"/config/api-keys/claude": jsonListHandler(t, `[]`),
		})

	installState(t, with)
	withBody := serveUsage(t, with, nil, contractLatest)
	installState(t, without)
	withoutBody := serveUsage(t, without, nil, contractLatest)

	var withDoc, withoutDoc usageDocument
	if err := json.Unmarshal(withBody, &withDoc); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(withoutBody, &withoutDoc); err != nil {
		t.Fatal(err)
	}
	if len(withDoc.Accounts) != len(withoutDoc.Accounts)+2 {
		t.Fatalf("accounts = %d, want %d existing plus 2 native", len(withDoc.Accounts), len(withoutDoc.Accounts))
	}
	for i := range withoutDoc.Accounts {
		got, want := withDoc.Accounts[i], withoutDoc.Accounts[i]
		if got.AuthIndex != want.AuthIndex {
			t.Fatalf("row %d changed order", i)
		}
		if !equalAccountRouting(got, want) {
			t.Fatalf("row %d routing changed: %+v vs %+v", i, got, want)
		}
	}
	for i := len(withoutDoc.Accounts); i < len(withDoc.Accounts); i++ {
		row := withDoc.Accounts[i]
		if row.Priority != nil || row.Weight != nil || row.Routing != nil || row.PlanType != "" || row.Tokens != nil {
			t.Fatalf("native row has v2 routing data: %+v", row)
		}
	}
}

func equalAccountRouting(a, b usageAccount) bool {
	if (a.Priority == nil) != (b.Priority == nil) || (a.Weight == nil) != (b.Weight == nil) {
		return false
	}
	if a.Priority != nil && *a.Priority != *b.Priority {
		return false
	}
	if a.Weight != nil && *a.Weight != *b.Weight {
		return false
	}
	if (a.Routing == nil) != (b.Routing == nil) {
		return false
	}
	if a.Routing != nil && *a.Routing != *b.Routing {
		return false
	}
	return true
}

func TestNativeKeysUnsupportedProvidersV2Only(t *testing.T) {
	resetPaceStore(t)
	files := `{"files":[{"auth_index":"other-1","provider":"mystery"}]}`
	cfg, _ := nativeServer(t, "/v8/management", files,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, `[{"name":"team-a","keys":[{"auth_index":"c1"},{"auth_index":"c2"}]}]`),
			"/config/api-keys/claude": jsonListHandler(t, `[{"name":"team-c","keys":[{"auth_index":"cl-1"}]}]`),
		})
	installState(t, cfg)
	v1 := serveUsage(t, cfg, nil, contractV1)
	v2 := serveUsage(t, cfg, nil, contractLatest)

	var doc usageDocument
	if err := json.Unmarshal(v2, &doc); err != nil {
		t.Fatal(err)
	}
	want := []string{"claude-api-key", "codex-api-key", "mystery"}
	if len(doc.Unsupported) != len(want) {
		t.Fatalf("unsupportedProviders = %v, want %v", doc.Unsupported, want)
	}
	for i := range want {
		if doc.Unsupported[i] != want[i] {
			t.Fatalf("unsupportedProviders = %v, want %v", doc.Unsupported, want)
		}
	}
	var v1Doc usageDocument
	if err := json.Unmarshal(v1, &v1Doc); err != nil {
		t.Fatal(err)
	}
	if len(v1Doc.Unsupported) != 1 || v1Doc.Unsupported[0] != "mystery" {
		t.Fatalf("v1 unsupportedProviders = %v, want [mystery]", v1Doc.Unsupported)
	}
}

func TestNativeKeysMakeNoProviderCall(t *testing.T) {
	cfg, calls := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, `[{"name":"team-a","keys":[{"auth_index":"c1"}]}]`),
			"/config/api-keys/claude": jsonListHandler(t, `[{"name":"team-c","keys":[{"auth_index":"cl-1"}]}]`),
		})
	if _, err := buildUsage(context.Background(), cfg); err != nil {
		t.Fatalf("buildUsage: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("api-call count = %d, want 0", calls.Load())
	}
}

func TestNativeKeysNeverLeakRawMaterial(t *testing.T) {
	resetPaceStore(t)
	codex := `[{"name":"team-a","base-url":"https://base.example.test/v1",
		"headers":{"X-Secret":"header-secret"},
		"keys":[{"auth_index":"c1","api-key":"sk-codex-secret","excluded-models":[]}]}]`
	claude := `[{"name":"team-c","base-url":"https://claude.example.test/v1",
		"keys":[{"auth_index":"cl-1","api-key":"sk-claude-secret"}]}]`
	cfg, _ := nativeServer(t, "/v8/management", `{"files":[]}`,
		map[string]http.HandlerFunc{
			"/config/api-keys/codex":  jsonListHandler(t, codex),
			"/config/api-keys/claude": jsonListHandler(t, claude),
		})
	installState(t, cfg)
	v1 := serveUsage(t, cfg, nil, contractV1)
	v2 := serveUsage(t, cfg, nil, contractLatest)
	for _, secret := range []string{
		"sk-codex-secret", "sk-claude-secret",
		"base.example.test", "claude.example.test",
		"header-secret", "X-Secret",
	} {
		if strings.Contains(string(v1), secret) || strings.Contains(string(v2), secret) {
			t.Fatalf("output leaked %q:\nv1=%s\nv2=%s", secret, v1, v2)
		}
	}
}
