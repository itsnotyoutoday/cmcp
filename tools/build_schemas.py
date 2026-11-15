#!/usr/bin/env python3
"""Generate schemas/*.json from the compact definitions below.

    python3 tools/build_schemas.py

The generated files are committed; this script is the source of truth for them. All schemas use
JSON Schema draft 2020-12 and leave additionalProperties open: receivers MUST ignore unknown keys
(spec/11-evolution.md), so schemas describe what is required and typed, not what is forbidden.
"""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import crew_game as G  # noqa: E402

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
OUT = os.path.join(ROOT, "schemas")
BASE = "https://schemas.cmcp.invalid/"
DRAFT = "https://json-schema.org/draft/2020-12/schema"


def c(name):  # $ref into common.json
    return {"$ref": BASE + "common.json#/$defs/" + name}


def obj(props, req=(), desc=None, extra=None):
    s = {"type": "object", "properties": props}
    if req:
        s["required"] = list(req)
    if desc:
        s["description"] = desc
    if extra:
        s.update(extra)
    return s


def arr(items, **kw):
    s = {"type": "array", "items": items}
    s.update(kw)
    return s


def mp(values, key_pattern=None):
    s = {"type": "object", "additionalProperties": values}
    if key_pattern:
        s["propertyNames"] = {"pattern": key_pattern}
    return s


def enum(*vals):
    return {"enum": list(vals)}


S = {"type": "string"}
I = {"type": "integer"}
N = {"type": "number"}
B = {"type": "boolean"}
NULLABLE = lambda s: {"anyOf": [s, {"type": "null"}]}


def schema(name, body, title, pkg=None, direction=None, plane=None):
    body = dict(body)
    out = {"$schema": DRAFT, "$id": BASE + name + ".json", "title": title}
    out.update(body)
    return out


files = {}
index = {"format": 1, "base": BASE, "packages": {}, "documents": {}}


def add(name, body, title, pkg=None, direction=None, plane=None, gate=None, consoles=None):
    files[name + ".json"] = schema(name, body, title)
    if pkg:
        index["packages"][pkg] = {"schema": name + ".json", "direction": direction, "plane": plane}
        if consoles is not None:
            index["packages"][pkg]["consoles"] = consoles


# ----------------------------------------------------------------------------- common

common_defs = {
    "pkgname": {"type": "string", "pattern": r"^[A-Z][a-z0-9]*(\.[A-Z][a-z0-9]*)*$", "maxLength": 64},
    "semver": {"type": "string", "pattern": r"^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$"},
    "sha256": {"type": "string", "pattern": r"^[0-9a-f]{64}$"},
    "base64": {"type": "string", "pattern": r"^[A-Za-z0-9+/]*={0,2}$"},
    "id": {"type": "string", "pattern": r"^[A-Za-z0-9_.-]{1,64}$"},
    "ident": {"type": "string", "pattern": r"^[a-z][a-z0-9_]{0,31}$"},
    "intid": {"type": "integer", "minimum": 1},
    "seq": {"type": "integer", "minimum": 1},
    "pct": {"type": "number", "minimum": 0, "maximum": 100},
    "unit": {"type": "number", "minimum": 0, "maximum": 1},
    "watts": {"type": "number", "minimum": 0},
    "ts": {"type": "integer", "minimum": 0, "description": "milliseconds since the Unix epoch"},
    "color": {"type": "string", "pattern": r"^(#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?|@[a-z][a-z0-9_.]*)$",
              "description": "#rrggbb[aa] or @token (a theme token name)"},
    "bearing": obj({"az": {"type": "number", "minimum": 0, "maximum": 360}, "mark": {"type": "number", "minimum": -90, "maximum": 90}}, ["az", "mark"],
                   "Azimuth and elevation (mark) in degrees, as the game prints them: 333+22 is az 333, mark +22"),
    "cmdname": {"type": "string", "pattern": r"^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$", "maxLength": 48},
    "console_id": {"type": "string", "pattern": r"^[a-z][a-z0-9_]{0,31}$"},
    "perm_token": {"type": "string", "pattern": r"^(\*|[a-z][a-z0-9_]{0,31}|(room|away|event|dock):(\*|[a-z][a-z0-9_]{0,31}))$",
                   "description": "who may use a verb: '*' any manned console, a console id, or 'room:<id>' / 'away:<id|*>' / 'event:<id>' / 'dock:<id>' for a context"},
    "screen_id": {"type": "string", "pattern": r"^([a-z][a-z0-9_-]{0,31}/)?[a-z][a-z0-9_.-]{0,47}$",
                  "description": "std.<name> for a built-in screen, or <packid>/<screen> for a pack screen"},
    "errcode": enum("bad_request", "unknown_cmd", "not_available", "bad_args", "not_permitted", "not_ready", "rate_limited",
                    "too_large", "no_such_package", "not_subscribable", "too_many_subs", "busy", "conflict", "not_connected",
                    "unsupported_version", "not_found", "ship_on_ai", "console_taken", "stale_ship", "internal"),
    "widgetmap": mp({"type": "integer", "minimum": 1}, r"^[a-z][a-z0-9-]{0,31}$"),
    "argspec": obj({
        "type": enum("int", "number", "string", "bool", "enum", "cid", "list", "pos", "id", "text"),
        "min": N, "max": N, "maxlen": {"type": "integer", "minimum": 1}, "values": arr(S, minItems=1),
        "pattern": S, "required": {"type": "boolean", "default": True}, "doc": S,
        "items": {"$ref": "#/$defs/argspec"}, "maxitems": {"type": "integer", "minimum": 1, "maximum": 32}}, ["type"]),
    "commandspec": obj({
        "name": {"$ref": "#/$defs/cmdname"},
        "consoles": arr({"$ref": "#/$defs/perm_token"}),
        "mutating": B,
        "class": enum("action", "continuous"),
        "text": {"type": "string", "description": "the equivalent typed command with {arg} placeholders; shown to the player"},
        "text_alt": arr(S, description="other typed forms of the same verb"),
        "result_doc": obj({"pkg": {"$ref": "#/$defs/pkgname"}, "mode": S, "kind": S, "key": {"enum": ["cid"]}}, ["pkg"],
                          desc="a READ-ONLY verb's result delivered as a data document in this package (mode/kind say which; key: the documents are keyed by contact id); with Cobra.Cmd text none the server sends only the document, not the typed text"),
        "args": mp({"$ref": "#/$defs/argspec"}),
        "rate_per_s": {"type": "number", "exclusiveMinimum": 0},
        "status": enum("live-verified", "designed", "component-model", "proposed"),
        "doc": S}, ["name", "consoles", "mutating", "text", "args"]),
    "subspec": obj({"pkg": {"$ref": "#/$defs/pkgname"}, "rate_ms": {"type": "integer", "minimum": 100, "maximum": 60000},
                    "args": {"type": "object"}}, ["pkg"]),
    "signature": obj({"alg": enum("ed25519"), "key": {"$ref": "#/$defs/base64"}, "sig": {"$ref": "#/$defs/base64"}}, ["alg", "key", "sig"]),
    "rendition": obj({"sha256": {"$ref": "#/$defs/sha256"}, "size": {"type": "integer", "minimum": 1},
                      "inline": B, "url": {"type": "string", "format": "uri"}, "sig": {"$ref": "#/$defs/signature"}}, ["sha256", "size"],
                     desc="one class-specific file of a theme: a valid, self-contained theme pack of that class, hashed and cached on its own"),
    "packref": obj({
        "id": {"$ref": "#/$defs/id"}, "kind": enum("layout", "sounds", "art", "theme"), "version": {"$ref": "#/$defs/semver"},
        "sha256": {"$ref": "#/$defs/sha256"}, "size": {"type": "integer", "minimum": 1},
        "inline": B, "url": {"type": "string", "format": "uri"}, "sig": {"$ref": "#/$defs/signature"},
        "renditions": obj({"gpu": {"$ref": "#/$defs/rendition"}, "cell": {"$ref": "#/$defs/rendition"}},
                          desc="kind theme only (19.1): the client fetches only the rendition for its Hello.render.kind; sha256/size then describe the optional combined file"),
        "needs": obj({"proto": I})}, ["id", "kind", "version"],
        extra={"anyOf": [{"required": ["sha256", "size"]}, {"required": ["renditions"]}],
               "minProperties": 3}),
    "value": {"oneOf": [N, obj({
        "param": {"$ref": "#/$defs/ident"},
        "map": arr(arr(N, minItems=2, maxItems=2), minItems=2, maxItems=16),
        "default": N}, ["param", "map"])],
        "description": "A number, or a number computed from an event parameter by a piecewise-linear map (clamped at the ends)"},
}
files["common.json"] = {"$schema": DRAFT, "$id": BASE + "common.json", "title": "CMCP common definitions", "$defs": common_defs}
# the defs reference each other with local pointers: make them resolve inside common.json (they already do)

# ----------------------------------------------------------------------------- control plane

add("cobra.server", obj({
    "proto": arr(I, minItems=1), "server": S, "game": S, "build": S,
    "max": {"type": "integer", "minimum": 4096, "maximum": 1048576, "description": "largest GMCP body in bytes the server accepts from the client"}},
    ["proto", "server", "max"]), "Cobra.Server: the server offers CMCP", "Cobra.Server", "s2c", "control")

add("cobra.hello", obj({
    "proto": I,
    "client": obj({"name": S, "version": S, "kind": enum("gui", "tty", "squatter", "headless")}, ["name", "version", "kind"]),
    "max": {"type": "integer", "minimum": 4096, "maximum": 1048576, "description": "largest GMCP body in bytes the client accepts from the server"},
    "render": obj({"kind": enum("cell", "gpu"), "fps": I}, ["kind"],
                  "The two renderer classes: 'cell' = a terminal of 24-bit-colour UTF-8 cells (gtf), 'gpu' = a WebGL surface (SquatClient). Absent = no renderer (a squatter without peers)."),
    "input": obj({"mouse": {"type": "boolean", "description": "true ONLY when the client has enabled pointer reporting and verified that events arrive"}, "keyboard": {"const": True, "description": "always true"},
                  "gamepad": B, "touch": B, "drag_drop": B},
                 desc="input devices, for presentation hints only (spec/06.12); a squatter sends the union of its peers"),
    "context": {"type": "boolean", "description": "true: the client implements the context stack (Cobra.Context, spec/03.3). Without it the server sends only Cobra.Console."},
    "widgets": mp({"type": "integer", "minimum": 1}, r"^[a-z][a-z0-9-]{0,31}$"),
    "themes": arr(S), "theme": S,
    "audio": obj({"play": B, "formats": arr(enum("ogg", "wav")), "recipes": B, "voices": I}, ["play"]),
    "packs": obj({"formats": arr(I), "inline": B, "https": B,
                  "cache": arr(obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["id", "version", "sha256"]))}),
    "voice": obj({"mode": enum("none", "p2p", "sfu"), "mic": enum("unknown", "denied", "granted", "unavailable"),
                  "relay": enum("always", "on-demand", "never")}, ["mode"],
                 "RESERVED for a future edition (spec/17): voice capability. v1 servers ignore it; absent means none."),
    "peers": arr(obj({"id": S, "kind": S, "role": enum("viewer", "operator", "admin"), "widgets": c("widgetmap")}),
                 description="squatter only: the attached UI clients")},
    ["proto", "client"]), "Cobra.Hello: the client chooses a version and states what it can do", "Cobra.Hello", "c2s", "control")

