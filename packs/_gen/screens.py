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
    cols = [left, mid, right]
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
def sensors(c, pid):
    T = c["t"]
    top = box([
        N("viewscreen", id="view", props={"scene": "main"}, bind={"contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"}, layout={"weight": 2}),
        N("radar", id="radar", bind={"contacts": "@Space.Contacts:contacts", "selected": "$ui.cid"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"weight": 1}, fallback=["contact-picker", "table"]),
    ], "row", weight=1)
    if c.get("flip"): top["children"] = top["children"][::-1]
    return {"title": T["sensors"], "console": "science", "suggest_theme": c["theme"],
            "root": box([head(T["sensors"].upper()), top,
                         box([btn("SRS", "scan.srs"), btn("LRS", "scan.lrs"), btn("PASSIVE", "scan.passive", {"cid": "=$ui.cid"}),
                              btn("INTERNAL", "scan.internal", {"cid": "=$ui.cid"}), btn("DOCKSCAN", "scan.dock", {"cid": "=$ui.cid"})], "row"),
                         lab(bind="'Last report: ' + coalesce(@Space.Scan.Report:kind, 'none') + (has(@Space.Scan.Report:cid) ? ' on contact ' + @Space.Scan.Report:cid : '')"),
                         N("table", id="list", props={"columns": [{"key": "cid", "title": "CID"}, {"key": "name", "title": "NAME"}, {"key": "type", "title": "TYPE"}, {"key": "bearing", "title": "BRG"}, {"key": "distance_text", "title": "DIST"}, {"key": "iff", "title": "IFF"}], "selectable": True},
                           bind={"rows": "@Space.Contacts:contacts"}, on={"select": {"set": "ui.cid", "to": "=$value"}}, layout={"size": 120}),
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
    stick = N("joystick", id="stick", props={"label": T["helm_label"]}, on={"change": {"cmd": "helm.stick", "args": {"yaw": "=$value.yaw", "pitch": "=$value.pitch", "throttle": "=$value.throttle"}},
                                                                            "release": {"cmd": "helm.stick", "args": {"yaw": 0, "pitch": 0, "throttle": "=$value.throttle"}}}, layout={"weight": 1})
    cols = [N("viewscreen", id="view", props={"scene": "main"}, bind={"contacts": "@Space.Contacts:contacts", "heading": "@Space.Nav:heading"}, layout={"weight": 2}), box([stick, info], weight=1)]
    if c.get("flip"): cols = cols[::-1]
    return {"title": T["helm"], "console": "navigation", "suggest_theme": c["theme"],
            "root": box([head(T["helm"].upper(), " + '   speed ' + fmt(@Space.Nav:speed_mps, 1) + ' m/s'"), box(cols, "row", weight=1), textport(140)])}

# ----------------------------------------------------------------------------------------------- transporter
# PROVISIONAL contract (spec chapters 3/5/18 had not landed when this was written; adjust when they do):
#   Space.Transporter: {state:'idle|locking|energizing|aborted', progress_pct, power_pct, pattern_pct, lock:{quality_pct, dest}|null,
#                       pads:{"1".."6":{occupant|null, kind:'person|cargo', state}}, destinations:{id:{name, distance_m, distance_text, status:'ready|blocked', reason}}}
#   commands: transporter.lock {dest}, transporter.power {value 0..100}, transporter.energize {dest, pads}, transporter.abort, transporter.recall
def transporter(c, pid):
    T = c["t"]
    pad_view = N("schematic", id="pads", props={"sprite": "transporter-pad", "view": "top"}, on={"click": {"set": "ui.pad", "to": "=$value"}}, layout={"weight": 3}, fallback=["table"], label="Transporter pad diagram")
    occupants = N("table", id="occupants", props={"columns": [{"key": "occupant", "title": "OCCUPANT"}, {"key": "kind", "title": "KIND"}, {"key": "state", "title": "STATE"}], "selectable": True},
                  bind={"rows": "@Space.Transporter:pads"}, on={"select": {"set": "ui.pad", "to": "='pad_' + $value"}}, layout={"weight": 2})
    left = box([sect(T["pads"]), pad_view, occupants], weight=3)
    dest = N("table", id="dests", props={"columns": [{"key": "name", "title": "DESTINATION"}, {"key": "distance_text", "title": "RANGE"}, {"key": "status", "title": "STATUS"}, {"key": "reason", "title": "REASON"}], "selectable": True},
             bind={"rows": "@Space.Transporter:destinations"},
             on={"select": [{"set": "ui.dest", "to": "=$value"}, {"cmd": "transporter.lock", "args": {"dest": "=$value"}}]}, layout={"weight": 1})
    ctrl = box([
        sect(T["destinations"]), dest,
        lab(bind="'Selected: ' + coalesce($ui.dest, 'none') + '   Pad: ' + coalesce($ui.pad, 'all')"),
        N("gauge", id="lock", props={"label": T["lock"]}, bind={"value": "coalesce(@Space.Transporter:lock.quality_pct, 0)", "max": "100"}),
        N("slider", id="power", props={"min": 0, "max": 100, "step": 5, "label": "Transporter power"}, bind={"value": "coalesce(@Space.Transporter:power_pct, 0)"},
          on={"change": {"cmd": "transporter.power", "args": {"value": "=fmt($value, 0)"}}}),
        N("bar", id="pattern", props={"label": T["pattern"], "tone": "ok"}, bind={"value": "coalesce(@Space.Transporter:pattern_pct, 0)", "max": "100"}),
    ], weight=2)
    cols = [left, ctrl]
    if c.get("flip"): cols = cols[::-1]
    bottom = box([
        btn(T["energize"], acts=[{"sound": "transporter_energize"}, {"cmd": "transporter.energize", "args": {"dest": "=$ui.dest", "pads": "=coalesce($ui.pad, 'all')"}}], tone="alert"),
        btn("ABORT", acts=[{"sound": "transporter_abort"}, {"cmd": "transporter.abort"}], tone="warn"),
        btn("RECALL", acts=[{"sound": "transporter_energize"}, {"cmd": "transporter.recall"}], tone="accent"),
    ], "row", size=44)
    prog = N("bar", id="progress", props={"label": T["progress"], "tone": "accent"}, bind={"value": "coalesce(@Space.Transporter:progress_pct, 0)", "max": "100", "text": "upper(coalesce(@Space.Transporter:state, 'idle'))"}, layout={"size": 30})
    return {"title": T["transporter"], "console": "operations", "suggest_theme": c["theme"],
            "root": box([head(T["transporter"].upper(), " + '   ' + upper(coalesce(@Space.Transporter:state, 'idle'))"), box(cols, "row", weight=1), prog, bottom, textport(120)])}

BUILDERS = dict(operations=operations, power=power, damage=damage, sensors=sensors, tactical=tactical, helm=helm, transporter=transporter)
