package sessions

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"time"

	"github.com/coder/websocket"
)

// BinaryProtocol lets notices and interactive RPCs pass between pieces of a file.
// A peer that does not select it uses the original JSON-only wire.
const BinaryProtocol = "iridium.pieces.v1"

func NewWS(c *websocket.Conn) *WS {
	w := &WS{C: c}
	if c.Subprotocol() == BinaryProtocol {
		w.bulk = make(chan struct{}, 1)
	}
	return w
}

// One large []byte argument or result per RPC. The JSON slot is null. Only the
// typed RPC decoder can consume the bytes, after the normal peer checks.
type binaryPart struct {
	slot int
	data []byte
}

func partFor(c Conn) *binaryPart {
	if w, ok := c.(*WS); ok && w.bulk != nil {
		return &binaryPart{}
	}
	return nil
}

func (p *binaryPart) encode(i int, v any) (json.RawMessage, error) {
	if b, ok := v.([]byte); ok && p != nil && p.data == nil && len(b) > frame && len(b) <= MaxFolderRead {
		p.slot, p.data = i, b
		return json.RawMessage("null"), nil
	}
	return json.Marshal(v)
}

func (p *binaryPart) decode(i int, b json.RawMessage, dst any) error {
	if p != nil && p.data != nil && p.slot == i {
		v, ok := dst.(*[]byte)
		if !ok {
			return errors.New("sessions: unexpected byte argument")
		}
		*v = p.data
		return nil
	}
	return json.Unmarshal(b, dst)
}

// The first binary message is slot (one byte), size (uint32), and the JSON
// envelope. Subsequent binary messages are raw bytes until size is reached.
// Text messages remain independent. An interrupted transfer ends the connection.
func (w *WS) writePart(ctx context.Context, header []byte, p *binaryPart) error {
	select {
	case w.bulk <- struct{}{}:
		defer func() { <-w.bulk }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	begin := make([]byte, 5+len(header))
	begin[0] = byte(p.slot)
	binary.BigEndian.PutUint32(begin[1:], uint32(len(p.data)))
	copy(begin[5:], header)
	send := func(b []byte) error {
		limit, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := w.C.Write(limit, websocket.MessageBinary, b); err != nil {
			w.C.CloseNow()
			return err
		}
		return nil
	}
	if err := send(begin); err != nil {
		return err
	}
	for off := 0; off < len(p.data); off += frame {
		if err := send(p.data[off:min(off+frame, len(p.data))]); err != nil {
			return err
		}
	}
	return nil
}

func (w *WS) receivePart(b []byte) error {
	if w.pending != nil {
		p := w.pending.part
		if len(b) == 0 || len(b) > frame || len(b) > cap(p.data)-len(p.data) {
			return errors.New("sessions: invalid byte count")
		}
		p.data = append(p.data, b...)
		return nil
	}
	if len(b) < 5 {
		return errors.New("sessions: short binary header")
	}
	size := binary.BigEndian.Uint32(b[1:])
	var m Msg
	if size == 0 || size > MaxFolderRead || json.Unmarshal(b[5:], &m) != nil || m.ID == 0 {
		return errors.New("sessions: invalid binary header")
	}
	args := m.A
	if m.M == "" {
		args = m.R
	}
	i := int(b[0])
	if i >= len(args) || string(args[i]) != "null" {
		return errors.New("sessions: invalid binary slot")
	}
	m.part = &binaryPart{slot: i, data: make([]byte, 0, size)}
	w.pending = &m
	return nil
}
