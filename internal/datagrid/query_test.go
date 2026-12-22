package datagrid

import (
	"net/url"
	"strconv"
	"testing"
)

func TestParseSharedQueryContract(t *testing.T) {
	q, err := Parse(url.Values{"page": {"3"}, "page_size": {"25"}, "sort": {"created_at"}, "order": {"desc"}, "q": {"GET"}, "filter.outcome.eq": {"success"}, "snapshot": {"123"}})
	if err != nil {
		t.Fatal(err)
	}
	if q.Page != 3 || q.PageSize != 25 || q.Offset() != 50 || q.Sort != "created_at" || q.Order != "desc" || q.SnapshotID != 123 || len(q.Filters) != 1 {
		t.Fatalf("unexpected query: %+v", q)
	}
}
func TestParseRejectsInvalidBoundsAndOperators(t *testing.T) {
	for _, values := range []url.Values{{"page": {"0"}}, {"page_size": {"201"}}, {"order": {"sideways"}}, {"filter.x.regex": {"a"}}, {"snapshot": {"-1"}}} {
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

func TestParseRejectsPageOffsetOverflow(t *testing.T) {
	values := url.Values{"page": {strconv.Itoa(int(^uint(0) >> 1))}, "page_size": {"200"}}
	if _, err := Parse(values); err == nil {
		t.Fatal("expected oversized page offset to be rejected")
	}
}
