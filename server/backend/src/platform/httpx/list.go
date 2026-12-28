package httpx

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type ListQuery struct {
	url.Values
	Page, PageSize int
	Keyword        string
}

// Default only applies to missing fields. Explicitly empty values must still be validated.
func (q ListQuery) Default(name, fallback string) string {
	if q.Has(name) {
		return q.Get(name)
	}
	return fallback
}

func ParseListQuery(c *gin.Context, filters ...string) (ListQuery, bool) {
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	q := ListQuery{Values: values, Keyword: strings.TrimSpace(values.Get("keyword"))}
	valid := err == nil
	for name, entries := range values {
		if len(entries) != 1 || (name != "page" && name != "pageSize" && name != "keyword" && !slices.Contains(filters, name)) {
			valid = false
			break
		}
	}
	page, pageErr := strconv.ParseInt(q.Default("page", "1"), 10, 32)
	size, sizeErr := strconv.Atoi(q.Default("pageSize", "20"))
	if !valid || pageErr != nil || page < 1 || sizeErr != nil || size < 1 || size > 100 {
		Fail(c, http.StatusUnprocessableEntity, "validation_failed")
		return ListQuery{}, false
	}
	q.Page, q.PageSize = int(page), size
	return q, true
}