add("cobra.welcome", obj({
    "proto": I, "session": c("id"),
    "server": obj({"name": S, "build": S}),
    "ship": obj({"id": S, "name": S, "class": S}),
    "packages": arr(c("pkgname"), description="data and event packages the server can send"),
    "commands": arr(c("commandspec")),
    "commands_parts": {"type": "integer", "minimum": 1, "maximum": 16,
                       "description": "the catalogue is split over this many messages: this one carries part 1, Cobra.Commands carries 2..n (default 1)"},
    "consoles": arr(obj({"id": c("console_id"), "name": S, "role": c("ident"), "screens": arr(c("screen_id"))}, ["id", "name"])),
    "limits": obj({"max_subs": I, "cmd_rate_per_s": N, "max_msg": I, "max_resync_per_s": N}),
    "assets": obj({"origin": {"type": "string", "pattern": r"^https?://[^/?#]+$",
                              "description": "https:// normally. An http:// origin is accepted by a client only under the developer flag dev_allow_loopback_http and only for a loopback host (spec/08.4)"},
                   "base": {"type": "string", "pattern": r"^/([A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*)?$", "default": "/cmcp/v1",
                            "description": "path prefix of the content-addressed files: <origin><base>/index.json and <origin><base>/blob/<sha256>"}}, ["origin"]),
    "packs": arr(c("packref")), "features": arr(S)},
    ["proto", "session", "packages", "commands"]), "Cobra.Welcome: the server's capabilities and the commands it will accept", "Cobra.Welcome", "s2c", "control")

add("cobra.commands", obj({"part": {"type": "integer", "minimum": 2, "maximum": 16}, "parts": {"type": "integer", "minimum": 2, "maximum": 16},
                           "commands": arr(c("commandspec"))}, ["part", "parts", "commands"]),
    "Cobra.Commands: further parts of the command catalogue (part 1 is in Cobra.Welcome)", "Cobra.Commands", "s2c", "control")
add("cobra.bye", obj({"reason": enum("no_common_version", "client_request", "server_shutdown", "protocol_error", "disabled"), "text": S}, ["reason"]),
    "Cobra.Bye: CMCP ends for this connection", "Cobra.Bye", "both", "control")

add("cobra.error", obj({"code": c("errcode"), "text": S, "ref": S}, ["code"]),
    "Cobra.Error: a message could not be processed (no id to reply to)", "Cobra.Error", "s2c", "control")

SHIPREF = obj({
    "id": {"$ref": BASE + "common.json#/$defs/id", "description": "the ship's id; the sentinel `none` means the player is aboard NO ship (3.1.1)"}, "name": S, "class": S, "empire": c("ident"),
    "epoch": {"type": "integer", "minimum": 1, "description": "increases by one every time the player's ship changes (boarding, reconnect to another ship); data packages carry the epoch they belong to; the `none` ship carries the retired ship's epoch + 1"},
    "ai": {"type": "boolean", "description": "true while the ship is under AI control"},
    "theme": {"type": "string", "description": "the ship's suggested theme; followed by default (the player's setting theme_mode is ship), ignored when the player sets theme_mode fixed"},
    "pack": obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["id", "version", "sha256"],
                "the layout pack for this ship; must also be listed in packs[] or already announced in Cobra.Welcome"),
    "packs": arr(c("packref"), description="pack entries not yet announced (the client may need to fetch them)")},
    ["id", "epoch"])
add("cobra.console", obj({
    "rev": {"type": "integer", "minimum": 1, "description": "increases by one for every Cobra.Console or Cobra.Context the server sends on this connection (one shared counter)"},
    "ship": SHIPREF,
    "console": NULLABLE(obj({"id": c("console_id"), "name": S, "manned_by": S,
                             "ai": {"type": "boolean", "description": "true: the AI crew holds this console; a player may take it with console.man"}}, ["id", "name"])),
    "readonly": {"type": "boolean", "description": "true: show the screen but do not offer commands (ship on AI, console manned by someone else)"},
    "reason": enum("manned", "unmanned", "boarded", "ai_on", "ai_off", "taken", "resume", "pack_changed", "handoff"),
    "screen": c("screen_id"), "title": S, "theme": {"type": "string", "description": "a suggestion; overrides the ship's theme for this console only; followed in theme_mode ship, ignored in fixed"},
    "subscribe": arr(c("subspec"), description="packages the server will push while this console is active (implicit subscription)"),
    "commands": arr(c("cmdname"), description="commands accepted while this console is active")},
    ["rev", "ship", "console"],
    extra={"if": {"properties": {"ship": {"properties": {"id": {"const": "none"}}, "required": ["id"]}}, "required": ["ship"]},
           "then": {"properties": {"ship": {"properties": {"ai": {"const": False}}}, "console": {"type": "null"},
                                   "subscribe": {"maxItems": 0}, "commands": {"maxItems": 0}, "readonly": {"const": False}},
                    "not": {"required": ["screen"]}}}), "Cobra.Console: the active ship or console changed (plane b)", "Cobra.Console", "s2c", "console")

CTXDEF = obj({
    "key": {"type": "string", "pattern": r"^[a-z][a-z0-9_]*(:[A-Za-z0-9_.-]{1,48})?$", "maxLength": 64,
            "description": "identity within the stack: 'console', 'room:transporter', 'away:alpha', 'event:boarding'"},
    "ctx": {"type": "integer", "minimum": 1, "description": "instance serial, increasing per push on this connection; a pop names the instance it removes"},
    "kind": enum("console", "room", "away", "dock", "event"), "id": c("id"), "name": S,
    "screen": c("screen_id"), "title": S,
    "priority": {"type": "integer", "minimum": 0, "maximum": 200, "description": "default by kind: console 100, event 80, away 60, room 50, dock 40"},
    "subscribe": arr(c("subspec")), "commands": arr(c("cmdname")), "readonly": B, "manned_by": S,
    "ambient": {"type": "boolean", "default": True, "description": "false: the client does not show the ship-wide alert ambience (6.17) on this context's screen (for example an away scene on a planet where the ship's alert is not relevant)"},
    "ttl_s": {"type": "number", "exclusiveMinimum": 0, "maximum": 86400, "description": "the client removes this context by itself after this many seconds"},
    "theme": S}, ["key", "ctx", "kind", "id", "screen"])
add("cobra.context", obj({
    "rev": {"type": "integer", "minimum": 1},
    "ship": obj({"id": c("id"), "epoch": {"type": "integer", "minimum": 1}}, ["id", "epoch"]),
    "op": enum("push", "pop", "clear", "set"),
    "reason": enum("entered", "left", "manned", "unmanned", "resume", "event", "expired", "boarded", "docked", "away", "ship_hop", "reset", "closed"),
    "context": CTXDEF,
    "key": {"type": "string", "maxLength": 64}, "ctx": {"type": "integer", "minimum": 1},
    "stack": arr(CTXDEF, maxItems=16)}, ["rev", "ship", "op"],
    extra={"allOf": [{"if": {"properties": {"op": {"const": "push"}}, "required": ["op"]}, "then": {"required": ["context"]}},
                     {"if": {"properties": {"op": {"const": "pop"}}, "required": ["op"]}, "then": {"required": ["key", "ctx"]}},
                     {"if": {"properties": {"op": {"const": "set"}}, "required": ["op"]}, "then": {"required": ["stack"]}}]}),
    "Cobra.Context: the context stack changed (room entered, away team, docking, event); generalises Cobra.Console", "Cobra.Context", "s2c", "console")

add("cobra.subscribe", obj({"subs": arr(c("subspec"), minItems=1)}, ["subs"]), "Cobra.Subscribe: ask for more packages",
    "Cobra.Subscribe", "c2s", "data")
add("cobra.unsubscribe", obj({"pkgs": arr(c("pkgname"), minItems=1)}, ["pkgs"]), "Cobra.Unsubscribe: stop some packages",
    "Cobra.Unsubscribe", "c2s", "data")
add("cobra.subscribed", obj({
    "subs": arr(obj({"pkg": c("pkgname"), "ok": B, "err": c("errcode"), "rate_ms": I, "source": enum("console", "client")}, ["pkg", "ok"]),
                description="the complete active set after the change, with a failure entry for each rejected request")}, ["subs"]),
    "Cobra.Subscribed: the active subscription set", "Cobra.Subscribed", "s2c", "data")
add("cobra.resync", obj({"pkg": c("pkgname"), "have": {"type": "integer", "minimum": 0}}, ["pkg"]),
    "Cobra.Resync: send a full snapshot of one package", "Cobra.Resync", "c2s", "data")

add("cobra.cmd", obj({
    "id": {"type": "integer", "minimum": 1, "maximum": 4294967295}, "cmd": c("cmdname"), "args": {"type": "object"},
    "text": {"enum": ["auto", "none"], "default": "auto", "description": "auto: the server prints the verb's typed text output as usual. none: for a READ-ONLY verb with a result_doc the server sends only the result document (and the Reply) and does NOT print the text; ignored for any other verb (mutating verbs keep their text and echo)"},
    "epoch": {"type": "integer", "minimum": 1, "description": "the ship epoch the client believes it is on; a mismatch gets stale_ship"}},
    ["id", "cmd"]), "Cobra.Cmd: a command the player clicked", "Cobra.Cmd", "c2s", "command")
add("cobra.reply", obj({
    "id": {"type": "integer", "minimum": 1}, "ok": B, "err": c("errcode"), "hint": S,
    "hint_cmd": {"type": "string", "description": "a typed command that fixes the problem, e.g. man opera"},
        "text": {"enum": ["printed", "suppressed"], "description": "what the server did with the verb's typed text output: suppressed when the command asked for text none and the verb has a result_doc"},
    "result": {"type": "object"}}, ["id", "ok"], extra={"if": {"properties": {"ok": {"const": False}}}, "then": {"required": ["err"]}}),
    "Cobra.Reply: the answer to one Cobra.Cmd", "Cobra.Reply", "s2c", "command")
add("cobra.context.close", obj({
    "id": {"type": "integer", "minimum": 1, "maximum": 4294967295, "description": "request id chosen by the client (like Cobra.Cmd); the server answers with a Cobra.Reply carrying it"},
    "key": {"type": "string", "pattern": r"^[a-z][a-z0-9_]*(:[A-Za-z0-9_.-]{1,48})?$", "maxLength": 64, "description": "the key of the context whose screen the player closed: console, room:transporter, room:shiproom, away:alpha, dock:main, event:boarding"},
    "ctx": {"type": "integer", "minimum": 1, "description": "the instance serial the client holds for that key; a mismatch means the context is already gone (not_found)"},
    "kind": enum("console", "room", "away", "dock", "event"), "reason": {"enum": ["user", "client"], "default": "user", "description": "user: the player pressed the close control (X, the close key, /cmcp close); client: the client closed the screen on its own (its window was closed, the renderer shut down) while the connection stays"}},
    ["id", "key", "ctx"]),
    "Cobra.Context.Close: the player closed the screen of this context; the game decides what that means (a console is unmanned)", "Cobra.Context.Close", "c2s", "console")

add("cobra.event", obj({
    "type": enum("alert", "hit", "fire", "destroyed", "docked", "undocked", "comm", "notice", "denied"),
    "level": enum("green", "yellow", "red"), "text": S, "data": {"type": "object"}, "t": c("ts")}, ["type"],
    extra={"if": {"properties": {"type": {"const": "hit"}}, "required": ["type"]},
           "then": {"properties": {"data": obj({
               "cid": {"oneOf": [{"const": "self"}, {"type": "integer"}], "description": "who was hit: 'self' (the player's ship: the only hit that shakes the display) or a contact id"},
               "shield": {"type": "boolean", "description": "true: the shields absorbed it; false or absent: a hull hit"},
               "facing": enum("fore", "aft", "port", "starboard", "dorsal", "ventral"),
               "strength": c("unit"), "damage": {"type": "number", "minimum": 0}},
               desc="a hit (6.18): strength 0..1, or damage (normalised against 10% of the hull maximum, 1000 if unknown)")}}}),
    "Cobra.Event: a one-off happening (not state)", "Cobra.Event", "s2c", "data")

