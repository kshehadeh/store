package app

import (
	"strings"

	"charm.land/bubbles/v2/list"

	"github.com/kshehadeh/store/internal/provider"
	"github.com/kshehadeh/store/internal/tags"
)

// explorerFilter combines fuzzy text search with the same whole-segment tag
// matching used by list and pull. Each tag: term must match an item's tags.
func explorerFilter(items []provider.Item) list.FilterFunc {
	return func(query string, targets []string) []list.Rank {
		var filters, words []string
		for _, word := range strings.Fields(query) {
			if raw, ok := strings.CutPrefix(word, "tag:"); ok {
				filter, err := tags.Normalize(raw)
				if err != nil {
					return nil
				}
				filters = append(filters, filter)
			} else {
				words = append(words, word)
			}
		}
		if len(filters) == 0 {
			return list.DefaultFilter(query, targets)
		}
		var ranks []list.Rank
		if len(words) > 0 {
			ranks = list.DefaultFilter(strings.Join(words, " "), targets)
		} else {
			for i := range targets {
				ranks = append(ranks, list.Rank{Index: i})
			}
		}
		var matches []list.Rank
		for _, rank := range ranks {
			if tags.MatchesAll(items[rank.Index].Tags, filters) {
				matches = append(matches, rank)
			}
		}
		return matches
	}
}
