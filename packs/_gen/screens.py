"""Screen builders for the empire packs. Same screen ids as fspace-std; widgets, bindings and commands are the core vocabulary."""

def N(widget, **kw):
    n = {"widget": widget}
    n.update({k: v for k, v in kw.items() if v is not None})
    return n

def box(children, dir="col", gap=6, weight=None, size=None, pad=None, show_if=None, id=None):
    lay = {"dir": dir, "gap": gap}
    if weight is not None: lay["weight"] = weight
    if size is not None: lay["size"] = size
    if pad is not None: lay["pad"] = pad
    return N("label", id=id, props={"text": ""}, layout=lay, children=children, show_if=show_if)

def lab(text=None, bind=None, size=None, weight=None, style=None, show_if=None):
    lay = {}
    if size: lay["size"] = size
    if weight is not None: lay["weight"] = weight
    return N("label", props={"text": text if text is not None else "", **({"style": style} if style else {})} if bind is None else ({"style": style} if style else None),
             bind={"text": bind} if bind else None, layout=lay or None, show_if=show_if)

def head(title, extra=None):
    return lab(bind="'%s  -  ' + upper(@Space.Ship.Status:name)%s" % (title, extra or ""), size=30, style="title")

def btn(text, cmd=None, args=None, tone="accent", show_if=None, acts=None, bind_tone=None):
    a = acts if acts is not None else ({"cmd": cmd, **({"args": args} if args else {})} if cmd else None)
    return _btn(text, tone, a, show_if, bind_tone)

def _btn(text, tone, a, show_if, bind_tone):
    n = {"widget": "button", "props": {"text": text, "tone": tone}}
    if bind_tone: n["bind"] = {"tone": bind_tone}
    if a is not None: n["on"] = {"click": a}
    if show_if: n["show_if"] = show_if
    return n

def textport(size=150):
    return N("textport", id="text", layout={"size": size})

def sect(text):
    return lab(text, style="section")

GNAME = "get(get(@Space.Power:groups, $ui.group), 'name')"

def sprite_expr(pairs, default):
    e = "'%s'" % default
    for lbl, sid in reversed(pairs):
        e = "@Space.Ship.Status:class == '%s' ? '%s' : %s" % (lbl, sid, e)
    assert len(e) <= 500, len(e)
    return e

