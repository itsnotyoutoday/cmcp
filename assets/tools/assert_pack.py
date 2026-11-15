#!/usr/bin/env python3
"""Verify the cmcp-core-sounds pack. Exit code 1 on any failure."""
import json, os, shutil, subprocess, sys, wave
import numpy as np

SOUNDS = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "sounds"))
PEAK_MAX, RMS_MIN, DUR_TOL_MS = 0.98, 0.01, 2
REQUIRED = """red_alert yellow_alert alert_off phaser_fire phaser_hit torpedo_launch torpedo_travel torpedo_hit
shield_hit shield_down shield_up hull_hit ship_destroyed warp_engage warp_disengage impulse_loop tractor_engage
tractor_release warp_core_hum hatch_open hatch_close docking_door comm_beep console_click console_error console_confirm
beam_shimmer damage_control_assign power_up power_down proximity_warning lock_acquired lock_lost""".split()
CATS = {"alert", "weapon", "impact", "system", "ui", "ambient"}


def main():
    m = json.load(open(os.path.join(SOUNDS, "manifest.json")))
    bad = []
    for k, v in (("pack", "cmcp-core-sounds"), ("version", "1.1.0"), ("license", "CC0-1.0")):
        if m.get(k) != v:
            bad.append("manifest %s != %s" % (k, v))
    ids = [s["id"] for s in m["sounds"]]
    for r in REQUIRED:
        if r not in ids:
            bad.append("missing in manifest: " + r)
    ffprobe = shutil.which("ffprobe")
    print("%-22s %6s %5s %5s %7s %7s %8s  %s" % ("id", "ms", "loop", "peak", "rms", "dc", "loopjmp", "status"))
    for s in m["sounds"]:
        errs = []
        if s["category"] not in CATS or not 0 <= s["priority"] <= 9 or not 0 < s["default_volume"] <= 1:
            errs.append("bad meta")
        for fn in s["files"]:
            if not os.path.isfile(os.path.join(SOUNDS, fn)):
                errs.append("missing " + fn)
        p = os.path.join(SOUNDS, s["file"])
        if errs:
            print("%-22s %s" % (s["id"], "; ".join(errs)))
            bad += [s["id"] + ": " + e for e in errs]
            continue
        with wave.open(p) as w:
            assert (w.getnchannels(), w.getsampwidth(), w.getframerate()) == (1, 2, 44100), s["id"]
            x = np.frombuffer(w.readframes(w.getnframes()), "<i2") / 32768.0
        ms = len(x) * 1000 / 44100
        peak, rms = np.max(np.abs(x)), np.sqrt(np.mean(x ** 2))
        if abs(ms - s["duration_ms"]) > DUR_TOL_MS:
            errs.append("duration %.1f != %d" % (ms, s["duration_ms"]))
        if peak > PEAK_MAX:
            errs.append("clipping")
        if rms < RMS_MIN:
            errs.append("silent")
        jmp = abs(x[0] - x[-1])
        if s["loop"]:
            # step across the loop point must be no bigger than the loudest in-signal step
            if jmp > 1.5 * np.max(np.abs(np.diff(x))) + 1e-4 or abs(x[0]) > 0.3 * peak and jmp > 0.05:
                errs.append("loop click (jump %.4f)" % jmp)
        else:
            if abs(x[0]) > 0.02 or abs(x[-1]) > 0.02:
                errs.append("non-zero edge")
        if ffprobe and len(s["files"]) > 1:
            for fn in s["files"][1:]:
                o = subprocess.run([ffprobe, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0",
                                    os.path.join(SOUNDS, fn)], capture_output=True, text=True).stdout.strip()
                if not o or abs(float(o) * 1000 - ms) > 60:
                    errs.append("%s duration %s" % (fn, o))
        print("%-22s %6.0f %5s %5.3f %7.4f %7.4f %8.4f  %s" % (
            s["id"], ms, "Y" if s["loop"] else "-", peak, rms, np.mean(x), jmp, "OK" if not errs else "; ".join(errs)))
        bad += [s["id"] + ": " + e for e in errs]
    print("\n%d sounds checked, %d problems" % (len(m["sounds"]), len(bad)))
    for b in bad:
        print("FAIL", b)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
