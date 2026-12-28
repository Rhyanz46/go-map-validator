package map_validator

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

func isEqualString(current, allowedField string) bool {
	return current == allowedField
}

// isEmail rejects only clearly broken addresses; it is deliberately not an RFC
// validator, so plus tags, unicode and subdomains all pass. Surrounding
// whitespace passes too: manipulators run after validation, so rejecting it here
// would break rules that trim the address with a manipulator.
func isEmail(email string) bool {
	email = strings.TrimSpace(email)
	if strings.IndexFunc(email, unicode.IsSpace) >= 0 {
		return false
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" {
		return false
	}
	labels := strings.Split(parts[1], ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if label == "" {
			return false
		}
	}
	return true
}

func valueInList[T any](listData []T, data T, compare func(T, T) bool) bool {
	for _, currentValue := range listData {
		if compare(currentValue, data) {
			return true
		}
	}
	return false
}

func isIPv4Valid(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil || parsedIP.To4() == nil {
		return false
	}
	// ::ffff:a.b.c.d parses as an IPv4-mapped IPv6 address whose To4() is
	// non-nil; only the dotted-quad form counts as IPv4 here.
	return parsedIP.String() == ip
}

func isIPv4NetworkValid(ip string) bool {
	if isIPv4Valid(ip) {
		ipString := strings.Split(ip, ".")
		if ipString[3] == "0" {
			return true
		}
	}
	return false
}

func buildMessage(code ErrorCode, msg string, meta MessageMeta) error {
	fieldVar := "${field}"
	expectedTypeVar := "${expected_type}"
	actualTypeVar := "${actual_type}"
	actualLengthVar := "${actual_length}"
	expectedMinLengthVar := "${expected_min_length}"
	expectedMaxLengthVar := "${expected_max_length}"
	uniqueOriginVar := "${unique_origin}"
	uniqueTargetVar := "${unique_target}"
	actualValueVar := "${actual_value}"
	enumValuesVar := "${enum_values}"
	expectedMinTimeVar := "${expected_min_time}"
	expectedMaxTimeVar := "${expected_max_time}"
	if strings.Contains(msg, fieldVar) {
		if meta.Field != nil {
			v := *meta.Field
			msg = strings.ReplaceAll(msg, fieldVar, v)
		}
	}
	if strings.Contains(msg, expectedTypeVar) {
		if meta.ExpectedType != nil {
			v := *meta.ExpectedType
			msg = strings.ReplaceAll(msg, expectedTypeVar, v.String())
		}
	}
	if strings.Contains(msg, actualTypeVar) {
		if meta.ActualType != nil {
			v := *meta.ActualType
			msg = strings.ReplaceAll(msg, actualTypeVar, v.String())
		}
	}
	if strings.Contains(msg, actualLengthVar) {
		if meta.ActualLength != nil {
			v := *meta.ActualLength
			msg = strings.ReplaceAll(msg, actualLengthVar, fmt.Sprintf("%v", v))
		}
	}
	if strings.Contains(msg, expectedMinLengthVar) {
		if meta.ExpectedMinLength != nil {
			v := *meta.ExpectedMinLength
			msg = strings.ReplaceAll(msg, expectedMinLengthVar, fmt.Sprintf("%v", v))
		}
	}
	if strings.Contains(msg, expectedMaxLengthVar) {
		if meta.ExpectedMaxLength != nil {
			v := *meta.ExpectedMaxLength
			msg = strings.ReplaceAll(msg, expectedMaxLengthVar, fmt.Sprintf("%v", v))
		}
	}
	if strings.Contains(msg, uniqueOriginVar) {
		if meta.UniqueOrigin != nil {
			v := *meta.UniqueOrigin
			msg = strings.ReplaceAll(msg, uniqueOriginVar, v)
		}
	}
	if strings.Contains(msg, uniqueTargetVar) {
		if meta.UniqueTarget != nil {
			v := *meta.UniqueTarget
			msg = strings.ReplaceAll(msg, uniqueTargetVar, v)
		}
	}
	// before the actual value, so input text is never treated as a placeholder
	if meta.ExpectedMinTime != nil {
		msg = strings.ReplaceAll(msg, expectedMinTimeVar, *meta.ExpectedMinTime)
	}
	if meta.ExpectedMaxTime != nil {
		msg = strings.ReplaceAll(msg, expectedMaxTimeVar, *meta.ExpectedMaxTime)
	}
	if strings.Contains(msg, actualValueVar) {
		if meta.ActualValue != nil {
			msg = strings.ReplaceAll(msg, actualValueVar, *meta.ActualValue)
		}
	}
	if strings.Contains(msg, enumValuesVar) {
		if meta.EnumValues != nil {
			msg = strings.ReplaceAll(msg, enumValuesVar, *meta.EnumValues)
		}
	}
	return withCode(code, errors.New(msg))
}

// wrapperRunState holds the mutable per-scope state used during a single
// RunValidate call. It lives outside RulesWrapper so that rules can be shared
// across handlers, reused across runs, and even self-referenced (recursive
// Object rules) without state bleeding between scopes.
type wrapperRunState struct {
	filledField     []string
	nullFields      []string
	requiredWithout map[string][]string
	requiredIf      map[string][]string

	// set only by RunValidateAll; path is the location of this scope
	errs *errorCollector
	path *pathNode

	// inDefault is set while checking a Default, whose errors are rule mistakes
	inDefault bool

	// afterChecks is set inside a rule with a Check, which needs the values as
	// they are before the manipulators run
	afterChecks *finishQueue
}

// finishQueue holds the manipulators and unique checks of list items until the
// checks around the list are done. Inner lists come before the lists they are in.
type finishQueue struct {
	steps []func() error
}

