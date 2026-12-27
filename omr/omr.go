// Package omr is a clean-room, pure-Go (stdlib only, WASM-safe) optical
// music recognition prototype for helipad: printed monophonic single-staff
// scores in, editable ABC + structured notes with textual uncertainty out.
//
// Licence: AGPL-3.0 (see ../LICENSE, ../NOTICE.md). This module is kept
// separate from MIT helipad/InQuire on purpose; helipad loads it as a
// distinct WASM component.
//
// v0 pipeline (classical geometry, Audiveris-style in spirit — template
// noteheads — but no code copied from Audiveris/homr/oemer):
//
//	Otsu binarise -> staff-line row projection -> notehead template match
//	(filled/hollow ellipse, scale = staff spacing) -> pitch from staff
//	position (treble assumed, flagged) -> stem/beam/dot duration heuristics
//	-> other components reported as unknown symbols, never silently dropped.
package omr

import (
	"fmt"
	"image"
	"math"
	"sort"
	"strings"
)

type Note struct {
	Name       string  `json:"name"` // diatonic letter, e.g. "F"
	Octave     int     `json:"octave"`
	Step       int     `json:"step"` // diatonic steps above E4 (bottom treble line)
	Beats      float64 `json:"beats"`
	Accidental string  `json:"accidental,omitempty"` // "?" = present but unclassified in v0
	X          int     `json:"x"`
	Y          int     `json:"y"`
	System     int     `json:"system"`
	Confidence float64 `json:"confidence"`
	Uncertain  string  `json:"uncertain,omitempty"` // screen-reader text, never colour-only
}

type Symbol struct {
	Kind   string `json:"kind"` // barline | unknown
	X, Y   int
	W, H   int
	System int `json:"system"`
}

type Staff struct {
	Top       int     `json:"top"`
	Bottom    int     `json:"bottom"`
	Spacing   float64 `json:"spacing"`
	Thickness int     `json:"thickness"`
	Lines     []int   `json:"lines"`
	Left      int     `json:"left"` // x where staff lines start (clef zone)
}

type Result struct {
	Staves   []Staff  `json:"staves"`
	Notes    []Note   `json:"notes"`
	Symbols  []Symbol `json:"symbols"`
	Warnings []string `json:"warnings"`
}

type bin struct {
	w, h int
	ink  []bool
}

func (b *bin) at(x, y int) bool {
	if x < 0 || y < 0 || x >= b.w || y >= b.h {
		return false
	}
	return b.ink[y*b.w+x]
}

type grayImg struct {
	w, h int
	pix  []uint8
}

func toGray(img image.Image) *grayImg {
	bd := img.Bounds()
	g := &grayImg{w: bd.Dx(), h: bd.Dy(), pix: make([]uint8, bd.Dx()*bd.Dy())}
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			r, gg, bl, _ := img.At(bd.Min.X+x, bd.Min.Y+y).RGBA()
			g.pix[y*g.w+x] = uint8((299*(r>>8) + 587*(gg>>8) + 114*(bl>>8)) / 1000)
		}
	}
	return g
}

// estimateSkew maximises horizontal-projection sharpness over ink pixels:
// staff lines align into few rows exactly when the angle is right.
func estimateSkew(b *bin) float64 {
	type pt struct{ x, y float64 }
	var pts []pt
	for y := 0; y < b.h; y += 2 {
		for x := 0; x < b.w; x += 2 {
			if b.at(x, y) {
				pts = append(pts, pt{float64(x - b.w/2), float64(y - b.h/2)})
			}
		}
	}
	if len(pts) < 200 {
		return 0
	}
	best, bestScore := 0.0, -1.0
	for deg := -2.5; deg <= 2.5; deg += 0.1 {
		a := deg * math.Pi / 180
		sin, cos := math.Sin(a), math.Cos(a)
		rows := map[int]int{}
		for _, p := range pts {
			rows[int(math.Round(-p.x*sin+p.y*cos))]++
		}
		score := 0.0
		for _, c := range rows {
			score += float64(c * c)
		}
		if score > bestScore {
			best, bestScore = deg, score
		}
	}
	return best
}

func (g *grayImg) rotate(deg float64) *grayImg {
	a := deg * math.Pi / 180
	sin, cos := math.Sin(a), math.Cos(a)
	out := &grayImg{w: g.w, h: g.h, pix: make([]uint8, g.w*g.h)}
	for i := range out.pix {
		out.pix[i] = 255
	}
	cx, cy := float64(g.w)/2, float64(g.h)/2
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			sx, sy := cx+dx*cos-dy*sin, cy+dx*sin+dy*cos
			ix, iy := int(math.Round(sx)), int(math.Round(sy))
			if ix >= 0 && iy >= 0 && ix < g.w && iy < g.h {
				out.pix[y*g.w+x] = g.pix[iy*g.w+ix]
			}
		}
	}
	return out
}

