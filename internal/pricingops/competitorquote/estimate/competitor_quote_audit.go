package estimate

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteAuditStatus where a competitor quote audit is in its life cycle.
type CompetitorQuoteAuditStatus string

const (
	CompetitorQuoteAuditStatusCreated   CompetitorQuoteAuditStatus = "created"
	CompetitorQuoteAuditStatusValidated CompetitorQuoteAuditStatus = "validated"
	CompetitorQuoteAuditStatusPublished CompetitorQuoteAuditStatus = "published"
	CompetitorQuoteAuditStatusRetired   CompetitorQuoteAuditStatus = "retired"
)

// CompetitorQuoteAudit is the record of a competitor quote audit and its current status.
type CompetitorQuoteAudit struct {
	Code       string
	Name       string
	UpdatedAt  int
	Visible    bool
	WindowDays int
	Threshold  float64
	ShelfCode  string
	BatchSize  int
	Status     CompetitorQuoteAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteAudit) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteAuditStatusRetired:
		return true
	}
	return false
}

func (c *CompetitorQuoteAudit) CanMoveTo(next CompetitorQuoteAuditStatus) bool {
	switch c.Status {
	case CompetitorQuoteAuditStatusCreated:
		switch next {
		case CompetitorQuoteAuditStatusValidated, CompetitorQuoteAuditStatusRetired:
			return true
		}
		return false
	case CompetitorQuoteAuditStatusValidated:
		switch next {
		case CompetitorQuoteAuditStatusPublished:
			return true
		}
		return false
	case CompetitorQuoteAuditStatusPublished:
		switch next {
		case CompetitorQuoteAuditStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteAudit) MoveTo(next CompetitorQuoteAuditStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote audit %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CompetitorQuoteAudit) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CompetitorQuoteAudit) EffectiveExposure() float64 {
	return math.Round(float64(c.BatchSize)*c.Threshold*100) / 100
}

func (c *CompetitorQuoteAudit) Copy() *CompetitorQuoteAudit {
	return &CompetitorQuoteAudit{
		Code:       c.Code,
		Name:       c.Name,
		UpdatedAt:  c.UpdatedAt,
		Visible:    c.Visible,
		WindowDays: c.WindowDays,
		Threshold:  c.Threshold,
		ShelfCode:  c.ShelfCode,
		BatchSize:  c.BatchSize,
		Status:     c.Status,
	}
}

func (c *CompetitorQuoteAudit) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCompetitorQuoteAudit starts a competitor quote audit in status created.
func NewCompetitorQuoteAudit(code string, name string) *CompetitorQuoteAudit {
	return &CompetitorQuoteAudit{
		Code:       code,
		Name:       name,
		UpdatedAt:  0,
		Visible:    false,
		WindowDays: 0,
		Threshold:  0.0,
		ShelfCode:  "",
		BatchSize:  0,
		Status:     CompetitorQuoteAuditStatusCreated,
	}
}

// CompetitorQuoteAuditRule is a rule a competitor quote audit must pass. Check returns its problems, or none.
type CompetitorQuoteAuditRule interface {
	Check(item *CompetitorQuoteAudit) []string
}

type CompetitorQuoteAuditVisibleGuardRule struct {
	Limit int
}

var _ CompetitorQuoteAuditRule = (*CompetitorQuoteAuditVisibleGuardRule)(nil)

func (c *CompetitorQuoteAuditVisibleGuardRule) Check(item *CompetitorQuoteAudit) []string {
	if item.Visible && item.UpdatedAt > c.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while visible", item.UpdatedAt, c.Limit)}
	}
	return []string{}
}

type CompetitorQuoteAuditBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ CompetitorQuoteAuditRule = (*CompetitorQuoteAuditBatchSizeRangeRule)(nil)

