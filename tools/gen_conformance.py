#!/usr/bin/env python3
"""Generate conformance/*.json. The EXPECTED values are written by hand below (literals); tools/validate.py runs the
reference helpers against them, so a disagreement means either the vector or the reference is wrong, never silently both.

    python3 tools/gen_conformance.py && python3 tools/validate.py
"""
import json
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cmcp_ref import encode_frame  # noqa: E402

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
OUT = os.path.join(ROOT, "conformance")
os.makedirs(OUT, exist_ok=True)


def dump(name, obj):
    with open(os.path.join(OUT, name), "w") as f:
        json.dump(obj, f, indent=1, ensure_ascii=False)
        f.write("\n")


def hx(b):
    return " ".join("%02x" % x for x in b)


def raw_frame(body: bytes, end=b"\xff\xf0"):
    return b"\xff\xfa\xc9" + body + end


# ------------------------------------------------------------------------------------------------ frames.json
V = []


def vec(name, desc, hexstr, expect, encode=None, **kw):
    v = {"name": name, "desc": desc, "hex": hexstr, "expect": expect}
    if encode:
        v["encode"] = encode
    v.update(kw)
    V.append(v)


f = encode_frame("Cobra.Server", {"proto": [1], "server": "Evennia", "max": 16384})
vec("server-offer", "A normal frame. Body is the package name, one space, compact JSON.", hx(f),
    [{"package": "Cobra.Server", "payload": {"proto": [1], "server": "Evennia", "max": 16384}}],
    encode={"package": "Cobra.Server", "payload": {"proto": [1], "server": "Evennia", "max": 16384}})
f = encode_frame("Core.Ping", None, has_payload=False)
vec("no-payload", "A package with no payload: no space, no JSON.", hx(f), [{"package": "Core.Ping", "payload": None}], encode={"package": "Core.Ping"})
f = encode_frame("Core.Supports.Set", ["Cobra 1"])
vec("array-payload", "The payload may be any JSON value; Core.Supports.Set carries an array.", hx(f),
    [{"package": "Core.Supports.Set", "payload": ["Cobra 1"]}], encode={"package": "Core.Supports.Set", "payload": ["Cobra 1"]})
f = encode_frame("Cobra.Event", {"type": "notice", "text": "Warp 9 \U0001F680 engaged"})
vec("utf8-f0-byte", "The emoji is UTF-8 F0 9F 9A 80: byte F0 equals SE but is NOT preceded by IAC, so it is data. Decoders MUST look for the pair IAC SE.",
    hx(f), [{"package": "Cobra.Event", "payload": {"type": "notice", "text": "Warp 9 \U0001F680 engaged"}}],
    encode={"package": "Cobra.Event", "payload": {"type": "notice", "text": "Warp 9 \U0001F680 engaged"}})
f = encode_frame("Cobra.Hello", {"proto": 1, "client": {"name": "x", "version": "1", "kind": "gui"}})
vec("two-frames-and-noise", "Two frames with ordinary text and a telnet NOP between them: other traffic is ignored by the GMCP decoder.",
    hx(b"hello\r\n" + f + b"\xff\xf1" + encode_frame("Cobra.Bye", {"reason": "client_request"}) + b"tail"),
    [{"package": "Cobra.Hello", "payload": {"proto": 1, "client": {"name": "x", "version": "1", "kind": "gui"}}},
     {"package": "Cobra.Bye", "payload": {"reason": "client_request"}}])
vec("whitespace-only-payload", "A trailing space with nothing after it is the same as no payload.", hx(raw_frame(b"Core.Ping ")),
    [{"package": "Core.Ping", "payload": None}])
vec("scalar-payload", "A bare JSON string is a valid payload.", hx(raw_frame(b'Cobra.Event "x"')), [{"package": "Cobra.Event", "payload": "x"}])
vec("oversize-then-recover", "Body longer than the negotiated max (64 here): one too_large error, then the next frame still decodes.",
    hx(raw_frame(b"Cobra.Event " + b'{"text":"' + b"a" * 100 + b'"}') + encode_frame("Cobra.Bye", {"reason": "client_request"})),
    [{"error": "too_large"}, {"package": "Cobra.Bye", "payload": {"reason": "client_request"}}], max=64)
dump("frames.json", {"description": "Byte-exact GMCP frame vectors. 'hex' is the byte stream; 'expect' is what a decoder yields; 'encode' (when present) is the canonical encoding an encoder SHOULD produce for byte-for-byte comparison (compact JSON, UTF-8 unescaped, key order as given). 'max' is the body limit in bytes (default 16384).",
                      "vectors": V})

M = []


def mal(name, desc, body, expect, end=b"\xff\xf0", **kw):
    h = body if isinstance(body, bytes) and body[:2] == b"\xff\xfa" else raw_frame(body, end)
    M.append(dict(name=name, desc=desc, hex=hx(h), expect_errors=expect, **kw))


mal("bad-json", "JSON that does not parse: the message is dropped, the connection and CMCP state are unaffected.", b"Cobra.Hello {not json}", ["bad_json"])
mal("lowercase-package", "Package names must match ^[A-Z][a-z0-9]*(\\.[A-Z][a-z0-9]*)*$.", b'cobra.hello {}', ["bad_package"])
mal("underscore-package", "Underscores are not allowed (they would not survive Evennia's name mapping).", b'Cobra_Hello {}', ["bad_package"])
mal("camelcase-package", "Capitals inside a segment are not allowed.", b'Cobra.PackGet {}', ["bad_package"])
mal("empty-body", "IAC SB 201 IAC SE with nothing inside.", b"", ["bad_package"])
mal("long-package", "Package names are at most 64 bytes.", b"Cobra." + b"A" * 70 + b" {}", ["bad_package"])
mal("invalid-utf8", "Bytes C3 28 are not valid UTF-8.", b"Cobra.Event {\"text\":\"\xc3\x28\"}", ["bad_utf8"])
mal("undoubled-ff", "FF FF inside the body is one 0xFF byte after un-doubling, and 0xFF is never valid UTF-8.", b"Cobra.Event {\"text\":\"\xff\xff\"}", ["bad_utf8"])
M.append({"name": "truncated", "desc": "The stream ends before IAC SE: report truncated; the partial frame is discarded.",
          "hex": hx(b"\xff\xfa\xc9" + b'Cobra.Hello {"proto":1'), "expect_errors": ["truncated"]})
M.append({"name": "iac-inside-subneg", "desc": "IAC followed by anything but IAC or SE inside the subnegotiation is a protocol error: drop the frame.",
          "hex": hx(b"\xff\xfa\xc9" + b"Cobra.Hello {}" + b"\xff\xf1" + b"\xff\xf0"), "expect_errors": ["bad_subneg"]})
mal("too-large", "Longer than max=64.", b"Cobra.Event " + b'{"text":"' + b"b" * 80 + b'"}', ["too_large"], max=64)
dump("malformed.json", {"description": "Frame-level malformed input. Behaviour: the bad frame is dropped, no CMCP state changes, no reply is sent (there is no id to reply to), the error is logged at debug level. Message-level errors (valid JSON, wrong shape) are handled by the receiver of that message as described in spec/04.",
                        "vectors": M})

# ------------------------------------------------------------------------------------------------ expr.json
D = {"Space.Damage.Stat": {"hull": {"cur": 806.16, "max": 875.0}, "systems": {"Port_Nacelle": {"cur": 86.4, "max": 100.0}}},
     "Space.Power": {"pools": {"main_w": 5400000000.0, "total_w": 6400000000.0}, "groups": {"6": {"name": "Warp", "pct": 55}}},
     "Space.Tractor": {"lock": None, "destination": None},
     "Space.Ops.Stat": {"hatch": "closed", "docking_doors": "not_present"}}
E = []


def ex(name, expr, value=None, data=None, scopes=None, error=False):
    v = {"name": name, "expr": expr}
    if error:
        v["error"] = True
    else:
        v["value"] = value
    if data is not None:
        v["data"] = data
    if scopes is not None:
        v["scopes"] = scopes
    E.append(v)


ex("int-math", "1+2*3", 7)
ex("float-division", "7/2", 3.5)
ex("parens", "(1+2)*3", 9)
ex("ref-number", "@Space.Damage.Stat:hull.cur", 806.16, D)
ex("ref-quoted-key", "@Space.Damage.Stat:systems.Port_Nacelle.cur", 86.4, D)
ex("ref-missing-is-null", "@Space.Damage.Stat:hull.nope", None, D)
ex("ref-missing-package-is-null", "@Space.Nothing:a.b", None, D)
ex("null-propagates", "1 + @Space.Tractor:lock", None, D)
ex("pct", "pct(@Space.Damage.Stat:hull.cur, @Space.Damage.Stat:hull.max)", 100.0 * 806.16 / 875.0, D)
ex("division-by-zero-is-null", "5 / 0", None)
ex("has-null", "has(@Space.Tractor:lock)", False, D)
ex("has-value", "has(@Space.Damage.Stat:hull.cur)", True, D)
ex("ternary", "has(@Space.Tractor:lock) ? 'locked' : 'none'", "none", D)
ex("string-concat", "'Hatch: ' + upper(@Space.Ops.Stat:hatch)", "Hatch: CLOSED", D)
ex("string-number-concat", "'x' + 5", "x5")
ex("fmt-round-half-up", "fmt(806.16, 1)", "806.2")
ex("fmt-pad", "fmt(5, 1)", "5.0")
ex("fmt-zero-decimals", "fmt(86.5, 0)", "87")
ex("si-giga", "si(@Space.Power:pools.main_w, 'W')", "5.4 GW", D)
ex("si-mega", "si(350000000, 'W')", "350 MW")
ex("si-zero", "si(0, 'W')", "0 W")
ex("si-carry", "si(999900, 'W')", "1 MW")
ex("si-three-digits", "si(3856000000, 'W')", "3.86 GW")
ex("get-key", "get(@Space.Power:groups, 6)", {"name": "Warp", "pct": 55}, D)
ex("get-with-scope", "get(get(@Space.Power:groups, $ui.group), 'name')", "Warp", D, {"ui": {"group": "6"}})
ex("path-numeric-segment", "@Space.Power:groups.6.pct", 55, D)
ex("local-scope", "$row.cur / $row.max", 0.5, scopes={"row": {"cur": 50.0, "max": 100.0}})
ex("ctx-local-the-active-context", "coalesce($ctx.name, 'ABOARD')", "Bridge", scopes={"ctx": {"key": "room:shiproom", "kind": "room", "name": "Bridge"}})
ex("ctx-local-without-a-name", "coalesce($ctx.name, 'ABOARD')", "ABOARD", scopes={"ctx": {"key": "room:shiproom", "kind": "room"}})
ex("compare-null-false", "@Space.Tractor:lock > 1", False, D)
ex("null-equals-null", "null == @Space.Tractor:lock", True, D)
ex("not-has", "!has(@Space.Tractor:lock)", True, D)
ex("and-true", "true && true", True)
ex("and-non-boolean-is-false", "1 && true", False)
ex("or-short", "true || 1/0", True)
ex("clamp", "clamp(150, 0, 100)", 100)
ex("unary-minus", "-@Space.Damage.Stat:hull.cur", -806.16, D)
ex("equal-int-float", "1 == 1.0", True)
ex("equal-strings", "'a' == 'a'", True)
ex("string-compare", "'a' < 'b'", True)
ex("round-half-up", "round(2.5)", 3)
ex("round-digits", "round(86.45, 1)", 86.5)
ex("coalesce", "coalesce(@Space.Tractor:lock, 'none')", "none", D)
ex("len-string", "len('abcd')", 4)
ex("nested-parens-ok", "((((1))))", 1)
ex("err-unknown-function", "system('ls')", error=True)
ex("err-unbalanced", "(1+2", error=True)
ex("err-empty-ref-path", "@Space.Damage.Stat:", error=True)
ex("err-trailing", "1 2", error=True)
ex("err-too-long", "1+" * 300 + "1", error=True)
ex("err-too-deep", "(" * 20 + "1" + ")" * 20, error=True)
ex("err-assignment", "a = 1", error=True)
ex("err-bad-token", "1 # 2", error=True)
dump("expr.json", {"description": "Expression-language vectors (spec/06). 'value' is the exact result including its JSON type (7 is an integer, 3.5 a number, null is JSON null); 'error' means the expression MUST be rejected when the pack is loaded.",
                   "vectors": E})

# ------------------------------------------------------------------------------------------------ seq.json / scenarios.json
SH = "ss-booty-king"


def ship(id=SH, epoch=1, ai=False, pack=None, empire="federation", name="SS Booty King"):
    s = {"id": id, "name": name, "class": "Marauder", "empire": empire, "epoch": epoch, "ai": ai}
    if pack:
        s["pack"] = {"id": pack, "version": "1.0.0", "sha256": "ab" * 32}
    return s


def console(rev, sh, cid="operations", subs=("Space.Power",), readonly=False, commands=("dmg.assign",), screen="std.operations"):
    p = {"rev": rev, "ship": sh, "console": ({"id": cid, "name": cid.title() + " Console"} if cid else None),
         "subscribe": [{"pkg": s} for s in subs], "commands": list(commands), "screen": screen}
    if readonly:
        p["readonly"] = True
    return ["Cobra.Console", p]


def d(pkg, seq, dd, full=False, ship_id=SH, epoch=1):
    return [pkg, {"seq": seq, "ship": ship_id, "epoch": epoch, "full": full, "d": dd}]


SEQ = []


def sc(name, desc, steps, store):
    store.append({"name": name, "desc": desc, "steps": steps})


C1 = console(1, ship())
OPEN = {"msg": C1, "expect": ["reset_ship", "show:std.operations"]}
sc("in-order", "Full then consecutive deltas apply; the state is the merge.", [
    OPEN,
    {"msg": d("Space.Power", 1, {"pools": {"main_w": 5.4e9}, "components": {"pct": 60}}, True), "expect": ["apply_full"]},
    {"msg": d("Space.Power", 2, {"components": {"pct": 61}}), "expect": ["apply_delta"]},
    {"msg": d("Space.Power", 3, {"pools": {"main_w": 5.0e9}}), "expect": ["apply_delta"],
     "state": {"Space.Power": {"pools": {"main_w": 5.0e9}, "components": {"pct": 61}}}}], SEQ)
sc("duplicate-and-old", "A delta at or below the last applied seq is ignored without a resync.", [
    OPEN,
    {"msg": d("Space.Power", 1, {"a": 1}, True), "expect": ["apply_full"]},
    {"msg": d("Space.Power", 2, {"a": 2}), "expect": ["apply_delta"]},
    {"msg": d("Space.Power", 2, {"a": 9}), "expect": ["ignore_old"], "state": {"Space.Power": {"a": 2}}},
    {"msg": d("Space.Power", 1, {"a": 8}), "expect": ["ignore_old"], "state": {"Space.Power": {"a": 2}}}], SEQ)
sc("gap-triggers-resync", "A gap discards deltas and asks once; deltas are dropped until a full arrives; the full answer continues the numbering.", [
    OPEN,
    {"msg": d("Space.Power", 1, {"a": 1}, True), "expect": ["apply_full"]},
    {"msg": d("Space.Power", 3, {"a": 3}), "expect": ["drop", "send_resync"], "state": {"Space.Power": {"a": 1}}},
    {"msg": d("Space.Power", 4, {"a": 4}), "expect": ["drop"]},
    {"msg": d("Space.Power", 5, {"a": 5, "b": 1}, True), "expect": ["apply_full"], "state": {"Space.Power": {"a": 5, "b": 1}}},
    {"msg": d("Space.Power", 6, {"a": 6}), "expect": ["apply_delta"], "state": {"Space.Power": {"a": 6, "b": 1}}}], SEQ)
sc("delta-before-full", "A delta with no snapshot yet is dropped and a resync is requested.", [
    OPEN, {"msg": d("Space.Power", 1, {"a": 1}), "expect": ["drop", "send_resync"]}], SEQ)
sc("unsubscribed-dropped", "A package that is not in the active set is dropped even if well-formed.", [
    OPEN, {"msg": d("Space.Nav", 1, {"speed_mps": 0.0}, True), "expect": ["drop_unsubscribed"]}], SEQ)
sc("ship-status-always", "Space.Ship.Status is allowed with every console and with none.", [
    OPEN, {"msg": d("Space.Ship.Status", 1, {"name": "SS Booty King", "alert": "green", "hull": {"cur": 1, "max": 1}}, True), "expect": ["apply_full"]}], SEQ)
sc("merge-patch-null-deletes", "RFC 7386: a null value deletes the key; arrays and scalars replace.", [
    {"msg": console(1, ship(), subs=("Space.Contacts",)), "expect": ["reset_ship", "show:std.operations"]},
    {"msg": d("Space.Contacts", 1, {"contacts": {"11": {"cid": 11}, "15": {"cid": 15}}}, True), "expect": ["apply_full"]},
    {"msg": d("Space.Contacts", 2, {"contacts": {"15": None, "3": {"cid": 3}}}), "expect": ["apply_delta"],
     "state": {"Space.Contacts": {"contacts": {"11": {"cid": 11}, "3": {"cid": 3}}}}}], SEQ)
sc("snapshot-replaces-everything", "A full snapshot replaces the old state; keys absent from it are gone.", [
    OPEN,
    {"msg": d("Space.Power", 1, {"a": 1, "b": 2}, True), "expect": ["apply_full"]},
    {"msg": d("Space.Power", 2, {"b": 3, "c": 4}, True), "expect": ["apply_full"], "state": {"Space.Power": {"b": 3, "c": 4}}}], SEQ)
dump("seq.json", {"description": "Sequence and resync vectors (spec/03). Each step feeds one message to a client model; 'expect' is the exact list of actions; 'state' (optional) is the model's document for a package afterwards.",
                  "scenarios": SEQ})

SCN = []
A, B_, C_, Dd = "ss-booty-king", "kdf-bortas", "rom-valdore", "fer-daimon"
sc("hop-between-four-ships", "Board each empire's ship in turn and come back. Old-ship messages that arrive late are dropped; every hop resets state and re-checks the ship's pack.", [
    {"msg": console(1, ship(A, 1, pack="fspace-federation", empire="federation"), screen="fspace-federation/operations"),
     "expect": ["reset_ship", "show:fspace-federation/operations", "need_pack:fspace-federation"]},
    {"msg": d("Space.Power", 1, {"pools": {"main_w": 5.4e9}}, True, A, 1), "expect": ["apply_full"]},
    {"msg": console(2, ship(B_, 2, pack="fspace-klingon", empire="klingon", name="IKV Bortas"), cid="tactical", subs=("Space.Power",), commands=("weapon.fire",), screen="fspace-klingon/tactical"),
     "expect": ["reset_ship", "show:fspace-klingon/tactical", "need_pack:fspace-klingon"], "state": {"Space.Power": None}},
    {"msg": d("Space.Power", 42, {"pools": {"main_w": 1.0}}, False, A, 1), "expect": ["drop_stale"]},
    {"msg": d("Space.Power", 1, {"pools": {"main_w": 8.0e9}}, True, B_, 2), "expect": ["apply_full"], "state": {"Space.Power": {"pools": {"main_w": 8.0e9}}}},
    {"msg": console(3, ship(C_, 3, pack="fspace-romulan", empire="romulan", name="RSS Valdore"), screen="fspace-romulan/operations", subs=("Space.Power",)),
     "expect": ["reset_ship", "show:fspace-romulan/operations", "need_pack:fspace-romulan"]},
    {"msg": d("Space.Power", 2, {"pools": {"main_w": 2.0}}, False, B_, 2), "expect": ["drop_stale"]},
    {"msg": console(4, ship(Dd, 4, pack="fspace-ferengi", empire="ferengi", name="FMV Daimon"), screen="fspace-ferengi/operations", subs=("Space.Power",)),
     "expect": ["reset_ship", "show:fspace-ferengi/operations", "need_pack:fspace-ferengi"]},
    {"msg": console(5, ship(A, 5, pack="fspace-federation", empire="federation"), screen="fspace-federation/operations", subs=("Space.Power",)),
     "expect": ["reset_ship", "show:fspace-federation/operations", "need_pack:fspace-federation"]},
    {"msg": d("Space.Power", 43, {"pools": {"main_w": 3.0}}, False, A, 1), "expect": ["drop_stale"]},
    {"msg": d("Space.Power", 1, {"pools": {"main_w": 5.4e9}}, True, A, 5), "expect": ["apply_full"], "state": {"Space.Power": {"pools": {"main_w": 5.4e9}}}}], SCN)
sc("ai-takeover-while-screen-open", "AI mode makes the open screen read-only without closing it; data keeps flowing; commands are not offered; handing control back re-enables them.", [
    {"msg": console(1, ship(B_, 2, pack="fspace-klingon", empire="klingon"), cid="tactical", subs=("Space.Weapons",), commands=("weapon.fire", "target.lock"), screen="fspace-klingon/tactical"),
     "expect": ["reset_ship", "show:fspace-klingon/tactical", "need_pack:fspace-klingon"], "can_send": {"weapon.fire": True, "dmg.assign": False}},
    {"msg": d("Space.Weapons", 1, {"mounts": {}}, True, B_, 2), "expect": ["apply_full"]},
    {"msg": console(2, ship(B_, 2, ai=True, pack="fspace-klingon", empire="klingon"), cid="tactical", subs=("Space.Weapons",), readonly=True, commands=(), screen="fspace-klingon/tactical"),
     "expect": ["show:fspace-klingon/tactical", "need_pack:fspace-klingon"], "can_send": {"weapon.fire": False}},
    {"msg": d("Space.Weapons", 2, {"mounts": {"Fore_Phaser_1": {"state": "firing"}}}, False, B_, 2), "expect": ["apply_delta"]},
    {"msg": console(3, ship(B_, 2, ai=False, pack="fspace-klingon", empire="klingon"), cid="tactical", subs=("Space.Weapons",), commands=("weapon.fire",), screen="fspace-klingon/tactical"),
     "expect": ["show:fspace-klingon/tactical", "need_pack:fspace-klingon"], "can_send": {"weapon.fire": True}}], SCN)
sc("console-taken-by-someone-else", "Another player takes the console: the screen stays, read-only, with their name; unmanning ends the stream of that console's packages.", [
    {"msg": console(1, ship(), subs=("Space.Power", "Space.Ops.Stat"), commands=("power.set",)), "expect": ["reset_ship", "show:std.operations"], "can_send": {"power.set": True}},
    {"msg": console(2, ship(), subs=("Space.Ops.Stat",), readonly=True, commands=()), "expect": ["drop_state:Space.Power", "show:std.operations"], "can_send": {"power.set": False}},
    {"msg": console(3, ship(), cid=None, subs=(), commands=()), "expect": ["drop_state:Space.Ops.Stat", "show:none"], "can_send": {"power.set": False}}], SCN)
sc("old-console-rev-ignored", "Cobra.Console messages are applied in rev order; an older rev that arrives late is ignored.", [
    {"msg": console(5, ship()), "expect": ["reset_ship", "show:std.operations"]},
    {"msg": console(4, ship(), cid=None), "expect": ["ignore_old_console"], "can_send": {"dmg.assign": True}}], SCN)
dump("scenarios.json", {"description": "Multi-ship scenarios (spec/16): hopping between the four empire ships, AI takeover while a screen is open, console taken by another player. Same step format as seq.json, plus 'can_send' (what the UI may offer after the step).",
                        "scenarios": SCN})

