"""The crew-game reference pack `fspace-crew` (spec/18): one screen per role plus the room screens (transporter, cargo, away).

Written as data builders so the validator can check every expression, widget, event and verb against the catalogues.
"""

SYS = "@Space.Ship.Status"

# the helm: a joystick where the client has one, else helm-controls; both map onto the same verbs (spec/06.4)
HELM_EVENTS = {
    "change": {"cmd": "helm.stick", "args": {"yaw": "=$value.yaw", "pitch": "=$value.pitch", "throttle": "=$value.throttle"}},
    "heading": {"cmd": "helm.heading", "args": {"az": "=$value.az", "mark": "=$value.mark"}},
    "speed": {"cmd": "helm.speed", "args": {"pct": "=$value"}},
    "warp": {"cmd": "helm.warp", "args": {"factor": "=$value"}},
    "stop": {"cmd": "helm.stop"},
    "engage": {"cmd": "nav.engage", "args": {"mode": "=$value"}},
    "course": [{"cmd": "nav.plot_to", "args": {"cid": "=$value"}}],
    "dock": {"cmd": "helm.dock", "args": {"cid": "=$value"}},
    "undock": {"cmd": "helm.undock"},
}


def n(widget, id=None, props=None, bind=None, on=None, layout=None, children=None, fallback=None, show_if=None):
    o = {"widget": widget}
    if id:
        o["id"] = id
    for k, v in (("props", props), ("bind", bind), ("on", on), ("layout", layout), ("children", children), ("fallback", fallback), ("show_if", show_if)):
        if v:
            o[k] = v
    return o


def col(children, gap=6, weight=None, size=None):
    lay = {"dir": "col", "gap": gap}
    if weight:
        lay["weight"] = weight
    if size:
        lay["size"] = size
    return {"widget": "label", "props": {"text": ""}, "layout": lay, "children": children}


def row(children, gap=6, weight=None, size=None):
    lay = {"dir": "row", "gap": gap}
    if weight:
        lay["weight"] = weight
    if size:
        lay["size"] = size
    return {"widget": "label", "props": {"text": ""}, "layout": lay, "children": children}


def btn(text, cmd, args=None, tone="accent", **kw):
    a = {"cmd": cmd}
    if args:
        a["args"] = args
    return n("button", props={"text": text, "tone": tone}, on={"click": a}, **kw)


def hdr(title):
    return n("label", bind={"text": "'%s  -  ' + upper(%s:name) + '   ' + upper(%s:alert) + ' ALERT   ' + upper(@Ship.Orders:stance)" % (title, SYS, SYS)}, layout={"size": 26})


def power_overview(weight=1):
    """A compact power overview for the operations screen (operations is also an engineering console): the three pools
    with watts, the power groups as bars with watts, and where the power goes (components / repair / battery charge)."""
    return col([
        n("label", props={"text": "POWER"}),
        n("label", bind={"text": "'Main ' + si(@Space.Power:pools.main_w, 'W') + '   Aux ' + si(@Space.Power:pools.aux_w, 'W') + '   Battery ' + si(@Space.Power:pools.battery_w, 'W') + '   Total ' + si(@Space.Power:pools.total_w, 'W')"}),
        n("bar-list", id="power_groups", props={"label": "Groups"}, bind={"rows": "@Space.Power:groups"}, layout={"weight": 1}),
        n("label", props={"text": "WHERE IT GOES"}),
        n("bar", id="pw_components", props={"label": "Components"}, bind={"value": "@Space.Power:components.pct", "max": "100",
                                                                        "text": "si(@Space.Power:components.w, 'W')"}),
        n("bar", id="pw_repair", props={"label": "Repair"}, bind={"value": "@Space.Power:repair.pct", "max": "100", "text": "si(@Space.Power:repair.w, 'W')"}),
        n("bar", id="pw_battery", props={"label": "Battery charge"}, bind={"value": "@Space.Power:battery_charge.pct", "max": "100", "text": "si(@Space.Power:battery_charge.w, 'W')"}),
    ], weight=weight)


SCAN_MODES = [("srs", "SRS", "scan.srs", False), ("lrs", "LRS", "scan.lrs", False), ("passive", "PASSIVE", "scan.passive", True),
              ("internal", "INTERNAL", "scan.internal", True), ("dock", "DOCKSCAN", "scan.dock", True)]
SCAN_MODE = "coalesce($ui.scan_mode, 'srs')"


def scan_tabs(size=34):
    """The five scan buttons are MODE TABS: each sets $ui.scan_mode and sends the scan command with text none (the result arrives as a
    data document, not as text in the game output). passive/internal/dock need a selected contact."""
    tabs = []
    for mode, label, cmd, needs_cid in SCAN_MODES:
        click = [{"set": "ui.scan_mode", "to": mode}, {"cmd": cmd, "args": {"cid": "=$ui.cid"} if needs_cid else {}, "text": "none"}]
        if not needs_cid:
            click[1].pop("args")
        o = n("button", id="tab_" + mode, props={"text": label, "tone": "accent"}, on={"click": click})
        if needs_cid:
            o["bind"] = {"enabled": "$ui.cid != null"}
        tabs.append(o)
    return row(tabs, size=size)


