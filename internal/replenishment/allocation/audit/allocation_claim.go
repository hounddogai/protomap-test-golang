package audit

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

// AllocationClaimStatus where a allocation claim is in its life cycle.
type AllocationClaimStatus string

const (
	AllocationClaimStatusDraft     AllocationClaimStatus = "draft"
	AllocationClaimStatusPending   AllocationClaimStatus = "pending"
	AllocationClaimStatusActive    AllocationClaimStatus = "active"
	AllocationClaimStatusSuspended AllocationClaimStatus = "suspended"
	AllocationClaimStatusClosed    AllocationClaimStatus = "closed"
)

// AllocationClaim is a allocation claim as the allocation team keeps it.
type AllocationClaim struct {
	Code     string
	Label    string
	Retries  int
	Notes    string
	Name     string
	Version  int
	Capacity int
	Brand    string
	Pinned   bool
	Status   AllocationClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationClaim) IsTerminal() bool {
	switch a.Status {
	case AllocationClaimStatusClosed:
		return true
	}
	return false
}

func (a *AllocationClaim) CanMoveTo(next AllocationClaimStatus) bool {
	switch a.Status {
	case AllocationClaimStatusDraft:
		switch next {
		case AllocationClaimStatusActive, AllocationClaimStatusSuspended:
			return true
		}
		return false
	case AllocationClaimStatusPending:
		return next == AllocationClaimStatusSuspended
	case AllocationClaimStatusActive:
		return next == AllocationClaimStatusSuspended
	case AllocationClaimStatusSuspended:
		switch next {
		case AllocationClaimStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationClaim) MoveTo(next AllocationClaimStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation claim %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AllocationClaim) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Label)
}

func (a *AllocationClaim) WeightedValue() float64 {
	return math.Round((float64(a.Capacity)+float64(a.Retries))*100) / 100
}

func (a *AllocationClaim) Copy() *AllocationClaim {
	return &AllocationClaim{
		Code:     a.Code,
		Label:    a.Label,
		Retries:  a.Retries,
		Notes:    a.Notes,
		Name:     a.Name,
		Version:  a.Version,
		Capacity: a.Capacity,
		Brand:    a.Brand,
		Pinned:   a.Pinned,
		Status:   a.Status,
	}
}

func (a *AllocationClaim) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAllocationClaim starts a allocation claim in status draft.
func NewAllocationClaim(code string, label string) *AllocationClaim {
	return &AllocationClaim{
		Code:     code,
		Label:    label,
		Retries:  0,
		Notes:    "",
		Name:     "",
		Version:  0,
		Capacity: 0,
		Brand:    "",
		Pinned:   false,
		Status:   AllocationClaimStatusDraft,
	}
}

// AllocationClaimRule is a rule a allocation claim must pass. Check returns its problems, or none.
type AllocationClaimRule interface {
	Check(item *AllocationClaim) []string
}

type AllocationClaimRequiredLabelRule struct {
	Message string
}

var _ AllocationClaimRule = (*AllocationClaimRequiredLabelRule)(nil)

func (a *AllocationClaimRequiredLabelRule) Check(item *AllocationClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationClaimNameLengthRule struct {
	MaxLength int
}

var _ AllocationClaimRule = (*AllocationClaimNameLengthRule)(nil)

func (a *AllocationClaimNameLengthRule) Check(item *AllocationClaim) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationClaimRetriesRangeRule struct {
	Min int
	Max int
}

var _ AllocationClaimRule = (*AllocationClaimRetriesRangeRule)(nil)

func (a *AllocationClaimRetriesRangeRule) Check(item *AllocationClaim) []string {
	value := item.Retries
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationClaimAllowedLabelRule struct {
	Allowed []string
}

var _ AllocationClaimRule = (*AllocationClaimAllowedLabelRule)(nil)

func (a *AllocationClaimAllowedLabelRule) Check(item *AllocationClaim) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is inconsistent", item.Label)}
	}
	return []string{}
}

// AllocationClaimValidator runs every rule of a allocation claim.
type AllocationClaimValidator struct {
	Rules []AllocationClaimRule
}

func (a *AllocationClaimValidator) Validate(item *AllocationClaim) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AllocationClaimValidator) RequireValid(item *AllocationClaim) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationClaimValidator) ValidateAll(items []*AllocationClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationClaimValidator() *AllocationClaimValidator {
	return &AllocationClaimValidator{
		Rules: []AllocationClaimRule{
			&AllocationClaimRequiredLabelRule{Message: "allocation claim needs an entry"},
			&AllocationClaimNameLengthRule{MaxLength: 16},
			&AllocationClaimRetriesRangeRule{Min: 120, Max: 86400},
			&AllocationClaimAllowedLabelRule{Allowed: []string{"seasonal", "strict", "adaptive"}},
		},
	}
}

// AllocationClaimStep is one step of the allocation claim calculation.
type AllocationClaimStep interface {
	Describe() string
	Adjust(item *AllocationClaim, value float64) float64
}

type FlaggedAllocationClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AllocationClaimStep = (*FlaggedAllocationClaimAdjuster)(nil)

func (f *FlaggedAllocationClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAllocationClaimAdjuster) Adjust(item *AllocationClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredAllocationClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AllocationClaimStep = (*TieredAllocationClaimAdjuster)(nil)

func (taca *TieredAllocationClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taca.Bounds))
}

func (taca *TieredAllocationClaimAdjuster) Adjust(item *AllocationClaim, value float64) float64 {
	for index := range len(taca.Bounds) {
		if value <= taca.Bounds[index] && index < len(taca.Rates) {
			return value * taca.Rates[index]
		}
	}
	return value
}

type RoundingAllocationClaimAdjuster struct {
	Step float64
}

var _ AllocationClaimStep = (*RoundingAllocationClaimAdjuster)(nil)

func (r *RoundingAllocationClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationClaimAdjuster) Adjust(item *AllocationClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// AllocationClaimEngine runs the allocation claim steps in order and keeps a trace of each.
type AllocationClaimEngine struct {
	Steps   []AllocationClaimStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationClaimEngine) Evaluate(item *AllocationClaim) float64 {
	current := item.WeightedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationClaimEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationClaimEngine) EvaluateAll(items []*AllocationClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAllocationClaimEngine(flagsValue *flags.Registry) *AllocationClaimEngine {
	return &AllocationClaimEngine{
		Steps: []AllocationClaimStep{
			&FlaggedAllocationClaimAdjuster{Flags: flagsValue, Flag: "allocation-claim-batched", Percent: 2.2},
			&TieredAllocationClaimAdjuster{
				Bounds: []float64{3505.0, 3590.0, 4829.0, 6968.0},
				Rates:  []float64{0.84, 1.17, 1.07, 0.85},
			},
			&RoundingAllocationClaimAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 81407.3,
	}
}

// AllocationClaimReport totals of allocation claims by label.
type AllocationClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationClaimReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationClaimReport(title string, items []*AllocationClaim, clockValue clock.Clock) *AllocationClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &AllocationClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AllocationClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func MergeAllocationClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AllocationClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
