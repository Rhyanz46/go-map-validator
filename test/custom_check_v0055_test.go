package test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
	"github.com/google/uuid"
)

var errOdd = errors.New("must be even")

func even(v interface{}) error {
	if v.(int)%2 != 0 {
		return errOdd
	}
	return nil
}

func TestV0055_CheckValueTypes(t *testing.T) {
	id := "550e8400-e29b-41d4-a716-446655440000"
	obj1 := mv.BuildRoles().SetRule("n", mv.Int()).Done()
	for label, c := range map[string]struct {
		rule mv.Rules
		json string
		want interface{}
	}{
		"str":            {mv.Str(), `"a"`, "a"},
		"email":          {mv.Email(), `"a@b.co"`, "a@b.co"},
		"regex":          {mv.Str().Regex("^a$"), `"a"`, "a"},
		"int":            {mv.Int(), `7`, 7},
		"int64":          {mv.Int64(), `7`, int64(7)},
		"float64":        {mv.Float64(), `7`, float64(7)},
		"bool":           {mv.Bool(), `true`, true},
		"uuid":           {mv.UUID(), `"` + id + `"`, uuid.MustParse(id)},
		"str enum":       {mv.StrEnum("a"), `"a"`, "a"},
		"int enum":       {mv.IntEnum(7), `7`, 7},
		"date":           {mv.Date(), `"2026-01-02"`, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		"any":            {mv.Any(), `7`, float64(7)},
		"list":           {mv.List(mv.Int()), `[7]`, arr{7}},
		"object":         {mv.NestedObject(obj1), `{"n":7,"x":1}`, obj{"n": 7}},
		"list of object": {mv.ListOfObject(obj1), `[{"n":7,"x":1}]`, arr{obj{"n": 7}}},
	} {
		t.Run(label, func(t *testing.T) {
			var got []interface{}
			rule := c.rule.Check(func(v interface{}) error { got = append(got, v); return nil })
			r := httptest.NewRequest("POST", "/", strings.NewReader(`{"f":`+c.json+`}`))
			op, err := mv.NewValidateBuilder().SetRules(one(rule)).LoadJsonHttp(r)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = op.RunValidate(); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0], c.want) {
				t.Fatalf("RunValidate: check got %#v, want one %#v", got, c.want)
			}
			got = nil
			if _, err = op.RunValidateAll(0); err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], c.want) {
				t.Fatalf("RunValidateAll: check got %#v, %v", got, err)
			}
			got = nil
			var raw interface{}
			_ = json.Unmarshal([]byte(c.json), &raw)
			if _, err = mv.ValidateValue(raw, rule, mv.FromHttpJson); err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], c.want) {
				t.Fatalf("ValidateValue: check got %#v, %v", got, err)
			}
		})
	}
}

func TestV0055_CheckErrors(t *testing.T) {
	rules := one(mv.Int().WithMax(10).Check(even))
	checkAll(t, rules, obj{"f": 4})
	checkAll(t, rules, obj{"f": 3}, "f: must be even")
	checkAll(t, rules, obj{"f": 11}, "f: the field 'f' should be at most 10")
	first, all := runBoth(t, rules, obj{"f": 3}, 0)
	if !errors.Is(first, errOdd) || !errors.Is(all, errOdd) || mv.CodeOf(first) != mv.CodeCustom ||
		collected(t, all).Errors[0].Code != mv.CodeCustom {
		t.Fatalf("got %v (%s), %v", first, mv.CodeOf(first), all)
	}
	// in a form, the check still gets an int
	if _, err := v51Form(mv.Int().Check(even), "3"); !errors.Is(err, errOdd) {
		t.Fatalf("got %v", err)
	}
	// missing and null values are skipped, a missing required value is not
	checkAll(t, one(mv.Int().Check(even).Nullable()), obj{"f": nil})
	checkAll(t, one(mv.Int().Check(even)), obj{}, "f: we need 'f' field")

	first, _ = runBoth(t, one(mv.Int().Check(even).Default(3)), obj{}, 0)
	if mv.CodeOf(first) != mv.CodeInvalidRule || !errors.Is(first, errOdd) {
		t.Fatalf("got %v (%s)", first, mv.CodeOf(first))
	}
	first, _ = runBoth(t, one(mv.Int().Check(nil)), obj{"f": 1}, 0)
	if mv.CodeOf(first) != mv.CodeInvalidRule {
		t.Fatalf("got %v (%s)", first, mv.CodeOf(first))
	}
}

func TestV0055_CheckOrderAndSharing(t *testing.T) {
	fail := func(text string) mv.CheckFunc {
		return func(interface{}) error { return errors.New(text) }
	}
	base := mv.Int().Check(even)
	a, b := base.Check(fail("a")), base.Check(fail("b"))
	checkAll(t, one(base), obj{"f": 2})
	checkAll(t, one(a), obj{"f": 2}, "f: a")
	checkAll(t, one(b), obj{"f": 2}, "f: b")
	checkAll(t, one(a), obj{"f": 1}, "f: must be even")
}

