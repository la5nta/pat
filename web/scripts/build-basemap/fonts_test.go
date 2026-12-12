package main

import (
	"testing"
	"unicode"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestAddPrintableASCII(t *testing.T) {
	codepoints := map[rune]bool{'é': true}
	addPrintableASCII(codepoints)
	for r := range unicode.MaxASCII {
		if got, want := codepoints[r], unicode.IsPrint(r); got != want {
			t.Errorf("U+%04X (%q): present = %t, want %t", r, r, got, want)
		}
	}
	if !codepoints['é'] {
		t.Error("existing codepoint was removed")
	}
	if codepoints['\n'] {
		t.Error("non-printable ASCII should not be added")
	}
}

func pt(x, y int) fixed.Point26_6 {
	return fixed.Point26_6{X: fixed.I(x), Y: fixed.I(y)}
}

func TestSegmentsToRingsKeepsCurveStart(t *testing.T) {
	segments := sfnt.Segments{
		{Op: sfnt.SegmentOpMoveTo, Args: [3]fixed.Point26_6{pt(0, 0)}},
		{Op: sfnt.SegmentOpQuadTo, Args: [3]fixed.Point26_6{pt(5, 10), pt(10, 0)}},
		{Op: sfnt.SegmentOpLineTo, Args: [3]fixed.Point26_6{pt(10, 10)}},
	}
	rings := segmentsToRings(segments)
	if len(rings) != 1 {
		t.Fatalf("got %d rings, want 1", len(rings))
	}
	ring := rings[0]
	if len(ring) < 4 {
		t.Fatalf("ring has %d points, want at least 4", len(ring))
	}
	if ring[0] != (sdfPoint{0, 0}) {
		t.Fatalf("ring starts at %+v, want curve start (0,0)", ring[0])
	}
	if last := ring[len(ring)-1]; last != (sdfPoint{0, 0}) {
		t.Fatalf("ring ends at %+v, want closed at (0,0)", last)
	}
}

func TestPointInRingsWinding(t *testing.T) {
	square := func(x0, y0, x1, y1 float64, clockwise bool) []sdfPoint {
		if clockwise {
			return closeRing([]sdfPoint{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}})
		}
		return closeRing([]sdfPoint{{x0, y0}, {x0, y1}, {x1, y1}, {x1, y0}})
	}
	p := sdfPoint{5, 5}

	// Overlapping contours with the same winding are filled (nonzero rule).
	if !pointInRings([][]sdfPoint{square(0, 0, 6, 6, true), square(4, 4, 10, 10, true)}, p) {
		t.Fatal("overlapping same-direction contours should be inside")
	}
	// Opposite windings cancel to form a hole.
	if pointInRings([][]sdfPoint{square(0, 0, 10, 10, true), square(2, 2, 8, 8, false)}, p) {
		t.Fatal("opposite-direction inner contour should be a hole")
	}
}
