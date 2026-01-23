package geo_fencer

import (
	"fmt"
	"sort"
	"testing"

	"github.com/stremovskyy/geo"
	"github.com/stremovskyy/geo_fencer/drivers"
)

func TestNewFenceDefaultsToRtree(t *testing.T) {
	fence := NewFence()
	if _, ok := fence.(*drivers.Rtree); !ok {
		t.Fatalf("NewFence() should return *drivers.Rtree, got %T", fence)
	}
}

func TestGetFenceReturnsExpectedTypes(t *testing.T) {
	tests := []struct {
		name     string
		label    GeoFenceType
		zoom     int
		expected interface{}
	}{
		{name: "rtree", label: GeoFenceTypeRtree, expected: &drivers.Rtree{}},
		{name: "s2", label: GeoFenceTypeS2, zoom: 8, expected: &drivers.S2fence{}},
		{name: "bbox", label: GeoFenceTypeBbox, expected: &drivers.BboxFence{}},
		{name: "brute", label: GeoFenceTypeBrute, expected: &drivers.BruteFence{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fence, err := GetFence(tt.label, tt.zoom)
			if err != nil {
				t.Fatalf("GetFence(%s) unexpected error: %v", tt.label, err)
			}
			if fence == nil {
				t.Fatalf("GetFence(%s) returned nil fence", tt.label)
			}
			if got, want := typeof(fence), typeof(tt.expected); got != want {
				t.Fatalf("GetFence(%s) type mismatch: got %s want %s", tt.label, got, want)
			}
		})
	}

	t.Run("invalid type", func(t *testing.T) {
		fence, err := GetFence("unknown", 0)
		if err == nil {
			t.Fatalf("GetFence should fail for unknown type, returned %T", fence)
		}
	})
}

func TestBruteFenceGet(t *testing.T) {
	fence := drivers.NewBruteFence()
	first := squareFeature(0, 0, 1)
	second := squareFeature(2, 2, 1)

	fence.Add(first)
	fence.Add(second)

	match := fence.Get(geo.Coordinate{Lat: 0.5, Lon: 0.5})
	if len(match) != 1 || match[0] != first {
		t.Fatalf("BruteFence expected to return first feature, got %v", match)
	}

	match = fence.Get(geo.Coordinate{Lat: 2.5, Lon: 2.5})
	if len(match) != 1 || match[0] != second {
		t.Fatalf("BruteFence expected to return second feature, got %v", match)
	}

	if match := fence.Get(geo.Coordinate{Lat: -1, Lon: -1}); len(match) != 0 {
		t.Fatalf("BruteFence expected no matches, got %d", len(match))
	}
}

func TestBboxFenceGet(t *testing.T) {
	fence := drivers.NewBboxFence()
	first := squareFeature(0, 0, 1)
	second := squareFeature(-2, -2, 1)

	fence.Add(first)
	fence.Add(second)

	match := fence.Get(geo.Coordinate{Lat: 0.5, Lon: 0.5})
	if len(match) != 1 || match[0] != first {
		t.Fatalf("BboxFence expected first feature, got %v", match)
	}

	match = fence.Get(geo.Coordinate{Lat: -1.5, Lon: -1.5})
	if len(match) != 1 || match[0] != second {
		t.Fatalf("BboxFence expected second feature, got %v", match)
	}

	if match := fence.Get(geo.Coordinate{Lat: 3, Lon: 3}); len(match) != 0 {
		t.Fatalf("BboxFence expected no matches, got %d", len(match))
	}
}

func TestRtreeFenceGet(t *testing.T) {
	fence := drivers.NewRtree()
	first := squareFeature(5, 5, 1)
	second := squareFeature(8, 8, 1)

	fence.Add(first)
	fence.Add(second)

	match := fence.Get(geo.Coordinate{Lat: 5.3, Lon: 5.6})
	if len(match) != 1 || match[0] != first {
		t.Fatalf("Rtree expected first feature, got %v", match)
	}

	match = fence.Get(geo.Coordinate{Lat: 8.2, Lon: 8.2})
	if len(match) != 1 || match[0] != second {
		t.Fatalf("Rtree expected second feature, got %v", match)
	}

	if match := fence.Get(geo.Coordinate{Lat: 0, Lon: 0}); len(match) != 0 {
		t.Fatalf("Rtree expected no matches, got %d", len(match))
	}
}

