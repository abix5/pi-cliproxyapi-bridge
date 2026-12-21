# Design

## Context

The existing usage refresh already reads `/v0/management/auth-files` with the
management key and caches one base document per configuration generation. The
auth-files response includes each file's `name` and `last_refresh`. Contract v1
returns the cached bytes directly, while contract v2 shapes a decoded copy.

## Decisions

1. Use the existing management HTTP client and management key for one direct
   `GET /auth-files/download?name=...` per Claude file. A child context bounds
   each read to three seconds, and a 1 MiB limit rejects oversized bodies.
2. Decode only the two plan fields from a JSON object. Download failures are
   optional and never fail the usage document. Errors contain no credential
   name, URL or response data.
3. Keep only the mapped plan, its `last_refresh`, fetch time and failure bit in
   a mutex-protected per-generation cache. A known plan survives a failed
   refresh with the same marker. Removed names are pruned after each list.
4. Store plans by usage-row index in the cached metadata. Add `planType` only
   while shaping contract v2 rows whose provider is Claude.
5. Run Claude plan enrichment after all base quota reads with its own ten-second
   total budget. Each download retains its three-second child timeout, and
   budget expiry leaves the remaining rows without a plan.

## Verification

The implementation is covered by mapping, v1/v2, cache invalidation and age,
negative retry, failed refresh, cancellation, timeout, malformed response,
pruning, mixed-provider row-index, missing-key, non-JSON-name and enrichment
budget tests. Verification uses `gofmt -l .`, `go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...` and `git diff --check`.
