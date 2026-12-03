package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// ErrTimings is a timings file that is not the timings format.
var ErrTimings = errors.New("the timings file is not timings")

// Timings is the timings file: the seconds each test took, which a report
// merges its run into and the plan reads to balance its shards.
type Timings struct {
	Schema int       `json:"schema"`
	Go     GoTimings `json:"go"`
}

// GoTimings are Go's times: a scenario by its ID, a unit test by its
// package and name, and a package as a whole.
type GoTimings struct {
	Scenarios map[string]float64 `json:"scenarios"`
	Unit      map[string]float64 `json:"unit"`
	Packages  map[string]float64 `json:"packages"`
}

// ParseTimings reads the timings file's text: none for an empty one.
func ParseTimings(text []byte) (Timings, error) {
	t := Timings{Schema: 1}
	if len(text) > 0 {
		if err := json.Unmarshal(text, &t); err != nil {
			return Timings{}, errors.Join(ErrTimings, err)
		}
		if t.Schema != 1 {
			return Timings{}, fmt.Errorf("%w: its schema is %d, not 1", ErrTimings, t.Schema)
		}
	}
	t.Go.Scenarios = orEmpty(t.Go.Scenarios)
	t.Go.Unit = orEmpty(t.Go.Unit)
	t.Go.Packages = orEmpty(t.Go.Packages)
	return t, nil
}

func orEmpty(m map[string]float64) map[string]float64 {
	if m == nil {
		return map[string]float64{}
	}
	return m
}

func seconds(s float64) float64 { return math.Round(s*1e6) / 1e6 }

// Merge puts the run's times in t, over the same tests' earlier times and
// beside the other tests'.
func (t *Timings) Merge(r Run) {
	for _, res := range r.Timed() {
		switch {
		case res.Scenario && res.ID != "":
			t.Go.Scenarios[res.ID] = seconds(res.Seconds)
		case !res.Scenario:
			t.Go.Unit[res.Label()] = seconds(res.Seconds)
		}
	}
	for pkg, s := range r.Packages {
		t.Go.Packages[pkg] = seconds(s)
	}
}

// Encode is the file's text.
func (t Timings) Encode() []byte {
	text, _ := json.MarshalIndent(t, "", "  ")
	return append(text, '\n')
}
