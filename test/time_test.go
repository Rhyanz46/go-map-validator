package test

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

func timeRun(rules mv.RulesWrapper, data map[string]interface{}) (*mv.ExtraOperationData, error) {
	op, err := mv.NewValidateBuilder().SetRules(rules).Load(data)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func timeRunJSON(rules mv.RulesWrapper, body string) (*mv.ExtraOperationData, error) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	op, err := mv.NewValidateBuilder().SetRules(rules).LoadJsonHttp(req)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func timeRunForm(rules mv.RulesWrapper, form url.Values) (*mv.ExtraOperationData, error) {
	req := v50Urlencoded(http.MethodPost, "/", form.Encode())
	op, err := mv.NewValidateBuilder().SetRules(rules).LoadFormHttp(req)
	if err != nil {
		return nil, err
	}
	return op.RunValidate()
}

func timeRule(rule mv.Rules) mv.RulesWrapper {
	return mv.BuildRoles().SetRule("t", rule).Done()
}

func wantTime(t *testing.T, got interface{}, want time.Time) {
	t.Helper()
	// DeepEqual also checks the location: results are always in UTC
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected %#v, got %#v", want, got)
	}
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q, got nil", want)
	}
	if err.Error() != want {
		t.Fatalf("expected error %q, got %q", want, err.Error())
	}
}

const (
	dateErr     = "the field 't' should be a YYYY-MM-DD date"
	dateTimeErr = "the field 't' should be an RFC3339 date-time"
	unixErr     = "the field 't' should be a Unix time in whole seconds"
)

var wib = time.FixedZone("WIB", 7*60*60)

func TestTimeValidJSON(t *testing.T) {
	cases := []struct {
		name string
		rule mv.Rules
		json string
		want time.Time
	}{
		{"date", mv.Date(), `"2026-01-02"`, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"leap day", mv.Date(), `"2024-02-29"`, time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"datetime Z", mv.DateTime(), `"2026-01-02T03:04:05Z"`, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{"datetime offset", mv.DateTime(), `"2026-01-02T03:04:05.123456789+07:00"`, time.Date(2026, 1, 1, 20, 4, 5, 123456789, time.UTC)},
		{"unix", mv.UnixTime(), `1767312000`, time.Unix(1767312000, 0).UTC()},
		{"unix exponent", mv.UnixTime(), `1.767312e9`, time.Unix(1767312000, 0).UTC()},
		{"unix zero", mv.UnixTime(), `0`, time.Unix(0, 0).UTC()},
		{"unix negative", mv.UnixTime(), `-86400`, time.Unix(-86400, 0).UTC()},
		{"unix last", mv.UnixTime(), `253402300799`, time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)},
		{"unix first", mv.UnixTime(), `-62167219200`, time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"several flags, date", mv.Rules{Date: true, UnixTime: true}, `"2026-01-02"`, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"several flags, unix", mv.Rules{Date: true, UnixTime: true}, `1767312000`, time.Unix(1767312000, 0).UTC()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			extra, err := timeRunJSON(timeRule(tc.rule), `{"t":`+tc.json+`}`)
			if err != nil {
				t.Fatal(err)
			}
			wantTime(t, extra.GetData()["t"], tc.want)

			var dst struct {
				T time.Time `json:"t"`
			}
			if err = extra.Bind(&dst); err != nil {
				t.Fatal(err)
			}
			wantTime(t, dst.T, tc.want)
			var ptr struct {
				T *time.Time `json:"t"`
			}
			if err = extra.Bind(&ptr); err != nil {
				t.Fatal(err)
			}
			wantTime(t, *ptr.T, tc.want)
		})
	}
}

