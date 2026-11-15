"""The role-based crew game of spec/18, as data. Imported by the generators and the validator.

Everything the chapter says about roles, consoles, verbs, who may subscribe to what, and sound events comes from here, so the
chapter, the examples, the conformance vectors and the validator cannot drift apart.
"""

# ----------------------------------------------------------------------------- roles and consoles

# (role, console id, console name, short job)
ROLES = [
    ("captain", "command", "Command Chair", "sets stance, priorities and orders; owns the main viewscreen; relieves and assigns crew"),
    ("helm", "navigation", "Navigation Console", "flies the ship, plots courses, manages waypoints, docks"),
    ("tactical", "tactical", "Tactical Console", "weapons, shields, targets; exploits what science finds"),
    ("operations", "operations", "Operations Console", "ship systems, tractor, hatches and doors, transporter, damage-control teams (the real game's console)"),
    ("engineering", "engineering", "Engineering Console", "power and repair: reroutes power, assigns damage-control teams"),
    ("science", "science", "Science Console", "sensors and analysis of contacts; feeds weaknesses to tactical"),
    ("communications", "communications", "Communications Console", "hails, negotiation, treaties, ship-wide announcements"),
    ("medical", "medical", "Sickbay Console", "casualties, treatment teams, quarantine; keeps crew efficient"),
    ("security", "security", "Security Console", "decks, boarders, marine and away teams, lockdown"),
]
CONSOLE_IDS = [c for _, c, _, _ in ROLES]
ROLE_IDS = [r for r, _, _, _ in ROLES]
ROLE_OF_CONSOLE = {c: r for r, c, _, _ in ROLES}
CONSOLE_OF_ROLE = {r: c for r, c, _, _ in ROLES}
REAL_CONSOLES = ["operations", "tactical", "science", "navigation"]  # the four that exist in the live CobraMUSH game

# ----------------------------------------------------------------------------- argument spec helpers


def I(lo=None, hi=None, **kw):
    d = {"type": "int"}
    if lo is not None:
        d["min"] = lo
    if hi is not None:
        d["max"] = hi
    d.update(kw)
    return d


def N(lo=None, hi=None, **kw):
    d = {"type": "number"}
    if lo is not None:
        d["min"] = lo
    if hi is not None:
        d["max"] = hi
    d.update(kw)
    return d


def S(maxlen=64, **kw):
    d = {"type": "string", "maxlen": maxlen}
    d.update(kw)
    return d


def E(*values, **kw):
    d = {"type": "enum", "values": list(values)}
    d.update(kw)
    return d


def TEXT(maxlen=160, **kw):
    d = {"type": "text", "maxlen": maxlen}
    d.update(kw)
    return d


CID = {"type": "cid"}
ID = {"type": "id"}
POS = {"type": "pos"}


def LIST(item, maxitems=8, **kw):
    d = {"type": "list", "items": item, "maxitems": maxitems}
    d.update(kw)
    return d


def opt(spec):
    d = dict(spec)
    d["required"] = False
    return d


VALUE = {"type": "string", "pattern": "^(max|off|[0-9]+(\\.[0-9]+)?%?)$", "maxlen": 16}
ROLE_ENUM = E(*ROLE_IDS)
TO_ENUM = E("all", *ROLE_IDS)
PRIORITY = E("routine", "priority", "urgent", "flash")


def V(name, consoles, text, args=None, mutating=True, rate=2, cls=None, status="designed", doc="", alt=None, result_doc=None):
    d = {"name": name, "consoles": consoles, "mutating": mutating, "text": text, "status": status, "args": args or {}, "rate_per_s": rate}
    if cls:
        d["class"] = cls
    if doc:
        d["doc"] = doc
    if alt:
        d["text_alt"] = list(alt)
    if result_doc:
        d["result_doc"] = result_doc
    return d


OPS, ENG = ["operations"], ["operations", "engineering"]
TRANS = ["operations", "room:transporter"]
CARGO = ["operations", "room:cargo"]
LIVE = "live-verified"

# ----------------------------------------------------------------------------- the verbs
# Real CobraMUSH commands keep their exact typed forms (status live-verified). Everything else is designed in spec/18.

