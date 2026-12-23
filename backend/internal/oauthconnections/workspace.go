package oauthconnections

// Read-only workspace clients: Google Calendar/Drive, Microsoft
// Calendar/OneDrive (Graph), and Feishu Drive docs listing. Tokens come
// from the vault under calendar.read / drive.read / files.read / docs.read
// and are sent only in the Authorization header to pinned provider hosts.
// File downloads are bounded by the client's response-size limit.

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CalendarEvent is a normalized calendar entry. Start/End are RFC3339
// where the provider supplies an offset; Microsoft may return a local
// date-time plus TimeZone instead.
type CalendarEvent struct {
	ID          string
	Summary     string
	Description string
	Location    string
	Start       string
	End         string
	TimeZone    string
	URL         string
	Organizer   string
}

// DriveFile is file metadata from Google Drive or OneDrive.
type DriveFile struct {
	ID         string
	Name       string
	MimeType   string
	Size       int64
	ModifiedAt string
	URL        string
	IsFolder   bool
}

// DriveFileContent is a downloaded file plus its metadata.
type DriveFileContent struct {
	File    DriveFile
	Content []byte
}

// DocEntry is one Feishu Drive item (doc/sheet/file/folder).
type DocEntry struct {
	Token      string
	Name       string
	Type       string
	URL        string
	ModifiedAt string
	OwnerID    string
}

