// Package audio holds the decision logic of CMCP sound (spec 9) and no rendering: sound
// resolution order (local era file, pack sample, recipe, bell, silence), era selection,
// recipe value mapping and the deterministic variation generator (mulberry32).
// Playing is the client's job (Web Audio in SquatClient; gtf has only the optional bell).
package audio

import (
	"encoding/json"
	"fmt"
)

// Option is one entry of an event's preference list, in a sound pack, an inline sound map or an
// era map. A sound pack option names a Sample (a key of Files) or a Recipe (a key of Recipes);
// an era option names a File (relative path in the local sound folder) or Files (variants).
type Option struct {
	Sample string   `json:"sample,omitempty"`
	Recipe string   `json:"recipe,omitempty"`
	File   string   `json:"file,omitempty"`
	Files  []string `json:"files,omitempty"`

	Loop        bool     `json:"loop,omitempty"`
	Volume      *float64 `json:"volume,omitempty"`
	Gain        *float64 `json:"gain,omitempty"`
	AtS         float64  `json:"at_s,omitempty"`
	CrossfadeMS int      `json:"crossfade_ms,omitempty"`

	When   *Guard   `json:"when,omitempty"`
	Stages []Option `json:"stages,omitempty"`
	OnStop *Option  `json:"on_stop,omitempty"`
}

// Guard restricts an option to events whose parameter is one of In.
type Guard struct {
	Param string `json:"param"`
	In    []any  `json:"in"`
}

