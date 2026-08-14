# Contributing to SkillWire

Thank you for improving SkillWire.

## Development requirements

- Go 1.23 or newer
- Git
- `make` for the convenience targets

The MVP core must remain pure Go and build with `CGO_ENABLED=0`.

## Workflow

```bash
git clone https://github.com/ygmrs/skillwire.git
cd skillwire
make check
make build
```

Before opening a pull request:

1. Add or update fixture repositories under `testdata/`.
2. Add table-driven tests for domain behavior.
3. Update golden files only for intentional output changes.
4. Run `make check`.
5. Run `make cross-build` when changing platform-sensitive code.
6. Add an ADR for material architectural changes.

## Design rules

- Do not convert ambiguous evidence into a selected command.
- Keep resolution, authority, and verification separate.
- Store commands as structured argument arrays.
- External adapters may enhance core support but may not be required for a
  capability advertised as core.
- Avoid `cgo` and native Go plugins in the MVP.
- Keep committed lock files deterministic and reviewable.
