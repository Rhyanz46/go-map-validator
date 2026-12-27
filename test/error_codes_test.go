package test

import (
	"errors"
	"fmt"
	"reflect"
	"regexp/syntax"
	"testing"
	"time"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

func TestErrorCodes(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	name := mv.BuildRoles().SetRule("name", mv.Str()).Done()
	uniqueList := mv.List(mv.Str())
	uniqueList.List = mv.BuildListRoles().SetListRule(mv.ListRules{Unique: true})
	cases := []struct {
		label string
		rule  mv.Rules
		value interface{}
		path  string
		code  mv.ErrorCode
	}{
		{"missing", mv.Str(), nil, "f", "required"},
		{"type", mv.Str(), 1, "f", "invalid_type"},
		{"object", mv.NestedObject(name), "x", "f", "invalid_type"},
		{"object list", mv.ListOfObject(name), 1, "f", "invalid_type"},
		{"object list item", mv.ListOfObject(name), arr{1}, "f[0]", "invalid_type"},
		{"nested object list item", mv.List(mv.NestedObject(name)), arr{1}, "f[0]", "invalid_type"},
		{"nested field", mv.NestedObject(name), obj{}, "f.name", "required"},
		{"list", mv.List(mv.Str()), "x", "f", "invalid_type"},
		{"list item type", mv.List(mv.Str()), arr{"a", 1}, "f[1]", "invalid_type"},
		{"list item null", mv.List(mv.Str()), arr{nil}, "f[0]", "required"},
		{"email", mv.Email(), "x", "f", "invalid_email"},
		{"uuid", mv.UUID(), "x", "f", "invalid_uuid"},
		{"ip", mv.IPv4(), "x", "f", "invalid_ip"},
		{"ip with prefix", mv.Rules{IPv4OptionalPrefix: true}, "x", "f", "invalid_ip"},
		{"ip network", mv.Rules{IPV4Network: true}, "1.1.1.1", "f", "invalid_ip_network"},
		{"date", mv.Date(), "2026-02-30", "f", "invalid_date"},
		{"early", mv.Date().WithMinTime(day), "2026-01-01", "f", "too_early"},
		{"late", mv.Date().WithMaxTime(day), "2026-01-03", "f", "too_late"},
		{"regex", mv.Str().Regex("^a$"), "b", "f", "pattern_mismatch"},
		{"regex on number", mv.Str().Regex("^a$"), 1, "f", "invalid_type"},
		{"enum", mv.StrEnum("a"), "b", "f", "not_in_enum"},
		{"enum type", mv.StrEnum("a"), 1, "f", "invalid_type"},
		{"int enum", mv.IntEnum(1), 2, "f", "not_in_enum"},
		{"int enum fraction", mv.IntEnum(1), 1.5, "f", "invalid_type"},
		{"short", mv.Str().WithMin(3), "ab", "f", "too_short"},
		{"long", mv.Str().WithMax(1), "ab", "f", "too_long"},
		{"small", mv.Int().WithMin(3), 1, "f", "too_small"},
		{"large", mv.Float64().WithMax(3), 3.5, "f", "too_large"},
		{"short item", mv.List(mv.Str().WithMin(3)), arr{"ab"}, "f[0]", "too_short"},
		{"long item", mv.List(mv.Str().WithMax(1)), arr{"ab"}, "f[0]", "too_long"},
		{"small item", mv.List(mv.Int().WithMin(3)), arr{1}, "f[0]", "too_small"},
		{"large item", mv.List(mv.Int().WithMax(3)), arr{4}, "f[0]", "too_large"},
		{"few items", mv.List(mv.Str()).WithMin(1), arr{}, "f", "too_few_items"},
		{"many items", mv.List(mv.Str()).WithMax(1), arr{"a", "b"}, "f", "too_many_items"},
		{"few objects", mv.ListOfObject(name).WithMin(1), arr{}, "f", "too_few_items"},
		{"duplicates", uniqueList, arr{"a", "a"}, "f", "duplicate_items"},
		{"bad enum rule", mv.Rules{Enum: &mv.EnumField[any]{Items: 1}}, 1, "f", "invalid_rule"},
		{"bad regex rule", mv.Str().Regex("("), "a", "f", "invalid_rule"},
		{"bad default", mv.Str().WithMax(1).Default("ab"), nil, "f", "invalid_rule"},
		{"bad default type", mv.Str().Default(5), nil, "f", "invalid_rule"},
		{"bad default enum", mv.StrEnum("a").Default("b"), nil, "f", "invalid_rule"},
		{"bad default item", mv.List(mv.Str().WithMax(1)).Default(arr{"ab"}), nil, "f[0]", "invalid_rule"},
		{"bad default count", mv.List(mv.Str()).WithMax(1).Default(arr{"a", "b"}), nil, "f", "invalid_rule"},
		{"no type", mv.Rules{}, 1, "f", "invalid_rule"},
		{"enum of any", mv.Rules{Enum: &mv.EnumField[any]{Items: []any{"a"}}}, "a", "f", "invalid_rule"},
		{"enum of bool", mv.Rules{Enum: &mv.EnumField[any]{Items: []bool{true}}}, "a", "f", "invalid_rule"},
		{"bad date rule", mv.Date().WithMin(1), "2026-01-01", "f", "invalid_rule"},
	}
	msg := func() *string { return mv.SetMessage("custom text") }
	for _, tc := range cases {
		for _, custom := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/custom=%v", tc.label, custom), func(t *testing.T) {
				rule := tc.rule
				if custom {
					// a custom message must not change the code
					rule.CustomMsg = mv.CustomMsg{OnTypeNotMatch: msg(), OnEnumValueNotMatch: msg(),
						OnMin: msg(), OnMax: msg(), OnRegexString: msg(), OnUnique: msg()}
				}
				rules := mv.BuildRoles().SetRule("f", rule).Done()
				first, all := runBoth(t, rules, obj{"f": tc.value}, 0)
				if first == nil {
					t.Fatal("expected an error")
				}
				ve := collected(t, all)
				if fe := ve.Errors[0]; len(ve.Errors) != 1 || fe.Path != tc.path || fe.Code != tc.code {
					t.Fatalf("got %d errors, first %s %q (%v)", len(ve.Errors), fe.Path, fe.Code, fe)
				}
				if got := mv.CodeOf(first); got != tc.code {
					t.Fatalf("CodeOf(RunValidate error) = %q", got)
				}
				if got := mv.CodeOf(fmt.Errorf("wrapped: %w", all)); got != tc.code {
					t.Fatalf("CodeOf(ValidationErrors) = %q", got)
				}
			})
		}
	}
}

