package linkwarden

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// testPNG returns a small, valid PNG image to upload as an archive.
func testPNG(t *testing.T) []byte {
	t.Helper()
	assert := require.New(t)

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := range 4 {
		for y := range 4 {
			img.Set(x, y, color.RGBA{R: 245, G: 158, B: 11, A: 255})
		}
	}

	var buf bytes.Buffer
	assert.NoError(png.Encode(&buf, img))

	return buf.Bytes()
}

func TestArchivesServiceUpload(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	collection := createTestCollection(t, client)
	link := createTestLink(t, client, collection.ID)

	// Act
	updated, err := client.Archives.Upload(t.Context(), link.ID, ArchiveFormatPNG, false, "screenshot.png", bytes.NewReader(testPNG(t)))

	// Assert
	assert.NoError(err)
	assert.Equal(link.ID, updated.ID)
	assert.NotEmpty(updated.Image)
}

func TestArchivesServiceGet(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	collection := createTestCollection(t, client)
	link := createTestLink(t, client, collection.ID)
	data := testPNG(t)
	_, err := client.Archives.Upload(t.Context(), link.ID, ArchiveFormatPNG, false, "screenshot.png", bytes.NewReader(data))
	assert.NoError(err)

	// Act
	file, err := client.Archives.Get(t.Context(), link.ID, ArchiveFormatPNG, false)

	// Assert
	assert.NoError(err)
	assert.Equal("image/png", file.ContentType)
	assert.Equal(data, file.Data)
}

func TestArchivesServiceGetInaccessible(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)

	// Act
	_, err := client.Archives.Get(t.Context(), 999999999, ArchiveFormatPNG, false)

	// Assert
	assert.Error(err)
	var apiErr *APIError
	assert.ErrorAs(err, &apiErr)
}

func TestArchivesServiceUploadStandalone(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	url := uniqueURL()

	// Act
	link, err := client.Archives.UploadStandalone(t.Context(), ArchiveFormatPNG, false, url, "screenshot.png", bytes.NewReader(testPNG(t)))

	// Assert
	assert.NoError(err)
	t.Cleanup(func() { _ = client.Links.Delete(t.Context(), link.ID) })
	assert.NotZero(link.ID)
	assert.Equal(url, link.URL)
}

// A file without a recognisable extension is uploaded with its sniffed type, since the
// API rejects application/octet-stream parts.
func TestArchivesServiceUploadSniffsContentType(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	link := createTestLink(t, client, createTestCollection(t, client).ID)
	data := testPNG(t)

	// Act
	_, err := client.Archives.Upload(t.Context(), link.ID, ArchiveFormatPNG, false, "screenshot", bytes.NewReader(data))

	// Assert
	assert.NoError(err)
	file, err := client.Archives.Get(t.Context(), link.ID, ArchiveFormatPNG, false)
	assert.NoError(err)
	assert.Equal(data, file.Data)
}

func TestArchivesServiceUploadLink(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	collection := createTestCollection(t, client)
	name, tags := uniqueName("upload"), []string{uniqueName("tag"), uniqueName("tag")}

	// Act
	link, err := client.Archives.UploadLink(t.Context(), ArchiveFormatPNG, "screenshot.png", bytes.NewReader(testPNG(t)), UploadLinkOptions{
		URL:          uniqueURL(),
		Name:         name,
		Description:  "Uploaded by a test",
		CollectionID: collection.ID,
		Tags:         tags,
	})

	// Assert
	assert.NoError(err)
	t.Cleanup(func() { _ = client.Links.Delete(t.Context(), link.ID) })
	var got []string
	for _, tag := range link.Tags {
		t.Cleanup(func() { _ = client.Tags.Delete(t.Context(), tag.ID) })
		got = append(got, tag.Name)
	}
	assert.Equal(name, link.Name)
	assert.Equal("Uploaded by a test", link.Description)
	assert.Equal(collection.ID, link.CollectionID)
	assert.ElementsMatch(tags, got)
	assert.NotEmpty(link.Image)
}

func TestArchivesServiceUploadLinkHTMLWithoutURL(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	collection := createTestCollection(t, client)
	page := "<!DOCTYPE html><html><head><title>Saved</title></head><body>Hello</body></html>"

	// Act
	link, err := client.Archives.UploadLink(t.Context(), ArchiveFormatMonolithHTML, "page.html", strings.NewReader(page), UploadLinkOptions{
		CollectionID: collection.ID,
	})

	// Assert
	assert.NoError(err)
	t.Cleanup(func() { _ = client.Links.Delete(t.Context(), link.ID) })
	assert.Equal(LinkTypeMonolith, link.Type)
	assert.Equal("page.html", link.Name)
	assert.Empty(link.URL)
	assert.NotEmpty(link.Monolith)
}

func TestArchivesServiceUploadLinkInNewCollection(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)
	name := uniqueName("collection")

	// Act
	link, err := client.Archives.UploadLink(t.Context(), ArchiveFormatPNG, "screenshot.png", bytes.NewReader(testPNG(t)), UploadLinkOptions{
		CollectionName: name,
	})

	// Assert
	assert.NoError(err)
	t.Cleanup(func() { _ = client.Collections.Delete(t.Context(), link.CollectionID) })
	assert.Equal(name, link.Collection.Name)
}

func TestArchivesServiceUploadStandaloneWithoutURL(t *testing.T) {
	// Arrange
	assert := require.New(t)
	client := newTestClient(t)

	// Act
	link, err := client.Archives.UploadStandalone(t.Context(), ArchiveFormatPNG, false, "", "screenshot.png", bytes.NewReader(testPNG(t)))

	// Assert
	assert.NoError(err)
	t.Cleanup(func() { _ = client.Links.Delete(t.Context(), link.ID) })
	assert.Equal(LinkTypeImage, link.Type)
}