func (q *finishQueue) run() error {
	for _, step := range q.steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func newWrapperRunState() *wrapperRunState {
	return &wrapperRunState{}
}

func validateRecursive(pChain ChainerType, wrapper RulesWrapper, state *wrapperRunState, key string, data map[string]interface{}, rule Rules, loadedFrom loadFromType) (interface{}, error) {
	//child and parent chain
	var res interface{}
	var err error
	nodeKey := key
	// Only use indexed keys for ListObject, not for primitive List
	if rule.isList() && rule.ListObject != nil {
		nodeKey = fmt.Sprintf("%s[%d]", pChain.GetKey(), len(pChain.GetChildren())-1)
	}
	cChain := pChain.AddChild().SetKey(nodeKey)
	path := state.at(key)
	var onItemError itemErrorFunc
	if path != nil {
		cChain.(*chainState).path = path
		onItemError = func(index int, itemErr error) error {
			return state.fail(path.item(index), itemErr)
		}
	}
	var endOfLoop bool

	errCount := state.errorCount()
	res, err = validateField(key, data, rule, loadedFrom, onItemError)
	itemsValid := state.errorCount() == errCount // false when it reported items of a list

	// valueState reports the errors inside this value
	valueState := state
	if res != nil && data[key] == nil {
		// The value is a Default, so an error inside it is a mistake in the rules.
		valueState = state.scope(nil)
		valueState.inDefault = true
	}
	if err == nil && state != nil && state.afterChecks != nil && !rule.hasFields() && itemsValid {
		cChain.(*chainState).input, err = newCheckInput(res, rule, key, defaultItemErrors(data[key], func(index int, itemErr error) error {
			return valueState.fail(path.item(index), itemErr)
		}))
		if err != nil && valueState.inDefault {
			err = asRuleError(err)
		}
	}
	failed := err != nil
	if failed {
		if err = state.fail(path, err); err != nil {
			return nil, err
		}
		res = nil
	}

	if res != nil {
		cChain.SetValue(res)
	}

	if wrapper != nil && state != nil {
		// add unique values
		if res != nil && len(rule.Unique) > 0 {
			cChain.SetUniques(rule.Unique)
		}

		// add custom message values
		if res != nil && rule.CustomMsg.isNotNil() {
			cChain.SetCustomMsg(&rule.CustomMsg)
		}

		// A failed field counts as filled. Leaving it out would skip the
		// conditional checks below, which wait until every rule is seen.
		if res != nil || failed {
			state.filledField = append(state.filledField, key)
		} else {
			state.nullFields = append(state.nullFields, key)
		}

		if len(wrapper.getRules()) == len(state.nullFields)+len(state.filledField) {
			endOfLoop = true
		}

		for _, mptr := range wrapper.getManipulator() {
			if key == mptr.Field {
				cChain.SetManipulator(mptr.Func)
			}
		}
	}

	// put required without values
	if state != nil && len(rule.RequiredWithout) > 0 {
		if state.requiredWithout == nil {
			state.requiredWithout = map[string][]string{}
		}
		for _, unique := range rule.RequiredWithout {
			state.requiredWithout[unique] = append(state.requiredWithout[unique], key)
		}
	}

	if endOfLoop && state != nil && state.requiredWithout != nil {
		deps := make([]string, 0, len(state.requiredWithout))
		for dep := range state.requiredWithout {
			deps = append(deps, dep)
		}
		sort.Strings(deps)
		for _, dep := range deps {
			// A dependency counts as filled when it is present in the scope
			// data with a non-nil value — even when it was never declared as
			// a rule. Restricting this to declared fields used to make the
			// whole check a silent no-op for undeclared dependencies.
			if depValue, ok := data[dep]; ok && depValue != nil {
				continue
			}
			dependenciesField := state.requiredWithout[dep]
			var required bool
			for _, XField := range dependenciesField {
				if isDataInList(XField, state.filledField) {
					required = true
				}
			}
			if !required {
				err = withCode(CodeRequiredWithout, fmt.Errorf("if field '%s' is null you need to put value in %v field", dep, dependenciesField))
				if err = state.fail(state.at(dependenciesField[0]), err); err != nil {
					return nil, err
				}
			}
		}
	}

	// put required if values
	if state != nil && len(rule.RequiredIf) > 0 {
		if state.requiredIf == nil {
			state.requiredIf = map[string][]string{}
		}
		for _, unique := range rule.RequiredIf {
			state.requiredIf[unique] = append(state.requiredIf[unique], key)
		}
	}

	if endOfLoop && state != nil && state.requiredIf != nil {
		deps := make([]string, 0, len(state.requiredIf))
		for dep := range state.requiredIf {
			deps = append(deps, dep)
		}
		sort.Strings(deps)
		for _, dep := range deps {
			if depValue, ok := data[dep]; !ok || depValue == nil {
				continue
			}
			// Every field that names the dependency must be filled. Fields are
			// collected in sorted key order, so the message is stable.
			var missing []string
			for _, XField := range state.requiredIf[dep] {
				if isDataInList(XField, state.nullFields) && !isDataInList(XField, missing) {
					missing = append(missing, XField)
				}
			}
			if len(missing) > 0 {
				err = withCode(CodeRequiredIf, fmt.Errorf("if field '%s' is filled you need to put value in %v field also", dep, missing))
				if err = state.fail(state.at(missing[0]), err); err != nil {
					return nil, err
				}
			}
		}
	}

	fieldErrCount := state.errorCount()
	state = valueState
	needInput := rule.hasFields() && (len(rule.Checks) > 0 || len(rule.itemChecks) > 0 || state != nil && state.afterChecks != nil)
	var queue *finishQueue
	ownsQueue := false
	if needInput {
		if state != nil {
			queue = state.afterChecks
		}
		if queue == nil {
			queue, ownsQueue = &finishQueue{}, true
		}
	}
	node := cChain.(*chainState)

	// nested object — a rule that also carries List belongs to the
	// list-item branch below, where Object supplies the item rules
	if rule.Object != nil && rule.List == nil && res != nil {
		objRes, ok := res.(map[string]interface{})
		if !ok {
			// a rule carrying both Object and ListObject can land here with a
			// slice — report a validation error instead of panicking
			return nil, state.fail(path, buildErrorMessage(CodeInvalidType, key, "is not valid object"))
		}
		innerState := state.scope(path)
		innerState.afterChecks = queue
		if rule.Object.getSetting().Strict {
			if err := checkStrictKeys(rule.Object, objRes, innerState); err != nil {
				return nil, err
			}
		}
		node.isObject = true
		objRules := rule.Object.getRules()
		for _, keyX := range sortedKeys(objRules) {
			_, err = validateRecursive(cChain, rule.Object, innerState, keyX, objRes, objRules[keyX], fromJSONEncoder)
			if err != nil {
				return nil, err
			}
		}
		if needInput {
			node.input = objectCheckInput(node)
		}
	}

	// list of objects: ListObject, or List combined with Object rules
	innerWrapper := rule.ListObject
	if innerWrapper == nil && rule.List != nil && rule.Object != nil {
		innerWrapper = rule.Object
	}
	if innerWrapper != nil && res != nil {
		listRes, ok := res.([]interface{})
		if !ok {
			// symmetric guard for a rule carrying both Object and ListObject
			return nil, state.fail(path, buildErrorMessage(CodeInvalidType, key, "is not valid list object"))
		}
		manipulated := make([]interface{}, 0, len(listRes))
		listInput := &checkInput{}
		itemInputs := make([]interface{}, 0, len(listRes))
		var finishItems []func() error // used when they have to wait for checks
		finishFailed := false
		errCount := state.errorCount()
		for index, xRes := range listRes {
			if m, ok := xRes.(map[string]interface{}); ok {
				// Validate as object with the provided child rules
				itemState := state.scope(path.item(index))
				itemState.afterChecks = queue
				itemErrCount := state.errorCount()
				if innerWrapper.getSetting().Strict {
					if err := checkStrictKeys(innerWrapper, m, itemState); err != nil {
						return nil, err
					}
				}
				tmpChain := newChainer().SetKey(chainKey)
				itemRules := innerWrapper.getRules()
				for _, keyX := range sortedKeys(itemRules) {
					_, err = validateRecursive(tmpChain, innerWrapper, itemState, keyX, m, itemRules[keyX], fromJSONEncoder)
					if err != nil {
						return nil, err
					}
				}
				if needInput && state.errorCount() == itemErrCount {
					// checks of List(NestedObject(...).Check(...)); they and the
					// checks around the list see the item before its manipulators
					itemInput := objectCheckInput(tmpChain.(*chainState))
					itemInputs = append(itemInputs, listInput.include(itemInput))
					if err = itemInput.run(rule.itemChecks, key); err != nil {
						if err = state.fail(path.item(index), err); err != nil {
							return nil, err
						}
					}
				}
				// The item chain is detached from the root chain, so run its
				// manipulators and unique checks locally — otherwise they are
				// silently skipped by the root-level traversal in RunValidate.
				position := len(manipulated)
				manipulated = append(manipulated, nil)
				finishItem := func() error {
					before := state.errorCount()
					if err := finishChain(tmpChain, itemState.errs); err != nil {
						return err
					}
					if state.errorCount() > before {
						finishFailed = true
					}
					if finishFailed || state.errorCount() > errCount {
						return nil // the run fails, so the data is not needed
					}
					// collect validated/manipulated item data back into the slice
					itemMapFull := tmpChain.GetResult().ToMap()
					filtered := make(map[string]interface{})
					for keyAllowed := range itemRules {
						if val, ok := itemMapFull[keyAllowed]; ok {
							filtered[keyAllowed] = val
						}
					}
					manipulated[position] = filtered
					return nil
				}
				if queue != nil {
					finishItems = append(finishItems, finishItem)
				} else if err = finishItem(); err != nil {
					return nil, err
				}
			} else if rule.List != nil && rule.Object != nil && !rule.Any {
				// validateField already reported this non-object item
				continue
			} else {
				// Fallback: treat as primitive element; validate against parent rule flags (e.g., UUID, Email)
				tmpRule := rule
				tmpRule.Object = nil
				tmpRule.ListObject = nil
				tmpRule.List = nil
				tmpRule.Checks = nil
				if !rule.Any {
					// Null and the conditional rules are about the list itself
					tmpRule.Null = false
					tmpRule.RequiredIf, tmpRule.RequiredWithout = nil, nil
				}
				tmpPayload := map[string]interface{}{key: xRes}
				if _, err := validate(key, tmpPayload, tmpRule, fromJSONEncoder); err != nil {
					if tmpRule.Type == reflect.Invalid && CodeOf(err) == CodeInvalidRule {
						// the rule expects an object, so the item is what is wrong
						if rule.CustomMsg.OnTypeNotMatch != nil {
							err = withCode(CodeInvalidType, err)
						} else {
							err = buildErrorMessage(CodeInvalidType, key, "is not valid object")
						}
					}
					if err = state.fail(path.item(index), err); err != nil {
						return nil, err
					}
				} else if needInput {
					itemInput, err := newCheckInput(xRes, tmpRule, key, nil)
					if err != nil {
						if err = state.fail(path.item(index), err); err != nil {
							return nil, err
						}
					}
					itemInputs = append(itemInputs, listInput.include(itemInput))
				}
				manipulated = append(manipulated, xRes)
			}
		}
		// Min/Max on a list-of-objects rule constrain the item count
		if err := validateItemCount(int64(len(listRes)), rule.Min, rule.Max, rule.CustomMsg, key); err != nil {
			if err = state.fail(path, err); err != nil {
				return nil, err
			}
		}
		if state.errorCount() > errCount {
			// Without a value, manipulators and unique checks skip this list.
			cChain.SetValue(nil)
		} else {
			cChain.SetValue(manipulated)
			if needInput {
				listInput.value = itemInputs
				node.input = listInput
				queue.steps = append(queue.steps, func() error {
					for _, finishItem := range finishItems {
						if err := finishItem(); err != nil {
							return err
						}
					}
					if finishFailed {
						cChain.SetValue(nil)
					}
					return nil
				})
			}
		}
	}

	// Checks of a rule with fields wait until the fields are valid
	if rule.hasFields() && itemsValid && state.errorCount() == fieldErrCount {
		if err = node.input.run(rule.Checks, key); err != nil {
			if err = state.fail(path, err); err != nil {
				return nil, err
			}
			cChain.SetValue(nil)
		}
	}
	if ownsQueue {
		if err = queue.run(); err != nil {
			return nil, err
		}
	}

	return res, nil
}

// ValidateValue validates a single value against the given rules without field context
// This is the core validation logic that can be reused for different scenarios
// NestedObject and ListOfObject rules also check the fields inside, and the result
// holds only the declared keys, as with RunValidate. RequiredIf, RequiredWithout
// and UniqueFrom of the rule itself are ignored, because there are no other fields.
// field parameter is optional - if not provided, "value" will be used in error messages
func ValidateValue(data interface{}, validator Rules, dataFrom LoadFromType, field ...string) (interface{}, error) {
	// Use provided field name or default to "value"
	fieldName := "value"
	if len(field) > 0 && field[0] != "" {
		fieldName = field[0]
	}

	if validator.Object != nil || validator.ListObject != nil {
		return validateObjectValue(data, validator, loadFromType(dataFrom), fieldName)
	}
	return validateValueInternal(data, validator, loadFromType(dataFrom), fieldName, nil)
}

// validateObjectValue checks a rule that has rules for the fields inside it. It
// uses the same steps as RunValidate, so the result is the same as well: only
// declared keys, with manipulators applied.
func validateObjectValue(data interface{}, validator Rules, dataFrom loadFromType, field string) (interface{}, error) {
	// These need the other fields of a payload, which a single value lacks.
	validator.RequiredIf, validator.RequiredWithout, validator.Unique = nil, nil, nil
	chain := newChainer().SetKey(chainKey)
	payload := map[string]interface{}{field: data}
	res, err := validateRecursive(chain, nil, newWrapperRunState(), field, payload, validator, dataFrom)
	if err != nil {
		return nil, err
	}
	if err = finishChain(chain, nil); err != nil {
		return nil, err
	}
	for _, value := range chain.GetResult().ToMap() {
		return value, nil // the chain holds this one field
	}
	return res, nil
}

// validate is the core field validator used across the package and tests
func validate(field string, dataTemp map[string]interface{}, validator Rules, dataFrom loadFromType) (interface{}, error) {
	return validateField(field, dataTemp, validator, dataFrom, nil)
}

// itemErrorFunc receives the error of one list element. When it returns nil,
// validation goes on with the next element.
type itemErrorFunc func(index int, err error) error

// validateField is validate with an optional handler for list element errors.
// Without a handler the first bad element ends the validation.
func validateField(field string, dataTemp map[string]interface{}, validator Rules, dataFrom loadFromType, onItemError itemErrorFunc) (interface{}, error) {
	// Handle RequiredWithout and RequiredIf fields by setting Null to true
	if len(validator.RequiredWithout) > 0 || len(validator.RequiredIf) > 0 {
		validator.Null = true
	}

	// Extract the data value for the field
	data := dataTemp[field]

	// Use the internal validation function
	return validateValueInternal(data, validator, dataFrom, field, onItemError)
}

// buildErrorMessage creates a natural error message based on field name
func buildErrorMessage(code ErrorCode, field string, message string) error {
	if field == "value" {
		// For default field, use more natural message without "field" prefix
		return withCode(code, errors.New(message))
	}
	// For specific fields, use the traditional format
	return withCode(code, errors.New("the field '"+field+"' "+message))
}

// buildErrorMessagef creates a natural error message with formatting
func buildErrorMessagef(code ErrorCode, field string, format string, args ...interface{}) error {
	message := fmt.Sprintf(format, args...)
	if field == "value" {
		return withCode(code, errors.New(message))
	}
	return withCode(code, fmt.Errorf("the field '%s' "+format, append([]interface{}{field}, args...)...))
}

func belowMinError(code ErrorCode, field string, min int64) error {
	return buildErrorMessage(code, field, limitText(code, "at least", min))
}

func aboveMaxError(code ErrorCode, field string, max int64) error {
	return buildErrorMessage(code, field, limitText(code, "at most", max))
}

// limitText words a Min/Max error after what the limit counts.
func limitText(code ErrorCode, bound string, limit int64) string {
	text := fmt.Sprintf("%s %d", bound, limit)
	unit := ""
	switch code {
	case CodeTooShort, CodeTooLong:
		unit = " character"
	case CodeTooFewItems, CodeTooManyItems:
		unit = " item"
	default:
		return "should be " + text
	}
	if limit != 1 {
		unit += "s"
	}
	return "should have " + text + unit
}

// checkRegexRule rejects a regex on a type that is not text. A regex replaces
// the type check, so Int().Regex(...) would accept text and refuse numbers.
func checkRegexRule(validator Rules, field string) error {
	if validator.RegexString == "" || validator.Type == reflect.Invalid || validator.Type == reflect.String {
		return nil
	}
	return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: Regex needs Str(), not '"+validator.Type.String()+"'")
}

// validateValueInternal contains the actual validation logic
func validateValueInternal(data interface{}, validator Rules, dataFrom loadFromType, field string, onItemError itemErrorFunc) (interface{}, error) {
	var sliceData []interface{}
	if onItemError == nil {
		onItemError = func(_ int, err error) error { return err }
	}

	// null validation
	if !validator.Null && data == nil {
		if field == "value" {
			return nil, withCode(CodeRequired, errors.New("value is required"))
		}
		return nil, withCode(CodeRequired, errors.New("we need '"+field+"' field"))
	} else if validator.Null && data == nil {
		if !validator.NilIfNull && validator.IfNull != nil {
			// A default value goes through the same validation as any other
			// value — an invalid default is a rule error, not a silent bypass.
			if validator.File {
				// The default is set by the developer, not sent as JSON
				dataFrom = fromMapString
			}
			res, err := validateValueInternal(validator.IfNull, validator, dataFrom, field, func(index int, itemErr error) error {
				return onItemError(index, asRuleError(itemErr))
			})
			return res, asRuleError(err)
		}
		return nil, nil
	}

	if err := checkTimeRule(validator, field); err != nil {
		return nil, err
	}
	if err := checkRegexRule(validator, field); err != nil {
		return nil, err
	}
	if err := checkFileRule(validator, field); err != nil {
		return nil, err
	}

	// Any() short-circuit: skip all type/format/range checks. The field is
	// already known to be present (null check above passed), so we return
	// the value verbatim for downstream Bind. List(Any()) is not short-circuited:
	// its elements are free, but the container itself must still be a list.
	if validator.Any && validator.List == nil {
		if !validator.hasFields() {
			if err := checkValue(data, validator, validator.Checks, field, nil); err != nil {
				return nil, err
			}
		}
		return data, nil
	}

	//if validator.ListObject != nil {
	//	res, err := toInterfaceSlice(data)
	//	if err != nil {
	//		return nil, buildErrorMessage(field, "is not valid object")
	//	}
	//	return res, nil
	//}

	// Keep original element-kind before any normalization
	originalElementKind := validator.Type

	// Pre-normalize list types to slice kind
	if validator.ListObject != nil || validator.List != nil {
		validator.Type = reflect.Slice
	}

	// Support legacy ListObject when List is not provided: enforce slice and return elements
	if validator.ListObject != nil && validator.List == nil {
		s, ok := toInterfaceSlice(data)
		if !ok {
			return nil, buildErrorMessage(CodeInvalidType, field, "is not valid list object")
		}
		for index, it := range s {
			s[index] = toItemObject(it, validator.ListObject)
		}
		return s, nil
	}

	// validatorType type validation
	dataType := reflect.TypeOf(data).Kind()
	handleIntOnHttpJson := integerCoercion(dataFrom, validator.Type, dataType)
	customData := !(!validator.UUID &&
		!validator.IPV4 &&
		!validator.IPV4Network &&
		!validator.UUIDToString &&
		!validator.IPv4OptionalPrefix &&
		!validator.Email &&
		!validator.isTimeRule() &&
		validator.Enum == nil &&
		validator.Object == nil &&
		validator.ListObject == nil &&
		!validator.AnonymousObject &&
		!validator.File &&
		validator.RegexString == "")

	//if dataType == reflect.Slice && !validator.Null && len(toInterfaceSlice(data)) == 0 {
	//	//if dataType == reflect.Slice && !validator.Null {
	//	return nil, errors.New("you need to input validatorType in '" + field + "' field")
	//}

	if dataType != validator.Type && !customData && !handleIntOnHttpJson {
		if coercesNumbers(dataFrom) && isIntegerKind(validator.Type) {
			validator.Type = reflect.Int
		}
		code := CodeInvalidType
		if validator.Type == reflect.Invalid {
			code = CodeInvalidRule // the rule has no type, so no value can match
		}
		if validator.CustomMsg.OnTypeNotMatch != nil {
			return nil, buildMessage(code, *validator.CustomMsg.OnTypeNotMatch, MessageMeta{
				Field:        &field,
				ExpectedType: &validator.Type,
				ActualType:   &dataType,
			})
		}
		return nil, buildErrorMessage(code, field, "should be '"+validator.Type.String()+"'")
	}

	// Integer rules must reject fractional values from coerced sources (JSON
	// and forms decode numbers loosely). Integral floats still pass, so
	// {"qty": 2} binds fine while {"qty": 2.5} fails here instead of at Bind.
	if handleIntOnHttpJson && isIntegerKind(validator.Type) && (dataType == reflect.Float32 || dataType == reflect.Float64) {
		if num := numericAsFloat64(data); num != math.Trunc(num) {
			if validator.CustomMsg.OnTypeNotMatch != nil {
				return nil, buildMessage(CodeInvalidType, *validator.CustomMsg.OnTypeNotMatch, MessageMeta{
					Field:        &field,
					ExpectedType: &validator.Type,
					ActualType:   &dataType,
				})
			}
			return nil, buildErrorMessage(CodeInvalidType, field, "should be '"+validator.Type.String()+"'")
		}
	}

	// Early list handling to avoid container-level regex/enum/type checks
	if validator.List != nil {
		sliceDataX, ok := toInterfaceSlice(data)
		if !ok {
			return nil, buildErrorMessage(CodeInvalidType, field, "is not valid list")
		}

		// List(Any()): only the container is constrained; elements (including
		// nulls) stay unchecked and the value is preserved verbatim.
		if validator.Any {
			allValid := true
			for index, it := range sliceDataX {
				if _, isObject := it.(map[string]interface{}); isObject && validator.hasFields() {
					continue // checked after its fields
				}
				if err := checkValue(it, Rules{Any: true}, validator.itemChecks, field, nil); err != nil {
					allValid = false
					if err = onItemError(index, err); err != nil {
						return nil, err
					}
				}
			}
			if err := validateListContainer(sliceDataX, validator, field, allValid); err != nil {
				return nil, err
			}
			if allValid && !validator.hasFields() {
				if err := checkValue(sliceDataX, validator, validator.Checks, field, onItemError); err != nil {
					return nil, err
				}
			}
			return data, nil
		}

		// List of objects via Object rules or legacy ListObject
		if validator.Object != nil || validator.ListObject != nil {
			// ensure elements are objects for Object rules
			if validator.Object != nil {
				for index, it := range sliceDataX {
					it = toItemObject(it, validator.Object)
					sliceDataX[index] = it
					if _, ok := it.(map[string]interface{}); !ok {
						err := buildErrorMessage(CodeInvalidType, field, "is not valid list object")
						if err = onItemError(index, err); err != nil {
							return nil, err
						}
					}
				}
			}
			return sliceDataX, nil
		}

		// Primitive list: validate each element
		allValid := true
		for index, it := range sliceDataX {
			converted, err := validateListElement(it, validator, originalElementKind, dataFrom, field)
			if err != nil {
				allValid = false
				if err = onItemError(index, err); err != nil {
					return nil, err
				}
				continue
			}
			// Only date rules return converted elements; other lists keep the
			// original ones, except for a null item with a default. sliceDataX
			// is a copy, so the input does not change.
			if validator.isTimeRule() || it == nil {
				sliceDataX[index] = converted
			}
		}
		if err := validateListContainer(sliceDataX, validator, field, allValid); err != nil {
			return nil, err
		}
		if allValid {
			rule := validator
			rule.Type = originalElementKind
			if err := checkValue(sliceDataX, rule, validator.Checks, field, defaultItemErrors(data, onItemError)); err != nil {
				return nil, err
			}
		}
		return sliceDataX, nil
	}

	if validator.File {
		// JSON cannot carry a file, so plain JSON here is unvalidated input
		if (dataFrom == fromHttpJson || dataFrom == fromJSONEncoder) && isPlainJSONValue(data) {
			return nil, invalidFileError(data, validator, field)
		}
		if err := validateFile(data, validator, field); err != nil {
			return nil, err
		}
		if err := checkValue(data, validator, validator.Checks, field, nil); err != nil {
			return nil, err
		}
		//this will return FileRequest
		return data, nil
	}

	// Format checks below may convert `result` (e.g. UUID → uuid.UUID) but
	// never return early, so Min/Max keep applying to the original value.
	result := data

	if validator.RegexString != "" {
		if dataType != reflect.String {
			if validator.CustomMsg.OnRegexString != nil {
				return nil, buildMessage(CodeInvalidType, *validator.CustomMsg.OnRegexString, MessageMeta{Field: &field})
			}
			return nil, buildErrorMessage(CodeInvalidType, field, "should be string")
		}
		regex, err := regexp.Compile(validator.RegexString)
		if err != nil {
			return nil, withCode(CodeInvalidRule, err)
		}
		strData, _ := asString(data)
		if !regex.MatchString(strData) {
			if validator.CustomMsg.OnRegexString != nil {
				return nil, buildMessage(CodePatternMismatch, *validator.CustomMsg.OnRegexString, MessageMeta{Field: &field})
			}
			return nil, buildErrorMessage(CodePatternMismatch, field, "is not valid regex")
		}
	}

	if validator.Enum != nil {
		if err := validateEnumValue(data, dataType, validator, field); err != nil {
			return nil, err
		}
	}

	if validator.UUIDToString {
		validator.UUID = true
	}

	if validator.UUID {
		errMsg := buildErrorMessage(CodeInvalidUUID, field, "is not valid uuid")
		stringUuid, ok := asString(data)
		if !ok {
			return nil, errMsg
		}
		dataUuid, err := uuid.Parse(stringUuid)
		if err != nil {
			return nil, errMsg
		}
		if validator.UUIDToString {
			result = stringUuid
		} else {
			result = dataUuid
		}
	}

	if validator.Email {
		strData, ok := asString(data)
		if !ok || !isEmail(strData) {
			return nil, buildErrorMessage(CodeInvalidEmail, field, "is not valid email")
		}
	}

	if validator.IPV4 {
		errMsg := buildErrorMessage(CodeInvalidIP, field, "is not valid IP")
		stringIp, ok := asString(data)
		if !ok {
			return nil, errMsg
		}
		if !isIPv4Valid(stringIp) {
			return nil, errMsg
		}
		result = stringIp
	}

	if validator.IPV4Network {
		errMsg := buildErrorMessage(CodeInvalidIPNetwork, field, "is not valid IP Network")
		stringIp, ok := asString(data)
		if !ok {
			return nil, errMsg
		}
		if !isIPv4NetworkValid(stringIp) {
			return nil, errMsg
		}
		result = stringIp
	}

	if validator.IPv4OptionalPrefix {
		errMsg := buildErrorMessage(CodeInvalidIP, field, "is not valid IP")
		stringIp, ok := asString(data)
		if !ok {
			return nil, errMsg
		}
		splitIp := strings.Split(stringIp, "/")
		if len(splitIp) > 2 {
			return nil, errMsg
		}
		if !isIPv4Valid(splitIp[0]) {
			return nil, errMsg
		}
		if len(splitIp) == 2 {
			prefix, err := strconv.Atoi(splitIp[1])
			if err != nil {
				return nil, errMsg
			}
			if prefix < 0 || prefix > 32 {
				return nil, errMsg
			}
		}
		result = stringIp
	}

	if validator.isTimeRule() {
		t, err := validateTimeValue(data, validator, dataFrom, field)
		if err != nil {
			return nil, err
		}
		result = t
	}

	// legacy ListObject fallback occurs via early list handling
	if validator.AnonymousObject || validator.Object != nil {
		res, err := toMapStringInterface(data)
		if err != nil {
			return nil, buildErrorMessage(CodeInvalidType, field, "is not valid object")
		}
		// every source needs this: a Default can hold time.Time values
		if validator.Object != nil {
			restoreTimes(res, data, validator.Object)
		} else if err := checkValue(res, validator, validator.Checks, field, nil); err != nil {
			return nil, err
		}
		return res, nil
	}

	// Ensure sliceData is available for legacy slice length checks
	if sliceData == nil && data != nil && reflect.TypeOf(data).Kind() == reflect.Slice {
		if s, ok := toInterfaceSlice(data); ok {
			sliceData = s
		}
	}

	if validator.Min != nil && data != nil {
		var isErr bool
		var actualLength interface{}
		err := belowMinError(belowMinCode(dataType), field, *validator.Min)
		if reflect.String == dataType {
			strData, _ := asString(data)
			if total := utf8.RuneCountInString(strData); int64(total) < *validator.Min {
				isErr = true
				actualLength = int64(total)
			}
		} else if isIntegerFamily(dataType) {
			switch {
			case dataType == reflect.Float32 || dataType == reflect.Float64:
				// Compare floats without int64 truncation so 3.9 does not pass Max=3
				num := reflect.ValueOf(data).Float()
				if num < float64(*validator.Min) || math.IsNaN(num) {
					isErr = true
					actualLength = floatLength(num)
				}
			case isUintKind(dataType):
				// Compare in uint64 space: int64(v.Uint()) wraps huge values negative
				u := reflect.ValueOf(data).Uint()
				if *validator.Min >= 0 && u < uint64(*validator.Min) {
					isErr = true
					actualLength = u
				}
			default:
				num := extractInteger(data)
				if num < *validator.Min {
					isErr = true
					actualLength = num
				}
			}
		} else if reflect.Slice == dataType {
			total := int64(len(sliceData))
			if total < *validator.Min {
				isErr = true
				actualLength = total
			}
		}

		if isErr {
			if validator.CustomMsg.OnMin != nil {
				return nil, buildMessage(belowMinCode(dataType), *validator.CustomMsg.OnMin, MessageMeta{
					Field:             &field,
					ExpectedMinLength: SetTotal(*validator.Min),
					ActualLength:      anyPtr(actualLength),
				})
			}
			return nil, err
		}
	}

	if validator.Max != nil && data != nil {
		var isErr bool
		var actualLength interface{}
		err := aboveMaxError(aboveMaxCode(dataType), field, *validator.Max)
		if reflect.String == dataType {
			strData, _ := asString(data)
			if total := utf8.RuneCountInString(strData); int64(total) > *validator.Max {
				isErr = true
				actualLength = int64(total)
			}
		} else if isIntegerFamily(dataType) {
			switch {
			case dataType == reflect.Float32 || dataType == reflect.Float64:
				// Compare floats without int64 truncation so 3.9 does not pass Max=3
				num := reflect.ValueOf(data).Float()
				if num > float64(*validator.Max) || math.IsNaN(num) {
					isErr = true
					actualLength = floatLength(num)
				}
			case isUintKind(dataType):
				// Compare in uint64 space: int64(v.Uint()) wraps huge values negative
				u := reflect.ValueOf(data).Uint()
				if *validator.Max < 0 || u > uint64(*validator.Max) {
					isErr = true
					actualLength = u
				}
			default:
				num := extractInteger(data)
				if num > *validator.Max {
					isErr = true
					actualLength = num
				}
			}
		} else if reflect.Slice == dataType {
			total := int64(len(sliceData))
			if total > *validator.Max {
				isErr = true
				actualLength = total
			}
		}

		if isErr {
			if validator.CustomMsg.OnMax != nil {
				return nil, buildMessage(aboveMaxCode(dataType), *validator.CustomMsg.OnMax, MessageMeta{
					Field:             &field,
					ExpectedMaxLength: SetTotal(*validator.Max),
					ActualLength:      anyPtr(actualLength),
				})
			}
			return nil, err
		}
	}

	if err := checkValue(result, validator, validator.Checks, field, nil); err != nil {
		return nil, err
	}
	return result, nil
}

// validateListElement checks one element of a primitive list. elementKind is the
// declared kind of the elements. It returns the validated element.
func validateListElement(it interface{}, validator Rules, elementKind reflect.Kind, dataFrom loadFromType, field string) (interface{}, error) {
	var elementMinPtr, elementMaxPtr *int64
	var nullable bool
	if lr, ok := validator.List.(*rulesWrapper); ok {
		// Treat ListRules.Min/Max as element content length constraints (string only)
		elementMinPtr = lr.ListRules.Min
		elementMaxPtr = lr.ListRules.Max
		nullable = lr.ListRules.NullableItems
		if def := lr.ListRules.itemDefault; it == nil && nullable && def != nil && !validator.NilIfNull {
			// checked like any other element, so its limits apply as well
			res, err := validateListElement(def, validator, elementKind, dataFrom, field)
			return res, asRuleError(err)
		}
	}
	tmpRule := validator
	tmpRule.IfNull = nil // the default of the list, not of its elements
	tmpRule.List = nil
	tmpRule.ListObject = nil
	tmpRule.Object = nil
	// Checks on this rule are about the list itself
	tmpRule.Checks, tmpRule.itemChecks = validator.itemChecks, nil
	// Null on this rule is about the list itself
	tmpRule.Null = nullable
	// restore element type for per-item validation
	tmpRule.Type = elementKind
	// By default, do not carry container Min/Max into element checks
	tmpRule.Min = nil
	tmpRule.Max = nil
	// Apply element content constraints (pre-check) for string and numeric elements
	if it != nil {
		gotKind := reflect.TypeOf(it).Kind()
		// Resolve effective element kind: explicit Type if provided, else infer from value
		effectiveKind := elementKind
		if effectiveKind == reflect.Invalid {
			effectiveKind = gotKind
		}
		// String length constraints
		if effectiveKind == reflect.String && gotKind == reflect.String {
			strItem, _ := asString(it)
			if elementMinPtr != nil {
				actualLen := int64(utf8.RuneCountInString(strItem))
				if actualLen < *elementMinPtr {
					if validator.CustomMsg.OnMin != nil {
						return nil, buildMessage(CodeTooShort, *validator.CustomMsg.OnMin, MessageMeta{
							Field:             &field,
							ExpectedMinLength: elementMinPtr,
							ActualLength:      anyPtr(actualLen),
						})
					}
					return nil, belowMinError(CodeTooShort, field, *elementMinPtr)
				}
			}
			if elementMaxPtr != nil {
				actualLen := int64(utf8.RuneCountInString(strItem))
				if actualLen > *elementMaxPtr {
					if validator.CustomMsg.OnMax != nil {
						return nil, buildMessage(CodeTooLong, *validator.CustomMsg.OnMax, MessageMeta{
							Field:             &field,
							ExpectedMaxLength: elementMaxPtr,
							ActualLength:      anyPtr(actualLen),
						})
					}
					return nil, aboveMaxError(CodeTooLong, field, *elementMaxPtr)
				}
			}
		}
		// Numeric value constraints
		if isIntegerFamily(effectiveKind) && isIntegerFamily(gotKind) {
			// normalize to float64 for comparison (named-type safe)
			num := numericAsFloat64(it)
			if elementMinPtr != nil && (num < float64(*elementMinPtr) || math.IsNaN(num)) {
				if validator.CustomMsg.OnMin != nil {
					actualLen := floatLength(num)
					return nil, buildMessage(CodeTooSmall, *validator.CustomMsg.OnMin, MessageMeta{
						Field:             &field,
						ExpectedMinLength: elementMinPtr,
						ActualLength:      anyPtr(actualLen),
					})
				}
				return nil, belowMinError(CodeTooSmall, field, *elementMinPtr)
			}
			if elementMaxPtr != nil && (num > float64(*elementMaxPtr) || math.IsNaN(num)) {
				if validator.CustomMsg.OnMax != nil {
					actualLen := floatLength(num)
					return nil, buildMessage(CodeTooLarge, *validator.CustomMsg.OnMax, MessageMeta{
						Field:             &field,
						ExpectedMaxLength: elementMaxPtr,
						ActualLength:      anyPtr(actualLen),
					})
				}
				return nil, aboveMaxError(CodeTooLarge, field, *elementMaxPtr)
			}
		}
	}
	// Pre-check element type mismatch to craft a clearer wording
	// Only when element Type is explicitly set (avoid interfering with Enum/UUID/Regex-only rules)
	if it != nil && tmpRule.Type != reflect.Invalid {
		gotKind := reflect.TypeOf(it).Kind()
		expectedKind := tmpRule.Type
		allowIntCoerce := integerCoercion(dataFrom, expectedKind, gotKind)
		if gotKind != expectedKind && !allowIntCoerce {
			// Map kind to human-friendly noun (e.g., int/uint -> integer)
			noun := expectedKind.String()
			if isIntegerKind(expectedKind) {
				noun = "integer"
			}
			return nil, buildErrorMessagef(CodeInvalidType, field, "should be %s", noun)
		}
	}

	// Recursive validation for each element
	return validateValueInternal(it, tmpRule, dataFrom, field, nil)
}

// validateListContainer checks the constraints that belong to a primitive list
// itself rather than to its elements: item count and ListRules.Unique.
// Pass checkUnique=false when an element is invalid: such elements can be large
// objects or lists, which are slow to compare.
func validateListContainer(items []interface{}, validator Rules, field string, checkUnique bool) error {
	lr, hasListRules := validator.List.(*rulesWrapper)
	// List(elem) moves the element's CustomMsg to this rule. When the element has
	// its own limit, OnMin/OnMax describe that limit, not the item count.
	countMsg := validator.CustomMsg
	if (hasListRules && lr.ListRules.Min != nil) || validator.MinTime != nil {
		countMsg.OnMin = nil
	}
	if (hasListRules && lr.ListRules.Max != nil) || validator.MaxTime != nil {
		countMsg.OnMax = nil
	}
	// list-size Min/Max come from outer rule (container size)
	if err := validateItemCount(int64(len(items)), validator.Min, validator.Max, countMsg, field); err != nil {
		return err
	}
	// enforce element uniqueness when declared via ListRules.Unique
	if checkUnique && hasListRules && lr.ListRules.Unique && validator.isTimeRule() {
		items = timeKeys(items)
	}
	if checkUnique && hasListRules && lr.ListRules.Unique && hasDuplicates(items) {
		if validator.CustomMsg.OnUnique != nil {
			return buildMessage(CodeDuplicateItems, *validator.CustomMsg.OnUnique, MessageMeta{Field: &field})
		}
		return buildErrorMessage(CodeDuplicateItems, field, "values must be unique")
	}
	return nil
}

// validateItemCount checks how many items a list holds.
func validateItemCount(count int64, min, max *int64, msg CustomMsg, field string) error {
	if min != nil && count < *min {
		if msg.OnMin != nil {
			return buildMessage(CodeTooFewItems, *msg.OnMin, MessageMeta{
				Field:             &field,
				ExpectedMinLength: min,
				ActualLength:      anyPtr(count),
			})
		}
		return belowMinError(CodeTooFewItems, field, *min)
	}
	if max != nil && count > *max {
		if msg.OnMax != nil {
			return buildMessage(CodeTooManyItems, *msg.OnMax, MessageMeta{
				Field:             &field,
				ExpectedMaxLength: max,
				ActualLength:      anyPtr(count),
			})
		}
		return aboveMaxError(CodeTooManyItems, field, *max)
	}
	return nil
}

// hasDuplicates reports whether two items are reflect.DeepEqual. Scalars are
// looked up in a set, because comparing every pair takes minutes on a large
// list. Only the remaining items (objects, nested lists) are compared in pairs.
func hasDuplicates(items []interface{}) bool {
	scalars := make(map[interface{}]struct{}, len(items))
	var others []interface{}
	for _, item := range items {
		if !isScalar(item) {
			for _, other := range others {
				if reflect.DeepEqual(item, other) {
					return true
				}
			}
			others = append(others, item)
			continue
		}
		if _, seen := scalars[item]; seen {
			return true
		}
		scalars[item] = struct{}{}
	}
	return false
}

// isScalar reports whether == on the value means the same as reflect.DeepEqual,
// which also makes it safe to use as a map key.
func isScalar(value interface{}) bool {
	if value == nil {
		return true
	}
	kind := reflect.TypeOf(value).Kind()
	return kind == reflect.String || kind == reflect.Bool || isIntegerFamily(kind)
}

// validateEnumValue checks `data` against the rule's Enum configuration.
// A misconfigured enum (nil or non-slice Items) is a rule error — it used to
// silently disable the enum check (or panic on nil Items).
func validateEnumValue(data interface{}, dataType reflect.Kind, validator Rules, field string) error {
	// build enum error message with custom or default text
	buildEnumErrorMessage := func(enumValues interface{}, enumType reflect.Type, actualType reflect.Kind) error {
		if validator.CustomMsg.OnEnumValueNotMatch != nil {
			expectedType := enumType.Elem().Kind()
			actualValue := fmt.Sprintf("%v", data)
			enumValuesStr := fmt.Sprintf("%v", enumValues)
			return buildMessage(CodeNotInEnum, *validator.CustomMsg.OnEnumValueNotMatch, MessageMeta{
				Field:        &field,
				ExpectedType: &expectedType,
				ActualType:   &actualType,
				ActualValue:  &actualValue,
				EnumValues:   &enumValuesStr,
			})
		}
		return buildErrorMessagef(CodeNotInEnum, field, "value is not in enum list%v", enumValues)
	}

	enumType := reflect.TypeOf(validator.Enum.Items)
	if enumType == nil || enumType.Kind() != reflect.Slice {
		return buildErrorMessage(CodeInvalidRule, field, "has an invalid enum configuration: items must be a slice")
	}
	enumValue := reflect.ValueOf(validator.Enum.Items)
	elemKind := enumType.Elem().Kind()

	// Integer-family enums accept any integer-family value regardless of
	// concrete or named type, from any source (map, JSON, form). Values
	// are compared numerically so int64(2) matches IntEnum(1,2,3).
	if isIntegerFamily(elemKind) && isIntegerFamily(dataType) {
		dataNum := numericAsFloat64(data)
		isFloatEnum := elemKind == reflect.Float32 || elemKind == reflect.Float64
		// an integer enum cannot match a fractional value
		if !isFloatEnum && dataNum != float64(int64(dataNum)) {
			return buildErrorMessage(CodeInvalidType, field, "should be '"+elemKind.String()+"'")
		}
		var matched bool
		for i := 0; i < enumValue.Len(); i++ {
			if numericAsFloat64(enumValue.Index(i).Interface()) == dataNum {
				matched = true
				break
			}
		}
		if !matched {
			return buildEnumErrorMessage(validator.Enum.Items, enumType, dataType)
		}
		return nil
	}

	if dataType != elemKind {
		code := CodeInvalidType
		if elemKind != reflect.String && !isIntegerFamily(elemKind) {
			code = CodeInvalidRule // no value can match an enum of this type
		}
		// Use custom message for type mismatch if available, otherwise use custom enum message or default
		if validator.CustomMsg.OnTypeNotMatch != nil {
			expectedType := elemKind
			return buildMessage(code, *validator.CustomMsg.OnTypeNotMatch, MessageMeta{
				Field:        &field,
				ExpectedType: &expectedType,
				ActualType:   &dataType,
			})
		}
		return withCode(code, buildEnumErrorMessage(validator.Enum.Items, enumType, dataType))
	}

	switch dataType {
	case reflect.String:
		var values []string
		for i := 0; i < enumValue.Len(); i++ {
			values = append(values, enumValue.Index(i).String())
		}
		strData, _ := asString(data)
		if !valueInList[string](values, strData, isEqualString) {
			return buildEnumErrorMessage(values, enumType, dataType)
		}
	default:
		return buildErrorMessagef(CodeInvalidRule, field, "enum is not supported for type '%s'", dataType.String())
	}
	return nil
}

func SetTotal(total int64) *int64 {
	return &total
}

func SetMessage(msg string) *string { return &msg }

// anyPtr boxes a value into *interface{} for MessageMeta length fields that may
// hold int64 or uint64, so huge uint64 values format without int64 overflow.
func anyPtr(v interface{}) *interface{} { return &v }

// floatLength is the ${actual_length} of a float. NaN has no integer form, so it
// is reported as is.
func floatLength(num float64) interface{} {
	if math.IsNaN(num) {
		return num
	}
	return int64(num)
}

func toInterfaceSlice(slice interface{}) ([]interface{}, bool) {

	s := reflect.ValueOf(slice)
	if s.Kind() != reflect.Slice {
		return nil, false
	}

	if s.IsNil() {
		return nil, true
	}

	ret := make([]interface{}, s.Len())

	for i := 0; i < s.Len(); i++ {
		ret[i] = s.Index(i).Interface()
	}

	return ret, true
}

// toItemObject converts a list item such as a struct or map[string]string to
// map[string]interface{}, as NestedObject does for a single value. Any other item
// is returned as it is.
func toItemObject(item interface{}, wrapper RulesWrapper) interface{} {
	if _, ok := item.(map[string]interface{}); ok {
		return item
	}
	v := reflect.ValueOf(item)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Map && v.Kind() != reflect.Struct {
		return item
	}
	object, err := toMapStringInterface(item)
	if err != nil || object == nil {
		return item
	}
	restoreTimes(object, item, wrapper)
	return object
}

func toMapStringInterface(data interface{}) (map[string]interface{}, error) {
	m, ioData := data, new(bytes.Buffer)
	var res map[string]interface{}
	err := json.NewEncoder(ioData).Encode(&m)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(ioData)
	// UseNumber keeps integer literals beyond float64's exact range intact;
	// normalizeJSONNumbers then restores plain Go types.
	decoder.UseNumber()
	err = decoder.Decode(&res)
	if err != nil {
		return nil, err
	}
	normalizeJSONNumbers(res)
	return res, nil
}

func extractInteger(data interface{}) int64 {
	v := reflect.ValueOf(data)
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(v.Uint())
	case reflect.Float32, reflect.Float64:
		return int64(v.Float())
	}
	return 0
}

