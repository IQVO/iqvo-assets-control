package snapshot

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestNewInitiator(t *testing.T) {
	for _, c := range []struct {
		name, via string
		want      Initiator
	}{
		{"", ViaMCP, Initiator{}},
		{"   ", "", Initiator{}},
		{" agent:ops-agent ", " mcp ", Initiator{Name: "agent:ops-agent", Via: ViaMCP}},
		{strings.Repeat("a", 128), strings.Repeat("v", 128), Initiator{Name: strings.Repeat("a", 128), Via: strings.Repeat("v", 128)}},
	} {
		got, err := NewInitiator(c.name, c.via)
		if err != nil || got != c.want {
			t.Fatalf("NewInitiator(%q, %q) = %+v, %v; want %+v", c.name, c.via, got, err, c.want)
		}
	}
	for _, bad := range [][2]string{{strings.Repeat("a", 129), "mcp"}, {"a\nb", "mcp"}, {"a", strings.Repeat("v", 129)},
		{"a", "m\tcp"}} {
		if _, err := NewInitiator(bad[0], bad[1]); !errors.Is(err, ErrInvalidInitiator) {
			t.Fatalf("NewInitiator(%q, %q) = %v, want ErrInvalidInitiator", bad[0], bad[1], err)
		}
	}
	if !(Initiator{}).IsZero() || (Initiator{Name: "a"}).IsZero() || (Initiator{Via: "mcp"}).IsZero() {
		t.Fatal("IsZero")
	}
}

func TestRequestByRecordsTheInitiator(t *testing.T) {
	by := Initiator{Name: "agent:ops-agent", Via: ViaMCP}
	s, err := RequestBy("s", t0, "k", by)
	if err != nil || s.InitiatedBy() != by || s.Status() != Pending || s.IdempotencyKey() != "k" {
		t.Fatalf("RequestBy = %+v, %v", s, err)
	}
	if !reflect.DeepEqual(Rehydrate(s.State()).InitiatedBy(), by) {
		t.Fatal("the initiator survives the round trip")
	}
	if _, err := RequestBy(" ", t0, "", by); !errors.Is(err, ErrMissingID) {
		t.Fatalf("RequestBy without an id = %v", err)
	}
	plain, _ := Request("p", t0, "")
	if !plain.InitiatedBy().IsZero() {
		t.Fatal("a plain request is not attributed")
	}
}
