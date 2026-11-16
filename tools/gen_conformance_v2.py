#!/usr/bin/env python3
"""Generate conformance/v2/*.json (spec/20-protocol-v2.md). The EXPECTED values are written by hand below (literals);
tools/validate_v2.py runs tools/cmcp_ref2.py against them, so a disagreement means the vector or the reference is wrong.

    python3 tools/gen_conformance_v2.py && python3 tools/validate_v2.py

The files live in conformance/v2/ on purpose: the v1 runners glob conformance/*.json only, so this draft suite does not disturb them
until a v2 runner exists (see conformance/v2/README.md).
"""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cmcp_ref2 import def_sha256  # noqa: E402

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
OUT = os.path.join(ROOT, "conformance", "v2")
os.makedirs(OUT, exist_ok=True)


def dump(name, obj):
    with open(os.path.join(OUT, name), "w") as f:
        json.dump(obj, f, indent=1, ensure_ascii=False)
        f.write("\n")


# ---- the definition used by the vectors -------------------------------------------------------------------------------------------------

def definition(version="2.0.0", **over):
    d = {
        "format": 1, "id": "fspace", "version": version, "title": "Frontier Space",
        "scopes": {"ship": {"owner": {"id": "id", "epoch": True}, "title": "aboard a ship"},
                   "world": {"owner": {"fixed": "testgame"}, "title": "in the world"}},
        "packages": {"Space.Power": {"scope": "ship"}, "Space.Ship.Status": {"scope": "ship", "always": True},
                     "World.Menu": {"scope": "world"}},
        "context_types": {
            "ship.console": {"scope": "ship", "priority": 100, "layout": "fspace/helm"},
            "ship.room": {"scope": "ship", "priority": 50, "layout": "fspace/room"},
            "ship.shiproom": {"scope": "ship", "priority": 35, "layout": "fspace/shiproom", "ambient": True},
            "world.place": {"scope": "world", "priority": 20, "layout": "fspace/concourse"},
            "world.briefing": {"scope": "world", "priority": 10, "layout": "fspace/briefing", "presentation": ["dock", "float", "screen"]}},
    }
    d.update(over)
    return d


DEF = definition()
SHA = def_sha256(DEF)
DEFS = {"defs": {"doc": DEF, "sha256": SHA}}


def scope(rev, name, oid=None, epoch=1):
    return {"msg": ["Cobra.Scope", {"rev": rev, "scope": name, "owner": None if oid is None else {"id": oid, "epoch": epoch}}]}


def ctx_push(rev, key, ctype, cx, layout=None, subscribe=(), priority=None, **extra):
    c = {"key": key, "ctx": cx, "type": ctype, "id": key.split(":")[-1], "subscribe": [{"pkg": p} for p in subscribe], "commands": []}
    if layout:
        c["layout"] = layout
    if priority is not None:
        c["priority"] = priority
    c.update(extra)
    return {"rev": rev, "op": "push", "reason": "entered", "context": c}


def push(rev, key, ctype, cx, expect, **kw):
    ex = kw.pop("expect_extra", None)
    st = {"msg": ["Cobra.Context", ctx_push(rev, key, ctype, cx, **kw)], "expect": expect}
    if ex:
        st.update(ex)
    return st


def pop(rev, key, cx, expect, **chk):
    st = {"msg": ["Cobra.Context", {"rev": rev, "op": "pop", "reason": "left", "key": key, "ctx": cx}], "expect": expect}
    st.update(chk)
    return st


def data(pkg, seq, oid, epoch, d, expect, full=True, **chk):
    st = {"msg": [pkg, {"seq": seq, "scope": "world" if pkg.startswith("World.") else "ship", "owner": oid, "epoch": epoch, "full": full, "d": d}], "expect": expect}
    st.update(chk)
    return st


POWER = {"pools": {"main_w": 5400000000.0, "aux_w": 1000000000.0, "battery_w": 4000000.0, "total_w": 6400000000.0}, "components": {"w": 3855000000.0, "pct": 60},
         "repair": {"w": 0, "pct": 0}, "battery_charge": {"w": 150, "pct": 0}, "generators": {}, "groups": {}}      # a valid Space.Power document (schemas/v2/space.power.json)

START = {**DEFS, "expect": ["set_owner:world:testgame:1", "defs_applied:2.0.0"], "owners": {"ship": None, "world": "testgame@1"}}