def scan_panel(weight=1):
    """The scan view beside the viewscreen: the document of the selected mode. srs: the contact table (Space.Contacts, mode srs); lrs: the
    long-range table (Space.Longrange); passive/internal/dock: the scan report of the selected contact (Space.Scan.Report, kept per kind
    and cid). Selecting a row sets $ui.cid."""
    def only(mode):
        return SCAN_MODE + " == '%s'" % mode
    cols = [{"key": "cid", "title": "CID"}, {"key": "name", "title": "NAME"}, {"key": "bearing", "title": "BRG"}, {"key": "distance_text", "title": "DIST"}]
    panel = [n("label", bind={"text": "'SCAN  -  ' + upper(%s)" % SCAN_MODE})]
    panel.append(n("table", id="scan_srs", props={"columns": cols, "selectable": True}, bind={"rows": "@Space.Contacts:contacts"}, on={"select": {"set": "ui.cid", "to": "=$value"}},
                   show_if=only("srs"), layout={"weight": 1}))
    panel.append(n("table", id="scan_lrs", props={"columns": [{"key": "lrid", "title": "#"}, {"key": "signature", "title": "SIGNATURE"}, {"key": "bearing", "title": "BRG"},
                                                           {"key": "distance_text", "title": "DIST"}]},
                   bind={"rows": "@Space.Longrange:contacts"}, show_if=only("lrs"), layout={"weight": 1}))
    for mode in ("passive", "internal", "dock"):
        base = "get(@Space.Scan.Report:%s, $ui.cid)" % mode
        panel.append(n("list", id="scan_" + mode, props={"columns": [{"key": "key", "title": "FIELD"}, {"key": "value", "title": "VALUE"}]},
                       bind={"rows": "get(%s, 'fields')" % base}, show_if=only(mode), layout={"weight": 1}))
    return col(panel, weight=weight)


