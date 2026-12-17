package pyrin

import (
	"net/http"
	"testing"
)

func TestPageParamsQueryDefaults(t *testing.T) {
	c := newTestContext(http.MethodGet, "/", nil)
	params, err := Query[PageParams](c)
	if err != nil {
		t.Fatal(err)
	}
	if params.Page != 0 || params.PerPage != DefaultPerPage {
		t.Fatalf("default params = %#v", params)
	}
	if params.Offset() != 0 || params.Limit() != DefaultPerPage {
		t.Fatalf("offset/limit = %d/%d", params.Offset(), params.Limit())
	}

	c = newTestContext(
		http.MethodGet,
		"/?page=2&perPage=25",
		nil,
	)
	params, err = Query[PageParams](c)
	if err != nil {
		t.Fatal(err)
	}
	if params.Page != 2 || params.PerPage != 25 {
		t.Fatalf("params = %#v", params)
	}
	if params.Offset() != 50 || params.Limit() != 25 {
		t.Fatalf("offset/limit = %d/%d", params.Offset(), params.Limit())
	}
}

func TestNewPage(t *testing.T) {
	page := NewPage(PageParams{Page: 1, PerPage: 20}, 45)
	if page.Page != 1 ||
		page.PerPage != 20 ||
		page.TotalItems != 45 ||
		page.TotalPages != 3 {
		t.Fatalf("page = %#v", page)
	}

	empty := NewPage(PageParams{}, 0)
	if empty.PerPage != DefaultPerPage || empty.TotalPages != 0 {
		t.Fatalf("empty page = %#v", empty)
	}

	negative := NewPage(PageParams{Page: -1, PerPage: -5}, -10)
	if negative.Page != 0 ||
		negative.PerPage != DefaultPerPage ||
		negative.TotalItems != 0 ||
		negative.TotalPages != 0 {
		t.Fatalf("normalized page = %#v", negative)
	}
}
