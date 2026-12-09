package screen

import (
	"iter"
	"strconv"

	"deck2/internal/manifest"
)

// The prefixes of the ids of a screen's blocks and of its side panel's: a block inside another or in a tab's panel
// adds "-<index>" to the id around it, such as "b0-1-2".
const (
	mainPrefix = "b"
	sidePrefix = "s"
)

func blockID(prefix string, i int) string { return prefix + strconv.Itoa(i) }

// inside is the prefix of the ids of the blocks inside the block or tab panel id.
func inside(id string) string { return id + "-" }

// TabID is the id of the panel of the tab j of the block id in deck's protocol.
func TabID(id string, j int) string { return inside(id) + strconv.Itoa(j) }

// Walk yields each block of s, of its side panel and inside blocks and tabs, with its id, a block before those in it.
func Walk(s *manifest.Screen) iter.Seq2[string, *manifest.Block] {
	return func(yield func(string, *manifest.Block) bool) {
		_ = walk(mainPrefix, s.Blocks, yield) && walk(sidePrefix, s.Side, yield)
	}
}

func walk(prefix string, bs []manifest.Block, yield func(string, *manifest.Block) bool) bool {
	for i := range bs {
		id := blockID(prefix, i)
		if !yield(id, &bs[i]) || !walk(inside(id), bs[i].Blocks, yield) {
			return false
		}
		for j := range bs[i].Tabs {
			if !walk(inside(TabID(id, j)), bs[i].Tabs[j].Blocks, yield) {
				return false
			}
		}
	}
	return true
}
