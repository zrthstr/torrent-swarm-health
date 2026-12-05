package httpindex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
)

func TestEnumerate(t *testing.T) {
	const page = `<html><body>
<a href="a.torrent">a</a>
<a href='b.torrent'>b</a>
<a href="notme.txt">x</a>
<a href="sub/c.torrent">c</a>
<a href="a.torrent">dup</a>
</body></html>`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(page))
	}))
	defer ts.Close()

	s := &Source{
		cfg:  Config{Collections: map[string]Collection{"t": {URL: ts.URL + "/"}}},
		http: ts.Client(),
	}

	refs, err := s.Enumerate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range refs {
		if r.Collection != "t" {
			t.Errorf("collection = %q", r.Collection)
		}
		names = append(names, r.FileName)
	}
	sort.Strings(names)
	want := []string{"a.torrent", "b.torrent", "c.torrent"}
	if len(names) != len(want) {
		t.Fatalf("got %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("got %v, want %v", names, want)
		}
	}
}