VERBS = [
    # ---- the real game's Operations console (unchanged); engineering shares the power and damage verbs
    V("dmg.assign", ENG, "dmg assign {team}={system}", {"team": I(1, 20), "system": S(64)}, status=LIVE, doc="assign a damage-control team to a system"),
    V("power.set", ENG, "power {target}={value}", {"target": S(64), "value": VALUE}, rate=4, status=LIVE, doc="set a power group or component: max, off, N% or an amount"),
    V("eng.main", ENG, "eng main {value}", {"value": VALUE}, status=LIVE, doc="primary generators"),
    V("eng.aux", ENG, "eng aux {value}", {"value": VALUE}, status=LIVE, doc="impulse engines / secondary generators"),
    V("hatch.toggle", OPS, "hatch", rate=1, status=LIVE),
    V("dock.doors", OPS, "dd {state}", {"state": E("open", "close")}, rate=1, status=LIVE),
    V("tractor.lock", OPS, "tractor lock {cid}", {"cid": CID}, status=LIVE),
    V("tractor.dest", OPS, "tractor dest {room}", {"room": S(32)}, status=LIVE),
    V("tractor.engage", OPS, "tractor engage", rate=1, status=LIVE),
    V("tractor.reset", OPS, "tractor reset", rate=1, status=LIVE),
    V("scan.srs", ["operations", "science"], "srs", mutating=False, rate=1, status=LIVE, result_doc={"pkg": "Space.Contacts", "mode": "srs"}),
    V("scan.lrs", ["operations", "science"], "lrs", mutating=False, rate=1, status=LIVE, result_doc={"pkg": "Space.Longrange"}),
    V("scan.passive", ["operations", "science"], "passive {cid}", {"cid": CID}, mutating=False, rate=1, status=LIVE, result_doc={"pkg": "Space.Scan.Report", "kind": "passive", "key": "cid"}),
    V("scan.internal", ["operations", "science"], "internal {cid}", {"cid": CID}, mutating=False, rate=1, status=LIVE, result_doc={"pkg": "Space.Scan.Report", "kind": "internal", "key": "cid"}),
    V("scan.dock", ["operations", "science"], "dockscan {cid}", {"cid": CID}, mutating=False, rate=1, status=LIVE, result_doc={"pkg": "Space.Scan.Report", "kind": "dock", "key": "cid"}),
    # ---- tactical
    V("target.lock", ["tactical"], "lock {cid}", {"cid": CID}, doc="weapons lock on a contact (the real component command Lock)"),
    V("weapon.fire", ["tactical"], "fire {mount}", {"mount": S(64)}, rate=3, doc="fire a mount, or `all`"),
    V("weapon.torpedo", ["tactical"], "launch {tube}", {"tube": I(1, 16)}, doc="launch a torpedo tube"),
    V("weapon.arm", ["tactical"], "arm {mount} {state}", {"mount": S(64), "state": E("arm", "safe")}),
    V("weapon.mode", ["tactical"], "mode {mount} {mode}", {"mount": S(64), "mode": E("single", "burst", "sweep")}),
    V("torpedo.load", ["tactical"], "load {tube} {type}", {"tube": I(1, 16), "type": ID}, doc="load a torpedo type (std, heavy, probe)"),
    V("torpedo.unload", ["tactical"], "unload {tube}", {"tube": I(1, 16)}),
    V("shield.raise", ["tactical"], "shields up", rate=1),
    V("shield.drop", ["tactical"], "shields down", rate=1),
    V("shield.set", ["tactical", "engineering"], "shield {facing} {pct}", {"facing": S(32, pattern="^(all|[a-z][a-z0-9_]{0,31})$"), "pct": N(0, 100)},
      doc="share of shield power for a facing"),
    V("target.exploit", ["tactical"], "exploit {cid} {weakness}", {"cid": CID, "weakness": ID}, doc="aim at a weakness science found (Space.Analysis)"),
    # ---- navigation (helm)
    V("helm.stick", ["navigation"], "(helm stick)", {"yaw": N(-1, 1), "pitch": N(-1, 1), "throttle": N(0, 1)}, rate=10, cls="continuous", doc="joystick; continuous"),
    V("helm.heading", ["navigation"], "heading {az} {mark}", {"az": N(0, 360), "mark": N(-90, 90)}),
    V("helm.speed", ["navigation"], "speed {pct}", {"pct": N(0, 100)}),
    V("helm.warp", ["navigation"], "warp {factor}", {"factor": N(0, 10)}),
    V("helm.stop", ["navigation"], "stop", rate=1),
    V("helm.dock", ["navigation"], "dock {cid}", {"cid": CID}, rate=1),
    V("helm.undock", ["navigation"], "undock", rate=1),
    V("nav.waypoint_add", ["navigation", "command", "science"], "waypoint add {name} {pos}", {"name": ID, "pos": POS}, doc="mark a point in the sector"),
    V("nav.waypoint_remove", ["navigation", "command", "science"], "waypoint remove {id}", {"id": ID}),
    V("nav.plot", ["navigation", "command"], "plot {legs}", {"legs": LIST(ID, 8)}, doc="plot a course through waypoint ids"),
    V("nav.plot_to", ["navigation", "command"], "plot to {cid}", {"cid": CID}),
    V("nav.engage", ["navigation"], "engage {mode}", {"mode": E("impulse", "warp")}, rate=1),
    V("nav.cancel", ["navigation", "command"], "course cancel", rate=1),
    # ---- engineering
    V("power.reroute", ["engineering"], "reroute {from_group} {to_group} {pct}", {"from_group": S(64), "to_group": S(64), "pct": N(1, 100)},
      doc="move a share of power from one group to another (the server performs two `power` settings atomically)"),
    V("power.preset", ["engineering"], "preset {preset}", {"preset": E("balanced", "combat", "cruise", "stealth", "emergency")}, rate=1),
    V("repair.priority", ["engineering"], "priority {system} {level}", {"system": opt(S(64)), "level": opt(I(1, 5)), "systems": opt(LIST(S(64), 8))},
      doc="tell damage-control teams which system matters most: either one system with a level 1..5, or `systems`, an ordered list (most important first); the server needs one of the two forms", alt=["priority {systems}"]),
    # ---- science
    V("science.analyze", ["science"], "analyze {cid} {kind}", {"cid": CID, "kind": E("hull", "shields", "weapons", "crew", "cargo", "anomaly")},
      doc="start an analysis; progress and findings appear in Space.Analysis"),
    V("science.cancel", ["science"], "analyze cancel {cid}", {"cid": CID}),
    V("sensors.mode", ["science"], "sensors {mode}", {"mode": E("wide", "focused", "passive")}, rate=1),
    V("contact.tag", ["science", "tactical", "command"], "tag {cid} {tag}", {"cid": CID, "tag": E("friend", "hostile", "neutral", "unknown", "priority")}),
    # ---- communications
    V("comms.hail", ["communications"], "hail {cid}", {"cid": CID}, rate=1),
    V("comms.answer", ["communications"], "answer {hail}", {"hail": I(1)}),
    V("comms.say", ["communications"], "say {hail} {option}", {"hail": I(1), "option": ID}, doc="choose one of the dialogue options offered in Comms.Hails"),
    V("comms.end", ["communications"], "end {hail}", {"hail": I(1)}),
    V("comms.offer", ["communications", "command"], "offer {cid} {kind} {terms}", {"cid": CID, "kind": E("ceasefire", "trade", "passage", "aid", "alliance"), "terms": opt(TEXT(120))}),
    V("comms.tune", ["communications"], "tune {freq}", {"freq": N(0, 1000)}, rate=2),
    V("announce.send", ["command", "communications"], "announce {scope} {text}", {"scope": E("ship", "deck", "role"), "text": TEXT(160), "to": opt(ID)},
      doc="ship-wide announcement; appears in Ship.Log and as an event"),
    # ---- medical
    V("medical.triage", ["medical"], "triage {casualty} {priority}", {"casualty": ID, "priority": E("low", "normal", "urgent")}),
    V("medical.assign", ["medical"], "treat {team} {casualty}", {"team": ID, "casualty": ID}),
    V("medical.discharge", ["medical"], "discharge {casualty}", {"casualty": ID}),
    V("medical.quarantine", ["medical", "security"], "quarantine {deck} {state}", {"deck": ID, "state": E("on", "off")}),
    # ---- security and away teams
    V("security.deploy", ["security"], "deploy {team} {deck} {order}", {"team": ID, "deck": ID, "order": E("guard", "patrol", "intercept", "repel", "escort")}),
    V("security.seal", ["security"], "seal {deck} {state}", {"deck": ID, "state": E("seal", "open")}),
    V("security.arm", ["security"], "arm team {team} {level}", {"team": ID, "level": E("standby", "armed", "stun")}),
    V("security.lockdown", ["security", "command", "room:brig"], "lockdown {state}", {"state": E("on", "off")}, rate=1),
    V("marine.board", ["security", "command"], "board contact {cid} {team}", {"cid": CID, "team": ID}, rate=1, doc="boarding action; needs the target's shields down and a tractor lock or docking"),
    V("away.order", ["security", "away:*"], "away {team} {order}", {"team": ID, "order": E("hold", "explore", "retreat", "extract", "follow", "attack")}),
    V("away.recall", ["security", "operations", "away:*"], "recall {team}", {"team": ID}, rate=1),
    V("scan.transporter", ["operations", "science", "security", "room:transporter"], "tscan {cid}", {"cid": CID}, mutating=False, rate=1),
    # ---- transporter (the Transporter Room context, or the Operations console)
    V("transporter.select", TRANS, "transporter select {cid}", {"cid": CID}, doc="choose the destination from the in-range list"),
    V("transporter.assign", TRANS, "transporter assign {pad} {team}", {"pad": I(1, 8), "team": opt(ID)}, doc="put a team on a pad (omit team to clear the pad)"),
    V("transporter.lock", TRANS, "transporter lock {cid}", {"cid": opt(CID)}, rate=1, doc="acquire or refresh the pattern lock; with cid it selects that destination first"),
    V("transporter.tune", TRANS, "transporter tune {param} {value}", {"param": E("power", "pattern"), "value": N(0, 100)}, rate=10, cls="continuous",
      doc="sliders: power allocation and pattern-integrity bias (more integrity is slower)"),
    V("transporter.energize", TRANS, "transporter energize {direction} {cid}", {"direction": E("down", "up", "swap"), "cid": opt(CID)}, rate=1,
      doc="begin the cycle; needs a held lock, shields down at the destination, range and power"),
    V("transporter.abort", TRANS, "transporter abort", rate=1, doc="abort a cycle in progress (risks the pattern)"),
    V("transporter.recall", TRANS + ["security", "command"], "transporter recall {team}", {"team": ID}, rate=1, doc="emergency extraction of an away team"),
    # ---- cargo bay (the Cargo Bay context, or the Operations console)
    V("cargo.move", CARGO, "cargo move {item} {qty} {from_bay} {to_bay}", {"item": ID, "qty": I(1, 100000), "from_bay": ID, "to_bay": ID}),
    V("cargo.jettison", CARGO, "cargo jettison {item} {qty}", {"item": ID, "qty": I(1, 100000)}, rate=1),
    V("cargo.manifest", CARGO, "cargo manifest", mutating=False, rate=1),
    # ---- captain
    V("order.issue", ["command"], "order {to}/{priority}={text}", {"to": TO_ENUM, "text": TEXT(160), "priority": opt(PRIORITY), "expires_s": opt(I(10, 3600))},
      doc="an order appears on the recipient's screen and in Ship.Orders"),
    V("order.cancel", ["*"], "order cancel {id}", {"id": I(1)}, doc="the issuer of an order, or the sender of a request, withdraws it (anyone else: not_permitted)"),
    V("stance.set", ["command"], "stance {stance}", {"stance": E("defensive", "balanced", "aggressive", "evasive", "stealth")}, rate=1),
    V("alert.set", ["command", "tactical", "navigation", "operations"], "alert {level}", {"level": E("green", "yellow", "red")}, rate=1),
    V("viewscreen.set", ["command"], "viewscreen {mode} {cid}", {"mode": E("forward", "target", "tactical", "sector", "hail", "ship"), "cid": opt(CID)}, rate=1),
    V("target.designate", ["command", "tactical", "science"], "designate {cid}", {"cid": CID, "note": opt(TEXT(80))}),
    V("target.clear", ["command", "tactical"], "designate clear", rate=1),
    V("mission.track", ["command"], "track {id}", {"id": ID}, rate=1, doc="choose which running mission Mission.Objectives shows (the tracked one)"),
    V("mission.accept", ["command"], "mission accept {id}", {"id": ID}, rate=1, doc="accept an offered mission (Mission.Offers)"),
    V("mission.decline", ["command"], "mission decline {id}", {"id": ID}, rate=1),
    V("crew.relieve", ["command"], "relieve {role}", {"role": ROLE_ENUM}, rate=1, doc="relieve the human at a role; the AI crew takes it if its mode allows"),
    V("crew.assign", ["command"], "assign {role} {player}", {"role": ROLE_ENUM, "player": ID}, rate=1),
    V("ai.mode", ["command"], "aimode {role} {mode}", {"role": ROLE_ENUM, "mode": E("off", "advise", "auto")}, rate=1,
      doc="what the AI crew does at an unmanned role: nothing, advise through requests, or act on orders and doctrine"),
    # ---- any manned console
    V("request.send", ["*"], "request {to}/{kind}={text}", {"to": ROLE_ENUM, "kind": E("viewscreen", "power", "target", "hail", "repair", "course", "alert", "medical", "security", "other"),
                                                         "text": TEXT(160), "cid": opt(CID), "group": opt(S(64)), "pct": opt(N(0, 100))}, rate=1,
      doc="ask another role for something (tactical asks engineering for power, science asks the captain for the viewscreen). A structured power request carries `group` and `pct`; a typed one (`request engineering/power=Weapons 60`) is parsed by the server into the same fields"),
    V("request.accept", ["*"], "accept {id}", {"id": I(1)}, doc="the recipient accepts a request"),
    V("request.deny", ["*"], "deny {id} {reason}", {"id": I(1), "reason": opt(TEXT(80))}),
    V("order.ack", ["*"], "ack {id}", {"id": I(1)}),
    V("order.done", ["*"], "done {id}", {"id": I(1)}),
    V("order.reject", ["*"], "reject {id} {reason}", {"id": I(1), "reason": opt(TEXT(80))}),
    V("crew.handoff", ["*"], "handoff {role} {player}", {"role": ROLE_ENUM, "player": ID}, rate=1, doc="the holder of a role hands it to another player"),
    # ---- no console needed
    V("console.man", [], "man {console}", {"console": E(*CONSOLE_IDS)}, rate=1, doc="take a console; if the AI crew holds it, it hands over at once"),
    V("console.unman", [], "unman", rate=1),
    V("ship.board", [], "board {ship}", {"ship": S(64)}, rate=0.5),
    V("ship.ai", [], "ai {state}", {"state": E("on", "off")}, rate=0.5),
]

