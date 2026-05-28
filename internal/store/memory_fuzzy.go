package store

import (
	"math"
	"strings"
	"unicode"
)

// MemoryFuzzyScore returns a relevance score in the range [0,1].
// It blends path and content similarity, prefers exact substrings, and falls
// back to token-level fuzzy matching so short natural-language queries still
// surface the best few chunks.
func MemoryFuzzyScore(query, path, text string) float64 {
	query = normalizeMemoryText(query)
	if query == "" {
		return 0
	}

	pathScore := fuzzyTextScore(query, normalizeMemoryText(path))
	textScore := fuzzyTextScore(query, normalizeMemoryText(text))

	// Strong substring matches should dominate.
	if strings.Contains(normalizeMemoryText(text), query) {
		textScore = math.Max(textScore, 0.94)
	}
	if strings.Contains(normalizeMemoryText(path), query) {
		pathScore = math.Max(pathScore, 0.92)
	}

	// Weighted blend favors content over path, but path still helps rank
	// similarly named files ahead of weaker content matches.
	score := textScore*0.82 + pathScore*0.18
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

func fuzzyTextScore(query, text string) float64 {
	if query == "" || text == "" {
		return 0
	}
	if query == text {
		return 1
	}

	qTokens := tokenizeMemoryText(query)
	if len(qTokens) == 0 {
		return jaroWinklerScore(query, text)
	}

	tTokens := tokenizeMemoryText(text)
	if len(tTokens) == 0 {
		return jaroWinklerScore(query, text)
	}

	var total float64
	for _, qt := range qTokens {
		best := 0.0
		for _, tt := range tTokens {
			s := tokenSimilarity(qt, tt)
			if s > best {
				best = s
				if best == 1 {
					break
				}
			}
		}
		total += best
	}

	tokenScore := total / float64(len(qTokens))
	phraseScore := jaroWinklerScore(query, text)
	if phraseScore > tokenScore {
		tokenScore = phraseScore
	}
	return tokenScore
}

func tokenSimilarity(a, b string) float64 {
	if a == b {
		return 1
	}
	if a == "" || b == "" {
		return 0
	}
	if strings.HasPrefix(a, b) || strings.HasPrefix(b, a) {
		return 0.96
	}
	if strings.Contains(a, b) || strings.Contains(b, a) {
		return 0.9
	}
	return jaroWinklerScore(a, b)
}

func normalizeMemoryText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastSpace = false
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '\\' || r == '.' || r == ':' || r == ',' || r == ';' || r == '(' || r == ')' || r == '[' || r == ']' || r == '{' || r == '}' || r == '|':
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func tokenizeMemoryText(s string) []string {
	norm := normalizeMemoryText(s)
	if norm == "" {
		return nil
	}
	return strings.Fields(norm)
}

func jaroWinklerScore(a, b string) float64 {
	a = strings.ToLower(a)
	b = strings.ToLower(b)

	if a == b {
		return 1
	}
	if a == "" || b == "" {
		return 0
	}

	matchDist := maxInt(maxInt(len(a), len(b))/2-1, 0)
	aMatched := make([]bool, len(a))
	bMatched := make([]bool, len(b))

	var matches, transpositions float64
	for i := range a {
		lo := maxInt(0, i-matchDist)
		hi := minInt(len(b), i+matchDist+1)
		for j := lo; j < hi; j++ {
			if bMatched[j] || a[i] != b[j] {
				continue
			}
			aMatched[i] = true
			bMatched[j] = true
			matches++
			break
		}
	}
	if matches == 0 {
		return 0
	}

	k := 0
	for i := range a {
		if !aMatched[i] {
			continue
		}
		for k < len(b) && !bMatched[k] {
			k++
		}
		if k < len(b) && a[i] != b[k] {
			transpositions++
		}
		k++
	}

	jaro := (matches/float64(len(a)) + matches/float64(len(b)) + (matches-transpositions/2)/matches) / 3

	prefix := 0
	for i := 0; i < minInt(4, minInt(len(a), len(b))); i++ {
		if a[i] == b[i] {
			prefix++
		} else {
			break
		}
	}

	return jaro + float64(prefix)*0.1*(1-jaro)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
