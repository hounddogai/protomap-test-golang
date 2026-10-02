// Package collections holds generic helpers over lists and maps.
package collections

import (
	"slices"
)

// Filter returns the items keep accepts, in order.
func Filter[T any](items []T, keep func(T) bool) []T {
	out := []T{}
	for _, item := range items {
		if keep(item) {
			out = append(out, item)
		}
	}
	return out
}

func CountBy[T any](items []T, key func(T) string) map[string]int {
	counts := map[string]int{}
	for _, item := range items {
		counts[key(item)] += 1
	}
	return counts
}

// GroupBy groups items by key, keeping each group in input order.
func GroupBy[T any](items []T, key func(T) string) map[string][]T {
	groups := map[string][]T{}
	for _, item := range items {
		groups[key(item)] = append(groups[key(item)], item)
	}
	return groups
}

func First[T any](items []T, pred func(T) bool) (T, bool) {
	for _, item := range items {
		if pred(item) {
			return item, true
		}
	}
	return *new(T), false
}

func AnyMatch[T any](items []T, pred func(T) bool) bool {
	for _, item := range items {
		if pred(item) {
			return true
		}
	}
	return false
}

func AllMatch[T any](items []T, pred func(T) bool) bool {
	for _, item := range items {
		if !pred(item) {
			return false
		}
	}
	return true
}

func SumBy[T any](items []T, measure func(T) float64) float64 {
	total := 0.0
	for _, item := range items {
		total += measure(item)
	}
	return total
}

// Chunk splits items into batches of at most size, the last one shorter.
func Chunk[T any](items []T, size int) [][]T {
	chunks := [][]T{}
	if size <= 0 {
		return chunks
	}
	current := []T{}
	for _, item := range items {
		current = append(current, item)
		if len(current) == size {
			chunks = append(chunks, current)
			current = []T{}
		}
	}
	if len(current) > 0 {
		chunks = append(chunks, current)
	}
	return chunks
}

// SortedBy returns a copy of items ordered by score, highest first. The sort is stable.
func SortedBy[T any](items []T, score func(T) float64) []T {
	sorted := slices.Clone(items)
	for i := range len(sorted) {
		j := i
		for j > 0 && score(sorted[j-1]) < score(sorted[j]) {
			swap := sorted[j]
			sorted[j] = sorted[j-1]
			sorted[j-1] = swap
			j = j - 1
		}
	}
	return sorted
}

// UniqueStrings drops repeated values, keeping the first of each.
func UniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func Take[T any](items []T, count int) []T {
	out := []T{}
	for _, item := range items {
		if len(out) >= count {
			break
		}
		out = append(out, item)
	}
	return out
}