def contacts_list(size=None, weight=None):
    """The contact list every navigator needs: what is out there, with bearing and distance."""
    return n("table", id="contact_list", props={"columns": [{"key": "cid", "title": "CID"}, {"key": "name", "title": "NAME"}, {"key": "bearing", "title": "BRG"},
                                                           {"key": "distance_text", "title": "DIST"}], "selectable": True},
             bind={"rows": "@Space.Contacts:contacts"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={k: v for k, v in (("size", size), ("weight", weight)) if v})


def orders_panel(height=110):
    """The orders and requests board: select one, then ACK / DONE / REJECT (orders) or ACCEPT / DENY (requests)."""
    return col([
        n("label", props={"text": "ORDERS AND REQUESTS"}),
        n("table", id="orders", props={"columns": [{"key": "id", "title": "#"}, {"key": "priority", "title": "PRI"}, {"key": "from", "title": "FROM"},
                                                   {"key": "text", "title": "TEXT"}, {"key": "state", "title": "STATE"}], "selectable": True},
          bind={"rows": "@Ship.Orders:orders"}, on={"select": {"set": "ui.order", "to": "=$value"}}, layout={"weight": 1}),
        row([btn("ACK", "order.ack", {"id": "=$ui.order"}), btn("DONE", "order.done", {"id": "=$ui.order"}), btn("REJECT", "order.reject", {"id": "=$ui.order"}, tone="alert"),
             btn("ACCEPT", "request.accept", {"id": "=$ui.order"}), btn("DENY", "request.deny", {"id": "=$ui.order"}, tone="alert")]),
    ], size=height)


def log_panel(kinds=None, height=90):
    props = {"kinds": kinds} if kinds else {}
    return n("log", id="log", props=props, bind={"rows": "@Ship.Log:entries"}, layout={"size": height})


def view_scene_expr():
    return "@Ship.Viewscreen:mode == 'forward' ? 'main' : coalesce(@Ship.Viewscreen:mode, 'main')"


def screen(title, console, theme, root, room=None):
    d = {"title": title, "console": console, "suggest_theme": theme, "root": root}
    return d


# ----------------------------------------------------------------------------- the nine role screens

command = screen("Command", "command", "tng", col([
    hdr("COMMAND"),
    row([
        col([
            n("viewscreen", id="view", props={"scene": "main"}, bind={"scene": view_scene_expr(), "contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"},
              show_if="@Ship.Viewscreen:mode != 'sector' && @Ship.Viewscreen:mode != 'hail'", layout={"weight": 1}),
            n("sector-map", id="map", bind={"map": "@Space.Map:bodies", "contacts": "@Space.Contacts:contacts", "course": "@Space.Map:course"},
              props={"map": {}}, show_if="@Ship.Viewscreen:mode == 'sector'", layout={"weight": 1}),
            n("portrait", id="face", bind={"name": "get(get(@Comms.Hails:hails, @Ship.Viewscreen:hail), 'name')",
                                           "model": "get(get(get(@Comms.Hails:hails, @Ship.Viewscreen:hail), 'portrait'), 'model')",
                                           "mood": "get(get(get(@Comms.Hails:hails, @Ship.Viewscreen:hail), 'portrait'), 'mood')"},
              show_if="@Ship.Viewscreen:mode == 'hail'", layout={"weight": 1}),
            row([btn(m.upper(), "viewscreen.set", {"mode": m}) for m in ("forward", "target", "tactical", "sector", "hail")], size=34),
        ], weight=2),
        col([
            n("label", props={"text": "STANCE AND ALERT"}),
            row([btn(s.upper(), "stance.set", {"stance": s}) for s in ("defensive", "balanced", "aggressive", "evasive")], size=34),
            row([btn("GREEN", "alert.set", {"level": "green"}, tone="ok"), btn("YELLOW", "alert.set", {"level": "yellow"}, tone="warn"),
                 btn("RED", "alert.set", {"level": "red"}, tone="alert")], size=34),
            n("label", props={"text": "ORDERS (type any order in the input bar: order tactical/urgent=...)"}),
            row([btn("HOLD FIRE", "order.issue", {"to": "tactical", "text": "Hold fire", "priority": "urgent"}),
                 btn("FIRE AT WILL", "order.issue", {"to": "tactical", "text": "Fire at will", "priority": "urgent"}),
                 btn("EVASIVE", "order.issue", {"to": "helm", "text": "Evasive manoeuvres", "priority": "urgent"})], size=34),
            row([btn("FULL POWER TO SHIELDS", "order.issue", {"to": "engineering", "text": "Full power to shields", "priority": "priority"}),
                 btn("HAIL THEM", "order.issue", {"to": "communications", "text": "Hail the designated contact", "priority": "priority"})], size=34),
            n("label", props={"text": "CREW"}),
            n("table", id="roster", props={"columns": [{"key": "console", "title": "STATION"}, {"key": "holder", "title": "HOLDER"}, {"key": "ai", "title": "AI"},
                                                       {"key": "ai_mode", "title": "MODE"}, {"key": "efficiency", "title": "EFF"}], "selectable": True},
              bind={"rows": "@Crew.Roster:roles"}, on={"select": {"set": "ui.role", "to": "=$value"}}, layout={"weight": 1}),
            row([btn("RELIEVE", "crew.relieve", {"role": "=$ui.role"}, tone="alert"), btn("AI AUTO", "ai.mode", {"role": "=$ui.role", "mode": "auto"}),
                 btn("AI ADVISE", "ai.mode", {"role": "=$ui.role", "mode": "advise"}), btn("AI OFF", "ai.mode", {"role": "=$ui.role", "mode": "off"})], size=34),
        ], weight=2),
        col([
            n("label", props={"text": "MISSION OFFERS"}),
            n("list", id="offers", props={"columns": [{"key": "title", "title": "OFFER"}, {"key": "giver", "title": "FROM"}], "selectable": True},
              bind={"rows": "@Mission.Offers:offers"}, on={"select": {"set": "ui.offer", "to": "=$value"}}, layout={"size": 70}),
            row([btn("ACCEPT", "mission.accept", {"id": "=$ui.offer"}, tone="ok"), btn("DECLINE", "mission.decline", {"id": "=$ui.offer"}, tone="warn")], size=34),
            n("label", props={"text": "RUNNING MISSIONS"}),
            n("list", id="running", props={"columns": [{"key": "title", "title": "MISSION"}, {"key": "done", "title": "DONE"}, {"key": "total", "title": "OF"}], "selectable": True},
              bind={"rows": "@Mission.Objectives:running"}, on={"select": {"set": "ui.mission", "to": "=$value"}}, layout={"size": 60}),
            btn("TRACK", "mission.track", {"id": "=$ui.mission"}),
            n("label", props={"text": "TRACKED MISSION"}),
            n("list", id="objectives", bind={"rows": "@Mission.Objectives:objectives"}, props={"columns": [{"key": "title", "title": "OBJECTIVE"}, {"key": "state", "title": ""}]},
              layout={"weight": 1}),
            orders_panel(120),
        ], weight=2),
    ], weight=1),
    log_panel(height=70),
    n("textport", id="text", layout={"size": 120}),
]))

navigation = screen("Helm", "navigation", "tos", col([
    hdr("HELM"),
    n("label", bind={"text": "'speed ' + fmt(@Space.Nav:speed_mps, 1) + ' mps   bearing ' + fmt(@Space.Nav:bearing.az, 0) + ' mark ' + fmt(@Space.Nav:bearing.mark, 0) + '   warp ' + fmt(@Space.Nav:warp.factor, 1)"}),
    row([
        n("viewscreen", id="view", props={"scene": "main"}, bind={"contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"}, layout={"weight": 2}),
        n("sector-map", id="map", props={"map": {}}, bind={"map": "@Space.Map:bodies", "contacts": "@Space.Contacts:contacts", "course": "@Space.Map:course"},
          on={"plot": {"cmd": "nav.waypoint_add", "args": {"name": "='wp' + fmt(len(@Space.Map:waypoints) + 1, 0)", "pos": "=$value"}},
              "select": {"set": "ui.wp", "to": "=$value"}}, layout={"weight": 3}),
        col([
            n("radar", id="radar", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}},
              layout={"weight": 1}, fallback=["contact-picker", "table"]),
            n("joystick", id="stick", props={"label": "HELM"}, fallback=["helm-controls"], layout={"weight": 1},
              bind={"bearing": "@Space.Nav:bearing", "warp": "@Space.Nav:warp", "speed_mps": "@Space.Nav:speed_mps", "contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"},
              on=HELM_EVENTS),
        ], weight=2),
    ], weight=1),
    row([
        contacts_list(weight=1),
        n("table", id="waypoints", props={"columns": [{"key": "name", "title": "WAYPOINT"}, {"key": "by", "title": "BY"}], "selectable": True},
          bind={"rows": "@Space.Map:waypoints"}, on={"select": {"set": "ui.wp", "to": "=$value"}}, layout={"weight": 1}),
        col([
            row([btn("PLOT", "nav.plot", {"legs": ["=$ui.wp"]}), btn("ENGAGE IMPULSE", "nav.engage", {"mode": "impulse"}), btn("ENGAGE WARP", "nav.engage", {"mode": "warp"}),
                 btn("CANCEL", "nav.cancel", tone="alert"), btn("REMOVE WP", "nav.waypoint_remove", {"id": "=$ui.wp"})], size=34),
        ], weight=2),
        orders_panel(110),
    ], size=150),
    n("textport", id="text", layout={"size": 110}),
]))

