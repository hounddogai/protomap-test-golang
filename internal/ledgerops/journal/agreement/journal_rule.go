package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalRuleStatus where a journal rule is in its life cycle.
type JournalRuleStatus string

const (
	JournalRuleStatusOpen     JournalRuleStatus = "open"
	JournalRuleStatusInReview JournalRuleStatus = "in_review"
	JournalRuleStatusResolved JournalRuleStatus = "resolved"
	JournalRuleStatusReopened JournalRuleStatus = "reopened"
	JournalRuleStatusArchived JournalRuleStatus = "archived"
)

// JournalRule is a journal rule. Its code is unique within a tenant.
type JournalRule struct {
	Code      string
	Title     string
	CreatedAt int
	Name      string
	Currency  string
	Status    JournalRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalRule) IsTerminal() bool {
	switch j.Status {
	case JournalRuleStatusArchived:
		return true
	}
	return false
}

func (j *JournalRule) CanMoveTo(next JournalRuleStatus) bool {
	switch j.Status {
	case JournalRuleStatusOpen:
		return next == JournalRuleStatusReopened || next == JournalRuleStatusArchived
	case JournalRuleStatusInReview:
		return next == JournalRuleStatusReopened || next == JournalRuleStatusArchived
	case JournalRuleStatusResolved:
		return next == JournalRuleStatusReopened || next == JournalRuleStatusArchived
	case JournalRuleStatusReopened:
		return next == JournalRuleStatusArchived
	}
	return false
}

func (j *JournalRule) MoveTo(next JournalRuleStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal rule %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.CreatedAt = int(time.Now().Unix())
	return nil
}

func (j *JournalRule) Label() string {
	return fmt.Sprintf("%v / %v", j.Code, j.Title)
}

func (j *JournalRule) MeasuredValue() float64 {
	return float64(j.CreatedAt)
}

func (j *JournalRule) Copy() *JournalRule {
	return &JournalRule{
		Code:      j.Code,
		Title:     j.Title,
		CreatedAt: j.CreatedAt,
		Name:      j.Name,
		Currency:  j.Currency,
		Status:    j.Status,
	}
}

func (j *JournalRule) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalRule starts a journal rule in status open.
func NewJournalRule(code string, title string) *JournalRule {
	return &JournalRule{
		Code:      code,
		Title:     title,
		CreatedAt: 0,
		Name:      "",
		Currency:  "",
		Status:    JournalRuleStatusOpen,
	}
}

// JournalRuleRule is a rule a journal rule must pass. Check returns its problems, or none.
type JournalRuleRule interface {
	Check(item *JournalRule) []string
}

type JournalRuleTitleLengthRule struct {
	MaxLength int
}

var _ JournalRuleRule = (*JournalRuleTitleLengthRule)(nil)

func (j *JournalRuleTitleLengthRule) Check(item *JournalRule) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalRuleNameLengthRule struct {
	MaxLength int
}

var _ JournalRuleRule = (*JournalRuleNameLengthRule)(nil)

func (j *JournalRuleNameLengthRule) Check(item *JournalRule) []string {
	size := len(item.Name)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalRuleRequiredTitleRule struct {
	Message string
}

var _ JournalRuleRule = (*JournalRuleRequiredTitleRule)(nil)

func (j *JournalRuleRequiredTitleRule) Check(item *JournalRule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalRuleCodePrefixRule struct {
	Prefix string
}

var _ JournalRuleRule = (*JournalRuleCodePrefixRule)(nil)

func (j *JournalRuleCodePrefixRule) Check(item *JournalRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalRuleCodeLengthRule struct {
	MaxLength int
}

var _ JournalRuleRule = (*JournalRuleCodeLengthRule)(nil)

func (j *JournalRuleCodeLengthRule) Check(item *JournalRule) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

// JournalRuleValidator runs every rule of a journal rule.
type JournalRuleValidator struct {
	Rules []JournalRuleRule
}

func (j *JournalRuleValidator) Validate(item *JournalRule) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalRuleValidator) RequireValid(item *JournalRule) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalRuleValidator) ValidateAll(items []*JournalRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalRuleValidator() *JournalRuleValidator {
	return &JournalRuleValidator{
		Rules: []JournalRuleRule{
			&JournalRuleTitleLengthRule{MaxLength: 86400},
			&JournalRuleNameLengthRule{MaxLength: 255},
			&JournalRuleRequiredTitleRule{Message: "journal rule needs this field"},
			&JournalRuleCodePrefixRule{Prefix: "X"},
			&JournalRuleCodeLengthRule{MaxLength: 1000},
		},
	}
}

// JournalRuleStep is one step of the journal rule calculation.
type JournalRuleStep interface {
	Describe() string
	Adjust(item *JournalRule, value float64) float64
}

type CapJournalRuleAdjuster struct {
	Cap float64
}

var _ JournalRuleStep = (*CapJournalRuleAdjuster)(nil)

func (c *CapJournalRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalRuleAdjuster) Adjust(item *JournalRule, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumJournalRuleAdjuster struct {
	Minimum float64
}

var _ JournalRuleStep = (*MinimumJournalRuleAdjuster)(nil)

func (m *MinimumJournalRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalRuleAdjuster) Adjust(item *JournalRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentJournalRuleAdjuster struct {
	Percent float64
}

var _ JournalRuleStep = (*PercentJournalRuleAdjuster)(nil)

func (p *PercentJournalRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalRuleAdjuster) Adjust(item *JournalRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// JournalRuleEngine runs the journal rule steps in order and keeps a trace of each.
type JournalRuleEngine struct {
	Steps   []JournalRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalRuleEngine) Price(item *JournalRule) float64 {
	current := item.MeasuredValue()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalRuleEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalRuleEngine) EvaluateAll(items []*JournalRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Price(item)
	}
	return results
}

func DefaultJournalRuleEngine() *JournalRuleEngine {
	return &JournalRuleEngine{
		Steps: []JournalRuleStep{
			&CapJournalRuleAdjuster{Cap: 34914.0},
			&MinimumJournalRuleAdjuster{Minimum: 27.8},
			&PercentJournalRuleAdjuster{Percent: -7.2},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 3888.8,
	}
}

// JournalRuleReport totals of journal rules by title.
type JournalRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalRuleReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalRuleReport(title string, items []*JournalRule, clockValue clock.Clock) *JournalRuleReport {
	groups := collections.GroupBy(items, func(entry *JournalRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalRule) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeJournalRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeJournalRuleCode puts a journal rule code in its canonical JR- form.
func NormalizeJournalRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JR-") {
		return clean
	}
	return fmt.Sprintf("JR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// JournalRuleBudgetFit counts how many amounts fit in a budget of 78509.0, in order.
func JournalRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78509.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func JournalRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
