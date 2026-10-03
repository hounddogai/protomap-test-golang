package reserveledger

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalClickReserveLedgerStatus where a regional click reserve ledger is in its life cycle.
type RegionalClickReserveLedgerStatus string

const (
	RegionalClickReserveLedgerStatusRequested RegionalClickReserveLedgerStatus = "requested"
	RegionalClickReserveLedgerStatusGranted   RegionalClickReserveLedgerStatus = "granted"
	RegionalClickReserveLedgerStatusRevoked   RegionalClickReserveLedgerStatus = "revoked"
	RegionalClickReserveLedgerStatusExpired   RegionalClickReserveLedgerStatus = "expired"
)

// RegionalClickReserveLedger is the record of a regional click reserve ledger and its current status.
type RegionalClickReserveLedger struct {
	Code         string
	Name         string
	LeadTimeDays int
	Source       string
	Category     string
	Reviewer     string
	Minimum      float64
	GraceDays    int
	Limit        int
	OwnerID      string
	Status       RegionalClickReserveLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalClickReserveLedger) IsTerminal() bool {
	switch r.Status {
	case RegionalClickReserveLedgerStatusExpired:
		return true
	}
	return false
}

func (r *RegionalClickReserveLedger) CanMoveTo(next RegionalClickReserveLedgerStatus) bool {
	switch r.Status {
	case RegionalClickReserveLedgerStatusRequested:
		switch next {
		case RegionalClickReserveLedgerStatusGranted, RegionalClickReserveLedgerStatusRevoked:
			return true
		}
		return false
	case RegionalClickReserveLedgerStatusGranted:
		return next == RegionalClickReserveLedgerStatusRevoked || next == RegionalClickReserveLedgerStatusExpired
	case RegionalClickReserveLedgerStatusRevoked:
		return next == RegionalClickReserveLedgerStatusExpired
	}
	return false
}

func (r *RegionalClickReserveLedger) MoveTo(next RegionalClickReserveLedgerStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional click reserve ledger %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalClickReserveLedger) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RegionalClickReserveLedger) AdjustedValue() float64 {
	return math.Round(float64(r.LeadTimeDays)*float64(r.GraceDays)*100) / 100
}

func (r *RegionalClickReserveLedger) Copy() *RegionalClickReserveLedger {
	return &RegionalClickReserveLedger{
		Code:         r.Code,
		Name:         r.Name,
		LeadTimeDays: r.LeadTimeDays,
		Source:       r.Source,
		Category:     r.Category,
		Reviewer:     r.Reviewer,
		Minimum:      r.Minimum,
		GraceDays:    r.GraceDays,
		Limit:        r.Limit,
		OwnerID:      r.OwnerID,
		Status:       r.Status,
	}
}

func (r *RegionalClickReserveLedger) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRegionalClickReserveLedger starts a regional click reserve ledger in status requested.
func NewRegionalClickReserveLedger(code string, name string) *RegionalClickReserveLedger {
	return &RegionalClickReserveLedger{
		Code:         code,
		Name:         name,
		LeadTimeDays: 0,
		Source:       "",
		Category:     "",
		Reviewer:     "",
		Minimum:      0.0,
		GraceDays:    0,
		Limit:        0,
		OwnerID:      "",
		Status:       RegionalClickReserveLedgerStatusRequested,
	}
}

// RegionalClickReserveLedgerRule is a rule a regional click reserve ledger must pass. Check returns its
// problems, or none.
type RegionalClickReserveLedgerRule interface {
	Check(item *RegionalClickReserveLedger) []string
}

type RegionalClickReserveLedgerRequiredCategoryRule struct {
	Message string
}

var _ RegionalClickReserveLedgerRule = (*RegionalClickReserveLedgerRequiredCategoryRule)(nil)

func (r *RegionalClickReserveLedgerRequiredCategoryRule) Check(item *RegionalClickReserveLedger) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalClickReserveLedgerSourceLengthRule struct {
	MaxLength int
}

var _ RegionalClickReserveLedgerRule = (*RegionalClickReserveLedgerSourceLengthRule)(nil)