# ------------------------------------------------------------------------------------------------ handshake.json
H = []


def hs(name, desc, steps, **kw):
    H.append(dict(name=name, desc=desc, steps=steps, **kw))


HELLO = {"proto": 1, "client": {"name": "SquatClient", "version": "0.0.3", "kind": "gui"}}
hs("server-normal", "GMCP on, client declares Cobra 1, server offers, client says Hello, server answers Welcome.", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Hello", "payload": {"client": "SquatClient", "version": "0.0.3"}, "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [["Cobra.Server", {"proto": [1]}]], "state": "offered"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": HELLO, "sends": [["Cobra.Welcome", {"proto": 1}]], "state": "ready"}])
hs("client-normal", "The client's view of the same exchange.", [
    {"to": "client", "telnet": "will_gmcp", "sends": [["Core.Hello"], ["Core.Supports.Set", ["Cobra 1"]]], "state": "declared"},
    {"to": "client", "pkg": "Cobra.Server", "payload": {"proto": [1], "server": "Evennia", "max": 16384}, "sends": [["Cobra.Hello", {"proto": 1}]], "state": "hello_sent"},
    {"to": "client", "pkg": "Cobra.Welcome", "payload": {"proto": 1, "session": "s1", "packages": [], "commands": []}, "sends": [], "state": "ready"}])
hs("stock-client-unaffected", "A stock GMCP client declares other packages: the server stays OFF and sends nothing, even if the client misbehaves and sends Cobra.* anyway.", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Char 1", "Room 1", "Comm 1"], "sends": [], "state": "off"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": HELLO, "sends": [], "state": "off"},
    {"to": "server", "pkg": "Cobra.Cmd", "payload": {"id": 1, "cmd": "dmg.assign"}, "sends": [], "state": "off"}])
hs("client-says-dont", "IAC DONT GMCP: CMCP is off for the connection.", [
    {"to": "server", "telnet": "dont_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [], "state": "off"}])
hs("no-gmcp-negotiation", "The client never answers IAC WILL GMCP (silence): the server treats GMCP as off.", [
    {"to": "server", "telnet": "timeout_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [], "state": "off"}])
hs("no-common-version-server", "Hello for a version the server does not speak: Bye, CMCP closed for the connection.", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [["Cobra.Server"]], "state": "offered"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": dict(HELLO, proto=2), "sends": [["Cobra.Bye", {"reason": "no_common_version"}]], "state": "closed"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": HELLO, "sends": [], "state": "closed"}])
hs("no-common-version-client", "The client speaks only proto 2: it answers Cobra.Server with Bye.", [
    {"to": "client", "telnet": "will_gmcp", "sends": [["Core.Hello"], ["Core.Supports.Set"]], "state": "declared"},
    {"to": "client", "pkg": "Cobra.Server", "payload": {"proto": [1]}, "sends": [["Cobra.Bye", {"reason": "no_common_version"}]], "state": "closed"}],
   client_protos=[2])
hs("highest-common", "Server speaks 1 and 2, client 1 to 3: proto 2 is chosen.", [
    {"to": "client", "telnet": "will_gmcp", "sends": [["Core.Hello"], ["Core.Supports.Set"]], "state": "declared"},
    {"to": "client", "pkg": "Cobra.Server", "payload": {"proto": [1, 2]}, "sends": [["Cobra.Hello", {"proto": 2}]], "state": "hello_sent"}],
   client_protos=[1, 2, 3])
hs("cmd-before-hello", "A command arriving while only the offer has been made gets not_ready (and only then, never to an OFF connection).", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [["Cobra.Server"]], "state": "offered"},
    {"to": "server", "pkg": "Cobra.Cmd", "payload": {"id": 1, "cmd": "dmg.assign"}, "sends": [["Cobra.Error", {"code": "not_ready"}]], "state": "offered"}])
hs("re-hello", "A new Cobra.Hello while READY (a squatter peer attached): the server answers with a fresh Welcome and stays READY.", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [["Cobra.Server"]], "state": "offered"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": HELLO, "sends": [["Cobra.Welcome"]], "state": "ready"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": dict(HELLO, widgets={"radar": 1}), "sends": [["Cobra.Welcome"]], "state": "ready"}])
hs("bye-then-silence", "After Cobra.Bye nothing more is sent or accepted on this connection.", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [["Cobra.Server"]], "state": "offered"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": HELLO, "sends": [["Cobra.Welcome"]], "state": "ready"},
    {"to": "server", "pkg": "Cobra.Bye", "payload": {"reason": "client_request"}, "sends": [], "state": "closed"},
    {"to": "server", "pkg": "Cobra.Hello", "payload": HELLO, "sends": [], "state": "closed"}])
hs("supports-remove", "Core.Supports.Remove [\"Cobra\"] turns CMCP off; a later Core.Supports.Set re-offers.", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [["Cobra.Server"]], "state": "offered"},
    {"to": "server", "pkg": "Core.Supports.Remove", "payload": ["Cobra"], "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra 1"], "sends": [["Cobra.Server"]], "state": "offered"}])
hs("versionless-declaration", "'Cobra' without a version is accepted as 'Cobra 1' by a v1 server.", [
    {"to": "server", "telnet": "do_gmcp", "sends": [], "state": "off"},
    {"to": "server", "pkg": "Core.Supports.Set", "payload": ["Cobra"], "sends": [["Cobra.Server"]], "state": "offered"}])
dump("handshake.json", {"description": "Handshake traces (spec/01, spec/02). 'to' names the endpoint under test; each step feeds it a telnet event or a message and lists what it must send (package, and optionally a payload subset) and its state afterwards. Server states: off|offered|ready|closed. Client states: off|declared|hello_sent|ready|closed.",
                        "scenarios": H})

# ------------------------------------------------------------------------------------------------ recipe-params.json
RV = []


def rv(name, value, params, expect):
    RV.append({"name": name, "value": value, "params": params, "expect": expect})


M2 = {"param": "damage", "map": [[0, 900], [1, 1400]], "default": 1100}
rv("literal", 3.5, {}, 3.5)
rv("midpoint", M2, {"damage": 0.5}, 1150.0)
rv("clamp-low", M2, {"damage": -1}, 900.0)
rv("clamp-high", M2, {"damage": 2}, 1400.0)
rv("missing-uses-default", M2, {}, 1100.0)
rv("missing-no-default-uses-first-y", {"param": "damage", "map": [[0, 900], [1, 1400]]}, {}, 900.0)
rv("non-number-param-is-missing", M2, {"damage": "high"}, 1100.0)
rv("three-points", {"param": "p", "map": [[0, 0], [0.5, 10], [1, 100]]}, {"p": 0.75}, 55.0)
rv("exact-knot", {"param": "p", "map": [[0, 0], [0.5, 10], [1, 100]]}, {"p": 0.5}, 10.0)
RC = [
    {"name": "phaser-power-max", "recipe": "phaser", "voice": 0, "path": ["freq", "start"], "params": {"power": 1}, "expect": 1400.0},
    {"name": "phaser-power-default", "recipe": "phaser", "voice": 0, "path": ["freq", "start"], "params": {}, "expect": 1100.0},
    {"name": "torpedo-hit-cutoff-full-damage", "recipe": "torpedo_hit", "voice": 0, "path": ["filter", "cutoff", "start"], "params": {"damage": 1}, "expect": 3000.0},
    {"name": "torpedo-hit-amp-no-damage", "recipe": "torpedo_hit", "voice": 0, "path": ["amp", "peak"], "params": {"damage": 0}, "expect": 0.4},
    {"name": "shield-hit-quarter-strength", "recipe": "shield_hit", "voice": 0, "path": ["freq", "start"], "params": {"strength": 0.25}, "expect": 650.0},
    {"name": "hull-hit-amp", "recipe": "hull_hit", "voice": 0, "path": ["amp", "peak"], "params": {"damage": 0.35}, "expect": 0.475},
    {"name": "explosion-size-default", "recipe": "explosion", "voice": 0, "path": ["amp", "peak"], "params": {}, "expect": 0.8},
]
VC = [{"name": "seed-12345", "seed": 12345, "vary": {"pitch_cents": [-30, 30], "time_pct": [-10, 10], "gain_db": [-2, 0]},
       "expect": {"pitch_cents": 28.78369606565684, "time_pct": -3.864954710006714, "gain_db": -1.03158915694803}}]
dump("recipe-params.json", {"description": "Recipe parameter mapping and variation (spec/09). Values are checked, audio is not. The 'vary' vector comes from the reference port of mulberry32 (see spec/09 for the algorithm); an implementation SHOULD confirm it against its own PRNG, and a mismatch is a conformance finding to report, not to silently fix.",
                            "vectors": RV, "recipe_cases": RC, "vary_cases": VC})

# ------------------------------------------------------------------------------------------------ faults.json
FC = []


def fault(name, fault_, server, must, notes=""):
    FC.append({"name": name, "fault": fault_, "server_does": server, "client_must": must, "notes": notes})


ALL = ["drop_download", "keep_cached", "keep_playing"]
fault("slow", "slow", "Sends the first byte after 8 s then 100 bytes/s", ALL + ["fallback_builtin"],
      "Per-request limits: 10 s without a byte, 60 s total for a pack, 120 s for a sound file. On expiry: drop, keep the cached copy, play with the built-in theme.")
fault("truncated", "truncated", "Closes the connection after half the bytes; Content-Length says the full size", ALL, "A short body is never handed to the UI.")
fault("size-mismatch", "size_mismatch", "Sends more bytes than the announced size", ALL, "Stop reading at size+1 bytes; the download fails.")
fault("wrong-hash", "wrong_hash", "Serves bytes whose sha256 differs from the announced one", ALL + ["no_consent_prompt"],
      "Never prompt the player about, parse, or cache unverified bytes. Log the mismatch (url, expected, got).")
fault("wrong-origin-announce", "wrong_origin", "Cobra.Welcome announces assets.origin https://evil.example while the game host is game.example", ["drop_download", "keep_playing", "fallback_builtin"],
      "v1: the origin announced in Welcome is trusted only if its host equals the game host the player connected to, or the player allowed that origin. Otherwise no fetch is made.")
fault("wrong-origin-redirect", "wrong_origin", "Redirects (302) to a different origin", ALL, "Redirects to another origin are refused; same-origin redirects are followed at most twice.")
fault("expired-url", "expired_url", "Returns 403 for a signed URL whose exp is in the past", ALL + ["log_only"],
      "A client MAY ask the dynamic endpoint for a fresh signed URL once; if that fails, behave as for any failed download.")
fault("http-500", "http_5xx", "Returns 500, then 503", ALL, "Retry at most twice with backoff of 2 s and 8 s; then give up until the next login.")
fault("not-found", "http_404", "Returns 404 for the content-addressed blob", ALL, "Report as not_found in the log; do not retry in this session.")
fault("too-large", "too_large", "Announces size above the per-kind limit (packs 1 MiB, sound files 2 MiB, whole sound pack 16 MiB)", ALL, "Refuse before downloading when the announced size is over the limit.")
fault("http-origin-refused", "http_origin", "Welcome announces assets.origin http://assets.example (a non-loopback host)", ["drop_download", "keep_playing", "fallback_builtin"],
      "Plain http:// is never accepted for a non-loopback host, with or without the developer flag (conformance/origin.json).")
fault("invalid-tls", "invalid_tls", "Presents a certificate the client does not trust (self-signed)", ["drop_download", "keep_playing", "fallback_builtin"],
      "Only a dev flag may allow loopback self-signed certificates (spec/08 section on cmcp-host).")
fault("bad-pack-json", "bad_pack", "Serves bytes with the right hash that are not valid against schemas/layout-pack.json", ALL + ["no_consent_prompt"],
      "A hash proves integrity, not validity: validate after verifying, and drop the pack on any schema or expression error.")
fault("bad-sound-recipe", "bad_recipe", "Serves a recipe with 50 voices and a 60 s duration", ["drop_download", "keep_playing", "log_only"], "Over the limits of spec/10: that recipe is ignored, the rest of the sound pack still works.")
fault("inline-missing-part", "inline_chunks", "Sends parts 1 and 3 of 3, never part 2", ALL, "30 s without the next part: send Cobra.Pack.Cancel and drop.")
fault("inline-hash-mismatch", "inline_hash", "Sends all parts but the reassembled bytes do not match sha256", ALL + ["no_consent_prompt"], "")
dump("faults.json", {"description": "Hosting and delivery faults (spec/08). Run each against a cmcp-host in fault mode. 'client_must' uses the action vocabulary of spec/08: drop_download (the partial or bad data is discarded), keep_cached (an already cached good version stays the active one), keep_playing (the session is unaffected), no_consent_prompt (the player is not asked about unverified content), log_only (note in the log, nothing shown), fallback_builtin (use the built-in theme and sounds until a good pack arrives).",
                     "cases": FC})
SR = []


def sr(name, desc, event, expect, era=None, local=(), pack=None, params=None, caps=None):
    SR.append({"name": name, "desc": desc, "event": event, "era": era, "local_files": list(local), "pack": pack, "params": params or {},
               "caps": caps or {"play": True, "formats": ["ogg", "wav"], "recipes": True, "bell": False}, "expect": expect})


FULL = ["tng/red_alert.wav", "tng/alert_clear.wav", "tng/phaser_1.wav", "tng/hull_hit_2.wav"]
sr("local-wins", "A file named by the active era map exists in the local folder: it wins over the pack and the recipe.", "phaser_fire",
   ["local", "tng/phaser_1.wav"], era="tng", local=FULL, pack="fspace-sounds")
sr("variant-first-existing", "With several variants only the existing ones count; the first existing one is reported (clients MAY choose randomly among existing variants).", "hull_hit",
   ["local", "tng/hull_hit_2.wav"], era="tng", local=FULL, pack="fspace-sounds")
sr("partly-filled-follows-pack-preference", "The folder has no torpedo_hit.wav: the pack decides, in the pack's own preference order (this pack lists the recipe before the sample).", "torpedo_hit",
   ["recipe", "torpedo_hit"], era="tng", local=FULL, pack="fspace-sounds")
sr("partly-filled-falls-back-to-recipe", "No local shield_hit.wav and the pack has no sample for it, only a recipe: the recipe plays.", "shield_hit",
   ["recipe", "shield_hit"], era="tng", local=FULL, pack="fspace-sounds")
sr("empty-folder-uses-pack", "An empty local folder behaves as if no era map were selected.", "phaser_fire",
   ["pack", "phaser.ogg"], era="tng", local=[], pack="fspace-sounds")
sr("no-era-no-pack-silence", "Nothing local, no pack, no bell: silence.", "phaser_fire", ["silence"], era=None, local=[], pack=None)
sr("bell-fallback", "A terminal client that cannot play audio but can ring the bell rings it.", "red_alert", ["bell"], era="tng", local=FULL, pack="fspace-sounds",
   caps={"play": False, "formats": [], "recipes": False, "bell": True})
sr("bell-only-for-flagged-events", "The bell is rung only for the events flagged for it; a phaser shot is silent even on a bell-capable terminal.", "phaser_fire", ["silence"], era="tng", local=FULL, pack="fspace-sounds",
   caps={"play": False, "formats": [], "recipes": False, "bell": True})
sr("cannot-play-silent", "A client with no audio and no bell stays silent even if files exist.", "red_alert", ["silence"], era="tng", local=FULL, pack="fspace-sounds",
   caps={"play": False, "formats": [], "recipes": False, "bell": False})
sr("recipes-off-skips-recipe", "A client that can play samples but not recipes skips the recipe option and finds the next sample or goes silent.", "shield_hit", ["silence"],
   era="tng", local=[], pack="fspace-sounds", caps={"play": True, "formats": ["ogg", "wav"], "recipes": False, "bell": False})
sr("era-lacks-event-falls-to-pack", "The era map does not mention the event at all: the pack decides.", "comm_beep", ["recipe", "comm_beep"],
   era="tng", local=["tng/comm_beep.wav"] if False else [], pack="fspace-sounds")
sr("staged-partly-local", "Staged red alert: stage 1 file exists locally, stage 2 does not; stage 2 falls back to what the pack would play for the event (its first stage here).", "red_alert",
   ["staged", [["local", "klingon/red_alert_a.wav"], ["pack", "kl_klaxon_a.ogg"]]], era="klingon", local=["klingon/red_alert_a.wav"], pack="fspace-klingon-sounds",
   caps={"play": True, "formats": ["ogg", "wav"], "recipes": True, "bell": False})
sr("staged-nothing-local", "Staged option with none of its files present is skipped as if absent: the pack's own staged option (first stage) is used.", "red_alert",
   ["pack", "kl_klaxon_a.ogg"], era="klingon", local=["klingon/unrelated.wav"], pack="fspace-klingon-sounds")
sr("guarded-option", "The alert event has options guarded by the 'level' parameter; yellow selects the yellow sound.", "alert",
   ["pack", "kl_yellow.ogg"], era=None, local=[], pack="fspace-klingon-sounds", params={"level": "yellow"})
sr("guard-no-match", "No option's guard matches the parameter value: silence.", "alert", ["silence"], era=None, local=[], pack="fspace-klingon-sounds", params={"level": "green"})
dump("sound-resolution.json", {"description": "Sound resolution order (spec/09): local file named by the active era map, then the pack's sample, then the pack's recipe, then the terminal bell (clients that can ring it), then silence. Applied per event, so a partly filled local folder works. 'expect' is the result as JSON: [source, name] or ['staged', [per-stage results]].",
                               "vectors": SR,
                               "era_selection": [
                                   {"name": "player-override-wins", "player_era": "tos", "theme_mode": "ship", "ship_theme": "klingon", "player_theme": "tng", "expect": "tos"},
                                   {"name": "ship-theme-used-in-ship-mode", "player_era": None, "theme_mode": "ship", "ship_theme": "klingon", "player_theme": "tng", "expect": "klingon"},
                                   {"name": "fixed-mode-uses-the-players-theme", "player_era": None, "theme_mode": "fixed", "ship_theme": "klingon", "player_theme": "tos", "expect": "tos"},
                                   {"name": "unknown-theme-uses-default", "player_era": None, "theme_mode": "ship", "ship_theme": "mystery", "player_theme": "mystery2", "expect": "tng"},
                                   {"name": "alias-theme", "player_era": None, "theme_mode": "ship", "ship_theme": "ops", "player_theme": "klingon", "expect": "tng"}]})
import base64 as _b64
RS = []


def rle(runs):
    return _b64.b64encode(bytes(x for cnt, idx in runs for x in (cnt, idx))).decode()


# 4x4 image: row0 = A A B B, row1 = A C B B, row2 = T T D D, row3 = T E D T   (T = transparent)
PAL = ["#ff0000", "#00ff00", "#0000ff", "#ffffff", "#00000000", "#808080"]
PIX = [0, 0, 2, 2,  0, 1, 2, 2,  4, 4, 3, 3,  4, 5, 3, 4]
runs, cur, n = [], PIX[0], 0
for v in PIX:
    if v == cur:
        n += 1
    else:
        runs.append((n, cur)); cur, n = v, 1
runs.append((n, cur))
RS.append({"name": "rle-and-halfblock-4x4", "w": 4, "h": 4, "palette": PAL, "rle": rle(runs), "pixels": PIX,
           "cells": [[[" ", None, "#ff0000"], ["\u2580", "#ff0000", "#00ff00"], [" ", None, "#0000ff"], [" ", None, "#0000ff"]],
                     [[" ", None, None], ["\u2584", "#808080", None], [" ", None, "#ffffff"], ["\u2580", "#ffffff", None]]]})
RS.append({"name": "odd-height-pads-transparent", "w": 2, "h": 3, "palette": ["#112233", "#445566"], "rle": rle([(2, 0), (2, 1), (2, 0)]),
           "pixels": [0, 0, 1, 1, 0, 0],
           "cells": [[["\u2580", "#112233", "#445566"], ["\u2580", "#112233", "#445566"]], [["\u2580", "#112233", None], ["\u2580", "#112233", None]]]})
RS.append({"name": "bad-rle-too-few", "w": 2, "h": 2, "palette": ["#000000"], "rle": rle([(3, 0)]), "error": True})
RS.append({"name": "bad-rle-too-many", "w": 2, "h": 2, "palette": ["#000000"], "rle": rle([(255, 0)]), "error": True})
dump("raster.json", {"description": "Raster sprite decoding and half-block cell mapping (spec/07.4, 07.5). 'cells' is rows of [glyph, fg, bg] with null for the terminal's default colour.", "vectors": RS})
dump("sprite-parity.json", {
    "description": "Cross-renderer checks for the vector sprite examples/packs/fspace-std/sprites/marauder.json (spec/07.2). Every renderer (gtf's internal/raster, SquatClient's Canvas2D path) MUST draw each named view at width = 2 x viewBox width, height = 2 x viewBox height, after resolving @token colours with 'tokens', and meet the metrics: coverage within +-0.03 absolute, every bbox edge within +-6 px, tint_red_shift >= min (every zone tinted 1.0 makes the covered pixels clearly redder), glow_brighten >= min (every glow at 1.0 adds light). The numbers were measured with gtf's rasteriser (tools/sprite_metrics). Anti-aliasing and glow falloff may differ; these bounds are loose on purpose.",
    "sprite": "examples/packs/fspace-std/sprites/marauder.json",
    "tokens": {"color.bg": "#06080c", "color.panel": "#0e1218", "color.text": "#e8e0d0", "color.dim": "#7a8a9a", "color.accent": "#ff9900",
               "color.accent2": "#33ccff", "color.ok": "#66dd88", "color.warn": "#ffcc33", "color.alert": "#ff3030"},
    "views": [
        {"view": "side", "w": 400, "h": 160, "coverage": 0.3536, "bbox": [39, 10, 356, 149], "tint_red_shift_min": 100, "glow_brighten_min": 2.0},
        {"view": "front", "w": 160, "h": 120, "coverage": 0.3115, "bbox": [7, 15, 152, 96], "tint_red_shift_min": 100, "glow_brighten_min": 2.0},
        {"view": "top", "w": 400, "h": 200, "coverage": 0.3153, "bbox": [38, 15, 357, 184], "tint_red_shift_min": 100, "glow_brighten_min": 2.0}]})
