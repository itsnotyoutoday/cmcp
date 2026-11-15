#!/usr/bin/env python3
"""Procedurally generate the cmcp-core-sounds pack (CC0-1.0), revision 2.

Design language: clean, soft, musical sine / triangle / FM-bell electronics with
gentle attacks, smooth glides, long decays, synthesised-IR reverb and a light
chorus.  No downloaded or third-party material: everything is computed here.
Deterministic: each sound seeds its own RNG from crc32(id).

Usage:  python3 gen_sounds.py     (writes ../sounds/*.wav, *.ogg, manifest.json)
Needs numpy; ogg files are produced only if ffmpeg is on PATH.
"""
import json, os, shutil, subprocess, sys, wave, zlib
import numpy as np

SR = 44100
TAU = 2 * np.pi
HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.normpath(os.path.join(HERE, "..", "sounds"))


# ------------------------------------------------------------------ basics
def T(d):
    return np.arange(int(round(d * SR))) / SR


def phase(f):
    return TAU * (np.cumsum(f) - f) / SR  # starts at 0


def loop_phase(f):
    """Phase that lands on a whole number of cycles at the loop point."""
    n = len(f)
    p = phase(f)
    end = p[-1] + TAU * f[-1] / SR
    return p - (end - TAU * round(end / TAU)) * np.arange(n) / n


def harm(p, w):
    return sum(a * np.sin((k + 1) * p) for k, a in enumerate(w) if a)


def sm(x):
    x = np.clip(x, 0, 1)
    return x * x * (3 - 2 * x)


def att(t, a, start=0.0):
    return 0.5 - 0.5 * np.cos(np.pi * np.clip((t - start) / a, 0, 1))


def dec(t, tau, start=0.0):
    return np.where(t >= start, np.exp(-np.maximum(t - start, 0) / tau), 0.0)


def expsw(t, f0, f1, d):
    return f0 * (f1 / f0) ** (np.clip(t, 0, d) / d)


def band(x, lo=None, hi=None, w=0.2):
    X = np.fft.rfft(x)
    fr = np.fft.rfftfreq(len(x), 1 / SR)
    m = np.ones_like(fr)
    if lo:
        m *= np.clip((fr - lo * (1 - w)) / (lo * 2 * w), 0, 1)
    if hi:
        m *= np.clip((hi * (1 + w) - fr) / (hi * 2 * w), 0, 1)
    return np.fft.irfft(X * m, len(x))


def white(n, rng, lo=None, hi=None):
    x = band(rng.standard_normal(n), lo, hi)
    return x / (np.std(x) + 1e-12)


def pink(n, rng, lo=30, hi=2000):
    X = np.fft.rfft(rng.standard_normal(n))
    fr = np.fft.rfftfreq(n, 1 / SR)
    X *= 1 / np.sqrt(np.maximum(fr, 20))
    x = band(np.fft.irfft(X, n), lo, hi)
    return x / (np.std(x) + 1e-12)


def swept_noise(n, rng, fc, ratio=1.4, K=14):
    """Band-limited noise whose centre frequency follows contour fc (Hz array)."""
    lo, hi = max(fc.min(), 40), max(fc.max(), 60)
    grid = np.geomspace(lo, hi, K) if hi > lo * 1.01 else np.array([lo])
    step = np.log(grid[1] / grid[0]) if len(grid) > 1 else 1.0
    out = np.zeros(n)
    lf = np.log(np.maximum(fc, 1))
    for g in grid:
        w = np.exp(-((lf - np.log(g)) / (step * 0.9)) ** 2)
        if w.max() < 1e-3:
            continue
        out += white(n, rng, g / ratio, g * ratio) * w
    return out / (np.std(out) + 1e-12) * 1.0


def place(buf, start, sig, wrap=False):
    i = int(round(start * SR))
    n = len(buf)
    if wrap:
        idx = (i + np.arange(len(sig))) % n
        np.add.at(buf, idx, sig)
    else:
        m = max(0, min(len(sig), n - i))
        if m > 0:
            buf[i:i + m] += sig[:m]


def bell(dur, f, tau, ratio=2.0, index=1.5, itau=0.12, a=0.004, harm_w=None):
    """FM bell: carrier phase glide allowed (f scalar or array)."""
    t = T(dur)
    fr = np.full_like(t, f) if np.isscalar(f) else f
    p = phase(fr)
    m = index * np.exp(-t / itau) * np.sin(ratio * p)
    s = np.sin(p + m)
    if harm_w:
        s = s + harm_w * np.sin(2 * p + m)
    return s * att(t, a) * np.exp(-t / tau) * np.clip((dur - t) / 0.02, 0, 1)


def tone(dur, f, tau=None, a=0.01, harmonics=(1,), rel=0.03):
    t = T(dur)
    fr = np.full_like(t, f) if np.isscalar(f) else f
    s = harm(phase(fr), harmonics)
    e = att(t, a) * (np.exp(-t / tau) if tau else 1.0) * np.clip((dur - t) / rel, 0, 1)
    return s * e