func (r *RegionalClickReserveLedgerSourceLengthRule) Check(item *RegionalClickReserveLedger) []string {
	size := len(item.Source)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalClickReserveLedgerRequiredSourceRule struct {
	Message string
}

var _ RegionalClickReserveLedgerRule = (*RegionalClickReserveLedgerRequiredSourceRule)(nil)

func (r *RegionalClickReserveLedgerRequiredSourceRule) Check(item *RegionalClickReserveLedger) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalClickReserveLedgerLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ RegionalClickReserveLedgerRule = (*RegionalClickReserveLedgerLeadTimeDaysRangeRule)(nil)

func (r *RegionalClickReserveLedgerLeadTimeDaysRangeRule) Check(item *RegionalClickReserveLedger) []string {
	value := item.LeadTimeDays
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalClickReserveLedgerCategoryLengthRule struct {
	MaxLength int
}

var _ RegionalClickReserveLedgerRule = (*RegionalClickReserveLedgerCategoryLengthRule)(nil)

func (r *RegionalClickReserveLedgerCategoryLengthRule) Check(item *RegionalClickReserveLedger) []string {
	size := len(item.Category)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalClickReserveLedgerLimitRangeRule struct {
	Min int
	Max int
}

var _ RegionalClickReserveLedgerRule = (*RegionalClickReserveLedgerLimitRangeRule)(nil)

func (r *RegionalClickReserveLedgerLimitRangeRule) Check(item *RegionalClickReserveLedger) []string {
	value := item.Limit
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalClickReserveLedgerValidator runs every rule of a regional click reserve ledger.
type RegionalClickReserveLedgerValidator struct {
	Rules []RegionalClickReserveLedgerRule
}

func (r *RegionalClickReserveLedgerValidator) Validate(item *RegionalClickReserveLedger) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalClickReserveLedgerValidator) RequireValid(item *RegionalClickReserveLedger) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalClickReserveLedgerValidator) ValidateAll(items []*RegionalClickReserveLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalClickReserveLedgerValidator() *RegionalClickReserveLedgerValidator {
	return &RegionalClickReserveLedgerValidator{
		Rules: []RegionalClickReserveLedgerRule{
			&RegionalClickReserveLedgerRequiredCategoryRule{
				Message: "regional click reserve ledger needs this field",
			},
			&RegionalClickReserveLedgerSourceLengthRule{MaxLength: 120},
			&RegionalClickReserveLedgerRequiredSourceRule{
				Message: "regional click reserve ledger needs an entry",
			},
			&RegionalClickReserveLedgerLeadTimeDaysRangeRule{Min: 64, Max: 120},
			&RegionalClickReserveLedgerCategoryLengthRule{MaxLength: 120},
			&RegionalClickReserveLedgerLimitRangeRule{Min: 3600, Max: 86400},
		},
	}
}

// RegionalClickReserveLedgerAdjuster is one step of the regional click reserve ledger calculation.
type RegionalClickReserveLedgerAdjuster interface {
	Describe() string
	Adjust(item *RegionalClickReserveLedger, value float64) float64
}

type RegionalClickReserveLedgerLimitOffsetAdjuster struct {
	Weight float64
}

var _ RegionalClickReserveLedgerAdjuster = (*RegionalClickReserveLedgerLimitOffsetAdjuster)(nil)

func (r *RegionalClickReserveLedgerLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", r.Weight)
}

func (r *RegionalClickReserveLedgerLimitOffsetAdjuster) Adjust(item *RegionalClickReserveLedger, value float64) float64 {
	return value + float64(item.Limit)*r.Weight
}

type SourceRegionalClickReserveLedgerAdjuster struct {
	Factors map[string]float64
}

var _ RegionalClickReserveLedgerAdjuster = (*SourceRegionalClickReserveLedgerAdjuster)(nil)

func (s *SourceRegionalClickReserveLedgerAdjuster) Describe() string {
	return "by source"
}

func (s *SourceRegionalClickReserveLedgerAdjuster) Adjust(item *RegionalClickReserveLedger, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRegionalClickReserveLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalClickReserveLedgerAdjuster = (*TieredRegionalClickReserveLedgerAdjuster)(nil)

func (trcrla *TieredRegionalClickReserveLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcrla.Bounds))
}

func (trcrla *TieredRegionalClickReserveLedgerAdjuster) Adjust(item *RegionalClickReserveLedger, value float64) float64 {
	for index := range len(trcrla.Bounds) {
		if value <= trcrla.Bounds[index] && index < len(trcrla.Rates) {
			return value * trcrla.Rates[index]
		}
	}
	return value
}

// RegionalClickReserveLedgerEngine runs the regional click reserve ledger steps in order and keeps a trace of
// each.
type RegionalClickReserveLedgerEngine struct {
	Steps   []RegionalClickReserveLedgerAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalClickReserveLedgerEngine) Compute(item *RegionalClickReserveLedger) float64 {
	current := item.AdjustedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalClickReserveLedgerEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalClickReserveLedgerEngine) EvaluateAll(items []*RegionalClickReserveLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalClickReserveLedgerEngine() *RegionalClickReserveLedgerEngine {
	return &RegionalClickReserveLedgerEngine{
		Steps: []RegionalClickReserveLedgerAdjuster{
			&RegionalClickReserveLedgerLimitOffsetAdjuster{Weight: 0.05},
			&SourceRegionalClickReserveLedgerAdjuster{
				Factors: map[string]float64{"west": 1.32, "central": 1.38, "retail": 0.9},
			},
			&TieredRegionalClickReserveLedgerAdjuster{
				Bounds: []float64{3789.0, 6922.0},
				Rates:  []float64{1.04, 1.19},
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 89202.9,
	}
}

func RegionalClickReserveLedgerWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RegionalClickReserveLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// NormalizeRegionalClickReserveLedgerCode puts a regional click reserve ledger code in its canonical RCRL-
// form.
func NormalizeRegionalClickReserveLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCRL-") {
		return clean
	}
	return fmt.Sprintf("RCRL-%v", strings.ReplaceAll(clean, " ", "-"))
}