# ----------------------------------------------------------------------------------------------- operations
def operations(c, pid):
    T = c["t"]
    left = box([
        sect("VESSEL"),
        lab(bind="'Name: ' + @Space.Ops.Stat:vessel.name"),
        lab(bind="'Class: ' + @Space.Ops.Stat:vessel.class"),
        lab(bind="'Transponder: ' + (@Space.Ops.Stat:transponder.on ? 'On  ' + @Space.Ops.Stat:transponder.code : 'Off')"),
        lab(bind="'Hatch: ' + upper(@Space.Ops.Stat:hatch)"),
        lab(bind="'Docking doors: ' + upper(@Space.Ops.Stat:docking_doors)"),
        box([btn(T["hatch"], "hatch.toggle"),
             btn("DOORS OPEN", "dock.doors", {"state": "open"}, show_if="@Space.Ops.Stat:docking_doors != 'not_present'"),
             btn("DOORS CLOSE", "dock.doors", {"state": "close"}, show_if="@Space.Ops.Stat:docking_doors != 'not_present'")], "row"),
        *c.get("ops_extra", []),
    ], weight=1)
    mid = box([
        sect("TRACTOR BEAM"),
        N("bar", id="tractor_integrity", props={"label": "Integrity"}, bind={"value": "@Space.Tractor:integrity_pct", "max": "100"}),
        N("bar", props={"label": "Power"}, bind={"value": "@Space.Tractor:power_pct", "max": "100"}),
        lab(bind="'Lock: ' + (has(@Space.Tractor:lock) ? @Space.Tractor:lock.name : 'none') + (@Space.Tractor:engaged ? '   ENGAGED' : '')"),
        lab(bind="'Destination: ' + (has(@Space.Tractor:destination) ? @Space.Tractor:destination.room : 'not set')"),
        box([btn("LOCK", "tractor.lock", {"cid": "=$ui.cid"}), btn("ENGAGE", "tractor.engage"), btn("RESET", "tractor.reset")], "row"),
        sect("TRANSPORTER"),
        btn(T["to_transporter"], acts={"show": pid + "/transporter"}),
    ], weight=1)
    right = box([
        sect("CONTACTS"),
        N("contact-picker", id="picker", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}),
        box([btn("SRS", "scan.srs"), btn("LRS", "scan.lrs"), btn("PASSIVE", "scan.passive", {"cid": "=$ui.cid"})], "row"),
    ], weight=1)
    pw = box([
        sect("POWER"),
        lab(bind="si(@Space.Power:pools.total_w, 'W') + ' total   main ' + si(@Space.Power:pools.main_w, 'W') + '   aux ' + si(@Space.Power:pools.aux_w, 'W') + '   battery ' + si(@Space.Power:pools.battery_w, 'W')"),
        N("table", id="power_groups", props={"columns": [{"key": "name", "title": "GROUP"}, {"key": "pct", "title": "%"}, {"key": "w", "title": "WATTS"}], "selectable": True},
          bind={"rows": "@Space.Power:groups"}, on={"select": {"set": "ui.group", "to": "=$value"}}, layout={"weight": 1}),
        N("bar-list", id="power_bars", props={"label": "Group allocation"}, bind={"rows": "@Space.Power:groups"}, layout={"weight": 1}),
        sect("WHERE IT GOES"),
        lab(bind="'components ' + si(@Space.Power:components.w, 'W') + ' (' + fmt(@Space.Power:components.pct, 0) + '%)   repair ' + si(@Space.Power:repair.w, 'W') + '   battery charge ' + si(@Space.Power:battery_charge.w, 'W')"),
        N("bar", id="draw", props={"label": "Components draw"}, bind={"value": "coalesce(@Space.Power:components.pct, 0)", "max": "100"}),
        box([btn(T["main100"], "eng.main", {"value": "100%"}), btn(T["aux100"], "eng.aux", {"value": "100%"})], "row"),
    ], id="power", weight=1)
    cols = [left, mid, right, pw]
    if c.get("flip"): cols = cols[::-1]
    return {"title": T["operations"], "console": "operations", "suggest_theme": c["theme"],
            "root": box([head(T["operations"].upper()), box(cols, "row", weight=1), textport(160)])}

# ----------------------------------------------------------------------------------------------- power
def power(c, pid):
    T = c["t"]
    def setb(txt, val): return btn(txt, "power.set", {"target": "=" + GNAME, "value": val}, show_if="has($ui.group)")
    left = box([
        N("group-picker", id="groups", bind={"groups": "@Space.Power:groups", "selected": "$ui.group"}, on={"select": {"set": "ui.group", "to": "=$value"}}, layout={"weight": 1}),
        N("bar-list", id="alloc", props={"label": "Group allocation"}, bind={"rows": "@Space.Power:groups"}, layout={"weight": 1}),
        lab(bind="'Main ' + si(@Space.Power:pools.main_w,'W') + '   Aux ' + si(@Space.Power:pools.aux_w,'W') + '   Battery ' + si(@Space.Power:pools.battery_w,'W')"),
        N("bar", props={"label": "Components draw"}, bind={"value": "@Space.Power:components.pct", "max": "100"}),
    ], weight=1)
    right = box([
        lab(bind="'GROUP ' + coalesce(%s, '(pick a group, 1-7)') + (has($ui.group) ? '   ' + get(get(@Space.Power:groups, $ui.group), 'pct') + '%%' : '')" % GNAME, style="section"),
        N("table", id="components", props={"columns": [{"key": "share_pct", "title": "SHARE"}, {"key": "consumption_pct", "title": "USE"}, {"key": "powered_pct", "title": "POWERED"}, {"key": "priority", "title": "PRIO"}]},
          bind={"rows": "get(get(@Space.Power.Group:groups, $ui.group), 'components')"}, layout={"weight": 1}),
        box([setb("0%", "0%"), setb("25%", "25%"), setb("50%", "50%"), setb("75%", "75%"), setb("100%", "100%"), setb("MAX", "max"), setb("OFF", "off")], "row"),
        N("slider", id="set", props={"min": 0, "max": 100, "step": 5, "label": "Set group"}, bind={"value": "coalesce(get(get(@Space.Power:groups, $ui.group), 'pct'), 0)"},
          on={"change": {"cmd": "power.set", "args": {"target": "=" + GNAME, "value": "=fmt($value, 0) + '%'"}}}, show_if="has($ui.group)"),
        N("table", id="gens", props={"columns": [{"key": "kind", "title": "GENERATOR"}, {"key": "setting_pct", "title": "SET"}, {"key": "output_w", "title": "OUTPUT W"}, {"key": "status", "title": "STATUS"}]},
          bind={"rows": "@Space.Power:generators"}, layout={"size": 70}),
        box([btn(T["main100"], "eng.main", {"value": "100%"}), btn("MAIN OFF", "eng.main", {"value": "off"}), btn(T["aux100"], "eng.aux", {"value": "100%"}), btn("AUX OFF", "eng.aux", {"value": "off"})], "row"),
    ], weight=2)
    cols = [left, right]
    if c.get("flip"): cols = cols[::-1]
    return {"title": T["power"], "console": "operations", "suggest_theme": c["theme"],
            "root": box([head(T["power"].upper(), " + '   ' + si(@Space.Power:pools.total_w, 'W') + ' total'"), box(cols, "row", weight=1), textport(140)])}

