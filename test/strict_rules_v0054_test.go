package test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

func one(rule mv.Rules) mv.RulesWrapper { return mv.BuildRoles().SetRule("f", rule).Done() }

func TestV0054_NullableListRejectsNullItems(t *testing.T) {
	name := mv.BuildRoles().SetRule("name", mv.Str()).Done()
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for label, rule := range map[string]mv.Rules{
		"nullable":         mv.List(mv.Int().WithMin(5)).Nullable(),
		"default":          mv.List(mv.Int()).Default([]int{7}),
		"required if":      mv.List(mv.Int()).WithRequiredIf("x"),
		"required without": mv.List(mv.Int()).WithRequiredWithout("x"),
		"uuid":             mv.List(mv.UUID()).Nullable(),
		"enum":             mv.List(mv.IntEnum(1)).Nullable(),
		"date default":     mv.List(mv.Date()).Default([]time.Time{day}),
		"struct literal": {Type: reflect.Int, Null: true,
			List: mv.BuildListRoles().SetListRule(mv.ListRules{})},
		"list of object":                  mv.ListOfObject(name).Nullable(),
		"list of object required without": mv.ListOfObject(name).WithRequiredWithout("x"),
	} {
		t.Run(label, func(t *testing.T) {
			checkAll(t, one(rule), obj{"f": arr{nil}}, "f[0]: we need 'f' field")
		})
	}
	// the list itself stays optional
	checkAll(t, one(mv.List(mv.Int()).Nullable()), obj{"f": nil})
	checkAll(t, one(mv.List(mv.Int()).Nullable()), obj{})
	checkAll(t, one(mv.List(mv.Any()).Nullable()), obj{"f": arr{nil, 1}})
}

