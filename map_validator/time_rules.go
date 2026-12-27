package map_validator

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	dateLayout = "2006-01-02"

	// Unix seconds of 0000-01-01T00:00:00Z and 9999-12-31T23:59:59Z. JSON cannot
	// hold a time outside these years, so Bind would fail on it.
	minUnixTime = -62167219200
	maxUnixTime = 253402300799
)

// rfc3339Shape rejects text that time.Parse accepts but RFC3339 does not, such
// as a one-digit hour or a comma before the fraction.
var rfc3339Shape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)

// isTimeRule reports whether the rule produces time.Time values.
func (state *Rules) isTimeRule() bool {
	return state.Date || state.DateTime || state.UnixTime
}

// dateOnly reports whether only the calendar day of a time matters.
func (state *Rules) dateOnly() bool {
	return state.Date && !state.DateTime && !state.UnixTime
}

// checkTimeRule reports limits that would otherwise be silently ignored.
func checkTimeRule(validator Rules, field string) error {
	if !validator.isTimeRule() {
		if validator.MinTime != nil || validator.MaxTime != nil {
			return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: MinTime/MaxTime need Date, DateTime or UnixTime")
		}
		return nil
	}
	min, max := validator.Min, validator.Max
	if validator.List != nil || validator.ListObject != nil {
		// here Min and Max are the item count; ListRules holds the element limits
		min, max = nil, nil
		if lr, ok := validator.List.(*rulesWrapper); ok {
			min, max = lr.ListRules.Min, lr.ListRules.Max
		}
	}
	if min != nil || max != nil {
		return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: use MinTime/MaxTime instead of Min/Max for dates")
	}
	return nil
}

// validateTimeValue parses data with the formats the rule accepts and checks
// the time limits. The result is always in UTC.
func validateTimeValue(data interface{}, validator Rules, dataFrom loadFromType, field string) (time.Time, error) {
	result, ok := parseTimeValue(data, validator, dataFrom)
	if !ok {
		if validator.CustomMsg.OnTypeNotMatch != nil {
			expected, actual := reflect.String, reflect.TypeOf(data).Kind()
			if !validator.Date && !validator.DateTime {
				expected = reflect.Int64
			}
			return time.Time{}, buildMessage(CodeInvalidDate, *validator.CustomMsg.OnTypeNotMatch, MessageMeta{
				Field:        &field,
				ExpectedType: &expected,
				ActualType:   &actual,
				ActualValue:  SetMessage(timeInputText(data)),
			})
		}
		return time.Time{}, buildErrorMessage(CodeInvalidDate, field, "should be "+expectedTimeFormats(validator))
	}

	if validator.MinTime != nil {
		if limit := timeLimit(*validator.MinTime, validator); result.Before(limit) {
			text := timeLimitText(limit, validator)
			if validator.CustomMsg.OnMin != nil {
				return time.Time{}, buildMessage(CodeTooEarly, *validator.CustomMsg.OnMin, MessageMeta{
					Field:           &field,
					ExpectedMinTime: &text,
					ActualValue:     SetMessage(timeInputText(data)),
				})
			}
			return time.Time{}, buildErrorMessagef(CodeTooEarly, field, "should be %s or later", text)
		}
	}
	if validator.MaxTime != nil {
		if limit := timeLimit(*validator.MaxTime, validator); result.After(limit) {
			text := timeLimitText(limit, validator)
			if validator.CustomMsg.OnMax != nil {
				return time.Time{}, buildMessage(CodeTooLate, *validator.CustomMsg.OnMax, MessageMeta{
					Field:           &field,
					ExpectedMaxTime: &text,
					ActualValue:     SetMessage(timeInputText(data)),
				})
			}
			return time.Time{}, buildErrorMessagef(CodeTooLate, field, "should be %s or earlier", text)
		}
	}
	return result, nil
}

func parseTimeValue(data interface{}, validator Rules, dataFrom loadFromType) (time.Time, bool) {
	if t, ok := data.(time.Time); ok {
		t = normalizeTime(t, validator)
		return t, isJSONYear(t)
	}
	if text, ok := asString(data); ok {
		if validator.Date {
			if t, err := time.Parse(dateLayout, text); err == nil {
				return t, true
			}
		}
		if validator.DateTime && rfc3339Shape.MatchString(text) {
			if t, err := time.Parse(time.RFC3339, text); err == nil {
				t = t.UTC()
				return t, isJSONYear(t)
			}
		}
		// form values are always text
		if validator.UnixTime && dataFrom == fromHttpMultipartForm {
			if seconds, err := strconv.ParseInt(text, 10, 64); err == nil {
				return unixTime(seconds)
			}
		}
		return time.Time{}, false
	}
	if !validator.UnixTime {
		return time.Time{}, false
	}
	v := reflect.ValueOf(data)
	switch {
	case isUintKind(v.Kind()):
		if v.Uint() > maxUnixTime {
			return time.Time{}, false
		}
		return unixTime(int64(v.Uint()))
	case isIntegerKind(v.Kind()):
		return unixTime(v.Int())
	case isIntegerFamily(v.Kind()):
		// check the range before converting: int64() of a huge float is
		// undefined. The comparison also rejects NaN and infinity.
		num := v.Float()
		if !(num >= minUnixTime && num <= maxUnixTime) || num != math.Trunc(num) {
			return time.Time{}, false
		}
		return unixTime(int64(num))
	}
	return time.Time{}, false
}