func TestTimeInvalidJSON(t *testing.T) {
	cases := []struct {
		rule mv.Rules
		json []string
		want string
	}{
		{mv.Date(), []string{
			`"2026-02-30"`, `"2025-02-29"`, `"2026-1-2"`, `"2026-01-02 "`, `" 2026-01-02"`, `"2026/01/02"`,
			`"20260102"`, `"02-01-2026"`, `"+026-01-02"`, `"2026-01-02T00:00:00Z"`, `"2026-13-01"`, `"2026-00-10"`,
			`"10000-01-01"`, `""`, `"\u0662026-01-02"`, `1767312000`, `true`, `[]`, `{}`, `["2026-01-02"]`,
		}, dateErr},
		{mv.DateTime(), []string{
			`"2026-01-02T03:04:05"`, `"2026-01-02 03:04:05Z"`, `"2026-01-02"`, `"2026-01-02T3:04:05Z"`,
			`"2026-01-02T03:04:05,5Z"`, `"2026-01-02T03:04:05.Z"`, `"2026-01-02T03:04:05+0700"`,
			`"2026-01-02T03:04:05+24:00"`, `"2026-01-02T03:04:05+07:60"`, `"2026-01-02T24:00:00Z"`,
			`"2026-02-30T00:00:00Z"`, `"2026-01-02t03:04:05z"`, `"2026-01-02T03:04:05Z\n"`,
			// valid text, but the UTC year is outside 0-9999
			`"9999-12-31T23:59:59-07:00"`, `"0000-01-01T00:00:00+07:00"`,
			`""`, `1767312000`, `false`, `{}`,
		}, dateTimeErr},
		{mv.UnixTime(), []string{
			`"1767312000"`, `1767312000.5`, `0.1`, `1767312000000`, `253402300800`, `-62167219201`,
			`9223372036854775807`, `-9223372036854775808`, `9223372036854775808`, `1e300`, `-1e300`, `1e999`,
			`"2026-01-02"`, `true`, `[]`, `{}`,
		}, unixErr},
		{mv.Rules{Date: true, UnixTime: true}, []string{`"x"`, `1.5`, `"2026-01-02T00:00:00Z"`},
			"the field 't' should be a YYYY-MM-DD date or a Unix time in whole seconds"},
	}
	for _, tc := range cases {
		for _, body := range tc.json {
			t.Run(body, func(t *testing.T) {
				_, err := timeRunJSON(timeRule(tc.rule), `{"t":`+body+`}`)
				wantErr(t, err, tc.want)
			})
		}
	}
}

