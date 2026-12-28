package test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

func TestV0055_OuterCheckSeesItemsBeforeManipulators(t *testing.T) {
	item := mv.BuildRoles().SetRule("price", mv.Int()).
		SetManipulator("price", func(v interface{}) (interface{}, error) {
			if n, ok := v.(int); ok {
				return float64(n) / 100, nil
			}
			return v.(float64) / 100, nil // inside an object
		}).Done()
	holder := mv.BuildRoles().SetRule("items", mv.ListOfObject(item)).Done()
	items := arr{obj{"price": 1050}}
	for label, c := range map[string]struct {
		rule           func(mv.CheckFunc) mv.Rules
		in, seen, want interface{}
	}{
		"ListOfObject": {func(f mv.CheckFunc) mv.Rules { return mv.ListOfObject(item).Check(f) },
			items, items, arr{obj{"price": 10.5}}},
		"List(NestedObject)": {func(f mv.CheckFunc) mv.Rules { return mv.List(mv.NestedObject(item)).Check(f) },
			items, items, arr{obj{"price": 10.5}}},
		"object with a list": {func(f mv.CheckFunc) mv.Rules { return mv.NestedObject(holder).Check(f) },
			obj{"items": items}, obj{"items": items}, obj{"items": arr{obj{"price": 10.5}}}},
	} {
		t.Run(label, func(t *testing.T) {
			var seen []interface{}
			rules := one(c.rule(func(v interface{}) error { seen = append(seen, v); return nil }))
			op, err := mv.NewValidateBuilder().SetRules(rules).Load(obj{"f": c.in})
			if err != nil {
				t.Fatal(err)
			}
			first, err := op.RunValidate()
			if err != nil {
				t.Fatal(err)
			}
			all, err := op.RunValidateAll(0)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(seen, []interface{}{c.seen, c.seen}) {
				t.Fatalf("checks got %#v", seen)
			}
			for _, extra := range []*mv.ExtraOperationData{first, all} {
				if got := extra.GetData()["f"]; !reflect.DeepEqual(got, c.want) {
					t.Fatalf("result %#v, want %#v", got, c.want)
				}
			}
		})
	}
}

func TestV0055_CheckOnRecursiveRuleIsLinear(t *testing.T) {
	calls := 0
	node := mv.BuildRoles()
	node.SetRule("next", mv.ListOfObject(node).Nullable().Check(func(interface{}) error { calls++; return nil }))
	const depth = 4000
	payload := obj{"next": nil}
	for i := 0; i < depth; i++ {
		payload = obj{"next": arr{payload}}
	}
	op, err := mv.NewValidateBuilder().SetRules(node).Load(payload)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err = op.RunValidate(); err != nil || calls != depth {
		t.Fatalf("err %v after %d calls", err, calls)
	}
	took := time.Since(start)
	t.Logf("took %s", took)
	// copying the subtree again at every level took more than 6 seconds
	if took > 3*time.Second {
		t.Fatalf("took %s", took)
	}
}

func TestV0055_CheckCannotChangeFreeValues(t *testing.T) {
	spoil := func(v interface{}) error {
		if list, ok := v.([]interface{}); ok {
			v = list[0]
		}
		m := v.(map[string]interface{})
		if inner, ok := m["free"]; ok {
			m = inner.(map[string]interface{})
		}
		m["deep"].([]interface{})[0] = "evil"
		m["evil"] = true
		return nil
	}
	free := func() obj { return obj{"deep": arr{1}} }
	holder := mv.BuildRoles().SetRule("free", mv.Any()).Done()
	for label, c := range map[string]struct {
		rule     mv.Rules
		in, want interface{}
	}{
		"any":       {mv.Any().Check(spoil), free(), free()},
		"anonymous": {mv.Rules{AnonymousObject: true}.Check(spoil), free(), obj{"deep": arr{1.0}}},
		"list":      {mv.List(mv.Any()).Check(spoil), arr{free()}, arr{free()}},
		"element":   {mv.List(mv.Any().Check(spoil)), arr{free()}, arr{free()}},
		"in object": {mv.NestedObject(holder).Check(spoil), obj{"free": free()}, obj{"free": obj{"deep": arr{1.0}}}},
	} {
		t.Run(label, func(t *testing.T) {
			op, err := mv.NewValidateBuilder().SetRules(one(c.rule)).Load(obj{"f": c.in})
			if err != nil {
				t.Fatal(err)
			}
			extra, err := op.RunValidate()
			if err != nil {
				t.Fatal(err)
			}
			if got := extra.GetData()["f"]; fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Fatalf("got %#v, want %#v", got, c.want)
			}
		})
	}
}

