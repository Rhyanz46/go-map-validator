package map_validator

import (
	"errors"
	"reflect"
)

// ErrorCode names the kind of a validation error, so an app can translate or
// handle it without reading the message. Released codes keep their value and
// meaning; new versions can add codes.
type ErrorCode string

const (
	CodeRequired           ErrorCode = "required"
	CodeRequiredIf         ErrorCode = "required_if"      // needed because another field is filled
	CodeRequiredWithout    ErrorCode = "required_without" // needed because another field is empty
	CodeUnknownField       ErrorCode = "unknown_field"    // strict mode only
	CodeInvalidType        ErrorCode = "invalid_type"
	CodeInvalidEmail       ErrorCode = "invalid_email"
	CodeInvalidUUID        ErrorCode = "invalid_uuid"
	CodeInvalidIP          ErrorCode = "invalid_ip"
	CodeInvalidIPNetwork   ErrorCode = "invalid_ip_network"
	CodeInvalidDate        ErrorCode = "invalid_date"
	CodeInvalidFile        ErrorCode = "invalid_file"
	CodeFileTooLarge       ErrorCode = "file_too_large"
	CodeFileTypeNotAllowed ErrorCode = "file_type_not_allowed"
	CodePatternMismatch    ErrorCode = "pattern_mismatch" // the regex does not match
	CodeNotInEnum          ErrorCode = "not_in_enum"
	CodeTooShort           ErrorCode = "too_short" // text length
	CodeTooLong            ErrorCode = "too_long"
	CodeTooSmall           ErrorCode = "too_small" // number
	CodeTooLarge           ErrorCode = "too_large"
	CodeTooFewItems        ErrorCode = "too_few_items"
	CodeTooManyItems       ErrorCode = "too_many_items"
	CodeTooEarly           ErrorCode = "too_early" // date or time
	CodeTooLate            ErrorCode = "too_late"
	CodeDuplicateItems     ErrorCode = "duplicate_items" // ListRules.Unique
	CodeNotUnique          ErrorCode = "not_unique"      // UniqueFrom: same value as another field
	CodeCustom             ErrorCode = "custom"          // from your own function: a Check, or a manipulator (then only in FieldError)
	CodeInvalidRule        ErrorCode = "invalid_rule"    // a mistake in the rules, not in the data, e.g. an invalid Default
)

// CodeOf returns the code of a validation error, also one from RunValidate,
// ValidateJSON or ValidateValue. For ValidationErrors it is the code of the
// first error. Errors that have no code give "": ErrNoRules, for example, or the
// error of a manipulator, which RunValidate and ValidateJSON return untouched.
func CodeOf(err error) ErrorCode {
	var fieldErr *FieldError
	if errors.As(err, &fieldErr) && fieldErr.Code != "" {
		return fieldErr.Code
	}
	var coded *codedError
	if errors.As(err, &coded) {
		return coded.code
	}
	return ""
}

// codedError adds a code to an error and keeps its message.
type codedError struct {
	code ErrorCode
	err  error
}

func (e *codedError) Error() string { return e.err.Error() }

func (e *codedError) Unwrap() error { return e.err }

func withCode(code ErrorCode, err error) error {
	return &codedError{code: code, err: err}
}

// asRuleError marks an error in a default value as a mistake in the rules.
func asRuleError(err error) error {
	if err == nil || err == errLimitReached {
		return err
	}
	return withCode(CodeInvalidRule, err)
}

// belowMinCode returns the code for a value of this kind under its minimum.
func belowMinCode(kind reflect.Kind) ErrorCode {
	switch kind {
	case reflect.String:
		return CodeTooShort
	case reflect.Slice:
		return CodeTooFewItems
	}
	return CodeTooSmall
}

// aboveMaxCode returns the code for a value of this kind over its maximum.
func aboveMaxCode(kind reflect.Kind) ErrorCode {
	switch kind {
	case reflect.String:
		return CodeTooLong
	case reflect.Slice:
		return CodeTooManyItems
	}
	return CodeTooLarge
}
