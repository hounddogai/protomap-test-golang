package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledChargebackBudgetStatus where a scheduled chargeback budget is in its life cycle.
type ScheduledChargebackBudgetStatus string

const (
	ScheduledChargebackBudgetStatusProposed  ScheduledChargebackBudgetStatus = "proposed"
	ScheduledChargebackBudgetStatusApproved  ScheduledChargebackBudgetStatus = "approved"
	ScheduledChargebackBudgetStatusRejected  ScheduledChargebackBudgetStatus = "rejected"
	ScheduledChargebackBudgetStatusWithdrawn ScheduledChargebackBudgetStatus = "withdrawn"
)

// ScheduledChargebackBudget is a scheduled chargeback budget as the chargeback team keeps it.
type ScheduledChargebackBudget struct {
	Code        string
	Label       string
	Checksum    string
	Discount    float64
	Unit        string
	Tags        []string
	ListPrice   float64
	CreatedAt   int
	Source      string
	ExternalRef string
	Channel     string
	Status      ScheduledChargebackBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledChargebackBudget) IsTerminal() bool {
	switch s.Status {
	case ScheduledChargebackBudgetStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScheduledChargebackBudget) CanMoveTo(next ScheduledChargebackBudgetStatus) bool {
	switch s.Status {
	case ScheduledChargebackBudgetStatusProposed:
		return next == ScheduledChargebackBudgetStatusApproved || next == ScheduledChargebackBudgetStatusWithdrawn
	case ScheduledChargebackBudgetStatusApproved:
		return next == ScheduledChargebackBudgetStatusRejected || next == ScheduledChargebackBudgetStatusWithdrawn
	case ScheduledChargebackBudgetStatusRejected:
		return next == ScheduledChargebackBudgetStatusWithdrawn
	}
	return false
}

func (s *ScheduledChargebackBudget) MoveTo(next ScheduledChargebackBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled chargeback budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledChargebackBudget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ScheduledChargebackBudget) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *ScheduledChargebackBudget) NetTotal() float64 {
	return math.Round((s.Discount-float64(s.CreatedAt))*100) / 100
}

func (s *ScheduledChargebackBudget) Copy() *ScheduledChargebackBudget {
	return &ScheduledChargebackBudget{
		Code:        s.Code,
		Label:       s.Label,
		Checksum:    s.Checksum,
		Discount:    s.Discount,
		Unit:        s.Unit,
		Tags:        s.Tags,
		ListPrice:   s.ListPrice,
		CreatedAt:   s.CreatedAt,
		Source:      s.Source,
		ExternalRef: s.ExternalRef,
		Channel:     s.Channel,
		Status:      s.Status,
	}
}

func (s *ScheduledChargebackBudget) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewScheduledChargebackBudget starts a scheduled chargeback budget in status proposed.
func NewScheduledChargebackBudget(code string, label string) *ScheduledChargebackBudget {
	return &ScheduledChargebackBudget{
		Code:        code,
		Label:       label,
		Checksum:    "",
		Discount:    0.0,
		Unit:        "",
		Tags:        []string{},
		ListPrice:   0.0,
		CreatedAt:   0,
		Source:      "",
		ExternalRef: "",
		Channel:     "",
		Status:      ScheduledChargebackBudgetStatusProposed,
	}
}

// ScheduledChargebackBudgetRule is a rule a scheduled chargeback budget must pass. Check returns its
// problems, or none.
type ScheduledChargebackBudgetRule interface {
	Check(item *ScheduledChargebackBudget) []string
}

type ScheduledChargebackBudgetCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledChargebackBudgetRule = (*ScheduledChargebackBudgetCodeLengthRule)(nil)

func (s *ScheduledChargebackBudgetCodeLengthRule) Check(item *ScheduledChargebackBudget) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledChargebackBudgetRequiredLabelRule struct {
	Message string
}

var _ ScheduledChargebackBudgetRule = (*ScheduledChargebackBudgetRequiredLabelRule)(nil)

func (s *ScheduledChargebackBudgetRequiredLabelRule) Check(item *ScheduledChargebackBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledChargebackBudgetRequiredChecksumRule struct {
	Message string
}

var _ ScheduledChargebackBudgetRule = (*ScheduledChargebackBudgetRequiredChecksumRule)(nil)

func (s *ScheduledChargebackBudgetRequiredChecksumRule) Check(item *ScheduledChargebackBudget) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledChargebackBudgetAllowedExternalRefRule struct {
	Allowed []string
}

var _ ScheduledChargebackBudgetRule = (*ScheduledChargebackBudgetAllowedExternalRefRule)(nil)

func (s *ScheduledChargebackBudgetAllowedExternalRefRule) Check(item *ScheduledChargebackBudget) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is missing", item.ExternalRef)}
	}
	return []string{}
}

type ScheduledChargebackBudgetUnitLengthRule struct {
	MaxLength int
}

var _ ScheduledChargebackBudgetRule = (*ScheduledChargebackBudgetUnitLengthRule)(nil)

func (s *ScheduledChargebackBudgetUnitLengthRule) Check(item *ScheduledChargebackBudget) []string {
	size := len(item.Unit)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledChargebackBudgetListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledChargebackBudgetRule = (*ScheduledChargebackBudgetListPriceRangeRule)(nil)

func (s *ScheduledChargebackBudgetListPriceRangeRule) Check(item *ScheduledChargebackBudget) []string {
	value := item.ListPrice
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, s.Max))
	}
	return problems
}

// ScheduledChargebackBudgetValidator runs every rule of a scheduled chargeback budget.
type ScheduledChargebackBudgetValidator struct {
	Rules []ScheduledChargebackBudgetRule
}