ALL3 = ["front", "side", "rear"]
VW = {
    "description": "Viewscreen rules (spec/07.7): which view of a multi-view sprite to draw, optional cross-fade weights, apparent size, and forward projection. 'az' is the aspect azimuth: degrees clockwise from the target's bow to the observer (0 sees the front, 90 its starboard side, 180 its rear); 'el' is the observer's elevation above the target's plane. 'expect' for select is [view, mirror_horizontally].",
    "select": [
        {"name": "head-on", "available": ALL3, "az": 0, "el": 0, "expect": ["front", False]},
        {"name": "starboard-side", "available": ALL3, "az": 90, "el": 0, "expect": ["side", False]},
        {"name": "port-side-mirrors", "available": ALL3, "az": 270, "el": 0, "expect": ["side", True]},
        {"name": "tail-on", "available": ALL3, "az": 180, "el": 0, "expect": ["rear", False]},
        {"name": "tie-picks-smaller-angle", "available": ALL3, "az": 45, "el": 0, "expect": ["front", False]},
        {"name": "slightly-past-tie", "available": ALL3, "az": 46, "el": 0, "expect": ["side", False]},
        {"name": "quarter-view-used-when-present", "available": ALL3 + ["front-quarter", "rear-quarter"], "az": 45, "el": 0, "expect": ["front-quarter", False]},
        {"name": "quarter-port-mirrors", "available": ALL3 + ["front-quarter", "rear-quarter"], "az": 315, "el": 0, "expect": ["front-quarter", True]},
        {"name": "rear-quarter-port", "available": ALL3 + ["front-quarter", "rear-quarter"], "az": 225, "el": 0, "expect": ["rear-quarter", True]},
        {"name": "from-above-uses-top", "available": ALL3 + ["top"], "az": 90, "el": 75, "expect": ["top", False]},
        {"name": "top-threshold", "available": ALL3 + ["top"], "az": 90, "el": 60, "expect": ["top", False]},
        {"name": "just-below-top-threshold", "available": ALL3 + ["top"], "az": 90, "el": 59, "expect": ["side", False]},
        {"name": "from-below-without-bottom-falls-through", "available": ALL3 + ["top"], "az": 0, "el": -80, "expect": ["front", False]},
        {"name": "single-view-always", "available": ["side"], "az": 180, "el": 0, "expect": ["side", False]}],
    "blend": [
        {"name": "exact-angle-no-blend", "available": ALL3, "az": 90, "expect": [["side", 1.0]]},
        {"name": "midway", "available": ALL3, "az": 45, "expect": [["front", 0.5], ["side", 0.5]]},
        {"name": "port-quarter-turn", "available": ALL3, "az": 300, "expect": [["side", 2 / 3], ["front", 1 / 3]]},
        {"name": "single-view", "available": ["side"], "az": 10, "expect": [["side", 1.0]]}],
    "apparent_fraction": [
        {"name": "ordinary", "size_m": 120, "distance_m": 5000, "expect": (120 / 5000) / (2 * math.tan(math.radians(30)))},
        {"name": "far-clamps-to-minimum", "size_m": 120, "distance_m": 1e7, "expect": 0.01},
        {"name": "near-clamps-to-maximum", "size_m": 120, "distance_m": 50, "expect": 0.8},
        {"name": "wide-fov-smaller", "size_m": 120, "distance_m": 5000, "fov_deg": 90, "expect": (120 / 5000) / (2 * math.tan(math.radians(45)))}],
    "project": [
        {"name": "dead-ahead", "rel_az": 0, "rel_mark": 0, "visible": True, "x": 0.5, "y": 0.5},
        {"name": "right-15", "rel_az": 15, "rel_mark": 0, "visible": True, "x": 0.5 + math.tan(math.radians(15)) / (2 * math.tan(math.radians(30))), "y": 0.5},
        {"name": "left-15", "rel_az": 345, "rel_mark": 0, "visible": True, "x": 0.5 - math.tan(math.radians(15)) / (2 * math.tan(math.radians(30))), "y": 0.5},
        {"name": "up-10", "rel_az": 0, "rel_mark": 10, "visible": True, "x": 0.5, "y": 0.5 - math.tan(math.radians(10)) / (2 * math.tan(math.radians(30)) * 0.5625)},
        {"name": "outside-fov", "rel_az": 40, "rel_mark": 0, "visible": False},
        {"name": "behind", "rel_az": 180, "rel_mark": 0, "visible": False},
        {"name": "above-vertical-fov", "rel_az": 0, "rel_mark": 30, "visible": False}]}
dump("views.json", VW)

# ------------------------------------------------------------------------------------------------ contexts.json (spec/03.3)
CTXS = []
TRANS = ["Space.Transporter", "Space.Contacts"]


def cx(key, ctx, kind="room", screen=None, subs=(), prio=None, commands=(), ttl=None, ident=None):
    c = {"key": key, "ctx": ctx, "kind": kind, "id": ident or key.split(":")[-1], "screen": screen or ("p/" + key.replace(":", "_")),
         "subscribe": [{"pkg": x} for x in subs], "commands": list(commands)}
    if prio is not None:
        c["priority"] = prio
    if ttl is not None:
        c["ttl_s"] = ttl
    return c


def op(rev, kind, **kw):
    p = {"rev": rev, "ship": {"id": SH, "epoch": 1}, "op": kind}
    p.update(kw)
    return ["Cobra.Context", p]


def con(rev, shipid=SH, epoch=1, cid=None, screen="p/console", subs=(), commands=(), readonly=False):
    pl = {"rev": rev, "ship": ship(shipid, epoch), "console": ({"id": cid, "name": cid.title()} if cid else None),
          "subscribe": [{"pkg": x} for x in subs], "commands": list(commands), "screen": screen}
    if readonly:
        pl["readonly"] = True
    return ["Cobra.Console", pl]


START = {"msg": con(1), "expect": ["reset_ship", "show:none"]}
sc("push-room-then-pop", "Entering a room with a screen pushes it and subscribes its packages; leaving pops it and drops them; late data for them is then unsubscribed.", [
    START,
    {"msg": op(2, "push", reason="entered", context=cx("room:transporter", 1, screen="p/transporter", subs=TRANS)), "expect": ["push:room:transporter", "show:p/transporter"],
     "stack": ["room:transporter"]},
    {"msg": d("Space.Transporter", 1, {"state": "ready"}, True), "expect": ["apply_full"]},
    {"msg": op(3, "pop", reason="left", key="room:transporter", ctx=1),
     "expect": ["pop:room:transporter", "drop_state:Space.Transporter", "drop_state:Space.Contacts", "show:none"], "stack": []},
    {"msg": d("Space.Transporter", 2, {"state": "busy"}), "expect": ["drop_unsubscribed"]}], CTXS)
sc("manned-console-on-top-then-unman-returns", "Manning a console takes the screen (priority 100 beats a room's 50) without dropping the room's data; unmanning returns to the room screen with its data still live.", [
    START,
    {"msg": op(2, "push", reason="entered", context=cx("room:transporter", 1, screen="p/transporter", subs=["Space.Transporter"])), "expect": ["push:room:transporter", "show:p/transporter"]},
    {"msg": d("Space.Transporter", 1, {"state": "ready"}, True), "expect": ["apply_full"]},
    {"msg": con(3, cid="operations", screen="p/operations", subs=["Space.Power", "Space.Transporter"]), "expect": ["show:p/operations"],
     "refcounts": {"Space.Transporter": 2, "Space.Power": 1}, "stack": ["room:transporter", "console"]},
    {"msg": con(4), "expect": ["drop_state:Space.Power", "show:p/transporter"], "refcounts": {"Space.Transporter": 1}, "state": {"Space.Transporter": {"state": "ready"}}}], CTXS)
sc("stale-pop-ignored-after-reentry", "Leave and re-enter a room quickly: the late pop of the first visit names the old instance serial and is ignored; the new visit stays.", [
    START,
    {"msg": op(2, "push", reason="entered", context=cx("room:transporter", 1, subs=["Space.Transporter"])), "expect": ["push:room:transporter", "show:p/room_transporter"]},
    {"msg": op(3, "pop", reason="left", key="room:transporter", ctx=1), "expect": ["pop:room:transporter", "drop_state:Space.Transporter", "show:none"]},
    {"msg": op(4, "push", reason="entered", context=cx("room:transporter", 2, subs=["Space.Transporter"])), "expect": ["push:room:transporter", "show:p/room_transporter"]},
    {"msg": op(5, "pop", reason="left", key="room:transporter", ctx=1), "expect": ["ignore_stale_pop"], "stack": ["room:transporter"]},
    {"msg": op(6, "pop", reason="left", key="room:transporter", ctx=2), "expect": ["pop:room:transporter", "drop_state:Space.Transporter", "show:none"], "stack": []}], CTXS)
sc("pop-of-unknown-key-ignored", "A pop for a context that is not on the stack changes nothing.", [
    START, {"msg": op(2, "pop", reason="left", key="room:cargo", ctx=7), "expect": ["ignore_stale_pop"]}], CTXS)
sc("idempotent-reannounce-and-older-push", "Re-announcing the same context (same key and serial) changes nothing visible; a push with an older serial than the one on the stack is ignored.", [
    START,
    {"msg": op(2, "push", reason="entered", context=cx("room:cargo", 5, subs=["Ship.Cargo"])), "expect": ["push:room:cargo", "show:p/room_cargo"]},
    {"msg": op(3, "push", reason="entered", context=cx("room:cargo", 5, subs=["Ship.Cargo"])), "expect": ["push:room:cargo"], "stack": ["room:cargo"]},
    {"msg": op(4, "push", reason="entered", context=cx("room:cargo", 3, subs=["Ship.Cargo"])), "expect": ["ignore_stale_push"]}], CTXS)
sc("priority-and-last-wins", "The active context is the highest priority, ties broken by the most recent serial; every context keeps its data while another is on top.", [
    START,
    {"msg": op(2, "push", context=cx("room:a", 1, screen="p/a", prio=50)), "expect": ["push:room:a", "show:p/a"]},
    {"msg": op(3, "push", context=cx("room:b", 2, screen="p/b", prio=50)), "expect": ["push:room:b", "show:p/b"]},
    {"msg": op(4, "push", context=cx("event:x", 3, kind="event", screen="p/e", prio=80)), "expect": ["push:event:x", "show:p/e"]},
    {"msg": op(5, "push", context=cx("room:c", 4, screen="p/c", prio=50)), "expect": ["push:room:c"], "active": "p/e"},
    {"msg": op(6, "pop", key="event:x", ctx=3), "expect": ["pop:event:x", "show:p/c"], "active": "p/c"},
    {"msg": op(7, "pop", key="room:c", ctx=4), "expect": ["pop:room:c", "show:p/b"], "active": "p/b"}], CTXS)
sc("default-priorities-by-kind", "Without an explicit priority a manned console (100) beats an event (80), an away team (60), a room (50) and docking (40).", [
    START,
    {"msg": op(2, "push", context=cx("dock:station", 1, kind="dock", screen="p/d")), "expect": ["push:dock:station", "show:p/d"]},
    {"msg": op(3, "push", context=cx("room:r", 2, screen="p/r")), "expect": ["push:room:r", "show:p/r"]},
    {"msg": op(4, "push", context=cx("away:alpha", 3, kind="away", screen="p/a")), "expect": ["push:away:alpha", "show:p/a"]},
    {"msg": op(5, "push", context=cx("event:e", 4, kind="event", screen="p/e")), "expect": ["push:event:e", "show:p/e"]},
    {"msg": con(6, cid="tactical", screen="p/c"), "expect": ["show:p/c"]}], CTXS)
sc("ttl-expiry", "An event context with ttl_s removes itself when the time is up and drops its data.", [
    START,
    {"msg": op(2, "push", reason="event", context=cx("event:boarding", 1, kind="event", screen="p/e", subs=["Crew.Security"], ttl=30)), "expect": ["push:event:boarding", "show:p/e"]},
    {"advance": 29, "expect": []},
    {"advance": 2, "expect": ["expire:event:boarding", "drop_state:Crew.Security", "show:none"], "stack": []}], CTXS)
sc("set-replaces-the-stack-and-clear-empties-it", "op set replaces the whole stack at once (resume, resync); op clear empties it; packages no longer needed are dropped.", [
    START,
    {"msg": con(2, cid="operations", screen="p/o", subs=["Space.Power"]), "expect": ["show:p/o"]},
    {"msg": op(3, "push", context=cx("room:transporter", 1, screen="p/t", subs=["Space.Transporter"])), "expect": ["push:room:transporter"]},
    {"msg": op(4, "set", reason="resume", stack=[cx("room:transporter", 9, screen="p/t", subs=["Space.Transporter"])]), "expect": ["set", "drop_state:Space.Power", "show:p/t"],
     "stack": ["room:transporter"]},
    {"msg": op(5, "clear", reason="reset"), "expect": ["clear", "drop_state:Space.Transporter", "show:none"], "stack": []}], CTXS)
sc("rapid-room-changes-equal-one-set", "Walking through rooms quickly produces many pushes and pops; the net result equals a single op set, which a server may send instead (coalescing).", [
    START,
    {"msg": op(2, "push", context=cx("room:a", 1, screen="p/a")), "expect": ["push:room:a", "show:p/a"]},
    {"msg": op(3, "push", context=cx("room:b", 2, screen="p/b")), "expect": ["push:room:b", "show:p/b"]},
    {"msg": op(4, "pop", key="room:a", ctx=1), "expect": ["pop:room:a"], "stack": ["room:b"]},
    {"msg": op(5, "push", context=cx("room:c", 3, screen="p/c")), "expect": ["push:room:c", "show:p/c"]},
    {"msg": op(6, "pop", key="room:b", ctx=2), "expect": ["pop:room:b"], "stack": ["room:c"], "active": "p/c"}], CTXS)
sc("rapid-changes-as-one-set", "The same final state reached with one set message.", [
    START, {"msg": op(2, "set", stack=[cx("room:c", 3, screen="p/c")]), "expect": ["set", "show:p/c"], "stack": ["room:c"], "active": "p/c"}], CTXS)
sc("ship-hop-clears-everything", "A different ship id or epoch discards the whole stack and all data first, then applies the new message.", [
    START,
    {"msg": op(2, "push", context=cx("room:transporter", 1, screen="p/t", subs=["Space.Transporter"])), "expect": ["push:room:transporter", "show:p/t"]},
    {"msg": d("Space.Transporter", 1, {"state": "ready"}, True), "expect": ["apply_full"]},
    {"msg": con(3, shipid="kdf-bortas", epoch=2, cid="tactical", screen="p/k", subs=["Space.Weapons"]), "expect": ["reset_ship", "show:p/k"], "stack": ["console"],
     "refcounts": {"Space.Weapons": 1}},
    {"msg": d("Space.Transporter", 2, {"state": "busy"}, False, SH, 1), "expect": ["drop_stale"]}], CTXS)
sc("context-on-new-ship-resets-first", "A Cobra.Context for a new epoch also resets before applying.", [
    START,
    {"msg": op(2, "push", context=cx("room:a", 1, screen="p/a")), "expect": ["push:room:a", "show:p/a"]},
    {"msg": ["Cobra.Context", {"rev": 3, "ship": {"id": "kdf-bortas", "epoch": 2}, "op": "push", "context": cx("room:b", 2, screen="p/b")}],
     "expect": ["reset_ship", "push:room:b", "show:p/b"], "stack": ["room:b"]}], CTXS)
sc("disconnect-clears-all-and-rev-restarts", "On disconnect everything is discarded; after reconnecting the server's counters restart and the first messages apply normally.", [
    START,
    {"msg": op(2, "push", context=cx("room:a", 1, screen="p/a", subs=["Space.Transporter"])), "expect": ["push:room:a", "show:p/a"]},
    {"disconnect": True, "expect": ["clear_all"], "stack": [], "refcounts": {}},
    {"msg": con(1), "expect": ["reset_ship", "show:none"]},
    {"msg": op(2, "push", context=cx("room:a", 1, screen="p/a")), "expect": ["push:room:a", "show:p/a"]}], CTXS)
sc("old-context-rev-ignored", "Context messages are applied in rev order; a lower or equal rev is ignored (the counter is shared with Cobra.Console).", [
    START,
    {"msg": op(5, "push", context=cx("room:a", 1, screen="p/a")), "expect": ["push:room:a", "show:p/a"]},
    {"msg": op(4, "pop", key="room:a", ctx=1), "expect": ["ignore_old_context"], "stack": ["room:a"]},
    {"msg": con(5, cid="tactical", screen="p/c"), "expect": ["ignore_old_console"]}], CTXS)
sc("explicit-subscription-is-a-reference", "A package the client subscribed to explicitly stays live when the last context that listed it goes; unsubscribing then drops it.", [
    START,
    {"msg": con(2, cid="operations", screen="p/o", subs=["Space.Power"]), "expect": ["show:p/o"]},
    {"subscribe": ["Space.Power", "Space.Nav"], "expect": [], "refcounts": {"Space.Power": 2, "Space.Nav": 1}},
    {"msg": d("Space.Power", 1, {"a": 1}, True), "expect": ["apply_full"]},
    {"msg": con(3), "expect": ["show:none"], "refcounts": {"Space.Power": 1, "Space.Nav": 1}, "state": {"Space.Power": {"a": 1}}},
    {"unsubscribe": ["Space.Power"], "expect": ["drop_state:Space.Power"], "refcounts": {"Space.Nav": 1}}], CTXS)
sc("commands-follow-the-active-context", "Commands are offered by the active (top) context only; an AI-controlled ship offers none.", [
    START,
    {"msg": op(2, "push", context=cx("room:transporter", 1, screen="p/t", commands=["transporter.energize", "transporter.lock"])), "expect": ["push:room:transporter", "show:p/t"],
     "can_send": {"transporter.energize": True, "dmg.assign": False}},
    {"msg": con(3, cid="engineering", screen="p/e", commands=["dmg.assign"]), "expect": ["show:p/e"], "can_send": {"dmg.assign": True, "transporter.energize": False}},
    {"msg": con(4), "expect": ["show:p/t"], "can_send": {"transporter.energize": True, "dmg.assign": False}}], CTXS)
SRM = 35
sc("shiproom-is-below-a-dock-and-every-special-room", "The generic ship-room context (key `room:shiproom`, kind room, priority 35 set by the server) is the screen when the player is aboard at no console and in a room with no special screen; a dock (40), a special room (50) and a console (100) all cover it and it returns when they go. It subscribes to nothing beyond Space.Ship.Status.", [
    START,
    {"msg": op(2, "push", reason="boarded", context=dict(cx("room:shiproom", 1, kind="room", screen="std.shiproom", ident="shiproom", prio=SRM), name="Bridge")), "expect": ["push:room:shiproom", "show:std.shiproom"], "stack": ["room:shiproom"], "active": "std.shiproom"},
    {"msg": op(3, "push", reason="docked", context=cx("dock:main", 2, kind="dock", screen="p/dock", subs=["Space.Ops.Stat"])), "expect": ["push:dock:main", "show:p/dock"], "stack": ["room:shiproom", "dock:main"]},
    {"msg": op(4, "pop", reason="left", key="dock:main", ctx=2), "expect": ["pop:dock:main", "drop_state:Space.Ops.Stat", "show:std.shiproom"], "stack": ["room:shiproom"]},
    {"msg": op(5, "push", reason="entered", context=cx("room:transporter", 3, screen="p/transporter", subs=["Space.Transporter"])), "expect": ["push:room:transporter", "show:p/transporter"], "stack": ["room:shiproom", "room:transporter"]},
    {"msg": op(6, "pop", reason="left", key="room:transporter", ctx=3), "expect": ["pop:room:transporter", "drop_state:Space.Transporter", "show:std.shiproom"], "stack": ["room:shiproom"]},
    {"msg": con(7, cid="navigation", screen="p/nav", subs=["Space.Nav"]), "expect": ["show:p/nav"]},
    {"msg": con(8), "expect": ["drop_state:Space.Nav", "show:std.shiproom"]},
    {"msg": op(9, "pop", reason="left", key="room:shiproom", ctx=1), "expect": ["pop:room:shiproom", "show:none"], "stack": []}], CTXS)
sc("shiproom-is-replaced-on-every-room-change", "Walking through ordinary rooms re-pushes the SAME key `room:shiproom` with a higher ctx and the new room name: the screen stays and the name is the only change; a push with a lower ctx is stale.", [
    START,
    {"msg": op(2, "push", reason="boarded", context=dict(cx("room:shiproom", 1, kind="room", screen="std.shiproom", ident="shiproom", prio=SRM), name="Bridge")), "expect": ["push:room:shiproom", "show:std.shiproom"], "stack": ["room:shiproom"]},
    {"msg": op(3, "push", reason="entered", context=dict(cx("room:shiproom", 2, kind="room", screen="std.shiproom", ident="shiproom", prio=SRM), name="Corridor 2")), "expect": ["push:room:shiproom", "show:std.shiproom"], "stack": ["room:shiproom"]},
    {"msg": op(4, "push", reason="entered", context=dict(cx("room:shiproom", 1, kind="room", screen="std.shiproom", ident="shiproom", prio=SRM), name="Bridge")), "expect": ["ignore_stale_push"], "stack": ["room:shiproom"]}], CTXS)
sc("shiproom-ship-hop-clears-it", "A ship hop (epoch change) clears every context including the ship room; the new ship's room:shiproom is pushed afresh.", [
    START,
    {"msg": op(2, "push", reason="boarded", context=cx("room:shiproom", 1, kind="room", screen="std.shiproom", ident="shiproom", prio=SRM)), "expect": ["push:room:shiproom", "show:std.shiproom"]},
    {"msg": con(3, shipid="s2", epoch=2), "expect": ["reset_ship", "show:none"], "stack": [], "refcounts": {}}], CTXS)

def NOSHIP_CON(rev, epoch=2):
    return ["Cobra.Console", {"rev": rev, "ship": {"id": "none", "name": "No ship", "epoch": epoch, "ai": False}, "console": None, "reason": "unmanned", "subscribe": [], "commands": []}]


sc("no-ship-forced-move-drops-everything", "A forced move (@tel, a transporter, an evacuation) leaves the ship: the server pops every context (reason left, the generic room:shiproom LAST, with the old ship's id and epoch) and then sends Cobra.Console with the sentinel ship `none` (epoch old+1, console null, no subscribe, no commands, reason unmanned). The client drops the ship model, every Space.*/Ship.* document, all subscriptions and all contexts and draws no CMCP screen; a late message of the old ship is ignored; a retained Ship.Status is NOT proof of being aboard.", [
    START,
    {"msg": op(2, "push", reason="boarded", context=cx("room:shiproom", 1, kind="room", screen="std.shiproom", ident="shiproom", prio=35)), "expect": ["push:room:shiproom", "show:std.shiproom"], "aboard": True},
    {"msg": op(3, "push", reason="entered", context=cx("room:transporter", 2, screen="p/transporter", subs=["Space.Transporter"])), "expect": ["push:room:transporter", "show:p/transporter"]},
    {"msg": d("Space.Ship.Status", 1, {"name": "SS Booty King", "alert": "green"}, True), "expect": ["apply_full"], "state": {"Space.Ship.Status": {"name": "SS Booty King", "alert": "green"}}},
    {"msg": op(4, "pop", reason="left", key="room:transporter", ctx=2), "expect": ["pop:room:transporter", "drop_state:Space.Transporter", "show:std.shiproom"]},
    {"msg": op(5, "pop", reason="left", key="room:shiproom", ctx=1), "expect": ["pop:room:shiproom", "show:none"], "stack": [], "aboard": True},
    {"msg": NOSHIP_CON(6), "expect": ["reset_ship", "no_ship", "show:none"], "aboard": False, "stack": [], "refcounts": {}, "state": {"Space.Ship.Status": None}},
    {"msg": op(7, "push", reason="entered", context=cx("room:shiproom", 3, kind="room", screen="std.shiproom", ident="shiproom", prio=35)), "expect": ["ignore_retired_ship"], "aboard": False, "stack": []},
    {"msg": d("Space.Ship.Status", 2, {"name": "SS Booty King", "alert": "red"}), "expect": ["drop_stale"], "aboard": False}], CTXS)
