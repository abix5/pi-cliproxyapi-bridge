# Tasks

## 1. Integrate Upstream PR #14

- [x] 1.1 After apply authorization, record the pre-integration base and integrate reviewed tip `801ab94b3c7b964efbb6baa7e227379db427f690` with a merge commit, not a squash, rebase or cherry-pick. Verify the tip is an ancestor with `git merge-base --is-ancestor 801ab94b3c7b964efbb6baa7e227379db427f690 HEAD` and compare the non-planning diff with the reviewed PR. Stop on conflicts or unexplained scope drift. Confirm the README and existing `TestUsageCodexPlanTypeIsV2Only` came with the patch and that neither #11 nor a host dependency change was included.
- [x] 1.2 Run `go test -count=1 -run '^TestUsageCodexPlanTypeIsV2Only$' ./...` and exercise any remaining delta scenarios with synthetic local fixtures. Check all four normalized plans, aliases and provider precedence, omission for unusable metadata, no private markers in responses or logs, and per-row isolation across repeated or missing indices and a reordered refresh. Compare default v1 → v2 → explicit v1 from one refresh against the same cached bytes and compare v1 against the recorded base using identical fixture input and clock. Verify a later refresh does not inherit plans, upstream request counts are unchanged, and v2 quota, priority, weight, eligibility and routing are unchanged aside from the added field and timestamps controlled for the comparison.

## 2. Verify Integrated Change

- [x] 2.1 Run `git diff --check`, `go vet ./...`, `go test -count=1 ./...`, and `go test -race -count=1 -run '^(TestUsageCodexPlanTypeIsV2Only|TestUsagePaceIsV2OnlyAndV1IsByteIdentical|TestUsageV2PublishesRoutingAndV1IsUnchanged|TestRoutingFollowsTheCacheGenerationOfItsBody|TestConcurrentUsageMissesShareOneBuild)$' ./...` on the integrated branch. Record the results and any fixture probes used for acceptance.
- [x] 2.2 Obtain independent review of the integrated diff and recorded evidence for ancestry, v1 compatibility, privacy, row and cache-generation isolation, and unchanged routing. Require a passing verdict with no critical or major findings and rerun affected checks after any corrections. Stop before archive, delivery or rollout pending separate authorization.

Independent review (GPT-6.3 Astra, `0d8e856`): PASS, no findings. Verified ancestry, v1 byte parity, v2 plan-only changes, privacy, row and cache-generation isolation, and unchanged upstream requests and routing. Post-review vet, uncached tests, race tests and diff checks passed. No live provider or rollout checks.
