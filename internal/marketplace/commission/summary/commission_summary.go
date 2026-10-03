// Package summary holds the commission summary records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionSummaryStatus where a commission summary is in its life cycle.
type CommissionSummaryStatus string

const (
	CommissionSummaryStatusNew     CommissionSummaryStatus = "new"
	CommissionSummaryStatusQueued  CommissionSummaryStatus = "queued"
	CommissionSummaryStatusRunning CommissionSummaryStatus = "running"
	CommissionSummaryStatusDone    CommissionSummaryStatus = "done"
	CommissionSummaryStatusFailed  CommissionSummaryStatus = "failed"
)

// CommissionSummary is a commission summary as the commission team keeps it.
type CommissionSummary struct {
	Code      string
	Title     string
	TaxCode   string
	UpdatedAt int
	Source    string
	EndsAt    int
	Checksum  string
	Archived  bool
	Weight    float64
	Status    CommissionSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionSummary) IsTerminal() bool {
	switch c.Status {
	case CommissionSummaryStatusFailed:
		return true
	}
	return false
}

func (c *CommissionSummary) CanMoveTo(next CommissionSummaryStatus) bool {
	switch c.Status {
	case CommissionSummaryStatusNew:
		switch next {
		case CommissionSummaryStatusFailed:
			return true
		}
		return false
	case CommissionSummaryStatusQueued:
		return next == CommissionSummaryStatusRunning
	case CommissionSummaryStatusRunning:
		return next == CommissionSummaryStatusDone || next == CommissionSummaryStatusFailed
	case CommissionSummaryStatusDone:
		return next == CommissionSummaryStatusFailed
	}
	return false
}

func (c *CommissionSummary) MoveTo(next CommissionSummaryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission summary %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CommissionSummary) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CommissionSummary) ProjectedLoad() float64 {
	return math.Round(float64(c.UpdatedAt)*c.Weight*100) / 100
}

func (c *CommissionSummary) Copy() *CommissionSummary {
	return &CommissionSummary{
		Code:      c.Code,
		Title:     c.Title,
		TaxCode:   c.TaxCode,
		UpdatedAt: c.UpdatedAt,
		Source:    c.Source,
		EndsAt:    c.EndsAt,
		Checksum:  c.Checksum,
		Archived:  c.Archived,
		Weight:    c.Weight,
		Status:    c.Status,
	}
}

func (c *CommissionSummary) GroupKey() string {
	return text.Normalize(c.Source)
}

// NewCommissionSummary starts a commission summary in status new.
func NewCommissionSummary(code string, title string) *CommissionSummary {
	return &CommissionSummary{
		Code:      code,
		Title:     title,
		TaxCode:   "",
		UpdatedAt: 0,
		Source:    "",
		EndsAt:    0,
		Checksum:  "",
		Archived:  false,
		Weight:    0.0,
		Status:    CommissionSummaryStatusNew,
	}
}

// CommissionSummaryRule is a rule a commission summary must pass. Check returns its problems, or none.
type CommissionSummaryRule interface {
	Check(item *CommissionSummary) []string
}

type CommissionSummaryTaxCodeLengthRule struct {
	MaxLength int
}

var _ CommissionSummaryRule = (*CommissionSummaryTaxCodeLengthRule)(nil)

func (c *CommissionSummaryTaxCodeLengthRule) Check(item *CommissionSummary) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionSummaryRequiredCodeRule struct {
	Message string
}

var _ CommissionSummaryRule = (*CommissionSummaryRequiredCodeRule)(nil)

func (c *CommissionSummaryRequiredCodeRule) Check(item *CommissionSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionSummaryUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ CommissionSummaryRule = (*CommissionSummaryUpdatedAtRangeRule)(nil)

func (c *CommissionSummaryUpdatedAtRangeRule) Check(item *CommissionSummary) []string {
	value := item.UpdatedAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionSummaryAllowedChecksumRule struct {
	Allowed []string
}

var _ CommissionSummaryRule = (*CommissionSummaryAllowedChecksumRule)(nil)

func (c *CommissionSummaryAllowedChecksumRule) Check(item *CommissionSummary) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is unknown", item.Checksum)}
	}
	return []string{}
}

type CommissionSummaryRequiredTitleRule struct {
	Message string
}

var _ CommissionSummaryRule = (*CommissionSummaryRequiredTitleRule)(nil)

