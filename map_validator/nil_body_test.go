package map_validator

import (
	"net/http"
	"testing"
)

// A server always sets the body, but http.NewRequest and middleware may leave
// it nil. That must act like an empty body instead of panicking.
func TestLoadJsonHttpNilBodyIsEmpty(t *testing.T) {
	for name, body := range map[string]bool{"nil": false, "empty": true} {
		t.Run(name, func(t *testing.T) {
			load := func(rule Rules) error {
				r, err := http.NewRequest(http.MethodPost, "/", nil)
				if err != nil {
					t.Fatal(err)
				}
				if body {
					r.Body = http.NoBody
				}
				op, err := NewValidateBuilder().SetRules(BuildRoles().SetRule("n", rule).Done()).LoadJsonHttp(r)
				if err != nil {
					t.Fatalf("load: %v", err)
				}
				_, err = op.RunValidate()
				return err
			}
			if err := load(Int()); err == nil {
				t.Error("a missing required field was accepted")
			}
			if err := load(Int().Nullable()); err != nil {
				t.Errorf("a missing optional field was refused: %v", err)
			}
		})
	}
}
