package test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

// =====================================================================
// helpers
// =====================================================================

func v50Urlencoded(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func v50Multipart(t *testing.T, target string, values, files map[string]string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range values {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range files {
		part, err := w.CreateFormFile(k, k+".txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write([]byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, target, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func v50NameRules(strict bool) mv.RulesWrapper {
	return mv.BuildRoles().
		SetRule("name", mv.Str()).
		SetSetting(mv.Setting{Strict: strict})
}

func v50RunForm(req *http.Request, rules mv.RulesWrapper, exts ...mv.ExtensionType) (*mv.ExtraOperationData, error) {
	builder := mv.NewValidateBuilder()
	for _, ext := range exts {
		builder.AddExtension(ext)
	}
	op, err := builder.SetRules(rules).LoadFormHttp(req)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func v50RunJSON(body string, rules mv.RulesWrapper) (*mv.ExtraOperationData, error) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	op, err := mv.NewValidateBuilder().SetRules(rules).LoadJsonHttp(req)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func v50WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %q, got nil", want)
	}
	if err.Error() != want {
		t.Fatalf("want error %q, got %q", want, err.Error())
	}
}

func v50WantOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// v50Ext records what AfterLoad sees and optionally drops keys.
type v50Ext struct {
	seen map[string]interface{}
	drop []string
}

func (e *v50Ext) SetRoles(mv.RulesWrapper)     {}
func (e *v50Ext) BeforeLoad(interface{}) error { return nil }
func (e *v50Ext) AfterLoad(data *map[string]interface{}) error {
	e.seen = map[string]interface{}{}
	for k, v := range *data {
		e.seen[k] = v
	}
	for _, k := range e.drop {
		delete(*data, k)
	}
	return nil
}
func (e *v50Ext) BeforeValidation(*map[string]interface{}) error       { return nil }
func (e *v50Ext) AfterValidation(*map[string]interface{}) error        { return nil }
func (e *v50Ext) SetExtraData(*mv.ExtraOperationData) mv.ExtensionType { return e }

// =====================================================================
// 1. strict forms
// =====================================================================

func TestV0050_StrictForm_UrlencodedUndeclaredRejected(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			_, err := v50RunForm(v50Urlencoded(method, "/", "name=bob&is_admin=true"), v50NameRules(true))
			v50WantErr(t, err, "'is_admin' is not allowed key")
		})
	}
}

func TestV0050_StrictForm_EmptyUndeclaredValueRejected(t *testing.T) {
	_, err := v50RunForm(v50Urlencoded(http.MethodPost, "/", "name=bob&is_admin="), v50NameRules(true))
	v50WantErr(t, err, "'is_admin' is not allowed key")
}

func TestV0050_StrictForm_MultipartValueRejected(t *testing.T) {
	req := v50Multipart(t, "/", map[string]string{"name": "bob", "is_admin": "true"}, nil)
	_, err := v50RunForm(req, v50NameRules(true))
	v50WantErr(t, err, "'is_admin' is not allowed key")
}

func TestV0050_StrictForm_MultipartFileRejected(t *testing.T) {
	req := v50Multipart(t, "/", map[string]string{"name": "bob"}, map[string]string{"shell": "x"})
	_, err := v50RunForm(req, v50NameRules(true))
	v50WantErr(t, err, "'shell' is not allowed key")
}

// FormValue does not parse a multipart body once a middleware called ParseForm,
// which must not become a way around strict mode.
func TestV0050_StrictForm_MultipartRejectedAfterParseForm(t *testing.T) {
	req := v50Multipart(t, "/", map[string]string{"is_admin": "true"}, nil)
	v50WantOK(t, req.ParseForm())
	rules := mv.BuildRoles().
		SetRule("name", mv.Str().Nullable()).
		SetSetting(mv.Setting{Strict: true})
	_, err := v50RunForm(req, rules)
	v50WantErr(t, err, "'is_admin' is not allowed key")
}