tactical = screen("Tactical", "tactical", "klingon", col([
    hdr("TACTICAL"),
    row([
        n("scope", id="scope", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}},
          layout={"weight": 2}, fallback=["radar", "contact-picker"]),
        col([
            n("bar-list", id="mounts", props={"label": "Weapons"}, bind={"rows": "@Space.Weapons:mounts"}, layout={"weight": 1}),
            n("table", id="shields", props={"columns": [{"key": "pct", "title": "SHIELD %"}]}, bind={"rows": "@Space.Shields:facings"}, layout={"size": 110}),
            row([btn("SHIELDS UP", "shield.raise", tone="ok"), btn("SHIELDS DOWN", "shield.drop", tone="warn"),
                 btn("LOCK", "target.lock", {"cid": "=$ui.cid"}), btn("DESIGNATE", "target.designate", {"cid": "=$ui.cid"})], size=34),
            row([btn("FIRE PHASERS", "weapon.fire", {"mount": "all"}, tone="alert"), btn("TORPEDO", "weapon.torpedo", {"tube": 1}, tone="alert"),
                 btn("ASK ENG: POWER", "request.send", {"to": "engineering", "kind": "power", "text": "Weapons need power", "group": "Weapons", "pct": 60})], size=34),
        ], weight=2),
        col([
            n("label", props={"text": "SCIENCE ANALYSIS (weak points)"}),
            n("table", id="analysis", props={"columns": [{"key": "kind", "title": "KIND"}, {"key": "state", "title": "STATE"}, {"key": "progress", "title": "%"}], "selectable": True},
              bind={"rows": "@Space.Analysis:analyses"}, on={"select": {"set": "ui.an", "to": "=$value"}}, layout={"weight": 1}),
            n("table", id="weak", props={"columns": [{"key": "system", "title": "WEAKNESS"}, {"key": "effect", "title": "EFFECT"}, {"key": "bonus", "title": "BONUS"}], "selectable": True},
              bind={"rows": "get(get(get(@Space.Analysis:analyses, $ui.cid), 'findings'), 'weaknesses')"}, on={"select": {"set": "ui.weak", "to": "=$value"}}, layout={"weight": 1}),
            btn("EXPLOIT WEAKNESS", "target.exploit", {"cid": "=$ui.cid", "weakness": "=$ui.weak"}, tone="alert"),
        ], weight=2),
    ], weight=1),
    row([orders_panel(110), log_panel("order,request,alert", 110)], size=120),
    n("textport", id="text", layout={"size": 110}),
]))

operations = screen("Operations", "operations", "ops", col([
    hdr("OPERATIONS"),
    row([
        col([
            n("label", props={"text": "VESSEL"}),
            n("label", bind={"text": "'Name: ' + @Space.Ops.Stat:vessel.name + '   Class: ' + @Space.Ops.Stat:vessel.class"}),
            n("label", bind={"text": "'Hatch: ' + upper(@Space.Ops.Stat:hatch) + '   Doors: ' + @Space.Ops.Stat:docking_doors"}),
            row([btn("HATCH", "hatch.toggle"), btn("DOORS OPEN", "dock.doors", {"state": "open"}, show_if="@Space.Ops.Stat:docking_doors != 'not_present'"),
                 btn("DOORS CLOSE", "dock.doors", {"state": "close"}, show_if="@Space.Ops.Stat:docking_doors != 'not_present'")], size=34),
            n("label", props={"text": "TRACTOR BEAM"}),
            n("bar", id="tractor_integrity", props={"label": "Integrity"}, bind={"value": "@Space.Tractor:integrity_pct", "max": "100"}),
            n("label", bind={"text": "'Lock: ' + (has(@Space.Tractor:lock) ? @Space.Tractor:lock.name : 'none')"}),
            row([btn("LOCK", "tractor.lock", {"cid": "=$ui.cid"}), btn("ENGAGE", "tractor.engage"), btn("RESET", "tractor.reset")], size=34),
            n("label", props={"text": "TRANSPORTER (the Transporter Room has the full console)"}),
            n("label", bind={"text": "'State: ' + coalesce(@Space.Transporter:state, 'offline') + '   lock ' + fmt(coalesce(@Space.Transporter:lock.quality, 0) * 100, 0) + '%'"}),
            row([btn("LOCK PATTERN", "transporter.lock"), btn("ENERGIZE DOWN", "transporter.energize", {"direction": "down"}, tone="warn"),
                 btn("ABORT", "transporter.abort", tone="alert")], size=34),
        ], weight=1),
        col([
            n("label", props={"text": "CONTACTS"}),
            n("contact-picker", id="picker", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}),
            row([btn("SRS", "scan.srs"), btn("LRS", "scan.lrs"), btn("PASSIVE", "scan.passive", {"cid": "=$ui.cid"}),
                 btn("TSCAN", "scan.transporter", {"cid": "=$ui.cid"})], size=34),
        ], weight=1),
        power_overview(),
        col([n("label", props={"text": "DAMAGE CONTROL TEAMS"}),
             n("team-assigner", id="teams", bind={"teams": "@Space.Damage.Teams:teams", "systems": "@Space.Damage.Teams:assignable"},
               on={"assign": {"cmd": "dmg.assign", "args": {"team": "=$value.team", "system": "=$value.system"}}}, layout={"weight": 1}, fallback=["table"]),
             orders_panel(110)], weight=1),
    ], weight=1),
    n("textport", id="text", layout={"size": 120}),
]))

engineering = screen("Engineering", "engineering", "ops", col([
    hdr("ENGINEERING"),
    n("label", bind={"text": "'POWER  ' + si(@Space.Power:pools.total_w, 'W') + ' total   components ' + fmt(@Space.Power:components.pct, 0) + '%   repair ' + si(@Space.Power:repair.w, 'W')"}),
    row([
        col([
            n("group-picker", id="groups", bind={"groups": "@Space.Power:groups", "selected": "$ui.group"}, on={"select": {"set": "ui.group", "to": "=$value"}}, layout={"weight": 1}),
            row([btn(p.upper(), "power.preset", {"preset": p}) for p in ("balanced", "combat", "cruise", "stealth", "emergency")], size=34),
        ], weight=1),
        col([
            n("label", bind={"text": "'GROUP ' + get(get(@Space.Power:groups, $ui.group), 'name')"}),
            n("table", id="components", props={"columns": [{"key": "share_pct", "title": "SHARE"}, {"key": "consumption_pct", "title": "USE"}, {"key": "powered_pct", "title": "POWERED"}]},
              bind={"rows": "get(get(@Space.Power.Group:groups, $ui.group), 'components')"}, layout={"weight": 1}),
            n("slider", id="set", props={"min": 0, "max": 100, "step": 5, "label": "Group power"}, bind={"value": "get(get(@Space.Power:groups, $ui.group), 'pct')"},
              on={"change": {"cmd": "power.set", "args": {"target": "=get(get(@Space.Power:groups, $ui.group), 'name')", "value": "=fmt($value, 0) + '%'"}}}),
            row([btn("REROUTE 20% -> WEAPONS", "power.reroute", {"from_group": "=get(get(@Space.Power:groups, $ui.group), 'name')", "to_group": "Weapons", "pct": 20}),
                 btn("REROUTE 20% -> SHIELDS", "power.reroute", {"from_group": "=get(get(@Space.Power:groups, $ui.group), 'name')", "to_group": "Shields", "pct": 20})], size=34),
        ], weight=2),
        col([n("label", props={"text": "DAMAGE CONTROL"}),
             n("team-assigner", id="teams", bind={"teams": "@Space.Damage.Teams:teams", "systems": "@Space.Damage.Teams:assignable"},
               on={"assign": {"cmd": "dmg.assign", "args": {"team": "=$value.team", "system": "=$value.system"}}}, layout={"weight": 1}, fallback=["table"]),
             n("bar-list", id="stat", props={"label": "Systems"}, bind={"rows": "@Space.Damage.Stat:systems"}, layout={"weight": 1})], weight=2),
    ], weight=1),
    row([orders_panel(120), log_panel("order,request,system", 120)], size=130),
    n("textport", id="text", layout={"size": 110}),
]))

