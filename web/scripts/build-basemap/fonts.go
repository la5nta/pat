package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

const (
	fontSourceURL = "https://raw.githubusercontent.com/notofonts/noto-fonts/ffebf8c1ee449e544955a7e813c54f9b73848eac/hinted/ttf/NotoSans/NotoSans-Regular.ttf"

	fontSize    = 24
	sdfBuffer   = 3
	sdfRadius   = 8
	sdfCutoff   = 0.25
	flatTol     = 0.05
	flatDepth   = 12
	maxGlyphDim = 256
)

type sdfPoint struct {
	x, y float64
}

type glyph struct {
	id            uint32
	width, height uint32
	left, top     int32
	advance       uint32
	bitmap        []byte
}

func appendVarint(dst []byte, v uint64) []byte {
	return binary.AppendUvarint(dst, v)
}

func encodeVarintField(dst []byte, num int, v uint64) []byte {
	dst = appendVarint(dst, uint64(num<<3))
	return appendVarint(dst, v)
}

func encodeSVarintField(dst []byte, num int, v int64) []byte {
	return encodeVarintField(dst, num, uint64((v<<1)^(v>>63)))
}

func encodeBytesField(dst []byte, num int, data []byte) []byte {
	dst = appendVarint(dst, uint64(num<<3|2))
	dst = appendVarint(dst, uint64(len(data)))
	return append(dst, data...)
}

func collectLabelCodepoints(dir string) (map[rune]bool, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.geojson"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no GeoJSON files in %s", dir)
	}
	codepoints := make(map[rune]bool)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var collection struct {
			Features []struct {
				Properties map[string]any `json:"properties"`
			} `json:"features"`
		}
		if err := json.Unmarshal(data, &collection); err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		for _, feature := range collection.Features {
			for _, value := range feature.Properties {
				text, ok := value.(string)
				if !ok {
					continue
				}
				for _, r := range text {
					codepoints[r] = true
				}
			}
		}
	}
	return codepoints, nil
}

// addPrintableASCII adds the characters that may appear in labels generated at
// runtime (RMS callsigns, cluster counts) rather than in the basemap GeoJSON.
func addPrintableASCII(codepoints map[rune]bool) {
	for r := range unicode.MaxASCII {
		if unicode.IsPrint(r) {
			codepoints[r] = true
		}
	}
}

func fetchFont() ([]byte, error) {
	resp, err := httpClient.Get(fontSourceURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", fontSourceURL, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func closeRing(ring []sdfPoint) []sdfPoint {
	if len(ring) == 0 {
		return ring
	}
	first, last := ring[0], ring[len(ring)-1]
	if first != last {
		ring = append(ring, first)
	}
	return ring
}

func distanceToLine(p, a, b sdfPoint) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	lengthSq := dx*dx + dy*dy
	if lengthSq == 0 {
		return math.Hypot(p.x-a.x, p.y-a.y)
	}
	return math.Abs(dy*p.x-dx*p.y+b.x*a.y-b.y*a.x) / math.Sqrt(lengthSq)
}

func midpoint(a, b sdfPoint) sdfPoint {
	return sdfPoint{(a.x + b.x) / 2, (a.y + b.y) / 2}
}

func flattenQuad(out []sdfPoint, p0, c, p1 sdfPoint, depth int) []sdfPoint {
	if depth == 0 || distanceToLine(c, p0, p1) <= flatTol {
		return append(out, p1)
	}
	p01 := midpoint(p0, c)
	p12 := midpoint(c, p1)
	p := midpoint(p01, p12)
	out = flattenQuad(out, p0, p01, p, depth-1)
	return flattenQuad(out, p, p12, p1, depth-1)
}

func flattenCube(out []sdfPoint, p0, c1, c2, p1 sdfPoint, depth int) []sdfPoint {
	if depth == 0 || math.Max(distanceToLine(c1, p0, p1), distanceToLine(c2, p0, p1)) <= flatTol {
		return append(out, p1)
	}
	p01 := midpoint(p0, c1)
	p12 := midpoint(c1, c2)
	p23 := midpoint(c2, p1)
	p012 := midpoint(p01, p12)
	p123 := midpoint(p12, p23)
	p := midpoint(p012, p123)
	out = flattenCube(out, p0, p01, p012, p, depth-1)
	return flattenCube(out, p, p123, p23, p1, depth-1)
}

