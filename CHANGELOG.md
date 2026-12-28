# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to incremental patch versioning (`v0.0.x`).

## [v0.0.56] - 2026-12-29

### Added

- `ValidateJSON` and `ValidateJSONAll` take extensions as optional last arguments: `ValidateJSON[Order](r, rules, extension)`. Existing calls compile and behave as before. Only code that stores one of these functions in a variable with a written-out function type needs the new signature.

### Fixed

- `LoadJsonHttp` treats a nil `r.Body` as an empty body instead of panicking. Go servers always set the body, so this only affected requests made with `http.NewRequest(method, url, nil)`, for example in tests, and middleware that sets the body to nil.

## [v0.0.55] - 2026-12-28

### Added

- **`.Check(func(value interface{}) error)`** adds a rule of your own to any field, list element, list or object. It receives the Go type of the rule from every source, such as `int` for `Int()` and `time.Time` for `Date()`. Its error is returned as is, with code `custom`. On `NestedObject` it can compare fields.
- **`File()`**, short for `Rules{File: true}`.
- **`.WithMaxFileSize(bytes)`** and **`.WithFileTypes("image/png", "image/*")`** limit uploaded files. The size and the type are taken from the content, not from what the client claims. New error codes: `file_too_large` and `file_type_not_allowed`.

### Fixed

- `LoadFormHttp` returns the `*http.MaxBytesError` when the body is larger than your `http.MaxBytesReader` limit. The fields and files after the limit were dropped without an error, so optional ones looked as if they were never sent. This also works when a middleware parsed the form first and ignored the error.

Existing rules behave as before. Only unkeyed struct literals of `Rules` stop compiling, because it has new fields.

## [v0.0.54] - 2026-12-28

**BREAKING: some input that v0.0.53 accepts is rejected, and default limit messages have new wording.** Your code still compiles, unless it uses an unkeyed `ListRules` literal, but the differences only show at runtime. The migration guide lists what to check.

### Changed

- **`RequiredIf` is checked for each field.** When several fields shared one dependency, filling any one of them satisfied all of them. Now each of them must be filled when the dependency is present and not null. The error lists only the missing fields, sorted and without duplicates. `RequiredWithout` is unchanged: one filled field is enough for the group.
- **A nullable list no longer allows null items.** `List(Int().WithMin(5)).Nullable()` accepted `[null]`, which bound to `[0]`. The same happened with `RequiredIf` and `RequiredWithout` on the list, and with `ListOfObject`. `null` items now fail with code `required`, also in a list with a `Default(...)`, where the code was `invalid_rule`. `List(Any())` still accepts them.
- **`Regex` needs a text rule.** A regex replaced the type check, so `Int().Regex("^[a-z]+$")` accepted `"abc"` and rejected numbers. A regex on any type but `Str()` now returns an `invalid_rule` error. Rules with only `RegexString` work as before.
- **`ValidateValue` checks inside objects.** With `NestedObject` and `ListOfObject` it only checked that the value was an object or a list. It now applies the inner rules, strict mode and manipulators, and returns only the declared keys, like `RunValidate`.
- **Limit messages are readable.** `should be or lower than 3` is now `should have at most 3 characters`, `should have at most 3 items` or `should be at most 3`; the minimum uses `at least`.
- **Float rules name their type.** A wrong value for `Float64()` in JSON or a form said `should be 'int'` (`should be integer` in a list); it now says `float64`. `${expected_type}` changes in the same way.
- **`List(elem.Default(v))` sets the default of the elements.** `null` items become `v`. For every type except dates they stayed `null`. A missing list is now `null` instead of an `invalid_rule` error. If `v` is a list itself, it is still the default of the whole list.
- **An empty list of objects stays `[]`.** `RunValidate` returned a nil slice for it, which became `null` in JSON.

### Fixed

- `List(elem.Nullable())` with a `Default(...)` on the list rejected `null` items with `invalid_rule`.
- A `Default(...)` of `NestedObject` or `ListOfObject` that breaks the inner rules returns `invalid_rule`, not a data error such as `too_short`.
- `ListOfObject` and `List(NestedObject(...))` accept typed Go items such as structs and `map[string]string`, like `NestedObject`. An item that is not an object is reported as `is not valid object` instead of `should be 'invalid'`.

### Added

- `ListRules.NullableItems` allows null items in a primitive list. `List(elem.Nullable())` sets it.

### Migration guide

| You use | What to do |
|---|---|
| Two or more fields with the same `RequiredIf` dependency | See below |
| `List(elem).Nullable()` with clients that send `null` items | Use `List(elem.Nullable())` and bind to pointers, such as `[]*int` |
| `Rules{Null: true, List: ...}` with `null` items | Set `ListRules{NullableItems: true}` |
| `ListOfObject(...).Nullable()` with `null` items | Clients must leave these items out |
| `Int().Regex(...)`, `Rules{Type: reflect.Int, RegexString: ...}` or similar | Use `Str().Regex(...)` for text; use `WithMin`/`WithMax` or an enum for numbers |
| `ValidateValue` with an object rule | Declare every key you read from the result |
| Code or tests that compare default messages | Update the text, or better, compare `CodeOf(err)` |

`RequiredIf` example:

```go
rules := map_validator.BuildRoles().
    SetRule("card", map_validator.Str().Nullable()).
    SetRule("cvv", map_validator.Str().WithRequiredIf("card")).
    SetRule("expiry", map_validator.Str().WithRequiredIf("card")).
    Done()
// payload: {"card": "visa", "cvv": "123"}
// before: accepted, expiry silently missing
// after:  if field 'card' is filled you need to put value in [expiry] field also
```

