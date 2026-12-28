package map_validator

import (
	"reflect"
	"time"
)

// Shortcut constructors and chain helpers to reduce boilerplate at call sites.
//
// Example:
//
//	rules := map_validator.BuildRoles().
//	    SetRule("email", map_validator.Email().WithMax(255)).
//	    SetRule("name", map_validator.Str().Between(1, 100)).
//	    SetRule("role", map_validator.StrEnum("admin", "guest").Nullable()).
//	    Done()
//
// These return Rules by value so chain calls stay composable without aliasing.

// --- Type constructors ---

func Str() Rules     { return Rules{Type: reflect.String} }
func Int() Rules     { return Rules{Type: reflect.Int} }
func Int64() Rules   { return Rules{Type: reflect.Int64} }
func Float64() Rules { return Rules{Type: reflect.Float64} }
func Bool() Rules    { return Rules{Type: reflect.Bool} }
func Email() Rules   { return Rules{Email: true} }
func UUID() Rules    { return Rules{UUID: true} }
func IPv4() Rules    { return Rules{IPV4: true} }

// Date accepts "YYYY-MM-DD" and returns that day at midnight UTC. A time.Time
// from a Go map keeps its own calendar day.
func Date() Rules { return Rules{Date: true} }

// DateTime accepts RFC3339 text with an offset ("2026-01-02T15:04:05+07:00")
// and returns the same instant in UTC.
func DateTime() Rules { return Rules{DateTime: true} }

// UnixTime accepts whole seconds since 1970 and returns the time in UTC.
// Milliseconds are not supported.
func UnixTime() Rules { return Rules{UnixTime: true} }

// File accepts an uploaded file of a multipart form and returns a FileRequest.
// Limit it with WithMaxFileSize and WithFileTypes.
func File() Rules { return Rules{File: true} }

// --- Enum constructors (base-typed to avoid reflect gymnastics at call site) ---

func StrEnum(items ...string) Rules {
	return Rules{Type: reflect.String, Enum: &EnumField[any]{Items: items}}
}

func IntEnum(items ...int) Rules {
	return Rules{Type: reflect.Int, Enum: &EnumField[any]{Items: items}}
}

// --- Nesting shortcuts ---

func NestedObject(w RulesWrapper) Rules { return Rules{Object: w} }
func ListOfObject(w RulesWrapper) Rules { return Rules{ListObject: w} }

// List wraps an element rule into a primitive list rule.
//
// Element-level constraints (Min, Max) on the inner rule become per-element
// constraints. Container-level constraints (list count) come from chaining
// .WithMin / .WithMax / .Between on the returned Rules.
//
// Example:
//
//	List(Str().WithMax(64))            // each element is a string ≤ 64 chars
//	List(Str()).WithMin(1).WithMax(10) // list has 1..10 string elements
//	List(UUID())                       // each element is a valid UUID string
//	List(StrEnum("a", "b", "c"))       // each element ∈ {"a","b","c"}
//	List(Str()).Nullable()             // the list may be null, its elements may not
//	List(Str().Nullable())             // the list and its elements may be null
//	List(Str().Check(f))               // f runs for each element
//	List(Str()).Check(f)               // f runs once, for the whole list
//	List(Int().Default(1))             // the list may be null; null elements become 1
//	List(Str()).Default([]string{"a"}) // the whole list has a default
//	List(Any())                        // must be a list; elements (even null) are free
func List(elem Rules) Rules {
	list := ListRules{NullableItems: elem.Null}
	if elem.Min != nil {
		list.Min = elem.Min
	}
	if elem.Max != nil {
		list.Max = elem.Max
	}
	// A default that is a list itself can only be meant for the whole list.
	if elem.IfNull != nil && !elem.Any && elem.Object == nil && reflect.TypeOf(elem.IfNull).Kind() != reflect.Slice {
		list.itemDefault = elem.IfNull
		elem.IfNull = nil
	}
	// Reset element Min/Max so the outer Rules' Min/Max (set later via chain)
	// are interpreted as container-size constraints, not element constraints.
	elem.Min = nil
	elem.Max = nil
	// The same goes for checks
	if len(elem.itemChecks) > 0 || len(elem.Checks) > 0 && (elem.List != nil || elem.ListObject != nil) {
		elem.Checks = []CheckFunc{checkInNestedList}
	}
	elem.itemChecks, elem.Checks = elem.Checks, nil
	elem.List = BuildListRoles().SetListRule(list)
	return elem
}