add("cobra.pack.get", obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["id", "version", "sha256"]),
    "Cobra.Pack.Get: send me this pack inline", "Cobra.Pack.Get", "c2s", "pack")
add("cobra.pack.data", obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256"),
                            "part": {"type": "integer", "minimum": 1}, "parts": {"type": "integer", "minimum": 1, "maximum": 64},
                            "data": c("base64")}, ["id", "version", "sha256", "part", "parts", "data"]),
    "Cobra.Pack.Data: one chunk of an inline pack", "Cobra.Pack.Data", "s2c", "pack")
add("cobra.pack.cancel", obj({"id": c("id"), "sha256": c("sha256")}, ["id", "sha256"]), "Cobra.Pack.Cancel: stop sending this pack",
    "Cobra.Pack.Cancel", "c2s", "pack")
add("cobra.pack.fail", obj({"id": c("id"), "sha256": c("sha256"), "err": c("errcode"), "text": S}, ["id", "sha256", "err"]),
    "Cobra.Pack.Fail: the server cannot send this pack", "Cobra.Pack.Fail", "s2c", "pack")

# ----------------------------------------------------------------------------- audio

add("sound.play", obj({
    "key": {"type": "string", "maxLength": 32}, "event": c("ident"), "sound": c("id"), "pack": c("id"),
    "params": mp({"type": ["number", "string", "boolean"]}, r"^[a-z][a-z0-9_]{0,31}$"),
    "volume": {"type": "number", "minimum": 0, "maximum": 1, "default": 1}, "loop": B,
    "pan": {"type": "number", "minimum": -1, "maximum": 1}, "priority": {"type": "integer", "minimum": 0, "maximum": 9, "default": 5},
    "fade_ms": {"type": "integer", "minimum": 0, "maximum": 10000}},
    extra={"anyOf": [{"required": ["event"]}, {"required": ["sound"]}]}),
    "Sound.Play: trigger a sound", "Sound.Play", "s2c", "audio")
add("sound.stop", obj({"key": {"type": "string", "maxLength": 32}, "event": c("ident"), "all": B,
                       "fade_ms": {"type": "integer", "minimum": 0, "maximum": 10000}},
                      extra={"anyOf": [{"required": ["key"]}, {"required": ["event"]}, {"required": ["all"]}]}),
    "Sound.Stop: stop sounds", "Sound.Stop", "s2c", "audio")

# ----------------------------------------------------------------------------- data packages (plane c)

def envelope(state_name):
    return obj({
        "seq": c("seq"),
        "ship": c("id"), "epoch": {"type": "integer", "minimum": 1},
        "full": {"type": "boolean", "description": "true: d is the whole state; false: d is an RFC 7386 merge patch"},
        "d": {"type": "object"},
        "t": c("ts"), "tick": {"type": "integer", "minimum": 0}},
        ["seq", "ship", "epoch", "full", "d"],
        extra={"if": {"properties": {"full": {"const": True}}, "required": ["full"]},
               "then": {"properties": {"d": {"$ref": BASE + "states.json#/$defs/" + state_name}}}})


systems_key = r"^[A-Za-z0-9_]{1,64}$"
dmg_systems = mp(obj({"cur": N, "max": N}, ["cur", "max"]), systems_key)
states = {
    "damage_stat": obj({
        "hull": obj({"cur": N, "max": N}, ["cur", "max"]),
        "systems": dmg_systems}, ["hull", "systems"],
        "Space.Damage.Stat. Names are exactly the game prints them (Port_Nacelle). Hull is the hull status line."),
    "damage_teams": obj({
        "teams": mp(obj({"crew": {"type": "integer", "minimum": 0}, "assign": S}, ["crew", "assign"]), r"^[1-9][0-9]{0,2}$"),
        "assignable": arr(S, description="system names dmg assign accepts; optional, the UI falls back to the Damage.Stat names")}, ["teams"]),
    "power": obj({
        "pools": obj({"main_w": c("watts"), "aux_w": c("watts"), "battery_w": c("watts"), "total_w": c("watts")}, ["main_w", "aux_w", "battery_w", "total_w"]),
        "components": obj({"w": c("watts"), "pct": c("pct")}, ["w", "pct"]),
        "repair": obj({"w": c("watts"), "pct": c("pct")}, ["w", "pct"]),
        "battery_charge": obj({"w": c("watts"), "pct": c("pct")}, ["w", "pct"]),
        "generators": mp(obj({"kind": enum("main", "aux", "emergency"), "setting_pct": c("pct"), "output_w": c("watts"), "max_w": c("watts"), "status": S},
                             ["kind", "status"]), r"^[A-Za-z0-9_]{1,64}$"),
        "groups": mp(obj({"name": S, "pct": c("pct"), "w": c("watts")}, ["name", "pct", "w"]), r"^[1-9][0-9]?$")},
        ["pools", "groups"]),
    "power_group": obj({
        "groups": mp(obj({
            "name": S, "pct": c("pct"), "w": c("watts"),
            "components": mp(obj({"share_pct": c("pct"), "consumption_pct": c("pct"), "powered_pct": c("pct"),
                                  "priority": S, "requested_w": c("watts"), "unit_w": c("watts")},
                                 ["share_pct", "consumption_pct", "powered_pct", "priority", "requested_w", "unit_w"]), systems_key)},
            ["name", "pct", "w", "components"]), r"^[1-9][0-9]?$")}, ["groups"]),
    "ops_stat": obj({
        "transponder": obj({"on": B, "code": S}, ["on"]),
        "vessel": obj({"name": S, "class": S, "mass": obj({"value": N, "unit": S}, ["value", "unit"]), "visibility_m": N}, ["name", "class"]),
        "hatch": enum("open", "closed"), "can_land": B, "can_launch": B,
        "docking_doors": enum("not_present", "open", "closed")},
        ["transponder", "vessel", "hatch", "docking_doors"]),
    "tractor": obj({
        "power_pct": c("pct"), "integrity_pct": c("pct"),
        "destination": NULLABLE(obj({"room": S, "name": S}, ["room"])),
        "lock": NULLABLE(obj({"cid": I, "name": S}, ["cid"])), "engaged": B},
        ["integrity_pct", "destination", "lock", "engaged"]),
    "contacts": obj({
        "mode": {"enum": ["srs"], "description": "the scan that produced this document (short-range sensors)"},
        "range_m": {"type": "number", "exclusiveMinimum": 0, "description": "the sensor range of that scan"},
        "contacts": mp(obj({
            "cid": c("intid"), "name": S, "speed_mps": N, "bearing": c("bearing"), "rel": c("bearing"),
            "distance_m": {"type": "number", "minimum": 0}, "distance_text": S, "facing": S,
            "type": S, "class": S, "iff": enum("friend", "hostile", "neutral", "unknown"),
            "empire": {"type": "string", "pattern": r"^[a-z0-9_]{1,32}$", "description": "the contact's empire/faction key (snake case: federation, klingon, ...), used to choose its art"},
            "faction": {"type": "string", "description": "display name of the faction"},
            "integrity": mp(c("unit"), r"^[a-z][a-z0-9_]{0,31}$"),
            "heading": obj({"az": N, "mark": N, "roll": N}, ["az", "mark"]), "size_m": {"type": "number", "exclusiveMinimum": 0}},
            ["cid", "name", "bearing", "distance_m"]), r"^[1-9][0-9]{0,8}$")}, ["contacts"]),
    "longrange": obj({
        "mode": {"const": "lrs"}, "range_m": {"type": "number", "exclusiveMinimum": 0}, "taken_at": c("ts"),
        "contacts": mp(obj({
            "lrid": c("intid"), "name": S, "bearing": c("bearing"), "distance_m": {"type": "number", "minimum": 0}, "distance_text": S,
            "signature": {"type": "string", "description": "what the long-range scan can tell: e.g. 'warp signature', 'planet', 'starbase'"},
            "type": S, "iff": enum("friend", "hostile", "neutral", "unknown"), "empire": {"type": "string", "pattern": r"^[a-z0-9_]{1,32}$"}},
            ["lrid", "bearing", "distance_m"]), r"^[1-9][0-9]{0,8}$")}, ["mode", "contacts"]),
    "ship_status": obj({
        "name": S, "class": S, "alert": enum("green", "yellow", "red"),
        "hull": obj({"cur": N, "max": N}, ["cur", "max"]),
        "shields_pct": c("pct"), "core_pct": c("pct"), "power_pct": c("pct"),
        "lock": NULLABLE(obj({"cid": I, "name": S}, ["cid"]))}, ["name", "alert", "hull"]),
    "nav": obj({
        "speed_mps": N, "bearing": c("bearing"),
        "heading": obj({"az": N, "mark": N, "roll": N}, ["az", "mark"]),
        "warp": obj({"factor": N, "max": N}),
        "position": obj({"quadrant": S, "sector": arr(I, minItems=3, maxItems=3), "system": arr(I, minItems=3, maxItems=3)})},
        ["speed_mps", "bearing"]),
    "weapons": obj({
        "mounts": mp(obj({"type": S, "state": enum("ready", "charging", "firing", "offline", "cooldown"), "charge_pct": c("pct"),
                          "arc": S, "range_m": N, "target_cid": I}, ["type", "state"]), systems_key),
        "tubes": mp(obj({"state": enum("empty", "loading", "loaded", "firing", "offline"), "loaded": NULLABLE(S)}, ["state"]), r"^[1-9][0-9]?$"),
        "stock": mp({"type": "integer", "minimum": 0}, r"^[A-Za-z0-9_ ]{1,32}$"),
        "target": NULLABLE(obj({"cid": I}, ["cid"]))}, ["mounts"]),
    "shields": obj({
        "up": B, "facings": mp(obj({"pct": c("pct"), "strength": c("unit")}, ["pct"]),
                               r"^[a-z][a-z0-9_]{0,31}$"), "frequency": N}, ["up", "facings"]),
    "fuel": obj({"tanks": mp(obj({"cur": N, "max": N, "unit": S}, ["cur", "max"]), r"^[A-Za-z0-9_ ]{1,32}$")}, ["tanks"]),
    "comms": obj({
        "channels": mp(obj({"name": S, "freq": N, "active": B}, ["name"]), r"^[0-9]{1,3}$"),
        "transmitting": B}, ["channels"]),
}
files["states.json"] = {"$schema": DRAFT, "$id": BASE + "states.json", "title": "CMCP package state documents",
                        "$defs": states}

DATA = [
    ("Space.Damage.Stat", "space.damage.stat", "damage_stat", ["operations"]),
    ("Space.Damage.Teams", "space.damage.teams", "damage_teams", ["operations"]),
    ("Space.Power", "space.power", "power", ["operations"]),
    ("Space.Power.Group", "space.power.group", "power_group", ["operations"]),
    ("Space.Ops.Stat", "space.ops.stat", "ops_stat", ["operations"]),
    ("Space.Tractor", "space.tractor", "tractor", ["operations"]),
    ("Space.Contacts", "space.contacts", "contacts", ["operations", "science", "tactical", "navigation"]),
    ("Space.Longrange", "space.longrange", "longrange", ["operations", "science"]),
    ("Space.Ship.Status", "space.ship.status", "ship_status", ["*"]),
    ("Space.Nav", "space.nav", "nav", ["navigation", "science", "tactical"]),
    ("Space.Weapons", "space.weapons", "weapons", ["tactical"]),
    ("Space.Shields", "space.shields", "shields", ["tactical", "operations"]),
    ("Space.Fuel", "space.fuel", "fuel", ["operations", "navigation"]),
    ("Space.Comms", "space.comms", "comms", ["operations", "science"]),
]
for pkg, fname, st, cons in DATA:
    add(fname, envelope(st), pkg + ": state and deltas (plane c)", pkg, "s2c", "data", consoles=(G.package_consoles(pkg) if pkg in ("Space.Contacts", "Space.Longrange", "Space.Nav", "Space.Weapons", "Space.Shields", "Space.Fuel", "Space.Comms", "Space.Damage.Stat", "Space.Damage.Teams", "Space.Power", "Space.Power.Group", "Space.Ops.Stat", "Space.Tractor", "Space.Ship.Status") else cons))


