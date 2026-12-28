package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

func v51JSON(rules mv.RulesWrapper, body string) (*mv.ExtraOperationData, error) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	op, err := mv.NewValidateBuilder().SetRules(rules).LoadJsonHttp(req)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func v51Map(rules mv.RulesWrapper, data map[string]interface{}) (*mv.ExtraOperationData, error) {
	op, err := mv.NewValidateBuilder().SetRules(rules).Load(data)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func v51Form(rule mv.Rules, value string) (*mv.ExtraOperationData, error) {
	rules := mv.BuildRoles().SetRule("n", rule)
	req := v50Urlencoded(http.MethodPost, "/", url.Values{"n": {value}}.Encode())
	op, err := mv.NewValidateBuilder().SetRules(rules).LoadFormHttp(req)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func v51WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q, got nil", want)
	}
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

// =====================================================================
// empty nested groups strip undeclared keys
// =====================================================================

func v51RecursiveRules() mv.RulesWrapper {
	node := mv.BuildRoles()
	return node.
		SetRule("next", mv.NestedObject(node).Nullable()).
		SetRule("leaf", mv.NestedObject(mv.BuildRoles()).Nullable())
}

func TestV0051_EmptyObjectRules_StripUndeclaredKeys(t *testing.T) {
	empty := mv.BuildRoles
	one := func(rule mv.Rules) mv.RulesWrapper { return mv.BuildRoles().SetRule("o", rule) }

	cases := map[string]struct {
		rules      mv.RulesWrapper
		body, want string
	}{
		"required":              {one(mv.NestedObject(empty())), `{"o":{"evil":1}}`, `{"o":{}}`},
		"empty input":           {one(mv.NestedObject(empty())), `{"o":{}}`, `{"o":{}}`},
		"literal":               {one(mv.Rules{Object: empty()}), `{"o":{"evil":{"x":[1]}}}`, `{"o":{}}`},
		"literal null flag":     {one(mv.Rules{Object: empty(), Null: true}), `{"o":{"evil":1}}`, `{"o":{}}`},
		"optional present":      {one(mv.NestedObject(empty()).Nullable()), `{"o":{"evil":1}}`, `{"o":{}}`},
		"optional null":         {one(mv.NestedObject(empty()).Nullable()), `{"o":null}`, `{"o":null}`},
		"optional missing":      {one(mv.NestedObject(empty()).Nullable()), `{}`, `{"o":null}`},
		"required if":           {one(mv.NestedObject(empty()).WithRequiredIf("x")), `{"x":1,"o":{"evil":1}}`, `{"o":{}}`},
		"default":               {one(mv.NestedObject(empty()).Default(map[string]interface{}{"a": 1})), `{}`, `{"o":{}}`},
		"any flag":              {one(mv.Rules{Any: true, Object: empty()}), `{"o":{"evil":1}}`, `{"o":{}}`},
		"deeper":                {one(mv.NestedObject(mv.BuildRoles().SetRule("p", mv.NestedObject(empty())))), `{"o":{"evil":1,"p":{"evil":1}}}`, `{"o":{"p":{}}}`},
		"list of object":        {one(mv.ListOfObject(empty())), `{"o":[{"evil":1},{}]}`, `{"o":[{},{}]}`},
		"list of nested object": {one(mv.List(mv.NestedObject(empty()))), `{"o":[{"evil":1}]}`, `{"o":[{}]}`},
		"inside list item":      {one(mv.ListOfObject(mv.BuildRoles().SetRule("p", mv.NestedObject(empty())))), `{"o":[{"evil":1,"p":{"evil":1}}]}`, `{"o":[{"p":{}}]}`},
		"list inside object":    {one(mv.NestedObject(mv.BuildRoles().SetRule("p", mv.ListOfObject(empty())))), `{"o":{"p":[{"evil":1}]}}`, `{"o":{"p":[{}]}}`},
		"recursion": {one(mv.NestedObject(v51RecursiveRules())),
			`{"o":{"next":{"next":{"evil":1,"leaf":{"evil":1}}}}}`,
			`{"o":{"leaf":null,"next":{"leaf":null,"next":{"leaf":{},"next":null}}}}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var payload map[string]interface{}
			if err := json.Unmarshal([]byte(tc.body), &payload); err != nil {
				t.Fatal(err)
			}
			fromJSON, err := v51JSON(tc.rules, tc.body)
			if err != nil {
				t.Fatalf("json: %v", err)
			}
			fromMap, err := v51Map(tc.rules, payload)
			if err != nil {
				t.Fatalf("map: %v", err)
			}
			for source, extra := range map[string]*mv.ExtraOperationData{"json": fromJSON, "map": fromMap} {
				got, err := json.Marshal(extra.GetData())
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != tc.want {
					t.Errorf("%s: GetData = %s, want %s", source, got, tc.want)
				}
				var bound, want map[string]interface{}
				if err := extra.Bind(&bound); err != nil {
					t.Fatal(err)
				}
				_ = json.Unmarshal([]byte(tc.want), &want)
				if !reflect.DeepEqual(bound, want) {
					t.Errorf("%s: Bind = %v, want %v", source, bound, want)
				}
			}
		})
	}
}

// Same as for groups with rules: the manipulator runs, its result is dropped.
func TestV0051_EmptyObjectRules_ManipulatorCannotLeak(t *testing.T) {
	called := false
	rules := mv.BuildRoles().
		SetRule("o", mv.NestedObject(mv.BuildRoles())).
		SetManipulator("o", func(v interface{}) (interface{}, error) { called = true; return v, nil })
	extra, err := v51JSON(rules, `{"o":{"evil":1}}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(extra.GetData()); got != "map[o:map[]]" || !called {
		t.Errorf("data = %s, manipulator called = %v", got, called)
	}
}

func TestV0051_EmptyObjectRules_UniqueComparesInput(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("a", mv.NestedObject(mv.BuildRoles())).
		SetRule("b", mv.NestedObject(mv.BuildRoles()).UniqueFrom("a"))
	if _, err := v51JSON(rules, `{"a":{"x":1},"b":{"x":2}}`); err != nil {
		t.Errorf("different objects must stay valid: %v", err)
	}
	if _, err := v51JSON(rules, `{"a":{"x":1},"b":{"x":1}}`); err == nil {
		t.Error("equal objects must be rejected")
	}
}

func TestV0051_EmptyObjectRules_StrictStillRejects(t *testing.T) {
	strict := mv.BuildRoles().SetSetting(mv.Setting{Strict: true})
	for name, tc := range map[string]struct {
		rule mv.Rules
		body string
	}{
		"object": {mv.NestedObject(strict), `{"o":{"evil":1}}`},
		"list":   {mv.ListOfObject(strict), `{"o":[{"evil":1}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := v51JSON(mv.BuildRoles().SetRule("o", tc.rule), tc.body)
			v51WantErr(t, err, "'evil' is not allowed key")
		})
	}
}

func TestV0051_AnyObjectRulesKeepEverything(t *testing.T) {
	for name, tc := range map[string]struct {
		rule mv.Rules
		body string
	}{
		"AnonymousObject":       {mv.Rules{AnonymousObject: true}, `{"o":{"a":{"b":1}}}`},
		"Any":                   {mv.Any(), `{"o":{"a":{"b":1}}}`},
		"List(AnonymousObject)": {mv.List(mv.Rules{AnonymousObject: true}), `{"o":[{"a":1}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			extra, err := v51JSON(mv.BuildRoles().SetRule("o", tc.rule), tc.body)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := json.Marshal(extra.GetData()); string(got) != tc.body {
				t.Errorf("got %s, want %s", got, tc.body)
			}
		})
	}
	_, err := v51JSON(mv.BuildRoles().SetRule("o", mv.Rules{AnonymousObject: true}), `{"o":1}`)
	v51WantErr(t, err, "the field 'o' is not valid object")
}

// =====================================================================
// non-finite numbers
// =====================================================================

func TestV0051_Form_NonFiniteTextRejected(t *testing.T) {
	texts := []string{
		"NaN", "nan", "NAN",
		"Inf", "+Inf", "-Inf", "inf", "INF", "Infinity", "+infinity", "-INFINITY",
		"1e999", "-1e999", "0x1p99999", strings.Repeat("9", 400),
	}
	rules := map[string]mv.Rules{
		"float":          mv.Float64(),
		"float nullable": mv.Float64().Nullable(),
		"float between":  mv.Float64().Between(1, 2),
		"float min":      mv.Float64().WithMin(1),
		"float max":      mv.Float64().WithMax(1),
		"float32":        {Type: reflect.Float32},
		"int":            mv.Int(),
		"int min":        mv.Int().WithMin(1),
		"int64":          mv.Int64(),
		"uint8":          {Type: reflect.Uint8},
	}
	for name, rule := range rules {
		kind := "int"
		if rule.Type == reflect.Float32 || rule.Type == reflect.Float64 {
			kind = rule.Type.String()
		}
		for _, text := range texts {
			if _, err := v51Form(rule, text); err == nil {
				t.Errorf("%s: %.12q must be rejected", name, text)
			} else if want := "the field 'n' should be '" + kind + "'"; err.Error() != want {
				t.Errorf("%s: %.12q error = %q, want %q", name, text, err, want)
			}
		}
	}
	for _, text := range texts {
		if _, err := v51Form(mv.IntEnum(1, 2), text); err == nil {
			t.Errorf("enum: %.12q must be rejected", text)
		}
	}
}

func TestV0051_Form_NonFiniteCustomMessage(t *testing.T) {
	rule := mv.Float64().Between(1, 2).WithMsg(mv.CustomMsg{
		OnTypeNotMatch: mv.SetMessage("${field}: want a number, got ${actual_type}"),
	})
	for _, text := range []string{"NaN", "-Inf", "1e999"} {
		_, err := v51Form(rule, text)
		v51WantErr(t, err, "n: want a number, got string")
	}
}

func TestV0051_Form_OtherValuesUnchanged(t *testing.T) {
	for text, want := range map[string]interface{}{"1.5": 1.5, "1e2": 100.0, "1e-999": 0.0, "-3": -3.0} {
		extra, err := v51Form(mv.Float64(), text)
		if err != nil {
			t.Errorf("%q: %v", text, err)
		} else if got := extra.GetData()["n"]; got != want {
			t.Errorf("%q = %v, want %v", text, got, want)
		}
	}
	if _, err := v51Form(mv.Str(), "NaN"); err != nil {
		t.Errorf("a string field may hold NaN: %v", err)
	}
	// a default is not form text
	if _, err := v51Form(mv.Float64().Default(math.Inf(1)), ""); err != nil {
		t.Errorf("default without bounds: %v", err)
	}
}

func TestV0051_Map_NaNFailsBounds(t *testing.T) {
	const minErr = "the field 'n' should be at least 1"
	const maxErr = "the field 'n' should be at most 2"
	type named float64
	nan := math.NaN()
	msg := mv.CustomMsg{
		OnMin: mv.SetMessage("min ${expected_min_length}, got ${actual_length}"),
		OnMax: mv.SetMessage("max ${expected_max_length}, got ${actual_length}"),
	}
	list := func(v interface{}) interface{} { return []interface{}{1.5, v} }

	for name, tc := range map[string]struct {
		rule  mv.Rules
		value interface{}
		want  string
	}{
		"between":         {mv.Float64().Between(1, 2), nan, minErr},
		"min":             {mv.Float64().WithMin(1), nan, minErr},
		"max":             {mv.Float64().WithMax(2), nan, maxErr},
		"float32":         {mv.Rules{Type: reflect.Float32}.WithMax(2), float32(nan), maxErr},
		"named":           {mv.Float64().WithMax(2), named(nan), maxErr},
		"default":         {mv.Float64().WithMax(2).Default(nan), nil, maxErr},
		"list min":        {mv.List(mv.Float64().WithMin(1)), list(nan), minErr},
		"list max":        {mv.List(mv.Float64().WithMax(2)), list(nan), maxErr},
		"typed list":      {mv.List(mv.Float64().WithMax(2)), []float64{nan}, maxErr},
		"custom min":      {mv.Float64().WithMin(1).WithMsg(msg), nan, "min 1, got NaN"},
		"custom max":      {mv.Float64().WithMax(2).WithMsg(msg), nan, "max 2, got NaN"},
		"list custom min": {mv.List(mv.Float64().WithMin(1).WithMsg(msg)), list(nan), "min 1, got NaN"},
		"list custom max": {mv.List(mv.Float64().WithMax(2).WithMsg(msg)), list(nan), "max 2, got NaN"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := v51Map(mv.BuildRoles().SetRule("n", tc.rule), map[string]interface{}{"n": tc.value})
			v51WantErr(t, err, tc.want)
		})
	}

	t.Run("object inside list", func(t *testing.T) {
		rules := mv.BuildRoles().SetRule("o", mv.ListOfObject(mv.BuildRoles().SetRule("n", mv.Float64().Between(1, 2))))
		_, err := v51Map(rules, map[string]interface{}{"o": []interface{}{map[string]interface{}{"n": nan}}})
		v51WantErr(t, err, minErr)
	})
}

func TestV0051_Map_NaNWithoutBoundsUnchanged(t *testing.T) {
	nan := math.NaN()
	for name, tc := range map[string]struct {
		rule  mv.Rules
		value interface{}
	}{
		"float":      {mv.Float64(), nan},
		"list":       {mv.List(mv.Float64()), []interface{}{nan}},
		"list count": {mv.List(mv.Float64()).Between(1, 2), []interface{}{nan}},
		"any":        {mv.Any().Between(1, 2), nan},
	} {
		if _, err := v51Map(mv.BuildRoles().SetRule("n", tc.rule), map[string]interface{}{"n": tc.value}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestV0051_JSON_FileRuleRejectsPlainValues(t *testing.T) {
	const want = "the field 'f' is not valid file"
	file := mv.Rules{File: true}
	inner := mv.BuildRoles().SetRule("f", file)
	for _, value := range []string{`"text"`, `""`, `5`, `9007199254740993`, `true`, `[1]`, `{"evil":1}`} {
		for name, tc := range map[string]struct {
			rules mv.RulesWrapper
			body  string
		}{
			"top level":      {inner, `{"f":` + value + `}`},
			"optional":       {mv.BuildRoles().SetRule("f", mv.Rules{File: true, Null: true}), `{"f":` + value + `}`},
			"nested object":  {mv.BuildRoles().SetRule("o", mv.NestedObject(inner)), `{"o":{"f":` + value + `}}`},
			"list of object": {mv.BuildRoles().SetRule("o", mv.ListOfObject(inner)), `{"o":[{"f":` + value + `}]}`},
			"list":           {mv.BuildRoles().SetRule("f", mv.List(file)), `{"f":[` + value + `]}`},
		} {
			t.Run(name+" "+value, func(t *testing.T) {
				_, err := v51JSON(tc.rules, tc.body)
				v51WantErr(t, err, want)
			})
		}
	}
	_, err := mv.ValidateValue("text", file, mv.FromHttpJson, "f")
	v51WantErr(t, err, want)
}

func TestV0051_JSON_FileRuleCustomMessage(t *testing.T) {
	rule := mv.Rules{File: true}.WithMsg(mv.CustomMsg{OnTypeNotMatch: mv.SetMessage("${field}: ${expected_type}, got ${actual_type}")})
	_, err := v51JSON(mv.BuildRoles().SetRule("f", rule), `{"f":"text"}`)
	v51WantErr(t, err, "f: struct, got string")
}

func TestV0051_JSON_FileRuleMissingOrDefault(t *testing.T) {
	optional := mv.Rules{File: true, Null: true}
	for _, body := range []string{`{}`, `{"f":null}`} {
		if _, err := v51JSON(mv.BuildRoles().SetRule("f", optional), body); err != nil {
			t.Errorf("optional %s: %v", body, err)
		}
		res, err := v51JSON(mv.BuildRoles().SetRule("f", optional.Default("default.png")), body)
		if err != nil {
			t.Fatalf("default %s: %v", body, err)
		}
		if got := res.GetData()["f"]; got != "default.png" {
			t.Errorf("default %s = %v", body, got)
		}
	}
}

func TestV0051_FileRuleKeepsRealFiles(t *testing.T) {
	want := mv.FileRequest{FileInfo: &multipart.FileHeader{Filename: "a.png"}}
	rule := mv.Rules{File: true}
	for _, from := range []mv.LoadFromType{mv.FromHttpJson, mv.FromJSONEncoder, mv.FromHttpMultipartForm, mv.FromMapString} {
		got, err := mv.ValidateValue(want, rule, from, "f")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("source %v: got %v, err %v", from, got, err)
		}
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("f", "a.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("data"))
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	op, err := mv.NewValidateBuilder().SetRules(mv.BuildRoles().SetRule("f", rule)).LoadFormHttp(req)
	if err != nil {
		t.Fatal(err)
	}
	res, err := op.RunValidate()
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := res.GetData()["f"].(mv.FileRequest); !ok || got.FileInfo.Filename != "a.png" {
		t.Errorf("uploaded file = %#v", res.GetData()["f"])
	}

	// Load(map) keeps accepting whatever the caller put there
	if _, err := v51Map(mv.BuildRoles().SetRule("f", rule), map[string]interface{}{"f": "/tmp/a.png"}); err != nil {
		t.Errorf("map: %v", err)
	}
	// ...but a NestedObject is converted through JSON, which loses the file
	nested := mv.BuildRoles().SetRule("o", mv.NestedObject(mv.BuildRoles().SetRule("f", rule)))
	_, err = v51Map(nested, map[string]interface{}{"o": map[string]interface{}{"f": want}})
	v51WantErr(t, err, "the field 'f' is not valid file")
}
