//go:build !linux

package hw

import "errors"

var errLinux = errors.New("only available on Linux")

func SMBusReadWord(dev string, addr, cmd uint8) (uint16, error) { return 0, errLinux }

type Ports struct{}

func OpenPorts(path string) (*Ports, error)    { return nil, errLinux }
func (p *Ports) Close() error                  { return nil }
func (p *Ports) In(port uint16) (byte, error)  { return 0, errLinux }
func (p *Ports) Out(port uint16, v byte) error { return errLinux }
func Lock(path string) (func(), error)         { return nil, errLinux }