# ----------------------------------------------------------------------------------------------- damage
def damage(c, pid):
    T = c["t"]
    teams = [btn("TEAM %d" % i, acts={"set": "ui.team", "to": i}, show_if="has(@Space.Damage.Teams:teams.%d)" % i,
                 bind_tone="$ui.team == %d ? 'ok' : 'accent'" % i) for i in range(1, 7)]
    left = box([
        sect(T["teams"]),
        N("team-assigner", id="teams", bind={"teams": "@Space.Damage.Teams:teams", "systems": "@Space.Damage.Teams:assignable"},
          on={"assign": {"cmd": "dmg.assign", "args": {"team": "=$value.team", "system": "=$value.system"}}}, layout={"weight": 1}, fallback=["table"]),
        lab(bind="'Selected team: ' + coalesce($ui.team, 'none (pick one, then click a system on the diagram)')"),
        box(teams, "row", gap=4),
    ], weight=1)
    schem = N("schematic", id="ship", props={"sprite": c["flagship_sprite"], "view": "top"}, bind={"sprite": sprite_expr(c["classes"], c["flagship_sprite"])},
              on={"click": {"cmd": "dmg.assign", "args": {"team": "=$ui.team", "system": "=$value"}}}, layout={"weight": 2}, fallback=["bar-list"], label="Ship damage schematic")
    right = box([N("bar", id="hull_bar", props={"label": "Hull", "tone": "ok"}, bind={"value": "@Space.Damage.Stat:hull.cur", "max": "@Space.Damage.Stat:hull.max"}),
                 N("bar-list", id="stat", props={"label": T["stats"]}, bind={"rows": "@Space.Damage.Stat:systems"}, layout={"weight": 1})], weight=1)
    cols = [left, box([schem], weight=2), right]
    if c.get("flip"): cols = cols[::-1]
    return {"title": T["damage"], "console": "operations", "suggest_theme": c["theme"],
            "root": box([head(T["damage"].upper(), " + '   hull ' + fmt(@Space.Damage.Stat:hull.cur, 0) + ' / ' + fmt(@Space.Damage.Stat:hull.max, 0)"),
                         box(cols, "row", weight=1),
                         N("graph", id="hull", props={"label": "Hull integrity %", "samples": 120, "min": 0, "max": 100}, bind={"value": "pct(@Space.Damage.Stat:hull.cur, @Space.Damage.Stat:hull.max)"}, layout={"size": 50}),
                         textport(130)])}

