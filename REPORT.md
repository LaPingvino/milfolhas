# milfolhas — music OCR (OMR) in Go: exploration report

2026-12-27. Scope as corrected by Joop: **music OCR only** (text OCR stays
tesseract.js in helipad), browser-native Go→WASM on the helipad page, score
image never leaves the browser, no Audiveris desktop install.
Name: **milfolhas**, own repo `github.com/LaPingvino/milfolhas`.
Licence: **AGPL-3.0** by Joop's decision, separate module from MIT
helipad/InQuire, loaded by helipad as a distinct WASM component with notices.

## Verdict

Feasible fractalically, and v0 already works on its synthetic corpus:
classical geometry in pure Go (stdlib only) gets monophonic clean print to
editable ABC with textual uncertainty, at ~0.99 MB gzipped WASM and ~1 s/page
native. The hard part is not the pipeline shape — Audiveris proved that —
it is real-world engraving variety (fonts, density, chords, polyphony),
which synthetic tests cannot measure. Next fractal step is a real-scan
corpus + symbol classification (clef/key/time/accidentals/rests), not a model.

## Reference implementations (licences verified at source, 2026-12-27)

Assumption: Joop's "existing reference" = Audiveris/oemer/homr. Full table
in `NOTICE.md`. Summary:

- **Audiveris** — AGPL-3.0, Java, desktop editor + engine, MusicXML 4.0
  export (subset). Classical mix: ad-hoc line detection, morphological beam
  closing, template-matching heads, NN glyph classifier, external OCR for
  text. Best algorithmic reference; wrong shape for the helipad user (install, GUI).
- **homr** — AGPL-3.0 code, CC BY-SA/AGPL weights, Python. UNet segmentation
  (from oemer) + transformer sequence recognition (Polyphonic-TrOMR lineage).
  ONNX weights ≈146 MB total — an order of magnitude over a lazy-loaded page
  component budget; a distilled/quantised subset is a research project, not
  a port. Reference for what ML buys on camera photos.
- **oemer** — MIT code, Python, two UNet segmentation models + SVM symbol
  classifiers, ONNX inference. Only licence-clean-to-reuse codebase of the
  three, but model/dataset provenance (CvcMuscima-Distortions,
  DeepScores-extended) needs separate checking before shipping weights, and
  its dependency stack (onnxruntime-gpu, opencv, scikit-learn) is not
  browser-shaped. Its *architecture* (segment → dewarp → rule-based rebuild)
  is the reusable idea.
- **Go prior art:** none established found. Greenfield.
- **Bravura/SMuFL** (OFL-1.1): future template/training glyph source.

## Benchmark

Corpus (`corpus/`, `scripts/render_corpus.py`): no LilyPond/MuseScore on
this VM, so PIL-drawn monophonic scores, 2 systems, 19 notes (quarters,
beamed eighths, dotted quarter, halves, whole, ledger lines, ♯/♭, treble
clef, 4/4), ground truth JSON. Variants: clean, blur, noise, 0.8° skew,
low contrast, JPEG q32, 0.6× downscale. Scored by `scripts/score.py`
(note-level pitch, duration, accidental-flag; order-aligned).

| variant | found | pitch | duration | pitch+dur | accidental flag |
|---|---|---|---|---|---|
| clean | 19/19 | 19 | 19 | 19 | 19 |
| blur | 19/19 | 19 | 19 | 19 | 19 |
| noise | 19/19 | 19 | 19 | 19 | 19 |
| skew 0.8° | 19/19 | 19 | 16 | 16 | 19 |
| contrast | 19/19 | 19 | 19 | 19 | 19 |
| jpeg | 19/19 | 19 | 19 | 19 | 19 |
| small 0.6× | 19/19 | 19 | 19 | 19 | 19 |

**Honesty caveat:** renderer and recogniser share geometry assumptions
(ellipse heads at staff-spacing scale, diatonic rows), so this measures
pipeline correctness and degradation robustness, *not* real-engraving
accuracy. Skew duration errors are false augmentation dots from rotation
artefacts. Real scans (actual sheet music, public-domain editions)
are the next corpus; expect the first big accuracy drop there, at symbol
classification and dense notation.

