// Package overrideitem holds the task override records of storeops's task work, and the rules, stores, and
// calculations around them.
package overrideitem

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TaskOverrideStatus where a task override is in its life cycle.
type TaskOverrideStatus string

const (
	TaskOverrideStatusDraft     TaskOverrideStatus = "draft"
	TaskOverrideStatusPending   TaskOverrideStatus = "pending"
	TaskOverrideStatusActive    TaskOverrideStatus = "active"
	TaskOverrideStatusSuspended TaskOverrideStatus = "suspended"
	TaskOverrideStatusClosed    TaskOverrideStatus = "closed"
)

// TaskOverride is a task override. Its code is unique within a tenant.
type TaskOverride struct {
	Code       string
	Label      string
	Cost       float64
	Weight     float64
	Title      string
	Version    int
	Locale     string
	WindowDays int
	Status     TaskOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (to *TaskOverride) IsTerminal() bool {
	switch to.Status {
	case TaskOverrideStatusClosed:
		return true
	}
	return false
}

func (to *TaskOverride) CanMoveTo(next TaskOverrideStatus) bool {
	switch to.Status {
	case TaskOverrideStatusDraft:
		return next == TaskOverrideStatusPending || next == TaskOverrideStatusSuspended
	case TaskOverrideStatusPending:
		return next == TaskOverrideStatusSuspended
	case TaskOverrideStatusActive:
		return next == TaskOverrideStatusSuspended || next == TaskOverrideStatusClosed
	case TaskOverrideStatusSuspended:
		switch next {
		case TaskOverrideStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (to *TaskOverride) MoveTo(next TaskOverrideStatus) error {
	if !to.CanMoveTo(next) {
		return fmt.Errorf("task override %v cannot move from %v to %v", to.Code, to.Status, next)
	}
	to.Status = next
	to.Version += 1
	return nil
}

func (to *TaskOverride) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", to.Code, to.Label)
}

func (to *TaskOverride) NetLoad() float64 {
	return math.Round(float64(to.WindowDays)*float64(to.Version)*100) / 100
}

func (to *TaskOverride) Copy() *TaskOverride {
	return &TaskOverride{
		Code:       to.Code,
		Label:      to.Label,
		Cost:       to.Cost,
		Weight:     to.Weight,
		Title:      to.Title,
		Version:    to.Version,
		Locale:     to.Locale,
		WindowDays: to.WindowDays,
		Status:     to.Status,
	}
}

func (to *TaskOverride) GroupKey() string {
	return text.Normalize(to.Locale)
}

// NewTaskOverride starts a task override in status draft.
func NewTaskOverride(code string, label string) *TaskOverride {
	return &TaskOverride{
		Code:       code,
		Label:      label,
		Cost:       0.0,
		Weight:     0.0,
		Title:      "",
		Version:    0,
		Locale:     "",
		WindowDays: 0,
		Status:     TaskOverrideStatusDraft,
	}
}

// TaskOverrideReport totals of task overrides by locale.
type TaskOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tor *TaskOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tor.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tor.Totals[key] })
	return collections.Take(ranked, count)
}

func (tor *TaskOverrideReport) Render() string {
	tableValue := table.NewTable(tor.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tor.Totals)) {
		total := tor.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tor.Totals)) {
		total := tor.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tor.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTaskOverrideReport(title string, items []*TaskOverride, clockValue clock.Clock) *TaskOverrideReport {
	groups := collections.GroupBy(items, func(entry *TaskOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TaskOverride) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &TaskOverrideReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeTaskOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeTaskOverrideCode puts a task override code in its canonical TO- form.
func NormalizeTaskOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TO-") {
		return clean
	}
	return fmt.Sprintf("TO-%v", strings.ReplaceAll(clean, " ", "-"))
}
