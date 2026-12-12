// Command build-basemap generates the offline basemap GeoJSON and the subset
// Noto Sans Regular glyph PBFs used by Pat's map views.
//
// The output is committed to web/src/static/basemap and web/src/static/fonts
// and embedded by the web build. Previous generated output is deleted before
// regenerating. This command is only run manually when updating the map data;
// normal web builds do not need network access.
//
// Source data is Natural Earth (public domain), fetched from a pinned
// nvkelso/natural-earth-vector revision. Only the handful of properties the
// map style needs are kept, and coordinates are rounded to three decimals
// (~110 m), which is beyond the detail visible at the maximum zoom of these
// maps (z8). Glyphs are generated directly from the official Noto Sans
// Regular TTF fetched from a pinned notofonts/noto-fonts revision, using only
// the characters present in the generated labels.
//
// Run from the repository root:
//
//	go -C web/scripts run ./build-basemap
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Pinned Natural Earth revision used for the committed basemap assets.
const sourceRevision = "ca96624a56bd078437bca8184e78163e5039ad19"

const baseURL = "https://raw.githubusercontent.com/nvkelso/natural-earth-vector/" + sourceRevision + "/geojson/"

var httpClient = &http.Client{Timeout: 60 * time.Second}

type filterSpec map[string][]string

type maskSourceSpec struct {
	Source string
	Filter filterSpec
}

type sourceSpec struct {
	Name            string
	Source          string
	Keep            []string
	Filter          filterSpec
	MaxScalerank    *int
	SortBy          string
	PointFrom       []string
	PointMode       string
	LabelFrom       []string
	LandMask        []string
	LandMaskSources []maskSourceSpec
}

var sources = []sourceSpec{
	{
		Name:   "countries.geojson",
		Source: "ne_50m_admin_0_countries.geojson",
		Keep:   []string{"ADMIN", "ISO_A2"},
	},
	{
		Name:         "places.geojson",
		Source:       "ne_10m_populated_places.geojson",
		Keep:         []string{"NAME", "LABELRANK", "SCALERANK"},
		MaxScalerank: new(10),
		SortBy:       "SCALERANK",
	},
	// One label point per country. Labeling the country polygons directly makes
	// MapLibre repeat the name once per polygon part (e.g. three "NETHERLANDS"
	// labels), so use Natural Earth's label coordinates instead.
	{
		Name:      "country_labels.geojson",
		Source:    "ne_50m_admin_0_countries.geojson",
		Keep:      []string{"ADMIN", "LABELRANK"},
		PointFrom: []string{"LABEL_X", "LABEL_Y"},
		SortBy:    "LABELRANK",
	},
	// Physical island polygons for the 50m island fill. Island groups are
	// excluded because those region polygons can include sea between islands.
	{
		Name:   "island_polys.geojson",
		Source: "ne_50m_geography_regions_polys.geojson",
		Keep:   []string{"LABEL", "SCALERANK", "MIN_LABEL", "MAX_LABEL"},
		Filter: filterSpec{"FEATURECLA": {"Island"}},
		SortBy: "SCALERANK",
	},
	// 10m island labels, limited to labels whose point falls on 50m land
	// geometry, so names and drawn geometry stay at a similar detail level.
	// The mask still includes island-group regions so group labels such as
	// Svalbard remain available.
	{
		Name:      "island_labels.geojson",
		Source:    "ne_10m_geography_regions_polys.geojson",
		Keep:      []string{"LABEL", "SCALERANK", "MIN_LABEL", "MAX_LABEL"},
		LabelFrom: []string{"LABEL", "NAME"},
		Filter:    filterSpec{"FEATURECLA": {"Island", "Island group"}},
		PointMode: "centroid",
		LandMask:  []string{"countries.geojson"},
		LandMaskSources: []maskSourceSpec{{
			Source: "ne_50m_geography_regions_polys.geojson",
			Filter: filterSpec{"FEATURECLA": {"Island", "Island group"}},
		}},
		SortBy: "SCALERANK",
	},
}

type inputFeature struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Geometry   rawGeometry    `json:"geometry"`
}

type inputCollection struct {
	Type     string         `json:"type"`
	Features []inputFeature `json:"features"`
}

type outputGeometry struct {
	Type        string `json:"type"`
	Coordinates any    `json:"coordinates"`
}

type orderedProperties struct {
	keys   []string
	values map[string]any
}

func (p orderedProperties) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, key := range p.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		keyJSON, err := marshalNoEscape(key)
		if err != nil {
			return nil, err
		}
		buf.Write(keyJSON)
		buf.WriteByte(':')
		valueJSON, err := marshalNoEscape(p.values[key])
		if err != nil {
			return nil, err
		}
		buf.Write(valueJSON)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

type outputFeature struct {
	Type       string            `json:"type"`
	Properties orderedProperties `json:"properties"`
	Geometry   outputGeometry    `json:"geometry"`
}

type outputCollection struct {
	Type     string          `json:"type"`
	Features []outputFeature `json:"features"`
}

func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func outputDir() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("unable to determine source path")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "src", "static", "basemap"), nil
}