func TestV0050_StrictForm_QueryKeyThatIsAlsoInBodyRejected(t *testing.T) {
	_, err := v50RunForm(v50Urlencoded(http.MethodPost, "/?ref=q", "name=bob&ref=b"), v50NameRules(true))
	v50WantErr(t, err, "'ref' is not allowed key")
}

func TestV0050_StrictForm_ExtensionCanRemoveUndeclaredKey(t *testing.T) {
	ext := &v50Ext{drop: []string{"csrf", "blob"}}
	req := v50Multipart(t, "/",
		map[string]string{"name": "bob", "csrf": "tok"}, map[string]string{"blob": "x"})
	extra, err := v50RunForm(req, v50NameRules(true), ext)
	v50WantOK(t, err)
	if ext.seen["csrf"] != "tok" {
		t.Errorf("extension should see the undeclared value, got %#v", ext.seen["csrf"])
	}
	// not a FileRequest: extensions may rely on FileRequest.File being open
	file, ok := ext.seen["blob"].(*multipart.FileHeader)
	if !ok || file.Filename != "blob.txt" {
		t.Errorf("extension should see the undeclared file's metadata, got %#v", ext.seen["blob"])
	}
	if want := map[string]interface{}{"name": "bob"}; !reflect.DeepEqual(extra.GetData(), want) {
		t.Errorf("want %v, got %v", want, extra.GetData())
	}
}

func TestV0050_StrictForm_QueryKeysIgnored(t *testing.T) {
	target := "/?utm_source=mail&utm_campaign=x"
	_, err := v50RunForm(v50Urlencoded(http.MethodPost, target, "name=bob"), v50NameRules(true))
	v50WantOK(t, err)
	_, err = v50RunForm(v50Multipart(t, target, map[string]string{"name": "bob"}, nil), v50NameRules(true))
	v50WantOK(t, err)
	_, err = v50RunForm(httptest.NewRequest(http.MethodGet, target+"&name=bob", nil), v50NameRules(true))
	v50WantOK(t, err)
}

func TestV0050_StrictForm_DeclaredKeysPass(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("name", mv.Str()).
		SetRule("csrf", mv.Any().Nullable()).
		SetRule("avatar", mv.Rules{File: true}).
		SetSetting(mv.Setting{Strict: true})
	req := v50Multipart(t, "/",
		map[string]string{"name": "bob", "csrf": "tok"}, map[string]string{"avatar": "img"})
	extra, err := v50RunForm(req, rules)
	v50WantOK(t, err)
	if extra.GetData()["csrf"] != "tok" {
		t.Errorf("want csrf preserved, got %v", extra.GetData()["csrf"])
	}
	if file, ok := extra.GetData()["avatar"].(mv.FileRequest); !ok || file.File == nil {
		t.Errorf("want an opened avatar FileRequest, got %#v", extra.GetData()["avatar"])
	}

	rules = mv.BuildRoles().
		SetRule("name", mv.Str()).
		SetRule("csrf", mv.Any().Nullable()).
		SetSetting(mv.Setting{Strict: true})
	for _, body := range []string{"name=bob&csrf=tok", "name=bob&csrf=", "name=bob"} {
		_, err = v50RunForm(v50Urlencoded(http.MethodPost, "/", body), rules)
		v50WantOK(t, err)
	}
}

func TestV0050_NonStrictForm_Unchanged(t *testing.T) {
	requests := map[string]*http.Request{
		"urlencoded": v50Urlencoded(http.MethodPost, "/?utm_source=m", "name=bob&extra=1"),
		"multipart": v50Multipart(t, "/?utm_source=m",
			map[string]string{"name": "bob", "extra": "1"}, map[string]string{"blob": "x"}),
	}
	want := map[string]interface{}{"name": "bob"}
	for name, req := range requests {
		t.Run(name, func(t *testing.T) {
			ext := &v50Ext{}
			extra, err := v50RunForm(req, v50NameRules(false), ext)
			v50WantOK(t, err)
			if !reflect.DeepEqual(ext.seen, want) {
				t.Errorf("extension mapData changed: want %v, got %v", want, ext.seen)
			}
			if !reflect.DeepEqual(extra.GetData(), want) {
				t.Errorf("want %v, got %v", want, extra.GetData())
			}
		})
	}
}

