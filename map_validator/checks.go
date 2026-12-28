package map_validator

import (
	"errors"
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

// checkInput is what a check receives: a copy of the validated value, converted
// to the Go types its rules promise. Objects and lists are built from the inputs
// of the values inside them, so nested rules convert every value only once.
type checkInput struct {
	value interface{}
	files []FileRequest // every file in value
}

// newCheckInput converts a value whose rule has no fields. The type of the
// original depends on the source: a JSON number is a float64 even for Int().
// It returns nil when there is nothing to check: the value is null, or
// onItemError took the errors of the list elements.
func newCheckInput(value interface{}, rule Rules, field string, onItemError itemErrorFunc) (*checkInput, error) {
	if value == nil {
		return nil, nil
	}
	in := &checkInput{}
	if rule.List == nil {
		converted, err := in.convert(value, rule, field)
		if err != nil {
			return nil, err
		}
		in.value = converted
		return in, nil
	}

	items, ok := toInterfaceSlice(value)
	if !ok {
		in.value = in.copyFree(value)
		return in, nil
	}
	itemRule := rule
	itemRule.List = nil
	out := make([]interface{}, len(items))
	valid := true
	for i, item := range items {
		converted, err := in.convert(item, itemRule, field)
		if err != nil {
			valid = false
			if onItemError != nil {
				err = onItemError(i, err)
			}
			if err != nil {
				return nil, err
			}
			continue
		}
		out[i] = converted
	}
	if !valid {
		return nil, nil
	}
	in.value = out
	return in, nil
}

// objectCheckInput builds the input of an object from the fields in its chain.
func objectCheckInput(node *chainState) *checkInput {
	in := &checkInput{}
	fields := make(map[string]interface{}, len(node.children))
	for _, child := range node.children {
		fields[child.key] = in.include(child.input)
	}
	in.value = fields
	return in
}

// include returns the value of an input that becomes a part of this one.
func (in *checkInput) include(part *checkInput) interface{} {
	if part == nil {
		return nil
	}
	in.files = append(in.files, part.files...)
	return part.value
}

// convert converts one value that is not a list.
func (in *checkInput) convert(value interface{}, rule Rules, field string) (interface{}, error) {
	switch {
	case value == nil:
		return nil, nil
	case rule.Any, rule.AnonymousObject:
		return in.copyFree(value), nil
	case rule.File:
		file, ok := asFileRequest(value)
		if !ok {
			return nil, invalidFileError(value, rule, field)
		}
		in.files = append(in.files, file)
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
		if rule.CustomMsg.OnTypeNotMatch != nil {
			actual := reflect.TypeOf(value).Kind()
			return nil, buildMessage(CodeInvalidType, *rule.CustomMsg.OnTypeNotMatch, MessageMeta{
				Field:        &field,
				ExpectedType: &kind,
				ActualType:   &actual,
			})
		}
		return nil, buildErrorMessage(CodeInvalidType, field, "should be '"+kind.String()+"'")
	}
	return in.copyFree(converted), nil
}

// defaultItemErrors reports the error of a null list element as a mistake in the
// rules: the value that failed is the default of the element.
func defaultItemErrors(list interface{}, onItemError itemErrorFunc) itemErrorFunc {
	var items []interface{}
	return func(index int, err error) error {
		if items == nil {
			items, _ = toInterfaceSlice(list)
		}
		if index < len(items) && items[index] == nil {
			err = asRuleError(err)
		}
		return onItemError(index, err)
	}
}

// checkInNestedList is the check of a rule such as List(List(Str().Check(f))).
// Nested lists are not supported, so f would never get the value it expects.
func checkInNestedList(interface{}) error {
	return withCode(CodeInvalidRule, errors.New("invalid rule: Check does not work in a list inside a list"))
}

// copyFree copies maps, slices and arrays of any type, also inside each other.
// Other values, such as structs and pointers, are passed on as they are.
func (in *checkInput) copyFree(value interface{}) interface{} {
	switch v := value.(type) {
	case map[string]interface{}:
		if v == nil {
			return v
		}
		out := make(map[string]interface{}, len(v))
		for key, item := range v {
			out[key] = in.copyFree(item)
		}
		return out
	case []interface{}:
		if v == nil {
			return v
		}
		out := make([]interface{}, len(v))
		for i, item := range v {
			out[i] = in.copyFree(item)
		}
		return out
	}
	if file, ok := asFileRequest(value); ok {
		in.files = append(in.files, file)
		return value
	}

	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Map:
		if v.IsNil() {
			return value
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		for iter := v.MapRange(); iter.Next(); {
			out.SetMapIndex(iter.Key(), in.copyElement(iter.Value()))
		}
		return out.Interface()
	case reflect.Slice:
		if v.IsNil() {
			return value
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		in.copyElements(out, v)
		return out.Interface()
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		in.copyElements(out, v)
		return out.Interface()
	}
	return value
}

func (in *checkInput) copyElements(out, from reflect.Value) {
	switch from.Type().Elem().Kind() {
	case reflect.Interface, reflect.Map, reflect.Slice, reflect.Array, reflect.Struct, reflect.Ptr:
		for i := 0; i < from.Len(); i++ {
			out.Index(i).Set(in.copyElement(from.Index(i)))
		}
	default:
		reflect.Copy(out, from)
	}
}

func (in *checkInput) copyElement(element reflect.Value) reflect.Value {
	if element.Kind() == reflect.Interface && element.IsNil() {
		return element
	}
	return reflect.ValueOf(in.copyFree(element.Interface()))
}

// checkValue runs the checks of a rule without fields on a validated value.
func checkValue(value interface{}, rule Rules, checks []CheckFunc, field string, onItemError itemErrorFunc) error {
	if len(checks) == 0 {
		return nil
	}
	in, err := newCheckInput(value, rule, field, onItemError)
	if err != nil {
		return err
	}
	return in.run(checks, field)
}

// run calls the checks until one fails.
func (in *checkInput) run(checks []CheckFunc, field string) error {
	if in == nil {
		return nil
	}
	for _, check := range checks {
		if check == nil {
			return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: Check needs a function")
		}
		if err := in.call(check); err != nil {
			if CodeOf(err) == "" {
				err = withCode(CodeCustom, err)
			}
			return err
		}
	}
	return nil
}

// call calls one check. A check that reads a file must not leave the read
// position at the end: the app would then save an empty file.
func (in *checkInput) call(check CheckFunc) error {
	positions := make([]int64, len(in.files))
	for i, file := range in.files {
		position, err := file.File.Seek(0, io.SeekCurrent)
		if err != nil {
			return withCode(CodeInvalidFile, err)
		}
		positions[i] = position
	}
	err := check(in.value)
	for i, file := range in.files {
		if _, seekErr := file.File.Seek(positions[i], io.SeekStart); seekErr != nil && err == nil {
			err = withCode(CodeInvalidFile, seekErr)
		}
	}
	return err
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
