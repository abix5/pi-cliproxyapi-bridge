# Design

## Context

The existing usage refresh reads credential files from `/auth-files` and reads
provider quota for supported credential providers. Native API key connections
live in the host configuration and are exposed through management endpoints
that also include the raw key, base URL and headers. Contract v1 returns the
cached base bytes directly; contract v2 shapes a decoded copy and attaches
v2-only data.

## Decisions

1. Detect the management API version from the configured URL: a suffix of
   `/v8/management` uses `GET /config/api-keys/codex` and
   `GET /config/api-keys/claude` (a list of groups with `name`, group
   `excluded-models` and `keys`); any other URL uses `GET /codex-api-key` and
   `GET /claude-api-key` (an object with a flat list that carries `prefix`).
   The v8 paths are used only when the configured management URL ends with
   `/v8/management`; this change does not migrate the other management calls.
   Both index spellings, `auth_index` and `auth-index`, are accepted.
2. Decode every group and every key as its own JSON value so one malformed
   entry never drops the others. A numeric group name is decoded as its text.
   The decode types have no key, base URL or header field, so that material is
   never decoded, kept, logged or published.
3. Build one row per native key: provider `codex-api-key` or `claude-api-key`,
   account and label from the group name (or prefix, falling back to the
   provider name), masked only when it contains `@`, with `name#1`,
   `name#2` when a group has several keys. Skip entries with no auth index,
   one a credential file already uses, or a repeated auth index. A key is disabled when its effective
   `excluded-models` (key value before group value) contains `*`.
4. Keep the rows in an unexported metadata field of the document and attach
   them, and their provider names in `unsupportedProviders`, only while shaping
   contract v2. Append them after `attachRouting` and after model and token
   snapshots, so the v2-only routing, priority, weight, plan and token data of
   the existing rows is unchanged and the new rows carry none of it.
5. Run the reads sequentially after all base quota reads, giving each list its
   own deadline of half of a two-second native-key budget (one second each, a
   package variable for tests) from the parent context. Add the total budget to
   the route timeout. A 404, timeout or bad reply omits only that list's rows.

## Verification

The implementation is covered by v8 and v0 shape, group and key naming,
disabled inheritance, duplicate and missing auth indexes, malformed group and
key, one-list 404, per-list hanging deadline, v1 byte identity, v2 routing identity,
`unsupportedProviders`, no provider call and no leaked raw material tests.
Verification uses `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...`,
`go test -race -count=1 ./...` and `git diff --check`.
