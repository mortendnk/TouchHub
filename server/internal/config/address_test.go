package config

import (
	"context"
	"errors"
	"testing"
)

type fakeResolver struct {
	hosts map[string][]string
	ptr   map[string][]string
}

func (f fakeResolver) LookupHost(_ context.Context, h string) ([]string, error) {
	if a, ok := f.hosts[h]; ok {
		return a, nil
	}

	return nil, errors.New("no such host")
}

func (f fakeResolver) LookupAddr(_ context.Context, a string) ([]string, error) {
	if n, ok := f.ptr[a]; ok {
		return n, nil
	}

	return nil, errors.New("no PTR")
}

func TestCheckAddress(t *testing.T) {
	r := fakeResolver{
		hosts: map[string][]string{"touchhub.fritz.box": {"192.168.178.109"}, "old.fritz.box": {"192.168.178.50"}},
		ptr:   map[string][]string{"192.168.178.109": {"touchhub.local.", "touchhub.fritz.box."}},
	}
	local := []string{"192.168.178.109"}
	ctx := context.Background()

	c := CheckAddress(ctx, r, "http://192.168.178.109:8000", local)
	if c.IsName || c.Suggestion != "touchhub.fritz.box" || c.SuggestionURL != "http://touchhub.fritz.box:8000" {
		t.Fatalf("ip = %+v", c)
	}

	c = CheckAddress(ctx, r, "http://touchhub.fritz.box:8000", local)
	if !c.IsName || !c.Resolves || !c.Local {
		t.Fatalf("name = %+v", c)
	}

	c = CheckAddress(ctx, r, "http://old.fritz.box:8000", local)
	if !c.Resolves || c.Local {
		t.Fatalf("name of another machine = %+v", c)
	}

	c = CheckAddress(ctx, r, "http://gone.fritz.box:8000", local)
	if c.Resolves {
		t.Fatalf("unknown name = %+v", c)
	}

	// No PTR record: no suggestion, no error.
	c = CheckAddress(ctx, r, "http://10.0.0.5:8000", local)
	if c.Suggestion != "" {
		t.Fatalf("no ptr = %+v", c)
	}
}
