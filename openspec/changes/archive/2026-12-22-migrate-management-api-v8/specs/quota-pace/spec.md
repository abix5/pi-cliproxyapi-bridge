# Spec Delta

## MODIFIED Requirements

### Requirement: Usage v2 optionally reports the Codex subscription tier

For an account resolved to Codex by the existing provider rules, `/usage` contract v2 SHALL return `accounts[].planType` when that row's existing management `credentials` record contains an `id_token` object with a string `plan_type` that, after trimming and lowercasing, is `plus`, `prolite`, `pro`, or `promax`. The bridge SHALL omit the field for all other accounts or values. Unusable token metadata inside an otherwise valid response SHALL NOT fail the refresh or another account's quota read. The bridge SHALL NOT disclose raw tokens, unrecognized plan values, or any other `id_token` data in usage responses or logs. The plan SHALL come from the same account row and refresh as the response, even when auth indices are missing or duplicated. It SHALL NOT change upstream requests, quota data, account priority, weights, eligibility, or routing. For identical base inputs, including the clock, successful default and explicit v1 bodies SHALL be byte-identical to those without this change.

#### Scenario: An individual Codex subscription has a known tier

- **WHEN** a Codex row's `id_token.plan_type` contains any of the four supported tier identifiers, including mixed case or surrounding whitespace
- **THEN** v2 returns its normalized identifier only on that row, with the same quota and routing as without the metadata

#### Scenario: Existing provider selection determines whether to expose the plan

- **WHEN** `provider` resolves to Codex via `codex`, `openai`, or `chatgpt`, or an empty normalized `provider` falls back to one of those values in `type`
- **THEN** the row is eligible for `planType`; a non-Codex `provider` is not overridden by a Codex `type`

#### Scenario: Unusable or private metadata stays out of usage

- **WHEN** a row has an unknown plan, absent or null metadata, an opaque token string, or another unexpected JSON type, and another Codex row has a recognized plan and extra private claims
- **THEN** the first row omits `planType` without disrupting quota reads, the second exposes only its normalized plan, and neither response contract exposes any raw token, unrecognized plan value, or private claim

#### Scenario: Missing and duplicate indices do not share plans across rows or refreshes

- **WHEN** different account rows have missing or repeated auth indices and different plans, and the next refresh reorders the rows and drops some of their plan metadata
- **THEN** v2 reports only the plan read for each row in the document's own refresh and does not carry forward missing plans, including for concurrent callers sharing a refresh

#### Scenario: V2 never mutates the v1 body

- **WHEN** default v1, v2, and explicit v1 are served in that order from a shared refresh with a recognized plan
- **THEN** both v1 bodies equal the same cached base bytes and the pre-change v1 bytes for identical inputs; only v2 includes `planType`, with no additional upstream calls for the field