science = screen("Science", "science", "tng", col([
    hdr("SCIENCE"),
    row([
        n("radar", id="radar", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 2}),
        col([
            n("contact-picker", id="picker", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}),
            row([btn(k.upper(), "science.analyze", {"cid": "=$ui.cid", "kind": k}) for k in ("hull", "shields", "weapons", "crew")], size=34),
            row([btn("DESIGNATE", "target.designate", {"cid": "=$ui.cid"}), btn("TAG HOSTILE", "contact.tag", {"cid": "=$ui.cid", "tag": "hostile"}, tone="alert"),
                 btn("TAG FRIEND", "contact.tag", {"cid": "=$ui.cid", "tag": "friend"}, tone="ok"),
                 btn("MARK WAYPOINT", "nav.waypoint_add", {"name": "='sci' + fmt(len(@Space.Map:waypoints) + 1, 0)", "pos": [0, 0, 0]})], size=34),
            row([btn("WIDE", "sensors.mode", {"mode": "wide"}), btn("FOCUSED", "sensors.mode", {"mode": "focused"}), btn("PASSIVE MODE", "sensors.mode", {"mode": "passive"})], size=34),
            scan_tabs(),
        ], weight=2),
        scan_panel(weight=2),
        col([n("label", props={"text": "ANALYSIS"}),
             n("table", id="analysis", props={"columns": [{"key": "kind", "title": "KIND"}, {"key": "state", "title": "STATE"}, {"key": "progress", "title": "%"}]},
               bind={"rows": "@Space.Analysis:analyses"}, layout={"weight": 1}),
             n("table", id="weak", props={"columns": [{"key": "system", "title": "WEAKNESS"}, {"key": "effect", "title": "EFFECT"}]},
               bind={"rows": "get(get(get(@Space.Analysis:analyses, $ui.cid), 'findings'), 'weaknesses')"}, layout={"weight": 1}),
             btn("TELL CAPTAIN: VIEWSCREEN", "request.send", {"to": "captain", "kind": "viewscreen", "text": "Recommend the viewscreen on this contact", "cid": "=$ui.cid"})], weight=2),
    ], weight=1),
    row([orders_panel(110), log_panel("order,request", 110)], size=120),
    n("textport", id="text", layout={"size": 110}),
]))

communications = screen("Communications", "communications", "soft", col([
    hdr("COMMUNICATIONS"),
    row([
        col([
            n("label", props={"text": "HAILS"}),
            n("table", id="hails", props={"columns": [{"key": "name", "title": "WITH"}, {"key": "faction", "title": "FACTION"}, {"key": "state", "title": "STATE"}], "selectable": True},
              bind={"rows": "@Comms.Hails:hails"}, on={"select": {"set": "ui.hail", "to": "=$value"}}, layout={"weight": 1}),
            row([btn("HAIL CONTACT", "comms.hail", {"cid": "=$ui.cid"}), btn("ANSWER", "comms.answer", {"hail": "=$ui.hail"}, tone="ok"),
                 btn("END", "comms.end", {"hail": "=$ui.hail"}, tone="alert")], size=34),
            n("slider", id="tune", props={"min": 0, "max": 1000, "step": 1, "label": "Frequency"}, bind={"value": "coalesce(@Comms.Hails:frequency, 0)"},
              on={"change": {"cmd": "comms.tune", "args": {"freq": "=$value"}}}),
        ], weight=2),
        col([
            n("portrait", id="face", bind={"name": "get(get(@Comms.Hails:hails, $ui.hail), 'name')",
                                           "model": "get(get(get(@Comms.Hails:hails, $ui.hail), 'portrait'), 'model')",
                                           "mood": "get(get(get(@Comms.Hails:hails, $ui.hail), 'portrait'), 'mood')"}, layout={"weight": 2}),
            n("log", id="lines", bind={"rows": "get(get(@Comms.Hails:hails, $ui.hail), 'lines')"}, layout={"weight": 2}),
            n("list", id="options", props={"columns": [{"key": "text", "title": "SAY"}], "selectable": True},
              bind={"rows": "get(get(@Comms.Hails:hails, $ui.hail), 'options')"},
              on={"select": {"cmd": "comms.say", "args": {"hail": "=$ui.hail", "option": "=$value"}}}, layout={"weight": 2}),
        ], weight=3),
        col([
            n("label", props={"text": "TREATIES"}),
            n("table", id="treaties", props={"columns": [{"key": "with", "title": "WITH"}, {"key": "kind", "title": "KIND"}, {"key": "state", "title": "STATE"}]},
              bind={"rows": "@Comms.Treaties:treaties"}, layout={"weight": 1}),
            row([btn("OFFER CEASEFIRE", "comms.offer", {"cid": "=$ui.cid", "kind": "ceasefire"}), btn("OFFER TRADE", "comms.offer", {"cid": "=$ui.cid", "kind": "trade"})], size=34),
            row([btn("ANNOUNCE: BATTLE STATIONS", "announce.send", {"scope": "ship", "text": "All hands to battle stations"}),
                 btn("ANNOUNCE: STAND DOWN", "announce.send", {"scope": "ship", "text": "Stand down from battle stations"})], size=34),
        ], weight=2),
    ], weight=1),
    row([orders_panel(110), log_panel("announce,comms,order", 110)], size=120),
    n("textport", id="text", layout={"size": 110}),
]))

