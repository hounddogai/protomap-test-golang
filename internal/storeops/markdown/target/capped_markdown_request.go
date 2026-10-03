package target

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

// CappedMarkdownRequestStatus where a capped markdown request is in its life cycle.
type CappedMarkdownRequestStatus string

const (
	CappedMarkdownRequestStatusPlanned    CappedMarkdownRequestStatus = "planned"
	CappedMarkdownRequestStatusScheduled  CappedMarkdownRequestStatus = "scheduled"
	CappedMarkdownRequestStatusInProgress CappedMarkdownRequestStatus = "in_progress"
	CappedMarkdownRequestStatusCompleted  CappedMarkdownRequestStatus = "completed"
	CappedMarkdownRequestStatusCancelled  CappedMarkdownRequestStatus = "cancelled"
)

// CappedMarkdownRequest is one capped markdown request, with what the planners need to act on it.
type CappedMarkdownRequest struct {
	Code         string
	Name         string
	ShelfCode    string
	LeadTimeDays int
	ExternalRef  string
	GraceDays    int
	Rate         float64
	Category     string
	Attempts     int
	Description  string
	Quantity     int
	Status       CappedMarkdownRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedMarkdownRequest) IsTerminal() bool {
	switch c.Status {
	case CappedMarkdownRequestStatusCancelled:
		return true
	}
	return false
}

