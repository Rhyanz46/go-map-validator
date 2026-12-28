# Map Validator Guide

> **AI AGENT REFERENCE**: This document serves as a comprehensive guide for implementing map_validator in Go projects. Follow these rules and patterns strictly for consistent, secure, and maintainable validation implementations.

## 🎯 Purpose

This guide provides:
- Complete implementation patterns for map_validator
- Architectural boundaries and rules
- Best practices for validation in Go projects
- Anti-patterns to avoid
- Performance and security considerations

## 🤖 For AI Agents

**When implementing map_validator:**
1. Read this entire guide first
2. Identify the controller layer in the project
3. Follow all rules strictly
4. Ask questions if uncertain
5. Never deviate from documented patterns

## 🎯 DEFAULT PLACEMENT RULE — STRICT BY DEFAULT

> **Ini aturan paling penting untuk AI agent. Baca sampai tuntas sebelum menulis kode apapun yang pakai map_validator.**

### Aturan default

`map_validator` **hanya boleh dipakai di input boundary layer**. Nama layer ini beda-beda per konvensi project, semuanya merujuk ke hal yang sama:

- **Controller** (MVC)
- **View / REST view** (MVC-REST)
- **Handler / HTTP handler** (Go idiom)
- **Representation / Delivery / Interface adapter** (Clean Architecture)
- **Transport** (Hexagonal / DDD)

Semua istilah di atas merujuk ke: **kode yang menerima HTTP request mentah dan menerjemahkannya jadi data domain**. Itu satu-satunya tempat map_validator.

### Default behavior AI agent

Ketika user minta tambah validasi pakai `map_validator`:

1. **Cari dulu input boundary layer-nya.** Path umum: `/app/.../rest/`, `/internal/http/`, `/api/handlers/`, `/controller/`, `/views/`.
2. **Letakkan validasi di sana.** Bukan di service, repository, usecase, model, utility, atau domain package.
3. **Kalau tidak ketemu boundary layer-nya**, STOP dan TANYA user di mana handler HTTP-nya. Jangan tebak.

### Kalau user eksplisit minta di luar boundary

User boleh override default (misal script yang baca file, consumer queue, CLI tool, migration).

Dalam kasus itu AI boleh lanjut **tapi wajib**:
- Konfirmasi override dalam 1 kalimat: "Okay, saya taruh di `cmd/` karena itu input boundary untuk CLI tool ini."
- Pastikan target masih berperan sebagai **input boundary** untuk subsistemnya — map_validator untuk sanitasi input eksternal, apapun transportnya.
- **Tetap tolak** kalau target adalah business logic internal. Walaupun user minta, validasi di service layer adalah salah tempat, bukan beda transport.

### Anti-patterns yang AI wajib tolak atau tanya balik

| Permintaan user | Respon AI |
|---|---|
| "Tambahin map_validator di service ini" | TANYA: "Ini di service layer. Validasinya biasanya di controller yang panggil service ini — mau saya taruh di sana?" |
| "Validate di repository sebelum save" | TOLAK: "Repository sebaiknya trust input-nya. Saya taruh validasi di controller boundary." |
| "Validate DTO di package model" | TOLAK: "Validasi model seharusnya business rule, bukan input format. map_validator dipakai di HTTP handler yang construct DTO-nya." |
| "Validate di helper utility" | TANYA: "Siapa yang panggil helper ini? Kalau controller, validasi-nya di controller langsung." |

### Decision tree cepat (AI wajib jalankan sebelum koding)

1. **Target function baca dari `http.Request` / `gin.Context` / `echo.Context` / `fiber.Ctx` / equivalent?**
   - YA → benar layer-nya. Lanjut.
   - TIDAK → ke 2.

2. **Target baca dari external input lain (CLI args, file, queue message, webhook payload)?**
   - YA → ini input boundary untuk transport-nya. Lanjut, tapi catat konteksnya ke user.
   - TIDAK → ke 3.

3. **Target hanya dipanggil oleh kode yang inputnya sudah tervalidasi?**
   - YA → STOP. Jangan pakai map_validator di sini. Arahkan user ke boundary yang memanggil.
   - RAGU → TANYA user.

### Kenapa aturan ini penting

- **Single responsibility**: validasi menjaga boundary sistem. Taruh lebih dalam = duplikasi + bug saat beberapa controller panggil service yang sama.
- **Performance**: kode internal trust data yang sudah tervalidasi. Re-validate di business logic buang siklus.
- **Clean architecture**: aturan bentuk HTTP (string, enum, regex) tidak relevan di domain.
- **Test clarity**: controller test verifikasi kontrak input; service test verifikasi business logic. Gabung keduanya = kegagalan sulit dibaca.

## ✅ BEST PRACTICES CHECKLIST

> **Konvensi:**
> - **MUST** = wajib, tidak boleh ditawar. AI yang melanggar harus revisi.
> - **SHOULD** = strongly recommended. Boleh dilewat hanya dengan alasan eksplisit dari user.
>
> Checklist ini untuk **production-quality code**. Untuk prototype cepat, lihat "Efficiency Mode" di bawah.

### 🔐 Security defaults

1. **MUST set `Max` di semua string field.** String tanpa Max = DoS gate. Default aman: `Str().WithMax(255)`, `Str().WithMax(1000)` untuk description panjang. Jangan biarkan tanpa batas.
2. **MUST pakai `UUID()` untuk semua ID eksternal** — path param UUID, body `id`, foreign key. Jangan pakai `Str()` untuk ID.
3. **MUST pakai `StrEnum()` / `IntEnum()` untuk field dengan nilai terbatas** — role, status, type, category. Jangan regex bebas yang bisa bocor.
4. **SHOULD pasang manipulator `TrimValidation`** untuk semua string input user-facing — sanitasi default. Manipulator jalan **setelah** validasi, jadi `IPv4()` tetap menolak `" 10.0.0.1 "` walaupun ada trim. Pengecualian: `Email()` menerima spasi di awal/akhir, sehingga `" a@b.com "` lolos lalu dirapikan oleh trim.
5. **MUST NOT validate password strength di map_validator.** Hanya length (Min/Max). Regex complexity = service layer.

### 📐 Code style & konsistensi

6. **MUST pakai `ValidateJSON[T]`** untuk pattern biasa (validate + bind JSON body). Jangan tulis pipeline 5-langkah kecuali butuh akses `GetFilledField()` / custom logic pre-bind.
7. **MUST pakai short constructors** (`Email()`, `UUID()`, `Str().WithMax(n)`, dst). Struct literal `Rules{...}` hanya kalau field yang dibutuhkan belum ada short helper-nya.
8. **MUST pakai `List(elem)` untuk slice primitive** — `[]string`, `[]int`, `[]uuid.UUID`, dll. Jangan biarkan struct field slice tanpa rule (akan di-strip silently di Bind). Contoh: `SetRule("tags", List(Str().WithMax(64)))`. Kalau harus berupa list tapi isinya bebas (campuran, `null`), pakai `List(Any())`; nilai yang bukan list ditolak.
9. **MUST pakai `Any()` untuk field heterogen** yang tidak ingin divalidasi tapi harus survive Bind (metadata, raw config, third-party payload). Pair dengan `.Nullable()` kalau optional. Tanpa rule = silent drop.
10. **SHOULD extract rules ke package-level var** kalau dipakai 2+ handler. Inline acceptable kalau hanya 1 handler.
11. **SHOULD naming convention**: `<Action><Resource>Rules` — `CreateUserRules`, `UpdateRegistryRules`, `ListMembersRules`.
12. **SHOULD file organization**: rules di `rules/<resource>.go` terpisah dari handler. Handler import rules, bukan deklarasi inline.

### 🧠 Validation vs business logic

13. **MUST NOT: business rule di map_validator.** Kalau validasi butuh query DB / call API / cek state → itu service layer, bukan validator.
14. **SHOULD batasi nesting max 3 level.** Lebih dalam → restructure DTO, split endpoint, atau pakai reference ID.
15. **MUST NOT: side effect di manipulator.** Manipulator = pure function (input → output). Tidak boleh write DB, log, panggil API.
16. **MUST NOT: invent field validation** yang user tidak minta. AI sering "baik-hati" nambah validasi `created_at`, `id` auto-generated, timestamps internal — tolak. Tanya user kalau ragu.

### 🎯 Handler flow template

17. **MUST urutan handler konsisten:**
    ```
    1. Auth check (cek session/token)
    2. Parse path params (UUID, dll)
    3. Parse & validate body via ValidateJSON[T]
    4. Authorization (permission check)
    5. Panggil service/controller
    6. Format response
    ```
    Urutan ini harus sama di setiap handler. Jangan bolak-balik.