# ----------------------------------------------------------------------------- the crew game (spec/18)
ROLE_E = enum(*G.ROLE_IDS)
TO_E = enum("all", *G.ROLE_IDS)
KEY_ID = r"^[A-Za-z0-9_.-]{1,64}$"
KEY_INT = r"^[1-9][0-9]{0,8}$"
POS3 = arr(N, minItems=3, maxItems=3)
states.update({
    "orders": obj({
        "stance": enum("defensive", "balanced", "aggressive", "evasive", "stealth"),
        "orders": mp(obj({
            "id": c("intid"), "kind": enum("order", "request"), "from": ROLE_E, "to": TO_E,
            "priority": enum("routine", "priority", "urgent", "flash"), "text": S,
            "state": enum("issued", "acked", "done", "rejected", "accepted", "denied", "expired", "cancelled"),
            "t": c("ts"), "expires_t": c("ts"), "reason": S, "req_kind": S, "cid": I, "group": S, "pct": c("pct")},
            ["id", "kind", "from", "to", "state", "text"]), KEY_INT)}, ["orders"]),
    "target": obj({
        "designated": NULLABLE(obj({"cid": I, "by": ROLE_E, "t": c("ts"), "note": S}, ["cid", "by"])),
        "secondary": mp(obj({"by": ROLE_E, "note": S}), KEY_INT)}, ["designated"]),
    "viewscreen": obj({
        "mode": enum("forward", "target", "tactical", "sector", "hail", "ship"), "cid": NULLABLE(I),
        "by": {"type": "string"}, "hail": NULLABLE(I)}, ["mode"]),
    "log": obj({"entries": mp(obj({
        "id": c("intid"), "t": c("ts"), "kind": enum("order", "request", "announce", "alert", "mission", "system", "comms", "medical", "security"),
        "text": S, "from": S, "severity": enum("info", "warn", "alert")}, ["id", "kind", "text"]), KEY_INT)}, ["entries"]),
    "roster": obj({
        "roles": mp(obj({"console": c("console_id"), "holder": NULLABLE(S), "ai": B, "ai_mode": enum("off", "advise", "auto"),
                         "efficiency": c("unit"), "status": enum("ok", "degraded", "down", "vacant")},
                        ["console", "holder", "ai", "ai_mode", "efficiency"]), r"^(" + "|".join(G.ROLE_IDS) + r")$"),
        "crew": mp(obj({"name": S, "role": S, "deck": S, "status": enum("ok", "injured", "critical", "away", "dead"), "efficiency": c("unit")}, ["name", "status"]), KEY_ID),
        "totals": obj({"aboard": I, "injured": I, "dead": I, "away": I})}, ["roles"]),
    "medical": obj({
        "sickbay": obj({"beds": I, "used": I}, ["beds", "used"]),
        "casualties": mp(obj({"name": S, "role": S, "deck": S, "injury": enum("minor", "serious", "critical"),
                              "state": enum("untreated", "treating", "stable", "recovered", "dead"), "eta_s": N, "team": NULLABLE(S)},
                             ["name", "injury", "state"]), KEY_ID),
        "teams": mp(obj({"size": I, "assign": NULLABLE(S), "state": enum("ready", "busy")}, ["size", "state"]), KEY_ID),
        "quarantine": mp(B, KEY_ID),
        "penalty": mp(c("unit"), r"^(" + "|".join(G.ROLE_IDS) + r")$")}, ["sickbay", "casualties"]),
    "security": obj({
        "decks": mp(obj({"name": S, "integrity": c("pct"), "sealed": B, "intruders": I, "atmosphere": enum("ok", "thin", "none")}, ["name", "sealed"]), KEY_ID),
        "intruders": mp(obj({"deck": S, "count": I, "state": enum("hidden", "detected", "engaged"), "armed": B}, ["deck", "count", "state"]), KEY_ID),
        "teams": mp(obj({"name": S, "size": I, "state": enum("standby", "deployed", "engaged", "down"), "deck": NULLABLE(S), "order": S,
                         "arm": enum("standby", "armed", "stun")}, ["size", "state"]), KEY_ID),
        "cells": mp(obj({"occupant": NULLABLE(S), "state": enum("empty", "occupied", "escaped")}, ["state"]), KEY_ID),
        "lockdown": B}, ["decks", "lockdown"]),
    "away": obj({"teams": mp(obj({
        "name": S, "members": I, "state": enum("aboard", "beaming", "away", "returning", "lost"),
        "location": NULLABLE(obj({"cid": I, "name": S}, ["cid"])), "order": S, "health_pct": c("pct"), "report": S}, ["name", "members", "state"]), KEY_ID)}, ["teams"]),
    "hails": obj({
        "frequency": N,
        "hails": mp(obj({
            "id": c("intid"), "cid": I, "name": S, "faction": S, "state": enum("incoming", "open", "negotiating", "ended", "failed"),
            "portrait": obj({"sprite": c("id"), "model": S, "params": {"type": "object"}, "mood": enum("calm", "friendly", "hostile", "afraid", "amused")}),
            "lines": mp(obj({"from": enum("us", "them"), "text": S}, ["from", "text"]), KEY_INT),
            "options": mp(obj({"text": S, "kind": enum("neutral", "threat", "offer", "accept", "refuse"), "enabled": B}, ["text"]), KEY_ID),
            "attitude": {"type": "number", "minimum": -100, "maximum": 100}, "deadline_s": N}, ["id", "cid", "name", "state"]), KEY_INT)}, ["hails"]),
    "treaties": obj({"treaties": mp(obj({
        "id": c("intid"), "with": S, "kind": enum("ceasefire", "trade", "passage", "aid", "alliance"),
        "state": enum("proposed", "active", "expired", "broken"), "terms": S, "expires_t": c("ts"), "since_t": c("ts")}, ["id", "with", "kind", "state"]), KEY_INT)}, ["treaties"]),
    "objectives": obj({
        "mission": NULLABLE(obj({"id": c("id"), "title": S, "briefing": S}, ["id", "title"])),
        "objectives": mp(obj({"id": c("id"), "title": S, "text": S, "state": enum("active", "done", "failed", "hidden"), "optional": B,
                              "progress": obj({"cur": N, "max": N}, ["cur", "max"]), "waypoint": NULLABLE(S), "deadline_t": c("ts")}, ["id", "title", "state"]), KEY_ID),
        "tracked": NULLABLE(S),
        "running": mp(obj({"title": S, "done": I, "total": I}, ["title"]), KEY_ID)}, ["objectives"]),
    "offers": obj({"offers": mp(obj({"id": c("id"), "title": S, "briefing": S, "giver": S, "reward": S,
                                      "difficulty": {"type": "integer", "minimum": 1, "maximum": 10}, "expires_t": c("ts")}, ["id", "title"]), KEY_ID)}, ["offers"]),
    "map": obj({
        "sector": obj({"id": c("id"), "name": S, "size_m": N}, ["id", "name"]),
        "bodies": mp(obj({"id": c("id"), "kind": enum("star", "planet", "moon", "station", "nebula", "asteroids", "anomaly", "gate", "wreck"),
                          "name": S, "pos_m": POS3, "radius_m": N}, ["id", "kind", "name", "pos_m"]), KEY_ID),
        "waypoints": mp(obj({"id": c("id"), "name": S, "pos_m": POS3, "by": S}, ["id", "name", "pos_m"]), KEY_ID),
        "course": NULLABLE(obj({"legs": arr(c("id"), maxItems=16), "leg": I, "eta_s": N, "dist_m": N, "mode": enum("impulse", "warp"), "engaged": B},
                               ["legs", "leg", "engaged"]))}, ["sector", "bodies"]),
    "analysis": obj({"analyses": mp(obj({
        "cid": c("intid"), "kind": S, "state": enum("queued", "scanning", "done", "failed"), "progress": c("pct"), "by": S,
        "findings": obj({
            "class": S, "hull_pct": c("pct"), "shield_freq": N, "weak_facing": {"type": "string", "pattern": r"^[a-z][a-z0-9_]{0,31}$"},
            "weaknesses": mp(obj({"system": S, "effect": S, "bonus": c("unit")}, ["system", "effect", "bonus"]), KEY_ID),
            "crew": I, "cargo": S, "threat": {"type": "number", "minimum": 0, "maximum": 10}})}, ["cid", "state"]), KEY_INT)}, ["analyses"]),
    "transporter": obj({
        "state": enum("ready", "locking", "charging", "energizing", "cycling", "cooldown", "offline", "blocked"),
        "mode": NULLABLE(enum("down", "up", "swap")),
        "pads": mp(obj({"label": S, "state": enum("empty", "occupied", "energizing", "arrived"),
                        "occupants": mp(obj({"name": S, "role": S, "kind": enum("crew", "prisoner", "cargo", "away")}, ["name"]), KEY_ID)}, ["label"]), r"^[1-8]$"),
        "destinations": mp(obj({
            "cid": c("intid"), "name": S, "distance_m": {"type": "number", "minimum": 0}, "distance_text": S, "in_range": B,
            "status": enum("ready", "blocked"),
            "reasons": arr(enum("shields", "range", "power", "cooldown", "obstruction", "lock", "offline"), maxItems=8), "reason_text": S,
            "lock_quality": c("unit")}, ["cid", "name", "distance_m", "in_range", "status"]), KEY_INT),
        "selected": NULLABLE(obj({"cid": I}, ["cid"])),
        "lock": obj({"state": enum("none", "acquiring", "held", "lost"), "quality": c("unit"), "dest": I}, ["state", "quality"]),
        "buffer": obj({"level": c("unit"), "integrity": c("unit")}, ["level", "integrity"]),
        "power": obj({"draw_w": c("watts"), "available_w": c("watts"), "allocated_pct": c("pct")}, ["draw_w", "allocated_pct"]),
        "tune": obj({"power_pct": c("pct"), "pattern_pct": c("pct")}, ["power_pct", "pattern_pct"]),
        "progress": obj({"pct": c("pct"), "phase": enum("idle", "dematerialise", "transit", "rematerialise"), "eta_s": N}, ["pct", "phase"]),
        "range_m": {"type": "number", "minimum": 0}, "cooldown_s": {"type": "number", "minimum": 0}}, ["state", "pads", "lock", "buffer", "power", "progress"]),
    "cargo": obj({"bays": mp(obj({
        "name": S, "capacity": N, "used": N,
        "items": mp(obj({"name": S, "qty": I, "kind": S, "mass": N}, ["name", "qty"]), KEY_ID)}, ["name", "capacity", "used"]), KEY_ID),
        "jettison_ok": B}, ["bays"]),
})
files["states.json"] = {"$schema": DRAFT, "$id": BASE + "states.json", "title": "CMCP package state documents", "$defs": states}
NEWDATA = [
    ("Ship.Orders", "ship.orders", "orders"), ("Ship.Target", "ship.target", "target"), ("Ship.Viewscreen", "ship.viewscreen", "viewscreen"),
    ("Ship.Log", "ship.log", "log"), ("Ship.Cargo", "ship.cargo", "cargo"),
    ("Crew.Roster", "crew.roster", "roster"), ("Crew.Medical", "crew.medical", "medical"), ("Crew.Security", "crew.security", "security"),
    ("Crew.Away", "crew.away", "away"), ("Comms.Hails", "comms.hails", "hails"), ("Comms.Treaties", "comms.treaties", "treaties"),
    ("Mission.Objectives", "mission.objectives", "objectives"), ("Mission.Offers", "mission.offers", "offers"), ("Space.Map", "space.map", "map"), ("Space.Analysis", "space.analysis", "analysis"),
    ("Space.Transporter", "space.transporter", "transporter"),
]
for pkg, fname, st in NEWDATA:
    add(fname, envelope(st), pkg + ": state and deltas (plane c)", pkg, "s2c", "data", consoles=G.package_consoles(pkg))