func cleanOutput(outDir string) error {
	paths, err := filepath.Glob(filepath.Join(outDir, "*.geojson"))
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

func fetchCollection(source string) (inputCollection, error) {
	resp, err := httpClient.Get(baseURL + source)
	if err != nil {
		return inputCollection{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return inputCollection{}, fmt.Errorf("GET %s: %s", source, resp.Status)
	}
	var collection inputCollection
	if err := json.NewDecoder(resp.Body).Decode(&collection); err != nil {
		return inputCollection{}, fmt.Errorf("decode %s: %w", source, err)
	}
	return collection, nil
}

func loadMask(spec sourceSpec, outDir string) ([]geometry, error) {
	var mask []geometry
	for _, name := range spec.LandMask {
		data, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			return nil, err
		}
		var collection inputCollection
		if err := json.Unmarshal(data, &collection); err != nil {
			return nil, fmt.Errorf("decode %s: %w", name, err)
		}
		for _, feature := range collection.Features {
			g, err := parseGeometry(feature.Geometry)
			if err != nil {
				return nil, err
			}
			mask = append(mask, g)
		}
	}
	for _, source := range spec.LandMaskSources {
		collection, err := fetchCollection(source.Source)
		if err != nil {
			return nil, err
		}
		for _, feature := range collection.Features {
			if !matchesFilter(feature.Properties, source.Filter) {
				continue
			}
			g, err := parseGeometry(feature.Geometry)
			if err != nil {
				return nil, err
			}
			mask = append(mask, g)
		}
	}
	return mask, nil
}

func matchesFilter(props map[string]any, filter filterSpec) bool {
	for key, allowed := range filter {
		value, ok := props[key].(string)
		if !ok || !slices.Contains(allowed, value) {
			return false
		}
	}
	return true
}

func numberValue(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func onLand(x, y float64, mask []geometry) bool {
	for _, g := range mask {
		if inGeometry(x, y, g) {
			return true
		}
	}
	return false
}

func build(spec sourceSpec, outDir string) error {
	collection, err := fetchCollection(spec.Source)
	if err != nil {
		return err
	}
	mask, err := loadMask(spec, outDir)
	if err != nil {
		return err
	}

	features := make([]outputFeature, 0, len(collection.Features))
	for _, feature := range collection.Features {
		props := feature.Properties
		if !matchesFilter(props, spec.Filter) {
			continue
		}
		if spec.MaxScalerank != nil {
			rank, _ := numberValue(props["SCALERANK"])
			if int(rank) > *spec.MaxScalerank {
				continue
			}
		}

		var outGeometry outputGeometry
		switch {
		case spec.PointMode == "centroid":
			g, err := parseGeometry(feature.Geometry)
			if err != nil {
				return err
			}
			x, y := centroidGeometry(g)
			if len(mask) > 0 && !onLand(x, y, mask) {
				continue
			}
			outGeometry = outputGeometry{
				Type:        "Point",
				Coordinates: point{roundValue(x), roundValue(y)},
			}
		case len(spec.PointFrom) > 0:
			x, okX := numberValue(props[spec.PointFrom[0]])
			y, okY := numberValue(props[spec.PointFrom[1]])
			if !okX || !okY {
				continue
			}
			outGeometry = outputGeometry{
				Type:        "Point",
				Coordinates: point{roundValue(x), roundValue(y)},
			}
		default:
			g, err := parseGeometry(feature.Geometry)
			if err != nil {
				return err
			}
			outGeometry = outputGeometry{
				Type:        g.Type,
				Coordinates: g.roundedCoordinates(),
			}
		}

		keys := append([]string(nil), spec.Keep...)
		values := make(map[string]any, len(keys)+1)
		for _, key := range keys {
			value := props[key]
			if text, ok := value.(string); ok {
				value = cleanText(text)
			}
			values[key] = value
		}
		if len(spec.LabelFrom) > 0 {
			var label any
			for _, key := range spec.LabelFrom {
				if value, ok := props[key].(string); ok && value != "" {
					if text := cleanText(value); text != "" {
						label = text
						break
					}
				}
			}
			values["LABEL"] = label
			if !slices.Contains(keys, "LABEL") {
				keys = append(keys, "LABEL")
			}
		}

		features = append(features, outputFeature{
			Type:       "Feature",
			Properties: orderedProperties{keys: keys, values: values},
			Geometry:   outGeometry,
		})
	}

	if spec.SortBy != "" {
		slices.SortStableFunc(features, func(a, b outputFeature) int {
			av, _ := numberValue(a.Properties.values[spec.SortBy])
			bv, _ := numberValue(b.Properties.values[spec.SortBy])
			return cmp.Compare(av, bv)
		})
	}

	data, err := marshalNoEscape(outputCollection{Type: "FeatureCollection", Features: features})
	if err != nil {
		return err
	}
	path := filepath.Join(outDir, spec.Name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d features, %.0f KiB\n", spec.Name, len(features), float64(len(data))/1024)
	return nil
}

// cleanText removes Unicode format characters such as the bidi marks present
// in some Natural Earth labels, since they have no visible glyph and are not
// part of the bundled font ranges.
func cleanText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

func main() {
	outDir, err := outputDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := cleanOutput(outDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Natural Earth revision: %s\n", sourceRevision)
	for _, spec := range sources {
		if err := build(spec, outDir); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", spec.Name, err)
			os.Exit(1)
		}
	}
	if err := generateFonts(outDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
