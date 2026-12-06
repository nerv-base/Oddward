// SPDX-License-Identifier: GPL-3.0-or-later

package gameres

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizePath validates a manifest path under Windows naming rules, keeping
// the original case for materialization and using slash separators on every OS.
func NormalizePath(input string) (string, error) {
	if len(input) == 0 {
		return "", ErrPathUnsafe
	}
	if normalized, ok, err := normalizeASCIIPath(input); ok {
		return normalized, err
	}
	path := strings.ReplaceAll(input, `\`, "/")
	first, _ := utf8.DecodeRuneInString(path)
	if !utf8.ValidString(path) || !unicode.IsLetter(first) || windowsPathLen(path) > 240 {
		return "", ErrPathUnsafe
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") ||
			strings.ContainsAny(part, `:*?<>|"`) || strings.ContainsFunc(part, unicode.IsControl) {
			return "", ErrPathUnsafe
		}
		stem, _, _ := strings.Cut(part, ".")
		stem = strings.ToUpper(strings.TrimRight(stem, " "))
		switch stem {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return "", ErrPathUnsafe
		}
		if (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && strings.Contains("123456789¹²³", stem[3:]) && utf8.RuneCountInString(stem[3:]) == 1 {
			return "", ErrPathUnsafe
		}
	}
	return path, nil
}

// normalizeASCIIPath validates pure-ASCII paths in a single allocation-free
// scan (allocating only when backslashes must be normalized to slashes).
func normalizeASCIIPath(input string) (string, bool, error) {
	n := len(input)
	first := input[0]
	if first >= 0x80 {
		return "", false, nil
	}
	if n > 240 || !((first >= 'A' && first <= 'Z') || (first >= 'a' && first <= 'z')) {
		// Still check if a non-ASCII byte appears? No: UTF-16 length >= rune count,
		// and ASCII first byte already decides IsLetter(first). Only length > 240
		// could potentially have multi-byte UTF-8 runes whose UTF-16 length <= 240.
		if n > 240 {
			for i := 1; i < n; i++ {
				if input[i] >= 0x80 {
					return "", false, nil
				}
			}
		}
		return "", true, ErrPathUnsafe
	}
	hasBackslash := false
	segStart := 0
	for i := 0; i <= n; i++ {
		if i < n {
			c := input[i]
			if c >= 0x80 {
				return "", false, nil
			}
			if c == '\\' {
				hasBackslash = true
			} else if c != '/' {
				if c < 0x20 || c == 0x7f || c == ':' || c == '*' || c == '?' || c == '<' || c == '>' || c == '|' || c == '"' {
					return "", true, ErrPathUnsafe
				}
				continue
			}
		}
		if segStart == i {
			return "", true, ErrPathUnsafe
		}
		last := input[i-1]
		if last == '.' || last == ' ' {
			return "", true, ErrPathUnsafe
		}
		if isReservedASCIIStem(input[segStart:i]) {
			return "", true, ErrPathUnsafe
		}
		segStart = i + 1
	}
	if hasBackslash {
		return strings.ReplaceAll(input, `\`, "/"), true, nil
	}
	return input, true, nil
}

func isReservedASCIIStem(part string) bool {
	end := len(part)
	if dot := strings.IndexByte(part, '.'); dot >= 0 {
		end = dot
	}
	for end > 0 && part[end-1] == ' ' {
		end--
	}
	if end < 3 || end > 7 {
		return false
	}
	var up [7]byte
	for i := 0; i < end; i++ {
		c := part[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		up[i] = c
	}
	switch end {
	case 3:
		s := string(up[:3])
		return s == "CON" || s == "PRN" || s == "AUX" || s == "NUL"
	case 4:
		if up[3] >= '1' && up[3] <= '9' {
			s := string(up[:3])
			return s == "COM" || s == "LPT"
		}
	case 6:
		return string(up[:6]) == "CONIN$"
	case 7:
		return string(up[:7]) == "CONOUT$"
	}
	return false
}

func windowsPathLen(path string) int {
	length := 0
	for _, r := range path {
		length++
		if r > 0xffff {
			length++
		}
	}
	return length
}

// Windows ordinal comparisons use uppercase mappings. Folding to lowercase
// would miss aliases such as Greek small sigma and final sigma.
func pathKey(path string) string { return strings.ToUpper(path) }
