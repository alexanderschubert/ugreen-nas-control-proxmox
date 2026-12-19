package mqtt

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type msg struct {
	topic, payload string
	retain         bool
}

// broker is a minimal MQTT broker: it accepts a connection, answers CONNECT with CONNACK (code), and records every PUBLISH.
type broker struct {
	ln       net.Listener
	code     byte
	mu       sync.Mutex
	msgs     []msg
	connects int
	ids      []string
}

func newBroker(t *testing.T, code byte) *broker {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &broker{ln: ln, code: code}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go b.serve(conn)
		}
	}()
	return b
}

func (b *broker) settings() Settings {
	host, port, _ := net.SplitHostPort(b.ln.Addr().String())
	p, _ := strconv.Atoi(port)
	return Settings{Host: host, Port: p, Name: "nas", Interval: 2}
}

func (b *broker) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	typ, _, body, err := readPacket(r)
	if err != nil || typ != mqttConnect {
		return
	}
	n := int(body[10])<<8 | int(body[11]) // after the protocol name (6 bytes), the level, the flags and the keep-alive: the client identifier
	b.mu.Lock()
	b.connects++
	b.ids = append(b.ids, string(body[12:12+n]))
	b.mu.Unlock()
	conn.Write([]byte{mqttConnack << 4, 2, 0, b.code})
	for {
		typ, flags, body, err := readPacket(r)
		if err != nil {
			return
		}
		switch typ {
		case mqttPublish:
			l := int(body[0])<<8 | int(body[1])
			b.mu.Lock()
			b.msgs = append(b.msgs, msg{string(body[2 : 2+l]), string(body[2+l:]), flags&1 == 1})
			b.mu.Unlock()
		case mqttPingreq:
			conn.Write([]byte{mqttPingresp << 4, 0})
		case mqttDisconn:
			return
		}
	}
}

func (b *broker) wait(t *testing.T, what string, ok func([]msg) bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		b.mu.Lock()
		got := ok(append([]msg(nil), b.msgs...))
		b.mu.Unlock()
		if got {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	t.Fatalf("waited for %s; got %+v", what, b.msgs)
}

func has(msgs []msg, topic, payload string, retain bool) bool {
	for _, m := range msgs {
		if m.topic == topic && strings.Contains(m.payload, payload) && m.retain == retain {
			return true
		}
	}
	return false
}

func TestPublisherPublishesAndStops(t *testing.T) {
	b := newBroker(t, 0)
	var mu sync.Mutex
	on, s := true, b.settings()
	p := &Publisher{
		Get:   func() (bool, Settings) { mu.Lock(); defer mu.Unlock(); return on, s },
		State: func() any { return map[string]any{"model": "DXP2800", "cpu_c": 51} },
	}
	if p.Status().State != "off" {
		t.Errorf("before it runs: %+v", p.Status())
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	b.wait(t, "availability online (retained)", func(m []msg) bool { return has(m, "ugreen-nas/nas/availability", "online", true) })
	b.wait(t, "a state", func(m []msg) bool { return has(m, "ugreen-nas/nas/state", `"model":"DXP2800"`, false) })
	if st := p.Status(); st.State != "connected" {
		t.Errorf("connected: %+v", st)
	}

	mu.Lock()
	on = false
	mu.Unlock()
	b.wait(t, "offline when it is switched off", func(m []msg) bool { return has(m, "ugreen-nas/nas/availability", "offline", true) })
	deadline := time.Now().Add(3 * time.Second)
	for p.Status().State != "off" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if st := p.Status(); st.State != "off" {
		t.Errorf("switched off: %+v", st)
	}
	cancel()
	<-done
}

func TestPublisherReconnectsWhenTheSettingsChange(t *testing.T) {
	b := newBroker(t, 0)
	var mu sync.Mutex
	s := b.settings()
	p := &Publisher{Get: func() (bool, Settings) { mu.Lock(); defer mu.Unlock(); return true, s }, State: func() any { return 1 }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	b.wait(t, "the first name", func(m []msg) bool { return has(m, "ugreen-nas/nas/availability", "online", true) })
	mu.Lock()
	s.Name = "other"
	mu.Unlock()
	b.wait(t, "the new name", func(m []msg) bool { return has(m, "ugreen-nas/other/availability", "online", true) })
	b.mu.Lock()
	if b.connects != 2 || b.ids[0] != "ugreen-nas-proxmox-nas" || b.ids[1] != "ugreen-nas-proxmox-other" {
		t.Errorf("connections %d %v", b.connects, b.ids)
	}
	b.mu.Unlock()
	cancel()
	<-done
}

func TestPublisherReportsABrokerThatRefuses(t *testing.T) {
	b := newBroker(t, 5) // not authorized
	p := &Publisher{Get: func() (bool, Settings) { return true, b.settings() }, State: func() any { return 1 }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for p.Status().State != "failed" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if st := p.Status(); st.State != "failed" || !strings.Contains(st.Reason, "not authorized") {
		t.Errorf("a refused login: %+v", st)
	}
	cancel()
	<-done
}

func TestBadSettingsAreReportedNotTried(t *testing.T) {
	p := &Publisher{Get: func() (bool, Settings) { return true, Settings{Host: "", Port: 1883, Name: "nas", Interval: 5} }, State: func() any { return 1 }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	time.Sleep(200 * time.Millisecond)
	if st := p.Status(); st.State != "failed" || !strings.Contains(st.Reason, "broker") {
		t.Errorf("no broker: %+v", st)
	}
	cancel()
	<-done
}

func TestSettingsCheck(t *testing.T) {
	ok := Settings{Host: "mqtt.lan", Port: 1883, Name: "dxp-2800", Interval: 5}
	if err := ok.Check(); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*Settings){
		"no host":       func(s *Settings) { s.Host = "" },
		"a url":         func(s *Settings) { s.Host = "mqtt://x" },
		"port 0":        func(s *Settings) { s.Port = 0 },
		"port too high": func(s *Settings) { s.Port = 70000 },
		"name with /":   func(s *Settings) { s.Name = "a/b" },
		"empty name":    func(s *Settings) { s.Name = "" },
		"name with #":   func(s *Settings) { s.Name = "a#" },
		"interval 1":    func(s *Settings) { s.Interval = 1 },
		"interval 61":   func(s *Settings) { s.Interval = 61 },
	} {
		s := ok
		mut(&s)
		if s.Check() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if (Settings{Host: "fe80::1", Port: 1883}).addr() != "[fe80::1]:1883" {
		t.Errorf("an IPv6 address needs brackets: %s", Settings{Host: "fe80::1", Port: 1883}.addr())
	}
}

func TestTest(t *testing.T) {
	good := newBroker(t, 0)
	if err := Test(good.settings()); err != nil {
		t.Errorf("a good broker: %v", err)
	}
	good.mu.Lock()
	id := good.ids[0]
	good.mu.Unlock()
	if !strings.HasSuffix(id, "-test") {
		t.Errorf("the test has an identifier of its own: %q", id)
	}
	refused := newBroker(t, 4) // bad user name or password
	if err := Test(refused.settings()); err == nil || !strings.Contains(err.Error(), "user name or password") {
		t.Errorf("a refused login: %v", err)
	}
	if err := Test(Settings{Host: "127.0.0.1", Port: 1, Name: "nas", Interval: 5}); err == nil {
		t.Error("nothing listens there")
	}
	if err := Test(Settings{}); err == nil {
		t.Error("empty settings")
	}
}
