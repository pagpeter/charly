package charly

import (
	"testing"
)

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func mustBuild(t *testing.T, b *Builder) []byte {
	t.Helper()
	data, err := b.Bytes()
	if err != nil {
		t.Fatalf("Builder.Bytes: %v", err)
	}
	return data
}

func TestParseBasicGET(t *testing.T) {
	b := NewBuilder().Add(Transaction{
		Meta: Meta{
			Status:          "COMPLETE",
			Method:          "GET",
			ProtocolVersion: "HTTP/2.0",
			Scheme:          "https",
			Host:            "example.com",
			ActualPort:      443,
			Path:            strPtr("/hello"),
			Times:           Times{Start: "2025-01-01T00:00:00.000-08:00", End: "2025-01-01T00:00:00.100-08:00"},
			Durations:       Durations{Total: 100, DNS: intPtr(10)},
			Speeds:          Speeds{Overall: 5000},
			Request: MessageMeta{
				Sizes:  Sizes{Headers: 200},
				Header: Header{Headers: []NameValuePair{{Name: ":method", Value: "GET"}, {Name: "accept", Value: "text/html"}}},
			},
			Response: ResponseMeta{
				MessageMeta: MessageMeta{
					Sizes:    Sizes{Headers: 100, Body: 13},
					MimeType: strPtr("text/html"),
					Header:   Header{Headers: []NameValuePair{{Name: "content-type", Value: "text/html"}}},
				},
				Status: 200,
			},
		},
		ResponseBody:    []byte("<h1>Hello</h1>"),
		ResponseBodyExt: "html",
	})

	data := mustBuild(t, b)
	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if len(session.Transactions) != 1 {
		t.Fatalf("expected 1 transaction, got %d", len(session.Transactions))
	}

	txn := session.Transactions[0]
	if txn.Meta.Method != "GET" {
		t.Errorf("expected GET, got %s", txn.Meta.Method)
	}
	if txn.Meta.Host != "example.com" {
		t.Errorf("expected example.com, got %s", txn.Meta.Host)
	}
	if txn.RequestBody != nil {
		t.Error("expected no request body")
	}
	if string(txn.ResponseBody) != "<h1>Hello</h1>" {
		t.Errorf("unexpected response body: %s", txn.ResponseBody)
	}
	if txn.ResponseBodyExt != "html" {
		t.Errorf("expected html ext, got %s", txn.ResponseBodyExt)
	}
}

func TestParsePostWithBody(t *testing.T) {
	data := mustBuild(t, NewBuilder().Add(Transaction{
		Meta: Meta{
			Status:          "COMPLETE",
			Method:          "POST",
			ProtocolVersion: "HTTP/2.0",
			Scheme:          "https",
			Host:            "api.example.com",
			ActualPort:      443,
			Path:            strPtr("/submit"),
			Times:           Times{Start: "2025-01-01T00:00:00.000-08:00", End: "2025-01-01T00:00:00.200-08:00"},
			Durations:       Durations{Total: 200},
			Speeds:          Speeds{Overall: 1000},
			Request: MessageMeta{
				Sizes:    Sizes{Headers: 100, Body: 14},
				MimeType: strPtr("application/json"),
				Header:   Header{Headers: []NameValuePair{{Name: "content-type", Value: "application/json"}}},
			},
			Response: ResponseMeta{
				MessageMeta: MessageMeta{
					Sizes:    Sizes{Headers: 50, Body: 2},
					MimeType: strPtr("application/json"),
					Header:   Header{Headers: []NameValuePair{{Name: "content-type", Value: "application/json"}}},
				},
				Status: 201,
			},
		},
		RequestBody:     []byte(`{"key":"val"}`),
		RequestBodyExt:  "json",
		ResponseBody:    []byte(`{}`),
		ResponseBodyExt: "json",
	}))

	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	txn := session.Transactions[0]
	if txn.Meta.Method != "POST" {
		t.Errorf("expected POST, got %s", txn.Meta.Method)
	}
	if string(txn.RequestBody) != `{"key":"val"}` {
		t.Errorf("unexpected request body: %s", txn.RequestBody)
	}
	if txn.RequestBodyExt != "json" {
		t.Errorf("expected json ext, got %s", txn.RequestBodyExt)
	}
	if txn.Meta.Response.Status != 201 {
		t.Errorf("expected 201, got %d", txn.Meta.Response.Status)
	}
}

