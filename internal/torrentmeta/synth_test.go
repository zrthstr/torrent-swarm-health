package torrentmeta

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"testing"
)

func bs(s string) string { return fmt.Sprintf("%d:%s", len(s), s) }

func TestParseSingleFile(t *testing.T) {
	infoRaw := "d" + bs("length") + "i1234e" + bs("name") + bs("mytorrent") + bs("pieces") + bs("") + "e"
	announce := "udp://tr.example:6969/announce"
	full := "d" + bs("announce") + bs(announce) + bs("creation date") + "i1600000000e" + bs("info") + infoRaw + "e"

	m, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha1.Sum([]byte(infoRaw))
	want := hex.EncodeToString(sum[:])
	if m.InfoHash != want {
		t.Errorf("infohash = %s, want %s", m.InfoHash, want)
	}
	if m.Name != "mytorrent" {
		t.Errorf("name = %q", m.Name)
	}
	if m.SizeBytes != 1234 {
		t.Errorf("size = %d, want 1234", m.SizeBytes)
	}
	if m.CreationDate != 1600000000 {
		t.Errorf("creation = %d", m.CreationDate)
	}
	if len(m.Trackers) != 1 || m.Trackers[0] != announce {
		t.Errorf("trackers = %v", m.Trackers)
	}
}

func TestParseMultiFile(t *testing.T) {
	file := func(length, path string) string {
		return "d" + bs("length") + "i" + length + "e" + bs("path") + "l" + bs(path) + "e" + "e"
	}
	infoRaw := "d" + bs("files") + "l" + file("100", "a") + file("200", "b") + "e" +
		bs("name") + bs("multi") + bs("pieces") + bs("") + "e"
	full := "d" + bs("info") + infoRaw + "e"

	m, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if m.SizeBytes != 300 {
		t.Errorf("size = %d, want 300", m.SizeBytes)
	}
	if m.Name != "multi" {
		t.Errorf("name = %q", m.Name)
	}
}

func TestParseAnnounceListDedup(t *testing.T) {
	u := "udp://a.example:1/announce"
	infoRaw := "d" + bs("length") + "i1e" + bs("name") + bs("x") + bs("pieces") + bs("") + "e"
	al := "l" + "l" + bs(u) + "e" + "l" + bs(u) + "e" + "e"
	full := "d" + bs("announce") + bs(u) + bs("announce-list") + al + bs("info") + infoRaw + "e"

	m, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Trackers) != 1 {
		t.Errorf("trackers = %v, want 1 deduped", m.Trackers)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"empty":       "",
		"not a dict":  "i5e",
		"no info":     "d" + bs("announce") + bs("x") + "e",
		"truncated":   "d" + bs("info") + "d" + bs("name") + bs("x"),
		"bad integer": "d" + bs("info") + "d" + bs("length") + "iZZe" + "e" + "e",
	}
	for name, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}
