package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// nativeKeysBudget is the total budget for the two native key list reads. Each
// list gets half of it as its own deadline, read sequentially. It is a
// variable so tests can shorten it.
var nativeKeysBudget = 2 * time.Second

// Native key connections are API keys configured in config.yaml for the Codex
// or Claude protocol. They have no credential file and no quota to read, so
// they are listed as unsupported rows in contract v2 only.
//
// The management replies can contain the raw api-key, base URL and header
// values. These types deliberately have no field for any of them, so the
// plugin never decodes or keeps that material and never publishes or logs it.

// nativeKeyName accepts a string or a number: the host allows a numeric group
// name and it is published as its text.
type nativeKeyName string

func (n *nativeKeyName) UnmarshalJSON(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		*n = ""
		return nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		*n = nativeKeyName(text)
		return nil
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err == nil {
		*n = nativeKeyName(number.String())
		return nil
	}
	return fmt.Errorf("invalid native key name")
}

// nativeKeyGroup is one v8 group. Only the fields the usage row needs are
// decoded; the raw key, base URL and headers are left out on purpose.
type nativeKeyGroup struct {
	Name           nativeKeyName     `json:"name"`
	ExcludedModels *[]string         `json:"excluded-models"`
	Keys           []json.RawMessage `json:"keys"`
}

// nativeKeyEntry is one key. v8 spells the index auth_index, while the older
// management API uses auth-index; both are accepted.
type nativeKeyEntry struct {
	AuthIndex      string    `json:"auth_index"`
	AuthIndexAlt   string    `json:"auth-index"`
	ExcludedModels *[]string `json:"excluded-models"`
}

// fetchNativeKeys reads the native Codex and Claude key lists, each with its
// own deadline of half nativeKeysBudget. Any failure leaves the rows missing;
// it never fails the document.
func fetchNativeKeys(parent context.Context, cfg pluginConfig, seen map[string]bool) []usageAccount {
	key := cfg.managementKey()
	if key == "" {
		return nil
	}
	if strings.HasSuffix(cfg.advanced.ManagementURL, "/v8/management") {
		return fetchNativeKeysV8(parent, cfg, key, seen)
	}
	return fetchNativeKeysV0(parent, cfg, key, seen)
}

func fetchNativeKeysV8(parent context.Context, cfg pluginConfig, key string, seen map[string]bool) []usageAccount {
	var rows []usageAccount
	for _, list := range []struct{ path, provider string }{{
		"codex", "codex-api-key",
	}, {
		"claude", "claude-api-key",
	}} {
		ctx, cancel := context.WithTimeout(parent, nativeKeysBudget/2)
		rows = append(rows, fetchNativeKeyListV8(ctx, cfg, key, list.path, list.provider, seen)...)
		cancel()
	}
	return rows
}

func fetchNativeKeyListV8(ctx context.Context, cfg pluginConfig, key, path, provider string, seen map[string]bool) []usageAccount {
	var raw json.RawMessage
	if err := getJSON(ctx, cfg.advanced.ManagementURL+"/config/api-keys/"+path, key, &raw); err != nil {
		return nil
	}
	var groups []json.RawMessage
	if err := json.Unmarshal(raw, &groups); err != nil {
		return nil
	}
	var rows []usageAccount
	for _, groupRaw := range groups {
		var group nativeKeyGroup
		if err := json.Unmarshal(groupRaw, &group); err != nil {
			continue
		}
		name := strings.TrimSpace(string(group.Name))
		if name == "" {
			name = provider
		}
		for i, keyRaw := range group.Keys {
			var entry nativeKeyEntry
			if err := json.Unmarshal(keyRaw, &entry); err != nil {
				continue
			}
			authIndex := strings.TrimSpace(firstNonEmpty(entry.AuthIndex, entry.AuthIndexAlt))
			if authIndex == "" || seen[authIndex] {
				continue
			}
			seen[authIndex] = true
			excluded := group.ExcludedModels
			if entry.ExcludedModels != nil {
				excluded = entry.ExcludedModels
			}
			label := nativeKeyLabel(name, i, len(group.Keys))
			rows = append(rows, nativeKeyRow(provider, authIndex, label, excludesAll(excluded)))
		}
	}
	return rows
}

func fetchNativeKeysV0(parent context.Context, cfg pluginConfig, key string, seen map[string]bool) []usageAccount {
	var rows []usageAccount
	for _, provider := range []string{"codex-api-key", "claude-api-key"} {
		ctx, cancel := context.WithTimeout(parent, nativeKeysBudget/2)
		rows = append(rows, fetchNativeKeyListV0(ctx, cfg, key, provider, seen)...)
		cancel()
	}
	return rows
}

func fetchNativeKeyListV0(ctx context.Context, cfg pluginConfig, key, provider string, seen map[string]bool) []usageAccount {
	var raw json.RawMessage
	if err := getJSON(ctx, cfg.advanced.ManagementURL+"/"+provider, key, &raw); err != nil {
		return nil
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	listRaw, ok := payload[provider]
	if !ok {
		return nil
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(listRaw, &entries); err != nil {
		return nil
	}
	var rows []usageAccount
	for _, entryRaw := range entries {
		var entry struct {
			AuthIndex      string        `json:"auth-index"`
			AuthIndexAlt   string        `json:"auth_index"`
			Prefix         nativeKeyName `json:"prefix"`
			ExcludedModels *[]string     `json:"excluded-models"`
		}
		if err := json.Unmarshal(entryRaw, &entry); err != nil {
			continue
		}
		authIndex := strings.TrimSpace(firstNonEmpty(entry.AuthIndex, entry.AuthIndexAlt))
		if authIndex == "" || seen[authIndex] {
			continue
		}
		seen[authIndex] = true
		name := strings.TrimSpace(string(entry.Prefix))
		if name == "" {
			name = provider
		}
		label := nativeKeyLabel(name, 0, 1)
		rows = append(rows, nativeKeyRow(provider, authIndex, label, excludesAll(entry.ExcludedModels)))
	}
	return rows
}

// nativeKeyLabel names one row. A group with several keys gets a name#N
// suffix; an email-shaped name is masked like any other account identifier.
func nativeKeyLabel(name string, index, total int) string {
	if strings.Contains(name, "@") {
		name = maskEmail(name)
	}
	if total > 1 {
		return fmt.Sprintf("%s#%d", name, index+1)
	}
	return name
}

// excludesAll reports whether the host's disable pattern is present. The host
// disables a native key by adding "*" to its effective excluded-models.
func excludesAll(models *[]string) bool {
	if models == nil {
		return false
	}
	for _, model := range *models {
		if strings.TrimSpace(model) == "*" {
			return true
		}
	}
	return false
}

func nativeKeyRow(provider, authIndex, label string, disabled bool) usageAccount {
	status := "active"
	if disabled {
		status = "disabled"
	}
	return usageAccount{
		Provider:  provider,
		Account:   label,
		AuthIndex: authIndex,
		Label:     label,
		Status:    status,
		Disabled:  disabled,
		Supported: false,
		Groups:    []quotaGroup{},
	}
}
