//go:build cgo

package kinematics

/*
#include <stddef.h>
#include "traumateam_rfm.h"
*/
import "C"
import (
	"testing"
	"unsafe"
)

// TestFFI_CGO_HeaderSizeParity verifies under CGO builds that every Go `cFfi*` mirror struct
// has the exact byte size of its corresponding C struct in `traumateam_rfm.h`.
func TestFFI_CGO_HeaderSizeParity(t *testing.T) {
	checks := []struct {
		name  string
		goSz  uintptr
		cSz   uintptr
	}{
		{"FfiPayloadItem", unsafe.Sizeof(cFfiPayloadItem{}), uintptr(C.sizeof_FfiPayloadItem)},
		{"FfiWeatherMissionInput", unsafe.Sizeof(cFfiWeatherMissionInput{}), uintptr(C.sizeof_FfiWeatherMissionInput)},
		{"FfiMassBalanceResult", unsafe.Sizeof(cFfiMassBalanceResult{}), uintptr(C.sizeof_FfiMassBalanceResult)},
		{"FfiPerformanceKinematicResult", unsafe.Sizeof(cFfiPerformanceKinematicResult{}), uintptr(C.sizeof_FfiPerformanceKinematicResult)},
		{"FfiHemsMissionInput", unsafe.Sizeof(cFfiHemsMissionInput{}), uintptr(C.sizeof_FfiHemsMissionInput)},
		{"FfiHemsPhaseCg", unsafe.Sizeof(cFfiHemsPhaseCg{}), uintptr(C.sizeof_FfiHemsPhaseCg)},
		{"FfiHemsMissionResult", unsafe.Sizeof(cFfiHemsMissionResult{}), uintptr(C.sizeof_FfiHemsMissionResult)},
	}
	for _, tc := range checks {
		if tc.goSz != tc.cSz {
			t.Errorf("%s ABI size mismatch: Go=%d bytes vs C=%d bytes", tc.name, tc.goSz, tc.cSz)
		}
	}
}