// validOpaqueID accepts provider ids (calendar/file/event tokens): no
// slashes, whitespace, or control characters, bounded length.
func validOpaqueID(s string) bool {
	if s == "" || len(s) > 512 {
		return false
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f || r == '/' || r == '\\' || r == '?' || r == '#' {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- Google

// GoogleClient reads Google Calendar and Drive.
type GoogleClient struct {
	core      httpCore
	token     string
	calBase   string
	driveBase string
}

func NewGoogleClient(token string, opts ...ClientOption) (*GoogleClient, error) {
	if err := requireToken(token); err != nil {
		return nil, err
	}
	return &GoogleClient{
		core:      newCore("google", opts),
		token:     token,
		calBase:   "https://www.googleapis.com/calendar/v3",
		driveBase: "https://www.googleapis.com/drive/v3",
	}, nil
}

func (c *GoogleClient) call(ctx context.Context, base, path string, q url.Values, out any) ([]byte, error) {
	raw, err := joinURL(base, path)
	if err != nil {
		return nil, err
	}
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	if out == nil {
		return c.core.do(ctx, "GET", raw, "Bearer "+c.token, nil, nil)
	}
	return nil, c.core.doJSON(ctx, "GET", raw, "Bearer "+c.token, nil, nil, out)
}

type googleEvent struct {
	ID          string `json:"id"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Location    string `json:"location"`
	HTMLLink    string `json:"htmlLink"`
	Start       struct {
		DateTime string `json:"dateTime"`
		Date     string `json:"date"`
		TimeZone string `json:"timeZone"`
	} `json:"start"`
	End struct {
		DateTime string `json:"dateTime"`
		Date     string `json:"date"`
	} `json:"end"`
	Organizer struct {
		Email string `json:"email"`
	} `json:"organizer"`
}

func (e googleEvent) normalize() CalendarEvent {
	start := e.Start.DateTime
	if start == "" {
		start = e.Start.Date
	}
	end := e.End.DateTime
	if end == "" {
		end = e.End.Date
	}
	return CalendarEvent{ID: e.ID, Summary: e.Summary, Description: e.Description,
		Location: e.Location, Start: start, End: end, TimeZone: e.Start.TimeZone,
		URL: e.HTMLLink, Organizer: e.Organizer.Email}
}

// ListEvents lists events on a calendar ("primary" when empty) between
// timeMin and timeMax (either may be zero), soonest first.
func (c *GoogleClient) ListEvents(ctx context.Context, calendarID string, timeMin, timeMax time.Time, limit int) ([]CalendarEvent, error) {
	if calendarID == "" {
		calendarID = "primary"
	}
	if !validOpaqueID(calendarID) {
		return nil, errors.New("oauthconnections: invalid calendar id")
	}
	q := url.Values{
		"maxResults":   {strconv.Itoa(clampLimit(limit, 50, 250))},
		"singleEvents": {"true"},
		"orderBy":      {"startTime"},
	}
	if !timeMin.IsZero() {
		q.Set("timeMin", timeMin.UTC().Format(time.RFC3339))
	}
	if !timeMax.IsZero() {
		q.Set("timeMax", timeMax.UTC().Format(time.RFC3339))
	}
	var resp struct {
		Items []googleEvent `json:"items"`
	}
	if _, err := c.call(ctx, c.calBase, "calendars/"+url.PathEscape(calendarID)+"/events", q, &resp); err != nil {
		return nil, err
	}
	out := make([]CalendarEvent, 0, len(resp.Items))
	for _, e := range resp.Items {
		out = append(out, e.normalize())
	}
	return out, nil
}

// GetEvent reads one calendar event.
func (c *GoogleClient) GetEvent(ctx context.Context, calendarID, eventID string) (CalendarEvent, error) {
	if calendarID == "" {
		calendarID = "primary"
	}
	if !validOpaqueID(calendarID) || !validOpaqueID(eventID) {
		return CalendarEvent{}, errors.New("oauthconnections: invalid calendar/event id")
	}
	var e googleEvent
	p := "calendars/" + url.PathEscape(calendarID) + "/events/" + url.PathEscape(eventID)
	if _, err := c.call(ctx, c.calBase, p, nil, &e); err != nil {
		return CalendarEvent{}, err
	}
	return e.normalize(), nil
}

type googleFile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	MimeType     string `json:"mimeType"`
	Size         string `json:"size"`
	ModifiedTime string `json:"modifiedTime"`
	WebViewLink  string `json:"webViewLink"`
}

func (f googleFile) normalize() DriveFile {
	size, _ := strconv.ParseInt(f.Size, 10, 64)
	return DriveFile{ID: f.ID, Name: f.Name, MimeType: f.MimeType, Size: size,
		ModifiedAt: f.ModifiedTime, URL: f.WebViewLink,
		IsFolder: f.MimeType == "application/vnd.google-apps.folder"}
}

const googleFileFields = "id,name,mimeType,size,modifiedTime,webViewLink"

// ListDriveFiles lists Drive files, optionally filtered by a Drive query
// expression (e.g. "name contains 'report' and trashed = false"). The
// query is passed through as a parameter, never interpolated into the URL
// path, and is length-bounded.
func (c *GoogleClient) ListDriveFiles(ctx context.Context, query string, limit int) ([]DriveFile, error) {
	if len(query) > 1000 {
		return nil, errors.New("oauthconnections: drive query too long")
	}
	q := url.Values{
		"pageSize": {strconv.Itoa(clampLimit(limit, 50, 100))},
		"fields":   {"files(" + googleFileFields + ")"},
		"orderBy":  {"modifiedTime desc"},
	}
	if query != "" {
		q.Set("q", query)
	}
	var resp struct {
		Files []googleFile `json:"files"`
	}
	if _, err := c.call(ctx, c.driveBase, "files", q, &resp); err != nil {
		return nil, err
	}
	out := make([]DriveFile, 0, len(resp.Files))
	for _, f := range resp.Files {
		out = append(out, f.normalize())
	}
	return out, nil
}

// GetDriveFile reads Drive file metadata.
func (c *GoogleClient) GetDriveFile(ctx context.Context, fileID string) (DriveFile, error) {
	if !validOpaqueID(fileID) {
		return DriveFile{}, errors.New("oauthconnections: invalid file id")
	}
	var f googleFile
	q := url.Values{"fields": {googleFileFields}}
	if _, err := c.call(ctx, c.driveBase, "files/"+url.PathEscape(fileID), q, &f); err != nil {
		return DriveFile{}, err
	}
	return f.normalize(), nil
}

// ReadDriveFile downloads a Drive file (bounded by the response limit).
// Native Google Docs/Sheets/Slides are exported as plain text/CSV/text.
func (c *GoogleClient) ReadDriveFile(ctx context.Context, fileID string) (DriveFileContent, error) {
	meta, err := c.GetDriveFile(ctx, fileID)
	if err != nil {
		return DriveFileContent{}, err
	}
	if meta.IsFolder {
		return DriveFileContent{}, errors.New("oauthconnections: cannot download a folder")
	}
	var data []byte
	if strings.HasPrefix(meta.MimeType, "application/vnd.google-apps.") {
		exportMime := "text/plain"
		if strings.HasSuffix(meta.MimeType, "spreadsheet") {
			exportMime = "text/csv"
		}
		q := url.Values{"mimeType": {exportMime}}
		data, err = c.call(ctx, c.driveBase, "files/"+url.PathEscape(fileID)+"/export", q, nil)
	} else {
		q := url.Values{"alt": {"media"}}
		data, err = c.call(ctx, c.driveBase, "files/"+url.PathEscape(fileID), q, nil)
	}
	if err != nil {
		return DriveFileContent{}, err
	}
	return DriveFileContent{File: meta, Content: data}, nil
}

// ------------------------------------------------------------- Microsoft

// MicrosoftClient reads Microsoft 365 calendar and OneDrive via Graph.
type MicrosoftClient struct {
	core  httpCore
	token string
	base  string
}

func NewMicrosoftClient(token string, opts ...ClientOption) (*MicrosoftClient, error) {
	if err := requireToken(token); err != nil {
		return nil, err
	}
	return &MicrosoftClient{core: newCore("microsoft", opts), token: token,
		base: "https://graph.microsoft.com/v1.0"}, nil
}

func (c *MicrosoftClient) call(ctx context.Context, path string, q url.Values, out any) ([]byte, error) {
	raw, err := joinURL(c.base, path)
	if err != nil {
		return nil, err
	}
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	if out == nil {
		return c.core.do(ctx, "GET", raw, "Bearer "+c.token, nil, nil)
	}
	return nil, c.core.doJSON(ctx, "GET", raw, "Bearer "+c.token, nil, nil, out)
}

type msEvent struct {
	ID       string `json:"id"`
	Subject  string `json:"subject"`
	BodyPrev string `json:"bodyPreview"`
	WebLink  string `json:"webLink"`
	Location struct {
		DisplayName string `json:"displayName"`
	} `json:"location"`
	Start struct {
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"start"`
	End struct {
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"end"`
	Organizer struct {
		EmailAddress struct {
			Address string `json:"address"`
		} `json:"emailAddress"`
	} `json:"organizer"`
}

func (e msEvent) normalize() CalendarEvent {
	return CalendarEvent{ID: e.ID, Summary: e.Subject, Description: e.BodyPrev,
		Location: e.Location.DisplayName, Start: e.Start.DateTime, End: e.End.DateTime,
		TimeZone: e.Start.TimeZone, URL: e.WebLink, Organizer: e.Organizer.EmailAddress.Address}
}

// ListEvents lists events in [start, end] via calendarView (expands
// recurring events). Both bounds are required by Graph.
func (c *MicrosoftClient) ListEvents(ctx context.Context, start, end time.Time, limit int) ([]CalendarEvent, error) {
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return nil, errors.New("oauthconnections: event window requires start < end")
	}
	q := url.Values{
		"startDateTime": {start.UTC().Format(time.RFC3339)},
		"endDateTime":   {end.UTC().Format(time.RFC3339)},
		"$top":          {strconv.Itoa(clampLimit(limit, 50, 250))},
		"$orderby":      {"start/dateTime"},
		"$select":       {"id,subject,bodyPreview,location,start,end,webLink,organizer"},
	}
	var resp struct {
		Value []msEvent `json:"value"`
	}
	if _, err := c.call(ctx, "me/calendarView", q, &resp); err != nil {
		return nil, err
	}
	out := make([]CalendarEvent, 0, len(resp.Value))
	for _, e := range resp.Value {
		out = append(out, e.normalize())
	}
	return out, nil
}

// GetEvent reads one event by id.
func (c *MicrosoftClient) GetEvent(ctx context.Context, eventID string) (CalendarEvent, error) {
	if !validOpaqueID(eventID) {
		return CalendarEvent{}, errors.New("oauthconnections: invalid event id")
	}
	var e msEvent
	if _, err := c.call(ctx, "me/events/"+url.PathEscape(eventID), nil, &e); err != nil {
		return CalendarEvent{}, err
	}
	return e.normalize(), nil
}

type msItem struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	ModifiedTime string `json:"lastModifiedDateTime"`
	WebURL       string `json:"webUrl"`
	File         *struct {
		MimeType string `json:"mimeType"`
	} `json:"file"`
	Folder *struct {
		ChildCount int `json:"childCount"`
	} `json:"folder"`
}

func (f msItem) normalize() DriveFile {
	mime := ""
	if f.File != nil {
		mime = f.File.MimeType
	}
	return DriveFile{ID: f.ID, Name: f.Name, MimeType: mime, Size: f.Size,
		ModifiedAt: f.ModifiedTime, URL: f.WebURL, IsFolder: f.Folder != nil}
}

// ListFiles lists OneDrive children of a folder (root when folderID empty).
func (c *MicrosoftClient) ListFiles(ctx context.Context, folderID string, limit int) ([]DriveFile, error) {
	path := "me/drive/root/children"
	if folderID != "" {
		if !validOpaqueID(folderID) {
			return nil, errors.New("oauthconnections: invalid folder id")
		}
		path = "me/drive/items/" + url.PathEscape(folderID) + "/children"
	}
	q := url.Values{
		"$top":    {strconv.Itoa(clampLimit(limit, 50, 200))},
		"$select": {"id,name,size,lastModifiedDateTime,webUrl,file,folder"},
	}
	var resp struct {
		Value []msItem `json:"value"`
	}
	if _, err := c.call(ctx, path, q, &resp); err != nil {
		return nil, err
	}
	out := make([]DriveFile, 0, len(resp.Value))
	for _, f := range resp.Value {
		out = append(out, f.normalize())
	}
	return out, nil
}

// GetFile reads OneDrive item metadata.
func (c *MicrosoftClient) GetFile(ctx context.Context, itemID string) (DriveFile, error) {
	if !validOpaqueID(itemID) {
		return DriveFile{}, errors.New("oauthconnections: invalid item id")
	}
	var f msItem
	if _, err := c.call(ctx, "me/drive/items/"+url.PathEscape(itemID), nil, &f); err != nil {
		return DriveFile{}, err
	}
	return f.normalize(), nil
}

// ReadFile downloads a OneDrive file (bounded by the response limit).
// Graph answers /content with a redirect to a pre-authenticated download
// URL on another host; redirects are disabled in this package so the
// bearer token can never follow one, which means large-file download via
// that redirect is intentionally not supported here — a 302 surfaces as
// ProviderError{Status:302} for the caller to handle out of band.
func (c *MicrosoftClient) ReadFile(ctx context.Context, itemID string) (DriveFileContent, error) {
	meta, err := c.GetFile(ctx, itemID)
	if err != nil {
		return DriveFileContent{}, err
	}
	if meta.IsFolder {
		return DriveFileContent{}, errors.New("oauthconnections: cannot download a folder")
	}
	data, err := c.call(ctx, "me/drive/items/"+url.PathEscape(itemID)+"/content", nil, nil)
	if err != nil {
		return DriveFileContent{}, err
	}
	return DriveFileContent{File: meta, Content: data}, nil
}

// ---------------------------------------------------------------- Feishu

// FeishuClient lists Feishu (Lark) Drive documents with a user or tenant
// access token.
type FeishuClient struct {
	core  httpCore
	token string
	base  string
}

func NewFeishuClient(token string, opts ...ClientOption) (*FeishuClient, error) {
	if err := requireToken(token); err != nil {
		return nil, err
	}
	return &FeishuClient{core: newCore("feishu", opts), token: token,
		base: "https://open.feishu.cn/open-apis"}, nil
}

// feishuEnvelope is Feishu's standard response wrapper; code != 0 is an
// error even on HTTP 200. The msg field is not propagated (it can echo
// request data).
type feishuEnvelope struct {
	Code int `json:"code"`
}

func (c *FeishuClient) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	raw, err := joinURL(c.base, path)
	if err != nil {
		return err
	}
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	data, err := c.core.do(ctx, method, raw, "Bearer "+c.token, nil, body)
	if err != nil {
		return err
	}
	var env feishuEnvelope
	if err := jsonUnmarshal(data, &env); err != nil {
		return errors.New("oauthconnections: decode feishu response")
	}
	if env.Code != 0 {
		return &ProviderError{Provider: "feishu", Status: env.Code}
	}
	if out != nil {
		if err := jsonUnmarshal(data, out); err != nil {
			return errors.New("oauthconnections: decode feishu response")
		}
	}
	return nil
}

// ListDocs lists Drive items in a folder (root when folderToken empty).
func (c *FeishuClient) ListDocs(ctx context.Context, folderToken string, limit int) ([]DocEntry, error) {
	if folderToken != "" && !validOpaqueID(folderToken) {
		return nil, errors.New("oauthconnections: invalid folder token")
	}
	q := url.Values{"page_size": {strconv.Itoa(clampLimit(limit, 50, 200))}}
	if folderToken != "" {
		q.Set("folder_token", folderToken)
	}
	var resp struct {
		Data struct {
			Files []struct {
				Token        string `json:"token"`
				Name         string `json:"name"`
				Type         string `json:"type"`
				URL          string `json:"url"`
				ModifiedTime string `json:"modified_time"`
				OwnerID      string `json:"owner_id"`
			} `json:"files"`
		} `json:"data"`
	}
	if err := c.call(ctx, "GET", "drive/v1/files", q, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]DocEntry, 0, len(resp.Data.Files))
	for _, f := range resp.Data.Files {
		out = append(out, DocEntry{Token: f.Token, Name: f.Name, Type: f.Type,
			URL: f.URL, ModifiedAt: f.ModifiedTime, OwnerID: f.OwnerID})
	}
	return out, nil
}
