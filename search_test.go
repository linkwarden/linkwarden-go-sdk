package linkwarden

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSearchServiceLinks(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	collection := createTestCollection(t, client)
	// One word with no separators, so the search can't match other links on a shared prefix.
	word := strings.ReplaceAll(uniqueName("searchable"), "-", "")
	link, err := client.Links.Create(t.Context(), CreateLinkRequest{
		Name:       word,
		URL:        uniqueURL(),
		Collection: Collection{ID: collection.ID},
	})
	assert.NoError(err)
	t.Cleanup(func() { _ = client.Links.Delete(t.Context(), link.ID) })

	// Act
	// New links reach the search index asynchronously, so retry until it finds one.
	var found []Link
	assert.Eventually(func() bool {
		links, err := client.Search.Links(t.Context(), SearchOptions{SearchQueryString: word})
		if err != nil {
			return false
		}
		found = links

		return len(links) > 0
	}, time.Minute, time.Second)

	// Assert
	assert.Equal([]int{link.ID}, linkIDs(found))
}

func TestSearchServiceLinksNoMatches(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)

	// One made-up word: Meilisearch matches each word of a query on its own, so a real
	// word like "nothing" can match the archived text of some link.
	query := strings.ReplaceAll(uniqueName("zqxjv"), "-", "")

	// Act
	links, err := client.Search.Links(t.Context(), SearchOptions{SearchQueryString: query})

	// Assert
	assert.NoError(err)
	assert.Empty(links)
}

// createSearchableLinks saves count links named after one made-up word in a new
// collection, and waits until searching for that word finds them all.
func createSearchableLinks(t *testing.T, c *Client, count int) (word string, ids []int) {
	t.Helper()
	assert := require.New(t)

	collection := createTestCollection(t, c)
	word = strings.ReplaceAll(uniqueName("paged"), "-", "")
	for range count {
		link, err := c.Links.Create(t.Context(), CreateLinkRequest{
			Name:       word,
			URL:        uniqueURL(),
			Collection: Collection{ID: collection.ID},
		})
		assert.NoError(err)
		t.Cleanup(func() { _ = c.Links.Delete(t.Context(), link.ID) })
		ids = append(ids, link.ID)
	}

	assert.Eventually(func() bool {
		found, _ := collectPages(t, func(cursor int) (*LinkPage, error) {
			return c.Search.LinksPage(t.Context(), SearchOptions{SearchQueryString: word, Cursor: cursor})
		})

		return len(found) == count
	}, 2*time.Minute, time.Second)

	return word, ids
}

// collectPages follows NextCursor from the first page to the last, returning the IDs of
// all links and the number of pages.
func collectPages(t *testing.T, next func(cursor int) (*LinkPage, error)) (ids []int, pages int) {
	t.Helper()
	assert := require.New(t)

	cursor := 0
	for {
		page, err := next(cursor)
		assert.NoError(err)
		ids = append(ids, linkIDs(page.Links)...)
		pages++
		if page.NextCursor == 0 {
			return ids, pages
		}
		assert.Less(pages, 20, "NextCursor never reached the last page")
		cursor = page.NextCursor
	}
}

func TestSearchServiceLinksPage(t *testing.T) {
	client := newTestClient(t)
	word, want := createSearchableLinks(t, client, 7)

	for name, sort := range map[string]*int{
		"DefaultSort": nil,
		"OldestFirst": new(SortDateOldestFirst),
		"BestMatch":   new(SortBestMatch),
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			assert := require.New(t)

			// Act
			got, pages := collectPages(t, func(cursor int) (*LinkPage, error) {
				return client.Search.LinksPage(t.Context(), SearchOptions{SearchQueryString: word, Sort: sort, Cursor: cursor})
			})

			// Assert
			assert.Equal(2, pages)
			assert.ElementsMatch(want, got)
		})
	}
}

func TestSearchServiceLinksBestMatch(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	collection := createTestCollection(t, client)
	word := strings.ReplaceAll(uniqueName("ranked"), "-", "")
	var ids []int
	// The first link has the word in its name, the newer one only in its description.
	for _, req := range []CreateLinkRequest{{Name: word}, {Name: uniqueName("link"), Description: word}} {
		req.URL = uniqueURL()
		req.Collection = Collection{ID: collection.ID}
		link, err := client.Links.Create(t.Context(), req)
		assert.NoError(err)
		t.Cleanup(func() { _ = client.Links.Delete(t.Context(), link.ID) })
		ids = append(ids, link.ID)
	}

	// Act
	var found []Link
	assert.Eventually(func() bool {
		links, err := client.Search.Links(t.Context(), SearchOptions{SearchQueryString: word, Sort: new(SortBestMatch)})
		found = links

		return err == nil && len(links) == len(ids)
	}, time.Minute, time.Second)

	// Assert
	assert.Equal(ids, linkIDs(found))
}

func TestDecodeLinkPage(t *testing.T) {
	tests := map[string]struct {
		body string
		want LinkPage
	}{
		"MorePages": {
			body: `{"data":{"links":[{"id":1}],"nextCursor":50}}`,
			want: LinkPage{Links: []Link{{ID: 1}}, NextCursor: 50},
		},
		"LastPage": {
			body: `{"data":{"links":[{"id":1}],"nextCursor":null}}`,
			want: LinkPage{Links: []Link{{ID: 1}}},
		},
		"NoMatches": {body: `{"data":[]}`, want: LinkPage{}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			assert := require.New(t)

			// Act
			got, err := decodeLinkPage([]byte(tt.body))

			// Assert
			assert.NoError(err)
			assert.Equal(tt.want, *got)
		})
	}
}