func TestErrorCodesAcrossFields(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		label string
		rules mv.RulesWrapper
		data  obj
		code  mv.ErrorCode
	}{
		{"strict", mv.BuildRoles().SetRule("a", mv.Str()).SetSetting(mv.Setting{Strict: true}).Done(),
			obj{"a": "x", "b": 1}, mv.CodeUnknownField},
		{"required if", mv.BuildRoles().SetRule("a", mv.Str()).SetRule("b", mv.Str().WithRequiredIf("a")).Done(),
			obj{"a": "x"}, mv.CodeRequiredIf},
		{"required without", mv.BuildRoles().SetRule("a", mv.Str().Nullable()).SetRule("b", mv.Str().WithRequiredWithout("a")).Done(),
			obj{}, mv.CodeRequiredWithout},
		{"unique", mv.BuildRoles().SetRule("a", mv.Str()).SetRule("b", mv.Str().UniqueFrom("a")).Done(),
			obj{"a": "x", "b": "x"}, mv.CodeNotUnique},
		{"manipulator", mv.BuildRoles().SetRule("a", mv.Str()).
			SetManipulator("a", func(interface{}) (interface{}, error) { return nil, boom }).Done(),
			obj{"a": "x"}, mv.CodeCustom},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			first, all := runBoth(t, tc.rules, tc.data, 0)
			if ve := collected(t, all); len(ve.Errors) != 1 || ve.Errors[0].Code != tc.code {
				t.Fatalf("got %+v", *ve.Errors[0])
			}
			if tc.code == mv.CodeCustom {
				// RunValidate returns the error of the app itself, untouched
				if first != boom || !errors.Is(all, boom) || mv.CodeOf(first) != "" {
					t.Fatalf("got %v", first)
				}
				return
			}
			if mv.CodeOf(first) != tc.code {
				t.Fatalf("CodeOf = %q", mv.CodeOf(first))
			}
		})
	}
}

func TestCodeOfOtherErrors(t *testing.T) {
	for _, err := range []error{nil, mv.ErrNoRules, errors.New("x"), &mv.ValidationErrors{}} {
		if got := mv.CodeOf(err); got != "" {
			t.Fatalf("CodeOf(%v) = %q", err, got)
		}
	}
	_, err := mv.ValidateValue("a", mv.Str().Regex("("), mv.FromMapString)
	var syntaxErr *syntax.Error
	if mv.CodeOf(err) != mv.CodeInvalidRule || !errors.As(err, &syntaxErr) {
		t.Fatalf("the regex error must stay reachable, got %s", reflect.TypeOf(err))
	}
}

func TestBadDefaultKeepsErrorLimit(t *testing.T) {
	rules := mv.BuildRoles().SetRule("f", mv.List(mv.Str().WithMax(1)).Default(arr{"ab", "cd", "ef"})).Done()
	first, all := runBoth(t, rules, obj{}, 2)
	ve := collected(t, all)
	if len(ve.Errors) != 2 || !ve.Truncated || ve.Errors[0].Error() != first.Error() {
		t.Fatalf("got %d errors, truncated %v, first %v", len(ve.Errors), ve.Truncated, first)
	}
}
