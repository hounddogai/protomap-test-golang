package collections

import (
	"testing"
)

func TestChunksIntoBatches(t *testing.T) {
	items := []int{1, 2, 3, 4, 5, 6, 7}
	chunks := Chunk(items, 3)
	if got, want := len(chunks), 3; got != want {
		t.Errorf("chunks: got %v, want %v", got, want)
	}
	if got, want := len(chunks[2]), 1; got != want {
		t.Errorf("last chunk: got %v, want %v", got, want)
	}
}

func TestFiltersAndCounts(t *testing.T) {
	items := []int{4, 9, 15, 16, 23, 42}
	even := Filter(items, func(n int) bool { return n%2 == 0 })
	if got, want := len(even), 3; got != want {
		t.Errorf("even: got %v, want %v", got, want)
	}
	counts := CountBy(items, func(n int) string {
		if n > 10 {
			return "big"
		}
		return "small"
	})
	if got, want := counts["big"], 4; got != want {
		t.Errorf("big: got %v, want %v", got, want)
	}
}

func TestDropsRepeatedStrings(t *testing.T) {
	if got, want := len(UniqueStrings([]string{"a", "b", "a"})), 2; got != want {
		t.Errorf("unique: got %v, want %v", got, want)
	}
}
