package teltonika

import (
	"fmt"
	"strings"
)

// GetVerCommandText is the Codec 12 command that asks a device to describe
// itself.
const GetVerCommandText = "getver"

// NewGetVerCommand returns a Codec 12 command packet whose payload is
// "getver". Send it with Encode; the device answers with a Codec 12 response
// whose payload ParseGetVer understands.
func NewGetVerCommand() *GPRSPacket {
	return &GPRSPacket{
		CodecID:  Codec12,
		Quantity: 1,
		Type:     TypeCommand,
		Payload:  []byte(GetVerCommandText),
	}
}

// DeviceInfo is the device description carried by a "getver" response.
//
// Hardware is the raw Hw value (for example "FMB920"); Model resolves it to
// the device model enum that picks the IO meaning table. Keys are
// case-sensitive: newer firmware sends both "Hw:" (the model) and "HW:" (the
// hardware revision), which land in Hardware and HardwareRevision.
type DeviceInfo struct {
	// Firmware is the Ver value, for example "03.27.07_04".
	Firmware string
	// Hardware is the raw Hw value (exactly "Hw", not "HW"): the device model,
	// for example "FMB920".
	Hardware string
	// HardwareRevision is the raw HW value (upper case), the hardware revision
	// sent by newer firmware, for example "13". Empty when absent.
	HardwareRevision string
	// IMEI is the 15-digit device identifier.
	IMEI string
	// Mod is the raw Mod value (the modem or module code), for example "15".
	Mod string
	// Modem is the raw Modem value sent by newer firmware, for example
	// "EG91EXGAR08A03M1G".
	Modem string
	// ID is the raw ID value, for example "33".
	ID string
	// BL is the raw BL value (the bootloader version), for example "16.0A".
	BL string
	// Raw holds every key/value pair of the response, including the ones
	// above and any key this package does not know.
	Raw map[string]string
}

// Model resolves the Hardware value to a Model with ParseModel. It reports
// false, with ModelGeneric, when Hw is missing or names a model this release
// does not know.
func (d DeviceInfo) Model() (Model, bool) {
	m, ok := ParseModel(d.Hardware)
	if !ok {
		return ModelGeneric, false
	}
	return m, true
}

// ParseGetVer parses the payload of a Codec 12 "getver" response, such as
//
//	Ver:03.18.09_04 GPS:AXN_3.80_3333 Hw:FMB120 Mod:4 IMEI:352093081452251 Init:2018-11-22 7:13 ...
//
// or, from newer firmware (FMC640),
//
//	Ver:01.02.28.Rev.06 IMEI:860264055536891 ID:33 BL:16.0A Modem:EG91EXGAR08A03M1G Hw:FMC640 HW:13 SPC:1(0)
//
// Keys are case-sensitive ("Hw" and "HW" are different keys), may come in any
// order, may be missing, and unknown keys are kept in DeviceInfo.Raw. A value
// may contain spaces (Init does): it runs until the next "Key:" token. ParseGetVer fails with an error wrapping ErrBadValue when
// the payload holds no key/value pair at all.
func ParseGetVer(payload []byte) (DeviceInfo, error) {
	raw := parseKeyValues(string(payload))
	if len(raw) == 0 {
		return DeviceInfo{}, fmt.Errorf("%w: getver response has no key:value pair", ErrBadValue)
	}
	return DeviceInfo{
		Firmware:         raw["Ver"],
		Hardware:         raw["Hw"],
		HardwareRevision: raw["HW"],
		IMEI:             raw["IMEI"],
		Mod:              raw["Mod"],
		Modem:            raw["Modem"],
		ID:               raw["ID"],
		BL:               raw["BL"],
		Raw:              raw,
	}, nil
}

// parseKeyValues splits "K1:v1 K2:v2 with spaces K3:v3" into a map. A token
// starts a new pair when it begins with a letter and contains a colon; any other
// token continues the value of the previous key. Tokens before the first key
// are ignored. When a key repeats, the first occurrence wins.
func parseKeyValues(s string) map[string]string {
	out := make(map[string]string)
	var key string
	var val []string
	flush := func() {
		if key == "" {
			return
		}
		if _, dup := out[key]; !dup {
			out[key] = strings.Join(val, " ")
		}
	}
	for _, tok := range strings.Fields(s) {
		if k, v, ok := splitKeyToken(tok); ok {
			flush()
			key, val = k, []string{v}
			continue
		}
		if key != "" {
			val = append(val, tok)
		}
	}
	flush()
	return out
}

// splitKeyToken reports whether tok looks like "Key:value" (the key starts with
// a letter and holds only letters, digits and underscores) and returns the
// parts. The value may be empty.
func splitKeyToken(tok string) (key, val string, ok bool) {
	i := strings.IndexByte(tok, ':')
	if i <= 0 {
		return "", "", false
	}
	key = tok[:i]
	for j := 0; j < len(key); j++ {
		c := key[j]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		digitOrUnderscore := c >= '0' && c <= '9' || c == '_'
		if !letter && (j == 0 || !digitOrUnderscore) {
			return "", "", false
		}
	}
	return key, tok[i+1:], true
}
