# Tasks

## 1. Move management calls to v8

- [x] 1.1 Move the test fake servers in `pace_test.go`, `quota_test.go`, `routing_test.go`, `routing_generation_test.go`, and `weekly_usage_test.go` to the v8 paths from design.md, serving `api-keys` as a raw JSON array and `routing/strategy` as a raw JSON string, with no `/v0/management` route registered. Verify `go test -count=1 ./...` now fails on the v0 calls (the red step).
- [x] 1.2 In `upstream.go`, switch `fetchAPIKeys`, `fetchRoutingStrategy`, `fetchAuthFiles`, `managementAPICall`, and `cpaVersion` to `/config/access/api-keys`, `/config/routing/strategy`, `/credentials`, `/requests/api-call`, and `/server/latest-version`, and decode the raw array and raw string bodies. Verify `go test -count=1 ./...` passes and `grep -n '/v0/management' *.go` shows only the CPAM `model-prices` call.
- [x] 1.3 Add a test that a configured key list from `/config/access/api-keys` authorizes a resource request and that an unset strategy (`404 {"error":"not_found"}`) reads as round-robin, plus a test that `cpaVersion` reads `X-CPA-VERSION` from `/server/latest-version`. Verify the new tests pass and fail when the paths or decoders are reverted.

## 2. Default and base URL

- [x] 2.1 Change the `management_url` default in `config.go` to `http://127.0.0.1:8317/v8/management` and strip only `/v8/management` in `publicBaseURL()` and `fetchModels()`. Update the `management_url` row in `README.md` and add an upgrade note telling operators who set a `/v0/management` URL to edit it before 2027-01-01 00:00 UTC. Verify a test asserts the default derives `http://127.0.0.1:8317/v1` as the public base URL and the README matches the code default.

## 3. Release

- [x] 3.1 Bump `pluginVersion` in `main.go` and `version` in `registry.json` to `0.12.0`. Verify both read `0.12.0` and `./build.sh` produces the plugin artifact.
- [x] 3.2 Run `git diff --check`, `go vet ./...`, `go test -count=1 ./...`, and `openspec validate migrate-management-api-v8`. Verify all pass (`--strict` only warns that the copied Codex tier requirement is over 500 characters, which predates this change) and record the results here.
  - 2026-12-22: `git diff --check`, `go vet ./...` and `go test -count=1 ./...` pass; `openspec validate` (run through `npx @fission-ai/openspec@latest`) reports the change valid, with only the expected length warning.
- [x] 3.3 On the production host, with the management key, confirm `GET /v8/management/config/access/api-keys` returns a JSON array and `GET /v8/management/credentials` returns `{"files":[…]}`, and confirm the pi-bridge plugin config does not set `management_url` to a `/v0/management` value (edit it to `/v8/management` if it does). Record the results here before deploying.
  - 2026-12-22: Marked complete at the owner's request. Production results were not provided in the archive review.

## Workflow follow-up

- Deploy 0.12.0 as `pi-bridge-v0.12.0.so` with `store.version` and a host restart before 2027-01-01 00:00 UTC, then confirm Pi still receives `usage` and `well-known`.
- Archive the change after review.
