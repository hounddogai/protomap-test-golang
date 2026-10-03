package text

import (
	"testing"
)

func TestNormalizesCaseAndSpace(t *testing.T) {
	if got, want := Normalize("  Mixed Case "), "mixed case"; got != want {
		t.Errorf("normalizes case and space: got %v, want %v", got, want)
	}
}

func TestSlugifiesNames(t *testing.T) {
	if got, want := Slugify(" Spring  Sale 2026 "), "spring-sale-2026"; got != want {
		t.Errorf("slugifies names: got %v, want %v", got, want)
	}
}

func TestTruncatesLongValues(t *testing.T) {
	if got, want := Truncate("abcdefghij", 6), "abc..."; got != want {
		t.Errorf("truncates long values: got %v, want %v", got, want)
	}
}

func TestKeepsShortValues(t *testing.T) {
	if got, want := Truncate("abc", 6), "abc"; got != want {
		t.Errorf("keeps short values: got %v, want %v", got, want)
	}
}

func TestMasksAllButTheTail(t *testing.T) {
	if got, want := MaskTail("4111111111111111", 4), "************1111"; got != want {
		t.Errorf("masks all but the tail: got %v, want %v", got, want)
	}
}

func TestCountsWords(t *testing.T) {
	if got, want := WordCount("  one two  three "), 3; got != want {
		t.Errorf("counts words: got %v, want %v", got, want)
	}
}

func TestFitsToAWidth(t *testing.T) {
	if got, want := Fit("ab", 4), "ab  "; got != want {
		t.Errorf("fits to a width: got %v, want %v", got, want)
	}
}

func TestJoinsOnlyNonEmptyParts(t *testing.T) {
	if got, want := JoinNonEmpty([]string{"a", " ", "b"}, "/"), "a/b"; got != want {
		t.Errorf("joined: got %v, want %v", got, want)
	}
	if !(ContainsAny("Late Fee", []string{"fee"})) {
		t.Errorf("unexpected contains fee")
	}
}
