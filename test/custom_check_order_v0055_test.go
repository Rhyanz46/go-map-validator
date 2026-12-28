package test

import (
	"bytes"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

func refuse(interface{}) error { return errors.New("refused") }

func TestV0055_ChecksAroundAListRunBeforeItsItemsAreFinished(t *testing.T) {
	var events []string
	log := func(name string) mv.CheckFunc {
		return func(interface{}) error { events = append(events, name); return nil }
	}
	item := func() mv.RulesWrapper {
		return mv.BuildRoles().SetRule("a", mv.Str()).SetRule("b", mv.Str().Nullable().UniqueFrom("a")).
			SetManipulator("a", func(v interface{}) (interface{}, error) {
				events = append(events, "change "+v.(string))
				return v.(string) + "!", nil
			}).Done()
	}
	holder := mv.BuildRoles().SetRule("items", mv.ListOfObject(item())).
		SetManipulator("items", func(v interface{}) (interface{}, error) {
			events = append(events, fmt.Sprint("change ", v))
			return v, nil
		}).Done()
	two := arr{obj{"a": "1"}, obj{"a": "2"}}
	for label, c := range map[string]struct {
		rule mv.Rules
		in   interface{}
		want []string
	}{
		"list":             {mv.ListOfObject(item()).Check(log("list")), two, []string{"list", "change 1", "change 2"}},
		"items and a list": {mv.List(mv.NestedObject(item()).Check(log("item"))).Check(log("list")), two, []string{"item", "item", "list", "change 1", "change 2"}},
		"object": {mv.NestedObject(holder).Check(log("object")), obj{"items": two},
			[]string{"object", "change 1", "change 2", "change [map[a:1! b:<nil>] map[a:2! b:<nil>]]"}},
		"list in a list": {mv.ListOfObject(holder).Check(log("list")), arr{obj{"items": two}},
			[]string{"list", "change 1", "change 2", "change [map[a:1! b:<nil>] map[a:2! b:<nil>]]"}},
	} {
		t.Run(label, func(t *testing.T) {
			events = nil
			first, all := runBoth(t, one(c.rule), obj{"f": c.in}, 0)
			if first != nil || all != nil {
				t.Fatal(first, all)
			}
			if want := append(append([]string{}, c.want...), c.want...); !reflect.DeepEqual(events, want) {
				t.Fatalf("got %q, want %q", events, want)
			}
		})
	}

	// the error of the check comes first
	failing := mv.BuildRoles().SetRule("a", mv.Int()).SetRule("b", mv.Int().UniqueFrom("a")).
		SetManipulator("a", func(interface{}) (interface{}, error) { return nil, errors.New("changed") }).Done()
	unique := mv.BuildRoles().SetRule("a", mv.Int()).SetRule("b", mv.Int().UniqueFrom("a")).Done()
	for _, w := range []mv.RulesWrapper{failing, unique} {
		payload := obj{"f": arr{obj{"a": 1, "b": 1}}}
		checkAll(t, one(mv.ListOfObject(w).Check(refuse)), payload, "f: refused")
		first, all := runBoth(t, one(mv.ListOfObject(w).Check(func(interface{}) error { return nil })), payload, 0)
		if first == nil || all == nil {
			t.Fatal("the items were not finished")
		}
	}
}

func TestV0055_ListCheckSkippedWhenAnItemIsNotAnObject(t *testing.T) {
	w := mv.BuildRoles().SetRule("a", mv.Int()).Done()
	first, all := runBoth(t, one(mv.List(mv.NestedObject(w)).Check(refuse)), obj{"f": arr{"x", obj{"a": 1}}}, 0)
	errs := collected(t, all).Errors
	if mv.CodeOf(first) != mv.CodeInvalidType || len(errs) != 1 || errs[0].Path != "f[0]" {
		t.Fatalf("got %v and %v", first, all)
	}
}

func TestV0055_CheckCannotChangeTypedMapsAndSlices(t *testing.T) {
	spoil := func(v interface{}) error {
		r := reflect.ValueOf(v)
		if r.Kind() == reflect.Map {
			r.SetMapIndex(r.MapKeys()[0], reflect.Zero(r.Type().Elem()))
			return nil
		}
		if first := r.Index(0); first.Kind() == reflect.Map || first.Kind() == reflect.Slice {
			return errors.New("use a nested case")
		}
		r.Index(0).Set(reflect.Zero(r.Type().Elem()))
		return nil
	}
	inner := func(f mv.CheckFunc) mv.CheckFunc {
		return func(v interface{}) error { return f(reflect.ValueOf(v).Index(0).Interface()) }
	}
	type names []string
	for label, c := range map[string]struct {
		rule mv.Rules
		in   func() interface{}
	}{
		"slice":           {mv.Any().Check(spoil), func() interface{} { return []string{"a"} }},
		"named slice":     {mv.Any().Check(spoil), func() interface{} { return names{"a"} }},
		"map":             {mv.Any().Check(spoil), func() interface{} { return map[string]string{"k": "a"} }},
		"slice of maps":   {mv.Any().Check(inner(spoil)), func() interface{} { return []map[string]interface{}{{"k": 1}} }},
		"slice of slices": {mv.Any().Check(inner(spoil)), func() interface{} { return [][]int{{1}} }},
		"array":           {mv.Any().Check(inner(spoil)), func() interface{} { return [1][]int{{1}} }},
		"slice rule":      {mv.Rules{Type: reflect.Slice}.Check(spoil), func() interface{} { return arr{"a", nil} }},
		"map rule":        {mv.Rules{Type: reflect.Map}.Check(spoil), func() interface{} { return obj{"k": "a"} }},
	} {
		t.Run(label, func(t *testing.T) {
			payload := obj{"f": c.in()}
			op, err := mv.NewValidateBuilder().SetRules(one(c.rule)).Load(payload)
			if err != nil {
				t.Fatal(err)
			}
			extra, err := op.RunValidate()
			if err != nil {
				t.Fatal(err)
			}
			if got := extra.GetData()["f"]; !reflect.DeepEqual(got, c.in()) || !reflect.DeepEqual(payload["f"], c.in()) {
				t.Fatalf("result %#v, payload %#v", got, payload["f"])
			}
		})
	}
}

func TestV0055_CheckInNestedListIsARuleError(t *testing.T) {
	for label, rule := range map[string]mv.Rules{
		"element":    mv.List(mv.List(mv.Str().Check(refuse))),
		"inner list": mv.List(mv.List(mv.Str()).Check(refuse)),
	} {
		first, all := runBoth(t, one(rule), obj{"f": arr{"a"}}, 0)
		if mv.CodeOf(first) != mv.CodeInvalidRule || collected(t, all).Errors[0].Code != mv.CodeInvalidRule {
			t.Fatalf("%s: got %v and %v", label, first, all)
		}
	}
	checkAll(t, one(mv.List(mv.List(mv.Str()))), obj{"f": arr{"a"}})
}

func TestV0055_CheckRunsOncePerFreeObject(t *testing.T) {
	calls := 0
	rule := mv.Rules{Any: true, Object: mv.BuildRoles().SetRule("a", mv.Int()).Done()}.
		Check(func(interface{}) error { calls++; return nil })
	runBoth(t, one(mv.List(rule)), obj{"f": arr{obj{"a": 1}, "free"}}, 0)
	if calls != 4 { // two items in two runs
		t.Fatalf("%d calls", calls)
	}
}

func TestV0055_BadItemDefaultIsARuleError(t *testing.T) {
	pass := func(interface{}) error { return nil }
	list := mv.List(mv.Rules{Type: reflect.Int8}.Default(300))
	holder := mv.BuildRoles().SetRule("l", list).Done()
	for label, c := range map[string]struct {
		rule mv.Rules
		in   interface{}
	}{
		"list":      {list.Check(pass), arr{nil}},
		"in object": {mv.NestedObject(holder).Check(pass), obj{"l": arr{nil}}},
	} {
		first, all := runBoth(t, one(c.rule), obj{"f": c.in}, 0)
		if mv.CodeOf(first) != mv.CodeInvalidRule || collected(t, all).Errors[0].Code != mv.CodeInvalidRule {
			t.Fatalf("%s: got %v and %v", label, first, all)
		}
	}
}

func TestV0055_EveryCutBodyIsAnError(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("a", "1")
	_ = w.WriteField("n", "2")
	part, _ := w.CreateFormFile("file", "x.txt")
	_, _ = part.Write([]byte("hello"))
	_ = w.Close()
	rules := mv.BuildRoles().SetRule("a", mv.Str().Nullable()).SetRule("n", mv.Str().Nullable()).
		SetRule("file", mv.File().Nullable()).Done()
	for contentType, text := range map[string]string{
		w.FormDataContentType():             body.String(),
		"application/x-www-form-urlencoded": "a=1&n=2",
	} {
		for _, parsedBefore := range []bool{false, true} {
			for limit := 0; limit < len(text); limit++ {
				r := httptest.NewRequest("POST", "/", strings.NewReader(text))
				r.Header.Set("Content-Type", contentType)
				r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, int64(limit))
				if parsedBefore {
					_ = r.ParseMultipartForm(1 << 20) // a middleware that ignores the error
				}
				_, err := mv.NewValidateBuilder().SetRules(rules).LoadFormHttp(r)
				var tooLarge *http.MaxBytesError
				if !errors.As(err, &tooLarge) {
					t.Fatalf("%s, limit %d of %d, parsed before %v: got %v", contentType, limit, len(text), parsedBefore, err)
				}
			}
		}
	}
}

func TestV0055_PresetFormAndOtherBodiesAreKept(t *testing.T) {
	rules := mv.BuildRoles().SetRule("a", mv.Str()).SetSetting(mv.Setting{Strict: true}).Done()
	for _, contentType := range []string{"application/x-www-form-urlencoded", "application/json"} {
		r := httptest.NewRequest("POST", "/", strings.NewReader("n=2&zz=1"))
		r.Header.Set("Content-Type", contentType)
		r.Form = url.Values{"a": {"preset"}}
		op, err := mv.NewValidateBuilder().SetRules(rules).LoadFormHttp(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = op.RunValidate(); err != nil {
			t.Fatal(err)
		}
		left := new(bytes.Buffer)
		if _, _ = left.ReadFrom(r.Body); left.String() != "n=2&zz=1" {
			t.Fatalf("%s: %q is left", contentType, left)
		}
	}
}