def chirp_f(t, f0, f1, tc=0.02):
    """Fast pitch glide from f0 into f1."""
    return f1 + (f0 - f1) * np.exp(-t / tc)


def thump(t, start, f0, f1, tau, glide=0.25, amp=1.0):
    tt = np.maximum(t - start, 0)
    s = np.sin(phase(expsw(tt, f0, f1, glide))) * np.exp(-tt / tau) * att(tt, 0.003)
    return np.where(t >= start, s, 0) * amp


def tsss(t, rng, start, dur, amp=1.0, lo=3000, hi=11000):
    x = white(len(t), rng, lo, hi)
    u = np.clip((t - start) / dur, 0, 1)
    e = np.where((t >= start) & (t < start + dur), np.sin(np.pi * u ** 0.6) ** 1.5, 0)
    return x * e * amp


# ------------------------------------------------------------ space / width
def make_ir(rt60, rng, n_out=None):
    L = int(rt60 * 1.15 * SR)
    t = np.arange(L) / SR
    ir = np.zeros(L)
    for lo, hi, k in ((None, 500, 1.25), (500, 3000, 1.0), (3000, 9000, 0.55)):
        ir += band(rng.standard_normal(L), lo, hi) * np.exp(-6.9 * t / (rt60 * k)) * (1.0 if hi != 9000 else 0.7)
    ir *= att(t, 0.004)
    pre = int(0.012 * SR)
    ir = np.concatenate([np.zeros(pre), ir])
    return ir / np.sqrt(np.sum(ir ** 2))


def reverb(x, wet, rt60, loop, rng):
    if wet <= 0:
        return x
    n = len(x)
    ir = make_ir(rt60, rng)
    if loop:  # circular convolution: fold the IR into n samples so the tail wraps
        f = np.zeros(n)
        for i in range(0, len(ir), n):
            seg = ir[i:i + n]
            f[:len(seg)] += seg
        y = np.fft.irfft(np.fft.rfft(x) * np.fft.rfft(f), n)
    else:
        N = n + len(ir)
        y = np.fft.irfft(np.fft.rfft(x, N) * np.fft.rfft(ir, N), N)[:n]
    return x + wet * y


def chorus(x, amt, loop):
    """Two slowly modulated short delays (periodic over the buffer length)."""
    if amt <= 0:
        return x
    n = len(x)
    dur = n / SR
    idx = np.arange(n)
    out = x.copy()
    for base, depth, rate, ph, g in ((0.013, 0.0035, 0.7, 0.0, 0.55), (0.021, 0.004, 1.1, 2.1, 0.45)):
        r = max(1, round(rate * dur)) / dur
        d = (base + depth * np.sin(TAU * r * idx / SR + ph)) * SR
        pos = (idx - d) % n
        i0 = np.floor(pos).astype(int)
        fr = pos - i0
        out += amt * g * (x[i0] * (1 - fr) + x[(i0 + 1) % n] * fr)
    return out


# ------------------------------------------------------------------ sounds
def red_alert(t, rng):
    """4 s loop: slow deep two-tone pulse (A2 <-> D3, a fourth), 1 s per cycle."""
    u = t % 1.0
    s = sm((u - 0.40) / 0.14) * (1 - sm((u - 0.88) / 0.12))
    f = 110.0 * (4 / 3) ** s
    p = loop_phase(f)
    body = harm(p, [1, 0, .11, 0, .04, 0, .02]) + 0.35 * np.sin(2 * p) + 0.18 * np.sin(3 * p)
    sub = 0.75 * np.sin(loop_phase(f / 2))
    amp = 0.72 + 0.28 * np.cos(TAU * (u - 0.62))
    out = (body + sub) * amp
    for k in range(4):  # soft FM bell accent on each arrival at the upper note
        place(out, k + 0.52, 0.5 * bell(0.9, 293.7, 0.3, ratio=2, index=1.0, itau=0.1, a=0.01), wrap=True)
        place(out, k + 0.02, 0.35 * bell(0.9, 220.0, 0.3, ratio=2, index=1.0, itau=0.1, a=0.01), wrap=True)
    return out


def yellow_alert(t, rng):
    """3 s loop: single gentle pulsing G4 tone, 1 pulse per second."""
    u = t % 1.0
    g = np.sin(np.pi * np.clip(u / 0.75, 0, 1)) ** 2
    p = loop_phase(np.full_like(t, 392.0))
    s = np.sin(p) + 0.18 * np.sin(2 * p) + 0.5 * np.sin(loop_phase(np.full_like(t, 196.0)))
    out = s * g
    for k in range(3):
        place(out, k + 0.0, 0.25 * bell(0.7, 784.0, 0.25, ratio=3, index=0.8, itau=0.06, a=0.006), wrap=True)
    return out