func (c *CappedMarkdownRequest) CanMoveTo(next CappedMarkdownRequestStatus) bool {
	switch c.Status {
	case CappedMarkdownRequestStatusPlanned:
		switch next {
		case CappedMarkdownRequestStatusInProgress:
			return true
		}
		return false
	case CappedMarkdownRequestStatusScheduled:
		return next == CappedMarkdownRequestStatusCompleted || next == CappedMarkdownRequestStatusCancelled
	case CappedMarkdownRequestStatusInProgress:
		return next == CappedMarkdownRequestStatusCancelled
	case CappedMarkdownRequestStatusCompleted:
		switch next {
		case CappedMarkdownRequestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CappedMarkdownRequest) MoveTo(next CappedMarkdownRequestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped markdown request %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedMarkdownRequest) Label() string {
	return fmt.Sprintf("%v %v", "capped markdown request", c.Code)
}

func (c *CappedMarkdownRequest) WeightedExposure() float64 {
	return math.Round((float64(c.Attempts)-c.Rate)*100) / 100
}

func (c *CappedMarkdownRequest) Copy() *CappedMarkdownRequest {
	return &CappedMarkdownRequest{
		Code:         c.Code,
		Name:         c.Name,
		ShelfCode:    c.ShelfCode,
		LeadTimeDays: c.LeadTimeDays,
		ExternalRef:  c.ExternalRef,
		GraceDays:    c.GraceDays,
		Rate:         c.Rate,
		Category:     c.Category,
		Attempts:     c.Attempts,
		Description:  c.Description,
		Quantity:     c.Quantity,
		Status:       c.Status,
	}
}

func (c *CappedMarkdownRequest) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCappedMarkdownRequest starts a capped markdown request in status planned.
func NewCappedMarkdownRequest(code string, name string) *CappedMarkdownRequest {
	return &CappedMarkdownRequest{
		Code:         code,
		Name:         name,
		ShelfCode:    "",
		LeadTimeDays: 0,
		ExternalRef:  "",
		GraceDays:    0,
		Rate:         0.0,
		Category:     "",
		Attempts:     0,
		Description:  "",
		Quantity:     0,
		Status:       CappedMarkdownRequestStatusPlanned,
	}
}

// CappedMarkdownRequestRule is a rule a capped markdown request must pass. Check returns its problems, or
// none.
type CappedMarkdownRequestRule interface {
	Check(item *CappedMarkdownRequest) []string
}

type CappedMarkdownRequestRequiredExternalRefRule struct {
	Message string
}

var _ CappedMarkdownRequestRule = (*CappedMarkdownRequestRequiredExternalRefRule)(nil)

func (c *CappedMarkdownRequestRequiredExternalRefRule) Check(item *CappedMarkdownRequest) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedMarkdownRequestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CappedMarkdownRequestRule = (*CappedMarkdownRequestAttemptsRangeRule)(nil)

func (c *CappedMarkdownRequestAttemptsRangeRule) Check(item *CappedMarkdownRequest) []string {
	value := item.Attempts
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedMarkdownRequestRateRangeRule struct {
	Min float64
	Max float64
}

var _ CappedMarkdownRequestRule = (*CappedMarkdownRequestRateRangeRule)(nil)

func (c *CappedMarkdownRequestRateRangeRule) Check(item *CappedMarkdownRequest) []string {
	value := item.Rate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedMarkdownRequestShelfCodeLengthRule struct {
	MaxLength int
}

var _ CappedMarkdownRequestRule = (*CappedMarkdownRequestShelfCodeLengthRule)(nil)

func (c *CappedMarkdownRequestShelfCodeLengthRule) Check(item *CappedMarkdownRequest) []string {
	size := len(item.ShelfCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedMarkdownRequestRequiredShelfCodeRule struct {
	Message string
}

var _ CappedMarkdownRequestRule = (*CappedMarkdownRequestRequiredShelfCodeRule)(nil)

func (c *CappedMarkdownRequestRequiredShelfCodeRule) Check(item *CappedMarkdownRequest) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedMarkdownRequestLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ CappedMarkdownRequestRule = (*CappedMarkdownRequestLeadTimeDaysRangeRule)(nil)

func (c *CappedMarkdownRequestLeadTimeDaysRangeRule) Check(item *CappedMarkdownRequest) []string {
	value := item.LeadTimeDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CappedMarkdownRequestValidator runs every rule of a capped markdown request.
type CappedMarkdownRequestValidator struct {
	Rules []CappedMarkdownRequestRule
}

func (c *CappedMarkdownRequestValidator) Validate(item *CappedMarkdownRequest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedMarkdownRequestValidator) RequireValid(item *CappedMarkdownRequest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedMarkdownRequestValidator) ValidateAll(items []*CappedMarkdownRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedMarkdownRequestValidator() *CappedMarkdownRequestValidator {
	return &CappedMarkdownRequestValidator{
		Rules: []CappedMarkdownRequestRule{
			&CappedMarkdownRequestRequiredExternalRefRule{Message: "capped markdown request needs this field"},
			&CappedMarkdownRequestAttemptsRangeRule{Min: 1000, Max: 86400},
			&CappedMarkdownRequestRateRangeRule{Min: 7.7, Max: 1958.6},
			&CappedMarkdownRequestShelfCodeLengthRule{MaxLength: 120},
			&CappedMarkdownRequestRequiredShelfCodeRule{Message: "capped markdown request needs this field"},
			&CappedMarkdownRequestLeadTimeDaysRangeRule{Min: 120, Max: 3600},
		},
	}
}

// CappedMarkdownRequestModifier is one step of the capped markdown request calculation.
type CappedMarkdownRequestModifier interface {
	Describe() string
	Adjust(item *CappedMarkdownRequest, value float64) float64
}

type RoundingCappedMarkdownRequestAdjuster struct {
	Step float64
}

var _ CappedMarkdownRequestModifier = (*RoundingCappedMarkdownRequestAdjuster)(nil)

func (r *RoundingCappedMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedMarkdownRequestAdjuster) Adjust(item *CappedMarkdownRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapCappedMarkdownRequestAdjuster struct {
	Cap float64
}

var _ CappedMarkdownRequestModifier = (*CapCappedMarkdownRequestAdjuster)(nil)

func (c *CapCappedMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedMarkdownRequestAdjuster) Adjust(item *CappedMarkdownRequest, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCappedMarkdownRequestAdjuster struct {
	Minimum float64
}

var _ CappedMarkdownRequestModifier = (*MinimumCappedMarkdownRequestAdjuster)(nil)

func (m *MinimumCappedMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedMarkdownRequestAdjuster) Adjust(item *CappedMarkdownRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedMarkdownRequestEngine runs the capped markdown request steps in order and keeps a trace of each.
type CappedMarkdownRequestEngine struct {
	Steps   []CappedMarkdownRequestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedMarkdownRequestEngine) Compute(item *CappedMarkdownRequest) float64 {
	current := item.WeightedExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CappedMarkdownRequestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedMarkdownRequestEngine) EvaluateAll(items []*CappedMarkdownRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedMarkdownRequestEngine() *CappedMarkdownRequestEngine {
	return &CappedMarkdownRequestEngine{
		Steps: []CappedMarkdownRequestModifier{
			&RoundingCappedMarkdownRequestAdjuster{Step: 5.0},
			&CapCappedMarkdownRequestAdjuster{Cap: 927.0},
			&MinimumCappedMarkdownRequestAdjuster{Minimum: 1.8},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 36548.5,
	}
}

// CappedMarkdownRequestReport totals of capped markdown requests by category.
type CappedMarkdownRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedMarkdownRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedMarkdownRequestReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCappedMarkdownRequestReport(title string, items []*CappedMarkdownRequest, clockValue clock.Clock) *CappedMarkdownRequestReport {
	groups := collections.GroupBy(items, func(entry *CappedMarkdownRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedMarkdownRequest) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedMarkdownRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedMarkdownRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func CappedMarkdownRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
