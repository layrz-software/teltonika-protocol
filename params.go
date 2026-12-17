package teltonika

import (
	"strconv"
	"strings"
	"sync"
)

// Param identifies the meaning of an IO element for a device model, in the
// library's own nomenclature: one constant per distinct property name of the
// Teltonika wiki (ParamTotalOdometer, ParamDigitalOutput4, ParamBLETemperature1,
// ...). The same constant is used by every model that documents the property
// under the same name, whatever its AVL ID.
//
// The constants are generated from the wiki pages (see "Generating the AVL
// tables" in the README), so their numeric values change between releases:
// persist the name from String, never the number, and read it back with
// ParseParam. ParamUnknown (zero) means the model does not describe the
// element, or describes it with another size.
type Param uint16

// String returns the stable snake_case name of the parameter, for example
// "total_odometer", or "unknown" for ParamUnknown. An out-of-range value is
// formatted as "Param(n)".
func (p Param) String() string {
	if int(p) < len(paramNames) {
		return paramNames[p]
	}
	return "Param(" + strconv.Itoa(int(p)) + ")"
}

var (
	paramsByNameOnce sync.Once
	paramsByName     map[string]Param
)

// ParseParam returns the parameter with the given name as String writes it,
// ignoring case and surrounding spaces. It reports false for an unknown name.
func ParseParam(name string) (Param, bool) {
	paramsByNameOnce.Do(func() {
		paramsByName = make(map[string]Param, len(paramNames))
		for i, n := range paramNames {
			paramsByName[n] = Param(i)
		}
	})
	p, ok := paramsByName[strings.ToLower(strings.TrimSpace(name))]
	return p, ok
}
