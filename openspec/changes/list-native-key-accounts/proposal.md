# Proposal

## Why

CLIProxyAPI also accepts native API key connections for the Codex and Claude
protocols, configured in `config.yaml` instead of credential files. The usage
document lists only credential files, so these connections are invisible to
clients.

## What Changes

- Read the native Codex and Claude API key lists from the management API,
  supporting both the `/v8/management` grouped reply and the older flat reply.
- List each native key as its own account row in contract v2 only, with the
  separate provider names `codex-api-key` and `claude-api-key`.
- Report no quota and make no provider request for these rows, and leave
  routing, priority, weight, plans and tokens off them.
- Mark a key disabled when the host's `*` excluded-models pattern is effective.
- Give each management read its own one-second deadline within a two-second
  budget after the base quota reads, so failures and timeouts only omit that
  list's rows.
- Preserve contract v1 bytes, routing shares and existing index-based data.

## Capabilities

### New Capabilities

- `usage-contract`: native Codex and Claude key connections listed in contract
  v2 usage.

### Modified Capabilities

None.

## Impact

The usage builder, v2 shaping, a new management read module, tests and README
change. No route, ABI, plugin version, deployment, quota calculation or
contract v1 bytes change.