def alert_off(t, rng):
    b = np.zeros(len(t))
    for i, f in enumerate((880.0, 659.3, 440.0)):
        place(b, 0.02 + 0.2 * i, bell(0.9, f, 0.22, ratio=2, index=1.2, itau=0.1, a=0.008))
    return b


def phaser_fire(t, rng):
    f = expsw(t, 4600, 1100, 0.14)
    f = np.where(t > 0.14, 1100 * (700 / 1100) ** np.clip((t - 0.14) / 0.3, 0, 1), f)
    p = phase(f)
    e = att(t, 0.003) * np.exp(-np.maximum(t - 0.04, 0) / 0.11)
    s = np.sin(p) + 0.35 * np.sin(2 * p + 0.8 * np.sin(3.1 * p)) + 0.18 * np.sin(3.01 * p)
    air = white(len(t), rng, 3500, 11000) * att(t, 0.004) * np.exp(-t / 0.07) * 0.22
    dop = np.sin(phase(700 * (0.8) ** np.clip((t - 0.15) / 0.3, 0, 1))) * att(t, 0.1, 0.15) * np.exp(-np.maximum(t - 0.2, 0) / 0.12) * 0.14
    return s * e + air + dop * (t > 0.15)


def phaser_hit(t, rng):
    z = white(len(t), rng, 2500, 9000)
    crack = z * (rng.random(len(t)) > 0.55) * np.exp(-t / 0.05) * 0.5
    sizzle = z * np.exp(-t / 0.09) * 0.45 * att(t, 0.002)
    ring = (np.sin(TAU * 1870 * t) * np.exp(-t / 0.22) + 0.6 * np.sin(TAU * 2930 * t) * np.exp(-t / 0.15)
            + 0.4 * np.sin(TAU * 4210 * t) * np.exp(-t / 0.1)) * att(t, 0.002) * 0.5
    th = thump(t, 0, 160, 70, 0.05, 0.1, 0.5)
    return sizzle + crack + ring + th


def torpedo_launch(t, rng):
    th = thump(t, 0.0, 95, 36, 0.28, 0.3, 1.3)
    u = np.clip(t / 0.9, 0, 1)
    fc = 250 * (3200 / 250) ** u
    nz = swept_noise(len(t), rng, fc, 1.6) * (np.sin(np.pi * np.clip(t / 1.3, 0, 1)) ** 1.5) * 0.5
    f = 180 * (950 / 180) ** (u ** 1.4)
    res = harm(phase(f), [1, .4, .15]) * att(t, 0.05) * np.exp(-np.maximum(t - 0.5, 0) / 0.25) * 0.3 * (t < 1.4)
    return th + nz + res


def torpedo_travel(t, rng):
    """2 s loop: gentle pulsing throb (2 Hz) with detuned low sines."""
    g = 0.65 + 0.35 * np.sin(TAU * 2 * t) ** 2
    s = (np.sin(TAU * 110 * t) + 0.9 * np.sin(TAU * 113 * t + 0.5) + 0.3 * np.sin(TAU * 220 * t)
         + 0.4 * np.sin(TAU * 55 * t))
    return s * g + 0.35 * pink(len(t), rng, 80, 900)


def torpedo_hit(t, rng):
    sub = thump(t, 0.0, 78, 26, 0.55, 0.9, 1.6)
    crack = white(len(t), rng, 400, 5000) * np.exp(-t / 0.08) * att(t, 0.001) * 0.9
    mid = white(len(t), rng, 120, 1200) * np.exp(-t / 0.35) * 0.9
    rumble = pink(len(t), rng, 20, 220) * np.exp(-t / 1.1) * att(t, 0.04) * 1.4
    tick = white(len(t), rng, 5000, 12000) * np.exp(-t / 0.015) * 0.5
    return sub + crack + mid + rumble + tick


def shield_hit(t, rng):
    f0 = 1250.0
    glide = f0 * (1 + 0.8 * np.exp(-t / 0.035))              # the 'wang' pitch drop
    det = 1 - 0.035 * (1 - np.exp(-t / 0.3))                 # slight downward detune
    s = np.zeros(len(t))
    for r, a, tau in ((1.0, 1.0, 0.5), (2.01, 0.55, 0.32), (2.76, 0.4, 0.22), (4.07, 0.25, 0.14), (5.4, 0.15, 0.09)):
        s += a * np.sin(phase(glide * det * r)) * np.exp(-t / tau)
    zz = np.sin(phase(f0 * 2 * det) + 2.5 * np.sin(phase(f0 * 3.5 * det))) * np.exp(-t / 0.06) * 0.5
    air = white(len(t), rng, 3000, 10000) * np.exp(-t / 0.03) * 0.25
    return (s + zz + air) * att(t, 0.002)


