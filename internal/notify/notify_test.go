package notify

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMailMessage(t *testing.T) {
	var in, bin string
	var args []string
	m := Mail{Bin: "/usr/sbin/sendmail", Host: "nas", Run: func(stdin, name string, a ...string) error { in, bin, args = stdin, name, a; return nil }}
	if err := m.Send("Test\nBcc: x@example.org", "Hallo"); err != nil {
		t.Fatal(err)
	}
	if bin != "/usr/sbin/sendmail" || strings.Join(args, " ") != "-i -t" {
		t.Errorf("call %s %v", bin, args)
	}
	if !strings.Contains(in, "To: root\n") || !strings.Contains(in, "Subject: UGREEN NAS Control: Test Bcc: x@example.org\n") || !strings.Contains(in, "\n\nHallo\n") || !strings.Contains(in, "auf nas") {
		t.Errorf("message:\n%s", in)
	}
	if strings.Count(strings.SplitN(in, "\n\n", 2)[0], "Bcc:") != 0 && strings.Contains(strings.SplitN(in, "\n\n", 2)[0], "\nBcc:") {
		t.Error("a line break in the subject must not add a header")
	}
	if err := (Mail{}).Send("a", "b"); err == nil {
		t.Error("without sendmail the error says so")
	}
}

func TestWatcher(t *testing.T) {
	clock := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	var sent []string
	stalled, emergency := false, false
	set := Settings{Enabled: true, Stall: true, Emergency: true}
	w := &Watcher{
		Send:      func(s, b string) error { sent = append(sent, s); return nil },
		Settings:  func() Settings { return set },
		Stalled:   func() bool { return stalled },
		Emergency: func() (bool, string) { return emergency, "CPU limit reached" },
		MinGap:    10 * time.Minute,
		Now:       func() time.Time { return clock },
	}
	w.Tick()
	if len(sent) != 0 {
		t.Fatal("nothing wrong, nothing sent")
	}
	stalled = true
	w.Tick()
	w.Tick()
	if len(sent) != 1 || sent[0] != "Lüfter steht" {
		t.Errorf("one message when the fan stalls: %v", sent)
	}
	stalled = false
	w.Tick()
	stalled = true
	w.Tick()
	if len(sent) != 1 {
		t.Errorf("the same kind is held back for 10 minutes: %v", sent)
	}
	clock = clock.Add(11 * time.Minute)
	stalled = false
	w.Tick()
	stalled = true
	w.Tick()
	if len(sent) != 2 {
		t.Errorf("after the gap it is sent again: %v", sent)
	}
	emergency = true
	w.Tick()
	if len(sent) != 3 || sent[2] != "Notfall-Grenze erreicht" {
		t.Errorf("emergency: %v", sent)
	}
	// switched off: nothing, and the state is still followed so switching on does not send an old event
	set.Enabled = false
	emergency, stalled = false, false
	w.Tick()
	clock = clock.Add(time.Hour)
	emergency = true
	w.Tick()
	if len(sent) != 3 {
		t.Errorf("off sends nothing: %v", sent)
	}
	set = Settings{Enabled: true, Stall: false, Emergency: true}
	emergency = false
	w.Tick()
	emergency, stalled = true, true
	w.Tick()
	if len(sent) != 4 || sent[3] != "Notfall-Grenze erreicht" {
		t.Errorf("a switched-off kind is not sent: %v", sent)
	}
	w2 := &Watcher{Send: func(string, string) error { return errors.New("no mail") }, Settings: func() Settings { return set }, Stalled: func() bool { return true }, Log: func(string, ...any) {}}
	w2.Tick() // a failing send must not panic or block
}