# ----------------------------------------------------------------------------------------------- sensors
def scan_panel(weight=2):
    """the panel beside the viewscreen shows the document of the selected scan mode ($ui.scan_mode, default srs)"""
    mode = "coalesce($ui.scan_mode, 'srs')"
    def fields(m): return N("list", id="scan_" + m, props={"columns": [{"key": "key", "title": "FIELD"}, {"key": "value", "title": "VALUE"}]},
                            bind={"rows": "get(get(@Space.Scan.Report:%s, $ui.cid), 'fields')" % m}, layout={"weight": 1}, show_if="%s == '%s'" % (mode, m))
    return box([
        lab(bind="'SCAN  -  ' + upper(%s)" % mode),
        N("table", id="scan_srs", props={"columns": [{"key": "cid", "title": "CID"}, {"key": "name", "title": "NAME"}, {"key": "bearing", "title": "BRG"}, {"key": "distance_text", "title": "DIST"}], "selectable": True},
          bind={"rows": "@Space.Contacts:contacts"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}, show_if="%s == 'srs'" % mode),
        N("table", id="scan_lrs", props={"columns": [{"key": "lrid", "title": "#"}, {"key": "signature", "title": "SIGNATURE"}, {"key": "bearing", "title": "BRG"}, {"key": "distance_text", "title": "DIST"}]},
          bind={"rows": "@Space.Longrange:contacts"}, layout={"weight": 1}, show_if="%s == 'lrs'" % mode),
        fields("passive"), fields("internal"), fields("dock"),
    ], weight=weight, id="scan_panel")

def scan_tabs():
    """SRS / LRS / PASSIVE / INTERNAL / DOCKSCAN as mode tabs: set $ui.scan_mode and send the scan verb with text none"""
    def tab(m, label, cmd, needs_cid):
        click = {"cmd": cmd, "text": "none"}
        if needs_cid: click["args"] = {"cid": "=$ui.cid"}
        n = {"widget": "button", "id": "tab_" + m, "props": {"text": label, "tone": "accent"}, "on": {"click": [{"set": "ui.scan_mode", "to": m}, click]}}
        if needs_cid: n["bind"] = {"enabled": "$ui.cid != null"}
        return n
    return box([tab("srs", "SRS", "scan.srs", False), tab("lrs", "LRS", "scan.lrs", False), tab("passive", "PASSIVE", "scan.passive", True),
                tab("internal", "INTERNAL", "scan.internal", True), tab("dock", "DOCKSCAN", "scan.dock", True)], "row", size=34)

def sensors(c, pid):
    T = c["t"]
    top = box([
        N("viewscreen", id="view", props={"scene": "main"}, bind={"contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"}, layout={"weight": 2}),
        N("radar", id="radar", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}, fallback=["contact-picker", "table"]),
        scan_panel(2),
    ], "row", weight=1)
    return {"title": T["sensors"], "console": "science", "suggest_theme": c["theme"],
            "root": box([head(T["sensors"].upper()), top, scan_tabs(),
                         lab(bind="'Last report: ' + coalesce(@Space.Scan.Report:kind, 'none') + (has(@Space.Scan.Report:cid) ? ' on contact ' + @Space.Scan.Report:cid : '')"),
                         textport(130)])}

