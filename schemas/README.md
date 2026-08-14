# SkillWire schemas

These JSON Schema documents define SkillWire's versioned public contracts.
They are embedded in the binary and available through:

```bash
skillwire schema list
skillwire schema show repository-capability
```

Human-authored `skillwire.yaml` and `overrides.yaml` use the same data shapes.
Milestone 0 publishes the core repository/configuration schemas. Milestone 7 adds
strict public contracts for benchmark manifests and raw benchmark results.
