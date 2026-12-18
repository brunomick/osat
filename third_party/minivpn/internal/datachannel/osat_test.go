package datachannel

import (
	"bytes"
	"errors"
	"testing"

	"github.com/ooni/minivpn/internal/model"
	"github.com/ooni/minivpn/internal/wire"
	"github.com/ooni/minivpn/pkg/config"
)

// Tests for the osat changes (see OSAT.md).

// testingPair returns a data channel that writes and one that reads what the first one wrote (the
// keys of one are the reverse of the other).
func testingPair(aead bool, compress config.Compression) (w, r *DataChannel) {
	sess := makeTestingSession()
	opt := &config.OpenVPNOptions{Compress: compress}
	logger := config.NewConfig().Logger()
	mk := func(st *dataChannelState) *DataChannel {
		d := &DataChannel{options: opt, sessionManager: sess, state: st, log: logger}
		if aead {
			d.decodeFn, d.encryptEncodeFn = decodeEncryptedPayloadAEAD, encryptAndEncodePayloadAEAD
		} else {
			d.decodeFn, d.encryptEncodeFn = decodeEncryptedPayloadNonAEAD, encryptAndEncodePayloadNonAEAD
		}
		d.decryptFn = st.dataCipher.decrypt
		return d
	}
	if !aead {
		return mk(makeTestingStateNonAEAD()), mk(makeTestingStateNonAEADReversed())
	}
	ws, rs := makeTestingStateAEAD(), makeTestingStateAEAD()
	rs.cipherKeyLocal, rs.cipherKeyRemote = ws.cipherKeyRemote, ws.cipherKeyLocal
	rs.hmacKeyLocal, rs.hmacKeyRemote = ws.hmacKeyRemote, ws.hmacKeyLocal
	return mk(ws), mk(rs)
}

// sendAndReceive writes payload with w and returns the packet as the other end parses it.
func sendAndReceive(t *testing.T, w *DataChannel, payload []byte) *model.Packet {
	t.Helper()
	out, err := w.writePacket(append([]byte(nil), payload...))
	if err != nil {
		t.Fatalf("writePacket: %v", err)
	}
	raw, err := wire.MarshalPacket(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := wire.UnmarshalPacket(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOsatDataRoundTrip(t *testing.T) {
	payload := []byte{0x45, 0x00, 0x00, 0x14, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x11, 0x22, 0x33}
	for _, aead := range []bool{false, true} {
		for _, compress := range []config.Compression{config.CompressionEmpty, config.CompressionStub, config.CompressionLZONo} {
			w, r := testingPair(aead, compress)
			for i := 0; i < 3; i++ {
				p := sendAndReceive(t, w, payload)
				if !aead {
					// CBC: the plaintext is packet ID | compression framing | payload
					plain, err := r.decrypt(p.Payload)
					if err != nil {
						t.Fatalf("aead=%v compress=%q: decrypt: %v", aead, compress, err)
					}
					if id := plain[:4]; !bytes.Equal(id, []byte{0, 0, 0, byte(i + 1)}) {
						t.Fatalf("compress=%q: packet ID %x first", compress, id)
					}
					if marker := map[config.Compression]byte{config.CompressionStub: 0xfb, config.CompressionLZONo: 0xfa}[compress]; marker != 0 && plain[4] != marker {
						t.Fatalf("compress=%q: framing byte %x, want %x", compress, plain[4], marker)
					}
				}
				got, err := r.readPacket(p)
				if err != nil {
					t.Fatalf("aead=%v compress=%q: readPacket: %v", aead, compress, err)
				}
				if !bytes.Equal(got, payload) {
					t.Fatalf("aead=%v compress=%q: got %x, want %x", aead, compress, got, payload)
				}
				// the same packet again is a replay
				if _, err := r.readPacket(p); !errors.Is(err, ErrReplayAttack) {
					t.Fatalf("aead=%v compress=%q: replayed packet: err = %v", aead, compress, err)
				}
			}
		}
	}
}

func TestOsatReadPacketBadInput(t *testing.T) {
	w, r := testingPair(false, config.CompressionEmpty)
	p := sendAndReceive(t, w, []byte("hello"))
	bad := *p
	bad.Payload = append([]byte(nil), p.Payload...)
	bad.Payload[len(bad.Payload)-1] ^= 0xff
	if _, err := r.readPacket(&bad); !errors.Is(err, ErrCannotDecrypt) { // bad HMAC: no panic (logger set)
		t.Fatalf("bad hmac: err = %v", err)
	}
	ctrl := *p
	ctrl.Opcode = model.P_CONTROL_V1
	if _, err := r.readPacket(&ctrl); !errors.Is(err, ErrCannotDecrypt) {
		t.Fatalf("control packet: err = %v", err)
	}
	if _, err := r.state.dataCipher.decrypt(r.state.cipherKeyRemote[:], &encryptedData{iv: make([]byte, 16), ciphertext: make([]byte, 17)}); !errors.Is(err, ErrCannotDecrypt) {
		t.Fatalf("partial block: err = %v", err)
	}
	if _, err := maybeDecompress([]byte{0, 0, 0, 1, 0xfb}, r.state, &config.OpenVPNOptions{Compress: config.CompressionStub}); !errors.Is(err, ErrBadInput) {
		t.Fatalf("empty stub payload: err = %v", err)
	}
}

func TestOsatCheckReplay(t *testing.T) {
	st := &dataChannelState{}
	steps := []struct {
		id model.PacketID
		ok bool
	}{
		{0, false}, {1, true}, {1, false}, {3, true}, {2, true}, {2, false}, {3, false},
		{100, true}, {37, true}, {36, false}, {99, true}, {99, false}, {200, true}, {100, false},
	}
	for _, s := range steps {
		if err := st.checkReplay(s.id); (err == nil) != s.ok {
			t.Fatalf("id %d: err = %v, want ok=%v", s.id, err, s.ok)
		}
	}
}