func segmentsToRings(segments sfnt.Segments) [][]sdfPoint {
	var rings [][]sdfPoint
	var ring []sdfPoint
	flush := func() {
		if len(ring) > 0 {
			rings = append(rings, closeRing(ring))
			ring = nil
		}
	}
	for _, seg := range segments {
		switch seg.Op {
		case sfnt.SegmentOpMoveTo:
			flush()
			ring = append(ring, sdfPoint{
				x: float64(seg.Args[0].X) / 64,
				y: -float64(seg.Args[0].Y) / 64,
			})
		case sfnt.SegmentOpLineTo:
			ring = append(ring, sdfPoint{
				x: float64(seg.Args[0].X) / 64,
				y: -float64(seg.Args[0].Y) / 64,
			})
		case sfnt.SegmentOpQuadTo:
			if len(ring) == 0 {
				continue
			}
			ctrl := sdfPoint{x: float64(seg.Args[0].X) / 64, y: -float64(seg.Args[0].Y) / 64}
			to := sdfPoint{x: float64(seg.Args[1].X) / 64, y: -float64(seg.Args[1].Y) / 64}
			p0 := ring[len(ring)-1]
			ring = flattenQuad(ring, p0, ctrl, to, flatDepth)
		case sfnt.SegmentOpCubeTo:
			if len(ring) == 0 {
				continue
			}
			c1 := sdfPoint{x: float64(seg.Args[0].X) / 64, y: -float64(seg.Args[0].Y) / 64}
			c2 := sdfPoint{x: float64(seg.Args[1].X) / 64, y: -float64(seg.Args[1].Y) / 64}
			to := sdfPoint{x: float64(seg.Args[2].X) / 64, y: -float64(seg.Args[2].Y) / 64}
			p0 := ring[len(ring)-1]
			ring = flattenCube(ring, p0, c1, c2, to, flatDepth)
		}
	}
	flush()
	return rings
}

func isLeft(a, b, p sdfPoint) float64 {
	return (b.x-a.x)*(p.y-a.y) - (p.x-a.x)*(b.y-a.y)
}

func windingNumber(ring []sdfPoint, p sdfPoint) int {
	wn := 0
	for i := 0; i+1 < len(ring); i++ {
		a, b := ring[i], ring[i+1]
		if a.y <= p.y {
			if b.y > p.y && isLeft(a, b, p) > 0 {
				wn++
			}
		} else if b.y <= p.y && isLeft(a, b, p) < 0 {
			wn--
		}
	}
	return wn
}

func pointInRings(rings [][]sdfPoint, p sdfPoint) bool {
	wn := 0
	for _, ring := range rings {
		wn += windingNumber(ring, p)
	}
	return wn != 0
}

func squaredDistanceToSegment(p, a, b sdfPoint) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	lengthSq := dx*dx + dy*dy
	if lengthSq == 0 {
		ax, ay := p.x-a.x, p.y-a.y
		return ax*ax + ay*ay
	}
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / lengthSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	px, py := a.x+t*dx, a.y+t*dy
	dx, dy = p.x-px, p.y-py
	return dx*dx + dy*dy
}

func distanceToRings(rings [][]sdfPoint, p sdfPoint) float64 {
	var segments [][2]sdfPoint
	for _, ring := range rings {
		for i := 0; i+1 < len(ring); i++ {
			segments = append(segments, [2]sdfPoint{ring[i], ring[i+1]})
		}
	}
	limit := float64(sdfRadius * sdfRadius)
	best := math.Inf(1)
	for _, seg := range segments {
		if d := squaredDistanceToSegment(p, seg[0], seg[1]); d < best && d < limit {
			best = d
		}
	}
	if math.IsInf(best, 1) {
		return math.Inf(1)
	}
	return math.Sqrt(best)
}

func renderGlyph(glyphID uint32, rawSegments sfnt.Segments, advance int, ascender int) (glyph, error) {
	g := glyph{id: glyphID, advance: uint32(advance)}
	rings := segmentsToRings(rawSegments)
	if len(rings) == 0 {
		g.top = int32(-ascender)
		return g, nil
	}

	xmin, ymin := math.Inf(1), math.Inf(1)
	xmax, ymax := math.Inf(-1), math.Inf(-1)
	for _, ring := range rings {
		for _, p := range ring {
			if p.x < xmin {
				xmin = p.x
			}
			if p.x > xmax {
				xmax = p.x
			}
			if p.y < ymin {
				ymin = p.y
			}
			if p.y > ymax {
				ymax = p.y
			}
		}
	}
	xmin = math.Round(xmin)
	ymin = math.Round(ymin)
	xmax = math.Round(xmax)
	ymax = math.Round(ymax)
	if xmax-xmin == 0 || ymax-ymin == 0 {
		g.top = int32(-ascender)
		return g, nil
	}
	if xmax-xmin > maxGlyphDim || ymax-ymin > maxGlyphDim {
		return glyph{}, fmt.Errorf("glyph U+%04X exceeds maximum dimensions", glyphID)
	}

	for _, ring := range rings {
		for i := range ring {
			ring[i].x = ring[i].x - xmin + sdfBuffer
			ring[i].y = ring[i].y - ymin + sdfBuffer
		}
	}

	width := int(xmax - xmin)
	height := int(ymax - ymin)
	g.left = int32(math.Max(math.Min(xmin, maxGlyphDim), -maxGlyphDim))
	g.top = int32(math.Max(math.Min(ymax, maxGlyphDim), -maxGlyphDim)) - int32(ascender)
	g.width = uint32(width)
	g.height = uint32(height)

	bufferedWidth := width + 2*sdfBuffer
	bufferedHeight := height + 2*sdfBuffer
	bitmap := make([]byte, bufferedWidth*bufferedHeight)
	const offset = 0.5
	const radiusBy256 = 256 / sdfRadius
	for y := range bufferedHeight {
		for x := range bufferedWidth {
			ypos := bufferedHeight - y - 1
			pt := sdfPoint{x: float64(x) + offset, y: float64(y) + offset}
			d := distanceToRings(rings, pt) * radiusBy256
			if pointInRings(rings, pt) {
				d = -d
			}
			d += sdfCutoff * 256
			var n int
			switch {
			case d > 255:
				n = 255
			case d < 0:
				n = 0
			default:
				n = int(d)
			}
			bitmap[ypos*bufferedWidth+x] = byte(255 - n)
		}
	}
	g.bitmap = bitmap
	return g, nil
}