18. **MUST error response format konsisten.** Forward `err.Error()` apa adanya. Jangan wrap dengan prefix seperti `"Validation error: "`.

19. **MUST NOT expose internal error ke client.** Untuk status 500, log error lengkap + return generic message (mis. `"internal server error"`). Client tidak perlu tahu stack trace.

### 🧪 Testing

20. **SHOULD tiap rule punya minimal 2 test**: happy path (valid) + unhappy path (invalid). Kalau AI tambah rule baru, AI tambah test-nya juga.
21. **SHOULD test edge case**: empty body, null field, oversized string, wrong type, field tidak ada dalam payload.
22. **SHOULD test struct bind** — pastikan JSON tag di struct match rule key. Bug paling umum: typo di tag atau salah key.

### 📝 Documentation

23. **SHOULD comment `// why`** untuk regex aneh, magic number, Max value yang tidak obvious. Jangan comment what (sudah keliatan dari kode); comment why.
24. **SHOULD `CustomMsg` untuk user-facing API**, skip untuk internal endpoint. Over-message = maintenance burden + inkonsistensi.

### 🚫 Anti-patterns — tolak saat lihat

- Rules panjang inline di handler yang ada 2+ tempat pakai (ekstrak ke package-level var)
- `Rules{Type: reflect.String, Email: true}` (redundant, pakai `Email()`)
- `CustomMsg` di setiap field walaupun internal API (over-engineering)
- Validasi bool `agree_terms == true` (itu business check — service layer)
- Manipulator yang panggil DB lookup (side effect, no-go)
- Nested 5+ level deep (restructure)
- Struct field `Tags []string` tanpa rule yang sesuai → di-strip silently saat Bind. Pakai `List(Str())` atau `Any()`.
- Struct field `Metadata map[string]interface{}` tanpa rule → silent drop. Pakai `Any()` atau `Any().Nullable()`.

## 🛡 Whitelist Binding (Important — sering bikin AI bingung)

`map_validator` melakukan **whitelist binding**: hanya field yang punya `SetRule()` yang survive ke struct hasil `Bind()`. Field yang ada di body JSON tapi tidak ada di rules **di-strip diam-diam**, kecuali strict mode aktif — di situ field tersebut ditolak dengan error.

**Kenapa ini security feature**: cegah mass-assignment. Body `{"name":"x","is_admin":true}` tidak bisa inject `IsAdmin` ke struct kalau AI tidak deklarasi rule untuk field itu.

**Jebakan untuk AI**: kalau struct user punya field `Tags []string` atau `Metadata map[string]interface{}`, dan AI cuma deklarasi `SetRule("title", ...)` tanpa rule untuk Tags/Metadata, **field-nya akan zero-value** setelah Bind. User tidak dapat error — request 200 OK tapi data hilang.

### Diagnostic flow saat user lapor "data hilang setelah ValidateJSON"

1. Cek struct yang di-bind: ada field apa saja yang ada di JSON tag?
2. Cek rules: setiap field di struct **harus** punya rule entry (kecuali user sengaja drop).
3. Untuk slice primitive (`[]string`, `[]int`, `[]uuid.UUID`): pakai `List(elem)`.
4. Untuk field heterogen (map, raw JSON): pakai `Any()` (atau `Any().Nullable()`).
5. Kalau user **memang** mau drop field itu: clarify intent, biarkan tanpa rule.

### Kapan AI harus tanya user

- Saat struct punya field yang tidak jelas tipenya (mis. `Config interface{}`)
- Saat field map/dict tanpa schema jelas
- Saat user kasih DTO tapi tidak sebut field-fieldnya satu-satu
- AI **jangan asumsi** drop atau preserve. Tanya: "Field `X` di struct ini mau divalidasi atau preserve apa adanya?"

### ⚡ Efficiency Mode for AI Agents

**For quick/rapid development:**
- **Skip CustomMsg** - Use default error messages to save time
- **Basic validations only** - Type, Min, Max, required fields
- **Simple error handling** - Just return err.Error()
- **Skip manipulators** - Only add if specifically needed

**For production-quality code:**
- **Add CustomMsg** - For user-facing APIs and complex validations
- **Complete validations** - Include all relevant rules
- **Detailed error messages** - User-friendly explanations
- **Use manipulators** - TrimValidation for all string fields

> Snippets that start with `SetRule(...)`, `SetManipulator(...)`, `SetFieldsManipulator(...)` or `SetSetting(...)` continue a `map_validator.BuildRoles().` chain. In Go the dot goes at the end of the line; a line that starts with a dot does not compile.

**Example - Efficiency Mode:**
```go
// Quick implementation - no CustomMsg
SetRule("name", map_validator.Rules{
    Type: reflect.String,
    Max:  map_validator.SetTotal(255),
})
```

**Example - Quality Mode:**
```go
// Production implementation - with CustomMsg
SetRule("name", map_validator.Rules{
    Type:        reflect.String,
    Max:         map_validator.SetTotal(255),
    RegexString: constant.RegexExcludeSpecialChar,
    CustomMsg: map_validator.CustomMsg{
        OnMax:         map_validator.SetMessage("Name is too long (max 255 chars)"),
        OnRegexString: common_utils.ToPointer("Name cannot contain special characters"),
    },
})
```

## 📦 Installation

### Required Dependencies

Add this import to your Go file:
```go
import "github.com/Rhyanz46/go-map-validator/map_validator"
```

### Install the Package
```bash
go get github.com/Rhyanz46/go-map-validator/map_validator
```

### Project Structure Setup

**For Custom Utilities (Optional):**
```
your-project/
├── go.mod
├── pkg/
│   └── map_validator_utils/
│       └── utils.go          # Custom validation utilities (optional)
```

**Where to Use map_validator:**
- **REST Controllers** - HTTP request handlers that accept JSON
- **API Handlers** - Any function that processes HTTP requests
- **Web Controllers** - Controllers serving web API endpoints

**Where NOT to use map_validator:**
- Service layer (business logic)
- Repository layer (data access)
- Model/Entity definitions
- Utility functions

### Setup Custom Utilities (Optional)

**ONLY create if you need to use SetManipulator or SetFieldsManipulator. If not using manipulators, skip this step.**

Create `pkg/map_validator_utils/utils.go` (only if needed):
```go
package map_validator_utils

import (
    "errors"
    "your-project/pkg/string_utils" // Replace with your actual string utilities
)

func TrimValidation(data interface{}) (result interface{}, err error) {
    strData, ok := data.(string)
    if !ok {
        return nil, errors.New("data is not string")
    }
    result = string_utils.CleanDashes(string_utils.TrimAndClean(strData))
    return
}
```

**When you need this:**
- When using `.SetManipulator("field", map_validator_utils.TrimValidation)`
- When using `.SetFieldsManipulator([]string{"field1", "field2"}, map_validator_utils.TrimValidation)`

**When you DON'T need this:**
- Basic validation without field manipulation
- When not sanitizing input data
- Quick development/prototype mode

### Common Import Pattern
```go
import (
    "github.com/gin-gonic/gin"
    "github.com/Rhyanz46/go-map-validator/map_validator"
    "reflect" // Required for type definitions
    "your-project/pkg/gin_utils" // For consistent responses

    // Import map_validator_utils ONLY if using SetManipulator
    // "your-project/pkg/map_validator_utils"
)
```

### Verification

Test your installation with a simple validation:
```go
func TestInstallation(c *gin.Context) {
    roles := map_validator.BuildRoles().
        SetRule("test", map_validator.Rules{
            Type: reflect.String,
            Max:  map_validator.SetTotal(10),
        })

    jsonDataRoles := map_validator.NewValidateBuilder().SetRules(roles)
    jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)
    if err != nil {
        c.JSON(400, gin.H{"error": err.Error()})
        return
    }
    if _, err := jsonDataValidate.RunValidate(); err != nil {
        c.JSON(400, gin.H{"error": err.Error()})
        return
    }

    c.JSON(200, gin.H{"message": "map_validator is working!"})
}
```

If the test runs without import errors, your installation is successful!

## ⚠️ IMPORTANT RULES FOR AI/LLM

### 1. **USAGE SCOPE RESTRICTIONS**

**✅ ONLY use `map_validator` for:**
- **HTTP Request Validation** - Validating incoming API requests
- **REST Controllers** - Functions that handle HTTP endpoints
- **API Handlers** - Any function processing HTTP requests with JSON bodies

**❌ NEVER use `map_validator` for:**
- **Service Layer** - Business logic and data processing
- **Repository Layer** - Database operations
- **Model/Entity Validation** - Struct validation at model level
- **Internal Data Processing** - Validation between services
- **Database Constraints** - Data integrity rules