# Order of the verbs in the live-verified block first, then the designed ones, is the order above.

# ----------------------------------------------------------------------------- who may subscribe to what

SHARED = ["Ship.Orders", "Ship.Target", "Ship.Viewscreen", "Ship.Log", "Crew.Roster"]  # every manned console, plus Space.Ship.Status always
SUBS = {
    "command": ["Space.Transporter", "Ship.Cargo", "Space.Contacts", "Space.Map", "Space.Nav", "Space.Weapons", "Space.Shields", "Space.Damage.Stat", "Space.Power", "Space.Ops.Stat",
                "Space.Analysis", "Comms.Hails", "Comms.Treaties", "Mission.Objectives", "Mission.Offers", "Crew.Medical", "Crew.Security", "Crew.Away", "Space.Fuel",
                "Space.Power.Group", "Space.Damage.Teams", "Space.Scan.Report", "Space.Comms", "Space.Longrange"],
    "navigation": ["Space.Nav", "Space.Map", "Space.Contacts", "Space.Fuel", "Mission.Objectives"],
    "tactical": ["Space.Weapons", "Space.Shields", "Space.Contacts", "Space.Nav", "Space.Analysis"],
    "operations": ["Space.Ops.Stat", "Space.Power", "Space.Power.Group", "Space.Damage.Stat", "Space.Damage.Teams", "Space.Tractor", "Space.Contacts", "Crew.Away", "Space.Transporter", "Ship.Cargo", "Space.Scan.Report", "Space.Longrange"],
    "engineering": ["Space.Power", "Space.Power.Group", "Space.Damage.Stat", "Space.Damage.Teams", "Space.Shields", "Space.Fuel"],
    "science": ["Space.Contacts", "Space.Analysis", "Space.Nav", "Space.Map", "Space.Scan.Report", "Space.Comms", "Space.Longrange", "Mission.Objectives"],
    "communications": ["Comms.Hails", "Comms.Treaties", "Space.Contacts", "Space.Comms", "Mission.Offers"],
    "medical": ["Crew.Medical"],
    "security": ["Crew.Security", "Crew.Away", "Space.Ops.Stat", "Space.Contacts", "Space.Transporter"],
}


