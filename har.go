package charly

import (
	"encoding/base64"
	"fmt"
	"mime"
	"strings"
	"time"
)

// HAR is the top-level HTTP Archive structure.
type HAR struct {
	Log HARLog `json:"log"`
}

// HARLog contains the HAR version and entries.
type HARLog struct {
	Version string     `json:"version"`
	Creator HARCreator `json:"creator"`
	Entries []HAREntry `json:"entries"`
}

// HARCreator identifies the tool that created the HAR.
type HARCreator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// HAREntry is a single HTTP transaction in HAR format.
type HAREntry struct {
	StartedDateTime string      `json:"startedDateTime"`
	Time            float64     `json:"time"`
	Request         HARRequest  `json:"request"`
	Response        HARResponse `json:"response"`
	Timings         HARTimings  `json:"timings"`
	ServerIPAddress string      `json:"serverIPAddress,omitempty"`
	Connection      string      `json:"connection,omitempty"`
}

// HARRequest is the request portion of a HAR entry.
type HARRequest struct {
	Method      string            `json:"method"`
	URL         string            `json:"url"`
	HTTPVersion string            `json:"httpVersion"`
	Headers     []HARNameValue    `json:"headers"`
	QueryString []HARNameValue    `json:"queryString"`
	PostData    *HARPostData      `json:"postData,omitempty"`
	HeadersSize int               `json:"headersSize"`
	BodySize    int               `json:"bodySize"`
}

// HARResponse is the response portion of a HAR entry.
type HARResponse struct {
	Status      int            `json:"status"`
	StatusText  string         `json:"statusText"`
	HTTPVersion string         `json:"httpVersion"`
	Headers     []HARNameValue `json:"headers"`
	Content     HARContent     `json:"content"`
	HeadersSize int            `json:"headersSize"`
	BodySize    int            `json:"bodySize"`
	RedirectURL string         `json:"redirectURL"`
}

// HARContent describes the response body.
type HARContent struct {
	Size     int    `json:"size"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text,omitempty"`
	Encoding string `json:"encoding,omitempty"`
}

// HARPostData describes the request body.
type HARPostData struct {
	MimeType string `json:"mimeType"`
	Text     string `json:"text,omitempty"`
}

// HARTimings contains timing info for a HAR entry.
type HARTimings struct {
	DNS     float64 `json:"dns"`
	Connect float64 `json:"connect"`
	SSL     float64 `json:"ssl"`
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
}

// HARNameValue is an alias for NameValuePair used in HAR structures.
type HARNameValue = NameValuePair

// ToHAR converts a Session to HAR format.
func (s *Session) ToHAR() *HAR {
	har := &HAR{
		Log: HARLog{
			Version: "1.2",
			Creator: HARCreator{
				Name:    "charly",
				Version: "0.1.0",
			},
			Entries: make([]HAREntry, 0, len(s.Transactions)),
		},
	}

	for _, txn := range s.Transactions {
		entry := txnToHAREntry(txn)
		har.Log.Entries = append(har.Log.Entries, entry)
	}

	return har
}

func txnToHAREntry(txn Transaction) HAREntry {
	meta := txn.Meta

	entry := HAREntry{
		StartedDateTime: meta.Times.Start,
		Time:            float64(meta.Durations.Total),
		Request:         buildHARRequest(meta, txn.RequestBody),
		Response:        buildHARResponse(meta, txn.ResponseBody),
		Timings:         buildHARTimings(meta.Durations),
	}

	// Extract server IP from remoteAddress (format: "host/ip" or "/ip")
	if addr := meta.RemoteAddress; addr != "" {
		if idx := strings.LastIndex(addr, "/"); idx >= 0 {
			entry.ServerIPAddress = addr[idx+1:]
		} else {
			entry.ServerIPAddress = addr
		}
	}

	// Connection ID
	for _, c := range meta.Connection {
		if c.Name == "Client Connection" {
			entry.Connection = c.Value
			break
		}
	}

	return entry
}

func filterHeaders(headers []NameValuePair) []HARNameValue {
	out := make([]HARNameValue, 0, len(headers))
	for _, h := range headers {
		if !strings.HasPrefix(h.Name, ":") {
			out = append(out, h)
		}
	}
	return out
}

