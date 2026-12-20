package main

import (
	"encoding/json"
	"fmt"
	"math"
)

type point []float64
type ring []point
type polygon []ring
type multiPolygon []polygon

type rawGeometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

type geometry struct {
	Type         string
	Point        point
	Polygon      polygon
	MultiPolygon multiPolygon
}

func parseGeometry(raw rawGeometry) (geometry, error) {
	g := geometry{Type: raw.Type}
	var err error
	switch raw.Type {
	case "Point":
		err = json.Unmarshal(raw.Coordinates, &g.Point)
	case "Polygon":
		err = json.Unmarshal(raw.Coordinates, &g.Polygon)
	case "MultiPolygon":
		err = json.Unmarshal(raw.Coordinates, &g.MultiPolygon)
	default:
		return geometry{}, fmt.Errorf("unsupported geometry type %q", raw.Type)
	}
	if err != nil {
		return geometry{}, fmt.Errorf("decode %s: %w", raw.Type, err)
	}
	return g, nil
}

func roundValue(v float64) float64 {
	return math.RoundToEven(v*1000) / 1000
}

func roundPoint(p point) point {
	out := make(point, len(p))
	for i, v := range p {
		out[i] = roundValue(v)
	}
	return out
}

func roundRing(r ring) ring {
	out := make(ring, len(r))
	for i, p := range r {
		out[i] = roundPoint(p)
	}
	return out
}

func roundPolygon(p polygon) polygon {
	out := make(polygon, len(p))
	for i, r := range p {
		out[i] = roundRing(r)
	}
	return out
}

func roundMultiPolygon(mp multiPolygon) multiPolygon {
	out := make(multiPolygon, len(mp))
	for i, p := range mp {
		out[i] = roundPolygon(p)
	}
	return out
}

func (g geometry) roundedCoordinates() any {
	switch g.Type {
	case "Point":
		return roundPoint(g.Point)
	case "Polygon":
		return roundPolygon(g.Polygon)
	case "MultiPolygon":
		return roundMultiPolygon(g.MultiPolygon)
	default:
		return nil
	}
}

func ringArea(r ring) float64 {
	var area float64
	for i := range r {
		x1, y1 := r[i][0], r[i][1]
		x2, y2 := r[(i+1)%len(r)][0], r[(i+1)%len(r)][1]
		area += x1*y2 - x2*y1
	}
	return area / 2
}

func centroidPolygon(p polygon) (float64, float64) {
	if len(p) == 0 || len(p[0]) == 0 {
		return 0, 0
	}
	r := p[0]
	area := ringArea(r)
	if math.Abs(area) < 1e-12 {
		var x, y float64
		for _, pt := range r {
			x += pt[0]
			y += pt[1]
		}
		return x / float64(len(r)), y / float64(len(r))
	}
	var x, y float64
	for i := range r {
		x1, y1 := r[i][0], r[i][1]
		x2, y2 := r[(i+1)%len(r)][0], r[(i+1)%len(r)][1]
		cross := x1*y2 - x2*y1
		x += (x1 + x2) * cross
		y += (y1 + y2) * cross
	}
	return x / (6 * area), y / (6 * area)
}

func centroidGeometry(g geometry) (float64, float64) {
	if g.Type == "MultiPolygon" {
		var largest polygon
		for _, p := range g.MultiPolygon {
			if largest == nil || math.Abs(ringArea(p[0])) > math.Abs(ringArea(largest[0])) {
				largest = p
			}
		}
		return centroidPolygon(largest)
	}
	return centroidPolygon(g.Polygon)
}

func inRing(x, y float64, r ring) bool {
	inside := false
	j := len(r) - 1
	for i := range r {
		xi, yi := r[i][0], r[i][1]
		xj, yj := r[j][0], r[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

func inPolygon(x, y float64, p polygon) bool {
	if len(p) == 0 {
		return false
	}
	if !inRing(x, y, p[0]) {
		return false
	}
	for _, hole := range p[1:] {
		if inRing(x, y, hole) {
			return false
		}
	}
	return true
}

func inGeometry(x, y float64, g geometry) bool {
	switch g.Type {
	case "Polygon":
		return inPolygon(x, y, g.Polygon)
	case "MultiPolygon":
		for _, p := range g.MultiPolygon {
			if inPolygon(x, y, p) {
				return true
			}
		}
	}
	return false
}