sc("no-ship-on-login-when-not-aboard", "A player who logs in while not aboard any ship gets the sentinel straight after Welcome: Cobra.Console with ship `none` (epoch 1). Nothing is drawn; there is no ship.", [
    {"msg": NOSHIP_CON(1, 1), "expect": ["reset_ship", "no_ship", "show:none"], "aboard": False, "stack": []}], CTXS)
sc("no-ship-is-idempotent-and-boarding-leaves-it", "A repeated sentinel changes nothing; boarding a ship afterwards starts fresh (new ship id and epoch).", [
    {"msg": NOSHIP_CON(1, 1), "expect": ["reset_ship", "no_ship", "show:none"], "aboard": False},
    {"msg": NOSHIP_CON(2, 1), "expect": ["no_ship", "show:none"], "aboard": False},
    {"msg": con(3, shipid="s2", epoch=2), "expect": ["reset_ship", "show:none"], "aboard": True}], CTXS)
sc("no-ship-after-a-console-clears-the-console-too", "Leaving the ship while manning a console: the console context and its subscriptions go with the sentinel even if the server sent no pops (a context-less client gets only Cobra.Console).", [
    START,
    {"msg": con(2, cid="operations", screen="p/o", subs=["Space.Power"]), "expect": ["show:p/o"], "aboard": True},
    {"msg": d("Space.Power", 1, {"a": 1}, True), "expect": ["apply_full"]},
    {"msg": NOSHIP_CON(3), "expect": ["reset_ship", "no_ship", "show:none"], "aboard": False, "stack": [], "refcounts": {}, "state": {"Space.Power": None}}], CTXS)
dump("contexts.json", {"description": "The context stack (spec/03.3). Steps feed a client model: 'msg' is a Cobra.Console/Cobra.Context/data message, 'advance' moves the clock (ttl_s), 'subscribe'/'unsubscribe' are the client's explicit subscriptions, 'disconnect' ends the connection. 'expect' is the exact list of actions; optional 'stack' (keys in push order), 'active' (the active screen id), 'refcounts' (packages and how many holders), 'state' (merged documents) and 'can_send' are checked after the step.",
                       "scenarios": CTXS})

# ------------------------------------------------------------------------------------------------ commands.json (spec/04.3 and spec/18)
CMDV = []


def cv(name, held, msg, expect, **st):
    state = {"ready": True, "epoch": 1, "ai": False, "held": held, "readonly": False, "known_cids": [3, 5, 11, 15, 17]}
    state.update(st)
    CMDV.append({"name": name, "state": state, "msg": msg, "expect": expect})


OK = {"ok": True}
def m(i, cmd, args=None, **kw):
    x = {"id": i, "cmd": cmd}
    if args is not None:
        x["args"] = args
    x.update(kw)
    return x


cv("real-dmg-assign-from-operations", ["operations"], m(1, "dmg.assign", {"team": 3, "system": "Port_Nacelle"}), OK)
cv("dmg-assign-from-engineering", ["engineering"], m(2, "dmg.assign", {"team": 3, "system": "Hull"}), OK)
cv("dmg-assign-from-tactical-not-available", ["tactical"], m(3, "dmg.assign", {"team": 3, "system": "Hull"}), {"err": "not_available", "hint_cmd": "man operations"})
cv("no-console-held", [], m(4, "dmg.assign", {"team": 1, "system": "Hull"}), {"err": "not_available", "hint_cmd": "man operations"})
cv("unknown-verb", ["operations"], m(5, "dmg.explode", {}), {"err": "unknown_cmd"})
cv("stale-epoch", ["operations"], m(6, "dmg.assign", {"team": 1, "system": "Hull"}, epoch=7), {"err": "stale_ship"})
cv("ship-on-ai-blocks-console-verbs", ["tactical"], m(7, "weapon.fire", {"mount": "all"}), {"err": "ship_on_ai", "hint_cmd": "ai off"}, ai=True)
cv("ship-on-ai-allows-ai-off", [], m(8, "ship.ai", {"state": "off"}), OK, ai=True)
cv("console-man-needs-no-console", [], m(9, "console.man", {"console": "engineering"}), OK)
cv("readonly-console-taken", ["operations"], m(10, "dmg.assign", {"team": 1, "system": "Hull"}), {"err": "console_taken"}, readonly=True)
cv("team-zero", ["operations"], m(11, "dmg.assign", {"team": 0, "system": "Hull"}), {"err": "bad_args"})
cv("team-too-big", ["operations"], m(12, "dmg.assign", {"team": 21, "system": "Hull"}), {"err": "bad_args"})
cv("team-bool-is-not-int", ["operations"], m(13, "dmg.assign", {"team": True, "system": "Hull"}), {"err": "bad_args"})
cv("missing-required-arg", ["operations"], m(14, "dmg.assign", {"team": 1}), {"err": "bad_args"})
cv("power-set-percent", ["operations"], m(15, "power.set", {"target": "Weapons", "value": "50%"}), OK)
cv("power-set-bad-value", ["operations"], m(16, "power.set", {"target": "Weapons", "value": "loud"}), {"err": "bad_args"})
cv("extra-args-ignored", ["operations"], m(17, "hatch.toggle", {"surprise": 1}), OK)
cv("order-issue-from-command", ["command"], m(18, "order.issue", {"to": "tactical", "text": "Hold fire", "priority": "urgent"}), OK)
cv("order-issue-optional-omitted", ["command"], m(19, "order.issue", {"to": "all", "text": "Stations"}), OK)
cv("order-issue-from-tactical", ["tactical"], m(20, "order.issue", {"to": "all", "text": "Mutiny"}), {"err": "not_available", "hint_cmd": "man command"})
cv("order-issue-bad-recipient", ["command"], m(21, "order.issue", {"to": "janitor", "text": "x"}), {"err": "bad_args"})
cv("order-text-control-char", ["command"], m(22, "order.issue", {"to": "all", "text": "line1\nline2"}), {"err": "bad_args"})
cv("order-text-too-long", ["command"], m(23, "order.issue", {"to": "all", "text": "x" * 161}), {"err": "bad_args"})
cv("order-text-at-limit", ["command"], m(24, "order.issue", {"to": "all", "text": "x" * 160}), OK)
cv("any-console-may-ack", ["tactical"], m(25, "order.ack", {"id": 12}), OK)
cv("ack-needs-a-console", [], m(26, "order.ack", {"id": 12}), {"err": "not_available"})
cv("room-is-not-a-console-for-star", ["room:cargo"], m(27, "order.ack", {"id": 12}), {"err": "not_available"})
cv("request-send-ok", ["science"], m(28, "request.send", {"to": "captain", "kind": "viewscreen", "text": "Look at this", "cid": 17}), OK)
cv("request-bad-kind", ["science"], m(29, "request.send", {"to": "captain", "kind": "gossip", "text": "x"}), {"err": "bad_args"})
cv("nav-plot-list", ["navigation"], m(30, "nav.plot", {"legs": ["wp1", "wp2"]}), OK)
cv("nav-plot-too-many-legs", ["navigation"], m(31, "nav.plot", {"legs": ["a", "b", "c", "d", "e", "f", "g", "h", "i"]}), {"err": "bad_args"})
cv("nav-plot-bad-leg-id", ["navigation"], m(32, "nav.plot", {"legs": ["ok", "has space"]}), {"err": "bad_args"})
cv("waypoint-pos-ok", ["navigation"], m(33, "nav.waypoint_add", {"name": "wp9", "pos": [1.0e9, 2.5e8, -3.0e7]}), OK)
cv("waypoint-pos-two-elements", ["navigation"], m(34, "nav.waypoint_add", {"name": "wp9", "pos": [1, 2]}), {"err": "bad_args"})
cv("waypoint-pos-string", ["navigation"], m(35, "nav.waypoint_add", {"name": "wp9", "pos": ["a", "b", "c"]}), {"err": "bad_args"})
cv("waypoint-from-science-allowed", ["science"], m(36, "nav.waypoint_add", {"name": "sci1", "pos": [0, 0, 0]}), OK)
cv("target-lock-known-cid", ["tactical"], m(37, "target.lock", {"cid": 17}), OK)
cv("target-lock-unknown-cid", ["tactical"], m(38, "target.lock", {"cid": 99}), {"err": "bad_args"})
cv("designate-from-science", ["science"], m(39, "target.designate", {"cid": 11}), OK)
cv("energize-from-transporter-room", ["room:transporter"], m(40, "transporter.energize", {"direction": "down"}), OK)
cv("energize-from-operations", ["operations"], m(41, "transporter.energize", {"direction": "up"}), OK)
cv("energize-from-science", ["science"], m(42, "transporter.energize", {"direction": "down"}), {"err": "not_available", "hint_cmd": "man operations"})
cv("transporter-tune-ok", ["room:transporter"], m(43, "transporter.tune", {"param": "power", "value": 55}), OK)
cv("transporter-tune-out-of-range", ["room:transporter"], m(44, "transporter.tune", {"param": "pattern", "value": 101}), {"err": "bad_args"})
cv("away-order-from-away-context", ["away:alpha"], m(45, "away.order", {"team": "alpha", "order": "extract"}), OK)
cv("away-order-from-tactical", ["tactical"], m(46, "away.order", {"team": "alpha", "order": "extract"}), {"err": "not_available", "hint_cmd": "man security"})
cv("medical-from-sickbay-room", ["room:sickbay"], m(47, "medical.triage", {"casualty": "k1", "priority": "urgent"}), OK)
cv("helm-stick-ok", ["navigation"], m(48, "helm.stick", {"yaw": 0.2, "pitch": -0.1, "throttle": 0.5}), OK)
cv("helm-stick-negative-throttle", ["navigation"], m(49, "helm.stick", {"yaw": 0, "pitch": 0, "throttle": -0.1}), {"err": "bad_args"})
cv("id-bool-is-bad-request", ["operations"], {"id": True, "cmd": "hatch.toggle"}, {"err": "bad_request"})
cv("missing-cmd-bad-request", ["operations"], {"id": 3}, {"err": "bad_request"})
cv("not-ready", ["operations"], m(50, "hatch.toggle"), {"err": "not_ready"}, ready=False)
cv("relieve-from-command", ["command"], m(51, "crew.relieve", {"role": "tactical"}), OK)
cv("relieve-from-tactical", ["tactical"], m(52, "crew.relieve", {"role": "tactical"}), {"err": "not_available", "hint_cmd": "man command"})
cv("srs-from-science", ["science"], m(53, "scan.srs"), OK)
cv("srs-from-navigation", ["navigation"], m(54, "scan.srs"), {"err": "not_available", "hint_cmd": "man operations"})
cv("cargo-move-from-cargo-room", ["room:cargo"], m(55, "cargo.move", {"item": "rations", "qty": 10, "from_bay": "bay1", "to_bay": "bay2"}), OK)
cv("cargo-qty-zero", ["room:cargo"], m(56, "cargo.move", {"item": "rations", "qty": 0, "from_bay": "bay1", "to_bay": "bay2"}), {"err": "bad_args"})
cv("brig-seal-from-room", ["room:brig"], m(57, "security.seal", {"deck": "deck3", "state": "seal"}), OK)
cv("shield-set-from-engineering", ["engineering"], m(58, "shield.set", {"facing": "port", "pct": 80}), OK)
cv("viewscreen-set-optional-cid", ["command"], m(59, "viewscreen.set", {"mode": "forward"}), OK)
cv("helm-heading-ok", ["navigation"], m(60, "helm.heading", {"az": 270.5, "mark": -10}), OK)
cv("helm-heading-az-out-of-range", ["navigation"], m(61, "helm.heading", {"az": 361, "mark": 0}), {"err": "bad_args"})
cv("helm-speed-ok", ["navigation"], m(62, "helm.speed", {"pct": 50}), OK)
cv("helm-warp-too-high", ["navigation"], m(63, "helm.warp", {"factor": 11}), {"err": "bad_args"})
cv("plot-to-contact-then-engage", ["navigation"], m(64, "nav.plot_to", {"cid": 17}), OK)
cv("helm-dock-needs-known-contact", ["navigation"], m(65, "helm.dock", {"cid": 99}), {"err": "bad_args"})
cv("helm-from-tactical", ["tactical"], m(66, "helm.heading", {"az": 10, "mark": 0}), {"err": "not_available", "hint_cmd": "man navigation"})
dump("commands.json", {"description": "Command validation in the order of spec/04.3 (ready, shape, epoch, known verb, AI, console/room permission, read-only, arguments) against examples/commands.catalogue.json. 'state.held' lists what the player holds: a console id, 'room:<id>' or 'away:<id>'. 'expect' is {ok:true} or {err, hint_cmd?}.",
                       "vectors": CMDV})

# ------------------------------------------------------------------------------------------------ orders.json and roster.json (spec/18)
ORD = []


def ov(name, order, steps):
    ORD.append({"name": name, "order": order, "steps": steps})


O1 = {"kind": "order", "from": "captain", "to": "tactical", "state": "issued"}
ov("order-lifecycle", O1, [{"action": "ack", "actor": "tactical", "expect": "acked"}, {"action": "done", "actor": "tactical", "expect": "done"},
                           {"action": "done", "actor": "tactical", "expect_err": "conflict"}])
ov("wrong-recipient", O1, [{"action": "ack", "actor": "engineering", "expect_err": "not_permitted"}, {"action": "done", "actor": "captain", "expect_err": "not_permitted"}])
ov("reject-is-final", O1, [{"action": "reject", "actor": "tactical", "expect": "rejected"}, {"action": "ack", "actor": "tactical", "expect_err": "conflict"}])
ov("done-without-ack", O1, [{"action": "done", "actor": "tactical", "expect": "done"}])
ov("order-to-all", {"kind": "order", "from": "captain", "to": "all", "state": "issued"},
   [{"action": "ack", "actor": "helm", "expect": "acked"}, {"action": "ack", "actor": "captain", "expect_err": "not_permitted"}])
ov("cancel-only-by-issuer", O1, [{"action": "cancel", "actor": "tactical", "expect_err": "not_permitted"}, {"action": "cancel", "actor": "captain", "expect": "cancelled"},
                                 {"action": "ack", "actor": "tactical", "expect_err": "conflict"}])
ov("cancel-after-done", O1, [{"action": "done", "actor": "tactical", "expect": "done"}, {"action": "cancel", "actor": "captain", "expect_err": "conflict"}])
R1 = {"kind": "request", "from": "tactical", "to": "engineering", "state": "issued"}
ov("request-accept", R1, [{"action": "accept", "actor": "engineering", "expect": "accepted"}, {"action": "accept", "actor": "engineering", "expect_err": "conflict"}])
ov("request-sender-cannot-accept", R1, [{"action": "accept", "actor": "tactical", "expect_err": "not_permitted"}, {"action": "deny", "actor": "tactical", "expect_err": "not_permitted"}])
ov("request-deny", R1, [{"action": "deny", "actor": "engineering", "expect": "denied"}])
ov("request-sender-cancels", R1, [{"action": "cancel", "actor": "tactical", "expect": "cancelled"}])
ov("order-verbs-do-not-apply-to-requests", R1, [{"action": "ack", "actor": "engineering", "expect_err": "conflict"}])
ov("expiry", dict(O1, expires_t=100), [{"action": "expire", "actor": "system", "now": 99, "expect_err": "conflict"},
                                       {"action": "expire", "actor": "system", "now": 100, "expect": "expired"}])
dump("orders.json", {"description": "Order and request lifecycles (spec/18.4). 'order' is the starting state; each step names an action and the acting role; 'expect' is the new state or 'expect_err' the error code (not_permitted: wrong role; conflict: invalid transition). Steps run in sequence on the evolving order.",
                     "vectors": ORD})

RO = {"captain": {"holder": "Mara", "ai": False, "ai_mode": "off"}, "helm": {"holder": None, "ai": True, "ai_mode": "auto"},
      "tactical": {"holder": "Ilex", "ai": False, "ai_mode": "advise"}, "security": {"holder": None, "ai": False, "ai_mode": "off"},
      "science": {"holder": "Pip", "ai": False, "ai_mode": "off"}}
RS = []


def rs(name, steps):
    RS.append({"name": name, "roster": RO, "steps": steps})


rs("leave-hands-the-role-to-the-ai-when-its-mode-allows", [{"event": {"event": "leave", "role": "tactical", "player": "Ilex"}, "result": "ok", "role": "tactical", "holder": None, "ai": True}])
rs("leave-with-ai-mode-off-leaves-the-role-vacant", [{"event": {"event": "leave", "role": "science", "player": "Pip"}, "result": "ok", "role": "science", "holder": None, "ai": False}])
rs("leave-by-someone-else-is-a-conflict", [{"event": {"event": "leave", "role": "tactical", "player": "Zed"}, "result": "conflict", "role": "tactical", "holder": "Ilex", "ai": False}])
rs("player-takes-an-ai-role-at-once", [{"event": {"event": "join", "role": "helm", "player": "Quill"}, "result": "ok", "role": "helm", "holder": "Quill", "ai": False}])
rs("cannot-take-a-held-role", [{"event": {"event": "join", "role": "tactical", "player": "Zed"}, "result": "console_taken", "role": "tactical", "holder": "Ilex", "ai": False}])
rs("join-a-vacant-role", [{"event": {"event": "join", "role": "security", "player": "Quill"}, "result": "ok", "role": "security", "holder": "Quill", "ai": False}])
rs("captain-relieves", [{"event": {"event": "relieve", "role": "tactical", "by": "captain"}, "result": "ok", "role": "tactical", "holder": None, "ai": True}])
rs("others-cannot-relieve", [{"event": {"event": "relieve", "role": "tactical", "by": "science"}, "result": "not_permitted", "role": "tactical", "holder": "Ilex", "ai": False}])
rs("cannot-relieve-an-ai", [{"event": {"event": "relieve", "role": "helm", "by": "captain"}, "result": "conflict", "role": "helm", "holder": None, "ai": True}])
rs("captain-assigns", [{"event": {"event": "assign", "role": "security", "player": "Quill", "by": "captain"}, "result": "ok", "role": "security", "holder": "Quill", "ai": False},
                       {"event": {"event": "assign", "role": "science", "player": "Zed", "by": "tactical"}, "result": "not_permitted", "role": "science", "holder": "Pip", "ai": False}])
rs("holder-hands-off", [{"event": {"event": "handoff", "role": "tactical", "player": "Zed", "by": "Ilex"}, "result": "ok", "role": "tactical", "holder": "Zed", "ai": False},
                        {"event": {"event": "handoff", "role": "tactical", "player": "Pip", "by": "Ilex"}, "result": "not_permitted", "role": "tactical", "holder": "Zed", "ai": False}])
rs("no-handoff-of-an-ai-role", [{"event": {"event": "handoff", "role": "helm", "player": "Zed", "by": "Zed"}, "result": "not_permitted", "role": "helm", "holder": None, "ai": True}])
rs("captain-sets-ai-mode", [{"event": {"event": "ai_mode", "role": "helm", "mode": "off", "by": "captain"}, "result": "ok", "role": "helm", "holder": None, "ai": False},
                            {"event": {"event": "ai_mode", "role": "helm", "mode": "auto", "by": "captain"}, "result": "ok", "role": "helm", "holder": None, "ai": True},
                            {"event": {"event": "ai_mode", "role": "helm", "mode": "off", "by": "tactical"}, "result": "not_permitted", "role": "helm", "holder": None, "ai": True}])
rs("ai-mode-does-not-touch-a-human", [{"event": {"event": "ai_mode", "role": "tactical", "mode": "off", "by": "captain"}, "result": "ok", "role": "tactical", "holder": "Ilex", "ai": False}])
dump("roster.json", {"description": "Role handoff and AI crew (spec/18.5). Each scenario starts from 'roster' (role -> holder, ai flag, ai_mode) and applies events in order; after each, the named role must have the stated holder and ai flag and the result code must match.",
                     "scenarios": RS})

ART = {"federation.explorer_cruiser": "fed_cruiser", "klingon.battlecruiser": "kdf_bc", "battlecruiser": "generic_bc", "cruiser": "cruiser",
       "klingon.default": "kdf_generic", "planet": "planet_marker", "default": "marker2"}
dump("art-lookup.json", {
    "description": "Contact art lookup and key normalisation (spec/07.8). norm: lower case, every run of characters outside a-z0-9 becomes one underscore, edge underscores dropped. The art map key chain for a contact is: <empire>.<class>, <class>, <empire>.default, <type>, default; the first present key wins, else the scene's 'default' (here 'marker'). zone_matches: a sprite zone id matches a Space.Damage.Stat system name when their normalised forms are equal.",
    "norm": [{"in": "Explorer Cruiser", "out": "explorer_cruiser"}, {"in": "Battlecruiser", "out": "battlecruiser"}, {"in": "Raptor Warbird", "out": "raptor_warbird"},
             {"in": "Mercantile Raider", "out": "mercantile_raider"}, {"in": "Port_Nacelle", "out": "port_nacelle"}, {"in": "  Marauder ", "out": "marauder"},
             {"in": "Raptor-Warbird", "out": "raptor_warbird"}, {"in": "UFP 40-EA1", "out": "ufp_40_ea1"}],
    "art": ART,
    "select": [
        {"name": "empire-and-class", "empire": "federation", "class": "Explorer Cruiser", "type": "Ship", "expect": "fed_cruiser"},
        {"name": "other-empire-same-class-name", "empire": "klingon", "class": "Battlecruiser", "type": "Ship", "expect": "kdf_bc"},
        {"name": "class-only-for-an-empire-without-its-own-art", "empire": "romulan", "class": "Battlecruiser", "type": "Ship", "expect": "generic_bc"},
        {"name": "empire-default", "empire": "klingon", "class": "Freighter", "type": "Ship", "expect": "kdf_generic"},
        {"name": "no-empire", "class": "Cruiser", "type": "Ship", "expect": "cruiser"},
        {"name": "falls-to-default", "empire": "ferengi", "class": "Mercantile Raider", "type": "Ship", "expect": "marker2"},
        {"name": "type-key", "empire": "vulcan", "class": "M", "type": "Planet", "expect": "planet_marker"}],
    "select_empty_map": {"art": {}, "empire": "klingon", "class": "Battlecruiser", "type": "Ship", "expect": "marker"},
    "chain": [{"empire": "klingon", "class": "Raptor Warbird", "type": "Ship", "expect": ["klingon.raptor_warbird", "raptor_warbird", "klingon.default", "ship", "default"]},
              {"class": "Marauder", "expect": ["marauder", "default"]}],
    "zone_matches": [{"zone": "port_nacelle", "system": "Port_Nacelle", "expect": True}, {"zone": "hull", "system": "Hull", "expect": True},
                     {"zone": "port_nacelle", "system": "Starboard_Nacelle", "expect": False}]})