func TestV0055_CheckLists(t *testing.T) {
	short := func(v interface{}) error {
		if len(v.([]interface{})) > 2 {
			return errors.New("too many")
		}
		return nil
	}
	checkAll(t, one(mv.List(mv.Int().Check(even))), obj{"f": arr{2, 3, 4, 5}},
		"f[1]: must be even", "f[3]: must be even")
	checkAll(t, one(mv.List(mv.Int().Check(even)).Check(short)), obj{"f": arr{2, 4, 6}}, "f: too many")
	// the list check waits for valid items
	checkAll(t, one(mv.List(mv.Int().Check(even)).Check(short)), obj{"f": arr{2, 4, 5}}, "f[2]: must be even")
	checkAll(t, one(mv.List(mv.Int().Check(even).Nullable())), obj{"f": arr{nil, 2}})
	checkAll(t, one(mv.List(mv.Any()).Check(short)), obj{"f": arr{1, 2, 3}}, "f: too many")

	anyItem := mv.Any().Check(func(v interface{}) error {
		if v == "bad" {
			return errors.New("bad item")
		}
		return nil
	})
	checkAll(t, one(mv.List(anyItem)), obj{"f": arr{nil, "bad", 1, "bad"}}, "f[1]: bad item", "f[3]: bad item")
	for _, item := range []mv.Rules{mv.IntEnum(1, 2), mv.Int()} {
		checkAll(t, one(mv.List(item.Check(even))), obj{"f": arr{2, 1}}, "f[1]: must be even")
	}
}

func TestV0055_CheckObjects(t *testing.T) {
	ordered := func(v interface{}) error {
		m := v.(map[string]interface{})
		if m["min"].(int) > m["max"].(int) {
			return errors.New("min is above max")
		}
		return nil
	}
	limits := mv.BuildRoles().SetRule("min", mv.Int()).SetRule("max", mv.Int()).Done()
	good, bad := obj{"min": 1, "max": 2}, obj{"min": 3, "max": 2}
	broken := obj{"min": "x", "max": 2}

	checkAll(t, one(mv.NestedObject(limits).Check(ordered)), obj{"f": good})
	checkAll(t, one(mv.NestedObject(limits).Check(ordered)), obj{"f": bad}, "f: min is above max")
	// not run, or it would panic, while a field is invalid
	checkAll(t, one(mv.NestedObject(limits).Check(ordered)), obj{"f": broken}, "f.min: the field 'min' should be 'int'")
	checkAll(t, one(mv.NestedObject(limits).Check(ordered).Nullable()), obj{"f": nil})

	checkAll(t, one(mv.List(mv.NestedObject(limits).Check(ordered))), obj{"f": arr{good, bad, broken, bad}},
		"f[1]: min is above max", "f[2].min: the field 'min' should be 'int'", "f[3]: min is above max")

	single := func(v interface{}) error {
		if len(v.([]interface{})) != 1 {
			return errors.New("need one")
		}
		return nil
	}
	checkAll(t, one(mv.ListOfObject(limits).Check(single)), obj{"f": arr{good}})
	checkAll(t, one(mv.ListOfObject(limits).Check(single)), obj{"f": arr{good, good}}, "f: need one")
	checkAll(t, one(mv.ListOfObject(limits).Check(single)), obj{"f": arr{good, broken}}, "f[1].min: the field 'min' should be 'int'")

	// inner checks run before outer ones
	outer := mv.BuildRoles().SetRule("in", mv.NestedObject(limits).Check(ordered)).Done()
	never := func(interface{}) error { return errors.New("outer") }
	checkAll(t, one(mv.NestedObject(outer).Check(never)), obj{"f": obj{"in": bad}}, "f.in: min is above max")
	checkAll(t, one(mv.NestedObject(outer).Check(never)), obj{"f": obj{"in": good}}, "f: outer")
}

func TestV0055_CheckDoesNotChangeTheResult(t *testing.T) {
	inner := mv.BuildRoles().SetRule("n", mv.Int()).Done()
	spoil := func(v interface{}) error {
		switch v := v.(type) {
		case map[string]interface{}:
			v["n"] = 99
		case []interface{}:
			v[0] = 99
		}
		return nil
	}
	rules := mv.BuildRoles().
		SetRule("o", mv.NestedObject(inner).Check(spoil)).
		SetRule("l", mv.List(mv.Int()).Check(spoil)).
		SetRule("a", mv.Any()).Done()
	op, err := mv.NewValidateBuilder().SetRules(rules).Load(obj{"o": obj{"n": 1}, "l": arr{1}, "a": 1})
	if err != nil {
		t.Fatal(err)
	}
	extra, err := op.RunValidate()
	if err != nil {
		t.Fatal(err)
	}
	if got := extra.GetData(); fmt.Sprint(got["o"], got["l"]) != "map[n:1] [1]" {
		t.Fatalf("got %#v", got)
	}
}