func TestTimeGoMap(t *testing.T) {
	type seconds int64
	sec := time.Unix(1767312000, 0).UTC()
	local := time.Date(2026, 1, 2, 3, 4, 5, 6, wib)
	valid := []struct {
		rule mv.Rules
		in   interface{}
		want time.Time
	}{
		{mv.UnixTime(), 1767312000, sec},
		{mv.UnixTime(), int64(1767312000), sec},
		{mv.UnixTime(), uint32(1767312000), sec},
		{mv.UnixTime(), uint64(1767312000), sec},
		{mv.UnixTime(), float64(1767312000), sec},
		{mv.UnixTime(), seconds(1767312000), sec},
		{mv.UnixTime(), local, time.Date(2026, 1, 1, 20, 4, 5, 0, time.UTC)},
		{mv.DateTime(), local, time.Date(2026, 1, 1, 20, 4, 5, 6, time.UTC)},
		// keeps the calendar day of the value, not the UTC day
		{mv.Date(), local, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
		{mv.Rules{Date: true, DateTime: true}, local, time.Date(2026, 1, 1, 20, 4, 5, 6, time.UTC)},
	}
	for _, tc := range valid {
		extra, err := timeRun(timeRule(tc.rule), map[string]interface{}{"t": tc.in})
		if err != nil {
			t.Fatalf("%v (%T): %v", tc.in, tc.in, err)
		}
		wantTime(t, extra.GetData()["t"], tc.want)
	}

	tooLate := time.Date(9999, 12, 31, 23, 0, 0, 0, time.FixedZone("", -7*60*60))
	invalid := []struct {
		rule mv.Rules
		in   interface{}
		want string
	}{
		{mv.UnixTime(), math.NaN(), unixErr},
		{mv.UnixTime(), math.Inf(1), unixErr},
		{mv.UnixTime(), math.Inf(-1), unixErr},
		{mv.UnixTime(), float32(0.5), unixErr},
		{mv.UnixTime(), uint64(math.MaxUint64), unixErr},
		{mv.UnixTime(), int64(math.MinInt64), unixErr},
		{mv.UnixTime(), "1767312000", unixErr},
		{mv.UnixTime(), tooLate, unixErr},
		{mv.DateTime(), tooLate, dateTimeErr},
		{mv.DateTime(), time.Date(12000, 1, 1, 0, 0, 0, 0, time.UTC), dateTimeErr},
		{mv.Date(), time.Date(-5, 1, 1, 0, 0, 0, 0, time.UTC), dateErr},
		{mv.Date(), struct{}{}, dateErr},
	}
	for _, tc := range invalid {
		_, err := timeRun(timeRule(tc.rule), map[string]interface{}{"t": tc.in})
		wantErr(t, err, tc.want)
	}
}

func TestTimeForm(t *testing.T) {
	rules := mv.BuildRoles().
		SetRule("day", mv.Date()).
		SetRule("at", mv.UnixTime()).
		SetRule("end", mv.DateTime().Nullable()).
		SetRule("start", mv.DateTime()).
		Done()
	form := url.Values{"day": {"2026-01-02"}, "at": {"1767312000"}, "start": {"2026-01-02T03:04:05+07:00"}, "end": {""}}
	type event struct {
		Day   time.Time  `json:"day"`
		At    *time.Time `json:"at"`
		Start time.Time  `json:"start"`
		End   *time.Time `json:"end"`
	}
	extra, err := timeRunForm(rules, form)
	if err != nil {
		t.Fatal(err)
	}
	var got event
	if err = extra.Bind(&got); err != nil {
		t.Fatal(err)
	}
	wantTime(t, got.Day, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	wantTime(t, *got.At, time.Unix(1767312000, 0).UTC())
	wantTime(t, got.Start, time.Date(2026, 1, 1, 20, 4, 5, 0, time.UTC))
	if got.End != nil {
		t.Fatalf("expected nil end, got %v", got.End)
	}

	for _, bad := range []string{"1767312000.5", "1.7e9", "NaN", "Inf", "1767312000000", "99999999999999999999", "0x10", "abc", " 1"} {
		_, err = timeRunForm(timeRule(mv.UnixTime()), url.Values{"t": {bad}})
		wantErr(t, err, unixErr)
	}
	_, err = timeRunForm(timeRule(mv.Date()), url.Values{"t": {"02/01/2026"}})
	wantErr(t, err, dateErr)

	req := v50Urlencoded(http.MethodPost, "/", "t=2026-01-02")
	if _, err = mv.NewValidateBuilder().SetRules(timeRule(mv.List(mv.Date()))).LoadFormHttp(req); err != mv.ErrUnsupportType {
		t.Fatalf("expected ErrUnsupportType, got %v", err)
	}
}

func TestTimeNullableAndDefault(t *testing.T) {
	want := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	type dst struct {
		T *time.Time `json:"t"`
	}
	runners := map[string]func(mv.RulesWrapper) (*mv.ExtraOperationData, error){
		"map":  func(r mv.RulesWrapper) (*mv.ExtraOperationData, error) { return timeRun(r, nil) },
		"json": func(r mv.RulesWrapper) (*mv.ExtraOperationData, error) { return timeRunJSON(r, `{"t":null}`) },
		"form": func(r mv.RulesWrapper) (*mv.ExtraOperationData, error) { return timeRunForm(r, url.Values{}) },
	}
	for name, run := range runners {
		t.Run(name, func(t *testing.T) {
			_, err := run(timeRule(mv.Date()))
			wantErr(t, err, "we need 't' field")

			extra, err := run(timeRule(mv.Date().Nullable()))
			if err != nil {
				t.Fatal(err)
			}
			var got dst
			if err = extra.Bind(&got); err != nil || got.T != nil {
				t.Fatalf("expected nil, got %v (%v)", got.T, err)
			}

			for _, rule := range []mv.Rules{
				mv.Date().Default("2026-01-02"),
				mv.Date().Default(time.Date(2026, 1, 2, 5, 0, 0, 0, wib)),
				mv.DateTime().Default("2026-01-02T07:00:00+07:00"),
				mv.DateTime().Default(time.Date(2026, 1, 2, 7, 0, 0, 0, wib)),
				mv.UnixTime().Default(want.Unix()),
			} {
				extra, err = run(timeRule(rule))
				if err != nil {
					t.Fatal(err)
				}
				wantTime(t, extra.GetData()["t"], want)
				if err = extra.Bind(&got); err != nil {
					t.Fatal(err)
				}
				wantTime(t, *got.T, want)
			}

			_, err = run(timeRule(mv.Date().Default("tomorrow")))
			wantErr(t, err, dateErr)
			_, err = run(timeRule(mv.Date().Default("2026-01-02").WithMinTime(want.AddDate(0, 0, 1))))
			wantErr(t, err, "the field 't' should be 2026-01-03 or later")
		})
	}
}

func TestTimeLimits(t *testing.T) {
	min := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	max := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		rule mv.Rules
		json string
		want string
	}{
		{mv.Date().WithMinTime(min).WithMaxTime(max), `"2026-01-02"`, ""},
		{mv.Date().WithMinTime(min).WithMaxTime(max), `"2026-01-04"`, ""},
		{mv.Date().WithMinTime(min).WithMaxTime(max), `"2026-01-01"`, "the field 't' should be 2026-01-02 or later"},
		{mv.Date().WithMinTime(min).WithMaxTime(max), `"2026-01-05"`, "the field 't' should be 2026-01-04 or earlier"},
		// a Date limit is a calendar day too: its clock and zone do not matter
		{mv.Date().WithMinTime(time.Date(2026, 1, 2, 15, 0, 0, 0, wib)), `"2026-01-02"`, ""},
		{mv.Date().WithMinTime(time.Date(2026, 1, 2, 0, 0, 0, 0, wib)), `"2026-01-01"`, "the field 't' should be 2026-01-02 or later"},
		{mv.Date().WithMaxTime(time.Date(2026, 1, 2, 0, 0, 0, 0, wib)), `"2026-01-02"`, ""},
		{mv.DateTime().WithMinTime(min), `"2026-01-02T07:00:00+07:00"`, ""},
		{mv.DateTime().WithMinTime(min), `"2026-01-02T06:59:59+07:00"`, "the field 't' should be 2026-01-02T00:00:00Z or later"},
		{mv.DateTime().WithMaxTime(max), `"2026-01-04T00:00:00.000000001Z"`, "the field 't' should be 2026-01-04T00:00:00Z or earlier"},
		{mv.UnixTime().WithMinTime(min), fmt.Sprint(min.Unix()), ""},
		{mv.UnixTime().WithMinTime(min), fmt.Sprint(min.Unix() - 1), "the field 't' should be 2026-01-02T00:00:00Z or later"},
		{mv.UnixTime().WithMaxTime(max), fmt.Sprint(max.Unix() + 1), "the field 't' should be 2026-01-04T00:00:00Z or earlier"},
		// a limit keeps its fraction of a second
		{mv.UnixTime().WithMinTime(time.Unix(1000, 500000000)), `1000`, "the field 't' should be 1970-01-01T00:16:40.5Z or later"},
		{mv.UnixTime().WithMinTime(time.Unix(1000, 500000000)), `1001`, ""},
		{mv.UnixTime().WithMaxTime(time.Unix(1000, 500000000)), `1000`, ""},
		{mv.UnixTime().WithMaxTime(time.Unix(1000, 500000000)), `1001`, "the field 't' should be 1970-01-01T00:16:40.5Z or earlier"},
	}
	for _, tc := range cases {
		_, err := timeRunJSON(timeRule(tc.rule), `{"t":`+tc.json+`}`)
		if tc.want == "" {
			if err != nil {
				t.Fatalf("%s: %v", tc.json, err)
			}
			continue
		}
		wantErr(t, err, tc.want)
	}

	// helpers return a copy
	base := mv.Date()
	_ = base.WithMinTime(min).WithMaxTime(max)
	if base.MinTime != nil || base.MaxTime != nil {
		t.Fatal("the original rule must not change")
	}
}

func TestTimeWrongLimitKindIsRuleError(t *testing.T) {
	const useTime = "the field 't' has an invalid rule: use MinTime/MaxTime instead of Min/Max for dates"
	const needDate = "the field 't' has an invalid rule: MinTime/MaxTime need Date, DateTime or UnixTime"
	now := time.Now()
	cases := []struct {
		rule mv.Rules
		in   interface{}
		want string
	}{
		{mv.Date().WithMax(10), "2026-01-02", useTime},
		{mv.DateTime().WithMin(1), "2026-01-02T00:00:00Z", useTime},
		{mv.UnixTime().Between(1, 2), 1, useTime},
		{mv.List(mv.Date().WithMax(10)), []interface{}{"2026-01-02"}, useTime},
		{mv.Str().WithMinTime(now), "x", needDate},
		{mv.Any().WithMaxTime(now), "x", needDate},
		{mv.List(mv.Str()).WithMaxTime(now), []interface{}{"x"}, needDate},
	}
	for _, tc := range cases {
		_, err := timeRun(timeRule(tc.rule), map[string]interface{}{"t": tc.in})
		wantErr(t, err, tc.want)
	}
}

func TestTimeCustomMessages(t *testing.T) {
	msg := mv.CustomMsg{
		OnTypeNotMatch: mv.SetMessage("${field}: bad ${actual_value} (${expected_type}, ${actual_type})"),
		OnMin:          mv.SetMessage("${field}: ${actual_value} < ${expected_min_time}"),
		OnMax:          mv.SetMessage("${field}: ${actual_value} > ${expected_max_time}"),
	}
	limit := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		rule mv.Rules
		json string
		want string
	}{
		{mv.Date(), `"x"`, "t: bad x (string, string)"},
		{mv.Date(), `"${field}${expected_min_time}"`, "t: bad ${field}${expected_min_time} (string, string)"},
		{mv.UnixTime(), `"x"`, "t: bad x (int64, string)"},
		{mv.UnixTime(), `1767312000000`, "t: bad 1767312000000 (int64, float64)"},
		{mv.Date().WithMinTime(limit), `"2026-01-01"`, "t: 2026-01-01 < 2026-01-02"},
		{mv.UnixTime().WithMaxTime(limit), `1767398400`, "t: 1767398400 > 2026-01-02T00:00:00Z"},
		{mv.List(mv.Date().WithMinTime(limit)), `["2026-01-01"]`, "t: 2026-01-01 < 2026-01-02"},
	}
	for _, tc := range cases {
		_, err := timeRunJSON(timeRule(tc.rule.WithMsg(msg)), `{"t":`+tc.json+`}`)
		wantErr(t, err, tc.want)
	}

	// with a time limit on the elements, OnMin does not describe the item count
	_, err := timeRunJSON(timeRule(mv.List(mv.Date().WithMinTime(limit)).WithMin(1).WithMsg(msg)), `{"t":[]}`)
	wantErr(t, err, "the field 't' should have at least 1 item")
}