// Any returns a passthrough rule. The field must be present in the payload
// (use .Nullable() to make it optional), but its value is not validated and
// is preserved verbatim through Bind.
//
// Use Any for heterogeneous fields that should survive whitelist binding
// (metadata, raw JSON config, third-party payload). Without Any (or another
// rule), undeclared fields are stripped from the bound struct.
//
// Example:
//
//	SetRule("metadata", Any())              // required, any value
//	SetRule("settings", Any().Nullable())   // optional, any value
func Any() Rules {
	return Rules{Any: true}
}

// --- Chain helpers on Rules ---
//
// Methods use a value receiver so each call returns a modified copy; the
// original Rules value is never mutated. Use `With*` prefix wherever the
// method name would collide with an existing struct field.

func (r Rules) Nullable() Rules { r.Null = true; return r }

// Default sets the value substituted when the field is absent/null. Because a
// default only makes sense for an optional field, this also marks the rule
// nullable so a missing field yields the default instead of a "required" error.
func (r Rules) Default(v interface{}) Rules { r.IfNull = v; r.Null = true; return r }
func (r Rules) WithMin(n int64) Rules       { r.Min = SetTotal(n); return r }
func (r Rules) WithMax(n int64) Rules       { r.Max = SetTotal(n); return r }
func (r Rules) Between(min, max int64) Rules {
	r.Min = SetTotal(min)
	r.Max = SetTotal(max)
	return r
}

// WithMinTime sets the earliest time allowed, t included. With Date only the
// calendar day of t counts. With UnixTime truncate t to a whole second: values
// lose their fraction, the limit does not. The limit is fixed when the rule is
// built, so build the rule per request when you pass time.Now().
func (r Rules) WithMinTime(t time.Time) Rules { r.MinTime = &t; return r }

// WithMaxTime sets the latest time allowed, t included. See WithMinTime.
func (r Rules) WithMaxTime(t time.Time) Rules { r.MaxTime = &t; return r }

// WithMaxFileSize sets the largest file size allowed, in bytes: 5<<20 is 5 MB.
// The file has already been received by then, so also limit the whole request
// with http.MaxBytesReader. WithMax does not limit files.
func (r Rules) WithMaxFileSize(bytes int64) Rules { r.MaxFileSize = &bytes; return r }

// WithFileTypes sets the MIME types allowed, such as "application/pdf" or
// "image/*". The type is detected from the first bytes of the file with
// http.DetectContentType; the file name and the Content-Type header are ignored.
// Types that it cannot detect, such as "image/svg+xml", are an invalid rule.
func (r Rules) WithFileTypes(types ...string) Rules {
	r.FileTypes = append([]string{}, types...)
	return r
}

// Check adds a rule of your own. It runs after the type, format and limit rules
// of the field, and before its manipulators and UniqueFrom. The error it returns
// is reported as is; use errors.Is to find it. Several checks run in order until
// one fails.
//
// The value has the Go type of the rule, whatever the source: string for Str,
// Email, IPv4 and StrEnum, int for Int and IntEnum, int64 for Int64, float64,
// bool, uuid.UUID for UUID, time.Time for dates, FileRequest for File,
// map[string]interface{} for NestedObject and []interface{} for lists. Any
// keeps the type it has. A check does not run for a missing or null value,
// but values inside an object or a list can be nil.
//
// Checks on NestedObject can compare fields. They run when all fields inside are
// valid.
//
// f must not modify the value, which is a copy shared with the other checks. It
// must be safe for concurrent use, since rules are shared. Keep it to the
// value itself: database lookups belong in the service layer.
func (r Rules) Check(f CheckFunc) Rules {
	r.Checks = append(append([]CheckFunc{}, r.Checks...), f)
	return r
}

func (r Rules) Regex(pattern string) Rules        { r.RegexString = pattern; return r }
func (r Rules) WithMsg(m CustomMsg) Rules         { r.CustomMsg = m; return r }
func (r Rules) UniqueFrom(fields ...string) Rules { r.Unique = fields; return r }
func (r Rules) WithRequiredIf(fields ...string) Rules {
	r.RequiredIf = fields
	return r
}
func (r Rules) WithRequiredWithout(fields ...string) Rules {
	r.RequiredWithout = fields
	return r
}
