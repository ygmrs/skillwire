# ADR 0001: Use Go for the SkillWire core

- Status: Accepted
- Date: 2026-08-06

## Context

SkillWire must operate independently of the target repository's Python or Node
runtime. Its central loop is repository inspection, structured command
resolution, subprocess supervision, static rendering, and MCP serving.

## Decision

Use Go for the CLI, domain model, capability engine, future local execution
backend, drift checker, and MCP server.

## Consequences

- Native cross-platform distribution is straightforward.
- The project can run before target-project runtimes are prepared.
- Extensions must not rely on Go native plugins.
- Language-specific deep analyzers may be optional subprocess enhancements
  later, but core advertised support must remain inside the Go binary.
