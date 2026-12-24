package linkwarden

import (
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
)

// ArchiveFormat identifies the format of an archived file, as used by
// ArchivesService.Get and ArchivesService.Upload.
type ArchiveFormat int

const (
	ArchiveFormatPNG             ArchiveFormat = 0
	ArchiveFormatJPEG            ArchiveFormat = 1
	ArchiveFormatPDF             ArchiveFormat = 2
	ArchiveFormatReadabilityJSON ArchiveFormat = 3
	ArchiveFormatMonolithHTML    ArchiveFormat = 4
)

// ArchiveFile is a binary archive file retrieved from ArchivesService.Get. Filename
// is best-effort, populated only if the server sends a Content-Disposition header.
type ArchiveFile struct {
	Data        []byte
	ContentType string
	Filename    string
}

// ArchivesService accesses the /api/v1/archives endpoints.
type ArchivesService struct {
	c *Client
}

// Get downloads a link's archived file in the given format. If preview is true it
// returns the preview image instead. The whole file is read into memory.
func (s *ArchivesService) Get(ctx context.Context, linkID int, format ArchiveFormat, preview bool) (*ArchiveFile, error) {
	q := url.Values{}
	q.Set("format", strconv.Itoa(int(format)))
	if preview {
		q.Set("preview", "true")
	}

	resp, body, err := s.c.request(ctx, requestOptions{
		method: http.MethodGet,
		path:   "/api/v1/archives/" + strconv.Itoa(linkID),
		query:  q,
	})
	if err != nil {
		return nil, err
	}

	file := &ArchiveFile{
		Data:        body,
		ContentType: resp.Header.Get("Content-Type"),
	}

	if _, params, perr := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); perr == nil {
		file.Filename = params["filename"]
	}

	return file, nil
}

// Upload attaches a local file as the archive (or preview, if preview is true) for
// an existing link, returning the link with its updated archive fields.
func (s *ArchivesService) Upload(ctx context.Context, linkID int, format ArchiveFormat, preview bool, filename string, r io.Reader) (*Link, error) {
	body, contentType, err := buildMultipartBody(nil, "file", filename, r)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("format", strconv.Itoa(int(format)))
	if preview {
		q.Set("preview", "true")
	}

	_, respBody, err := s.c.request(ctx, requestOptions{
		method:      http.MethodPost,
		path:        "/api/v1/archives/" + strconv.Itoa(linkID),
		query:       q,
		rawBody:     body,
		contentType: contentType,
	})
	if err != nil {
		return nil, err
	}

	link, err := decodeResponseEnvelope[Link](respBody)
	if err != nil {
		return nil, err
	}

	return &link, nil
}

// UploadStandalone uploads a local file as a new link's archive, creating the link
// in the process. linkURL may be empty. To also set the link's name, collection or tags,
// use UploadLink.
func (s *ArchivesService) UploadStandalone(ctx context.Context, format ArchiveFormat, preview bool, linkURL, filename string, r io.Reader) (*Link, error) {
	return s.UploadLink(ctx, format, filename, r, UploadLinkOptions{URL: linkURL, Preview: preview})
}

// UploadLinkOptions sets the details of the link ArchivesService.UploadLink creates.
// Every field is optional. The ones other than URL and Preview require Linkwarden v2.18
// or later; earlier versions reject or ignore them.
type UploadLinkOptions struct {
	// URL is the address of the page the file was saved from. Without one, the file is
	// a link of its own.
	URL string
	// Name defaults to the title of the page at URL or, without a URL, to the filename.
	Name        string
	Description string
	// CollectionID is the collection to save the link in. Without it or CollectionName,
	// the link goes to the user's "Unorganized" collection.
	CollectionID int
	// CollectionName saves the link in a new collection with this name, even if there
	// already is one. It's ignored when CollectionID is set.
	CollectionName string
	// Tags are the names of the link's tags. Tags that don't exist yet are created.
	Tags []string
	// Preview uploads the file as the link's preview image instead of its archive.
	Preview bool
}

func (o UploadLinkOptions) toFields() url.Values {
	fields := url.Values{}
	setIfNonEmpty(fields, "url", o.URL)
	setIfNonEmpty(fields, "name", o.Name)
	setIfNonEmpty(fields, "description", o.Description)
	setIfPositive(fields, "collectionId", o.CollectionID)
	setIfNonEmpty(fields, "collectionName", o.CollectionName)
	for _, tag := range o.Tags {
		fields.Add("tags", tag)
	}

	return fields
}

// UploadLink creates a new link from a local file, such as a PDF, an image or a
// self-contained HTML page, with the details in opts. If the user prevents duplicate
// links, Linkwarden v2.18 and later answer an opts.URL that's already saved with a 409
// APIError (see IsConflict).
func (s *ArchivesService) UploadLink(ctx context.Context, format ArchiveFormat, filename string, r io.Reader, opts UploadLinkOptions) (*Link, error) {
	body, contentType, err := buildMultipartBody(opts.toFields(), "file", filename, r)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("format", strconv.Itoa(int(format)))
	if opts.Preview {
		q.Set("preview", "true")
	}

	_, respBody, err := s.c.request(ctx, requestOptions{
		method:      http.MethodPost,
		path:        "/api/v1/archives",
		query:       q,
		rawBody:     body,
		contentType: contentType,
	})
	if err != nil {
		return nil, err
	}

	link, err := decodeResponseEnvelope[Link](respBody)
	if err != nil {
		return nil, err
	}

	return &link, nil
}
