package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The connection test is the original's: PROPFIND on the collection, Depth 1,
// expecting 207 and counting the resources it lists.
func TestWebDAVTestConnectionReadsTheCollection(t *testing.T) {
	var gotMethod, gotDepth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotDepth = r.Method, r.Header.Get("Depth")
		user, password, ok := r.BasicAuth()
		if !ok || user != "me" || password != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(207)
		_, _ = w.Write([]byte(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">
<d:response><d:href>/notes/</d:href></d:response>
<d:response><d:href>/notes/a.md</d:href></d:response>
<d:response><d:href>/notes/b.md</d:href></d:response>
</d:multistatus>`))
	}))
	defer server.Close()

	count, err := testWebDAV(server.URL+"/notes", "me", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("count = %d, want 3", count)
	}
	if gotMethod != "PROPFIND" || gotDepth != "1" {
		t.Fatalf("request = %s depth %q", gotMethod, gotDepth)
	}

	if _, err := testWebDAV(server.URL+"/notes", "me", "wrong"); err == nil || !strings.Contains(err.Error(), "密码") {
		t.Fatalf("wrong password error = %v", err)
	}
}

func TestWebDAVTestConnectionNeedsAValidAddress(t *testing.T) {
	for _, raw := range []string{"", "not a url", "ftp://example.com/x"} {
		if _, err := testWebDAV(raw, "u", "p"); err == nil {
			t.Fatalf("%q was accepted", raw)
		}
	}
	if _, err := testWebDAV("http://127.0.0.1:1/notes", "u", "p"); err == nil {
		t.Fatal("connection to a closed port reported success")
	}
}
