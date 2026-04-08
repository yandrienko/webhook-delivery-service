package service

import "strings"

// ValidationError contains field-specific validation failures.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

// Add registers a field validation issue.
func (e *ValidationError) Add(field, message string) {
	if e.Fields == nil {
		e.Fields = make(map[string]string)
	}
	e.Fields[field] = message
}

// HasAny reports whether any field errors are present.
func (e *ValidationError) HasAny() bool {
	return e != nil && len(e.Fields) > 0
}

func newValidationError() *ValidationError {
	return &ValidationError{Fields: make(map[string]string)}
}

func normalizeEventTypes(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		normalized := strings.TrimSpace(value)
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}
