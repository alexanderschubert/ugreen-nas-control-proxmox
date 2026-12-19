package jobs

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

func ago(h float64) int64 { return now.Add(-time.Duration(h * float64(time.Hour))).Unix() }

func list(items ...string) []byte { return []byte("[" + join(items) + "]") }

func join(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}

func pbs(kind, id string, start, end int64, status string) string {
	if end == 0 {
		return fmt.Sprintf(`{"upid":"x","worker_type":%q,"worker_id":%q,"starttime":%d}`, kind, id, start)
	}
	return fmt.Sprintf(`{"upid":"x","worker_type":%q,"worker_id":%q,"starttime":%d,"endtime":%d,"status":%q}`, kind, id, start, end, status)
}

func TestPBSTasks(t *testing.T) {
	for _, c := range []struct {
		name string
		out  []byte
		want State
	}{
		{"nothing happens", list(pbs("backup", "s:vm/100", ago(30), ago(29.9), "OK")), State{}},
		{"a backup runs", list(pbs("backup", "s:vm/100", ago(0.2), 0, "")), State{Running: true}},
		{"a backup failed", list(pbs("backup", "s:vm/100", ago(3), ago(2.9), "backup failed: connection reset")), State{Failed: true}},
		{"warnings are not a failure", list(pbs("backup", "s:vm/100", ago(3), ago(2.9), "WARNINGS: 2")), State{}},
		{"a later good run of the same job clears it", list(
			pbs("backup", "s:vm/100", ago(5), ago(4.9), "backup failed"),
			pbs("backup", "s:vm/100", ago(1), ago(0.9), "OK")), State{}},
		{"a later good run of another job does not", list(
			pbs("backup", "s:vm/100", ago(5), ago(4.9), "backup failed"),
			pbs("backup", "s:vm/101", ago(1), ago(0.9), "OK")), State{Failed: true}},
		{"an old failure is forgotten", list(pbs("syncjob", "s:remote:x:s", ago(70), ago(69.9), "sync failed")), State{}},
		{"running and failed together", list(
			pbs("verificationjob", "v1", ago(2), ago(1.9), "verification failed"),
			pbs("garbage_collection", "s", ago(0.1), 0, "")), State{Running: true, Failed: true}},
		{"a task of another kind is ignored", list(pbs("reader", "s:vm/100", ago(0.1), 0, ""), pbs("logrotate", "", ago(2), ago(1.9), "error")), State{}},
		{"a crashed task that never ended is not running for ever", list(pbs("backup", "s:vm/100", ago(20), 0, "")), State{}},
	} {
		got, ok := Parse(c.out, pbsKinds, now)
		if !ok || got != c.want {
			t.Errorf("%s: %+v (ok %v), want %+v", c.name, got, ok, c.want)
		}
	}
}

func TestPVETasks(t *testing.T) {
	run := fmt.Sprintf(`[{"type":"vzdump","id":"","starttime":%d}]`, ago(0.5))
	failed := fmt.Sprintf(`[{"type":"vzdump","id":"101","starttime":%d,"endtime":%d,"status":"job errors"},{"type":"qmstart","id":"100","starttime":%d,"endtime":%d,"status":"OK"}]`, ago(4), ago(3.9), ago(2), ago(2))
	if st, _ := Parse([]byte(run), pveKinds, now); !st.Running {
		t.Errorf("a vzdump runs: %+v", st)
	}
	if st, _ := Parse([]byte(failed), pveKinds, now); !st.Failed || st.Running {
		t.Errorf("a vzdump failed: %+v", st)
	}
}

func TestReadCommands(t *testing.T) {
	var calls [][]string
	run := func(n string, a ...string) ([]byte, error) {
		calls = append(calls, append([]string{n}, a...))
		return []byte("[]"), nil
	}
	Read(run, "pbs", "x", now)
	Read(run, "pve", "nas1", now)
	want := [][]string{
		{"proxmox-backup-manager", "task", "list", "--output-format", "json", "--limit", "100"},
		{"pvesh", "get", "/nodes/nas1/tasks", "--limit", "100", "--output-format", "json"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("%v", calls)
	}
}

func TestReadFailsQuietly(t *testing.T) {
	bad := func(string, ...string) ([]byte, error) { return nil, errors.New("no such tool") }
	if st, ok := Read(bad, "pbs", "x", now); ok || st != (State{}) {
		t.Errorf("a failing call says nothing: %+v %v", st, ok)
	}
	garbage := func(string, ...string) ([]byte, error) { return []byte("not json"), nil }
	if _, ok := Read(garbage, "pve", "x", now); ok {
		t.Error("unreadable output is not a state")
	}
	if _, ok := Read(garbage, "", "x", now); ok {
		t.Error("an unknown product has no tasks")
	}
}