**Key Principle**: `map_validator` is for **INPUT VALIDATION** at the **BOUNDARY** of your system (HTTP layer), not for **BUSINESS VALIDATION** inside your system.

**Examples of Correct Usage:**
```go
// ✅ CORRECT - HTTP handler validating incoming request
func (h *UserHandler) CreateUser(c *gin.Context) {
    // map_validator.BuildRoles()... - validate user input here
}

// ✅ CORRECT - API endpoint validating JSON payload
func (h *ProductHandler) CreateProduct(c *gin.Context) {
    // map_validator.BuildRoles()... - validate product data here
}
```

**Examples of Wrong Usage:**
```go
// ❌ WRONG - Don't validate in service layer
func (s *UserService) ProcessUser(data User) error {
    // Validation should happen in controller layer
    return nil
}

// ❌ WRONG - Don't validate in repository
func (r *UserRepository) Save(user User) error {
    // Assume data is already validated
    return nil
}
```

**If unsure where to place validation, ask yourself:**
1. Is this function handling an HTTP request? → **Use map_validator**
2. Is this processing business logic? → **Don't use map_validator**
3. Is this accessing database? → **Don't use map_validator**

### 1.1 **FINDING THE CONTROLLER LAYER**
```
Common controller layer locations:
- /app/v2/views/rest/          # REST API handlers
- /app/v1/views/rest/          # REST API handlers
- /app/controllers/           # Traditional controllers
- /app/controller/           # Traditional controllers
- /app/handlers/             # HTTP request handlers
- /internal/http/            # Internal HTTP handlers
- /api/handlers/             # API handlers
```

**IMPORTANT**: If you cannot identify the controller layer in the project, **ASK THE USER** before proceeding with map_validator implementation. Example questions:
- "Where are the HTTP request handlers located in this project?"
- "Which folder contains the controller/REST handlers?"
- "What is the project structure for HTTP handlers?"

### 2. **VALIDATION PURPOSE**
- **✅ VALID USES**:
  - Validating incoming HTTP requests
  - Sanitizing user input
  - Enforcing request format rules
  - Type checking and conversion
- **❌ INVALID USES**:
  - Business logic validation
  - Data persistence validation
  - Inter-service communication validation
  - Internal data structure validation

### 3. **ARCHITECTURAL BOUNDARIES**
```go
// ✅ CORRECT - In Controller (any controller layer folder)
func (h *restHandler) CreateResource(c *gin.Context) {
    // map_validator.BuildRoles()... - validate HTTP request here
}

// ✅ CORRECT - In API Handler
func (h *apiHandler) CreateResource(c *gin.Context) {
    // map_validator.BuildRoles()... - validate HTTP request here
}

// ✅ CORRECT - In HTTP Handler
func (h *httpHandler) CreateResource(c *gin.Context) {
    // map_validator.BuildRoles()... - validate HTTP request here
}

// ❌ WRONG - In Service/Usecase
func (s *service) ProcessBusinessLogic(data Data) error {
    // Don't validate here!
    // Assume data is already validated
    return nil
}

// ❌ WRONG - In Repository
func (r *repository) Save(data Data) error {
    // Don't validate here!
    // Assume data is already validated
    return nil
}
```

### 4. **SHARING RULES ACROSS HANDLERS (SAFE SINCE STATE FIX)**

> **Update:** rules tidak lagi menyimpan state mutable per-call. Pola sebelumnya "jangan pernah share rules, selalu inline" sudah tidak berlaku. Rules boleh dideklarasikan sebagai package-level var dan dipakai lintas handler, bahkan untuk request konkuren.

```go
// ✅ OK — rules di-share antar handler (konkuren-safe)
var ProductRules = map_validator.BuildRoles().
    SetRule("name", map_validator.Str().Between(1, 100)).
    SetRule("price", map_validator.Int().WithMin(0)).
    Done()

func (h *restHandler) CreateProduct(c *gin.Context) {
    req, err := map_validator.ValidateJSON[CreateProduct](c.Request, ProductRules)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
        return
    }
    // ... teruskan req ke service layer
    _ = req
}

func (h *restHandler) UpdateProduct(c *gin.Context) {
    req, err := map_validator.ValidateJSON[UpdateProduct](c.Request, ProductRules)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
        return
    }
    // ... teruskan req ke service layer
    _ = req
}
```

Inline tetap valid untuk rules yang memang hanya dipakai satu handler — pilih berdasarkan reuse, bukan karena keterbatasan library.

### 5. **DATA FLOW PRINCIPLE**
```
HTTP Request → Controller (with map_validator) → Clean Data → Service Layer → Repository
                                    ↑
                              Only validation happens here
```

### 6. **VALIDATION VS BUSINESS LOGIC**
- **map_validator** = Input sanitization and format checking
- **Service Layer** = Business rule validation
- Example:
  ```go
  // Controller: Check if email format is valid
  SetRule("email", map_validator.Rules{
      RegexString: constant.RegexEmail,
  })

  // Service: Check if email is unique in database
  if s.repository.EmailExists(email) {
      return errors.New("email already exists")
  }
  ```

