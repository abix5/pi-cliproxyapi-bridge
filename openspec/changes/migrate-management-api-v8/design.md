# Design

## Context

The bridge reaches CLIProxyAPI's Management API through five calls in `upstream.go`, all built as `advanced.ManagementURL + <suffix>`, and authenticated with the management key. `config.go` defaults `management_url` to `http://127.0.0.1:8317/v0/management`, and both `publicBaseURL()` and `fetchModels()` derive the proxy base by stripping that suffix. See proposal.md for why the paths must move.

Upstream registers the v8 routes in `internal/api/server_management_v8.go` (present since v8.0.0) behind the same `Middleware()` as v0, which sets `X-CPA-VERSION`. Three of the five calls use the same handlers as v0; the two configuration reads go through the generic `/config/<path>` handler, which returns the YAML node itself. Legacy top-level `api-keys` maps to `access.api-keys` in the v8 view (`internal/config/config_v8.go`).

| Bridge use | v0 (removed) | v8 | Response |
| --- | --- | --- | --- |
| caller authorization, model discovery key | `GET /api-keys` → `{"api-keys":[…]}` | `GET /config/access/api-keys` | raw JSON array of strings |
| routing strategy | `GET /routing/strategy` → `{"strategy":"…"}` | `GET /config/routing/strategy` | raw JSON string; `404 {"error":"not_found"}` when unset |
| account list | `GET /auth-files` | `GET /credentials` | unchanged `{"files":[…]}` (`ListAuthFiles`) |
| provider quota passthrough | `POST /api-call` | `POST /requests/api-call` | unchanged (`APICall`) |
| CPA version | `GET /latest-version`, `X-CPA-VERSION` header | `GET /server/latest-version` | unchanged header (`GetLatestVersion`) |

`/v1/models`, the CPAM endpoints, and the plugin's own resource routes are not management calls and do not change.

## Goals / Non-Goals

**Goals:** Swap paths and decode the two reshaped bodies, with no change to what the bridge does with the data, its caching, or its Pi-facing responses.

**Non-Goals:** Version probing, a v0 fallback, rewriting configured `management_url` values, replacing HTTP calls with host callbacks, or renaming internal types such as `authFile`.

## Decisions

1. **Hard cutover, no fallback.** The plugin is built against the CLIProxyAPI v8 SDK, so every host that can load it already serves `/v8/management`. A probe or retry-on-404 path would be dead code after 2027-01-01 and doubles the test surface.
2. **Change the default only.** `management_url` keeps its name and meaning (the management base including the version segment); only its default becomes `/v8/management`. Rewriting a configured `/v0/management` suffix at load time was rejected: the operator owns that value, and a silent rewrite hides a stale config. The README tells operators to edit it.
3. **Strip only `/v8/management` for the proxy base.** A stale v0 value already breaks every management call, so keeping the derived client URL alive for it buys nothing and adds a second code path.
4. **Decode the raw v8 bodies in place.** `fetchAPIKeys` decodes `[]string` directly and `fetchRoutingStrategy` decodes a JSON string, both through the existing `getJSON`. Any strategy read failure, including the unset `404`, still reads as round-robin through `normalizeRoutingStrategy`, which already accepts `weighted-round-robin`.
5. **Fake servers reject v0.** Test fixtures register only v8 paths, so a leftover v0 call hits the mux's `404` and fails the test instead of passing silently.

## Risks / Trade-offs

- [An operator-configured `/v0/management` URL breaks at the upstream cutoff] → README upgrade note; the production host's `config.yaml` is checked before deploy.
- [A misread raw body for `api-keys` makes every resource route fail closed with `503`] → tests cover the raw array and the raw strategy string, and the pre-deploy smoke check reads both endpoints on the live host.
- [Upstream changes v8 shapes again] → the bridge targets one documented contract; the endpoint table above is the place to update.

## Migration Plan

Before deploy, confirm the production host answers `GET /v8/management/config/access/api-keys` and `GET /v8/management/credentials` with the management key, and that its plugin config does not override `management_url` with a `/v0/management` value. Deploy 0.12.0 as a versioned `pi-bridge-v0.12.0.so` with `store.version` and a host restart before 2027-01-01 00:00 UTC. Rollback restores the 0.11.0 artifact and version pointer, which keeps working only until the upstream cutoff.