SHIPROOM_PRIORITY = 35                            # the `room:shiproom` context: below a dock (40) and every special room (50)


def console_packages(console):
    """The packages a console may subscribe to (shared ones included; Space.Ship.Status is always on)."""
    out = ["Space.Ship.Status"] + SHARED + ([] if console == "shiproom" else SUBS[console])
    seen, res = set(), []
    for p in out:
        if p not in seen:
            seen.add(p)
            res.append(p)
    return res


def package_consoles(pkg):
    if pkg == "Space.Ship.Status":
        return ["*"]
    if pkg in SHARED:
        return ["*"]
    return [c for c in CONSOLE_IDS if pkg in SUBS[c]]


def verbs_for(console):
    return [v["name"] for v in VERBS if v["consoles"] == [] or "*" in v["consoles"] or console in v["consoles"]]


# ----------------------------------------------------------------------------- sound events added by the crew game (chapter 9 lists the earlier ones)
# event -> (category, priority, params, meaning, existing asset to fall back to or None)
NEW_SOUND_EVENTS = [
    ("order_new", "ui", 7, "", "a new order or request addressed to you", "comm_beep"),
    ("order_flash", "alert", 9, "", "a FLASH priority order", "proximity_warning"),
    ("order_done", "ui", 4, "", "an order you issued was completed", "console_confirm"),
    ("request_new", "ui", 6, "", "a request from another role", "comm_beep"),
    ("target_designated", "ui", 6, "", "the shared target changed", "lock_acquired"),
    ("analysis_complete", "ui", 5, "", "a science analysis finished", "console_confirm"),
    ("waypoint_set", "ui", 3, "", "a waypoint was added", "console_confirm"),
    ("course_engaged", "system", 5, "", "the plotted course was engaged", "warp_engage"),
    ("hail_incoming", "alert", 8, "", "an incoming hail", "comm_beep"),
    ("hail_connected", "ui", 5, "", "a hail was answered", "console_confirm"),
    ("hail_ended", "ui", 4, "", "a hail ended", "lock_lost"),
    ("treaty_signed", "ui", 6, "", "a treaty took effect", "console_confirm"),
    ("treaty_broken", "alert", 7, "", "a treaty was broken", "proximity_warning"),
    ("announce", "ui", 7, "", "a ship-wide announcement chime", "comm_beep"),
    ("objective_new", "ui", 5, "", "a new objective", "console_confirm"),
    ("objective_done", "ui", 6, "", "an objective was completed", "console_confirm"),
    ("objective_failed", "alert", 6, "", "an objective failed", "lock_lost"),
    ("casualty", "alert", 7, "severity (0..1)", "crew were injured", "proximity_warning"),
    ("intruder_detected", "alert", 9, "", "intruders aboard", "red_alert"),
    ("bulkhead_seal", "system", 5, "", "a deck was sealed", "hatch_close"),
    ("transporter_energize", "system", 6, "", "a transporter cycle begins", "beam_shimmer"),
    ("transporter_abort", "alert", 7, "", "a transporter cycle was aborted", "console_error"),
    ("away_team_hit", "alert", 7, "", "an away team is under fire", "hull_hit"),
    ("console_handoff", "ui", 4, "", "a role changed hands", "console_confirm"),
    ("ai_crew_takeover", "ui", 4, "", "the AI crew took a role", "power_down"),
]