medical = screen("Sickbay", "medical", "soft", col([
    hdr("SICKBAY"),
    n("label", bind={"text": "'beds ' + fmt(@Crew.Medical:sickbay.used, 0) + ' / ' + fmt(@Crew.Medical:sickbay.beds, 0)"}),
    row([
        col([
            n("label", props={"text": "CASUALTIES"}),
            n("table", id="casualties", props={"columns": [{"key": "name", "title": "NAME"}, {"key": "role", "title": "ROLE"}, {"key": "injury", "title": "INJURY"},
                                                           {"key": "state", "title": "STATE"}, {"key": "eta_s", "title": "ETA"}], "selectable": True},
              bind={"rows": "@Crew.Medical:casualties"}, on={"select": {"set": "ui.cas", "to": "=$value"}}, layout={"weight": 1}),
            row([btn("TRIAGE URGENT", "medical.triage", {"casualty": "=$ui.cas", "priority": "urgent"}, tone="alert"),
                 btn("TRIAGE NORMAL", "medical.triage", {"casualty": "=$ui.cas", "priority": "normal"}),
                 btn("DISCHARGE", "medical.discharge", {"casualty": "=$ui.cas"}, tone="ok")], size=34),
        ], weight=3),
        col([
            n("label", props={"text": "MEDICAL TEAMS"}),
            n("table", id="teams", props={"columns": [{"key": "size", "title": "SIZE"}, {"key": "state", "title": "STATE"}, {"key": "assign", "title": "TREATING"}], "selectable": True},
              bind={"rows": "@Crew.Medical:teams"}, on={"select": {"set": "ui.team", "to": "=$value"}}, layout={"weight": 1}),
            btn("ASSIGN TEAM TO CASUALTY", "medical.assign", {"team": "=$ui.team", "casualty": "=$ui.cas"}),
            n("label", props={"text": "CREW EFFICIENCY BY STATION"}),
            n("table", id="eff", props={"columns": [{"key": "holder", "title": "HOLDER"}, {"key": "efficiency", "title": "EFF"}, {"key": "status", "title": "STATUS"}]},
              bind={"rows": "@Crew.Roster:roles"}, layout={"weight": 1}),
            row([btn("QUARANTINE DECK", "medical.quarantine", {"deck": "=$ui.deck", "state": "on"}, tone="warn"),
                 btn("LIFT", "medical.quarantine", {"deck": "=$ui.deck", "state": "off"})], size=34),
        ], weight=3),
        orders_panel(110),
    ], weight=1),
    log_panel("medical,order", 90),
    n("textport", id="text", layout={"size": 110}),
]))

security = screen("Security", "security", "klingon", col([
    hdr("SECURITY"),
    row([
        n("schematic", id="decks", props={"sprite": "decks"}, on={"click": {"set": "ui.deck", "to": "=$value"}}, layout={"weight": 2}, fallback=["bar-list"]),
        col([
            n("label", props={"text": "DECKS"}),
            n("table", id="deckstat", props={"columns": [{"key": "name", "title": "DECK"}, {"key": "integrity", "title": "INTEG"}, {"key": "intruders", "title": "INTRUDERS"},
                                                          {"key": "sealed", "title": "SEALED"}], "selectable": True},
              bind={"rows": "@Crew.Security:decks"}, on={"select": {"set": "ui.deck", "to": "=$value"}}, layout={"weight": 1}),
            row([btn("SEAL", "security.seal", {"deck": "=$ui.deck", "state": "seal"}, tone="warn"), btn("OPEN", "security.seal", {"deck": "=$ui.deck", "state": "open"}),
                 btn("LOCKDOWN", "security.lockdown", {"state": "on"}, tone="alert"), btn("LIFT LOCKDOWN", "security.lockdown", {"state": "off"})], size=34),
        ], weight=2),
        col([
            n("label", props={"text": "TEAMS"}),
            n("table", id="teams", props={"columns": [{"key": "name", "title": "TEAM"}, {"key": "size", "title": "SIZE"}, {"key": "state", "title": "STATE"}, {"key": "order", "title": "ORDER"}],
                                          "selectable": True},
              bind={"rows": "@Crew.Security:teams"}, on={"select": {"set": "ui.team", "to": "=$value"}}, layout={"weight": 1}),
            row([btn(o.upper(), "security.deploy", {"team": "=$ui.team", "deck": "=$ui.deck", "order": o}) for o in ("guard", "patrol", "intercept", "repel")], size=34),
            row([btn("ARM", "security.arm", {"team": "=$ui.team", "level": "armed"}, tone="alert"), btn("STUN", "security.arm", {"team": "=$ui.team", "level": "stun"}),
                 btn("BOARD CONTACT", "marine.board", {"cid": "=$ui.cid", "team": "=$ui.team"}, tone="alert")], size=34),
            n("label", props={"text": "BRIG"}),
            n("table", id="cells", props={"columns": [{"key": "occupant", "title": "OCCUPANT"}, {"key": "state", "title": "STATE"}]}, bind={"rows": "@Crew.Security:cells"}, layout={"weight": 1}),
        ], weight=3),
    ], weight=1),
    row([orders_panel(110), log_panel("security,alert,order", 110)], size=120),
    n("textport", id="text", layout={"size": 110}),
]))

