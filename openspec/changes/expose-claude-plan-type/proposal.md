# Proposal

## Why

Claude usage rows do not show the subscription tier available in the
CLIProxyAPI credential. Clients can show quota windows, but cannot distinguish
Pro from Max subscriptions without reading credential data themselves.

## What Changes

- Download each Claude auth file through the authenticated management API and
  read only `organization_type` and `rate_limit_tier`.
- Map Pro, Max 5x and Max 20x metadata to `planType` in contract v2.
- Cache the mapped value per auth-file name with refresh-marker invalidation,
  bounded age, negative retry caching and a fresh cache per config generation.
- Add `planType` for Claude accounts only in this change. Other providers do
  not receive it here.
- Preserve contract v1 bytes and routing, quota and weighting behavior.

## Capabilities

### New Capabilities

- `usage-contract`: optional Claude subscription metadata in contract v2 usage.

### Modified Capabilities

None.

## Impact

The usage builder, v2 shaping, management HTTP reads, tests and README change.
No route, ABI, plugin version, deployment or provider quota calculation
changes.
