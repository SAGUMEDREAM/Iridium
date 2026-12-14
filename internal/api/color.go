package api

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// ParseColor normalizes a tag, including shorthand hex and integer RGB input.
func ParseColor(raw string) (Color, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || slices.Contains(Colors, Color(s)) {
		return Color(s), true
	}
	if strings.HasPrefix(s, "#") {
		if len(s) == 4 {
			s = fmt.Sprintf("#%c%c%c%c%c%c", s[1], s[1], s[2], s[2], s[3], s[3])
		}
		if len(s) == 7 {
			if _, err := hex.DecodeString(s[1:]); err == nil {
				return Color(s), true
			}
		}
	}
	if strings.HasPrefix(s, "rgb(") && strings.HasSuffix(s, ")") {
		parts := strings.Split(s[4:len(s)-1], ",")
		if len(parts) == 3 {
			var rgb [3]byte
			for i, part := range parts {
				n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 8)
				if err != nil {
					return "", false
				}
				rgb[i] = byte(n)
			}
			return Color("#" + hex.EncodeToString(rgb[:])), true
		}
	}
	return "", false
}

// Normalize validates and canonicalizes a supplied tag. A nil patch leaves the tag alone.
func (c *Color) Normalize() bool {
	if c == nil {
		return true
	}
	v, ok := ParseColor(string(*c))
	if ok {
		*c = v
	}
	return ok
}
