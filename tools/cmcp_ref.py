"""CMCP reference helpers (Python 3.9+, standard library only).

This is NOT a production implementation. It exists so the byte-exact frames, the
expression-language vectors, the sequence/resync rules, the recipe parameter
mapping and the handshake state machine in conformance/ are checked by running
code. Independent implementations MUST agree with the vectors, not with this file;
where this file and the specification (spec/*.md) disagree, the specification wins
and this file is a bug.
"""
from __future__ import annotations

import json
import math
import re
from decimal import ROUND_HALF_UP, Decimal
from typing import Any, Dict, List, Optional, Tuple

# --------------------------------------------------------------------------- telnet / GMCP framing (spec/01)

IAC, SB, SE, WILL, WONT, DO, DONT = 255, 250, 240, 251, 252, 253, 254
GMCP = 201
PKG_RE = re.compile(r"^[A-Z][a-z0-9]*(\.[A-Z][a-z0-9]*)*$")
PKG_MAX = 64
DEFAULT_MAX = 16384
MIN_MAX, HARD_MAX = 4096, 1048576


def canonical_json(payload: Any) -> bytes:
    """The canonical form used by the byte-exact vectors: compact, UTF-8, keys in the given order."""
    return json.dumps(payload, separators=(",", ":"), ensure_ascii=False).encode("utf-8")


def encode_frame(package: str, payload: Any = None, has_payload: bool = True) -> bytes:
    """IAC SB 201 <package> [SP <json>] IAC SE with every 0xFF in the body doubled."""
    if not PKG_RE.match(package) or len(package) > PKG_MAX:
        raise ValueError("bad package name %r" % package)
    body = package.encode("ascii")
    if has_payload:
        body += b" " + canonical_json(payload)
    body = body.replace(b"\xff", b"\xff\xff")
    return bytes([IAC, SB, GMCP]) + body + bytes([IAC, SE])


class FrameError(Exception):
    def __init__(self, code: str, msg: str = ""):
        super().__init__("%s: %s" % (code, msg))
        self.code = code


def decode_body(body: bytes, max_len: int = DEFAULT_MAX) -> Tuple[str, Any]:
    """Decode an already un-doubled GMCP body. Returns (package, payload); payload None when absent."""
    if len(body) > max_len:
        raise FrameError("too_large")
    try:
        text = body.decode("utf-8")
    except UnicodeDecodeError:
        raise FrameError("bad_utf8")
    pkg, sep, rest = text.partition(" ")
    if not PKG_RE.match(pkg) or len(pkg) > PKG_MAX:
        raise FrameError("bad_package", pkg[:80])
    if not sep or rest.strip() == "":
        return pkg, None
    try:
        return pkg, json.loads(rest)
    except ValueError:
        raise FrameError("bad_json")


def split_frames(stream: bytes, max_len: int = DEFAULT_MAX) -> List[Dict[str, Any]]:
    """Extract GMCP subnegotiations from a byte stream. Other telnet traffic is skipped.

    Each result is {"package","payload"} or {"error": code}. A subnegotiation whose body would exceed
    max_len is reported once as too_large and its remaining bytes are discarded up to IAC SE.
    """
    out: List[Dict[str, Any]] = []
    i, n = 0, len(stream)
    while i < n:
        if stream[i] == IAC and i + 2 < n + 0 and stream[i + 1] == SB and stream[i + 2] == GMCP:
            j = i + 3
            body = bytearray()
            oversize = False
            closed = False
            while j < n:
                b = stream[j]
                if b == IAC:
                    if j + 1 >= n:
                        break
                    nb = stream[j + 1]
                    if nb == IAC:
                        if not oversize:
                            body.append(IAC)
                        j += 2
                        if len(body) > max_len:
                            oversize = True
                            body = bytearray()
                        continue
                    if nb == SE:
                        closed = True
                        j += 2
                        break
                    # IAC followed by anything else inside SB is a protocol error: drop the frame
                    out.append({"error": "bad_subneg"})
                    j += 2
                    break
                if not oversize:
                    body.append(b)
                    if len(body) > max_len:
                        oversize = True
                        body = bytearray()
                j += 1
            if closed:
                if oversize:
                    out.append({"error": "too_large"})
                else:
                    try:
                        pkg, payload = decode_body(bytes(body), max_len)
                        out.append({"package": pkg, "payload": payload})
                    except FrameError as e:
                        out.append({"error": e.code})
            elif not out or "error" not in out[-1]:
                out.append({"error": "truncated"})
            i = j
        else:
            i += 1
    return out


# --------------------------------------------------------------------------- JSON merge patch (RFC 7386)

def merge_patch(target: Any, patch: Any) -> Any:
    if not isinstance(patch, dict):
        return patch
    if not isinstance(target, dict):
        target = {}
    result = dict(target)
    for k, v in patch.items():
        if v is None:
            result.pop(k, None)
        else:
            result[k] = merge_patch(result.get(k), v)
    return result


# --------------------------------------------------------------------------- sequence tracking (spec/03)

class SeqTracker:
    """Client-side per-package state. step() returns the actions a conforming client takes."""

    def __init__(self) -> None:
        self.last: Dict[str, Optional[int]] = {}
        self.state: Dict[str, Any] = {}
        self.desync: Dict[str, bool] = {}

    def step(self, pkg: str, msg: Dict[str, Any]) -> List[str]:
        seq, full = msg["seq"], msg.get("full", False)
        last = self.last.get(pkg)
        if full:
            self.state[pkg] = merge_patch({}, msg["d"]) if msg["d"] is not None else {}
            self.last[pkg] = seq
            self.desync[pkg] = False
            return ["apply_full"]
        if self.desync.get(pkg):
            return ["drop"]
        if last is None:
            self.desync[pkg] = True
            return ["drop", "send_resync"]
        if seq == last + 1:
            self.state[pkg] = merge_patch(self.state.get(pkg, {}), msg["d"])
            self.last[pkg] = seq
            return ["apply_delta"]
        if seq <= last:
            return ["ignore_old"]
        self.desync[pkg] = True
        return ["drop", "send_resync"]


# --------------------------------------------------------------------------- expression language (spec/06)

class ExprError(Exception):
    pass


MAX_EXPR_LEN = 512
MAX_DEPTH = 16
FUNCS = {"min", "max", "clamp", "round", "floor", "ceil", "abs", "pct", "fmt", "si", "upper", "lower", "len", "has", "coalesce", "get"}
_TOK = re.compile(
    r"""\s*(?:
    (?P<num>\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|
    (?P<str>'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*")|
    (?P<at>@(?:[A-Z][a-z0-9]*)(?:\.[A-Z][a-z0-9]*)*:)|
    (?P<loc>\$[a-z][a-z0-9_]*)|
    (?P<id>[A-Za-z_][A-Za-z0-9_]*)|
    (?P<op>\|\||&&|==|!=|<=|>=|[-+*/%<>!?:().,\[\]])
    )""",
    re.X,
)


def _tokenize(src: str) -> List[Tuple[str, str]]:
    if len(src) > MAX_EXPR_LEN:
        raise ExprError("too_long")
    pos, out = 0, []
    while pos < len(src):
        if src[pos:].strip() == "":
            break
        m = _TOK.match(src, pos)
        if not m or m.end() == pos:
            raise ExprError("bad_token")
        kind = m.lastgroup
        out.append((kind, m.group(kind)))
        pos = m.end()
    return out


class _Parser:
    def __init__(self, toks: List[Tuple[str, str]]):
        self.t, self.i, self.depth = toks, 0, 0

    def peek(self) -> Tuple[str, str]:
        return self.t[self.i] if self.i < len(self.t) else ("end", "")

    def take(self) -> Tuple[str, str]:
        tok = self.peek()
        self.i += 1
        return tok

    def expect(self, v: str) -> None:
        if self.take()[1] != v:
            raise ExprError("expected " + v)

    def enter(self) -> None:
        self.depth += 1
        if self.depth > MAX_DEPTH:
            raise ExprError("too_deep")

    def parse(self) -> Any:
        node = self.ternary()
        if self.peek()[0] != "end":
            raise ExprError("trailing")
        return node

    def ternary(self) -> Any:
        self.enter()
        c = self.orx()
        if self.peek()[1] == "?":
            self.take()
            a = self.ternary()
            self.expect(":")
            b = self.ternary()
            self.depth -= 1
            return ("?", c, a, b)
        self.depth -= 1
        return c

    def _bin(self, sub, ops):
        left = sub()
        while self.peek()[0] == "op" and self.peek()[1] in ops:
            op = self.take()[1]
            left = (op, left, sub())
        return left

    def orx(self):
        return self._bin(self.andx, ("||",))

    def andx(self):
        return self._bin(self.eq, ("&&",))

    def eq(self):
        return self._bin(self.rel, ("==", "!="))

    def rel(self):
        return self._bin(self.add, ("<", "<=", ">", ">="))

    def add(self):
        return self._bin(self.mul, ("+", "-"))

    def mul(self):
        return self._bin(self.unary, ("*", "/", "%"))

    def unary(self):
        if self.peek()[0] == "op" and self.peek()[1] in ("!", "-"):
            op = self.take()[1]
            self.enter()
            node = ("u" + op, self.unary())
            self.depth -= 1
            return node
        return self.primary()

    def path(self) -> List[Any]:
        segs: List[Any] = []
        while True:
            k, v = self.peek()
            if k == "op" and v == ".":
                self.take()
                k2, v2 = self.take()
                if k2 not in ("id", "num") or (k2 == "num" and not v2.isdigit()):
                    raise ExprError("bad_path")
                segs.append(v2)
            elif k == "op" and v == "[":
                self.take()
                k2, v2 = self.take()
                if k2 == "num":
                    segs.append(int(float(v2)))
                elif k2 == "str":
                    segs.append(_unquote(v2))
                else:
                    raise ExprError("bad_path")
                self.expect("]")
            else:
                return segs

    def primary(self):
        k, v = self.take()
        if k == "num":
            return ("lit", float(v) if ("." in v or "e" in v.lower()) else int(v))
        if k == "str":
            return ("lit", _unquote(v))
        if k == "at":
            k2, v2 = self.take()
            if k2 != "id":
                raise ExprError("bad_ref")
            return ("ref", v[1:-1], [v2] + self.path())
        if k == "loc":
            return ("loc", v[1:], self.path())
        if k == "id":
            if v in ("true", "false", "null"):
                return ("lit", {"true": True, "false": False, "null": None}[v])
            if v not in FUNCS:
                raise ExprError("unknown_function")
            self.expect("(")
            args = []
            if self.peek()[1] != ")":
                while True:
                    args.append(self.ternary())
                    if self.peek()[1] == ",":
                        self.take()
                        continue
                    break
            self.expect(")")
            return ("call", v, args)
        if k == "op" and v == "(":
            self.enter()
            node = self.ternary()
            self.depth -= 1
            self.expect(")")
            return node
        raise ExprError("unexpected " + (v or k))


def _unquote(s: str) -> str:
    q, body = s[0], s[1:-1]
    return re.sub(r"\\(.)", lambda m: m.group(1), body)


def parse_expr(src: str):
    return _Parser(_tokenize(src)).parse()


def _num(x: Any) -> bool:
    return isinstance(x, (int, float)) and not isinstance(x, bool)


def _get(root: Any, path: List[Any]) -> Any:
    cur = root
    for seg in path:
        if isinstance(cur, dict) and isinstance(seg, (str, int)):
            cur = cur.get(str(seg))
        elif isinstance(cur, list) and (isinstance(seg, int) or (isinstance(seg, str) and seg.isdigit())) and 0 <= int(seg) < len(cur):
            cur = cur[int(seg)]
        else:
            return None
        if cur is None:
            return None
    return cur


def fmt_fixed(x: float, d: int) -> str:
    q = Decimal(1).scaleb(-d)
    return str(Decimal(repr(float(x))).quantize(q, rounding=ROUND_HALF_UP)) if d > 0 else str(
        int(Decimal(repr(float(x))).quantize(Decimal(1), rounding=ROUND_HALF_UP)))


_PREFIX = [(1e15, "P"), (1e12, "T"), (1e9, "G"), (1e6, "M"), (1e3, "k"), (1.0, "")]


def _sig3(v: Decimal) -> Decimal:
    exp = v.adjusted()
    return v.quantize(Decimal(1).scaleb(exp - 2), rounding=ROUND_HALF_UP)


def si_format(x: float, unit: str) -> str:
    """Three significant digits, the largest SI prefix (P..k) that keeps the number >= 1; 0 -> "0 W"."""
    if x == 0:
        return "0 " + unit
    sign = "-" if x < 0 else ""
    a = abs(x)
    idx = len(_PREFIX) - 1
    for i, (scale, _) in enumerate(_PREFIX):
        if a >= scale:
            idx = i
            break
    scale, pre = _PREFIX[idx]
    r = _sig3(Decimal(repr(a / scale)))
    if r >= 1000 and idx > 0:  # 999.9 k rounds to 1000 k: print as 1 M
        scale, pre = _PREFIX[idx - 1]
        r = _sig3(Decimal(repr(a / scale)))
    return "%s%s %s%s" % (sign, format(r.normalize(), "f"), pre, unit)


def evaluate(node: Any, data: Dict[str, Any], scopes: Optional[Dict[str, Any]] = None) -> Any:
    scopes = scopes or {}
    kind = node[0]
    if kind == "lit":
        return node[1]
    if kind == "ref":
        return _get(data.get(node[1]), node[2])
    if kind == "loc":
        return _get(scopes.get(node[1]), node[2])
    if kind == "?":
        c = evaluate(node[1], data, scopes)
        return evaluate(node[2] if c is True else node[3], data, scopes)
    if kind == "u!":
        v = evaluate(node[1], data, scopes)
        return (not v) if isinstance(v, bool) else None
    if kind == "u-":
        v = evaluate(node[1], data, scopes)
        return -v if _num(v) else None
    if kind in ("&&", "||"):
        a = evaluate(node[1], data, scopes)
        if kind == "&&":
            if a is not True:
                return False
            b = evaluate(node[2], data, scopes)
            return b is True
        if a is True:
            return True
        b = evaluate(node[2], data, scopes)
        return b is True
    if kind in ("+", "-", "*", "/", "%", "<", "<=", ">", ">=", "==", "!="):
        a, b = evaluate(node[1], data, scopes), evaluate(node[2], data, scopes)
        if kind == "==":
            return _eq(a, b)
        if kind == "!=":
            return not _eq(a, b)
        if kind == "+" and (isinstance(a, str) or isinstance(b, str)) and a is not None and b is not None:
            return _tostr(a) + _tostr(b)
        if kind in ("<", "<=", ">", ">="):
            if _num(a) and _num(b) or (isinstance(a, str) and isinstance(b, str)):
                return {"<": a < b, "<=": a <= b, ">": a > b, ">=": a >= b}[kind]
            return False
        if not (_num(a) and _num(b)):
            return None
        if kind == "+":
            return a + b
        if kind == "-":
            return a - b
        if kind == "*":
            return a * b
        if b == 0:
            return None
        if kind == "/":
            return a / b
        return math.fmod(a, b)
    if kind == "call":
        args = [evaluate(a, data, scopes) for a in node[2]]
        return _call(node[1], args)
    raise ExprError("bad_node")


def _eq(a: Any, b: Any) -> bool:
    if isinstance(a, bool) != isinstance(b, bool):
        return False
    if _num(a) and _num(b):
        return a == b
    return a == b and type(a) == type(b) if not (_num(a) or _num(b)) else False


def _tostr(v: Any) -> str:
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, float) and v == int(v) and abs(v) < 1e15:
        return str(int(v))
    return str(v)


