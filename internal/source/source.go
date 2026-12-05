package source

import (
	"context"
	"encoding/json"
	"fmt"
)

type Ref struct {
	Source     string
	Collection string
	ID         int
	FileName   string
	URL        string
}

type Source interface {
	Name() string
	Enumerate(ctx context.Context) ([]Ref, error)
}

type Factory func(params json.RawMessage) (Source, error)

var registry = map[string]Factory{}

func Register(typ string, f Factory) {
	registry[typ] = f
}

func New(typ string, params json.RawMessage) (Source, error) {
	f, ok := registry[typ]
	if !ok {
		return nil, fmt.Errorf("unknown source type %q", typ)
	}
	return f(params)
}
