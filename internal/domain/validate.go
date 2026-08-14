package domain

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

type ValidationErrors []error

func (e ValidationErrors) Error() string {
	parts := make([]string, 0, len(e))
	for _, err := range e {
		parts = append(parts, err.Error())
	}
	return strings.Join(parts, "; ")
}

func (e ValidationErrors) Unwrap() []error { return e }

func validateCommand(field string, command Command) error {
	var result ValidationErrors
	if strings.TrimSpace(command.Executable) == "" {
		result = append(result, ValidationError{Field: field + ".executable", Message: "must not be empty"})
	} else if strings.ContainsRune(command.Executable, '\x00') {
		result = append(result, ValidationError{Field: field + ".executable", Message: "must not contain NUL bytes"})
	}
	for i, arg := range command.Arguments {
		if strings.ContainsRune(arg, '\x00') {
			result = append(result, ValidationError{
				Field:   fmt.Sprintf("%s.arguments[%d]", field, i),
				Message: "must not contain NUL bytes",
			})
		}
	}
	if len(result) > 0 {
		return result
	}
	return nil
}

func validateWorkingDirectory(field, value string) error {
	value = strings.TrimSpace(value)

	if value == "" {
		return ValidationError{
			Field:   field,
			Message: "must not be empty",
		}
	}

	// SkillWire lock/config paths use portable repository-relative
	// forward-slash syntax regardless of the host OS.
	if strings.ContainsRune(value, '\\') {
		return ValidationError{
			Field:   field,
			Message: "must use forward slashes and be repository-relative",
		}
	}

	// path.IsAbs handles POSIX/portable slash-based absolute paths.
	// The explicit drive-prefix check handles Windows paths even when
	// validation runs on Linux or macOS.
	if path.IsAbs(value) || hasWindowsDrivePrefix(value) {
		return ValidationError{
			Field:   field,
			Message: "must be repository-relative",
		}
	}

	clean := path.Clean(value)

	if clean == ".." || strings.HasPrefix(clean, "../") {
		return ValidationError{
			Field:   field,
			Message: "must not escape the repository root",
		}
	}

	return nil
}

func hasWindowsDrivePrefix(value string) bool {
	if len(value) < 2 || value[1] != ':' {
		return false
	}

	c := value[0]
	return (c >= 'A' && c <= 'Z') ||
		(c >= 'a' && c <= 'z')
}

func validateResolvedCommand(field string, resolution ResolvedCommand) error {
	return errors.Join(
		validateWorkingDirectory(field+".workingDirectory", resolution.WorkingDirectory),
		validateCommand(field+".command", resolution.Command),
	)
}