# ----------------------------------------------------------------------------------------------- tactical
def tactical(c, pid):
    T = c["t"]
    tubes = [btn("%s %d" % (T["torp_short"], i), "weapon.torpedo", {"tube": i}, tone="alert", show_if="has(@Space.Weapons:tubes.%d)" % i) for i in range(1, 5)]
    right = box([
        N("bar", id="hull_bar", props={"label": "Hull", "tone": "ok"}, bind={"value": "@Space.Ship.Status:hull.cur", "max": "@Space.Ship.Status:hull.max"}),
        sect(T["weapons"]),
        N("table", id="mounts", props={"columns": [{"key": "type", "title": "TYPE"}, {"key": "state", "title": "STATE"}, {"key": "charge_pct", "title": "CHARGE %"}, {"key": "arc", "title": "ARC"}], "selectable": True},
          bind={"rows": "@Space.Weapons:mounts"}, on={"select": {"set": "ui.mount", "to": "=$value"}}, layout={"weight": 1}),
        N("table", id="tubes", props={"columns": [{"key": "state", "title": "TUBE"}, {"key": "loaded", "title": "LOADED"}]}, bind={"rows": "@Space.Weapons:tubes"}, layout={"size": 60}),
        N("bar-list", id="shields", props={"label": T["shields"]}, bind={"rows": "@Space.Shields:facings"}, layout={"weight": 1}),
        lab(bind="'Target: ' + (has(@Space.Weapons:target) ? @Space.Weapons:target.cid : 'none') + '   Mount: ' + coalesce($ui.mount, 'all')"),
        box([btn("LOCK", "target.lock", {"cid": "=$ui.cid"}), btn(T["fire"], "weapon.fire", {"mount": "=coalesce($ui.mount, 'all')"}, tone="alert"), *tubes], "row"),
    ], weight=1)
    scope = N("scope", id="scope", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}, fallback=["radar", "contact-picker"])
    cols = [scope, right]
    if c.get("flip"): cols = cols[::-1]
    return {"title": T["tactical"], "console": "tactical", "suggest_theme": c["theme"],
            "root": box([head(T["tactical"].upper(), " + '   ' + upper(@Space.Ship.Status:alert) + ' ALERT'"), box(cols, "row", weight=1), textport(140)])}

# ----------------------------------------------------------------------------------------------- helm
def helm(c, pid):
    T = c["t"]
    info = box([
        N("gauge", id="warp", props={"label": "Warp factor"}, bind={"value": "coalesce(@Space.Nav:warp.factor, 0)", "max": "coalesce(@Space.Nav:warp.max, 9)"}),
        lab(bind="'Speed ' + fmt(@Space.Nav:speed_mps, 1) + ' m/s'"),
        lab(bind="'Bearing ' + fmt(@Space.Nav:bearing.az, 0) + '  mark ' + fmt(@Space.Nav:bearing.mark, 0)"),
        lab(bind="'Heading ' + fmt(@Space.Nav:heading.az, 0) + '  roll ' + fmt(@Space.Nav:heading.roll, 1)"),
        lab(bind="'Quadrant ' + coalesce(@Space.Nav:position.quadrant, '-')"),
        N("bar-list", id="fuel", props={"label": "Fuel"}, bind={"rows": "@Space.Fuel:tanks"}, layout={"weight": 1}),
    ], weight=1)
    stick = N("joystick", id="stick", props={"label": T["helm_label"]},
              bind={"bearing": "@Space.Nav:bearing", "warp": "@Space.Nav:warp", "speed_mps": "@Space.Nav:speed_mps", "contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"},
              on={"change": {"cmd": "helm.stick", "args": {"yaw": "=$value.yaw", "pitch": "=$value.pitch", "throttle": "=$value.throttle"}},
                  "release": {"cmd": "helm.stick", "args": {"yaw": 0, "pitch": 0, "throttle": "=$value.throttle"}},
                  "heading": {"cmd": "helm.heading", "args": {"az": "=$value.az", "mark": "=$value.mark"}},
                  "speed": {"cmd": "helm.speed", "args": {"pct": "=$value"}},
                  "warp": {"cmd": "helm.warp", "args": {"factor": "=$value"}},
                  "stop": {"cmd": "helm.stop"},
                  "engage": {"cmd": "nav.engage", "args": {"mode": "=$value"}},
                  "course": {"cmd": "nav.plot_to", "args": {"cid": "=$value"}},
                  "dock": {"cmd": "helm.dock", "args": {"cid": "=$value"}},
                  "undock": {"cmd": "helm.undock"}},
              layout={"weight": 1}, fallback=["helm-controls"], label="Helm controls")
    cols = [N("viewscreen", id="view", props={"scene": "main"}, bind={"contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"}, layout={"weight": 2}), box([stick, info], weight=1), plot_col()]
    if c.get("flip"): cols = cols[::-1]
    return {"title": T["helm"], "console": "navigation", "suggest_theme": c["theme"],
            "root": box([head(T["helm"].upper(), " + '   speed ' + fmt(@Space.Nav:speed_mps, 1) + ' m/s'"), box(cols, "row", weight=1), textport(140)])}