// asString extracts a string from data that may hold a named string type
// (e.g. type ID string). A hard data.(string) assertion panics on named
// types even though their reflect.Kind matches.
func asString(data interface{}) (string, bool) {
	if s, ok := data.(string); ok {
		return s, true
	}
	v := reflect.ValueOf(data)
	if v.Kind() == reflect.String {
		return v.String(), true
	}
	return "", false
}

// numericAsFloat64 converts any integer-family value (including named types)
// to float64 for comparison purposes.
func numericAsFloat64(data interface{}) float64 {
	v := reflect.ValueOf(data)
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(v.Uint())
	case reflect.Float32, reflect.Float64:
		return v.Float()
	}
	return 0
}

// isUintKind reports whether k is an unsigned integer kind. Unsigned values
// need their own comparison path: int64(v.Uint()) wraps values above
// math.MaxInt64 to negative, silently defeating Min/Max checks.
func isUintKind(k reflect.Kind) bool {
	switch k {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}

func getAllKeys(data map[string]interface{}) (allKeysInMap []string) {
	for key, _ := range data {
		allKeysInMap = append(allKeysInMap, key)
	}
	return
}

// maxExactFloatInt64 is the largest magnitude int64 that float64 represents
// exactly (2^53). Integer values beyond it lose precision through float64.
const maxExactFloatInt64 = int64(1) << 53

// formMaxMemory is how much of a multipart body is kept in memory while parsing;
// it matches the limit net/http uses inside FormValue and FormFile.
const formMaxMemory = 32 << 20

// sortedKeys returns the rule keys in deterministic order so validation — and
// therefore "the first error" — no longer depends on Go's randomized map
// iteration.
func sortedKeys(m map[string]Rules) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// sortedDataKeys returns the keys of a payload in a fixed order.
func sortedDataKeys(data map[string]interface{}) []string {
	keys := getAllKeys(data)
	sort.Strings(keys)
	return keys
}

// checkStrictKeys rejects payload keys that have no matching rule at this
// object level.
func checkStrictKeys(wrapper RulesWrapper, data map[string]interface{}, state *wrapperRunState) error {
	allowed := make([]string, 0, len(wrapper.getRules()))
	for k := range wrapper.getRules() {
		allowed = append(allowed, k)
	}
	for _, k := range sortedDataKeys(data) {
		if !isDataInList(k, allowed) {
			err := withCode(CodeUnknownField, fmt.Errorf("'%s' is not allowed key", k))
			if err = state.fail(state.at(k), err); err != nil {
				return err
			}
		}
	}
	return nil
}

// parseFormBody parses the request body once, before any value is read.
// FormValue skips multipart parsing when ParseForm already ran (e.g. in a
// middleware). Only the error of http.MaxBytesReader is returned: the fields and
// files after the limit are lost, which would look as if they were never sent.
// Other errors are ignored just as FormValue does: a body that is not multipart
// is expected here.
//
// The errors of net/http are not enough to find it. ParseMultipartForm hides the
// one of an urlencoded body, a cut in the header of a part looks like a malformed
// header, and a middleware may have parsed the body and ignored the error. But a
// MaxBytesReader that went over its limit repeats its error on every read, even
// one of zero bytes, which takes nothing from other bodies.
func parseFormBody(r *http.Request) error {
	var err error
	if r.MultipartForm == nil {
		err = r.ParseMultipartForm(formMaxMemory)
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return err
	}
	if r.Body != nil {
		if _, err = r.Body.Read(nil); errors.As(err, &tooLarge) {
			return err
		}
	}
	return nil
}

// formValue is r.FormValue, except that a multipart body value wins over a URL
// query value with the same key, as net/http already does for urlencoded bodies.
// net/http puts the query values first in r.Form, so extra entries there mean
// the query has the key too. If r.Form was rewritten, that value is kept.
func formValue(r *http.Request, key string) string {
	if r.MultipartForm != nil {
		if body := r.MultipartForm.Value[key]; len(body) > 0 && len(r.Form[key]) > len(body) {
			return body[0]
		}
	}
	return r.FormValue(key)
}

// addUndeclaredFormKeys copies request-body keys without a matching rule into
// mapData so checkStrictKeys rejects them the same way it does for JSON. URL
// query keys are left out on purpose: tracking parameters are not payload.
// Undeclared files are never opened, so they are exposed as the raw
// *multipart.FileHeader: a FileRequest always carries an open File.
func addUndeclaredFormKeys(r *http.Request, rules map[string]Rules, mapData map[string]interface{}) {
	add := func(key string, value interface{}) {
		if _, declared := rules[key]; !declared {
			mapData[key] = value
		}
	}
	addValues := func(form map[string][]string) {
		for key, values := range form {
			if len(values) > 0 {
				add(key, values[0])
			}
		}
	}
	if r.MultipartForm != nil {
		for key, headers := range r.MultipartForm.File {
			if len(headers) > 0 {
				add(key, headers[0])
			}
		}
		addValues(r.MultipartForm.Value)
	}
	addValues(r.PostForm)
}

// hasTrailingData reports whether anything but JSON whitespace is left in body.
// A read error is not trailing data: the value before it was complete.
func hasTrailingData(body io.Reader) bool {
	reader := bufio.NewReader(body)
	for {
		c, err := reader.ReadByte()
		if err != nil {
			return false
		}
		switch c {
		case ' ', '\t', '\r', '\n':
		default:
			return true
		}
	}
}

// normalizeJSONNumbers converts json.Number values (produced by decoders with
// UseNumber) back into plain Go numbers. Integers within float64's exact range
// become float64 — matching the legacy encoding/json behavior — while larger
// integers stay int64 so IDs like 9007199254740993 are never corrupted.
func normalizeJSONNumbers(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		for k, val := range t {
			t[k] = normalizeJSONNumbers(val)
		}
		return t
	case []interface{}:
		for i, val := range t {
			t[i] = normalizeJSONNumbers(val)
		}
		return t
	case json.Number:
		if i, err := strconv.ParseInt(string(t), 10, 64); err == nil {
			if i > maxExactFloatInt64 || i < -maxExactFloatInt64 {
				return i
			}
			return float64(i)
		}
		if f, err := strconv.ParseFloat(string(t), 64); err == nil {
			return f
		}
		return string(t)
	}
	return v
}