// =====================================================================
// 2. email
// =====================================================================

func v50Email(v string) error {
	op, err := mv.NewValidateBuilder().
		SetRules(mv.BuildRoles().SetRule("email", mv.Email())).
		Load(map[string]interface{}{"email": v})
	if err != nil {
		return err
	}
	_, err = op.RunValidate()
	return err
}

func TestV0050_Email_BrokenRejected(t *testing.T) {
	for _, in := range []string{
		"", "plain", "a@b", "a@", "@", "@.", "a@.", "a@b.", "a@.b", "a@b..c", "a@b.c.",
		"@b.com", "a@b@c.com", "a@b.com@", "a@b.com@c", "a@@b.com",
		"a b@c.com", "a@b .com", "a\t@b.com", " ", " @b.com ", " a@b. ", " a b@c.com ",
		"a\u00a0b@c.com", "a@b.\u3000com",
	} {
		t.Run(in, func(t *testing.T) {
			v50WantErr(t, v50Email(in), "the field 'email' is not valid email")
		})
	}
}

func TestV0050_Email_ReasonableAccepted(t *testing.T) {
	for _, in := range []string{
		"a@b.c", "dev@example.com", "dev+tag@example.com", "first.last@mail.corp.example.co.id",
		"用户@例子.广告", "jos\u00e9@ex\u00e4mple.com", "o'brien_x-y@ex-ample.io", ".dot.@x.com", "a..b@x.com",
		"user@[1.2.3.4]", "UPPER@EXAMPLE.COM",
	} {
		t.Run(in, func(t *testing.T) { v50WantOK(t, v50Email(in)) })
	}
}

// Manipulators run after validation, so surrounding whitespace must pass for a
// trim manipulator to be able to remove it. Without one the value is untouched.
func TestV0050_Email_SurroundingWhitespaceAccepted(t *testing.T) {
	trim := func(v interface{}) (interface{}, error) { return strings.TrimSpace(v.(string)), nil }
	for _, in := range []string{" a@b.com", "a@b.com ", "a@b.com\n", "\ta@b.com\r\n", "\u00a0a@b.com\u3000"} {
		t.Run(in, func(t *testing.T) {
			for _, tc := range []struct {
				rules mv.RulesWrapper
				want  string
			}{
				{mv.BuildRoles().SetRule("email", mv.Email()), in},
				{mv.BuildRoles().SetRule("email", mv.Email()).SetManipulator("email", trim), "a@b.com"},
			} {
				op, err := mv.NewValidateBuilder().SetRules(tc.rules).Load(map[string]interface{}{"email": in})
				if err != nil {
					t.Fatal(err)
				}
				res, err := op.RunValidate()
				if err != nil {
					t.Fatalf("expected %q to pass, got: %v", in, err)
				}
				if got := res.GetData()["email"]; got != tc.want {
					t.Fatalf("expected %q, got %q", tc.want, got)
				}
			}
		})
	}
}

// =====================================================================
// 3. List(Any())
// =====================================================================

func v50ItemsRules(rule mv.Rules) mv.RulesWrapper {
	return mv.BuildRoles().SetRule("items", rule)
}