# ----------------------------------------------------------------------------------------------- transporter
# Bound to schemas/states.json#transporter (Space.Transporter) and the transporter.* verbs of the commands catalogue (spec chapter 18).
def transporter(c, pid):
    T = c["t"]
    zmap = "".join("$value == 'pad_%d' ? %d : " % (i, i) for i in range(1, 9)) + "null"
    platform = N("schematic", id="platform", props={"sprite": "transporter-pad", "view": "top"}, on={"click": {"set": "ui.pad", "to": "=" + zmap}},
                 layout={"weight": 1}, fallback=["table"], label="Transporter platform")
    diagram = N("pad-diagram", id="pads", bind={"pads": "@Space.Transporter:pads", "selected": "$ui.pad", "progress": "coalesce(@Space.Transporter:progress.pct, 0)"},
                on={"select": {"set": "ui.pad", "to": "=$value"}}, layout={"weight": 1}, fallback=["table"], label="Pads and occupants")
    left = box([sect(T["pads"]), box([platform, diagram], "row", weight=1),
                lab(bind="'Selected pad: ' + coalesce($ui.pad, 'none') + '   Team: ' + coalesce($ui.team, 'none')"),
                box([btn("ASSIGN PAD", "transporter.assign", {"pad": "=$ui.pad", "team": "=$ui.team"}, show_if="has($ui.pad) && has($ui.team)"),
                     btn("CLEAR PAD", "transporter.assign", {"pad": "=$ui.pad"}, show_if="has($ui.pad)", tone="warn")], "row")], weight=3)
    tune = box([
        sect(T["tune"]),
        N("slider", id="power", props={"min": 0, "max": 100, "step": 1, "label": "Power allocation %"}, bind={"value": "coalesce(@Space.Transporter:tune.power_pct, 50)"},
          on={"change": {"cmd": "transporter.tune", "args": {"param": "power", "value": "=$value"}}}),
        N("slider", id="pattern", props={"min": 0, "max": 100, "step": 1, "label": "Pattern integrity bias %"}, bind={"value": "coalesce(@Space.Transporter:tune.pattern_pct, 50)"},
          on={"change": {"cmd": "transporter.tune", "args": {"param": "pattern", "value": "=$value"}}}),
        N("bar", id="draw", props={"label": "Power draw"}, bind={"value": "coalesce(@Space.Transporter:power.draw_w, 0)", "max": "coalesce(@Space.Transporter:power.available_w, 1)",
                                                                 "text": "coalesce(@Space.Transporter:power.allocated_pct, 0) + '% allocated'"}),
        N("gauge", id="lock", bind={"value": "coalesce(@Space.Transporter:lock.quality, 0) * 100", "max": "100", "label": "'%s: ' + upper(coalesce(@Space.Transporter:lock.state, 'none'))" % T["lock"]}),
        N("bar", id="buffer", props={"label": "Pattern buffer"}, bind={"value": "coalesce(@Space.Transporter:buffer.level, 0) * 100", "max": "100"}),
        N("bar", id="integrity", props={"label": T["pattern"], "tone": "ok"}, bind={"value": "coalesce(@Space.Transporter:buffer.integrity, 0) * 100", "max": "100"}),
    ], weight=2)
    cols = [left, tune]
    if c.get("flip"): cols = cols[::-1]
    dest = N("table", id="dest", props={"columns": [{"key": "name", "title": "DESTINATION"}, {"key": "distance_m", "title": "DIST m"}, {"key": "status", "title": "STATUS"},
                                                     {"key": "reasons", "title": "BLOCKED BY"}, {"key": "lock_quality", "title": "LOCK"}], "selectable": True},
             bind={"rows": "@Space.Transporter:destinations"}, on={"select": [{"set": "ui.cid", "to": "=$value"}, {"cmd": "transporter.select", "args": {"cid": "=$value"}}]}, layout={"weight": 1})
    away = box([sect("AWAY TEAMS"),
                N("table", id="teams", props={"columns": [{"key": "name", "title": "TEAM"}, {"key": "members", "title": "N"}, {"key": "state", "title": "STATE"}], "selectable": True},
                  bind={"rows": "@Crew.Away:teams"}, on={"select": {"set": "ui.team", "to": "=$value"}}, layout={"weight": 1}),
                btn("RECALL TEAM", "transporter.recall", {"team": "=$ui.team"}, tone="alert", show_if="has($ui.team)")], weight=1)
    mid = box([box([sect(T["destinations"]), dest], weight=3), away], "row", size=150)
    prog = N("bar", id="progress", props={"label": T["progress"], "tone": "accent"},
             bind={"value": "coalesce(@Space.Transporter:progress.pct, 0)", "max": "100",
                   "text": "upper(coalesce(@Space.Transporter:progress.phase, 'idle')) + (@Space.Transporter:progress.eta_s > 0 ? '  eta ' + fmt(@Space.Transporter:progress.eta_s, 0) + ' s' : '')"}, layout={"size": 30})
    def go(txt, d, tone): return N("button", props={"text": "%s %s" % (T["energize"], txt), "tone": tone, "hold_ms": 1500},
                                   on={"click": [{"sound": "transporter_energize"}, {"cmd": "transporter.energize", "args": {"direction": d}}]})
    bottom = box([go("DOWN", "down", "alert"), go("UP", "up", "warn"), go("SWAP", "swap", "warn"), btn("LOCK", "transporter.lock"),
                  btn("ABORT", tone="alert", acts=[{"sound": "transporter_abort"}, {"cmd": "transporter.abort"}])], "row", size=44)
    return {"title": T["transporter"], "console": "operations", "suggest_theme": c["theme"],
            "root": box([head(T["transporter"].upper(), " + '   ' + upper(coalesce(@Space.Transporter:state, 'offline')) + '   range ' + si(coalesce(@Space.Transporter:range_m, 0), 'm') + (@Space.Transporter:cooldown_s > 0 ? '   cooldown ' + fmt(@Space.Transporter:cooldown_s, 0) + ' s' : '')"),
                         box(cols, "row", weight=1), mid, prog, bottom, textport(110)])}