def _call(name: str, a: List[Any]) -> Any:
    try:
        if name in ("min", "max"):
            xs = [x for x in a if _num(x)]
            if not xs or len(xs) != len(a):
                return None
            return min(xs) if name == "min" else max(xs)
        if name == "clamp":
            x, lo, hi = a
            return None if not all(_num(v) for v in (x, lo, hi)) else max(lo, min(hi, x))
        if name == "round":
            x = a[0]
            d = a[1] if len(a) > 1 else 0
            return None if not _num(x) or not _num(d) else float(fmt_fixed(x, int(d))) if d > 0 else int(fmt_fixed(x, 0))
        if name in ("floor", "ceil", "abs"):
            x = a[0]
            if not _num(x):
                return None
            return {"floor": math.floor, "ceil": math.ceil, "abs": abs}[name](x)
        if name == "pct":
            x, y = a
            return None if not (_num(x) and _num(y)) or y == 0 else 100.0 * x / y
        if name == "fmt":
            x, d = a
            return None if not (_num(x) and _num(d)) else fmt_fixed(x, int(d))
        if name == "si":
            x, u = a
            return None if not (_num(x) and isinstance(u, str)) else si_format(float(x), u)
        if name in ("upper", "lower"):
            return a[0].upper() if name == "upper" and isinstance(a[0], str) else a[0].lower() if isinstance(a[0], str) else None
        if name == "len":
            return len(a[0]) if isinstance(a[0], (str, list, dict)) else None
        if name == "get":
            obj, key = a
            if isinstance(key, float) and key == int(key):
                key = int(key)
            if isinstance(obj, dict) and isinstance(key, (str, int)) and not isinstance(key, bool):
                return obj.get(str(key))
            if isinstance(obj, list) and isinstance(key, int) and 0 <= key < len(obj):
                return obj[key]
            return None
        if name == "has":
            return a[0] is not None
        if name == "coalesce":
            for x in a:
                if x is not None:
                    return x
            return None
    except (ValueError, TypeError):
        return None
    return None


def eval_expr(src: str, data: Dict[str, Any], scopes: Optional[Dict[str, Any]] = None) -> Any:
    return evaluate(parse_expr(src), data, scopes)


# --------------------------------------------------------------------------- recipes (spec/09)

def resolve_value(v: Any, params: Dict[str, Any]) -> float:
    """A recipe Value is a number or {"param","map":[[in,out],...],"default"}; piecewise linear, clamped."""
    if _num(v):
        return float(v)
    pts = v["map"]
    x = params.get(v["param"])
    if not _num(x):
        if "default" in v:
            return float(v["default"])
        return float(pts[0][1])
    if x <= pts[0][0]:
        return float(pts[0][1])
    if x >= pts[-1][0]:
        return float(pts[-1][1])
    for (x0, y0), (x1, y1) in zip(pts, pts[1:]):
        if x0 <= x <= x1:
            return float(y0 + (y1 - y0) * (x - x0) / (x1 - x0))
    return float(pts[-1][1])


def mulberry32(seed: int):
    """Deterministic PRNG for 'vary'. Returns a function giving floats in [0,1)."""
    state = [seed & 0xFFFFFFFF]

    def nxt() -> float:
        state[0] = (state[0] + 0x6D2B79F5) & 0xFFFFFFFF
        t = state[0]
        t = ((t ^ (t >> 15)) * (t | 1)) & 0xFFFFFFFF
        t = (t ^ ((t + (((t ^ (t >> 7)) * (t | 61)) & 0xFFFFFFFF)) & 0xFFFFFFFF)) & 0xFFFFFFFF
        return ((t ^ (t >> 14)) & 0xFFFFFFFF) / 4294967296.0

    return nxt


def draw_vary(vary: Dict[str, Any], seed: int) -> Dict[str, float]:
    """Draw order is fixed: pitch_cents, time_pct, gain_db. Missing ranges draw nothing (0)."""
    rnd = mulberry32(seed)
    out = {"pitch_cents": 0.0, "time_pct": 0.0, "gain_db": 0.0}
    for key in ("pitch_cents", "time_pct", "gain_db"):
        if key in vary:
            lo, hi = vary[key]
            out[key] = lo + (hi - lo) * rnd()
    return out


# --------------------------------------------------------------------------- handshake state machines (spec/02)

def highest_common(a: List[int], b: List[int]) -> Optional[int]:
    c = sorted(set(a) & set(b))
    return c[-1] if c else None


class ServerEndpoint:
    """Server-side connection state. Feed it telnet and GMCP events; it returns what it sends."""

    def __init__(self, protos: Optional[List[int]] = None):
        self.protos = protos or [1]
        self.gmcp_on = False
        self.state = "off"  # off | offered | ready | closed
        self.proto: Optional[int] = None

    def telnet(self, ev: str) -> List[Tuple[str, Any]]:
        if ev == "do_gmcp":
            self.gmcp_on = True
        elif ev in ("dont_gmcp", "wont_gmcp", "timeout_gmcp"):
            self.gmcp_on = False
            self.state = "off"
        return []

    def msg(self, pkg: str, payload: Any) -> List[Tuple[str, Any]]:
        if not self.gmcp_on or self.state == "closed":
            return []
        if pkg in ("Core.Supports.Set", "Core.Supports.Add"):
            names = payload if isinstance(payload, list) else []
            if any(isinstance(n, str) and n.split(" ")[0] == "Cobra" for n in names) and self.state == "off":
                self.state = "offered"
                return [("Cobra.Server", {"proto": self.protos})]
            return []
        if pkg == "Core.Supports.Remove":
            names = payload if isinstance(payload, list) else []
            if any(isinstance(n, str) and n.split(" ")[0] == "Cobra" for n in names):
                self.state = "off"
            return []
        if self.state == "off":
            return []  # no CMCP traffic before the gate
        if pkg == "Cobra.Hello":
            p = payload.get("proto") if isinstance(payload, dict) else None
            if not isinstance(p, int):
                return [("Cobra.Error", {"code": "bad_request"})]
            if p not in self.protos:
                self.state = "closed"
                return [("Cobra.Bye", {"reason": "no_common_version"})]
            self.proto, self.state = p, "ready"
            return [("Cobra.Welcome", {"proto": p})]
        if self.state == "offered" and pkg in ("Cobra.Cmd", "Cobra.Subscribe", "Cobra.Resync"):
            return [("Cobra.Error", {"code": "not_ready"})]
        if pkg == "Cobra.Bye":
            self.state = "closed"
        return []


class ClientEndpoint:
    def __init__(self, protos: Optional[List[int]] = None):
        self.protos = protos or [1]
        self.gmcp_on = False
        self.state = "off"  # off | declared | hello_sent | ready | closed
        self.proto: Optional[int] = None

    def telnet(self, ev: str) -> List[Tuple[str, Any]]:
        if ev == "will_gmcp":
            self.gmcp_on = True
            self.state = "declared"
            return [("Core.Hello", {}), ("Core.Supports.Set", ["Cobra 1"])]
        return []

    def msg(self, pkg: str, payload: Any) -> List[Tuple[str, Any]]:
        if not self.gmcp_on or self.state == "closed":
            return []
        if pkg == "Cobra.Server" and self.state == "declared":
            c = highest_common(self.protos, payload.get("proto", []) if isinstance(payload, dict) else [])
            if c is None:
                self.state = "closed"
                return [("Cobra.Bye", {"reason": "no_common_version"})]
            self.proto, self.state = c, "hello_sent"
            return [("Cobra.Hello", {"proto": c})]
        if pkg == "Cobra.Welcome" and self.state == "hello_sent":
            self.state = "ready"
            return []
        if pkg == "Cobra.Bye":
            self.state = "closed"
        return []


# --------------------------------------------------------------------------- client model: ships, consoles, the context stack (spec/03, spec/16)

NO_SHIP_ID = "none"      # the sentinel ship id of the "no ship" state (3.1.1)
DEFAULT_PRIORITY = {"console": 100, "event": 80, "away": 60, "room": 50, "dock": 40}


class ClientModel:
    """What a conforming client does with Cobra.Console, Cobra.Context and data packages.

    The model keeps a **context stack** (key -> context). A manned console is the context with key "console". The active context is the one
    with the highest (priority, ctx serial). Subscriptions are reference counted: a package is live while any context lists it or the client
    subscribed to it explicitly. Returns action names; the tests compare them with hand-written expectations.
    """

    def __init__(self) -> None:
        self.ship: Optional[str] = None
        self.epoch = 0
        self.rev = 0
        self.stack: Dict[str, Dict[str, Any]] = {}
        self.explicit: List[str] = []
        self.tr = SeqTracker()
        self.ai = False
        self.now = 0.0
        self.deadlines: Dict[str, float] = {}
        self.retired: Dict[str, int] = {}          # ship id -> the epoch the player left it at (late messages for it are ignored)

    # ---- derived views
    @property
    def aboard(self) -> bool:
        """True only while the server has told this connection that the player is aboard a ship (a Cobra.Console / Cobra.Context naming a real
        ship). The sentinel ship id `none` (3.1.1) and a connection with no ship message yet are NOT aboard. A retained Space.Ship.Status or a
        cached ship is never proof of being aboard."""
        return self.ship not in (None, NO_SHIP_ID)

    def active(self) -> Optional[Dict[str, Any]]:
        if not self.stack:
            return None
        return max(self.stack.values(), key=lambda c: (c.get("priority", DEFAULT_PRIORITY.get(c["kind"], 50)), c["ctx"]))

    @property
    def screen(self) -> Optional[str]:
        a = self.active()
        return a["screen"] if a else None

    @property
    def console(self) -> Optional[str]:
        c = self.stack.get("console")
        return c["id"] if c else None

    @property
    def readonly(self) -> bool:
        a = self.active()
        return bool(a and a.get("readonly")) or self.ai

    @property
    def commands(self) -> Optional[List[str]]:
        a = self.active()
        return a.get("commands") if a else None

    def refcounts(self) -> Dict[str, int]:
        rc: Dict[str, int] = {}
        for c in self.stack.values():
            for sub in c.get("subscribe", []):
                rc[sub["pkg"]] = rc.get(sub["pkg"], 0) + 1
        for p in self.explicit:
            rc[p] = rc.get(p, 0) + 1
        return rc

    def _live(self) -> List[str]:
        out: List[str] = []
        for c in self.stack.values():
            for sub in c.get("subscribe", []):
                if sub["pkg"] not in out:
                    out.append(sub["pkg"])
        for p in self.explicit:
            if p not in out:
                out.append(p)
        return out

    def can_send(self, cmd: str) -> bool:
        if self.readonly or self.active() is None:
            return False
        cm = self.commands
        return cm is None or cmd in cm

    def _reset_state(self) -> None:
        self.tr = SeqTracker()
        self.stack = {}
        self.explicit = []
        self.deadlines = {}

    def _drops(self, before: List[str]) -> List[str]:
        after = set(self._live())
        acts = []
        for pkg in before:
            if pkg not in after:
                self.tr.state.pop(pkg, None)
                self.tr.last.pop(pkg, None)
                self.tr.desync.pop(pkg, None)
                acts.append("drop_state:" + pkg)
        return acts

    def _ship_check(self, sh: Dict[str, Any]) -> List[str]:
        if sh["id"] != self.ship or sh["epoch"] != self.epoch:
            self._reset_state()
            self.ship, self.epoch = sh["id"], sh["epoch"]
            return ["reset_ship"]
        return []

    def _show(self) -> str:
        return "show:" + (self.screen or "none")

    # ---- client-side explicit subscriptions
    def subscribe(self, pkgs: List[str]) -> List[str]:
        for p in pkgs:
            if p not in self.explicit:
                self.explicit.append(p)
        return []

    def unsubscribe(self, pkgs: List[str]) -> List[str]:
        before = self._live()
        for p in pkgs:
            if p in self.explicit:
                self.explicit.remove(p)
        return self._drops(before)

    def advance(self, seconds: float) -> List[str]:
        """Move the clock; contexts whose ttl_s ran out are removed (earliest first)."""
        self.now += seconds
        acts: List[str] = []
        for key, dl in sorted(self.deadlines.items(), key=lambda kv: kv[1]):
            if dl <= self.now and key in self.stack:
                before_active = self.active()
                before = self._live()
                del self.stack[key]
                del self.deadlines[key]
                acts.append("expire:" + key)
                acts += self._drops(before)
                if self.active() is not before_active:
                    acts.append(self._show())
        return acts

    # ---- messages
    def on(self, pkg: str, p: Dict[str, Any]) -> List[str]:
        if pkg == "Cobra.Console":
            if p["rev"] <= self.rev:
                return ["ignore_old_console"]
            self.rev = p["rev"]
            sh0 = p["ship"]
            if sh0["id"] != NO_SHIP_ID and sh0["epoch"] <= self.retired.get(sh0["id"], 0):
                return ["ignore_retired_ship"]
            if sh0["id"] == NO_SHIP_ID:
                # 3.1.1: the "no ship" state. Drop the ship model, every Space.*/Ship.* document, all subscriptions and ALL contexts; draw nothing.
                acts = []
                if self.ship not in (None, NO_SHIP_ID):
                    self.retired[self.ship] = max(self.retired.get(self.ship, 0), self.epoch)
                if (self.ship, self.epoch) != (NO_SHIP_ID, sh0["epoch"]) or self.stack or self.explicit:
                    self._reset_state()
                    acts.append("reset_ship")
                self.ship, self.epoch, self.ai = NO_SHIP_ID, sh0["epoch"], False
                acts += ["no_ship", "show:none"]
                return acts
            acts = self._ship_check(p["ship"])
            before = self._live()
            sh = p["ship"]
            self.ai = bool(sh.get("ai"))
            readonly = bool(p.get("readonly")) or self.ai
            if p["console"] is None and not readonly:
                self.stack.pop("console", None)
            else:
                self.stack["console"] = {"key": "console", "ctx": p["rev"], "kind": "console", "id": (p["console"] or {}).get("id", ""),
                                         "screen": p.get("screen", ""), "subscribe": p.get("subscribe", []), "commands": p.get("commands"),
                                         "readonly": readonly}
                if p.get("priority") is not None:
                    self.stack["console"]["priority"] = p["priority"]
            acts += self._drops(before)
            acts.append(self._show())
            if sh.get("pack"):
                acts.append("need_pack:" + sh["pack"]["id"])
            return acts
        if pkg == "Cobra.Context":
            if p["rev"] <= self.rev:
                return ["ignore_old_context"]
            self.rev = p["rev"]
            if p["ship"]["id"] in self.retired and p["ship"]["epoch"] <= self.retired[p["ship"]["id"]]:
                return ["ignore_retired_ship"]
            acts = self._ship_check(p["ship"])
            before = self._live()
            before_active = self.active()
            op = p["op"]
            if op == "push":
                c = dict(p["context"])
                old = self.stack.get(c["key"])
                if old is not None and old["ctx"] > c["ctx"]:
                    acts.append("ignore_stale_push")
                else:
                    self.stack[c["key"]] = c
                    if c.get("ttl_s"):
                        self.deadlines[c["key"]] = self.now + c["ttl_s"]
                    else:
                        self.deadlines.pop(c["key"], None)
                    acts.append("push:" + c["key"])
            elif op == "pop":
                cur = self.stack.get(p["key"])
                if cur is None or cur["ctx"] != p["ctx"]:
                    acts.append("ignore_stale_pop")
                else:
                    del self.stack[p["key"]]
                    self.deadlines.pop(p["key"], None)
                    acts.append("pop:" + p["key"])
            elif op == "clear":
                self.stack = {}
                self.deadlines = {}
                acts.append("clear")
            elif op == "set":
                self.stack = {}
                self.deadlines = {}
                for c in p["stack"]:
                    self.stack[c["key"]] = dict(c)
                    if c.get("ttl_s"):
                        self.deadlines[c["key"]] = self.now + c["ttl_s"]
                acts.append("set")
            acts += self._drops(before)
            after_active = self.active()
            if (before_active is None) != (after_active is None) or (after_active is not None and before_active is not None and
                                                                      (after_active["key"], after_active["ctx"]) != (before_active["key"], before_active["ctx"])):
                acts.append(self._show())
            return acts
        if pkg.startswith("Space.") or pkg.split(".")[0] in ("Ship", "Crew", "Comms", "Mission"):
            if p.get("ship") != self.ship or p.get("epoch") != self.epoch:
                return ["drop_stale"]
            if pkg not in self._live() and pkg != "Space.Ship.Status":
                return ["drop_unsubscribed"]
            return self.tr.step(pkg, p)
        return []

    def disconnect(self) -> List[str]:
        """The connection ended: everything is discarded."""
        self._reset_state()
        self.rev = 0
        self.ship, self.epoch = None, 0
        self.ai = False
        self.retired = {}
        return ["clear_all"]


