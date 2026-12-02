//go:build cgo

package kinematics

import (
	"testing"
	"unsafe"
)

// TestFFI_CGO_HeaderSizeParity verifies under CGO builds that every Go `cFfi*` mirror struct
// has the exact byte size of its corresponding C struct in `traumateam_rfm.h`.
func TestFFI_CGO_HeaderSizeParity(t *testing.T) {
	cSizes := cHeaderStructSizes()
	checks := []struct {
		name string
		goSz uintptr
	}{
		{"FfiPayloadItem", unsafe.Sizeof(cFfiPayloadItem{})},
		{"FfiWeatherMissionInput", unsafe.Sizeof(cFfiWeatherMissionInput{})},
		{"FfiMassBalanceResult", unsafe.Sizeof(cFfiMassBalanceResult{})},
		{"FfiPerformanceKinematicResult", unsafe.Sizeof(cFfiPerformanceKinematicResult{})},
		{"FfiHemsMissionInput", unsafe.Sizeof(cFfiHemsMissionInput{})},
		{"FfiHemsPhaseCg", unsafe.Sizeof(cFfiHemsPhaseCg{})},
		{"FfiHemsMissionResult", unsafe.Sizeof(cFfiHemsMissionResult{})},
	}
	for _, tc := range checks {
		cSz, ok := cSizes[tc.name]
		if !ok {
			t.Fatalf("missing C header size entry for %s", tc.name)
		}
		if tc.goSz != cSz {
			t.Errorf("%s ABI size mismatch: Go=%d bytes vs C=%d bytes", tc.name, tc.goSz, cSz)
		}
	}
}