dump("mnemonics.json", {
    "description": "Automatic mnemonic letters for the focusable controls of one screen (spec/06.12), in focus order. Explicit 'key' values are honoured first (a later duplicate loses); others take the first unused letter of their text (a-z0-9, case-insensitive), else the first free character of a-z0-9, else null.",
    "vectors": [
        {"name": "orders-board", "controls": [{"id": "ack", "text": "ACK"}, {"id": "done", "text": "DONE"}, {"id": "reject", "text": "REJECT"}, {"id": "accept", "text": "ACCEPT"}, {"id": "deny", "text": "DENY"}],
         "expect": {"ack": "a", "done": "d", "reject": "r", "accept": "c", "deny": "e"}},
        {"name": "explicit-key-wins", "controls": [{"id": "stop", "text": "STOP"}, {"id": "shields", "text": "SHIELDS UP", "key": "s"}],
         "expect": {"stop": "t", "shields": "s"}},
        {"name": "duplicate-explicit-loses", "controls": [{"id": "a", "text": "Alpha", "key": "x"}, {"id": "b", "text": "Bravo", "key": "x"}], "expect": {"a": "x", "b": "b"}},
        {"name": "reserved-letters-skipped", "controls": [{"id": "quit", "text": "QUIT"}], "reserved": ["q"], "expect": {"quit": "u"}},
        {"name": "falls-to-the-pool", "controls": [{"id": "a", "text": "a"}, {"id": "b", "text": "a"}], "expect": {"a": "a", "b": "b"}},
        {"name": "no-letters-in-text", "controls": [{"id": "g", "text": "++"}], "expect": {"g": "a"}},
        {"name": "case-insensitive", "controls": [{"id": "x", "text": "Fire"}, {"id": "y", "text": "FUEL"}], "expect": {"x": "f", "y": "u"}}]})
FOCUS_MENU = {"current": "std.operations", "items": [
    {"screen": "std.operations", "label": "OPS"}, {"screen": "std.power", "label": "POWER"}, {"screen": "std.damage", "label": "DAMAGE"},
    {"screen": "std.sensors", "label": "SENSORS"}, {"screen": "std.helm", "label": "HELM"}, {"screen": "std.engineering", "label": "ENG"}]}
FOCUS_SCREENS = {
    "std.operations": [{"id": "contacts", "title": "CONTACTS", "kind": "table", "items": 4}, {"id": "scan", "title": "SCAN", "kind": "tabs", "items": 5},
                       {"id": "power", "title": "POWER", "kind": "slider"}, {"id": "actions", "title": "ACTIONS", "kind": "buttons", "items": 3}],
    "std.power": [{"id": "groups", "title": "GROUPS", "kind": "list", "items": 12}, {"id": "set", "title": "SET", "kind": "slider"}],
    "std.damage": [{"id": "teams", "title": "TEAMS", "kind": "list", "items": 3}],
    "std.sensors": [], "std.helm": [], "std.engineering": []}


def _steps(*st):
    return [dict(zip(("key", "expect", "header"), t)) if len(t) == 3 else dict(zip(("key", "expect"), t)) for t in st]


H_IN = "INPUT - Tab or F2: screen menu   Shift+Tab: last panel"
H_MENU = lambda lab: "MENU %s - Up/Down choose   Enter open   Home/End ends   Tab next area   Esc input line" % lab
H_TABLE = "PANEL CONTACTS - Up/Down row   Enter select   Tab next area   Shift+Tab back   Esc input line"
H_TABS = "PANEL SCAN - Left/Right tab   Enter open   Tab next area   Shift+Tab back   Esc input line"
H_SLIDER = "PANEL POWER - Left/Right adjust   Tab next area   Shift+Tab back   Esc input line"
H_BUTTONS = "PANEL ACTIONS - Left/Right button   Enter press   letter presses   Tab next area   Esc input line"
dump("focus.json", {
    "description": "Keyboard model of the cell renderer (spec 6.12): focus mode has AREAS, the SCREEN MENU first, then the screen's PANELS; the input line is outside. The input line always works. Tab on an EMPTY line (or F2, always) enters focus mode on the MENU; Shift+Tab on an empty line enters on the LAST panel. Tab/Shift+Tab move between areas and wrap. MENU: Up/Down move a visible highlight through the LISTED screens (wrapping; the menu lists only the screens available to the console, never a locked or non-screen entry), Home/End/PgUp/PgDn jump, Enter opens the highlighted screen and moves focus to its FIRST panel, Esc leaves to the input line. PANEL: Up/Down move within lists/tables/tab rows and stop at the ends, Left/Right move between tabs/buttons or adjust sliders, Enter activates, mnemonic letters press. `[` `]` and digits 1-9 are SECONDARY aliases (previous/next/nth screen) from anywhere in focus mode. Esc and any unbound printable key return to the input line (the key is typed). Shift/Alt arrows are never bound. `header` is the exact header/status line after the step (6.12.2): it names the area and lists the keys valid there.",
    "menu": FOCUS_MENU, "screens": FOCUS_SCREENS, "mnemonics": {"hatch": "h", "doors": "d"}, "page": 5,
    "scenarios": [
        {"name": "tab-on-empty-line-lands-on-the-menu", "steps": _steps(("tab", ["enter_focus", "area:menu"], H_MENU("OPS")))},
        {"name": "tab-with-text-stays-in-the-input-line", "steps": [{"key": "tab", "line_empty": False, "expect": ["input:tab"], "header": H_IN}, {"key": "a", "expect": ["input:a"]}]},
        {"name": "f2-enters-on-the-menu-even-with-text", "steps": [{"key": "f2", "line_empty": False, "expect": ["enter_focus", "area:menu"], "header": H_MENU("OPS")}]},
        {"name": "shift-tab-on-an-empty-line-lands-on-the-last-panel", "steps": _steps(("shift_tab", ["enter_focus", "area:actions"], H_BUTTONS))},
        {"name": "tab-cycles-areas-and-wraps", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("tab", ["area:contacts"], H_TABLE), ("tab", ["area:scan"], H_TABS), ("tab", ["area:power"], H_SLIDER),
                                                              ("tab", ["area:actions"], H_BUTTONS), ("tab", ["area:menu"], H_MENU("OPS")), ("shift_tab", ["area:actions"], H_BUTTONS), ("shift_tab", ["area:power"]))},
        {"name": "menu-arrows-move-the-highlight-through-the-listed-screens-and-wrap", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("down", ["menu:std.power"], H_MENU("POWER")), ("down", ["menu:std.damage"]),
                                                                                              ("down", ["menu:std.sensors"], H_MENU("SENSORS")), ("up", ["menu:std.damage"]), ("up", ["menu:std.power"]), ("up", ["menu:std.operations"]), ("up", ["menu:std.engineering"], H_MENU("ENG")), ("down", ["menu:std.operations"]))},
        {"name": "menu-home-end-pgup-pgdn", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("end", ["menu:std.engineering"]), ("home", ["menu:std.operations"]), ("pgdn", ["menu:std.engineering"]), ("pgup", ["menu:std.operations"]))},
        {"name": "enter-opens-the-screen-and-focuses-its-first-panel", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("down", ["menu:std.power"]), ("enter", ["open:std.power", "area:groups"], "PANEL GROUPS - Up/Down row   Enter select   Tab next area   Shift+Tab back   Esc input line"))},
        {"name": "left-and-right-do-nothing-in-the-menu", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("left", ["ignore"], H_MENU("OPS")), ("right", ["ignore"]))},
        {"name": "opening-a-screen-without-panels-stays-on-the-menu", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("end", ["menu:std.engineering"]), ("enter", ["open:std.engineering", "area:menu"], H_MENU("ENG")), ("tab", ["area:menu"]))},
        {"name": "esc-steps-out-to-the-input-line-from-the-menu-and-from-a-panel", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("esc", ["leave_focus"], H_IN), ("enter", ["input:enter"]), ("tab", ["enter_focus", "area:menu"]), ("tab", ["area:contacts"]), ("esc", ["leave_focus"], H_IN))},
        {"name": "table-rows-stop-at-the-ends", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("tab", ["area:contacts"]), ("up", ["move:0"]), ("down", ["move:1"]), ("end", ["move:3"]), ("down", ["move:3"]), ("pgup", ["move:0"]), ("enter", ["activate:contacts:0"]))},
        {"name": "tab-rows-left-right-and-up-down", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("tab", ["area:contacts"]), ("tab", ["area:scan"]), ("right", ["tab:1"]), ("right", ["tab:2"]), ("down", ["tab:3"]), ("right", ["tab:4"]), ("right", ["tab:4"]), ("left", ["tab:3"]), ("enter", ["activate:scan:3"]))},
        {"name": "sliders-adjust-with-arrows-and-plus-minus", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("tab", ["area:contacts"]), ("tab", ["area:scan"]), ("tab", ["area:power"]), ("right", ["adjust:+1"]), ("left", ["adjust:-1"]), ("+", ["adjust:+1"]), ("-", ["adjust:-1"]), ("enter", ["ignore"]))},
        {"name": "buttons-move-press-and-mnemonics", "steps": _steps(("shift_tab", ["enter_focus", "area:actions"]), ("right", ["tab:1"]), ("enter", ["activate:actions:1"]), ("h", ["press:hatch"]), ("d", ["press:doors"]))},
        {"name": "bracket-keys-and-digits-are-secondary-aliases-from-anywhere", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("tab", ["area:contacts"]), ("]", ["open:std.power", "area:groups"]), ("[", ["open:std.operations", "area:contacts"]), ("2", ["open:std.power", "area:groups"]),
                                                                                                  ("4", ["open:std.sensors", "area:menu"], H_MENU("SENSORS")), ("9", ["ignore"]))},
        {"name": "alias-next-and-previous-step-over-the-listed-screens-and-wrap", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("]", ["open:std.power", "area:groups"]), ("]", ["open:std.damage", "area:teams"]), ("]", ["open:std.sensors", "area:menu"]),
                                                                                                ("]", ["open:std.helm", "area:menu"]), ("]", ["open:std.engineering", "area:menu"]), ("]", ["open:std.operations", "area:contacts"]), ("[", ["open:std.engineering", "area:menu"]))},
        {"name": "digits-and-brackets-are-typed-in-the-input-line", "steps": _steps(("2", ["input:2"]), ("]", ["input:]"]))},
        {"name": "zero-and-unbound-printable-keys-leave-focus-and-are-typed", "steps": _steps(("tab", ["enter_focus", "area:menu"]), ("0", ["leave_focus", "input:0"]), ("tab", ["enter_focus", "area:menu"]), ("tab", ["area:contacts"]), ("z", ["leave_focus", "input:z"]))},
        {"name": "shift-and-alt-arrows-are-never-bound", "steps": _steps(("shift_up", ["input:shift_up"]), ("tab", ["enter_focus", "area:menu"]), ("shift_up", ["ignore"]), ("alt_left", ["ignore"]))},
        {"name": "rebound-focus-key-works-with-text", "focus_key": "f3", "steps": [{"key": "tab", "line_empty": False, "expect": ["input:tab"]}, {"key": "f3", "line_empty": False, "expect": ["enter_focus", "area:menu"], "header": H_MENU("OPS")}]},
        {"name": "rebound-screen-keys", "prev_key": "<", "next_key": ">", "steps": _steps(("tab", ["enter_focus", "area:menu"]), (">", ["open:std.power", "area:groups"]), ("<", ["open:std.operations", "area:contacts"]), ("]", ["leave_focus", "input:]"]))}]})

# ---- textport.json: geometry floors, textport_default, the animated LOG toggle and screen-off (spec 6.13.1)
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cmcp_ref as _ref
TP_AREAS = [{"name": "cell-80x24", "class": "cell", "area": [80, 23]}, {"name": "cell-120x40", "class": "cell", "area": [120, 39]},
            {"name": "cell-200x50", "class": "cell", "area": [200, 49]}, {"name": "cell-227x62", "class": "cell", "area": [227, 61]},
            {"name": "gpu-1100x720", "class": "gpu", "window": [1100, 720]}, {"name": "gpu-1600x900", "class": "gpu", "window": [1600, 900]},
            {"name": "gpu-1920x1080", "class": "gpu", "window": [1920, 1080]}, {"name": "gpu-2560x1440", "class": "gpu", "window": [2560, 1440]}]
tp_vecs = []
for a in TP_AREAS:
    if a["class"] == "gpu":
        a["scale"] = round(min(a["window"][0] / 1600, a["window"][1] / 900), 6)
        a["area"] = list(a["window"])
    for maxc in ((80,) if a["name"] not in ("cell-200x50", "gpu-1600x900") else (60, 80, 120)):
        cap = _ref.cap_units(a["class"], maxc, a.get("scale", 1.0))
        for lay in ("stacked", "side"):
            for st in ("compact", "balanced", "large", "expanded", "off"):
                r = _ref.textport_rect(a["area"], lay, st, cls=a["class"], cap=cap)
                v = {"name": "%s-%s-%s%s" % (a["name"], lay, st, "" if maxc == 80 else "-max%d" % maxc), "class": a["class"], "area": a["area"], "layout": lay, "state": st, "max_cols": maxc,
                     "cap": cap, "min_extent": _ref.textport_min(a["area"], lay, st, a["class"], cap), "textport": r["textport"], "panels": r["panels"]}
                if "scale" in a:
                    v["scale"] = a["scale"]
                tp_vecs.append(v)
TWEEN_A = [0, 12, 80, 11]
dump("textport.json", {
    "description": "Textport geometry and the animated LOG toggle (spec 6.13.1). `area` is the content area EXCLUDING the real input line (cells for cell, scene pixels for gpu; 80x24 and 120x40 terminals lose one row to the input line). The player's setting `textport_default` (compact | balanced | large, default balanced) picks the resting state: compact is the theme's own small size (at least 20% of the height, at least 6 rows in cell) and is only offered together with the animated LOG toggle; balanced (the DEFAULT) is at least 35% of the height (stacked) or 50% of the width (side), and at least 8 rows in cell; large at least 50% / 65%. The LOG toggle moves to `expanded` (at least 80%) and back; screen-off gives the whole area. `textport` is the smallest legal rectangle and `panels` what is left for the other widgets (a one-line strip when expanded, none when off). A client may use a larger textport, never a smaller one, EXCEPT in the side layout where compact/balanced/large are CAPPED at `cap` (port.max_cols columns: cells for cell, device px for gpu from the monospace metrics 0.6 x type.mono x the scene scale; expanded is not capped): the width is then min(fraction x width, cap) and the rest goes to the widget column (text on the LEFT, widgets on the right). `layouts` resolve the textport_layout setting. `bad` lists rectangles that must be rejected; `tween` the toggle's animation; `toggles` the state machine.",
    "vectors": tp_vecs,
    "layouts": [
        {"name": "auto-wide-cell", "setting": "auto", "class": "cell", "width": 120, "expect": {"layout": "side", "side": "left"}},
        {"name": "auto-narrow-cell", "setting": "auto", "class": "cell", "width": 119, "expect": {"layout": "stacked", "side": None}},
        {"name": "auto-wide-gpu", "setting": "auto", "class": "gpu", "width": 1100, "expect": {"layout": "side", "side": "left"}},
        {"name": "auto-narrow-gpu", "setting": "auto", "class": "gpu", "width": 1099, "expect": {"layout": "stacked", "side": None}},
        {"name": "right-mirrors-even-when-narrow", "setting": "right", "class": "cell", "width": 80, "expect": {"layout": "side", "side": "right"}},
        {"name": "left-forces-side", "setting": "left", "class": "gpu", "width": 900, "expect": {"layout": "side", "side": "left"}},
        {"name": "stacked-forces-stacked-even-when-wide", "setting": "stacked", "class": "gpu", "width": 2560, "expect": {"layout": "stacked", "side": None}}],
    "bad": [{"name": "side-balanced-wider-than-the-cap", "area": [227, 61], "layout": "side", "state": "balanced", "cap": 80, "class": "cell", "rect": [0, 0, 114, 61]},
            {"name": "side-balanced-narrower-than-the-floor", "area": [120, 39], "layout": "side", "state": "balanced", "cap": 80, "class": "cell", "rect": [0, 0, 40, 39]},
            {"name": "stacked-balanced-too-short", "area": [80, 23], "layout": "stacked", "state": "balanced", "rect": [0, 15, 80, 8]},
            {"name": "side-balanced-too-narrow", "area": [1100, 720], "layout": "side", "state": "balanced", "rect": [600, 0, 500, 720]},
            {"name": "compact-below-20-percent", "area": [1600, 900], "layout": "stacked", "state": "compact", "rect": [0, 730, 1600, 170]},
            {"name": "cell-compact-below-6-rows", "area": [80, 23], "layout": "stacked", "state": "compact", "class": "cell", "rect": [0, 18, 80, 5]},
            {"name": "large-below-60-percent", "area": [1600, 900], "layout": "stacked", "state": "large", "rect": [0, 460, 1600, 440]},
            {"name": "cell-balanced-below-8-rows", "area": [80, 12], "layout": "stacked", "state": "balanced", "class": "cell", "rect": [0, 7, 80, 5]},
            {"name": "expanded-must-be-80pct", "area": [1600, 900], "layout": "stacked", "state": "expanded", "rect": [0, 360, 1600, 540]},
            {"name": "off-must-fill-the-area", "area": [120, 39], "layout": "stacked", "state": "off", "rect": [0, 4, 120, 35]},
            {"name": "outside-the-area", "area": [80, 23], "layout": "stacked", "state": "balanced", "rect": [0, 10, 80, 20]}],
    "tween": {
        "description": "The LOG toggle ANIMATES the textport rectangle between states. gpu: eased (inOutCubic), 250-400 ms (320), continuous. cell: stepwise, 4 whole-unit frames over 150-250 ms (200), linear, or instant on a slow terminal. Reduced motion: instant. Calm mode may slow it (x1.5). The final rectangle is exactly the target state's rectangle and obeys the floors; input and scrolling keep working throughout; the other panels fade out while the textport grows and back in on the way back (panels_opacity).",
        "plans": [
            {"name": "gpu-default", "class": "gpu", "expect": {"duration_ms": 320, "steps": 0, "easing": "inOutCubic"}},
            {"name": "gpu-calm", "class": "gpu", "calm": True, "expect": {"duration_ms": 480, "steps": 0, "easing": "inOutCubic"}},
            {"name": "gpu-reduced-motion", "class": "gpu", "reduced": True, "expect": {"duration_ms": 0, "steps": 1, "easing": "none"}},
            {"name": "cell-default", "class": "cell", "expect": {"duration_ms": 200, "steps": 4, "easing": "linear"}},
            {"name": "cell-calm", "class": "cell", "calm": True, "expect": {"duration_ms": 300, "steps": 4, "easing": "linear"}},
            {"name": "cell-slow-terminal-is-instant", "class": "cell", "slow": True, "expect": {"duration_ms": 0, "steps": 1, "easing": "none"}},
            {"name": "cell-reduced-motion", "class": "cell", "reduced": True, "expect": {"duration_ms": 0, "steps": 1, "easing": "none"}},
            {"name": "no-change-is-instant", "class": "gpu", "same": True, "expect": {"duration_ms": 0, "steps": 1, "easing": "none"}}],
        "ease": [{"easing": "inOutCubic", "t": t, "expect": e} for t, e in ((0, 0), (0.25, 0.0625), (0.5, 0.5), (0.75, 0.9375), (1, 1))],
        "cell_steps": [{"name": "grow-to-expanded", "from": _ref.textport_rect([80, 23], "stacked", "balanced", cls="cell")["textport"],
                        "to": _ref.textport_rect([80, 23], "stacked", "expanded", cls="cell")["textport"], "steps": 4,
                        "expect": [[0, 12, 80, 12], [0, 9, 80, 14], [0, 7, 80, 17], [0, 4, 80, 19]]},
                       {"name": "shrink-to-compact", "from": _ref.textport_rect([80, 23], "stacked", "expanded", cls="cell")["textport"],
                        "to": _ref.textport_rect([80, 23], "stacked", "compact", cls="cell")["textport"], "steps": 4,
                        "expect": [[0, 7, 80, 16], [0, 11, 80, 13], [0, 14, 80, 9], [0, 17, 80, 6]]}],
        "panels_opacity": [{"progress": 0, "to_expanded": True, "expect": 1.0}, {"progress": 0.25, "to_expanded": True, "expect": 0.75},
                           {"progress": 1, "to_expanded": True, "expect": 0.0}, {"progress": 0.25, "to_expanded": False, "expect": 0.25}, {"progress": 1, "to_expanded": False, "expect": 1.0}]},
    "toggles": [
        {"name": "log-toggles-balanced-and-expanded", "start_collapsed": False, "events": ["log_toggle", "log_toggle"], "expect": ["expanded", "balanced"]},
        {"name": "log-returns-to-the-players-setting", "textport_default": "compact", "events": ["log_toggle", "log_toggle"], "expect": ["expanded", "compact"]},
        {"name": "large-setting", "textport_default": "large", "events": ["log_toggle", "log_toggle"], "expect": ["expanded", "large"]},
        {"name": "setting-change-takes-effect-at-rest", "events": ["setting:large", "log_toggle", "setting:compact", "log_toggle"], "expect": ["large", "expanded", "expanded", "compact"]},
        {"name": "screen-off-hides-everything", "events": ["screen_toggle", "data", "screen_toggle"], "expect": ["off", "off", "balanced"]},
        {"name": "log-while-off-restores-the-screen", "events": ["screen_toggle", "log_toggle"], "expect": ["off", "balanced"]},
        {"name": "expanded-survives-console-switch-and-screen-off", "events": ["log_toggle", "console_switch", "screen_toggle", "screen_toggle"], "expect": ["expanded", "expanded", "off", "expanded"]},
        {"name": "start-collapsed-begins-off", "start_collapsed": True, "events": ["data", "context_push", "screen_toggle"], "expect": ["off", "off", "balanced"]},
        {"name": "theme-change-keeps-state", "events": ["log_toggle", "theme_change", "context_pop"], "expect": ["expanded", "expanded", "expanded"]}]})

# ---- cell-glyphs.json: the cell renditions' glyph library (corner patterns, edge tiles, radars, pill, elbows)
import cell_glyphs as _CG
_gl = {"description": "The glyph library the cell renditions name (spec 19.8): corner patterns (top-left; the other corners mirror with the mirror maps), edge tiles (one row, repeated, cut to the width), radar sets, the pill glyphs, and elbow vectors computed by elbow_grid (sub-cell quadrant glyphs; radii in rows, a radius spans r rows and 2r columns).",
       "quadrants": _CG.QUADRANTS, "corners": _CG.CORNERS, "mirror_h": _CG.MIRROR_H, "mirror_v": _CG.MIRROR_V, "edges": _CG.EDGES, "radars": _CG.RADARS, "pill": _CG.PILL}
_gl["mirrored_corners"] = [{"style": st, "corner": c_, "rows": _ref.corner_pattern(_gl, st, c_)} for st in ("round", "jagged", "ornate") for c_ in ("tl", "tr", "bl", "br")]
_gl["edge_rows"] = [{"style": st, "edge": e_, "width": 11, "row": _ref.edge_row(_gl, st, e_, 11)} for st in ("zigzag", "wave", "ornate") for e_ in ("top", "bottom")]
_gl["elbows"] = [dict(c_, rows=_ref.elbow_grid(c_["corner"], c_["w"], c_["h"], c_["bar"], c_["side"], c_["ro"], c_["ri"])) for c_ in _CG.ELBOW_CASES]
dump("cell-glyphs.json", _gl)