def shield_down(t, rng):
    d = 1.5
    f = expsw(t, 1300, 85, d)
    vib = 1 + 0.012 * np.sin(TAU * 5.5 * t) * np.exp(-t / 0.8)
    p = phase(f * vib)
    s = np.sin(p + 1.8 * np.exp(-t / 0.5) * np.sin(1.5 * p)) + 0.3 * np.sin(2 * p)
    sh = np.sin(phase(f * 1.5) + 1.2 * np.sin(phase(f * 2.01))) * 0.3 * np.exp(-t / 0.6)
    air = swept_noise(len(t), rng, np.maximum(f * 2, 200), 1.6) * 0.12 * np.exp(-t / 0.7)
    return (s + sh + air) * att(t, 0.015) * np.exp(-t / 0.9) * np.clip((d + 0.1 - t) / 0.2, 0, 1)


def shield_up(t, rng):
    d = 1.2
    f = expsw(t, 150, 1300, d)
    vib = 1 + 0.01 * np.sin(TAU * 6 * t)
    p = phase(f * vib)
    s = np.sin(p + 1.5 * np.sin(1.5 * p) * np.sin(np.pi * np.clip(t / d, 0, 1))) + 0.3 * np.sin(2 * p)
    sh = np.sin(phase(f * 2.01)) * 0.25 * att(t, d)
    e = att(t, 0.7) * np.where(t < d, 1.0, np.exp(-(t - d) / 0.12)) * att(t, 0.01)
    ping = 0.5 * np.concatenate([np.zeros(int(d * SR)), bell(len(t) / SR - d, 1300.0, 0.3, ratio=3, index=1.0)])[:len(t)]
    return s * e + sh * e + ping


def hull_hit(t, rng):
    th = thump(t, 0.0, 85, 38, 0.22, 0.25, 1.4)
    met = np.zeros(len(t))
    for r, a, tau in ((1, 1.0, 0.6), (2.32, .7, .4), (3.87, .5, .28), (5.63, .35, .2), (7.9, .2, .12)):
        met += a * np.sin(TAU * 140 * r * t + 0.3 * r) * np.exp(-t / tau)
    tick = white(len(t), rng, 800, 7000) * np.exp(-t / 0.012) * 0.7
    cf = 92 - 24 * sm((t - 0.3) / 0.7) + 2.5 * np.sin(TAU * 7 * t)
    creak = harm(phase(cf), [1, .6, .5, .35, .25])
    creak = band(creak, 80, 900) * np.sin(np.pi * np.clip((t - 0.3) / 0.9, 0, 1)) ** 2 * (t > 0.3) * 0.5
    return (th + 0.55 * met + tick + creak) * att(t, 0.001)


def ship_destroyed(t, rng):
    s = np.zeros(len(t))
    for st, a in ((0.0, 1.0), (0.32, .75), (0.8, .9), (1.5, .55)):
        tt = np.maximum(t - st, 0)
        s += a * (thump(t, st, 80, 24, 0.7, 1.1, 1.4)
                  + white(len(t), rng, 300, 5000) * np.exp(-tt / 0.1) * (t >= st) * 0.8
                  + white(len(t), rng, 100, 1200) * np.exp(-tt / 0.45) * (t >= st) * 0.8)
    rumble = pink(len(t), rng, 18, 200) * np.exp(-t / 1.8) * att(t, 0.1) * 1.8
    tail = pink(len(t), rng, 200, 2500) * np.exp(-t / 0.9) * att(t, 0.1) * 0.35
    return s + rumble + tail


def warp_engage(t, rng):
    u = np.clip(t / 1.7, 0, 1)
    f = 60 * (1600 / 60) ** (u ** 2.2)
    p = phase(f)
    stack = harm(p, [1, .5, .33, .2]) * (0.2 + 0.8 * u ** 2)
    fm = np.sin(1.5 * p + 2 * np.sin(p)) * 0.25 * u ** 2
    nz = swept_noise(len(t), rng, f * 1.5, 1.6) * 0.3 * u ** 2
    cut = 1 - sm((t - 1.64) / 0.07)
    sw = (stack + fm + nz) * att(t, 0.15) * cut * 0.6
    boom = thump(t, 1.7, 110, 42, 0.25, 0.3, 1.2) + white(len(t), rng, 60, 600) * dec(t, 0.3, 1.7) * 0.5
    return sw + boom


def warp_disengage(t, rng):
    u = np.clip(t / 1.5, 0, 1)
    f = 1300 * (60 / 1300) ** (u ** 0.55)
    p = phase(f)
    stack = harm(p, [1, .5, .33, .2]) + 0.25 * np.sin(1.5 * p + 2 * np.sin(p))
    nz = swept_noise(len(t), rng, f * 1.5, 1.6) * 0.3
    sw = (stack + nz) * np.exp(-t / 0.7) * att(t, 0.012) * 0.6
    return sw + thump(t, 0.0, 105, 44, 0.22, 0.3, 1.0) + white(len(t), rng, 60, 500) * dec(t, 0.25) * 0.3