func TestS2FenceRespectsOrientationAndSearches(t *testing.T) {
	const resolution = 10
	fence := drivers.NewS2fence(resolution)

	clockwise := clockwiseSquare(10, 10, 1)
	if !clockwise.Geometry[0].IsClockwise() {
		t.Fatalf("clockwiseSquare helper should create clockwise ring")
	}
	counter := squareFeature(12, 12, 1)

	fence.Add(clockwise)
	fence.Add(counter)

	match := fence.Get(geo.Coordinate{Lat: 10.5, Lon: 10.5})
	if len(match) != 1 || match[0] != clockwise {
		t.Fatalf("S2 fence expected clockwise feature, got %v", match)
	}

	match = fence.Get(geo.Coordinate{Lat: 12.25, Lon: 12.25})
	if len(match) != 1 || match[0] != counter {
		t.Fatalf("S2 fence expected counter-clockwise feature, got %v", match)
	}
}

func TestFenceIndexAddSearchAndKeys(t *testing.T) {
	index := NewFenceIndex()
	brute := drivers.NewBruteFence()

	if err := index.Add("missing", squareFeature(0, 0, 1)); err == nil {
		t.Fatalf("Add should error when fence is absent")
	}

	index.Set("places", brute)
	feature := squareFeature(-1, -1, 1)

	if err := index.Add("places", feature); err != nil {
		t.Fatalf("Add returned error: %v", err)
	}

	match, err := index.Search("places", geo.Coordinate{Lat: -0.5, Lon: -0.5})
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if len(match) != 1 || match[0] != feature {
		t.Fatalf("Search returned unexpected match set: %v", match)
	}

	if _, err := index.Search("unknown", geo.Coordinate{Lat: 0, Lon: 0}); err == nil {
		t.Fatalf("Search should error for unknown fence")
	}

	keys := index.Keys()
	sort.Strings(keys)
	if len(keys) != 1 || keys[0] != "places" {
		t.Fatalf("Keys() returned %v", keys)
	}
}

func TestLoadFenceIndex(t *testing.T) {
	t.Run("nil GeoJSON returns nil index", func(t *testing.T) {
		fences, err := LoadFenceIndex(GeoFenceTypeBbox, 0, "empty", nil)
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if fences != nil {
			t.Fatalf("expected nil fences for nil geojson input, got %v", fences)
		}
	})

	t.Run("load and search", func(t *testing.T) {
		geoJSON := `{
			"type": "FeatureCollection",
			"features": [{
				"type": "Feature",
				"properties": {"name": "target"},
				"geometry": {
					"type": "Polygon",
					"coordinates": [[[0,0],[0,1],[1,1],[1,0],[0,0]]]
				}
			}]
		}`

		fences, err := LoadFenceIndex(GeoFenceTypeS2, 8, "test", &geoJSON)
		if err != nil {
			t.Fatalf("LoadFenceIndex returned error: %v", err)
		}
		if fences == nil {
			t.Fatalf("LoadFenceIndex returned nil fences")
		}

		results, err := fences.Search("test", geo.Coordinate{Lat: 0.5, Lon: 0.5})
		if err != nil {
			t.Fatalf("Search returned error: %v", err)
		}
		if len(results) != 1 {
			t.Fatalf("expected one feature match, got %d", len(results))
		}
		if name, ok := results[0].Properties["name"].(string); !ok || name != "target" {
			t.Fatalf("unexpected feature properties: %+v", results[0].Properties)
		}
	})
}

func squareFeature(lat, lon, size float64) *geo.Feature {
	coords := []geo.Coordinate{
		{Lat: lat, Lon: lon},
		{Lat: lat, Lon: lon + size},
		{Lat: lat + size, Lon: lon + size},
		{Lat: lat + size, Lon: lon},
	}
	coords = append(coords, coords[0])
	shape := geo.NewShape(coords...)
	return geo.NewPolygonFeature(shape)
}

func clockwiseSquare(lat, lon, size float64) *geo.Feature {
	coords := []geo.Coordinate{
		{Lat: lat, Lon: lon},
		{Lat: lat + size, Lon: lon},
		{Lat: lat + size, Lon: lon + size},
		{Lat: lat, Lon: lon + size},
	}
	coords = append(coords, coords[0])
	shape := geo.NewShape(coords...)
	return geo.NewPolygonFeature(shape)
}

func typeof(v interface{}) string {
	if v == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%T", v)
}
