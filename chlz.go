// Package charly parses Charles Proxy .chlz session files.
//
// A .chlz file is a ZIP archive containing numbered HTTP transactions.
// Each transaction consists of:
//   - {N}-meta.json  — full request/response metadata
//   - {N}-req.{ext}  — request body (optional)
//   - {N}-res.{ext}  — response body (optional)
package charly

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
)

var entryPattern = regexp.MustCompile(`^(\d+)-(meta\.json|req\.[^.]+|res\.[^.]+)$`)

// Session is a parsed .chlz file containing a list of HTTP transactions.
type Session struct {
	Transactions []Transaction
}

// Transaction is a single HTTP request/response pair.
type Transaction struct {
	// Metadata from the {N}-meta.json file.
	Meta Meta

	// Raw request body bytes. Nil if no request body file was present.
	RequestBody []byte

	// Raw response body bytes. Nil if no response body file was present.
	ResponseBody []byte

	// File extension of the request body file (e.g. "dat", "txt", "json").
	RequestBodyExt string

	// File extension of the response body file (e.g. "html", "js", "json", "bin").
	ResponseBodyExt string
}

// Meta is the parsed contents of a {N}-meta.json file.
type Meta struct {
	Status          string `json:"status"`
	Method          string `json:"method"`
	ProtocolVersion string `json:"protocolVersion"`
	Scheme          string `json:"scheme"`
	Host            string `json:"host"`
	Port            *int   `json:"port,omitempty"`
	ActualPort      int    `json:"actualPort"`
	Path            *string `json:"path"`
	Query           *string `json:"query"`
	Tunnel          bool   `json:"tunnel"`
	KeptAlive       bool   `json:"keptAlive"`
	ClientKeptAlive bool   `json:"clientKeptAlive"`
	RemoteAddress   string `json:"remoteAddress"`
	ClientAddress   string `json:"clientAddress"`
	ClientPort      int    `json:"clientPort"`
	ClientLocalPort int    `json:"clientLocalPort"`
	RemoteLocalPort int    `json:"remoteLocalPort"`
	TotalSize       int    `json:"totalSize"`

	Times     Times     `json:"times"`
	Durations Durations `json:"durations"`
	Speeds    Speeds    `json:"speeds"`

	SSL        *SSL             `json:"ssl,omitempty"`
	Connection []NameValuePair  `json:"connection,omitempty"`
	Request    MessageMeta      `json:"request"`
	Response   ResponseMeta     `json:"response"`
	Flows      *Flows           `json:"flows,omitempty"`

	Notes string   `json:"notes,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

// Times contains ISO 8601 timestamps for transaction lifecycle events.
// Fields are pointers because CONNECT tunnels have null request/response times.
type Times struct {
	Start           string  `json:"start"`
	RequestBegin    *string `json:"requestBegin"`
	RequestComplete *string `json:"requestComplete"`
	ResponseBegin   *string `json:"responseBegin"`
	End             string  `json:"end"`
}

// Durations contains timing breakdowns in milliseconds.
// Fields are pointers because some may be null (e.g. for CONNECT tunnels).
type Durations struct {
	Total    int  `json:"total"`
	DNS      *int `json:"dns"`
	Connect  *int `json:"connect"`
	SSL      *int `json:"ssl"`
	Request  *int `json:"request"`
	Response *int `json:"response"`
	Latency  *int `json:"latency"`
}

// Speeds contains throughput in bytes per second.
type Speeds struct {
	Overall  int  `json:"overall"`
	Request  *int `json:"request"`
	Response *int `json:"response"`
}

// MessageMeta describes the request side of a transaction.
type MessageMeta struct {
	Sizes           Sizes   `json:"sizes"`
	MimeType        *string `json:"mimeType"`
	Charset         *string `json:"charset"`
	ContentEncoding *string `json:"contentEncoding"`
	Header          Header  `json:"header"`
}

// ResponseMeta describes the response side of a transaction.
type ResponseMeta struct {
	MessageMeta
	Status int `json:"status"`
}

// Sizes contains byte counts for different parts of the message.
type Sizes struct {
	Handshake int `json:"handshake"`
	Headers   int `json:"headers"`
	Body      int `json:"body"`
}

// Header contains HTTP headers. FirstLine is set for HTTP/1.x requests
// (e.g. "GET /path HTTP/1.1" or "HTTP/1.1 200 OK").
// For HTTP/2, pseudo-headers appear in the Headers slice instead.
type Header struct {
	FirstLine *string         `json:"firstLine,omitempty"`
	Headers   []NameValuePair `json:"headers"`
}

// NameValuePair is a generic key-value pair used for headers, connection info, etc.
type NameValuePair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SSL contains TLS connection details.
type SSL struct {
	Protocol                    string          `json:"protocol"`
	CipherSuite                 string          `json:"cipherSuite"`
	ClientCipherSuite           string          `json:"clientCipherSuite"`
	ClientProposedCipherSuites  []string        `json:"clientProposedCipherSuites"`
	ProposedCipherSuites        []string        `json:"proposedCipherSuites"`
	ProposedSSLProtocol         string          `json:"proposedSslProtocol"`
	ClientSSLProtocol           string          `json:"clientSslProtocol"`
	ClientProposedSSLProtocol   string          `json:"clientProposedSslProtocol"`
	ClientProposedALPNProtocols []string        `json:"clientProposedAlpnProtocols,omitempty"`
	ProposedALPNProtocols       []string        `json:"proposedAlpnProtocols,omitempty"`
	ServerCertificates          []Certificate   `json:"serverCertificates,omitempty"`
	SSLSessionID                string          `json:"sslSessionID"`
	ClientSSLSessionID          string          `json:"clientSslSessionID"`
	ProposedSSLSessionID        string          `json:"proposedSslSessionID"`
	ClientProposedSSLSessionID  string          `json:"clientProposedSslSessionID"`
	ClientProposedExtensions    []TLSExtension  `json:"clientProposedExtensions,omitempty"`
	ClientExtensions            []TLSExtension  `json:"clientExtensions,omitempty"`
	ProposedExtensions          []TLSExtension  `json:"proposedExtensions,omitempty"`
	ServerExtensions            []TLSExtension  `json:"serverExtensions,omitempty"`
	SSLAlert                    int             `json:"sslAlert"`
}

// Certificate is a TLS certificate.
type Certificate struct {
	Type    string `json:"type"`
	Encoded string `json:"encoded"` // Base64 DER
}

// TLSExtension is a TLS extension with a numeric type and base64 data.
type TLSExtension struct {
	Type int    `json:"type"`
	Data string `json:"data"` // Base64
}

// Flows contains base64-encoded Java serialized flow data (byte-level timing).
// These are opaque blobs from Charles's internal com.charlesproxy.model.Flow class.
type Flows struct {
	Request  string `json:"request"`
	Response string `json:"response"`
}

// OpenFile parses a .chlz file from disk. Unlike Parse, it does not read
// the entire file into memory upfront.
func OpenFile(path string) (*Session, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer r.Close()
	return parseZip(&r.Reader)
}

// Parse parses a .chlz file from raw bytes.
func Parse(data []byte) (*Session, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	return parseZip(r)
}

// ParseReader parses a .chlz file from a zip.Reader.
func ParseReader(r *zip.Reader) (*Session, error) {
	return parseZip(r)
}

type entryFiles struct {
	meta *zip.File
	req  *zip.File
	res  *zip.File
	reqExt string
	resExt string
}

func parseZip(r *zip.Reader) (*Session, error) {
	// Group files by transaction index.
	entries := map[int]*entryFiles{}

	for _, f := range r.File {
		m := entryPattern.FindStringSubmatch(f.Name)
		if m == nil {
			continue
		}

		idx, _ := strconv.Atoi(m[1])
		kind := m[2]

		e, ok := entries[idx]
		if !ok {
			e = &entryFiles{}
			entries[idx] = e
		}

		switch {
		case kind == "meta.json":
			e.meta = f
		case len(kind) > 4 && kind[:4] == "req.":
			e.req = f
			e.reqExt = kind[4:]
		case len(kind) > 4 && kind[:4] == "res.":
			e.res = f
			e.resExt = kind[4:]
		}
	}

	// Sort by index.
	indices := make([]int, 0, len(entries))
	for idx := range entries {
		indices = append(indices, idx)
	}
	sort.Ints(indices)

	txns := make([]Transaction, 0, len(indices))
	for _, idx := range indices {
		e := entries[idx]
		if e.meta == nil {
			continue
		}

		metaData, err := readZipFile(e.meta)
		if err != nil {
			return nil, fmt.Errorf("transaction %d: read meta: %w", idx, err)
		}

		var meta Meta
		if err := json.Unmarshal(metaData, &meta); err != nil {
			return nil, fmt.Errorf("transaction %d: parse meta: %w", idx, err)
		}

		txn := Transaction{
			Meta:            meta,
			RequestBodyExt:  e.reqExt,
			ResponseBodyExt: e.resExt,
		}

		if e.req != nil {
			txn.RequestBody, err = readZipFile(e.req)
			if err != nil {
				return nil, fmt.Errorf("transaction %d: read request body: %w", idx, err)
			}
		}

		if e.res != nil {
			txn.ResponseBody, err = readZipFile(e.res)
			if err != nil {
				return nil, fmt.Errorf("transaction %d: read response body: %w", idx, err)
			}
		}

		txns = append(txns, txn)
	}

	return &Session{Transactions: txns}, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	buf := make([]byte, f.UncompressedSize64)
	_, err = io.ReadFull(rc, buf)
	return buf, err
}