# ---- results.json and alert.json: scan results as data (4.3.1), the sensors scan tabs (6.x), the alert control (6.15)
import crew_screens as _CS
_CATALOGUE = {c_["name"]: c_ for c_ in json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "examples", "commands.catalogue.json")))}
_pol = []
for _name, _cmd, _msg in [("srs-text-none", "scan.srs", {"text": "none"}), ("lrs-text-none", "scan.lrs", {"text": "none"}), ("passive-text-none", "scan.passive", {"text": "none", "args": {"cid": 17}}),
                          ("internal-text-none", "scan.internal", {"text": "none"}), ("dock-text-none", "scan.dock", {"text": "none"}),
                          ("srs-auto-prints", "scan.srs", {}), ("srs-explicit-auto-prints", "scan.srs", {"text": "auto"}),
                          ("mutating-verb-keeps-its-text", "dmg.assign", {"text": "none"}), ("alert-set-keeps-its-echo", "alert.set", {"text": "none"}),
                          ("read-only-verb-without-result-doc-prints", "scan.transporter", {"text": "none"})]:
    _spec = _CATALOGUE[_cmd]
    _pol.append({"name": _name, "cmd": _cmd, "msg": _msg, "expect": _ref.result_route(_spec, _msg)})
dump("results.json", {
    "description": "Results as data (spec 4.3.1). Cobra.Cmd.text is auto (default) or none. For a READ-ONLY verb with a result_doc in the catalogue, text none makes the server send ONLY the result document (and the Cobra.Reply, `text: suppressed`) and not print the typed text; every other verb ignores the field and keeps its text and echo. `route` is what the server sends; `tabs` are the sensors screen's five scan buttons: mode tabs that set $ui.scan_mode and send the scan command with text none (the validator checks the reference packs carry exactly these actions); `panel` says which document each mode shows.",
    "result_docs": {k: v["result_doc"] for k, v in _CATALOGUE.items() if "result_doc" in v}, "route": _pol,
    "tabs": [{"mode": m_, "label": l_, "cmd": c_, "needs_cid": n_} for m_, l_, c_, n_ in _CS.SCAN_MODES],
    "panel": {"srs": {"pkg": "Space.Contacts", "view": "contact table"}, "lrs": {"pkg": "Space.Longrange", "view": "long-range table"},
              "passive": {"pkg": "Space.Scan.Report", "kind": "passive", "view": "report fields of the selected contact"},
              "internal": {"pkg": "Space.Scan.Report", "kind": "internal", "view": "report fields of the selected contact"},
              "dock": {"pkg": "Space.Scan.Report", "kind": "dock", "view": "report fields of the selected contact"}}})
_alert = []
for _con in ["command", "tactical", "navigation", "operations", "engineering", "science", "communications", "medical", "security"]:
    _alert.append({"name": "console-" + _con, "console": _con, "current": "green", "ai": False, "expect": _ref.alert_control(_CATALOGUE, _con, "green")})
_alert.append({"name": "ship-on-ai-is-read-only", "console": "tactical", "current": "red", "ai": True, "expect": _ref.alert_control(_CATALOGUE, "tactical", "red", ai=True)})
_alert.append({"name": "read-only-view", "console": "tactical", "current": "yellow", "ai": False, "readonly": True, "expect": _ref.alert_control(_CATALOGUE, "tactical", "yellow", readonly=True)})
dump("alert.json", {
    "description": "The alert control (spec 6.15): an interactive pill in the frame of every theme (gpu `alert_control`, cell status pill) showing the current alert; it opens GREEN / YELLOW / RED choices and sends alert.set {level}, echoing the typed form `alert red`. Enabled when the manned console is in the catalogue's consoles list for alert.set, the ship is not on AI and the view is not read-only; otherwise dim with the hint (`man tactical`; `ai off` on an AI ship). A key (cell focus-mode and F5, rebindable; gpu Alt+A) opens the chooser on the NEXT level; Enter confirms, Esc cancels.",
    "catalogue": {"alert.set": {"consoles": _CATALOGUE["alert.set"]["consoles"], "text": _CATALOGUE["alert.set"]["text"]}}, "states": _alert,
    "choices": [{"current": c_, "expect": _ref.alert_choices(c_)} for c_ in ("green", "yellow", "red")],
    "cycle": [{"current": c_, "expect": _ref.alert_next(c_)} for c_ in ("green", "yellow", "red")],
    "commands": [{"level": lv, "expect": _ref.alert_command({"alert.set": _CATALOGUE["alert.set"]}, lv)} for lv in ("green", "yellow", "red")]})

# ---- consent.json: the pack_consent policy (8.8)
_cons = []
for _st in ("always", "ask", "never"):
    for _ev in ("first_use", "first_use_unsigned", "official_signed", "update_minor_same_key", "major_bump", "key_changed", "new_needs_widgets", "invalid_pack"):
        _cons.append({"name": "%s-%s" % (_st, _ev.replace("_", "-")), "setting": _st, "event": _ev, "expect": _ref.consent_policy(_st, _ev)})
dump("consent.json", {
    "description": "Pack consent (spec 8.8). Setting pack_consent = always (DEFAULT) | ask | never. It applies to every kind of pack (layout, theme, sound) that PASSED every other check (origin pinned to the announced Welcome.assets origin, SHA-256 verified, size cap, schema and limits, data only): those checks never depend on the setting. always: apply automatically; a major version bump or a changed signing key from the same game also applies but prints ONE notice line (`notice`: 'Accepted interface pack <id> <version> from <host>'). ask: the prompt of 8.8 (once per pack id/version/key; an official pinned signature and a same-key minor update apply silently). never: refuse every pack, keep the built-ins, no prompt. An invalid pack is never offered or applied under any setting.",
    "default": "always", "notice_template": "Accepted interface pack {id} {version} from {host}",
    "notice_example": {"id": "fspace-klingon", "version": "2.0.0", "host": "game.example", "expect": _ref.consent_notice("fspace-klingon", "2.0.0", "game.example")}, "cases": _cons})

# ---- notices.json: the notice line state machine (6.16)
def _n(i, text, kind="info", state="done", **kw):
    return dict({"id": i, "kind": kind, "text": text, "state": state}, **kw)


_DL = _n("t-romulan", "Downloading Romulan theme pack...", "download", "active", progress={"done": 40, "total": 100})
_DONE = _n("t-romulan", "Downloaded Romulan theme pack", "download", "done")
_FAIL = _n("t-romulan", "Could not download Romulan theme pack: hash mismatch, using built-in", "download", "failed")
_SC = []


def _sc(name, events, samples, note=""):
    out, log = _ref.notice_run([{"t": t, "post": r} for t, r in events], samples)
    _SC.append({"name": name, "note": note, "events": [{"t": t, "post": r} for t, r in events], "samples": [{"t": t, "expect": out[t]} for t in samples], "log": log})


_sc("download-progress-then-done-lingers-5500", [(0, _DL), (4000, _DONE)], [0, 3999, 4000, 9499, 9500], "the done notice replaces its own downloading notice in place; the active one is sticky")
_sc("progress-updates-in-place", [(0, _DL), (300, dict(_DL, progress={"done": 80, "total": 100}))], [0, 299, 300, 20000], "same id: the visible line updates at once; sticky while active")
_sc("bytes-only-progress", [(0, _n("s", "Downloading sounds...", "download", "active", progress={"done": 12288}))], [0], "no total: the size, not a percent")
_sc("failure-lingers-8000-and-goes-to-the-log", [(0, _FAIL)], [0, 7999, 8000], "failures linger 8 s and are also written to the output log")
_sc("info-lingers-4000", [(0, _n("i", "Using theme klingon 1.0.1 (downloaded)", "using"))], [0, 5499, 5500], "using/accepted/warning default to the done linger (5500); info 4000")
_sc("info-kind-lingers-4000", [(0, _n("i", "Alert changed to red"))], [0, 3999, 4000])
_sc("explicit-ttl-wins", [(0, _n("i", "Quick", ttl_ms=2000))], [1999, 2000])
_sc("error-kind-is-logged-and-lingers-8000", [(0, _n("e", "alert.set: not_available (man tactical)", "error"))], [0, 7999, 8000], "command errors with hints")
_sc("quick-successive-notices-each-show-at-least-1200", [(0, _n("A", "A")), (100, _n("B", "B")), (200, _n("C", "C"))], [0, 1199, 1200, 2399, 2400, 3599, 3600], "FIFO: each is visible for the minimum before the next")
_sc("newest-replaces-the-visible-one-when-it-has-been-up-1200", [(0, _n("A", "A")), (2000, _n("B", "B"))], [1999, 2000, 5999, 6000])
_sc("queue-holds-at-most-four-the-oldest-waiting-is-dropped", [(i * 10, _n(n, n)) for i, n in enumerate("ABCDEFG")], [0, 1199, 1200, 2400, 3600, 4800, 9000], "A shows; B..G queue; the queue keeps four (D E F G)")
_sc("a-sticky-download-yields-to-newer-notices-and-returns", [(0, _DL), (500, _n("X", "Accepted interface pack fspace-romulan 1.0.0 from game.example", "accepted"))], [0, 1199, 1200, 6699, 6700, 6701, 20000], "X waits for the minimum, replaces the download, shows its linger; the download returns when no non-sticky notice remains")
_sc("done-replaces-a-queued-downloading-notice-in-place", [(0, _n("A", "A")), (100, _DL), (200, _DONE)], [0, 1200, 1201, 6699, 6700], "the queued notice is updated in place, then shown with its done linger from when it becomes visible")
_sc("failed-replaces-the-visible-downloading-notice", [(0, _DL), (700, _FAIL)], [0, 699, 700, 8699, 8700], "the failure appears at once and lingers 8 s from then")
dump("notices.json", {
    "description": "The notice line (spec 6.16): ONE visible line of sticky, transient status messages at the top of the CMCP screen, as a pure state machine over timestamps (ms). A notice is {id, kind (download|accepted|using|warning|error|info), text, state (active|done|failed), ttl_ms?, progress? {pct | done[, total]}}. Same id = replaced in place. Linger after it becomes visible: done 5500, failed 8000, info 4000, error 8000, an explicit ttl_ms wins; active is sticky (progress shown as a percent when the total is known, else the size). A new id shows at once when the line is empty or the visible notice has been up 1200 ms and nothing waits; else it queues (FIFO, at most 4: the oldest waiting is dropped) and each notice shows at least 1200 ms. A sticky notice displaced by a newer one waits and returns when no non-sticky notice is visible or waiting. Errors and failures also go to the output log (`log`). Fade 150 ms, none in reduced motion.",
    "constants": {"min_ms": _ref.NOTICE_MIN_MS, "queue_max": _ref.NOTICE_QUEUE_MAX, "fade_ms": _ref.NOTICE_FADE_MS, "ttl": _ref.NOTICE_TTL},
    "fade": [{"reduced": False, "expect": 150}, {"reduced": True, "expect": 0}],
    "scenarios": _SC})

# ---- recolour.json: the alert recolour (19.3, 6.17)
_N = dict(zip("p s t q x r k bg".split(), "#4fe39a #9fd9b8 #2f9f78 #1f6a52 #e8a63a #c47a2c #7fc7a5 #020805".split()))
_R = dict(zip("p s t q x r k bg".split(), "#ff7a3a #ffb48a #c4542a #7a2a18 #ffcf5a #ff5a2a #ffa070 #0e0502".split()))
_Y = dict(zip("p s t q x r k bg".split(), "#ffd24a #ffe08a #b08a20 #6a5210 #fff0a0 #ffcc00 #ffe070 #0e0a02".split()))
_rc = []
for _m in ("full", "edge", "off"):
    for _a in ("green", "yellow", "red"):
        for _y in (None, _Y):
            _rc.append({"name": "%s-%s%s" % (_m, _a, "-with-yellow-set" if _y else ""), "mode": _m, "alert": _a, "yellow": bool(_y),
                        "expect": _ref.alert_palette(_N, _R, _m, _a, _y), "edge": _ref.alert_edge_colour("#ff7a3a", _m, _a, _y)})
dump("recolour.json", {
    "description": "The alert recolour (spec 19.3). Theme field `alert_recolour` full | edge | off (reference themes: tng soft ops tos = full, romulan ferengi = edge, klingon = full with alert_pulse, frontier = full) and the PLAYER setting `alert_recolour` theme | full | edge | off (default theme: the theme's field). green: the normal palette. off: never recoloured, no edge. red + full: the whole red set. red + edge: the normal palette with ONLY roles r (the alert pill/segment, always drawn in role r) and x (the title accent) from the red set, plus the alert EDGE (gpu alert_edge and the textport frame, cell port border) in the alert colour. yellow: edge style in EVERY theme (even in full mode), with the theme's yellow set for r and x if it has one, else the red set; its edge colour is the yellow set's r or #ffcc33. Easing: motion.alert_ms (default 800), calm x2.5, reduced motion instant; the pulse (alert-pulse.json) runs in every mode but off, on red and yellow.",
    "normal": _N, "red": _R, "yellow": _Y, "theme_edge": "#ff7a3a", "edge_roles": list(_ref.EDGE_ROLES),
    "effective": [{"player": p_, "theme": t_, "expect": _ref.effective_recolour(p_, t_)} for p_ in (None, "theme", "full", "edge", "off") for t_ in ("full", "edge", "off")],
    "palettes": _rc,
    "plans": [{"name": "%s-%s%s%s" % (m_, a_, "-calm" if c_ else "", "-reduced" if r_ else ""), "alert": a_, "mode": m_, "calm": c_, "reduced": r_, "pulse": True, "expect": _ref.alert_plan(a_, m_, c_, r_, 800, True)}
              for m_ in ("full", "edge", "off") for a_ in ("yellow", "red") for c_, r_ in ((False, False), (True, False), (False, True))],
    "reference_themes": {"tng": "full", "soft": "full", "ops": "full", "tos": "full", "klingon": "full", "romulan": "edge", "ferengi": "edge", "frontier": "full"}})

# ---- alert-pulse.json: the red-alert pulse (19.3, 6.17)
_PT = {"default": None, "klingon": {"period_ms": 800, "depth": 0.5}, "soft": {"period_ms": 1400, "depth": 0.25}, "yellow-off": {"yellow": "off"}, "disabled": {"enabled": False}}
_TS = [0, 250, 500, 750, 1000, 1500, 2000, 2500]
_ap = []
for _cls in ("gpu", "cell"):
    for _al in ("red", "yellow"):
        for _calm in (False, True):
            for _k, _tp in _PT.items():
                if _k in ("yellow-off", "disabled") and (_al == "red" or _calm):
                    continue
                for _pl in ((None,) if _k not in ("disabled",) else (None, "on")):
                    _ap.append({"name": "%s-%s%s-%s%s" % (_cls, _al, "-calm" if _calm else "", _k, "-player-on" if _pl else ""), "cls": _cls, "alert": _al, "calm": _calm, "theme_pulse": _tp, "player": _pl,
                                "samples": [{"t": t_, "expect": _ref.alert_pulse(_al, t_, _cls, _tp, _pl, _calm)} for t_ in _TS]})
_steady = []
for _n_, _kw in [("reduced-motion-is-steady", {"reduced": True}), ("green-never-pulses", {"alert": "green"}), ("recolour-off-never-pulses", {"mode": "off"}), ("player-off", {"player": "off"}),
                 ("theme-disabled", {"theme_pulse": {"enabled": False}}), ("player-on-overrides-a-disabled-theme", {"theme_pulse": {"enabled": False}, "player": "on"}),
                 ("player-theme-is-the-default", {"player": "theme"})]:
    _a = dict({"alert": "red", "cls": "gpu", "theme_pulse": None, "player": None, "calm": False, "reduced": False, "mode": "full"}, **_kw)
    _steady.append({"name": _n_, "args": _a, "t": 250, "expect": _ref.alert_pulse(_a["alert"], 250, _a["cls"], _a["theme_pulse"], _a["player"], _a["calm"], _a["reduced"], _a["mode"])})
_cols = []
for _hexa, _hexbg in [("#ff2a2a", "#120204"), ("#c47a2c", "#020805"), ("#ff5a2a", "#0e0502"), ("#ffd24a", "#120204"), ("#ff3b1f", "#140808"), ("#5a2a2a", "#140808")]:
    for _lv in (1.0, 0.65, 0.5, 0.2):
        _c = _ref.pulse_colour(_hexa, _hexbg, _lv)
        _cols.append({"alert": _hexa, "bg": _hexbg, "level": _lv, "expect": _c, "contrast": round(_ref.contrast(_c, _hexbg), 2)})
dump("alert-pulse.json", {
    "description": "The red-alert pulse (spec 19.3, 6.17). Red alert pulses by DEFAULT in every theme and both render classes; yellow is slower and gentler. It drives the alert pill, the alert edge/frame and the roles r and x, identically in `full` and `edge` recolour mode. `t` is the time (ms) since the CURRENT alert level started (it restarts at every level change). Theme field `alert_pulse` {enabled (default true), period_ms (1000; 400-4000), depth (0.35; 0.1-0.8), yellow (gentle|off)}; player setting `alert_pulse` theme (default) | on | off. Formulas: period P = period_ms, yellow x2, calm x2, cell P = max(P, 1000 x calm x yellow-factor); depth D = depth, yellow x0.5; gpu level = 1 - D (1 - cos(2 pi t / P)) / 2 (smooth, 1 at t = 0); cell phase on while (t mod P) < P/2 then dim, level 1 on and 1 - D dim (a 1 s cadence: 500 ms on, 500 ms dim). Steady (level 1) for green alert, recolour off, pulse disabled, and REDUCED MOTION. The pulsing colour is a blend from the background (level 0) to the alert colour (level 1), raised until its contrast against the background is at least 3:1 so the dim phase stays readable (pulse_colour).",
    "default": _ref.PULSE_DEFAULT, "range": _ref.PULSE_RANGE, "roles": list(_ref.PULSE_ROLES), "cell_min_ms": _ref.CELL_PULSE_MIN_MS, "contrast_floor": _ref.PULSE_CONTRAST_FLOOR,
    "enabled": [{"player": p_, "theme": t_, "expect": _ref.pulse_enabled(p_, t_)} for p_ in (None, "theme", "on", "off") for t_ in (None, {"enabled": True}, {"enabled": False})],
    "cell_boundaries": [{"t": t_, "expect": _ref.alert_pulse("red", t_, "cell")["phase"]} for t_ in (0, 499, 500, 999, 1000, 1499, 1500)],
    "cases": _ap, "steady": _steady, "colours": _cols,
    "reference_themes": {k: v for k, v in {"tng": {"enabled": True, "period_ms": 1000, "depth": 0.35, "yellow": "gentle"}, "soft": {"enabled": True, "period_ms": 1400, "depth": 0.25, "yellow": "gentle"}, "ops": {"enabled": True, "period_ms": 1000, "depth": 0.4, "yellow": "gentle"}, "tos": {"enabled": True, "period_ms": 800, "depth": 0.45, "yellow": "gentle"}, "klingon": {"enabled": True, "period_ms": 800, "depth": 0.5, "yellow": "gentle"}, "romulan": {"enabled": True, "period_ms": 1400, "depth": 0.3, "yellow": "gentle"}, "ferengi": {"enabled": True, "period_ms": 1200, "depth": 0.3, "yellow": "gentle"}, "frontier": {"enabled": True, "period_ms": 1000, "depth": 0.4, "yellow": "gentle"}}.items()}})

# ---- alert-ambient.json and hit-shake.json (6.17, 6.18)
_AMB = {"frame": {"scope": "frame", "strength": 0.3}, "hue": {"scope": "frame+hue", "strength": 0.3}, "off": {"scope": "off"}, "disabled": {"enabled": False}}
_amb = []
for _al in ("green", "yellow", "red"):
    for _k, _ta in _AMB.items():
        for _pl in (None, "on", "off"):
            for _rm in ("edge", "full"):
                _amb.append({"name": "%s-%s-%s-recolour-%s" % (_al, _k, _pl or "theme", _rm), "alert": _al, "theme": _ta, "player": _pl, "recolour": _rm,
                             "expect": _ref.ambient_look(_al, _ta, _pl, _rm, "#ff7a3a", None)})
dump("alert-ambient.json", {
    "description": "Ship-wide alert ambience (spec 6.17). On EVERY screen aboard a ship in yellow or red alert, not only console screens (also the room, dock and away context screens and the textport frame), the client shows the alert: the frame edge in the alert colour, roles r and x (the alert pill, the title accent) always as in edge mode, whatever alert_recolour says; scope frame+hue also tints the frame BACKGROUND (never the textport) toward the edge colour by strength (yellow half), except where alert_recolour full has already recoloured a red alert. The edge and hue follow the alert_pulse level. No new package: the alert is Space.Ship.Status.alert; a context may carry `ambient: false` to opt out. Theme field alert_ambient {enabled, strength 0.05-0.6, scope frame | frame+hue | off}; player setting alert_ambient theme (default) | on | off (on forces it, scope frame if the theme said off).",
    "defaults": _ref.AMBIENT_DEFAULT, "edge_roles": list(_ref.EDGE_ROLES),
    "enabled": [{"player": p_, "theme": t_, "expect": _ref.ambient_enabled(p_, t_)} for p_ in (None, "theme", "on", "off") for t_ in (None, {"enabled": False}, {"scope": "off"}, {"scope": "frame+hue"})],
    "cases": _amb,
    "pulse": [{"alert": "red", "level": lv_, "expect": _ref.ambient_look("red", {"scope": "frame+hue", "strength": 0.3}, None, "edge", "#ff7a3a", None, lv_)} for lv_ in (1.0, 0.825, 0.65)],
    "tint": [{"bg": "#020805", "colour": "#ff7a3a", "amount": a_, "expect": _ref.tint("#020805", "#ff7a3a", a_)} for a_ in (0, 0.15, 0.3, 0.6)],
    "reference_themes": {k: v for k, v in {"tng": {"enabled": True, "strength": 0.25, "scope": "frame+hue"}, "soft": {"enabled": True, "strength": 0.2, "scope": "frame"}, "ops": {"enabled": True, "strength": 0.3, "scope": "frame+hue"}, "tos": {"enabled": True, "strength": 0.3, "scope": "frame+hue"}, "klingon": {"enabled": True, "strength": 0.3, "scope": "frame+hue"}, "romulan": {"enabled": True, "strength": 0.2, "scope": "frame"}, "ferengi": {"enabled": True, "strength": 0.2, "scope": "frame"}, "frontier": {"enabled": True, "strength": 0.3, "scope": "frame+hue"}}.items()}})

_hs_t = [0, 25, 50, 100, 150, 200, 300, 400, 499, 500]
_hs = []
for _layer in ("shield", "hull"):
    for _facing in ("port", "starboard", "fore", "aft"):
        for _st in (0.2, 0.7, 1.0):
            _hs.append({"name": "%s-%s-%s" % (_layer, _facing, _st), "strength": _st, "layer": _layer, "facing": _facing, "params": _ref.shake_params(_st, _layer),
                        "samples": [{"t": t_, "expect": _ref.shake_offset(t_, _st, _layer, _facing)} for t_ in _hs_t]})
