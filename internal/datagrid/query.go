// Package datagrid defines the shared server-side table query contract.
package datagrid

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const DefaultPageSize = 50
const MaxPageSize = 200

type Filter struct{ Field, Operator, Value string }
type Query struct {
	Page, PageSize      int
	SnapshotID          int64
	Sort, Order, Search string
	Filters             []Filter
}
type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int   `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Snapshot int64 `json:"snapshot,omitempty"`
}

// Parse accepts page/page_size/sort/order/q and filter.<field>.<operator>.
// It rejects malformed or oversized requests rather than silently changing their meaning.
func Parse(values url.Values) (Query, error) {
	q := Query{Page: 1, PageSize: DefaultPageSize, Order: "asc", Sort: strings.TrimSpace(values.Get("sort")), Search: strings.TrimSpace(values.Get("q"))}
	if raw := values.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return Query{}, fmt.Errorf("page must be a positive integer")
		}
		q.Page = n
	}
	if raw := values.Get("page_size"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > MaxPageSize {
			return Query{}, fmt.Errorf("page_size must be between 1 and %d", MaxPageSize)
		}
		q.PageSize = n
	}
	if q.Page > int(^uint(0)>>1)/q.PageSize {
		return Query{}, fmt.Errorf("page is too large")
	}
	if raw := values.Get("snapshot"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			return Query{}, fmt.Errorf("snapshot must be a non-negative integer")
		}
		q.SnapshotID = n
	}
	if raw := values.Get("order"); raw != "" {
		if raw != "asc" && raw != "desc" {
			return Query{}, fmt.Errorf("order must be asc or desc")
		}
		q.Order = raw
	}
	for key, vals := range values {
		if !strings.HasPrefix(key, "filter.") {
			continue
		}
		parts := strings.Split(key, ".")
		if len(parts) != 3 || parts[1] == "" || len(vals) == 0 {
			return Query{}, fmt.Errorf("invalid filter expression")
		}
		op := parts[2]
		switch op {
		case "eq", "neq", "contains", "gt", "gte", "lt", "lte", "in":
		default:
			return Query{}, fmt.Errorf("unsupported filter operator: %s", op)
		}
		q.Filters = append(q.Filters, Filter{Field: parts[1], Operator: op, Value: vals[0]})
	}
	return q, nil
}

func (q Query) Offset() int { return (q.Page - 1) * q.PageSize }
