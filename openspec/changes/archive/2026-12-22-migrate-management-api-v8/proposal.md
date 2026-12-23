# Proposal

## Why

CLIProxyAPI retires its built-in Management API under `/v0/management` on 2027-01-01 00:00 UTC and directs clients to `/v8/management`. Every bridge request is authorized against the management `api-keys` list, so after that cutoff every resource route would fail closed with `503` and Pi would lose quota and the model catalogue. Plugin resource paths are unaffected, so only the bridge's own upstream calls must move.

## What Changes

- Move every CLIProxyAPI management call to its `/v8/management` equivalent, with no `/v0/management` fallback: `api-keys`, `routing/strategy`, `auth-files`, `api-call`, and `latest-version`.
- Read the two v8 configuration responses whose shape changed: `api-keys` is now a raw JSON array and `routing/strategy` a raw JSON string.
- **BREAKING** (operators only): change the default `management_url` to `http://127.0.0.1:8317/v8/management`. An explicitly configured `/v0/management` value is not rewritten and stops working at the upstream cutoff; the README documents the manual edit. The proxy base URL is derived by stripping only `/v8/management`.
- Bump the plugin to 0.12.0.
- Rename the Codex tier requirement's source record from management `auth-files` to management `credentials`, matching the v8 endpoint. The data and behavior are unchanged.
- Out of scope: CPA Manager Plus endpoints (its own `/v0/management/model-prices` route is unaffected), host callbacks such as `host.auth.list`, and plugin resource routes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `quota-pace`: The Codex subscription tier requirement names its source as the management `credentials` record instead of `auth-files`. No behavior changes.

## Impact

`upstream.go` and `config.go` change endpoint paths, the two response shapes, the default `management_url`, and base URL derivation. Test fake servers in `pace_test.go`, `quota_test.go`, `routing_test.go`, `routing_generation_test.go`, and `weekly_usage_test.go` move to v8 paths and reject v0. `README.md` and `registry.json` carry the default change, upgrade note, and version. Pi-facing resource routes and contract v1/v2 bodies are unchanged. The production host must serve `/v8/management`, which every host that loads this v8 SDK plugin does (available since CLIProxyAPI v8.0.0); 0.12.0 must be deployed before 2027-01-01.
