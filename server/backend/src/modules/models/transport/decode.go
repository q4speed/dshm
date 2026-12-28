package transport

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

// The shared decoder is intentionally for flat, small forms. Provider forms
// also have arrays, nested objects and one nullable reasoning level.
func decode(c *gin.Context, v any) bool {
	if c.ContentType() != "application/json" {
		httpx.Fail(c, 415, "unsupported_media_type")
		return false
	}
	data, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20))
	if e != nil {
		httpx.Fail(c, 413, "body_too_large")
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if !utf8.Valid(data) || !validJSON(d, reflect.TypeOf(v).Elem(), false) || json.Unmarshal(data, v) != nil {
		httpx.Fail(c, 422, "validation_failed")
		return false
	}
	return true
}
func validJSON(d *json.Decoder, t reflect.Type, nullable bool) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	tok, err := d.Token()
	if err != nil {
		return false
	}
	if tok == nil {
		return nullable
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		if tok != json.Delim('{') {
			return false
		}
		allowed := map[string]reflect.Type{}
		needed := map[string]bool{}
		if t.Kind() == reflect.Struct {
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				k, flags, _ := strings.Cut(f.Tag.Get("json"), ",")
				if k != "" && k != "-" {
					allowed[k] = f.Type
					if flags != "omitempty" {
						needed[k] = true
					}
				}
			}
		}
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			name, ok := k.(string)
			if e != nil || !ok || seen[name] {
				return false
			}
			seen[name] = true
			delete(needed, name)
			ft := allowed[name]
			if t.Kind() == reflect.Map {
				ft = t.Elem()
			}
			if ft == nil || !validJSON(d, ft, t.Kind() == reflect.Map && name == "off") {
				return false
			}
		}
		end, e := d.Token()
		return e == nil && end == json.Delim('}') && len(needed) == 0
	case reflect.Slice:
		if tok != json.Delim('[') {
			return false
		}
		for d.More() {
			if !validJSON(d, t.Elem(), false) {
				return false
			}
		}
		end, e := d.Token()
		return e == nil && end == json.Delim(']')
	default:
		if s, ok := tok.(string); ok && strings.ContainsRune(s, 0) {
			return false
		}
		_, nested := tok.(json.Delim)
		return !nested
	}
}
