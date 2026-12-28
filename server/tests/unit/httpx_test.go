package unit_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/q4speed/1panel-dsh/server/backend/src/platform/httpx"
)

func TestRequireRevision(t *testing.T) {
	for _, tc := range []struct {
		header   string
		revision int64
		status   int
		code     string
	}{
		{httpx.RevisionTag(42), 42, 200, ""},
		{"", 0, 428, "revision_required"},
		{"42", 0, 422, "validation_failed"},
		{`"042"`, 0, 422, "validation_failed"},
		{`"0"`, 0, 422, "validation_failed"},
		{`W/"42"`, 0, 422, "validation_failed"},
		{`"9223372036854775808"`, 0, 422, "validation_failed"},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/", nil)
		c.Request.Header.Set("If-Match", tc.header)
		c.Header("X-Request-ID", "test")
		if got := httpx.RequireRevision(c); got != tc.revision || w.Code != tc.status || c.IsAborted() != (tc.revision == 0) {
			t.Errorf("If-Match %q: got revision %d, HTTP %d", tc.header, got, w.Code)
		}
		if tc.code != "" {
			var problem httpx.Failure
			if json.Unmarshal(w.Body.Bytes(), &problem) != nil || problem.Code != tc.code || problem.RequestID != "test" {
				t.Errorf("If-Match %q: unexpected failure %s", tc.header, w.Body.String())
			}
		}
	}
}

func TestListQuery(t *testing.T) {
	for _, tc := range []struct {
		raw           string
		page, size    int
		keyword, sort string
	}{
		{"", 1, 20, "", "desc"},
		{"keyword=+abc+&sort=", 1, 20, "abc", ""},
		{"page=2147483647&pageSize=100&sort=asc", 2147483647, 100, "", "asc"},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/?"+tc.raw, nil)
		q, ok := httpx.ParseListQuery(c, "sort")
		if !ok || q.Page != tc.page || q.PageSize != tc.size || q.Keyword != tc.keyword || q.Default("sort", "desc") != tc.sort {
			t.Errorf("query %q: got %+v", tc.raw, q)
		}
	}
	for _, raw := range []string{"page=", "page=0", "page=2147483648", "pageSize=101", "pageSize=0", "sort=a&sort=b", "keyword=a&keyword=b", "unknown=1", "keyword=%zz"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Request.URL.RawQuery = raw
		if _, ok := httpx.ParseListQuery(c, "sort"); ok || !c.IsAborted() || w.Code != 422 {
			t.Errorf("expected validation failure for %q", raw)
		}
	}
}
