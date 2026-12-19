// Package jobs reads the task list of Proxmox for the power LED: whether a backup, sync, verify, prune or garbage collection runs, and
// whether the last run of one of them failed. Only the list is read (`proxmox-backup-manager task list`, `pvesh get .../tasks`).
package jobs

import (
	"encoding/json"
	"strings"
	"time"
)

// Runner runs a program and gives its output; os/exec in production, a fake in tests.
type Runner func(name string, args ...string) ([]byte, error)

// State is what the tasks are doing.
type State struct {
	Running bool // a task of these kinds runs now
	Failed  bool // the last run of one of them (by kind and name) ended with an error, not older than FailedFor
}

// FailedFor is how long a failed run counts; a later good run of the same job ends it sooner.
const FailedFor = 48 * time.Hour

// runningFor is how long a task without an end counts as running (a crashed one would stay in the list).
const runningFor = 12 * time.Hour

// pbsKinds and pveKinds are the task types that are jobs of the NAS: client backups, sync, verification, pruning and garbage collection
// on the Backup Server, the backup (vzdump) on VE.
var (
	pbsKinds = map[string]bool{"backup": true, "syncjob": true, "verificationjob": true, "verify": true, "prunejob": true, "prune": true, "garbage_collection": true}
	pveKinds = map[string]bool{"vzdump": true}
)

type task struct {
	Type       string `json:"type"`
	WorkerType string `json:"worker_type"`
	ID         string `json:"id"`
	WorkerID   string `json:"worker_id"`
	Start      int64  `json:"starttime"`
	End        int64  `json:"endtime"`
	Status     string `json:"status"`
}

func (t task) kind() string {
	if t.WorkerType != "" {
		return t.WorkerType
	}
	return t.Type
}

func (t task) name() string {
	if t.WorkerID != "" {
		return t.WorkerID
	}
	return t.ID
}

// Read asks the task list of the product ("pbs" or "pve"; host is the node name for VE) and says what it shows. ok is false when the list
// could not be read, so that the caller shows nothing rather than a guess.
func Read(run Runner, platform, host string, now time.Time) (State, bool) {
	var out []byte
	var err error
	var kinds map[string]bool
	switch platform {
	case "pbs":
		out, err = run("proxmox-backup-manager", "task", "list", "--output-format", "json", "--limit", "100")
		kinds = pbsKinds
	case "pve":
		out, err = run("pvesh", "get", "/nodes/"+host+"/tasks", "--limit", "100", "--output-format", "json")
		kinds = pveKinds
	default:
		return State{}, false
	}
	if err != nil {
		return State{}, false
	}
	return Parse(out, kinds, now)
}

// Parse reads a task list (a JSON array, newest first or not) and decides.
func Parse(out []byte, kinds map[string]bool, now time.Time) (State, bool) {
	var list []task
	if json.Unmarshal(out, &list) != nil {
		return State{}, false
	}
	var st State
	latest := map[string]task{} // the newest finished run of each job
	for _, t := range list {
		if !kinds[t.kind()] {
			continue
		}
		started := time.Unix(t.Start, 0)
		if t.End == 0 && t.Status == "" {
			if now.Sub(started) < runningFor {
				st.Running = true
			}
			continue
		}
		key := t.kind() + "\x00" + t.name()
		if old, ok := latest[key]; !ok || t.End > old.End {
			latest[key] = t
		}
	}
	for _, t := range latest {
		if failed(t.Status) && now.Sub(time.Unix(t.End, 0)) < FailedFor {
			st.Failed = true
		}
	}
	return st, true
}

// failed says whether the status of a finished task is an error: "OK" and "WARNINGS: n" are not.
func failed(status string) bool {
	s := strings.TrimSpace(status)
	return s != "" && s != "OK" && !strings.HasPrefix(s, "WARNINGS")
}
