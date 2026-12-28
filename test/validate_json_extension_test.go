package test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Rhyanz46/go-map-validator/map_validator"
)

// recordingExt writes down which hooks ran, and can replace the body or fail.
type recordingExt struct {
	name    string
	log     *[]string
	newBody string
	err     error
}

func (e *recordingExt) add(hook string) { *e.log = append(*e.log, e.name+"."+hook) }

func (e *recordingExt) SetRoles(map_validator.RulesWrapper) { e.add("SetRoles") }

func (e *recordingExt) BeforeLoad(data interface{}) error {
	e.add("BeforeLoad")
	if e.newBody != "" {
		data.(*http.Request).Body = io.NopCloser(strings.NewReader(e.newBody))
	}
	return e.err
}

func (e *recordingExt) AfterLoad(*map[string]interface{}) error { e.add("AfterLoad"); return nil }

func (e *recordingExt) BeforeValidation(*map[string]interface{}) error {
	e.add("BeforeValidation")
	return nil
}

func (e *recordingExt) AfterValidation(*map[string]interface{}) error {
	e.add("AfterValidation")
	return nil
}

func (e *recordingExt) SetExtraData(*map_validator.ExtraOperationData) map_validator.ExtensionType {
	return e
}

type extUser struct {
	Name string `json:"name"`
}

func TestValidateJSONExtensions(t *testing.T) {
	rules := map_validator.BuildRoles().SetRule("name", map_validator.Str().WithMin(3)).Done()
	calls := map[string]func(*http.Request, ...map_validator.ExtensionType) (extUser, error){
		"ValidateJSON": func(r *http.Request, ext ...map_validator.ExtensionType) (extUser, error) {
			return map_validator.ValidateJSON[extUser](r, rules, ext...)
		},
		"ValidateJSONAll": func(r *http.Request, ext ...map_validator.ExtensionType) (extUser, error) {
			return map_validator.ValidateJSONAll[extUser](r, rules, 0, ext...)
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			post := func(body string) *http.Request {
				return httptest.NewRequest("POST", "/", strings.NewReader(body))
			}

			var log []string
			first := &recordingExt{name: "a", log: &log, newBody: `{"name":"from extension"}`}
			second := &recordingExt{name: "b", log: &log}
			got, err := call(post("not json"), first, second)
			if err != nil || got.Name != "from extension" {
				t.Fatalf("got %+v, %v", got, err)
			}
			var want []string
			for _, hook := range []string{"SetRoles", "BeforeLoad", "AfterLoad", "BeforeValidation", "AfterValidation"} {
				want = append(want, "a."+hook, "b."+hook)
			}
			if !reflect.DeepEqual(log, want) {
				t.Errorf("hooks ran as %v, want %v", log, want)
			}

			// The rules still apply to what the extension produced.
			log = nil
			short := &recordingExt{name: "a", log: &log, newBody: `{"name":"x"}`}
			if got, err := call(post(`{"name":"valid"}`), short); err == nil || got != (extUser{}) {
				t.Errorf("got %+v, %v; want a validation error and no data", got, err)
			}

			// Its error comes back unchanged, before anything is validated.
			log = nil
			refused := errors.New("refused")
			failing := &recordingExt{name: "a", log: &log, err: refused}
			if got, err := call(post(`{"name":"valid"}`), failing); err != refused || got != (extUser{}) {
				t.Errorf("got %+v, %v; want the extension error", got, err)
			}
			if want := []string{"a.SetRoles", "a.BeforeLoad"}; !reflect.DeepEqual(log, want) {
				t.Errorf("hooks ran as %v, want %v", log, want)
			}

			log = nil
			if _, err := call(nil, &recordingExt{name: "a", log: &log, newBody: "{}"}); err == nil {
				t.Error("a nil request must return an error")
			}
		})
	}
}
