package slot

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

// MarkdownPlanStatus where a markdown plan is in its life cycle.
type MarkdownPlanStatus string

const (
	MarkdownPlanStatusIdle     MarkdownPlanStatus = "idle"
	MarkdownPlanStatusWarming  MarkdownPlanStatus = "warming"
	MarkdownPlanStatusReady    MarkdownPlanStatus = "ready"
	MarkdownPlanStatusDraining MarkdownPlanStatus = "draining"
	MarkdownPlanStatusStopped  MarkdownPlanStatus = "stopped"
)

// MarkdownPlan is a markdown plan as the markdown team keeps it.
type MarkdownPlan struct {
	Code      string
	Title     string
	SKU       string
	BatchSize int
	Version   int
	Phone     string
	PackSize  int
	Quantity  int
	Locale    string
	Status    MarkdownPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownPlan) IsTerminal() bool {
	switch m.Status {
	case MarkdownPlanStatusStopped:
		return true
	}
	return false
}

func (m *MarkdownPlan) CanMoveTo(next MarkdownPlanStatus) bool {
	switch m.Status {
	case MarkdownPlanStatusIdle:
		switch next {
		case MarkdownPlanStatusDraining, MarkdownPlanStatusStopped:
			return true
		}
		return false
	case MarkdownPlanStatusWarming:
		return next == MarkdownPlanStatusReady
	case MarkdownPlanStatusReady:
		switch next {
		case MarkdownPlanStatusDraining:
			return true
		}
		return false
	case MarkdownPlanStatusDraining:
		switch next {
		case MarkdownPlanStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownPlan) MoveTo(next MarkdownPlanStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown plan %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Version += 1
	return nil
}

func (m *MarkdownPlan) Label() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Title)
}

func (m *MarkdownPlan) EffectiveTotal() float64 {
	return math.Round(float64(m.PackSize)*float64(m.Quantity)*100) / 100
}

func (m *MarkdownPlan) Copy() *MarkdownPlan {
	return &MarkdownPlan{
		Code:      m.Code,
		Title:     m.Title,
		SKU:       m.SKU,
		BatchSize: m.BatchSize,
		Version:   m.Version,
		Phone:     m.Phone,
		PackSize:  m.PackSize,
		Quantity:  m.Quantity,
		Locale:    m.Locale,
		Status:    m.Status,
	}
}

func (m *MarkdownPlan) GroupKey() string {
	return text.Normalize(m.Locale)
}

// NewMarkdownPlan starts a markdown plan in status idle.
func NewMarkdownPlan(code string, title string) *MarkdownPlan {
	return &MarkdownPlan{
		Code:      code,
		Title:     title,
		SKU:       "",
		BatchSize: 0,
		Version:   0,
		Phone:     "",
		PackSize:  0,
		Quantity:  0,
		Locale:    "",
		Status:    MarkdownPlanStatusIdle,
	}
}

// MarkdownPlanRule is a rule a markdown plan must pass. Check returns its problems, or none.
type MarkdownPlanRule interface {
	Check(item *MarkdownPlan) []string
}

type MarkdownPlanRequiredSKURule struct {
	Message string
}

var _ MarkdownPlanRule = (*MarkdownPlanRequiredSKURule)(nil)

func (m *MarkdownPlanRequiredSKURule) Check(item *MarkdownPlan) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownPlanTitleLengthRule struct {
	MaxLength int
}

var _ MarkdownPlanRule = (*MarkdownPlanTitleLengthRule)(nil)

