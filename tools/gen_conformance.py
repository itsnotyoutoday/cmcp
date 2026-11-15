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
                                   {"name": "player-override-wins", "player_era": "tos", "use_ship_theme": True, "ship_theme": "klingon", "expect": "tos"},
                                   {"name": "ship-theme-used-when-enabled", "player_era": None, "use_ship_theme": True, "ship_theme": "klingon", "expect": "klingon"},
                                   {"name": "ship-theme-ignored-when-disabled", "player_era": None, "use_ship_theme": False, "ship_theme": "klingon", "expect": "tng"},
                                   {"name": "unknown-theme-uses-default", "player_era": None, "use_ship_theme": True, "ship_theme": "mystery", "expect": "tng"},
                                   {"name": "alias-theme", "player_era": None, "use_ship_theme": True, "ship_theme": "ops", "expect": "tng"}]})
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
print("conformance written")