// isPlainJSONValue reports whether v has a type that decoded JSON can hold, as
// opposed to a Go value such as FileRequest that an extension put in the data.
func isPlainJSONValue(v interface{}) bool {
	switch v.(type) {
	case string, bool, float64, int64, json.Number, map[string]interface{}, []interface{}:
		return true
	}
	return false
}

func isDataInList[T validatorType](key T, data []T) (result bool) {
	for _, val := range data {
		if val == key {
			return true
		}
	}
	return
}

// coercesNumbers reports whether values from this source arrive pre-decoded as
// JSON-like primitives (numbers as float64, bools as bool) so integer-family
// type coercion applies. Multipart/urlencoded form values are normalized the
// same way in LoadFormHttp, so they qualify too.
func coercesNumbers(dataFrom loadFromType) bool {
	return dataFrom == fromHttpJson || dataFrom == fromJSONEncoder || dataFrom == fromHttpMultipartForm
}

// integerCoercion reports whether an integer rule should accept the given
// actual kind. JSON/form sources decode all numbers as float64, so integer
// rules there tolerate any integer-family kind (including float). Map sources
// keep exact types, so only integer kinds (int/int64/uint/...) cross-coerce —
// a float for an int rule is still rejected.
func integerCoercion(dataFrom loadFromType, expected, actual reflect.Kind) bool {
	if coercesNumbers(dataFrom) && isIntegerFamily(expected) && isIntegerFamily(actual) {
		return true
	}
	return dataFrom == fromMapString && isIntegerKind(expected) && isIntegerKind(actual)
}

