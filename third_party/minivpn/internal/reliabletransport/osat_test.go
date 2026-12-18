package reliabletransport

import (
	"testing"

	"github.com/ooni/minivpn/internal/model"
)

// Tests for the osat changes (see OSAT.md).

// Retransmissions of packets already held or already passed up take no room: with the queue full
// of copies, the missing packet would be dropped (but ACKed) and the channel would stall.
func TestOsatMaybeInsertIncomingDuplicates(t *testing.T) {
	r := newReliableReceiver(model.NewTestLogger(), make(chan incomingPacketSeen, 100))
	for round := 0; round < 3; round++ {
		for id := model.PacketID(2); id <= 6; id++ {
			if !r.MaybeInsertIncoming(&model.Packet{ID: id}) {
				t.Fatalf("round %d: packet %d not inserted", round, id)
			}
		}
	}
	if len(r.incomingPackets) != 5 {
		t.Fatalf("queue has %d packets, want 5 (no copies)", len(r.incomingPackets))
	}
	if !r.MaybeInsertIncoming(&model.Packet{ID: 1}) {
		t.Fatal("missing packet 1 not inserted")
	}
	if got := r.NextIncomingSequence(); len(got) != 6 {
		t.Fatalf("passed up %d packets, want 6", len(got))
	}
	// a copy of a packet already passed up: accepted (to ACK it again), not queued
	if !r.MaybeInsertIncoming(&model.Packet{ID: 3}) || len(r.incomingPackets) != 0 {
		t.Fatalf("old packet: queue %d", len(r.incomingPackets))
	}
}