func TestTimeList(t *testing.T) {
	d1 := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	type dst struct {
		T []time.Time `json:"t"`
	}
	rules := timeRule(mv.List(mv.Date().WithMinTime(d1)).WithMin(1).WithMax(2))
	extra, err := timeRunJSON(rules, `{"t":["2026-01-02","2026-01-03"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := extra.GetData()["t"]; !reflect.DeepEqual(got, []interface{}{d1, d2}) {
		t.Fatalf("got %#v", got)
	}
	var got dst
	if err = extra.Bind(&got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.T, []time.Time{d1, d2}) {
		t.Fatalf("got %v", got.T)
	}

	_, err = timeRunJSON(rules, `{"t":["2026-01-02","2026-01-01"]}`)
	wantErr(t, err, "the field 't' should be 2026-01-02 or later")
	_, err = timeRunJSON(rules, `{"t":["2026-01-02","nope"]}`)
	wantErr(t, err, dateErr)
	_, err = timeRunJSON(rules, `{"t":["2026-01-02",null]}`)
	wantErr(t, err, "we need 't' field")
	_, err = timeRunJSON(rules, `{"t":[]}`)
	wantErr(t, err, "the field 't' should have at least 1 item")
	_, err = timeRunJSON(rules, `{"t":["2026-01-02","2026-01-02","2026-01-02"]}`)
	wantErr(t, err, "the field 't' should have at most 2 items")
	_, err = timeRunJSON(rules, `{"t":"2026-01-02"}`)
	wantErr(t, err, "the field 't' is not valid list")

	// the caller's slice is not changed
	in := []interface{}{"2026-01-02"}
	if _, err = timeRun(rules, map[string]interface{}{"t": in}); err != nil {
		t.Fatal(err)
	}
	if in[0] != "2026-01-02" {
		t.Fatalf("input was changed: %v", in)
	}
	for _, typed := range []interface{}{[]string{"2026-01-02"}, []time.Time{d1.In(wib)}} {
		extra, err = timeRun(rules, map[string]interface{}{"t": typed})
		if err != nil {
			t.Fatal(err)
		}
		if got := extra.GetData()["t"]; !reflect.DeepEqual(got, []interface{}{d1}) {
			t.Fatalf("got %#v", got)
		}
	}

	extra, err = timeRunJSON(timeRule(mv.List(mv.UnixTime()).Default([]int{1, 2})), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := extra.GetData()["t"]; !reflect.DeepEqual(got, []interface{}{time.Unix(1, 0).UTC(), time.Unix(2, 0).UTC()}) {
		t.Fatalf("got %#v", got)
	}

	// other lists keep returning the original elements
	const id = "123e4567-e89b-12d3-a456-426614174001"
	extra, err = timeRunJSON(timeRule(mv.List(mv.UUID())), `{"t":["`+id+`"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := extra.GetData()["t"]; !reflect.DeepEqual(got, []interface{}{id}) {
		t.Fatalf("got %#v", got)
	}
}

func TestTimeListUniqueComparesInstants(t *testing.T) {
	rules := timeRule(mv.Rules{DateTime: true, List: mv.BuildListRoles().SetListRule(mv.ListRules{Unique: true})})
	_, err := timeRunJSON(rules, `{"t":["2026-01-02T00:00:00Z","2026-01-02T07:00:00+07:00"]}`)
	wantErr(t, err, "the field 't' values must be unique")

	// must stay fast on a large list
	var items []string
	for i := 0; i < 50000; i++ {
		items = append(items, time.Unix(int64(i), 0).UTC().Format(time.RFC3339))
	}
	body, _ := json.Marshal(map[string]interface{}{"t": items})
	start := time.Now()
	if _, err = timeRunJSON(rules, string(body)); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("too slow: %v", took)
	}
}

func TestTimeNested(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	inner := mv.BuildRoles().
		SetRule("day", mv.Date()).
		SetRule("at", mv.UnixTime().Nullable()).
		SetRule("days", mv.List(mv.Date()).Nullable()).
		Done()
	outer := mv.BuildRoles().SetRule("inner", mv.NestedObject(inner)).Done()
	rules := mv.BuildRoles().
		SetRule("obj", mv.NestedObject(outer)).
		SetRule("items", mv.ListOfObject(outer)).
		Done()
	type innerT struct {
		Day  time.Time   `json:"day"`
		At   *time.Time  `json:"at"`
		Days []time.Time `json:"days"`
	}
	type outerT struct {
		Inner innerT `json:"inner"`
	}
	type dst struct {
		Obj   outerT   `json:"obj"`
		Items []outerT `json:"items"`
	}
	check := func(t *testing.T, extra *mv.ExtraOperationData, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		in := extra.GetData()["obj"].(map[string]interface{})["inner"].(map[string]interface{})
		wantTime(t, in["day"], day)
		var got dst
		if err = extra.Bind(&got); err != nil {
			t.Fatal(err)
		}
		want := innerT{Day: day, At: &day, Days: []time.Time{day}}
		if !reflect.DeepEqual(got, dst{Obj: outerT{want}, Items: []outerT{{want}}}) {
			t.Fatalf("got %+v", got)
		}
	}

	obj := fmt.Sprintf(`{"inner":{"day":"2026-01-02","at":%d,"days":["2026-01-02"]}}`, day.Unix())
	extra, err := timeRunJSON(rules, `{"obj":`+obj+`,"items":[`+obj+`]}`)
	check(t, extra, err)

	// time.Time inside nested Go maps
	local := time.Date(2026, 1, 2, 0, 0, 0, 0, wib)
	for _, days := range []interface{}{[]time.Time{local}, []interface{}{local}, []interface{}{"2026-01-02"}} {
		goObj := map[string]interface{}{"inner": map[string]interface{}{"day": local, "at": day, "days": days}}
		extra, err = timeRun(rules, map[string]interface{}{"obj": goObj, "items": []interface{}{goObj}})
		check(t, extra, err)
	}

	// a list of objects below an object
	deep := mv.BuildRoles().SetRule("o", mv.NestedObject(mv.BuildRoles().
		SetRule("l", mv.ListOfObject(inner)).Done())).Done()
	extra, err = timeRun(deep, map[string]interface{}{"o": map[string]interface{}{
		"l": []map[string]interface{}{{"day": local}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	item := extra.GetData()["o"].(map[string]interface{})["l"].([]interface{})[0].(map[string]interface{})
	wantTime(t, item["day"], day)

	// a nested map with one value type
	typed := mv.BuildRoles().SetRule("o", mv.NestedObject(mv.BuildRoles().SetRule("day", mv.Date()).Done())).Done()
	extra, err = timeRun(typed, map[string]interface{}{"o": map[string]time.Time{"day": local}})
	if err != nil {
		t.Fatal(err)
	}
	wantTime(t, extra.GetData()["o"].(map[string]interface{})["day"], day)

	// nested JSON is as strict as top-level JSON
	_, err = timeRunJSON(typed, `{"o":{"day":"2026-01-02T00:00:00Z"}}`)
	wantErr(t, err, "the field 'day' should be a YYYY-MM-DD date")
	// other nested rules still get time.Time as text
	str := mv.BuildRoles().SetRule("o", mv.NestedObject(mv.BuildRoles().SetRule("s", mv.Str()).Done())).Done()
	extra, err = timeRun(str, map[string]interface{}{"o": map[string]interface{}{"s": day}})
	if err != nil {
		t.Fatal(err)
	}
	if got := extra.GetData()["o"].(map[string]interface{})["s"]; got != "2026-01-02T00:00:00Z" {
		t.Fatalf("got %#v", got)
	}
}

// A default may hold time.Time values, whatever the source of the input is.
func TestTimeNestedDefault(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	inner := mv.BuildRoles().
		SetRule("day", mv.Date()).
		SetRule("at", mv.UnixTime()).
		SetRule("days", mv.List(mv.Date())).
		Done()
	value := map[string]interface{}{"day": day, "at": day, "days": []time.Time{day}}
	want := map[string]interface{}{"day": day, "at": day, "days": []interface{}{day}}
	outer := mv.BuildRoles().SetRule("inner", mv.NestedObject(inner)).Done()
	rules := mv.BuildRoles().
		SetRule("obj", mv.NestedObject(inner).Default(value)).
		SetRule("deep", mv.NestedObject(outer).Default(map[string]interface{}{"inner": value})).
		SetRule("items", mv.ListOfObject(inner).Default([]interface{}{value})).
		Done()

	fromMap, err := timeRun(rules, nil)
	if err != nil {
		t.Fatal(err)
	}
	fromJSON, err := timeRunJSON(rules, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, extra := range []*mv.ExtraOperationData{fromMap, fromJSON} {
		if got := extra.GetData(); !reflect.DeepEqual(got, map[string]interface{}{
			"obj":   want,
			"deep":  map[string]interface{}{"inner": want},
			"items": []interface{}{want},
		}) {
			t.Fatalf("got %#v", got)
		}
	}
}

func TestTimeManipulatorAndUniqueFrom(t *testing.T) {
	var seen interface{}
	rules := mv.BuildRoles().
		SetRule("t", mv.Date()).
		SetManipulator("t", func(v interface{}) (interface{}, error) {
			seen = v
			return v.(time.Time).AddDate(0, 0, 1), nil
		}).Done()
	extra, err := timeRunJSON(rules, `{"t":"2026-01-02"}`)
	if err != nil {
		t.Fatal(err)
	}
	wantTime(t, seen, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	wantTime(t, extra.GetData()["t"], time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC))

	unique := mv.BuildRoles().
		SetRule("a", mv.DateTime()).
		SetRule("b", mv.DateTime().UniqueFrom("a")).
		Done()
	_, err = timeRunJSON(unique, `{"a":"2026-01-02T00:00:00Z","b":"2026-01-02T07:00:00+07:00"}`)
	wantErr(t, err, "value of 'b' and 'a' fields must be different")
	// a monotonic clock reading does not hide an equal instant
	now := time.Now()
	_, err = timeRun(unique, map[string]interface{}{"a": now, "b": now.Round(0).In(wib)})
	wantErr(t, err, "value of 'b' and 'a' fields must be different")
}

func TestTimeValidateValue(t *testing.T) {
	got, err := mv.ValidateValue("2026-01-02", mv.Date(), mv.FromMapString)
	if err != nil {
		t.Fatal(err)
	}
	wantTime(t, got, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
	_, err = mv.ValidateValue("x", mv.Date(), mv.FromMapString)
	wantErr(t, err, "should be a YYYY-MM-DD date")
}

func ExampleDate() {
	type Event struct {
		Day      time.Time   `json:"day"`
		At       time.Time   `json:"at"`
		End      *time.Time  `json:"end"`
		Holidays []time.Time `json:"holidays"`
	}
	minDay := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	rules := mv.BuildRoles().
		SetRule("day", mv.Date().WithMinTime(minDay)).
		SetRule("at", mv.UnixTime()).
		SetRule("end", mv.DateTime().Nullable()).
		SetRule("holidays", mv.List(mv.Date()).WithMax(10)).
		Done()

	body := `{"day":"2026-01-02","at":1767312000,"end":"2026-01-02T17:00:00+07:00","holidays":["2026-12-25"]}`
	r := httptest.NewRequest("POST", "/events", strings.NewReader(body))
	event, err := mv.ValidateJSON[Event](r, rules)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(event.Day, event.At.Unix(), event.End, event.Holidays[0].Month())
	// Output: 2026-01-02 00:00:00 +0000 UTC 1767312000 2026-01-02 10:00:00 +0000 UTC December
}

// JSON drops the seconds of a zone offset, so a nested pointer must not be read
// from its JSON text. It is rejected, as it is at the top level.
func TestTimePointerInGoMapIsRejected(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("odd", 7*3600+12))
	rule := mv.DateTime().WithMinTime(at.Add(5 * time.Second))
	for name, c := range map[string]struct {
		rule  mv.Rules
		value interface{}
	}{
		"top level": {rule, &at},
		"nested":    {mv.NestedObject(mv.BuildRoles().SetRule("at", rule)), map[string]interface{}{"at": &at}},
		"nested list": {mv.NestedObject(mv.BuildRoles().SetRule("at", mv.List(rule))),
			map[string]interface{}{"at": []interface{}{&at}}},
	} {
		op, err := mv.NewValidateBuilder().
			SetRules(mv.BuildRoles().SetRule("v", c.rule)).
			Load(map[string]interface{}{"v": c.value})
		if err != nil {
			t.Fatalf("%s: load: %v", name, err)
		}
		if _, err = op.RunValidate(); err == nil {
			t.Errorf("%s: a *time.Time was accepted", name)
		}
	}
}
