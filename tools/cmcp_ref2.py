"""Reference model of CMCP 2 (spec/20-protocol-v2.md): negotiation, definition, scopes, contexts, layouts, presentation.

It is the executable form of chapter 20. The conformance vectors (conformance/v2/*.json) are written by hand in gen_conformance_v2.py and
checked against this model by validate_v2.py, so a disagreement means the vector or this model is wrong, never silently both.

Action vocabulary (the `expect` lists), in the order the client does things:
    need_defs / have_defs                 the announced definition is / is not already held (a Cobra.Defs.Get is sent)
    defs_applied:<version>                a minor or patch definition was applied live
    defs_major_reset:<keys>               a major definition dropped these contexts (sorted, comma separated, or -)
    reject_defs:hash|json|format          the definition is refused: text client
    set_owner:<scope>:<id>:<epoch>        a scope got (or kept under a new epoch) an owner
    clear_owner:<scope>                   a scope lost its owner (the old "no ship")
    reset_scope:<scope>                   every context, package and subscription of that scope was dropped (atomic with the owner change)
    push:<key> / pop:<key> / set_stack:<keys>
    layout:<key>:<layout>                 Cobra.Layout changed a live context's layout
    show:<layout|none>                    the active screen changed
    apply_full / apply_delta              data applied
    ignore_*                              the message was ignored (reason in the name)
"""
import hashlib
import json

from cmcp_ref import canonical_json

SURFACES = ("screen", "panel", "dock", "float", "window")


def def_sha256(doc):
    return hashlib.sha256(canonical_json(doc)).hexdigest()


def semver_major(v):
    return int(str(v).split(".")[0])


# ---- negotiation (20.2) ----------------------------------------------------------------------------------------------------------------

def negotiate(client_supports, server_serves, answers_prefix=False):
    """What one connection ends up with. client_supports: the Core.Supports.Set list ("Cobra 2"); server_serves: [1], [2] or [1, 2];
    answers_prefix: the server is an old v1 implementation that matches only the package prefix `Cobra` and ignores the number.
    Returns (outcome, details) where outcome is one of v1, v2, text."""
    asked = sorted({int(x.split(" ")[1]) if " " in x else 1 for x in client_supports if x.split(" ")[0] == "Cobra"}, reverse=True)
    if not asked:
        return "text", {"cmcp": "not offered"}
    common = [n for n in asked if n in server_serves]
    if common:
        return "v%d" % common[0], {"serves": common[0]}
    # no common version
    if answers_prefix and 1 in server_serves and 1 not in asked:
        # an old server answers Cobra.Server {proto:[1]} to a v2-only client: the client says Bye and keeps text, with a visible notice
        return "text", {"server_sends": "Cobra.Server", "client_sends": "Cobra.Bye:no_common_version", "notice": "server_v1_only"}
    if server_serves == [2] and asked == [1]:
        # a v2-only server never answers a v1 client: no CMCP, one plain-text upgrade line
        return "text", {"server_sends": None, "upgrade_line": True}
    return "text", {"server_sends": None, "notice": "server_v1_only", "after": "cmcp_wait"}


# ---- presentation (20.14) ---------------------------------------------------------------------------------------------------------------

def choose_surface(prefs, supported, remembered=None):
    """First surface of the game's list the client supports; `screen` is always appended; a remembered player choice wins (20.14.5)."""
    sup = set(supported) | {"screen"}
    if remembered and remembered in sup:
        return remembered
    for p in list(prefs) + ["screen"]:
        if p in sup and p != "window":      # `window` is reserved: never chosen in this edition
            return p
    return "screen"


def effective_level(context_level, client_cap):
    """20.14.9: the server's level is the most a client may draw; the client/player may cap lower; the effective level is the lower of the two. Absent = 3."""
    lv = 3 if context_level is None else int(context_level)
    cap = 3 if client_cap is None else int(client_cap)
    return max(1, min(lv, cap, 3))


# ---- the client model (20.3, 20.4, 20.5) -----------------------------------------------------------------------------------------------