## Table of Contents
1. [Installation](#-installation)
2. [Preferred Style (read this first)](#preferred-style-read-this-first)
3. [Basic Validation Pattern (legacy 5-step)](#basic-validation-pattern-legacy-5-step--gunakan-kalau-perlu-kontrol-per-step)
4. [LoadJsonHttp Method](#loadjsonhttp-method)
5. [Validation Result Processing](#validation-result-processing)
6. [The Bind Method](#the-bind-method)
7. [Direct Data Access (GetData Method)](#direct-data-access-getdata-method)
8. [Advanced Validation Features](#advanced-validation-features)
9. [Field Types and Rules](#field-types-and-rules)
10. [Manipulators](#manipulators)
11. [Custom Messages](#custom-messages)
12. [Complex Validations](#complex-validations)
13. [Settings](#settings)
14. [Error Handling](#error-handling)

## Preferred Style (read this first)

Pakai **`ValidateJSON[T]` + short constructors**. Itu bentuk paling ringkas dan aman. Bentuk lama (struct literal `Rules{...}` + pipeline 5-langkah) tetap valid, tapi digunakan hanya kalau butuh kontrol di antara langkah (extension hook, `GetFilledField()`, manipulasi pre-bind).

```go
// ✅ Preferred — one-liner ValidateJSON dengan short constructors
type CreateUser struct {
    Email    string `json:"email"`
    Password string `json:"password"`
    Role     string `json:"role"`
}

rules := map_validator.BuildRoles().
    SetRule("email", map_validator.Email().WithMax(255)).
    SetRule("password", map_validator.Str().Between(8, 64)).
    SetRule("role", map_validator.StrEnum("admin", "staff", "guest").Nullable().Default("guest")).
    Done()

req, err := map_validator.ValidateJSON[CreateUser](c.Request, rules)
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
    return
}
// req sudah ter-validasi dan ter-bind
```

**Short constructors yang tersedia:**
- Type: `Str()`, `Int()`, `Int64()`, `Float64()`, `Bool()`, `Email()`, `UUID()`, `IPv4()`
- Tanggal/waktu: `Date()` (`YYYY-MM-DD`), `DateTime()` (RFC3339), `UnixTime()` (detik) — hasilnya `time.Time` UTC; batasi dengan `.WithMinTime(t)` / `.WithMaxTime(t)`, bukan `.WithMin` / `.WithMax`
- Enum: `StrEnum(items...)`, `IntEnum(items...)`
- List/passthrough: `List(elem)`, `Any()`, `List(Any())` (wajib list, isi elemen bebas)
- Nesting: `NestedObject(rules)`, `ListOfObject(rules)`
- Chain: `.Nullable()`, `.Default(v)`, `.WithMin(n)`, `.WithMax(n)`, `.Between(min, max)`, `.Regex(pattern)`, `.WithMsg(cm)`, `.UniqueFrom(fields...)`, `.WithRequiredIf(fields...)`, `.WithRequiredWithout(fields...)`

Semua chain method pakai value receiver — tidak mutasi Rules asli, aman dichain.

## Basic Validation Pattern (legacy 5-step — gunakan kalau perlu kontrol per-step)

Pattern standar yang digunakan di seluruh project:

```go
// 1. Build validation rules
roles := map_validator.BuildRoles().
    SetRule("field_name", map_validator.Rules{Type: reflect.String}).
    SetRule("another_field", map_validator.Rules{Type: reflect.Int})

// 2. Create validator
jsonDataRoles := map_validator.NewValidateBuilder().SetRules(roles)

// 3. Load JSON from HTTP request
jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
    return
}

// 4. Run validation
jsonData, err := jsonDataValidate.RunValidate()
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
    return
}

// 5. Bind to struct
var requestStruct RequestStruct
jsonData.Bind(&requestStruct)
```

**Kapan pakai pipeline 5-langkah (bukan `ValidateJSON`):**
- Butuh cek `GetFilledField()` / `GetNullField()` sebelum bind
- Pakai extension (`NewValidateBuilder().AddExtension(...)`, hook `BeforeValidation`/`AfterValidation`, dst) — `ValidateJSON` tidak punya parameter untuk memasang extension
- Custom logic di antara `RunValidate` dan `Bind`

Untuk semua kasus lain: pakai `ValidateJSON[T]` (lihat section "Preferred Style" di atas).

## LoadJsonHttp Method

The `LoadJsonHttp` method is used to load and parse JSON data from HTTP requests. This is a critical step that validates the JSON structure before applying validation rules.

### Basic Usage
```go
// Load JSON from HTTP request
jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
    return
}
```

### What LoadJsonHttp Does:
1. **Parses JSON body** from HTTP request
2. **Validates JSON syntax** - returns error for invalid JSON, for a body that is not a JSON object, or if anything but whitespace follows the first JSON value
3. **Prepares data for validation rules**
4. **Returns validation builder** for next step

Strict mode and field rules are checked later, by `RunValidate()`.

### Common LoadJsonHttp Errors
```go
jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)
if err != nil {
    // Common errors:
    // - ErrInvalidJsonFormat: invalid JSON syntax, not a JSON object, or trailing data after the JSON value
    // - ErrNoRules: no rules were set
    // Missing fields, unknown fields (strict mode) and wrong types surface from RunValidate()

    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{
        Message: err.Error(), // Will show specific error
    })
    return
}
```

### LoadJsonHttp with Different HTTP Methods
```go
// For POST/PUT/PATCH request (JSON body)
jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)

// For GET request - Don't use LoadJsonHttp
// Use LoadFormHttp: it also reads declared keys from the URL query (flat rules only)
queryValidate, err := jsonDataRoles.LoadFormHttp(c.Request)
```

### Important Notes
- Always use `c.Request` as parameter
- Must be called after creating validation builder
- Must be called before `RunValidate()`
- Returns error for malformed JSON immediately
- Works with `gin.Context` from Gin framework

## Validation Result Processing

After successful validation, you have two options to access the validated data:
1. **Bind to struct** (recommended for complex requests)
2. **Direct access** (for simple cases)

## The Bind Method

Use the `Bind` method to map validated data to your struct (recommended approach).

### Basic Binding
```go
// Define your request struct
type CreateUserRequest struct {
    Name     string `json:"name"`
    Email    string `json:"email"`
    Password string `json:"password"`
    Age      int    `json:"age"`
}

// After validation, bind the data with error handling
var request CreateUserRequest
if err := jsonData.Bind(&request); err != nil {
    c.JSON(http.StatusInternalServerError, gin_utils.MessageResponse{
        Message: "Failed to process request data",
    })
    return
}

// Now you can use the validated data
fmt.Printf("Name: %s, Email: %s", request.Name, request.Email)
```

### Common Bind Errors

The `Bind` method can fail in these scenarios:
```go
if err := jsonData.Bind(&request); err != nil {
    // Common bind errors:
    // - Struct field type does not match the value (e.g., string value, int field)
    // - Fractional number bound to an int field
    // - Bind target is not a pointer
    // A struct field without a matching rule is not an error: it keeps its zero value

    c.JSON(http.StatusInternalServerError, gin_utils.MessageResponse{
        Message: "Failed to process request data",
    })
    return
}
```

### Complete Bind Pattern
```go
// After successful validation
jsonData, err := jsonDataValidate.RunValidate()
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
    return
}

// Bind to struct with proper error handling
var request CreateUserRequest
if err := jsonData.Bind(&request); err != nil {
    log.Errorf("Bind error: %v", err) // Log for debugging
    c.JSON(http.StatusInternalServerError, gin_utils.MessageResponse{
        Message: "Failed to process request data",
    })
    return
}

// Now safe to use the request struct
h.userService.CreateUser(request)
```

### Type Conversion Examples
```go
type CreateRegistryRequest struct {
    Name        string  `json:"name"`
    Description string  `json:"description"`
    Public      bool    `json:"public"`
    LimitSize   float64 `json:"limit_size"`
    ProjectID   string  `json:"project_id"`
}

// After validation and binding
var request CreateRegistryRequest
jsonData.Bind(&request)

// Access the data with correct types
if request.Public {
    // Registry is public
}

if request.LimitSize > 0 {
    // Storage limit is set
}
```

### Binding Nested Objects
```go
type WebhookRequest struct {
    Name     string                 `json:"name"`
    URL      string                 `json:"url"`
    Config   map[string]interface{} `json:"config"`
    Events   []string               `json:"events"`
}

var request WebhookRequest
jsonData.Bind(&request)

// Access nested data
if timeout, ok := request.Config["timeout"].(float64); ok {
    fmt.Println(timeout) // Use timeout value
}
```

## Direct Data Access (GetData Method)

For simple cases or when you need to access specific fields without creating a struct, use the `GetData()` method. It returns the validated data as a `map[string]interface{}`.

### Basic GetData Usage
```go
// After validation
jsonData, err := jsonDataValidate.RunValidate()
if err != nil {
    // handle error
}

// Get individual fields
data := jsonData.GetData()
name := data["name"].(string)
age := int(data["age"].(float64)) // JSON numbers are float64 (int64 beyond 2^53)
isPublic := data["public"].(bool)

fmt.Printf("Name: %s, Age: %d, Public: %t", name, age, isPublic)
```

### Type Assertions
```go
data := jsonData.GetData()

// Always assert to the correct type
stringValue := data["field_name"].(string)
intValue := int(data["number_field"].(float64))
boolValue := data["bool_field"].(bool)
uuidValue := data["uuid_field"].(uuid.UUID) // UUID rules return uuid.UUID, not string

// For optional fields, use the two-value form (the value is nil when the field is absent)
if optionalValue, ok := data["optional_field"].(string); ok {
    fmt.Println(optionalValue) // Use optionalValue
}

// A default (IfNull) keeps the Go type you gave it: IfNull: 30 is an int, not a float64
```

## Advanced Validation Features

### 1. **RequiredIf - Conditional Requirements**
Field is required only when another field is present:
```go
SetRule("password", map_validator.Rules{
    Type:      reflect.String,
    Min:       map_validator.SetTotal(8),
    Null:      true,
    RequiredIf: []string{"confirm_password"}, // Required if confirm_password exists
})
```
When several fields name the same dependency, every one of them is required. `RequiredWithout` differs: one filled field is enough for the whole group.

### 2. **IfNull - Default Values**
Provide default values for optional fields:
```go
SetRule("color", map_validator.Rules{
    Type:        reflect.String,
    RegexString: `^#([A-Fa-f0-9]{6}|[A-Fa-f0-9]{3})$`,
    Max:         map_validator.SetTotal(7),
    Null:        true,
    IfNull:      "#000000", // Default hex color
})

SetRule("timeout", map_validator.Rules{
    Type:   reflect.Int,
    Min:    map_validator.SetTotal(5),
    Max:    map_validator.SetTotal(300),
    Null:   true,
    IfNull: 30, // Default timeout: 30 seconds
})
```

### 3. **Unique - Field Comparison**
Ensure field value is different from another field:
```go
SetRule("new_password", map_validator.Rules{
    Type:   reflect.String,
    Min:    map_validator.SetTotal(8),
    Unique: []string{"old_password"}, // Must be different from old_password
})
```

**Real-world Example from UpdateMyPassword:**
```go
func (h *restUser) UpdateMyPassword(c *gin.Context) {
    // ...
    data := user_controller.UpdateMemberPassword{}
    jsonDataRoles := map_validator.NewValidateBuilder().SetRules(
        map_validator.BuildRoles().
            SetRule("old_password", map_validator.Rules{Type: reflect.String}).
            SetRule("new_password", map_validator.Rules{
                Type:   reflect.String,
                Unique: []string{"old_password"}, // new_password must NOT equal old_password
                Min:    map_validator.SetTotal(8),
            }),
    )
    // ...
}
```

Request JSON that will PASS validation (`new_password` differs from `old_password`) ✅:
```json
{
    "old_password": "oldPass123",
    "new_password": "newPass456"
}
```

Request JSON that will FAIL validation (same as `old_password`) ❌:
```json
{
    "old_password": "oldPass123",
    "new_password": "oldPass123"
}
```
Error: `value of 'new_password' and 'old_password' fields must be different`

**Important Note**: `Unique` means "must be different from", NOT "must be the same as". The other field needs its own rule, otherwise nothing is compared. For confirmation fields where values should match, use business logic validation in the service layer instead.

### 4. **IPV4 Validation**
Validate IPv4 address format:
```go
SetRule("ip_address", map_validator.Rules{
    Type:  reflect.String,
    IPV4:  true,
    Max:   map_validator.SetTotal(15), // XXX.XXX.XXX.XXX format
})

// Optional IP field
SetRule("target", map_validator.Rules{
    Type: reflect.String,
    IPV4: true,        // Must be an IPv4 address
    Null: true,        // Or can be null
})
```

### 5. **List Validation**
Validate arrays of values:
```go
// Array of strings with enum validation
SetRule("tags", map_validator.List(
    map_validator.StrEnum("production", "staging", "development"),
))

// Array of numbers, each between 0 and 100
SetRule("scores", map_validator.List(map_validator.Float64().Between(0, 100)))
```

### 6. **ListObject - Array of Objects**
Validate array of objects:
```go
SetRule("items", map_validator.Rules{
    Type: reflect.String,
    ListObject: map_validator.BuildRoles().
        SetRule("name", map_validator.Rules{
            Type: reflect.String,
            Max:  map_validator.SetTotal(100),
        }).
        SetRule("quantity", map_validator.Rules{
            Type: reflect.Int,
            Min:  map_validator.SetTotal(1),
        }).
        SetRule("price", map_validator.Rules{
            Type: reflect.Float64,
            Min:  map_validator.SetTotal(0),
        }),
})
```

### 7. **Multiple Custom Error Messages**
Different messages for different validation failures:
```go
SetRule("username", map_validator.Rules{
    Type:        reflect.String,
    Min:         map_validator.SetTotal(3),
    Max:         map_validator.SetTotal(20),
    RegexString: `^[a-zA-Z0-9_]+$`,
    CustomMsg: map_validator.CustomMsg{
        OnMin:         map_validator.SetMessage("Username must be at least 3 characters"),
        OnMax:         map_validator.SetMessage("Username cannot exceed 20 characters"),
        OnRegexString: map_validator.SetMessage("Username can only contain letters, numbers, and underscores"),
    },
})
```

## Field Types and Rules

### 1. String Fields

#### Basic String with Max Length
```go
SetRule("name", map_validator.Rules{
    Type: reflect.String,
    Max:  map_validator.SetTotal(255),
})
```

#### String with Regex and Custom Message
```go
SetRule("name", map_validator.Rules{
    Type:        reflect.String,
    Max:         map_validator.SetTotal(255),
    RegexString: constant.RegexExcludeSpecialCharSpace,
    CustomMsg: map_validator.CustomMsg{
        OnRegexString: common_utils.ToPointer("the name field should not contains special character and space"),
    },
})
```

#### String with Min and Max
```go
SetRule("password", map_validator.Rules{
    Type: reflect.String,
    Min:  map_validator.SetTotal(8),
    Max:  map_validator.SetTotal(64),
})
```

### 2. Integer Fields

#### Basic Integer
```go
SetRule("project_id", map_validator.Rules{
    Type: reflect.Int,
})
```

#### Integer with Range
```go
SetRule("port", map_validator.Rules{
    Type: reflect.Int,
    Min:  map_validator.SetTotal(1),
    Max:  map_validator.SetTotal(65535),
})
```

#### Integer64 for Timestamps
```go
SetRule("start_timestamp", map_validator.Rules{
    Type: reflect.Int64,
    Max:  map_validator.SetTotal(17225601611111),
})
```

### 3. Float Fields
```go
SetRule("limit_size", map_validator.Rules{
    Type: reflect.Float64,
    Min:  map_validator.SetTotal(1), // Min/Max are whole numbers (int64)
    Max:  map_validator.SetTotal(1024),
})
```

### 4. Boolean Fields
```go
SetRule("public", map_validator.Rules{
    Type: reflect.Bool,
})
```

### 5. UUID Fields
```go
SetRule("registry_id", map_validator.Rules{
    UUID: true,
})
```

### 6. Enum Fields

#### String Enum
```go
SetRule("billing_type", map_validator.Rules{
    Type: reflect.String,
    Enum: &map_validator.EnumField[any]{
        Items: []string{"PPU", "fixed", "Monthly"},
    },
})
```

#### Integer Enum
```go
SetRule("status", map_validator.Rules{
    Type: reflect.Int,
    Enum: &map_validator.EnumField[any]{
        Items: []int{0, 1, 2}, // 0: inactive, 1: active, 2: pending
    },
})
```

### 7. Optional Fields with Default Values
```go
SetRule("color", map_validator.Rules{
    Type:        reflect.String,
    Max:         map_validator.SetTotal(7),
    Null:        true,
    IfNull:      "#000000",
    RegexString: `^#([A-Fa-f0-9]{6}|[A-Fa-f0-9]{3})$`,
})
```

### 8. Conditional Required Fields
```go
SetRule("limit_size", map_validator.Rules{
    Type:      reflect.Float64,
    RequiredIf: []string{"enable_storage_limit"},
})
```

### 9. Field Validation Against Other Fields
```go
SetRule("new_password", map_validator.Rules{
    Type:   reflect.String,
    Min:    map_validator.SetTotal(8),
    Unique: []string{"old_password"}, // Must be different from old_password
})
```

### 10. IP Address Validation
```go
SetRule("ip_address", map_validator.Rules{
    Type:  reflect.String,
    IPV4:  true,
    Max:   map_validator.SetTotal(15),
})
```

### 11. Complex Field Combinations
```go
// Optional list of IP addresses (a single IP string is rejected)
SetRule("repo_type", map_validator.Rules{
    IPV4: true,        // Each item must be an IPv4 address
    List: map_validator.BuildListRoles(),  // The value must be a list
    Min:  map_validator.SetTotal(1),       // Minimum 1 item
    Null: true,        // Optional field
})
```

### 12. Timestamp with Specific Limits
```go
SetRule("occur_at", map_validator.Rules{
    Type: reflect.Int64,
    Max:  map_validator.SetTotal(17225601611111), // Upper bound in milliseconds (year 2515)
})
```

## Manipulators

### Single Field Manipulator
```go
SetManipulator("name", map_validator_utils.TrimValidation).
SetManipulator("description", map_validator_utils.TrimValidation)
```

### Multiple Fields Manipulator
```go
SetFieldsManipulator([]string{
    "name",
    "description",
    "purpose",
    "ip_address",
}, map_validator_utils.TrimValidation)
```

### Custom Manipulator Function
```go
// In pkg/map_validator_utils/utils.go
func TrimValidation(data interface{}) (result interface{}, err error) {
    strData, ok := data.(string)
    if !ok {
        return nil, errors.New("data is not string")
    }
    result = string_utils.CleanDashes(string_utils.TrimAndClean(strData))
    return
}
```

## Custom Messages

> **Note**: Custom messages are **optional**. If not provided, map_validator will use default error messages. Use custom messages for better user experience and clearer error descriptions.

### Basic Validation (Without Custom Messages)

```go
// ✅ VALID - Custom messages are optional
SetRule("name", map_validator.Rules{
    Type: reflect.String,
    Max:  map_validator.SetTotal(255),
})
// Will use default error message: "the field 'name' should have at most 255 characters"

SetRule("email", map_validator.Rules{
    Type:        reflect.String,
    RegexString: `^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`,
})
// Will use default error message: "the field 'email' is not valid regex"
```

### Using common_utils.ToPointer (Pattern from codebase)

**From registry.go - Real Example:**
```go
SetRule("name", map_validator.Rules{
    Type:        reflect.String,
    Max:         map_validator.SetTotal(255),
    RegexString: constant.RegexExcludeSpecialCharSpace,
    CustomMsg: map_validator.CustomMsg{
        OnRegexString: common_utils.ToPointer("the name field should not contains special character and space"),
    },
})
```

**More examples from actual code:**
```go
// From tag.go
SetRule("repo_pattern", map_validator.Rules{
    Type:        reflect.String,
    RegexString: constant.RegexExcludeSpecialCharSpace,
    CustomMsg: map_validator.CustomMsg{
        OnRegexString: common_utils.ToPointer("Repository pattern should not contains special character and space"),
    },
})

// From registryHandler.go
SetRule("color", map_validator.Rules{
    RegexString: `^#([A-Fa-f0-9]{6}|[A-Fa-f0-9]{3})$`,
    CustomMsg: map_validator.CustomMsg{
        OnRegexString: map_validator.SetMessage("Color field should be in hex format"),
    },
})
```

### Using map_validator.SetMessage
```go
CustomMsg: map_validator.CustomMsg{
    OnRegexString: map_validator.SetMessage("Color field should be in hex format"),
}
```

### Multiple Custom Messages
```go
CustomMsg: map_validator.CustomMsg{
    OnMin:         map_validator.SetMessage("Username must be at least 3 characters"),
    OnMax:         map_validator.SetMessage("Username cannot exceed 20 characters"),
    OnRegexString: map_validator.SetMessage("Username can only contain letters, numbers, and underscores"),
}
```

### Available Custom Message Types
```go
CustomMsg: map_validator.CustomMsg{
    OnTypeNotMatch:      map_validator.SetMessage("Field type is invalid"),         // When type mismatch
    OnMin:               map_validator.SetMessage("Value is too small"),            // When value < min
    OnMax:               map_validator.SetMessage("Value exceeds maximum"),         // When value > max
    OnRegexString:       map_validator.SetMessage("Format is invalid"),             // When regex fails
    OnEnumValueNotMatch: map_validator.SetMessage("Value not in allowed list"),     // When enum validation fails
    OnUnique:            map_validator.SetMessage("Field must be different from X"), // When Unique fails
}
```

Missing/null fields, `RequiredIf`, `RequiredWithout`, `Email`, `UUID` and IP checks have no custom message: they always return the default one.

### Best Practices for Custom Messages

#### 1. **Use common_utils.ToPointer for consistency** (Recommended in this codebase)
```go
// ✅ PREFERRED - Consistent with project patterns
CustomMsg: map_validator.CustomMsg{
    OnRegexString: common_utils.ToPointer("the name field should not contains special character and space"),
}

// ✅ ALSO OK - Using SetMessage
CustomMsg: map_validator.CustomMsg{
    OnRegexString: map_validator.SetMessage("Color field should be in hex format"),
}
```

#### 2. **Write User-Friendly Messages**
```go
// ❌ BAD - Technical jargon
OnRegexString: map_validator.SetMessage("Regex validation failed")

// ✅ GOOD - User understands
OnRegexString: map_validator.SetMessage("Name can only contain letters and numbers")
```

#### 3. **Be Specific About Requirements**
```go
// ❌ VAGUE
OnMin: map_validator.SetMessage("Invalid value")

// ✅ SPECIFIC
OnMin: map_validator.SetMessage("Password must be at least 8 characters long")
OnMax: map_validator.SetMessage("Username cannot exceed 20 characters")
```

#### 4. **Consistent Message Format**
```go
// Use consistent format across your project
OnRegexString: common_utils.ToPointer("the [field] field should not contains special character")
OnRegexString: common_utils.ToPointer("Repository pattern should not contains special character and space")
```

### When to Use Custom Messages

#### ✅ **Use Custom Messages When:**
- **User-facing fields** - Help users understand what went wrong
- **Complex validation** - Regex patterns need explanation
- **Business requirements** - Specific rules that need clarity
- **Consistency** - Maintain consistent error format across API

```go
// Example: User registration form
SetRule("password", map_validator.Rules{
    Type: reflect.String,
    Min:  map_validator.SetTotal(8),
    Max:  map_validator.SetTotal(64),
    RegexString: `^[A-Za-z\d@$!%*?&]+$`, // Go regexp has no lookahead such as (?=...)
    CustomMsg: map_validator.CustomMsg{
        OnMin:         map_validator.SetMessage("Password must be at least 8 characters"),
        OnRegexString: map_validator.SetMessage("Password can only contain letters, numbers, and @$!%*?&"),
    },
})
```

#### ✅ **Skip Custom Messages When:**
- **Internal APIs** - Technical audience understands default errors
- **Simple validation** - Obvious requirements (email format, etc.)
- **Prototype/MVP** - Quick development, can add later
- **Standard CRUD** - Basic operations don't need special messages

```go
// Example: Internal admin operation
SetRule("internal_id", map_validator.Rules{
    Type: reflect.String,
    Max:  map_validator.SetTotal(50),
    // No CustomMsg - default message is fine for internal use
})
```

## Complex Validations

### 1. Nested Object Validation
```go
SetRule("metadata", map_validator.Rules{
    Type: reflect.String,
    Object: map_validator.BuildRoles().
        SetRule("labels", map_validator.Rules{
            Type: reflect.String,
            Max:  map_validator.SetTotal(500),
            Null: true,
        }).
        SetRule("annotations", map_validator.Rules{
            Type: reflect.String,
            Max:  map_validator.SetTotal(1000),
            Null: true,
        }),
})
```

### 2. Webhook Event Validation (Complex Nested)
```go
SetRule("event_data", map_validator.Rules{
    Type: reflect.String,
    Object: map_validator.BuildRoles().
        SetRule("push_data", map_validator.Rules{
            Object: map_validator.BuildRoles().
                SetRule("ref", map_validator.Rules{
                    Type: reflect.String,
                    Max:  map_validator.SetTotal(255),
                }).
                SetRule("ref_type", map_validator.Rules{
                    Type: reflect.String,
                    Max:  map_validator.SetTotal(50),
                }).
                SetRule("ref_full_name", map_validator.Rules{
                    Type: reflect.String,
                    Max:  map_validator.SetTotal(512),
                }),
        }).
        SetRule("repository", map_validator.Rules{
            Object: map_validator.BuildRoles().
                SetRule("name", map_validator.Rules{
                    Type: reflect.String,
                    Max:  map_validator.SetTotal(255),
                }).
                SetRule("full_name", map_validator.Rules{
                    Type: reflect.String,
                    Max:  map_validator.SetTotal(512),
                }).
                SetRule("date_created", map_validator.Rules{
                    Type: reflect.Int64,
                    Null: true,
                }),
        }),
})
```

### 3. List Validation
```go
SetRule("tags", map_validator.Rules{
    Type: reflect.String,
    ListObject: map_validator.BuildRoles().
        SetRule("name", map_validator.Rules{
            Type: reflect.String,
            Max:  map_validator.SetTotal(128),
        }).
        SetRule("digest", map_validator.Rules{
            Type: reflect.String,
            Max:  map_validator.SetTotal(128),
        }),
})
```

### 4. Array of Strings with Enum
```go
SetRule("allowed_operations", map_validator.List(
    map_validator.StrEnum("read", "write", "delete", "admin"),
))
```

## Settings

### Strict Mode
```go
SetSetting(*map_validator.BuildSetting().MakeStrict())
// atau
SetSetting(map_validator.Setting{Strict: true})
```

Strict mode rejects undeclared keys with `'<key>' is not allowed key`. It applies to `Load`, `LoadJsonHttp`, and (since v0.0.50) `LoadFormHttp`. It covers one level only: a nested `Object` or `ListObject` needs its own `SetSetting`, otherwise its undeclared keys are dropped silently.

For forms, every undeclared key in the request body is rejected, including file parts and empty values. URL query keys such as `utm_source` are ignored unless a rule declares them; a declared key is read from the URL only when the body lacks it. When generating strict form rules, declare everything the form sends:

```go
rules := map_validator.BuildRoles().
    SetRule("name", map_validator.Str().WithMax(100)).
    SetRule("csrf_token", map_validator.Any().Nullable()).
    SetRule("action", map_validator.StrEnum("save", "publish").Nullable()). // <button name="action" value="save">
    SetRule("avatar", map_validator.File().Nullable()).                     // optional file input
    SetSetting(map_validator.Setting{Strict: true}).
    Done()
```

### Complete Example with Settings
```go
roles := map_validator.BuildRoles().
    SetRule("name", map_validator.Rules{Type: reflect.String}).
    SetRule("public", map_validator.Rules{Type: reflect.Bool}).
    SetSetting(*map_validator.BuildSetting().MakeStrict())

jsonDataRoles := map_validator.NewValidateBuilder().SetRules(roles)
```

## Error Handling

### Basic Error Handling
```go
jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{
        Message: err.Error(),
    })
    return
}

jsonData, err := jsonDataValidate.RunValidate()
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{
        Message: err.Error(),
    })
    return
}
```

### Advanced Error Handling with Context
```go
jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)
if err != nil {
    // Log error for debugging
    log.Errorf("Validation error: %v", err)

    // Return user-friendly message
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{
        Message: "Invalid request format",
    })
    return
}

jsonData, err := jsonDataValidate.RunValidate()
if err != nil {
    // Log validation failure
    log.Warnf("Field validation failed: %v", err)

    // Return specific error
    c.JSON(http.StatusUnprocessableEntity, gin_utils.MessageResponse{
        Message: err.Error(),
    })
    return
}
```

### Error Handling with Rate Limiting (Login Example)
```go
validate, err := jsonDataValidate.RunValidate()
if err != nil {
    // Handle failed login attempt tracking
    key := fmt.Sprintf(constant.CacheKeyLoginFailedAttempt, email)
    attempt, _ := h.cacheService.Get(key)

    var num int
    if attempt != "" {
        num, _ = strconv.Atoi(attempt)
    }

    // Increment counter
    str := "1"
    if attempt != "" {
        str = strconv.Itoa(num + 1)
        h.cacheService.Del(key)
        h.cacheService.Set(key, str, time.Duration(failedWaitTimeMinutes)*time.Minute)
    } else {
        h.cacheService.Set(key, "1", time.Duration(failedWaitTimeMinutes)*time.Minute)
    }

    // Determine response code based on attempts
    statusCode := http.StatusBadRequest
    if num >= 2 {
        statusCode = http.StatusTooManyRequests
    }

    c.JSON(statusCode, gin_utils.MessageResponse{
        Message: fmt.Sprintf("%s: Show password attempt : %s of 3", err.Error(), str),
    })
    return
}
```

## Complete Real-World Examples

### Example 0: Preferred modern style (ValidateJSON + short constructors)

```go
type CreateRegistryRequest struct {
    Name        string `json:"name"`
    Description string `json:"description"`
    Purpose     string `json:"purpose"`
    Public      bool   `json:"public"`
    AgreeSA     bool   `json:"agreeSA"`
    AgreeSoW    bool   `json:"agreeSoW"`
    IPAddress   string `json:"ip_address"`
}

// Rules bisa package-level (reusable) atau inline — pilih per kebutuhan.
var createRegistryRules = map_validator.BuildRoles().
    SetRule("name", map_validator.Str().WithMax(255).Regex(constant.RegexExcludeSpecialCharSpace).
        WithMsg(map_validator.CustomMsg{
            OnRegexString: map_validator.SetMessage("the name field should not contains special character and space"),
        })).
    SetRule("description", map_validator.Str().WithMax(1000).Nullable()).
    SetRule("purpose", map_validator.Str().WithMax(255)).
    SetRule("public", map_validator.Bool()).
    SetRule("agreeSA", map_validator.Bool()).
    SetRule("agreeSoW", map_validator.Bool()).
    SetRule("ip_address", map_validator.IPv4().WithMax(15)).
    SetManipulator("name", map_validator_utils.TrimValidation).
    SetManipulator("description", map_validator_utils.TrimValidation).
    SetManipulator("purpose", map_validator_utils.TrimValidation).
    SetManipulator("ip_address", map_validator_utils.TrimValidation).
    Done()

func (h *restHandler) CreateRegistry(c *gin.Context) {
    req, err := map_validator.ValidateJSON[CreateRegistryRequest](c.Request, createRegistryRules)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
        return
    }
    // ... business logic pakai req
}
```

Bandingkan dengan Example 1 di bawah yang memakai pipeline 5-langkah dan struct literal `Rules{...}`. Keduanya valid; gaya di atas lebih ringkas untuk kasus "validate-and-bind biasa".

### Example 1: Create Registry Request
```go
// Build validation rules
roles := map_validator.BuildRoles().
    SetRule("name", map_validator.Rules{
        Type:        reflect.String,
        Max:         map_validator.SetTotal(255),
        RegexString: constant.RegexExcludeSpecialCharSpace,
        CustomMsg: map_validator.CustomMsg{
            OnRegexString: common_utils.ToPointer("the name field should not contains special character and space"),
        },
    }).
    SetRule("description", map_validator.Rules{
        Type: reflect.String,
        Max:  map_validator.SetTotal(1000),
        Null: true,
    }).
    SetRule("purpose", map_validator.Rules{
        Type: reflect.String,
        Max:  map_validator.SetTotal(255),
    }).
    SetRule("public", map_validator.Rules{
        Type: reflect.Bool,
    }).
    SetRule("agreeSA", map_validator.Rules{
        Type: reflect.Bool,
    }).
    SetRule("agreeSoW", map_validator.Rules{
        Type: reflect.Bool,
    }).
    SetRule("ip_address", map_validator.Rules{
        Type:  reflect.String,
        IPV4:  true,
        Max:   map_validator.SetTotal(15),
    })

// Apply manipulators
roles.
    SetManipulator("description", map_validator_utils.TrimValidation).
    SetManipulator("name", map_validator_utils.TrimValidation).
    SetManipulator("purpose", map_validator_utils.TrimValidation).
    SetManipulator("ip_address", map_validator_utils.TrimValidation)

// Create and run validator
jsonDataRoles := map_validator.NewValidateBuilder().SetRules(roles)
jsonDataValidate, err := jsonDataRoles.LoadJsonHttp(c.Request)
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
    return
}

jsonData, err := jsonDataValidate.RunValidate()
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
    return
}

// Bind to struct
var request registry_controller.CreateRegistry
jsonData.Bind(&request)
```

### Example 2: Update User with Conditional Fields
```go
roles := map_validator.BuildRoles().
    SetRule("id", map_validator.Rules{
        Type: reflect.Int,
    }).
    SetRule("full_name", map_validator.Rules{
        Type:        reflect.String,
        Max:         map_validator.SetTotal(100),
        Null:        true,
        RegexString: constant.RegexExcludeSpecialChar,
    }).
    SetRule("email", map_validator.Rules{
        Type:        reflect.String,
        Max:         map_validator.SetTotal(255),
        RegexString: constant.RegexEmail,
        Null:        true,
    }).
    SetRule("role", map_validator.Rules{
        Type: reflect.String,
        Null: true,
        Enum: &map_validator.EnumField[any]{
            Items: []string{"ProjectAdmin", "Developer", "Guest", "Maintainer"},
        },
    }).
    SetRule("password", map_validator.Rules{
        Type: reflect.String,
        Min:  map_validator.SetTotal(8),
        Max:  map_validator.SetTotal(64),
        Null: true,
        RequiredIf: []string{"confirm_password"},
        Unique: []string{"old_password"},
    }).
    SetRule("old_password", map_validator.Rules{ // Unique only compares fields that have a rule
        Type: reflect.String,
        Null: true,
    })

// Apply manipulator for string fields
roles.SetFieldsManipulator([]string{
    "full_name",
    "email",
}, map_validator_utils.TrimValidation)
```

### Example 3: Webhook Event Configuration
```go
roles := map_validator.BuildRoles().
    SetRule("name", map_validator.Rules{
        Type:        reflect.String,
        Max:         map_validator.SetTotal(255),
        RegexString: constant.RegexExcludeSpecialCharSpace,
        CustomMsg: map_validator.CustomMsg{
            OnRegexString: common_utils.ToPointer("Webhook name should not contains special character"),
        },
    }).
    SetRule("description", map_validator.Rules{
        Type: reflect.String,
        Max:  map_validator.SetTotal(1000),
        Null: true,
    }).
    SetRule("url", map_validator.Rules{
        Type:        reflect.String,
        Max:         map_validator.SetTotal(2048),
        RegexString: constant.RegexURL,
        CustomMsg: map_validator.CustomMsg{
            OnRegexString: common_utils.ToPointer("Invalid URL format"),
        },
    }).
    SetRule("secret_token", map_validator.Rules{
        Type: reflect.String,
        Min:  map_validator.SetTotal(16),
        Max:  map_validator.SetTotal(256),
        Null: true,
    }).
    SetRule("project_id", map_validator.Rules{
        UUID: true,
    }).
    SetRule("enabled_events", map_validator.List(
        map_validator.StrEnum("push", "pull_request", "release", "tag", "delete"),
    )).
    SetRule("config", map_validator.Rules{
        Type: reflect.String,
        Object: map_validator.BuildRoles().
            SetRule("retry_count", map_validator.Rules{
                Type: reflect.Int,
                Min:  map_validator.SetTotal(0),
                Max:  map_validator.SetTotal(5),
                Null: true,
                IfNull: 3,
            }).
            SetRule("timeout", map_validator.Rules{
                Type: reflect.Int,
                Min:  map_validator.SetTotal(5),
                Max:  map_validator.SetTotal(300),
                Null: true,
                IfNull: 30,
            }).
            SetRule("content_type", map_validator.Rules{
                Type: reflect.String,
                Enum: &map_validator.EnumField[any]{
                    Items: []string{"json", "form"},
                },
                Null: true,
                IfNull: "json",
            }),
    }).
    SetSetting(*map_validator.BuildSetting().MakeStrict())

// Apply manipulators
roles.
    SetManipulator("name", map_validator_utils.TrimValidation).
    SetManipulator("description", map_validator_utils.TrimValidation).
    SetManipulator("url", map_validator_utils.TrimValidation)
```

## Best Practices

1. **Always use TrimValidation** for string inputs to clean data
2. **Provide clear error messages** for regex validations
3. **Use enums** for fields with limited possible values
4. **Set appropriate max lengths** for all string fields
5. **Use UUID validation** for ID fields
6. **Handle errors consistently** across all endpoints
7. **Use strict mode** when you want to reject unknown fields. For forms, declare CSRF tokens and named submit buttons too
8. **Validate nested objects** for complex data structures
9. **Use conditional requirements** for optional but dependent fields
10. **Log validation errors** for debugging purposes

## ⚠️ PERFORMANCE & SECURITY WARNINGS

### Performance Considerations

#### ❌ AVOID - Heavy Operations in Validation
```go
// Don't do expensive operations
SetRule("email", map_validator.Rules{
    Type: reflect.String,
    // ❌ WRONG - No database checks, no external API calls
})
```

#### ⚠️ COMPLEX NESTED VALIDATIONS
```go
// This pattern exists but has performance impact
SetRule("event_data", map_validator.Rules{
    Object: map_validator.BuildRoles().
        SetRule("resources", map_validator.Rules{
            ListObject: map_validator.BuildRoles().
                SetRule("scan_overview", map_validator.Rules{
                    Object: map_validator.BuildRoles().
                        SetRule("summary", map_validator.Rules{
                            Object: map_validator.BuildRoles(), // 5+ levels deep!
                        }),
                }),
        }),
})
```

#### ✅ PERFORMANCE TIPS
1. Keep validation shallow (max 3 levels)
2. Use regex for simple pattern matching
3. Avoid expensive string operations on long texts
4. Use appropriate Max limits to prevent DoS

### Security Best Practices

#### ✅ INPUT SANITIZATION
```go
// Always sanitize strings
SetFieldsManipulator([]string{"name", "description"}, map_validator_utils.TrimValidation)

// Use regex to prevent injection
SetRule("field", map_validator.Rules{
    RegexString: constant.RegexExcludeSpecialChar,
})
```

#### ✅ ENUM VALIDATION FOR SECURITY
```go
// Prevent unauthorized values
SetRule("role", map_validator.Rules{
    Enum: &map_validator.EnumField[any]{
        Items: []string{"ProjectAdmin", "Developer", "Guest"},
    },
})
```

#### ✅ UUID VALIDATION
```go
// Prevent ID injection
SetRule("project_id", map_validator.Rules{UUID: true})
```

#### ❌ SECURITY ANTI-PATTERNS
```go
// Don't validate passwords beyond format
SetRule("password", map_validator.Rules{
    Type: reflect.String,
    Min:  map_validator.SetTotal(8), // OK
    // ❌ DON'T check password strength here - do it in service layer
})
```

### Additional Rules for AI/LLM

### 7. **PERFORMANCE CONSIDERATIONS**
```go
// ✅ GOOD - Validation is lightweight and fast
SetRule("name", map_validator.Rules{
    Type: reflect.String,
    Max:  map_validator.SetTotal(255),
})

// ❌ AVOID - Don't do expensive operations in validation
SetRule("email", map_validator.Rules{
    Type: reflect.String,
    // Don't check database here!
})
```

### 8. **ERROR RESPONSE CONSISTENCY**
```go
// ✅ ALWAYS use this pattern for error responses
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{
        Message: err.Error(), // Direct error message
    })
    return
}

// ❌ DON'T wrap or modify error messages
if err != nil {
    c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{
        Message: "Validation failed: " + err.Error(), // Don't add prefixes
    })
    return
}
```

### 9. **VALIDATION RULES LOCALITY**
```go
// ✅ CORRECT - All validation rules in one place
func (h *restHandler) CreateUser(c *gin.Context) {
    roles := map_validator.BuildRoles().
        SetRule("email", emailRules).
        SetRule("password", passwordRules).
        SetRule("name", nameRules)

    // Don't split validation logic across multiple functions
}
```

### 10. **TYPE SAFETY**
```go
// ✅ Use specific types
SetRule("age", map_validator.Rules{
    Type: reflect.Int,  // Not reflect.String
})

