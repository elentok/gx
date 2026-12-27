package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"slices"
	"strings"
	"time"
)

// SizeParser parses a byte size such as "20G". The caller passes
// config.ParseByteSize; this package may not import config.
type SizeParser func(string) (int64, error)

// CheckValue checks one raw JSON value against the entry's type. It returns a
// short sentence the page shows after "Not saved: ", or nil. It never
// changes or clamps the value.
func CheckValue(e Entry, raw json.RawMessage, parseSize SizeParser) error {
	switch e.Type {
	case TypeBool:
		var v bool
		return decode(raw, &v, "Not true or false.")
	case TypeNumber:
		var v float64
		if err := decode(raw, &v, "Not a number."); err != nil {
			return err
		}
		return checkNumber(e, v)
	case TypeDuration:
		var s string
		if err := decode(raw, &s, "Not a duration. Use a number and a unit, for example 5m or 720h."); err != nil {
			return err
		}
		d, err := time.ParseDuration(s)
		if err != nil {
			return errors.New("Not a duration. Use a number and a unit, for example 5m or 720h.")
		}
		if d <= 0 {
			return errors.New("Duration must be above zero.")
		}
		return nil
	case TypeSize:
		var s string
		if err := decode(raw, &s, "Not a size. Use a number and a unit, for example 500MB or 20G."); err != nil {
			return err
		}
		if _, err := parseSize(s); err != nil {
			return errors.New("Not a size. Use a number and a unit, for example 500MB or 20G.")
		}
		return nil
	case TypeEnum:
		var s string
		if err := decode(raw, &s, "Not one of the allowed values."); err != nil {
			return err
		}
		if !slices.Contains(e.Enum, s) {
			return fmt.Errorf("Not one of the allowed values: %s.", strings.Join(e.Enum, ", "))
		}
		return nil
	case TypeString, TypeSecret, TypeText:
		var s string
		if err := decode(raw, &s, "Not text."); err != nil {
			return err
		}
		if e.CheckString != nil {
			return e.CheckString(s)
		}
		return nil
	case TypeStringList:
		var v []string
		if err := decode(raw, &v, "Not a list of text values."); err != nil {
			return err
		}
		for _, s := range v {
			if len(e.Enum) > 0 && !slices.Contains(e.Enum, s) {
				return fmt.Errorf("Not one of the allowed values: %s.", strings.Join(e.Enum, ", "))
			}
		}
		return nil
	case TypeEnvList:
		var v []string
		return decode(raw, &v, "Not a list of text values.")
	case TypeNumberList:
		var v []float64
		if err := decode(raw, &v, "Not a list of numbers."); err != nil {
			return err
		}
		for _, n := range v {
			if err := checkNumber(e, n); err != nil {
				return err
			}
		}
		return nil
	case TypeChecks:
		var v map[string]json.RawMessage
		return decode(raw, &v, "Not an object.")
	}
	return fmt.Errorf("Unknown setting type.")
}

// checkLeaderKey accepts "" (chords off) or modifiers cmd, ctrl, alt, shift
// joined with "+", then one lower-case letter or digit, with at least one of
// cmd, ctrl or alt.
//
// parseKey in webui/src/shell/chords.ts is the other copy of this grammar and
// must change with it. TestLeaderKeyEntries and the parseKey table in
// chords.test.ts mirror each other.
func checkLeaderKey(s string) error {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "+")
	key := parts[len(parts)-1]
	if len(key) != 1 || !(key[0] >= 'a' && key[0] <= 'z' || key[0] >= '0' && key[0] <= '9') {
		return errors.New("Use modifiers and one letter or digit, for example cmd+e.")
	}
	strong := false
	for _, m := range parts[:len(parts)-1] {
		switch m {
		case "cmd", "ctrl", "alt":
			strong = true
		case "shift":
		default:
			return errors.New("Use modifiers and one letter or digit, for example cmd+e.")
		}
	}
	if !strong {
		return errors.New("Include cmd, ctrl or alt, for example cmd+e.")
	}
	return nil
}

// ValidContactEmail reports whether s is exactly one plain email address: no
// display name, list, whitespace or mailto: prefix.
func ValidContactEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s
}

// checkContactEmail accepts "" (off) or one plain email address.
func checkContactEmail(s string) error {
	if s == "" || ValidContactEmail(s) {
		return nil
	}
	return errors.New("Use one plain email address, such as me@example.com.")
}

// IsClock reports whether s is a 24-hour HH:MM time such as 07:30.
func IsClock(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	t, err := time.Parse("15:04", s)
	return err == nil && t.Format("15:04") == s
}

func checkClock(s string) error {
	if !IsClock(s) {
		return errors.New("Use a 24-hour time such as 07:30.")
	}
	return nil
}

func decode(raw json.RawMessage, v any, reason string) error {
	if string(raw) == "null" || json.Unmarshal(raw, v) != nil {
		return errors.New(reason)
	}
	return nil
}

func checkNumber(e Entry, v float64) error {
	if e.Integer && v != math.Trunc(v) {
		return errors.New("Must be a whole number.")
	}
	if e.Min != nil && v < *e.Min {
		return fmt.Errorf("Must be at least %v.", *e.Min)
	}
	if e.Max != nil && v > *e.Max {
		return fmt.Errorf("Must be at most %v.", *e.Max)
	}
	return nil
}
