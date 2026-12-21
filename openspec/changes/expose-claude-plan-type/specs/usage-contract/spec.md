# Spec Delta

## ADDED Requirements

### Requirement: Claude plan metadata is optional and v2-only

For a Claude account, contract v2 MAY include `planType`. The bridge SHALL map
`rate_limit_tier=default_claude_max_20x` to `max20x`,
`rate_limit_tier=default_claude_max_5x` to `max5x`, and
`organization_type=claude_pro` to `pro` when neither Max tier matches. Unknown,
missing or malformed metadata SHALL omit the field. This change adds
`planType` for Claude accounts and does not add it for other providers.

#### Scenario: Claude plan mapping

- **WHEN** a Claude auth file contains one of the supported tier or
  organization values
- **THEN** the matching v2 account carries `planType` with the mapped value

#### Scenario: Other or unknown metadata

- **WHEN** a Claude auth file has unknown values or no plan fields
- **THEN** its v2 account has no `planType`

### Requirement: Contract v1 remains unchanged

The contract v1 usage bytes SHALL be returned without `planType` and SHALL not
contain downloaded credential content.

#### Scenario: v1 compatibility

- **WHEN** the same refresh is requested as contract v1 and contract v2
- **THEN** the v1 bytes have no `planType` and no token text

### Requirement: Plan lookup is bounded and cached safely

The bridge SHALL read only `organization_type` and `rate_limit_tier` from a
JSON object downloaded through the authenticated management API. Each read
SHALL be limited to 1 MiB and three seconds. A successful entry SHALL be reused
for up to six hours while `last_refresh` is unchanged. A failed entry SHALL be
retried after ten minutes. A failed refresh with an unchanged marker SHALL keep
a previously known plan. Cancellation of the build context SHALL not write an
entry, and entries for names absent from the current auth-files list SHALL be
pruned.

#### Scenario: Failed optional lookup

- **WHEN** a download returns an error, malformed JSON or an oversized body
- **THEN** usage still builds and no plan field is emitted
