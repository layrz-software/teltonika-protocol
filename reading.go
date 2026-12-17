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
//	state flags    Flags, besides the fields of their kind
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
	// Flags holds the fields of a CAN adapter state-flag IO (Control State
	// Flags, Security State Flags, Indicator State Flags, ...): one FlagValue
	// for every field the wiki documents for the table, set or not, so a cleared
	// bit reads as Value 0. It is nil for every other element. The IO is read
	// as flags when the model's table names it as state flags with the size the
	// table needs, whatever the model (ModelGeneric, a known model, ModelAuto or
	// the generic fallback); see FlagFields and Flag.
	Flags []FlagValue
}

// MeaningSource says which table gave an IO element its Param and Reading.
type MeaningSource uint8

// Meaning sources.
const (
	// MeaningNone means the element has no meaning: Param is ParamUnknown.
	MeaningNone MeaningSource = iota
	// MeaningModel means the element was read with a row of the table of the
	// device model (or of its family) itself, whose value size matches. For
	// ModelGeneric it is the generic FMB row.
	MeaningModel
	// MeaningGenericFallback means the model's own table has no row for the
	// AVL ID that fits the value size (the page does not list the ID, or lists
	// it at a different size), so the generic FMB row for that ID was used
	// because its size matches. The meaning is the generic one, not one the
	// model documents.
	MeaningGenericFallback
	// MeaningAutoPrimary means the model was ModelAuto and the truck family
	// row, tried first, fitted the element.
	MeaningAutoPrimary
	// MeaningAutoSecondary means the model was ModelAuto, the truck family
	// had no row that fits, and the generic FMB row did.
	MeaningAutoSecondary
)

// String returns the lower-case name of the source.
func (s MeaningSource) String() string {
	switch s {
	case MeaningModel:
		return "model"
	case MeaningGenericFallback:
		return "generic_fallback"
	case MeaningAutoPrimary:
		return "auto_primary"
	case MeaningAutoSecondary:
		return "auto_secondary"
	default:
		return "none"
	}
}
