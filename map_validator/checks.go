package map_validator

import (
	"io"
	"math"
	"reflect"

	"github.com/google/uuid"
)

// CheckFunc is a rule of your own. It returns an error when the value is not
// acceptable. See Rules.Check for the type of the value.
type CheckFunc = func(value interface{}) error

// hasFields reports whether the rule has rules for the fields of an object. Its
// checks run after those fields are validated.
func (state *Rules) hasFields() bool {
	return state.Object != nil || state.ListObject != nil
}

// runChecks runs the checks of a rule on a validated value.
func runChecks(value interface{}, rule Rules, checks []CheckFunc, field string) error {
	if len(checks) == 0 || value == nil {
		return nil
	}
	for _, check := range checks {
		if check == nil {
			return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: Check needs a function")
		}
		// Every check gets its own copy of objects and lists
		input, err := checkInput(value, rule, field)
		if err != nil {
			return err
		}
		if err = runCheck(check, input); err != nil {
			if CodeOf(err) == "" {
				err = withCode(CodeCustom, err)
			}
			return err
		}
	}
	return nil
}

// runCheck calls a check. A check that reads a file must not leave the read
// position at the end: the app would then save an empty file.
func runCheck(check CheckFunc, input interface{}) error {
	file, ok := input.(FileRequest)
	if !ok || file.File == nil {
		return check(input)
	}
	position, err := file.File.Seek(0, io.SeekCurrent)
	if err != nil {
		return withCode(CodeInvalidFile, err)
	}
	if err = check(input); err != nil {
		return err
	}
	if _, err = file.File.Seek(position, io.SeekStart); err != nil {
		return withCode(CodeInvalidFile, err)
	}
	return nil
}

// checkInput converts a validated value to the Go type its rule promises. The
// type of the original depends on the source: a JSON number is a float64 even
// for Int(). Objects and lists are copied, with their fields and items converted.
func checkInput(value interface{}, rule Rules, field string) (interface{}, error) {
	if value == nil {
		return nil, nil
	}
	fields := rule.ListObject
	if fields == nil && rule.List != nil {
		fields = rule.Object
	}
	isList := rule.List != nil || rule.ListObject != nil
	switch {
	case isList:
		items, ok := toInterfaceSlice(value)
		if !ok {
			return value, nil
		}
		out := make([]interface{}, len(items))
		itemRule := rule
		itemRule.List, itemRule.ListObject, itemRule.Object = nil, nil, fields
		for i, item := range items {
			var err error
			if out[i], err = checkInput(item, itemRule, field); err != nil {
				return nil, err
			}
		}
		return out, nil
	case rule.Any:
		return value, nil
	case rule.Object != nil:
		data, ok := value.(map[string]interface{})
		if !ok {
			return value, nil
		}
		rules := rule.Object.getRules()
		out := make(map[string]interface{}, len(data))
		for _, key := range sortedDataKeys(data) {
			item, err := checkInput(data[key], rules[key], key)
			if err != nil {
				return nil, err
			}
			out[key] = item
		}
		return out, nil
	case rule.File:
		file, ok := asFileRequest(value)
		if !ok {
			return nil, buildErrorMessage(CodeInvalidFile, field, "is not valid file")
		}
		return file, nil
	case rule.UUID && !rule.UUIDToString:
		if text, ok := asString(value); ok {
			if id, err := uuid.Parse(text); err == nil {
				return id, nil
			}
		}
		return value, nil
	}

	kind := rule.Type
	if kind == reflect.Invalid && rule.Enum != nil && rule.Enum.Items != nil {
		if items := reflect.TypeOf(rule.Enum.Items); items.Kind() == reflect.Slice {
			kind = items.Elem().Kind()
		}
	}
	converted, ok := toKind(value, kind)
	if !ok {
		return nil, buildErrorMessage(CodeInvalidType, field, "should be '"+kind.String()+"'")
	}
	return converted, nil
}

// kindTypes are the built-in types that checks receive.
var kindTypes = map[reflect.Kind]reflect.Type{
	reflect.Int:     reflect.TypeOf(int(0)),
	reflect.Int8:    reflect.TypeOf(int8(0)),
	reflect.Int16:   reflect.TypeOf(int16(0)),
	reflect.Int32:   reflect.TypeOf(int32(0)),
	reflect.Int64:   reflect.TypeOf(int64(0)),
	reflect.Uint:    reflect.TypeOf(uint(0)),
	reflect.Uint8:   reflect.TypeOf(uint8(0)),
	reflect.Uint16:  reflect.TypeOf(uint16(0)),
	reflect.Uint32:  reflect.TypeOf(uint32(0)),
	reflect.Uint64:  reflect.TypeOf(uint64(0)),
	reflect.Float32: reflect.TypeOf(float32(0)),
	reflect.Float64: reflect.TypeOf(float64(0)),
}

// toKind converts a number to the built-in type of kind, and named text and
// booleans to string and bool. Other values stay as they are. It returns false
// when the number does not fit.
func toKind(value interface{}, kind reflect.Kind) (interface{}, bool) {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.String:
		return v.String(), true
	case reflect.Bool:
		return v.Bool(), true
	}
	target, ok := kindTypes[kind]
	if !ok || !isIntegerFamily(v.Kind()) {
		return value, true
	}
	out := reflect.New(target).Elem()
	switch {
	case !isIntegerKind(kind):
		num := numericAsFloat64(value)
		if out.OverflowFloat(num) {
			return nil, false
		}
		out.SetFloat(num)
	case isUintKind(kind):
		num, fits := toUint64(v)
		if !fits || out.OverflowUint(num) {
			return nil, false
		}
		out.SetUint(num)
	default:
		num, fits := toInt64(v)
		if !fits || out.OverflowInt(num) {
			return nil, false
		}
		out.SetInt(num)
	}
	return out.Interface(), true
}

func toInt64(v reflect.Value) (int64, bool) {
	switch {
	case isUintKind(v.Kind()):
		return int64(v.Uint()), v.Uint() <= math.MaxInt64
	case isIntegerKind(v.Kind()):
		return v.Int(), true
	}
	num := v.Float()
	// -2^63 fits in an int64, 2^63 does not
	if num != math.Trunc(num) || num < -(1<<63) || num >= 1<<63 {
		return 0, false
	}
	return int64(num), true
}

func toUint64(v reflect.Value) (uint64, bool) {
	switch {
	case isUintKind(v.Kind()):
		return v.Uint(), true
	case isIntegerKind(v.Kind()):
		return uint64(v.Int()), v.Int() >= 0
	}
	num := v.Float()
	if num != math.Trunc(num) || num < 0 || num >= 1<<64 {
		return 0, false
	}
	return uint64(num), true
}