func binarizeGray(g *grayImg) *bin {
	w, h := g.w, g.h
	gray := g.pix
	var hist [256]int
	for _, v := range gray {
		hist[v]++
	}
	// Otsu threshold.
	total := float64(w * h)
	sum := 0.0
	for i, c := range hist {
		sum += float64(i * c)
	}
	var sumB, wB, best, thr float64
	for i, c := range hist {
		wB += float64(c)
		if wB == 0 {
			continue
		}
		wF := total - wB
		if wF == 0 {
			break
		}
		sumB += float64(i * c)
		mB, mF := sumB/wB, (sum-sumB)/wF
		if between := wB * wF * (mB - mF) * (mB - mF); between > best {
			best, thr = between, float64(i)
		}
	}
	b := &bin{w: w, h: h, ink: make([]bool, w*h)}
	for i, v := range gray {
		b.ink[i] = float64(v) <= thr
	}
	return b
}

// DetectStaves finds 5-line staff systems by horizontal ink projection.
func DetectStaves(b *bin) []Staff {
	rowInk := make([]int, b.h)
	for y := 0; y < b.h; y++ {
		for x := 0; x < b.w; x++ {
			if b.at(x, y) {
				rowInk[y]++
			}
		}
	}
	// A staff line spans a large fraction of the page width.
	minRun := b.w * 35 / 100
	type band struct{ y0, y1 int }
	var bands []band
	for y := 0; y < b.h; {
		if rowInk[y] < minRun {
			y++
			continue
		}
		y0 := y
		for y < b.h && rowInk[y] >= minRun {
			y++
		}
		bands = append(bands, band{y0, y - 1})
	}
	var staves []Staff
	for i := 0; i+4 < len(bands); {
		lines := make([]int, 5)
		thick := 0
		for j := 0; j < 5; j++ {
			lines[j] = (bands[i+j].y0 + bands[i+j].y1) / 2
			thick += bands[i+j].y1 - bands[i+j].y0 + 1
		}
		spacing := float64(lines[4]-lines[0]) / 4
		ok := spacing >= 6
		for j := 1; j < 5 && ok; j++ {
			ok = math.Abs(float64(lines[j]-lines[j-1])-spacing) <= math.Max(2, spacing*0.25)
		}
		if !ok {
			i++
			continue
		}
		left := b.w
		for _, ly := range lines {
			for x := 0; x < b.w; x++ {
				if b.at(x, ly) {
					left = min(left, x)
					break
				}
			}
		}
		staves = append(staves, Staff{Top: lines[0], Bottom: lines[4],
			Spacing: spacing, Thickness: thick / 5, Lines: lines, Left: left})
		i += 5
	}
	return staves
}

type head struct {
	x, y   int
	hollow bool
	score  float64
	system int
}

