# milfolhas

Browser-native optical music recognition (OMR) in Go, compiled to WebAssembly
for [helipad](https://github.com/LaPingvino/helipad): printed sheet music in,
editable ABC (later MusicXML) out, then braille music — for a blind musician
using a screen reader and braille display. The score image never leaves the
browser; no desktop install, no server.

Name chosen by Joop Kiefte, 2026-12-27. Home:
`github.com/LaPingvino/milfolhas`.

## Licence boundary

milfolhas is **AGPL-3.0** (Joop, 2026-12-27: "this must be clearly available
to anyone"), deliberately a separate module/repo from MIT helipad and InQuire.
helipad loads it as a distinct WASM component with licence notices; MIT code
does not absorb AGPL code. See `LICENSE` and `NOTICE.md` (provenance).

## Design target

- Pure Go, stdlib only (`image`, `math`, …), WASM-safe, no cgo, no model
  files in v0. Any future model: small, lazy-loaded, licence-clean.
- Fractalic scope: monophonic single-staff clean print first; then clefs,
  key/time signatures, accidentals classified, rests, flags, ties, chords,
  polyphony, piano grand staff, lyrics.
- Accessibility of the flow: file in → editable ABC/MusicXML in a textarea →
  braille music. Uncertainty is surfaced as **text** (ABC `% uncertain:`
  comments + JSON `uncertain` fields), never colour-only. Unknown symbols are
  reported with position, never silently dropped.
- Reference implementations: Audiveris and homr (AGPL — behaviour reference),
  oemer (MIT — reusable with attribution, dataset provenance caveats).
  No code copied from any of them in v0; see `NOTICE.md`.

## v0 pipeline

Otsu binarise → projection-profile deskew → staff-line detection (row
projection) → small-scan upscale / blurred-scan erosion → notehead template
matching at staff-spacing scale (filled/hollow ellipse, staff-line rows
excluded) → pitch from staff position (treble assumed, flagged) →
stem/beam/dot duration heuristics → accidental presence flagged (not yet
classified) → other components reported as barline/unknown symbols.

Known v0 limits: treble only; clef/key/time not read; accidentals flagged
not classified; no rests/flags/ties/chords/polyphony; dense notation and
real engraved fonts untested (synthetic corpus only — see `REPORT.md`).

## Try it

Demo (GitHub Pages, WASM built by GitHub Actions from this repo):
https://lapingvino.github.io/milfolhas/ — drop a score image or try the
sample; the image never leaves your browser.

## Use

```sh
go test ./...
go run ./cmd/omrproto corpus/clean.png        # ABC draft
go run ./cmd/omrproto -json corpus/clean.png  # structured notes + uncertainty
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o milfolhas.wasm ./cmd/wasm
```

In the browser, `helipadOMR(Uint8Array)` (PNG/JPEG bytes) returns a JSON
string `{result, abc}`.

Corpus: `python3 scripts/render_corpus.py`, score: `go build -o /tmp/omrproto ./cmd/omrproto && python3 scripts/score.py`. Findings and numbers: `REPORT.md`.