func buildHARRequest(meta Meta, body []byte) HARRequest {
	url := buildURL(meta)

	req := HARRequest{
		Method:      meta.Method,
		URL:         url,
		HTTPVersion: meta.ProtocolVersion,
		Headers:     filterHeaders(meta.Request.Header.Headers),
		QueryString: parseQueryString(meta.Query),
		HeadersSize: meta.Request.Sizes.Headers,
		BodySize:    meta.Request.Sizes.Body,
	}

	if body != nil {
		mimeType := derefMime(meta.Request.MimeType)
		text, _ := bodyToText(body, mimeType)
		req.PostData = &HARPostData{
			MimeType: mimeType,
			Text:     text,
		}
	}

	return req
}

func buildHARResponse(meta Meta, body []byte) HARResponse {
	mimeType := derefMime(meta.Response.MimeType)

	content := HARContent{
		Size:     meta.Response.Sizes.Body,
		MimeType: mimeType,
	}

	if body != nil {
		content.Text, content.Encoding = bodyToText(body, mimeType)
		content.Size = len(body)
	}

	// Extract status text from firstLine or synthesize
	statusText := ""
	if meta.Response.Header.FirstLine != nil {
		parts := strings.SplitN(*meta.Response.Header.FirstLine, " ", 3)
		if len(parts) >= 3 {
			statusText = parts[2]
		}
	}

	// Try redirect URL from Location header
	redirectURL := ""
	for _, h := range meta.Response.Header.Headers {
		if strings.EqualFold(h.Name, "location") {
			redirectURL = h.Value
			break
		}
	}

	return HARResponse{
		Status:      meta.Response.Status,
		StatusText:  statusText,
		HTTPVersion: meta.ProtocolVersion,
		Headers:     filterHeaders(meta.Response.Header.Headers),
		Content:     content,
		HeadersSize: meta.Response.Sizes.Headers,
		BodySize:    meta.Response.Sizes.Body,
		RedirectURL: redirectURL,
	}
}

func buildHARTimings(d Durations) HARTimings {
	return HARTimings{
		DNS:     optMillis(d.DNS),
		Connect: optMillis(d.Connect),
		SSL:     optMillis(d.SSL),
		Send:    optMillis(d.Request),
		Wait:    optMillis(d.Latency),
		Receive: optMillis(d.Response),
	}
}

func optMillis(v *int) float64 {
	if v == nil {
		return -1
	}
	return float64(*v)
}

func buildURL(meta Meta) string {
	if meta.Method == "CONNECT" {
		port := meta.ActualPort
		if meta.Port != nil {
			port = *meta.Port
		}
		return fmt.Sprintf("%s:%d", meta.Host, port)
	}

	path := ""
	if meta.Path != nil {
		path = *meta.Path
	}

	url := fmt.Sprintf("%s://%s", meta.Scheme, meta.Host)

	// Only include port if non-standard
	if meta.ActualPort != 0 && meta.ActualPort != 443 && meta.ActualPort != 80 {
		url += fmt.Sprintf(":%d", meta.ActualPort)
	}

	url += path

	if meta.Query != nil {
		url += "?" + *meta.Query
	}

	return url
}

func parseQueryString(query *string) []HARNameValue {
	if query == nil || *query == "" {
		return []HARNameValue{}
	}

	var params []HARNameValue
	for _, part := range strings.Split(*query, "&") {
		kv := strings.SplitN(part, "=", 2)
		nv := HARNameValue{Name: kv[0]}
		if len(kv) == 2 {
			nv.Value = kv[1]
		}
		params = append(params, nv)
	}
	return params
}

func derefMime(s *string) string {
	if s != nil {
		return *s
	}
	return "application/octet-stream"
}

func bodyToText(body []byte, mimeType string) (text, encoding string) {
	if isTextMime(mimeType) {
		return string(body), ""
	}
	return base64.StdEncoding.EncodeToString(body), "base64"
}

func isTextMime(mimeType string) bool {
	if strings.HasPrefix(mimeType, "text/") {
		return true
	}
	mediaType, _, _ := mime.ParseMediaType(mimeType)
	switch mediaType {
	case "application/json", "application/javascript", "application/xml",
		"application/xhtml+xml", "application/x-www-form-urlencoded":
		return true
	}
	return strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml")
}

// FormatTime parses an ISO 8601 timestamp from the meta.json format.
func FormatTime(s string) (time.Time, error) {
	return time.Parse("2006-01-02T15:04:05.000-07:00", s)
}