def impulse_loop(t, rng):
    """4 s loop: slightly detuned low sines (beating) over pink bed, slow modulation."""
    parts = ((55.0, 1.0), (55.5, 0.9), (82.5, 0.45), (110.25, 0.5), (165.0, 0.18), (220.5, 0.1))
    s = sum(a * np.sin(TAU * f * t + i * 0.9) for i, (f, a) in enumerate(parts))
    s = s * (1 + 0.1 * np.sin(TAU * 0.25 * t) + 0.04 * np.sin(TAU * 0.75 * t + 1))
    return s + 0.5 * pink(len(t), rng, 40, 700)


def warp_core_hum(t, rng):
    """6 s loop: deeper, richer 'ship hum' with a slow 1/3 Hz throb."""
    parts = ((48.0, 1.0), (48.5, 0.9), (96.5, 0.5), (144.5, 0.3), (192.0, 0.2), (240.5, 0.1), (384.5, 0.04))
    s = sum(a * np.sin(TAU * f * t + i * 1.3) for i, (f, a) in enumerate(parts))
    s = s * (1 + 0.14 * np.sin(TAU * t / 3.0) + 0.05 * np.sin(TAU * t / 2.0 + 0.5))
    return s + 0.55 * pink(len(t), rng, 60, 1100)


def tractor_engage(t, rng):
    d = 1.6
    base = expsw(t, 190, 330, d)
    depth = 0.012 + 0.018 * att(t, d)
    f = base * (1 + depth * np.sin(TAU * 4.5 * t))
    p = phase(f)
    s = harm(p, [1, 0, .11, 0, .04]) + 0.4 * np.sin(2 * p + 0.7 * np.sin(p))
    e = att(t, 0.4) * np.where(t < d, 1.0, np.exp(-(t - d) / 0.1))
    return (s * e + 0.06 * white(len(t), rng, 500, 3000) * e) * 0.9


def tractor_release(t, rng):
    f = expsw(t, 330, 170, 1.0) * (1 + 0.025 * np.sin(TAU * 4.5 * t) * np.exp(-t / 0.5))
    p = phase(f)
    s = harm(p, [1, 0, .11, 0, .04]) + 0.4 * np.sin(2 * p + 0.7 * np.sin(p))
    return s * att(t, 0.02) * np.exp(-t / 0.35) * 0.9


def _servo(t, start, dur, f0, f1, amp=0.14):
    u = np.clip((t - start) / dur, 0, 1)
    s = np.sin(phase(f0 + (f1 - f0) * sm(u))) + 0.25 * np.sin(2 * phase(f0 + (f1 - f0) * sm(u)))
    return s * amp * np.where((t >= start) & (t <= start + dur), np.sin(np.pi * u) ** 0.7, 0)


def hatch_open(t, rng):
    return (tsss(t, rng, 0.0, 0.45, 0.5) + thump(t, 0.02, 130, 60, 0.05, 0.08, 0.7)
            + thump(t, 0.10, 110, 55, 0.06, 0.08, 0.6) + _servo(t, 0.12, 0.45, 300, 520))


def hatch_close(t, rng):
    return (_servo(t, 0.0, 0.42, 520, 300) + tsss(t, rng, 0.05, 0.4, 0.45)
            + thump(t, 0.46, 120, 52, 0.07, 0.09, 0.9) + thump(t, 0.54, 100, 48, 0.08, 0.09, 0.7)
            + tsss(t, rng, 0.47, 0.2, 0.2))


def docking_door(t, rng):
    return (tsss(t, rng, 0.0, 0.6, 0.55) + thump(t, 0.02, 90, 50, 0.07, 0.1, 0.8)
            + _servo(t, 0.15, 1.1, 140, 260, 0.2) + thump(t, 1.35, 80, 40, 0.1, 0.12, 1.1)
            + thump(t, 1.45, 70, 36, 0.12, 0.12, 0.9) + tsss(t, rng, 1.38, 0.3, 0.3))


def comm_beep(t, rng):
    b = np.zeros(len(t))
    for st, g in ((0.02, 1.0), (0.46, 0.7)):
        tt = T(0.7)
        place(b, st, g * bell(0.6, chirp_f(tt[:int(0.6 * SR)], 800, 1400, 0.02), 0.2, ratio=2, index=1.6, itau=0.1, a=0.006))
        place(b, st + 0.15, g * bell(0.7, chirp_f(tt, 1150, 1900, 0.02), 0.28, ratio=2, index=1.6, itau=0.1, a=0.006))
    return b


def console_click(t, rng):
    s = (np.sin(TAU * 1250 * t) + 0.6 * np.sin(TAU * 1870 * t)) * np.exp(-t / 0.012) * att(t, 0.001)
    return s + 0.15 * white(len(t), rng, 2000, 6000) * np.exp(-t / 0.004)


def console_error(t, rng):
    b = np.zeros(len(t))
    for st, f in ((0.02, 220.0), (0.19, 165.0)):
        place(b, st, tone(0.22, f, tau=0.09, a=0.008, harmonics=(1, 0, .12, 0, .04)))
    return b