add("space.scan.report", obj({
    "ship": c("id"), "epoch": {"type": "integer", "minimum": 1},
    "cid": NULLABLE(I), "kind": enum("passive", "internal", "dock", "land", "life", "tactical", "transporter"),
    "transponder_id": S,
    "position": obj({"quadrant": S, "sector": arr(I, minItems=3, maxItems=3), "system": arr(N, minItems=3, maxItems=3)}),
    "fields": mp({"type": ["number", "string", "boolean", "null"]}),
    "text": arr(S, description="the report as the game prints it, one entry per line"), "t": c("ts")},
    ["kind", "fields"]), "Space.Scan.Report: the result of a scan the player ran (event, no seq)", "Space.Scan.Report", "s2c", "data",
    consoles=G.package_consoles("Space.Scan.Report"))

# ----------------------------------------------------------------------------- layout pack, sprites, sounds, index

CATALOGUE = {
    "format": 1,
    "description": "The v1 widget vocabulary. props: name -> {type, required, doc}; events: what on{} may bind; fallback: the chain a client uses when it lacks the widget.",
    "widgets": {
        "textport": {"props": {}, "events": [], "doc": "The player's real text pane. Exactly one per screen; never covered; the client always draws it.",
                     "fallback": []},
        "label": {"props": {"text": {"type": "string", "required": True}, "style": {"type": "string"}}, "events": [], "fallback": []},
        "bar": {"props": {"value": {"type": "number", "required": True}, "max": {"type": "number"}, "label": {"type": "string"},
                          "text": {"type": "string"}, "tone": {"type": "string"}}, "events": [], "fallback": ["label"]},
        "bar-list": {"props": {"rows": {"type": "object", "required": True, "doc": "a map key -> {cur,max}; one bar per row"},
                               "label": {"type": "string"}, "selectable": {"type": "boolean"}},
                     "events": ["click", "select"], "fallback": ["list"]},
        "list": {"props": {"rows": {"type": "object", "required": True}, "columns": {"type": "array"}, "selectable": {"type": "boolean"}},
                 "events": ["click", "select"], "fallback": []},
        "table": {"props": {"rows": {"type": "object", "required": True}, "columns": {"type": "array", "required": True},
                            "selectable": {"type": "boolean"}, "sort": {"type": "string"}},
                  "events": ["click", "select"], "fallback": ["list"]},
        "gauge": {"props": {"value": {"type": "number", "required": True}, "max": {"type": "number"}, "label": {"type": "string"}},
                  "events": [], "fallback": ["bar"]},
        "graph": {"props": {"value": {"type": "number", "required": True}, "min": {"type": "number"}, "max": {"type": "number"},
                            "samples": {"type": "integer"}, "label": {"type": "string"}}, "events": [], "fallback": ["bar"]},
        "lights": {"props": {"count": {"type": "integer"}, "tone": {"type": "string"}, "pattern": {"type": "string"}},
                   "events": [], "doc": "decorative status lights; clients MAY draw nothing", "fallback": []},
        "button": {"props": {"text": {"type": "string", "required": True}, "tone": {"type": "string"}, "enabled": {"type": "boolean"},
                             "hold_ms": {"type": "integer", "doc": "press and hold this long before click fires (the transporter's energize control)"},
                             "key": {"type": "string", "doc": "mnemonic letter for keyboard operation (one character a-z or 0-9); assigned automatically when absent (spec/06.12)"}},
                   "events": ["click"], "fallback": []},
        "toggle": {"props": {"text": {"type": "string", "required": True}, "value": {"type": "boolean", "required": True},
                             "key": {"type": "string", "doc": "mnemonic letter (see button)"}},
                   "events": ["change"], "fallback": ["button"]},
        "slider": {"props": {"value": {"type": "number", "required": True}, "min": {"type": "number"}, "max": {"type": "number"},
                             "step": {"type": "number"}, "label": {"type": "string"}},
                   "events": ["change"], "output": "$value is the new number", "fallback": ["button"]},
        "joystick": {"props": {"label": {"type": "string"}}, "events": ["change", "release"],
                     "output": "$value is {yaw,pitch,throttle} each -1..1 (throttle 0..1)", "fallback": ["helm-controls"],
                     "doc": "OPTIONAL: a 2-axis stick plus throttle for pointer or touch clients; clients without it use helm-controls"},
        "helm-controls": {"props": {"bearing": {"type": "object", "doc": "the ship's {az, mark} (Space.Nav bearing)"}, "warp": {"type": "object", "doc": "{factor, max}"},
                                    "speed_mps": {"type": "number"}, "contacts": {"type": "object"}, "selected": {"type": "integer", "doc": "the selected contact id"},
                                    "step_deg": {"type": "number", "doc": "the +/- heading step, default 5"}},
                          "events": ["heading", "speed", "warp", "stop", "engage", "course", "dock", "undock"],
                          "output": "heading: {az, mark} (absolute: a typed bearing, or the current bearing plus or minus a step); speed: 0..100 (percent of impulse); warp: factor; engage: 'impulse'|'warp'; course: the selected contact id; dock: the selected contact id; stop and undock: no value",
                          "fallback": [],
                          "doc": "a complete set of helm controls made of ordinary inputs: a heading field with +/- step buttons, speed and warp entry, STOP, COURSE TO CONTACT, ENGAGE, DOCK/UNDOCK. The pack maps its events to helm.heading, helm.speed, helm.warp, helm.stop, nav.plot_to, nav.engage, helm.dock, helm.undock. A helm screen must be fully operable with this widget alone."},
        "radar": {"props": {"contacts": {"type": "object", "required": True}, "range_m": {"type": "number"}, "selected": {"type": "integer"}},
                  "events": ["select"], "output": "$value is the contact cid", "fallback": ["contact-picker", "table"]},
        "scope": {"props": {"contacts": {"type": "object", "required": True}, "selected": {"type": "integer"}},
                  "events": ["select"], "output": "$value is the contact cid", "fallback": ["radar", "contact-picker"]},
        "schematic": {"props": {"sprite": {"type": "string", "required": True}, "overlay": {"type": "string"}},
                      "events": ["click"], "output": "$value is the zone name that was clicked", "fallback": ["bar-list"],
                      "doc": "draws a sprite (spec/07); zones bind to data; click gives the zone"},
        "viewscreen": {"props": {"scene": {"type": "string", "required": True, "doc": "id of a scene in the pack's scenes map"},
                                 "contacts": {"type": "object"}, "heading": {"type": "object"}},
                       "events": [], "fallback": []},
        "contact-picker": {"props": {"contacts": {"type": "object", "required": True}, "selected": {"type": "integer"}},
                           "events": ["select"], "output": "$value is the contact cid", "fallback": ["table"]},
        "team-assigner": {"props": {"teams": {"type": "object", "required": True}, "systems": {"type": "array"}},
                          "events": ["assign"], "output": "$value is {team, system}", "fallback": ["table"]},
        "sector-map": {"props": {"map": {"type": "object", "required": True, "doc": "the Space.Map document"}, "contacts": {"type": "object"},
                                 "course": {"type": "object"}, "selected": {"type": "string"}},
                       "events": ["select", "plot"], "output": "select: $value is a body or waypoint id; plot: $value is a [x,y,z] position in metres (a click on empty space)",
                       "fallback": []},
        "portrait": {"props": {"name": {"type": "string"}, "sprite": {"type": "string"}, "model": {"type": "string"}, "params": {"type": "object"},
                               "mood": {"type": "string"}}, "events": [], "fallback": [],
                     "doc": "a face for a hail: a sprite id from the pack, or a parametric model from the client library"},
        "log": {"props": {"rows": {"type": "object", "required": True, "doc": "a map id -> {t, kind, text, from, severity}; shown oldest first"},
                          "kinds": {"type": "string", "doc": "comma list of kinds to show"}, "max": {"type": "integer"}},
                "events": ["select"], "fallback": ["list"]},
        "pad-diagram": {"props": {"pads": {"type": "object", "required": True}, "selected": {"type": "string"}, "progress": {"type": "number"}},
                        "events": ["select"], "output": "$value is the pad number", "fallback": ["table"],
                        "doc": "transporter pads drawn as a diagram, with occupants and the energizing progress"},
        "group-picker": {"props": {"groups": {"type": "object", "required": True}, "selected": {"type": "string"}},
                         "events": ["select"], "output": "$value is the group id", "fallback": ["list"]},
    },
}
for _name, _w in CATALOGUE["widgets"].items():
    _w["core"] = _name not in ("scope", "lights", "joystick")
CATALOGUE["description"] += " 'core': true widgets MUST be implemented by every CMCP v1 client that has a renderer; the others are optional and advertised in Cobra.Hello.widgets."
files["widgets.catalogue.json"] = CATALOGUE

LAYOUT_PROPS = {"dir": enum("row", "col", "grid", "stack"), "gap": N, "pad": N, "weight": N, "size": N,
                "cols": I, "rows": I, "col": I, "row": I, "colspan": I, "rowspan": I, "align": S}
LAYOUT_OVERRIDE = dict(LAYOUT_PROPS, **{"hidden": {"type": "boolean", "description": "omit this node in this renderer class"},
                                       "order": {"type": "integer", "description": "position among its siblings in this class (lower first); also the default focus order of the cell renderer"}})
ACTION = {"oneOf": [
    obj({"cmd": c("cmdname"), "args": {"type": "object"}, "text": {"enum": ["auto", "none"], "description": "sent as Cobra.Cmd.text: none asks a read-only verb to deliver its result_doc without printing text"}}, ["cmd"]),
    obj({"set": {"type": "string", "pattern": r"^ui\.[a-z][a-z0-9_.]*$"}, "to": {"type": ["string", "number", "boolean", "null"]}}, ["set", "to"]),
    obj({"sound": c("ident"), "params": {"type": "object"}}, ["sound"]),
    obj({"show": c("screen_id")}, ["show"]),
]}
node_defs = {
    "node": obj({
        "id": c("ident"),
        "widget": {"type": "string", "enum": sorted(CATALOGUE["widgets"].keys())},
        "props": {"type": "object"},
        "bind": mp({"type": "string", "maxLength": 512}, r"^[a-z][a-z0-9_]*$"),
        "on": mp({"oneOf": [{"$ref": "#/$defs/action"}, arr({"$ref": "#/$defs/action"}, minItems=1, maxItems=4)]}, r"^[a-z]+$"),
        "fallback": arr({"type": "string", "enum": sorted(CATALOGUE["widgets"].keys())}),
        "layout": obj(dict(LAYOUT_PROPS, **{
            "cell": obj(LAYOUT_OVERRIDE, desc="used instead of the base values by the cell renderer class (gtf)"),
            "gpu": obj(LAYOUT_OVERRIDE, desc="used instead of the base values by the gpu renderer class (SquatClient)")})),
        "children": arr({"$ref": "#/$defs/node"}),
        "label": S, "show_if": {"type": "string", "maxLength": 512}}, ["widget"]),
    "action": ACTION,
    "screen": obj({"title": S, "console": c("console_id"), "suggest_theme": S, "max_cols": {"type": "integer", "minimum": 60, "maximum": 120, "description": "width cap of the side-layout textport for this screen, in text columns (6.13.1); overrides the theme's port.max_cols"}, "root": {"$ref": "#/$defs/node"}}, ["title", "root"]),
}
EFFECT = obj({"effect": enum("beam", "torpedo", "explosion", "shield_flash", "flash", "reticle", "transporter"), "color": c("color"),
              "duration_ms": {"type": "integer", "minimum": 50, "maximum": 10000}, "width": N, "size": N}, ["effect"])