# ----------------------------------------------------------------------------- room and away screens

# The Transporter Room: a deliberately different layout: a central pad diagram with sliders either side and a hold-to-energize control.
transporter = screen("Transporter Room", "operations", "tos", col([
    n("label", bind={"text": "'TRANSPORTER  -  ' + upper(coalesce(@Space.Transporter:state, 'offline')) + '   range ' + si(coalesce(@Space.Transporter:range_m, 0), 'm')"}, layout={"size": 26}),
    row([
        col([
            n("label", props={"text": "POWER"}),
            n("slider", id="power", props={"min": 0, "max": 100, "step": 1, "label": "Power allocation %"}, bind={"value": "coalesce(@Space.Transporter:tune.power_pct, 50)"},
              on={"change": {"cmd": "transporter.tune", "args": {"param": "power", "value": "=$value"}}}, layout={"weight": 1}),
            n("bar", id="draw", props={"label": "Power draw"}, bind={"value": "@Space.Transporter:power.draw_w", "max": "coalesce(@Space.Transporter:power.available_w, 1)"}),
            n("gauge", id="lockq", props={"label": "Lock quality"}, bind={"value": "coalesce(@Space.Transporter:lock.quality, 0) * 100", "max": "100"}),
        ], weight=1),
        col([
            n("pad-diagram", id="pads", bind={"pads": "@Space.Transporter:pads", "selected": "$ui.pad", "progress": "coalesce(@Space.Transporter:progress.pct, 0)"},
              on={"select": {"set": "ui.pad", "to": "=$value"}}, layout={"weight": 3}, fallback=["table"]),
            n("bar", id="progress", props={"label": "Energizing"}, bind={"value": "@Space.Transporter:progress.pct", "max": "100",
                                                                       "text": "upper(coalesce(@Space.Transporter:progress.phase, 'idle'))"}),
            row([n("button", props={"text": "ENERGIZE DOWN", "tone": "alert", "hold_ms": 1500}, on={"click": {"cmd": "transporter.energize", "args": {"direction": "down"}}}),
                 n("button", props={"text": "ENERGIZE UP", "tone": "warn", "hold_ms": 1500}, on={"click": {"cmd": "transporter.energize", "args": {"direction": "up"}}}),
                 btn("LOCK", "transporter.lock"), btn("ABORT", "transporter.abort", tone="alert"),
                 btn("ASSIGN PAD", "transporter.assign", {"pad": "=$ui.pad", "team": "=$ui.team"})], size=44),
        ], weight=3),
        col([
            n("label", props={"text": "PATTERN"}),
            n("slider", id="pattern", props={"min": 0, "max": 100, "step": 1, "label": "Pattern integrity bias"}, bind={"value": "coalesce(@Space.Transporter:tune.pattern_pct, 50)"},
              on={"change": {"cmd": "transporter.tune", "args": {"param": "pattern", "value": "=$value"}}}, layout={"weight": 1}),
            n("bar", id="buffer", props={"label": "Pattern buffer"}, bind={"value": "coalesce(@Space.Transporter:buffer.level, 0) * 100", "max": "100"}),
            n("bar", id="integrity", props={"label": "Pattern integrity"}, bind={"value": "coalesce(@Space.Transporter:buffer.integrity, 0) * 100", "max": "100"}),
        ], weight=1),
    ], weight=2),
    row([
        col([n("label", props={"text": "DESTINATIONS (in range first)"}),
             n("table", id="dest", props={"columns": [{"key": "name", "title": "DESTINATION"}, {"key": "distance_m", "title": "DIST m"}, {"key": "status", "title": "STATUS"},
                                                      {"key": "reasons", "title": "BLOCKED BY"}], "selectable": True},
               bind={"rows": "@Space.Transporter:destinations"}, on={"select": [{"set": "ui.cid", "to": "=$value"}, {"cmd": "transporter.select", "args": {"cid": "=$value"}}]},
               layout={"weight": 1})], weight=3),
        col([n("label", props={"text": "AWAY TEAMS"}),
             n("table", id="teams", props={"columns": [{"key": "name", "title": "TEAM"}, {"key": "members", "title": "N"}, {"key": "state", "title": "STATE"}], "selectable": True},
               bind={"rows": "@Crew.Away:teams"}, on={"select": {"set": "ui.team", "to": "=$value"}}, layout={"weight": 1}),
             btn("RECALL TEAM", "transporter.recall", {"team": "=$ui.team"}, tone="alert")], weight=2),
    ], size=170),
    n("textport", id="text", layout={"size": 100}),
]))

cargo = screen("Cargo Bay", "operations", "ops", col([
    n("label", props={"text": "CARGO BAY"}, layout={"size": 26}),
    row([
        n("table", id="bays", props={"columns": [{"key": "name", "title": "BAY"}, {"key": "used", "title": "USED"}, {"key": "capacity", "title": "CAP"}], "selectable": True},
          bind={"rows": "@Ship.Cargo:bays"}, on={"select": {"set": "ui.bay", "to": "=$value"}}, layout={"weight": 1}),
        n("table", id="items", props={"columns": [{"key": "name", "title": "ITEM"}, {"key": "qty", "title": "QTY"}, {"key": "kind", "title": "KIND"}], "selectable": True},
          bind={"rows": "get(get(@Ship.Cargo:bays, $ui.bay), 'items')"}, on={"select": {"set": "ui.item", "to": "=$value"}}, layout={"weight": 2}),
    ], weight=1),
    row([btn("MOVE 10 TO BAY 2", "cargo.move", {"item": "=$ui.item", "qty": 10, "from_bay": "=$ui.bay", "to_bay": "bay2"}),
         btn("JETTISON 10", "cargo.jettison", {"item": "=$ui.item", "qty": 10}, tone="alert"), btn("MANIFEST", "cargo.manifest")], size=40),
    n("textport", id="text", layout={"size": 120}),
]))

