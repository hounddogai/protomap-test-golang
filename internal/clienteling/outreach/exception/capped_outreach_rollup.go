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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedOutreachRollupStatus where a capped outreach rollup is in its life cycle.
type CappedOutreachRollupStatus string

const (
	CappedOutreachRollupStatusProposed  CappedOutreachRollupStatus = "proposed"
	CappedOutreachRollupStatusApproved  CappedOutreachRollupStatus = "approved"
	CappedOutreachRollupStatusRejected  CappedOutreachRollupStatus = "rejected"
	CappedOutreachRollupStatusWithdrawn CappedOutreachRollupStatus = "withdrawn"
)

// CappedOutreachRollup is one capped outreach rollup, with what the planners need to act on it.
type CappedOutreachRollup struct {
	Code       string
	Label      string
	Attributes map[string]string
	TaxCode    string
	Ratio      float64
	Margin     float64
	Timezone   string
	Threshold  float64
	Limit      int
	WindowDays int
	Category   string
	Status     CappedOutreachRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedOutreachRollup) IsTerminal() bool {
	switch c.Status {
	case CappedOutreachRollupStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedOutreachRollup) CanMoveTo(next CappedOutreachRollupStatus) bool {
	switch c.Status {
	case CappedOutreachRollupStatusProposed:
		return next == CappedOutreachRollupStatusApproved || next == CappedOutreachRollupStatusRejected
	case CappedOutreachRollupStatusApproved:
		return next == CappedOutreachRollupStatusWithdrawn
	case CappedOutreachRollupStatusRejected:
		switch next {
		case CappedOutreachRollupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CappedOutreachRollup) MoveTo(next CappedOutreachRollupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped outreach rollup %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedOutreachRollup) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CappedOutreachRollup) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CappedOutreachRollup) WeightedLoad() float64 {
	return math.Round((c.Ratio-c.Margin)*100) / 100
}

func (c *CappedOutreachRollup) Copy() *CappedOutreachRollup {
	return &CappedOutreachRollup{
		Code:       c.Code,
		Label:      c.Label,
		Attributes: c.Attributes,
		TaxCode:    c.TaxCode,
		Ratio:      c.Ratio,
		Margin:     c.Margin,
		Timezone:   c.Timezone,
		Threshold:  c.Threshold,
		Limit:      c.Limit,
		WindowDays: c.WindowDays,
		Category:   c.Category,
		Status:     c.Status,
	}
}

func (c *CappedOutreachRollup) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCappedOutreachRollup starts a capped outreach rollup in status proposed.
func NewCappedOutreachRollup(code string, label string) *CappedOutreachRollup {
	return &CappedOutreachRollup{
		Code:       code,
		Label:      label,
		Attributes: map[string]string{},
		TaxCode:    "",
		Ratio:      0.0,
		Margin:     0.0,
		Timezone:   "",
		Threshold:  0.0,
		Limit:      0,
		WindowDays: 0,
		Category:   "",
		Status:     CappedOutreachRollupStatusProposed,
	}
}

// CappedOutreachRollupRule is a rule a capped outreach rollup must pass. Check returns its problems, or none.
type CappedOutreachRollupRule interface {
	Check(item *CappedOutreachRollup) []string
}

type CappedOutreachRollupRequiredCodeRule struct {
	Message string
}

var _ CappedOutreachRollupRule = (*CappedOutreachRollupRequiredCodeRule)(nil)

func (c *CappedOutreachRollupRequiredCodeRule) Check(item *CappedOutreachRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedOutreachRollupThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ CappedOutreachRollupRule = (*CappedOutreachRollupThresholdRangeRule)(nil)

func (c *CappedOutreachRollupThresholdRangeRule) Check(item *CappedOutreachRollup) []string {
	value := item.Threshold
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, c.Max))
	}
	return problems
}

type CappedOutreachRollupRequiredTimezoneRule struct {
	Message string
}

var _ CappedOutreachRollupRule = (*CappedOutreachRollupRequiredTimezoneRule)(nil)

func (c *CappedOutreachRollupRequiredTimezoneRule) Check(item *CappedOutreachRollup) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedOutreachRollupRatioRangeRule struct {
	Min float64
	Max float64
}

var _ CappedOutreachRollupRule = (*CappedOutreachRollupRatioRangeRule)(nil)

func (c *CappedOutreachRollupRatioRangeRule) Check(item *CappedOutreachRollup) []string {
	value := item.Ratio
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedOutreachRollupLabelLengthRule struct {
	MaxLength int
}

var _ CappedOutreachRollupRule = (*CappedOutreachRollupLabelLengthRule)(nil)

func (c *CappedOutreachRollupLabelLengthRule) Check(item *CappedOutreachRollup) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedOutreachRollupTaxCodeLengthRule struct {
	MaxLength int
}

var _ CappedOutreachRollupRule = (*CappedOutreachRollupTaxCodeLengthRule)(nil)

func (c *CappedOutreachRollupTaxCodeLengthRule) Check(item *CappedOutreachRollup) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedOutreachRollupValidator runs every rule of a capped outreach rollup.
type CappedOutreachRollupValidator struct {
	Rules []CappedOutreachRollupRule
}

func (c *CappedOutreachRollupValidator) Validate(item *CappedOutreachRollup) []string {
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

func (c *CappedOutreachRollupValidator) RequireValid(item *CappedOutreachRollup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedOutreachRollupValidator) ValidateAll(items []*CappedOutreachRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedOutreachRollupValidator() *CappedOutreachRollupValidator {
	return &CappedOutreachRollupValidator{
		Rules: []CappedOutreachRollupRule{
			&CappedOutreachRollupRequiredCodeRule{Message: "capped outreach rollup needs an entry"},
			&CappedOutreachRollupThresholdRangeRule{Min: 2.2, Max: 4127.2},
			&CappedOutreachRollupRequiredTimezoneRule{Message: "capped outreach rollup needs a value"},
			&CappedOutreachRollupRatioRangeRule{Min: 1.1, Max: 4118.6},
			&CappedOutreachRollupLabelLengthRule{MaxLength: 32},
			&CappedOutreachRollupTaxCodeLengthRule{MaxLength: 255},
		},
	}
}

// CappedOutreachRollupReport totals of capped outreach rollups by category.
type CappedOutreachRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedOutreachRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedOutreachRollupReport) Render() string {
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

func BuildCappedOutreachRollupReport(title string, items []*CappedOutreachRollup, clockValue clock.Clock) *CappedOutreachRollupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &CappedOutreachRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedOutreachRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeCappedOutreachRollup runs the default retry policy against a probe that succeeds late.
func ProbeCappedOutreachRollup() int {
	policy := retry.DefaultPolicy("capped-outreach-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeCappedOutreachRollupCode puts a capped outreach rollup code in its canonical COR- form.
func NormalizeCappedOutreachRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "COR-") {
		return clean
	}
	return fmt.Sprintf("COR-%v", strings.ReplaceAll(clean, " ", "-"))
}
