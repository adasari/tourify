package store

import (
	"fmt"
	"strings"
)

// Option configures a typed store properties struct using the functional options pattern.
type Option[T any] func(*T) error

// Validator is implemented by each store backend's properties struct to validate its own settings.
type Validator interface {
	Validate() error
}

// FieldError records a single property validation failure for a store backend.
type FieldError struct {
	Field   string
	Message string
}

func (e FieldError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ValidationErrors aggregates property validation failures for a store backend.
type ValidationErrors struct {
	Driver string
	Issues []FieldError
}

func NewValidationErrors(driver string) *ValidationErrors {
	return &ValidationErrors{Driver: driver}
}

func (v *ValidationErrors) Add(field, msg string) {
	v.Issues = append(v.Issues, FieldError{Field: field, Message: msg})
}

func (v *ValidationErrors) Addf(field, format string, args ...any) {
	v.Add(field, fmt.Sprintf(format, args...))
}

func (v *ValidationErrors) HasErrors() bool {
	return v != nil && len(v.Issues) > 0
}

func (v *ValidationErrors) Err() error {
	if !v.HasErrors() {
		return nil
	}
	return v
}

func (v *ValidationErrors) Error() string {
	parts := make([]string, len(v.Issues))
	for i, issue := range v.Issues {
		parts[i] = issue.Error()
	}
	if v.Driver != "" {
		return fmt.Sprintf("invalid %s store config: %s", v.Driver, strings.Join(parts, "; "))
	}
	return fmt.Sprintf("invalid store config: %s", strings.Join(parts, "; "))
}

func (v *ValidationErrors) Unwrap() error {
	return ErrValidation
}

// ApplyOptions applies functional options to a default properties value and invokes its Validate method.
func ApplyOptions[T any, PT interface {
	*T
	Validator
}](defaults T, opts ...Option[T]) (T, error) {
	props := defaults
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&props); err != nil {
			var zero T
			return zero, err
		}
	}
	if err := PT(&props).Validate(); err != nil {
		var zero T
		return zero, err
	}
	return props, nil
}