func (c RepositoryCapability) Validate() error {
	var result ValidationErrors

	if c.APIVersion != APIVersionV1 {
		result = append(result, ValidationError{Field: "apiVersion", Message: fmt.Sprintf("must equal %q", APIVersionV1)})
	}
	if c.Kind != KindRepositoryCapability {
		result = append(result, ValidationError{Field: "kind", Message: fmt.Sprintf("must equal %q", KindRepositoryCapability)})
	}
	if err := c.Metadata.ID.Validate(); err != nil {
		result = append(result, ValidationError{Field: "metadata.id", Message: err.Error()})
	}
	if strings.TrimSpace(c.Metadata.Component) == "" {
		result = append(result, ValidationError{Field: "metadata.component", Message: "must not be empty"})
	}
	if err := c.Metadata.Environment.Validate(); err != nil {
		result = append(result, ValidationError{Field: "metadata.environment", Message: err.Error()})
	}
	if err := c.Resolution.Status.Validate(); err != nil {
		result = append(result, ValidationError{Field: "resolution.status", Message: err.Error()})
	}

	switch c.Resolution.Status {
	case ResolutionResolved:
		if c.Resolution.Selected == nil {
			result = append(result, ValidationError{Field: "resolution.selected", Message: "is required when status is resolved"})
		} else if err := validateResolvedCommand("resolution.selected", *c.Resolution.Selected); err != nil {
			result = append(result, err)
		}
		if err := c.Resolution.Authority.Validate(); err != nil {
			result = append(result, ValidationError{Field: "resolution.authority", Message: err.Error()})
		}
	case ResolutionAmbiguous:
		if len(c.Resolution.Candidates) < 2 {
			result = append(result, ValidationError{Field: "resolution.candidates", Message: "must contain at least two candidates when status is ambiguous"})
		}
		if strings.TrimSpace(c.Resolution.Reason) == "" {
			result = append(result, ValidationError{Field: "resolution.reason", Message: "is required when status is ambiguous"})
		}
	case ResolutionUnsupported:
		if strings.TrimSpace(c.Resolution.Reason) == "" {
			result = append(result, ValidationError{Field: "resolution.reason", Message: "is required when status is unsupported"})
		}
	}

	for i, candidate := range c.Resolution.Candidates {
		if err := validateResolvedCommand(fmt.Sprintf("resolution.candidates[%d].resolution", i), candidate.Resolution); err != nil {
			result = append(result, err)
		}
		if err := candidate.Authority.Validate(); err != nil {
			result = append(result, ValidationError{Field: fmt.Sprintf("resolution.candidates[%d].authority", i), Message: err.Error()})
		}
		if strings.TrimSpace(candidate.Reason) == "" {
			result = append(result, ValidationError{Field: fmt.Sprintf("resolution.candidates[%d].reason", i), Message: "must not be empty"})
		}
	}

	if err := c.Provenance.Authority.Validate(); err != nil {
		result = append(result, ValidationError{Field: "provenance.authority", Message: err.Error()})
	}
	if err := c.Execution.Mode.Validate(); err != nil {
		result = append(result, ValidationError{Field: "execution.mode", Message: err.Error()})
	}
	if c.Execution.TimeoutSeconds < 0 {
		result = append(result, ValidationError{Field: "execution.timeoutSeconds", Message: "must be zero or positive"})
	}
	if err := c.Verification.Status.Validate(); err != nil {
		result = append(result, ValidationError{Field: "verification.status", Message: err.Error()})
	}

	if c.Verification.RepositoryFingerprint != nil {
		fp := c.Verification.RepositoryFingerprint
		if strings.TrimSpace(fp.Algorithm) == "" ||
			strings.TrimSpace(fp.Value) == "" {
			result = append(result, ValidationError{
				Field:   "verification.repositoryFingerprint",
				Message: "algorithm and value are required when fingerprint is present",
			})
		}
	}

	if len(result) > 0 {
		return result
	}
	return nil
}

func (l CapabilitiesLock) Validate() error {
	var result ValidationErrors
	if l.SchemaVersion != CapabilitiesSchemaV1 {
		result = append(result, ValidationError{Field: "schemaVersion", Message: fmt.Sprintf("must equal %q", CapabilitiesSchemaV1)})
	}
	if strings.TrimSpace(l.RepositoryFingerprint.Algorithm) == "" || strings.TrimSpace(l.RepositoryFingerprint.Value) == "" {
		result = append(result, ValidationError{Field: "repositoryFingerprint", Message: "algorithm and value are required"})
	}
	seen := make(map[string]struct{}, len(l.Capabilities))
	for i, capability := range l.Capabilities {
		if err := capability.Validate(); err != nil {
			result = append(result, ValidationError{Field: fmt.Sprintf("capabilities[%d]", i), Message: err.Error()})
		}
		key := string(capability.Metadata.ID) + "\x00" + capability.Metadata.Component + "\x00" + string(capability.Metadata.Environment)
		if _, exists := seen[key]; exists {
			result = append(result, ValidationError{Field: fmt.Sprintf("capabilities[%d]", i), Message: "duplicates capability/component/environment tuple"})
		}
		seen[key] = struct{}{}
	}
	if len(result) > 0 {
		return result
	}
	return nil
}