// templateHeads scores every pixel as a notehead centre: ink coverage inside
// an ellipse of staff-spacing scale, penalised by ink in the surrounding ring.
// Hollow heads score on ring-ink + empty interior instead.
func templateHeads(b *bin, st Staff, sys int) []head {
	s := st.Spacing
	rx, ry := 0.62*s, 0.44*s
	yLo := int(float64(st.Top) - 2.2*s)
	yHi := int(float64(st.Bottom) + 2.2*s)
	type cand struct {
		x, y   int
		hollow bool
		score  float64
	}
	var cands []cand
	// Head centres sit on diatonic positions (line/space); scan those rows
	// (plus a small refine offset) instead of every pixel row.
	var rows []int
	for k := -6; k <= 16; k++ {
		cy := int(math.Round(float64(st.Bottom) - float64(k)*s/2))
		if cy >= yLo && cy <= yHi {
			rows = append(rows, cy-2, cy, cy+2)
		}
	}
	for _, cy := range rows {
		for cx := int(rx) + 1; cx < b.w-int(rx)-1; cx += 2 {
			var inInk, inTot, ringInk, ringTot, coreInk, coreTot int
			for dy := -int(ry) - 2; dy <= int(ry)+2; dy++ {
				for dx := -int(rx) - 3; dx <= int(rx)+3; dx++ {
					// staff lines pass through heads; exclude line rows
					// from all coverage counts
					onLine := false
					for _, ly := range st.Lines {
						if math.Abs(float64(cy+dy-ly)) <= float64(st.Thickness) {
							onLine = true
						}
					}
					if onLine {
						continue
					}
					e := (float64(dx)/rx)*(float64(dx)/rx) + (float64(dy)/ry)*(float64(dy)/ry)
					ink := b.at(cx+dx, cy+dy)
					switch {
					case e <= 0.35:
						coreTot++
						if ink {
							coreInk++
						}
						fallthrough
					case e <= 1:
						inTot++
						if ink {
							inInk++
						}
					case e <= 2.1:
						ringTot++
						if ink {
							ringInk++
						}
					}
				}
			}
			if inTot == 0 || ringTot == 0 {
				continue
			}
			cover := float64(inInk) / float64(inTot)
			ring := float64(ringInk) / float64(ringTot)
			core := float64(coreInk) / float64(max(coreTot, 1))
			// Filled: solid ellipse, quiet ring. Stem touches one side, so
			// ring is never empty; keep the penalty modest.
			if sc := cover - 0.55*ring; cover > 0.82 && sc > 0.55 {
				cands = append(cands, cand{cx, cy, false, sc})
			}
			// Hollow: ink shell, empty core, ink at all four ellipse poles
			// (rejects digit/clef blobs that merely contain a white hole).
			pole := func(px, py int) bool {
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if b.at(px+dx, py+dy) {
							return true
						}
					}
				}
				return false
			}
			poles := pole(cx-int(0.95*rx), cy) && pole(cx+int(0.95*rx), cy) &&
				pole(cx, cy-int(0.95*ry)) && pole(cx, cy+int(0.95*ry))
			if sc := cover - 0.55*ring - 0.8*core; poles && cover > 0.38 && cover < 0.9 && core < 0.3 && sc > 0.20 {
				cands = append(cands, cand{cx, cy, true, sc})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	var heads []head
	for _, c := range cands {
		dup := false
		for _, hd := range heads {
			if math.Abs(float64(c.x-hd.x)) < 0.9*s && math.Abs(float64(c.y-hd.y)) < 0.9*s {
				dup = true
				break
			}
		}
		if !dup {
			heads = append(heads, head{c.x, c.y, c.hollow, c.score, sys})
		}
	}
	sort.Slice(heads, func(i, j int) bool { return heads[i].x < heads[j].x })
	return heads
}

// stemInfo looks for a vertical stem beside the head; returns direction
// (+1 up, -1 down, 0 none), stem x, and stem end y.
func stemInfo(b *bin, hd head, s float64) (dir, sx, endY int) {
	rx := int(0.62 * s)
	best := 0
	for _, candX := range []int{hd.x + rx - 1, hd.x + rx - 2, hd.x - rx + 1, hd.x - rx + 2} {
		for _, d := range []int{-1, 1} { // -1 up, +1 down in image coords
			run := 0
			y := hd.y
			for b.at(candX, y) || b.at(candX-1, y) || b.at(candX+1, y) {
				run++
				y += d
				if run > int(6*s) {
					break
				}
			}
			if run > best {
				best, sx, endY = run, candX, y-d
				if d < 0 {
					dir = 1
				} else {
					dir = -1
				}
			}
		}
	}
	if float64(best) < 1.8*s {
		return 0, 0, 0
	}
	return dir, sx, endY
}

// beamCount counts thick horizontal bands at the stem end (1=eighth, 2=16th).
func beamCount(b *bin, st Staff, sx, endY, dir int, s float64) int {
	// scan a window near the stem end for rows with a long horizontal run
	// through sx that is not a staff line (beams sit away from the head).
	count, inBand := 0, false
	y0, y1 := endY, endY
	if dir == 1 {
		y0 = endY - int(0.2*s)
		y1 = endY + int(1.2*s)
	} else {
		y0 = endY - int(1.2*s)
		y1 = endY + int(0.2*s)
	}
	for y := y0; y <= y1; y++ {
		onLine := false
		for _, ly := range st.Lines {
			if math.Abs(float64(y-ly)) <= float64(st.Thickness)+1 {
				onLine = true
			}
		}
		if onLine {
			inBand = false
			continue
		}
		run := 0
		for x := sx; b.at(x, y) && run < int(4*s); x++ {
			run++
		}
		for x := sx - 1; b.at(x, y) && run < int(4*s); x-- {
			run++
		}
		wide := float64(run) > 1.6*s
		if wide && !inBand {
			count++
		}
		inBand = wide
	}
	return count
}

func hasDot(b *bin, hd head, s float64) bool {
	// small filled blob right of the head, near head height
	for cy := hd.y - int(0.5*s); cy <= hd.y+int(0.5*s); cy++ {
		for cx := hd.x + int(0.9*s); cx <= hd.x+int(1.7*s); cx++ {
			if b.at(cx, cy) && b.at(cx+2, cy) && b.at(cx, cy+2) {
				// must be isolated: no ink continuing right (not a beam/stem)
				if !b.at(cx+int(0.5*s), cy) {
					return true
				}
			}
		}
	}
	return false
}

var letters = []string{"C", "D", "E", "F", "G", "A", "B"}

func Recognize(img image.Image) Result {
	g := toGray(img)
	b := binarizeGray(g)
	if skew := estimateSkew(b); math.Abs(skew) > 0.15 {
		// rotate by the negative of the ink's apparent tilt
		b = binarizeGray(g.rotate(skew))
	}
	staves := DetectStaves(b)
	if len(staves) > 0 && staves[0].Spacing < 14 {
		// small scan: upscale 2x (bilinear) so template geometry has
		// enough pixels per staff space
		up := &grayImg{w: g.w * 2, h: g.h * 2, pix: make([]uint8, g.w*2*g.h*2)}
		for y := 0; y < up.h; y++ {
			for x := 0; x < up.w; x++ {
				up.pix[y*up.w+x] = g.pix[(y/2)*g.w+x/2]
			}
		}
		g = up
		b = binarizeGray(g)
		staves = DetectStaves(b)
	}
	for _, st := range staves {
		if st.Thickness >= 4 {
			// blurred scan: ink has spread; one erosion pass restores
			// head/stem proportions before template matching
			eroded := &bin{w: b.w, h: b.h, ink: make([]bool, b.w*b.h)}
			for y := 1; y < b.h-1; y++ {
				for x := 1; x < b.w-1; x++ {
					eroded.ink[y*b.w+x] = b.at(x, y) && b.at(x-1, y) && b.at(x+1, y) && b.at(x, y-1) && b.at(x, y+1)
				}
			}
			b = eroded
			staves = DetectStaves(b)
			break
		}
	}
	res := Result{Staves: staves, Warnings: []string{
		"treble clef assumed (clef not yet classified)",
		"key signature and time signature not yet read; accidentals flagged, not classified",
	}}
	if len(staves) == 0 {
		res.Warnings = append(res.Warnings, "no staff system found")
		return res
	}
	for sys, st := range staves {
		s := st.Spacing
		cleaned := removeStaffLines(b, st)
		for _, hd := range templateHeads(b, st, sys) {
			if float64(hd.x-st.Left) < 4*s {
				continue // clef zone: clef/time-signature blobs are not heads
			}
			step := int(math.Round(float64(st.Bottom-hd.y) / (s / 2)))
			idx := 2 + step
			note := Note{
				Name: letters[((idx%7)+7)%7], Octave: 4 + floorDiv(idx, 7),
				Step: step, X: hd.x, Y: hd.y, System: sys,
				Confidence: math.Min(1, hd.score),
			}
			dir, sx, endY := stemInfo(b, hd, s)
			if !hd.hollow && dir == 0 {
				continue // filled head must have a stem; else clef/digit blob
			}
			switch {
			case hd.hollow && dir == 0:
				note.Beats = 4
			case hd.hollow:
				note.Beats = 2
			default:
				switch beamCount(b, st, sx, endY, dir, s) {
				case 0:
					note.Beats = 1
				case 1:
					note.Beats = 0.5
				default:
					note.Beats = 0.25
				}
			}
			if hasDot(b, hd, s) && note.Beats != 4 {
				note.Beats *= 1.5
			}
			// Accidental-shaped ink immediately left of the head?
			accInk := 0
			for y := hd.y - int(s); y <= hd.y+int(s); y++ {
				for x := hd.x - int(2.1*s); x <= hd.x-int(0.85*s); x++ {
					if cleaned.at(x, y) {
						accInk++
					}
				}
			}
			// subtract staff-line ink expectation
			if float64(accInk) > 0.18*s*s {
				note.Accidental = "?"
				note.Uncertain = strings.TrimSpace(note.Uncertain +
					" accidental present but sharp/flat/natural not yet classified")
			}
			res.Notes = append(res.Notes, note)
		}
		res.Symbols = append(res.Symbols, otherSymbols(cleaned, st, sys, res.Notes)...)
	}
	sort.Slice(res.Notes, func(i, j int) bool {
		if res.Notes[i].System != res.Notes[j].System {
			return res.Notes[i].System < res.Notes[j].System
		}
		return res.Notes[i].X < res.Notes[j].X
	})
	return res
}

// otherSymbols reports connected components that are not noteheads/stems:
// barlines classified, everything else honestly "unknown" with a bbox, so a
// screen-reader user hears that something is there instead of silence.
func otherSymbols(b *bin, st Staff, sys int, notes []Note) []Symbol {
	s := st.Spacing
	seen := make([]bool, b.w*b.h)
	var syms []Symbol
	yLo, yHi := st.Top-int(2.5*s), st.Bottom+int(2.5*s)
	for y := max(yLo, 0); y <= min(yHi, b.h-1); y++ {
		for x := 0; x < b.w; x++ {
			if !b.at(x, y) || seen[y*b.w+x] {
				continue
			}
			// flood fill
			minX, maxX, minY, maxY, area := x, x, y, y, 0
			stack := [][2]int{{x, y}}
			seen[y*b.w+x] = true
			for len(stack) > 0 {
				p := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				area++
				minX, maxX = min(minX, p[0]), max(maxX, p[0])
				minY, maxY = min(minY, p[1]), max(maxY, p[1])
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := p[0]+dx, p[1]+dy
						if nx >= 0 && ny >= max(yLo, 0) && nx < b.w && ny <= min(yHi, b.h-1) &&
							b.at(nx, ny) && !seen[ny*b.w+nx] {
							seen[ny*b.w+nx] = true
							stack = append(stack, [2]int{nx, ny})
						}
					}
				}
			}
			w, h := maxX-minX+1, maxY-minY+1
			if area < 8 {
				continue
			}
			// component contains a notehead -> note/stem/beam, already handled
			containsHead := false
			for _, n := range notes {
				if n.System == sys && n.X >= minX && n.X <= maxX && n.Y >= minY && n.Y <= maxY {
					containsHead = true
				}
			}
			if containsHead {
				continue
			}
			kind := "unknown"
			if float64(h) > 3.6*s && float64(w) < 0.5*s {
				kind = "barline"
			}
			syms = append(syms, Symbol{Kind: kind, X: minX, Y: minY, W: w, H: h, System: sys})
		}
	}
	return syms
}

