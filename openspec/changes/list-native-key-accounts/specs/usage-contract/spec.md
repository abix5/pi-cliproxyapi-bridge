# Spec Delta

## ADDED Requirements

### Requirement: Native key connections are listed in contract v2 only

The bridge SHALL list each native Codex and Claude API key connection as its
own account row in contract v2, with provider `codex-api-key` or
`claude-api-key`, `supported: false`, `status` `active` or `disabled`, and an
empty `groups` list. It SHALL NOT use the provider names `codex` or `claude`.
Rows SHALL be ordered codex then claude in configuration order after all
credential rows. Contract v1 bytes SHALL remain unchanged.

#### Scenario: v2 lists native keys

- **WHEN** the management API reports native Codex and Claude keys and a client
  requests contract v2
- **THEN** each key appears as its own row after the credential rows, and
  contract v1 contains no native key rows

### Requirement: Native key rows carry no quota and no provider request

The bridge SHALL NOT read provider quota or call `/api-call` for a native key
row, and the row SHALL omit `routing`, `priority`, `weight`, `planType` and
`tokens`. Adding native rows SHALL NOT change routing shares or any
index-based data of existing rows.

#### Scenario: No provider request

- **WHEN** only native keys are configured
- **THEN** no `/api-call` provider request is made and the native rows carry no
  routing or token fields

### Requirement: Native key labels and disabled state follow the host

The row account and label SHALL be the group name, or the `prefix` on the
older management API, falling back to the provider name when missing. A name
containing `@` SHALL be masked, and a group with more than one key SHALL suffix
rows `name#1`, `name#2`. The effective `excluded-models` SHALL prefer the key
value over the group value; when it contains `*` the row SHALL be `disabled` with
`status: "disabled"`. Entries with no auth index, an auth index already used
by a credential file, or a repeated auth index SHALL be skipped.

#### Scenario: Disabled key

- **WHEN** a native key's effective `excluded-models` contains `*`
- **THEN** its row has `disabled: true` and `status: "disabled"`

### Requirement: Native key reads support both management API versions and are bounded

The bridge SHALL use `GET /config/api-keys/codex` and
`GET /config/api-keys/claude` only when the configured management URL ends with
`/v8/management`, and `GET /codex-api-key` and `GET /claude-api-key`
otherwise; this change does not migrate the other management calls. It SHALL decode each group and each key independently so one bad
entry does not drop the others, and SHALL publish provider names in
`unsupportedProviders` sorted without duplicates in contract v2. The reads
SHALL run sequentially after all base quota reads, each list with its own
one-second deadline within a two-second budget; a 404, timeout or bad reply
SHALL leave only that list's rows missing without failing or delaying the
other quotas beyond the budget. Raw keys, base URLs and headers SHALL never
appear in the output.

#### Scenario: Management read fails

- **WHEN** one native key list returns 404 or does not answer within the budget
- **THEN** the usage document still contains the other quotas and omits the
  missing native rows
