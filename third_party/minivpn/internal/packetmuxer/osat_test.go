package packetmuxer

import (
	"testing"

	"github.com/ooni/minivpn/internal/model"
)

// Tests for the osat changes (see OSAT.md).

// A replayed control packet (same replay packet ID) does not count as the server being alive or
// asking to renegotiate; new IDs, also out of order, do.
func TestOsatReplayWindow(t *testing.T) {
	var w replayWindow
	steps := []struct {
		id model.PacketID
		ok bool
	}{
		{0, false}, {1, true}, {1, false}, {3, true}, {2, true}, {2, false},
		{100, true}, {37, true}, {36, false}, {100, false}, {200, true},
	}
	for _, s := range steps {
		if got := w.accept(s.id); got != s.ok {
			t.Fatalf("id %d: %v, want %v", s.id, got, s.ok)
		}
	}
}