# ----------------------------------------------------------------------------- contexts: rooms, away teams, docking, events (spec/03.3, spec/18)
# kind -> default priority when the server gives none (higher wins; ties: the most recently pushed wins)
DEFAULT_PRIORITY = {"console": 100, "event": 80, "away": 60, "room": 50, "dock": 40}
# room id -> screen, packages and verbs while the player is in that room (a room context offers these verbs even without manning a console)
ROOMS = {
    "transporter": {"name": "Transporter Room", "screen": "fspace-crew/transporter",
                    "subscribe": ["Space.Transporter", "Space.Contacts", "Crew.Away", "Space.Power"],
                    "commands": ["transporter.select", "transporter.assign", "transporter.lock", "transporter.tune", "transporter.energize", "transporter.abort",
                                 "transporter.recall", "scan.transporter"]},
    "sickbay": {"name": "Sickbay", "screen": "fspace-crew/medical", "subscribe": ["Crew.Medical", "Crew.Roster"],
                "commands": ["medical.triage", "medical.assign", "medical.discharge", "medical.quarantine"]},
    "engineering": {"name": "Engineering", "screen": "fspace-crew/engineering",
                    "subscribe": ["Space.Power", "Space.Power.Group", "Space.Damage.Stat", "Space.Damage.Teams"],
                    "commands": ["power.set", "dmg.assign", "power.reroute", "power.preset", "repair.priority"]},
    "cargo": {"name": "Cargo Bay", "screen": "fspace-crew/cargo", "subscribe": ["Ship.Cargo", "Space.Transporter"],
              "commands": ["cargo.move", "cargo.jettison", "cargo.manifest"]},
    "brig": {"name": "Brig", "screen": "fspace-crew/security", "subscribe": ["Crew.Security"],
             "commands": ["security.seal", "security.lockdown"]},
}