func (c *CompetitorQuoteAuditBatchSizeRangeRule) Check(item *CompetitorQuoteAudit) []string {
	value := item.BatchSize
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteAuditShelfCodeLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteAuditRule = (*CompetitorQuoteAuditShelfCodeLengthRule)(nil)

func (c *CompetitorQuoteAuditShelfCodeLengthRule) Check(item *CompetitorQuoteAudit) []string {
	size := len(item.ShelfCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteAuditAllowedNameRule struct {
	Allowed []string
}

var _ CompetitorQuoteAuditRule = (*CompetitorQuoteAuditAllowedNameRule)(nil)

func (c *CompetitorQuoteAuditAllowedNameRule) Check(item *CompetitorQuoteAudit) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is unknown", item.Name)}
	}
	return []string{}
}

type CompetitorQuoteAuditRequiredShelfCodeRule struct {
	Message string
}

var _ CompetitorQuoteAuditRule = (*CompetitorQuoteAuditRequiredShelfCodeRule)(nil)

func (c *CompetitorQuoteAuditRequiredShelfCodeRule) Check(item *CompetitorQuoteAudit) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CompetitorQuoteAuditValidator runs every rule of a competitor quote audit.
type CompetitorQuoteAuditValidator struct {
	Rules []CompetitorQuoteAuditRule
}

func (c *CompetitorQuoteAuditValidator) Validate(item *CompetitorQuoteAudit) []string {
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

func (c *CompetitorQuoteAuditValidator) RequireValid(item *CompetitorQuoteAudit) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteAuditValidator) ValidateAll(items []*CompetitorQuoteAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteAuditValidator() *CompetitorQuoteAuditValidator {
	return &CompetitorQuoteAuditValidator{
		Rules: []CompetitorQuoteAuditRule{
			&CompetitorQuoteAuditVisibleGuardRule{Limit: 64},
			&CompetitorQuoteAuditBatchSizeRangeRule{Min: 16, Max: 255},
			&CompetitorQuoteAuditShelfCodeLengthRule{MaxLength: 1000},
			&CompetitorQuoteAuditAllowedNameRule{Allowed: []string{"strict", "primary", "batched"}},
			&CompetitorQuoteAuditRequiredShelfCodeRule{Message: "competitor quote audit needs an entry"},
		},
	}
}

// CompetitorQuoteAuditFactor is one step of the competitor quote audit calculation.
type CompetitorQuoteAuditFactor interface {
	Describe() string
	Adjust(item *CompetitorQuoteAudit, value float64) float64
}

type MinimumCompetitorQuoteAuditAdjuster struct {
	Minimum float64
}

var _ CompetitorQuoteAuditFactor = (*MinimumCompetitorQuoteAuditAdjuster)(nil)

func (m *MinimumCompetitorQuoteAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCompetitorQuoteAuditAdjuster) Adjust(item *CompetitorQuoteAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingCompetitorQuoteAuditAdjuster struct {
	Step float64
}

var _ CompetitorQuoteAuditFactor = (*RoundingCompetitorQuoteAuditAdjuster)(nil)

func (r *RoundingCompetitorQuoteAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteAuditAdjuster) Adjust(item *CompetitorQuoteAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameCompetitorQuoteAuditAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteAuditFactor = (*NameCompetitorQuoteAuditAdjuster)(nil)

func (n *NameCompetitorQuoteAuditAdjuster) Describe() string {
	return "by name"
}

func (n *NameCompetitorQuoteAuditAdjuster) Adjust(item *CompetitorQuoteAudit, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapCompetitorQuoteAuditAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteAuditFactor = (*CapCompetitorQuoteAuditAdjuster)(nil)

func (c *CapCompetitorQuoteAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteAuditAdjuster) Adjust(item *CompetitorQuoteAudit, value float64) float64 {
	return min(value, c.Cap)
}

// CompetitorQuoteAuditEngine runs the competitor quote audit steps in order and keeps a trace of each.
type CompetitorQuoteAuditEngine struct {
	Steps   []CompetitorQuoteAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteAuditEngine) Run(item *CompetitorQuoteAudit) float64 {
	current := item.EffectiveExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CompetitorQuoteAuditEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteAuditEngine) EvaluateAll(items []*CompetitorQuoteAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteAuditEngine() *CompetitorQuoteAuditEngine {
	return &CompetitorQuoteAuditEngine{
		Steps: []CompetitorQuoteAuditFactor{
			&MinimumCompetitorQuoteAuditAdjuster{Minimum: 12.6},
			&RoundingCompetitorQuoteAuditAdjuster{Step: 5.0},
			&NameCompetitorQuoteAuditAdjuster{Factors: map[string]float64{"north": 1.16}},
			&CapCompetitorQuoteAuditAdjuster{Cap: 13701.0},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 52251.1,
	}
}

// CompetitorQuoteAuditReport totals of competitor quote audits by name.
type CompetitorQuoteAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteAuditReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCompetitorQuoteAuditReport(title string, items []*CompetitorQuoteAudit, clockValue clock.Clock) *CompetitorQuoteAuditReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteAudit) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeCompetitorQuoteAuditCode puts a competitor quote audit code in its canonical CQA- form.
func NormalizeCompetitorQuoteAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQA-") {
		return clean
	}
	return fmt.Sprintf("CQA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CompetitorQuoteAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ClassifyCompetitorQuoteAudit names the band a competitor quote audit score falls in.
func ClassifyCompetitorQuoteAudit(score float64) string {
	if score < 25.6 {
		return "elevated"
	}
	if score < 36.9 {
		return "minimal"
	}
	if score < 60.2 {
		return "low"
	}
	return "high"
}

// ProbeCompetitorQuoteAudit runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteAudit() int {
	policy := retry.DefaultPolicy("competitor-quote-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
