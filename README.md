# go-map-validator

Simple, declarative validation for Go maps and HTTP payloads with nested and list object support.

- Validate `map[string]interface{}` and `http.Request` (JSON or multipart).
- Compose rules fluently. Support nested object and list of object.
- Transform values with manipulators and plug custom extensions.
- Bind validated data back to your struct.

Examples: see the test suite: https://github.com/Rhyanz46/go-map-validator/tree/main/test

## What's new in v0.0.56

- `ValidateJSON` and `ValidateJSONAll` take extensions as optional last arguments: `ValidateJSON[Order](r, rules, extension)`.
- `LoadJsonHttp` no longer panics on a nil request body; it treats it as empty.

## What's new in v0.0.55

- **Your own rules**: `Str().Check(func(v interface{}) error { ... })`. See [Custom Checks](#custom-checks).
- **File limits**: `File().WithMaxFileSize(5<<20).WithFileTypes("image/png", "image/jpeg")`. See [File Limits](#file-limits).

## What's new in v0.0.54

**Breaking: v0.0.54 rejects some input that v0.0.53 accepts, and default limit messages have new wording.** Check these points before upgrading. [CHANGELOG.md](CHANGELOG.md) has a migration guide.

- **`RequiredIf`**: when several fields name the same dependency, all of them are required, not just one.
- **`null` list items**: `List(Int()).Nullable()` accepts a missing list but no longer `[null]`. Use `List(Int().Nullable())` to allow both.
- **`Regex` on numbers or booleans**: `Int().Regex(...)` returns an error. Use `Str().Regex(...)`.
- **`ValidateValue`**: objects are checked inside, and undeclared keys are removed.
- **Messages**: `should be or lower than 3` is now `should have at most 3 characters` (or `items`), or `should be at most 3` for numbers. To react to errors in code, use [error codes](#error-codes).

## What's new in v0.0.50

**Breaking: v0.0.50 rejects some input that v0.0.49 accepts.** No exported API changes, so your code still compiles, but check these five points before upgrading:

- **Strict forms**: with `Setting{Strict: true}`, `LoadFormHttp` now rejects undeclared keys in the request body, including file parts, as with JSON. Declare every extra key your form sends, such as CSRF tokens and named submit buttons: `SetRule("csrf_token", map_validator.Any().Nullable())`. URL query keys are not rejected. See [Strict Mode](#strict-mode).
- **`Email()`**: clearly broken addresses such as `@b.c`, `a b@c.d`, or `a@b..c` are rejected. Surrounding spaces still pass, so trimming with a manipulator keeps working.
- **`List(Any())`**: the value must be a list, and container `WithMin`/`WithMax` and `ListRules.Unique` apply. Elements stay completely free, including `null`.
- **`LoadJsonHttp` / `ValidateJSON`**: anything but whitespace after the first JSON value returns `ErrInvalidJsonFormat`.
- **Multipart forms**: if a key is in both the URL and the body, the body value now wins, as with urlencoded forms.

[CHANGELOG.md](CHANGELOG.md) has a migration guide with before/after examples. To postpone the upgrade, pin the version in `go.mod`:

```
require github.com/Rhyanz46/go-map-validator v0.0.49
```

`go get -u` would move past this pin; the v0.0.49 changelog entry shows how to update other dependencies without moving it.

## Install

```bash
go get github.com/Rhyanz46/go-map-validator/map_validator
```

Import: `import "github.com/Rhyanz46/go-map-validator/map_validator"`

## Quick Start

```go
import "github.com/Rhyanz46/go-map-validator/map_validator"

type Login struct {
    Email    string `json:"email"`
    Password string `json:"password"`
}

// Build rules once — safe to reuse across handlers and goroutines.
rules := map_validator.BuildRoles().
    SetRule("email", map_validator.Email().WithMax(100)).
    SetRule("password", map_validator.Str().Between(6, 30)).
    Done()

// HTTP handler: one-liner validate-and-bind
dto, err := map_validator.ValidateJSON[Login](httpReq, rules)
if err != nil { /* handle — ErrNoRules, ErrInvalidJsonFormat, or validation error */ }

// Or validate a plain map (no HTTP):
payload := map[string]interface{}{"email": "dev@example.com", "password": "secret123"}
extra, err := map_validator.NewValidateBuilder().SetRules(rules).Load(payload)
if err != nil { /* handle */ }
result, err := extra.RunValidate()
if err != nil { /* handle */ }
var dto2 Login
_ = result.Bind(&dto2)
```

## Features

- Validate map by keys and HTTP JSON/multipart (file upload supported).
- Types via `reflect.Kind` with nullable fields (`Null`) and default (`IfNull`).
- `Enum`, `RegexString`, `Email`, `UUID`/`UUIDToString`.
- Your own rules with `.Check(func)`. See [Custom Checks](#custom-checks).
- Size and type limits for uploaded files. See [File Limits](#file-limits).
- Dates: `Date()`, `DateTime()`, `UnixTime()` bind to `time.Time`. See [Dates and Times](#dates-and-times).
- IPv4 validators: `IPV4`, `IPV4Network` (.0 network), `IPv4OptionalPrefix` (CIDR optional).
- `Min`/`Max` — string length, numeric value, or item count for slices/lists (including `ListObject` and chained format rules).
- Nested object (`Object`) and list of object (`ListObject`).
- Uniqueness across sibling fields (`Unique`).
- Conditional required: `RequiredWithout` and `RequiredIf`.
- Strict mode to reject unknown keys in JSON, maps, and form bodies (`Setting{Strict:true}`).
- Custom messages for type/regex/min/max/unique/enum value.
- Manipulators to post-process values.
- Extensions lifecycle hooks.
- **Short constructors** (`Str()`, `Int()`, `Email()`, `UUID()`, `IPv4()`, `StrEnum()`, …) and chain helpers (`.WithMax()`, `.Nullable()`, `.Between()`, `.Regex()`, …) for concise rule definitions.
- **`ValidateJSON[T]`** — generic one-liner that collapses the Load → Validate → Bind pipeline for HTTP handlers.
- **All errors at once** — `ValidateJSONAll[T]` and `RunValidateAll` return every error with its field path and a stable code. See [All Errors at Once](#all-errors-at-once).
- **`List(elem)` and `Any()`** — primitive list helper and passthrough escape hatch for fields that should survive whitelist binding.
- **Safe for shared & concurrent use** — rules no longer hold per-call state, so a single `rules` value can be declared as a package-level var and reused across handlers and goroutines.
- **Multipart files survive `Bind()`** — `FileRequest` fields keep the open file handle and metadata.
- **Deterministic errors** — rule keys are evaluated in sorted order; strict-mode unknown keys are reported first.

## What's new in v0.0.48

A bug-fix release: 13 defects fixed, no API changes. Highlights:

- **Silent non-enforcement fixed**: `IfNull`/`Default` values are now validated; misconfigured `Enum` items are rejected instead of disabling the check; `RequiredWithout`/`RequiredIf` work even when the dependency field has no rule; `Min`/`Max` on `ListObject` and on format rules (`UUID()`, `IPv4()`, enums, `.Regex()`) are now enforced.
- **No more silent corruption**: JSON integers beyond 2^53 (e.g. `9007199254740993`) now survive to `Bind` exactly instead of rounding through `float64`; fractional values like `2.5` fail an `Int()` rule at validation instead of at `Bind`.
- **`Bind` supports multipart files**: `FileRequest` fields bind with their open file handle preserved.
- **Deterministic errors**: the first error for a given payload is now stable — rule keys are validated in sorted order and strict-mode is checked first.
- **Other fixes**: `Rules{IPV4Network: true}` works without `Type`; IPv4 rules reject `::ffff:x.x.x.x` mapped strings; `List(NestedObject(w))` is supported; a nil payload / `null` body behaves as an empty payload.

See [CHANGELOG.md](CHANGELOG.md) for the full list and migration notes.

## What's new in v0.0.47

A small non-breaking bug-fix release.

**Bug Fixes & Robustness**
- **Integer coercion from maps**: `Int()` / `Int64()` now accept sibling integer kinds (`int32`, `int64`, `uint`, `uint64`) from `Load(map)`, matching `IntEnum` and JSON/form behavior. Floats are still rejected for integer rules from maps.
- **`uint64` message correctness**: custom Min/Max messages no longer show huge `uint64` values as negative numbers.
- **`GetData()` safety**: a zero-value `ExtraOperationData` returns an empty map instead of panicking.

## What's new in v0.0.46

A comprehensive bug-fix release addressing 10 silent defects and numeric edge cases with zero breaking API changes.

**Bug Fixes & Robustness**
- **Flag-based rules in HTTP forms**: `Email()`, `UUID()`, `IPv4()`, `StrEnum()`, and `.Regex()` now properly validate string form fields via `LoadFormHttp` instead of erroring with `ErrUnsupportType`.
- **Compound rules rejected in forms**: Declaring compound rules (`Object`, `ListObject`, `List`, `AnonymousObject`) on HTTP form endpoints now fails early and safely with `ErrUnsupportType`.
- **Float boundary precision**: Floating-point `WithMax` / `WithMin` comparisons no longer truncate to integer, preventing values like `3.9` from incorrectly bypassing `WithMax(3)`.
- **`uint64` overflow safety**: Unsigned integers above `math.MaxInt64` are compared in `uint64` space instead of wrapping to negative values.
- **`ListObject` item lifecycle**: Manipulators and sibling uniqueness (`UniqueFrom`) declared on `ListObject` child rules now execute per item.
- **`ListRules.Unique` enforcement**: Primitive list uniqueness is now checked via `reflect.DeepEqual` and honors `CustomMsg.OnUnique`.
- **Named type support**: Values with underlying string/int types (e.g. `type UserID string`) no longer trigger type-assertion panics.
- **Universal integer enum coercion**: `IntEnum` comparisons coerce integer families from all sources (including plain maps) rather than only HTTP JSON/forms.
- **Nullable bool classification**: Absent nullable `Bool` fields are now consistently categorized under `GetNullField()` instead of `GetFilledField()`.

## What's new in v0.0.43

All changes are additive on the public API.

**New APIs**
- `List(elem Rules) Rules` — primitive list shortcut. Element constraints (Min, Max, Regex, Enum, UUID, Email, IPv4) inherit from the inner rule. Container size constraints chain after `List(...)` via `.WithMin`/`.WithMax`.
- `Any() Rules` — passthrough escape hatch. The field must be present (use `.Nullable()` to make optional) but its value is not validated and is preserved verbatim through `Bind()`.
- `Rules.Any` field — supports the `Any()` short-circuit in validate logic.

**Improved**
- Element-level `CustomMsg` (e.g. `OnMin`/`OnMax`) inside primitive lists now propagates correctly with `${actual_length}` / `${expected_max_length}` template variables.

**Documentation**
- New "Whitelist Binding & Escape Hatches" section explicitly documents that undeclared struct fields are stripped at Bind, and explains how to opt back in with `List` / `Any`.

## What's new in v0.0.41

All changes are additive on the public API — existing usage patterns keep working.

**New APIs**
- `ValidateJSON[T any](r *http.Request, rules RulesWrapper) (T, error)` — collapses Load → Validate → Bind into a single call. See [One-liner for JSON handlers](#one-liner-for-json-handlers).
- Short constructors: `Str()`, `Int()`, `Int64()`, `Float64()`, `Bool()`, `Email()`, `UUID()`, `IPv4()`, `StrEnum(items…)`, `IntEnum(items…)`, `NestedObject(w)`, `ListOfObject(w)`.
- Chain helpers on `Rules`: `.Nullable()`, `.Default(v)`, `.WithMin(n)`, `.WithMax(n)`, `.Between(min, max)`, `.Regex(p)`, `.WithMsg(cm)`, `.UniqueFrom(…)`, `.WithRequiredIf(…)`, `.WithRequiredWithout(…)`. Value-receiver, so each call returns a copy — safe to chain.
- `Done()` on `RulesWrapper` — optional chain terminator so `BuildRoles().SetRule(…).Done()` reads cleanly.
- `OnEnumValueNotMatch` field in `CustomMsg` for custom enum-mismatch messages, plus two new template variables: `${actual_value}` and `${enum_values}`.
- New error sentinel `ErrNoRules` returned by `Load` / `LoadJsonHttp` / `LoadFormHttp` when no rules are set.

**Behavior changes**
- `SetRules(empty)` no longer panics. The error surfaces as `ErrNoRules` from the subsequent `Load*` call — easier to handle uniformly.
- Enum with an unsupported element kind no longer panics. It returns a normal validation error instead.
- Rules are now safe to share across handlers and goroutines. The previous mutable-state bug inside `rulesWrapper` is gone — you can declare `rules` as a package-level variable and reuse it freely.

**Bug fixes**
- `ListObject` items now bind into the target struct with their actual field values. Before, items often bound as zero values because of a key-shadowing bug inside `validateRecursive`.

## HTTP Integration (JSON)

```go
op, err := map_validator.NewValidateBuilder().SetRules(rules).LoadJsonHttp(req)
if err != nil { /* handle */ }
extra, err := op.RunValidate()
if err != nil { /* handle */ }
// Bind to your DTO
var dto MyDTO
_ = extra.Bind(&dto)
```

Note: JSON numbers decode as `float64` within float64's exact range; integer literals beyond 2^53 are preserved as `int64`, so large IDs bound to an `int64` field keep their precision. Integers beyond the `int64` range fall back to `float64` and are rounded. Integer rules accept whole numbers from JSON and reject fractional values (`2.5` fails an `Int()` rule).

The body must hold exactly one JSON object. Any other JSON value, such as an array, or anything but whitespace after the object returns `ErrInvalidJsonFormat`. An empty body or a literal `null` counts as an empty payload. The body is read to the end, so set `ReadTimeout` on your server and limit the size with `http.MaxBytesReader`.

## One-liner for JSON handlers

`ValidateJSON[T]` collapses the Load → Validate → Bind pipeline into a single generic call. Ideal for HTTP handlers where you rarely need the intermediate state.

```go
type LoginRequest struct {
    Email    string `json:"email"`
    Password string `json:"password"`
}

rules := map_validator.BuildRoles().
    SetRule("email", map_validator.Email().WithMax(255)).
    SetRule("password", map_validator.Str().Between(6, 64)).
    Done()

req, err := map_validator.ValidateJSON[LoginRequest](httpReq, rules)
if err != nil {
    // forward as-is: ErrNoRules, ErrInvalidJsonFormat, or validation error
    return err
}
// req is already validated and bound
```

Before vs after — same validation, less ceremony:

```go
// before: 3 error checks, intermediate vars
op, err := map_validator.NewValidateBuilder().SetRules(rules).LoadJsonHttp(r)
if err != nil { return err }
extra, err := op.RunValidate()
if err != nil { return err }
var dto LoginRequest
if err := extra.Bind(&dto); err != nil { return err }

// after: one call, one error check
dto, err := map_validator.ValidateJSON[LoginRequest](r, rules)
if err != nil { return err }
```

The 5-step pipeline remains the right choice when you need access to the `ExtraOperationData` returned by `RunValidate()` before bind — e.g. reading `GetFilledField()` / `GetNullField()` / `GetData()`, or running custom logic against the validated map before committing it to your struct.

Since rules no longer hold per-call mutable state, the same `rules` value can be declared as a package-level variable and shared across handlers safely — including concurrent requests.

## All Errors at Once

`RunValidate` and `ValidateJSON` stop at the first error. Use `ValidateJSONAll[T]`, or `RunValidateAll` in the pipeline, to get every error with the path of its value:

```go
order, err := map_validator.ValidateJSONAll[Order](r, rules, 0) // 0: up to 100 errors
var ve *map_validator.ValidationErrors
if errors.As(err, &ve) {
    out := map[string]string{}
    for _, fe := range ve.Errors {
        if _, ok := out[fe.Path]; !ok {
            out[fe.Path] = fe.Error() // "items[2].name": "the field 'name' should be 'string'"
        }
    }
    // send out as the 400 response
} else if err != nil {
    // ErrNoRules, ErrInvalidJsonFormat, a Bind error or an extension error
}
```

- **Paths** look like `address.city`, `items[2].name` and `tags[1]`. A key that is empty or contains a dot, bracket, quote, backslash, space or control character is quoted: `["x.y"]`.
- **One error per field or list element**, not one per broken constraint. A conditional rule (`RequiredIf`, `RequiredWithout`) reports one error per dependency, so a path can appear twice. `RequiredIf` puts it on the first missing field, `RequiredWithout` on the first field that could satisfy it.
- **The limit** is the last argument; zero or less means `DefaultMaxErrors` (100). `ve.Truncated` is true when there were more errors.
- **Manipulators and `UniqueFrom` are skipped** once a value fails validation, so fixing those errors can bring up new ones. `ListRules.Unique` is skipped only for a list that has an invalid element.
- **`err.Error()`** is the message of the first error, the same text `RunValidate` returns. `errors.Is` and `errors.As` look at every collected error.

### Error Codes

Messages are for people and their text can change. To translate an error or handle it in code, use `fe.Code`:

```go
texts := map[map_validator.ErrorCode]string{
    map_validator.CodeRequired: "Wajib diisi",
    map_validator.CodeTooLong:  "Terlalu panjang",
}
out[fe.Path] = texts[fe.Code]
```

`map_validator.CodeOf(err)` returns the code of an error from `RunValidate`, `ValidateJSON` or `ValidateValue`. It returns `""` for errors that have no code, such as `ErrNoRules` or an error from your own manipulator, which `RunValidate` and `ValidateJSON` return untouched. A custom message does not change the code. Released codes keep their meaning, but new versions can add codes, so keep a default text.

| Code | Meaning |
|---|---|
| `required` | the value is missing or null |
| `required_if`, `required_without` | needed because another field is filled / empty |
| `unknown_field` | not in the rules (strict mode) |
| `invalid_type` | wrong type, also for enum and regex rules |
| `invalid_email`, `invalid_uuid`, `invalid_ip`, `invalid_ip_network`, `invalid_date`, `invalid_file` | wrong format |
| `pattern_mismatch` | the regex does not match |
| `not_in_enum` | not one of the allowed values |
| `too_short`, `too_long` | text length |
| `too_small`, `too_large` | number |
| `too_few_items`, `too_many_items` | item count of a list |
| `too_early`, `too_late` | date or time |
| `duplicate_items` | repeated value in a list (`ListRules.Unique`) |
| `not_unique` | same value as another field (`UniqueFrom`) |
| `custom` | the error comes from your own function: a `Check`, or a manipulator (then only in `FieldError.Code`) |
| `file_too_large`, `file_type_not_allowed` | uploaded file (`WithMaxFileSize`, `WithFileTypes`) |
| `invalid_rule` | a mistake in the rules, not in the data, such as an invalid `Default` |

## Custom Checks

Add a rule of your own with `.Check`. It runs after the type, format and limit rules of the field pass, and its error is returned as is, with code `custom`:

```go
func evenDigits(v interface{}) error {
    if len(v.(string))%2 != 0 {
        return errors.New("must have an even number of digits")
    }
    return nil
}

period := map_validator.BuildRoles().
    SetRule("start", map_validator.Date()).
    SetRule("end", map_validator.Date()).
    Done()

rules := map_validator.BuildRoles().
    SetRule("code", map_validator.Str().Regex(`^[0-9]+$`).WithMax(20).Check(evenDigits)).
    SetRule("codes", map_validator.List(map_validator.Str().Check(evenDigits)).WithMax(10)). // each element
    SetRule("period", map_validator.NestedObject(period).Check(func(v interface{}) error {   // compare fields
        p := v.(map[string]interface{})
        if p["end"].(time.Time).Before(p["start"].(time.Time)) {
            return errors.New("the period ends before it starts")
        }
        return nil
    })).
    Done()
```

- The value has the Go type of the rule, whether it came from JSON, a form or a map: `string`, `int` for `Int()` and `IntEnum()`, `int64` for `Int64()`, `float64`, `bool`, `uuid.UUID`, `time.Time` for dates, `FileRequest`, `map[string]interface{}` for objects, `[]interface{}` for lists. `Any()` keeps the type it has.
- A missing or null value is not checked. Inside an object or a list, an optional value can be `nil`, so test for it before a type assertion.
- `List(elem.Check(f))` checks each element. `List(elem).Check(f)` checks the whole list. Lists inside lists are not supported, so a check in `List(List(...))` is an `invalid_rule` error.
- A check on an object or a list runs only when everything inside is valid, and sees declared keys only.
- Several checks run in order until one fails. The checks of a value and of the lists and objects around it run before its manipulators. `UniqueFrom` compares the final values, so it runs after them.
- Do not modify the value. Checks share a copy, so a change does not reach the result, but later checks see it. Only maps, slices and arrays are copied: a pointer or a struct field inside an `Any()` value from Go code is shared.
- Rules are shared, so a check must be safe for concurrent use. Keep it to the value itself; database lookups belong in the service layer.

## File Limits

```go
rules := map_validator.BuildRoles().
    SetRule("avatar", map_validator.File().
        WithMaxFileSize(5<<20). // 5 MB
        WithFileTypes("image/png", "image/jpeg")).
    Done()

func upload(w http.ResponseWriter, r *http.Request) {
    r.Body = http.MaxBytesReader(w, r.Body, 10<<20) // limits the whole request
    op, err := map_validator.NewValidateBuilder().SetRules(rules).LoadFormHttp(r)
    // ...
}
```

- The size and the type come from the content. The file name and the `Content-Type` sent by the client are ignored.
- `WithFileTypes` accepts the types that [`http.DetectContentType`](https://pkg.go.dev/net/http#DetectContentType) can detect, and groups such as `image/*`. A type it cannot detect, such as `image/svg+xml` or the Word type, is an `invalid_rule` error. It sees a `.docx` as `application/zip`, an SVG as `text/xml` or `text/plain`, and a HEIC photo as `application/octet-stream`.
- Only the first 512 bytes are inspected, so the type does not prove that the file is valid or safe.
- The file has already been received when these rules run. Use `http.MaxBytesReader` as above to stop large requests early. `LoadFormHttp` then returns an `*http.MaxBytesError`, which you can answer with status 413.
- Only the first file of a key is loaded. `WithMin` and `WithMax` do not limit files.
- Custom messages: `OnMax` for the size (in bytes) and `OnEnumValueNotMatch` for the type (`${actual_value}` is the detected type, `${enum_values}` the allowed ones).

## Nested Objects

```go
filter := map_validator.BuildRoles().
    SetRule("search", map_validator.Rules{Type: reflect.String, Null: true}).
    SetRule("organization_id", map_validator.Rules{UUID: true, Null: true}).
    Done()

parent := map_validator.BuildRoles().
    SetRule("filter", map_validator.Rules{Object: filter, Null: true}).
    SetRule("rows_per_page", map_validator.Rules{Type: reflect.Int64, Null: true}).
    SetRule("page_index", map_validator.Rules{Type: reflect.Int64, Null: true}).
    SetRule("sort", map_validator.Rules{
        Null:   true,
        IfNull: "FULL_NAME:DESC",
        Type:   reflect.String,
        Enum:   &map_validator.EnumField[any]{Items: []string{"FULL_NAME:DESC","FULL_NAME:ASC","EMAIL:ASC","EMAIL:DESC"}},
    }).
    SetSetting(map_validator.Setting{Strict: true}).
    Done()

op, err := map_validator.NewValidateBuilder().SetRules(parent).Load(map[string]interface{}{})
if err != nil { /* handle */ }
extra, err := op.RunValidate()
_ = extra; _ = err
```

## List of Objects

```go
item := map_validator.BuildRoles().
    SetRule("name", map_validator.Rules{Type: reflect.String}).
    SetRule("quantity", map_validator.Rules{Type: reflect.Int, Min: map_validator.SetTotal(1)}).
    Done()

rules := map_validator.BuildRoles().
    SetRule("goods", map_validator.Rules{ListObject: item}).
    Done()

payload := map[string]interface{}{
    "goods": []interface{}{
        map[string]interface{}{"name": "Apple", "quantity": 2},
    },
}
op, err := map_validator.NewValidateBuilder().SetRules(rules).Load(payload)
if err != nil { panic(err) }
_, err = op.RunValidate()
if err != nil { panic(err) }
```

When using `ListObject`, the input must be an array of objects. Sending a single object yields: `"the field 'goods' is not valid list object"`.

Since v0.0.48, `List(NestedObject(item))` is an equivalent spelling — the item rules come from the inner object and container bounds chain via `.WithMin`/`.WithMax`.

## Whitelist Binding & Escape Hatches

`map_validator` performs **whitelist binding**: only fields declared via `SetRule()` survive into the bound struct. Fields present in the JSON body but not in the rules are silently filtered out before `Bind()`, unless [strict mode](#strict-mode) is on, in which case they are rejected.

```go
type Req struct {
    Title string   `json:"title"`
    Tags  []string `json:"tags"`   // ← will be empty if not declared in rules
}

rules := map_validator.BuildRoles().
    SetRule("title", map_validator.Str()).
    Done() // tags NOT declared

req, _ := map_validator.ValidateJSON[Req](r, rules)
// req.Title == value from body
// req.Tags  == nil  ← stripped silently
```

This is intentional — it prevents [mass-assignment](https://cheatsheetseries.owasp.org/cheatsheets/Mass_Assignment_Cheat_Sheet.html) attacks. A body like `{"name":"x","is_admin":true}` cannot inject `IsAdmin` into your struct unless you explicitly declared a rule for it.

When you genuinely need the field to survive, declare it with the appropriate rule. Two new escape hatches in v0.0.43:

### `List(elem)` — primitive list helper

For `[]string`, `[]int`, `[]uuid.UUID`, etc. The element rule's `Min` / `Max` constrain each item; chain `.WithMin` / `.WithMax` after `List(...)` for list-count constraints.

```go
SetRule("tags",   map_validator.List(map_validator.Str().WithMax(64)))    // each tag ≤ 64 chars
SetRule("ids",    map_validator.List(map_validator.UUID()).WithMin(1))    // ≥ 1 valid UUID
SetRule("colors", map_validator.List(map_validator.StrEnum("red","blue"))) // each item ∈ enum
SetRule("emails", map_validator.List(map_validator.Email()))               // valid emails
SetRule("scores", map_validator.List(map_validator.Int().Between(0,100)).WithMax(10)) // up to 10 ints, 0..100 each
```

`List(...)` accepts `Str()`, `Int()`, `Int64()`, `Float64()`, `Bool()`, `Email()`, `UUID()`, `IPv4()`, `Date()`, `DateTime()`, `UnixTime()`, `StrEnum(...)`, `IntEnum(...)`, and `Any()` as element rules. Element regex (`Str().Regex(p)`) and custom messages (`.WithMsg(CustomMsg{OnMax:...})`) also work — the message receives `${field}`, `${actual_length}`, `${expected_max_length}` for the failing element. If the element has no limit of its own, `OnMin`/`OnMax` describe the item count instead.

### `Any()` — passthrough escape hatch

For heterogeneous fields you don't want to validate but need to preserve verbatim through Bind (third-party metadata, raw config, dynamic JSON).

```go
SetRule("metadata", map_validator.Any())              // required, any value
SetRule("settings", map_validator.Any().Nullable())   // optional, any value
```

`Any()` short-circuits all type/format/range checks. The value (map, array, primitive, or null when `Nullable()`) is preserved as-is for `Bind()`. Pair with `.Nullable()` if the field is optional; otherwise the field is required.

`List(elem).Nullable()` makes the list itself optional; `null` items are still rejected. To allow them too, use `List(elem.Nullable())` and bind to pointers, such as `[]*int`.

Use `List(Any())` when the field must be a list but its elements can be anything, including `null` and mixed types. Limits chained after `List(...)` apply to the item count:

```go
SetRule("events", map_validator.List(map_validator.Any()).WithMax(100)) // a list of up to 100 items, any content
```

### When to use which

| Scenario | Use |
|---|---|
| Array of strings/ints/UUIDs/emails | `List(elem)` |
| Date or time | `Date()`, `DateTime()`, `UnixTime()` |
| Array with mixed or unvalidated items | `List(Any())` |
| Heterogeneous metadata, third-party payload | `Any()` |
| Field has known nested shape | `NestedObject(rules)` |
| Array of objects with known shape | `ListOfObject(itemRules)` |
| Field shouldn't bind (security) | leave undeclared — gets stripped |

### Whitelist behavior is consistent across all nesting levels

The strip applies at every nesting depth. A field at level 3 (e.g. `items[].metadata.leaked_field`) without a corresponding rule is dropped just like a top-level field. This keeps mass-assignment protection consistent across deep request shapes.

## Dates and Times

```go
type Event struct {
    Day      time.Time   `json:"day"`
    At       time.Time   `json:"at"`
    End      *time.Time  `json:"end"`
    Holidays []time.Time `json:"holidays"`
}

minDay := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

rules := map_validator.BuildRoles().
    SetRule("day", map_validator.Date().WithMinTime(minDay)).           // "2026-01-02"
    SetRule("at", map_validator.UnixTime()).                            // 1767312000
    SetRule("end", map_validator.DateTime().Nullable()).                // "2026-01-02T17:00:00+07:00"
    SetRule("holidays", map_validator.List(map_validator.Date()).WithMax(10)).
    Done()

event, err := map_validator.ValidateJSON[Event](r, rules)
```

| Constructor | Accepts | Result |
|---|---|---|
| `Date()` | `YYYY-MM-DD` | that day at midnight UTC |
| `DateTime()` | RFC3339 text; the offset is required | the same instant in UTC |
| `UnixTime()` | whole seconds, not milliseconds; a number in JSON, digits in a form | that instant in UTC |

- Bind to `time.Time`, or to `*time.Time` for nullable fields. A `string` field receives RFC3339 text, and an integer field fails to bind. `GetData()` and manipulators also get a `time.Time`.
- `WithMinTime(t)` and `WithMaxTime(t)` are inclusive. In a `List` they apply to each element. With `Date()` only the calendar day of `t` counts. With `UnixTime()` a limit keeps its fraction of a second but the value does not, so truncate a minimum to a whole second.
- A limit is fixed when the rule is built. Do not use `time.Now()` in package-level rules; build the rule per request instead.
- `WithMin`, `WithMax` and `Between` on a date rule return an error. After `List(...)` they limit the item count.
- To accept several formats, set the flags together: `Rules{Date: true, UnixTime: true}`.
- With `Load`, a value can also be a `time.Time`: `Date()` keeps its own calendar day and `UnixTime()` drops the fraction of a second. This works in nested maps, but not in a Go struct used as a nested object: its times become RFC3339 text, which `Date()` and `UnixTime()` reject. That text also drops the seconds of a zone offset such as `+07:07:12`, so pass a map with `time.Time` values instead. A `*time.Time` is rejected.
- Years outside 0-9999 (in UTC) are rejected.
- `UnixTime()` rejects fractions, except those too small for a float64 (for current times, about 0.1 microseconds or less): JSON decoding rounds them away first.
- Custom messages: `OnTypeNotMatch` for a wrong format, `OnMin` and `OnMax` for time limits. All three have `${actual_value}`; `OnMin` has `${expected_min_time}` and `OnMax` has `${expected_max_time}`. Item count and `OnUnique` messages do not have these variables.

## Unique and Conditional Required

```go
rules := map_validator.BuildRoles().
    SetRule("password", map_validator.Rules{Type: reflect.String, Null: true}).
    SetRule("new_password", map_validator.Rules{Type: reflect.String, Unique: []string{"password"}, Null: true}).
    SetRule("flavor", map_validator.Rules{Type: reflect.String, RequiredWithout: []string{"custom_flavor"}}).
    SetRule("custom_flavor", map_validator.Rules{Type: reflect.String, RequiredIf: []string{"flavor"}}).
    Done()
```

When several fields name the same dependency, the two rules differ:

- `RequiredIf`: when the dependency is filled, **every** field that names it must be filled. The error lists the missing fields.
- `RequiredWithout`: when the dependency is absent, **one** filled field is enough for the whole group.

A field with a default (`IfNull` / `.Default(v)`) counts as filled, but a default on the dependency itself does not trigger the requirement.

Dependency fields don't need their own `Rules` entry — the conditional check runs against the payload itself, so an undeclared dependency still triggers the requirement when it is absent (`RequiredWithout`) or filled (`RequiredIf`). The exception is `LoadFormHttp`, which only reads declared keys: give the dependency its own rule there, e.g. `Any().Nullable()`.

## Custom Messages

Supported fields in `CustomMsg`:
- `OnTypeNotMatch`, `OnRegexString`, `OnMin`, `OnMax`, `OnUnique`, `OnEnumValueNotMatch`.

Message variables:

- `${field}`: nama field yang divalidasi (key pada rules).
- `${expected_type}`: tipe yang diharapkan (hasil `reflect.Kind.String()` dari rules). Untuk nilai JSON/form yang bukan angka, semua rule bilangan bulat tampil sebagai `int`, dan rule float tampil dengan tipenya sendiri (`float64` / `float32`).
- `${actual_type}`: tipe aktual dari nilai yang diterima.
- `${actual_length}`: panjang aktual (string: jumlah rune; angka: nilai numerik yang dibandingkan, pecahan dipotong; slice: jumlah elemen).
- `${expected_min_length}`: nilai/ukuran minimum yang diharapkan (`Min`).
- `${expected_max_length}`: nilai/ukuran maksimum yang diharapkan (`Max`).
- `${unique_origin}`: nama field asal pada pengecekan unik.
- `${unique_target}`: nama field target yang dibandingkan pada pengecekan unik.
- `${actual_value}`: nilai aktual yang dikirim (tersedia di `OnEnumValueNotMatch` serta `OnTypeNotMatch`, `OnMin`, `OnMax` untuk nilai tanggal; tidak untuk jumlah item list).
- `${expected_min_time}` / `${expected_max_time}`: batas waktu dari `WithMinTime` / `WithMaxTime` (tersedia di `OnMin` / `OnMax` rule tanggal).
- `${enum_values}`: daftar nilai enum yang diperbolehkan (tersedia di `OnEnumValueNotMatch`).

```go
rules := map_validator.BuildRoles().
  SetRule("total", map_validator.Rules{
    Type: reflect.Int,
    Min:  map_validator.SetTotal(2),
    Max:  map_validator.SetTotal(3),
    CustomMsg: map_validator.CustomMsg{
      OnMin: map_validator.SetMessage("Min is ${expected_min_length}, got ${actual_length}"),
      OnMax: map_validator.SetMessage("Max is ${expected_max_length}, got ${actual_length}"),
    },
  }).
  Done()
```

Examples:

- Type mismatch
```go
rules := map_validator.BuildRoles().
  SetRule("qty", map_validator.Rules{
    Type: reflect.Int64,
    CustomMsg: map_validator.CustomMsg{
      OnTypeNotMatch: map_validator.SetMessage("Field ${field} must be ${expected_type}, but got ${actual_type}"),
    },
  }).
  Done()
```

- Regex validation
```go
rules := map_validator.BuildRoles().
  SetRule("email", map_validator.Rules{
    RegexString: `^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`,
    CustomMsg:   map_validator.CustomMsg{OnRegexString: map_validator.SetMessage("Your ${field} is not a valid email")},
  }).
  Done()
```

- Unique across fields
```go
rules := map_validator.BuildRoles().
  SetRule("password", map_validator.Rules{Type: reflect.String}).
  SetRule("new_password", map_validator.Rules{
    Type: reflect.String, Unique: []string{"password"},
    CustomMsg: map_validator.CustomMsg{OnUnique: map_validator.SetMessage("The value of '${unique_origin}' must be different from '${unique_target}'")},
  }).
  Done()
```

- Enum value not in list
```go
rules := map_validator.BuildRoles().
  SetRule("status", map_validator.StrEnum("active", "inactive", "pending").
    WithMsg(map_validator.CustomMsg{
      OnEnumValueNotMatch: map_validator.SetMessage("'${field}' value '${actual_value}' is not allowed; expected one of ${enum_values}"),
    })).
  Done()
// → "'status' value 'banned' is not allowed; expected one of [active inactive pending]"
```

Notes:
- If a corresponding `CustomMsg` is not set, the default error message is used.
- Variables are replaced contextually at error time (e.g., `${field}` is the rule’s key).
- Currently not customizable: null errors, `RequiredWithout` / `RequiredIf` errors, unknown-key errors in strict mode, and format errors from `Email`, `UUID`, IPv4, and object rules.

## Manipulators (Post-process)

```go
rules := map_validator.BuildRoles().
  SetRule("name", map_validator.Rules{Type: reflect.String}).
  SetManipulator("name", func(v interface{}) (interface{}, error) {
    s := strings.TrimSpace(v.(string))
    return strings.ToUpper(s), nil
  }).
  Done()
```

Manipulators run after validation and before `Bind()` on the built value tree. A manipulator only matches keys in its own rules group; for nested objects and list items, call `SetManipulator` on the inner rules.

## Extensions

Implement `ExtensionType` to hook into load/validate lifecycle. Example scaffold: `example_extensions/example.go`.

Pass them after the other arguments, or use `AddExtension` in the pipeline. They run in the given order:

```go
order, err := map_validator.ValidateJSON[Order](r, rules, extension)
order, err := map_validator.ValidateJSONAll[Order](r, rules, 0, extension)

op, err := map_validator.NewValidateBuilder().AddExtension(extension).SetRules(rules).LoadJsonHttp(r)
```

If an extension keeps data about one request, create a new one for every request.

Use-cases:
- Normalize/transform input across many fields.
- Convert string→number for multipart forms.
- Enrich data or apply cross-cutting rules.

## Strict Mode

Set `Setting{Strict:true}` in a rules group to reject any unknown keys at that object level. Apply again for nested rules where needed.

This covers `Load`, `LoadJsonHttp`, and, since v0.0.50, `LoadFormHttp`. For forms, every undeclared key in the request body is rejected: urlencoded values, multipart values, and file parts, even when empty. URL query keys such as `utm_source` are ignored unless a rule declares them; a declared key is read from the URL only when the body lacks it. Declare the extra keys your form sends:

```go
rules := map_validator.BuildRoles().
    SetRule("name", map_validator.Str().WithMax(100)).
    SetRule("csrf_token", map_validator.Any().Nullable()).                    // hidden field
    SetRule("action", map_validator.StrEnum("save", "publish").Nullable()).   // <button name="action" value="save">
    SetRule("avatar", map_validator.File().Nullable()).                       // optional file input
    SetSetting(map_validator.Setting{Strict: true}).
    Done()
// any other body key → "'is_admin' is not allowed key"
```

Strict mode only sees what `net/http` parses: it does not notice undeclared keys in urlencoded bodies of methods other than POST, PUT, and PATCH, or in malformed bodies. Those values never reach the validated data.

## Notes & Caveats

- JSON numbers decode as `float64` within float64's exact range; integer literals beyond 2^53 are preserved as `int64`, up to the `int64` range. Integer rules accept whole numbers and reject fractional values.
- `LoadFormHttp` auto-coerces scalar values: numbers become `float64` (integers beyond 2^53 stay `int64`), booleans become `bool`; unparseable values stay strings and fail the declared type check. Compound rules (`Object`, `ListObject`, `List`) are rejected with `ErrUnsupportType`, and file fields bind through `Bind()` as `FileRequest`. `LoadJsonHttp` rejects any value sent for a `File` rule, because JSON cannot carry a file.
- Email validation only rejects clearly broken addresses: it requires exactly one `@`, a non-empty local part, no whitespace inside, and a domain that contains a dot and has no empty label. It is not full RFC compliance. Surrounding whitespace passes and stays in the value; remove it with a trim manipulator.
- `RunValidate` and `ValidateJSON` return the first encountered error; use `RunValidateAll` or `ValidateJSONAll` to [get them all](#all-errors-at-once). Evaluation order is deterministic: rule keys are validated in sorted order and strict-mode unknown-key errors are reported first.
- Custom messages are not yet available for some errors; see the notes under [Custom Messages](#custom-messages).
- Empty rules no longer panic. `SetRules` accepts them silently; the subsequent `Load` / `LoadJsonHttp` / `LoadFormHttp` returns `ErrNoRules` so callers can handle it uniformly.

## Roadmap

- URL params extraction helpers.
- Base64 validation.
- Image resolution checks.
- OpenAPI spec generator extension.
- Multi-validator per field (e.g., IPv4 + UUID combined).

## Community

- Updates/Discussion: [Telegram](https://t.me/addlist/Wi84VFNkvz85MWFl)
