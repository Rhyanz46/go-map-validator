package map_validator

import "net/http"

// ValidateJSON is a one-shot helper that runs the full Load→Validate→Bind
// pipeline against a JSON HTTP request and returns the bound value of type T.
//
// It is functionally equivalent to:
//
//	op, err := NewValidateBuilder().AddExtension(extension).SetRules(rules).LoadJsonHttp(r)
//	...
//	extra, err := op.RunValidate()
//	...
//	var out T
//	err = extra.Bind(&out)
//
// The extensions are optional and run in the given order. If an extension is
// for a single request, pass a new one in every call.
//
// Errors are forwarded verbatim from the underlying layers (ErrNoRules,
// ErrInvalidJsonFormat, extension and validation errors) so callers keep full
// fidelity for logging and response messages.
//
// A nil request returns an error — it never panics. Empty rules return
// ErrNoRules. The returned T is the zero value on any error path.
func ValidateJSON[T any](r *http.Request, rules RulesWrapper, extensions ...ExtensionType) (T, error) {
	return validateJSON[T](r, rules, extensions, (*finalOperation).RunValidate)
}

// ValidateJSONAll is ValidateJSON, except that it returns all validation errors
// at once as a *ValidationErrors; see RunValidateAll. It stops after maxErrors
// errors; zero or less means DefaultMaxErrors. Other errors (ErrNoRules,
// ErrInvalidJsonFormat, extension and Bind errors) are returned as they are.
func ValidateJSONAll[T any](r *http.Request, rules RulesWrapper, maxErrors int, extensions ...ExtensionType) (T, error) {
	return validateJSON[T](r, rules, extensions, func(op *finalOperation) (*ExtraOperationData, error) {
		return op.RunValidateAll(maxErrors)
	})
}

func validateJSON[T any](r *http.Request, rules RulesWrapper, extensions []ExtensionType, run func(*finalOperation) (*ExtraOperationData, error)) (T, error) {
	var zero T
	builder := NewValidateBuilder()
	for _, extension := range extensions {
		builder.AddExtension(extension)
	}
	op, err := builder.SetRules(rules).LoadJsonHttp(r)
	if err != nil {
		return zero, err
	}
	extra, err := run(op)
	if err != nil {
		return zero, err
	}
	var out T
	if err := extra.Bind(&out); err != nil {
		return zero, err
	}
	return out, nil
}