func TestParseConnectTunnel(t *testing.T) {
	data := mustBuild(t, NewBuilder().Add(Transaction{
		Meta: Meta{
			Status:          "COMPLETE",
			Method:          "CONNECT",
			ProtocolVersion: "HTTP/1.1",
			Scheme:          "https",
			Host:            "proxy.example.com",
			Port:            intPtr(8443),
			ActualPort:      8443,
			Tunnel:          true,
			Times:           Times{Start: "2025-01-01T00:00:00.000-08:00", End: "2025-01-01T00:00:01.000-08:00"},
			Durations:       Durations{Total: 1000},
			Speeds:          Speeds{Overall: 100},
			Request: MessageMeta{
				Header: Header{
					FirstLine: strPtr("CONNECT proxy.example.com:8443 HTTP/1.1"),
					Headers:   []NameValuePair{{Name: "Host", Value: "proxy.example.com:8443"}},
				},
			},
			Response: ResponseMeta{
				MessageMeta: MessageMeta{
					Header: Header{
						FirstLine: strPtr("HTTP/1.1 200 Connection established"),
						Headers:   []NameValuePair{},
					},
				},
				Status: 200,
			},
		},
	}))

	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	txn := session.Transactions[0]
	if !txn.Meta.Tunnel {
		t.Error("expected tunnel=true")
	}
	if txn.Meta.Port == nil || *txn.Meta.Port != 8443 {
		t.Error("expected port 8443")
	}
	if txn.Meta.Request.Header.FirstLine == nil {
		t.Error("expected request firstLine")
	}
	if txn.Meta.Times.RequestBegin != nil {
		t.Error("expected null requestBegin")
	}
}

func TestParseMultipleTransactions(t *testing.T) {
	data := mustBuild(t, NewBuilder().
		Add(Transaction{Meta: Meta{Method: "GET", Host: "a.com", Durations: Durations{Total: 100}, Response: ResponseMeta{Status: 200}}}).
		Add(Transaction{
			Meta:           Meta{Method: "POST", Host: "b.com", Durations: Durations{Total: 100}, Response: ResponseMeta{Status: 201}},
			RequestBody:    []byte("data"),
			RequestBodyExt: "txt",
		}))

	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if len(session.Transactions) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(session.Transactions))
	}
	if session.Transactions[0].Meta.Host != "a.com" {
		t.Error("expected first transaction host a.com")
	}
	if session.Transactions[1].Meta.Host != "b.com" {
		t.Error("expected second transaction host b.com")
	}
}

func TestArbitraryBodyExtensions(t *testing.T) {
	exts := []struct{ reqExt, resExt string }{
		{"dat", "html"},
		{"json", "bin"},
		{"txt", "js"},
		{"xml", "wasm"},
		{"", "css"},
	}

	b := NewBuilder()
	for _, ext := range exts {
		txn := Transaction{
			Meta:            Meta{Method: "GET", Host: "x.com", Durations: Durations{Total: 1}, Response: ResponseMeta{Status: 200}},
			ResponseBody:    []byte("res"),
			ResponseBodyExt: ext.resExt,
		}
		if ext.reqExt != "" {
			txn.RequestBody = []byte("req")
			txn.RequestBodyExt = ext.reqExt
		}
		b.Add(txn)
	}

	data := mustBuild(t, b)
	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	for i, ext := range exts {
		txn := session.Transactions[i]
		if ext.reqExt != "" && txn.RequestBodyExt != ext.reqExt {
			t.Errorf("txn %d: expected req ext %s, got %s", i, ext.reqExt, txn.RequestBodyExt)
		}
		if txn.ResponseBodyExt != ext.resExt {
			t.Errorf("txn %d: expected res ext %s, got %s", i, ext.resExt, txn.ResponseBodyExt)
		}
	}
}

func TestBuildRoundtrip(t *testing.T) {
	original := Transaction{
		Meta: Meta{
			Status:          "COMPLETE",
			Method:          "POST",
			ProtocolVersion: "HTTP/2.0",
			Scheme:          "https",
			Host:            "example.com",
			ActualPort:      443,
			Path:            strPtr("/api"),
			Times:           Times{Start: "2025-01-01T00:00:00.000-08:00", End: "2025-01-01T00:00:00.050-08:00"},
			Durations:       Durations{Total: 50, DNS: intPtr(5)},
			Speeds:          Speeds{Overall: 2000},
			Request: MessageMeta{
				Sizes:    Sizes{Headers: 100, Body: 11},
				MimeType: strPtr("application/json"),
				Header:   Header{Headers: []NameValuePair{{Name: "content-type", Value: "application/json"}}},
			},
			Response: ResponseMeta{
				MessageMeta: MessageMeta{
					Sizes:    Sizes{Headers: 50, Body: 15},
					MimeType: strPtr("application/json"),
					Header:   Header{Headers: []NameValuePair{{Name: "content-type", Value: "application/json"}}},
				},
				Status: 200,
			},
		},
		RequestBody:     []byte(`{"a":"b"}`),
		RequestBodyExt:  "json",
		ResponseBody:    []byte(`{"status":"ok"}`),
		ResponseBodyExt: "json",
	}

	data := mustBuild(t, NewBuilder().Add(original))
	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := session.Transactions[0]
	if got.Meta.Method != original.Meta.Method {
		t.Errorf("method: got %s, want %s", got.Meta.Method, original.Meta.Method)
	}
	if got.Meta.Host != original.Meta.Host {
		t.Errorf("host: got %s, want %s", got.Meta.Host, original.Meta.Host)
	}
	if string(got.RequestBody) != string(original.RequestBody) {
		t.Errorf("request body: got %s, want %s", got.RequestBody, original.RequestBody)
	}
	if string(got.ResponseBody) != string(original.ResponseBody) {
		t.Errorf("response body: got %s, want %s", got.ResponseBody, original.ResponseBody)
	}
	if got.RequestBodyExt != original.RequestBodyExt {
		t.Errorf("req ext: got %s, want %s", got.RequestBodyExt, original.RequestBodyExt)
	}
	if got.ResponseBodyExt != original.ResponseBodyExt {
		t.Errorf("res ext: got %s, want %s", got.ResponseBodyExt, original.ResponseBodyExt)
	}
}