def console_confirm(t, rng):
    b = np.zeros(len(t))
    place(b, 0.01, bell(0.45, 1320.0, 0.14, ratio=3.0, index=2.0, itau=0.05, a=0.004))
    place(b, 0.11, bell(0.45, 1760.0, 0.18, ratio=3.0, index=2.0, itau=0.05, a=0.004))
    return b


def beam_shimmer(t, rng):
    n = len(t)
    env = np.sin(np.pi * np.clip(t / 2.6, 0, 1)) ** 2
    s = np.zeros(n)
    for _ in range(60):
        f0 = rng.uniform(700, 4200)
        g = rng.uniform(0.03, 0.12) * rng.choice([-1, 1])
        r = rng.uniform(0.3, 1.4)
        f = f0 * (1 + g * np.sin(TAU * r * t + rng.uniform(0, TAU)) + 0.12 * np.sin(TAU * 0.35 * t))
        trem = 0.55 + 0.45 * np.sin(TAU * rng.uniform(2, 9) * t + rng.uniform(0, TAU))
        s += np.sin(phase(f) + rng.uniform(0, TAU)) * trem * (f0 / 1500) ** -0.5
    s = s / 9
    low = np.sin(phase(expsw(t, 180, 330, 1.3) * np.where(t < 1.3, 1, 1))) * 0.3 * env
    sp = np.zeros(n)
    for _ in range(90):
        t0 = 2.9 * rng.random() ** 1.0
        if rng.random() > env[min(int(t0 * SR), n - 1)] + 0.05:
            continue
        place(sp, t0, np.sin(TAU * rng.uniform(3000, 8500) * T(0.06)) * np.exp(-T(0.06) / 0.018) * rng.uniform(0.2, 0.6))
    return (s + low) * env + sp * 0.5 * (0.3 + env)


def damage_control_assign(t, rng):
    b = np.zeros(len(t))
    tt = T(0.25)
    place(b, 0.01, bell(0.25, chirp_f(tt, 600, 1000, 0.025), 0.1, ratio=2, index=0.9, itau=0.08, a=0.006))
    place(b, 0.13, bell(0.4, 1400.0, 0.12, ratio=2, index=0.9, itau=0.08, a=0.006) * 0.8)
    return b


def power_up(t, rng):
    d = 1.7
    u = np.clip(t / d, 0, 1)
    f = 60 * (560 / 60) ** (u ** 1.3)
    p = phase(f)
    s = harm(p, [1, .5, .3, .15]) + 0.3 * np.sin(1.5 * p + 1.2 * np.sin(p)) * u
    e = att(t, 0.5) ** 1.3 * np.where(t < d, 1.0, np.exp(-(t - d) / 0.35)) * 0.8
    sh = 0.08 * white(len(t), rng, 1500, 6000) * u ** 2 * (1 - sm((t - d + 0.25) / 0.25))
    return (s + sh) * e


def power_down(t, rng):
    f = 40 + 560 * np.exp(-t / 0.6)
    p = phase(f)
    s = harm(p, [1, .5, .3, .15]) + 0.3 * np.sin(1.5 * p + 1.2 * np.sin(p)) * np.exp(-t / 0.5)
    return s * att(t, 0.01) * np.exp(-t / 0.7) * 0.8


def proximity_warning(t, rng):
    b = np.zeros(len(t))
    for i in range(4):
        place(b, 0.02 + 0.3 * i, tone(0.19, 880.0, a=0.015, harmonics=(1, .3, .08), rel=0.06))
    return b


def lock_acquired(t, rng):
    b = np.zeros(len(t))
    for i, f in enumerate((880.0, 1108.7, 1318.5)):
        place(b, 0.02 + 0.09 * i, bell(0.4, f, 0.18, ratio=2, index=1.0, itau=0.07, a=0.005))
    place(b, 0.3, 0.45 * tone(0.6, 1760.0, tau=0.3, a=0.06, harmonics=(1, .12), rel=0.1))
    return b


def lock_lost(t, rng):
    b = np.zeros(len(t))
    for i, f in enumerate((1318.5, 1046.5, 784.0, 587.3)):
        place(b, 0.02 + 0.12 * i, bell(0.4, f, 0.13, ratio=2, index=0.8, itau=0.06, a=0.006) * (1 - 0.15 * i))
    return b


# id: (fn, dur_s, loop, default_volume, category, priority, description, reverb_wet, reverb_rt60, chorus)
S = {}


def add(i, fn, dur, loop, vol, cat, pri, desc, wet=0.0, rt=1.0, ch=0.0, rms=0.12):
    S[i] = dict(fn=fn, dur=dur, loop=loop, vol=vol, cat=cat, pri=pri, desc=desc, wet=wet, rt=rt, ch=ch, rms=rms)