SCENE = obj({
    "fov_deg": {"type": "number", "minimum": 5, "maximum": 120, "default": 60},
    "focus": enum("none", "designated", "selected"), "projection": enum("forward", "topdown"),
    "backdrop": obj({"kind": enum("stars", "nebula", "none"), "seed": I, "density": c("unit"), "color": c("color")}),
    "contacts": obj({
        "art": mp(c("id"), r"^[a-z0-9_]{1,32}(\.[a-z0-9_]{1,32})?$"),
        "default": {"type": "string", "description": "sprite id, or 'marker' for a plain mark"},
        "min_px": N,
        "views": obj({"blend": B, "perspective": B})}),
    "planets": obj({"model": S, "params": {"type": "object"},
                    "art": mp(c("id"), r"^[a-z0-9_]{1,32}$")}),
    "effects": mp(EFFECT, r"^(fire\.phaser|fire\.torpedo|hit|hit\.shield|destroyed|target\.designated|transporter\.beam|waypoint\.set)$")},
    desc="Viewscreen scene composition as data (spec/07.8)")
add("layout-pack", obj({
    "format": {"const": 1}, "id": c("id"), "version": c("semver"), "title": S, "description": S,
    "needs": obj({"proto": I, "widgets": c("widgetmap")}, ["proto"]),
    "tokens": mp({"type": ["string", "number"]}, r"^[a-z][a-z0-9_.]*$"),
    "screens": mp({"$ref": "#/$defs/screen"}, r"^[a-z][a-z0-9_.-]{0,47}$"),
    "art": mp(obj({"ref": c("id")}), r"^[a-z][a-z0-9_.-]{0,47}$"),
    "sprites": mp({"$ref": BASE + "sprite.json"}, r"^[a-z][a-z0-9_.-]{0,47}$"),
    "sounds": {"$ref": BASE + "sound-map.json"},
    "sound_pack": obj({"id": c("id"), "version": c("semver")}, ["id"]),
    "theme": obj({"id": c("id"), "version": c("semver")}, ["id"], desc="the theme pack this layout pack looks best in (19.9): a suggestion with the same standing as a screen's suggest_theme"),
    "scenes": mp(SCENE, r"^[a-z][a-z0-9_.-]{0,47}$"),
    "created": c("ts")}, ["format", "id", "version", "needs", "screens"],
    extra={"$defs": node_defs}), "CMCP layout pack (format 1)")
index["documents"]["layout-pack"] = "layout-pack.json"

SCOLOR = {"type": "string", "pattern": r"^(#[0-9a-fA-F]{3}|#[0-9a-fA-F]{4}|#[0-9a-fA-F]{6}|#[0-9a-fA-F]{8}|@[a-z][a-z0-9_.]*|none|[a-z]{3,20})$",
          "description": "#rgb #rgba #rrggbb #rrggbbaa, a colour name, 'none', or @token (a CMCP extension the client resolves before drawing)"}
GRADIENT = obj({
    "type": enum("linear", "radial"), "x1": N, "y1": N, "x2": N, "y2": N, "cx": N, "cy": N, "r": N,
    "stops": arr(arr({"type": ["number", "string"]}, minItems=2, maxItems=2), minItems=1, maxItems=32),
    "spread": enum("pad", "reflect", "repeat")}, ["type", "stops"])
PAINT = {"oneOf": [SCOLOR, GRADIENT]}
STROKE = obj({"paint": PAINT, "width": {"type": "number", "minimum": 0}, "cap": enum("butt", "round", "square"),
              "join": enum("miter", "round", "bevel"), "miterLimit": N})
sprite_defs = {
    "shape": obj({
        "type": enum("path", "polygon", "polyline", "line", "rect", "ellipse", "circle", "group"),
        "id": S, "d": {"type": "string", "maxLength": 262144, "pattern": r"^[MmLlHhVvCcSsQqTtAaZz0-9eE.,+\- \n\t\r]*$",
                       "description": "SVG path data: M L H V C S Q T A Z, absolute and relative"},
        "points": arr(N, maxItems=100000), "x": N, "y": N, "w": N, "h": N, "rx": N, "ry": N, "cx": N, "cy": N, "r": N,
        "x1": N, "y1": N, "x2": N, "y2": N, "fill": PAINT, "fillRule": enum("nonzero", "evenodd"), "stroke": STROKE,
        "opacity": c("unit"), "hidden": B,
        "transform": {"type": "string", "maxLength": 512, "description": "SVG list: translate rotate scale matrix"},
        "clip": {"$ref": "#/$defs/shape"}, "zone": S, "children": arr({"$ref": "#/$defs/shape"})}, ["type"]),
    "layer": obj({"id": S, "opacity": c("unit"), "hidden": B, "transform": S, "clip": {"$ref": "#/$defs/shape"},
                  "shapes": arr({"$ref": "#/$defs/shape"})}, ["shapes"]),
    "zone": obj({"id": {"type": "string", "pattern": r"^[a-z][a-z0-9_]{0,31}$"}, "color": SCOLOR, "shapes": arr({"$ref": "#/$defs/shape"}),
                 "tint": {"type": "string", "maxLength": 512, "description": "CMCP extension: expression giving the tint amount 0..1 (1 = fully damaged); reads OWN-ship data (@Package:path); used only when the sprite is the own ship"},
                 "contact_tint": {"type": "string", "maxLength": 512, "description": "CMCP extension: the same for a CONTACT drawn with this sprite; may read only $contact.*, @ references are null"},
                 "label": S}, ["id"]),
    "glow": obj({"id": {"type": "string", "pattern": r"^[a-z][a-z0-9_]{0,31}$"}, "x": N, "y": N, "r": N, "color": SCOLOR, "intensity": N,
                 "bind": {"type": "string", "maxLength": 512, "description": "CMCP extension: expression giving the intensity 0..1; own ship only (@ references)"},
                 "contact_bind": {"type": "string", "maxLength": 512, "description": "CMCP extension: the same for a contact; may read only $contact.*"}}, ["id", "x", "y", "r", "color"]),
}
BODY = {
    "viewBox": arr(N, minItems=4, maxItems=4, description="x y w h; default [0,0,100,100]"),
    "preserveAspect": S,
    "layers": arr({"$ref": "#/$defs/layer"}, maxItems=64),
    "zones": arr({"$ref": "#/$defs/zone"}), "glows": arr({"$ref": "#/$defs/glow"}),
}
files["sprite.json"] = {"$schema": DRAFT, "$id": BASE + "sprite.json", "title": "CMCP sprite: vector picture (ship, station, planet, icon, backdrop), format 1",
                        **obj(dict(BODY, **{
                            "format": {"const": 1}, "id": c("id"),
                            "kind": enum("ship", "station", "planet", "icon", "backdrop"),
                            "size_m": {"type": "number", "exclusiveMinimum": 0,
                                       "description": "real extent in metres of the viewBox width, for apparent size on a viewscreen"},
                            "view": {"type": "string", "description": "the default view name when 'views' is present"},
                            "views": mp(obj(BODY), r"^[a-z][a-z0-9-]{0,31}$"),
                            "model": {"type": "string", "description": "a class from the client's model library (parametric art)"},
                            "params": {"type": "object"},
                            "raster": obj({"w": {"type": "integer", "minimum": 1, "maximum": 256}, "h": {"type": "integer", "minimum": 1, "maximum": 256},
                                           "palette": arr(SCOLOR, minItems=1, maxItems=64), "rle": c("base64")}, ["w", "h", "palette", "rle"]),
                            "ansi": arr(S, maxItems=64)}), ["format", "id", "kind"],
                            extra={"anyOf": [{"required": ["layers"]}, {"required": ["views"]}, {"required": ["model"]}, {"required": ["raster"]}, {"required": ["ansi"]}],
                                   "$defs": sprite_defs})}
index["documents"]["sprite"] = "sprite.json"

# ----------------------------------------------------------------------------- theme pack (chapter 19)
ROLE = {"type": "string", "pattern": r"^[pstqxrkb]$|^bg$"}
PALSET = obj({r: SCOLOR for r in ("p", "s", "t", "q", "x", "r", "k", "bg")}, ["p", "s", "t", "q", "x", "r", "k", "bg"],
             desc="palette roles: p primary, s secondary, t tertiary/dim, q quaternary, x highlight, r warning, k key/text accent, bg background")
RECT = arr(N, minItems=4, maxItems=4, description="[x, y, w, h]")
EXPR = {"type": "string", "maxLength": 512, "description": "expression (6.8) over the closed theme locals $t.*"}
TEMPLATE = {"type": "string", "maxLength": 256}
TEXT = {"oneOf": [TEMPLATE, obj({"by": enum("mode", "alert", "lock"), "map": mp(TEMPLATE, r"^[a-z0-9_]{1,24}$"), "default": TEMPLATE}, ["by", "map"])]}
MOTION = obj({"kind": enum("sweep", "pulse", "blink", "scan", "shimmer", "flicker"), "dur": {"type": "number", "minimum": 0.1, "maximum": 60},
              "delay": {"type": "number", "minimum": 0, "maximum": 60}, "amount": c("unit"), "steps": {"type": "integer", "minimum": 1, "maximum": 16}}, ["kind", "dur"])
TSHAPE = obj({
    "type": enum("rect", "elbow", "polygon", "polyline", "path", "circle", "arc", "line", "text"), "id": c("id"),
    "x": N, "y": N, "w": N, "h": N, "x1": N, "y1": N, "x2": N, "y2": N, "r": {"oneOf": [N, arr(N, minItems=4, maxItems=4)]},
    "r0": N, "r1": N, "a0": N, "a1": N,
    "corner": enum("tl", "tr", "bl", "br"), "ro": N, "ri": N, "bar": N, "side": N,
    "points": arr(N, maxItems=1024), "d": {"type": "string", "maxLength": 8192, "pattern": r"^[MmLlHhVvCcSsQqTtAaZz0-9eE.,+\- \n\t\r]*$"},
    "fill": PAINT, "stroke": PAINT, "width": {"type": "number", "minimum": 0, "maximum": 64}, "opacity": c("unit"), "glow": c("unit"),
    "z": {"type": "integer", "minimum": -10, "maximum": 50}, "skewX": N, "skewY": N, "rotation": N,
    "text": TEXT, "size": {"type": "number", "minimum": 6, "maximum": 200}, "align": enum("left", "center", "right"), "weight": S,
    "bind": mp(EXPR, r"^(x|y|w|h|a1|rotation|opacity)$"), "show_if": EXPR, "motion": MOTION}, ["type"])
CELL_CORNERS = ("square", "round", "chamfer", "double", "heavy", "jagged", "sweep", "ornate")
CELL_EDGES = ("plain", "zigzag", "teeth", "wave", "ornate", "hazard", "rule", "double")
GRAD = arr(arr({"type": ["number", "string"]}, minItems=2, maxItems=2), minItems=2, maxItems=8)
SEGMENT = obj({"w": {"oneOf": [{"type": "integer", "minimum": 1, "maximum": 80}, {"const": "fill"}]}, "role": ROLE, "text": TEXT,
               "align": enum("left", "center", "right"), "gradient": GRAD}, ["w", "role"])
