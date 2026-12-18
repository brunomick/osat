package datachannel

import (
	"hash"
	"math"
	"sync"

	"github.com/ooni/minivpn/internal/model"
)

// keySlot holds the different local and remote keys.
type keySlot [64]byte

// dataChannelState is the state of the data channel.
type dataChannelState struct {
	dataCipher dataCipher

	// outgoing and incoming nomenclature is probably more adequate here.
	hmacLocal       hash.Hash
	hmacRemote      hash.Hash
	cipherKeyLocal  keySlot
	cipherKeyRemote keySlot
	hmacKeyLocal    keySlot
	hmacKeyRemote   keySlot

	// TODO(ainghazal): we need to keep a local packetID too. It should be separated from the control channel.
	// TODO: move this to sessionManager perhaps?
	remotePacketID model.PacketID
	// replayWindow has bit i set if remotePacketID-i was received.
	replayWindow uint64

	hash func() hash.Hash
	mu   sync.Mutex

	// not used at the moment, paving the way for key rotation.
	// keyID           int
}

// SetRemotePacketID stores the passed packetID internally.
func (dcs *dataChannelState) SetRemotePacketID(id model.PacketID) {
	dcs.mu.Lock()
	defer dcs.mu.Unlock()
	dcs.remotePacketID = model.PacketID(id)
	dcs.replayWindow = 1
}

// replayWindowSize is how far behind the highest packet ID received a packet may still arrive
// (UDP reorders packets): like OpenVPN's replay-window, it is accepted if it was not received.
const replayWindowSize = 64

// checkReplay accepts each remote packet ID once: it returns ErrReplayAttack for one already
// received, or too far behind the highest one.
func (dcs *dataChannelState) checkReplay(id model.PacketID) error {
	dcs.mu.Lock()
	defer dcs.mu.Unlock()
	top := dcs.remotePacketID
	switch {
	case id == 0:
		return ErrReplayAttack
	case id > top:
		if shift := id - top; shift >= replayWindowSize {
			dcs.replayWindow = 0
		} else {
			dcs.replayWindow <<= shift
		}
		dcs.replayWindow |= 1
		dcs.remotePacketID = id
		return nil
	case top-id >= replayWindowSize:
		return ErrReplayAttack
	}
	bit := uint64(1) << (top - id)
	if dcs.replayWindow&bit != 0 {
		return ErrReplayAttack
	}
	dcs.replayWindow |= bit
	return nil
}

// RemotePacketID returns the last known remote packetID. It returns an error
// if the stored packet id has reached the maximum capacity of the packetID
// type.
func (dcs *dataChannelState) RemotePacketID() (model.PacketID, error) {
	dcs.mu.Lock()
	defer dcs.mu.Unlock()
	pid := dcs.remotePacketID
	if pid == math.MaxUint32 {
		// we reached the max packetID, increment will overflow
		return 0, ErrExpiredKey
	}
	return pid, nil
}