func TestV0050_ListAny_NonListRejected(t *testing.T) {
	// same wording as every other typed list, e.g. List(Str())
	for _, v := range []string{`"x"`, `1`, `true`, `{"a":1}`} {
		t.Run(v, func(t *testing.T) {
			_, err := v50RunJSON(`{"items":`+v+`}`, v50ItemsRules(mv.List(mv.Any())))
			v50WantErr(t, err, "the field 'items' should be 'slice'")
			_, strErr := v50RunJSON(`{"items":`+v+`}`, v50ItemsRules(mv.List(mv.Str())))
			v50WantErr(t, strErr, err.Error())
		})
	}
}

func TestV0050_ListAny_NonListCustomMessage(t *testing.T) {
	rule := mv.List(mv.Any()).WithMsg(mv.CustomMsg{OnTypeNotMatch: mv.SetMessage("${field} must be a list")})
	_, err := v50RunJSON(`{"items":"x"}`, v50ItemsRules(rule))
	v50WantErr(t, err, "items must be a list")
}

func TestV0050_ListAny_ContainerSize(t *testing.T) {
	rule := mv.List(mv.Any()).WithMin(2).WithMax(3)
	_, err := v50RunJSON(`{"items":[1]}`, v50ItemsRules(rule))
	v50WantErr(t, err, "the field 'items' should have at least 2 items")
	_, err = v50RunJSON(`{"items":[1,2,3,4]}`, v50ItemsRules(rule))
	v50WantErr(t, err, "the field 'items' should have at most 3 items")
	for _, body := range []string{`{"items":[null,"a long enough string"]}`, `{"items":[1,{},[]]}`} {
		_, err = v50RunJSON(body, v50ItemsRules(rule))
		v50WantOK(t, err)
	}
}

func TestV0050_ListAny_Unique(t *testing.T) {
	rule := mv.Rules{Any: true, List: mv.BuildListRoles().SetListRule(mv.ListRules{Unique: true})}
	for _, body := range []string{`{"items":[1,"a",1]}`, `{"items":[{"a":[1]},{"a":[1]}]}`} {
		_, err := v50RunJSON(body, v50ItemsRules(rule))
		v50WantErr(t, err, "the field 'items' values must be unique")
	}
	_, err := v50RunJSON(`{"items":[1,"1",true,null,{"a":1},{"a":2}]}`, v50ItemsRules(rule))
	v50WantOK(t, err)
}

func TestV0050_ListAny_InvalidDefaultRejected(t *testing.T) {
	_, err := v50RunJSON(`{}`, v50ItemsRules(mv.List(mv.Any()).Default("x")))
	v50WantErr(t, err, "the field 'items' should be 'slice'")
}

func TestV0050_ListAny_ElementsStayFree(t *testing.T) {
	extra, err := v50RunJSON(`{"items":[null,1,"a",true,2.5,{"k":null},[null,1]]}`, v50ItemsRules(mv.List(mv.Any())))
	v50WantOK(t, err)
	want := []interface{}{nil, float64(1), "a", true, 2.5,
		map[string]interface{}{"k": nil}, []interface{}{nil, float64(1)}}
	if got := extra.GetData()["items"]; !reflect.DeepEqual(got, want) {
		t.Errorf("want %#v, got %#v", want, got)
	}
	for _, body := range []string{`{"items":[]}`, `{"items":[null]}`, `{"items":[null,null]}`} {
		_, err = v50RunJSON(body, v50ItemsRules(mv.List(mv.Any())))
		v50WantOK(t, err)
	}
}

// Element-level Min/Max on Any() has never been enforced: contents are free.
func TestV0050_ListAny_ElementMinMaxStaysIgnored(t *testing.T) {
	_, err := v50RunJSON(`{"items":["long",9]}`, v50ItemsRules(mv.List(mv.Any().WithMax(2))))
	v50WantOK(t, err)
}