- If every field is needed, keep the rules and make sure clients send all of them.
- If a field is optional, replace its `WithRequiredIf(...)` with `Nullable()`, or give it a `Default(v)`. A default fills only its own field; it used to satisfy the whole group.
- If you relied on "at least one of these", no rule does that for a filled dependency. Make the fields `Nullable()` and check them in your handler after `Bind()`.

## [v0.0.53] - 2026-12-28

### Added

- `RunValidateAll(maxErrors)` and `ValidateJSONAll[T](r, rules, maxErrors)` return all validation errors at once instead of only the first. The error is a `*ValidationErrors`; each `FieldError` in it has a `Path` such as `address.city`, `items[2].name` or `tags[1]`.
  - The limit is `DefaultMaxErrors` (100) when `maxErrors` is zero or less. `Truncated` is true when there were more errors.
  - Manipulators and `UniqueFrom` are skipped once a value fails validation. `ListRules.Unique` is skipped only for a list that has an invalid element.
  - `Error()` returns the first message, and `errors.Is` / `errors.As` look at every collected error.

- Error codes. `FieldError.Code` names the kind of error, such as `required` or `too_long`, so an app can translate errors without matching the message text. `CodeOf(err)` returns the code of an error from `RunValidate`, `ValidateJSON` or `ValidateValue`. Custom messages do not change the code. The codes are listed in the README and stay the same in later versions.

`RunValidate` and `ValidateJSON` still stop at the first error, with the same messages.

## [v0.0.52] - 2026-12-28

Date and time rules. Existing rules behave as before. Only unkeyed struct literals of `Rules` or `MessageMeta` stop compiling, because both have new fields.

### Added

