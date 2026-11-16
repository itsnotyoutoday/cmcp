#!/usr/bin/env python3
"""Generate schemas/v2/*.json: the JSON Schemas of CMCP 2 (spec/20-protocol-v2.md).

    python3 tools/build_schemas_v2.py

v2 reuses `schemas/common.json` and every v1 schema whose shape did not change (the index points at them). What changed or is new is written
into schemas/v2/: Cobra.Server, Hello, Welcome (transformed from v1), Cobra.Scope, Cobra.Context, Cobra.Layout, Cobra.Defs and the
Cobra.Defs.Get/Ref/Data/Have/Fail family, the definition document, and every data-package schema (envelope: `owner` and `scope` replace `ship`).
schemas/v2/index.json maps each package name to its schema file, relative to schemas/ (so v1 files are named `cobra.bye.json`, v2 files
`v2/cobra.scope.json`). The v1 files are untouched: released v1 builds still validate against them.
"""
import copy
import json
import os

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
SRC = os.path.join(ROOT, "schemas")
OUT = os.path.join(SRC, "v2")
BASE = "https://schemas.cmcp.invalid/"
DRAFT = "https://json-schema.org/draft/2020-12/schema"
os.makedirs(OUT, exist_ok=True)


def load(name):
    with open(os.path.join(SRC, name)) as f:
        return json.load(f)


def c(name):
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


S, I, B = {"type": "string"}, {"type": "integer"}, {"type": "boolean"}
NULLABLE = lambda s: {"anyOf": [s, {"type": "null"}]}
IDENT = {"type": "string", "pattern": "^[a-z][a-z0-9_-]{0,23}$"}
TYPE = {"type": "string", "pattern": "^[a-z][a-z0-9_-]{0,23}(\\.[a-z][a-z0-9_-]{0,23}){0,3}$",
        "description": "a key of the definition's context_types, e.g. ship.room, world.place (spec/20.4.2)"}
DEFREF = obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256"), "size": {"type": "integer", "minimum": 0}}, ["id", "version", "sha256"],
             "a definition reference: identity, semver, hash of the served bytes, size (spec/20.3.1)")

index = load("index.json")
files = {}                      # package -> schema path relative to schemas/
direction = {}


def write(name, schema, title, pkg=None, dirn="s2c", plane="control"):
    s = {"$schema": DRAFT, "$id": BASE + "v2/" + name, "title": title}
    s.update(schema)
    with open(os.path.join(OUT, name), "w") as f:
        json.dump(s, f, indent=1, ensure_ascii=False)
        f.write("\n")
    if pkg:
        files[pkg] = {"schema": "v2/" + name, "direction": dirn, "plane": plane}


# ---------------------------------------------------------------------------------------------------------------- transformed control messages
srv = load("cobra.server.json")
srv["properties"]["proto"]["description"] = "versions the server speaks for THIS connection (the one the client named in Core.Supports.Set); [2]"
srv["properties"]["def"] = DEFREF
write("cobra.server.json", {k: v for k, v in srv.items() if k not in ("$schema", "$id", "title")}, "Cobra.Server (v2): the server's offer and the definition announcement",
      "Cobra.Server", "s2c")

hello = load("cobra.hello.json")
hello["properties"].pop("context", None)                                   # the context stack is not optional in v2
hello["properties"]["defs"] = arr(obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["id", "sha256"]),
                                  description="definitions the client already holds (spec/20.3.1): a matching sha256 means nothing is fetched")
hello["properties"]["render"]["properties"]["surfaces"] = arr(
    {"enum": ["screen", "panel", "dock", "float", "window"]}, description="presentation surfaces the client can show (spec/20.14.2); absent means [screen]")
write("cobra.hello.json", {k: v for k, v in hello.items() if k not in ("$schema", "$id", "title")}, "Cobra.Hello (v2): proto 2, held definitions, surfaces", "Cobra.Hello", "c2s")

wel = load("cobra.welcome.json")
for k in ("ship", "consoles", "packages"):
    wel["properties"].pop(k, None)
wel["required"] = ["proto", "session", "commands"]
wel["properties"]["def"] = DEFREF
write("cobra.welcome.json", {k: v for k, v in wel.items() if k not in ("$schema", "$id", "title")}, "Cobra.Welcome (v2): no ship, no consoles; the definition is announced by `def`",
      "Cobra.Welcome", "s2c")

# ---------------------------------------------------------------------------------------------------------------- new messages
OWNER = obj({"id": c("id"), "epoch": {"type": "integer", "minimum": 1}, "name": S, "class": S, "empire": c("ident"), "ai": B, "theme": S,
             "pack": obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["id", "version", "sha256"]), "packs": arr(c("packref"))}, ["id"],
            "the owner of a scope. Extra fields are the scope's own (a ship owner carries name, class, theme, pack)")