// ✅ Convert after validation
age := int(jsonData.GetData()["age"].(float64))
```

## 🚨 ANTI-PATTERNS TO AVOID

### 1. **Architecture Violations**
```go
// ❌ WRONG - Don't use in service layer
func (s *service) CreateLabel(data Data) error {
    // Validation should be in controller layer
    return nil
}

// ❌ WRONG - Don't use in repository layer
func (r *repository) Save(data Data) error {
    // Validation should be in controller layer
    return nil
}

// ✅ CORRECT - In any controller layer
func (h *anyHandler) CreateLabel(c *gin.Context) {
    // Validation here in controller layer
}

// ✅ CORRECT - In REST view layer (if exists)
func (h *restRegistry) CreateLabel(c *gin.Context) {
    // Validation here in controller layer
}
```

### 2. **Inconsistent Error Handling**
```go
// ❌ WRONG - Different response formats
c.JSON(http.StatusBadRequest, gin.H{"status": "error", "msg": err.Error()})
c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})

// ✅ CORRECT - Consistent format
c.JSON(http.StatusBadRequest, gin_utils.MessageResponse{Message: err.Error()})
```

### 3. **Magic Numbers Without Context**
```go
// ❌ WRONG - Unclear magic numbers
SetRule("timestamp", map_validator.Rules{
    Type: reflect.Int64,
    Max:  map_validator.SetTotal(17225601611111), // What is this?
})