func TestV0055_CheckRunsBeforeManipulator(t *testing.T) {
	var seen interface{}
	rules := mv.BuildRoles().
		SetRule("f", mv.Str().Check(func(v interface{}) error { seen = v; return nil })).
		SetManipulator("f", func(v interface{}) (interface{}, error) { return "changed", nil }).Done()
	checkAll(t, rules, obj{"f": "raw"})
	if seen != "raw" {
		t.Fatalf("check got %v", seen)
	}
}

func TestV0055_CheckNumberOutOfRange(t *testing.T) {
	rule := mv.Rules{Type: reflect.Int8}.Check(func(v interface{}) error { _ = v.(int8); return nil })
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"f":300}`))
	op, err := mv.NewValidateBuilder().SetRules(one(rule)).LoadJsonHttp(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = op.RunValidate(); mv.CodeOf(err) != mv.CodeInvalidType {
		t.Fatalf("got %v (%s)", err, mv.CodeOf(err))
	}
}

func TestV0055_CheckEveryElementKind(t *testing.T) {
	const id, day = "550e8400-e29b-41d4-a716-446655440000", "2026-01-02"
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	inner := mv.BuildRoles().SetRule("n", mv.Int()).Done()
	for label, c := range map[string]struct {
		elem mv.Rules
		in   interface{}
		want interface{}
	}{
		"str":      {mv.Str(), "a", "a"},
		"email":    {mv.Email(), "a@b.co", "a@b.co"},
		"ipv4":     {mv.IPv4(), "1.2.3.4", "1.2.3.4"},
		"regex":    {mv.Str().Regex("a"), "a", "a"},
		"int":      {mv.Int(), 7.0, 7},
		"int64":    {mv.Int64(), 7.0, int64(7)},
		"float64":  {mv.Float64(), 7.5, 7.5},
		"bool":     {mv.Bool(), true, true},
		"uuid":     {mv.UUID(), id, uuid.MustParse(id)},
		"str enum": {mv.StrEnum("a"), "a", "a"},
		"int enum": {mv.IntEnum(7), 7.0, 7},
		"date":     {mv.Date(), day, at},
		"any":      {mv.Any(), 7.0, 7.0},
		"object":   {mv.NestedObject(inner), obj{"n": 7.0}, obj{"n": 7}},
	} {
		t.Run(label, func(t *testing.T) {
			var items, lists []interface{}
			rule := mv.List(c.elem.Check(func(v interface{}) error { items = append(items, v); return nil })).
				Check(func(v interface{}) error { lists = append(lists, v); return nil })
			body, _ := json.Marshal(obj{"f": arr{c.in, c.in}})
			op, err := mv.NewValidateBuilder().SetRules(one(rule)).
				LoadJsonHttp(httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = op.RunValidate(); err != nil {
				t.Fatal(err)
			}
			if want := (arr{c.want, c.want}); !reflect.DeepEqual(items, want) || !reflect.DeepEqual(lists, arr{want}) {
				t.Fatalf("item check got %#v, list check got %#v", items, lists)
			}
		})
	}
}

func TestV0055_CheckObjectDefault(t *testing.T) {
	inner := mv.BuildRoles().SetRule("n", mv.Int()).Done()
	fail := func(interface{}) error { return errOdd }
	first, _ := runBoth(t, one(mv.NestedObject(inner).Check(fail).Default(obj{"n": 1})), obj{}, 0)
	if !errors.Is(first, errOdd) || mv.CodeOf(first) != mv.CodeInvalidRule {
		t.Fatalf("got %v (%s)", first, mv.CodeOf(first))
	}
}

func TestV0055_CheckOnDefaults(t *testing.T) {
	user := mv.BuildRoles().SetRule("name", mv.Str()).Done()
	refuse := func(interface{}) error { return errors.New("refused") }
	for label, tc := range map[string]struct {
		rule mv.Rules
		data obj
	}{
		"item":   {mv.List(mv.Int().Default(1).Check(refuse)), obj{"f": arr{nil}}},
		"list":   {mv.List(mv.Int()).Default([]int{1}).Check(refuse), obj{}},
		"object": {mv.NestedObject(user).Default(obj{"name": "a"}).Check(refuse), obj{}},
	} {
		t.Run(label, func(t *testing.T) {
			first, all := runBoth(t, one(tc.rule), tc.data, 0)
			if mv.CodeOf(first) != mv.CodeInvalidRule || first.Error() != "refused" || len(collected(t, all).Errors) != 1 {
				t.Fatalf("got %v, %v", first, all)
			}
		})
	}
}
