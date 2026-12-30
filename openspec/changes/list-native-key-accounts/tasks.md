# Tasks

- [x] Read native Codex and Claude key lists for both management API versions
  with per-entry decoding and no key material fields.
- [x] Build rows with separate provider names, group or prefix labels, key
  numbering, duplicate and missing auth index skips and disabled detection.
- [x] Attach rows and `unsupportedProviders` only in contract v2, after routing
  and index-based shaping, with no quota or provider request.
- [x] Run the reads sequentially after the base quota reads with a one-second
  deadline per list within a two-second budget and add it to the route timeout.
- [x] Add v8 and v0, naming, disabled, malformed, 404, timeout, v1/v2 identity,
  routing, unsupportedProviders, no provider call and no leak tests.
- [x] Document the native key rows and the `unsupportedProviders` note.
- [x] Run the full verification checks and commit the change.