func (m *MarkdownPlanTitleLengthRule) Check(item *MarkdownPlan) []string {
	size := len(item.Title)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownPlanBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ MarkdownPlanRule = (*MarkdownPlanBatchSizeRangeRule)(nil)

func (m *MarkdownPlanBatchSizeRangeRule) Check(item *MarkdownPlan) []string {
	value := item.BatchSize
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type MarkdownPlanRequiredPhoneRule struct {
	Message string
}

var _ MarkdownPlanRule = (*MarkdownPlanRequiredPhoneRule)(nil)

func (m *MarkdownPlanRequiredPhoneRule) Check(item *MarkdownPlan) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownPlanPhoneLengthRule struct {
	MaxLength int
}

var _ MarkdownPlanRule = (*MarkdownPlanPhoneLengthRule)(nil)

func (m *MarkdownPlanPhoneLengthRule) Check(item *MarkdownPlan) []string {
	size := len(item.Phone)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownPlanCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownPlanRule = (*MarkdownPlanCodeLengthRule)(nil)

func (m *MarkdownPlanCodeLengthRule) Check(item *MarkdownPlan) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownPlanValidator runs every rule of a markdown plan.
type MarkdownPlanValidator struct {
	Rules []MarkdownPlanRule
}

func (m *MarkdownPlanValidator) Validate(item *MarkdownPlan) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownPlanValidator) RequireValid(item *MarkdownPlan) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownPlanValidator) ValidateAll(items []*MarkdownPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownPlanValidator() *MarkdownPlanValidator {
	return &MarkdownPlanValidator{
		Rules: []MarkdownPlanRule{
			&MarkdownPlanRequiredSKURule{Message: "markdown plan needs this field"},
			&MarkdownPlanTitleLengthRule{MaxLength: 255},
			&MarkdownPlanBatchSizeRangeRule{Min: 16, Max: 3600},
			&MarkdownPlanRequiredPhoneRule{Message: "markdown plan needs an entry"},
			&MarkdownPlanPhoneLengthRule{MaxLength: 120},
			&MarkdownPlanCodeLengthRule{MaxLength: 120},
		},
	}
}

// MarkdownPlanFactor is one step of the markdown plan calculation.
type MarkdownPlanFactor interface {
	Describe() string
	Adjust(item *MarkdownPlan, value float64) float64
}

type MinimumMarkdownPlanAdjuster struct {
	Minimum float64
}

var _ MarkdownPlanFactor = (*MinimumMarkdownPlanAdjuster)(nil)

func (m *MinimumMarkdownPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownPlanAdjuster) Adjust(item *MarkdownPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedMarkdownPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownPlanFactor = (*FlaggedMarkdownPlanAdjuster)(nil)

func (f *FlaggedMarkdownPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownPlanAdjuster) Adjust(item *MarkdownPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MarkdownPlanVersionOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownPlanFactor = (*MarkdownPlanVersionOffsetAdjuster)(nil)

func (m *MarkdownPlanVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", m.Weight)
}

func (m *MarkdownPlanVersionOffsetAdjuster) Adjust(item *MarkdownPlan, value float64) float64 {
	return value + float64(item.Version)*m.Weight
}

type TieredMarkdownPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownPlanFactor = (*TieredMarkdownPlanAdjuster)(nil)

func (tmpa *TieredMarkdownPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmpa.Bounds))
}

func (tmpa *TieredMarkdownPlanAdjuster) Adjust(item *MarkdownPlan, value float64) float64 {
	for index := range len(tmpa.Bounds) {
		if value <= tmpa.Bounds[index] && index < len(tmpa.Rates) {
			return value * tmpa.Rates[index]
		}
	}
	return value
}

// MarkdownPlanEngine runs the markdown plan steps in order and keeps a trace of each.
type MarkdownPlanEngine struct {
	Steps   []MarkdownPlanFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownPlanEngine) Compute(item *MarkdownPlan) float64 {
	current := item.EffectiveTotal()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownPlanEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownPlanEngine) EvaluateAll(items []*MarkdownPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultMarkdownPlanEngine(flagsValue *flags.Registry) *MarkdownPlanEngine {
	return &MarkdownPlanEngine{
		Steps: []MarkdownPlanFactor{
			&MinimumMarkdownPlanAdjuster{Minimum: 16.4},
			&FlaggedMarkdownPlanAdjuster{Flags: flagsValue, Flag: "markdown-plan-lenient", Percent: 0.6},
			&MarkdownPlanVersionOffsetAdjuster{Weight: 0.81},
			&TieredMarkdownPlanAdjuster{
				Bounds: []float64{13.0, 3983.0, 4929.0, 5511.0},
				Rates:  []float64{0.82, 1.18, 0.95, 1.05},
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 28696.5,
	}
}

// MarkdownPlanReport totals of markdown plans by locale.
type MarkdownPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownPlanReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownPlanReport(title string, items []*MarkdownPlan, clockValue clock.Clock) *MarkdownPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &MarkdownPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MarkdownPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MarkdownPlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