def plot_col(weight=1, picker=True):
    """the navigator's picture of what is out there: the radar and the contact list, both bound to Space.Contacts; selecting sets $ui.cid"""
    return box([
        N("radar", id="radar", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 2}, fallback=["contact-picker", "table"]),
    ] + ([N("contact-picker", id="picker", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 2})] if picker else []), id="plot", weight=weight)

def orders_board(size=110):
    """the orders / requests board of the role screens (as in fspace-crew), with the ship log beside it"""
    return box([
        box([lab("ORDERS AND REQUESTS", style="section"),
             N("table", id="orders", props={"columns": [{"key": "id", "title": "#"}, {"key": "priority", "title": "PRI"}, {"key": "from", "title": "FROM"}, {"key": "text", "title": "TEXT"}, {"key": "state", "title": "STATE"}], "selectable": True},
               bind={"rows": "@Ship.Orders:orders"}, on={"select": {"set": "ui.order", "to": "=$value"}}, layout={"weight": 1}),
             box([btn("ACK", "order.ack", {"id": "=$ui.order"}), btn("DONE", "order.done", {"id": "=$ui.order"}), btn("REJECT", "order.reject", {"id": "=$ui.order"}, tone="alert"),
                  btn("ACCEPT", "request.accept", {"id": "=$ui.order"}), btn("DENY", "request.deny", {"id": "=$ui.order"}, tone="alert")], "row")], weight=2),
        N("log", id="log", bind={"rows": "@Ship.Log:entries"}, layout={"weight": 1}),
    ], "row", size=size)

BUILDERS = dict(operations=operations, power=power, damage=damage, sensors=sensors, tactical=tactical, helm=helm, transporter=transporter)
