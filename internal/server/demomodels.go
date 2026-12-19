package server

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/ugreen-nas-control/ugreen-nas-control-proxmox/internal/sensors"
)

// demomodels.json is the model catalogue of the Unraid plugin (scripts/vendor-models.sh): per model its name, DMI name, the status of each
// capability there and sample hardware for the case drawings.
//
//go:embed demomodels.json
var demoModelsJSON []byte

// DemoModel is one model of the catalogue.
type DemoModel struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Series   string            `json:"series"`
	DMI      string            `json:"dmi"`
	CPU      string            `json:"cpu"`
	LED      string            `json:"led"` // bays, power or none
	Status   map[string]string `json:"status"`
	Hardware sensors.Hardware  `json:"hardware"`
}

// DemoModels is the catalogue in the order of the plugin: series, then name.
var DemoModels = func() []DemoModel {
	var m []DemoModel
	if err := json.Unmarshal(demoModelsJSON, &m); err != nil || len(m) == 0 {
		panic(fmt.Sprintf("demomodels.json: %v", err))
	}
	return m
}()

// DefaultDemoModel is the model the demo shows first: the one that has been tested on a device.
const DefaultDemoModel = "dxp2800"

func demoModel(id string) (DemoModel, bool) {
	for _, m := range DemoModels {
		if m.ID == id {
			return m, true
		}
	}
	return DemoModel{}, false
}

// DemoState is the model and the Proxmox product the demo shows, which the page can change.
type DemoState struct {
	mu       sync.Mutex
	model    DemoModel
	platform string
	scenario string
}

// DemoScenarios are the states of the drives and the tasks the demo can show on the LEDs, by the name the page sends.
var DemoScenarios = []struct{ ID, Name string }{
	{"", "Alles in Ordnung"}, {"scrub", "ZFS: Scrub läuft"}, {"resilver", "ZFS: Resilver läuft"}, {"fault", "ZFS: Platte ausgefallen"},
	{"smartwarn", "SMART: Warnung"}, {"smartfail", "SMART: Fehler"}, {"jobrun", "Backup läuft"}, {"jobfail", "Backup fehlgeschlagen"},
}

// NewDemoState starts on the given model id and product (pbs or pve); an unknown value is an error.
func NewDemoState(model, platform string) (*DemoState, error) {
	s := &DemoState{}
	if err := s.Set(model, platform); err != nil {
		return nil, err
	}
	return s, nil
}

// SetScenario picks the states shown on the LEDs ("" is none); an unknown id is an error.
func (s *DemoState) SetScenario(id string) error {
	for _, sc := range DemoScenarios {
		if sc.ID == id {
			s.mu.Lock()
			s.scenario = id
			s.mu.Unlock()
			return nil
		}
	}
	return fmt.Errorf("unknown scenario %q", id)
}

// Scenario returns the current scenario id.
func (s *DemoState) Scenario() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scenario
}

// Set changes the model (an id of the catalogue) and the product ("pbs" or "pve"); an empty value keeps the current one.
func (s *DemoState) Set(model, platform string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if model == "" && s.model.ID != "" {
		model = s.model.ID
	}
	if model == "" {
		model = DefaultDemoModel
	}
	m, ok := demoModel(model)
	if !ok {
		return fmt.Errorf("unknown model %q", model)
	}
	if platform == "" && s.platform != "" {
		platform = s.platform
	}
	if platform == "" {
		platform = "pbs"
	}
	if platform != "pbs" && platform != "pve" {
		return fmt.Errorf("product must be pbs or pve, not %q", platform)
	}
	s.model, s.platform = m, platform
	return nil
}

// Get returns the current model and product.
func (s *DemoState) Get() (DemoModel, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.model, s.platform
}

type demoChoice struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Series string            `json:"series"`
	Status map[string]string `json:"status"`
}

type demoChoices struct {
	Models    []demoChoice `json:"models"`
	Model     string       `json:"model"`
	Platform  string       `json:"platform"`
	Scenarios []demoScen   `json:"scenarios"`
	Scenario  string       `json:"scenario"`
}

type demoScen struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *DemoState) choices() demoChoices {
	m, p := s.Get()
	c := demoChoices{Model: m.ID, Platform: p, Scenario: s.Scenario()}
	for _, sc := range DemoScenarios {
		c.Scenarios = append(c.Scenarios, demoScen{ID: sc.ID, Name: sc.Name})
	}
	for _, x := range DemoModels {
		c.Models = append(c.Models, demoChoice{ID: x.ID, Name: x.Name, Series: x.Series, Status: x.Status})
	}
	return c
}

func (s *DemoState) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/demo/models", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, s.choices())
	})
	mux.HandleFunc("POST /api/demo/model", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		var q struct {
			Model    string  `json:"model"`
			Platform string  `json:"platform"`
			Scenario *string `json:"scenario"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&q); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := s.Set(q.Model, q.Platform); err != nil {
			write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if q.Scenario != nil {
			if err := s.SetScenario(*q.Scenario); err != nil {
				write(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
		}
		write(w, http.StatusOK, s.choices())
	})
}
