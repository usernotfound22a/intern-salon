package platform_test

import (
	"strings"
	"testing"

	"seve/internal/platform"
)

type byteGen struct{ n byte }

func (g *byteGen) New() ([16]byte, error) {
	g.n++
	var b [16]byte
	b[15] = g.n
	b[6] = 0x40
	b[8] = 0x80
	return b, nil
}

func TestWaitID(t *testing.T) {
	var zero platform.WaitID
	id, err := platform.NewWaitID(&byteGen{})
	if err != nil || id.IsZero() || [16]byte(id) == ([16]byte{}) {
		t.Fatalf("new %v %v", id, err)
	}
	if got := id.String(); len(got) != 36 || strings.Count(got, "-") != 4 {
		t.Fatalf("string %q", got)
	}
	parsed, err := platform.ParseWaitID(id.String())
	if err != nil || parsed != id {
		t.Fatalf("parse %v %v", parsed, err)
	}
	if _, err := platform.ParseWaitID(""); err == nil {
		t.Fatal("blank was accepted")
	}
	if _, err := platform.ParseWaitID("1234"); err == nil {
		t.Fatal("short was accepted")
	}
	if _, err := platform.ParseWaitID("zzzzzzzz-zzzz-zzzz-zzzz-zzzzzzzzzzzz"); err == nil {
		t.Fatal("non-hex was accepted")
	}
	if !zero.IsZero() || id.IsZero() {
		t.Fatal("IsZero")
	}
}
