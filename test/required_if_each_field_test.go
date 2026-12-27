package test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rhyanz46/go-map-validator/map_validator"
)

func requiredIfError(dep, fields string) string {
	return "if field '" + dep + "' is filled you need to put value in [" + fields + "] field also"
}

func checkRequiredIf(t *testing.T, rules map_validator.RulesWrapper, payload map[string]interface{}, expected string) {
	t.Helper()
	op, err := map_validator.NewValidateBuilder().SetRules(rules).Load(payload)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	_, err = op.RunValidate()
	actual := ""
	if err != nil {
		actual = err.Error()
	}
	if actual != expected {
		t.Errorf("payload %v: expected error %q, got %q", payload, expected, actual)
	}
}

// cardRules has three fields that share the "card" dependency.
func cardRules() map_validator.RulesWrapper {
	return map_validator.BuildRoles().
		SetRule("number", map_validator.Str().WithRequiredIf("card")).
		SetRule("card", map_validator.Str().Nullable()).
		SetRule("expiry", map_validator.Str().WithRequiredIf("card")).
		SetRule("cvv", map_validator.Str().WithRequiredIf("card")).
		Done()
}

var cardCases = []struct {
	name    string
	payload map[string]interface{}
	missing string
}{
	{"all missing", map[string]interface{}{"card": "visa"}, "cvv expiry number"},
	{"one filled", map[string]interface{}{"card": "visa", "expiry": "12/30"}, "cvv number"},
	{"two filled", map[string]interface{}{"card": "visa", "cvv": "1", "number": "4"}, "expiry"},
	{"null counts as missing", map[string]interface{}{"card": "visa", "cvv": "1", "expiry": nil, "number": "4"}, "expiry"},
	{"empty dependency counts as filled", map[string]interface{}{"card": "", "cvv": "1"}, "expiry number"},
	{"all filled", map[string]interface{}{"card": "visa", "cvv": "1", "expiry": "12/30", "number": "4"}, ""},
	{"dependency absent", map[string]interface{}{"cvv": "1"}, ""},
	{"dependency null", map[string]interface{}{"card": nil, "cvv": "1"}, ""},
}

func TestRequiredIfEveryFieldMustBeFilled(t *testing.T) {
	scopes := []struct {
		name  string
		rules map_validator.RulesWrapper
		wrap  func(map[string]interface{}) map[string]interface{}
	}{
		{"top level", cardRules(), func(p map[string]interface{}) map[string]interface{} { return p }},
		{
			"nested object",
			map_validator.BuildRoles().SetRule("data", map_validator.NestedObject(cardRules())).Done(),
			func(p map[string]interface{}) map[string]interface{} {
				return map[string]interface{}{"data": p}
			},
		},
		{
			// a complete first item must not satisfy the second one
			"list item",
			map_validator.BuildRoles().SetRule("items", map_validator.ListOfObject(cardRules())).Done(),
			func(p map[string]interface{}) map[string]interface{} {
				full := map[string]interface{}{"card": "visa", "cvv": "1", "expiry": "12/30", "number": "4"}
				return map[string]interface{}{"items": []interface{}{full, p}}
			},
		},
		{
			"object in list item",
			map_validator.BuildRoles().SetRule("items", map_validator.List(map_validator.NestedObject(
				map_validator.BuildRoles().SetRule("data", map_validator.NestedObject(cardRules())).Done(),
			))).Done(),
			func(p map[string]interface{}) map[string]interface{} {
				return map[string]interface{}{"items": []interface{}{map[string]interface{}{"data": p}}}
			},
		},
	}
	for _, scope := range scopes {
		for _, tc := range cardCases {
			t.Run(scope.name+"/"+tc.name, func(t *testing.T) {
				expected := ""
				if tc.missing != "" {
					expected = requiredIfError("card", tc.missing)
				}
				checkRequiredIf(t, scope.rules, scope.wrap(tc.payload), expected)
			})
		}
	}
}

