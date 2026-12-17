// Package modbus implements the daemon's read-only Modbus TCP acquisition path.
package modbus

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

var malformed = errors.New("invalid Modbus TCP response")

func (b block) validRange() bool {
	return b.count > 0 && b.count <= 125 && int(b.start)+int(b.count) <= 65536
}

// Holding registers only. The request PDU is fixed; no caller-supplied function.
func holding(rw io.ReadWriter, tx uint16, unit byte, b block) ([]byte, error) {
	if !b.validRange() {
		return nil, errors.New("invalid holding register range")
	}
	order := binary.BigEndian
	req := [12]byte{5: 6, 6: unit, 7: 3}
	order.PutUint16(req[:], tx)
	order.PutUint16(req[8:], b.start)
	order.PutUint16(req[10:], b.count)
	if n, err := rw.Write(req[:]); err != nil {
		return nil, err
	} else if n != len(req) {
		return nil, io.ErrShortWrite
	}
	var header [7]byte
	if _, err := io.ReadFull(rw, header[:]); err != nil {
		return nil, err
	}
	size := int(order.Uint16(header[4:]))
	bytes := 2 * int(b.count)
	if order.Uint16(header[:]) != tx || order.Uint16(header[2:]) != 0 || header[6] != unit || (size != 3 && size != 3+bytes) {
		return nil, malformed
	}
	var pdu [252]byte
	if _, err := io.ReadFull(rw, pdu[:size-1]); err != nil {
		return nil, err
	}
	if size == 3 {
		if pdu[0] != 0x83 || pdu[1] == 0 {
			return nil, malformed
		}
		return nil, fmt.Errorf("holding register exception 0x%02x", pdu[1])
	}
	if pdu[0] != 3 || int(pdu[1]) != bytes {
		return nil, malformed
	}
	return pdu[2 : size-1], nil
}
