package mqtt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// logf writes to the standard error, which the journal collects.
func logf(format string, a ...any) { fmt.Fprintf(os.Stderr, format+"\n", a...) }

func reasonOf(err error) string { return strings.TrimPrefix(err.Error(), "mqtt: ") }

// Settings are what the broker needs to know.
type Settings struct {
	Host     string
	Port     int
	TLS      bool
	User     string
	Pass     string
	Name     string // in the topics and the client identifier
	Interval int    // seconds between two states
}

// NameRe is what a name in the topics may look like.
var NameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// Check says why the settings cannot work, or nil.
func (s Settings) Check() error {
	switch {
	case s.Host == "" || len(s.Host) > 253 || strings.ContainsAny(s.Host, " /\\@\"'"):
		return errors.New("the broker is a host name or an IP address")
	case s.Port < 1 || s.Port > 65535:
		return errors.New("the port is 1 to 65535")
	case !NameRe.MatchString(s.Name):
		return errors.New("the name has letters, digits, _ and -, at most 40")
	case s.Interval < 2 || s.Interval > 60:
		return errors.New("the interval is 2 to 60 seconds")
	}
	return nil
}

// Base is the topic below which everything goes.
func (s Settings) Base() string { return "ugreen-nas/" + s.Name }

func (s Settings) addr() string {
	h := s.Host
	if strings.Contains(h, ":") && !strings.HasPrefix(h, "[") { // an IPv6 address
		h = "[" + h + "]"
	}
	return fmt.Sprintf("%s:%d", h, s.Port)
}

func (s Settings) client(id string) *client {
	c := &client{addr: s.addr(), useTLS: s.TLS, user: s.User, pass: s.Pass, clientID: id}
	c.willTopic, c.willPayload = s.Base()+"/availability", []byte("offline")
	return c
}

// Status is what the publisher is doing, for the page.
type Status struct {
	State  string `json:"state"` // off, connecting, connected or failed
	Reason string `json:"reason,omitempty"`
}

// Publisher sends the state to the broker every Interval seconds while it is switched on. It reads its settings before every second, so a
// change on the page takes effect within a second, and it holds one connection at a time.
type Publisher struct {
	// Get gives whether the publisher is on and the current settings.
	Get func() (bool, Settings)
	// State builds the payload of the state topic; it is encoded as JSON.
	State func() any

	mu     sync.Mutex
	status Status
}

// Status is what the publisher does right now.
func (p *Publisher) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status.State == "" {
		return Status{State: "off"}
	}
	return p.status
}

func (p *Publisher) set(state, reason string) {
	p.mu.Lock()
	p.status = Status{State: state, Reason: reason}
	p.mu.Unlock()
}

// Run serves until ctx ends; the broker gets "offline" first, in the order of the connection.
func (p *Publisher) Run(ctx context.Context) {
	var running *Settings
	var stop chan struct{}
	var done chan struct{}
	halt := func() {
		if stop != nil {
			close(stop)
			<-done
		}
		stop, done, running = nil, nil, nil
	}
	defer halt()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		on, s := p.Get()
		switch {
		case !on || s.Check() != nil:
			halt()
			if !on {
				p.set("off", "")
			} else {
				p.set("failed", s.Check().Error())
			}
		case running == nil || *running != s:
			halt()
			cp := s
			running = &cp
			stop, done = make(chan struct{}), make(chan struct{})
			p.set("connecting", "")
			go func(s Settings, stop, done chan struct{}) {
				defer close(done)
				p.serve(s, stop)
			}(s, stop, done)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (p *Publisher) serve(s Settings, stop <-chan struct{}) {
	c := s.client("ugreen-nas-proxmox-" + s.Name)
	c.onStatus = p.set
	c.onConnect = func() { _ = c.publish(s.Base()+"/availability", []byte("online"), true) }
	go c.run(stop)
	t := time.NewTicker(time.Duration(s.Interval) * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			b, err := json.Marshal(p.State())
			if err != nil {
				logf("mqtt: the state cannot be encoded: %v", err)
				continue
			}
			_ = c.publish(s.Base()+"/state", b, false) // not connected yet: the next one goes out
		}
	}
}

// Test connects once with the settings and hangs up. It has a client identifier of its own, so a running publisher keeps its session.
func Test(s Settings) error {
	if err := s.Check(); err != nil {
		return err
	}
	c := s.client("ugreen-nas-proxmox-" + s.Name + "-test")
	c.willTopic, c.willPayload = "", nil
	conn, _, err := c.dial()
	if err != nil {
		return errors.New(reasonOf(err))
	}
	_, _ = conn.Write(packet(mqttDisconn, 0, nil))
	return conn.Close()
}
