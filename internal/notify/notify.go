// Package notify sends messages from the service to Proxmox. It mails root through sendmail: Proxmox turns mail for root into a
// notification of the type system-mail, which its matchers and targets (mail, Gotify, webhook) then handle like any other.
package notify

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Settings choose which events are sent. Enabled is the master switch.
type Settings struct {
	Enabled   bool `json:"enabled"`
	Stall     bool `json:"stall"`     // a fan stands still
	Emergency bool `json:"emergency"` // an emergency limit is reached, the fans run at full speed
}

// Subject prefix of every message, so a matcher can pick them out.
const Prefix = "UGREEN NAS Control: "

// Mail sends through sendmail. Run feeds the message to the program on stdin.
type Mail struct {
	Bin  string
	Run  func(stdin, name string, args ...string) error
	Host string // shown in the message; empty takes the host name
}

// Send mails root with a subject and a text.
func (m Mail) Send(subject, body string) error {
	if m.Bin == "" {
		return fmt.Errorf("sendmail not found: install and set up Postfix (it comes with Proxmox)")
	}
	host := m.Host
	if host == "" {
		host, _ = os.Hostname()
	}
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	msg := "To: root\nFrom: root\nSubject: " + Prefix + subject + "\nContent-Type: text/plain; charset=UTF-8\nX-Mailer: ugreen-nas-control-proxmox\n\n" +
		body + "\n\nGesendet von UGREEN NAS Control auf " + host + ".\n"
	return m.Run(msg, m.Bin, "-i", "-t")
}

// Watcher looks at the state now and then and sends a message when something goes wrong: once when it starts, not on every look.
type Watcher struct {
	Send      func(subject, body string) error
	Settings  func() Settings
	Stalled   func() bool
	Emergency func() (bool, string) // active, and why
	Log       func(format string, args ...any)
	// MinGap is the shortest time between two messages of the same kind, so a fan that stalls and recovers over and over does not flood.
	MinGap time.Duration
	Now    func() time.Time

	mu         sync.Mutex
	stall, emg bool
	last       map[string]time.Time
}

func (w *Watcher) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// Tick is one look.
func (w *Watcher) Tick() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.last == nil {
		w.last = map[string]time.Time{}
	}
	s := w.Settings()
	if w.Stalled != nil {
		cur := w.Stalled()
		if cur && !w.stall && s.Enabled && s.Stall {
			w.send("stall", "Lüfter steht", "Ein angesteuerter Lüfter meldet 0 U/min. Der Lüfter-Chip regelt wieder selbst (Automatik), bis der Dienst es erneut versucht. Prüfe den Lüfter und die Belüftung des NAS.")
		}
		w.stall = cur
	}
	if w.Emergency != nil {
		cur, why := w.Emergency()
		if cur && !w.emg && s.Enabled && s.Emergency {
			w.send("emergency", "Notfall-Grenze erreicht", "Die Lüfter laufen mit voller Drehzahl: "+why+". Prüfe die Temperaturen und die Kühlung.")
		}
		w.emg = cur
	}
}

func (w *Watcher) send(kind, subject, body string) {
	gap := w.MinGap
	if t, ok := w.last[kind]; ok && w.now().Sub(t) < gap {
		return
	}
	w.last[kind] = w.now()
	if err := w.Send(subject, body); err != nil && w.Log != nil {
		w.Log("notification %q not sent: %v", subject, err)
	}
}
