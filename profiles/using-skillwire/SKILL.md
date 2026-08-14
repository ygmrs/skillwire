---
name: using-skillwire
description: Use SkillWire repository capabilities instead of guessing project commands.
---

# Using SkillWire

When an engineering workflow needs to install dependencies, run tests, lint,
type-check, or build a component, prefer the repository capability resolved by
SkillWire.

1. Identify the affected repository component.
2. Query `resolve_capability` through the SkillWire MCP server when available.
3. Use `explain_capability` when the result is ambiguous or when provenance matters.
4. Do not invent a replacement command for an ambiguous, unsupported, or stale capability.
5. Treat verification status separately from resolution: `unverified` means the command was resolved but has not been proven by SkillWire execution.

SkillWire's MCP surface is read-only in v0.1. It does not execute repository commands.
