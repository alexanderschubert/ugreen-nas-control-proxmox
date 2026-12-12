package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	c := s.Get()
	c.Mode = "quiet"
	if err := s.Set(c); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(p)
	if err != nil || s2.Get().Mode != "quiet" {
		t.Fatalf("reopen: %v %+v", err, s2)
	}
}

func TestRejectsInvalid(t *testing.T) {
	s, _ := Open("")
	c := s.Get()
	c.Mode = "turbo"
	if s.Set(c) == nil {
		t.Error("unknown mode must fail")
	}
	c = s.Get()
	c.Limits.CPU = 50
	if s.Set(c) == nil {
		t.Error("limit out of range must fail")
	}
	p := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(p, []byte("{not json"), 0o644)
	if _, err := Open(p); err == nil {
		t.Error("broken file must be an error")
	}
}
