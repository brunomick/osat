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

// With the queue full of packets after a gap (all of them already ACKed), the missing packet still
// gets in, and the sequence moves on.
func TestOsatMaybeInsertIncomingFullQueue(t *testing.T) {
	r := newReliableReceiver(model.NewTestLogger(), make(chan incomingPacketSeen, 100))
	for id := model.PacketID(2); id < 2+RELIABLE_RECV_BUFFER_SIZE; id++ {
		if !r.MaybeInsertIncoming(&model.Packet{ID: id}) {
			t.Fatalf("packet %d not inserted", id)
		}
	}
	if r.MaybeInsertIncoming(&model.Packet{ID: 2 + RELIABLE_RECV_BUFFER_SIZE}) {
		t.Fatal("full queue: a later packet got in")
	}
	if !r.MaybeInsertIncoming(&model.Packet{ID: 1}) {
		t.Fatal("full queue: the next packet in sequence did not get in")
	}
	if got := r.NextIncomingSequence(); len(got) != RELIABLE_RECV_BUFFER_SIZE+1 {
		t.Fatalf("passed up %d packets, want %d", len(got), RELIABLE_RECV_BUFFER_SIZE+1)
	}
}
