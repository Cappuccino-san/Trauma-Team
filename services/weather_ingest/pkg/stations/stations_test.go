package stations

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestStationCatalog_CoreElevationsAndCoords(t *testing.T) {
	cases := []struct {
		icao   string
		elevFt float64
	}{
		{"KAPA", 5885},
		{"KDEN", 5434},
		{"KLXV", 9927},
		{"KASE", 7820},
		{"KGJT", 4858},
		{"KBOS", 20},
		{"KCON", 342},
		{"KPSM", 100},
		{"KCYS", 6159},
	}

	for _, tc := range cases {
		st, ok := Lookup(tc.icao)
		if !ok {
			t.Fatalf("expected station %s in catalog", tc.icao)
		}
		if st.ElevFt != tc.elevFt {
			t.Errorf("station %s elevation: got %.1f, want %.1f", tc.icao, st.ElevFt, tc.elevFt)
		}
		coord, ok := Coordinate(tc.icao)
		if !ok || (coord.Latitude == 0 && coord.Longitude == 0) {
			t.Errorf("station %s invalid coordinates: %+v", tc.icao, coord)
		}
	}

	if _, ok := Lookup("ZZZZ"); ok {
		t.Errorf("expected unknown station ZZZZ not to be in catalog")
	}
}

func TestStationCatalog_FrontendStationsParity(t *testing.T) {
	frontendPath := filepath.Join("..", "..", "..", "..", "frontend", "src", "lib", "stations.ts")
	raw, err := os.ReadFile(frontendPath)
	if err != nil {
		t.Skipf("frontend stations.ts not reachable at %s: %v", frontendPath, err)
	}

	re := regexp.MustCompile(`([A-Z]{4}):\s*\{\s*coords:\s*\[\s*(-?\d+(?:\.\d+)?),\s*(-?\d+(?:\.\d+)?)\s*\],\s*elevFt:\s*(\d+(?:\.\d+)?)`)
	matches := re.FindAllStringSubmatch(string(raw), -1)
	if len(matches) < 10 {
		t.Fatalf("expected >= 10 stations parsed from frontend/src/lib/stations.ts, got %d", len(matches))
	}

	for _, m := range matches {
		icao := m[1]
		lon, _ := strconv.ParseFloat(m[2], 64)
		lat, _ := strconv.ParseFloat(m[3], 64)
		elev, _ := strconv.ParseFloat(m[4], 64)

		st, ok := Lookup(icao)
		if !ok {
			t.Errorf("frontend station %s is missing from Go pkg/stations/stations.json", icao)
			continue
		}
		if math.Abs(st.Lat-lat) > 0.01 || math.Abs(st.Lon-lon) > 0.01 {
			t.Errorf("station %s coords drift: Go=(%.3f,%.3f) vs Frontend=(%.3f,%.3f)", icao, st.Lat, st.Lon, lat, lon)
		}
		if math.Abs(st.ElevFt-elev) > 1.0 {
			t.Errorf("station %s elevation drift: Go=%.1f vs Frontend=%.1f", icao, st.ElevFt, elev)
		}
	}
}
