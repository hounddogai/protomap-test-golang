// Package mapping holds the strict safety stock mapping records of replenishment's safety stock work, and the
// rules, stores, and calculations around them.
package mapping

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

// StrictSafetyStockMappingStatus where a strict safety stock mapping is in its life cycle.
type StrictSafetyStockMappingStatus string

const (
	StrictSafetyStockMappingStatusNew     StrictSafetyStockMappingStatus = "new"
	StrictSafetyStockMappingStatusQueued  StrictSafetyStockMappingStatus = "queued"
	StrictSafetyStockMappingStatusRunning StrictSafetyStockMappingStatus = "running"
	StrictSafetyStockMappingStatusDone    StrictSafetyStockMappingStatus = "done"
	StrictSafetyStockMappingStatusFailed  StrictSafetyStockMappingStatus = "failed"
)

// StrictSafetyStockMapping is a strict safety stock mapping. Its code is unique within a tenant.
type StrictSafetyStockMapping struct {
	Code      string
	Label     string
	Aisle     string
	ShelfCode string
	Budget    float64
	Status    StrictSafetyStockMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictSafetyStockMapping) IsTerminal() bool {
	switch s.Status {
	case StrictSafetyStockMappingStatusFailed:
		return true
	}
	return false
}

func (s *StrictSafetyStockMapping) CanMoveTo(next StrictSafetyStockMappingStatus) bool {
	switch s.Status {
	case StrictSafetyStockMappingStatusNew:
		switch next {
		case StrictSafetyStockMappingStatusRunning:
			return true
		}
		return false
	case StrictSafetyStockMappingStatusQueued:
		switch next {
		case StrictSafetyStockMappingStatusRunning, StrictSafetyStockMappingStatusFailed:
			return true
		}
		return false
	case StrictSafetyStockMappingStatusRunning:
		switch next {
		case StrictSafetyStockMappingStatusFailed:
			return true
		}
		return false
	case StrictSafetyStockMappingStatusDone:
		return next == StrictSafetyStockMappingStatusFailed
	}
	return false
}

func (s *StrictSafetyStockMapping) MoveTo(next StrictSafetyStockMappingStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict safety stock mapping %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictSafetyStockMapping) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *StrictSafetyStockMapping) MeasuredValue() float64 {
	return s.Budget
}

func (s *StrictSafetyStockMapping) Copy() *StrictSafetyStockMapping {
	return &StrictSafetyStockMapping{
		Code:      s.Code,
		Label:     s.Label,
		Aisle:     s.Aisle,
		ShelfCode: s.ShelfCode,
		Budget:    s.Budget,
		Status:    s.Status,
	}
}

func (s *StrictSafetyStockMapping) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStrictSafetyStockMapping starts a strict safety stock mapping in status new.
func NewStrictSafetyStockMapping(code string, label string) *StrictSafetyStockMapping {
	return &StrictSafetyStockMapping{
		Code:      code,
		Label:     label,
		Aisle:     "",
		ShelfCode: "",
		Budget:    0.0,
		Status:    StrictSafetyStockMappingStatusNew,
	}
}

// StrictSafetyStockMappingRule is a rule a strict safety stock mapping must pass. Check returns its problems,
// or none.
type StrictSafetyStockMappingRule interface {
	Check(item *StrictSafetyStockMapping) []string
}

type StrictSafetyStockMappingRequiredShelfCodeRule struct {
	Message string
}

var _ StrictSafetyStockMappingRule = (*StrictSafetyStockMappingRequiredShelfCodeRule)(nil)

func (s *StrictSafetyStockMappingRequiredShelfCodeRule) Check(item *StrictSafetyStockMapping) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictSafetyStockMappingBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ StrictSafetyStockMappingRule = (*StrictSafetyStockMappingBudgetRangeRule)(nil)

func (s *StrictSafetyStockMappingBudgetRangeRule) Check(item *StrictSafetyStockMapping) []string {
	value := item.Budget
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, s.Max))
	}
	return problems
}

type StrictSafetyStockMappingCodeLengthRule struct {
	MaxLength int
}

var _ StrictSafetyStockMappingRule = (*StrictSafetyStockMappingCodeLengthRule)(nil)

func (s *StrictSafetyStockMappingCodeLengthRule) Check(item *StrictSafetyStockMapping) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictSafetyStockMappingLabelLengthRule struct {
	MaxLength int
}

var _ StrictSafetyStockMappingRule = (*StrictSafetyStockMappingLabelLengthRule)(nil)

func (s *StrictSafetyStockMappingLabelLengthRule) Check(item *StrictSafetyStockMapping) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictSafetyStockMappingShelfCodeLengthRule struct {
	MaxLength int
}

var _ StrictSafetyStockMappingRule = (*StrictSafetyStockMappingShelfCodeLengthRule)(nil)

func (s *StrictSafetyStockMappingShelfCodeLengthRule) Check(item *StrictSafetyStockMapping) []string {
	size := len(item.ShelfCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictSafetyStockMappingValidator runs every rule of a strict safety stock mapping.
type StrictSafetyStockMappingValidator struct {
	Rules []StrictSafetyStockMappingRule
}

func (s *StrictSafetyStockMappingValidator) Validate(item *StrictSafetyStockMapping) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *StrictSafetyStockMappingValidator) RequireValid(item *StrictSafetyStockMapping) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictSafetyStockMappingValidator) ValidateAll(items []*StrictSafetyStockMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictSafetyStockMappingValidator() *StrictSafetyStockMappingValidator {
	return &StrictSafetyStockMappingValidator{
		Rules: []StrictSafetyStockMappingRule{
			&StrictSafetyStockMappingRequiredShelfCodeRule{
				Message: "strict safety stock mapping needs this field",
			},
			&StrictSafetyStockMappingBudgetRangeRule{Min: 1.6, Max: 2650.6},
			&StrictSafetyStockMappingCodeLengthRule{MaxLength: 1000},
			&StrictSafetyStockMappingLabelLengthRule{MaxLength: 120},
			&StrictSafetyStockMappingShelfCodeLengthRule{MaxLength: 120},
		},
	}
}

// StrictSafetyStockMappingReport totals of strict safety stock mappings by label.
type StrictSafetyStockMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictSafetyStockMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictSafetyStockMappingReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStrictSafetyStockMappingReport(title string, items []*StrictSafetyStockMapping, clockValue clock.Clock) *StrictSafetyStockMappingReport {
	groups := collections.GroupBy(items, func(entry *StrictSafetyStockMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StrictSafetyStockMapping) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &StrictSafetyStockMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func StrictSafetyStockMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ProbeStrictSafetyStockMapping runs the default retry policy against a probe that succeeds late.
func ProbeStrictSafetyStockMapping() int {
	policy := retry.DefaultPolicy("strict-safety-stock-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StrictSafetyStockMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergeStrictSafetyStockMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