func (s *ScheduledChargebackBudgetValidator) Validate(item *ScheduledChargebackBudget) []string {
	problems := []string{}
	for _, ruleValue := range s.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledChargebackBudgetValidator) RequireValid(item *ScheduledChargebackBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledChargebackBudgetValidator) ValidateAll(items []*ScheduledChargebackBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledChargebackBudgetValidator() *ScheduledChargebackBudgetValidator {
	return &ScheduledChargebackBudgetValidator{
		Rules: []ScheduledChargebackBudgetRule{
			&ScheduledChargebackBudgetCodeLengthRule{MaxLength: 86400},
			&ScheduledChargebackBudgetRequiredLabelRule{Message: "scheduled chargeback budget needs a value"},
			&ScheduledChargebackBudgetRequiredChecksumRule{
				Message: "scheduled chargeback budget needs this field",
			},
			&ScheduledChargebackBudgetAllowedExternalRefRule{Allowed: []string{"capped", "fallback"}},
			&ScheduledChargebackBudgetUnitLengthRule{MaxLength: 3600},
			&ScheduledChargebackBudgetListPriceRangeRule{Min: 0.1, Max: 4952.3},
		},
	}
}

// ScheduledChargebackBudgetStep is one step of the scheduled chargeback budget calculation.
type ScheduledChargebackBudgetStep interface {
	Describe() string
	Adjust(item *ScheduledChargebackBudget, value float64) float64
}

type CapScheduledChargebackBudgetAdjuster struct {
	Cap float64
}

var _ ScheduledChargebackBudgetStep = (*CapScheduledChargebackBudgetAdjuster)(nil)

func (c *CapScheduledChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledChargebackBudgetAdjuster) Adjust(item *ScheduledChargebackBudget, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedScheduledChargebackBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledChargebackBudgetStep = (*FlaggedScheduledChargebackBudgetAdjuster)(nil)

func (f *FlaggedScheduledChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledChargebackBudgetAdjuster) Adjust(item *ScheduledChargebackBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumScheduledChargebackBudgetAdjuster struct {
	Minimum float64
}

var _ ScheduledChargebackBudgetStep = (*MinimumScheduledChargebackBudgetAdjuster)(nil)

func (m *MinimumScheduledChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledChargebackBudgetAdjuster) Adjust(item *ScheduledChargebackBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScheduledChargebackBudgetEngine runs the scheduled chargeback budget steps in order and keeps a trace of
// each.
type ScheduledChargebackBudgetEngine struct {
	Steps   []ScheduledChargebackBudgetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledChargebackBudgetEngine) Evaluate(item *ScheduledChargebackBudget) float64 {
	current := item.NetTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledChargebackBudgetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledChargebackBudgetEngine) EvaluateAll(items []*ScheduledChargebackBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultScheduledChargebackBudgetEngine(flagsValue *flags.Registry) *ScheduledChargebackBudgetEngine {
	return &ScheduledChargebackBudgetEngine{
		Steps: []ScheduledChargebackBudgetStep{
			&CapScheduledChargebackBudgetAdjuster{Cap: 22002.0},
			&FlaggedScheduledChargebackBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-chargeback-budget-tiered",
				Percent: -4.1,
			},
			&MinimumScheduledChargebackBudgetAdjuster{Minimum: 34.9},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 81098.6,
	}
}

// ScheduledChargebackBudgetView how screens and exports show a scheduled chargeback budget.
type ScheduledChargebackBudgetView struct {
	Code            string
	Label           string
	Checksum        string
	Discount        string
	Unit            string
	ListPriceText   string
	CreatedAt       string
	Source          string
	ExternalRefText string
	Channel         string
	StatusLabel     string
}

func ToScheduledChargebackBudgetView(item *ScheduledChargebackBudget) *ScheduledChargebackBudgetView {
	return &ScheduledChargebackBudgetView{
		Code:            text.Truncate(item.Code, 40),
		Label:           text.Truncate(item.Label, 80),
		Checksum:        item.Checksum,
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Unit:            item.Unit,
		ListPriceText:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		CreatedAt:       strconv.Itoa(item.CreatedAt),
		Source:          item.Source,
		ExternalRefText: text.Truncate(item.ExternalRef, 80),
		Channel:         item.Channel,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledChargebackBudgetViews(items []*ScheduledChargebackBudget) []*ScheduledChargebackBudgetView {
	views := []*ScheduledChargebackBudgetView{}
	for _, item := range items {
		views = append(views, ToScheduledChargebackBudgetView(item))
	}
	return views
}

func SumScheduledChargebackBudgetView(view *ScheduledChargebackBudgetView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedDiscount + parsedListPrice + float64(parsedCreatedAt), nil
}

// ScheduledChargebackBudgetReport totals of scheduled chargeback budgets by unit.
type ScheduledChargebackBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledChargebackBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledChargebackBudgetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"unit", "count", "total", "share"})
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

func BuildScheduledChargebackBudgetReport(title string, items []*ScheduledChargebackBudget, clockValue clock.Clock) *ScheduledChargebackBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ScheduledChargebackBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyScheduledChargebackBudget names the band a scheduled chargeback budget score falls in.
func ClassifyScheduledChargebackBudget(score float64) string {
	if score < 7.7 {
		return "minimal"
	}
	if score < 65.0 {
		return "critical"
	}
	if score < 83.9 {
		return "watch"
	}
	if score < 92.9 {
		return "medium"
	}
	return "ok"
}

func MergeScheduledChargebackBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScheduledChargebackBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ProbeScheduledChargebackBudget runs the default retry policy against a probe that succeeds late.
func ProbeScheduledChargebackBudget() int {
	policy := retry.DefaultPolicy("scheduled-chargeback-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
