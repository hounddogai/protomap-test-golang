package adjustment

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

// VarianceTargetStatus where a variance target is in its life cycle.
type VarianceTargetStatus string

const (
	VarianceTargetStatusProposed  VarianceTargetStatus = "proposed"
	VarianceTargetStatusApproved  VarianceTargetStatus = "approved"
	VarianceTargetStatusRejected  VarianceTargetStatus = "rejected"
	VarianceTargetStatusWithdrawn VarianceTargetStatus = "withdrawn"
)

// VarianceTarget is the record of a variance target and its current status.
type VarianceTarget struct {
	Code       string
	Label      string
	Revision   int
	Capacity   int
	Score      float64
	BasketSize int
	GraceDays  int
	SKU        string
	Title      string
	Pinned     bool
	Status     VarianceTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceTarget) IsTerminal() bool {
	switch v.Status {
	case VarianceTargetStatusWithdrawn:
		return true
	}
	return false
}

func (v *VarianceTarget) CanMoveTo(next VarianceTargetStatus) bool {
	switch v.Status {
	case VarianceTargetStatusProposed:
		switch next {
		case VarianceTargetStatusApproved:
			return true
		}
		return false
	case VarianceTargetStatusApproved:
		switch next {
		case VarianceTargetStatusWithdrawn:
			return true
		}
		return false
	case VarianceTargetStatusRejected:
		return next == VarianceTargetStatusWithdrawn
	}
	return false
}

func (v *VarianceTarget) MoveTo(next VarianceTargetStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance target %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.Revision += 1
	return nil
}

func (v *VarianceTarget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "variance target", v.Code)
}

func (v *VarianceTarget) AdjustedLoad() float64 {
	return math.Round((v.Score-float64(v.GraceDays))*100) / 100
}

func (v *VarianceTarget) Copy() *VarianceTarget {
	return &VarianceTarget{
		Code:       v.Code,
		Label:      v.Label,
		Revision:   v.Revision,
		Capacity:   v.Capacity,
		Score:      v.Score,
		BasketSize: v.BasketSize,
		GraceDays:  v.GraceDays,
		SKU:        v.SKU,
		Title:      v.Title,
		Pinned:     v.Pinned,
		Status:     v.Status,
	}
}

func (v *VarianceTarget) GroupKey() string {
	return text.Normalize(v.Label)
}

// NewVarianceTarget starts a variance target in status proposed.
func NewVarianceTarget(code string, label string) *VarianceTarget {
	return &VarianceTarget{
		Code:       code,
		Label:      label,
		Revision:   0,
		Capacity:   0,
		Score:      0.0,
		BasketSize: 0,
		GraceDays:  0,
		SKU:        "",
		Title:      "",
		Pinned:     false,
		Status:     VarianceTargetStatusProposed,
	}
}

// VarianceTargetView how screens and exports show a variance target.
type VarianceTargetView struct {
	CodeText    string
	LabelText   string
	Revision    string
	Capacity    string
	Score       string
	BasketSize  string
	GraceDays   string
	SKU         string
	Title       string
	Pinned      string
	StatusLabel string
}

func ToVarianceTargetView(item *VarianceTarget) *VarianceTargetView {
	return &VarianceTargetView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		Revision:    strconv.Itoa(item.Revision),
		Capacity:    strconv.Itoa(item.Capacity),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		BasketSize:  strconv.Itoa(item.BasketSize),
		GraceDays:   strconv.Itoa(item.GraceDays),
		SKU:         item.SKU,
		Title:       text.Truncate(item.Title, 40),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceTargetViews(items []*VarianceTarget) []*VarianceTargetView {
	views := []*VarianceTargetView{}
	for _, item := range items {
		views = append(views, ToVarianceTargetView(item))
	}
	return views
}

func SumVarianceTargetView(view *VarianceTargetView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedRevision) + float64(parsedCapacity) + parsedScore, nil
}

// VarianceTargetReport totals of variance targets by label.
type VarianceTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceTargetReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceTargetReport(title string, items []*VarianceTarget, clockValue clock.Clock) *VarianceTargetReport {
	groups := collections.GroupBy(items, func(entry *VarianceTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceTarget) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceTargetBudgetFit counts how many amounts fit in a budget of 34862.0, in order.
func VarianceTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34862.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func VarianceTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func VarianceTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.74
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyVarianceTarget names the band a variance target score falls in.
func ClassifyVarianceTarget(score float64) string {
	if score < 27.0 {
		return "ok"
	}
	if score < 94.5 {
		return "low"
	}
	return "minimal"
}
