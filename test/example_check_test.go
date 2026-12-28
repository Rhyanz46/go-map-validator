package test

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/Rhyanz46/go-map-validator/map_validator"
)

// Example of a rule of your own that compares two fields.
func ExampleRules_Check() {
	type Period struct {
		Start time.Time `json:"start"`
		End   time.Time `json:"end"`
	}
	type Report struct {
		Period Period `json:"period"`
	}

	period := map_validator.BuildRoles().
		SetRule("start", map_validator.Date()).
		SetRule("end", map_validator.Date()).
		Done()
	rules := map_validator.BuildRoles().
		SetRule("period", map_validator.NestedObject(period).Check(func(v interface{}) error {
			p := v.(map[string]interface{})
			if p["end"].(time.Time).Before(p["start"].(time.Time)) {
				return errors.New("the period ends before it starts")
			}
			return nil
		})).
		Done()

	body := `{"period": {"start": "2026-02-01", "end": "2026-01-01"}}`
	r := httptest.NewRequest("POST", "/reports", strings.NewReader(body))

	_, err := map_validator.ValidateJSON[Report](r, rules)
	fmt.Println(map_validator.CodeOf(err), "-", err)
	// Output: custom - the period ends before it starts
}