func TestV0050_ListAny_MapSourceKeepsConcreteType(t *testing.T) {
	op, err := mv.NewValidateBuilder().SetRules(v50ItemsRules(mv.List(mv.Any()))).
		Load(map[string]interface{}{"items": []string{"a", "b"}})
	v50WantOK(t, err)
	extra, err := op.RunValidate()
	v50WantOK(t, err)
	if got, ok := extra.GetData()["items"].([]string); !ok || len(got) != 2 {
		t.Errorf("want []string preserved, got %#v", extra.GetData()["items"])
	}
}

func TestV0050_ListAny_NullHandling(t *testing.T) {
	for _, body := range []string{`{}`, `{"items":null}`} {
		_, err := v50RunJSON(body, v50ItemsRules(mv.List(mv.Any()).Nullable()))
		v50WantOK(t, err)
		_, err = v50RunJSON(body, v50ItemsRules(mv.List(mv.Any())))
		v50WantErr(t, err, "we need 'items' field")
	}
}

func TestV0050_PlainAny_Unchanged(t *testing.T) {
	for _, v := range []string{`"x"`, `1`, `true`, `{"a":1}`, `[1,null]`} {
		// Min/Max have never applied to a plain Any()
		_, err := v50RunJSON(`{"items":`+v+`}`, v50ItemsRules(mv.Any().Between(5, 6)))
		v50WantOK(t, err)
	}
}

// =====================================================================
// 4. JSON trailing data
// =====================================================================

func TestV0050_JSONTrailingDataRejected(t *testing.T) {
	for _, body := range []string{
		`{"name":"a"}{"name":"b"}`, `{"name":"a"} {"name":"b"}`, "{\"name\":\"a\"}\n{}",
		`{"name":"a"}garbage`, `{"name":"a"}}`, `{"name":"a"}]`, `{"name":"a"},`, `{"name":"a"}:`,
		`{"name":"a"} 1`, `{"name":"a"} null`, `{"name":"a"}"`, "{\"name\":\"a\"}\x00",
		`null{"name":"a"}`, `null x`,
		// beyond the decoder's first read buffer
		`{"name":"a"}` + strings.Repeat(" ", 1<<16) + `x`,
	} {
		rules := mv.BuildRoles().SetRule("name", mv.Str().Nullable())
		_, err := v50RunJSON(body, rules)
		if !errors.Is(err, mv.ErrInvalidJsonFormat) {
			t.Errorf("body %.40q: want ErrInvalidJsonFormat, got %v", body, err)
		}
	}
}

// v50FailingBody delivers a payload and then a read error instead of io.EOF.
func v50FailingBody(payload string) io.Reader {
	return io.MultiReader(strings.NewReader(payload), v50ErrReader{})
}

type v50ErrReader struct{}

