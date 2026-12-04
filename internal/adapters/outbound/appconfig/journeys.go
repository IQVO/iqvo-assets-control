package appconfig

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// JourneysDir is where the journeys sit in the repository (and so in every path a journey reports).
const JourneysDir = "config/journeys"

var (
	kebab = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	actor = regexp.MustCompile(`^(human|agent|system):\S+$`)
)

type journeyFile struct {
	ID      string   `yaml:"id"`
	Name    string   `yaml:"name"`
	Summary string   `yaml:"summary"`
	Actor   string   `yaml:"actor"`
	Outcome string   `yaml:"outcome"`
	Owners  []string `yaml:"owners"`
	Stages  []struct {
		ID      string   `yaml:"id"`
		Name    string   `yaml:"name"`
		Summary string   `yaml:"summary"`
		Flows   []string `yaml:"flows"`
	} `yaml:"stages"`
}

// ParseJourneys reads every `*.yaml` directly under the root of fsys (config/journeys/, ADR 0012)
// and validates it strictly: no unknown key, a kebab-case id equal to the file name, a name, an
// actor of the form human:<role> | agent:<name> | system:<id> when given, at least two stages,
// each with a unique kebab-case id and at least one flow. Any error refuses the whole set: the
// binary does not boot on an invalid journey. The journeys come out ordered by id.
func ParseJourneys(fsys fs.FS) ([]landscape.Journey, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", JourneysDir, err)
	}
	out := []landscape.Journey{}
	for _, e := range entries { // ReadDir answers sorted by file name, so by id
		if e.IsDir() || path.Ext(e.Name()) != ".yaml" {
			continue
		}
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("%s/%s: %w", JourneysDir, e.Name(), err)
		}
		j, err := parseJourney(JourneysDir+"/"+e.Name(), body)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, func(x landscape.Journey) bool { return x.ID == j.ID }) {
			return nil, fmt.Errorf("%s: journey %q is defined twice", j.Path, j.ID)
		}
		out = append(out, j)
	}
	return out, nil
}

// parseJourney decodes and validates one journey file.
func parseJourney(file string, body []byte) (landscape.Journey, error) {
	var f journeyFile
	dec := yaml.NewDecoder(bytes.NewReader(body))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("the file is empty")
		}
		return landscape.Journey{}, fmt.Errorf("%s: %w", file, err)
	}
	fail := func(format string, a ...any) (landscape.Journey, error) {
		return landscape.Journey{}, fmt.Errorf("%s: "+format, append([]any{file}, a...)...)
	}
	id := strings.TrimSpace(f.ID)
	switch {
	case !kebab.MatchString(id):
		return fail("the id %q is not kebab-case", f.ID)
	case id+".yaml" != path.Base(file):
		return fail("the id %q does not equal the file name", id)
	case strings.TrimSpace(f.Name) == "":
		return fail("journey %q needs a name", id)
	case f.Actor != "" && !actor.MatchString(strings.TrimSpace(f.Actor)):
		return fail("journey %q: the actor %q is not human:<role>, agent:<name> or system:<id>", id, f.Actor)
	case len(f.Stages) < 2:
		return fail("journey %q needs at least two stages, it has %d", id, len(f.Stages))
	}
	j := landscape.Journey{ID: id, Name: strings.TrimSpace(f.Name), Summary: strings.TrimSpace(f.Summary),
		Actor: strings.TrimSpace(f.Actor), Outcome: strings.TrimSpace(f.Outcome), Owners: owners(f.Owners), Path: file}
	for i, st := range f.Stages {
		stage, err := parseStage(i, st.ID, st.Name, st.Summary, st.Flows, j.Stages)
		if err != nil {
			return fail("journey %q: %w", id, err)
		}
		j.Stages = append(j.Stages, stage)
	}
	return j, nil
}

// parseStage validates the i-th stage of a journey against the stages before it: a kebab-case id
// none of them has, a name and at least one flow (flow ids trimmed, without a blank or a repeat).
func parseStage(i int, id, name, summary string, flowIDs []string, before []landscape.JourneyStage) (landscape.JourneyStage, error) {
	id, name = strings.TrimSpace(id), strings.TrimSpace(name)
	if !kebab.MatchString(id) {
		return landscape.JourneyStage{}, fmt.Errorf("stage %d has no kebab-case id (%q)", i+1, id)
	}
	if slices.ContainsFunc(before, func(x landscape.JourneyStage) bool { return x.ID == id }) {
		return landscape.JourneyStage{}, fmt.Errorf("the stage id %q repeats", id)
	}
	flows := owners(flowIDs) // the same normalisation: trimmed, no blank, no repeat
	if len(flows) == 0 {
		return landscape.JourneyStage{}, fmt.Errorf("stage %q names no flow", id)
	}
	if name == "" {
		return landscape.JourneyStage{}, fmt.Errorf("stage %q needs a name", id)
	}
	return landscape.JourneyStage{ID: id, Name: name, Summary: strings.TrimSpace(summary), Flows: flows}, nil
}

// WithJourneys answers a registry that also carries the journeys (ADR 0012).
func (r *Registry) WithJourneys(journeys []landscape.Journey) *Registry {
	out := *r
	out.r.Journeys = journeys
	return &out
}