# --------------------------------------------------------------------------- commands: the processing order of spec/04.3 and argument checking

CTRL = {chr(i) for i in range(32)} | {chr(127)}
_ID_RE = re.compile(r"^[A-Za-z0-9_.-]{1,64}$")


def _finite(x: Any) -> bool:
    return isinstance(x, (int, float)) and not isinstance(x, bool) and math.isfinite(x)


def check_arg(spec: Dict[str, Any], val: Any, st: Dict[str, Any]) -> bool:
    t = spec["type"]
    if t == "int":
        if not isinstance(val, int) or isinstance(val, bool):
            return False
        return ("min" not in spec or val >= spec["min"]) and ("max" not in spec or val <= spec["max"])
    if t == "number":
        return _finite(val) and ("min" not in spec or val >= spec["min"]) and ("max" not in spec or val <= spec["max"])
    if t == "string":
        if not isinstance(val, str) or len(val) > spec.get("maxlen", 256):
            return False
        return "pattern" not in spec or re.fullmatch(spec["pattern"], val) is not None
    if t == "text":
        return isinstance(val, str) and len(val) <= spec.get("maxlen", 160) and not any(ch in CTRL for ch in val)
    if t == "bool":
        return isinstance(val, bool)
    if t == "enum":
        return isinstance(val, str) and val in spec["values"]
    if t == "id":
        return isinstance(val, str) and _ID_RE.match(val) is not None
    if t == "cid":
        return isinstance(val, int) and not isinstance(val, bool) and val >= 1 and val in st.get("known_cids", [])
    if t == "pos":
        return isinstance(val, list) and len(val) == 3 and all(_finite(x) and abs(x) <= 1e13 for x in val)
    if t == "list":
        return (isinstance(val, list) and len(val) <= spec.get("maxitems", 32) and all(check_arg(spec["items"], x, st) for x in val))
    return False


def validate_cmd(catalogue: Dict[str, Dict[str, Any]], st: Dict[str, Any], msg: Dict[str, Any]) -> Tuple[bool, Optional[str], Optional[str]]:
    """The server's checks in the order of spec/04.3 (permission-by-flags and rate limits are outside this function).

    st: {ready, epoch, ai, held: [tokens], readonly, known_cids}. 'held' lists what the player holds: a console id ('operations'),
    'room:transporter', 'away:alpha', ... Returns (ok, error code, hint_cmd).
    """
    if st.get("ready") is False:
        return (False, "not_ready", None)
    if not isinstance(msg.get("id"), int) or isinstance(msg.get("id"), bool) or msg["id"] < 1 or not isinstance(msg.get("cmd"), str):
        return (False, "bad_request", None)
    if "epoch" in msg and msg["epoch"] != st.get("epoch"):
        return (False, "stale_ship", None)
    spec = catalogue.get(msg["cmd"])
    if spec is None:
        return (False, "unknown_cmd", None)
    cons = spec["consoles"]
    if cons:  # a verb with consoles == [] works everywhere, even on an AI ship (it is how control is taken back)
        if st.get("ai"):
            return (False, "ship_on_ai", "ai off")
        held = st.get("held", [])
        ok_perm = False
        for tok in held:
            if tok in cons or ("*" in cons and ":" not in tok):
                ok_perm = True
            elif ":" in tok:
                kind = tok.split(":")[0]
                if kind + ":*" in cons:
                    ok_perm = True
        if not ok_perm:
            first = next((c for c in cons if c != "*" and ":" not in c), None)
            return (False, "not_available", ("man " + first) if first else None)
        if st.get("readonly"):
            return (False, "console_taken", None)
    args = msg.get("args", {})
    if not isinstance(args, dict):
        return (False, "bad_args", None)
    for name, aspec in spec["args"].items():
        if name not in args:
            if aspec.get("required", True):
                return (False, "bad_args", None)
            continue
        if not check_arg(aspec, args[name], st):
            return (False, "bad_args", None)
    return (True, None, None)


# --------------------------------------------------------------------------- orders and roles (spec/18)

ORDER_TERMINAL = {"done", "rejected", "accepted", "denied", "expired", "cancelled"}


def order_step(order: Dict[str, Any], action: str, actor: str, now: float = 0.0) -> Tuple[Optional[str], Optional[str]]:
    """One step of an order or request. order: {kind, from, to, state, expires_t?}; actor: a role id.
    Returns (new_state, None) or (None, error code): not_permitted (wrong actor) or conflict (invalid transition).
    """
    st, kind = order["state"], order["kind"]
    recipient = (actor == order["to"]) or (order["to"] == "all" and actor != order["from"])
    sender = actor == order["from"]
    if action == "expire":
        return ("expired", None) if st in ("issued", "acked") and order.get("expires_t") is not None and now >= order["expires_t"] else (None, "conflict")
    if kind == "order":
        if action == "ack":
            if not recipient:
                return (None, "not_permitted")
            return ("acked", None) if st == "issued" else (None, "conflict")
        if action == "done":
            if not recipient:
                return (None, "not_permitted")
            return ("done", None) if st in ("issued", "acked") else (None, "conflict")
        if action == "reject":
            if not recipient:
                return (None, "not_permitted")
            return ("rejected", None) if st in ("issued", "acked") else (None, "conflict")
        if action == "cancel":
            if not sender:
                return (None, "not_permitted")
            return ("cancelled", None) if st in ("issued", "acked") else (None, "conflict")
    else:
        if action == "accept":
            if not recipient:
                return (None, "not_permitted")
            return ("accepted", None) if st == "issued" else (None, "conflict")
        if action == "deny":
            if not recipient:
                return (None, "not_permitted")
            return ("denied", None) if st == "issued" else (None, "conflict")
        if action == "cancel":
            if not sender:
                return (None, "not_permitted")
            return ("cancelled", None) if st == "issued" else (None, "conflict")
    return (None, "conflict")


def roster_step(roster: Dict[str, Dict[str, Any]], ev: Dict[str, Any]) -> Tuple[Dict[str, Dict[str, Any]], str]:
    """Role changes. roster: role -> {holder: name|None, ai: bool, ai_mode: off|advise|auto}.
    Events: join {role, player}, leave {role, player}, relieve {role, by}, assign {role, player, by}, handoff {role, player, by}, ai_mode {role, mode, by}.
    Returns (new roster, result): ok | not_permitted | console_taken | conflict.
    """
    r = {k: dict(v) for k, v in roster.items()}
    kind, role = ev["event"], ev["role"]
    if role not in r:
        return (roster, "conflict")
    cur = r[role]

    def fill_ai(entry):
        entry["holder"] = None
        entry["ai"] = entry["ai_mode"] != "off"

    if kind == "join":
        if cur["holder"] is not None and not cur["ai"] and cur["holder"] != ev["player"]:
            return (roster, "console_taken")
        cur["holder"], cur["ai"] = ev["player"], False
        return (r, "ok")
    if kind == "leave":
        if cur["holder"] != ev["player"] or cur["ai"]:
            return (roster, "conflict")
        fill_ai(cur)
        return (r, "ok")
    if kind == "relieve":
        if ev["by"] != "captain":
            return (roster, "not_permitted")
        if cur["holder"] is None or cur["ai"]:
            return (roster, "conflict")
        fill_ai(cur)
        return (r, "ok")
    if kind == "assign":
        if ev["by"] != "captain":
            return (roster, "not_permitted")
        cur["holder"], cur["ai"] = ev["player"], False
        return (r, "ok")
    if kind == "handoff":
        if cur["ai"] or cur["holder"] is None or cur["holder"] != ev["by"]:
            return (roster, "not_permitted")
        cur["holder"] = ev["player"]
        return (r, "ok")
    if kind == "ai_mode":
        if ev["by"] != "captain":
            return (roster, "not_permitted")
        cur["ai_mode"] = ev["mode"]
        if cur["holder"] is None or cur["ai"]:
            cur["ai"] = ev["mode"] != "off"
            cur["holder"] = None
        return (r, "ok")
    return (roster, "conflict")


# --------------------------------------------------------------------------- sound resolution and era selection (spec/09)

BELL_EVENTS = {"red_alert", "yellow_alert", "proximity_warning", "comm_beep", "hail"}


def _guard_ok(opt: Dict[str, Any], params: Dict[str, Any]) -> bool:
    w = opt.get("when")
    return True if not w else params.get(w["param"]) in w["in"]


def _era_files(o: Dict[str, Any]) -> List[str]:
    return ([o["file"]] if "file" in o else []) + list(o.get("files", []))


def resolve_pack_event(event: str, params: Dict[str, Any], pack: Optional[Dict[str, Any]], caps: Dict[str, Any]) -> Optional[Tuple[str, str]]:
    """Pack-provided sample (if the client can play that format) or recipe, in the pack's preference order."""
    if not pack:
        return None
    for opt in pack.get("events", {}).get(event, []):
        if not _guard_ok(opt, params):
            continue
        cands = [opt] if "stages" not in opt else [opt["stages"][0]]
        for cand in cands:
            smp, rcp = cand.get("sample"), cand.get("recipe")
            if smp and smp in pack.get("files", {}) and caps.get("play") and pack["files"][smp]["format"] in caps.get("formats", []):
                return ("pack", smp)
            if rcp and rcp in pack.get("recipes", {}) and caps.get("recipes"):
                return ("recipe", rcp)
    return None


def resolve_sound(event: str, params: Dict[str, Any], era_map: Optional[Dict[str, Any]], local_files: List[str],
                  pack: Optional[Dict[str, Any]], caps: Dict[str, Any]) -> Any:
    """Order per event: local file named by the active era map, then pack sample, then recipe, then bell, then silence.

    A staged era option resolves each stage on its own: the stage's local file, else the pack/recipe fallback for the event, else silence.
    Returns ("local", file) | ("pack", name) | ("recipe", name) | ("bell",) | ("silence",) | ("staged", [per-stage results]).
    """
    if caps.get("play"):
        if era_map:
            for opt in era_map.get("events", {}).get(event, []):
                if not _guard_ok(opt, params):
                    continue
                if "stages" in opt:
                    out = []
                    fb = resolve_pack_event(event, params, pack, caps) or (("bell",) if caps.get("bell") and event in BELL_EVENTS else ("silence",))
                    anyhit = False
                    for st in opt["stages"]:
                        hit = next((f for f in _era_files(st) if f in local_files), None)
                        out.append(("local", hit) if hit else fb)
                        anyhit = anyhit or bool(hit)
                    if anyhit:
                        return ("staged", out)
                    continue
                hit = next((f for f in _era_files(opt) if f in local_files), None)
                if hit:
                    return ("local", hit)
        r = resolve_pack_event(event, params, pack, caps)
        if r:
            return r
    return ("bell",) if caps.get("bell") and event in BELL_EVENTS else ("silence",)


def select_era(player_era: Optional[str], theme_mode: str, ship_theme: Optional[str], player_theme: Optional[str], theme_to_era: Dict[str, str], default: str) -> str:
    """The player's explicit era wins; otherwise the era of the theme in effect (the ship's suggested theme in `ship` mode, the
    player's own theme in `fixed` mode) through the era index; otherwise the default era."""
    if player_era:
        return player_era
    theme = ship_theme if (theme_mode == "ship" and ship_theme) else player_theme
    if theme and theme in theme_to_era:
        return theme_to_era[theme]
    return default


# --------------------------------------------------------------------------- raster sprites and half-block cells (spec/07)

import base64


def decode_rle(w: int, h: int, rle_b64: str) -> List[int]:
    """Run-length data: pairs of bytes (count 1..255, palette index), row-major from the top left. Total must be w*h."""
    raw = base64.b64decode(rle_b64)
    if len(raw) % 2:
        raise ValueError("odd length")
    out: List[int] = []
    for i in range(0, len(raw), 2):
        cnt, idx = raw[i], raw[i + 1]
        if cnt == 0:
            raise ValueError("zero run")
        out += [idx] * cnt
        if len(out) > w * h:
            raise ValueError("too many pixels")
    if len(out) != w * h:
        raise ValueError("too few pixels")
    return out