func TestV0055_CheckOutOfRangePaths(t *testing.T) {
	pass := func(interface{}) error { return nil }
	msg := "custom ${field}"
	small := mv.Rules{Type: reflect.Int8, CustomMsg: mv.CustomMsg{OnTypeNotMatch: &msg}}
	fields := mv.BuildRoles().SetRule("n", small).Done()
	lists := mv.BuildRoles().SetRule("l", mv.List(small).Check(pass)).Done()
	for label, c := range map[string]struct {
		rule mv.Rules
		in   interface{}
		want []string
	}{
		"object":         {mv.NestedObject(fields).Check(pass), obj{"n": 300}, []string{"f.n: custom n"}},
		"list of object": {mv.ListOfObject(fields).Check(pass), arr{obj{"n": 1}, obj{"n": 300}}, []string{"f[1].n: custom n"}},
		"object item":    {mv.List(mv.NestedObject(fields).Check(pass)), arr{obj{"n": 300}, obj{"n": 300}}, []string{"f[0].n: custom n", "f[1].n: custom n"}},
		"list":           {mv.List(small).Check(pass), arr{300, 1, 300}, []string{"f[0]: custom f", "f[2]: custom f"}},
		"list in object": {mv.NestedObject(lists).Check(pass), obj{"l": arr{1, 300}}, []string{"f.l[1]: custom l"}},
	} {
		t.Run(label, func(t *testing.T) {
			// JSON numbers, since an int is not an int8 in a Go map
			payload, _ := json.Marshal(obj{"f": c.in})
			r := httptest.NewRequest("POST", "/", bytes.NewReader(payload))
			op, err := mv.NewValidateBuilder().SetRules(one(c.rule)).LoadJsonHttp(r)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = op.RunValidate(); err == nil || mv.CodeOf(err) != mv.CodeInvalidType {
				t.Fatalf("got %v", err)
			}
			_, err = op.RunValidateAll(0)
			var got []string
			for _, e := range collected(t, err).Errors {
				got = append(got, e.Path+": "+e.Error())
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestV0055_CheckCodes(t *testing.T) {
	user := mv.BuildRoles().SetRule("name", mv.Str()).Done()
	refuse := func(interface{}) error { return errors.New("refused") }
	first, all := runBoth(t, one(mv.List(mv.NestedObject(user).Check(refuse)).Default(arr{obj{"name": "a"}})), obj{}, 0)
	if mv.CodeOf(first) != mv.CodeInvalidRule || collected(t, all).Errors[0].Code != mv.CodeInvalidRule {
		t.Fatalf("default list: %s, %v", mv.CodeOf(first), all)
	}

	noCode := func(interface{}) error { return &mv.FieldError{Path: "x", Err: errors.New("mine")} }
	first, all = runBoth(t, one(mv.Str().Check(noCode)), obj{"f": "a"}, 0)
	if mv.CodeOf(first) != mv.CodeCustom || mv.CodeOf(all) != mv.CodeCustom {
		t.Fatalf("FieldError without a code: %q, %q", mv.CodeOf(first), mv.CodeOf(all))
	}
}

type memFile struct{ *bytes.Reader }

func (memFile) Close() error { return nil }

func TestV0055_CheckRestoresEveryFile(t *testing.T) {
	read := func(v interface{}) error {
		switch item := v.([]interface{})[1].(type) {
		case mv.FileRequest:
			_, err := io.ReadAll(item.File)
			return err
		case map[string]interface{}:
			_, err := io.ReadAll(item["file"].(mv.FileRequest).File)
			return err
		}
		return errors.New("no file")
	}
	fields := mv.BuildRoles().SetRule("file", mv.File()).Done()
	for label, rule := range map[string]mv.Rules{
		"list":           mv.List(mv.File()).Check(read),
		"free list":      mv.List(mv.Any()).Check(read),
		"list of object": mv.ListOfObject(fields).Check(read),
	} {
		t.Run(label, func(t *testing.T) {
			var files, items []interface{}
			for i := 0; i < 2; i++ {
				file := mv.FileRequest{File: memFile{bytes.NewReader([]byte("content"))}, FileInfo: &multipart.FileHeader{}}
				files = append(files, file)
				if label == "list of object" {
					items = append(items, obj{"file": file})
				} else {
					items = append(items, file)
				}
			}
			checkAll(t, one(rule), obj{"f": items})
			for _, file := range files {
				if left, _ := io.ReadAll(file.(mv.FileRequest).File); string(left) != "content" {
					t.Fatalf("%q is left", left)
				}
			}
		})
	}
}

func TestV0055_BodyOverTheLimitIsAnError(t *testing.T) {
	rules := mv.BuildRoles().SetRule("avatar", mv.File().Nullable()).SetRule("name", mv.Str().Nullable()).Done()
	big := strings.Repeat("x", 2000)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("name", "bob")
	part, _ := w.CreateFormFile("avatar", "a.png")
	_, _ = io.WriteString(part, big)
	_ = w.Close()
	for label, c := range map[string]struct{ contentType, body string }{
		"multipart":  {w.FormDataContentType(), body.String()},
		"urlencoded": {"application/x-www-form-urlencoded", url.Values{"name": {big}}.Encode()},
	} {
		for _, limit := range []int64{1000, 100000} {
			t.Run(fmt.Sprint(label, limit), func(t *testing.T) {
				r := httptest.NewRequest("POST", "/", strings.NewReader(c.body))
				r.Header.Set("Content-Type", c.contentType)
				r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, limit)
				_, err := mv.NewValidateBuilder().SetRules(rules).LoadFormHttp(r)
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) != (limit == 1000) || (limit != 1000 && err != nil) {
					t.Fatalf("got %v", err)
				}
			})
		}
	}
}
