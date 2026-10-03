package group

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

// FeeMappingStatus where a fee mapping is in its life cycle.
type FeeMappingStatus string

const (
	FeeMappingStatusPlanned    FeeMappingStatus = "planned"
	FeeMappingStatusScheduled  FeeMappingStatus = "scheduled"
	FeeMappingStatusInProgress FeeMappingStatus = "in_progress"
	FeeMappingStatusCompleted  FeeMappingStatus = "completed"
	FeeMappingStatusCancelled  FeeMappingStatus = "cancelled"
)

// FeeMapping is a fee mapping. Its code is unique within a tenant.
type FeeMapping struct {
	Code     string
	Name     string
	Title    string
	Segment  string
	Revision int
	Minimum  float64
	Status   FeeMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeMapping) IsTerminal() bool {
	switch f.Status {
	case FeeMappingStatusCancelled:
		return true
	}
	return false
}

func (f *FeeMapping) CanMoveTo(next FeeMappingStatus) bool {
	switch f.Status {
	case FeeMappingStatusPlanned:
		return next == FeeMappingStatusScheduled || next == FeeMappingStatusCancelled
	case FeeMappingStatusScheduled:
		switch next {
		case FeeMappingStatusInProgress, FeeMappingStatusCompleted:
			return true
		}
		return false
	case FeeMappingStatusInProgress:
		return next == FeeMappingStatusCompleted || next == FeeMappingStatusCancelled
	case FeeMappingStatusCompleted:
		switch next {
		case FeeMappingStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FeeMapping) MoveTo(next FeeMappingStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee mapping %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FeeMapping) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FeeMapping) ProjectedVolume() float64 {
	return math.Round((float64(f.Revision)+f.Minimum)*100) / 100
}

func (f *FeeMapping) Copy() *FeeMapping {
	return &FeeMapping{
		Code:     f.Code,
		Name:     f.Name,
		Title:    f.Title,
		Segment:  f.Segment,
		Revision: f.Revision,
		Minimum:  f.Minimum,
		Status:   f.Status,
	}
}

func (f *FeeMapping) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFeeMapping starts a fee mapping in status planned.
func NewFeeMapping(code string, name string) *FeeMapping {
	return &FeeMapping{
		Code:     code,
		Name:     name,
		Title:    "",
		Segment:  "",
		Revision: 0,
		Minimum:  0.0,
		Status:   FeeMappingStatusPlanned,
	}
}

// FeeMappingRule is a rule a fee mapping must pass. Check returns its problems, or none.
type FeeMappingRule interface {
	Check(item *FeeMapping) []string
}

type FeeMappingRequiredNameRule struct {
	Message string
}

var _ FeeMappingRule = (*FeeMappingRequiredNameRule)(nil)

func (f *FeeMappingRequiredNameRule) Check(item *FeeMapping) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeMappingRevisionRangeRule struct {
	Min int
	Max int
}

var _ FeeMappingRule = (*FeeMappingRevisionRangeRule)(nil)

func (f *FeeMappingRevisionRangeRule) Check(item *FeeMapping) []string {
	value := item.Revision
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FeeMappingSegmentLengthRule struct {
	MaxLength int
}

var _ FeeMappingRule = (*FeeMappingSegmentLengthRule)(nil)

func (f *FeeMappingSegmentLengthRule) Check(item *FeeMapping) []string {
	size := len(item.Segment)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeMappingRequiredTitleRule struct {
	Message string
}

var _ FeeMappingRule = (*FeeMappingRequiredTitleRule)(nil)

func (f *FeeMappingRequiredTitleRule) Check(item *FeeMapping) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeMappingRequiredCodeRule struct {
	Message string
}

var _ FeeMappingRule = (*FeeMappingRequiredCodeRule)(nil)

func (f *FeeMappingRequiredCodeRule) Check(item *FeeMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeMappingValidator runs every rule of a fee mapping.
type FeeMappingValidator struct {
	Rules []FeeMappingRule
}

func (f *FeeMappingValidator) Validate(item *FeeMapping) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeMappingValidator) RequireValid(item *FeeMapping) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeMappingValidator) ValidateAll(items []*FeeMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeMappingValidator() *FeeMappingValidator {
	return &FeeMappingValidator{
		Rules: []FeeMappingRule{
			&FeeMappingRequiredNameRule{Message: "fee mapping needs a value"},
			&FeeMappingRevisionRangeRule{Min: 1000, Max: 3600},
			&FeeMappingSegmentLengthRule{MaxLength: 120},
			&FeeMappingRequiredTitleRule{Message: "fee mapping needs this field"},
			&FeeMappingRequiredCodeRule{Message: "fee mapping needs a value"},
		},
	}
}

// FeeMappingReport totals of fee mappings by segment.
type FeeMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeMappingReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"segment", "count", "total", "share"})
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

func BuildFeeMappingReport(title string, items []*FeeMapping, clockValue clock.Clock) *FeeMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &FeeMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func FeeMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func FeeMappingWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.26
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyFeeMapping names the band a fee mapping score falls in.
func ClassifyFeeMapping(score float64) string {
	if score < 46.9 {
		return "medium"
	}
	if score < 49.2 {
		return "minimal"
	}
	if score < 99.1 {
		return "ok"
	}
	return "elevated"
}

// FeeMappingBudgetFit counts how many amounts fit in a budget of 26570.0, in order.
func FeeMappingBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 26570.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