- `Date()` (`YYYY-MM-DD`), `DateTime()` (RFC3339) and `UnixTime()` (whole seconds) validate dates and return a `time.Time` in UTC, so fields bind to `time.Time` and `*time.Time` (#34, #58). They work in JSON, forms, Go maps, nested objects and `List(...)`. The matching `Rules` fields are `Date`, `DateTime` and `UnixTime`; set several to accept several formats.
- `.WithMinTime(t)` and `.WithMaxTime(t)` set inclusive limits (`Rules.MinTime`, `Rules.MaxTime`). `Min`/`Max` on a date rule, or a time limit on another rule, return an error instead of being ignored.
- Message variables `${expected_min_time}` and `${expected_max_time}` for `OnMin` and `OnMax`. For a date value, `${actual_value}` is also filled in `OnTypeNotMatch`, `OnMin` and `OnMax`.

### Fixed

- Corrected the documentation to match how the library behaves.

### Internal

- Pull requests are tested on Go 1.20 and the latest stable Go, and the run summary shows test coverage.
- Merging to `main` no longer publishes a version. A maintainer starts each release, which needs passing tests and a `CHANGELOG.md` entry.
- Security vulnerabilities are now reported privately on GitHub, with email as a fallback (see `SECURITY.md`).

## [v0.0.51] - 2026-12-28

A security and bug-fix release for three cases where input got past the rules. No
exported API is removed or changes signature, but some input that v0.0.50 kept
or accepted is now stripped or rejected. See Migration notes.

### Fixed

- **Nested objects with no rules strip undeclared keys.** `NestedObject(BuildRoles())` used to keep every key the client sent, so `{"o":{"evil":1}}` reached `GetData()` and `Bind()` unchanged. The result is now an empty object, `{"o":{}}`, just as undeclared keys are stripped when the group has rules. This covers required and optional objects, `Default(...)` values, any nesting depth, objects inside list items, recursive rules, and `Rules{Object: ...}` literals. `ListOfObject(BuildRoles())` already stripped its items. Strict groups still reject unknown keys.
- **Forms reject NaN and infinity in number fields.** `LoadFormHttp` accepted `NaN`, so it passed `Float64().Between(1, 2)`, and `Inf` passed `Int()`. Every spelling of NaN and infinity (`nan`, `+Inf`, `-infinity`, ...) now fails like any other text that is not a number, with `should be 'int'` or your `CustomMsg.OnTypeNotMatch`. Numbers too large for `float64`, such as `1e999`, already failed this way, except when the rule also had a regex.
- **NaN fails `Min` and `Max` with `Load(map)`.** It used to pass every limit, including element limits in lists. It now returns the usual min or max error, or your `CustomMsg.OnMin`/`OnMax`, where `${actual_length}` is `NaN`.

- **File rules reject plain JSON values.** With `LoadJsonHttp`, `Rules{File: true}` accepted any JSON value, so `{"avatar":{"evil":1}}` reached `GetData()` unchecked. It now fails with `is not valid file`, or your `CustomMsg.OnTypeNotMatch`. This also covers file rules inside nested objects and lists, and `ValidateValue` with a JSON source. Uploads through `LoadFormHttp`, missing optional files and `Default(...)` values work as before.

### Internal

- 14 regression tests in `test/bugfix_v0051_test.go`.

### Migration notes

- **If you used an empty `NestedObject` to accept any object**, its keys are now silently dropped. Say so explicitly instead:

  ```go
  // before
  SetRule("metadata", map_validator.NestedObject(map_validator.BuildRoles()))

  // after: must be an object, any keys
  SetRule("metadata", map_validator.Rules{AnonymousObject: true})
  ```

  Use `Any()` if the value may be something other than an object. Both rules are unchanged. Do not set `Object` together with either flag: `Object` wins, and its undeclared keys are stripped. A manipulator on an empty `NestedObject` still runs, but its return value is now ignored, as it already was for groups with rules.
- **If clients send a file field as JSON**, such as a URL or base64 text, declare it as `Str()` for that endpoint. A `File` rule only works with `LoadFormHttp`.
- **With `Load(map)`, a top-level `File` rule still accepts any value**, because your code builds the map. If you fill the map from decoded JSON, use `LoadJsonHttp` instead. Inside a `NestedObject`, a file value is rejected, because the object is converted through JSON and the file is lost.
- **If a form sends `NaN` or `Inf` on purpose**, declare the field as `Str()` and parse it yourself.
- **With `Load(map)`, float rules without `Min` or `Max` still accept NaN**, and infinity is still compared with the limits as a number. Inside a `NestedObject`, both are still rejected with `is not valid object`.
- For a number enum in a form, `NaN` and `Inf` are now reported as text that is not in the enum list; an integer enum used to say `should be 'int'`.

## [v0.0.50]

**BREAKING: v0.0.50 rejects some input that v0.0.49 accepts.** Validation results
change in five places: strict forms, `Email()`, `List(Any())`, trailing data in
JSON bodies, and multipart fields that are also in the URL. The last one was
found after the v0.0.49 notice and is not listed there. No exported API is removed or changes signature, so your code
still compiles and the differences only show at runtime. Read the migration
guide before upgrading.

### Migration guide

To postpone the upgrade, pin v0.0.49 in `go.mod` (see the notes under
[v0.0.49](#v0049)). Every code change below also works on v0.0.49, so you can
deploy it first and upgrade afterwards.

#### 1. Strict forms reject undeclared body keys

**Affects you if** you use `Setting{Strict: true}` (or `MakeStrict()`) with `LoadFormHttp`.

Strict mode used to have no effect on forms. Undeclared keys in the request body (urlencoded values, multipart values, and multipart file parts) are now rejected with the same error as JSON, even when their value is empty. Browsers and frameworks often send keys your rules never mention, so check your forms for:

- CSRF tokens and other hidden fields
- the `name` of the clicked submit button; `<input type="image" name="go">` sends `go.x` and `go.y`
- file inputs, which are sent even when no file is selected

```go
rules := map_validator.BuildRoles().
    SetRule("name", map_validator.Str().WithMax(100)).
    SetSetting(map_validator.Setting{Strict: true}).
    Done()
// body: name=bob&csrf_token=tok
// before: accepted, csrf_token silently ignored
// after:  'csrf_token' is not allowed key
```

Declare every extra key you expect:

```go
rules := map_validator.BuildRoles().
    SetRule("name", map_validator.Str().WithMax(100)).
    SetRule("csrf_token", map_validator.Any().Nullable()).                    // hidden field
    SetRule("action", map_validator.StrEnum("save", "publish").Nullable()).   // <button name="action" value="save">
    SetRule("avatar", map_validator.Rules{File: true, Null: true}).           // optional file input
    SetSetting(map_validator.Setting{Strict: true}).
    Done()
```

Alternatively, remove the `name` attribute from submit buttons you don't read, delete the key in an extension's `AfterLoad` or `BeforeValidation` hook, or drop `Strict` for that form. Declared keys appear in `GetData()`; `Bind()` ignores them unless your struct has a matching field.

What does not change:

- URL query keys such as `utm_source` never cause rejection.
- Forms without `Strict` behave as before, including the data extensions see.

Strict mode only sees what `net/http` parses. Undeclared keys go unnoticed in urlencoded bodies of methods other than POST, PUT, and PATCH, in malformed pairs (a bad percent-escape or a `;`), and in multipart bodies that fail to parse (e.g. truncated). Those values never reach the validated data.

#### 2. `Email()` rejects clearly broken addresses

**Affects you if** you use `Email()` or `Rules{Email: true}`.

An address now needs exactly one `@`, a non-empty local part, no whitespace inside, and a domain that contains a dot and has no empty label. This is still not RFC validation.

| Input | Before | After |
|---|---|---|
| `dev+tag@mail.example.com`, `josé@exämple.com` | accepted | accepted |
| `@b.c` | accepted | rejected |
| `a b@c.d` | accepted | rejected |
| `a@.b`, `a@b.`, `a@b..c` | accepted | rejected |
| `a@b.c@d` | accepted | rejected |
| `" a@b.com "` (surrounding spaces) | accepted | accepted |

Surrounding whitespace is ignored by the check but stays in the value, as before. Manipulators run after validation, so a trim manipulator on an `Email()` field keeps working. Without one, trim the value yourself before storing it.

If broken addresses are already stored and must keep working, for example at login, use the old check: ``Str().Regex(`^[^@]*@[^@]*\.`)``. It reports `is not valid regex` instead of `is not valid email`, unless you set `CustomMsg.OnRegexString`.

#### 3. `List(Any())` requires a list

**Affects you if** you use `List(Any())`, or set both `Any` and `List` on a `Rules` literal.

It used to behave exactly like `Any()`: every value passed and constraints on the list were ignored.

| Rule and input | Before | After |
|---|---|---|
| `List(Any())` with `"x"` or `{"a":1}` | accepted | `the field 'items' should be 'slice'` |
| `List(Any()).WithMax(2)` with `[1,2,3]` | accepted | `the field 'items' should be or lower than 2` |
| `ListRules{Unique: true}` with `[1,1]` | accepted | `the field 'items' values must be unique` |
| `List(Any()).Default("x")` with the field missing | `"x"` applied | `the field 'items' should be 'slice'` |
| `List(Any())` with `[1,"a",null,{"k":true}]` | accepted | accepted |

If the field may hold something other than a list, use plain `Any()`, which is unchanged:

```go
// before
SetRule("items", map_validator.List(map_validator.Any()))

// after
SetRule("items", map_validator.Any())
```

Also check any `.WithMin`/`.WithMax` chained after `List(Any())`, because those limits now apply. `List(Any()).Nullable()` still allows a missing or `null` field. With `Load(map)`, pass a slice: fixed-size arrays and pointers to slices are rejected, as they already are for other lists. `Unique` treats two `null` elements as duplicates.

#### 4. `LoadJsonHttp` rejects data after the JSON value

**Affects you if** clients send more than one JSON value per request, or stray characters after it. This also applies to `ValidateJSON`.

| Body | Before | After |
|---|---|---|
| `{"name":"a"}{"name":"b"}` | first value used, rest ignored | `ErrInvalidJsonFormat` |
| `{"name":"a"} x` | first value used, rest ignored | `ErrInvalidJsonFormat` |
| `{"name":"a"}` followed by whitespace or newlines | accepted | accepted |
| empty body, `null` | treated as an empty payload | treated as an empty payload |

Fix the client to send a single value. If an endpoint accepts a stream of values on purpose (such as NDJSON), split it yourself and validate each one:

```go
// before: only the first value was read
item, err := map_validator.ValidateJSON[Item](r, rules)

// after
dec := json.NewDecoder(r.Body)
for {
    var raw json.RawMessage
    if err := dec.Decode(&raw); err == io.EOF {
        break
    } else if err != nil {
        return err
    }
    one := r.Clone(r.Context())
    one.Body = io.NopCloser(bytes.NewReader(raw))
    item, err := map_validator.ValidateJSON[Item](one, rules)
    if err != nil {
        return err
    }
    // use item
}
```

The body is now read to the end. A read error after a complete value, such as an `http.MaxBytesReader` limit exceeded by trailing whitespace, is still ignored.

Because of this, the handler now waits until the client finishes sending the body. A client that sends a complete value but keeps the request open gets no result until it closes the body. Incomplete JSON already waited like this. Set `ReadTimeout` on your `http.Server` and limit the body with `http.MaxBytesReader`.

#### 5. Multipart body values win over URL query values

**Affects you if** you use `LoadFormHttp` with multipart forms and the same key can appear in both the URL and the body.

The query value used to win, so anyone who could shape the URL could override what the form sent. Urlencoded forms already preferred the body, and multipart forms now do the same, with or without `Strict`.

| Request | Before | After |
|---|---|---|
| `POST /?role=admin`, multipart body `role=guest` | `admin` | `guest` |
| `POST /?role=admin`, multipart body `role=` (empty) | `admin` | treated as missing |
| `POST /?role=admin`, body without `role` | `admin` | `admin` |
| `POST /?role=admin`, urlencoded body `role=guest` | `guest` | `guest` |

A declared key that is missing from the body is still read from the URL. If you relied on the URL overriding the form, read it yourself with `r.URL.Query()`.

### Changed

- **Strict mode covers form bodies.** `LoadFormHttp` with `Setting{Strict: true}` leads to rejection of undeclared body keys. Extensions see those keys in `AfterLoad`, as with JSON. An undeclared file appears as a `*multipart.FileHeader` rather than a `FileRequest`, because it is never opened.
- **`Email()` rejects clearly broken addresses.**
- **`List(Any())` requires a list** and applies container `WithMin`/`WithMax` and `ListRules.Unique`. Element contents stay free, and the original value is preserved as is.
- **`LoadJsonHttp` and `ValidateJSON` return `ErrInvalidJsonFormat`** if anything but whitespace follows the first JSON value.
- **Multipart body values win over URL query values** with the same key in `LoadFormHttp`, as urlencoded bodies already did.

### Fixed

- **Multipart values are read even if `ParseForm` already ran**, for example in a middleware. They used to be reported as missing.
- **`CustomMsg.OnMin`/`OnMax` apply to the item count of a list.** Lists used to return the built-in message. If the element has its own limit, as in `List(Str().WithMax(3).WithMsg(...))`, the message still describes the element and the item count keeps the built-in message.
- **`ListRules.Unique` is fast on large lists** of strings, numbers, and booleans. A list of 100,000 numbers used to take over a minute. Objects and nested lists are still compared pair by pair, so set `WithMax` on lists that accept them.

### Internal

- Item-count and uniqueness checks for primitive lists moved into a shared helper, `validateListContainer`.
- 32 regression tests in `test/breaking_v0050_test.go`.

## [v0.0.49]

A maintenance release: pull request checks, repository cleanup, and
documentation. No library code changes — validation behaves exactly as in
v0.0.48.

### Advance notice: v0.0.50 changes behavior

v0.0.50 will reject some input that v0.0.49 accepts. No exported API is removed
or changes signature, but validation results change in four places:

- **Strict mode covers form bodies.** With `Setting{Strict: true}`, `LoadFormHttp` will lead to rejection of undeclared keys in the request body (urlencoded values, multipart values, and multipart file parts) with the same `'x' is not allowed key` error as JSON. Today they are silently ignored. URL query keys such as `utm_source` will not cause rejection. To keep accepting an extra body key, declare it — e.g. `SetRule("csrf_token", Any().Nullable())`.
- **`Email()` rejects clearly broken addresses.** An address must have exactly one `@`, a non-empty local part, no whitespace inside, and a domain that contains a dot and has no empty label. Values like `@b.c`, `a b@c.d`, `a@.b`, `a@b.`, and `a@b..c` pass today and will fail. Plus tags, unicode, subdomains, and surrounding whitespace (which a trim manipulator can remove) keep passing; this is still not RFC validation.
- **`List(Any())` requires a list.** Non-list values pass today and will be rejected. Container `WithMin`/`WithMax` and `ListRules.Unique`, currently ignored on `List(Any())`, will apply. Element contents stay completely free, including `null` and mixed types, and plain `Any()` is unchanged.
- **`LoadJsonHttp` rejects trailing data.** Anything other than whitespace after the first JSON value will return `ErrInvalidJsonFormat`; today it is ignored. This also applies to `ValidateJSON`. An empty body, a literal `null`, and trailing whitespace or newlines behave as before.

To stay on the current behavior, pin v0.0.49 in `go.mod`:

```
require github.com/Rhyanz46/go-map-validator v0.0.49
```

`go get -u` (and `go get -u=patch`) would move past the pin, because v0.0.50 is a
patch release. When updating other dependencies, name the version explicitly:
`go get -u ./... github.com/Rhyanz46/go-map-validator@v0.0.49`.

### Fixed

- **README and `llms-full.txt` match v0.0.48 behavior.** These corrections landed after v0.0.48 was tagged:
  - `LoadFormHttp` does coerce scalar values to numbers and booleans; the README claimed there was no automatic parsing. Compound rules are rejected with `ErrUnsupportType`.
  - JSON integers beyond 2^53 are preserved as `int64`, and integer rules reject fractional values.
  - `Min`/`Max` scope covers list item counts, `ListObject`, and chained format rules.
  - Documented `List(NestedObject(item))`, conditional rules on undeclared dependency fields (forms must declare them), multipart files in `Bind()`, and deterministic error order.
  - A missing nullable `Bool` is reported as a null field, not `false` (`llms-full.txt`).

### Internal

- New `.github/workflows/test.yml` runs `go build`, `go vet`, and `go test -race` on pull requests to `main` and `dev` with Go 1.20. Tests previously ran only after a PR was merged. The release workflow (`go.yml`) is unchanged.
- `cover.out` is no longer tracked in git; `.gitignore` already covered it.

### Migration notes

- No code changes required to upgrade from v0.0.48. Read the advance notice above before moving to v0.0.50.

## [v0.0.48]

A bug-fix release fixing 13 defects found by a probe-based audit: silent
non-enforcement (validation that quietly did nothing), silent data corruption
(large JSON integers), and misleading errors. No public API changes — but two
behavior changes are visible, see Migration notes.

### Fixed

- **Default (`IfNull`) values are now validated.** `StrEnum("a","b").Default("zzz")` and `Int().Default("hello")` used to pass validation with the invalid default applied. Defaults now go through the same checks as payload values.
- **Misconfigured enums are rejected.** `Enum` with nil or non-slice `Items` silently disabled the enum check (any value passed), and nil `Items` could panic. Both now return a validation error.
- **`RequiredWithout` / `RequiredIf` no longer no-op when the dependency has no rule.** The check only inspected declared fields, so a dependency referenced by name but never declared was never evaluated. Dependencies are now checked against the payload itself; declared-dependency behavior is unchanged.
- **JSON integers beyond 2^53 are no longer corrupted.** `{"id": 9007199254740993}` validated and bound as `9007199254740992` — silently wrong. `LoadJsonHttp` now decodes with `json.Number` and keeps integers outside float64's exact range as `int64` end-to-end (nested objects included). Integers within the exact range still decode as `float64` (unchanged).
- **`Rules{IPV4Network: true}` works without an explicit `Type`.** It was missing from the flag list that exempts string-content rules from the kind check, so any value failed with `"should be 'invalid'"`.
- **IPv4 rules reject IPv4-mapped IPv6 strings.** `IPv4()` and `IPV4Network` accepted `"::ffff:1.2.3.4"` because `net.ParseIP(...).To4()` is non-nil for mapped addresses. Only dotted-quad input passes now.
- **`Min`/`Max` constrain the item count of `ListObject` rules.** They were silently ignored — the `ListObject` path returned before the container checks.
- **`Min`/`Max` apply to format rules.** `UUID()`, `IPv4()`, `StrEnum`/`IntEnum`, and `.Regex()` short-circuited before the Min/Max checks, so chained bounds were ignored — while `Email()` enforced them. All format rules now enforce Min/Max on the original value (string length for string formats, numeric for integer enums).
- **`Bind` works with multipart files.** `FileRequest` cannot survive a JSON round-trip, so binding a validated multipart payload always failed with an unmarshal error. Files are now carried around the round-trip and injected into matching struct fields (by `json` tag or field name), preserving the open handle and file metadata.
- **Fractional numbers fail integer rules at validation time.** `{"qty": 2.5}` used to pass an `Int()` rule from JSON and blow up at `Bind` with a raw json error. Integral floats still pass; fractional ones now report `should be 'int'` (consistent with `IntEnum` and with map sources).
- **A nil payload or a literal `null` body behaves like an empty payload.** Both previously surfaced as `"no data to Validate because last progress is error"`.
- **`List(NestedObject(w))` is now supported.** It used to fail with the misleading `"is not valid object"`; it now validates items exactly like `ListOfObject(w)`, including item-level manipulators, uniqueness, and container `Min`/`Max`.
- **The first reported error is deterministic.** Rule keys are validated in sorted order (root, nested objects, and list items), so a payload with several invalid fields always reports the same error instead of a map-iteration random one. Strict-mode unknown-key errors are now reported before field errors, deterministically.

### Internal

- `LoadJsonHttp` and `toMapStringInterface` decode with `UseNumber()`; `normalizeJSONNumbers` restores plain Go types (int64 outside float64's exact range).
- `coerceFormValue` keeps large form integers as `int64` instead of rounding through float64.
- Strict-mode key checking moved out of the per-field path (it ran once per rule key) into one check per object scope — O(n) instead of O(n²).
- Removed an unreachable branch in `IPv4OptionalPrefix`.
- `TestIntFamily` now asserts that fractional floats are rejected for integer rules (it previously asserted the lenient behavior).
- 13 regression tests in `test/bugfix_v0048_test.go`.

### Migration notes

- No API changes. Most fixes only make previously-wrong flows fail (or previously-failing flows work), but two behavior changes are visible:
  - **Error ordering is now deterministic** (sorted keys, strict-mode first). If you match on which of several possible errors came back, you may see a different — now stable — error.
  - **`Min`/`Max` on format rules and `ListObject` are now enforced.** Rules that chained `WithMin`/`WithMax`/`Between` onto `UUID()` / `IPv4()` / enums / regex / `ListObject` previously ignored those bounds; they now take effect and can start rejecting payloads.
- `Any()` + explicit `null` continues to be rejected (required means non-null); use `.Nullable()` for null-tolerant passthrough.

## [v0.0.47]

A bug-fix release. No public API additions. Four non-breaking fixes: two
correctness fixes (integer coercion from maps, `uint64` message overflow), one
defensive guard, and dead-code cleanup.

### Fixed

- **Integer rules now coerce sibling integer kinds from `Load(map)`.** `Int()` / `Int64()` rejected values such as `int64`, `int32`, `uint`, or `uint64` coming from plain Go maps, reporting `"should be 'int'"` even though the value was a valid integer. This was inconsistent with JSON/form sources (which decode numbers as `float64`) and with `IntEnum`. Integer kinds now cross-coerce from map sources; **floats are still rejected** for integer rules from maps (integer-only coercion — no float→int loosening).
- **`uint64` values in `${actual_length}` no longer wrap negative.** A huge `uint64` above `math.MaxInt64` shown through a custom Min/Max message displayed as a negative number (e.g. `-9223372036854775709`). The message now reports the correct unsigned value.
- **`GetData()` no longer panics on a nil-data state.** Calling `GetData()` on a zero-value `ExtraOperationData` dereferenced a nil pointer; it now returns an empty map, consistent with `GetFilledField()` / `GetNullField()`.

### Internal

- New helpers: `isIntegerKind` (integer kinds without floats) and `integerCoercion` (the shared JSON-vs-map coercion decision).
- `MessageMeta.ActualLength` widened from `*int64` to `*interface{}` so Min/Max messages can carry either signed or unsigned lengths.
- Removed dead code: `isEqualInt` / `isEqualInt64` / `isEqualFloat64`, the unused `convertValue` function, and an unreachable boolean branch.
- Added regression tests in `test/bugfix_v0047_test.go` (5 tests, one table-driven).

### Migration notes

- No code changes required for existing callers.
- `Int()` / `Int64()` rules now accept integer-kind values (e.g. `int64`, `uint`) from `Load(map)` that previously errored — this only makes previously-rejected payloads pass, so it is non-breaking.

## [v0.0.46]

A bug-fix release. No public API additions. Ten defects fixed across two
themes: rules that were silently not enforced, and panics/incorrect results
on edge-case inputs. One behavioral correction (nullable `Bool` null-field
reporting) changes `GetFilledField()` output for a previously-misclassified
case — see Migration notes.

### Fixed

- **Forms no longer reject flag-based rules.** `LoadFormHttp` gated on `rule.Type` being `String`/`Bool`/integer-family, so `Email()`, `UUID()`, `IPv4()`, `.Regex()`, and enum-only rules — whose `Type` is the zero value because they validate string *content* — always failed with `ErrUnsupportType`. They are now accepted and validated as strings.
- **Float values no longer bypass `Max` via truncation.** Min/Max comparisons converted floats with `int64(v)`, so `3.9` passed `WithMax(3)` — every value in `(max, max+1)` was wrongly accepted. Floats are now compared as `float64`.
- **`uint64` values above `math.MaxInt64` no longer bypass Min/Max.** `int64(v.Uint())` wrapped huge values to negative, so a gigantic `uint64` passed `WithMax(100)` and could wrongly fail a small `WithMin`. Unsigned values are now compared in `uint64` space.
- **Manipulators declared on `ListObject` item rules now run.** Each list item was validated on a detached chain that the root-level `RunManipulator()` traversal never reached, so item manipulators were silently skipped.
- **`Unique` across sibling fields inside `ListObject` items is now enforced.** Same root cause as the manipulator skip — the unique checker never visited item chains.
- **`ListRules.Unique` is now enforced.** The field was settable via `BuildListRoles().SetListRule(ListRules{Unique: true})` but had no reader, so duplicate list elements were never rejected. Duplicates are detected with `reflect.DeepEqual` and honor `CustomMsg.OnUnique`.
- **Named string/int types no longer panic.** Hard assertions like `data.(string)` panicked on values such as `type ID string` even though their `reflect.Kind` matched the rule. Affected paths: `Regex`, `Email`, string Min/Max, `StrEnum`/`IntEnum`, and primitive list element checks. All extraction is now kind-safe (`UUID`/`IPv4` were already safe).
- **Integer enums now coerce from any source, not just JSON.** `IntEnum(1, 2, 3)` previously rejected `int64(2)` from `Load(map)` because cross-type integer coercion only applied to HTTP JSON/form sources. Integer-family enum values are now compared numerically regardless of concrete type or source.
- **Enum type-mismatch error no longer prints `list<nil>`.** The mismatch path passed `nil` instead of the enum values into the message builder.
- **A rule carrying both `Object` and `ListObject` no longer panics.** The conflicting configuration now returns a validation error instead of a type-assertion panic.

### Behavior change

- **A missing nullable `Bool` is now reported as a null field.** Previously `Bool().Nullable()` returned `false` (non-nil) for an absent field, so `GetFilledField()` included it and `GetNullField()` did not — inconsistent with every other type. It now returns `nil`, so the field appears in `GetNullField()`.

### Internal

- New helpers: `asString` (kind-safe string extraction), `numericAsFloat64`, `isUintKind`.
- The enum validation block (~158 lines of per-kind duplication with a JSON-only coercion path) was replaced by a single unified numeric comparison (~60 lines).
- `ListObject` item validation now runs `RunManipulator()` and `RunUniqueChecker()` locally on each item chain.
- Added regression tests in `test/bugfix_v0046_test.go` (6 tests) and `test/bugfix2_v0046_test.go` (4 tests, one table-driven with 7 sub-cases). Full suite: 167 tests green, race-detector clean; no existing test required modification.

### Migration notes

- No code changes required for existing callers.
- Payloads that previously *passed incorrectly* are now *correctly rejected*: floats above `Max`, huge `uint64` values outside Min/Max, duplicate elements in `ListRules.Unique` lists, and duplicate values across `UniqueFrom` siblings inside `ListObject` items.
- Payloads that previously *failed incorrectly* now pass: flag-based rules in forms, named string/int types, and integer-family enum values of a different concrete type (e.g. `int64` against `IntEnum`).
- **Action may be needed** if you read `GetFilledField()` for nullable `Bool` fields: absent bools move from the filled list to the null list. Adjust any logic that depended on the old classification.

## [v0.0.45]

A bug-fix release. No public API additions; two behavior corrections are
non-breaking (they fix paths that previously errored or panicked).

### Fixed

- **`.Default(v)` now works without an explicit `.Nullable()`.** Previously `Str().Default("guest")` still errored with `"we need 'x' field"` when the field was absent, so the default was never applied. `Default` now implies the field is optional. Non-breaking: present fields behave identically, and the previously-erroring case was unusable.
- **Integer / float / bool fields from HTTP forms now validate.** `LoadFormHttp` stored every value as a string but type coercion only ran for JSON sources, so `Int`, `Float64`, and `Bool` form fields always failed with `"should be 'int'/'bool'"` — effectively only `String` worked. Form values are now normalized (numbers → `float64`, bools → `bool`) and run through the same coercion path as JSON. `Float32`/`Float64` and the full integer family are now accepted form types. Invalid input (e.g. `"abc"` for an `Int`) still yields a clear type error.
- **Unique check no longer panics on non-comparable values.** Comparing sibling values with `==` panicked when a field held a slice/map (e.g. via `Any()`). The comparison now uses `reflect.DeepEqual`; equal slices are still flagged as violations.
- **`${unique_origin}` / `${unique_target}` template guard corrected.** `buildMessage` checked `meta.Field` for nil but dereferenced `meta.UniqueOrigin` / `meta.UniqueTarget` — a latent nil-deref. Now guards the correct pointers.

### Internal

- New `coercesNumbers(dataFrom)` helper centralizes the JSON-like-source check and includes multipart/urlencoded forms.
- New `coerceFormValue(value, kind)` helper for form value normalization.
- Added `test/form_test.go` (first-ever `LoadFormHttp` coverage) and regression tests: `TestDefaultImpliesNullable`, `TestUniqueNonComparableValues`.

### Migration notes

- No code changes required for existing callers.
- If you declared `Int`/`Bool`/`Float` rules for form handlers and worked around them by treating everything as `String`, you can now declare the real types.

## [v0.0.44]

A bug-fix release. No public API changes.

### Fixed

- **Negative integers no longer bypass `Min` / `Max` (`WithMin` / `WithMax` / `Between`).** `extractInteger` previously matched digits with the regex `[0-9]+`, which silently dropped the leading sign and concatenated separate digit groups. As a result `-5` was treated as `5`: it passed `WithMin(1)` and was wrongly rejected by `WithMax(3)`. The helper now reads the numeric value directly via reflection (int / uint / float families), correctly preserving sign and magnitude — including large floats that render in scientific notation.

### Internal

- Removed the now-unused `removeAfter` string helper and the `fmt.Sprintf` + `e+` stripping at the integer `Min`/`Max` call sites.
- Added regression tests: `TestNegativeIntegerFailsWithMin`, `TestNegativeIntegerPassesWithMax`, `TestNegativeIntegerBetween`.

### Migration notes

- No code changes required. Callers that (incorrectly) relied on negative integers passing a positive `Min` will now see those values correctly rejected.

## [v0.0.43]

All changes are additive on the public API — existing usage patterns keep
working without modification. This release responds to feedback about silent
data-loss when struct fields lack a corresponding rule, by adding two opt-in
escape hatches.

### Added

- **`List(elem Rules) Rules`** — primitive list shortcut. Element constraints (`Min`, `Max`, `Regex`, `Enum`, `UUID`, `Email`, `IPv4`) inherit from the inner rule. Container size constraints chain after `List(...)` via `.WithMin` / `.WithMax` / `.Between`.
  ```go
  SetRule("tags",   List(Str().WithMax(64)))           // each tag ≤ 64 chars
  SetRule("ids",    List(UUID()).WithMin(1))           // ≥ 1 valid UUID
  SetRule("emails", List(Email()))                     // each item is valid email
  SetRule("colors", List(StrEnum("red","blue","green")))
  SetRule("scores", List(Int().Between(0,100)).WithMax(10))
  ```

- **`Any() Rules`** — passthrough escape hatch. The field must be present (use `.Nullable()` to make optional) but its value is not validated and is preserved verbatim through `Bind()`. For heterogeneous metadata, raw config, third-party payloads.
  ```go
  SetRule("metadata", Any())              // required, any value
  SetRule("settings", Any().Nullable())   // optional, any value
  ```

- **`Rules.Any` field** — supports the `Any()` short-circuit in validate logic.

### Improved

- Element-level `CustomMsg` (e.g. `OnMin` / `OnMax`) inside primitive lists now propagates correctly. Previously `List(Str().WithMax(3).WithMsg(CustomMsg{OnMax: ...}))` fell through to the default error message; now the custom message fires with `${field}`, `${actual_length}`, `${expected_max_length}` template variables.

### Documentation

- New "Whitelist Binding & Escape Hatches" section in `README.md` explicitly documents that fields without rules are stripped at `Bind()`. This is intentional (mass-assignment protection) but was previously undocumented — a common AI-generated code footgun.
- `AI_GUIDE.md` adds two new MUST rules (slot 8 and 9 in BEST PRACTICES CHECKLIST) covering `List` for slices and `Any` for heterogeneous fields. New "🛡 Whitelist Binding (Important)" subsection with diagnostic flow for "data hilang setelah ValidateJSON" reports.
- `llms.txt` and `llms-full.txt` updated: `List` and `Any` added to constructor catalog. `llms-full.txt` adds dedicated "Whitelist Binding (CRITICAL — common AI mistake)" section.

### Migration notes

- No code changes required for existing callers. All additions are opt-in.
- If you have struct fields like `Tags []string` that were silently dropped before, declare them now with `SetRule("tags", List(Str()))` (or `List(Str().WithMax(N))`).
- If you have heterogeneous fields (e.g. `Metadata map[string]interface{}`) that were dropped, declare with `SetRule("metadata", Any())` or `Any().Nullable()`.

## [v0.0.41]

All changes are additive on the public API — existing usage patterns keep
working without modification. Two behavior shifts (panics replaced by
errors) are non-breaking for callers that handle errors normally.

### Added

- **`ValidateJSON[T any](r *http.Request, rules RulesWrapper) (T, error)`** — one-shot generic helper that collapses the `Load → Validate → Bind` pipeline into a single call. Extension lifecycle hooks continue to run internally.
- **Short constructors**: `Str()`, `Int()`, `Int64()`, `Float64()`, `Bool()`, `Email()`, `UUID()`, `IPv4()`, `StrEnum(items…)`, `IntEnum(items…)`, `NestedObject(w)`, `ListOfObject(w)`.
- **Chain helpers on `Rules`** (value-receiver, each returns a new copy): `.Nullable()`, `.Default(v)`, `.WithMin(n)`, `.WithMax(n)`, `.Between(min, max)`, `.Regex(p)`, `.WithMsg(cm)`, `.UniqueFrom(…)`, `.WithRequiredIf(…)`, `.WithRequiredWithout(…)`.
- **`Done()` on `RulesWrapper`** — optional chain terminator so `BuildRoles().SetRule(…).Done()` reads cleanly.
- **`OnEnumValueNotMatch`** field in `CustomMsg` for custom enum-mismatch messages, plus two new template variables: `${actual_value}` and `${enum_values}`.
- **`ErrNoRules`** sentinel error — returned by `Load` / `LoadJsonHttp` / `LoadFormHttp` when no rules are set.
- GoDoc and runnable `ExampleValidateJSON` function.
- Dedicated `test/validate_json_test.go` with 13 scenarios, including a concurrent-execution regression test (20 goroutines, race-detector clean).

### Changed

- **`SetRules(empty)` no longer panics.** The error now surfaces as `ErrNoRules` from the subsequent `Load*` call — easier to handle uniformly across HTTP handlers.
- **Enum with an unsupported element kind no longer panics.** A normal validation error is returned instead.
- **Rules are now safe to share across handlers and goroutines.** The previous mutable per-call state inside `rulesWrapper` has been moved to a per-invocation `wrapperRunState`. A single `rules` value can be declared as a package-level variable and reused — including concurrent requests. The `AI_GUIDE` "no shared rules, inline only" guideline is retired accordingly.
- README and `AI_GUIDE.md` updated: Quick Start and preferred-style sections now showcase `ValidateJSON[T]` and short constructors; legacy 5-step pipeline remains documented as the advanced path.

### Fixed

- **`ListObject` items now bind with real values.** Previously, items in `ListObject` arrays bound as zero-value structs due to a key-shadowing bug inside `validateRecursive` (local `chainKey` shadowed the global `chainKey` constant used by `ToMap`). Renamed the local to `nodeKey`; `tmpChain` now correctly uses the global root key.

### Internal

- Removed state methods from `RulesWrapper` interface and `rulesWrapper` struct (`getFilledField`, `setFilledField`, `appendFilledField`, `getNullFields`, `setNullFields`, `appendNullFields`, `getRequiredWithout`, `setRequiredWithout`, `getRequiredIf`, `setRequiredIf`, `getUniqueValues`, `setUniqueValues`). These were never callable from outside the package.
- Added `*.log` to `.gitignore`.

### Migration notes

- No code changes required for existing callers.
- If your code wraps `SetRules` in a panic-recovery, note that the panic path is gone; handle `ErrNoRules` from `Load*` instead.
- If you relied on enum validation panicking for unsupported element kinds (unlikely), the error is now returned like any other validation error.