func (l ProfilesLock) Validate() error {
	var result ValidationErrors
	if l.SchemaVersion != ProfilesSchemaV1 {
		result = append(result, ValidationError{Field: "schemaVersion", Message: fmt.Sprintf("must equal %q", ProfilesSchemaV1)})
	}
	for i, profile := range l.Profiles {
		if strings.TrimSpace(profile.Name) == "" {
			result = append(result, ValidationError{Field: fmt.Sprintf("profiles[%d].name", i), Message: "must not be empty"})
		}
		if strings.TrimSpace(profile.Target.PackSource) == "" {
			result = append(result, ValidationError{Field: fmt.Sprintf("profiles[%d].target.packSource", i), Message: "must not be empty"})
		}
		if strings.TrimSpace(profile.Target.SkillName) == "" {
			result = append(result, ValidationError{Field: fmt.Sprintf("profiles[%d].target.skillName", i), Message: "must not be empty"})
		}
		if profile.Target.Fingerprint != nil {
			if strings.TrimSpace(profile.Target.Fingerprint.Algorithm) == "" || strings.TrimSpace(profile.Target.Fingerprint.Value) == "" {
				result = append(result, ValidationError{Field: fmt.Sprintf("profiles[%d].target.fingerprint", i), Message: "algorithm and value are required when fingerprint is present"})
			}
		}
		for j, capability := range append(append([]CapabilityID(nil), profile.RequiredCapabilities...), profile.OptionalCapabilities...) {
			if err := capability.Validate(); err != nil {
				result = append(result, ValidationError{Field: fmt.Sprintf("profiles[%d].capabilities[%d]", i, j), Message: err.Error()})
			}
		}
	}
	for i, export := range l.Exports {
		if export.Target != "claude" && export.Target != "cursor" && export.Target != "agents-md" {
			result = append(result, ValidationError{Field: fmt.Sprintf("exports[%d].target", i), Message: "must be claude, cursor, or agents-md"})
		}
		if strings.TrimSpace(export.Path) == "" {
			result = append(result, ValidationError{Field: fmt.Sprintf("exports[%d].path", i), Message: "must not be empty"})
		}
		if strings.TrimSpace(export.Fingerprint.Algorithm) == "" || strings.TrimSpace(export.Fingerprint.Value) == "" {
			result = append(result, ValidationError{Field: fmt.Sprintf("exports[%d].fingerprint", i), Message: "algorithm and value are required"})
		}
	}
	if len(result) > 0 {
		return result
	}
	return nil
}

func (o Override) Validate() error {
	var result ValidationErrors

	if err := o.Capability.Validate(); err != nil {
		result = append(result, ValidationError{
			Field:   "capability",
			Message: err.Error(),
		})
	}

	if strings.TrimSpace(o.Component) == "" {
		result = append(result, ValidationError{
			Field:   "component",
			Message: "must not be empty",
		})
	}

	if err := o.Environment.Validate(); err != nil {
		result = append(result, ValidationError{
			Field:   "environment",
			Message: err.Error(),
		})
	}

	if err := validateResolvedCommand("resolution", o.Resolution); err != nil {
		result = append(result, err)
	}

	if len(result) > 0 {
		return result
	}
	return nil
}

func (f OverrideFile) Validate() error {
	var result ValidationErrors
	if f.APIVersion != APIVersionV1 {
		result = append(result, ValidationError{Field: "apiVersion", Message: fmt.Sprintf("must equal %q", APIVersionV1)})
	}
	seen := make(map[string]struct{}, len(f.Overrides))
	for i, override := range f.Overrides {
		if err := override.Validate(); err != nil {
			result = append(result, ValidationError{Field: fmt.Sprintf("overrides[%d]", i), Message: err.Error()})
		}
		key := string(override.Capability) + "\x00" + override.Component + "\x00" + string(override.Environment)
		if _, exists := seen[key]; exists {
			result = append(result, ValidationError{Field: fmt.Sprintf("overrides[%d]", i), Message: "duplicates capability/component/environment tuple"})
		}
		seen[key] = struct{}{}
	}
	if len(result) > 0 {
		return result
	}
	return nil
}