// ✅ BETTER - Add comments for clarity
SetRule("timestamp", map_validator.Rules{
    Type: reflect.Int64,
    Max:  map_validator.SetTotal(17225601611111), // Upper bound in milliseconds (year 2515)
})
```

### 4. **Overly Complex Validations**
```go
// ❌ AVOID - 5+ levels of nesting
SetRule("event_data", map_validator.Rules{
    Object: map_validator.BuildRoles().
        SetRule("level1", map_validator.Rules{
            Object: map_validator.BuildRoles().
                SetRule("level2", map_validator.Rules{
                    Object: map_validator.BuildRoles().
                        SetRule("level3", map_validator.Rules{
                            Object: map_validator.BuildRoles(), // Too deep!
                        }),
                }),
        }),
})
```

### 5. **Inconsistent TrimValidation Usage**
```go
// ❌ INCONSISTENT - Some fields trimmed, others not
SetManipulator("name", map_validator_utils.TrimValidation)
// Missing TrimValidation for "description"

// ✅ CONSISTENT - Apply to all string fields
SetFieldsManipulator([]string{
    "name", "description", "purpose", "notes",
}, map_validator_utils.TrimValidation)
```

### 6. **Business Logic in Validation**
```go
// ❌ WRONG - Checking business rules
SetRule("email", map_validator.Rules{
    Type: reflect.String,
    // Don't check if email exists in database here!
})

