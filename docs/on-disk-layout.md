# On-disk layout

`skillwire init` creates a repository-local `.skillwire/` directory.

```text
.skillwire/
├── skillwire.yaml
├── overrides.yaml
├── capabilities.lock.json
├── profiles.lock.json
├── runs/
└── cache/
```

## Commit these

### `skillwire.yaml`

Human-maintained project configuration. It contains the default environment and `check.failOn` policy.

### `overrides.yaml`

Human-maintained explicit capability corrections. Commands remain executable plus argument arrays in the domain model and are serialized as structured YAML fields.

### `capabilities.lock.json`

Generated, reviewable capability state. This is the artifact `skillwire check` compares with current repository evidence. The on-disk lock is normalized and component-grouped: common working directories/evidence are stored once, unsupported tuples are recomputed, and resolved candidate diagnostics remain transient. Legacy array-form locks are still accepted and migrate on refresh.

### `profiles.lock.json`

Enabled Agent Skills profile targets, skill fingerprints, compatibility state, and tracked static-export fingerprints.

### Repository-native static exports

`skillwire export --target ... --write` installs tracked instructions where each supported consumer reads them automatically: `CLAUDE.md`, `.cursor/rules/skillwire.mdc`, or `AGENTS.md`. Claude/AGENTS output uses a managed block so existing user-authored text is preserved. These files live outside `.skillwire/`; their generated fingerprints remain tracked in `profiles.lock.json` and are checked for drift.

## Ignore these

### `runs/`

Local verification results including captured stdout/stderr. Files are mode `0600` where supported.

### `cache/`

Reserved for local analysis caches.

`.skillwire/.gitignore` ignores `runs/` and `cache/`.

## Lifecycle

```text
init      create config + initial locks
inspect   analyze only; no writes
refresh   re-resolve and update capabilities.lock.json; no execution
check     reconstruct current state and compare; no execution by default
```
