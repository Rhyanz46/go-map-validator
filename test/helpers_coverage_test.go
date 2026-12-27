package test

import (
	"reflect"
	"testing"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

// Tests for public helpers that only had indirect coverage: the conditional
// chain helpers, the setting builder and ValidateValue.

func helperRun(t *testing.T, rules mv.RulesWrapper, payload map[string]interface{}) (*mv.ExtraOperationData, error) {
	t.Helper()
	op, err := mv.NewValidateBuilder().SetRules(rules).Load(payload)
	if err != nil {
		t.Fatalf("Load should not fail, got: %v", err)
	}
	return op.RunValidate()
}

// helperCheckErr compares the exact error message; an empty want means success.
func helperCheckErr(t *testing.T, err error, want string) {
	t.Helper()
	got := ""
	if err != nil {
		got = err.Error()
	}
	if got != want {
		t.Fatalf("expected error %q, got %q", want, got)
	}
}

type helperPayloadCase struct {
	name    string
	payload map[string]interface{}
	wantErr string
}

func helperRunCases(t *testing.T, rules mv.RulesWrapper, cases []helperPayloadCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			extra, err := helperRun(t, rules, tc.payload)
			helperCheckErr(t, err, tc.wantErr)
			if tc.wantErr != "" {
				return
			}
			for key, want := range tc.payload {
				if got := extra.GetData()[key]; !reflect.DeepEqual(got, want) {
					t.Fatalf("expected %s=%v in the result, got %v", key, want, got)
				}
			}
		})
	}
}

func TestWithRequiredIf(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("phone", mv.Str().Nullable()).
		SetRule("sms_code", mv.Str().WithMin(4).WithRequiredIf("phone"))

	const missing = "if field 'phone' is filled you need to put value in [sms_code] field also"
	helperRunCases(t, rules, []helperPayloadCase{
		{"dependency filled, field missing", map[string]interface{}{"phone": "0812"}, missing},
		{"dependency filled, field null", map[string]interface{}{"phone": "0812", "sms_code": nil}, missing},
		{"both filled", map[string]interface{}{"phone": "0812", "sms_code": "1234"}, ""},
		{"both missing", map[string]interface{}{}, ""},
		{"dependency null", map[string]interface{}{"phone": nil}, ""},
		{"only the field filled", map[string]interface{}{"sms_code": "1234"}, ""},
		{"earlier chain calls are kept", map[string]interface{}{"phone": "0812", "sms_code": "12"},
			"the field 'sms_code' should be or greater than 4"},
	})
}

// Any one of the listed fields is enough to make the field required.
func TestWithRequiredIf_SeveralFields(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("city", mv.Str().Nullable()).
		SetRule("street", mv.Str().Nullable()).
		SetRule("zip", mv.Str().WithRequiredIf("city", "street"))

	helperRunCases(t, rules, []helperPayloadCase{
		{"first filled", map[string]interface{}{"city": "Bandung"},
			"if field 'city' is filled you need to put value in [zip] field also"},
		{"second filled", map[string]interface{}{"street": "Asia Afrika"},
			"if field 'street' is filled you need to put value in [zip] field also"},
		{"none filled", map[string]interface{}{}, ""},
		{"all filled", map[string]interface{}{"city": "Bandung", "street": "Asia Afrika", "zip": "40111"}, ""},
	})
}

func TestWithRequiredWithout(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("email", mv.Email().Nullable()).
		SetRule("phone", mv.Str().WithMin(4).WithRequiredWithout("email"))

	const missing = "if field 'email' is null you need to put value in [phone] field"
	helperRunCases(t, rules, []helperPayloadCase{
		{"both missing", map[string]interface{}{}, missing},
		{"both null", map[string]interface{}{"email": nil, "phone": nil}, missing},
		{"dependency missing, field filled", map[string]interface{}{"phone": "0812"}, ""},
		{"dependency filled, field missing", map[string]interface{}{"email": "a@b.co"}, ""},
		{"both filled", map[string]interface{}{"email": "a@b.co", "phone": "0812"}, ""},
		{"earlier chain calls are kept", map[string]interface{}{"phone": "08"},
			"the field 'phone' should be or greater than 4"},
	})
}

// The field is only optional when every listed field is filled.
func TestWithRequiredWithout_SeveralFields(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("email", mv.Email().Nullable()).
		SetRule("phone", mv.Str().Nullable()).
		SetRule("username", mv.Str().WithRequiredWithout("email", "phone"))

	helperRunCases(t, rules, []helperPayloadCase{
		{"first missing", map[string]interface{}{"phone": "0812"},
			"if field 'email' is null you need to put value in [username] field"},
		{"second missing", map[string]interface{}{"email": "a@b.co"},
			"if field 'phone' is null you need to put value in [username] field"},
		{"all filled", map[string]interface{}{"email": "a@b.co", "phone": "0812"}, ""},
		{"only the field filled", map[string]interface{}{"username": "arian"}, ""},
	})
}

