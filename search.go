package linkwarden

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

// SearchOptions filters/paginates SearchService.Links.
type SearchOptions struct {
	// SearchQueryString is the text to search for. Besides words it takes operators
	// like tag:go or before:2026-01-01. Linkwarden v2.18 and later also support exact
	// phrases in double quotes, OR, AND, parentheses, and ! to leave out a word, phrase
	// or group. A search with too many OR combinations fails with a 400 APIError. All of
	// this needs Meilisearch; without it, the text is matched as it is.
	SearchQueryString string
	// Sort is one of the Sort constants. It's left nil to omit the query parameter and
	// let the API pick its default.
	Sort *int
	// Cursor is the LinkPage.NextCursor of the previous page, or 0 for the first page.
	Cursor int
}

func (o SearchOptions) toQuery() url.Values {
	q := url.Values{}
	setIfNonEmpty(q, "searchQueryString", o.SearchQueryString)
	if o.Sort != nil {
		q.Set("sort", strconv.Itoa(*o.Sort))
	}
	setIfPositive(q, "cursor", o.Cursor)

	return q
}

// LinkPage is one page of links.
type LinkPage struct {
	Links []Link
	// NextCursor is the Cursor to request the next page with. It's 0 on the last page.
	NextCursor int
}

// SearchService accesses the /api/v1/search endpoint.
type SearchService struct {
	c *Client
}

// Links returns one page of links matching opts.SearchQueryString. It returns nil
// when nothing matches. To read more than one page, use LinksPage.
func (s *SearchService) Links(ctx context.Context, opts SearchOptions) ([]Link, error) {
	page, err := s.LinksPage(ctx, opts)
	if err != nil {
		return nil, err
	}

	return page.Links, nil
}

// LinksPage is like Links, but also returns the cursor of the next page. Set
// opts.Cursor to it to continue, until it's 0.
func (s *SearchService) LinksPage(ctx context.Context, opts SearchOptions) (*LinkPage, error) {
	return s.c.linkPage(ctx, "/api/v1/search", opts.toQuery())
}

// linkPage requests one page of links from path, which must answer like
// /api/v1/search does.
func (c *Client) linkPage(ctx context.Context, path string, query url.Values) (*LinkPage, error) {
	_, body, err := c.request(ctx, requestOptions{
		method: http.MethodGet,
		path:   path,
		query:  query,
	})
	if err != nil {
		return nil, err
	}

	return decodeLinkPage(body)
}

// decodeLinkPage reads a page of links out of a /api/v1/search response. With no
// matches the API sends "data": [] instead of {"links": [...]}, so that returns an
// empty page.
func decodeLinkPage(body []byte) (*LinkPage, error) {
	raw, err := decodeDataEnvelope[json.RawMessage](body)
	if err != nil {
		return nil, err
	}

	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		return &LinkPage{}, nil
	}

	var data struct {
		// Null on the last page, which leaves it at 0.
		NextCursor int    `json:"nextCursor"`
		Links      []Link `json:"links"`
	}
	if err := decodeJSON(raw, &data); err != nil {
		return nil, err
	}

	return &LinkPage{Links: data.Links, NextCursor: data.NextCursor}, nil
}