func encodeGlyph(g glyph) []byte {
	var out []byte
	out = encodeVarintField(out, 1, uint64(g.id))
	if g.width > 0 {
		out = encodeBytesField(out, 2, g.bitmap)
	}
	out = encodeVarintField(out, 3, uint64(g.width))
	out = encodeVarintField(out, 4, uint64(g.height))
	out = encodeSVarintField(out, 5, int64(g.left))
	out = encodeSVarintField(out, 6, int64(g.top))
	out = encodeVarintField(out, 7, uint64(g.advance))
	return out
}

func writeRange(outDir string, rangeName string, glyphs []glyph) error {
	var inner []byte
	inner = encodeBytesField(inner, 1, []byte("Sans Regular"))
	inner = encodeBytesField(inner, 2, []byte(rangeName))
	for _, g := range glyphs {
		inner = encodeBytesField(inner, 3, encodeGlyph(g))
	}
	out := encodeBytesField(nil, 1, inner)
	path := filepath.Join(outDir, rangeName+".pbf")
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s.pbf: %d glyphs, %d bytes\n", rangeName, len(glyphs), len(out))
	return nil
}

func fontDir(basemapDir string) string {
	return filepath.Join(filepath.Dir(basemapDir), "fonts", "Noto Sans Regular")
}

func generateFonts(basemapDir string) error {
	outDir := fontDir(basemapDir)
	if err := os.RemoveAll(outDir); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	codepoints, err := collectLabelCodepoints(basemapDir)
	if err != nil {
		return err
	}
	addPrintableASCII(codepoints)
	fontData, err := fetchFont()
	if err != nil {
		return err
	}
	sf, err := sfnt.Parse(fontData)
	if err != nil {
		return err
	}
	var buf sfnt.Buffer
	metrics, err := sf.Metrics(&buf, fixed.I(fontSize), font.HintingNone)
	if err != nil {
		return err
	}
	ascender := int(math.Round(float64(metrics.Ascent) / 64))

	byRange := make(map[int][]rune)
	for r := range codepoints {
		start := (int(r) / 256) * 256
		byRange[start] = append(byRange[start], r)
	}
	starts := slices.Sorted(maps.Keys(byRange))

	for _, start := range starts {
		rangeName := fmt.Sprintf("%d-%d", start, start+255)
		runes := byRange[start]
		slices.Sort(runes)
		glyphs := make([]glyph, 0, len(runes))
		for _, r := range runes {
			idx, err := sf.GlyphIndex(&buf, r)
			if err != nil {
				return fmt.Errorf("glyph index U+%04X: %w", r, err)
			}
			if idx == 0 {
				return fmt.Errorf("font lacks glyph U+%04X (%q)", r, r)
			}
			advance, err := sf.GlyphAdvance(&buf, idx, fixed.I(fontSize), font.HintingNone)
			if err != nil {
				return fmt.Errorf("glyph advance U+%04X: %w", r, err)
			}
			segments, err := sf.LoadGlyph(&buf, idx, fixed.I(fontSize), nil)
			if err != nil {
				return fmt.Errorf("glyph load U+%04X: %w", r, err)
			}
			g, err := renderGlyph(uint32(r), segments, int(advance)/64, ascender)
			if err != nil {
				return err
			}
			glyphs = append(glyphs, g)
		}
		if err := writeRange(outDir, rangeName, glyphs); err != nil {
			return err
		}
	}
	return nil
}
