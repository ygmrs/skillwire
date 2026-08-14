# Domain model

## Capability identity

A repository capability is identified by:

```text
capability + component + environment
```

The v0.1 vocabulary is:

```text
deps.install
test.all
test.focused
lint
typecheck
build
```

Environments are `local` and `ci`.

## Resolution status

- `resolved` — one candidate was selected with authority and provenance.
- `ambiguous` — evidence supports multiple equally authoritative candidates after scope filtering.
- `unsupported` — the repository does not expose enough supported evidence for the tuple.

Ambiguity and unsupported capability are domain outcomes, not generic runtime errors.

## Verification status

- `unverified`
- `verified`
- `failed`
- `stale`

Verification is independent of authority. An explicit override remains unverified until executed. A verified command becomes stale when its selected resolution or provenance evidence changes.

## Authority precedence

Implemented precedence:

1. explicit project override;
2. active CI workflow;
3. checked-in task runner or wrapper;
4. package or build configuration;
5. documentation;
6. convention;
7. heuristic.

Equal-authority distinct candidates produce `ambiguous`.

## Commands

A command is an executable plus an argument array. General shell strings are not a domain type. This allows direct process execution and prevents compound shell snippets from silently becoming executable capability candidates.