# a room offers its verbs: each of them must list the room's token (or be open to every manned console or to everyone)
for _room, _r in ROOMS.items():
    for _v in VERBS:
        if _v["name"] in _r["commands"] and _v["consoles"] and "*" not in _v["consoles"] and ("room:" + _room) not in _v["consoles"] and "room:*" not in _v["consoles"]:
            _v["consoles"] = _v["consoles"] + ["room:" + _room]


# ----------------------------------------------------------------------------- normative console ids and screen mapping (spec/18.2.1)
# console id -> primary pack screen (in the reference pack fspace-crew), the built-in screen id every client implements, alternates
CONSOLE_SCREENS = {
    "command": {"pack": "fspace-crew/command", "std": "std.command", "alternates": []},
    "navigation": {"pack": "fspace-crew/navigation", "std": "std.helm", "alternates": []},
    "tactical": {"pack": "fspace-crew/tactical", "std": "std.tactical", "alternates": []},
    "operations": {"pack": "fspace-crew/operations", "std": "std.operations", "alternates": ["std.power", "std.damage", "fspace-std/damage", "fspace-std/power"]},
    "engineering": {"pack": "fspace-crew/engineering", "std": "std.power", "alternates": ["std.damage", "fspace-std/damage"]},
    "science": {"pack": "fspace-crew/science", "std": "std.sensors", "alternates": []},
    "communications": {"pack": "fspace-crew/communications", "std": "std.communications", "alternates": []},
    "medical": {"pack": "fspace-crew/medical", "std": "std.medical", "alternates": []},
    "security": {"pack": "fspace-crew/security", "std": "std.security", "alternates": []},
}
# the built-in screens every client with a renderer implements (2.3.1): the six of the first edition plus the crew game's
STD_SCREENS = ["std.shiproom", "std.operations", "std.power", "std.damage", "std.sensors", "std.tactical", "std.helm",
               "std.command", "std.engineering", "std.communications", "std.medical", "std.security", "std.transporter", "std.cargo", "std.away"]