add("red_alert", red_alert, 4.0, True, .8, "alert", 9, "Loopable deep two-tone pulse: A2<->D3 (a fourth), 1 s cycle, sine+triangle body with sub, octave and FM bell accents, circular reverb.", .22, 1.4, .15)
add("yellow_alert", yellow_alert, 3.0, True, .6, "alert", 7, "Loopable gentle pulsing G4 sine tone, one soft swell per second with a bell glint.", .2, 1.2, .2)
add("alert_off", alert_off, 1.4, False, .7, "alert", 8, "Stand-down: three descending FM-bell notes (A5, E5, A4) with reverb tail.", .3, 1.2, .1)
add("phaser_fire", phaser_fire, 0.75, False, .8, "weapon", 6, "Crisp 'pew': 4600->1100->700 Hz swept sine with FM shimmer, airy noise and a faint doppler tail.", .18, .8, .05)
add("phaser_hit", phaser_hit, 0.7, False, .8, "impact", 6, "Short sizzle with ringing metallic partials (1870/2930/4210 Hz) and a small thump.", .2, .8, 0)
add("torpedo_launch", torpedo_launch, 1.8, False, .85, "weapon", 6, "Deep 'thoom': 95->36 Hz sine thump, rising filtered-noise whoosh, resonant harmonic sweep.", .3, 1.2, .1)
add("torpedo_travel", torpedo_travel, 2.0, True, .4, "ambient", 3, "Loopable gentle 2 Hz throb of detuned low sines (110/113 Hz) over pink-noise bed.", .15, .8, .1)
add("torpedo_hit", torpedo_hit, 4.0, False, 1.0, "impact", 8, "Layered explosion: 78->26 Hz sub boom, mid crack, pink rumble, long reverb.", .45, 2.4, 0, .14)
add("shield_hit", shield_hit, 1.2, False, .8, "impact", 6, "Resonant 'zzzwang': 2250->1250 Hz pitch drop, inharmonic bell partials, slight downward detune.", .3, 1.2, .1)
add("shield_down", shield_down, 2.0, False, .85, "system", 8, "Smooth falling FM-shimmer energy sweep 1300->85 Hz with fading airy noise.", .3, 1.4, .25)
add("shield_up", shield_up, 1.8, False, .8, "system", 7, "Smooth rising FM-shimmer sweep 150->1300 Hz ending with a bell ping.", .3, 1.4, .25)
add("hull_hit", hull_hit, 2.0, False, .9, "impact", 7, "Deep metallic impact: 85->38 Hz thump, resonant inharmonic partials on 140 Hz, creak, reverb tail.", .4, 1.6, 0, .12)
add("ship_destroyed", ship_destroyed, 5.5, False, 1.0, "impact", 9, "Four staggered layered blasts with deep sub, cracks, long rumble and 3 s reverb tail.", .5, 3.0, 0, .15)
add("warp_engage", warp_engage, 3.0, False, .9, "system", 7, "Rising swell: accelerating 60->1600 Hz harmonic stack with FM and noise, soft whoomp at 1.7 s.", .3, 1.4, .25)
add("warp_disengage", warp_disengage, 2.6, False, .85, "system", 7, "Decelerating fall 1300->60 Hz harmonic stack with a soft opening whoomp.", .3, 1.4, .25)
add("impulse_loop", impulse_loop, 4.0, True, .3, "ambient", 1, "Loopable ship hum: detuned 55/55.5 Hz sines (beating) plus harmonics, pink bed, slow modulation.", .15, 1.0, .2)
add("warp_core_hum", warp_core_hum, 6.0, True, .3, "ambient", 1, "Loopable deep warp-core hum: detuned 48/48.5 Hz stack, 1/3 Hz throb, pink bed.", .2, 1.4, .25)
add("tractor_engage", tractor_engage, 2.0, False, .7, "system", 5, "Smooth low-mid warble tone rising 190->330 Hz with slow growing vibrato.", .3, 1.2, .2)
add("tractor_release", tractor_release, 1.4, False, .7, "system", 5, "Falling 330->170 Hz warble with fading vibrato.", .3, 1.2, .2)
add("hatch_open", hatch_open, 1.1, False, .7, "system", 3, "Pneumatic 'tsss' filtered noise, soft double clunk, gentle sine servo glide 300->520 Hz.", .2, .7, 0)
add("hatch_close", hatch_close, 1.0, False, .7, "system", 3, "Servo glide 520->300 Hz, 'tsss', soft double clunk at the end.", .2, .7, 0)
add("docking_door", docking_door, 2.2, False, .8, "system", 4, "Heavy door: 'tsss', long servo glide 140->260 Hz, low double clunk.", .25, 1.0, 0)
add("comm_beep", comm_beep, 1.3, False, .7, "ui", 6, "Incoming hail: two rising FM-bell chirp pairs (800->1400, 1150->1900 Hz), the repeat softer.", .25, 1.0, .1)
add("console_click", console_click, 0.15, False, .5, "ui", 2, "Soft rounded click: 1250+1870 Hz sine pair, 12 ms decay.", .05, .3, 0)
add("console_error", console_error, 0.6, False, .7, "ui", 4, "Dull low 'denied' two-note blip: 220 then 165 Hz, sine+triangle.", .1, .5, 0)
add("console_confirm", console_confirm, 0.6, False, .6, "ui", 3, "Glassy FM two-note confirm: 1320 then 1760 Hz bells.", .2, .8, .05)
add("beam_shimmer", beam_shimmer, 3.4, False, .7, "system", 5, "Transporter-like: 60 glissandoing sine partials (700-4200 Hz) rising then falling, sparkle pings, chorus, reverb.", .35, 1.6, .5)
add("damage_control_assign", damage_control_assign, 0.7, False, .7, "ui", 4, "Soft acknowledge: 600->1000 Hz chirp then 1400 Hz bell note.", .2, .8, .05)
add("power_up", power_up, 2.4, False, .8, "system", 5, "Smooth rising glide 60->560 Hz with harmonic stack and FM shimmer, ends with soft decay.", .25, 1.2, .2)
add("power_down", power_down, 2.4, False, .8, "system", 5, "Smooth falling glide 600->40 Hz with harmonic stack, fading.", .25, 1.2, .2)
add("proximity_warning", proximity_warning, 1.6, False, .8, "alert", 8, "Urgent clean pulsing 880 Hz tone, four soft-edged pulses.", .15, .6, 0)
add("lock_acquired", lock_acquired, 1.2, False, .7, "ui", 6, "Rising A-major triad of bell pings (880/1109/1319 Hz) then a held soft 1760 Hz tone.", .25, 1.0, .05)
add("lock_lost", lock_lost, 1.1, False, .7, "ui", 6, "Four descending soft bell blips (1319/1047/784/587 Hz).", .25, 1.0, .05)

