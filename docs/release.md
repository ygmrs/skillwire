# v0.1 release readiness

SkillWire v0.1 release validation is intentionally split into source/product validation and empirical public benchmark evidence.

## Source/product release gate

Run from a clean checkout:

```bash
make check
make test-race
make build
make cross-build
```

The cross-build target covers Linux, macOS, and Windows on both amd64 and arm64 and mirrors `.goreleaser.yml`.

## Benchmark evidence gate

The canonical evidence inputs are:

- `benchmark/public-repositories.json` — 20 exact-SHA Tier 1 repositories with reviewed expectations;
- `benchmark/public-repositories.review.md` — human review record;
- `benchmark/public-execution-subset.json` — smaller explicit Tier 2 subset;
- `schemas/benchmark-manifest.schema.json` and `schemas/benchmark-result.schema.json` — machine-readable contracts.

Dispatch `.github/workflows/benchmark.yml` from the exact SkillWire release commit. Preserve the resulting workflow URL and artifacts. Do not hand-edit raw JSON or publish empirical percentages from fixtures/local substitutes.

## Release artifact gate

Before publishing a source archive:

1. remove `bin/`, `dist/`, `.skillwire/`, temporary files, and local benchmark checkouts;
2. confirm the archive contains the exact committed manifests, schemas, docs, and workflows;
3. extract the archive into a fresh directory and rerun `make check` and `make cross-build`;
4. record the archive SHA-256 alongside the release.
