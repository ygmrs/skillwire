# ADR 0002: Represent commands as structured argument vectors

- Status: Accepted
- Date: 2026-08-06

## Decision

Store commands as an executable plus argument array, never as an ordinary shell
string.

```json
{
  "executable": "uv",
  "arguments": ["run", "pytest"]
}
```

## Rationale

Structured commands improve cross-platform behavior, quoting correctness,
explainability, redaction, and resistance to shell-injection mistakes. A future
shell executor must be explicit and approval-gated.