_hits = [{"t": 0, "strength": 0.3}, {"t": 150, "strength": 0.4}, {"t": 200, "strength": 0.8}, {"t": 320, "strength": 0.3}, {"t": 500, "strength": 0.3}, {"t": 900, "strength": 0.3}]
dump("hit-shake.json", {
    "description": "The hit shake (spec 6.18). On Cobra.Event kind `hit` for the player's own ship (data.cid `self`): data {shield (true: shield hit, else hull), facing fore|aft|port|starboard|dorsal|ventral, strength 0..1 | damage}. The display (the frame and the widgets, NEVER the textport or the input line) shakes. FLOOR: the strength used is max(strength, 0.4) for ANY hit on self (a shield hit often arrives with strength 0 and would otherwise not shake; the server SHOULD send a real strength). gpu: amp = 12 px x strength x (1.8 hull | 1 shield) x theme scale (x0.5 calm), capped at 36 px; duration 150 + 350 x strength x (1 hull | 0.8 shield) ms within 150..500; offset(t) = amp x (1 - t/T)^2 x (b cos(phi) + 0.35 perp(b) sin(1.7 phi)), phi = 2 pi x 18 Hz x t, b the shove for the facing (port +x, starboard -x, fore/dorsal +y, aft/ventral -y), rounded to 0.1 px; reduced motion: no shake. cell: ONE cell along the axis for 2 + round(2 x strength) (+1 hull) steps within 2..4 (calm 2) of 100 ms, alternating +b / -b. Rate limit: a new shake starts at most every 300 ms unless it is 0.25 stronger than the last started one (then after 100 ms), and never more than 3 starts per 1000 ms. Theme field hit_shake {enabled, scale 0.25-2}; player setting hit_shake theme (default) | on | off.",
    "constants": {"min_strength": _ref.SHAKE_MIN_STRENGTH, "amp_px": _ref.SHAKE_AMP_PX, "hull_factor": _ref.SHAKE_HULL_FACTOR, "amp_max_px": _ref.SHAKE_AMP_MAX_PX, "ms": list(_ref.SHAKE_MS), "hz": _ref.SHAKE_HZ, "calm_amp": _ref.SHAKE_CALM_AMP,
                  "cooldown_ms": _ref.SHAKE_COOLDOWN_MS, "override_delta": _ref.SHAKE_OVERRIDE_DELTA, "override_min_ms": _ref.SHAKE_OVERRIDE_MIN_MS, "max_per_s": _ref.SHAKE_MAX_PER_S, "cell_step_ms": _ref.CELL_SHAKE_STEP_MS},
    "strength": [{"data": d_, "hull_max": h_, "expect": _ref.hit_strength(d_, h_)} for d_, h_ in (({"strength": 0.7}, None), ({"strength": 1.7}, None), ({"damage": 50}, None), ({"damage": 500}, None), ({"damage": 120}, 1000), ({}, None))],
    "effective": [{"data": d_, "hull_max": h_, "expect": _ref.shake_strength(d_, h_)} for d_, h_ in (
        ({"shield": True, "strength": 0}, None), ({"shield": True, "strength": 0.0}, None), ({"shield": True}, None), ({"shield": True, "strength": 0.2}, None), ({"shield": True, "strength": 0.4}, None),
        ({"shield": True, "strength": 0.7}, None), ({"shield": False, "strength": 0}, None), ({"shield": False}, None), ({"damage": 5}, None), ({"damage": 500}, None), ({"shield": True, "strength": 9}, None))],
    "floor": [{"name": "zero-strength-shield-hit-shakes-like-0.4", "data": {"shield": True, "strength": 0, "facing": "port"}, "t": 20,
               "expect": _ref.shake_offset(20, _ref.shake_strength({"shield": True, "strength": 0}), "shield", "port"), "params": _ref.shake_params(_ref.shake_strength({"shield": True, "strength": 0}), "shield"),
               "cell": _ref.cell_shake(_ref.shake_strength({"shield": True, "strength": 0}), "shield", "port")},
              {"name": "zero-strength-hull-hit-shakes-like-0.4", "data": {"shield": False, "strength": 0, "facing": "fore"}, "t": 20,
               "expect": _ref.shake_offset(20, _ref.shake_strength({"shield": False, "strength": 0}), "hull", "fore"), "params": _ref.shake_params(_ref.shake_strength({"shield": False, "strength": 0}), "hull"),
               "cell": _ref.cell_shake(_ref.shake_strength({"shield": False, "strength": 0}), "hull", "fore")},
              {"name": "strong-hit-is-not-lowered", "data": {"shield": True, "strength": 0.9, "facing": "starboard"}, "t": 20,
               "expect": _ref.shake_offset(20, 0.9, "shield", "starboard"), "params": _ref.shake_params(0.9, "shield"), "cell": _ref.cell_shake(0.9, "shield", "starboard")}],
    "layer": [{"data": {"shield": True}, "expect": "shield"}, {"data": {"shield": False}, "expect": "hull"}, {"data": {}, "expect": "hull"}],
    "enabled": [{"player": p_, "theme": t_, "expect": _ref.shake_enabled(p_, t_)} for p_ in (None, "theme", "on", "off") for t_ in (None, {"enabled": False})],
    "gpu": _hs,
    "modifiers": [{"name": "calm-is-weaker", "args": {"strength": 1.0, "layer": "hull", "facing": "port", "calm": True}, "t": 20, "expect": _ref.shake_offset(20, 1.0, "hull", "port", 1.0, True)},
                  {"name": "reduced-motion-is-still", "args": {"strength": 1.0, "layer": "hull", "facing": "port", "reduced": True}, "t": 20, "expect": [0.0, 0.0]},
                  {"name": "theme-scale", "args": {"strength": 0.5, "layer": "shield", "facing": "fore", "scale": 1.4}, "t": 0, "expect": _ref.shake_offset(0, 0.5, "shield", "fore", 1.4)},
                  {"name": "amplitude-is-capped", "args": {"strength": 1.0, "layer": "hull", "facing": "port", "scale": 2.0}, "t": 0, "expect": _ref.shake_offset(0, 1.0, "hull", "port", 2.0)}],
    "cell": [{"name": "%s-%s-%s%s" % (l_, f_, s_, "-calm" if c_ else ""), "strength": s_, "layer": l_, "facing": f_, "calm": c_, "expect": _ref.cell_shake(s_, l_, f_, c_)}
             for l_ in ("shield", "hull") for f_ in ("port", "fore") for s_ in (0.1, 0.5, 1.0) for c_ in (False, True)] + [{"name": "reduced-motion-is-still", "strength": 1.0, "layer": "hull", "facing": "port", "calm": False, "reduced": True, "expect": []}],
    "schedule": [{"name": "rapid-fire", "hits": _hits, "expect": _ref.shake_schedule(_hits)},
                 {"name": "a-continuous-stream-gives-three-per-second", "hits": [{"t": i * 100, "strength": 0.3} for i in range(20)], "expect": _ref.shake_schedule([{"t": i * 100, "strength": 0.3} for i in range(20)])},
                 {"name": "spaced-hits-all-shake", "hits": [{"t": i * 400, "strength": 0.5} for i in range(5)], "expect": _ref.shake_schedule([{"t": i * 400, "strength": 0.5} for i in range(5)])}],
    "reference_themes": {"tng": 1.0, "soft": 0.6, "ops": 1.0, "tos": 1.2, "klingon": 1.4, "romulan": 0.9, "ferengi": 0.8, "frontier": 1.3}})

# ---- close.json: Cobra.Context.Close (3.3.4)
_ev = list(_ref.CLOSE_SENDS) + list(_ref.CLOSE_NEVER)
_ctxs = [{"name": "console-held", "ctx": {"key": "console", "kind": "console"}}, {"name": "console-readonly-view", "ctx": {"key": "console", "kind": "console", "readonly": True}},
         {"name": "special-room", "ctx": {"key": "room:transporter", "kind": "room"}}, {"name": "generic-ship-room", "ctx": {"key": "room:shiproom", "kind": "room"}},
         {"name": "dock", "ctx": {"key": "dock:main", "kind": "dock"}}, {"name": "away-team", "ctx": {"key": "away:alpha", "kind": "away"}}, {"name": "event", "ctx": {"key": "event:boarding", "kind": "event"}}]
_tr = _ref.CloseTracker()
_trace = [("request", 0, 1, "room:transporter", 3), ("reply_ok", 100, 1), ("request", 200, 2, "console", 5), ("reply_err", 300, 2, "not_permitted", "The captain has ordered you to stay at your station."),
          ("request", 400, 3, "dock:main", 2), ("request", 500, 4, "dock:main", 2), ("request", 600, 5, "dock:main", 2), ("tick", 5400), ("tick", 5500), ("request", 6000, 6, "away:alpha", 1), ("reply_err", 6100, 6, "not_found", None)]
_tres = []
for _s in _trace:
    if _s[0] == "request":
        _tres.append({"step": list(_s), "expect": _tr.request(_s[1], _s[3], _s[4], _s[2])})
    elif _s[0] == "reply_ok":
        _tres.append({"step": list(_s), "expect": _tr.reply(_s[1], _s[2], True)})
    elif _s[0] == "reply_err":
        _tres.append({"step": list(_s), "expect": _tr.reply(_s[1], _s[2], False, _s[3], _s[4])})
    else:
        _tres.append({"step": list(_s), "expect": _tr.tick(_s[1])})
dump("close.json", {
    "description": "Cobra.Context.Close (spec 3.3.4), client -> server {id, key, ctx, kind?, reason user|client}. SENT only when the player closes the screen they are on (the close control, the close key, /cmcp close) or the client's own window is closed. NEVER for a screen merely replaced, a context the game popped/set/cleared, a ttl expiry, a disconnect or ship hop, screen off (F4: local only) or a dismissed notice. The game decides: `policy` is the REFERENCE server behaviour per context kind (it may refuse with not_permitted + hint; a stale ctx is not_found). `tracker` is the client side: it sends, waits for the context update, keeps the context and shows the hint when refused, treats 5 s of silence as refused, ignores not_found, and sends at most 2 per second.",
    "sends": [{"event": e_, "expect": _ref.close_sends(e_)} for e_ in _ev],
    "policy": [{"name": c_["name"], "ctx": c_["ctx"], "expect": _ref.close_policy(c_["ctx"])} for c_ in _ctxs] +
              [{"name": "game-refuses", "ctx": {"key": "event:boarding", "kind": "event"}, "refuse": "Hold position: boarders are on deck 4.", "expect": _ref.close_policy({"key": "event:boarding", "kind": "event"}, "Hold position: boarders are on deck 4.")},
               {"name": "stale-context", "ctx": {"key": "room:transporter", "kind": "room"}, "stale": True, "expect": _ref.close_policy({"key": "room:transporter", "kind": "room"}, None, True)}],
    "constants": {"timeout_ms": _ref.CLOSE_TIMEOUT_MS, "max_per_s": _ref.CLOSE_MAX_PER_S}, "tracker": _tres})
# ---- themes.json: theme-pack parse/limits, selection, fallback, slots, templates, alert recolour, cell geometry (chapter 19)
_big_poly = {"type": "polygon", "points": [float(i % 50) for i in range(1026)], "fill": "@p"}
THEMES = {
    "description": "Theme packs (chapter 19). `limits`: each case mutates examples/themes/tng.json (ops: set `path` to `value`, append to a list, or repeat an element) and expects `ok`, `schema` (rejected by theme-pack.json) or `limits` (schema-valid but rejected by the client's checks). `selection`: 6.6 precedence. `fallback`: pack status per theme id and the theme the client ends up with (never an error: the built-in of the same id, then plain). `slots`: slot resolution (arrange slot, generic slot of that class, first-of-kind). `templates`: text templates and by-maps. `alert`: palette set and easing. `cell`: the content area the cell renderer leaves inside the theme's margins and nav column, and the minimum textport at 80x24 and 120x40.",
    "limits": [
        {"name": "base-is-valid", "ops": [], "expect": "ok"},
        {"name": "257-shapes", "ops": [{"op": "repeat", "path": "frame/0", "count": 260}], "expect": "schema"},
        {"name": "513-points", "ops": [{"op": "append", "path": "frame", "value": _big_poly}], "expect": "schema"},
        {"name": "path-over-8-kib", "ops": [{"op": "append", "path": "frame", "value": {"type": "path", "d": "M 0 0 " + "L 1 1 " * 1400, "stroke": "@p"}}], "expect": "schema"},
        {"name": "combined-file-over-320-kib", "size": 327681, "ops": [], "expect": "limits"},
        {"name": "cell-rendition-over-64-kib", "size": 65537, "ops": [{"op": "set", "path": "rendition", "value": "cell"}, {"op": "delete", "path": "frame"}, {"op": "delete", "path": "nav"}, {"op": "delete", "path": "log"}, {"op": "delete", "path": "port"}, {"op": "delete", "path": "content"}, {"op": "delete", "path": "slots"}, {"op": "delete", "path": "widgets"}, {"op": "delete", "path": "arrange"}, {"op": "delete", "path": "status"}, {"op": "delete", "path": "scene"}], "expect": "limits"},
        {"name": "a-theme-with-neither-part-is-rejected", "ops": [{"op": "delete", "path": "port"}, {"op": "delete", "path": "cell"}], "expect": "schema"},
        {"name": "cell-part-is-optional-for-a-gpu-theme", "ops": [{"op": "delete", "path": "cell"}], "expect": "ok"},
        {"name": "gpu-part-is-optional-for-a-cell-theme", "ops": [{"op": "delete", "path": "port"}, {"op": "delete", "path": "log"}], "expect": "ok"},
        {"name": "side-port-balanced-below-the-cap-or-floor", "ops": [{"op": "set", "path": "port/rect", "value": [240, 100, 600, 724]}], "expect": "limits"},
        {"name": "side-port-balanced-wider-than-the-max-cols-cap", "ops": [{"op": "set", "path": "port/rect", "value": [240, 100, 900, 724]}], "expect": "limits"},
        {"name": "stacked-port-balanced-below-35-percent", "ops": [{"op": "set", "path": "stacked/port/rect", "value": [240, 600, 1340, 300]}], "expect": "limits"},
        {"name": "stacked-layout-is-required", "ops": [{"op": "delete", "path": "stacked"}], "expect": "schema"},
        {"name": "max-cols-above-120", "ops": [{"op": "set", "path": "port/max_cols", "value": 130}], "expect": "schema"},
        {"name": "max-cols-below-60", "ops": [{"op": "set", "path": "port/max_cols", "value": 50}], "expect": "schema"},
        {"name": "max-cols-60-makes-the-default-rect-too-wide", "ops": [{"op": "set", "path": "port/max_cols", "value": 60}], "expect": "limits"},
        {"name": "max-cols-100-with-a-matching-rect-is-fine", "ops": [{"op": "set", "path": "port/max_cols", "value": 100}, {"op": "set", "path": "port/rect", "value": [240, 100, 960, 724]}, {"op": "set", "path": "port/compact", "value": [240, 100, 640, 724]}], "expect": "ok"},
        {"name": "alert-control-is-required", "ops": [{"op": "delete", "path": "alert_control"}], "expect": "schema"},
        {"name": "alert-control-too-small", "ops": [{"op": "set", "path": "alert_control/w", "value": 40}], "expect": "limits"},
        {"name": "alert-control-covered-by-the-expanded-textport", "ops": [{"op": "set", "path": "alert_control/x", "value": 400}], "expect": "limits"},
        {"name": "port-compact-below-40-percent-of-the-width", "ops": [{"op": "set", "path": "port/compact", "value": [240, 100, 500, 724]}], "expect": "limits"},
        {"name": "port-compact-wider-than-balanced", "ops": [{"op": "set", "path": "port/compact", "value": [240, 100, 780, 724]}], "expect": "limits"},
        {"name": "compact-is-required", "ops": [{"op": "delete", "path": "port/compact"}], "expect": "schema"},
        {"name": "log-toggle-is-required", "ops": [{"op": "delete", "path": "log"}], "expect": "schema"},
        {"name": "log-toggle-too-small-to-be-prominent", "ops": [{"op": "set", "path": "log/w", "value": 40}], "expect": "limits"},
        {"name": "log-label-must-say-log", "ops": [{"op": "set", "path": "log/label/expand", "value": "MORE"}], "expect": "limits"},
        {"name": "log-toggle-covered-by-the-expanded-textport", "ops": [{"op": "set", "path": "log/x", "value": 400}], "expect": "limits"},
        {"name": "port-expanded-below-80-percent", "ops": [{"op": "set", "path": "port/expanded", "value": [240, 100, 1200, 724]}], "expect": "limits"},
        {"name": "unknown-palette-role", "ops": [{"op": "set", "path": "frame/0/fill", "value": "@z"}], "expect": "limits"},
        {"name": "role-missing-from-red-set", "ops": [{"op": "delete", "path": "pal/red/k"}], "expect": "schema"},
        {"name": "bad-bind-expression", "ops": [{"op": "append", "path": "frame", "value": {"type": "rect", "x": 0, "y": 0, "w": 1, "h": 1, "bind": {"w": "1 +"}}}], "expect": "limits"},
        {"name": "rect-without-width", "ops": [{"op": "append", "path": "frame", "value": {"type": "rect", "x": 0, "y": 0, "h": 1}}], "expect": "limits"},
        {"name": "motion-outside-the-closed-set", "ops": [{"op": "append", "path": "frame", "value": {"type": "rect", "x": 0, "y": 0, "w": 1, "h": 1, "motion": {"kind": "spin", "dur": 1}}}], "expect": "schema"},
        {"name": "effect-outside-the-closed-set", "ops": [{"op": "set", "path": "effects", "value": {"lensflare": 1}}], "expect": "schema"},
        {"name": "code-is-not-a-field", "ops": [{"op": "set", "path": "script", "value": "return 1"}], "expect": "ok"}],
    "available_note": "`available` is the set of theme ids the client has built in or can fetch as an announced theme pack; `plain` is always usable.",
    "selection": [
        {"name": "ship-mode-follows-the-console-theme", "mode": "ship", "player": "tos", "console": "klingon", "ship": "romulan", "suggest": "soft", "pack": "ops", "available": ["tng", "tos", "klingon", "romulan", "soft", "ops"], "expect": "klingon"},
        {"name": "ship-mode-then-the-ships-theme", "mode": "ship", "player": "tos", "console": None, "ship": "romulan", "suggest": "soft", "pack": None, "available": ["tng", "tos", "romulan", "soft"], "expect": "romulan"},
        {"name": "ship-mode-then-the-screen-suggestion", "mode": "ship", "player": "tos", "console": None, "ship": None, "suggest": "soft", "pack": "ops", "available": ["tng", "tos", "soft", "ops"], "expect": "soft"},
        {"name": "ship-mode-then-the-pack-hint", "mode": "ship", "player": "tos", "console": None, "ship": None, "suggest": None, "pack": "ops", "available": ["tng", "tos", "ops"], "expect": "ops"},
        {"name": "ship-mode-skips-an-unavailable-suggestion", "mode": "ship", "player": "tos", "console": "andorian", "ship": "romulan", "suggest": None, "pack": None, "available": ["tng", "tos", "romulan"], "expect": "romulan"},
        {"name": "ship-mode-nothing-suggested-uses-the-players-theme", "mode": "ship", "player": "tos", "console": None, "ship": None, "suggest": None, "pack": None, "available": ["tng", "tos"], "expect": "tos"},
        {"name": "ship-mode-nothing-usable-uses-tng", "mode": "ship", "player": "andorian", "console": "x", "ship": None, "suggest": None, "pack": None, "available": ["tng"], "expect": "tng"},
        {"name": "ship-mode-without-tng-uses-plain", "mode": "ship", "player": None, "console": "x", "ship": None, "suggest": None, "pack": None, "available": [], "expect": "plain"},
        {"name": "fixed-mode-ignores-every-suggestion", "mode": "fixed", "player": "tos", "console": "klingon", "ship": "romulan", "suggest": "soft", "pack": "ops", "available": ["tng", "tos", "klingon", "romulan", "soft", "ops"], "expect": "tos"},
        {"name": "fixed-mode-unavailable-choice-falls-to-tng", "mode": "fixed", "player": "andorian", "console": "klingon", "ship": None, "suggest": None, "pack": None, "available": ["tng", "klingon"], "expect": "tng"}],
    "builtin": {"tng": "1.0.0", "soft": "1.0.0", "ops": "1.0.0", "klingon": "1.0.0", "romulan": "1.0.0", "tos": "1.0.0", "ferengi": "1.0.0", "plain": "1.0.0"},
    "fallback_note": "`packs` maps a theme id to {status ok|invalid|unavailable|refused, version, parts}; `parts` are the render classes the verified pack can serve. A verified pack of the selected id overrides the embedded copy ONLY if its version is higher (semver precedence); the same or a lower version keeps the built-in; `force` is the developer flag dev_force_theme_download (off by default, never in release builds) and prefers any announced pack of the id regardless of version. A pack without the part for the client's render class is not selectable. The result is always [id, source], never an error.",
    "fallback": [
        {"name": "valid-new-pack-is-used", "want": "andorian", "cls": "gpu", "packs": {"andorian": {"status": "ok", "version": "1.0.0", "parts": ["gpu", "cell"]}}, "expect": ["andorian", "pack"]},
        {"name": "higher-version-overrides-the-builtin", "want": "klingon", "cls": "gpu", "packs": {"klingon": {"status": "ok", "version": "1.0.1", "parts": ["gpu", "cell"]}}, "expect": ["klingon", "pack"]},
        {"name": "same-version-keeps-the-builtin", "want": "klingon", "cls": "gpu", "packs": {"klingon": {"status": "ok", "version": "1.0.0", "parts": ["gpu", "cell"]}}, "expect": ["klingon", "builtin"]},
        {"name": "lower-version-keeps-the-builtin", "want": "klingon", "cls": "gpu", "packs": {"klingon": {"status": "ok", "version": "0.9.9", "parts": ["gpu", "cell"]}}, "expect": ["klingon", "builtin"]},
        {"name": "prerelease-is-lower-than-the-release", "want": "klingon", "cls": "gpu", "packs": {"klingon": {"status": "ok", "version": "1.0.1-rc.1", "parts": ["gpu"]}}, "builtin_version": "1.0.1", "expect": ["klingon", "builtin"]},
        {"name": "force-prefers-a-lower-version-pack", "want": "klingon", "cls": "gpu", "force": True, "packs": {"klingon": {"status": "ok", "version": "0.9.9", "parts": ["gpu", "cell"]}}, "expect": ["klingon", "pack"]},
        {"name": "force-prefers-a-same-version-pack", "want": "klingon", "cls": "cell", "force": True, "packs": {"klingon": {"status": "ok", "version": "1.0.0", "parts": ["gpu", "cell"]}}, "expect": ["klingon", "pack"]},
        {"name": "force-does-not-use-an-invalid-pack", "want": "klingon", "cls": "gpu", "force": True, "packs": {"klingon": {"status": "invalid", "version": "2.0.0", "parts": ["gpu", "cell"]}}, "expect": ["klingon", "builtin"]},
        {"name": "invalid-pack-falls-back-to-builtin", "want": "klingon", "cls": "gpu", "packs": {"klingon": {"status": "invalid", "version": "1.0.1", "parts": ["gpu", "cell"]}}, "expect": ["klingon", "builtin"]},
        {"name": "refused-consent-falls-back", "want": "ferengi", "cls": "gpu", "packs": {"ferengi": {"status": "refused", "version": "2.0.0", "parts": ["gpu", "cell"]}}, "expect": ["ferengi", "builtin"]},
        {"name": "unavailable-pack-falls-back", "want": "tos", "cls": "gpu", "packs": {"tos": {"status": "unavailable", "version": "2.0.0", "parts": []}}, "expect": ["tos", "builtin"]},
        {"name": "missing-cell-part-is-not-selectable-by-a-cell-client", "want": "frontier", "cls": "cell", "packs": {"frontier": {"status": "ok", "version": "1.0.0", "parts": ["gpu"]}}, "expect": ["plain", "plain"]},
        {"name": "missing-gpu-part-is-not-selectable-by-a-gpu-client", "want": "frontier", "cls": "gpu", "packs": {"frontier": {"status": "ok", "version": "1.0.0", "parts": ["cell"]}}, "expect": ["plain", "plain"]},
        {"name": "missing-part-falls-back-to-the-builtin-of-the-same-id", "want": "klingon", "cls": "cell", "packs": {"klingon": {"status": "ok", "version": "1.0.1", "parts": ["gpu"]}}, "expect": ["klingon", "builtin"]},
        {"name": "the-same-pack-serves-both-classes", "want": "frontier", "cls": "cell", "packs": {"frontier": {"status": "ok", "version": "1.0.0", "parts": ["gpu", "cell"]}}, "expect": ["frontier", "pack"]},
        {"name": "unknown-theme-without-pack-is-plain", "want": "andorian", "cls": "gpu", "packs": {}, "expect": ["plain", "plain"]},
        {"name": "unavailable-unknown-theme-is-plain", "want": "andorian", "cls": "gpu", "packs": {"andorian": {"status": "unavailable", "version": "1.0.0", "parts": []}}, "expect": ["plain", "plain"]}],
    "versions": [{"a": "1.0.1", "b": "1.0.0", "expect": 1}, {"a": "1.0.0", "b": "1.0.0", "expect": 0}, {"a": "0.9.9", "b": "1.0.0", "expect": -1},
                 {"a": "1.10.0", "b": "1.9.0", "expect": 1}, {"a": "2.0.0", "b": "1.99.99", "expect": 1}, {"a": "1.0.0-rc.1", "b": "1.0.0", "expect": -1},
                 {"a": "1.0.0-alpha.2", "b": "1.0.0-alpha.10", "expect": -1}, {"a": "1.0.0-alpha", "b": "1.0.0-alpha.1", "expect": -1},
                 {"a": "1.0.0-1", "b": "1.0.0-a", "expect": -1}, {"a": "1.0.0-beta", "b": "1.0.0-alpha", "expect": 1}],
    "renditions_note": "19.1: a theme is announced ONCE (one packref: id, version); `renditions` gives one hashed file per render class and the client fetches only the one for its Hello.render.kind. Without `renditions` the combined file (top-level sha256/size) is fetched and the client extracts its part. With `renditions` present the combined fields are ignored; a class without a rendition is not offered.",
    "renditions": [
        {"name": "gpu-client-takes-the-gpu-rendition", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "sha256": "c" * 64, "size": 20000, "renditions": {"gpu": {"sha256": "a" * 64, "size": 19000, "inline": True}, "cell": {"sha256": "b" * 64, "size": 2500, "inline": True}}},
         "cls": "gpu", "expect": {"via": "rendition", "sha256": "a" * 64, "size": 19000, "inline": True, "url": None}},
        {"name": "cell-client-takes-the-cell-rendition", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "renditions": {"gpu": {"sha256": "a" * 64, "size": 19000, "inline": True}, "cell": {"sha256": "b" * 64, "size": 2500, "inline": True}}},
         "cls": "cell", "expect": {"via": "rendition", "sha256": "b" * 64, "size": 2500, "inline": True, "url": None}},
        {"name": "https-rendition-keeps-its-url", "packref": {"id": "frontier-grand", "kind": "theme", "version": "1.0.0", "renditions": {"gpu": {"sha256": "a" * 64, "size": 171007, "url": "https://example.invalid/cmcp/v1/blob/" + "a" * 64}, "cell": {"sha256": "b" * 64, "size": 2509, "inline": True}}},
         "cls": "gpu", "expect": {"via": "rendition", "sha256": "a" * 64, "size": 171007, "inline": False, "url": "https://example.invalid/cmcp/v1/blob/" + "a" * 64}},
        {"name": "missing-rendition-is-not-offered", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "renditions": {"gpu": {"sha256": "a" * 64, "size": 19000}}}, "cls": "cell", "expect": None},
        {"name": "renditions-present-ignores-the-combined-fields", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "sha256": "c" * 64, "size": 20000, "renditions": {"gpu": {"sha256": "a" * 64, "size": 19000}}}, "cls": "cell", "expect": None},
        {"name": "combined-fallback-for-a-simple-host", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "sha256": "c" * 64, "size": 20000, "inline": True}, "cls": "cell",
         "expect": {"via": "combined", "sha256": "c" * 64, "size": 20000, "inline": True, "url": None}},
        {"name": "no-hash-at-all-is-not-offered", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0"}, "cls": "gpu", "expect": None}],
    "peer_sets": [
        {"name": "gpu-plus-cell-fetches-both", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "renditions": {"gpu": {"sha256": "a" * 64, "size": 19000}, "cell": {"sha256": "b" * 64, "size": 2500}}},
         "classes": ["gpu", "cell"], "expect_fetch": ["a" * 64, "b" * 64]},
        {"name": "combined-file-is-fetched-once-for-both", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "sha256": "c" * 64, "size": 20000},
         "classes": ["gpu", "cell"], "expect_fetch": ["c" * 64]},
        {"name": "only-the-served-class-is-fetched", "packref": {"id": "frontier", "kind": "theme", "version": "1.0.0", "renditions": {"gpu": {"sha256": "a" * 64, "size": 19000}, "cell": {"sha256": "b" * 64, "size": 2500}}},
         "classes": ["cell"], "expect_fetch": ["b" * 64]}],
    "verify": [
        {"name": "ok", "choice": {"via": "rendition", "sha256": "a" * 64, "size": 10}, "cls": "gpu", "got_sha256": "a" * 64, "got_size": 10, "doc": {"rendition": "gpu", "port": {}}, "expect": "ok"},
        {"name": "size-mismatch", "choice": {"via": "rendition", "sha256": "a" * 64, "size": 10}, "cls": "gpu", "got_sha256": "a" * 64, "got_size": 11, "doc": {"rendition": "gpu", "port": {}}, "expect": "size_mismatch"},
        {"name": "hash-mismatch", "choice": {"via": "rendition", "sha256": "a" * 64, "size": 10}, "cls": "gpu", "got_sha256": "d" * 64, "got_size": 10, "doc": {"rendition": "gpu", "port": {}}, "expect": "bad_hash"},
        {"name": "rendition-of-the-wrong-class", "choice": {"via": "rendition", "sha256": "a" * 64, "size": 10}, "cls": "cell", "got_sha256": "a" * 64, "got_size": 10, "doc": {"rendition": "gpu", "port": {}}, "expect": "wrong_rendition"},
        {"name": "combined-without-my-part", "choice": {"via": "combined", "sha256": "a" * 64, "size": 10}, "cls": "cell", "got_sha256": "a" * 64, "got_size": 10, "doc": {"port": {}}, "expect": "missing_part"},
        {"name": "combined-extracts-the-part", "choice": {"via": "combined", "sha256": "a" * 64, "size": 10}, "cls": "cell", "got_sha256": "a" * 64, "got_size": 10, "doc": {"port": {}, "cell": {}}, "expect": "ok"}],
    "limits_by_form": {"gpu": 262144, "cell": 65536, "combined": 327680, "inline": 65536},
    "slots_theme": {
        "slots": {"picture#0": [1, 1, 1, 1], "plot#0": [2, 2, 2, 2], "data#0": [3, 3, 3, 3], "data#1": [4, 4, 4, 4], "controls#0": [5, 5, 5, 5]},
        "arrange": {"std.sensors": {"slots": {"viewscreen#0": [9, 9, 9, 9], "table#0": [8, 8, 8, 8]}}}},
    "slots": [
        {"name": "arrange-slot-wins", "screen": "std.sensors", "widget": "viewscreen", "n": 0, "expect": [9, 9, 9, 9]},
        {"name": "generic-slot-of-the-class", "screen": "std.damage", "widget": "viewscreen", "n": 0, "expect": [1, 1, 1, 1]},
        {"name": "radar-is-plot", "screen": "std.damage", "widget": "radar", "n": 0, "expect": [2, 2, 2, 2]},
        {"name": "second-data-widget", "screen": "std.damage", "widget": "bar-list", "n": 1, "expect": [4, 4, 4, 4]},
        {"name": "table-on-sensors-uses-arrange", "screen": "std.sensors", "widget": "table", "n": 0, "expect": [8, 8, 8, 8]},
        {"name": "button-is-controls", "screen": "std.power", "widget": "button", "n": 0, "expect": [5, 5, 5, 5]},
        {"name": "no-slot-means-flow", "screen": "std.power", "widget": "button", "n": 3, "expect": None},
        {"name": "textport-is-never-slotted", "screen": "std.power", "widget": "textport", "n": 0, "expect": None}],
    "templates": [
        {"name": "filters", "template": "HULL {hull|%d}% SD {sd|%.1f} {mode|upper}", "vars": {"hull": 99.5, "sd": 41153.74, "mode": "sensors"}, "expect": "HULL 100% SD 41153.7 SENSORS"},
        {"name": "missing-value-is-a-dash", "template": "LOCK {lock}", "vars": {}, "expect": "LOCK -"},
        {"name": "by-map", "template": {"by": "alert", "map": {"red": "BATTLE STATIONS"}, "default": "READY"}, "vars": {"alert": "red"}, "expect": "BATTLE STATIONS"},
        {"name": "by-map-default", "template": {"by": "alert", "map": {"red": "BATTLE STATIONS"}, "default": "READY"}, "vars": {"alert": "green"}, "expect": "READY"},
        {"name": "by-map-templates-nest", "template": {"by": "mode", "map": {"power": "PWR {core|%d}"}, "default": "-"}, "vars": {"mode": "power", "core": 87.4}, "expect": "PWR 87"},
        {"name": "half-up-rounding", "template": "{core|%d}", "vars": {"core": 2.5}, "expect": "3"}],
    "alert": [
        {"name": "green-uses-normal", "alert": "green", "expect": {"set": "normal", "ease_ms": 800}},
        {"name": "red-eases", "alert": "red", "expect": {"set": "red", "ease_ms": 800}},
        {"name": "calm-is-slower", "alert": "red", "calm": True, "expect": {"set": "red", "ease_ms": 2000}},
        {"name": "reduced-motion-is-instant", "alert": "red", "reduced": True, "expect": {"set": "red", "ease_ms": 0}},
        {"name": "yellow", "alert": "yellow", "expect": {"set": "yellow", "ease_ms": 800}}],
    "cell": {"margin": {"top": 1, "bottom": 1, "left": 0, "right": 0}, "nav": {"items": [{"label": "A", "role": "p"}], "width": 12, "min_cols": 100},
             "vectors": [
                 {"cols": 80, "rows": 24, "expect_area": [0, 2, 80, 20]},
                 {"cols": 120, "rows": 40, "expect_area": [12, 2, 108, 36]}]}}
