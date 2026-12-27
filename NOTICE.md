# Provenance and licence notices

milfolhas is licensed under the GNU Affero General Public License v3.0
(`LICENSE`). Decision by Joop Kiefte, 2026-12-27, so the music-OCR approach
is "clearly available to anyone" and can reference AGPL prior art openly.
It is a separate module from MIT helipad/InQuire; helipad loads it as a
distinct WASM component with these notices.

## What is in this repo (v0, 2026-12-27)

- All Go code (`omr/`, `cmd/`): written from scratch for this project,
  stdlib only, no third-party dependencies (`go.mod` has no requires).
- `corpus/`: synthetic scores rendered by `scripts/render_corpus.py`
  (own melodies; clef/accidental glyphs from locally installed Noto Music
  and DejaVu fonts at render time — glyphs appear in the PNGs, fonts are
  not redistributed here).
- No model weights, no copied code, no copied data from any OMR project.

## Reference implementations consulted (behaviour/algorithms, not code)

| Project | Licence (verified 2026-12-27) | Role here |
|---|---|---|
| Audiveris (github.com/Audiveris/audiveris) | AGPL-3.0, Java | Reference: classical pipeline shape (ad-hoc lines, morphological beams, template heads, NN for fixed shapes), MusicXML export. Desktop/server-shaped; not browser-native. |
| homr (github.com/liebharc/homr) | Code AGPL-3.0 (extra permission for closed-source apps in `homr/`); weights CC BY-SA 4.0 per README, AGPL per LICENSE_FAQ — treat as share-alike either way | Reference: UNet segmentation + transformer sequence recognition; ONNX weights ~146 MB total (segnet 57 MB fp32, encoder 53 MB, decoder 47 MB, + small models) — too big for a lazy-loaded helipad page component as-is. |
| oemer (github.com/BreezeWhite/oemer) | MIT (code + wheel metadata), Python | Reusable with attribution in principle. Caveats: segmentation models trained on CvcMuscima-Distortions and DeepScores-extended (dataset licences separate from MIT code); SVM symbol classifiers; deps pull onnxruntime-gpu/opencv/scikit-learn. Not run here (see REPORT.md blockers). |
| Polyphonic-TrOMR (NetEase) | Apache-2.0 per homr notices (MIT in one third-party notice — verify before any reuse) | homr's transformer ancestor; reference only. |
| Bravura / SMuFL (steinbergmedia/bravura) | SIL OFL-1.1 | Candidate glyph source for template rendering/synthetic training data, with attribution, reserved font name respected. Not used in v0. |

Assumption recorded: "we have an existing reference" (Joop, 2026-12-27) is
taken to mean Audiveris/oemer/homr above; if a specific other reference was
meant, this list gets corrected.

## Go OMR prior art

No established pure-Go OMR library found (2026-12-27 search): Go-adjacent
projects wrap Audiveris (Java) or use Python ML. milfolhas is, as far as we
found, greenfield in Go — which is the point for WASM.