**External OMR benchmark: not run.** oemer install failed first on /tmp
space (pip + onnxruntime-gpu/opencv), and the downloaded wheel then failed
the environment's execution-risk check, so it was not installed or run.
Audiveris/homr not attempted (desktop/Java and ~146 MB weights + Python ML
stack; also reference-only by design here). Numbers above are milfolhas-only.

## Prototype (this directory)

Pure Go, stdlib only, own `go.mod` (`github.com/LaPingvino/milfolhas`),
AGPL `LICENSE`, `README.md`, `NOTICE.md`.

- `omr/` — Otsu binarise → projection-profile deskew (±2.5°) → staff
  detection by row projection → 2× upscale for small scans, erosion for
  blurred scans → notehead template match (filled/hollow, staff-line rows
  excluded, clef-zone exclusion) → pitch from staff position → stem/beam/dot
  durations → accidental presence flagged as text uncertainty → remaining
  components reported as barline/unknown symbols with bboxes.
- `cmd/omrproto` — native CLI (ABC or JSON). `cmd/wasm` — browser entry:
  `helipadOMR(Uint8Array)` → JSON `{result, abc}`.
- Tests: synthetic in-test score (pitch+duration incl. beamed eighths, half
  note) and blank-page test; removing staff detection/template/duration
  logic fails them. Gate run: `gofmt`, `go vet ./...`, `go test ./...` —
  all green (2026-12-27). No linter beyond vet available/configured yet.

Does: monophonic treble, quarters/eighths(beamed)/sixteenths(beamed)/
halves/wholes/dotted, ledger lines, accidental *presence*, unknown-symbol
reporting, deskew, degraded-scan robustness above.
Doesn't: clef/key/time reading (treble + 4/4 assumed and warned),
accidental classification (sharp/flat/natural), rests, flags, ties/slurs,
chords, polyphony, grand staff, lyrics/dynamics, MusicXML output (ABC only).

## Browser/WASM budget (measured)

- `milfolhas.wasm`: 3,557,644 bytes, **990,071 bytes gzipped** (`-ldflags
  "-s -w"`), plus Go's `wasm_exec.js` ≈17 KB. Lazy-load on first music-OCR
  use; comparable to tesseract.js language data, far below homr weights.
- Runtime: ~1.0 s native for a 1600×1050 two-system page on this VM
  (template scan dominates); browser WASM typically 1.5–3× native, so
  budget ~2–3 s/page, in a worker so the screen reader stays responsive.
  Memory: a few image-sized buffers, tens of MB worst case.
- Optimisation headroom if needed: integral-image template scoring,
  candidate pruning by component analysis, TinyGo (size) — none needed yet.

## Accessibility of the flow

File in → ABC draft in an editable textarea (uncertain notes carry
`% uncertain:` text comments; JSON carries per-note `uncertain` strings and
unknown-symbol positions) → the musician edits by ear/braille → braille music.
No colour-only signalling anywhere; warnings are plain text. This edit step
is load-bearing: OMR errors she can hear and fix beat silent wrong braille.

## Next fractal steps

1. Real-scan corpus (public-domain monophonic pages + the kind of music
   helipad users actually read, with their say-so) and re-score; fix what actually breaks first.
2. Symbol classification: clefs, key/time signatures, accidental type,
   rests, flags — template matching against Bravura-rendered glyphs (OFL)
   before any ML.
3. MusicXML output alongside ABC; bar/measure validation (beats per bar as
   an error-correcting check, surfaced as text).
4. Chords → two voices → piano grand staff → lyrics (text OCR reuse).
5. Only if classical geometry plateaus on real scans: small lazy-loaded
   ONNX symbol classifier (oemer-architecture-inspired, own training data
   from Bravura renders + public-domain scores), licence-checked.
6. helipad integration as separate WASM component with AGPL notices.