PEAK = 0.95


def render(sid):
    c = S[sid]
    rng = np.random.default_rng(zlib.crc32(sid.encode()))
    t = T(c["dur"])
    n = len(t)
    x = np.asarray(c["fn"](t, rng), dtype=float)
    assert len(x) == n, sid
    x = chorus(x, c["ch"], c["loop"])
    x = reverb(x, c["wet"], c["rt"], c["loop"], np.random.default_rng(zlib.crc32(sid.encode()) ^ 0xBEEF))
    if c["loop"]:
        x = x - np.mean(x)
    else:
        n_in, n_out = int(.002 * SR), int(min(0.12, c["dur"] * 0.15) * SR)
        x[:n_in] *= np.linspace(0, 1, n_in)
        x[-n_out:] *= 0.5 + 0.5 * np.cos(np.linspace(0, np.pi, n_out))
    rms = np.sqrt(np.mean(x ** 2)) + 1e-12
    g = min(c["rms"] / rms, PEAK / np.max(np.abs(x)))
    return x * g


def write_wav(path, x):
    pcm = np.round(np.clip(x, -1, 1) * 32767).astype("<i2")
    with wave.open(path, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(SR)
        w.writeframes(pcm.tobytes())


def main():
    os.makedirs(OUT, exist_ok=True)
    ffmpeg = shutil.which("ffmpeg")
    manifest = {"pack": "cmcp-core-sounds", "version": "1.1.0", "license": "CC0-1.0",
                "sample_rate": SR, "channels": 1, "bit_depth": 16, "sounds": []}
    for sid, c in S.items():
        x = render(sid)
        write_wav(os.path.join(OUT, sid + ".wav"), x)
        files = [sid + ".wav"]
        if ffmpeg:
            ogg = os.path.join(OUT, sid + ".ogg")
            r = subprocess.run([ffmpeg, "-y", "-loglevel", "error", "-i", os.path.join(OUT, sid + ".wav"),
                                "-c:a", "vorbis", "-strict", "-2", "-ac", "2", "-b:a", "96k",
                                "-fflags", "+bitexact", "-flags:a", "+bitexact", ogg])
            if r.returncode == 0:
                files.append(sid + ".ogg")
        manifest["sounds"].append({
            "id": sid, "file": files[0], "files": files,
            "duration_ms": round(len(x) * 1000 / SR), "loop": c["loop"], "default_volume": c["vol"],
            "category": c["cat"], "priority": c["pri"], "description": c["desc"]})
    with open(os.path.join(OUT, "manifest.json"), "w") as f:
        json.dump(manifest, f, indent=2)
        f.write("\n")
    with open(os.path.join(OUT, "LICENSE"), "w") as f:
        f.write("cmcp-core-sounds 1.1.0\n\nAll files in this directory were synthesised from scratch by\n"
                "assets/tools/gen_sounds.py (no samples or third-party material).\n"
                "Dedicated to the public domain under CC0 1.0 Universal:\n"
                "https://creativecommons.org/publicdomain/zero/1.0/\n")
    print("generated %d sounds in %s (ogg: %s)" % (len(S), OUT, "yes" if ffmpeg else "no ffmpeg"))


if __name__ == "__main__":
    sys.exit(main())
