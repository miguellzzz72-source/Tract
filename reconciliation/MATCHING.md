# Reconciliation matching

Call `reconciliation.Match` with unique IDs on each side, amounts in the
same minor units and a valid positive precision on each record. The function
returns proposals. Persistence and operator decisions belong to the caller.

## Where to change a rule

- `match.go` defines the public contract, defaults and full scoring strategy.
- `match_pipeline.go` orders private input slices, partitions candidates by
  ledger and currency, manages assignments and explains winners. A blank
  ledger means the default ledger. Scope comparison ignores case and outer
  whitespace. Keep the same scope for sibling evidence in `match_features.go`.
- `match_scoring.go` ranks single pairs and builds signals. If point values
  or gates change, check the compact scoring path in `match_fast_index.go`
  and the upper bound in `canUseFastMatch`.
- `match_settle.go` accepts pairs without a reference when nothing else could be the pair:
  the same amount on both sides, the same number of rows, on the same day or up to three
  days later. Rows that name different orders never settle. `RequireReference`, or an
  `AutoScore` above 85, turns it off.
- `match_groups.go` searches settlement sums. A reference-backed group can
  replace a weaker single. Unreferenced sums wait until singles are settled.
- `match_fast.go` handles thresholds that require reference evidence for
  automatic matches. Its index stores four-byte windows of normalized
  references up to 64 bytes. Every substring of at least four bytes contains
  its rarest indexed window. The index may return extra candidates, so always
  verify with `referenceEvidence`. Short exact references use the exact map.
  Longer candidates are scanned separately.

## Verification

Run from the repository root.

```sh
go test ./reconciliation -count=1
go vet ./reconciliation
go test ./reconciliation -run '^$' -bench BenchmarkMatchPipeline -benchmem -benchtime=400ms -count=3
```

Compare medians on the same machine. The benchmark uses 1,000 equal amounts
with distinct matching references, padded to 8 or 32 characters. It measures
in-memory matching and allocated bytes per operation. Database latency,
file parsing, peak memory and workloads with many unresolved ties require
separate measurements.