// The chain helpers return a copy, so a shared base rule stays usable.
func TestConditionalHelpers_DoNotChangeBaseRule(t *testing.T) {
	base := mv.Str()
	requiredIf := base.WithRequiredIf("a", "b")
	requiredWithout := base.WithRequiredWithout("c")

	if base.RequiredIf != nil || base.RequiredWithout != nil {
		t.Fatalf("base rule was changed: %+v", base)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(requiredIf.RequiredIf, want) || requiredIf.RequiredWithout != nil {
		t.Fatalf("expected only RequiredIf=%v, got %+v", want, requiredIf)
	}
	if want := []string{"c"}; !reflect.DeepEqual(requiredWithout.RequiredWithout, want) || requiredWithout.RequiredIf != nil {
		t.Fatalf("expected only RequiredWithout=%v, got %+v", want, requiredWithout)
	}
}

func TestBuildSetting_MakeStrictDone(t *testing.T) {
	if got := mv.BuildSetting().Done(); got.Strict {
		t.Fatal("settings should not be strict by default")
	}
	if got := mv.BuildSetting().MakeStrict().Done(); !got.Strict {
		t.Fatal("MakeStrict should turn strict mode on")
	}

	rules := func(setting mv.Setting) mv.RulesWrapper {
		return mv.BuildRoles().SetRule("name", mv.Str()).SetSetting(setting)
	}
	declared := map[string]interface{}{"name": "arian"}
	undeclared := map[string]interface{}{"name": "arian", "role": "admin"}

	t.Run("strict rejects an undeclared key", func(t *testing.T) {
		_, err := helperRun(t, rules(mv.BuildSetting().MakeStrict().Done()), undeclared)
		helperCheckErr(t, err, "'role' is not allowed key")
	})
	t.Run("strict accepts declared keys", func(t *testing.T) {
		_, err := helperRun(t, rules(mv.BuildSetting().MakeStrict().Done()), declared)
		helperCheckErr(t, err, "")
	})
	t.Run("default drops an undeclared key", func(t *testing.T) {
		extra, err := helperRun(t, rules(mv.BuildSetting().Done()), undeclared)
		helperCheckErr(t, err, "")
		if got := extra.GetData(); !reflect.DeepEqual(got, declared) {
			t.Fatalf("expected %v, got %v", declared, got)
		}
	})
}

func TestValidateValue(t *testing.T) {
	cases := []struct {
		name     string
		data     interface{}
		rule     mv.Rules
		from     mv.LoadFromType
		want     interface{}
		wantErr  string // without a field name
		wantErrF string // with the field name "age"
	}{
		{name: "valid string", data: "arian", rule: mv.Str().Between(3, 5), from: mv.FromMapString, want: "arian"},
		{name: "valid int", data: 17, rule: mv.Int().WithMin(17), from: mv.FromMapString, want: 17},
		{name: "valid email", data: "a@b.co", rule: mv.Email(), from: mv.FromMapString, want: "a@b.co"},
		{name: "nil on a nullable rule", data: nil, rule: mv.Int().Nullable(), from: mv.FromMapString, want: nil},
		{name: "nil uses the default", data: nil, rule: mv.Int().Default(18), from: mv.FromMapString, want: 18},
		{name: "JSON number for an int rule", data: float64(17), rule: mv.Int(), from: mv.FromHttpJson, want: float64(17)},
		{name: "float from a map for an int rule", data: float64(17), rule: mv.Int(), from: mv.FromMapString,
			wantErr: "should be 'int'", wantErrF: "the field 'age' should be 'int'"},
		{name: "nil on a required rule", data: nil, rule: mv.Int(), from: mv.FromMapString,
			wantErr: "value is required", wantErrF: "we need 'age' field"},
		{name: "wrong type", data: "17", rule: mv.Int(), from: mv.FromMapString,
			wantErr: "should be 'int'", wantErrF: "the field 'age' should be 'int'"},
		{name: "below min", data: 16, rule: mv.Int().WithMin(17), from: mv.FromMapString,
			wantErr: "should be or greater than 17", wantErrF: "the field 'age' should be or greater than 17"},
		{name: "above max", data: 18, rule: mv.Int().WithMax(17), from: mv.FromMapString,
			wantErr: "should be or lower than 17", wantErrF: "the field 'age' should be or lower than 17"},
		{name: "invalid email", data: "a@b", rule: mv.Email(), from: mv.FromMapString,
			wantErr: "is not valid email", wantErrF: "the field 'age' is not valid email"},
	}
	for _, tc := range cases {
		variants := []struct {
			name    string
			field   []string
			wantErr string
		}{
			{"without field name", nil, tc.wantErr},
			{"empty field name", []string{""}, tc.wantErr},
			{"with field name", []string{"age"}, tc.wantErrF},
		}
		for _, v := range variants {
			t.Run(tc.name+"/"+v.name, func(t *testing.T) {
				got, err := mv.ValidateValue(tc.data, tc.rule, tc.from, v.field...)
				helperCheckErr(t, err, v.wantErr)
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("expected %#v, got %#v", tc.want, got)
				}
			})
		}
	}
}
