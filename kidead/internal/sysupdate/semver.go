// SPDX-License-Identifier: Apache-2.0

package sysupdate

import (
	"strconv"
	"strings"
)

type parsedSemVer struct {
	major   int
	minor   int
	patch   int
	pre     []string
	isValid bool
}

func parseSemVer(raw string) parsedSemVer {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var prePart string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		prePart = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return parsedSemVer{}
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil || maj < 0 {
		return parsedSemVer{}
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil || min < 0 {
		return parsedSemVer{}
	}
	pat := 0
	if len(parts) == 3 {
		pat, err = strconv.Atoi(parts[2])
		if err != nil || pat < 0 {
			return parsedSemVer{}
		}
	}
	var pre []string
	if prePart != "" {
		pre = strings.Split(prePart, ".")
	}
	return parsedSemVer{
		major:   maj,
		minor:   min,
		patch:   pat,
		pre:     pre,
		isValid: true,
	}
}

// HasPrerelease reports whether a SemVer string carries a pre-release suffix (e.g. -beta.1).
func HasPrerelease(raw string) bool {
	p := parseSemVer(raw)
	return p.isValid && len(p.pre) > 0
}

// CompareVersions compares two SemVer 2.0 version strings (optional leading "v").
// Returns -1 if a < b, 0 if a == b, and 1 if a > b.
func CompareVersions(a, b string) int {
	pa := parseSemVer(a)
	pb := parseSemVer(b)
	if !pa.isValid || !pb.isValid {
		na := strings.TrimPrefix(strings.TrimSpace(a), "v")
		nb := strings.TrimPrefix(strings.TrimSpace(b), "v")
		switch {
		case na < nb:
			return -1
		case na > nb:
			return 1
		default:
			return 0
		}
	}
	if pa.major != pb.major {
		if pa.major < pb.major {
			return -1
		}
		return 1
	}
	if pa.minor != pb.minor {
		if pa.minor < pb.minor {
			return -1
		}
		return 1
	}
	if pa.patch != pb.patch {
		if pa.patch < pb.patch {
			return -1
		}
		return 1
	}
	// Release version > pre-release version when core numbers match.
	if len(pa.pre) == 0 && len(pb.pre) == 0 {
		return 0
	}
	if len(pa.pre) == 0 {
		return 1
	}
	if len(pb.pre) == 0 {
		return -1
	}

	limit := len(pa.pre)
	if len(pb.pre) < limit {
		limit = len(pb.pre)
	}
	for i := 0; i < limit; i++ {
		if pa.pre[i] == pb.pre[i] {
			continue
		}
		na, errA := strconv.Atoi(pa.pre[i])
		nb, errB := strconv.Atoi(pb.pre[i])
		switch {
		case errA == nil && errB == nil:
			if na < nb {
				return -1
			}
			return 1
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		case pa.pre[i] < pb.pre[i]:
			return -1
		default:
			return 1
		}
	}
	if len(pa.pre) < len(pb.pre) {
		return -1
	}
	if len(pa.pre) > len(pb.pre) {
		return 1
	}
	return 0
}
