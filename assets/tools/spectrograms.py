#!/usr/bin/env python3
"""Render log-frequency spectrogram montages of the pack (needs matplotlib).
Usage: python3 spectrograms.py OUT_DIR   -> OUT_DIR/spec_1.png ... (9 sounds per page)"""
import json, os, sys, wave
import numpy as np
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

SOUNDS = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "sounds"))


def load(fn):
    with wave.open(os.path.join(SOUNDS, fn)) as w:
        return np.frombuffer(w.readframes(w.getnframes()), "<i2") / 32768.0


def stft(x, nfft=2048, hop=512):
    win = np.hanning(nfft)
    fr = [np.abs(np.fft.rfft(x[i:i + nfft] * win)) for i in range(0, max(1, len(x) - nfft), hop)]
    S = 20 * np.log10(np.array(fr).T + 1e-6)
    return S, np.arange(S.shape[1]) * hop / 44100, np.fft.rfftfreq(nfft, 1 / 44100)


def main(out):
    os.makedirs(out, exist_ok=True)
    snd = json.load(open(os.path.join(SOUNDS, "manifest.json")))["sounds"]
    for page in range(0, len(snd), 9):
        fig, axs = plt.subplots(3, 3, figsize=(15, 10))
        for ax, s in zip(axs.flat, snd[page:page + 9]):
            x = load(s["file"])
            S, tt, ff = stft(x)
            m = ff >= 30
            ax.pcolormesh(tt, ff[m], np.clip(S[m], S.max() - 70, None), shading="auto", cmap="magma")
            ax.set_yscale("log")
            ax.set_ylim(30, 12000)
            ax.set_title("%s (%d ms%s)" % (s["id"], s["duration_ms"], ", loop" if s["loop"] else ""), fontsize=9)
        fig.tight_layout()
        fig.savefig(os.path.join(out, "spec_%d.png" % (page // 9 + 1)), dpi=70)
        plt.close(fig)


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "specs")
