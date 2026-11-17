// Package docs has typed Go structs for the state documents of the role-game packages
// (Ship.*, Crew.*, Comms.*, Mission.*, Space.Map, Space.Analysis, Space.Transporter), as specified
// in schemas/states.json and chapter 18. A document is what session.UI.Docs holds for a package:
// the merged generic JSON value. Convert it with As or the per-package helpers:
//
//	roster, err := docs.Roster(ui.Docs)          // *docs.RosterDoc, nil when not received yet
//	orders, _ := docs.Orders(ui.Docs)
//
// The structs follow the schemas; fields the schema marks optional are zero when absent. Unknown
// fields are ignored (spec 11.1). Keyed maps stay maps keyed by the wire key (an id as a string).
package docs

import (
	"encoding/json"
	"sort"
	"strconv"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// As converts a generic merged document into the typed struct T. A nil document gives (nil, nil).
func As[T any](doc any) (*T, error) {
	if doc == nil {
		return nil, nil
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Role names of the nine consoles (spec 18.1).
const (
	RoleCaptain        = "captain"
	RoleHelm           = "helm"
	RoleTactical       = "tactical"
	RoleOperations     = "operations"
	RoleEngineering    = "engineering"
	RoleScience        = "science"
	RoleCommunications = "communications"
	RoleMedical        = "medical"
	RoleSecurity       = "security"
)

// ---------------------------------------------------------------------------- Ship.Orders

// Order is an order (kind "order") or a request (kind "request") on the orders board.
type Order struct {
	ID       int64    `json:"id"`
	Kind     string   `json:"kind"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Priority string   `json:"priority,omitempty"` // routine < priority < urgent < flash
	Text     string   `json:"text"`
	State    string   `json:"state"` // issued acked done rejected accepted denied expired cancelled
	T        int64    `json:"t,omitempty"`
	ExpiresT int64    `json:"expires_t,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	ReqKind  string   `json:"req_kind,omitempty"`
	CID      *int64   `json:"cid,omitempty"`
	Group    string   `json:"group,omitempty"`
	Pct      *float64 `json:"pct,omitempty"`
}

// OrdersDoc is Ship.Orders.
type OrdersDoc struct {
	Stance string           `json:"stance,omitempty"` // defensive balanced aggressive evasive stealth
	Orders map[string]Order `json:"orders"`
}

var prioRank = map[string]int{"routine": 0, "priority": 1, "urgent": 2, "flash": 3}

// Sorted returns the board: highest priority first, then newest (largest id) first.
func (d *OrdersDoc) Sorted() []Order {
	out := make([]Order, 0, len(d.Orders))
	for _, o := range d.Orders {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		if prioRank[out[i].Priority] != prioRank[out[j].Priority] {
			return prioRank[out[i].Priority] > prioRank[out[j].Priority]
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// Open reports whether an order or request still awaits an answer or completion.
func (o Order) Open() bool { return o.State == "issued" || o.State == "acked" }

// For returns the open orders and requests addressed to a role (or "all").
func (d *OrdersDoc) For(role string) []Order {
	var out []Order
	for _, o := range d.Sorted() {
		if o.Open() && (o.To == role || o.To == "all") {
			out = append(out, o)
		}
	}
	return out
}

// ---------------------------------------------------------------------------- Ship.Target, Ship.Viewscreen

// Designation is the shared target designation.
type Designation struct {
	CID  int64  `json:"cid"`
	By   string `json:"by"`
	T    int64  `json:"t,omitempty"`
	Note string `json:"note,omitempty"`
}

// SecondaryTarget is an additional marked contact.
type SecondaryTarget struct {
	By   string `json:"by,omitempty"`
	Note string `json:"note,omitempty"`
}

// TargetDoc is Ship.Target.
type TargetDoc struct {
	Designated *Designation               `json:"designated"` // null: nothing designated
	Secondary  map[string]SecondaryTarget `json:"secondary,omitempty"`
}

// ViewscreenDoc is Ship.Viewscreen.
type ViewscreenDoc struct {
	Mode string `json:"mode"` // forward target tactical sector hail ship
	CID  *int64 `json:"cid,omitempty"`
	By   string `json:"by,omitempty"`
	Hail *int64 `json:"hail,omitempty"`
}

// ---------------------------------------------------------------------------- Ship.Log, Ship.Cargo

// LogEntry is one line of the ship's log.
type LogEntry struct {
	ID       int64  `json:"id"`
	T        int64  `json:"t,omitempty"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	From     string `json:"from,omitempty"`
	Severity string `json:"severity,omitempty"` // info warn alert
}

// LogDoc is Ship.Log (the last 100 entries).
type LogDoc struct {
	Entries map[string]LogEntry `json:"entries"`
}

// Sorted returns the entries oldest first (by id).
func (d *LogDoc) Sorted() []LogEntry {
	out := make([]LogEntry, 0, len(d.Entries))
	for _, e := range d.Entries {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// CargoItem is a stack in a bay.
type CargoItem struct {
	Name string  `json:"name"`
	Qty  int64   `json:"qty"`
	Kind string  `json:"kind,omitempty"`
	Mass float64 `json:"mass,omitempty"`
}

// CargoBay is one bay.
type CargoBay struct {
	Name     string               `json:"name"`
	Capacity float64              `json:"capacity"`
	Used     float64              `json:"used"`
	Items    map[string]CargoItem `json:"items,omitempty"`
}

// CargoDoc is Ship.Cargo.
type CargoDoc struct {
	Bays       map[string]CargoBay `json:"bays"`
	JettisonOK bool                `json:"jettison_ok,omitempty"`
}

// ---------------------------------------------------------------------------- Crew.*

// RosterRole is one station.
type RosterRole struct {
	Console    string  `json:"console"`
	Holder     *string `json:"holder"` // null: no player
	AI         bool    `json:"ai"`
	AIMode     string  `json:"ai_mode"` // off advise auto
	Efficiency float64 `json:"efficiency"`
	Status     string  `json:"status,omitempty"` // ok degraded down vacant
}

// CrewMember is one crew entry.
type CrewMember struct {
	Name       string  `json:"name"`
	Role       string  `json:"role,omitempty"`
	Deck       string  `json:"deck,omitempty"`
	Status     string  `json:"status"` // ok injured critical away dead
	Efficiency float64 `json:"efficiency,omitempty"`
}

// RosterDoc is Crew.Roster.
type RosterDoc struct {
	Roles  map[string]RosterRole `json:"roles"`
	Crew   map[string]CrewMember `json:"crew,omitempty"`
	Totals struct {
		Aboard  int `json:"aboard,omitempty"`
		Injured int `json:"injured,omitempty"`
		Dead    int `json:"dead,omitempty"`
		Away    int `json:"away,omitempty"`
	} `json:"totals,omitempty"`
}

// Held reports whether a human holds the role.
func (r RosterRole) Held() bool { return r.Holder != nil }

// Casualty is an injured crew member.
type Casualty struct {
	Name   string  `json:"name"`
	Role   string  `json:"role,omitempty"`
	Deck   string  `json:"deck,omitempty"`
	Injury string  `json:"injury"` // minor serious critical
	State  string  `json:"state"`  // untreated treating stable recovered dead
	ETAS   float64 `json:"eta_s,omitempty"`
	Team   *string `json:"team,omitempty"`
}

// MedicalTeam is a medical team.
type MedicalTeam struct {
	Size   int     `json:"size"`
	Assign *string `json:"assign,omitempty"`
	State  string  `json:"state"` // ready busy
}

// MedicalDoc is Crew.Medical.
type MedicalDoc struct {
	Sickbay struct {
		Beds int `json:"beds"`
		Used int `json:"used"`
	} `json:"sickbay"`
	Casualties map[string]Casualty    `json:"casualties"`
	Teams      map[string]MedicalTeam `json:"teams,omitempty"`
	Quarantine map[string]bool        `json:"quarantine,omitempty"`
	Penalty    map[string]float64     `json:"penalty,omitempty"`
}

// SecurityDeck is a deck's security state.
type SecurityDeck struct {
	Name       string  `json:"name"`
	Integrity  float64 `json:"integrity,omitempty"`
	Sealed     bool    `json:"sealed"`
	Intruders  int     `json:"intruders,omitempty"`
	Atmosphere string  `json:"atmosphere,omitempty"` // ok thin none
}

// Intruder is a group of intruders.
type Intruder struct {
	Deck  string `json:"deck"`
	Count int    `json:"count"`
	State string `json:"state"` // hidden detected engaged
	Armed bool   `json:"armed,omitempty"`
}

// SecurityTeam is a security team.
type SecurityTeam struct {
	Name  string  `json:"name,omitempty"`
	Size  int     `json:"size"`
	State string  `json:"state"` // standby deployed engaged down
	Deck  *string `json:"deck,omitempty"`
	Order string  `json:"order,omitempty"`
	Arm   string  `json:"arm,omitempty"` // standby armed stun
}

// BrigCell is a brig cell.
type BrigCell struct {
	Occupant *string `json:"occupant,omitempty"`
	State    string  `json:"state"` // empty occupied escaped
}

// SecurityDoc is Crew.Security.
type SecurityDoc struct {
	Decks     map[string]SecurityDeck `json:"decks"`
	Intruders map[string]Intruder     `json:"intruders,omitempty"`
	Teams     map[string]SecurityTeam `json:"teams,omitempty"`
	Cells     map[string]BrigCell     `json:"cells,omitempty"`
	Lockdown  bool                    `json:"lockdown"`
}

// AwayLocation is where an away team is.
type AwayLocation struct {
	CID  int64  `json:"cid"`
	Name string `json:"name,omitempty"`
}

// AwayTeam is an away team.
type AwayTeam struct {
	Name      string        `json:"name"`
	Members   int           `json:"members"`
	State     string        `json:"state"` // aboard beaming away returning lost
	Location  *AwayLocation `json:"location,omitempty"`
	Order     string        `json:"order,omitempty"`
	HealthPct float64       `json:"health_pct,omitempty"`
	Report    string        `json:"report,omitempty"`
}

// AwayDoc is Crew.Away.
type AwayDoc struct {
	Teams map[string]AwayTeam `json:"teams"`
}

// ---------------------------------------------------------------------------- Comms.*

// Portrait describes the face shown for a hail.
type Portrait struct {
	Sprite string         `json:"sprite,omitempty"`
	Model  string         `json:"model,omitempty"`
	Params map[string]any `json:"params,omitempty"`
	Mood   string         `json:"mood,omitempty"` // calm friendly hostile afraid amused
}

// HailLine is one line of a conversation.
type HailLine struct {
	From string `json:"from"` // us them
	Text string `json:"text"`
}

// HailOption is a reply the player may pick.
type HailOption struct {
	Text    string `json:"text"`
	Kind    string `json:"kind,omitempty"` // neutral threat offer accept refuse
	Enabled *bool  `json:"enabled,omitempty"`
}

// Hail is one hail (an item of the comms inbox).
type Hail struct {
	ID        int64                 `json:"id"`
	CID       int64                 `json:"cid"`
	Name      string                `json:"name"`
	Faction   string                `json:"faction,omitempty"`
	State     string                `json:"state"` // incoming open negotiating ended failed
	Portrait  *Portrait             `json:"portrait,omitempty"`
	Lines     map[string]HailLine   `json:"lines,omitempty"`
	Options   map[string]HailOption `json:"options,omitempty"`
	Attitude  float64               `json:"attitude,omitempty"`
	DeadlineS float64               `json:"deadline_s,omitempty"`
}

// HailsDoc is Comms.Hails.
type HailsDoc struct {
	Frequency float64         `json:"frequency,omitempty"`
	Hails     map[string]Hail `json:"hails"`
}

// Incoming returns the hails awaiting an answer, oldest first.
func (d *HailsDoc) Incoming() []Hail {
	var out []Hail
	for _, h := range d.Hails {
		if h.State == "incoming" {
			out = append(out, h)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Treaty is a treaty with another party.
type Treaty struct {
	ID       int64  `json:"id"`
	With     string `json:"with"`
	Kind     string `json:"kind"`  // ceasefire trade passage aid alliance
	State    string `json:"state"` // proposed active expired broken
	Terms    string `json:"terms,omitempty"`
	ExpiresT int64  `json:"expires_t,omitempty"`
	SinceT   int64  `json:"since_t,omitempty"`
}

// TreatiesDoc is Comms.Treaties.
type TreatiesDoc struct {
	Treaties map[string]Treaty `json:"treaties"`
}

// Offer is a mission offered to the crew (accept or decline with mission.accept / mission.decline).
type Offer struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Briefing   string `json:"briefing,omitempty"`
	Giver      string `json:"giver,omitempty"`
	Reward     string `json:"reward,omitempty"`
	Difficulty int    `json:"difficulty,omitempty"`
	ExpiresT   int64  `json:"expires_t,omitempty"`
}

// OffersDoc is Mission.Offers.
type OffersDoc struct {
	Offers map[string]Offer `json:"offers"`
}

// Sorted returns the offers ordered by id.
func (d *OffersDoc) Sorted() []Offer {
	out := make([]Offer, 0, len(d.Offers))
	for _, o := range d.Offers {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ---------------------------------------------------------------------------- Mission.Objectives, Space.Map, Space.Analysis

// MissionInfo is the running mission.
type MissionInfo struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Briefing string `json:"briefing,omitempty"`
}

// Progress is cur of max.
type Progress struct {
	Cur float64 `json:"cur"`
	Max float64 `json:"max"`
}

// Objective is one objective.
type Objective struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Text      string    `json:"text,omitempty"`
	State     string    `json:"state"` // active done failed hidden
	Optional  bool      `json:"optional,omitempty"`
	Progress  *Progress `json:"progress,omitempty"`
	Waypoint  *string   `json:"waypoint,omitempty"` // id of a Space.Map waypoint
	DeadlineT int64     `json:"deadline_t,omitempty"`
}

// ObjectivesDoc is Mission.Objectives.
type ObjectivesDoc struct {
	Mission    *MissionInfo         `json:"mission"`
	Objectives map[string]Objective `json:"objectives"`
	Tracked    *string              `json:"tracked,omitempty"`
}

// MapSector is the current sector.
type MapSector struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	SizeM float64 `json:"size_m,omitempty"`
}

// MapBody is a body in the sector.
type MapBody struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // star planet moon station nebula asteroids anomaly gate wreck
	Name    string    `json:"name"`
	PosM    []float64 `json:"pos_m"`
	RadiusM float64   `json:"radius_m,omitempty"`
}

// Waypoint is a plotted waypoint.
type Waypoint struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	PosM []float64 `json:"pos_m"`
	By   string    `json:"by,omitempty"`
}

// Course is the plotted course.
type Course struct {
	Legs    []string `json:"legs"`
	Leg     int      `json:"leg"`
	ETAS    float64  `json:"eta_s,omitempty"`
	DistM   float64  `json:"dist_m,omitempty"`
	Mode    string   `json:"mode,omitempty"` // impulse warp
	Engaged bool     `json:"engaged"`
}

// MapDoc is Space.Map: the sector, its bodies, the waypoints and the course.
type MapDoc struct {
	Sector    MapSector           `json:"sector"`
	Bodies    map[string]MapBody  `json:"bodies"`
	Waypoints map[string]Waypoint `json:"waypoints,omitempty"`
	Course    *Course             `json:"course,omitempty"`
}

// Weakness is a found weakness of a contact.
type Weakness struct {
	System string  `json:"system"`
	Effect string  `json:"effect"`
	Bonus  float64 `json:"bonus"`
}

// Findings is the result of an analysis.
type Findings struct {
	Class      string              `json:"class,omitempty"`
	HullPct    float64             `json:"hull_pct,omitempty"`
	ShieldFreq float64             `json:"shield_freq,omitempty"`
	WeakFacing string              `json:"weak_facing,omitempty"`
	Weaknesses map[string]Weakness `json:"weaknesses,omitempty"`
	Crew       int                 `json:"crew,omitempty"`
	Cargo      string              `json:"cargo,omitempty"`
	Threat     float64             `json:"threat,omitempty"`
}

// AnalysisItem is one science analysis of a contact.
type AnalysisItem struct {
	CID      int64     `json:"cid"`
	Kind     string    `json:"kind,omitempty"`
	State    string    `json:"state"` // queued scanning done failed
	Progress float64   `json:"progress,omitempty"`
	By       string    `json:"by,omitempty"`
	Findings *Findings `json:"findings,omitempty"`
}

// AnalysisDoc is Space.Analysis.
type AnalysisDoc struct {
	Analyses map[string]AnalysisItem `json:"analyses"`
}

// For returns the analysis of a contact id, if any.
func (d *AnalysisDoc) For(cid int64) (AnalysisItem, bool) {
	a, ok := d.Analyses[strconv.FormatInt(cid, 10)]
	return a, ok
}

// ---------------------------------------------------------------------------- Space.Longrange, scan reports

// LongrangeContact is a long-range scan contact (keyed by lrid; no cid yet).
type LongrangeContact struct {
	LRID        int64   `json:"lrid"`
	Name        string  `json:"name,omitempty"`
	Bearing     Bearing `json:"bearing"`
	DistanceM   float64 `json:"distance_m"`
	DistanceTxt string  `json:"distance_text,omitempty"`
	Signature   string  `json:"signature,omitempty"`
	Type        string  `json:"type,omitempty"`
	IFF         string  `json:"iff,omitempty"`
	Empire      string  `json:"empire,omitempty"`
}

// Bearing is {az, mark} in degrees.
type Bearing struct {
	Az   float64 `json:"az"`
	Mark float64 `json:"mark"`
}

// LongrangeDoc is Space.Longrange: the result of `lrs` delivered as data (spec 4.3.1, 5.4).
type LongrangeDoc struct {
	Mode     string                      `json:"mode"` // lrs
	RangeM   float64                     `json:"range_m,omitempty"`
	TakenAt  int64                       `json:"taken_at,omitempty"`
	Contacts map[string]LongrangeContact `json:"contacts"`
}

// Sorted returns the contacts nearest first.
func (d *LongrangeDoc) Sorted() []LongrangeContact {
	out := make([]LongrangeContact, 0, len(d.Contacts))
	for _, c := range d.Contacts {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DistanceM != out[j].DistanceM {
			return out[i].DistanceM < out[j].DistanceM
		}
		return out[i].LRID < out[j].LRID
	})
	return out
}

// ScanReport finds the latest Space.Scan.Report of a mode (passive, internal, dock, ...) for a contact in the
// map a session keeps (session.UI.Scans, keys "kind/cid"). The sensors screen shows the report of the selected
// contact under the active scan mode ($ui.scan_mode).
func ScanReport(scans map[string]msg.ScanReport, kind string, cid int) (msg.ScanReport, bool) {
	r, ok := scans[kind+"/"+strconv.Itoa(cid)]
	return r, ok
}

// ---------------------------------------------------------------------------- Space.Transporter

// TransporterDoc is Space.Transporter (the fields clients use; the schema has more).
type TransporterDoc struct {
	State string  `json:"state"`
	Mode  *string `json:"mode,omitempty"`
	Pads  map[string]struct {
		Label     string                       `json:"label"`
		State     string                       `json:"state,omitempty"`
		Occupants map[string]map[string]string `json:"occupants,omitempty"`
	} `json:"pads"`
	Destinations map[string]struct {
		CID        int64    `json:"cid"`
		Name       string   `json:"name"`
		DistanceM  float64  `json:"distance_m"`
		InRange    bool     `json:"in_range"`
		Status     string   `json:"status"`
		Reasons    []string `json:"reasons,omitempty"`
		ReasonText string   `json:"reason_text,omitempty"`
	} `json:"destinations,omitempty"`
	Lock struct {
		State   string  `json:"state"`
		Quality float64 `json:"quality"`
		Dest    *int64  `json:"dest,omitempty"`
	} `json:"lock"`
	Progress struct {
		Pct   float64 `json:"pct"`
		Phase string  `json:"phase"`
		ETAS  float64 `json:"eta_s,omitempty"`
	} `json:"progress"`
	RangeM    float64 `json:"range_m,omitempty"`
	CooldownS float64 `json:"cooldown_s,omitempty"`
}

// ---------------------------------------------------------------------------- per-package helpers

func get[T any](d map[string]any, pkg string) (*T, error) { return As[T](d[pkg]) }

// Orders returns the typed Ship.Orders document, or nil when it has not arrived.
func Orders(d map[string]any) (*OrdersDoc, error) { return get[OrdersDoc](d, "Ship.Orders") }

// Target returns Ship.Target.
func Target(d map[string]any) (*TargetDoc, error) { return get[TargetDoc](d, "Ship.Target") }

// Viewscreen returns Ship.Viewscreen.
func Viewscreen(d map[string]any) (*ViewscreenDoc, error) {
	return get[ViewscreenDoc](d, "Ship.Viewscreen")
}

// Log returns Ship.Log.
func Log(d map[string]any) (*LogDoc, error) { return get[LogDoc](d, "Ship.Log") }

// Cargo returns Ship.Cargo.
func Cargo(d map[string]any) (*CargoDoc, error) { return get[CargoDoc](d, "Ship.Cargo") }

// Roster returns Crew.Roster.
func Roster(d map[string]any) (*RosterDoc, error) { return get[RosterDoc](d, "Crew.Roster") }

// Medical returns Crew.Medical.
func Medical(d map[string]any) (*MedicalDoc, error) { return get[MedicalDoc](d, "Crew.Medical") }

// Security returns Crew.Security.
func Security(d map[string]any) (*SecurityDoc, error) { return get[SecurityDoc](d, "Crew.Security") }

// Away returns Crew.Away.
func Away(d map[string]any) (*AwayDoc, error) { return get[AwayDoc](d, "Crew.Away") }

// Hails returns Comms.Hails.
func Hails(d map[string]any) (*HailsDoc, error) { return get[HailsDoc](d, "Comms.Hails") }

// Treaties returns Comms.Treaties.
func Treaties(d map[string]any) (*TreatiesDoc, error) { return get[TreatiesDoc](d, "Comms.Treaties") }

// Objectives returns Mission.Objectives.
func Objectives(d map[string]any) (*ObjectivesDoc, error) {
	return get[ObjectivesDoc](d, "Mission.Objectives")
}

// Offers returns Mission.Offers.
func Offers(d map[string]any) (*OffersDoc, error) { return get[OffersDoc](d, "Mission.Offers") }

// Longrange returns Space.Longrange.
func Longrange(d map[string]any) (*LongrangeDoc, error) {
	return get[LongrangeDoc](d, "Space.Longrange")
}

// Map returns Space.Map.
func Map(d map[string]any) (*MapDoc, error) { return get[MapDoc](d, "Space.Map") }

// Analysis returns Space.Analysis.
func Analysis(d map[string]any) (*AnalysisDoc, error) { return get[AnalysisDoc](d, "Space.Analysis") }

// Transporter returns Space.Transporter.
func Transporter(d map[string]any) (*TransporterDoc, error) {
	return get[TransporterDoc](d, "Space.Transporter")
}