CELLOP = obj({
    "op": enum("strip", "corner", "rule", "rivets", "text", "band", "elbow"), "edge": enum("top", "bottom", "left", "right"),
    "corner": enum("tl", "tr", "bl", "br"), "size": {"type": "integer", "minimum": 1, "maximum": 4}, "chars": {"type": "string", "maxLength": 16},
    "pattern": enum(*CELL_EDGES), "role": ROLE, "gradient": GRAD,
    "style": enum(*CELL_CORNERS), "align": enum("left", "center", "right"),
    "every": {"type": "integer", "minimum": 2, "maximum": 40}, "text": TEXT, "from": c("unit"), "to": c("unit"),
    "rows": {"type": "integer", "minimum": 1, "maximum": 3}, "segments": arr(SEGMENT, minItems=1, maxItems=16),
    "w": {"type": "integer", "minimum": 2, "maximum": 40}, "h": {"type": "integer", "minimum": 2, "maximum": 20},
    "bar": {"type": "integer", "minimum": 1, "maximum": 6}, "side": {"type": "integer", "minimum": 1, "maximum": 20},
    "ro": {"type": "integer", "minimum": 0, "maximum": 10}, "ri": {"type": "integer", "minimum": 0, "maximum": 6}}, ["op"],
    desc="strip: a row of an edge `pattern` (or `chars`); corner: a multi-cell corner `style` pattern; rule; rivets; text; band: rows of coloured segments with template text; elbow: a smooth quarter-circle corner in sub-cell quadrant glyphs (w, h, bar rows, side columns, ro/ri radii in rows)")
NAVITEM = obj({"label": {"type": "string", "maxLength": 24}, "role": ROLE, "screen": {"type": "string", "pattern": r"^std\.[a-z]+$"},
               "console": {"enum": ["command", "navigation", "tactical", "operations", "engineering", "science", "communications", "medical", "security"],
                           "description": "optional: list this item only while this console is manned (a theme-specific item); the client builds the menu from the available-screens set (6.14)"}}, ["label", "role"])
FRACRECT = arr(c("unit"), minItems=4, maxItems=4, description="[x, y, w, h] as fractions of the area")
STATUSSEG = obj({"kind": enum("hull", "shields", "core", "lock", "alert", "text"), "label": {"type": "string", "maxLength": 12}, "role": ROLE,
                 "style": enum("pill", "plain"), "w": {"type": "integer", "minimum": 4, "maximum": 40}, "text": TEXT}, ["kind", "w"])
CELL = obj({
    "margin": obj({"top": {"type": "integer", "minimum": 0, "maximum": 4}, "bottom": {"type": "integer", "minimum": 0, "maximum": 4},
                   "left": {"type": "integer", "minimum": 0, "maximum": 16}, "right": {"type": "integer", "minimum": 0, "maximum": 16}},
                  desc="cells reserved for decoration; the renderer computes the content area inside them"),
    "frame": arr(CELLOP, maxItems=64),
    "status": obj({"edge": enum("top", "bottom"), "segments": arr(STATUSSEG, minItems=1, maxItems=8)},
                  desc="the ship status strip: pills for hull, shields, core, lock and alert (a pill shows its value as partial coverage)"),
    "nav": obj({"items": arr(NAVITEM, maxItems=16), "width": {"type": "integer", "minimum": 8, "maximum": 20}, "style": enum("plain", "bracket", "box", "slant", "pill"),
                "marker": {"type": "string", "maxLength": 2}, "min_cols": {"type": "integer", "minimum": 60, "maximum": 400}}),
    "log": obj({"shrink": {"type": "string", "maxLength": 24}, "expand": {"type": "string", "maxLength": 24}, "role": ROLE}),
    "port": obj({"side": {"enum": ["left", "right"], "default": "left"}, "max_cols": {"type": "integer", "minimum": 60, "maximum": 120, "default": 80},
                 "border": enum("none", "single", "double", "round", "heavy", "block"), "role": ROLE},
                desc="the textport: in the wide (side) layout the text sits on `side` (default left, widgets in a column on the right) and is at most max_cols columns wide; the border is drawn OUTSIDE the computed rectangle"),
    "widgets": obj({
        "bar": obj({"full": {"type": "string", "maxLength": 2}, "empty": {"type": "string", "maxLength": 2}, "parts": {"type": "string", "maxLength": 8},
                    "gradient": GRAD}),
        "button": obj({"style": enum("plain", "bracket", "pill"), "left": {"type": "string", "maxLength": 2}, "right": {"type": "string", "maxLength": 2}, "role": ROLE}),
        "panel": obj({"kind": enum("none", "single", "double", "round", "heavy"), "role": ROLE}),
        "table": obj({"rule": {"type": "string", "maxLength": 2}, "role": ROLE}),
        "radar": obj({"kind": enum("dish", "hex", "rings", "wing"), "role": ROLE})}),
    "arrange": mp(mp(FRACRECT, r"^[a-z][a-z-]*(#[0-9]{1,2})?$"), r"^(std\.[a-z]+|[a-z][a-z0-9_.-]{0,47})$"),
    "stacked_arrange": mp(mp(FRACRECT, r"^[a-z][a-z-]*(#[0-9]{1,2})?$"), r"^(std\.[a-z]+|[a-z][a-z0-9_.-]{0,47})$")},
    desc="the cell-class rendition (gtf): block, box and quadrant characters and 24-bit colour; `arrange` is the wide layout's widget column and `stacked_arrange` the narrow layout's panel area, as fractions of the panel area (what the textport leaves)")
WSKIN = {
    "bar": obj({"h": N, "r": N, "track": SCOLOR, "fill": SCOLOR, "glow": c("unit")}),
    "button": obj({"h": N, "r": {"oneOf": [N, arr(N, minItems=4, maxItems=4)]}, "color": SCOLOR, "font": S, "skewX": N}),
    "panel": obj({"kind": enum("plain", "box", "chamfer", "double"), "title": B, "role": ROLE}),
    "table": obj({"row_h": N, "stripe": SCOLOR, "rule": SCOLOR, "head": ROLE}),
    "radar": obj({"kind": enum("dish", "hex", "wing"), "rings": {"type": "integer", "minimum": 1, "maximum": 12}, "sweep": B, "color": SCOLOR}),
    "viewscreen": obj({"frame": enum("none", "rect", "round", "ornate"), "r": N, "width": N, "role": ROLE, "glow": c("unit")})}
add("theme-pack", obj({
    "format": {"const": 1}, "kind": {"const": "theme"}, "id": c("id"), "version": c("semver"), "title": S, "description": S,
    "needs": obj({"proto": I, "widgets": c("widgetmap")}, ["proto"]),
    "name": {"type": "string", "maxLength": 32},
    "scene": obj({"w": {"const": 1600}, "h": {"const": 900}, "fit": {"const": "contain"}}, desc="the gpu scene space; the client scales it to fit"),
    "font": obj({"family": {"type": "string", "maxLength": 64}, "weight": S,
                 "files": arr(obj({"family": S, "path": S, "weight": S}, ["family"]), maxItems=8,
                              description="hints for clients that bundle the font; a theme pack never ships font data"),
                 "tscale": {"type": "number", "minimum": 0.5, "maximum": 1.5}, "ctscale": {"type": "number", "minimum": 0.5, "maximum": 1.5}}, ["family"]),
    "type": obj({r: {"type": "number", "minimum": 8, "maximum": 96} for r in ("title", "heading", "body", "small", "tiny", "mono")}, desc="the typography scale in scene px; mono (default 16) is the monospace size that converts port.max_cols to pixels"),
    "density": {"type": "number", "minimum": 0.75, "maximum": 1.25, "description": "padding multiplier (1 = normal)"},
    "sharp": B, "bloom": c("unit"),
    "pal": obj({"normal": PALSET, "red": PALSET, "yellow": PALSET}, ["normal", "red"]),
    "alert_recolour": {"enum": ["full", "edge", "off"], "default": "full", "description": "how the theme recolours on alert (19.3): full = the whole palette switches to the red set; edge = only the frame edge/border, the alert pill (role r) and the title accent (role x); off = never. Yellow alert is edge-style in every theme. The player setting alert_recolour (theme|full|edge|off) overrides it."},
    "alert_ambient": obj({"enabled": {"type": "boolean", "default": True}, "strength": {"type": "number", "minimum": 0.05, "maximum": 0.6, "default": 0.3},
                          "scope": {"enum": ["frame", "frame+hue", "off"], "default": "frame"}},
                         desc="ship-wide alert ambience (6.17): on EVERY screen aboard (console, room, dock, away) a ship in yellow or red alert shows the alert on the frame (edge, pill, roles r and x); frame+hue also tints the frame background toward the alert colour by strength (yellow half). The player setting alert_ambient (theme|on|off) overrides it."),
    "hit_shake": obj({"enabled": {"type": "boolean", "default": True}, "scale": {"type": "number", "minimum": 0.25, "maximum": 2.0, "default": 1.0}},
                     desc="the display shakes on a Cobra.Event hit (6.18): gpu a decaying shake, cell a 1-cell jitter; scale multiplies the gpu amplitude. The player setting hit_shake (theme|on|off) overrides it."),
    "alert_pulse": obj({"enabled": {"type": "boolean", "default": True}, "period_ms": {"type": "integer", "minimum": 400, "maximum": 4000, "default": 1000},
                        "depth": {"type": "number", "minimum": 0.1, "maximum": 0.8, "default": 0.35}, "yellow": {"enum": ["gentle", "off"], "default": "gentle"}},
                       desc="red alert PULSES by default in every theme (19.3): the alert pill, the alert edge/frame and the roles r and x dim and brighten with this period (cell: at least 1000 ms, 50% duty) and depth; yellow is slower and gentler (or off); calm mode doubles the period; reduced motion is steady. The player setting alert_pulse (theme|on|off) overrides it."),
    "alert_edge": obj({"color": SCOLOR, "width": {"type": "number", "minimum": 0, "maximum": 32}, "r": N}),
    "frame": arr(TSHAPE, maxItems=256),
    "nav": obj({"items": arr(NAVITEM, maxItems=16), "x": N, "y": N, "w": N, "h": N, "dx": N, "dy": N, "r": {"oneOf": [N, arr(N, minItems=4, maxItems=4)]},
                "size": N, "align": enum("left", "center", "right"), "skewX": N, "color": SCOLOR,
                "stroke": SCOLOR, "marker": obj({"w": N, "h": N, "x": N, "y": N, "fill": SCOLOR}), "fill": SCOLOR},
               desc="the console-switch column: decoration only, never a command and never focusable"),
    "log": obj({"x": N, "y": N, "w": N, "h": N, "r": N, "role": ROLE, "size": N, "align": enum("left", "center", "right"), "skewX": N,
                "color": SCOLOR, "label": obj({"shrink": {"type": "string", "maxLength": 24}, "expand": {"type": "string", "maxLength": 24}})},
               desc="the LOG toggle's look and place (6.13.1)"),
    "alert_control": obj({"x": N, "y": N, "w": N, "h": N, "r": N, "size": N, "role": ROLE, "align": enum("left", "center", "right"), "color": SCOLOR,
                          "style": enum("pill", "plain"), "label": TEMPLATE}, ["x", "y", "w", "h"],
                         desc="the alert control in the frame (6.15): an interactive pill showing the current alert (green/yellow/red) that opens GREEN/YELLOW/RED choices and sends alert.set; at least 80 x 28, inside the scene, outside the expanded textport rectangle"),
    "port": obj({"side": {"enum": ["left", "right"], "default": "left", "description": "which side the TEXT sits on in the authored side layout (default left: the widgets are a column on the right); the player setting textport_layout right mirrors it"},
                 "max_cols": {"type": "integer", "minimum": 60, "maximum": 120, "default": 80, "description": "width cap of the side-layout textport in text columns (the game output is formatted for about 78); the rest of the width goes to the widget column"},
                 "compact": RECT, "rect": RECT, "expanded": RECT,
                 "frame": obj({"role": ROLE, "r": N, "width": N, "glow": c("unit"), "inset": N})},
                ["compact", "rect", "expanded"],
                desc="the textport in the SIDE layout (wide windows: text on the left, one widget column on the right): compact (the theme's small size), rect (balanced, the default) and expanded; they MUST satisfy the 6.13.1 floors and the max_cols cap; frame is decoration outside the computed rectangle"),
    "stacked": obj({"port": obj({"compact": RECT, "rect": RECT, "expanded": RECT}, ["compact", "rect", "expanded"]), "content": obj({"rect": RECT}, ["rect"]),
                    "slots": mp(RECT, r"^(picture|plot|data|controls|log)(#[0-9]{1,2})?$"),
                    "arrange": mp(obj({"slots": mp(RECT, r"^[a-z][a-z-]*#[0-9]{1,2}$"), "order": arr({"type": "string", "pattern": r"^[a-z][a-z-]*(#[0-9]{1,2})?$"}, maxItems=32)}), r"^std\.[a-z]+$")},
                   ["port", "content"], desc="the STACKED layout (narrow windows: panels above, text below), used when textport_layout resolves to stacked"),
    "status": arr(obj({"x": N, "y": N, "text": TEXT, "size": N, "align": enum("left", "center", "right"), "role": ROLE}, ["text"]), maxItems=16),
    "content": obj({"rect": RECT}),
    "slots": mp(RECT, r"^(picture|plot|data|controls|log)(#[0-9]{1,2})?$"),
    "widgets": obj(WSKIN),
    "arrange": mp(obj({"slots": mp(RECT, r"^[a-z][a-z-]*#[0-9]{1,2}$"), "order": arr({"type": "string", "pattern": r"^[a-z][a-z-]*(#[0-9]{1,2})?$"}, maxItems=32)}),
                  r"^std\.[a-z]+$"),
    "motion": obj({"calm": {"type": "number", "minimum": 0, "maximum": 1, "description": "speed factor in calm mode"}, "alert_ms": {"type": "integer", "minimum": 0, "maximum": 5000}}),
    "effects": mp(c("unit"), r"^(bloom|crt|cloak_shimmer|vignette|grain)$"),
    "cell": CELL, "rendition": enum("gpu", "cell"), "created": c("ts")},
    ["format", "kind", "id", "version", "needs", "pal"], extra={"anyOf": [{"required": ["port"]}, {"required": ["cell"]}], "dependentRequired": {"port": ["log", "stacked", "alert_control"]}}), "CMCP theme pack (format 1): a look as data. One theme id carries a gpu part (scene, frame, nav, log, port, ...) and a cell part; a rendition file carries only one of them (`rendition`).")