func TestV0054_NullableItems(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	literal := mv.List(mv.Int())
	literal.List = mv.BuildListRoles().SetListRule(mv.ListRules{NullableItems: true})
	for label, rule := range map[string]mv.Rules{
		"List(Int().Nullable())": mv.List(mv.Int().WithMin(5).Nullable()),
		"ListRules":              literal,
	} {
		t.Run(label, func(t *testing.T) {
			op, err := mv.NewValidateBuilder().SetRules(one(rule)).Load(obj{"f": arr{nil, 6}})
			if err != nil {
				t.Fatal(err)
			}
			extra, err := op.RunValidate()
			if err != nil {
				t.Fatal(err)
			}
			var dto struct {
				F []*int `json:"f"`
			}
			if err = extra.Bind(&dto); err != nil || len(dto.F) != 2 || dto.F[0] != nil || *dto.F[1] != 6 {
				t.Fatalf("got %v, %v", dto.F, err)
			}
		})
	}
	checkAll(t, one(literal), obj{}, "f: we need 'f' field")
	// a default of a date element still fills null items
	got, err := mv.ValidateValue(arr{nil}, mv.List(mv.Date().Default(day)), mv.FromMapString)
	if err != nil || !reflect.DeepEqual(got, arr{day}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestV0054_RegexNeedsText(t *testing.T) {
	const want = "the field 'n' has an invalid rule: Regex needs Str(), not 'int'"
	for _, text := range []string{"abc", "123"} {
		_, err := v51Form(mv.Int().Regex("^[a-z0-9]+$"), text)
		v51WantErr(t, err, want)
		if mv.CodeOf(err) != mv.CodeInvalidRule {
			t.Fatalf("code %q", mv.CodeOf(err))
		}
	}
	for label, rule := range map[string]mv.Rules{
		"str": mv.Str().Regex("^a$"), "regex only": {RegexString: "^a$"},
	} {
		if _, err := v51Form(rule, "a"); err != nil {
			t.Errorf("%s: %v", label, err)
		}
	}
	checkAll(t, one(mv.List(mv.Bool().Regex("^a$"))), obj{"f": arr{"a"}},
		"f: the field 'f' has an invalid rule: Regex needs Str(), not 'bool'")
	checkAll(t, one(mv.List(mv.Str().Regex("^a$"))), obj{"f": arr{"a"}})
}

func TestV0054_ValidateValueChecksObjects(t *testing.T) {
	user := mv.BuildRoles().
		SetRule("name", mv.Str().WithMin(2)).
		SetRule("tag", mv.Str().Nullable()).
		SetManipulator("name", func(v interface{}) (interface{}, error) { return v.(string) + "!", nil }).
		Done()
	strict := mv.BuildRoles().SetRule("name", mv.Str()).SetSetting(mv.Setting{Strict: true}).Done()
	shape := func(v interface{}) interface{} { return obj{"name": v, "extra": 1} }
	for label, tc := range map[string]struct {
		rule  mv.Rules
		value interface{}
		want  interface{}
		err   string
	}{
		"object":               {mv.NestedObject(user), shape("ab"), obj{"name": "ab!", "tag": nil}, ""},
		"bad field":            {mv.NestedObject(user), shape("a"), nil, "the field 'name' should have at least 2 characters"},
		"missing field":        {mv.NestedObject(user), obj{}, nil, "we need 'name' field"},
		"strict":               {mv.NestedObject(strict), shape("ab"), nil, "'extra' is not allowed key"},
		"not an object":        {mv.NestedObject(user), 1, nil, "is not valid object"},
		"null":                 {mv.NestedObject(user), nil, nil, "value is required"},
		"nullable":             {mv.NestedObject(user).Nullable(), nil, nil, ""},
		"conditional ignored":  {mv.NestedObject(user).WithRequiredIf("x").UniqueFrom("y"), nil, nil, "value is required"},
		"objects":              {mv.ListOfObject(user), arr{shape("ab")}, arr{obj{"name": "ab!", "tag": nil}}, ""},
		"bad item":             {mv.ListOfObject(user), arr{shape("ab"), shape("a")}, nil, "the field 'name' should have at least 2 characters"},
		"objects count":        {mv.ListOfObject(user).WithMin(1), arr{}, nil, "should have at least 1 item"},
		"list of nested":       {mv.List(mv.NestedObject(user)), arr{shape("ab")}, arr{obj{"name": "ab!", "tag": nil}}, ""},
		"list of nested, bad":  {mv.List(mv.NestedObject(user)), arr{shape("a")}, nil, "the field 'name' should have at least 2 characters"},
		"empty list":           {mv.ListOfObject(user), arr{}, arr{}, ""},
		"object in object":     {mv.NestedObject(mv.BuildRoles().SetRule("u", mv.NestedObject(user)).Done()), obj{"u": shape("ab")}, obj{"u": obj{"name": "ab!", "tag": nil}}, ""},
		"primitive, unchanged": {mv.Str(), "ab", "ab", ""},
	} {
		for _, from := range []mv.LoadFromType{mv.FromHttpJson, mv.FromMapString, mv.FromJSONEncoder} {
			t.Run(label, func(t *testing.T) {
				got, err := mv.ValidateValue(tc.value, tc.rule, from)
				if tc.err != "" {
					v51WantErr(t, err, tc.err)
				} else if err != nil {
					t.Fatal(err)
				}
				if same := reflect.DeepEqual(got, tc.want); !same {
					t.Fatalf("got %#v, want %#v", got, tc.want)
				}
			})
		}
	}
}

func TestV0054_LimitWording(t *testing.T) {
	for want, tc := range map[string]struct {
		rule  mv.Rules
		value interface{}
	}{
		"f: the field 'f' should have at least 1 character":    {mv.Str().WithMin(1), ""},
		"f: the field 'f' should have at most 3 characters":    {mv.Str().WithMax(3), "abcd"},
		"f: the field 'f' should be at least 3":                {mv.Int().WithMin(3), 2},
		"f: the field 'f' should be at most 3":                 {mv.Float64().WithMax(3), 3.5},
		"f: the field 'f' should have at least 2 items":        {mv.List(mv.Str()).WithMin(2), arr{"a"}},
		"f: the field 'f' should have at most 1 item":          {mv.List(mv.Str()).WithMax(1), arr{"a", "b"}},
		"f[1]: the field 'f' should have at most 2 characters": {mv.List(mv.Str().WithMax(2)), arr{"a", "abc"}},
		"f[0]: the field 'f' should be at least 5":             {mv.List(mv.Int().WithMin(5)), arr{1}},
	} {
		checkAll(t, one(tc.rule), obj{"f": tc.value}, want)
	}
}

func TestV0054_FloatTypeName(t *testing.T) {
	_, err := v51Form(mv.Float64(), "x")
	v51WantErr(t, err, "the field 'n' should be 'float64'")
	_, err = v51Form(mv.Int64(), "x")
	v51WantErr(t, err, "the field 'n' should be 'int'")
	_, err = v51Form(mv.Float64().WithMsg(mv.CustomMsg{OnTypeNotMatch: mv.SetMessage("${expected_type}")}), "x")
	v51WantErr(t, err, "float64")
	checkAll(t, one(mv.List(mv.Float64())), obj{"f": arr{"x"}}, "f[0]: the field 'f' should be float64")
	checkAll(t, one(mv.List(mv.Int())), obj{"f": arr{"x"}}, "f[0]: the field 'f' should be integer")
}

func TestV0054_ItemAndListDefaults(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for label, tc := range map[string]struct {
		rule mv.Rules
		data interface{}
		want string
		code mv.ErrorCode
	}{
		"null item, list default":      {mv.List(mv.Int().Nullable()).Default([]int{7}), arr{nil, 1}, "[<nil> 1]", ""},
		"null item, date list default": {mv.List(mv.Date().Nullable()).Default([]time.Time{day}), arr{nil}, "[<nil>]", ""},
		"missing list, list default":   {mv.List(mv.Int().Nullable()).Default([]int{7}), nil, "[7]", ""},
		"list default inside List":     {mv.List(mv.Str().Default([]string{"a"})), nil, "[a]", ""},
		"item default":                 {mv.List(mv.Int().WithMin(5).Default(7)), arr{nil, 6}, "[7 6]", ""},
		"item default, missing list":   {mv.List(mv.Int().Default(7)), nil, "<nil>", ""},
		"item and list default":        {mv.List(mv.Int().Default(7)).Default([]int{1}), arr{nil}, "[7]", ""},
		"item default below its limit": {mv.List(mv.Int().WithMin(5).Default(1)), arr{nil}, "", mv.CodeInvalidRule},
		"no null items":                {mv.List(mv.Int()).Default([]int{7}), arr{nil}, "", mv.CodeRequired},
	} {
		t.Run(label, func(t *testing.T) {
			got, err := mv.ValidateValue(tc.data, tc.rule, mv.FromMapString)
			if mv.CodeOf(err) != tc.code || (err == nil && fmt.Sprint(got) != tc.want) {
				t.Fatalf("got %v, %v (%s)", got, err, mv.CodeOf(err))
			}
		})
	}
}

func TestV0054_ObjectDefaultErrorsAreRuleErrors(t *testing.T) {
	user := mv.BuildRoles().SetRule("name", mv.Str().WithMin(2)).Done()
	deep := mv.BuildRoles().SetRule("u", mv.NestedObject(user)).Done()
	for label, rule := range map[string]mv.Rules{
		"object":      mv.NestedObject(user).Default(obj{"name": "a"}),
		"deep object": mv.NestedObject(deep).Default(obj{"u": obj{"name": "a"}}),
		"list":        mv.ListOfObject(user).Default(arr{obj{"name": "a"}}),
		"null item":   mv.ListOfObject(user).Default(arr{nil}),
		"count":       mv.ListOfObject(user).WithMin(1).Default(arr{}),
	} {
		t.Run(label, func(t *testing.T) {
			first, all := runBoth(t, one(rule), obj{}, 0)
			if mv.CodeOf(first) != mv.CodeInvalidRule || collected(t, all).Errors[0].Code != mv.CodeInvalidRule {
				t.Fatalf("got %v, %v", first, all)
			}
		})
	}
	// the same mistake in the data stays a data error
	first, _ := runBoth(t, one(mv.NestedObject(user).Default(obj{"name": "ab"})), obj{"f": obj{"name": "a"}}, 0)
	if mv.CodeOf(first) != mv.CodeTooShort {
		t.Fatal(first)
	}
}

func TestV0054_ObjectListItems(t *testing.T) {
	type named map[string]interface{}
	type person struct {
		Name string `json:"name"`
	}
	user := mv.BuildRoles().SetRule("name", mv.Str().WithMin(2)).Done()
	for _, rule := range []mv.Rules{mv.ListOfObject(user), mv.List(mv.NestedObject(user))} {
		for _, items := range []interface{}{
			[]map[string]string{{"name": "ab"}}, []named{{"name": "ab"}}, []person{{"ab"}}, []*person{{"ab"}},
		} {
			got, err := mv.ValidateValue(items, rule, mv.FromMapString)
			if err != nil || !reflect.DeepEqual(got, arr{obj{"name": "ab"}}) {
				t.Fatalf("%T: got %v, %v", items, got, err)
			}
		}
		if _, err := mv.ValidateValue([]*person{nil}, rule, mv.FromMapString); mv.CodeOf(err) != mv.CodeInvalidType {
			t.Fatal(err)
		}
		if _, err := mv.ValidateValue([]person{{"a"}}, rule, mv.FromMapString); mv.CodeOf(err) != mv.CodeTooShort {
			t.Fatal(err)
		}
		op, err := mv.NewValidateBuilder().SetRules(one(rule)).Load(obj{"f": arr{}})
		if err != nil {
			t.Fatal(err)
		}
		extra, err := op.RunValidate()
		if err != nil || !reflect.DeepEqual(extra.GetData(), obj{"f": arr{}}) {
			t.Fatalf("got %#v, %v", extra.GetData(), err)
		}
	}
}
