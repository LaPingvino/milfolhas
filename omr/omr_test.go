package omr

import (
	"image"
	"image/color"
	"testing"
)

// Synthetic staff drawn in-test (no fixture files): removing staff
// detection, template matching, or duration logic must fail these tests.
func drawScore() image.Image {
	img := image.NewGray(image.Rect(0, 0, 900, 400))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	black := color.Gray{0}
	s, top := 18, 120
	bottom := top + 4*s
	for i := 0; i < 5; i++ {
		y := top + i*s
		for x := 60; x < 840; x++ {
			img.Set(x, y, black)
			img.Set(x, y+1, black)
		}
	}
	note := func(x, step int, hollow bool) (sx, stemEnd int) {
		cy := bottom - step*s/2
		hw, hh := 11, 8
		for dy := -hh; dy <= hh; dy++ {
			for dx := -hw; dx <= hw; dx++ {
				e := float64(dx*dx)/float64(hw*hw) + float64(dy*dy)/float64(hh*hh)
				if e <= 1 && (!hollow || e > 0.45) {
					img.Set(x+dx, cy+dy, black)
				}
			}
		}
		sx = x + hw - 1
		stemEnd = cy - 61
		for y := stemEnd; y <= cy; y++ {
			for dx := 0; dx < 3; dx++ {
				img.Set(sx+dx, y, black)
			}
		}
		return sx, stemEnd
	}
	note(200, 0, false) // E4 quarter
	note(340, 4, false) // B4 quarter (stem up in this drawing)
	note(480, 2, true)  // G4 half
	sx1, e1 := note(620, 2, false)
	sx2, _ := note(740, 0, false)
	for y := e1; y <= bottom; y++ { // second stem extends up to the beam
		for dx := 0; dx < 3; dx++ {
			img.Set(sx2+dx, y, black)
		}
	}
	for y := e1 - 4; y <= e1+4; y++ { // beam joining the two eighths
		for x := sx1; x <= sx2+2; x++ {
			img.Set(x, y, black)
		}
	}
	return img
}

func TestRecognizeSynthetic(t *testing.T) {
	res := Recognize(drawScore())
	if len(res.Staves) != 1 {
		t.Fatalf("staves = %d, want 1", len(res.Staves))
	}
	want := []struct {
		name  string
		beats float64
	}{{"E", 1}, {"B", 1}, {"G", 2}, {"G", 0.5}, {"E", 0.5}}
	if len(res.Notes) != len(want) {
		t.Fatalf("notes = %d (%+v), want %d", len(res.Notes), res.Notes, len(want))
	}
	for i, w := range want {
		n := res.Notes[i]
		if n.Name != w.name || n.Beats != w.beats || n.Octave != 4 {
			t.Errorf("note %d = %s%d %g beats, want %s4 %g", i, n.Name, n.Octave, n.Beats, w.name, w.beats)
		}
	}
}

func TestNoStaffNoNotes(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 200, 200))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	res := Recognize(img)
	if len(res.Staves) != 0 || len(res.Notes) != 0 {
		t.Fatalf("blank page: staves=%d notes=%d, want 0/0", len(res.Staves), len(res.Notes))
	}
}
