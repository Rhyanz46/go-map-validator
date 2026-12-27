package test

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	mv "github.com/Rhyanz46/go-map-validator/map_validator"
)

const pngHead = "\x89PNG\r\n\x1a\n"

// upload validates one uploaded file against rule for the field "f".
func upload(t *testing.T, rule mv.Rules, name, content string) (*mv.ExtraOperationData, error) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("f", name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(part, content)
	_ = w.Close()
	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	op, err := mv.NewValidateBuilder().SetRules(one(rule)).LoadFormHttp(req)
	if err != nil {
		t.Fatal(err)
	}
	return op.RunValidate()
}

func TestV0055_FileLimits(t *testing.T) {
	png := pngHead + strings.Repeat("x", 100)
	size := int64(len(png))
	images := mv.File().WithFileTypes("image/png", "image/jpeg")
	msg := func(s string) *string { return &s }
	for label, c := range map[string]struct {
		rule          mv.Rules
		name, content string
		code          mv.ErrorCode
		want          string
	}{
		"no limits":        {mv.File(), "a.png", png, "", ""},
		"exact size":       {mv.File().WithMaxFileSize(size), "a.png", png, "", ""},
		"too large":        {mv.File().WithMaxFileSize(size - 1), "a.png", png, mv.CodeFileTooLarge, "the field 'f' should be a file of at most 107 bytes"},
		"size text":        {mv.File().WithMaxFileSize(1 << 10), "a", strings.Repeat("x", 1025), mv.CodeFileTooLarge, "the field 'f' should be a file of at most 1 KB"},
		"zero size":        {mv.File().WithMaxFileSize(0), "a", "x", mv.CodeFileTooLarge, "the field 'f' should be a file of at most 0 bytes"},
		"empty file":       {mv.File().WithMaxFileSize(0), "a", "", "", ""},
		"type":             {images, "a.bin", png, "", ""},
		"group":            {mv.File().WithFileTypes("image/*"), "a.bin", png, "", ""},
		"alias, upper":     {mv.File().WithFileTypes("Image/JPG"), "a", "\xff\xd8\xff\xe0", "", ""},
		"text parameters":  {mv.File().WithFileTypes("text/plain"), "a", "hello", "", ""},
		"lying file name":  {images, "a.png", "<html><script>", mv.CodeFileTypeNotAllowed, "the field 'f' should be a file of type image/png, image/jpeg"},
		"size goes first":  {images.WithMaxFileSize(1), "a.png", "<html>", mv.CodeFileTooLarge, "the field 'f' should be a file of at most 1 byte"},
		"unknown type":     {mv.File().WithFileTypes("image/svg+xml"), "a", png, mv.CodeInvalidRule, `the field 'f' has an invalid rule: file type "image/svg+xml" cannot be detected`},
		"no slash":         {mv.File().WithFileTypes("png"), "a", png, mv.CodeInvalidRule, `the field 'f' has an invalid rule: file type "png" cannot be detected`},
		"star only":        {mv.File().WithFileTypes("*"), "a", png, mv.CodeInvalidRule, `the field 'f' has an invalid rule: file type "*" cannot be detected`},
		"no types":         {mv.File().WithFileTypes(), "a", png, mv.CodeInvalidRule, "the field 'f' has an invalid rule: FileTypes is empty"},
		"negative size":    {mv.File().WithMaxFileSize(-1), "a", png, mv.CodeInvalidRule, "the field 'f' has an invalid rule: MaxFileSize is negative"},
		"custom size text": {mv.File().WithMaxFileSize(1).WithMsg(mv.CustomMsg{OnMax: msg("${field}: ${actual_length} > ${expected_max_length}")}), "a", "abc", mv.CodeFileTooLarge, "f: 3 > 1"},
		"custom type text": {images.WithMsg(mv.CustomMsg{OnEnumValueNotMatch: msg("${field}: ${actual_value} not in ${enum_values}")}), "a", "abc", mv.CodeFileTypeNotAllowed, "f: text/plain not in image/png, image/jpeg"},
	} {
		t.Run(label, func(t *testing.T) {
			extra, err := upload(t, c.rule, c.name, c.content)
			if c.want != "" {
				v51WantErr(t, err, c.want)
				if mv.CodeOf(err) != c.code {
					t.Fatalf("code %q, want %q", mv.CodeOf(err), c.code)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			// the app can still read the whole file
			got, err := io.ReadAll(extra.GetData()["f"].(mv.FileRequest).File)
			if err != nil || string(got) != c.content {
				t.Fatalf("read %q, %v", got, err)
			}
		})
	}
}

func TestV0055_FileCheck(t *testing.T) {
	errName := errors.New("bad name")
	rule := mv.File().Check(func(v interface{}) error {
		file := v.(mv.FileRequest)
		if _, err := io.ReadAll(file.File); err != nil {
			return err
		}
		if file.FileInfo.Filename == "bad" {
			return errName
		}
		return nil
	})
	if _, err := upload(t, rule, "bad", "x"); !errors.Is(err, errName) || mv.CodeOf(err) != mv.CodeCustom {
		t.Fatalf("got %v", err)
	}
	extra, err := upload(t, rule, "good", "content")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(extra.GetData()["f"].(mv.FileRequest).File); string(got) != "content" {
		t.Fatalf("a check that reads the file left %q for the app", got)
	}
}

func TestV0055_FileLimitsNeedAFile(t *testing.T) {
	limited := mv.File().WithMaxFileSize(10)
	for _, v := range []interface{}{"text", 1, mv.FileRequest{}, &mv.FileRequest{}, (*mv.FileRequest)(nil), obj{}} {
		if _, err := mv.ValidateValue(v, limited, mv.FromMapString); mv.CodeOf(err) != mv.CodeInvalidFile {
			t.Errorf("%T: got %v (%s)", v, err, mv.CodeOf(err))
		}
	}
	first, _ := runBoth(t, one(mv.Str().WithMaxFileSize(1)), obj{"f": "a"}, 0)
	v51WantErr(t, first, "the field 'f' has an invalid rule: MaxFileSize/FileTypes need File")
	checkAll(t, one(limited.Nullable()), obj{})
	checkAll(t, one(limited), obj{}, "f: we need 'f' field")
}