away = screen("Away Team", "security", "tos", col([
    n("label", bind={"text": "'AWAY TEAM  -  ' + coalesce(get(get(@Crew.Away:teams, $ui.team), 'name'), 'no team')"}, layout={"size": 26}),
    row([
        col([n("table", id="teams", props={"columns": [{"key": "name", "title": "TEAM"}, {"key": "members", "title": "N"}, {"key": "state", "title": "STATE"},
                                                       {"key": "health_pct", "title": "HEALTH"}, {"key": "report", "title": "REPORT"}], "selectable": True},
               bind={"rows": "@Crew.Away:teams"}, on={"select": {"set": "ui.team", "to": "=$value"}}, layout={"weight": 1})], weight=2),
        col([row([btn(o.upper(), "away.order", {"team": "=$ui.team", "order": o}) for o in ("hold", "explore", "follow")], size=34),
             row([btn("ATTACK", "away.order", {"team": "=$ui.team", "order": "attack"}, tone="alert"), btn("RETREAT", "away.order", {"team": "=$ui.team", "order": "retreat"}, tone="warn"),
                  btn("EXTRACT", "away.order", {"team": "=$ui.team", "order": "extract"}, tone="ok"), btn("RECALL", "away.recall", {"team": "=$ui.team"}, tone="alert")], size=34),
             log_panel("security,order,alert", 160)], weight=2),
    ], weight=1),
    n("textport", id="text", layout={"size": 140}),
]))

shiproom = {"title": "Ship room", "suggest_theme": "tng", "root": col([
    n("label", bind={"text": "upper(%s:name) + '   ' + %s:class + '   -   ' + coalesce($ctx.name, 'ABOARD') + '   -   ' + upper(%s:alert) + ' ALERT'" % (SYS, SYS, SYS)}, layout={"size": 26}),
    row([n("bar", id="hull", props={"label": "Hull"}, bind={"value": "pct(%s:hull.cur, %s:hull.max)" % (SYS, SYS), "max": "100"}),
         n("bar", id="shields", props={"label": "Shields"}, bind={"value": "coalesce(%s:shields_pct, 0)" % SYS, "max": "100"})], size=30),
    n("textport", id="text", layout={"weight": 1}),
])}

SCREENS = {"shiproom": shiproom, "command": command, "navigation": navigation, "tactical": tactical, "operations": operations, "engineering": engineering, "science": science,
           "communications": communications, "medical": medical, "security": security, "transporter": transporter, "cargo": cargo, "away": away}

TOKENS = {"color.bg": "#06080c", "color.panel": "#0e1218", "color.text": "#e8e0d0", "color.dim": "#7a8a9a", "color.accent": "#ff9900", "color.accent2": "#33ccff",
          "color.ok": "#66dd88", "color.warn": "#ffcc33", "color.alert": "#ff3030"}

SCENES = {
    "main": {"fov_deg": 60, "backdrop": {"kind": "stars", "seed": 4711, "density": 0.35, "color": "@color.dim"},
             "contacts": {"art": {"marauder": "marauder"}, "default": "marker", "min_px": 3, "views": {"blend": True, "perspective": False}},
             "planets": {"model": "planet-m", "params": {"lit": 0.7}},
             "effects": {"fire.phaser": {"effect": "beam", "color": "@color.warn", "duration_ms": 400, "width": 2},
                         "fire.torpedo": {"effect": "torpedo", "color": "@color.accent2", "duration_ms": 1500},
                         "hit.shield": {"effect": "shield_flash", "color": "@color.accent2", "duration_ms": 500},
                         "hit": {"effect": "flash", "color": "@color.alert", "duration_ms": 300},
                         "destroyed": {"effect": "explosion", "color": "@color.accent", "duration_ms": 2500, "size": 1.0},
                         "target.designated": {"effect": "reticle", "color": "@color.alert", "duration_ms": 3000},
                         "transporter.beam": {"effect": "transporter", "color": "@color.accent2", "duration_ms": 3000}}},
    "target": {"fov_deg": 20, "focus": "designated", "backdrop": {"kind": "stars", "seed": 4711, "density": 0.3},
               "contacts": {"art": {"marauder": "marauder"}, "default": "marker", "min_px": 6, "views": {"blend": True}},
               "effects": {"target.designated": {"effect": "reticle", "color": "@color.alert", "duration_ms": 3000},
                           "fire.phaser": {"effect": "beam", "color": "@color.warn", "duration_ms": 400, "width": 3}}},
    "tactical": {"fov_deg": 120, "projection": "topdown", "backdrop": {"kind": "none"},
                 "contacts": {"default": "marker", "min_px": 5}, "effects": {"fire.phaser": {"effect": "beam", "color": "@color.warn", "duration_ms": 300, "width": 1}}},
    "ship": {"fov_deg": 40, "focus": "selected", "backdrop": {"kind": "stars", "seed": 77, "density": 0.2}, "contacts": {"default": "marker", "min_px": 8}},
}

DECKS = {
    "format": 1, "id": "decks", "kind": "icon", "viewBox": [0, 0, 120, 100], "preserveAspect": "xMidYMid meet",
    "layers": [{"id": "decks", "shapes": [
        {"type": "rect", "x": 10, "y": 8 + i * 22, "w": 100, "h": 18, "rx": 3, "zone": "deck%d" % (i + 1), "fill": "#34404f", "stroke": {"paint": "@color.accent2", "width": 1}}
        for i in range(4)]}],
    "zones": [{"id": "deck%d" % (i + 1), "color": "@color.alert", "label": "Deck %d" % (i + 1),
               "tint": "1 - coalesce(get(get(@Crew.Security:decks, 'deck%d'), 'integrity'), 100) / 100" % (i + 1)} for i in range(4)],
}
