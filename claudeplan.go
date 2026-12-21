package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	errClaudePlanLookup = errors.New("claude plan lookup failed")
)

const (
	claudePlanCacheMaxAge      = 6 * time.Hour
	claudePlanNegativeCacheAge = 10 * time.Minute
	claudePlanAuthFileLimit    = 1 << 20
)

var (
	claudePlanBudget          = 10 * time.Second
	claudePlanDownloadTimeout = 3 * time.Second
)

// claudePlanCache keeps only mapped plan metadata and the auth-file freshness
// marker needed to decide whether that metadata is still current.
type claudePlanCache struct {
	mu      sync.Mutex
	entries map[string]claudePlanCacheEntry
	now     func() time.Time
}

type claudePlanCacheEntry struct {
	lastRefresh string
	fetchedAt   time.Time
	plan        string
	negative    bool
}

type claudePlanLookup struct {
	row         int
	name        string
	lastRefresh string
}

func newClaudePlanCache() *claudePlanCache {
	return &claudePlanCache{entries: map[string]claudePlanCacheEntry{}}
}

func (c *claudePlanCache) clock() time.Time {
	if c != nil && c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c pluginConfig) claudePlan(ctx context.Context, name, lastRefresh string) string {
	if strings.TrimSpace(name) == "" || !strings.HasSuffix(strings.ToLower(name), ".json") {
		return ""
	}
	cache := c.claudePlans
	if cache == nil {
		plan, _ := c.downloadClaudePlan(ctx, name)
		return plan
	}

	now := cache.clock()
	cache.mu.Lock()
	entry, ok := cache.entries[name]
	cache.mu.Unlock()
	if ok && entry.lastRefresh == lastRefresh {
		maxAge := claudePlanCacheMaxAge
		if entry.negative {
			maxAge = claudePlanNegativeCacheAge
		}
		if now.Sub(entry.fetchedAt) < maxAge {
			return entry.plan
		}
	}

	plan, err := c.downloadClaudePlan(ctx, name)
	if ctx.Err() != nil {
		return ""
	}
	fetchedAt := cache.clock()
	if err != nil {
		if !ok || entry.lastRefresh != lastRefresh || entry.plan == "" {
			plan = ""
		} else {
			plan = entry.plan
		}
	}
	entry = claudePlanCacheEntry{
		lastRefresh: lastRefresh,
		fetchedAt:   fetchedAt,
		plan:        plan,
		negative:    err != nil,
	}
	cache.mu.Lock()
	if ctx.Err() != nil {
		cache.mu.Unlock()
		return ""
	}
	if cache.entries == nil {
		cache.entries = make(map[string]claudePlanCacheEntry)
	}
	cache.entries[name] = entry
	cache.mu.Unlock()
	return plan
}

func (c pluginConfig) pruneClaudePlans(files []authFile) {
	cache := c.claudePlans
	if cache == nil {
		return
	}
	current := make(map[string]struct{}, len(files))
	for _, file := range files {
		if file.Name != "" {
			current[file.Name] = struct{}{}
		}
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	for name := range cache.entries {
		if _, ok := current[name]; !ok {
			delete(cache.entries, name)
		}
	}
}

// downloadClaudePlan reads only the two non-secret plan fields from one
// CLIProxyAPI auth file. Errors never contain the auth-file name, URL or body.
func (c pluginConfig) downloadClaudePlan(ctx context.Context, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, claudePlanDownloadTimeout)
	defer cancel()
	key := c.managementKey()
	if key == "" {
		return "", errClaudePlanLookup
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.advanced.ManagementURL+"/auth-files/download?name="+url.QueryEscape(name), nil)
	if err != nil {
		return "", errClaudePlanLookup
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", errClaudePlanLookup
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, claudePlanAuthFileLimit))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return "", errClaudePlanLookup
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, claudePlanAuthFileLimit+1))
	if err != nil || len(raw) > claudePlanAuthFileLimit || !isJSONObject(raw) {
		return "", errClaudePlanLookup
	}
	var credential struct {
		OrganizationType string `json:"organization_type"`
		RateLimitTier    string `json:"rate_limit_tier"`
	}
	if err := json.Unmarshal(raw, &credential); err != nil {
		return "", errClaudePlanLookup
	}
	return mapClaudePlan(credential.OrganizationType, credential.RateLimitTier), nil
}

func fetchClaudePlans(parent context.Context, cfg pluginConfig, lookups []claudePlanLookup) map[int]string {
	if len(lookups) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, claudePlanBudget)
	defer cancel()
	plans := make(map[int]string)
	for _, lookup := range lookups {
		if ctx.Err() != nil {
			break
		}
		plan := cfg.claudePlan(ctx, lookup.name, lookup.lastRefresh)
		if ctx.Err() != nil {
			break
		}
		if plan != "" {
			plans[lookup.row] = plan
		}
	}
	if len(plans) == 0 {
		return nil
	}
	return plans
}

func isJSONObject(raw []byte) bool {
	trimmed := strings.TrimSpace(string(raw))
	return len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}'
}

func mapClaudePlan(organizationType, rateLimitTier string) string {
	switch strings.TrimSpace(rateLimitTier) {
	case "default_claude_max_20x":
		return "max20x"
	case "default_claude_max_5x":
		return "max5x"
	}
	switch strings.TrimSpace(organizationType) {
	case "claude_pro":
		return "pro"
	default:
		return ""
	}
}
