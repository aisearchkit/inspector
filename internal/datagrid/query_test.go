package datagrid

import (
	"net/url"
	"testing"
)

func TestParseSharedQueryContract(t *testing.T) {
	q, err := Parse(url.Values{"page": {"3"}, "page_size": {"25"}, "sort": {"created_at"}, "order": {"desc"}, "q": {"GET"}, "filter.outcome.eq": {"success"}})
	if err != nil {
		t.Fatal(err)
	}
	if q.Page != 3 || q.PageSize != 25 || q.Offset() != 50 || q.Sort != "created_at" || q.Order != "desc" || len(q.Filters) != 1 {
		t.Fatalf("unexpected query: %+v", q)
	}
}
func TestParseRejectsInvalidBoundsAndOperators(t *testing.T) {
	for _, values := range []url.Values{{"page": {"0"}}, {"page_size": {"201"}}, {"order": {"sideways"}}, {"filter.x.regex": {"a"}}} {
		if _, err := Parse(values); err == nil {
			t.Fatalf("expected invalid query for %v", values)
		}
	}
}
func TestParseDefaults(t *testing.T) {
	q, err := Parse(url.Values{})
	if err != nil || q.Page != 1 || q.PageSize != 50 || q.Order != "asc" {
		t.Fatalf("unexpected defaults: %+v %v", q, err)
	}
}
