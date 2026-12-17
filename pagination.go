package pyrin

const DefaultPerPage = 50

// PageParams is a reusable query parameter type for paginated endpoints.
type PageParams struct {
	Page    int `query:"page,default=0"`
	PerPage int `query:"perPage,default=50"`
}

func (p PageParams) normalized() PageParams {
	if p.PerPage <= 0 {
		p.PerPage = DefaultPerPage
	}
	if p.Page < 0 {
		p.Page = 0
	}
	return p
}

// Offset returns the item offset for the requested page.
func (p PageParams) Offset() int {
	p = p.normalized()
	return p.Page * p.PerPage
}

// Limit returns the normalized page size.
func (p PageParams) Limit() int {
	return p.normalized().PerPage
}

// Page is a standard pagination response metadata object.
type Page struct {
	Page       int `json:"page"`
	PerPage    int `json:"perPage"`
	TotalItems int `json:"totalItems"`
	TotalPages int `json:"totalPages"`
}

// NewPage builds pagination metadata for totalItems.
func NewPage(params PageParams, totalItems int) Page {
	params = params.normalized()
	if totalItems < 0 {
		totalItems = 0
	}
	totalPages := 0
	if totalItems > 0 {
		totalPages = (totalItems + params.PerPage - 1) / params.PerPage
	}
	return Page{
		Page:       params.Page,
		PerPage:    params.PerPage,
		TotalItems: totalItems,
		TotalPages: totalPages,
	}
}
