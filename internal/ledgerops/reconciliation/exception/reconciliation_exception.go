// Package exception holds the reconciliation exception records of ledgerops's reconciliation work, and the
// rules, stores, and calculations around them.
package exception

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationExceptionStatus where a reconciliation exception is in its life cycle.
type ReconciliationExceptionStatus string

const (
	ReconciliationExceptionStatusProposed  ReconciliationExceptionStatus = "proposed"
	ReconciliationExceptionStatusApproved  ReconciliationExceptionStatus = "approved"
	ReconciliationExceptionStatusRejected  ReconciliationExceptionStatus = "rejected"
	ReconciliationExceptionStatusWithdrawn ReconciliationExceptionStatus = "withdrawn"
)

// ReconciliationException is the record of a reconciliation exception and its current status.
type ReconciliationException struct {
	Code            string
	Label           string
	DurationMinutes int
	Revision        int
	Retries         int
	SKU             string
	Priority        int
	Limit           int
	Status          ReconciliationExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationException) IsTerminal() bool {
	switch r.Status {
	case ReconciliationExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (r *ReconciliationException) CanMoveTo(next ReconciliationExceptionStatus) bool {
	switch r.Status {
	case ReconciliationExceptionStatusProposed:
		return next == ReconciliationExceptionStatusApproved
	case ReconciliationExceptionStatusApproved:
		switch next {
		case ReconciliationExceptionStatusRejected, ReconciliationExceptionStatusWithdrawn:
			return true
		}
		return false
	case ReconciliationExceptionStatusRejected:
		switch next {
		case ReconciliationExceptionStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationException) MoveTo(next ReconciliationExceptionStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation exception %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *ReconciliationException) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *ReconciliationException) EffectiveVolume() float64 {
	return math.Round(float64(r.DurationMinutes)*float64(r.Retries)*100) / 100
}

func (r *ReconciliationException) Copy() *ReconciliationException {
	return &ReconciliationException{
		Code:            r.Code,
		Label:           r.Label,
		DurationMinutes: r.DurationMinutes,
		Revision:        r.Revision,
		Retries:         r.Retries,
		SKU:             r.SKU,
		Priority:        r.Priority,
		Limit:           r.Limit,
		Status:          r.Status,
	}
}

func (r *ReconciliationException) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewReconciliationException starts a reconciliation exception in status proposed.
func NewReconciliationException(code string, label string) *ReconciliationException {
	return &ReconciliationException{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		Revision:        0,
		Retries:         0,
		SKU:             "",
		Priority:        0,
		Limit:           0,
		Status:          ReconciliationExceptionStatusProposed,
	}
}

// ReconciliationExceptionRule is a rule a reconciliation exception must pass. Check returns its problems, or
// none.
type ReconciliationExceptionRule interface {
	Check(item *ReconciliationException) []string
}

type ReconciliationExceptionAllowedCodeRule struct {
	Allowed []string
}

var _ ReconciliationExceptionRule = (*ReconciliationExceptionAllowedCodeRule)(nil)

func (r *ReconciliationExceptionAllowedCodeRule) Check(item *ReconciliationException) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is below minimum", item.Code)}
	}
	return []string{}
}

type ReconciliationExceptionSKULengthRule struct {
	MaxLength int
}

var _ ReconciliationExceptionRule = (*ReconciliationExceptionSKULengthRule)(nil)

func (r *ReconciliationExceptionSKULengthRule) Check(item *ReconciliationException) []string {
	size := len(item.SKU)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationExceptionRequiredCodeRule struct {
	Message string
}

var _ ReconciliationExceptionRule = (*ReconciliationExceptionRequiredCodeRule)(nil)

func (r *ReconciliationExceptionRequiredCodeRule) Check(item *ReconciliationException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationExceptionValidator runs every rule of a reconciliation exception.
type ReconciliationExceptionValidator struct {
	Rules []ReconciliationExceptionRule
}

func (r *ReconciliationExceptionValidator) Validate(item *ReconciliationException) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (r *ReconciliationExceptionValidator) RequireValid(item *ReconciliationException) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationExceptionValidator) ValidateAll(items []*ReconciliationException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationExceptionValidator() *ReconciliationExceptionValidator {
	return &ReconciliationExceptionValidator{
		Rules: []ReconciliationExceptionRule{
			&ReconciliationExceptionAllowedCodeRule{Allowed: []string{}},
			&ReconciliationExceptionSKULengthRule{MaxLength: 3600},
			&ReconciliationExceptionRequiredCodeRule{Message: "reconciliation exception needs a value"},
		},
	}
}

// ReconciliationExceptionStep is one step of the reconciliation exception calculation.
type ReconciliationExceptionStep interface {
	Describe() string
	Adjust(item *ReconciliationException, value float64) float64
}

type MinimumReconciliationExceptionAdjuster struct {
	Minimum float64
}

var _ ReconciliationExceptionStep = (*MinimumReconciliationExceptionAdjuster)(nil)

func (m *MinimumReconciliationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumReconciliationExceptionAdjuster) Adjust(item *ReconciliationException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedReconciliationExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationExceptionStep = (*FlaggedReconciliationExceptionAdjuster)(nil)

func (f *FlaggedReconciliationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationExceptionAdjuster) Adjust(item *ReconciliationException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredReconciliationExceptionAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationExceptionStep = (*TieredReconciliationExceptionAdjuster)(nil)

func (trea *TieredReconciliationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trea.Bounds))
}

func (trea *TieredReconciliationExceptionAdjuster) Adjust(item *ReconciliationException, value float64) float64 {
	for index := range len(trea.Bounds) {
		if value <= trea.Bounds[index] && index < len(trea.Rates) {
			return value * trea.Rates[index]
		}
	}
	return value
}

// ReconciliationExceptionEngine runs the reconciliation exception steps in order and keeps a trace of each.
type ReconciliationExceptionEngine struct {
	Steps   []ReconciliationExceptionStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationExceptionEngine) Evaluate(item *ReconciliationException) float64 {
	current := item.EffectiveVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *ReconciliationExceptionEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationExceptionEngine) EvaluateAll(items []*ReconciliationException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultReconciliationExceptionEngine(flagsValue *flags.Registry) *ReconciliationExceptionEngine {
	return &ReconciliationExceptionEngine{
		Steps: []ReconciliationExceptionStep{
			&MinimumReconciliationExceptionAdjuster{Minimum: 21.0},
			&FlaggedReconciliationExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-exception-primary",
				Percent: 1.5,
			},
			&TieredReconciliationExceptionAdjuster{
				Bounds: []float64{2262.0, 2953.0, 9625.0},
				Rates:  []float64{0.97, 1.12, 0.95},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 47413.5,
	}
}

// ReconciliationExceptionReport totals of reconciliation exceptions by label.
type ReconciliationExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *ReconciliationExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *ReconciliationExceptionReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildReconciliationExceptionReport(title string, items []*ReconciliationException, clockValue clock.Clock) *ReconciliationExceptionReport {
	groups := collections.GroupBy(items, func(entry *ReconciliationException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ReconciliationException) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ReconciliationExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func ReconciliationExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func ReconciliationExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
