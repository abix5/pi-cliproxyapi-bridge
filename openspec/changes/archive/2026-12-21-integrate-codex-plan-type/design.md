# Design

## Context

The pinned CLIProxyAPI v8.1.8 host already emits a decoded Codex `id_token` object in `/v0/management/auth-files`, including `plan_type` when available. The bridge reads this list once per usage refresh. Its cache already publishes serialized base bytes and out-of-band `usageMetadata` together; v1 returns the bytes directly and v2 enriches a freshly decoded document.

## Goals / Non-Goals

- **Goals:** Integrate the reviewed patch with its ancestry intact and use the existing management response, cache, and v2 rendering boundary for display-only metadata.
- **Non-goals:** Interpret opaque JWTs, infer tiers from quota, change routing or quota behavior, or integrate #11. No unification refactor is needed for #14.

## Decisions

1. **Merge the reviewed tip, do not replay it.** The local #14 tip `801ab94b3c7b964efbb6baa7e227379db427f690` descends through `f15fe672c6650ba8c1a6d3f52733222f3b7eb77c` from `f0ecdad45cf78707e2dcd901611368018f4c9c74`. In apply, integrate the original commits via a merge commit and verify ancestry through delivery. A squash, rebase or cherry-pick would lose the reviewed commit identities. If the branch or scope has drifted or the merge conflicts, stop and report rather than rewriting the patch.
2. **Decode only the allowlisted string.** Use #14's `authPlan` decoder in `upstream.go` for the one `id_token` JSON field of `authFile`. Null, opaque strings, unexpected JSON types, missing values, and unrecognized plans become unset without a per-row decode error. An invalid outer management document still fails as before. Unlike carrying raw claims or parsing a JWT, this leaves no raw token or private claim to cache or render. If #11 is resumed later, extend the same `id_token` decoder for any approved additional fields; do not add a competing field or second decoder.
3. **Pair plans with base rows inside the same refresh.** `buildUsage` records the plan in `usageMetadata` by output row position, after normalizing `provider` and using `type` only when that is empty. The plan map and base bytes are published together through `getOrBuildWithMeta`. Using `authIndex` or a separate cache would allow cross-row or cross-refresh attribution. Do not change routing's existing inputs or keys.
4. **Attach only at v2 render time.** `shapeForContract` leaves the v1 passthrough alone and assigns the `omitempty` field only on Codex rows of the fresh v2 document. Do not write plans into base serialization, add management calls, or change any other v2 enrichment.

## Risks / Trade-offs

- Row positions rely on preserving the base account order through v2 enrichment. Cover reorder on refresh and rows with repeated or missing indices; never key this metadata by credential index.
- Metadata can be absent or have an unfamiliar shape on an otherwise working host. Omit it rather than guess or expose raw values; use synthetic private markers in checks.
- A consumer expecting a tier on every account must handle absence. The field is display-only and does not change the consumption contract of existing fields.

## Migration Plan

No schema or client migration is required. This change does not authorize release or rollout. If separately released, use the normal versioned plugin deployment and restore the previous plugin artifact and version pointer for rollback.