def halfblock(w: int, h: int, palette: List[str], px: List[int]) -> List[List[Tuple[str, Optional[str], Optional[str]]]]:
    """Map pixels to character cells: cell (c, r) covers pixels (c, 2r) top and (c, 2r+1) bottom.

    Colours are '#rrggbb' or '#rrggbbaa'; alpha 00 is transparent. Result rows hold (glyph, fg, bg) with None for the default colour.
    Both opaque and different -> ('\u2580', top, bottom); both opaque and equal -> (' ', None, colour);
    only top opaque -> ('\u2580', top, None); only bottom opaque -> ('\u2584', bottom, None); neither -> (' ', None, None).
    An odd height is padded with a transparent bottom row.
    """
    def col(i: int) -> Optional[str]:
        c = palette[i]
        if len(c) == 9 and c[7:9].lower() == "00":
            return None
        return c[:7].lower()

    rows = []
    for r in range((h + 1) // 2):
        line = []
        for c in range(w):
            top = col(px[(2 * r) * w + c])
            bot = col(px[(2 * r + 1) * w + c]) if 2 * r + 1 < h else None
            if top and bot:
                line.append((" ", None, top) if top == bot else ("\u2580", top, bot))
            elif top:
                line.append(("\u2580", top, None))
            elif bot:
                line.append(("\u2584", bot, None))
            else:
                line.append((" ", None, None))
        rows.append(line)
    return rows


# --------------------------------------------------------------------------- viewscreen: view selection, apparent size, projection (spec/07)

VIEW_ANGLES = [("front", 0), ("front-quarter", 45), ("side", 90), ("rear-quarter", 135), ("rear", 180)]


def _fold(az: float) -> Tuple[float, bool]:
    az = az % 360
    return (360 - az, True) if az > 180 else (az, False)


def select_view(available: List[str], az: float, el: float) -> Tuple[str, bool]:
    """Pick the view of a multi-view sprite for an observer.

    az: aspect azimuth, degrees clockwise from the target's bow to the observer (0 = seeing its front, 90 = its starboard side,
    180 = its rear); el: elevation of the observer above the target's plane (-90..90).
    Returns (view name, mirror_horizontally). el >= 60 uses 'top' and el <= -60 uses 'bottom' when the sprite has them; otherwise the nearest
    angle among the available named views; azimuths above 180 fold onto the starboard views and set mirror. Ties pick the smaller angle.
    """
    if el >= 60 and "top" in available:
        return ("top", False)
    if el <= -60 and "bottom" in available:
        return ("bottom", False)
    a, mirror = _fold(az)
    best = None
    for name, ang in VIEW_ANGLES:
        if name in available:
            d = abs(a - ang)
            if best is None or d < best[0] or (d == best[0] and ang < best[2]):
                best = (d, name, ang)
    if best is None:
        return (available[0], mirror) if available else ("", mirror)
    return (best[1], mirror)


def blend_views(available: List[str], az: float) -> List[Tuple[str, float]]:
    """The two nearest views with cross-fade weights (summing to 1), nearest first. One view when only one exists or the angle matches exactly."""
    a, _ = _fold(az)
    ds = sorted(((abs(a - ang), ang, name) for name, ang in VIEW_ANGLES if name in available))
    if not ds:
        return []
    if len(ds) == 1 or ds[0][0] == 0:
        return [(ds[0][2], 1.0)]
    d1, d2 = ds[0][0], ds[1][0]
    return [(ds[0][2], d2 / (d1 + d2)), (ds[1][2], d1 / (d1 + d2))]


def apparent_fraction(size_m: float, distance_m: float, fov_deg: float = 60.0, lo: float = 0.01, hi: float = 0.8) -> float:
    """Width of a contact on the viewscreen as a fraction of the screen width: (size/distance) / (2 tan(fov/2)), clamped to [lo, hi]."""
    v = (size_m / distance_m) / (2 * math.tan(math.radians(fov_deg) / 2))
    return max(lo, min(hi, v))


def project(rel_az: float, rel_mark: float, fov_deg: float = 60.0, aspect_h_over_w: float = 0.5625) -> Tuple[float, float, bool]:
    """Forward viewscreen projection. rel_az clockwise from dead ahead (0..360), rel_mark elevation (-90..90).
    Returns (x, y, visible) with x,y in 0..1 from the top-left; visible when inside the horizontal and vertical fields of view."""
    az = rel_az if rel_az <= 180 else rel_az - 360
    t = math.tan(math.radians(fov_deg) / 2)
    vis = abs(az) < fov_deg / 2 and abs(math.tan(math.radians(rel_mark))) < t * aspect_h_over_w
    x = 0.5 + math.tan(math.radians(az)) / (2 * t)
    y = 0.5 - math.tan(math.radians(rel_mark)) / (2 * t * aspect_h_over_w)
    return (x, y, vis)


# --------------------------------------------------------------------------- contact art lookup (spec/07.8)

def norm_key(s: str) -> str:
    """Art keys, class labels and zone ids are compared in snake case: lower case, every run of characters outside a-z0-9 becomes one
    underscore, leading and trailing underscores dropped. 'Explorer Cruiser' -> 'explorer_cruiser'; 'Port_Nacelle' -> 'port_nacelle'."""
    out = re.sub(r"[^a-z0-9]+", "_", s.lower()).strip("_")
    return out


def art_chain(empire: Optional[str], cls: Optional[str], typ: Optional[str]) -> List[str]:
    """The keys tried in order for a contact: empire.class, class, empire.default, type, default."""
    e = norm_key(empire) if empire else ""
    c = norm_key(cls) if cls else ""
    t = norm_key(typ) if typ else ""
    chain: List[str] = []
    if e and c:
        chain.append(e + "." + c)
    if c:
        chain.append(c)
    if e:
        chain.append(e + ".default")
    if t:
        chain.append(t)
    chain.append("default")
    return chain


def select_art(art: Dict[str, str], empire: Optional[str], cls: Optional[str], typ: Optional[str], fallback: str = "marker") -> str:
    for k in art_chain(empire, cls, typ):
        if k in art:
            return art[k]
    return fallback


# --------------------------------------------------------------------------- the cell renderer's keyboard model (spec/06.12)

MNEMONIC_POOL = "abcdefghijklmnopqrstuvwxyz0123456789"


def assign_mnemonics(controls: List[Dict[str, Any]], reserved: Optional[List[str]] = None) -> Dict[str, Optional[str]]:
    """Mnemonic letters for the focusable controls of one screen, in focus order. controls: [{id, text, key?}].
    Explicit keys are honoured first (a later duplicate loses its key); every other control takes the first letter of its text (a-z0-9,
    case-insensitive) not yet used and not reserved, else the first free character of a-z0-9, else None."""
    used = set((reserved or []))
    out: Dict[str, Optional[str]] = {}
    for c in controls:
        k = (c.get("key") or "").lower()
        if k and k not in used and k in MNEMONIC_POOL:
            out[c["id"]] = k
            used.add(k)
    for c in controls:
        if c["id"] in out:
            continue
        pick = None
        for ch in c["text"].lower():
            if ch in MNEMONIC_POOL and ch not in used:
                pick = ch
                break
        if pick is None:
            pick = next((ch for ch in MNEMONIC_POOL if ch not in used), None)
        if pick:
            used.add(pick)
        out[c["id"]] = pick
    return out


class FocusModel:
    """Key handling of the cell renderer (6.12). Focus mode has AREAS in this order: the SCREEN MENU first, then the screen's PANELS;
    the input line is outside. The input line always works: a key is taken by the focus layer only in focus mode.

    menu: {"items": [{screen, label}] (the AVAILABLE screens only), "current": screen}; screens: {screen: [panel, ...]} where a panel is
    {id, title, kind: list|table|tabs|buttons|slider, items?}. The model returns action strings the vectors compare, and exposes
    `header` (6.12.2): the line that names the area and lists the keys valid in it."""

    PAGE = 5

    def __init__(self, menu, screens, mnemonics=None, focus_key="tab", prev_key="[", next_key="]"):
        self.items = menu["items"]
        self.screen = menu["current"]
        self.screens = screens
        self.mn = mnemonics or {}
        self.focus_key, self.prev_key, self.next_key = focus_key, prev_key, next_key
        self.mode = "input"
        self.area = "input"                 # "input" | "menu" | a panel id
        self.cursor = next((i for i, it in enumerate(self.items) if it["screen"] == self.screen), 0)
        self.pos = {}                       # per panel: row / tab / button index

    # ---- helpers
    @property
    def panels(self):
        return self.screens.get(self.screen, [])

    def _areas(self):
        return ["menu"] + [p["id"] for p in self.panels]

    def _panel(self, pid):
        return next(p for p in self.panels if p["id"] == pid)

    def _label(self):
        return self.items[self.cursor]["label"]

    @property
    def header(self):
        """The exact header templates (6.12.2)."""
        if self.mode == "input":
            return "INPUT - Tab or F2: screen menu   Shift+Tab: last panel"
        if self.area == "menu":
            return "MENU %s - Up/Down choose   Enter open   Home/End ends   Tab next area   Esc input line" % self._label()
        p = self._panel(self.area)
        k = p["kind"]
        if k in ("list", "table"):
            return "PANEL %s - Up/Down row   Enter select   Tab next area   Shift+Tab back   Esc input line" % p["title"]
        if k == "tabs":
            return "PANEL %s - Left/Right tab   Enter open   Tab next area   Shift+Tab back   Esc input line" % p["title"]
        if k == "buttons":
            return "PANEL %s - Left/Right button   Enter press   letter presses   Tab next area   Esc input line" % p["title"]
        return "PANEL %s - Left/Right adjust   Tab next area   Shift+Tab back   Esc input line" % p["title"]

    def _go(self, area):
        self.area = area
        return "area:" + area

    def _open(self, idx):
        it = self.items[idx]
        self.cursor = idx
        self.screen = it["screen"]
        self.pos = {}
        first = self.panels[0]["id"] if self.panels else "menu"
        return ["open:" + it["screen"], self._go(first)]

    # ---- keys
    def key(self, k, line_empty=True):
        if self.mode == "input":
            if k == self.focus_key and (self.focus_key != "tab" or line_empty):
                self.mode = "focus"
                return ["enter_focus", self._go("menu")]
            if k == "f2" and self.focus_key != "f2":
                self.mode = "focus"
                return ["enter_focus", self._go("menu")]
            if k == "shift_tab" and line_empty and self.panels:
                self.mode = "focus"
                return ["enter_focus", self._go(self.panels[-1]["id"])]
            return ["input:" + k]
        areas = self._areas()
        i = areas.index(self.area)
        if k in ("tab", "f2"):
            return [self._go(areas[(i + 1) % len(areas)])]
        if k == "shift_tab":
            return [self._go(areas[(i - 1) % len(areas)])]
        if k == "esc":
            self.mode, self.area = "input", "input"
            return ["leave_focus"]
        # secondary aliases, from anywhere in focus mode
        if k in (self.prev_key, self.next_key):
            n = len(self.items)
            return self._open((self.cursor + (1 if k == self.next_key else -1)) % n) if n else ["ignore"]
        if len(k) == 1 and k in "123456789":
            n = int(k)
            return self._open(n - 1) if n <= len(self.items) else ["ignore"]
        if self.area == "menu":
            n = len(self.items)
            moved = {"up": (self.cursor - 1) % n, "down": (self.cursor + 1) % n, "home": 0, "end": n - 1,
                     "pgup": max(0, self.cursor - self.PAGE), "pgdn": min(n - 1, self.cursor + self.PAGE)}
            if k in moved:
                self.cursor = moved[k]
                return ["menu:" + self.items[self.cursor]["screen"]]
            if k == "enter":
                return self._open(self.cursor)
            if len(k) == 1:
                self.mode, self.area = "input", "input"
                return ["leave_focus", "input:" + k]
            return ["ignore"]
        p = self._panel(self.area)
        kind, n = p["kind"], p.get("items", 0)
        cur = self.pos.get(p["id"], 0)
        if kind in ("list", "table") and k in ("up", "down", "home", "end", "pgup", "pgdn"):
            new = {"up": cur - 1, "down": cur + 1, "home": 0, "end": n - 1, "pgup": cur - self.PAGE, "pgdn": cur + self.PAGE}[k]
            self.pos[p["id"]] = max(0, min(n - 1, new))
            return ["move:%d" % self.pos[p["id"]]]
        if kind in ("tabs", "buttons") and k in ("left", "right", "up", "down", "home", "end"):
            new = {"left": cur - 1, "up": cur - 1, "right": cur + 1, "down": cur + 1, "home": 0, "end": n - 1}[k]
            self.pos[p["id"]] = max(0, min(n - 1, new))
            return ["tab:%d" % self.pos[p["id"]]]
        if kind == "slider" and k in ("left", "down", "-", "right", "up", "+"):
            return ["adjust:%+d" % (1 if k in ("right", "up", "+") else -1)]
        if k == "enter":
            return ["activate:%s:%d" % (p["id"], cur)] if kind != "slider" else ["ignore"]
        if k in self.mn.values():
            return ["press:" + next(b for b, v in self.mn.items() if v == k)]
        if len(k) == 1:                      # an unbound printable key: typing starts, focus ends, the key goes to the input line
            self.mode, self.area = "input", "input"
            return ["leave_focus", "input:" + k]
        return ["ignore"]                    # shift_up, alt_left, ... are never bound


# --------------------------------------------------------------------------- asset origins: https, and loopback http under the developer flag (spec/08.4)

import ipaddress
from urllib.parse import urlsplit


def _is_loopback_host(host: str, resolves_to: Optional[List[str]] = None) -> bool:
    h = host.strip("[]").lower()
    if h == "localhost":
        return True
    try:
        return ipaddress.ip_address(h).is_loopback
    except ValueError:
        pass
    if resolves_to:
        try:
            return all(ipaddress.ip_address(a).is_loopback for a in resolves_to)
        except ValueError:
            return False
    return False


def origin_decision(origin: str, game_host: str, welcome_origin: str, dev_allow_loopback_http: bool = False,
                    allowed_origins: Optional[List[str]] = None, resolves_to: Optional[List[str]] = None,
                    game_resolves_to: Optional[List[str]] = None) -> str:
    """May the client fetch packs from `origin`? Returns 'accept' or a refusal reason.

    https: the host must be the game host or an origin the player allowed. http: only under the developer flag, only when the origin's host is
    a loopback address (localhost, 127.0.0.0/8, ::1, or a name whose every address is loopback), only when the game connection's own host is
    loopback too, and only when the origin is exactly the one announced in this connection's Welcome."""
    u = urlsplit(origin)
    host = u.hostname or ""
    if origin != welcome_origin:
        return "not_the_announced_origin"
    if u.scheme == "https":
        if host.lower() == game_host.lower() or origin in (allowed_origins or []):
            return "accept"
        return "wrong_host"
    if u.scheme == "http":
        if not dev_allow_loopback_http:
            return "http_refused"
        if not _is_loopback_host(host, resolves_to):
            return "http_not_loopback"
        if not _is_loopback_host(game_host, game_resolves_to):
            return "http_game_not_loopback"
        return "accept"
    return "bad_scheme"


def redirect_ok(origin: str, location: str) -> bool:
    """A redirect is followed only when its target has the same scheme, host and port as the origin (at most two redirects: counted by the caller)."""
    a, b = urlsplit(origin), urlsplit(location)
    return (a.scheme, (a.hostname or "").lower(), a.port) == (b.scheme, (b.hostname or "").lower(), b.port)


# ----------------------------------------------------------------------------- textport geometry (spec 6.13)
# The textport is the point of a text game: screens arrange around it. `area` is (w, h) of the space available to the
# client's content (cells for `cell`, scene pixels for `gpu`), EXCLUDING the real input line. `layout` is "stacked"
# (panels above/below the text) or "side" (panels beside it). `state` is "compact", "balanced" (the default), "large" (the player's textport_default), "expanded" (the LOG toggle) or "off"
# (the screen-off toggle).
TEXTPORT_MIN = {  # fraction of the stacked height / side width the textport rectangle must reach, per state
    ("stacked", "compact"): 0.20, ("side", "compact"): 0.40,        # the theme's own compact size (needs the animated LOG toggle)
    ("stacked", "balanced"): 0.35, ("side", "balanced"): 0.50,      # the default setting
    ("stacked", "large"): 0.50, ("side", "large"): 0.65,
    ("stacked", "expanded"): 0.80, ("side", "expanded"): 0.80,      # the LOG toggle's expanded state
    ("stacked", "off"): 1.0, ("side", "off"): 1.0,
}
CELL_MIN_ROWS = {"compact": 6, "balanced": 8}   # a cell textport (stacked) never shows fewer rows than this in these states
TEXTPORT_SETTINGS = ("compact", "balanced", "large")


MAX_COLS_DEFAULT, MAX_COLS_RANGE = 80, (60, 120)    # port.max_cols: the width cap of a side-layout textport, in text columns
GLYPH_ADVANCE = 0.6                                  # monospace advance as a fraction of the font size (gpu: converts columns to px)
MONO_DEFAULT_PX = 16                                 # type.mono default, in scene px
WIDE_THRESHOLD = {"cell": 120, "gpu": 1100}          # textport_layout auto: side layout at or above this many columns / px of width


def cap_units(cls, max_cols=MAX_COLS_DEFAULT, scale=1.0, mono=MONO_DEFAULT_PX):
    """The width cap of a side-layout textport in the area's own units: cells for `cell`; for `gpu` device px, computed with the
    monospace font metrics (max_cols x 0.6 x type.mono x the scene scale), rounded up."""
    if cls == "cell":
        return max_cols
    return math.ceil(max_cols * GLYPH_ADVANCE * mono * scale - 1e-9)


def resolve_layout(setting, cls, width):
    """The textport_layout player setting (auto | left | right | stacked, default auto). auto: the side layout with the text on the
    LEFT when the width is at least WIDE_THRESHOLD (cell >= 120 columns, gpu >= 1100 px), stacked below it. left/right force the side
    layout with the text on that side (right mirrors a theme's authored left layout); stacked forces stacked."""
    if setting == "stacked":
        return {"layout": "stacked", "side": None}
    if setting in ("left", "right"):
        return {"layout": "side", "side": setting}
    if width >= WIDE_THRESHOLD[cls]:
        return {"layout": "side", "side": "left"}
    return {"layout": "stacked", "side": None}


def textport_min(area, layout, state, cls=None, cap=None):
    """Smallest legal textport extent (height if stacked, width if side), rounded UP to whole units. `cls` is the renderer class: a
    cell textport keeps at least CELL_MIN_ROWS rows in the compact (6) and balanced (8) states. In the side layout the
    compact/balanced/large width never exceeds `cap` (port.max_cols in the area's units, cap_units): the minimum is then
    min(fraction, cap); expanded is NOT capped."""
    w, h = area
    frac = TEXTPORT_MIN[(layout, state)]
    n = math.ceil(frac * (h if layout == "stacked" else w) - 1e-9)
    if cls == "cell" and layout == "stacked" and state in CELL_MIN_ROWS:
        n = max(n, CELL_MIN_ROWS[state])
    if layout == "side" and cap is not None and state in ("compact", "balanced", "large"):
        n = min(n, cap)
    return n


def textport_rect(area, layout, state, strip=1, cls=None, cap=None, side="left"):
    """Reference geometry: the smallest legal textport rect [x, y, w, h] and the rect left for panels (None when off). Expanded
    leaves a one-line `strip` for the panels when there is room for it. In the side layout the text sits on `side` (left by
    default: the widgets are a column on the right)."""
    w, h = area
    n = textport_min(area, layout, state, cls, cap)
    if state == "off":
        return {"textport": [0, 0, w, h], "panels": None}
    full = state != "expanded"
    if layout == "stacked":
        return {"textport": [0, h - n, w, n], "panels": [0, 0, w, h - n] if full else [0, 0, w, min(strip, h - n)]}
    pw = (w - n) if full else min(strip, w - n)
    if side == "left":
        return {"textport": [0, 0, n, h], "panels": [n, 0, pw, h] if full else [w - pw, 0, pw, h]}
    return {"textport": [w - n, 0, n, h], "panels": [0, 0, pw, h]}


def textport_ok(rect, area, layout, state, cls=None, cap=None):
    """True when `rect` ([x,y,w,h]) lies inside the area, is at least the stated fraction of it and, in the side layout, not wider
    than the cap (compact/balanced/large)."""
    w, h = area
    x, y, rw, rh = rect
    if x < 0 or y < 0 or x + rw > w or y + rh > h:
        return False
    need = textport_min(area, layout, state, cls, cap)
    got = rh if layout == "stacked" else rw
    if got < need:
        return False
    if layout == "side" and cap is not None and state in ("compact", "balanced", "large") and rw > cap:
        return False
    return True


# ---- the animated LOG toggle (6.13.1): durations, easing, stepwise cell tween, panel fade
GPU_TWEEN_MS = 320          # normative range 250..400
CELL_TWEEN_MS = 200         # normative range 150..250
CELL_TWEEN_STEPS = 4
CALM_TWEEN_FACTOR = 1.5     # calm mode may slow the tween (never above 2x)


def tween_plan(cls, reduced=False, calm=False, slow=False, same=False):
    """How the textport moves between two states. Reduced motion, a slow terminal (cell) or no change: instant."""
    if same or reduced or (cls == "cell" and slow):
        return {"duration_ms": 0, "steps": 1, "easing": "none"}
    if cls == "gpu":
        ms = round(GPU_TWEEN_MS * (CALM_TWEEN_FACTOR if calm else 1))
        return {"duration_ms": ms, "steps": 0, "easing": "inOutCubic"}      # steps 0 = continuous
    ms = round(CELL_TWEEN_MS * (CALM_TWEEN_FACTOR if calm else 1))
    return {"duration_ms": ms, "steps": CELL_TWEEN_STEPS, "easing": "linear"}


def ease(name, t):
    if name == "inOutCubic":
        return 4 * t * t * t if t < 0.5 else 1 - (-2 * t + 2) ** 3 / 2
    return t


def tween_rects(a, b, steps, easing="linear"):
    """The rectangles a stepwise (cell) tween passes through, whole units, ending EXACTLY on b."""
    out = []
    for i in range(1, steps + 1):
        e = ease(easing, i / steps)
        out.append(b[:] if i == steps else [int(Decimal(str(a[k] + (b[k] - a[k]) * e)).quantize(Decimal(1), rounding=ROUND_HALF_UP)) for k in range(4)])
    return out


def panels_opacity(progress, to_expanded):
    """Panels fade out while the textport grows (to expanded or off) and back in on the way back."""
    p = min(1.0, max(0.0, progress))
    return round(1 - p if to_expanded else p, 6)


class ViewState:
    """Textport view state (spec 6.13.1): LOG toggle, screen-off toggle and the player's `textport_default` setting.
    Both toggles are per SESSION and survive console switches, context pushes and theme changes; `start_collapsed`
    only sets the initial screen-off."""

    def __init__(self, start_collapsed=False, textport_default="balanced"):
        if textport_default not in TEXTPORT_SETTINGS:
            raise ValueError(textport_default)
        self.setting = textport_default
        self.expanded = False
        self.screen_off = bool(start_collapsed)
        self.data_applied = 0

    @property
    def state(self):
        return "off" if self.screen_off else ("expanded" if self.expanded else self.setting)

    def event(self, ev):
        if ev == "log_toggle":                 # while the screen is off, LOG first brings the screen back
            if self.screen_off:
                self.screen_off = False
            else:
                self.expanded = not self.expanded
        elif ev == "screen_toggle":
            self.screen_off = not self.screen_off
        elif ev == "data":                     # the data plane keeps streaming whatever the state
            self.data_applied += 1
        elif ev.startswith("setting:"):        # the player changes textport_default
            v = ev.split(":", 1)[1]
            if v not in TEXTPORT_SETTINGS:
                raise ValueError(ev)
            self.setting = v
        elif ev in ("console_switch", "context_push", "context_pop", "theme_change"):
            pass                               # state is remembered across all of these
        else:
            raise ValueError(ev)
        return self.state


# ----------------------------------------------------------------------------- theme packs (chapter 19)
THEME_LIMITS = {"file_bytes": 262144, "file_bytes_by_form": {"gpu": 262144, "cell": 65536, "combined": 327680}, "inline_bytes": 65536, "shapes": 256, "points": 512, "path_bytes": 8192, "text_chars": 256, "expr_chars": 512,
                "cell_ops": 64, "nav_items": 12, "stops": 32, "arrange_screens": 64, "arrange_slots": 32, "motions": 64}
THEME_VARS = ("sd", "mode", "hull", "core", "lock", "alert", "ship", "class", "title")   # {name} placeholders
THEME_LOCALS = ("sd", "mode", "hull", "core", "lock", "alert", "ship", "class", "title", "power")  # $t.<name> in expressions
SLOT_OF = {"viewscreen": "picture", "portrait": "picture",
           "radar": "plot", "scope": "plot", "sector-map": "plot", "schematic": "plot", "pad-diagram": "plot",
           "bar": "data", "bar-list": "data", "list": "data", "table": "data", "gauge": "data", "graph": "data", "label": "data", "contact-picker": "data",
           "button": "controls", "toggle": "controls", "slider": "controls", "joystick": "controls", "helm-controls": "controls",
           "team-assigner": "controls", "group-picker": "controls", "lights": "controls", "log": "log"}


def render_template(tpl, vars_):
    """{name} and {name|filter}; filters: %d %.Nf (printf style on numbers), upper, lower. A missing value is '-'.
    `tpl` may also be {"by": var, "map": {value: template}, "default": template}."""
    if isinstance(tpl, dict):
        key = str(vars_.get(tpl["by"], ""))
        tpl = tpl["map"].get(key, tpl.get("default", ""))

    def one(m):
        name, _, flt = m.group(1).partition("|")
        if name not in THEME_VARS:
            raise ValueError("unknown theme variable %r" % name)
        v = vars_.get(name)
        if v is None:
            return "-"
        if flt == "upper":
            return str(v).upper()
        if flt == "lower":
            return str(v).lower()
        if flt:
            mm = re.fullmatch(r"%(?:\.(\d))?([df])", flt)
            if not mm:
                raise ValueError("unknown filter %r" % flt)
            d = int(mm.group(1) or 0) if mm.group(2) == "f" else 0
            q = Decimal(1).scaleb(-d)
            return str(Decimal(str(v)).quantize(q, rounding=ROUND_HALF_UP))
        return str(v)
    return re.sub(r"\{([a-z]+(?:\|[a-z%.0-9]+)?)\}", one, tpl)


def resolve_slot(theme, screen, widget, n):
    """Where does the n-th `widget` of `screen` go? Order: arrange[screen].slots['<widget>#<n>'], then the generic
    slots['<slot>#<n>'], then slots['<slot>'] (the first of its kind only when n == 0), else None (the client flows it)."""
    key = "%s#%d" % (widget, n)
    sl = (theme.get("arrange", {}).get(screen, {}).get("slots", {}))
    if key in sl:
        return sl[key]
    cls = SLOT_OF.get(widget)
    if cls is None:
        return None
    g = theme.get("slots", {})
    if "%s#%d" % (cls, n) in g:
        return g["%s#%d" % (cls, n)]
    return g.get(cls) if n == 0 else None


def select_theme(theme_mode, player_theme, console_theme, ship_theme, suggest_theme, pack_theme, available, default="tng"):
    """6.6 precedence. `theme_mode` is `ship` (DEFAULT) or `fixed`; `player_theme` is the player's own console theme setting;
    `available` is the set of theme ids the client has or can fetch (a built-in, or an announced theme pack).
    fixed: the player's theme. ship: the first AVAILABLE of the console's theme, the ship's, the screen's suggest_theme and the
    layout pack's theme hint; else the player's theme, else `default` (tng), else `plain`. A choice that is not available is skipped."""
    def usable(t):
        return bool(t) and t in available
    if theme_mode == "ship":
        for t in (console_theme, ship_theme, suggest_theme, pack_theme):
            if usable(t):
                return t
    for t in (player_theme, default):
        if usable(t):
            return t
    return "plain"


def semver_cmp(a, b):
    """Semver 2.0 precedence (19.10): numeric major.minor.patch; a pre-release is LOWER than the release; pre-release identifiers
    compare left to right (numeric < alphanumeric, numerics numerically, alphanumerics in ASCII order, a longer set is higher);
    build metadata is not allowed by the schema and never compared. Returns -1, 0 or 1."""
    def parse(v):
        core, _, pre = v.partition("-")
        return [int(x) for x in core.split(".")], (pre.split(".") if pre else None)
    (ca, pa), (cb, pb) = parse(a), parse(b)
    if ca != cb:
        return -1 if ca < cb else 1
    if pa == pb:
        return 0
    if pa is None:
        return 1
    if pb is None:
        return -1
    for x, y in zip(pa, pb):
        if x == y:
            continue
        xn, yn = x.isdigit(), y.isdigit()
        if xn and yn:
            return -1 if int(x) < int(y) else 1
        if xn != yn:
            return -1 if xn else 1
        return -1 if x < y else 1
    return -1 if len(pa) < len(pb) else (1 if len(pa) > len(pb) else 0)


def theme_parts(doc):
    """Which render classes a theme document carries: gpu (it has a `port`) and/or cell (it has a `cell` part)."""
    return [c for c, k in (("gpu", "port"), ("cell", "cell")) if k in doc]


GPU_PART_KEYS = ("scene", "type", "density", "alert_edge", "frame", "nav", "log", "port", "status", "content", "slots", "widgets", "arrange")
CELL_PART_KEYS = ("cell",)


def split_theme(combined):
    """The combined theme file -> (gpu rendition, cell rendition). The gpu rendition lacks the `cell` part; the cell rendition
    lacks every gpu frame shape and skin. Both are themselves valid, self-contained theme packs of their class, with the same id
    and version, marked by `rendition`."""
    gpu = {k: v for k, v in combined.items() if k not in CELL_PART_KEYS}
    gpu["rendition"] = "gpu"
    cell = {k: v for k, v in combined.items() if k not in GPU_PART_KEYS}
    cell["rendition"] = "cell"
    return gpu, cell


def choose_rendition(packref, cls):
    """19.1: which file does a client of render class `cls` fetch? With `renditions` present only the matching rendition is used
    (the combined fields are ignored); a class without a rendition is not offered. Without `renditions` the combined file is
    fetched and the client extracts its part. Returns {"via", "sha256", "size", "inline", "url"} or None."""
    r = packref.get("renditions")
    if r is not None:
        e = r.get(cls)
        if e is None:
            return None
        return {"via": "rendition", "sha256": e["sha256"], "size": e["size"], "inline": e.get("inline", False), "url": e.get("url")}
    if "sha256" not in packref:
        return None
    return {"via": "combined", "sha256": packref["sha256"], "size": packref["size"], "inline": packref.get("inline", False), "url": packref.get("url")}


def choose_renditions(packref, classes):
    """A squatter peer set (gpu + cell) fetches every class it serves, each file once."""
    out, seen = {}, set()
    for c in classes:
        ch = choose_rendition(packref, c)
        if ch is not None and ch["sha256"] not in seen:
            seen.add(ch["sha256"])
            out[c] = ch
        elif ch is not None:
            out[c] = dict(ch, shared=True)
    return out


def verify_theme_file(choice, cls, got_sha256, got_size, doc):
    """After the bytes arrive: size, hash, then the content. Returns 'ok' or the failure ('size_mismatch', 'bad_hash',
    'wrong_rendition', 'missing_part'); any failure leaves the theme unavailable for this class (falls back, 19.10)."""
    if got_size != choice["size"]:
        return "size_mismatch"
    if got_sha256 != choice["sha256"]:
        return "bad_hash"
    if choice["via"] == "rendition" and doc.get("rendition") != cls:
        return "wrong_rendition"
    if cls not in theme_parts(doc):
        return "missing_part"
    return "ok"


def resolve_theme(want, packs, builtin, cls="gpu", force=False):
    """19.10. `packs` maps a theme id to {"status": ok|invalid|unavailable|refused, "version", "parts": [classes it can serve]}
    (`ok` = fetched, verified, consented); `builtin` maps the ids the client embeds to their version. A verified pack of the
    selected id overrides the embedded copy only if its version is HIGHER (semver precedence); the same or a lower version keeps
    the built-in. `force` (the developer flag dev_force_theme_download) prefers any announced pack of the id regardless of
    version. A pack without the part for this render class is not selectable. Never fails: the built-in of the same id, then plain."""
    p = packs.get(want)
    if p and p.get("status") == "ok" and cls in p.get("parts", []):
        if want in builtin and not force and semver_cmp(p["version"], builtin[want]) <= 0:
            return want, "builtin"
        return want, "pack"
    if want in builtin:
        return want, "builtin"
    return "plain", "plain"


def pal_for_alert(alert, calm=False, reduced=False, alert_ms=800):
    """19.6 palette recolour: the red set when the alert is red (yellow when the theme has it and alert is yellow),
    eased over alert_ms; calm mode is 2.5x slower; reduced motion switches instantly."""
    sets = {"red": "red", "yellow": "yellow"}
    name = sets.get(alert, "normal")
    ms = 0 if reduced else (round(alert_ms * 2.5) if calm else alert_ms)
    return {"set": name, "ease_ms": ms}


def cell_content_area(cols, rows, cell, input_rows=1, notice_rows=1):
    """The rectangle (cells) left for the screen after the theme's decoration margins, the nav column and the input
    line. The textport is then computed inside it by textport_rect(). Returns [x, y, w, h]."""
    m = cell.get("margin", {})
    nav = cell.get("nav") or {}
    navw = nav.get("width", 0) if nav.get("items") and cols >= nav.get("min_cols", 100) else 0
    x = m.get("left", 0) + navw
    y = notice_rows + m.get("top", 0)
    w = cols - x - m.get("right", 0)
    h = rows - input_rows - y - m.get("bottom", 0)
    return [x, y, w, h]


_SHAPE_NEEDS = {"rect": ("x", "y", "w", "h"), "elbow": ("corner", "x", "y", "w", "h", "ro", "ri", "bar", "side"), "polygon": ("points",),
                "polyline": ("points",), "path": ("d",), "circle": ("x", "y", "r"), "arc": ("x", "y", "r0", "r1", "a0", "a1"),
                "line": ("x1", "y1", "x2", "y2"), "text": ("x", "y", "text", "size")}


def theme_problems(t, size=0):
    """The checks a client runs AFTER schema validation (19.10): limits, palette roles, per-shape required props,
    expressions, and the 6.13.1 textport floors. Returns a list of problems; empty means the pack is usable."""
    L, out = THEME_LIMITS, []
    form = t.get("rendition", "combined")
    if size > L["file_bytes_by_form"][form]:
        out.append("file too large for a %s theme file" % form)
    if not theme_parts(t):
        out.append("neither a gpu nor a cell part")
    if t.get("rendition") == "cell" and any(k in t for k in GPU_PART_KEYS):
        out.append("cell rendition carries gpu parts")
    if t.get("rendition") == "gpu" and "cell" in t:
        out.append("gpu rendition carries the cell part")
    roles = set(t["pal"]["normal"])
    for name, ps in t["pal"].items():
        if set(ps) != roles:
            out.append("palette %s roles differ" % name)
    shapes = t.get("frame", [])
    if len(shapes) > L["shapes"]:
        out.append("too many shapes")
    seen = set()
    for sh in shapes:
        sid = sh.get("id", sh["type"])
        for k in _SHAPE_NEEDS[sh["type"]]:
            if k not in sh:
                out.append("%s: missing %s" % (sid, k))
        if sh.get("id") is not None:
            if sh["id"] in seen:
                out.append("%s: duplicate id" % sid)
            seen.add(sh["id"])
        if len(sh.get("points", [])) // 2 > L["points"]:
            out.append("%s: too many points" % sid)
        if len(sh.get("d", "")) > L["path_bytes"]:
            out.append("%s: path too long" % sid)
        for k in ("fill", "stroke"):
            v = sh.get(k)
            vs = [v] + [st[1] for st in v.get("stops", [])] if isinstance(v, dict) else [v]
            for c in vs:
                if isinstance(c, str) and c.startswith("@") and c[1:] not in roles:
                    out.append("%s: unknown palette role %s" % (sid, c))
        for pr, ex in sh.get("bind", {}).items():
            try:
                parse_expr(ex)
            except ExprError:
                out.append("%s: bad bind expression" % sid)
    if "port" in t:
        W, H = t["scene"]["w"], t["scene"]["h"]
        port = t["port"]
        mc = port.get("max_cols", MAX_COLS_DEFAULT)
        cap = cap_units("gpu", mc, 1.0, t.get("type", {}).get("mono", MONO_DEFAULT_PX))
        for key, state in (("compact", "compact"), ("rect", "balanced"), ("expanded", "expanded")):
            r = port.get(key)
            if r is None:
                out.append("port.%s missing" % key)
            elif not textport_ok(r, [W, H], "side", state, None, cap):
                out.append("port.%s below the floors or wider than the max_cols cap" % key)
        if port["compact"][2] > port["rect"][2]:
            out.append("port.compact wider than port.rect")
        sp = (t.get("stacked") or {}).get("port")
        if sp is None:
            out.append("stacked layout missing")
        else:
            for key, state in (("compact", "compact"), ("rect", "balanced"), ("expanded", "expanded")):
                if not textport_ok(sp[key], [W, H], "stacked", state):
                    out.append("stacked.port.%s below the floors" % key)
            if sp["compact"][3] > sp["rect"][3]:
                out.append("stacked.port.compact larger than stacked.port.rect")
        lg = t.get("log")
        al = t.get("alert_control")
        for nm, ctl in (("log toggle", lg), ("alert control", al)):
            if not ctl or any(k not in ctl for k in ("x", "y", "w", "h")):
                out.append("%s missing or without place" % nm)
                continue
            if ctl["w"] < 80 or ctl["h"] < 28 or ctl["x"] < 0 or ctl["y"] < 0 or ctl["x"] + ctl["w"] > W or ctl["y"] + ctl["h"] > H:
                out.append("%s not prominent (at least 80x28, inside the scene)" % nm)
            for rr in (port["expanded"], port["rect"], (t.get("stacked") or {}).get("port", {}).get("expanded", port["expanded"])):
                px, py, pw, ph = rr
                if not (ctl["x"] + ctl["w"] <= px or px + pw <= ctl["x"] or ctl["y"] + ctl["h"] <= py or py + ph <= ctl["y"]):
                    out.append("%s overlaps a textport rectangle" % nm)
                    break
        if al and al.get("role", "r") != "r":
            out.append("alert control must use role r (the alert recolour, 19.3)")
        if lg and "label" not in lg:
            out.append("log toggle without labels")
        if lg:
            for k in ("shrink", "expand"):
                if "LOG" not in lg.get("label", {}).get(k, ""):
                    out.append("log label %s must contain LOG" % k)
        if lg and al and not (lg["x"] + lg["w"] <= al["x"] or al["x"] + al["w"] <= lg["x"] or lg["y"] + lg["h"] <= al["y"] or al["y"] + al["h"] <= lg["y"]):
            out.append("log toggle and alert control overlap")
    return out


# ----------------------------------------------------------------------------- the screen menu (spec 6.14)
_REF_RE = re.compile(r"@([A-Z][a-z0-9]*(?:\.[A-Z][a-z0-9]*)+):")


def screen_needs(tree):
    """The set of packages a screen (a pack screen's JSON) reads: every `@Package:path` reference in its bindings, show_if and
    action arguments. Space.Ship.Status is always on and not listed."""
    out = set()

    def walk(x):
        if isinstance(x, str):
            out.update(_REF_RE.findall(x))
        elif isinstance(x, dict):
            for v in x.values():
                walk(v)
        elif isinstance(x, list):
            for v in x:
                walk(v)
    walk(tree)
    out.discard("Space.Ship.Status")
    return out


def _screen_state(console, sid, meta, mapping, permitted, contexts):
    m = mapping[console]
    have = set(permitted[console])
    if sid == m["own"]:
        return "own"
    if meta.get("context_only"):
        return "context" if sid in contexts else None
    if not set(meta["needs"]) <= have:
        return None
    return "alternate" if sid in m["alternates"] else "viewable"


def available_screens(console, mapping, catalogue, permitted, console_order, contexts=()):
    """The screen menu for the manned `console` (6.14): ONLY the screens available to it, nothing else (never a pack id, never a dim entry).
    Entries (screen id, state): `own` (the console's primary screen), `alternate` (18.2.1; an alternate whose packages the console may not
    subscribe to is not listed), `viewable` (any other built-in screen whose packages the console may subscribe to), `context` (a
    context-only screen while its context is active). Order: own, alternates, the rest in catalogue order.
    mapping: {console: {"own": id, "alternates": [ids]}}; catalogue: {id: {"needs": [pkgs], "context_only": bool}};
    permitted: {console: [pkgs]} (the packages each console may subscribe to, Space.Ship.Status implied)."""
    m = mapping[console]
    order = [m["own"]] + [a for a in m["alternates"] if a != m["own"]] + [i for i in catalogue if i != m["own"] and i not in m["alternates"]]
    out = []
    for sid in order:
        st = _screen_state(console, sid, catalogue[sid], mapping, permitted, contexts)
        if st is not None:
            out.append({"screen": sid, "state": st})
    return out


def screen_directory(console, mapping, catalogue, permitted, console_order, labels, contexts=()):
    """Discoverability (6.14): EVERY screen with whether the manned console can use it and, if not, which console provides it. Shown on
    request (`/cmcp screens`, the `consoles` text command), never in the menu. Returns rows {screen, label, available, hint?}."""
    avail = {e["screen"] for e in available_screens(console, mapping, catalogue, permitted, console_order, contexts)}
    rows = []
    for sid, meta in catalogue.items():
        if sid in avail:
            rows.append({"screen": sid, "label": labels[sid], "available": True})
            continue
        if meta.get("context_only"):
            rows.append({"screen": sid, "label": labels[sid], "available": False, "hint": "shown in its own room"})
            continue
        who = next((c for c, mm in mapping.items() if mm["own"] == sid and c in console_order), None) or next((c for c in console_order if set(meta["needs"]) <= set(permitted[c])), None)
        rows.append({"screen": sid, "label": labels[sid], "available": False, "hint": ("man %s to use" % who) if who else "not available"})
    return rows


def directory_lines(rows):
    """The text the directory prints: one line per screen, `  LABEL  - available` or `  LABEL  - man <console> to use`."""
    return ["  %-9s - %s" % (r["label"], "available" if r["available"] else r["hint"]) for r in rows]


class ScreenView:
    """The LOCAL view (6.14): which available screen is displayed, without changing the manned console. Selecting a screen adds
    the explicit subscriptions it needs beyond the console's implicit set (reference counted, released on switching away); the
    manned console, context and command permissions are untouched. Returns action lists the vectors compare."""

    def __init__(self):
        self.console = None
        self.own = None
        self.view = None
        self.pinned = False
        self.refs = {}

    def _acquire(self, pkgs, implicit):
        acts = []
        for p in sorted(pkgs):
            if p in implicit:
                continue
            self.refs[p] = self.refs.get(p, 0) + 1
            if self.refs[p] == 1:
                acts.append("subscribe:" + p)
        return acts

    def _release(self, pkgs, implicit):
        acts = []
        for p in sorted(pkgs):
            if p in implicit or p not in self.refs:
                continue
            self.refs[p] -= 1
            if self.refs[p] == 0:
                del self.refs[p]
                acts.append("unsubscribe:" + p)
        return acts

    def pin(self, on=True):
        """The player pins the current local view: it survives a console change while it stays available there."""
        self.pinned = bool(on)
        return ["pinned" if on else "unpinned"]

    def man(self, console, own, implicit, needs, menu=None):
        """The manned console (or context screen) changed. Every explicit subscription of the old local view is released; the
        view resets to the console's own screen UNLESS the player pinned it and it is still in the new console's menu
        (then it stays and acquires what it now needs beyond the new implicit set)."""
        acts = ["unsubscribe:" + p for p in sorted(self.refs)]
        self.refs.clear()
        self.console, self.own = console, own
        keep = self.pinned and self.view is not None and menu is not None and any(e["screen"] == self.view for e in menu)
        if keep:
            acts += self._acquire(needs.get(self.view, ()), implicit)
            acts.append("show:" + self.view)
        else:
            self.view = own
            self.pinned = False
            acts.append("show:" + own)
        return acts

    def select(self, screen, menu, implicit, needs):
        entry = next((e for e in menu if e["screen"] == screen), None)
        if entry is None:                                  # not in the menu: never selectable (it is not listed)
            return ["denied:not_listed"]
        if screen == self.view:
            return []
        acts = self._acquire(needs.get(screen, ()), implicit)           # subscribe first: no gap in the data
        acts += self._release(needs.get(self.view, ()), implicit)
        self.view = screen
        acts.append("show:" + screen)
        return acts

    def step(self, delta, menu, implicit, needs):
        """Previous/next screen of the menu (wraps)."""
        ok_ = [e["screen"] for e in menu]
        if not ok_ or self.view not in ok_:
            return []
        return self.select(ok_[(ok_.index(self.view) + delta) % len(ok_)], menu, implicit, needs)

    def nth(self, n, menu, implicit, needs):
        """Digit key n (1-9): the nth entry of the menu (only available screens are listed, so only they count)."""
        if n < 1 or n > len(menu):
            return []
        return self.select(menu[n - 1]["screen"], menu, implicit, needs)


def command_state(catalogue, console, cmd):
    """A button on a viewed screen: its command follows the MANNED console's permissions, not the viewed screen's."""
    spec = catalogue.get(cmd)
    if spec is None:
        return ("unknown_cmd", None)
    cons = spec["consoles"]
    if not cons or console in cons or "*" in cons:
        return ("enabled", None)
    first = next((c for c in cons if c != "*" and ":" not in c), None)
    return ("not_available", ("man " + first) if first else None)


# ----------------------------------------------------------------------------- cell vocabulary: elbows, corners, edges (19.8)
QUADRANT_GLYPHS = " ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█"


def elbow_grid(corner, w, h, bar, side, ro, ri):
    """A large smooth LCARS elbow in sub-cell resolution: each cell is 2x2 sub-pixels drawn with the quadrant glyphs. A cell is
    about twice as tall as wide, so radii are given in ROWS and a radius r spans r rows and 2r columns (4r sub-pixel columns,
    2r sub-pixel rows). Geometry for corner `tl` (the others mirror the sample coordinates):
    the filled area is the rectangle w x h cells with its outer corner rounded by `ro`, minus the empty rectangle that starts
    `side` columns from the left and `bar` rows from the top, whose own corner is rounded by `ri` (so the inside curves too).
    Sub-pixel (i, j) is filled when its CENTRE ((i+0.5), (j+0.5)) lies in the filled area. Returns h strings of w glyphs."""
    SW, SH = 2 * w, 2 * h                  # sub-pixel grid
    # work in sub-pixel units; x and y are isotropic after scaling x by 1 and y by 2 (a row is twice a column)
    def inside_round_rect(x, y, x0, y0, x1, y1, rx, ry):
        """is (x, y) inside the rectangle (x0,y0)-(x1,y1) whose TOP-LEFT corner is an ellipse arc of radii rx, ry?"""
        if not (x0 <= x < x1 and y0 <= y < y1):
            return False
        if rx > 0 and ry > 0 and x < x0 + rx and y < y0 + ry:
            dx, dy = (x0 + rx - x) / rx, (y0 + ry - y) / ry
            return dx * dx + dy * dy <= 1.0
        return True
    ox, oy = 4 * ro, 2 * ro               # outer radius in sub-pixels (x, y)
    ix, iy = 4 * ri, 2 * ri
    sx, sy = 2 * side, 2 * bar
    rows = []
    for cy in range(h):
        line = ""
        for cx in range(w):
            mask = 0
            for k, (dx, dy) in enumerate(((0, 0), (1, 0), (0, 1), (1, 1))):
                i, j = 2 * cx + dx, 2 * cy + dy
                # mirror the sample coordinates for the other corners
                x = (SW - 1 - i) if corner in ("tr", "br") else i
                y = (SH - 1 - j) if corner in ("bl", "br") else j
                px, py = x + 0.5, y + 0.5
                full = inside_round_rect(px, py, 0, 0, SW, SH, ox, oy)
                empty = inside_round_rect(px, py, sx, sy, SW, SH, ix, iy)
                if full and not empty:
                    mask |= 1 << k
            line += QUADRANT_GLYPHS[mask]
        rows.append(line)
    return rows


def corner_pattern(glyphs, style, corner):
    """The rows of a corner style for `corner` (tl, tr, bl, br), mirrored from the top-left pattern with the glyph mirror maps."""
    rows = glyphs["corners"][style]
    mh, mv = glyphs["mirror_h"], glyphs["mirror_v"]
    if corner in ("tr", "br"):
        rows = ["".join(mh.get(c, c) for c in reversed(r)) for r in rows]
    if corner in ("bl", "br"):
        rows = ["".join(mv.get(c, c) for c in r) for r in reversed(rows)]
    return rows


def edge_row(glyphs, style, edge, width):
    """One row of an edge style: the tile for `edge` (top/bottom) repeated and cut to `width` cells."""
    tile = glyphs["edges"][style][edge]
    return (tile * (width // len(tile) + 1))[:width]


# ----------------------------------------------------------------------------- results as data, the alert control (spec 4.3.1, 6.15)
def text_policy(spec, msg):
    """4.3.1: does the server print the verb's typed text output? `text: none` suppresses it ONLY for a read-only verb that has a
    result_doc (the result then arrives as a data document); for any other verb the field is ignored and the text (and the echo of a
    mutating verb) is kept."""
    if msg.get("text") == "none" and spec.get("result_doc") and not spec.get("mutating", True):
        return "suppressed"
    return "printed"


def result_route(spec, msg):
    """What the server sends for a successful verb: the typed text (or not), and the result document it must deliver."""
    return {"text": text_policy(spec, msg), "docs": [spec["result_doc"]] if spec.get("result_doc") else []}


ALERT_LEVELS = ("green", "yellow", "red")


def alert_choices(current):
    """The chooser the alert control opens: GREEN / YELLOW / RED with the current level marked."""
    return [{"level": lv, "current": lv == current} for lv in ALERT_LEVELS]


def alert_next(current):
    """The key shortcut opens the chooser pre-selecting the next level (green > yellow > red > green); Enter confirms, Esc cancels."""
    return ALERT_LEVELS[(ALERT_LEVELS.index(current) + 1) % 3] if current in ALERT_LEVELS else "yellow"


def alert_control(catalogue, console, current, ai=False, readonly=False):
    """6.15: the alert control's state. enabled when the manned console may send alert.set (the catalogue's consoles list), the ship is
    not on AI and the view is not read-only; otherwise it is shown dim with the hint (`man tactical`, or `ai off`)."""
    if ai:
        return {"enabled": False, "hint": "ai off", "current": current}
    if readonly:
        return {"enabled": False, "hint": None, "current": current}
    state, hint = command_state(catalogue, console, "alert.set")
    return {"enabled": state == "enabled", "hint": hint, "current": current}


def alert_command(catalogue, level):
    """The command the control sends and the typed form it echoes."""
    spec = catalogue["alert.set"]
    return {"cmd": "alert.set", "args": {"level": level}, "echo": spec["text"].replace("{level}", level)}


def menu_rows(menu, cursor, current):
    """The visible rows of the screen menu (6.14): ONLY the available screens, in order; `current` marks the displayed screen and `highlight`
    the focus cursor (only while the menu area has focus). There are no dim rows and no non-screen rows."""
    return [{"screen": e["screen"], "current": e["screen"] == current, "highlight": i == cursor} for i, e in enumerate(menu)]


# ----------------------------------------------------------------------------- pack consent policy (spec 8.8)
CONSENT_SETTINGS = ("ask", "always", "never")
CONSENT_EVENTS = ("first_use", "first_use_unsigned", "official_signed", "update_minor_same_key", "major_bump", "key_changed", "new_needs_widgets", "invalid_pack")


def consent_policy(setting, event):
    """8.8: what a client does with a pack that PASSED every check (origin pinned, hash, size, schema, limits). `setting` is pack_consent:
    always (DEFAULT: accept packs from the game's own origin automatically), ask (prompt as before), never (refuse all, keep the built-ins).
    Returns {"action": apply|prompt|refuse, "notice": bool}; `notice` = print the one line 'Accepted interface pack <id> <version> from
    <host>' (only under always, for a major bump or a changed key). An invalid pack is never offered, whatever the setting."""
    if event == "invalid_pack":
        return {"action": "refuse", "notice": False}
    if setting == "never":
        return {"action": "refuse", "notice": False}
    if setting == "always":
        return {"action": "apply", "notice": event in ("major_bump", "key_changed")}
    if event in ("official_signed", "update_minor_same_key"):
        return {"action": "apply", "notice": False}
    return {"action": "prompt", "notice": False}


def consent_notice(pack_id, version, host):
    return "Accepted interface pack %s %s from %s" % (pack_id, version, host)


# ----------------------------------------------------------------------------- the notice line (spec 6.16)
NOTICE_MIN_MS = 1200            # every notice is visible at least this long before another replaces it
NOTICE_QUEUE_MAX = 4            # notices waiting behind the visible one
NOTICE_FADE_MS = 150            # fade in/out; reduced motion: none
NOTICE_TTL = {"done": 5500, "failed": 8000, "info": 4000, "error": 8000}      # default linger after completion; `active` is sticky
NOTICE_KINDS = ("download", "accepted", "using", "warning", "error", "info")
NOTICE_STATES = ("active", "done", "failed")


def notice_ttl(rec):
    """The linger of a notice in ms, None while it is sticky (state active = a transfer in progress). An explicit ttl_ms wins (not while active)."""
    if rec.get("state", "done") == "active":
        return None
    if "ttl_ms" in rec:
        return rec["ttl_ms"]
    if rec.get("kind") in ("info", "error"):
        return NOTICE_TTL[rec["kind"]]
    return NOTICE_TTL["failed" if rec.get("state") == "failed" else "done"]


def _size(n):
    return "%d B" % n if n < 1024 else ("%.1f KiB" % (n / 1024) if n < 1048576 else "%.1f MiB" % (n / 1048576))


def notice_text(rec):
    """What the line shows: the text plus the progress when known: ` 37%` when a total is known, ` (12.0 KiB)` when only bytes are."""
    pr = rec.get("progress")
    if rec.get("state") == "active" and pr:
        if "pct" in pr:
            return "%s %d%%" % (rec["text"], pr["pct"])
        if pr.get("total"):
            return "%s %d%%" % (rec["text"], (100 * pr.get("done", 0)) // pr["total"])
        if pr.get("done"):
            return "%s (%s)" % (rec["text"], _size(pr["done"]))
    return rec["text"]


def notice_fade_ms(reduced=False):
    return 0 if reduced else NOTICE_FADE_MS


class NoticeLine:
    """A single visible line of sticky, transient status messages (6.16), as a pure state machine over timestamps.
    post(t, rec): `rec` = {id, kind, text, state (active|done failed), ttl_ms?, progress?}. A notice with an id already known is
    REPLACED IN PLACE (the visible line updates at once; a done notice replaces its own downloading notice; its linger restarts).
    A new id is shown at once if the line is empty or the visible notice has been up at least NOTICE_MIN_MS and nothing waits; otherwise it
    waits in a FIFO queue (at most NOTICE_QUEUE_MAX; when full the oldest waiting non-sticky one is dropped) and each shows for at least
    NOTICE_MIN_MS. An active (sticky) notice never expires; when a newer notice displaces it, it waits and returns when no non-sticky
    notice is visible or waiting. Linger starts when a notice becomes visible (or is updated while visible). Errors also go to `log`."""

    def __init__(self):
        self.recs = {}
        self.visible = None
        self.shown_at = 0
        self.ttl_start = {}
        self.pending = []
        self.log = []

    def _sticky(self, i):
        return notice_ttl(self.recs[i]) is None

    def _expiry(self, i):
        ttl = notice_ttl(self.recs[i])
        return None if ttl is None or self.ttl_start.get(i) is None else self.ttl_start[i] + ttl

    def _show(self, i, now):
        self.visible, self.shown_at, self.ttl_start[i] = i, now, now

    def _settle(self, now):
        v = self.visible
        if v is not None and self._expiry(v) is not None and self._expiry(v) <= now:
            del self.recs[v]
            self.visible = None
        nonsticky = [i for i in self.pending if not self._sticky(i)]
        if self.visible is None:
            pick = nonsticky[0] if nonsticky else (self.pending[0] if self.pending else None)
            if pick is not None:
                self.pending.remove(pick)
                self._show(pick, now)
        elif nonsticky and now - self.shown_at >= NOTICE_MIN_MS:
            old = self.visible
            pick = nonsticky[0]
            self.pending.remove(pick)
            if self._sticky(old):
                self.pending.append(old)
            else:
                del self.recs[old]
            self._show(pick, now)

    def _next_time(self, after, upto):
        cands = []
        v = self.visible
        if v is not None and self._expiry(v) is not None:
            cands.append(self._expiry(v))
        if v is not None and any(not self._sticky(i) for i in self.pending):
            cands.append(self.shown_at + NOTICE_MIN_MS)
        cands = [c for c in cands if after < c <= upto]
        return min(cands) if cands else None

    def advance(self, t):
        cur = getattr(self, "_t", 0)
        while True:
            nt = self._next_time(cur, t)
            if nt is None:
                break
            self._settle(nt)
            cur = nt
        self._t = t
        self._settle(t)

    def post(self, t, rec):
        self.advance(t)
        i = rec["id"]
        if rec.get("kind") == "error" or rec.get("state") == "failed":
            self.log.append(notice_text(rec))
        if i in self.recs:
            self.recs[i] = dict(rec)
            if i == self.visible:
                self.ttl_start[i] = t
            return
        self.recs[i] = dict(rec)
        if self.visible is None:
            self._show(i, t)
        elif t - self.shown_at >= NOTICE_MIN_MS and not self.pending:
            old = self.visible
            if self._sticky(old):
                self.pending.append(old)
            else:
                del self.recs[old]
            self._show(i, t)
        else:
            self.pending.append(i)
            while len(self.pending) > NOTICE_QUEUE_MAX:
                drop = next((j for j in self.pending if not self._sticky(j)), self.pending[0])
                self.pending.remove(drop)
                del self.recs[drop]

    def text_at(self, t):
        self.advance(t)
        return notice_text(self.recs[self.visible]) if self.visible is not None else None


def notice_run(events, samples):
    """Replay `events` [{t, post: rec}] and read the visible text at each sample time. Returns ({t: text|None}, log)."""
    nl = NoticeLine()
    seq = sorted([(e["t"], 0, e) for e in events] + [(t, 1, None) for t in samples], key=lambda x: (x[0], x[1]))
    out = {}
    for t, kind, e in seq:
        if kind == 0:
            nl.post(t, e["post"])
        else:
            out[t] = nl.text_at(t)
    return out, nl.log


# ----------------------------------------------------------------------------- the alert recolour (spec 19.3, 6.17)
RECOLOUR_MODES = ("full", "edge", "off")
EDGE_ROLES = ("r", "x")          # edge mode: the alert pill/segment (role r) and the title accent (role x) take the alert colours
YELLOW_EDGE_DEFAULT = "#ffcc33"


def effective_recolour(player, theme_field="full"):
    """The player setting `alert_recolour` = theme (DEFAULT: use the theme's field) | full | edge | off, in both render classes."""
    return theme_field if player in (None, "theme") else player


def alert_palette(normal, red, mode, alert, yellow=None):
    """The palette in effect for an alert level. green: normal. off: normal always. red + full: the whole red set. red + edge: normal with
    ONLY the EDGE_ROLES swapped to the red set. yellow: EDGE style in every theme (even when the mode is full), taking the theme's yellow
    set if it has one, else the red set, for the EDGE_ROLES only. The frame edge (gpu `alert_edge`, the textport frame, the cell port
    border) is drawn in the alert colour whenever the mode is not off and the alert is not green (alert_edge_colour)."""
    if alert not in ("red", "yellow") or mode == "off":
        return dict(normal)
    if alert == "red" and mode == "full":
        return dict(red)
    src = (yellow or red) if alert == "yellow" else red
    out = dict(normal)
    for r_ in EDGE_ROLES:
        out[r_] = src[r_]
    return out


def alert_edge_colour(theme_edge, mode, alert, yellow=None):
    """The colour of the alert edge, or None when it is not drawn."""
    if mode == "off" or alert not in ("red", "yellow"):
        return None
    if alert == "yellow":
        return (yellow or {}).get("r", YELLOW_EDGE_DEFAULT)
    return theme_edge


PULSE_DEFAULT = {"enabled": True, "period_ms": 1000, "depth": 0.35, "yellow": "gentle"}
PULSE_RANGE = {"period_ms": (400, 4000), "depth": (0.1, 0.8)}
PULSE_ROLES = EDGE_ROLES            # the roles that pulse (r, x) plus the alert edge/frame and the alert pill (always role r); in BOTH full and edge mode
CELL_PULSE_MIN_MS = 1000            # a terminal repaints coarsely: the cell cadence is never faster than one cycle per second
PULSE_CONTRAST_FLOOR = 3.0          # the dim phase of a pulsing colour keeps at least this contrast ratio against the background


def _hex(c):
    c = c.lstrip("#")
    return tuple(int(c[i:i + 2], 16) for i in (0, 2, 4))


def _lum(c):
    def ch(v):
        v /= 255.0
        return v / 12.92 if v <= 0.03928 else ((v + 0.055) / 1.055) ** 2.4
    r, g, b = _hex(c)
    return 0.2126 * ch(r) + 0.7152 * ch(g) + 0.0722 * ch(b)


def contrast(c1, c2):
    a, b = sorted((_lum(c1), _lum(c2)), reverse=True)
    return (a + 0.05) / (b + 0.05)


def pulse_enabled(player, theme_pulse):
    """The player setting `alert_pulse` = theme (DEFAULT) | on | off. off: steady. on: pulse even if the theme turned it off (with the
    theme's tuning, else the defaults). theme: the theme's own `alert_pulse.enabled` (default true: a red alert pulses by default)."""
    tp = dict(PULSE_DEFAULT, **(theme_pulse or {}))
    if player == "off":
        return False
    if player == "on":
        return True
    return bool(tp["enabled"])


def alert_pulse(alert, t_ms, cls, theme_pulse=None, player=None, calm=False, reduced=False, mode="full"):
    """The deterministic red/yellow-alert pulse. `t_ms` is the time since the CURRENT alert level started (it restarts at every level change).
    Returns {active, level, phase, period_ms}: `level` 1.0 is the full alert colour, lower values are dimmer (see pulse_colour); the pulse
    drives the alert pill, the alert edge/frame and the roles r and x (PULSE_ROLES), identically in `full` and `edge` recolour mode.
      period P = theme period_ms (default 1000, 400-4000); yellow x2 (slower); calm mode x2; cell: P = max(P, 1000)
      depth  D = theme depth (default 0.35, 0.1-0.8); yellow x0.5 (gentler; theme.yellow = off: no yellow pulse)
      gpu:  level = 1 - D * (1 - cos(2 pi t / P)) / 2          (smooth; level 1 at t = 0, minimum 1 - D at P/2)
      cell: phase = on while (t mod P) < P/2, then dim; level = 1 on, 1 - D dim   (a timed toggle: 500 ms on, 500 ms dim at P = 1 s)
    Not active (level 1, steady) when: the alert is green, the recolour mode is off, the pulse is disabled, or REDUCED MOTION is on."""
    tp = dict(PULSE_DEFAULT, **(theme_pulse or {}))
    steady = {"active": False, "level": 1.0, "phase": "on", "period_ms": None}
    if alert not in ("red", "yellow") or mode == "off" or reduced or not pulse_enabled(player, theme_pulse):
        return steady
    if alert == "yellow" and tp["yellow"] == "off":
        return steady
    P = tp["period_ms"] * (2 if alert == "yellow" else 1) * (2 if calm else 1)
    D = tp["depth"] * (0.5 if alert == "yellow" else 1.0)
    if cls == "cell":
        P = max(P, CELL_PULSE_MIN_MS * (2 if calm else 1) * (2 if alert == "yellow" else 1))
        on = (t_ms % P) < P / 2
        return {"active": True, "level": 1.0 if on else round(1 - D, 4), "phase": "on" if on else "dim", "period_ms": P}
    lv = 1 - D * (1 - math.cos(2 * math.pi * (t_ms % P) / P)) / 2
    return {"active": True, "level": round(lv, 4), "phase": "on" if lv >= 1 - D / 2 else "dim", "period_ms": P}


def pulse_colour(alert_hex, bg_hex, level):
    """The colour of a pulsing element at `level`: a blend from the background (level 0) to the alert colour (level 1), RAISED if needed until
    its contrast against the background is at least PULSE_CONTRAST_FLOOR (3:1), so the dim phase never hides text drawn in that colour."""
    def mix(lv):
        a, b = _hex(alert_hex), _hex(bg_hex)
        return "#%02x%02x%02x" % tuple(int(Decimal(str(b[i] + (a[i] - b[i]) * lv)).quantize(Decimal(1), rounding=ROUND_HALF_UP)) for i in range(3))
    lv = level
    while lv < 1.0 and contrast(mix(lv), bg_hex) < PULSE_CONTRAST_FLOOR:
        lv = round(lv + 0.01, 4)
    return mix(min(lv, 1.0))


def alert_plan(alert, mode, calm=False, reduced=False, alert_ms=800, pulse=True):
    """How the recolour is applied: the palette SET and the ROLES that change, the easing time (alert_ms; calm x2.5; reduced motion: instant),
    and whether the pulse runs (red or yellow, recolour not off, not reduced motion, pulse not disabled)."""
    base = pal_for_alert(alert, calm, reduced, alert_ms)
    if mode == "off" or alert not in ("red", "yellow"):
        return {"set": "normal", "roles": [], "ease_ms": base["ease_ms"], "pulse": False}
    run = bool(pulse) and not reduced
    if alert == "red" and mode == "full":
        return {"set": "red", "roles": "all", "ease_ms": base["ease_ms"], "pulse": run}
    return {"set": "yellow" if alert == "yellow" else "red", "roles": list(EDGE_ROLES), "ease_ms": base["ease_ms"], "pulse": run}


# ----------------------------------------------------------------------------- ship-wide alert ambience (spec 6.17, 19.3)
AMBIENT_DEFAULT = {"enabled": True, "strength": 0.3, "scope": "frame"}      # scope: frame | frame+hue | off


def ambient_enabled(player, theme_ambient):
    """Player setting `alert_ambient` = theme (DEFAULT) | on | off. on: show it even if the theme turned it off (the theme's strength and
    scope, scope `frame` if the theme says off)."""
    ta = dict(AMBIENT_DEFAULT, **(theme_ambient or {}))
    if player == "off":
        return False
    if player == "on":
        return True
    return bool(ta["enabled"]) and ta["scope"] != "off"


def ambient_look(alert, theme_ambient=None, player=None, recolour_mode="edge", theme_edge="#ff2a2a", yellow=None, level=1.0):
    """What a ship in yellow or red alert shows on EVERY screen aboard, not only console screens: the room, dock and away context screens and
    the textport frame. Returns {edge, roles, hue}: `edge` the alert colour of the frame (the same colour alert_edge_colour gives, always as
    in `edge` mode, whatever alert_recolour says), `roles` the roles r and x taking the alert colours (EDGE_ROLES: the alert pill and the
    title accent), `hue` a tint of the frame background toward the edge colour, {colour, amount}, only for scope `frame+hue` and not where
    alert_recolour `full` already recoloured a red alert. Yellow is half strength. `level` is the pulse level (1 = full), so the hue breathes
    with alert_pulse. Green, or ambient off: nothing."""
    none = {"edge": None, "roles": [], "hue": None}
    if alert not in ("red", "yellow") or not ambient_enabled(player, theme_ambient):
        return none
    ta = dict(AMBIENT_DEFAULT, **(theme_ambient or {}))
    edge = alert_edge_colour(theme_edge, "edge", alert, yellow)
    hue = None
    scope = ta["scope"] if ta["scope"] != "off" else "frame"
    if scope == "frame+hue" and not (recolour_mode == "full" and alert == "red"):
        amount = round(ta["strength"] * (0.5 if alert == "yellow" else 1.0) * level, 4)
        hue = {"colour": edge, "amount": amount}
    return {"edge": edge, "roles": list(EDGE_ROLES), "hue": hue}


def tint(bg_hex, colour_hex, amount):
    """The frame background tinted toward the alert colour: lerp(bg, colour, amount), rounded half up per channel."""
    a, b = _hex(bg_hex), _hex(colour_hex)
    return "#%02x%02x%02x" % tuple(int(Decimal(str(a[i] + (b[i] - a[i]) * amount)).quantize(Decimal(1), rounding=ROUND_HALF_UP)) for i in range(3))


# ----------------------------------------------------------------------------- hit shake (spec 6.18)
SHAKE_DEFAULT = {"enabled": True, "scale": 1.0}
SHAKE_SCALE_RANGE = (0.25, 2.0)
SHAKE_AMP_PX = 12.0            # scene px at strength 1, shield hit, scale 1
SHAKE_HULL_FACTOR = 1.8        # a hull hit shakes harder
SHAKE_MIN_STRENGTH = 0.4       # floor on the strength of ANY hit on self: live shield hits often arrive with strength 0, which would not shake at all
SHAKE_AMP_MAX_PX = 36.0
SHAKE_MS = (150, 500)
SHAKE_HZ = 18.0
SHAKE_CALM_AMP = 0.5
SHAKE_COOLDOWN_MS = 300        # rapid-fire hits: a new shake starts at most this often ...
SHAKE_OVERRIDE_DELTA = 0.25    # ... unless it is this much STRONGER than the one before (then after SHAKE_OVERRIDE_MIN_MS)
SHAKE_OVERRIDE_MIN_MS = 100
SHAKE_MAX_PER_S = 3            # and never more than this many starts in any 1000 ms
SHAKE_BIAS = {"port": (1, 0), "starboard": (-1, 0), "fore": (0, 1), "aft": (0, -1), "dorsal": (0, 1), "ventral": (0, -1)}   # screen shove (x right, y down)
CELL_SHAKE_STEP_MS = 100


def hit_strength(data, hull_max=None):
    """The normalised strength 0..1 of a `hit` event: data.strength, else damage / (10% of the hull maximum, or 1000 if unknown), else 0.5."""
    if "strength" in data:
        return min(1.0, max(0.0, float(data["strength"])))
    if "damage" in data:
        ref_ = 0.1 * hull_max if hull_max else 1000.0
        return round(min(1.0, max(0.0, float(data["damage"]) / ref_)), 4)
    return 0.5


def shake_strength(data, hull_max=None):
    """The strength the shake USES: max(hit_strength, SHAKE_MIN_STRENGTH). A shield hit with strength 0 (or missing and no damage that raises it)
    and any hull hit shake at least as a 0.4 hit: gpu amp >= 12 x 0.4 = 4.8 px (shield) / 8.64 px (hull), duration >= 150 + 350 x 0.4 x 0.8
    = 262 ms (shield) / 290 ms (hull); cell steps = 2 + round(2 x 0.4) = 3 (+1 hull = 4), so never fewer than 2."""
    return max(hit_strength(data, hull_max), SHAKE_MIN_STRENGTH)


def hit_layer(data):
    return "shield" if data.get("shield") else "hull"


def shake_enabled(player, theme_shake):
    """Player setting `hit_shake` = theme (DEFAULT) | on | off. on: shake even if the theme turned it off (its scale, or 1)."""
    ts = dict(SHAKE_DEFAULT, **(theme_shake or {}))
    if player == "off":
        return False
    if player == "on":
        return True
    return bool(ts["enabled"])


def shake_params(strength, layer, scale=1.0, calm=False):
    """Amplitude (scene px) and duration (ms) of a gpu shake for the EFFECTIVE strength (shake_strength: at least SHAKE_MIN_STRENGTH). amp = SHAKE_AMP_PX x strength x (1.8 hull | 1 shield) x scale, x0.5 in calm mode,
    capped at SHAKE_AMP_MAX_PX; duration = 150 + 350 x strength x (1 hull | 0.8 shield), kept within 150..500 ms."""
    amp = SHAKE_AMP_PX * strength * (SHAKE_HULL_FACTOR if layer == "hull" else 1.0) * scale * (SHAKE_CALM_AMP if calm else 1.0)
    dur = SHAKE_MS[0] + (SHAKE_MS[1] - SHAKE_MS[0]) * strength * (1.0 if layer == "hull" else 0.8)
    return {"amp": round(min(amp, SHAKE_AMP_MAX_PX), 2), "dur_ms": int(round(min(max(dur, SHAKE_MS[0]), SHAKE_MS[1])))}


def shake_offset(t_ms, strength, layer, facing, scale=1.0, calm=False, reduced=False):
    """The gpu shake offset [dx, dy] in scene px at `t_ms` after the hit (x right, y down), deterministic.
      env = (1 - t/T)^2 for 0 <= t < T else 0,  phi = 2 pi * 18 Hz * t
      offset = A * env * ( b * cos(phi) + 0.35 * perp(b) * sin(1.7 phi) ),  b = the unit shove for the FACING (port: +x, starboard: -x,
      fore/dorsal: +y, aft/ventral: -y), perp(b) = (-by, bx);  A, T from shake_params. Rounded to 0.1 px. Reduced motion: [0, 0]."""
    if reduced:
        return [0.0, 0.0]
    p = shake_params(strength, layer, scale, calm)
    T = p["dur_ms"]
    if not 0 <= t_ms < T:
        return [0.0, 0.0]
    env = (1 - t_ms / T) ** 2
    phi = 2 * math.pi * SHAKE_HZ * t_ms / 1000.0
    bx, by = SHAKE_BIAS.get(facing, (0, 1))
    px, py = -by, bx
    f1, f2 = math.cos(phi), 0.35 * math.sin(1.7 * phi)
    out = [p["amp"] * env * (bx * f1 + px * f2), p["amp"] * env * (by * f1 + py * f2)]
    return [round(v + 0.0, 1) + 0.0 for v in out]


def cell_shake(strength, layer, facing, calm=False, reduced=False):
    """The cell shake: the frame and widgets (never the textport or the input line) jitter by ONE cell along the hit's axis for
    steps = 2 + round(2 x strength) (+1 for a hull hit), kept within 2..4 (calm: 2), each step CELL_SHAKE_STEP_MS long, alternating
    +b, -b, +b, -b, then rest. b is (+-1, 0) for port/starboard, (0, +-1) for the others (the same shove as the gpu bias).
    Returns the list of [dx, dy] steps (empty under reduced motion)."""
    if reduced:
        return []
    n = 2 if calm else max(2, min(4, 2 + int(Decimal(str(2 * strength)).quantize(Decimal(1), rounding=ROUND_HALF_UP)) + (1 if layer == "hull" else 0)))
    bx, by = SHAKE_BIAS.get(facing, (0, 1))
    return [[bx * (1 if i % 2 == 0 else -1), by * (1 if i % 2 == 0 else -1)] for i in range(n)]


def shake_schedule(hits):
    """Which hits start a shake (rapid-fire limiter). hits: [{t, strength}] in time order. A hit starts a shake if at least SHAKE_COOLDOWN_MS
    passed since the last STARTED one, or if it is at least SHAKE_OVERRIDE_DELTA stronger than that one and at least SHAKE_OVERRIDE_MIN_MS
    later; in either case at most SHAKE_MAX_PER_S starts in any 1000 ms. Returns the indices of the hits that start a shake."""
    started, last = [], None
    for i, h in enumerate(hits):
        recent = [hits[j]["t"] for j in started if h["t"] - hits[j]["t"] < 1000]
        if len(recent) >= SHAKE_MAX_PER_S:
            continue
        if last is None:
            ok_ = True
        else:
            dt = h["t"] - hits[last]["t"]
            ok_ = dt >= SHAKE_COOLDOWN_MS or (h["strength"] >= hits[last]["strength"] + SHAKE_OVERRIDE_DELTA and dt >= SHAKE_OVERRIDE_MIN_MS)
        if ok_:
            started.append(i)
            last = i
    return started


# ----------------------------------------------------------------------------- Cobra.Context.Close (spec 3.3.4)
CLOSE_SENDS = {"user_close_control": "user", "user_close_key": "user", "client_window_closed": "client"}
CLOSE_NEVER = ("menu_switch", "replaced_by_higher_priority", "server_pop", "server_set", "server_clear", "ttl_expiry", "disconnect", "ship_hop", "screen_off", "notice_dismissed", "local_view_switch")
CLOSE_TIMEOUT_MS = 5000
CLOSE_MAX_PER_S = 2


def close_sends(event):
    """3.3.4: WHEN the client sends Cobra.Context.Close. Only when the player (or the client's own window) CLOSES the screen they are on:
    the close control (the X), the close key (cell F6, rebindable, or /cmcp close) or the window being closed. Never for a screen merely
    replaced (a menu switch, a higher-priority context), a context the GAME popped, set or cleared, a ttl expiry, a disconnect or ship hop,
    screen off (F4, local only) or a dismissed notice. Returns {send, reason?}."""
    if event in CLOSE_SENDS:
        return {"send": True, "reason": CLOSE_SENDS[event]}
    if event in CLOSE_NEVER:
        return {"send": False}
    raise ValueError(event)


def close_policy(ctx, refuse=None, stale=False):
    """The REFERENCE server behaviour (the game decides and MAY refuse). `ctx` = {key, kind, readonly?}. Returns {reply, actions}:
      console (held by the player): unman it and pop the console context        -> ok, [unman, pop]
      console, readonly view (held by someone else / AI): just dismiss the view -> ok, [pop]
      room:* (a special room, and the generic room:shiproom): hide it for this visit and do not re-push it until the player re-enters
        (the shiproom: until the next ordinary room)                            -> ok, [pop, suppress:reenter]
      dock:*: hide for this docking, re-pushed at the next dock                 -> ok, [pop, suppress:next_dock]
      away:*: leave the screen, stay on the team; re-pushed at the next event   -> ok, [pop, suppress:next_event]
      event:*: dismiss                                                          -> ok, [pop]
    The game may refuse (`refuse` = a hint): not_permitted with the hint, the context stays. A stale/unknown context: not_found."""
    if stale:
        return {"reply": {"ok": False, "err": "not_found"}, "actions": []}
    if refuse:
        return {"reply": {"ok": False, "err": "not_permitted", "hint": refuse}, "actions": []}
    k, kind = ctx["key"], ctx["kind"]
    if kind == "console":
        acts = ["pop"] if ctx.get("readonly") else ["unman", "pop"]
    elif kind == "room":
        acts = ["pop", "suppress:reenter"]
    elif kind == "dock":
        acts = ["pop", "suppress:next_dock"]
    elif kind == "away":
        acts = ["pop", "suppress:next_event"]
    else:
        acts = ["pop"]
    return {"reply": {"ok": True}, "actions": acts}


class CloseTracker:
    """The client side of a close request (3.3.4). The client does NOT hide the screen itself: it sends the request and waits for the game's
    context update. ok reply -> wait for the update (the pop / Cobra.Console null) which removes the context; ok:false -> the context stays
    and an error notice shows the hint (6.16); no reply within CLOSE_TIMEOUT_MS -> treated as refused ('no answer'); not_found -> ignored
    quietly (the context was already gone). At most CLOSE_MAX_PER_S requests per second."""

    def __init__(self):
        self.sent = []
        self.pending = {}

    def request(self, t, key, ctx, req_id):
        recent = [x for x in self.sent if t - x < 1000]
        if len(recent) >= CLOSE_MAX_PER_S:
            return ["rate_limited"]
        self.sent.append(t)
        self.pending[req_id] = (key, ctx, t)
        return ["send:%d:%s:%d" % (req_id, key, ctx)]

    def reply(self, t, req_id, ok, err=None, hint=None):
        if req_id not in self.pending:
            return []
        key, ctx, t0 = self.pending.pop(req_id)
        if ok:
            return ["await_update:" + key]
        if err == "not_found":
            return ["ignore"]
        return ["keep:" + key, "notice:error:%s" % (hint or "The game would not close this screen")]

    def tick(self, t):
        out = []
        for rid, (key, ctx, t0) in sorted(self.pending.items()):
            if t - t0 >= CLOSE_TIMEOUT_MS:
                del self.pending[rid]
                out += ["keep:" + key, "notice:error:no answer"]
        return out
