package filesystem_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	f "github.com/graphif/project-graph/builtin/filesystem"
	"github.com/graphif/project-graph/internal/base"
	r "github.com/graphif/project-graph/internal/platform/resources"
	"github.com/graphif/project-graph/internal/testserver"
)

func TestSFTP(t *testing.T) {
	host, port, known := testserver.SFTP(t)
	remote := &f.Remote{Connections: map[string]f.Connection{"local": {Scheme: "sftp", Host: host, Port: port, Username: "test", KnownHosts: known}}}
	fs := new(r.Service)
	stop, err := remote.Register(fs)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	ctx := t.Context()
	uri, _ := base.ParseURI("ssh://local/graph.prg")
	one, err := fs.Write(ctx, uri, bytes.NewBufferString("first"), r.Options{CreateOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = fs.Write(ctx, uri, bytes.NewBufferString("second"), r.Options{Expected: one.Version})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fs.Write(ctx, uri, bytes.NewBufferString("third"), r.Options{Expected: one.Version}); !errors.Is(err, r.ErrConflict) {
		t.Fatal(err)
	}
	places := fs.Locations()
	if len(places) != 1 {
		t.Fatal(places)
	}
	entries, err := fs.List(ctx, places[0].Root)
	if err != nil || len(entries) != 1 || entries[0].Name != "graph.prg" || entries[0].Size != 6 {
		t.Fatal("listing", entries, err)
	}
	reader, _, err := fs.Open(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != "second" {
		t.Fatal(err, string(data))
	}
}
func TestWebDAV(t *testing.T) {
	for _, mode := range []string{"strong", "weak", "absent"} {
		t.Run(mode, func(t *testing.T) { testWebDAV(t, mode) })
	}
}
func testWebDAV(t *testing.T, mode string) {
	var stored []byte
	version := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == "PROPFIND" {
			if req.Header.Get("Depth") != "1" || req.URL.Path != "/base/" {
				t.Errorf("directory request: %s %s", req.URL.Path, req.Header.Get("Depth"))
			}
			w.WriteHeader(207)
			io.WriteString(w, `<D:multistatus xmlns:D="DAV:"><D:response><D:href>/base/</D:href></D:response><D:response><D:href>/base/中文.prg</D:href><D:propstat><D:prop><D:getcontentlength>6</D:getcontentlength></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response><D:response><D:href>/base/docs/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`)
			return
		}
		if req.URL.Path != "/base/中文.prg" {
			t.Error(req.URL.Path)
			http.NotFound(w, req)
			return
		}
		if req.Method == "PUT" {
			match := req.Header.Get("If-Match")
			if req.Header.Get("If-None-Match") == "*" && version != 0 || match == "*" && version == 0 || match != "" && match != "*" && match != fmt.Sprintf(`"%d"`, version) {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			b, err := io.ReadAll(req.Body)
			if err != nil {
				t.Error(err)
				return
			}
			stored = b
			version++
		}
		switch mode {
		case "strong":
			w.Header().Set("ETag", fmt.Sprintf(`"%d"`, version))
		case "weak":
			w.Header().Set("ETag", fmt.Sprintf(`W/"%d"`, version))
		}
		w.Write(stored)
	}))
	defer srv.Close()
	host, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(p)
	remote := &f.Remote{Client: srv.Client(), Connections: map[string]f.Connection{"work": {Host: host, Port: port, Scheme: "webdavs", Root: "base"}}}
	fs := new(r.Service)
	stop, err := remote.Register(fs)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	items, err := fs.List(t.Context(), fs.Locations()[0].Root)
	if err != nil || len(items) != 2 || items[0].URI.Path() != "/中文.prg" || items[0].Size != 6 || !items[1].Directory || items[1].URI.Path() != "/docs" {
		t.Fatal("listing", items, err)
	}
	uri, _ := base.ParseURI("davs://work/中文.prg")
	ref, _ := base.ParseURI("webdavs://work/中文.prg#node=3")
	a, _ := fs.Lookup(uri)
	b, _ := fs.Lookup(ref)
	if a.Key != b.Key || a.Key == "" {
		t.Fatal(a, b)
	}
	ctx := t.Context()
	first, err := fs.Write(ctx, uri, bytes.NewBufferString("one"), r.Options{CreateOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Write(ctx, uri, bytes.NewBufferString("two"), r.Options{Expected: first.Version}); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Write(ctx, uri, bytes.NewBufferString("three"), r.Options{Expected: first.Version}); !errors.Is(err, r.ErrConflict) {
		t.Fatal(err)
	}
	data, _, err := fs.Open(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	raw, err := io.ReadAll(data)
	if err != nil || string(raw) != "two" {
		t.Fatal(err, string(raw))
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fs.Write(canceled, ref, bytes.NewBufferString("ignored"), r.Options{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
