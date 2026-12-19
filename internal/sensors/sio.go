package sensors

import "errors"

// sioSession unlocks the IT8613E Super-I/O at 0x2e, checks the chip id, selects the logical device ldn, runs fn and
// always leaves the configuration mode. rd reads a register; wr writes one and is only for callers that name their
// registers (see SetPowerOn).
func sioSession(io PortIO, ldn byte, fn func(rd func(reg byte) byte, wr func(reg, v byte) error) error) error {
	const sio = 0x2e
	for _, v := range []byte{0x87, 0x01, 0x55, 0x55} {
		if err := io.Out(sio, v); err != nil {
			return err
		}
	}
	defer func() { io.Out(sio, 0x02); io.Out(sio+1, 0x02) }()
	rd := func(reg byte) byte {
		io.Out(sio, reg)
		b, _ := io.In(sio + 1)
		return b
	}
	wr := func(reg, v byte) error {
		if err := io.Out(sio, reg); err != nil {
			return err
		}
		return io.Out(sio+1, v)
	}
	if id := uint16(rd(0x20))<<8 | uint16(rd(0x21)); id != 0x8613 {
		return errors.New("Super-I/O chip is not an IT8613E")
	}
	io.Out(sio, sioIndexReg)
	io.Out(sio+1, ldn)
	return fn(rd, wr)
}

// readSIO reads registers of one logical device in one session.
func readSIO(io PortIO, ldn byte, regs ...byte) ([]byte, error) {
	out := make([]byte, len(regs))
	err := sioSession(io, ldn, func(rd func(byte) byte, _ func(byte, byte) error) error {
		for i, r := range regs {
			out[i] = rd(r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