func (v50ErrReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// A read error after a complete value is not trailing data.
func TestV0050_JSONReadErrorAfterValue(t *testing.T) {
	load := func(body io.Reader) error {
		_, err := mv.NewValidateBuilder().SetRules(v50NameRules(false)).
			LoadJsonHttp(httptest.NewRequest(http.MethodPost, "/", body))
		return err
	}
	v50WantOK(t, load(v50FailingBody(`{"name":"a"}`)))
	v50WantOK(t, load(v50FailingBody(`{"name":"a"}`+" \r\n\t")))
	limited := io.NopCloser(strings.NewReader(`{"name":"a"}` + strings.Repeat("\n", 2000)))
	v50WantOK(t, load(http.MaxBytesReader(httptest.NewRecorder(), limited, 1000)))
	if err := load(v50FailingBody(`{"name":"a"} x`)); !errors.Is(err, mv.ErrInvalidJsonFormat) {
		t.Errorf("want ErrInvalidJsonFormat, got %v", err)
	}
}

func TestV0050_JSONTrailingData_ValidateJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}{"name":"b"}`))
	_, err := mv.ValidateJSON[struct {
		Name string `json:"name"`
	}](req, v50NameRules(false))
	if !errors.Is(err, mv.ErrInvalidJsonFormat) {
		t.Errorf("want ErrInvalidJsonFormat, got %v", err)
	}
}

func TestV0050_JSONWithoutTrailingDataUnchanged(t *testing.T) {
	for _, body := range []string{
		`{"name":"a"}`, "{\"name\":\"a\"}\n", " \t{\"name\":\"a\"} \r\n\t ",
		`{"name":"a"}` + strings.Repeat("\n", 1<<16),
	} {
		extra, err := v50RunJSON(body, v50NameRules(false))
		v50WantOK(t, err)
		if extra.GetData()["name"] != "a" {
			t.Errorf("want name a, got %v", extra.GetData()["name"])
		}
	}
	for _, body := range []string{"", " \n", "null", "null\n"} {
		_, err := v50RunJSON(body, v50NameRules(false))
		v50WantErr(t, err, "we need 'name' field")
		_, err = v50RunJSON(body, mv.BuildRoles().SetRule("name", mv.Str().Nullable()))
		v50WantOK(t, err)
	}
	for _, body := range []string{`{`, `{"name":`, `[1]`, `x`} {
		if _, err := v50RunJSON(body, v50NameRules(false)); !errors.Is(err, mv.ErrInvalidJsonFormat) {
			t.Errorf("body %q: want ErrInvalidJsonFormat, got %v", body, err)
		}
	}
}

// =====================================================================
// 5. Form body wins over the URL query
// =====================================================================

func TestV0050_FormBodyWinsOverQuery(t *testing.T) {
	rules := func(strict bool) mv.RulesWrapper {
		return mv.BuildRoles().
			SetRule("role", mv.StrEnum("admin", "guest").Nullable()).
			SetSetting(mv.Setting{Strict: strict})
	}
	const target = "/?role=admin"
	for _, tc := range []struct {
		name string
		req  func() *http.Request
		want interface{}
	}{
		{"multipart", func() *http.Request {
			return v50Multipart(t, target, map[string]string{"role": "guest"}, nil)
		}, "guest"},
		{"multipart after ParseForm", func() *http.Request {
			req := v50Multipart(t, target, map[string]string{"role": "guest"}, nil)
			_ = req.ParseForm()
			return req
		}, "guest"},
		{"multipart empty value", func() *http.Request {
			return v50Multipart(t, target, map[string]string{"role": ""}, nil)
		}, nil},
		{"multipart without the key", func() *http.Request {
			return v50Multipart(t, target, map[string]string{}, nil)
		}, "admin"},
		{"urlencoded", func() *http.Request {
			return v50Urlencoded(http.MethodPost, target, "role=guest")
		}, "guest"},
		{"urlencoded without the key", func() *http.Request {
			return v50Urlencoded(http.MethodPost, target, "")
		}, "admin"},
		{"GET query", func() *http.Request {
			return httptest.NewRequest(http.MethodGet, target, nil)
		}, "admin"},
		{"value rewritten in r.Form", func() *http.Request {
			req := v50Multipart(t, target, map[string]string{"role": "guest"}, nil)
			_ = req.ParseMultipartForm(1 << 20)
			req.Form.Set("role", "admin")
			return req
		}, "admin"},
	} {
		for _, strict := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/strict=%v", tc.name, strict), func(t *testing.T) {
				extra, err := v50RunForm(tc.req(), rules(strict))
				v50WantOK(t, err)
				if got := extra.GetData()["role"]; got != tc.want {
					t.Errorf("want role %v, got %v", tc.want, got)
				}
			})
		}
	}
}

// =====================================================================
// List item count messages and uniqueness cost
// =====================================================================

func TestV0050_ListCount_CustomMessage(t *testing.T) {
	msg := mv.CustomMsg{
		OnMin: mv.SetMessage("${field}: ${actual_length} of at least ${expected_min_length}"),
		OnMax: mv.SetMessage("${field}: ${actual_length} of at most ${expected_max_length}"),
	}
	item := mv.BuildRoles().SetRule("a", mv.Int())
	for name, tc := range map[string]struct {
		rule mv.Rules
		item string
	}{
		"any":          {mv.List(mv.Any()), `1`},
		"str":          {mv.List(mv.Str()), `"x"`},
		"nestedObject": {mv.List(mv.NestedObject(item)), `{"a":1}`},
		"listOfObject": {mv.ListOfObject(item), `{"a":1}`},
	} {
		t.Run(name, func(t *testing.T) {
			rules := v50ItemsRules(tc.rule.Between(2, 3).WithMsg(msg))
			_, err := v50RunJSON(`{"items":[`+tc.item+`]}`, rules)
			v50WantErr(t, err, "items: 1 of at least 2")
			_, err = v50RunJSON(`{"items":[`+strings.Repeat(tc.item+",", 3)+tc.item+`]}`, rules)
			v50WantErr(t, err, "items: 4 of at most 3")
		})
	}
}

// OnMax belongs to the element when the element has its own limit, so it must
// not describe a wrong item count.
func TestV0050_ListCount_ElementMessageNotReused(t *testing.T) {
	elem := mv.Str().WithMax(3).WithMsg(mv.CustomMsg{OnMax: mv.SetMessage("tag too long")})
	rules := v50ItemsRules(mv.List(elem).WithMax(2))
	_, err := v50RunJSON(`{"items":["abcd"]}`, rules)
	v50WantErr(t, err, "tag too long")
	_, err = v50RunJSON(`{"items":["a","b","c"]}`, rules)
	v50WantErr(t, err, "the field 'items' should have at most 2 items")
}

func v50UniqueRule() mv.Rules {
	return mv.Rules{Any: true, List: mv.BuildListRoles().SetListRule(mv.ListRules{Unique: true})}
}

func TestV0050_ListUnique_Equality(t *testing.T) {
	type named string
	nan := math.NaN()
	for name, tc := range map[string]struct {
		items []interface{}
		dup   bool
	}{
		"scalars apart":        {[]interface{}{"a", "b", "a"}, true},
		"objects apart":        {[]interface{}{map[string]interface{}{"a": 1}, "x", map[string]interface{}{"a": 1}}, true},
		"slices":               {[]interface{}{[]interface{}{1}, []interface{}{1}}, true},
		"nulls":                {[]interface{}{nil, 1, nil}, true},
		"signed zero":          {[]interface{}{0.0, math.Copysign(0, -1)}, true},
		"distinct objects":     {[]interface{}{map[string]interface{}{"a": 1}, map[string]interface{}{"a": 2}}, false},
		"different types":      {[]interface{}{1, int64(1), 1.0, "1", named("1"), true, nil}, false},
		"NaN is never equal":   {[]interface{}{nan, nan}, false},
		"scalar and container": {[]interface{}{"a", []interface{}{"a"}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			op, err := mv.NewValidateBuilder().SetRules(v50ItemsRules(v50UniqueRule())).
				Load(map[string]interface{}{"items": tc.items})
			v50WantOK(t, err)
			_, err = op.RunValidate()
			if tc.dup {
				v50WantErr(t, err, "the field 'items' values must be unique")
			} else {
				v50WantOK(t, err)
			}
		})
	}
}

// Comparing every pair took about a minute at this size; the deadline is
// generous so slow CI machines do not fail it.
func TestV0050_ListUnique_LargeScalarList(t *testing.T) {
	items := make([]interface{}, 100_000)
	for i := range items {
		items[i] = float64(i)
	}
	done := make(chan error, 1)
	go func() {
		op, err := mv.NewValidateBuilder().SetRules(v50ItemsRules(v50UniqueRule())).
			Load(map[string]interface{}{"items": items})
		if err == nil {
			_, err = op.RunValidate()
		}
		done <- err
	}()
	select {
	case err := <-done:
		v50WantOK(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("uniqueness check is still running after 10s")
	}
}
