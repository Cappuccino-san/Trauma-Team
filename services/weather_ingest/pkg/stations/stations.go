package stations

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"traumateam/weather_ingest/pkg/models"
)

//go:embed stations.json
var stationsJSON []byte

// Station holds canonical airport/heliport coordinates and field elevation (ft MSL).
type Station struct {
	ICAO   string  `json:"icao"`
	Name   string  `json:"name"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	ElevFt float64 `json:"elev_ft"`
	Region string  `json:"region"`
	Role   string  `json:"role"`
}

var (
	initOnce sync.Once
	byCode   map[string]Station
	ordered  []Station
)

func loadCatalog() {
	initOnce.Do(func() {
		var list []Station
		if err := json.Unmarshal(stationsJSON, &list); err != nil {
			panic(fmt.Sprintf("failed to decode embedded stations.json: %v", err))
		}
		byCode = make(map[string]Station, len(list))
		ordered = make([]Station, 0, len(list))
		for _, st := range list {
			st.ICAO = strings.ToUpper(strings.TrimSpace(st.ICAO))
			byCode[st.ICAO] = st
			ordered = append(ordered, st)
		}
		sort.Slice(ordered, func(i, j int) bool {
			return ordered[i].ICAO < ordered[j].ICAO
		})
	})
}

// Lookup returns canonical metadata for an ICAO/FAA station identifier.
func Lookup(code string) (Station, bool) {
	loadCatalog()
	st, ok := byCode[strings.ToUpper(strings.TrimSpace(code))]
	return st, ok
}

// Coordinate returns the GeoCoordinate for a station if present in the catalog.
func Coordinate(code string) (models.GeoCoordinate, bool) {
	st, ok := Lookup(code)
	if !ok {
		return models.GeoCoordinate{}, false
	}
	return models.GeoCoordinate{Latitude: st.Lat, Longitude: st.Lon}, true
}

// ElevationFt returns the certified field elevation in ft MSL if present in the catalog.
func ElevationFt(code string) (float64, bool) {
	st, ok := Lookup(code)
	if !ok {
		return 0, false
	}
	return st.ElevFt, true
}

// All returns a deterministic copy of all stations in the canonical catalog.
func All() []Station {
	loadCatalog()
	out := make([]Station, len(ordered))
	copy(out, ordered)
	return out
}