class ClientModelV2:
    def __init__(self, cached_defs=None, surfaces=None):
        self.surfaces = tuple(surfaces) if surfaces else ("screen",)        # what this client can present (Hello.render.surfaces)
        self.cached = dict(cached_defs or {})        # sha256 -> doc
        self.defs = None
        self.text_client = False
        self.owners = {}                              # scope -> (id, epoch) | None
        self.retired = {}                             # scope -> (id, epoch)
        self.stack = []                               # dicts: key, ctx, type, scope, layout, priority, subscribe, serial (push order)
        self.override = {}                            # key -> layout (Cobra.Layout)
        self.explicit = {}
        self.data = {}                                # pkg -> merged doc
        self.last_rev = 0
        self._serial = 0
        self._shown = "none"

    # -- helpers
    def _types(self):
        return (self.defs or {}).get("context_types", {})

    def _scope_of_pkg(self, pkg):
        return ((self.defs or {}).get("packages", {}).get(pkg) or {}).get("scope")

    def active(self):
        """The main screen is chosen among contexts presented as `screen` only (spec 20.14.1a rule 2)."""
        cand = [c for c in self.stack if c.get("surface", "screen") == "screen"]
        if not cand:
            return None
        return sorted(cand, key=lambda c: (c["priority"], c["ctx"], c["serial"]))[-1]

    def panes(self):
        """surface -> keys of the contexts shown in addition to the main screen, in push order"""
        out = {}
        for c in self.stack:
            if c.get("surface", "screen") != "screen":
                out.setdefault(c["surface"], []).append(c["key"])
        return out

    def screen(self):
        a = self.active()
        if a is None:
            return "none"
        return self.override.get(a["key"]) or a["layout"]

    def _show_change(self, acts):
        s = self.screen()
        if s != self._shown:
            self._shown = s
            acts.append("show:%s" % s)

    def refcounts(self):
        r = {}
        for c in self.stack:
            for p in c["subscribe"]:
                r[p] = r.get(p, 0) + 1
        for p, n in self.explicit.items():
            r[p] = r.get(p, 0) + n
        for p, spec in (self.defs or {}).get("packages", {}).items():
            if spec.get("always") and self.owners.get(spec.get("scope")):
                r[p] = r.get(p, 0) + 1
        return r

    def snapshot_owners(self):
        return {s: (None if o is None else "%s@%d" % o) for s, o in self.owners.items()}

    # -- definition
    def on_server_def(self, ref):
        """Cobra.Server / Welcome announce {id, version, sha256, size}: is it held?"""
        return ["have_defs"] if ref["sha256"] in self.cached else ["need_defs"]

    def on_defs(self, doc, sha256):
        """The document arrived (Defs.Data or fetched from the Ref url)."""
        if def_sha256(doc) != sha256:
            self.text_client = True
            return ["reject_defs:hash"]
        if not isinstance(doc, dict) or "id" not in doc or "context_types" not in doc:
            self.text_client = True
            return ["reject_defs:json"]
        if doc.get("format", 1) > 1:
            self.text_client = True
            return ["reject_defs:format"]
        self.cached[sha256] = doc
        acts = []
        old = self.defs
        self.defs = doc
        self.text_client = False
        if old is None:
            for s, spec in doc.get("scopes", {}).items():
                self.owners.setdefault(s, None)
                fixed = (spec.get("owner") or {}).get("fixed")
                if fixed and self.owners[s] is None:
                    self.owners[s] = (fixed, 1)
                    acts.append("set_owner:%s:%s:1" % (s, fixed))
            return acts + ["defs_applied:%s" % doc["version"]]
        if semver_major(doc["version"]) == semver_major(old["version"]):
            for s, spec in doc.get("scopes", {}).items():
                self.owners.setdefault(s, None)
            return ["defs_applied:%s" % doc["version"]]
        # major: drop the contexts of removed or re-scoped types and of removed scopes
        dropped = []
        keep = []
        for c in self.stack:
            t = doc["context_types"].get(c["type"])
            if t is None or t.get("scope") != c["scope"] or c["scope"] not in doc.get("scopes", {}):
                dropped.append(c["key"])
            else:
                keep.append(c)
        self.stack = keep
        for s in list(self.owners):
            if s not in doc.get("scopes", {}):
                del self.owners[s]
        for s in doc.get("scopes", {}):
            self.owners.setdefault(s, None)
        acts.append("defs_major_reset:%s" % (",".join(sorted(dropped)) or "-"))
        self._show_change(acts)
        return acts

    # -- scopes
    def _reset_scope(self, scope):
        self.stack = [c for c in self.stack if c["scope"] != scope]
        for k in [k for k in self.override if k not in {c["key"] for c in self.stack}]:
            del self.override[k]
        pk = {p for p, spec in (self.defs or {}).get("packages", {}).items() if spec.get("scope") == scope}
        for p in pk:
            self.data.pop(p, None)
            self.explicit.pop(p, None)

    def on_scope(self, m):
        if self.defs is None:
            return ["ignore_no_defs"]
        if m["rev"] <= self.last_rev:
            return ["ignore_old_rev"]
        sc = m["scope"]
        if sc not in self.defs.get("scopes", {}):
            return ["ignore_unknown_scope"]
        self.last_rev = m["rev"]
        new = m.get("owner")
        cur = self.owners.get(sc)
        if new is not None:
            nid, nep = new["id"], new.get("epoch", 1)
            ret = self.retired.get(sc)
            if ret and ret[0] == nid and nep <= ret[1]:
                return ["ignore_retired_owner"]
            if cur == (nid, nep):
                return []
        elif cur is None:
            return []
        acts = []
        if cur is not None:
            self.retired[sc] = cur
        self._reset_scope(sc)
        acts.append("reset_scope:%s" % sc)
        if new is None:
            self.owners[sc] = None
            acts.append("clear_owner:%s" % sc)
        else:
            self.owners[sc] = (new["id"], new.get("epoch", 1))
            acts.append("set_owner:%s:%s:%d" % (sc, new["id"], new.get("epoch", 1)))
        self._show_change(acts)
        return acts

    # -- contexts
    def _admit(self, c):
        """Validate one context against the definition; returns (entry|None, ignore-reason)."""
        t = self._types().get(c.get("type"))
        if t is None:
            return None, "ignore_unknown_type"
        scope = t["scope"]
        if c.get("scope") not in (None, scope):
            return None, "ignore_scope_mismatch"
        if self.owners.get(scope) is None:
            return None, "ignore_no_owner"
        self._serial += 1
        return dict(key=c["key"], ctx=c["ctx"], type=c["type"], scope=scope, surface=choose_surface(t.get("presentation") or ["screen"], self.surfaces),
                    layout=c.get("layout") or t.get("layout", ""),
                    priority=c.get("priority", t.get("priority", 50)), subscribe=[s["pkg"] for s in c.get("subscribe", [])],
                    serial=self._serial), None

    def on_context(self, m):
        if self.defs is None:
            return ["ignore_no_defs"]
        if m["rev"] <= self.last_rev:
            return ["ignore_old_rev"]
        op = m["op"]
        acts = []
        if op == "push":
            c = m["context"]
            same = next((x for x in self.stack if x["key"] == c["key"]), None)
            if same is not None and c["ctx"] < same["ctx"]:
                return ["ignore_stale_push"]
            if same is not None and c["ctx"] == same["ctx"]:
                self.last_rev = m["rev"]
                return []
            e, why = self._admit(c)
            if e is None:
                return [why]
            self.last_rev = m["rev"]
            self.stack = [x for x in self.stack if x["key"] != c["key"]] + [e]
            self.override.pop(c["key"], None)
            acts.append("push:%s" % c["key"])
        elif op == "pop":
            cur = next((x for x in self.stack if x["key"] == m["key"]), None)
            if cur is None or cur["ctx"] != m["ctx"]:
                return ["ignore_stale_pop"]
            self.last_rev = m["rev"]
            self.stack = [x for x in self.stack if x["key"] != m["key"]]
            self.override.pop(m["key"], None)
            acts.append("pop:%s" % m["key"])
        elif op == "set":
            self.last_rev = m["rev"]
            new = []
            for c in m["stack"]:
                e, why = self._admit(c)
                if e is not None:
                    new.append(e)
                else:
                    acts.append(why)
            self.stack = new
            self.override = {k: v for k, v in self.override.items() if k in {c["key"] for c in new}}
            acts.append("set_stack:%s" % ",".join(c["key"] for c in new))
        elif op == "clear":
            self.last_rev = m["rev"]
            sc = m.get("scope")
            self.stack = [c for c in self.stack if sc is not None and c["scope"] != sc]
            acts.append("clear:%s" % (sc or "all"))
        self._show_change(acts)
        return acts

    def on_layout(self, m):
        if self.defs is None:
            return ["ignore_no_defs"]
        cur = next((x for x in self.stack if x["key"] == m["key"]), None)
        if cur is None or cur["ctx"] != m["ctx"]:
            return ["ignore_unknown_context"]
        self.override[m["key"]] = m["layout"]
        acts = ["layout:%s:%s" % (m["key"], m["layout"])]
        self._show_change(acts)
        return acts

    # -- data
    def on_data(self, pkg, m):
        if self.defs is None:
            return ["ignore_no_defs"]
        sc = self._scope_of_pkg(pkg)
        if sc is None:
            return ["ignore_unknown_package"]
        owner = self.owners.get(sc)
        if owner is None:
            return ["ignore_no_owner"]
        if (m.get("owner"), m.get("epoch", 1)) != owner:
            return ["ignore_stale_owner"]
        if self.refcounts().get(pkg, 0) == 0:
            return ["ignore_unheld"]
        if m.get("full"):
            self.data[pkg] = m["d"]
            return ["apply_full"]
        self.data[pkg] = {**self.data.get(pkg, {}), **m["d"]}
        return ["apply_delta"]

    def subscribe(self, pkg):
        self.explicit[pkg] = self.explicit.get(pkg, 0) + 1
        return []

    # -- driver
    def step(self, st):
        if "defs_ref" in st:
            return self.on_server_def(st["defs_ref"])
        if "defs" in st:
            return self.on_defs(st["defs"]["doc"], st["defs"]["sha256"])
        if "subscribe" in st:
            return self.subscribe(st["subscribe"])
        pkg, m = st["msg"]
        if pkg == "Cobra.Scope":
            return self.on_scope(m)
        if pkg == "Cobra.Context":
            return self.on_context(m)
        if pkg == "Cobra.Layout":
            return self.on_layout(m)
        return self.on_data(pkg, m)