func unixTime(seconds int64) (time.Time, bool) {
	if seconds < minUnixTime || seconds > maxUnixTime {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0).UTC(), true
}

func isJSONYear(t time.Time) bool {
	return t.Year() >= 0 && t.Year() <= 9999
}

// normalizeTime converts a Go time to what the rule returns: Date keeps the
// calendar day of t in its own zone, UnixTime drops the fraction of a second.
// Round(0) drops the monotonic clock, so equal instants are also DeepEqual.
func normalizeTime(t time.Time, validator Rules) time.Time {
	switch {
	case validator.dateOnly():
		year, month, day := t.Date()
		return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	case validator.DateTime:
		return t.Round(0).UTC()
	default:
		return time.Unix(t.Unix(), 0).UTC()
	}
}

// timeLimit prepares MinTime or MaxTime for comparison. Unlike a value, a limit
// keeps its fraction of a second, so UnixTime never accepts a time before it.
func timeLimit(t time.Time, validator Rules) time.Time {
	if validator.dateOnly() {
		return normalizeTime(t, validator)
	}
	return t.Round(0).UTC()
}

func expectedTimeFormats(validator Rules) string {
	var formats []string
	if validator.Date {
		formats = append(formats, "a YYYY-MM-DD date")
	}
	if validator.DateTime {
		formats = append(formats, "an RFC3339 date-time")
	}
	if validator.UnixTime {
		formats = append(formats, "a Unix time in whole seconds")
	}
	return strings.Join(formats, " or ")
}

func timeLimitText(limit time.Time, validator Rules) string {
	if validator.dateOnly() {
		return limit.Format(dateLayout)
	}
	return limit.Format(time.RFC3339Nano)
}

// timeInputText formats the input for ${actual_value}.
func timeInputText(data interface{}) string {
	if t, ok := data.(time.Time); ok {
		return t.Format(time.RFC3339Nano)
	}
	// %v would print large Unix values as 1.767312e+09
	if v := reflect.ValueOf(data); v.Kind() == reflect.Float64 && math.Abs(v.Float()) <= float64(maxExactFloatInt64) {
		return strconv.FormatFloat(v.Float(), 'f', -1, 64)
	}
	return fmt.Sprintf("%v", data)
}

// timeKeys returns comparable values for converted list elements, so duplicates
// are found with a set even when the inputs were spelled differently.
func timeKeys(items []interface{}) []interface{} {
	keys := make([]interface{}, len(items))
	for i, item := range items {
		if t, ok := item.(time.Time); ok {
			keys[i] = t.Format(time.RFC3339Nano)
		}
	}
	return keys
}

// restoreTimes puts back the time.Time values of date rules in converted, the
// JSON copy of the Go map original. JSON turned them into text.
func restoreTimes(converted map[string]interface{}, original interface{}, wrapper RulesWrapper) {
	source := reflect.ValueOf(original)
	if source.Kind() != reflect.Map || source.Type().Key().Kind() != reflect.String {
		return
	}
	keyType := source.Type().Key()
	for key, rule := range wrapper.getRules() {
		if _, exists := converted[key]; !exists {
			continue
		}
		value := source.MapIndex(reflect.ValueOf(key).Convert(keyType))
		if !value.IsValid() {
			continue
		}
		converted[key] = restoreTimeValue(converted[key], value.Interface(), rule)
	}
}

func restoreTimeValue(converted, original interface{}, rule Rules) interface{} {
	if rule.List != nil || rule.ListObject != nil {
		items, ok := converted.([]interface{})
		sources, isSlice := toInterfaceSlice(original)
		if !ok || !isSlice || len(items) != len(sources) {
			return converted
		}
		itemRule := rule
		itemRule.List, itemRule.ListObject = nil, nil
		if rule.ListObject != nil {
			itemRule.Object = rule.ListObject
		}
		for i := range items {
			items[i] = restoreTimeValue(items[i], sources[i], itemRule)
		}
		return items
	}
	if rule.Object != nil {
		if m, ok := converted.(map[string]interface{}); ok {
			restoreTimes(m, original, rule.Object)
		}
		return converted
	}
	if !rule.isTimeRule() {
		return converted
	}
	switch t := original.(type) {
	case time.Time:
		return t
	case *time.Time:
		// rejected later, as at the top level: its JSON text can be off by the
		// seconds of the zone offset
		if t != nil {
			return t
		}
	}
	return converted
}
