package test

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

type obj = map[string]interface{}
type arr = []interface{}

// runBoth validates the same payload in both modes.
func runBoth(t *testing.T, rules mv.RulesWrapper, payload obj, max int) (first error, all error) {
	t.Helper()
	op, err := mv.NewValidateBuilder().SetRules(rules).Load(payload)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	_, first = op.RunValidate()
	extra, all := op.RunValidateAll(max)
	if all != nil && extra != nil {
		t.Fatalf("expected no data next to an error, got %v", extra)
	}
	return first, all
}

func collected(t *testing.T, err error) *mv.ValidationErrors {
	t.Helper()
	var ve *mv.ValidationErrors
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationErrors, got %T: %v", err, err)
	}
	return ve
}

// checkAll compares "path: message" lines and the parity with RunValidate.
func checkAll(t *testing.T, rules mv.RulesWrapper, payload obj, want ...string) {
	t.Helper()
	first, all := runBoth(t, rules, payload, 0)
	if len(want) == 0 {
		if first != nil || all != nil {
			t.Fatalf("expected no error, got first=%v all=%v", first, all)
		}
		return
	}
	ve := collected(t, all)
	var got []string
	for _, fe := range ve.Errors {
		got = append(got, fe.Path+": "+fe.Error())
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if ve.Truncated {
		t.Fatal("must not be truncated")
	}
	if first == nil || first.Error() != all.Error() {
		t.Fatalf("first error differs: RunValidate=%v RunValidateAll=%v", first, all)
	}
}

func TestRunValidateAllCollectsNestedErrors(t *testing.T) {
	address := mv.BuildRoles().
		SetRule("city", mv.Str()).
		SetRule("zip", mv.Str().WithMax(5)).
		Done()
	item := mv.BuildRoles().
		SetRule("name", mv.Str()).
		SetRule("qty", mv.Int().WithMin(1)).
		Done()
	rules := mv.BuildRoles().
		SetRule("address", mv.NestedObject(address)).
		SetRule("email", mv.Email()).
		SetRule("items", mv.ListOfObject(item)).
		SetRule("tags", mv.List(mv.Str().WithMax(3))).
		Done()
	checkAll(t, rules, obj{
		"address": obj{"zip": "1234567"},
		"email":   "nope",
		"items": arr{
			obj{"qty": 0},
			obj{"name": "ok", "qty": 2},
			obj{"name": 7, "qty": 1},
			"text",
		},
		"tags": arr{"ok", "long one", 5},
	},
		"address.city: we need 'city' field",
		"address.zip: the field 'zip' should have at most 5 characters",
		"email: the field 'email' is not valid email",
		"items[0].name: we need 'name' field",
		"items[0].qty: the field 'qty' should be at least 1",
		"items[2].name: the field 'name' should be 'string'",
		"items[3]: the field 'items' is not valid object",
		"tags[1]: the field 'tags' should have at most 3 characters",
		"tags[2]: the field 'tags' should be string",
	)
}

func TestRunValidateAllListInsideListItems(t *testing.T) {
	inner := mv.BuildRoles().SetRule("id", mv.UUID()).Done()
	outer := mv.BuildRoles().
		SetRule("subs", mv.List(mv.NestedObject(inner))).
		SetRule("tags", mv.List(mv.Str())).
		Done()
	rules := mv.BuildRoles().SetRule("items", mv.ListOfObject(outer)).Done()
	checkAll(t, rules, obj{"items": arr{
		obj{"subs": arr{obj{"id": "x"}, obj{}}, "tags": arr{1}},
	}},
		"items[0].subs[0].id: the field 'id' is not valid uuid",
		"items[0].subs[1].id: we need 'id' field",
		"items[0].tags[0]: the field 'tags' should be string",
	)
}

func TestRunValidateAllListOfNestedObjectReportsEveryNonObject(t *testing.T) {
	item := mv.BuildRoles().SetRule("name", mv.Str()).Done()
	rules := mv.BuildRoles().SetRule("items", mv.List(mv.NestedObject(item))).Done()
	checkAll(t, rules, obj{"items": arr{"a", obj{}, 3}},
		"items[0]: the field 'items' is not valid list object",
		"items[2]: the field 'items' is not valid list object",
		"items[1].name: we need 'name' field",
	)
}

// List(Any()) with Object rules checks objects and lets other elements pass.
func TestRunValidateAllAnyListWithObjectRules(t *testing.T) {
	rule := mv.List(mv.Any())
	rule.Object = mv.BuildRoles().SetRule("name", mv.Str()).Done()
	rules := mv.BuildRoles().SetRule("items", rule).Done()
	checkAll(t, rules, obj{"items": arr{1, "a"}})
	checkAll(t, rules, obj{"items": arr{1, nil, obj{}}},
		"items[1]: we need 'items' field",
		"items[2].name: we need 'name' field")
}

func TestRunValidateAllItemCountUsesAllItems(t *testing.T) {
	item := mv.BuildRoles().SetRule("name", mv.Str()).Done()
	rules := mv.BuildRoles().SetRule("items", mv.ListOfObject(item).WithMin(2)).Done()
	// two items were sent, so only the broken one is an error
	checkAll(t, rules, obj{"items": arr{obj{}, obj{"name": "a"}}},
		"items[0].name: we need 'name' field")
	checkAll(t, rules, obj{"items": arr{obj{}}},
		"items[0].name: we need 'name' field",
		"items: the field 'items' should have at least 2 items")
}

func TestRunValidateAllPrimitiveListContainer(t *testing.T) {
	rules := mv.BuildRoles().SetRule("tags", mv.List(mv.Str()).WithMax(2)).Done()
	checkAll(t, rules, obj{"tags": arr{"a", 1, "b"}},
		"tags[1]: the field 'tags' should be string",
		"tags: the field 'tags' should have at most 2 items")
}

func uniqueStringList() mv.Rules {
	rule := mv.Str()
	rule.List = mv.BuildListRoles().SetListRule(mv.ListRules{Unique: true})
	return rule
}

func TestRunValidateAllUniqueListSkippedAfterElementError(t *testing.T) {
	tags := uniqueStringList()
	rules := mv.BuildRoles().SetRule("tags", tags).Done()
	checkAll(t, rules, obj{"tags": arr{1, 1}},
		"tags[0]: the field 'tags' should be string",
		"tags[1]: the field 'tags' should be string")
	checkAll(t, rules, obj{"tags": arr{"a", "a", 1}},
		"tags[2]: the field 'tags' should be string")
	// valid elements are still compared, also after an error in another field
	checkAll(t, mv.BuildRoles().SetRule("name", mv.Str()).SetRule("tags", tags).Done(),
		obj{"name": 1, "tags": arr{"a", "a"}},
		"name: the field 'name' should be 'string'",
		"tags: the field 'tags' values must be unique")
	// the item count does not depend on the elements
	checkAll(t, mv.BuildRoles().SetRule("tags", tags.WithMax(1)).Done(), obj{"tags": arr{1, 1}},
		"tags[0]: the field 'tags' should be string",
		"tags[1]: the field 'tags' should be string",
		"tags: the field 'tags' should have at most 1 item")
}

// Comparing large invalid elements in pairs took seconds for a 1 MB body.
func TestRunValidateAllUniqueListLargeInvalidElements(t *testing.T) {
	const elements, size = 100, 5000
	tags := make(arr, elements)
	for i := range tags {
		element := make(arr, size+1)
		for j := range element {
			element[j] = float64(0)
		}
		element[size] = float64(i)
		tags[i] = element
	}
	rules := mv.BuildRoles().SetRule("tags", uniqueStringList()).Done()
	start := time.Now()
	_, err := runBoth(t, rules, obj{"tags": tags}, 0)
	if took := time.Since(start); took > time.Second {
		t.Errorf("validation took %v", took)
	}
	if ve := collected(t, err); len(ve.Errors) != elements || ve.Truncated {
		t.Fatalf("expected %d errors, got %d (truncated=%v)", elements, len(ve.Errors), ve.Truncated)
	}
}

func TestRunValidateAllQuotesUnusualKeys(t *testing.T) {
	inner := mv.BuildRoles().
		SetRule("x.y", mv.Str()).
		SetRule("", mv.Str()).
		SetRule("a-b_ü1", mv.Str()).
		Done()
	rules := mv.BuildRoles().
		SetRule("a[0]", mv.NestedObject(inner)).
		SetRule(`q"`, mv.Str()).
		SetRule("two words", mv.Str()).
		Done()
	checkAll(t, rules, obj{"a[0]": obj{}},
		`["a[0]"][""]: we need '' field`,
		`["a[0]"].a-b_ü1: we need 'a-b_ü1' field`,
		`["a[0]"]["x.y"]: we need 'x.y' field`,
		`["q\""]: we need 'q"' field`,
		`["two words"]: we need 'two words' field`,
	)
}

func TestRunValidateAllStrictAtEveryLevel(t *testing.T) {
	strict := mv.Setting{Strict: true}
	inner := mv.BuildRoles().SetRule("name", mv.Str()).SetSetting(strict).Done()
	rules := mv.BuildRoles().
		SetRule("child", mv.NestedObject(inner)).
		SetRule("items", mv.ListOfObject(inner)).
		SetSetting(strict).
		Done()
	checkAll(t, rules, obj{
		"child": obj{"z": 1},
		"items": arr{obj{"name": "a", "b": 1, "c": 1}},
		"y":     1,
		"x.x":   1,
	},
		`["x.x"]: 'x.x' is not allowed key`,
		"y: 'y' is not allowed key",
		"child.z: 'z' is not allowed key",
		"child.name: we need 'name' field",
		"items[0].b: 'b' is not allowed key",
		"items[0].c: 'c' is not allowed key",
	)
}

func TestRunValidateAllConditionalRequired(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("a", mv.Str()).
		SetRule("limit", mv.Int().Nullable()).
		SetRule("unit", mv.Str().WithRequiredIf("limit")).
		SetRule("x", mv.Str().WithRequiredWithout("other")).
		SetRule("y", mv.Str().WithRequiredWithout("other")).
		SetRule("z", mv.Str()).
		Done()
	// the checks still run although other fields failed, the last one included
	checkAll(t, rules, obj{"a": 1, "limit": 3},
		"a: the field 'a' should be 'string'",
		"z: we need 'z' field",
		"x: if field 'other' is null you need to put value in [x y] field",
		"unit: if field 'limit' is filled you need to put value in [unit] field also",
	)
	// a present but invalid field counts as filled
	checkAll(t, rules, obj{"a": "a", "limit": 3, "unit": 1, "x": 2, "z": "z"},
		"unit: the field 'unit' should be 'string'",
		"x: the field 'x' should be 'string'",
	)
}

func TestRunValidateAllConditionalRequiredInsideItems(t *testing.T) {
	item := mv.BuildRoles().
		SetRule("a", mv.Str().WithRequiredWithout("b")).
		SetRule("b", mv.Int().Nullable()).
		SetRule("c", mv.Str()).
		Done()
	rules := mv.BuildRoles().SetRule("items", mv.ListOfObject(item)).Done()
	checkAll(t, rules, obj{"items": arr{obj{"c": 1}}},
		"items[0].c: the field 'c' should be 'string'",
		"items[0].a: if field 'b' is null you need to put value in [a] field",
	)
}

func TestRunValidateAllSkipsManipulatorsAndUniqueAfterValidationError(t *testing.T) {
	calls := 0
	count := func(v interface{}) (interface{}, error) { calls++; return nil, errors.New("manipulator ran") }
	item := mv.BuildRoles().SetRule("name", mv.Str()).SetManipulator("name", count).Done()
	rules := mv.BuildRoles().
		SetRule("a", mv.Int()).
		SetRule("items", mv.ListOfObject(item)).
		SetRule("p", mv.Str()).
		SetRule("q", mv.Str().UniqueFrom("p")).
		SetManipulator("p", count).
		Done()
	checkAll(t, rules, obj{"a": "x", "items": arr{obj{"name": "n"}}, "p": "same", "q": "same"},
		"a: the field 'a' should be 'int'")
	if calls != 0 {
		t.Fatalf("manipulators ran %d times", calls)
	}
}

func TestRunValidateAllCollectsManipulatorErrors(t *testing.T) {
	boom := errors.New("boom")
	fail := func(v interface{}) (interface{}, error) { return nil, fmt.Errorf("bad %v: %w", v, boom) }
	listCalls := 0
	child := mv.BuildRoles().SetRule("c", mv.Str()).SetManipulator("c", fail).Done()
	item := mv.BuildRoles().SetRule("n", mv.Str()).SetManipulator("n", fail).Done()
	rules := mv.BuildRoles().
		SetRule("a", mv.Str()).
		SetRule("b", mv.Str().UniqueFrom("z")).
		SetRule("child", mv.NestedObject(child)).
		SetRule("items", mv.ListOfObject(item)).
		SetRule("z", mv.Str()).
		SetManipulator("a", fail).
		// must not see a list whose items failed
		SetManipulator("items", func(v interface{}) (interface{}, error) { listCalls++; return v, nil }).
		Done()
	payload := obj{"a": "1", "b": "s", "child": obj{"c": "2"}, "items": arr{obj{"n": "3"}, obj{"n": "4"}}, "z": "s"}
	checkAll(t, rules, payload,
		"items[0].n: bad 3: boom",
		"items[1].n: bad 4: boom",
		"a: bad 1: boom",
		"child.c: bad 2: boom",
	)
	if listCalls != 0 {
		t.Fatalf("list manipulator ran %d times", listCalls)
	}
	_, all := runBoth(t, rules, payload, 0)
	if !errors.Is(all, boom) {
		t.Fatal("errors.Is must reach a manipulator error")
	}
	var fe *mv.FieldError
	if !errors.As(all, &fe) || fe.Path != "items[0].n" {
		t.Fatalf("errors.As must reach a FieldError, got %v", fe)
	}
}

func TestRunValidateAllCollectsUniqueErrors(t *testing.T) {
	pair := func() mv.RulesWrapper {
		return mv.BuildRoles().
			SetRule("p", mv.Str()).
			SetRule("q", mv.Str().UniqueFrom("p", "r")).
			SetRule("r", mv.Str().Nullable()).
			Done()
	}
	upper := func(v interface{}) (interface{}, error) { return strings.ToUpper(v.(string)), nil }
	rules := pair().
		SetRule("child", mv.NestedObject(pair())).
		SetRule("items", mv.ListOfObject(pair())).
		SetManipulator("p", upper).
		SetManipulator("q", upper).
		Done()
	checkAll(t, rules, obj{
		"p": "a", "q": "A",
		"child": obj{"p": "a", "q": "a", "r": "a"},
		"items": arr{obj{"p": "a", "q": "a"}, obj{"p": "a", "q": "b"}, obj{"p": "c", "q": "c"}},
	},
		"items[0].q: value of 'q' and 'p' fields must be different",
		"items[2].q: value of 'q' and 'p' fields must be different",
		"child.q: value of 'q' and 'p' fields must be different",
		"q: value of 'q' and 'p' fields must be different",
	)
}

func TestRunValidateAllCap(t *testing.T) {
	rules := mv.BuildRoles().SetRule("n", mv.List(mv.Int())).Done()
	list := func(n int) obj {
		items := make(arr, n)
		for i := range items {
			items[i] = "x"
		}
		return obj{"n": items}
	}
	cases := []struct {
		bad, max, want int
		truncated      bool
	}{
		{100, 0, 100, false},
		{101, 0, 100, true},
		{101, -1, 100, true},
		{101, 200, 101, false},
		{2, 1, 1, true},
		{1, 1, 1, false},
	}
	for _, c := range cases {
		first, all := runBoth(t, rules, list(c.bad), c.max)
		ve := collected(t, all)
		if len(ve.Errors) != c.want || ve.Truncated != c.truncated {
			t.Errorf("%+v: got %d errors, truncated=%v", c, len(ve.Errors), ve.Truncated)
		}
		if first.Error() != all.Error() {
			t.Errorf("%+v: first error differs", c)
		}
	}
	if mv.DefaultMaxErrors != 100 {
		t.Errorf("unexpected default cap %d", mv.DefaultMaxErrors)
	}
}

// The cap must stop the run at every kind of error, not only in lists.
func TestRunValidateAllCapStopsEveryStage(t *testing.T) {
	calls := 0
	fail := func(v interface{}) (interface{}, error) { calls++; return nil, errors.New("bad") }
	manipulated := mv.BuildRoles().SetFieldsManipulator([]string{"a", "b", "c"}, fail)
	for _, f := range []string{"a", "b", "c"} {
		manipulated.SetRule(f, mv.Str())
	}
	strict := mv.BuildRoles().SetRule("ok", mv.Str().Nullable()).SetSetting(mv.Setting{Strict: true}).Done()
	unique := mv.BuildRoles().
		SetRule("a", mv.Str().UniqueFrom("b")).
		SetRule("b", mv.Str().UniqueFrom("a")).
		Done()
	payload := obj{"a": "1", "b": "1", "c": "1"}
	for name, rules := range map[string]mv.RulesWrapper{"manipulator": manipulated, "strict": strict, "unique": unique} {
		first, all := runBoth(t, rules, payload, 1)
		ve := collected(t, all)
		if len(ve.Errors) != 1 || !ve.Truncated || first.Error() != all.Error() {
			t.Errorf("%s: %v truncated=%v first=%v", name, ve.Errors, ve.Truncated, first)
		}
	}
	// one call in RunValidate, two in RunValidateAll: the second error is past the cap
	if calls != 3 {
		t.Errorf("expected 3 manipulator calls, got %d", calls)
	}
}

func TestRunValidateAllSuccessMatchesRunValidate(t *testing.T) {
	item := mv.BuildRoles().
		SetRule("name", mv.Str()).
		SetManipulator("name", func(v interface{}) (interface{}, error) { return strings.ToUpper(v.(string)), nil }).
		Done()
	rules := mv.BuildRoles().
		SetRule("d", mv.Str().Default("x")).
		SetRule("items", mv.ListOfObject(item)).
		SetRule("none", mv.Str().Nullable()).
		SetRule("tags", mv.List(mv.Str())).
		Done()
	op, err := mv.NewValidateBuilder().SetRules(rules).Load(obj{"items": arr{obj{"name": "a", "extra": 1}}, "tags": arr{"t"}})
	if err != nil {
		t.Fatal(err)
	}
	one, err := op.RunValidate()
	if err != nil {
		t.Fatal(err)
	}
	all, err := op.RunValidateAll(0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(one.GetData(), all.GetData()) ||
		!reflect.DeepEqual(one.GetFilledField(), all.GetFilledField()) ||
		!reflect.DeepEqual(one.GetNullField(), all.GetNullField()) {
		t.Fatalf("results differ: %v vs %v", one, all)
	}
}

type hookExt struct {
	before, after error
	afterCalls    int
}

func (h *hookExt) SetRoles(mv.RulesWrapper)                       {}
func (h *hookExt) BeforeLoad(interface{}) error                   { return nil }
func (h *hookExt) AfterLoad(*map[string]interface{}) error        { return nil }
func (h *hookExt) BeforeValidation(*map[string]interface{}) error { return h.before }
func (h *hookExt) AfterValidation(*map[string]interface{}) error {
	h.afterCalls++
	return h.after
}
func (h *hookExt) SetExtraData(*mv.ExtraOperationData) mv.ExtensionType { return h }

func TestRunValidateAllExtensionHooks(t *testing.T) {
	hookErr := errors.New("hook")
	rules := mv.BuildRoles().SetRule("a", mv.Str()).Done()
	run := func(ext *hookExt, payload obj) error {
		op, err := mv.NewValidateBuilder().AddExtension(ext).SetRules(rules).Load(payload)
		if err != nil {
			t.Fatal(err)
		}
		_, err = op.RunValidateAll(0)
		return err
	}
	if err := run(&hookExt{before: hookErr}, obj{}); err != hookErr {
		t.Errorf("BeforeValidation error must stay unwrapped, got %v", err)
	}
	if err := run(&hookExt{after: hookErr}, obj{"a": "x"}); err != hookErr {
		t.Errorf("AfterValidation error must stay unwrapped, got %v", err)
	}
	ext := &hookExt{after: hookErr}
	collected(t, run(ext, obj{}))
	if ext.afterCalls != 0 {
		t.Error("AfterValidation must not run after validation errors")
	}
}

func TestValidateJSONAll(t *testing.T) {
	type dto struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	rules := mv.BuildRoles().SetRule("name", mv.Str()).SetRule("age", mv.Int()).Done()
	run := func(body string, rules mv.RulesWrapper) (dto, error) {
		return mv.ValidateJSONAll[dto](httptest.NewRequest("POST", "/", strings.NewReader(body)), rules, 0)
	}

	got, err := run(`{"name":"bob","age":3}`, rules)
	if err != nil || got != (dto{"bob", 3}) {
		t.Fatalf("got %v, %v", got, err)
	}
	got, err = run(`{"name":1,"age":2.5}`, rules)
	if ve := collected(t, err); len(ve.Errors) != 2 || got != (dto{}) {
		t.Fatalf("got %v, %v", got, ve.Errors)
	}
	if _, err = run(`{`, rules); err != mv.ErrInvalidJsonFormat {
		t.Errorf("got %v", err)
	}
	if _, err = run(`{}`, mv.BuildRoles()); err != mv.ErrNoRules {
		t.Errorf("got %v", err)
	}
	if _, err = mv.ValidateJSONAll[dto](nil, rules, 0); err == nil {
		t.Error("a nil request must fail")
	}
	// Bind errors are not validation errors
	_, err = run(`{"name":{},"age":1}`, mv.BuildRoles().SetRule("name", mv.Any()).SetRule("age", mv.Int()).Done())
	var ve *mv.ValidationErrors
	if err == nil || errors.As(err, &ve) {
		t.Errorf("expected a plain Bind error, got %v", err)
	}
}

func TestRunValidateAllForm(t *testing.T) {
	rules := mv.BuildRoles().SetRule("age", mv.Int()).SetRule("email", mv.Email()).Done()
	r := httptest.NewRequest("POST", "/", strings.NewReader("age=x&email=y"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	op, err := mv.NewValidateBuilder().SetRules(rules).LoadFormHttp(r)
	if err != nil {
		t.Fatal(err)
	}
	_, err = op.RunValidateAll(0)
	if ve := collected(t, err); len(ve.Errors) != 2 {
		t.Fatalf("got %v", ve.Errors)
	}
}

func TestValidationErrorsZeroValue(t *testing.T) {
	if (&mv.ValidationErrors{}).Error() == "" || (&mv.FieldError{}).Error() == "" {
		t.Error("zero values must not have an empty message")
	}
}