func TestBuilderDefaultsExtToBin(t *testing.T) {
	data := mustBuild(t, NewBuilder().Add(Transaction{
		Meta:         Meta{Method: "POST", Host: "x.com", Durations: Durations{Total: 1}, Response: ResponseMeta{Status: 200}},
		RequestBody:  []byte{0x00, 0x01},
		ResponseBody: []byte{0xff},
	}))

	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	txn := session.Transactions[0]
	if txn.RequestBodyExt != "bin" {
		t.Errorf("expected default req ext bin, got %s", txn.RequestBodyExt)
	}
	if txn.ResponseBodyExt != "bin" {
		t.Errorf("expected default res ext bin, got %s", txn.ResponseBodyExt)
	}
}

func TestToHAR(t *testing.T) {
	data := mustBuild(t, NewBuilder().Add(Transaction{
		Meta: Meta{
			Status:          "COMPLETE",
			Method:          "GET",
			ProtocolVersion: "HTTP/2.0",
			Scheme:          "https",
			Host:            "example.com",
			ActualPort:      443,
			Path:            strPtr("/page"),
			Query:           strPtr("foo=bar&baz=1"),
			RemoteAddress:   "example.com/93.184.216.34",
			Times:           Times{Start: "2025-01-01T00:00:00.000-08:00", End: "2025-01-01T00:00:00.100-08:00"},
			Durations:       Durations{Total: 100, DNS: intPtr(5), Connect: intPtr(10), SSL: intPtr(15), Request: intPtr(1), Latency: intPtr(50), Response: intPtr(19)},
			Speeds:          Speeds{Overall: 5000},
			Request: MessageMeta{
				Sizes:  Sizes{Headers: 200},
				Header: Header{Headers: []NameValuePair{{Name: ":method", Value: "GET"}, {Name: "accept", Value: "text/html"}}},
			},
			Response: ResponseMeta{
				MessageMeta: MessageMeta{
					Sizes:    Sizes{Headers: 100, Body: 5},
					MimeType: strPtr("text/html"),
					Header:   Header{Headers: []NameValuePair{{Name: ":status", Value: "200"}, {Name: "content-type", Value: "text/html"}}},
				},
				Status: 200,
			},
		},
		ResponseBody:    []byte("hello"),
		ResponseBodyExt: "html",
	}))

	session, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	har := session.ToHAR()
	if len(har.Log.Entries) != 1 {
		t.Fatalf("expected 1 HAR entry, got %d", len(har.Log.Entries))
	}

	entry := har.Log.Entries[0]

	if entry.Request.URL != "https://example.com/page?foo=bar&baz=1" {
		t.Errorf("unexpected URL: %s", entry.Request.URL)
	}
	if entry.ServerIPAddress != "93.184.216.34" {
		t.Errorf("unexpected server IP: %s", entry.ServerIPAddress)
	}
	if entry.Response.Status != 200 {
		t.Errorf("expected 200, got %d", entry.Response.Status)
	}
	if entry.Response.Content.Text != "hello" {
		t.Errorf("unexpected content: %s", entry.Response.Content.Text)
	}
	if len(entry.Request.QueryString) != 2 {
		t.Errorf("expected 2 query params, got %d", len(entry.Request.QueryString))
	}

	// Pseudo-headers should be stripped
	for _, h := range entry.Request.Headers {
		if h.Name == ":method" {
			t.Error("pseudo-header :method should be stripped from HAR")
		}
	}

	if entry.Timings.DNS != 5 {
		t.Errorf("expected DNS 5, got %f", entry.Timings.DNS)
	}
	if entry.Timings.SSL != 15 {
		t.Errorf("expected SSL 15, got %f", entry.Timings.SSL)
	}
}
