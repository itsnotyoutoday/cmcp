package fetch

import "fmt"

// pack_consent settings (spec 8.8). Always is the default.
const (
	ConsentAsk    = "ask"
	ConsentAlways = "always"
	ConsentNever  = "never"
)

// Consent events: what happened to a pack that passed every other check.
const (
	EventFirstUse         = "first_use"
	EventFirstUseUnsigned = "first_use_unsigned"
	EventOfficialSigned   = "official_signed"
	EventUpdateMinor      = "update_minor_same_key"
	EventMajorBump        = "major_bump"
	EventKeyChanged       = "key_changed"
	EventNewNeedsWidgets  = "new_needs_widgets"
	EventInvalidPack      = "invalid_pack"
)

// Consent actions.
const (
	ConsentApply  = "apply"
	ConsentPrompt = "prompt"
	ConsentRefuse = "refuse"
)

// ConsentDecision is the outcome of ConsentPolicy.
type ConsentDecision struct {
	Action string
	Notice bool // print the one "Accepted interface pack ..." line (ConsentNotice)
}

// ConsentPolicy is what a client does with a pack that PASSED the origin, hash, size, schema and limits checks,
// under the pack_consent setting (an unknown setting counts as the default, always). An invalid pack is never
// offered or applied. Under always a major bump or a changed key applies and prints the notice line.
func ConsentPolicy(setting, event string) ConsentDecision {
	if event == EventInvalidPack || setting == ConsentNever {
		return ConsentDecision{Action: ConsentRefuse}
	}
	if setting == ConsentAsk {
		switch event {
		case EventOfficialSigned, EventUpdateMinor:
			return ConsentDecision{Action: ConsentApply}
		}
		return ConsentDecision{Action: ConsentPrompt}
	}
	return ConsentDecision{Action: ConsentApply, Notice: event == EventMajorBump || event == EventKeyChanged}
}

// ConsentNotice is the notice line of an accepted pack.
func ConsentNotice(id, version, host string) string {
	return fmt.Sprintf("Accepted interface pack %s %s from %s", id, version, host)
}
