package test

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"

	"github.com/Rhyanz46/go-map-validator/map_validator"
)

// Example of returning every validation error of a JSON request at once.
func ExampleValidateJSONAll() {
	type Item struct {
		Name string `json:"name"`
	}
	type Order struct {
		Email string `json:"email"`
		Items []Item `json:"items"`
	}

	item := map_validator.BuildRoles().
		SetRule("name", map_validator.Str().WithMax(100)).
		Done()
	rules := map_validator.BuildRoles().
		SetRule("email", map_validator.Email().WithMax(255)).
		SetRule("items", map_validator.ListOfObject(item)).
		Done()

	body := `{"email": "nope", "items": [{"name": "Apple"}, {"name": 7}]}`
	r := httptest.NewRequest("POST", "/orders", strings.NewReader(body))

	_, err := map_validator.ValidateJSONAll[Order](r, rules, 0) // 0: up to DefaultMaxErrors
	var ve *map_validator.ValidationErrors
	if errors.As(err, &ve) {
		for _, fe := range ve.Errors {
			fmt.Printf("%s: %s: %s\n", fe.Path, fe.Code, fe.Error())
		}
	}
	// Output:
	// email: invalid_email: the field 'email' is not valid email
	// items[1].name: invalid_type: the field 'name' should be 'string'
}
