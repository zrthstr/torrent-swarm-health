package torrentmeta

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
)

type Meta struct {
	InfoHash     string
	Name         string
	SizeBytes    int64
	Trackers     []string
	CreationDate int64
}

func Parse(b []byte) (*Meta, error) {
	if len(b) == 0 || b[0] != 'd' {
		return nil, errors.New("torrentmeta: not a bencoded dictionary")
	}
	p := 1
	top := map[string]any{}
	var infoRaw []byte
	for p < len(b) && b[p] != 'e' {
		k, np, err := decode(b, p)
		if err != nil {
			return nil, err
		}
		key, ok := k.(string)
		if !ok {
			return nil, errors.New("torrentmeta: non-string key in top dict")
		}
		vStart := np
		v, np2, err := decode(b, vStart)
		if err != nil {
			return nil, err
		}
		if key == "info" {
			infoRaw = b[vStart:np2]
		}
		top[key] = v
		p = np2
	}
	if infoRaw == nil {
		return nil, errors.New("torrentmeta: no info dict")
	}

	info, ok := top["info"].(map[string]any)
	if !ok {
		return nil, errors.New("torrentmeta: info is not a dict")
	}

	sum := sha1.Sum(infoRaw)
	m := &Meta{InfoHash: hex.EncodeToString(sum[:])}
	if name, ok := info["name"].(string); ok {
		m.Name = name
	}
	if cd, ok := top["creation date"].(int64); ok {
		m.CreationDate = cd
	}
	m.SizeBytes = totalSize(info)
	m.Trackers = trackers(top)
	return m, nil
}

func totalSize(info map[string]any) int64 {
	if length, ok := info["length"].(int64); ok {
		return length
	}
	files, ok := info["files"].([]any)
	if !ok {
		return 0
	}
	var total int64
	for _, f := range files {
		fm, ok := f.(map[string]any)
		if !ok {
			continue
		}
		if l, ok := fm["length"].(int64); ok {
			total += l
		}
	}
	return total
}

func trackers(top map[string]any) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if a, ok := top["announce"].(string); ok {
		add(a)
	}
	if al, ok := top["announce-list"].([]any); ok {
		for _, tier := range al {
			ts, ok := tier.([]any)
			if !ok {
				continue
			}
			for _, u := range ts {
				if s, ok := u.(string); ok {
					add(s)
				}
			}
		}
	}
	return out
}

func decode(b []byte, p int) (any, int, error) {
	if p >= len(b) {
		return nil, p, errors.New("torrentmeta: unexpected end of input")
	}
	switch c := b[p]; {
	case c == 'i':
		return decodeInt(b, p)
	case c == 'l':
		return decodeList(b, p)
	case c == 'd':
		return decodeDict(b, p)
	case c >= '0' && c <= '9':
		return decodeString(b, p)
	default:
		return nil, p, fmt.Errorf("torrentmeta: invalid token %q at %d", c, p)
	}
}

func decodeInt(b []byte, p int) (any, int, error) {
	j := p + 1
	for j < len(b) && b[j] != 'e' {
		j++
	}
	if j >= len(b) {
		return nil, p, errors.New("torrentmeta: unterminated integer")
	}
	n, err := strconv.ParseInt(string(b[p+1:j]), 10, 64)
	if err != nil {
		return nil, p, fmt.Errorf("torrentmeta: bad integer: %w", err)
	}
	return n, j + 1, nil
}

func decodeString(b []byte, p int) (any, int, error) {
	j := p
	for j < len(b) && b[j] != ':' {
		j++
	}
	if j >= len(b) {
		return nil, p, errors.New("torrentmeta: unterminated string length")
	}
	length, err := strconv.Atoi(string(b[p:j]))
	if err != nil || length < 0 {
		return nil, p, errors.New("torrentmeta: bad string length")
	}
	start := j + 1
	end := start + length
	if end > len(b) {
		return nil, p, errors.New("torrentmeta: string exceeds input")
	}
	return string(b[start:end]), end, nil
}

func decodeList(b []byte, p int) (any, int, error) {
	p++
	var out []any
	for p < len(b) && b[p] != 'e' {
		v, np, err := decode(b, p)
		if err != nil {
			return nil, p, err
		}
		out = append(out, v)
		p = np
	}
	if p >= len(b) {
		return nil, p, errors.New("torrentmeta: unterminated list")
	}
	return out, p + 1, nil
}

func decodeDict(b []byte, p int) (any, int, error) {
	p++
	m := map[string]any{}
	for p < len(b) && b[p] != 'e' {
		k, np, err := decode(b, p)
		if err != nil {
			return nil, p, err
		}
		key, ok := k.(string)
		if !ok {
			return nil, p, errors.New("torrentmeta: non-string dict key")
		}
		v, np2, err := decode(b, np)
		if err != nil {
			return nil, p, err
		}
		m[key] = v
		p = np2
	}
	if p >= len(b) {
		return nil, p, errors.New("torrentmeta: unterminated dict")
	}
	return m, p + 1, nil
}
