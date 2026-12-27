package map_validator

import (
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
)

// sniffLength is how many bytes http.DetectContentType looks at.
const sniffLength = 512

// detectableTypes are the results of http.DetectContentType. A rule for another
// type would reject every file.
var detectableTypes = map[string]bool{
	"application/octet-stream":      true, // content that is not recognised
	"application/ogg":               true,
	"application/pdf":               true,
	"application/postscript":        true,
	"application/vnd.ms-fontobject": true,
	"application/wasm":              true,
	"application/x-gzip":            true,
	"application/x-rar-compressed":  true,
	"application/zip":               true,
	"audio/aiff":                    true,
	"audio/midi":                    true,
	"audio/mpeg":                    true,
	"audio/wave":                    true,
	"font/collection":               true,
	"font/otf":                      true,
	"font/ttf":                      true,
	"font/woff":                     true,
	"font/woff2":                    true,
	"image/bmp":                     true,
	"image/gif":                     true,
	"image/jpeg":                    true,
	"image/png":                     true,
	"image/webp":                    true,
	"image/x-icon":                  true,
	"text/html":                     true,
	"text/plain":                    true,
	"text/xml":                      true,
	"video/avi":                     true,
	"video/mp4":                     true,
	"video/webm":                    true,
}

// typeAliases maps other common names to the ones in detectableTypes.
var typeAliases = map[string]string{
	"application/gzip":         "application/x-gzip",
	"application/vnd.rar":      "application/x-rar-compressed",
	"application/xml":          "text/xml",
	"audio/mp3":                "audio/mpeg",
	"audio/wav":                "audio/wave",
	"audio/x-wav":              "audio/wave",
	"image/jpg":                "image/jpeg",
	"image/vnd.microsoft.icon": "image/x-icon",
	"video/x-msvideo":          "video/avi",
}

func canonicalType(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if alias, ok := typeAliases[name]; ok {
		return alias
	}
	return name
}

// typeMatches reports whether a detected type is allowed by name, which can be
// a group such as "image/*".
func typeMatches(detected, name string) bool {
	name = canonicalType(name)
	if group, ok := strings.CutSuffix(name, "*"); ok && len(group) > 1 && strings.HasSuffix(group, "/") {
		return strings.HasPrefix(detected, group)
	}
	return detected == name
}

// checkFileRule reports file limits that could not work.
func checkFileRule(validator Rules, field string) error {
	if !validator.File {
		if validator.MaxFileSize != nil || validator.FileTypes != nil {
			return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: MaxFileSize/FileTypes need File")
		}
		return nil
	}
	if validator.MaxFileSize != nil && *validator.MaxFileSize < 0 {
		return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: MaxFileSize is negative")
	}
	if validator.FileTypes != nil && len(validator.FileTypes) == 0 {
		return buildErrorMessage(CodeInvalidRule, field, "has an invalid rule: FileTypes is empty")
	}
	for _, name := range validator.FileTypes {
		known := false
		for detectable := range detectableTypes {
			if typeMatches(detectable, name) {
				known = true
				break
			}
		}
		if !known {
			return buildErrorMessagef(CodeInvalidRule, field, "has an invalid rule: file type %q cannot be detected", name)
		}
	}
	return nil
}

// asFileRequest returns the file of a value, if there is one to read.
func asFileRequest(value interface{}) (FileRequest, bool) {
	file, ok := value.(FileRequest)
	if !ok {
		pointer, isPointer := value.(*FileRequest)
		if !isPointer || pointer == nil {
			return FileRequest{}, false
		}
		file = *pointer
	}
	return file, file.File != nil
}

// validateFile checks the size and the type of an uploaded file. Both come from
// the content, since the client chooses the file name and the Content-Type.
func validateFile(data interface{}, validator Rules, field string) error {
	if validator.MaxFileSize == nil && validator.FileTypes == nil {
		return nil
	}
	file, ok := asFileRequest(data)
	if !ok {
		return invalidFileError(data, validator, field)
	}

	if validator.MaxFileSize != nil {
		size, err := fileSize(file.File)
		if err != nil {
			return invalidFileError(data, validator, field)
		}
		if size > *validator.MaxFileSize {
			if validator.CustomMsg.OnMax != nil {
				return buildMessage(CodeFileTooLarge, *validator.CustomMsg.OnMax, MessageMeta{
					Field:             &field,
					ExpectedMaxLength: validator.MaxFileSize,
					ActualLength:      anyPtr(size),
				})
			}
			return buildErrorMessage(CodeFileTooLarge, field, "should be a file of at most "+sizeText(*validator.MaxFileSize))
		}
	}

	if validator.FileTypes != nil {
		detected, err := fileType(file.File)
		if err != nil {
			return invalidFileError(data, validator, field)
		}
		for _, name := range validator.FileTypes {
			if typeMatches(detected, name) {
				return nil
			}
		}
		allowed := strings.Join(validator.FileTypes, ", ")
		if validator.CustomMsg.OnEnumValueNotMatch != nil {
			return buildMessage(CodeFileTypeNotAllowed, *validator.CustomMsg.OnEnumValueNotMatch, MessageMeta{
				Field:       &field,
				ActualValue: &detected,
				EnumValues:  &allowed,
			})
		}
		return buildErrorMessage(CodeFileTypeNotAllowed, field, "should be a file of type "+allowed)
	}
	return nil
}

func invalidFileError(data interface{}, validator Rules, field string) error {
	if validator.CustomMsg.OnTypeNotMatch != nil {
		expected, actual := reflect.TypeOf(FileRequest{}).Kind(), reflect.TypeOf(data).Kind()
		return buildMessage(CodeInvalidFile, *validator.CustomMsg.OnTypeNotMatch, MessageMeta{
			Field:        &field,
			ExpectedType: &expected,
			ActualType:   &actual,
		})
	}
	return buildErrorMessage(CodeInvalidFile, field, "is not valid file")
}

// fileSize measures the file and puts the read position back.
func fileSize(file io.Seeker) (int64, error) {
	position, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	_, err = file.Seek(position, io.SeekStart)
	return size, err
}

// fileType detects the MIME type from the first bytes. ReadAt does not move the
// read position.
func fileType(file io.ReaderAt) (string, error) {
	head := make([]byte, sniffLength)
	n, err := file.ReadAt(head, 0)
	if err != nil && err != io.EOF {
		return "", err
	}
	detected, _, _ := strings.Cut(http.DetectContentType(head[:n]), ";")
	return canonicalType(detected), nil
}

// sizeText writes a size in the largest unit that needs no rounding.
func sizeText(size int64) string {
	const kb, mb = 1 << 10, 1 << 20
	switch {
	case size >= mb && size%mb == 0:
		return fmt.Sprintf("%d MB", size/mb)
	case size >= kb && size%kb == 0:
		return fmt.Sprintf("%d KB", size/kb)
	case size == 1:
		return "1 byte"
	}
	return fmt.Sprintf("%d bytes", size)
}