// ✅ CORRECT - Only format validation
SetRule("email", map_validator.Rules{
    RegexString: constant.RegexEmail,
})
// Business check in service layer
if exists {
    return errors.New("email already exists")
}
```

## SUMMARY OF RULES

### Architectural Rules
1. **Scope**: Only in controller layer for HTTP requests
2. **Purpose**: Input sanitization and format checking
3. **Sharing rules**: Safe to share as package-level vars across handlers and goroutines (pasca fix state mutable). Inline tetap valid — pilih berdasarkan reuse.
4. **No business logic**: Keep it simple and fast
5. **Architecture**: Clear separation between validation and business logic

### Implementation Rules
6. **Consistent errors**: Direct error messages, no wrapping
7. **Performance**: Lightweight operations only
8. **Security**: Sanitize inputs, validate enums, use UUID for IDs
9. **Consistency**: Same patterns across all endpoints
10. **Simplicity**: Avoid overly complex nested validations (max 3 levels recommended)

### Advanced Features Usage
11. **RequiredIf**: For conditional field requirements
12. **IfNull**: For default values on optional fields
13. **Unique**: For field-to-field comparisons
14. **IPV4**: For IP address validation
15. **List/ListObject**: For array validation
16. **Multiple CustomMsg**: For different error types

### Data Access Patterns
17. **Bind Method**: Use for complex requests (recommended)
18. **GetData Method**: Use for simple cases or direct field access
19. **Type Assertions**: Always assert to correct types
20. **Optional Fields**: Check for nil before accessing
21. **Bind Error Handling**: Always handle Bind method errors properly
22. **Log Bind Errors**: Log bind errors for debugging but return generic message to client

## Common Constants Used

```go
// Example regex constants (check constant/ package for actual values)
constant.RegexExcludeSpecialChar   // Excludes special characters
constant.RegexExcludeSpecialCharSpace  // Excludes special chars and spaces
constant.RegexEmail               // Email validation
constant.RegexURL                 // URL validation
```