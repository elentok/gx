// Package bm25 ranks texts against a query with plain Okapi BM25. There are no
// stop words and no stemming: the study that chose this score used neither.
package bm25

import (
	"math"
	"strings"
	"unicode"
)

const (
	k1 = 1.2
	b  = 0.75
)

// words splits text into lowercase runs of letters and digits.
func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Index holds the word counts of a fixed set of texts.
type Index struct {
	counts  []map[string]int
	lengths []int
	df      map[string]int
	mean    float64
}

// New indexes docs. Scores weigh each word against all of them.
func New(docs []string) *Index {
	ix := &Index{df: map[string]int{}}
	total := 0
	for _, doc := range docs {
		ws := words(doc)
		counts := map[string]int{}
		for _, w := range ws {
			counts[w]++
		}
		for w := range counts {
			ix.df[w]++
		}
		ix.counts = append(ix.counts, counts)
		ix.lengths = append(ix.lengths, len(ws))
		total += len(ws)
	}
	if len(docs) > 0 {
		ix.mean = float64(total) / float64(len(docs))
	}
	return ix
}

// Scores returns the score of each indexed text, in the order given to New. A
// word that repeats in query counts each time. A text scores above zero exactly
// when it shares a word with query.
func (ix *Index) Scores(query string) []float64 {
	scores := make([]float64, len(ix.counts))
	n := float64(len(ix.counts))
	for _, w := range words(query) {
		df := float64(ix.df[w])
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		for i, counts := range ix.counts {
			if tf := float64(counts[w]); tf > 0 {
				norm := 1 - b + b*float64(ix.lengths[i])/ix.mean
				scores[i] += idf * tf * (k1 + 1) / (tf + k1*norm)
			}
		}
	}
	return scores
}
