package teltonika

// ReadingKind says which fields of a Reading hold the converted value.
type ReadingKind uint8

// Reading kinds.
const (
	// ReadingNone means the element was not converted: its Param is
	// ParamUnknown and only the raw Value is available.
	ReadingNone ReadingKind = iota
	// ReadingNumber is a quantity: Number holds the value with signedness and
	// multiplier applied, in Unit.
	ReadingNumber
	// ReadingBool is a two-state flag: Bool holds it.
	ReadingBool
	// ReadingEnum is a code with a documented meaning: Raw holds the code and
	// Label its meaning ("" when the wiki does not list the code).
	ReadingEnum
	// ReadingText is a hexadecimal or ASCII text: Text holds it.
	ReadingText
)

// String returns the lower-case name of the kind.
func (k ReadingKind) String() string {
	switch k {
	case ReadingNumber:
		return "number"
	case ReadingBool:
		return "bool"
	case ReadingEnum:
		return "enum"
	case ReadingText:
		return "text"
	default:
		return "none"
	}
}

// Reading is the converted value of an IO element, as its device model
// documents it. Which fields are meaningful depends on Kind:
//
//	ReadingNumber  Number, Unit; Raw (the unsigned wire value); Label when the
//	               wiki lists the raw value, for example an error code
//	ReadingBool    Bool, Raw
//	ReadingEnum    Raw (the code), Label
//	ReadingText    Text (upper-case hexadecimal, or ASCII without trailing NUL)
//
// Raw is only set for values of 1 to 8 bytes. Number is a float64, so it is
// exact up to 2^53; use Raw for larger counters.
type Reading struct {
	Kind   ReadingKind
	Number float64
	Raw    uint64
	Bool   bool
	Text   string
	Label  string
	// Unit is the unit of Number as the wiki writes it ("m", "V", "°C"), or "".
	Unit string
}