index["documents"]["theme-pack"] = "theme-pack.json"

adsr = obj({"peak": c("value"), "a": N, "d": N, "s": c("value"), "r": N}, ["peak"])
curve = obj({"start": c("value"), "end": c("value"), "curve": enum("lin", "exp"), "time": N}, ["start"])
voice = {"oneOf": [
    obj({"type": {"const": "osc"}, "wave": enum("sine", "square", "saw", "triangle"), "freq": curve, "amp": adsr,
         "detune_cents": c("value"), "delay": N, "pan": c("value"), "gain": c("value"),
         "lfo": obj({"target": enum("freq", "amp", "cutoff"), "rate": c("value"), "depth": c("value"), "wave": enum("sine", "triangle", "square")}, ["target", "rate", "depth"])},
        ["type", "wave", "freq", "amp"]),
    obj({"type": {"const": "noise"}, "color": enum("white", "pink", "brown"),
         "filter": obj({"type": enum("lowpass", "highpass", "bandpass"), "cutoff": curve, "q": c("value")}, ["type", "cutoff"]),
         "amp": adsr, "delay": N, "pan": c("value"), "gain": c("value"),
         "lfo": obj({"target": enum("amp", "cutoff"), "rate": c("value"), "depth": c("value"), "wave": enum("sine", "triangle", "square")}, ["target", "rate", "depth"])},
        ["type", "color", "amp"]),
]}
RECIPE = obj({
    "format": {"const": 1}, "id": c("id"),
    "duration": {"type": "number", "minimum": 0.05, "maximum": 10},
    "loop": B,
    "voices": arr(voice, minItems=1, maxItems=8),
    "master": obj({"gain": c("value"), "pan": c("value")}),
    "vary": obj({"pitch_cents": arr(N, minItems=2, maxItems=2), "time_pct": arr(N, minItems=2, maxItems=2),
                 "gain_db": arr(N, minItems=2, maxItems=2), "seed": {"oneOf": [{"const": "event"}, {"type": "integer"}]}}),
    "params": mp(obj({"min": N, "max": N, "default": N, "doc": S}), r"^[a-z][a-z0-9_]{0,31}$")},
    ["format", "id", "duration", "voices"])
add("sound-recipe", RECIPE, "CMCP sound recipe (data-only synth patch, format 1)")
index["documents"]["sound-recipe"] = "sound-recipe.json"

SOUND_REF = {"recipe": c("id"), "sample": c("id")}
SOUND_STAGE = obj(dict(SOUND_REF, **{
    "at_s": {"type": "number", "minimum": 0, "maximum": 3600, "description": "seconds after the event started; the stage replaces the previous one then"},
    "loop": B, "gain": {"type": "number", "minimum": 0, "maximum": 1}, "crossfade_ms": {"type": "integer", "minimum": 0, "maximum": 5000}}),
    ["at_s"], extra={"anyOf": [{"required": ["recipe"]}, {"required": ["sample"]}]})
SOUND_OPTION = {"oneOf": [
    obj(dict(SOUND_REF, **{"when": obj({"param": c("ident"), "in": arr({"type": ["string", "number", "boolean"]}, minItems=1)}, ["param", "in"])}),
        extra={"anyOf": [{"required": ["recipe"]}, {"required": ["sample"]}]}),
    obj({"stages": arr(SOUND_STAGE, minItems=1, maxItems=8),
         "on_stop": obj(SOUND_REF, extra={"anyOf": [{"required": ["recipe"]}, {"required": ["sample"]}]}),
         "when": obj({"param": c("ident"), "in": arr({"type": ["string", "number", "boolean"]}, minItems=1)}, ["param", "in"])}, ["stages"]),
]}
SOUNDMAP = {"type": "object", "properties": {
    "events": mp(arr(SOUND_OPTION, minItems=1, maxItems=6), r"^[a-z][a-z0-9_]{0,31}$")}, "required": ["events"],
    "description": "event id -> preference-ordered options. An option is {recipe|sample}, optionally guarded by when{param,in}, or a staged option "
                   "{stages[], on_stop}. The first option whose guard matches and whose assets are usable wins."}
files["sound-map.json"] = {"$schema": DRAFT, "$id": BASE + "sound-map.json", "title": "CMCP sound map", **SOUNDMAP}
add("sound-pack", obj({
    "format": {"const": 1}, "id": c("id"), "version": c("semver"), "title": S, "license": S,
    "files": mp(obj({"sha256": c("sha256"), "size": {"type": "integer", "minimum": 1, "maximum": 2097152},
                     "format": enum("ogg", "wav"), "duration_ms": {"type": "integer", "minimum": 1, "maximum": 60000},
                     "loop": B, "channels": enum(1, 2), "rate": I,
                     "source": {"type": "string", "description": "where it came from: a URL, or 'generated' for our own synthesised files"},
                     "author": S, "license": {"type": "string", "description": "SPDX identifier, e.g. CC0-1.0, CC-BY-4.0"}, "license_url": S, "attribution": S},
                    ["sha256", "size", "format", "duration_ms", "source", "author", "license"]), r"^[A-Za-z0-9_.-]{1,64}$"),
    "recipes": mp({"$ref": BASE + "sound-recipe.json"}, r"^[A-Za-z0-9_.-]{1,64}$"),
    "events": SOUNDMAP["properties"]["events"]}, ["format", "id", "version", "files", "events"]),
    "CMCP sound pack manifest (format 1)")
index["documents"]["sound-pack"] = "sound-pack.json"

LOCALFILE = {"type": "string", "pattern": r"^(?!/)(?!.*(^|/)\.\.(/|$))[A-Za-z0-9_][A-Za-z0-9_./ -]{0,127}\.(wav|ogg|mp3|flac)$",
             "description": "path relative to the player's local sound folder, '/' separators, no '..', no leading '/', extension wav|ogg|mp3|flac"}
ERA_REF = {"file": LOCALFILE, "files": arr(LOCALFILE, minItems=1, maxItems=8, description="variants; the client may pick any that exists")}
ERA_ANY = {"anyOf": [{"required": ["file"]}, {"required": ["files"]}]}
ERA_STAGE = obj(dict(ERA_REF, **{"at_s": {"type": "number", "minimum": 0, "maximum": 3600}, "loop": B,
                                "volume": {"type": "number", "minimum": 0, "maximum": 1}, "crossfade_ms": {"type": "integer", "minimum": 0, "maximum": 5000}}),
                ["at_s"], extra=ERA_ANY)
ERA_OPTION = {"oneOf": [
    obj(dict(ERA_REF, **{"loop": B, "volume": {"type": "number", "minimum": 0, "maximum": 1},
                         "when": obj({"param": c("ident"), "in": arr({"type": ["string", "number", "boolean"]}, minItems=1)}, ["param", "in"])}), extra=ERA_ANY),
    obj({"stages": arr(ERA_STAGE, minItems=1, maxItems=8), "on_stop": obj(ERA_REF, extra=ERA_ANY),
         "when": obj({"param": c("ident"), "in": arr({"type": ["string", "number", "boolean"]}, minItems=1)}, ["param", "in"])}, ["stages"]),
]}
add("era-map", obj({
    "format": {"const": 1}, "id": c("ident"), "title": S,
    "folder": {"type": "string", "pattern": r"^[a-z][a-z0-9_]{0,31}$", "description": "conventional sub-folder of the local sound folder"},
    "notes": S, "events": mp(arr(ERA_OPTION, minItems=1, maxItems=6), r"^[a-z][a-z0-9_]{0,31}$"),
    "unmapped": arr(c("ident"), description="events the map deliberately leaves out (informational)"),
    "confidence": mp({"type": "number", "minimum": 0, "maximum": 1}, r"^[a-z][a-z0-9_]{0,31}$")},
    ["format", "id", "events"]),
    "CMCP era sound map: event -> file names in the player's own local sound folder. Contains no audio.")
index["documents"]["era-map"] = "era-map.json"

add("cmcp-index", obj({
    "format": {"const": 1}, "game": S, "generated": c("ts"),
    "packs": arr(c("packref")), "sounds": arr(c("packref"))}, ["format", "packs"]),
    "/cmcp/v1/index.json: optional listing of packs and sound packs (Cobra.Welcome carries the same entries)")
index["documents"]["cmcp-index"] = "cmcp-index.json"

# ----------------------------------------------------------------------------- write

os.makedirs(OUT, exist_ok=True)
for fn, body in files.items():
    with open(os.path.join(OUT, fn), "w") as f:
        json.dump(body, f, indent=2, ensure_ascii=False)
        f.write("\n")
with open(os.path.join(OUT, "index.json"), "w") as f:
    json.dump(index, f, indent=2)
    f.write("\n")
print("wrote %d schema files + index.json" % len(files))