// coerceFormValue normalizes a raw form string into the JSON-like primitive the
// validator expects for the declared kind: numbers become float64 (matching the
// JSON decoder), booleans become bool. Integers beyond float64's exact range
// stay int64 so they do not lose precision. On parse failure, and for NaN and
// infinities, the raw string is returned so the normal type check reports a
// clear "should be 'int'" error.
func coerceFormValue(value string, kind reflect.Kind) interface{} {
	switch {
	case kind == reflect.Bool:
		if b, err := strconv.ParseBool(value); err == nil {
			return b
		}
	case isIntegerFamily(kind):
		if i, err := strconv.ParseInt(value, 10, 64); err == nil {
			if i > maxExactFloatInt64 || i < -maxExactFloatInt64 {
				return i
			}
			return float64(i)
		}
		if f, err := strconv.ParseFloat(value, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}
	return value
}

func isIntegerFamily(dataType reflect.Kind) bool {
	switch dataType {
	case reflect.Int, reflect.Int8, reflect.Int16,
		reflect.Int32, reflect.Int64, reflect.Uint,
		reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

// isIntegerKind is the integer-family predicate WITHOUT floats: true only for
// the signed/unsigned integer kinds. Used for map-source cross-coercion where
// floats must keep their exact (float64) type check.
func isIntegerKind(dataType reflect.Kind) bool {
	switch dataType {
	case reflect.Int, reflect.Int8, reflect.Int16,
		reflect.Int32, reflect.Int64, reflect.Uint,
		reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}