ROOM_SCREEN_STD = {"transporter": "std.transporter", "sickbay": "std.medical", "engineering": "std.engineering", "cargo": "std.cargo", "brig": "std.security"}


# ----------------------------------------------------------------------------- the screen menu (spec/6.14)
# which pack screen each built-in screen is generated from (so its package needs can be computed from the reference packs)
STD_SOURCE = {
    "std.operations": "fspace-crew/operations", "std.power": "fspace-crew/engineering", "std.damage": "fspace-std/damage",
    "std.sensors": "fspace-crew/science", "std.tactical": "fspace-crew/tactical", "std.helm": "fspace-crew/navigation",
    "std.command": "fspace-crew/command", "std.engineering": "fspace-crew/engineering", "std.communications": "fspace-crew/communications",
    "std.medical": "fspace-crew/medical", "std.security": "fspace-crew/security",
    "std.shiproom": "fspace-crew/shiproom", "std.transporter": "fspace-crew/transporter", "std.cargo": "fspace-crew/cargo", "std.away": "fspace-crew/away",
}
CONTEXT_ONLY = ["std.shiproom", "std.transporter", "std.cargo", "std.away"]      # listed only while their context is active (3.3)
CONSOLE_ORDER = ["command", "navigation", "tactical", "operations", "engineering", "science", "communications", "medical", "security"]
