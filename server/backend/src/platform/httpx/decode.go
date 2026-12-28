package httpx

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"reflect"
	"strings"
	"unicode/utf8"
)

// These request bodies are flat objects. Reject case aliases, duplicates,
// nulls and unknown keys instead of letting encoding/json silently merge them.
func Decode(c *gin.Context, v any, required ...string) bool {
	if c.ContentType() != "application/json" {
		Fail(c, 415, "unsupported_media_type")
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	if err != nil {
		Fail(c, 413, "body_too_large")
		return false
	}
	if !utf8.Valid(data) || !parse(data, v, required) {
		Fail(c, 422, "validation_failed")
		return false
	}
	return true
}
func parse(data []byte, v any, required []string) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	dest := reflect.ValueOf(v).Elem()
	keys := make(map[string]int)
	for i := 0; i < dest.NumField(); i++ {
		name, _, _ := strings.Cut(dest.Type().Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			keys[name] = i
		}
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		n, known := keys[name]
		if err != nil || !ok || !known || seen[name] {
			return false
		}
		seen[name] = true
		var raw json.RawMessage
		if d.Decode(&raw) != nil || string(raw) == "null" || json.Unmarshal(raw, dest.Field(n).Addr().Interface()) != nil {
			return false
		}
	}
	for _, k := range required {
		if !seen[k] {
			return false
		}
	}
	last, err := d.Token()
	return err == nil && last == json.Delim('}') && d.Decode(new(any)) == io.EOF
}