def sc(name, desc, steps, store):
    store.append({"name": name, "desc": desc, "steps": steps})


# ============================================================ handshake.json: negotiation (20.2)
HS = []


def row(name, desc, client, server, expect, details=None, answers_prefix=False):
    HS.append({"name": name, "desc": desc, "client_supports": client, "server_serves": server, "answers_prefix": answers_prefix,
               "expect": expect, "details": details or {}})


row("v1-build-v1-server", "A released v1 build on a v1-only server: as today.", ["Cobra 1"], [1], "v1", {"serves": 1})
row("v1-build-dual-server", "A released v1 build on the testgame (serves 1 and 2): the server serves v1, byte for byte what it serves today.", ["Cobra 1"], [1, 2], "v1", {"serves": 1})
row("v1-build-v2-only-server", "A released v1 build on CobraMUSH (v2 only): no CMCP at all, the normal text game and one plain upgrade line; never an error, never a disconnect.",
    ["Cobra 1"], [2], "text", {"server_sends": None, "upgrade_line": True})
row("v2-build-v1-only-server-silent", "A v2 build on an old server that ignores `Cobra 2` and says nothing: the client waits cmcp_wait, then stays a text client with ONE visible notice.",
    ["Cobra 2"], [1], "text", {"server_sends": None, "notice": "server_v1_only", "after": "cmcp_wait"})
row("v2-build-v1-only-server-prefix", "A v2 build on an old server that matches only the prefix `Cobra` and answers Cobra.Server {proto:[1]}: the client says Bye no_common_version, keeps text, shows the notice.",
    ["Cobra 2"], [1], "text", {"server_sends": "Cobra.Server", "client_sends": "Cobra.Bye:no_common_version", "notice": "server_v1_only"}, answers_prefix=True)
row("v2-build-dual-server", "A v2 build on the testgame: v2.", ["Cobra 2"], [1, 2], "v2", {"serves": 2})
row("v2-build-v2-only-server", "A v2 build on CobraMUSH: v2.", ["Cobra 2"], [2], "v2", {"serves": 2})
row("bridging-client-both", "A client that announces both versions gets the highest the server speaks.", ["Cobra 1", "Cobra 2"], [1, 2], "v2", {"serves": 2})
row("bridging-client-v1-server", "A client that announces both, on a v1-only server: v1.", ["Cobra 1", "Cobra 2"], [1], "v1", {"serves": 1})
row("no-cobra-announced", "A client that announces no Cobra package is never offered CMCP.", ["Char 1"], [1, 2], "text", {"cmcp": "not offered"})

# ============================================================ definitions.json (20.3)
DF = []
sc("announce-unknown-then-held", "The server announces {id, version, sha256, size}. A client that does not hold that hash must ask (need_defs); one that does, does nothing (have_defs).", [
    {"defs_ref": {"id": "fspace", "version": "2.0.0", "sha256": SHA, "size": 900}, "expect": ["need_defs"]},
    {**DEFS, "expect": ["set_owner:world:testgame:1", "defs_applied:2.0.0"]},
    {"defs_ref": {"id": "fspace", "version": "2.0.0", "sha256": SHA, "size": 900}, "expect": ["have_defs"]}], DF)
sc("no-stream-before-definition", "Until the definition is held the client has nothing to show: a context or scope that arrives early is ignored (the game's text is unaffected).", [
    {"msg": ["Cobra.Scope", {"rev": 1, "scope": "ship", "owner": {"id": "ss-a", "epoch": 1}}], "expect": ["ignore_no_defs"]},
    push(2, "place:concourse", "world.place", 1, ["ignore_no_defs"])], DF)
sc("hash-mismatch-rejected", "A document whose bytes do not hash to the announced sha256 is rejected: text client, nothing is used.", [
    {"defs": {"doc": DEF, "sha256": "0" * 64}, "expect": ["reject_defs:hash"], "text_client": True}], DF)
sc("format-too-new", "A definition with a format the client does not know is refused (text client and a notice); the connection stays.", [
    {"defs": {"doc": definition(format=2), "sha256": def_sha256(definition(format=2))}, "expect": ["reject_defs:format"], "text_client": True}], DF)
