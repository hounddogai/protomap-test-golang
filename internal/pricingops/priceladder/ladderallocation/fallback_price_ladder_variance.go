package ladderallocation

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackPriceLadderVarianceStatus where a fallback price ladder variance is in its life cycle.
type FallbackPriceLadderVarianceStatus string

const (
	FallbackPriceLadderVarianceStatusIdle     FallbackPriceLadderVarianceStatus = "idle"
	FallbackPriceLadderVarianceStatusWarming  FallbackPriceLadderVarianceStatus = "warming"
	FallbackPriceLadderVarianceStatusReady    FallbackPriceLadderVarianceStatus = "ready"
	FallbackPriceLadderVarianceStatusDraining FallbackPriceLadderVarianceStatus = "draining"
	FallbackPriceLadderVarianceStatusStopped  FallbackPriceLadderVarianceStatus = "stopped"
)

// FallbackPriceLadderVariance is one fallback price ladder variance, with what the planners need to act on
// it.
type FallbackPriceLadderVariance struct {
	Code       string
	Label      string
	Reviewer   string
	Capacity   int
	Attributes map[string]string
	VendorID   string
	GraceDays  int
	Pinned     bool
	Country    string
	Status     FallbackPriceLadderVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPriceLadderVariance) IsTerminal() bool {
	switch f.Status {
	case FallbackPriceLadderVarianceStatusStopped:
		return true
	}
	return false
}

func (f *FallbackPriceLadderVariance) CanMoveTo(next FallbackPriceLadderVarianceStatus) bool {
	switch f.Status {
	case FallbackPriceLadderVarianceStatusIdle:
		switch next {
		case FallbackPriceLadderVarianceStatusReady:
			return true
		}
		return false
	case FallbackPriceLadderVarianceStatusWarming:
		switch next {
		case FallbackPriceLadderVarianceStatusReady, FallbackPriceLadderVarianceStatusStopped:
			return true
		}
		return false
	case FallbackPriceLadderVarianceStatusReady:
		switch next {
		case FallbackPriceLadderVarianceStatusStopped:
			return true
		}
		return false
	case FallbackPriceLadderVarianceStatusDraining:
		return next == FallbackPriceLadderVarianceStatusStopped
	}
	return false
}

func (f *FallbackPriceLadderVariance) MoveTo(next FallbackPriceLadderVarianceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback price ladder variance %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackPriceLadderVariance) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FallbackPriceLadderVariance) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FallbackPriceLadderVariance) WeightedTotal() float64 {
	return math.Round((float64(f.GraceDays)-float64(f.Capacity))*100) / 100
}

func (f *FallbackPriceLadderVariance) Copy() *FallbackPriceLadderVariance {
	return &FallbackPriceLadderVariance{
		Code:       f.Code,
		Label:      f.Label,
		Reviewer:   f.Reviewer,
		Capacity:   f.Capacity,
		Attributes: f.Attributes,
		VendorID:   f.VendorID,
		GraceDays:  f.GraceDays,
		Pinned:     f.Pinned,
		Country:    f.Country,
		Status:     f.Status,
	}
}

func (f *FallbackPriceLadderVariance) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFallbackPriceLadderVariance starts a fallback price ladder variance in status idle.
func NewFallbackPriceLadderVariance(code string, label string) *FallbackPriceLadderVariance {
	return &FallbackPriceLadderVariance{
		Code:       code,
		Label:      label,
		Reviewer:   "",
		Capacity:   0,
		Attributes: map[string]string{},
		VendorID:   "",
		GraceDays:  0,
		Pinned:     false,
		Country:    "",
		Status:     FallbackPriceLadderVarianceStatusIdle,
	}
}

// FallbackPriceLadderVarianceRule is a rule a fallback price ladder variance must pass. Check returns its
// problems, or none.
type FallbackPriceLadderVarianceRule interface {
	Check(item *FallbackPriceLadderVariance) []string
}

type FallbackPriceLadderVarianceReviewerLengthRule struct {
	MaxLength int
}

var _ FallbackPriceLadderVarianceRule = (*FallbackPriceLadderVarianceReviewerLengthRule)(nil)

func (f *FallbackPriceLadderVarianceReviewerLengthRule) Check(item *FallbackPriceLadderVariance) []string {
	size := len(item.Reviewer)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackPriceLadderVarianceCapacityRangeRule struct {
	Min int
	Max int
}

var _ FallbackPriceLadderVarianceRule = (*FallbackPriceLadderVarianceCapacityRangeRule)(nil)

func (f *FallbackPriceLadderVarianceCapacityRangeRule) Check(item *FallbackPriceLadderVariance) []string {
	value := item.Capacity
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackPriceLadderVarianceVendorIDLengthRule struct {
	MaxLength int
}

var _ FallbackPriceLadderVarianceRule = (*FallbackPriceLadderVarianceVendorIDLengthRule)(nil)

func (f *FallbackPriceLadderVarianceVendorIDLengthRule) Check(item *FallbackPriceLadderVariance) []string {
	size := len(item.VendorID)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackPriceLadderVarianceValidator runs every rule of a fallback price ladder variance.
type FallbackPriceLadderVarianceValidator struct {
	Rules []FallbackPriceLadderVarianceRule
}

func (f *FallbackPriceLadderVarianceValidator) Validate(item *FallbackPriceLadderVariance) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackPriceLadderVarianceValidator) RequireValid(item *FallbackPriceLadderVariance) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPriceLadderVarianceValidator) ValidateAll(items []*FallbackPriceLadderVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPriceLadderVarianceValidator() *FallbackPriceLadderVarianceValidator {
	return &FallbackPriceLadderVarianceValidator{
		Rules: []FallbackPriceLadderVarianceRule{
			&FallbackPriceLadderVarianceReviewerLengthRule{MaxLength: 86400},
			&FallbackPriceLadderVarianceCapacityRangeRule{Min: 120, Max: 86400},
			&FallbackPriceLadderVarianceVendorIDLengthRule{MaxLength: 1000},
		},
	}
}

// FallbackPriceLadderVarianceReport totals of fallback price ladder variances by country.
type FallbackPriceLadderVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackPriceLadderVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackPriceLadderVarianceReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackPriceLadderVarianceReport(title string, items []*FallbackPriceLadderVariance, clockValue clock.Clock) *FallbackPriceLadderVarianceReport {
	groups := collections.GroupBy(items, func(entry *FallbackPriceLadderVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackPriceLadderVariance) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackPriceLadderVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func FallbackPriceLadderVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeFallbackPriceLadderVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FallbackPriceLadderVarianceBudgetFit counts how many amounts fit in a budget of 99426.0, in order.
func FallbackPriceLadderVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 99426.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeFallbackPriceLadderVariance runs the default retry policy against a probe that succeeds late.
func ProbeFallbackPriceLadderVariance() int {
	policy := retry.DefaultPolicy("fallback-price-ladder-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
