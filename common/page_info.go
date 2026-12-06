package common

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

type PageInfo struct {
	Page     int `json:"page"`      // Page number.
	PageSize int `json:"page_size"` // Items per page.

	Total int `json:"total"` // Total number of items, populated later.
	Items any `json:"items"` // Page contents, populated later.
}

func (p *PageInfo) GetStartIdx() int {
	return (p.Page - 1) * p.PageSize
}

func (p *PageInfo) GetEndIdx() int {
	return p.Page * p.PageSize
}

func (p *PageInfo) GetPageSize() int {
	return p.PageSize
}

func (p *PageInfo) GetPage() int {
	return p.Page
}

func (p *PageInfo) SetTotal(total int) {
	p.Total = total
}

func (p *PageInfo) SetItems(items any) {
	p.Items = items
}

func GetPageQuery(c *gin.Context) *PageInfo {
	pageInfo := &PageInfo{}
	// Read and parse each parameter individually.
	if page, err := strconv.Atoi(c.Query("p")); err == nil {
		pageInfo.Page = page
	}
	if pageSize, err := strconv.Atoi(c.Query("page_size")); err == nil {
		pageInfo.PageSize = pageSize
	}
	if pageInfo.Page < 1 {
		// Support the legacy parameter name.
		page, _ := strconv.Atoi(c.Query("p"))
		if page != 0 {
			pageInfo.Page = page
		} else {
			pageInfo.Page = 1
		}
	}

	// A page size below 1 must not reach the model layer: GORM drops LIMIT for a negative value and
	// returns every row.
	if pageInfo.PageSize < 1 {
		// Support the legacy parameter name.
		pageSize, _ := strconv.Atoi(c.Query("ps"))
		if pageSize > 0 {
			pageInfo.PageSize = pageSize
		}
		if pageInfo.PageSize < 1 {
			pageSize, _ = strconv.Atoi(c.Query("size")) // token page
			if pageSize > 0 {
				pageInfo.PageSize = pageSize
			}
		}
		if pageInfo.PageSize < 1 {
			pageInfo.PageSize = ItemsPerPage
		}
	}

	pageInfo.PageSize = min(pageInfo.PageSize, 100)

	return pageInfo
}
