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


# --------------------------------------------------------------------------- client model: ships, consoles, epochs (spec/03, spec/16)

class ClientModel:
    """What a conforming client does with Cobra.Console and data packages across ship changes.

    Returns action names; the tests compare them with hand-written expectations.
    """

    def __init__(self) -> None:
        self.ship: Optional[str] = None
        self.epoch = 0
        self.rev = 0
        self.console: Optional[str] = None
        self.readonly = False
        self.commands: Optional[List[str]] = None
        self.implicit: List[str] = []
        self.tr = SeqTracker()
        self.screen: Optional[str] = None
        self.ai = False

    def can_send(self, cmd: str) -> bool:
        if self.readonly or self.console is None:
            return False
        return self.commands is None or cmd in self.commands

    def _reset_state(self) -> None:
        self.tr = SeqTracker()

    def on(self, pkg: str, p: Dict[str, Any]) -> List[str]:
        if pkg == "Cobra.Console":
            if p["rev"] <= self.rev:
                return ["ignore_old_console"]
            self.rev = p["rev"]
            acts: List[str] = []
            sh = p["ship"]
            if sh["id"] != self.ship or sh["epoch"] != self.epoch:
                self._reset_state()
                acts.append("reset_ship")
                self.ship, self.epoch = sh["id"], sh["epoch"]
            new = [s["pkg"] for s in p.get("subscribe", [])]
            for old in self.implicit:
                if old not in new:
                    self.tr.state.pop(old, None)
                    self.tr.last.pop(old, None)
                    self.tr.desync.pop(old, None)
                    acts.append("drop_state:" + old)
            self.implicit = new
            self.ai = bool(sh.get("ai"))
            self.console = p["console"]["id"] if p["console"] else None
            self.readonly = bool(p.get("readonly")) or self.ai
            self.commands = p.get("commands")
            self.screen = p.get("screen")
            acts.append("show:" + (self.screen or "none") if self.console or self.readonly else "show:none")
            if sh.get("pack"):
                acts.append("need_pack:" + sh["pack"]["id"])
            return acts
        if pkg.startswith("Space."):
            if p.get("ship") != self.ship or p.get("epoch") != self.epoch:
                return ["drop_stale"]
            if pkg not in self.implicit and pkg != "Space.Ship.Status":
                return ["drop_unsubscribed"]
            return self.tr.step(pkg, p)
        return []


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


def select_era(player_era: Optional[str], use_ship_theme: bool, ship_theme: Optional[str], theme_to_era: Dict[str, str], default: str) -> str:
    """The player's explicit era wins; otherwise, when 'use the ship's theme' is on, the ship's theme maps to an era; otherwise the default."""
    if player_era:
        return player_era
    if use_ship_theme and ship_theme and ship_theme in theme_to_era:
        return theme_to_era[ship_theme]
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