write("cobra.scope.json", obj({
    "rev": {"type": "integer", "minimum": 1, "description": "the shared revision counter of Cobra.Scope, Cobra.Context and Cobra.Layout on this connection"},
    "scope": IDENT, "owner": NULLABLE(OWNER)}, ["rev", "scope", "owner"]),
    "Cobra.Scope: a scope's owner changed or was lost (replaces the ship block of Cobra.Console and the no-ship sentinel)", "Cobra.Scope", "s2c", "console")

CTX = obj({
    "key": {"type": "string", "pattern": "^[a-z][a-z0-9_]*(:[A-Za-z0-9_.-]{1,48})?$", "maxLength": 64},
    "ctx": {"type": "integer", "minimum": 1, "description": "instance serial, increasing per push on this connection"},
    "type": TYPE, "scope": IDENT, "id": c("id"), "name": S, "title": S,
    "layout": c("screen_id"),
    "layouts": arr(c("screen_id"), description="the layouts the player may switch this context to (a LOCAL view change, spec/20.4.2 and 20.14); the first is normally `layout`. Overrides the type's `layouts`"),
    "data": {"type": "object", "description": "a small document the layout reads as $ctx.data (spec/20.4.2)"},
    "priority": {"type": "integer", "minimum": 0, "maximum": 200},
    "subscribe": arr(c("subspec")), "commands": arr(c("cmdname")), "readonly": B, "manned_by": S,
    "level": {"type": "integer", "minimum": 1, "maximum": 3, "description": "the most a client may draw for this context: 1 text, 2 widgets, 3 full console look; absent = 3. The client may cap lower; the effective level is the lower of the two (spec/20.14.9)"},
    "ambient": B, "ttl_s": {"type": "number", "exclusiveMinimum": 0, "maximum": 86400}, "theme": S}, ["key", "ctx", "type"])
write("cobra.context.json", obj({
    "rev": {"type": "integer", "minimum": 1}, "op": {"enum": ["push", "pop", "clear", "set"]},
    "reason": {"enum": ["entered", "left", "manned", "unmanned", "resume", "event", "expired", "boarded", "docked", "away", "ship_hop", "reset", "closed"]},
    "context": CTX, "key": {"type": "string", "maxLength": 64}, "ctx": {"type": "integer", "minimum": 1}, "scope": IDENT,
    "stack": arr(CTX, maxItems=32)}, ["rev", "op"],
    extra={"allOf": [{"if": {"properties": {"op": {"const": "push"}}, "required": ["op"]}, "then": {"required": ["context"]}},
                     {"if": {"properties": {"op": {"const": "pop"}}, "required": ["op"]}, "then": {"required": ["key", "ctx"]}},
                     {"if": {"properties": {"op": {"const": "set"}}, "required": ["op"]}, "then": {"required": ["stack"]}}]}),
    "Cobra.Context (v2): the context stack changed; contexts have a type and a layout, and no ship (ownership is Cobra.Scope)", "Cobra.Context", "s2c", "console")

write("cobra.layout.json", obj({"rev": {"type": "integer", "minimum": 1}, "key": {"type": "string", "maxLength": 64}, "ctx": {"type": "integer", "minimum": 1},
                                "layout": c("screen_id")}, ["key", "ctx", "layout"]),
      "Cobra.Layout: change what a live context draws without re-pushing it (spec/20.5)", "Cobra.Layout", "s2c", "console")

write("cobra.defs.json", obj({"def": DEFREF, "diff": {"enum": ["major", "minor", "patch"]}}, ["def", "diff"]),
      "Cobra.Defs: the game's definition changed while connected; an announcement, the client asks for the document (spec/20.3.2)", "Cobra.Defs", "s2c", "control")
write("cobra.defs.get.json", obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["sha256"]),
      "Cobra.Defs.Get: send me this definition", "Cobra.Defs.Get", "c2s", "control")
write("cobra.defs.ref.json", obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256"), "size": {"type": "integer", "minimum": 0},
                                  "url": {"type": "string", "pattern": "^https?://"}}, ["id", "version", "sha256", "url"]),
      "Cobra.Defs.Ref: the definition is at this url (spec/20.3.7); the client verifies the hash", "Cobra.Defs.Ref", "s2c", "control")
write("cobra.defs.data.json", obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256"), "size": {"type": "integer", "minimum": 0},
                                   "part": {"type": "integer", "minimum": 1}, "parts": {"type": "integer", "minimum": 1}, "data": c("base64")},
                                  ["id", "version", "sha256", "part", "parts", "data"]),
      "Cobra.Defs.Data: a chunk of the definition document (when the game has no web host)", "Cobra.Defs.Data", "s2c", "control")
