#!/usr/bin/env python3
"""Render monophonic clean-print scores with ground truth (no LilyPond/MuseScore
on this VM, so PIL-drawn notation: staff, ellipse noteheads, stems, beams,
ledger lines, barlines, clef/accidental glyphs from Noto Music / DejaVu).
This is a *synthetic* corpus: good for pipeline/geometry tests, NOT a claim
about real engraved scans. See REPORT.md."""
import json, math, random
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter, ImageFont, ImageEnhance

OUT = Path(__file__).resolve().parent.parent / "corpus"
S = 18            # staff-line spacing px
W, H = 1600, 1050
NAMES = ["C", "D", "E", "F", "G", "A", "B"]

def pitch_name(step):
    # step 0 = E4 (bottom treble line); diatonic steps
    idx = 2 + step  # E is index 2 in C..B
    return NAMES[idx % 7], 4 + idx // 7

# (step, beats, accidental or None, beam_group or None)
MELODY1 = [  # system 1
    (0, 1, None, None), (2, 1, None, None), (4, 1, None, None), (5, 1, None, None),
    (4, 0.5, None, 1), (2, 0.5, None, 1), (0, 1, None, None), (1, 1, "#", None),
    (2, 2, None, None), (4, 1.5, None, None), (2, 0.5, None, None),
]
MELODY2 = [  # system 2, incl. ledger lines, flat, half/whole
    (7, 1, None, None), (6, 1, "b", None), (5, 1, None, None), (4, 1, None, None),
    (9, 2, None, None), (7, 0.5, None, 2), (5, 0.5, None, 2), (4, 1, None, None),
    (-2, 4, None, None),
]

def font(path, size):
    return ImageFont.truetype(path, size)

NOTO_MUSIC = "/usr/share/fonts/truetype/noto/NotoMusic-Regular.ttf"
DEJAVU = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"

def draw_system(d, melody, top, x0=90, x1=1510):
    bottom = top + 4 * S
    for i in range(5):
        y = top + i * S
        d.line([(x0, y), (x1, y)], fill=0, width=2)
    d.text((x0 + 8, top - 14), "\U0001D11E", font=font(NOTO_MUSIC, 92), fill=0)  # 𝄞
    d.text((x0 + 78, top - 6), "4", font=font(DEJAVU, 34), fill=0)
    d.text((x0 + 78, top + 2 * S - 4), "4", font=font(DEJAVU, 34), fill=0)
    notes, beams = [], {}
    beam_end = {}
    for step, beats, acc, beam in melody:
        if beam is not None:
            cy = bottom - step * S / 2
            beam_end[beam] = max(beam_end.get(beam, 0), cy + 3.4 * S)
    x = x0 + 190
    for step, beats, acc, beam in melody:
        cy = bottom - step * S / 2
        if acc:
            glyph = "\u266F" if acc == "#" else "\u266D"
            d.text((x - 34, cy - 26), glyph, font=font(DEJAVU, 40), fill=0)
        # ledger lines
        ly = bottom + S
        while ly <= cy + 2 if step < 0 else False:
            d.line([(x - 20, ly), (x + 20, ly)], fill=0, width=2); ly += S
        ly = top - S
        while step > 8 and ly >= cy - 2:
            d.line([(x - 20, ly), (x + 20, ly)], fill=0, width=2); ly -= S
        hw, hh = 0.62 * S, 0.44 * S
        hollow = beats >= 2
        d.ellipse([x - hw, cy - hh, x + hw, cy + hh], fill=255 if hollow else 0,
                  outline=0, width=3 if hollow else 1)
        stem_up = step < 4 and beam is None
        sx = x + hw - 1 if stem_up else x - hw + 1
        stem_end = cy - 3.4 * S if stem_up else cy + 3.4 * S
        if beam is not None:
            stem_end = beam_end[beam]
        if beats < 4:
            d.line([(sx, cy), (sx, stem_end)], fill=0, width=3)
        if beats in (1.5, 3):
            d.ellipse([x + hw + 8, cy - 3, x + hw + 14, cy + 3], fill=0)
        name, octave = pitch_name(step)
        notes.append({"step": step, "name": name, "octave": octave, "beats": beats,
                      "accidental": acc, "x": x, "y": cy, "system_top": top})
        if beam is not None:
            beams.setdefault(beam, []).append((sx, stem_end, stem_up))
        x += 118 if beats <= 1 else 150
        if x > x1 - 80:
            break
    for pts in beams.values():
        if len(pts) >= 2:
            y = min(p[1] for p in pts) if pts[0][2] else max(p[1] for p in pts)
            d.rectangle([pts[0][0] - 1, y - 4, pts[-1][0] + 2, y + 4], fill=0)
            for sx, _, up in pts:  # extend stems to beam
                d.line([(sx, y), (sx, y)], fill=0, width=3)
    d.line([(x1, top), (x1, bottom)], fill=0, width=3)  # final barline-ish
    return notes

def render():
    img = Image.new("L", (W, H), 255)
    d = ImageDraw.Draw(img)
    notes = draw_system(d, MELODY1, 150) + draw_system(d, MELODY2, 560)
    return img, notes

def main():
    OUT.mkdir(parents=True, exist_ok=True)
    img, notes = render()
    gt = {"spacing": S, "clef": "treble", "time": "4/4", "notes": notes}
    (OUT / "ground_truth.json").write_text(json.dumps(gt, indent=1))
    img.save(OUT / "clean.png")
    img.filter(ImageFilter.GaussianBlur(1.4)).save(OUT / "blur.png")
    rnd = random.Random(42)
    noisy = img.point(lambda p: max(0, min(255, p + rnd.randint(-70, 70))))
    noisy.save(OUT / "noise.png")
    img.rotate(0.8, resample=Image.BILINEAR, fillcolor=255).save(OUT / "skew.png")
    ImageEnhance.Contrast(img).enhance(0.45).save(OUT / "contrast.png")
    img.save(OUT / "jpeg.jpg", quality=32)
    img.resize((W * 3 // 5, H * 3 // 5), Image.LANCZOS).save(OUT / "small.png")
    print(f"{len(notes)} notes; variants: clean blur noise skew contrast jpeg small")

if __name__ == "__main__":
    main()
