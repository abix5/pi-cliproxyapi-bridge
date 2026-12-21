# Proposal

## Why

The Pi quota panel can show per-account quota for Codex, but the usage API cannot distinguish individual subscription tiers. Upstream PR #14 exposes the tier already reported by the pinned CLIProxyAPI host, without depending on deferred PR #11.

## What Changes

- Adopt [abix5/pi-cliproxyapi-bridge #14](https://github.com/abix5/pi-cliproxyapi-bridge/pull/14) as a standalone change, preserving its original commits.
- Add optional `accounts[].planType` to `/usage` contract v2 for Codex accounts only. The only possible values are `plus`, `prolite`, `pro`, and `promax`.
- Omit unknown or unusable values without affecting quota retrieval. Keep all other token metadata private, and keep each plan with the account row and cache refresh that produced it.
- Keep default and explicit v1 bodies byte-compatible. Leave quota, routing, priorities, weights, eligibility, and upstream request counts unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `quota-pace`: Add a requirement for optional Codex subscription metadata on usage v2 alongside the existing quota and routing data. Existing requirements remain unchanged.

## Impact

`upstream.go`, `quota.go`, and `main.go` carry the field from the existing management response through usage assembly and v2 rendering. `routing_test.go` and `README.md` cover the behavior and public contract. No host dependency, ABI, configuration, client, or deployment changes are part of this proposal.
