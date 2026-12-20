package teltonika

import (
	"strconv"
	"strings"
)

// BTGetList returns "btgetlist #" with # from 0 to 3 (FMB family only).
func (b CommandBuilder) BTGetList(n uint8) (string, error) {
	if err := b.check(CmdBTGetList); err != nil {
		return "", err
	}
	if n > 3 {
		return "", badValue("btgetlist argument %d is not from 0 to 3", n)
	}
	return "btgetlist " + strconv.Itoa(int(n)), nil
}

// BTVisible returns "btvisible #", which makes the device visible for 1 to 255
// seconds (FMB family only).
func (b CommandBuilder) BTVisible(seconds uint8) (string, error) {
	if err := b.check(CmdBTVisible); err != nil {
		return "", err
	}
	if seconds == 0 {
		return "", badValue("btvisible needs 1 to 255 seconds")
	}
	return "btvisible " + strconv.Itoa(int(seconds)), nil
}

// BTRelease returns "btrelease [#]" (FMB family only). The argument, 1 to 255
// seconds, is optional: 0 omits it.
func (b CommandBuilder) BTRelease(seconds uint8) (string, error) {
	if err := b.check(CmdBTRelease); err != nil {
		return "", err
	}
	return optionalCount("btrelease", uint32(seconds)), nil
}

// BTUnpairAll is the BTUnpair target that removes every pairing.
const BTUnpairAll = "all"

// BTUnpair returns "btunpair all" or "btunpair <MAC>" (FMB family only). target
// is BTUnpairAll or a Bluetooth address of six hexadecimal pairs, with optional
// ':' separators.
func (b CommandBuilder) BTUnpair(target string) (string, error) {
	if err := b.check(CmdBTUnpair); err != nil {
		return "", err
	}
	if target != BTUnpairAll && !isMAC(target) {
		return "", badValue("btunpair target %q is neither %q nor a MAC address", target, BTUnpairAll)
	}
	return "btunpair " + target, nil
}

// SetKey returns "setkey <old> <new>", which adds or replaces a key (FMB family
// only). Leave oldKey empty to add a key: the command then carries an empty old
// key between two spaces, as the wiki asks ("leave a space"). Keys are non-empty
// printable ASCII without white space.
func (b CommandBuilder) SetKey(oldKey, newKey string) (string, error) {
	if err := b.check(CmdSetKey); err != nil {
		return "", err
	}
	if oldKey != "" && !isToken(oldKey) {
		return "", badValue("setkey old key %q is not a plain token", oldKey)
	}
	if !isToken(newKey) {
		return "", badValue("setkey new key %q is not a plain token", newKey)
	}
	return "setkey " + oldKey + " " + newKey, nil
}

// DelKey returns "delkey <old>", which deletes a key (FMB family only).
func (b CommandBuilder) DelKey(oldKey string) (string, error) {
	if err := b.check(CmdDelKey); err != nil {
		return "", err
	}
	if !isToken(oldKey) {
		return "", badValue("delkey key %q is not a plain token", oldKey)
	}
	return "delkey " + oldKey, nil
}

// BBRead returns "bbread [#]" (FMB family only). The count is optional: 0 omits
// it.
func (b CommandBuilder) BBRead(count uint32) (string, error) {
	if err := b.check(CmdBBRead); err != nil {
		return "", err
	}
	return optionalCount("bbread", count), nil
}

// BBInfo returns "bbinfo [#]" (FMB family only). The count is optional: 0 omits
// it.
func (b CommandBuilder) BBInfo(count uint32) (string, error) {
	if err := b.check(CmdBBInfo); err != nil {
		return "", err
	}
	return optionalCount("bbinfo", count), nil
}

// optionalCount returns name, followed by n when n is not zero.
func optionalCount(name string, n uint32) string {
	if n == 0 {
		return name
	}
	return name + " " + strconv.FormatUint(uint64(n), 10)
}

// isToken reports whether s is non-empty printable ASCII without spaces.
func isToken(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] <= 0x20 || s[i] > 0x7E {
			return false
		}
	}
	return true
}

// isMAC reports whether s is a Bluetooth address: twelve hexadecimal digits,
// optionally grouped in pairs separated by ':'.
func isMAC(s string) bool {
	if strings.Contains(s, ":") {
		pairs := strings.Split(s, ":")
		if len(pairs) != 6 {
			return false
		}
		s = strings.Join(pairs, "")
	}
	if len(s) != 12 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}