sc("minor-applies-live", "A minor or patch definition applies while connected: open contexts keep running and the new type is usable at once.", [
    START,
    scope(1, "ship", "ss-a", 1),
    push(2, "room:bridge", "ship.room", 1, ["push:room:bridge", "show:fspace/room"]),
    {"defs": {"doc": definition("2.1.0", context_types={**DEF["context_types"], "world.shop": {"scope": "world", "priority": 30, "layout": "fspace/shop"}}),
              "sha256": def_sha256(definition("2.1.0", context_types={**DEF["context_types"], "world.shop": {"scope": "world", "priority": 30, "layout": "fspace/shop"}}))},
     "expect": ["defs_applied:2.1.0"], "stack": ["room:bridge"]},
    push(3, "shop:armoury", "world.shop", 1, ["push:shop:armoury"], expect_extra={"stack": ["room:bridge", "shop:armoury"], "active": "fspace/room"})], DF)
sc("major-drops-affected-types", "A major definition that removes a type drops the contexts of that type (and only those); the rest stays and the client shows the right screen.", [
    START,
    scope(1, "ship", "ss-a", 1),
    push(2, "room:bridge", "ship.room", 1, ["push:room:bridge", "show:fspace/room"]),
    push(3, "place:concourse", "world.place", 1, ["push:place:concourse"]),
    {"defs": {"doc": definition("3.0.0", context_types={k: v for k, v in DEF["context_types"].items() if k != "ship.room"}),
              "sha256": def_sha256(definition("3.0.0", context_types={k: v for k, v in DEF["context_types"].items() if k != "ship.room"}))},
     "expect": ["defs_major_reset:room:bridge", "show:fspace/concourse"], "stack": ["place:concourse"], "active": "fspace/concourse"}], DF)

# ============================================================ scopes.json (20.4.1)
SC = []
sc("owner-set-then-contexts-accepted", "A scope with an owner accepts contexts of its types; the screen is the type's default layout.", [
    START,
    scope(1, "ship", "ss-a", 1),
    {"msg": ["Cobra.Scope", {"rev": 1, "scope": "ship", "owner": {"id": "ss-a", "epoch": 1}}], "expect": ["ignore_old_rev"]},
    push(2, "room:bridge", "ship.room", 1, ["push:room:bridge", "show:fspace/room"], expect_extra={"stack": ["room:bridge"], "active": "fspace/room"})], SC)
sc("scope-without-owner-ignores-its-contexts", "A context of a scope that has no owner is ignored (the ship scope before boarding, or after leaving).", [
    START,
    push(1, "room:bridge", "ship.room", 1, ["ignore_no_owner"], expect_extra={"stack": []})], SC)
