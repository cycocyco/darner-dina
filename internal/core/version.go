package core

import "strings"

// CompareVersions orders release version strings like MyGo's updater does:
// numbers compare numerically, a pre-release comes before its release, and
// an optional leading "v" and "+..." build metadata are ignored. It returns
// -1 when a is older than b, 0 when they are equal, and 1 when a is newer.
func CompareVersions(a, b string) int {
	a, b = strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v")
	a, _, _ = strings.Cut(a, "+")
	b, _, _ = strings.Cut(b, "+")
	ar, apre, _ := strings.Cut(a, "-")
	br, bpre, _ := strings.Cut(b, "-")
	if c := compareVersionFields(ar, br); c != 0 {
		return c
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	}
	return compareVersionFields(apre, bpre)
}

func compareVersionFields(a, b string) int {
	af, bf := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(af) || i < len(bf); i++ {
		var x, y string
		if i < len(af) {
			x = af[i]
		}
		if i < len(bf) {
			y = bf[i]
		}
		switch {
		case x == y:
			continue
		case x == "":
			return -1
		case y == "":
			return 1
		}
		xnum, ynum := decimalField(x), decimalField(y)
		switch {
		case xnum && ynum:
			if c := compareDecimalFields(x, y); c != 0 {
				return c
			}
			continue
		case xnum:
			return -1 // numbers sort before words
		case ynum:
			return 1
		}
		return strings.Compare(x, y)
	}
	return 0
}

// decimalField reports whether s is a non-empty string of decimal digits.
func decimalField(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// compareDecimalFields compares two strings of decimal digits numerically
// without converting them to integers.
func compareDecimalFields(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if a == "" {
		a = "0"
	}
	if b == "" {
		b = "0"
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}