func (o Option) guardOK(params map[string]any) bool {
	if o.When == nil {
		return true
	}
	v, ok := params[o.When.Param]
	if !ok {
		return false
	}
	for _, x := range o.When.In {
		if jsonEqual(x, v) {
			return true
		}
	}
	return false
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func (o Option) eraFiles() []string {
	var out []string
	if o.File != "" {
		out = append(out, o.File)
	}
	return append(out, o.Files...)
}

// FileInfo is a sound pack file entry (the fields resolution needs).
type FileInfo struct {
	SHA256     string `json:"sha256"`
	Size       int    `json:"size"`
	Format     string `json:"format"` // ogg | wav
	DurationMS int    `json:"duration_ms"`
	Loop       bool   `json:"loop,omitempty"`
}

// Pack is a sound pack manifest (schemas/sound-pack.json) or the `sounds` map of a layout pack.
type Pack struct {
	ID      string                     `json:"id,omitempty"`
	Version string                     `json:"version,omitempty"`
	Files   map[string]FileInfo        `json:"files,omitempty"`
	Recipes map[string]json.RawMessage `json:"recipes,omitempty"`
	Events  map[string][]Option        `json:"events"`
}

// EraMap is an era map (schemas/era-map.json): event -> options naming files in the local folder.
type EraMap struct {
	ID     string              `json:"id"`
	Folder string              `json:"folder,omitempty"`
	Events map[string][]Option `json:"events"`
}

// EraIndex maps ship themes to eras (examples/era-maps/index.json).
type EraIndex struct {
	ThemeToEra map[string]string `json:"theme_to_era"`
	Default    string            `json:"default"`
}

// ParsePack decodes a sound pack manifest.
func ParsePack(raw []byte) (*Pack, error) {
	var p Pack
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.Events == nil {
		return nil, fmt.Errorf("audio: sound pack has no events")
	}
	return &p, nil
}

// ParseEraMap decodes an era map.
func ParseEraMap(raw []byte) (*EraMap, error) {
	var e EraMap
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	if e.Events == nil {
		return nil, fmt.Errorf("audio: era map has no events")
	}
	return &e, nil
}

// ParseEraIndex decodes the era index.
func ParseEraIndex(raw []byte) (*EraIndex, error) {
	var e EraIndex
	if err := json.Unmarshal(raw, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// Caps are the abilities of the client for resolution.
type Caps struct {
	Play    bool     `json:"play"`
	Formats []string `json:"formats"`
	Recipes bool     `json:"recipes"`
	Bell    bool     `json:"bell"`
}

func (c Caps) format(f string) bool {
	for _, x := range c.Formats {
		if x == f {
			return true
		}
	}
	return false
}

// Kind says where a resolved sound comes from.
type Kind string

// Resolution kinds, in order of preference (spec 9.8 rule 3).
const (
	Local    Kind = "local"  // a file of the local sound folder named by the era map
	FromPack Kind = "pack"   // a sample of the sound pack
	Recipe   Kind = "recipe" // a synthesis recipe
	Bell     Kind = "bell"   // the terminal bell
	Silence  Kind = "silence"
	Staged   Kind = "staged" // a sequence; Stages holds the per-stage resolution
)

// Resolution is what to play for one event.
type Resolution struct {
	Kind   Kind
	Name   string       // file path (Local), sample name (FromPack) or recipe name (Recipe)
	Stages []Resolution // Kind == Staged: one per stage of the era option
	// Option is the era or pack option that matched (loop, volume, stages, on_stop), nil for bell/silence.
	Option *Option
}

// BellEvents are the events with the `bell` flag (spec 9.9).
var BellEvents = map[string]bool{"red_alert": true, "yellow_alert": true, "proximity_warning": true, "comm_beep": true, "hail": true}

func resolvePack(event string, params map[string]any, p *Pack, caps Caps) (Resolution, bool) {
	if p == nil {
		return Resolution{}, false
	}
	opts := p.Events[event]
	for i := range opts {
		o := opts[i]
		if !o.guardOK(params) {
			continue
		}
		cand := o
		if len(o.Stages) > 0 {
			cand = o.Stages[0]
		}
		if cand.Sample != "" && caps.Play {
			if fi, ok := p.Files[cand.Sample]; ok && caps.format(fi.Format) {
				return Resolution{Kind: FromPack, Name: cand.Sample, Option: &opts[i]}, true
			}
		}
		if cand.Recipe != "" && caps.Recipes {
			if _, ok := p.Recipes[cand.Recipe]; ok {
				return Resolution{Kind: Recipe, Name: cand.Recipe, Option: &opts[i]}, true
			}
		}
	}
	return Resolution{}, false
}

// Resolve decides what to play for event, per spec 9.8: a file named by the active era map that
// exists in localFiles; else the pack's sample; else the pack's recipe; else the bell (for
// bell-flagged events, only if caps.Bell); else silence. A staged era option resolves each stage
// on its own (the stage's local file, else the pack/recipe/bell fallback of the event); it is
// used only if at least one stage has a local file. localFiles holds paths relative to the folder.
// The decision is per event, so a partly filled folder works.
func Resolve(event string, params map[string]any, era *EraMap, localFiles map[string]bool, pack *Pack, caps Caps) Resolution {
	fallbackNoPlay := func() Resolution {
		if caps.Bell && BellEvents[event] {
			return Resolution{Kind: Bell}
		}
		return Resolution{Kind: Silence}
	}
	if !caps.Play {
		return fallbackNoPlay()
	}
	if era != nil {
		opts := era.Events[event]
		for i := range opts {
			o := opts[i]
			if !o.guardOK(params) {
				continue
			}
			if len(o.Stages) > 0 {
				fb, ok := resolvePack(event, params, pack, caps)
				if !ok {
					fb = fallbackNoPlay()
				}
				out := make([]Resolution, len(o.Stages))
				any := false
				for si, st := range o.Stages {
					hit := ""
					for _, f := range st.eraFiles() {
						if localFiles[f] {
							hit = f
							break
						}
					}
					if hit != "" {
						stc := o.Stages[si]
						out[si] = Resolution{Kind: Local, Name: hit, Option: &stc}
						any = true
					} else {
						out[si] = fb
					}
				}
				if any {
					return Resolution{Kind: Staged, Stages: out, Option: &opts[i]}
				}
				continue
			}
			for _, f := range o.eraFiles() {
				if localFiles[f] {
					return Resolution{Kind: Local, Name: f, Option: &opts[i]}
				}
			}
		}
	}
	if r, ok := resolvePack(event, params, pack, caps); ok {
		return r
	}
	return fallbackNoPlay()
}

// SelectEra picks the era (spec 9.8 rule 4): the player's explicit choice; otherwise the era of the theme in
// effect through the era index: the ship's suggested theme in "ship" mode (when it has one), else the player's
// own theme ("fixed" mode, or ship mode without a suggestion); an unknown theme gives the default era.
func SelectEra(playerEra, themeMode, shipTheme, playerTheme string, idx EraIndex) string {
	if playerEra != "" {
		return playerEra
	}
	theme := playerTheme
	if themeMode == "ship" && shipTheme != "" {
		theme = shipTheme
	}
	if e, ok := idx.ThemeToEra[theme]; ok && theme != "" {
		return e
	}
	return idx.Default
}