sc("fixed-owner-world-scope-always-accepts", "The world scope of one game has a fixed owner from the definition: its contexts are accepted with no Cobra.Scope at all.", [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"], expect_extra={"active": "fspace/concourse"})], SC)
sc("ship-hop-clears-ship-scope-only", "A new owner (or epoch) of the ship scope atomically clears every ship context, package and subscription, and NOTHING of the world scope: the concourse survives.", [
    START,
    scope(1, "ship", "ss-a", 1),
    {"msg": ["Cobra.Context", {"rev": 2, "op": "push", "reason": "entered", "context": {"key": "room:bridge", "ctx": 1, "type": "ship.room", "id": "bridge", "subscribe": [{"pkg": "Space.Power"}], "commands": []}}],
     "expect": ["push:room:bridge", "show:fspace/room"], "refcounts": {"Space.Power": 1, "Space.Ship.Status": 1}},
    push(3, "place:concourse", "world.place", 1, ["push:place:concourse"], expect_extra={"refcounts": {"Space.Power": 1, "Space.Ship.Status": 1}}),
    data("Space.Power", 1, "ss-a", 1, POWER, ["apply_full"]),
    scope(4, "ship", "ss-b", 1),
    ], SC)
# the last step above needs its expectation: written separately so the intent stays readable
SC[-1]["steps"][-1].update({"expect": ["reset_scope:ship", "set_owner:ship:ss-b:1", "show:fspace/concourse"],
                            "stack": ["place:concourse"], "owners": {"ship": "ss-b@1", "world": "testgame@1"}, "refcounts": {"Space.Ship.Status": 1}})
sc("owner-null-is-the-old-no-ship", "owner null is how a game says 'nobody holds this scope': ship contexts go, the world place shows, and the client is not 'aboard'.", [
    START,
    scope(1, "ship", "ss-a", 1),
    push(2, "room:bridge", "ship.room", 1, ["push:room:bridge", "show:fspace/room"]),
    push(3, "place:concourse", "world.place", 1, ["push:place:concourse"]),
    {**scope(4, "ship"), "expect": ["reset_scope:ship", "clear_owner:ship", "show:fspace/concourse"], "stack": ["place:concourse"],
     "owners": {"ship": None, "world": "testgame@1"}, "active": "fspace/concourse"}], SC)
sc("retired-owner-is-ignored", "After a hop, a late scope message or data of the retired owner (same id, epoch lower or equal) is ignored.", [
    START,
    scope(1, "ship", "ss-a", 1),
    scope(2, "ship", "ss-b", 1),
    {"msg": ["Cobra.Scope", {"rev": 3, "scope": "ship", "owner": {"id": "ss-a", "epoch": 1}}], "expect": ["ignore_retired_owner"], "owners": {"ship": "ss-b@1", "world": "testgame@1"}},
    data("Space.Power", 1, "ss-a", 1, POWER, ["ignore_stale_owner"])], SC)
sc("unknown-scope-ignored", "A scope the definition does not declare is ignored.", [
    START,
    {"msg": ["Cobra.Scope", {"rev": 1, "scope": "party", "owner": {"id": "p1", "epoch": 1}}], "expect": ["ignore_unknown_scope"]}], SC)
sc("same-owner-is-idempotent", "Announcing the owner a scope already has changes nothing visible (no reset).", [
    START,
    scope(1, "ship", "ss-a", 1),
    push(2, "room:bridge", "ship.room", 1, ["push:room:bridge", "show:fspace/room"]),
    scope(3, "ship", "ss-a", 1)], SC)
SC[-1]["steps"][-1].update({"expect": [], "stack": ["room:bridge"]})

# ============================================================ contexts.json (20.4.2, 20.4.3, 20.5)
CX = []
sc("world-place-needs-no-ship", "The concourse is a world.place context: it shows its layout while the ship scope has no owner (the case v1 could not express).", [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"],
         expect_extra={"active": "fspace/concourse", "owners": {"ship": None, "world": "testgame@1"}})], CX)
sc("priority-across-scopes", "The active context is the highest priority across scopes: aboard, the ship's contexts (50) win over the place (20); after leaving, the place shows again.", [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"]),
    scope(2, "ship", "ss-a", 1),
    push(3, "room:bridge", "ship.room", 1, ["push:room:bridge", "show:fspace/room"], expect_extra={"active": "fspace/room"}),
    {"msg": ["Cobra.Context", ctx_push(4, "console", "ship.console", 2, layout="fspace/helm")], "expect": ["push:console", "show:fspace/helm"], "active": "fspace/helm"},
    pop(5, "console", 2, ["pop:console", "show:fspace/room"]),
    {**scope(6, "ship"), "expect": ["reset_scope:ship", "clear_owner:ship", "show:fspace/concourse"], "active": "fspace/concourse"}], CX)
sc("console-is-just-a-context", "There is no Cobra.Console: manning is a push of type ship.console, unmanning its pop.", [
    START,
    scope(1, "ship", "ss-a", 1),
    {"msg": ["Cobra.Context", ctx_push(2, "console", "ship.console", 1, layout="fspace/tactical", subscribe=["Space.Power"])], "expect": ["push:console", "show:fspace/tactical"],
     "refcounts": {"Space.Power": 1, "Space.Ship.Status": 1}},
    pop(3, "console", 1, ["pop:console", "show:none"], refcounts={"Space.Ship.Status": 1})], CX)
sc("unknown-type-is-ignored-never-guessed", "A context whose type the definition does not have is ignored; the screen does not change.", [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"]),
    push(2, "x:thing", "game.unheard", 1, ["ignore_unknown_type"], expect_extra={"stack": ["place:concourse"], "active": "fspace/concourse"})], CX)
sc("scope-must-match-the-type", "A context that names a scope other than its type's is ignored.", [
    START,
    scope(1, "ship", "ss-a", 1),
    {"msg": ["Cobra.Context", ctx_push(2, "place:odd", "world.place", 1, scope="ship")], "expect": ["ignore_scope_mismatch"], "stack": []}], CX)
sc("stale-push-and-pop-ignored", "A push with a lower ctx than the one on the stack is ignored; a pop of an older visit's ctx never removes the current one.", [
    START,
    scope(1, "ship", "ss-a", 1),
    push(2, "room:bridge", "ship.room", 5, ["push:room:bridge", "show:fspace/room"]),
    push(3, "room:bridge", "ship.room", 4, ["ignore_stale_push"]),
    pop(4, "room:bridge", 4, ["ignore_stale_pop"], stack=["room:bridge"])], CX)
sc("set-replaces-both-scopes", "op set resynchronises the whole stack, both scopes together; entries the definition does not know are ignored.", [
    START,
    scope(1, "ship", "ss-a", 1),
    {"msg": ["Cobra.Context", {"rev": 2, "op": "set", "reason": "resume", "stack": [
        {"key": "place:concourse", "ctx": 1, "type": "world.place", "id": "concourse", "subscribe": [], "commands": []},
        {"key": "room:bridge", "ctx": 2, "type": "ship.room", "id": "bridge", "subscribe": [], "commands": []},
        {"key": "x:thing", "ctx": 3, "type": "game.unheard", "id": "thing", "subscribe": [], "commands": []}]}],
     "expect": ["ignore_unknown_type", "set_stack:place:concourse,room:bridge", "show:fspace/room"], "stack": ["place:concourse", "room:bridge"]}], CX)
sc("layout-switch-without-repush", "Cobra.Layout changes the layout of a live context without re-pushing it; a re-push returns to the type's default; an unknown context is ignored.", [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"]),
    {"msg": ["Cobra.Layout", {"key": "place:concourse", "ctx": 1, "layout": "fspace/concourse-compact"}], "expect": ["layout:place:concourse:fspace/concourse-compact", "show:fspace/concourse-compact"]},
    {"msg": ["Cobra.Layout", {"key": "place:nowhere", "ctx": 1, "layout": "fspace/x"}], "expect": ["ignore_unknown_context"]},
    push(2, "place:concourse", "world.place", 2, ["push:place:concourse", "show:fspace/concourse"])], CX)
sc("context-layout-overrides-the-types-default", "A context may name its own layout; the type's default applies when it does not.", [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse-wide"], layout="fspace/concourse-wide")], CX)
sc("world-data-survives-a-ship-hop", "World-scope data and subscriptions are untouched by a ship hop; ship-scope data is dropped with its scope.", [
    START,
    scope(1, "ship", "ss-a", 1),
    {"msg": ["Cobra.Context", ctx_push(2, "place:concourse", "world.place", 1, subscribe=["World.Menu"])], "expect": ["push:place:concourse", "show:fspace/concourse"]},
    data("World.Menu", 1, "testgame", 1, {"items": 3}, ["apply_full"]),
    scope(3, "ship", "ss-b", 1)], CX)
CX[-1]["steps"][-1].update({"expect": ["reset_scope:ship", "set_owner:ship:ss-b:1"], "refcounts": {"World.Menu": 1, "Space.Ship.Status": 1}, "stack": ["place:concourse"]})

def scenario_surfaces(name, desc, surfaces, steps, store):
    store.append({"name": name, "desc": desc, "surfaces": surfaces, "steps": steps})


scenario_surfaces("dock-client-shows-the-pane-and-keeps-the-main-screen",
    "A client that can present a dock shows a world.briefing as a pane IN ADDITION to the main screen, even when the pane's context has a higher priority than the place; popping it removes the pane.",
    ["screen", "panel", "dock"], [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"], expect_extra={"panes": {}}),
    push(2, "panel:briefing", "world.briefing", 2, ["push:panel:briefing"], priority=90,
         expect_extra={"active": "fspace/concourse", "panes": {"dock": ["panel:briefing"]}}),
    pop(3, "panel:briefing", 2, ["pop:panel:briefing"], active="fspace/concourse", panes={})], CX)
scenario_surfaces("float-is-the-second-choice",
    "The first supported entry of the preference list wins: a client without dock but with float shows the pane as a float.",
    ["screen", "float"], [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"]),
    push(2, "panel:briefing", "world.briefing", 2, ["push:panel:briefing"], expect_extra={"active": "fspace/concourse", "panes": {"float": ["panel:briefing"]}})], CX)
scenario_surfaces("screen-only-client-lets-it-compete-by-priority",
    "A client that can only present screens falls back to `screen`: the briefing is an ordinary context and competes by priority (10 loses to the place's 20; 90 wins).",
    ["screen"], [
    START,
    push(1, "place:concourse", "world.place", 1, ["push:place:concourse", "show:fspace/concourse"]),
    push(2, "panel:briefing", "world.briefing", 2, ["push:panel:briefing"], expect_extra={"active": "fspace/concourse", "panes": {}}),
    push(3, "panel:briefing", "world.briefing", 3, ["push:panel:briefing", "show:fspace/briefing"], priority=90, expect_extra={"active": "fspace/briefing", "panes": {}})], CX)

# ============================================================ presentation.json (20.14)
PR = []


def pres(name, desc, prefs, surfaces, expect, remembered=None):
    PR.append({"name": name, "desc": desc, "prefs": prefs, "surfaces": surfaces, "remembered": remembered, "expect": expect})


pres("first-supported-wins", "The first surface of the list the client supports is used.", ["dock", "panel", "screen"], ["screen", "panel", "dock", "float"], "dock")
pres("gtf-falls-through", "gtf announces screen and panel: a dock request falls to the panel.", ["dock", "panel", "screen"], ["screen", "panel"], "panel")
pres("gtf-screen-only-list", "A list asking only for a float on a screen+panel client ends on screen.", ["float"], ["screen", "panel"], "screen")
pres("unknown-surface-skipped", "A surface nobody knows is skipped, never an error.", ["hologram", "float", "screen"], ["screen", "float"], "float")
pres("screen-is-always-appended", "A list with no screen still works: screen is appended.", ["dock"], ["screen"], "screen")
pres("window-is-reserved", "`window` is reserved in this edition: never chosen, even if a client claimed it.", ["window", "float", "screen"], ["screen", "float", "window"], "float")
pres("screen-only-client-gets-everything", "A client that announces nothing gets every context as a screen.", ["dock", "float", "panel", "screen"], [], "screen")
pres("player-choice-overrides", "The player's remembered arrangement overrides the game's preference when the client supports it.", ["dock", "screen"], ["screen", "panel", "dock", "float"], "float", "float")
pres("remembered-but-unsupported", "A remembered surface this client does not support is ignored.", ["dock", "screen"], ["screen", "dock"], "dock", "float")

LV = []


def level(name, desc, server, cap, expect):
    LV.append({"name": name, "desc": desc, "context_level": server, "client_cap": cap, "expect": expect})


level("client-cap-lowers-it", "The player's cap below the server's level wins.", 3, 2, 2)
level("server-cap-limits-the-client", "A client that can draw everything is still held to the server's level.", 2, 3, 2)
level("lower-of-the-two", "Both cap: the lower one.", 2, 1, 1)
level("absent-server-level-is-3", "No level on the context means no cap from the game.", None, 2, 2)
level("absent-client-cap-is-3", "A client with no cap of its own follows the game.", 1, None, 1)
level("text-only", "Level 1 from the game: text only whatever the client could do.", 1, 3, 1)

# ---- write
dump("handshake.json", {"description": "Negotiation of the protocol version (spec/20.2). Each row: what the client announced in Core.Supports.Set, what the server speaks, and whether the server is an old implementation that matches only the package prefix. `expect` is v1, v2 or text; `details` says what is sent or shown.", "scenarios": HS})
dump("definitions.json", {"description": "The definition document (spec/20.3): announce, ask, verify, apply minor live, major reset, refusals. Steps: defs_ref (the announcement), defs (the document arrived), msg (a CMCP v2 message). `expect` is the exact action list.", "scenarios": DF})
dump("scopes.json", {"description": "Scopes and their owners (spec/20.4.1). Cobra.Scope replaces the ship fields of Cobra.Console and the no-ship sentinel; a change of owner clears that scope only.", "scenarios": SC})
dump("contexts.json", {"description": "Contexts of any scope and type, layouts and Cobra.Layout (spec/20.4.2 to 20.5). Optional per-step checks: stack (keys in push order), active (the screen), owners, refcounts, text_client.", "scenarios": CX})
dump("presentation.json", {"description": "Choosing a presentation surface (spec/20.14): the first supported entry of the game's list wins, screen is always appended, window is reserved, a remembered player choice wins when supported.", "scenarios": PR})
dump("levels.json", {"description": "Levels (spec/20.14.9): effective level = min(context level, client cap); absent = 3.", "scenarios": LV})
print("wrote conformance/v2: handshake %d, definitions %d, scopes %d, contexts %d, presentation %d" % (len(HS), len(DF), len(SC), len(CX), len(PR)))