func (c *CommissionSummaryRequiredTitleRule) Check(item *CommissionSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionSummaryValidator runs every rule of a commission summary.
type CommissionSummaryValidator struct {
	Rules []CommissionSummaryRule
}

func (c *CommissionSummaryValidator) Validate(item *CommissionSummary) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CommissionSummaryValidator) RequireValid(item *CommissionSummary) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionSummaryValidator) ValidateAll(items []*CommissionSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionSummaryValidator() *CommissionSummaryValidator {
	return &CommissionSummaryValidator{
		Rules: []CommissionSummaryRule{
			&CommissionSummaryTaxCodeLengthRule{MaxLength: 86400},
			&CommissionSummaryRequiredCodeRule{Message: "commission summary needs this field"},
			&CommissionSummaryUpdatedAtRangeRule{Min: 16, Max: 64},
			&CommissionSummaryAllowedChecksumRule{Allowed: []string{"rolling", "rolling", "seasonal"}},
			&CommissionSummaryRequiredTitleRule{Message: "commission summary needs an entry"},
		},
	}
}

// CommissionSummaryStep is one step of the commission summary calculation.
type CommissionSummaryStep interface {
	Describe() string
	Adjust(item *CommissionSummary, value float64) float64
}

type FlaggedCommissionSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionSummaryStep = (*FlaggedCommissionSummaryAdjuster)(nil)

func (f *FlaggedCommissionSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionSummaryAdjuster) Adjust(item *CommissionSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCommissionSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionSummaryStep = (*TieredCommissionSummaryAdjuster)(nil)

func (tcsa *TieredCommissionSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredCommissionSummaryAdjuster) Adjust(item *CommissionSummary, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

type MinimumCommissionSummaryAdjuster struct {
	Minimum float64
}

var _ CommissionSummaryStep = (*MinimumCommissionSummaryAdjuster)(nil)

func (m *MinimumCommissionSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionSummaryAdjuster) Adjust(item *CommissionSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceCommissionSummaryAdjuster struct {
	Factors map[string]float64
}

var _ CommissionSummaryStep = (*SourceCommissionSummaryAdjuster)(nil)

func (s *SourceCommissionSummaryAdjuster) Describe() string {
	return "by source"
}

func (s *SourceCommissionSummaryAdjuster) Adjust(item *CommissionSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CommissionSummaryEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ CommissionSummaryStep = (*CommissionSummaryEndsAtOffsetAdjuster)(nil)

func (c *CommissionSummaryEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", c.Weight)
}

func (c *CommissionSummaryEndsAtOffsetAdjuster) Adjust(item *CommissionSummary, value float64) float64 {
	return value + float64(item.EndsAt)*c.Weight
}

// CommissionSummaryEngine runs the commission summary steps in order and keeps a trace of each.
type CommissionSummaryEngine struct {
	Steps   []CommissionSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionSummaryEngine) Price(item *CommissionSummary) float64 {
	current := item.ProjectedLoad()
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

func (c *CommissionSummaryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionSummaryEngine) EvaluateAll(items []*CommissionSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCommissionSummaryEngine(flagsValue *flags.Registry) *CommissionSummaryEngine {
	return &CommissionSummaryEngine{
		Steps: []CommissionSummaryStep{
			&FlaggedCommissionSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-summary-adaptive",
				Percent: 8.0,
			},
			&TieredCommissionSummaryAdjuster{Bounds: []float64{4280.0, 8313.0}, Rates: []float64{1.15, 0.93}},
			&MinimumCommissionSummaryAdjuster{Minimum: 18.0},
			&SourceCommissionSummaryAdjuster{Factors: map[string]float64{"retail": 1.12, "central": 1.05}},
			&CommissionSummaryEndsAtOffsetAdjuster{Weight: 0.12},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 96595.8,
	}
}

// CommissionSummaryView how screens and exports show a commission summary.
type CommissionSummaryView struct {
	Code        string
	TitleText   string
	TaxCode     string
	UpdatedAt   string
	Source      string
	EndsAtText  string
	Checksum    string
	Archived    string
	WeightText  string
	StatusLabel string
}

func ToCommissionSummaryView(item *CommissionSummary) *CommissionSummaryView {
	return &CommissionSummaryView{
		Code:        text.Truncate(item.Code, 40),
		TitleText:   text.Truncate(item.Title, 64),
		TaxCode:     item.TaxCode,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Source:      text.Truncate(item.Source, 120),
		EndsAtText:  strconv.Itoa(item.EndsAt),
		Checksum:    item.Checksum,
		Archived:    fmt.Sprintf("%v", item.Archived),
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionSummaryViews(items []*CommissionSummary) []*CommissionSummaryView {
	views := []*CommissionSummaryView{}
	for _, item := range items {
		views = append(views, ToCommissionSummaryView(item))
	}
	return views
}

func SumCommissionSummaryView(view *CommissionSummaryView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedEndsAt) + parsedWeight, nil
}

// CommissionSummaryBudgetFit counts how many amounts fit in a budget of 62023.0, in order.
func CommissionSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62023.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CommissionSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyCommissionSummary names the band a commission summary score falls in.
func ClassifyCommissionSummary(score float64) string {
	if score < 2.3 {
		return "medium"
	}
	if score < 6.9 {
		return "high"
	}
	if score < 35.7 {
		return "watch"
	}
	if score < 87.7 {
		return "minimal"
	}
	return "critical"
}
