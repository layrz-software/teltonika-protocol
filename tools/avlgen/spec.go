package main

import (
	"encoding/json"
	"fmt"
)

// EnumEntry is one value of an enumerated parameter and its meaning.
type EnumEntry struct {
	// Value is the numeric value.
	Value uint64
	// Label is the meaning of the value.
	Label string
}

// MarshalJSON encodes the entry as the compact pair [value, "label"].
func (e EnumEntry) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{e.Value, e.Label})
}

// UnmarshalJSON decodes the pair written by MarshalJSON.
func (e *EnumEntry) UnmarshalJSON(b []byte) error {
	var p []json.RawMessage
	if err := json.Unmarshal(b, &p); err != nil || len(p) != 2 {
		return fmt.Errorf("enum entry must be [value, label]: %s", b)
	}
	if err := json.Unmarshal(p[0], &e.Value); err != nil {
		return fmt.Errorf("enum value: %w", err)
	}
	if err := json.Unmarshal(p[1], &e.Label); err != nil {
		return fmt.Errorf("enum label: %w", err)
	}
	return nil
}

// Row is one normalised, de-duplicated parameter definition. Two models that
// document an AVL ID identically share one Row.
type Row struct {
	// ID is the AVL property ID.
	ID int `json:"id"`
	// Name is the property name as the wiki writes it.
	Name string `json:"name"`
	// Bytes is the fixed size in bytes; 0 when the size is variable or unknown.
	Bytes int `json:"bytes,omitempty"`
	// Variable is true when the wiki says the size is "Variable".
	Variable bool `json:"variable,omitempty"`
	// BytesRaw keeps the original text when it is neither a number nor "Variable".
	BytesRaw string `json:"bytes_raw,omitempty"`
	// Type is Unsigned, Signed, HEX, ASCII or whatever the wiki says.
	Type string `json:"type,omitempty"`
	// Min and Max are the raw minimum and maximum; empty when missing.
	Min string `json:"min,omitempty"`
	Max string `json:"max,omitempty"`
	// MinNum and MaxNum are the parsed bounds when Min and Max are numbers.
	MinNum *float64 `json:"min_num,omitempty"`
	MaxNum *float64 `json:"max_num,omitempty"`
	// Mult is the multiplier, nil when none; MultRaw keeps unparseable text.
	Mult    *float64 `json:"mult,omitempty"`
	MultRaw string   `json:"mult_raw,omitempty"`
	// Units is the unit label, empty when none.
	Units string `json:"units,omitempty"`
	// Desc is the description without the enumeration lines.
	Desc string `json:"desc,omitempty"`
	// Enum is the value to label list parsed from the description.
	Enum []EnumEntry `json:"enum,omitempty"`
	// Group is the parameter group label.
	Group string `json:"group,omitempty"`
}

// PageRow is a Row as found on one page, with the models its HW Support cell
// lists. HW is not part of the de-duplicated definition.
type PageRow struct {
	Row
	// Model is the model of the page the row was read from.
	Model string
	// HW is the models linked in the HW Support cell.
	HW []string
}

// Ref is an AVL ID and the index of its Row in rows.json.
type Ref [2]int

// Spec is the committed, de-duplicated parameter specification.
type Spec struct {
	// Rows are the unique definitions, sorted by ID then content.
	Rows []Row
	// Models maps a model code to its (AVL ID, row index) pairs sorted by ID.
	Models map[string][]Ref
}