dump("themes.json", THEMES)

# ---- screens.json: the screen menu (spec 6.14): available screens, switching, subscriptions, reset on console change
import crew_game as _G
_packs = {n: json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "examples", "packs", n, "pack.json"))) for n in ("fspace-std", "fspace-crew")}
_CAT = {}
for _sid, _src in _G.STD_SOURCE.items():
    _pk, _sc = _src.split("/")
    _CAT[_sid] = {"needs": sorted(_ref.screen_needs(_packs[_pk]["screens"][_sc]))}
    if _sid in _G.CONTEXT_ONLY:
        _CAT[_sid]["context_only"] = True
_MAP = {c: {"own": m_["std"], "alternates": [a for a in m_["alternates"] if a.startswith("std.")]} for c, m_ in _G.CONSOLE_SCREENS.items()}
_MAP["shiproom"] = {"own": "std.shiproom", "alternates": []}   # the pseudo-console of the room:shiproom context: aboard, at no console, in a room with no special screen
_PERM = {c: _G.console_packages(c) for c in _G.CONSOLE_ORDER + ["shiproom"]}
_menus = []
for _c in _G.CONSOLE_ORDER:
    _menus.append({"name": "menu-" + _c, "console": _c, "contexts": [], "expect": _ref.available_screens(_c, _MAP, _CAT, _PERM, _G.CONSOLE_ORDER, [])})
_menus.append({"name": "menu-shiproom", "console": "shiproom", "contexts": [], "expect": _ref.available_screens("shiproom", _MAP, _CAT, _PERM, _G.CONSOLE_ORDER, [])})
_menus.append({"name": "menu-operations-in-the-transporter-room", "console": "operations", "contexts": ["std.transporter"],
               "expect": _ref.available_screens("operations", _MAP, _CAT, _PERM, _G.CONSOLE_ORDER, ["std.transporter"])})
_NEEDS = {k: v["needs"] for k, v in _CAT.items()}
# the implicit subscription set of a manned console is what its OWN screen reads (Cobra.Console.subscribe); the console MAY subscribe to more
_IMPL = {c: sorted(set(_NEEDS[_MAP[c]["own"]])) for c in _G.CONSOLE_ORDER + ["shiproom"]}


def _menu(console, contexts=()):
    return _ref.available_screens(console, _MAP, _CAT, _PERM, _G.CONSOLE_ORDER, contexts)


SW = []
for _name, _console, _steps in [
    ("switch-subscribes-only-what-is-missing-then-releases", "command", [{"do": "select", "screen": "std.power"}, {"do": "select", "screen": "std.damage"}, {"do": "select", "screen": "std.command"}]),
    ("shared-packages-stay-while-either-screen-needs-them", "operations", [{"do": "select", "screen": "std.engineering"}, {"do": "select", "screen": "std.power"}]),
    ("a-screen-not-in-the-menu-is-not-selectable", "navigation", [{"do": "select", "screen": "std.tactical"}]),
    ("selecting-the-current-screen-does-nothing", "navigation", [{"do": "select", "screen": "std.helm"}]),
    ("next-and-previous-wrap-over-unlocked-screens", "operations", [{"do": "step", "delta": 1}, {"do": "step", "delta": 1}, {"do": "step", "delta": 1}, {"do": "step", "delta": -1}]),
    ("digit-keys-pick-the-nth-listed-screen", "operations", [{"do": "nth", "n": 2}, {"do": "nth", "n": 3}, {"do": "nth", "n": 99}]),
    ("reset-to-the-new-consoles-own-screen-and-release", "operations", [{"do": "select", "screen": "std.damage"}, {"do": "man", "console": "navigation"}]),
    ("pinned-view-survives-a-console-change-when-available", "command", [{"do": "select", "screen": "std.damage"}, {"do": "pin"}, {"do": "man", "console": "operations"}]),
    ("pinned-view-resets-when-not-available-on-the-new-console", "command", [{"do": "select", "screen": "std.helm"}, {"do": "pin"}, {"do": "man", "console": "medical"}]),
    ("unpinned-view-resets", "command", [{"do": "select", "screen": "std.helm"}, {"do": "man", "console": "operations"}]),
]:
    sv = _ref.ScreenView()
    menu = _menu(_console)
    impl = set(_IMPL[_console])
    start = sv.man(_console, _MAP[_console]["own"], impl, _NEEDS)
    stepsx = []
    for st in _steps:
        if st["do"] == "select":
            r = sv.select(st["screen"], menu, impl, _NEEDS)
        elif st["do"] == "step":
            r = sv.step(st["delta"], menu, impl, _NEEDS)
        elif st["do"] == "nth":
            r = sv.nth(st["n"], menu, impl, _NEEDS)
        elif st["do"] == "pin":
            r = sv.pin()
        elif st["do"] == "man":
            menu = _menu(st["console"])
            impl = set(_IMPL[st["console"]])
            r = sv.man(st["console"], _MAP[st["console"]]["own"], impl, _NEEDS, menu)
        stepsx.append(dict(st, expect=r))
    SW.append({"name": _name, "console": _console, "start_expect": start, "steps": stepsx})
_COMMAND_CAT = {c["name"]: c for c in json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "examples", "commands.catalogue.json")))}
dump("screens.json", {
    "description": "The screen menu (spec 6.14). `catalogue` lists the built-in screens with the packages each reads (computed from the reference packs by screen_needs); `mapping` is 18.2.1 (own screen and alternates per console); `permitted` the packages each console may subscribe to. `menus`: the screen menu per console: ONLY the screens available to it (own, alternates, other viewable screens, context screens while their context is active); screens it cannot use are not listed at all, and the menu never lists a pack id or any non-screen entry. `directory`: what `/cmcp screens` and the `consoles` text command print on request: ALL screens, with `man <console> to use` for the unavailable ones. `switching`: the local view; `implicit` is what a console's OWN screen reads (its Cobra.Console.subscribe), the console may subscribe to the rest of `permitted`; `start_expect` what manning does, each step's `expect` the actions (subscribe first, then unsubscribe; show last). `commands`: a button on a viewed screen follows the MANNED console's permissions.",
    "catalogue": _CAT, "mapping": _MAP, "permitted": _PERM, "implicit": _IMPL, "console_order": _G.CONSOLE_ORDER,
    "menus": _menus, "switching": SW,
    "labels": dict(_CGLAB := {k: v for k, v in __import__("gen_cells").NAV_NAMES} | {"std.transporter": "TRANSPORT", "std.cargo": "CARGO", "std.away": "AWAY", "std.shiproom": "ROOM"}),
    "directory": [{"name": "directory-" + _c, "console": _c, "contexts": [], "expect_rows": _ref.screen_directory(_c, _MAP, _CAT, _PERM, _G.CONSOLE_ORDER, _CGLAB),
                   "expect_lines": _ref.directory_lines(_ref.screen_directory(_c, _MAP, _CAT, _PERM, _G.CONSOLE_ORDER, _CGLAB))} for _c in ("navigation", "operations", "command")],
    "menu_rows": [{"name": "operations-menu-highlight-on-the-third", "console": "operations", "current": "std.operations", "cursor": 2, "expect": _ref.menu_rows(_menu("operations"), 2, "std.operations")},
                  {"name": "navigation-menu-shows-locked-screens-dim", "console": "navigation", "current": "std.helm", "cursor": 0, "expect": _ref.menu_rows(_menu("navigation"), 0, "std.helm")}],
    "commands": [{"name": "command-viewing-damage-cannot-assign-teams", "console": "command", "cmd": "dmg.assign", "expect": ["not_available", "man operations"]},
                 {"name": "operations-viewing-sensors-can-scan", "console": "operations", "cmd": "scan.srs", "expect": ["enabled", None]},
                 {"name": "navigation-viewing-tactical-cannot-fire", "console": "navigation", "cmd": "weapon.fire", "expect": ["not_available", "man tactical"]},
                 {"name": "engineering-viewing-damage-can-assign", "console": "engineering", "cmd": "dmg.assign", "expect": ["enabled", None]}],
    "command_catalogue": {k: {"consoles": v["consoles"]} for k, v in _COMMAND_CAT.items() if k in ("dmg.assign", "scan.srs", "weapon.fire", "nav.engage")}})
ORIGIN = []


def og(name, desc, origin, expect, game_host="game.example", welcome=None, **kw):
    v = {"name": name, "desc": desc, "origin": origin, "game_host": game_host, "welcome_origin": welcome or origin, "expect": expect}
    v.update(kw)
    ORIGIN.append(v)


og("https-same-host", "The ordinary case: https on the game host.", "https://game.example:4443", "accept")
og("https-other-host-refused", "https on another host that the player has not allowed.", "https://cdn.example", "wrong_host")
og("https-allowed-by-the-player", "https on another host the player allowed for this game.", "https://cdn.example", "accept", allowed_origins=["https://cdn.example"])
og("http-origin-refused", "A non-loopback http:// origin is refused, even with the developer flag.", "http://assets.example", "http_refused", game_host="assets.example")
og("http-non-loopback-refused-with-flag", "The same with the flag on.", "http://assets.example", "http_not_loopback", game_host="assets.example", dev_allow_loopback_http=True)
og("loopback-http-needs-the-flag", "Loopback http without the developer flag: refused.", "http://127.0.0.1:4102", "http_refused", game_host="127.0.0.1")
og("loopback-http-accepted-with-the-flag", "Loopback http with the flag, to a loopback game host, announced in this Welcome.", "http://127.0.0.1:4102", "accept", game_host="127.0.0.1", dev_allow_loopback_http=True)
og("localhost-name", "The name localhost counts as loopback.", "http://localhost:4102", "accept", game_host="localhost", dev_allow_loopback_http=True)
og("ipv6-loopback", "[::1] counts as loopback.", "http://[::1]:4102", "accept", game_host="::1", dev_allow_loopback_http=True)
og("127-8-range", "Any 127.0.0.0/8 address is loopback.", "http://127.5.4.3:4102", "accept", game_host="127.0.0.1", dev_allow_loopback_http=True)
og("name-resolving-to-loopback", "A name whose every address is loopback is accepted.", "http://dev.test:4102", "accept", game_host="127.0.0.1", dev_allow_loopback_http=True, resolves_to=["127.0.0.1", "::1"])
og("name-resolving-partly-elsewhere", "A name with any non-loopback address is refused.", "http://dev.test:4102", "http_not_loopback", game_host="127.0.0.1", dev_allow_loopback_http=True, resolves_to=["127.0.0.1", "10.0.0.5"])
og("remote-game-announcing-loopback", "A remote game must not make the client contact the developer's own machine: the game connection itself must be loopback.", "http://127.0.0.1:4102", "http_game_not_loopback",
   game_host="game.example", dev_allow_loopback_http=True)
og("origin-not-the-announced-one", "Only the origin announced in THIS connection's Welcome counts.", "http://127.0.0.1:4102", "not_the_announced_origin", game_host="127.0.0.1",
   welcome="http://127.0.0.1:4103", dev_allow_loopback_http=True)
og("private-lan-address-is-not-loopback", "10.x and 192.168.x are not loopback.", "http://192.168.1.20:4102", "http_not_loopback", game_host="127.0.0.1", dev_allow_loopback_http=True)
REDIR = [
    {"name": "same-origin", "origin": "http://127.0.0.1:4102", "location": "http://127.0.0.1:4102/cmcp/v1/blob/abc", "expect": True},
    {"name": "different-port", "origin": "http://127.0.0.1:4102", "location": "http://127.0.0.1:4103/x", "expect": False},
    {"name": "different-origin-refused", "origin": "http://127.0.0.1:4102", "location": "http://evil.example/x", "expect": False},
    {"name": "scheme-downgrade-refused", "origin": "https://game.example", "location": "http://game.example/x", "expect": False},
    {"name": "https-same-origin", "origin": "https://game.example:4443", "location": "https://game.example:4443/b", "expect": True}]
dump("origin.json", {"description": "Which asset origins a client may fetch from (spec/08.4 and 10). The developer flag dev_allow_loopback_http (off by default, never in release builds) lets a client accept an http:// origin ONLY when the origin's host is loopback (localhost, 127.0.0.0/8, ::1, or a name whose every address is loopback), the game connection's own host is loopback too, and the origin is exactly the one in this connection's Welcome. Everything else about fetching (hash, size caps, timeouts, redirects, consent) is unchanged. 'expect' is accept or the refusal reason.",
                      "vectors": ORIGIN, "redirects": REDIR})
print("conformance written")