write("cobra.defs.have.json", obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["sha256"]),
      "Cobra.Defs.Have: I verified and applied the definition; the stream may start", "Cobra.Defs.Have", "c2s", "control")
write("cobra.defs.fail.json", obj({"id": c("id"), "sha256": c("sha256"), "err": {"enum": ["not_found", "too_large", "busy"]}}, ["err"]),
      "Cobra.Defs.Fail: the server cannot serve that definition", "Cobra.Defs.Fail", "s2c", "control")

# ---------------------------------------------------------------------------------------------------------------- the definition document
SCOPE_DEF = obj({"owner": {"oneOf": [obj({"id": S, "epoch": B}, ["id"]), obj({"fixed": c("id")}, ["fixed"])],
                           "description": "{id, epoch}: the server announces the owner with Cobra.Scope. {fixed}: the owner never changes (a single game's world)"},
                 "title": S, "not_available": {"type": "string", "description": "the hint when a verb needs this scope and it has no owner"}}, ["owner"])
TYPE_DEF = obj({"scope": IDENT, "priority": {"type": "integer", "minimum": 0, "maximum": 200}, "layout": S,
                "layouts": arr(c("screen_id"), description="layouts the player may switch to; the server may switch with Cobra.Layout"),
                "ambient": B, "readonly": B, "titled": B, "ttl_s": {"type": "number", "exclusiveMinimum": 0},
                "level": {"type": "integer", "minimum": 1, "maximum": 3, "description": "default `level` of the type's contexts (spec/20.14.9)"},
                "presentation": arr({"type": "string"}, description="ordered preference of surfaces (spec/20.14.1); screen is appended when absent"),
                "dock": {"enum": ["left", "right", "top", "bottom"]}, "resizable": B,
                "size": obj({"w": I, "h": I, "min_w": I, "min_h": I}), "title": S}, ["scope"])
write("definition.json", obj({
    "format": {"const": 1, "description": "a client refuses a higher format (spec/20.3.4)"}, "id": c("id"), "version": c("semver"), "title": S,
    "scopes": {"type": "object", "additionalProperties": SCOPE_DEF, "propertyNames": {"pattern": IDENT["pattern"]}, "minProperties": 0},
    "packages": {"type": "object", "additionalProperties": obj({"scope": IDENT, "always": B, "schema": S}, ["scope"])},
    "context_types": {"type": "object", "additionalProperties": TYPE_DEF, "propertyNames": {"pattern": TYPE["pattern"]}},
    "verbs": {"description": "'welcome' (the catalogue arrives in Cobra.Welcome / Cobra.Commands) or an inline array of command specs"},
    "layouts": arr(obj({"id": c("id"), "version": c("semver"), "sha256": c("sha256")}, ["id"])),
    "extends": arr(c("id"))}, ["format", "id", "version", "scopes", "context_types"]),
    "A CMCP 2 definition document: the game's scopes, packages, context types and layouts (spec/20.3)")

# ---------------------------------------------------------------------------------------------------------------- data envelopes: owner and scope replace ship
changed_data = 0
for pkg, ent in index["packages"].items():
    sch = load(ent["schema"])
    props = sch.get("properties", {})
    if not ("seq" in props and "ship" in props and "epoch" in props and "d" in props):
        continue
    new = copy.deepcopy(sch)
    new["properties"].pop("ship")
    new["properties"]["owner"] = c("id")
    new["properties"]["owner"] = {"$ref": BASE + "common.json#/$defs/id", "description": "the id of the current owner of the package's scope (spec/20.4.1 rule 6)"}
    new["properties"]["scope"] = dict(IDENT, description="the package's scope, as the definition declares it")
    new["required"] = [("owner" if r == "ship" else r) for r in new.get("required", [])]
    new["$id"] = BASE + "v2/" + ent["schema"]
    with open(os.path.join(OUT, ent["schema"]), "w") as f:
        json.dump(new, f, indent=1, ensure_ascii=False)
        f.write("\n")
    files[pkg] = {"schema": "v2/" + ent["schema"], "direction": ent["direction"], "plane": ent["plane"]}
    changed_data += 1

# ---------------------------------------------------------------------------------------------------------------- the v2 index
pk = {}
for name, ent in index["packages"].items():
    if name == "Cobra.Console":
        continue                                  # gone in v2: a console is a context
    pk[name] = files.get(name, ent)
for name, ent in files.items():
    pk.setdefault(name, ent)
idx = {"format": 1, "proto": 2, "base": BASE, "packages": pk, "documents": dict(index["documents"], definition="v2/definition.json")}
with open(os.path.join(OUT, "index.json"), "w") as f:
    json.dump(idx, f, indent=1, ensure_ascii=False)
    f.write("\n")
print("wrote schemas/v2: %d files (%d data envelopes), index with %d packages" % (len(os.listdir(OUT)), changed_data, len(pk)))