// removeStaffLines clears line-band pixels whose vertical ink run is short
// (the line itself), preserving stems/heads that cross the line.
func removeStaffLines(b *bin, st Staff) *bin {
	out := &bin{w: b.w, h: b.h, ink: append([]bool(nil), b.ink...)}
	for _, ly := range st.Lines {
		for y := ly - st.Thickness; y <= ly+st.Thickness; y++ {
			for x := 0; x < b.w; x++ {
				if !b.at(x, y) {
					continue
				}
				run := 0
				for yy := y; b.at(x, yy); yy++ {
					run++
				}
				for yy := y - 1; b.at(x, yy); yy-- {
					run++
				}
				if run <= st.Thickness+3 {
					out.ink[y*b.w+x] = false
				}
			}
		}
	}
	return out
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// ABC renders an editable ABC-notation draft. Uncertain notes get a % comment
// on their own line so the uncertainty survives as text.
func (r Result) ABC() string {
	var sb strings.Builder
	sb.WriteString("X:1\nT:helipad OMR draft (check uncertain notes)\nM:4/4\nL:1/4\nK:C\n")
	cur := -1
	for _, n := range r.Notes {
		if n.System != cur {
			if cur >= 0 {
				sb.WriteString("|\n")
			}
			cur = n.System
		}
		if n.Uncertain != "" {
			fmt.Fprintf(&sb, "%% uncertain: %s%d at x=%d: %s\n", n.Name, n.Octave, n.X, n.Uncertain)
		}
		acc := ""
		if n.Accidental == "?" {
			acc = "^" // placeholder, flagged above; user edits in ABC
		}
		name := n.Name
		if n.Octave >= 5 {
			name = strings.ToLower(name)
		}
		suffix := ""
		switch n.Beats {
		case 4:
			suffix = "4"
		case 3:
			suffix = "3"
		case 2:
			suffix = "2"
		case 1.5:
			suffix = "3/2"
		case 1:
		case 0.5:
			suffix = "/2"
		case 0.25:
			suffix = "/4"
		default:
			suffix = fmt.Sprintf("%g", n.Beats)
		}
		fmt.Fprintf(&sb, "%s%s%s ", acc, name, suffix)
	}
	sb.WriteString("|\n")
	return sb.String()
}
