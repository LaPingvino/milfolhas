#!/usr/bin/env python3
"""Score omrproto against corpus ground truth: pitch, duration, accidental-flag."""
import json, subprocess, sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
gt = json.loads((ROOT / "corpus/ground_truth.json").read_text())["notes"]
variants = ["clean.png", "blur.png", "noise.png", "skew.png",
            "contrast.png", "jpeg.jpg", "small.png"]
rows = []
for v in variants:
    out = subprocess.run(["/tmp/omrproto", "-json", str(ROOT / "corpus" / v)],
                         capture_output=True, text=True)
    try:
        notes = json.loads(out.stdout)["notes"] or []
    except Exception:
        notes = []
    pitch = dur = both = acc = 0
    for g, n in zip(gt, notes):
        p = n["name"] == g["name"] and n["octave"] == g["octave"]
        d = abs(n["beats"] - g["beats"]) < 0.01
        pitch += p; dur += d; both += p and d
        acc += bool(n.get("accidental")) == bool(g["accidental"])
    rows.append((v, len(notes), pitch, dur, both, acc))
    print(f"{v:14s} found={len(notes):2d}/{len(gt)} pitch={pitch} dur={dur} "
          f"pitch+dur={both} accidental-flag={acc}")
(ROOT / "results/score.json").write_text(json.dumps(
    {"ground_truth_notes": len(gt), "rows": rows}, indent=1))
