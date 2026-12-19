package sensors

import "errors"

// readSIO reads registers of one logical device of an IT8613E Super-I/O at 0x2e in one configuration session. It
// unlocks, checks the chip id, selects the device, reads and always leaves the configuration mode. It writes nothing
// but the index and the device number.
func readSIO(io PortIO, ldn byte, regs ...byte) ([]byte, error) {
	const sio = 0x2e
	for _, v := range []byte{0x87, 0x01, 0x55, 0x55} {
		if err := io.Out(sio, v); err != nil {
			return nil, err
		}
	}
	defer func() { io.Out(sio, 0x02); io.Out(sio+1, 0x02) }()
	rd := func(reg byte) byte {
		io.Out(sio, reg)
		b, _ := io.In(sio + 1)
		return b
	}
	if id := uint16(rd(0x20))<<8 | uint16(rd(0x21)); id != 0x8613 {
		return nil, errors.New("Super-I/O chip is not an IT8613E")
	}
	io.Out(sio, sioIndexReg)
	io.Out(sio+1, ldn)
	out := make([]byte, len(regs))
	for i, r := range regs {
		out[i] = rd(r)
	}
	return out, nil
}