func TestRequiredIfUndeclaredDependency(t *testing.T) {
	rules := map_validator.BuildRoles().
		SetRule("a", map_validator.Str().WithRequiredIf("x")).
		SetRule("b", map_validator.Str().WithRequiredIf("x")).
		Done()
	checkRequiredIf(t, rules, map[string]interface{}{"x": 1, "a": "1"}, requiredIfError("x", "b"))
	checkRequiredIf(t, rules, map[string]interface{}{"x": 1, "a": "1", "b": "2"}, "")
	checkRequiredIf(t, rules, map[string]interface{}{"a": "1"}, "")
}

func TestRequiredIfSeveralDependencies(t *testing.T) {
	rules := map_validator.BuildRoles().
		SetRule("a", map_validator.Str().WithRequiredIf("y", "x")).
		SetRule("b", map_validator.Str().WithRequiredIf("y")).
		SetRule("c", map_validator.Str().WithRequiredIf("x", "x")).
		Done()
	// "y" alone does not require "c"
	checkRequiredIf(t, rules, map[string]interface{}{"y": 1, "a": "1", "b": "2"}, "")
	checkRequiredIf(t, rules, map[string]interface{}{"y": 1, "a": "1"}, requiredIfError("y", "b"))
	// a repeated dependency name lists the field once
	checkRequiredIf(t, rules, map[string]interface{}{"x": 1, "a": "1"}, requiredIfError("x", "c"))
	// the first dependency in sorted order is reported, on every run
	for i := 0; i < 50; i++ {
		checkRequiredIf(t, rules, map[string]interface{}{"x": 1, "y": 1}, requiredIfError("x", "a c"))
	}
}

func TestRequiredIfWithDefault(t *testing.T) {
	// a default fills its own field, not the other fields of the group
	rules := map_validator.BuildRoles().
		SetRule("currency", map_validator.Str().Default("USD").WithRequiredIf("price")).
		SetRule("unit", map_validator.Str().WithRequiredIf("price")).
		Done()
	checkRequiredIf(t, rules, map[string]interface{}{"price": 1}, requiredIfError("price", "unit"))
	checkRequiredIf(t, rules, map[string]interface{}{"price": 1, "unit": "kg"}, "")

	// a default on the dependency does not count as sent by the caller
	depDefault := map_validator.BuildRoles().
		SetRule("price", map_validator.Int().Default(10)).
		SetRule("unit", map_validator.Str().WithRequiredIf("price")).
		Done()
	checkRequiredIf(t, depDefault, map[string]interface{}{}, "")
	checkRequiredIf(t, depDefault, map[string]interface{}{"price": 1}, requiredIfError("price", "unit"))
}

func TestRequiredIfEveryFieldHTTP(t *testing.T) {
	expected := requiredIfError("card", "expiry number")

	jsonReq := httptest.NewRequest("POST", "/", strings.NewReader(`{"card":"visa","cvv":"1"}`))
	if _, err := map_validator.ValidateJSON[map[string]interface{}](jsonReq, cardRules()); err == nil || err.Error() != expected {
		t.Errorf("json: expected %q, got %v", expected, err)
	}

	formReq := httptest.NewRequest("POST", "/", strings.NewReader("card=visa&cvv=1&expiry="))
	formReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	op, err := map_validator.NewValidateBuilder().SetRules(cardRules()).LoadFormHttp(formReq)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	if _, err = op.RunValidate(); err == nil || err.Error() != expected {
		t.Errorf("form: expected %q, got %v", expected, err)
	}
}

// RequiredWithout keeps its rule: one filled field satisfies the whole group.
func TestRequiredWithoutStillNeedsOnlyOneField(t *testing.T) {
	rules := map_validator.BuildRoles().
		SetRule("a", map_validator.Str().WithRequiredWithout("x")).
		SetRule("b", map_validator.Str().WithRequiredWithout("x")).
		Done()
	checkRequiredIf(t, rules, map[string]interface{}{"a": "1"}, "")
	checkRequiredIf(t, rules, map[string]interface{}{"b": "1"}, "")
	checkRequiredIf(t, rules, map[string]interface{}{}, "if field 'x' is null you need to put value in [a b] field")
}
