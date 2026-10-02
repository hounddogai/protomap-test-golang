package agreement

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualAppointmentExceptionStatus where a manual appointment exception is in its life cycle.
type ManualAppointmentExceptionStatus string

const (
	ManualAppointmentExceptionStatusPlanned    ManualAppointmentExceptionStatus = "planned"
	ManualAppointmentExceptionStatusScheduled  ManualAppointmentExceptionStatus = "scheduled"
	ManualAppointmentExceptionStatusInProgress ManualAppointmentExceptionStatus = "in_progress"
	ManualAppointmentExceptionStatusCompleted  ManualAppointmentExceptionStatus = "completed"
	ManualAppointmentExceptionStatusCancelled  ManualAppointmentExceptionStatus = "cancelled"
)

// ManualAppointmentException is one manual appointment exception, with what the planners need to act on it.
type ManualAppointmentException struct {
	Code         string
	Label        string
	TaxCode      string
	SKU          string
	Priority     int
	Segment      string
	Phone        string
	Sequence     int
	LeadTimeDays int
	Status       ManualAppointmentExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualAppointmentException) IsTerminal() bool {
	switch m.Status {
	case ManualAppointmentExceptionStatusCancelled:
		return true
	}
	return false
}

func (m *ManualAppointmentException) CanMoveTo(next ManualAppointmentExceptionStatus) bool {
	switch m.Status {
	case ManualAppointmentExceptionStatusPlanned:
		switch next {
		case ManualAppointmentExceptionStatusInProgress, ManualAppointmentExceptionStatusCancelled:
			return true
		}
		return false
	case ManualAppointmentExceptionStatusScheduled:
		return next == ManualAppointmentExceptionStatusInProgress || next == ManualAppointmentExceptionStatusCancelled
	case ManualAppointmentExceptionStatusInProgress:
		switch next {
		case ManualAppointmentExceptionStatusCompleted:
			return true
		}
		return false
	case ManualAppointmentExceptionStatusCompleted:
		switch next {
		case ManualAppointmentExceptionStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (m *ManualAppointmentException) MoveTo(next ManualAppointmentExceptionStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual appointment exception %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualAppointmentException) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Label)
}

func (m *ManualAppointmentException) EffectiveVolume() float64 {
	return math.Round((float64(m.Priority)-float64(m.LeadTimeDays))*100) / 100
}

func (m *ManualAppointmentException) Copy() *ManualAppointmentException {
	return &ManualAppointmentException{
		Code:         m.Code,
		Label:        m.Label,
		TaxCode:      m.TaxCode,
		SKU:          m.SKU,
		Priority:     m.Priority,
		Segment:      m.Segment,
		Phone:        m.Phone,
		Sequence:     m.Sequence,
		LeadTimeDays: m.LeadTimeDays,
		Status:       m.Status,
	}
}

func (m *ManualAppointmentException) GroupKey() string {
	return text.Normalize(m.Segment)
}

// NewManualAppointmentException starts a manual appointment exception in status planned.
func NewManualAppointmentException(code string, label string) *ManualAppointmentException {
	return &ManualAppointmentException{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		SKU:          "",
		Priority:     0,
		Segment:      "",
		Phone:        "",
		Sequence:     0,
		LeadTimeDays: 0,
		Status:       ManualAppointmentExceptionStatusPlanned,
	}
}

// ManualAppointmentExceptionRule is a rule a manual appointment exception must pass. Check returns its
// problems, or none.
type ManualAppointmentExceptionRule interface {
	Check(item *ManualAppointmentException) []string
}

type ManualAppointmentExceptionRequiredCodeRule struct {
	Message string
}

var _ ManualAppointmentExceptionRule = (*ManualAppointmentExceptionRequiredCodeRule)(nil)

func (m *ManualAppointmentExceptionRequiredCodeRule) Check(item *ManualAppointmentException) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualAppointmentExceptionRequiredSKURule struct {
	Message string
}

var _ ManualAppointmentExceptionRule = (*ManualAppointmentExceptionRequiredSKURule)(nil)

func (m *ManualAppointmentExceptionRequiredSKURule) Check(item *ManualAppointmentException) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualAppointmentExceptionCodePrefixRule struct {
	Prefix string
}

var _ ManualAppointmentExceptionRule = (*ManualAppointmentExceptionCodePrefixRule)(nil)

func (m *ManualAppointmentExceptionCodePrefixRule) Check(item *ManualAppointmentException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualAppointmentExceptionCodeLengthRule struct {
	MaxLength int
}

var _ ManualAppointmentExceptionRule = (*ManualAppointmentExceptionCodeLengthRule)(nil)

func (m *ManualAppointmentExceptionCodeLengthRule) Check(item *ManualAppointmentException) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualAppointmentExceptionLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ManualAppointmentExceptionRule = (*ManualAppointmentExceptionLeadTimeDaysRangeRule)(nil)

func (m *ManualAppointmentExceptionLeadTimeDaysRangeRule) Check(item *ManualAppointmentException) []string {
	value := item.LeadTimeDays
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualAppointmentExceptionAllowedLabelRule struct {
	Allowed []string
}

var _ ManualAppointmentExceptionRule = (*ManualAppointmentExceptionAllowedLabelRule)(nil)

func (m *ManualAppointmentExceptionAllowedLabelRule) Check(item *ManualAppointmentException) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is expired", item.Label)}
	}
	return []string{}
}

// ManualAppointmentExceptionValidator runs every rule of a manual appointment exception.
type ManualAppointmentExceptionValidator struct {
	Rules []ManualAppointmentExceptionRule
}

func (m *ManualAppointmentExceptionValidator) Validate(item *ManualAppointmentException) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualAppointmentExceptionValidator) RequireValid(item *ManualAppointmentException) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualAppointmentExceptionValidator) ValidateAll(items []*ManualAppointmentException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualAppointmentExceptionValidator() *ManualAppointmentExceptionValidator {
	return &ManualAppointmentExceptionValidator{
		Rules: []ManualAppointmentExceptionRule{
			&ManualAppointmentExceptionRequiredCodeRule{Message: "manual appointment exception needs a value"},
			&ManualAppointmentExceptionRequiredSKURule{Message: "manual appointment exception needs a value"},
			&ManualAppointmentExceptionCodePrefixRule{Prefix: "OPS"},
			&ManualAppointmentExceptionCodeLengthRule{MaxLength: 255},
			&ManualAppointmentExceptionLeadTimeDaysRangeRule{Min: 120, Max: 255},
			&ManualAppointmentExceptionAllowedLabelRule{Allowed: []string{"lenient"}},
		},
	}
}

// ManualAppointmentExceptionStep is one step of the manual appointment exception calculation.
type ManualAppointmentExceptionStep interface {
	Describe() string
	Adjust(item *ManualAppointmentException, value float64) float64
}

type FlaggedManualAppointmentExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualAppointmentExceptionStep = (*FlaggedManualAppointmentExceptionAdjuster)(nil)

func (f *FlaggedManualAppointmentExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualAppointmentExceptionAdjuster) Adjust(item *ManualAppointmentException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentManualAppointmentExceptionAdjuster struct {
	Factors map[string]float64
}

var _ ManualAppointmentExceptionStep = (*SegmentManualAppointmentExceptionAdjuster)(nil)

func (s *SegmentManualAppointmentExceptionAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentManualAppointmentExceptionAdjuster) Adjust(item *ManualAppointmentException, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapManualAppointmentExceptionAdjuster struct {
	Cap float64
}

var _ ManualAppointmentExceptionStep = (*CapManualAppointmentExceptionAdjuster)(nil)

func (c *CapManualAppointmentExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualAppointmentExceptionAdjuster) Adjust(item *ManualAppointmentException, value float64) float64 {
	return min(value, c.Cap)
}

// ManualAppointmentExceptionEngine runs the manual appointment exception steps in order and keeps a trace of
// each.
type ManualAppointmentExceptionEngine struct {
	Steps   []ManualAppointmentExceptionStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualAppointmentExceptionEngine) Evaluate(item *ManualAppointmentException) float64 {
	current := item.EffectiveVolume()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualAppointmentExceptionEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualAppointmentExceptionEngine) EvaluateAll(items []*ManualAppointmentException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualAppointmentExceptionEngine(flagsValue *flags.Registry) *ManualAppointmentExceptionEngine {
	return &ManualAppointmentExceptionEngine{
		Steps: []ManualAppointmentExceptionStep{
			&FlaggedManualAppointmentExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-appointment-exception-primary",
				Percent: -4.6,
			},
			&SegmentManualAppointmentExceptionAdjuster{Factors: map[string]float64{"west": 0.88, "south": 1.19}},
			&CapManualAppointmentExceptionAdjuster{Cap: 18251.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 80565.2,
	}
}

// ManualAppointmentExceptionView how screens and exports show a manual appointment exception.
type ManualAppointmentExceptionView struct {
	Code             string
	LabelText        string
	TaxCodeText      string
	SKU              string
	Priority         string
	Segment          string
	Phone            string
	Sequence         string
	LeadTimeDaysText string
	StatusLabel      string
}

func ToManualAppointmentExceptionView(item *ManualAppointmentException) *ManualAppointmentExceptionView {
	return &ManualAppointmentExceptionView{
		Code:             text.Truncate(item.Code, 64),
		LabelText:        item.Label,
		TaxCodeText:      item.TaxCode,
		SKU:              item.SKU,
		Priority:         strconv.Itoa(item.Priority),
		Segment:          item.Segment,
		Phone:            text.Truncate(item.Phone, 80),
		Sequence:         strconv.Itoa(item.Sequence),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToManualAppointmentExceptionViews(items []*ManualAppointmentException) []*ManualAppointmentExceptionView {
	views := []*ManualAppointmentExceptionView{}
	for _, item := range items {
		views = append(views, ToManualAppointmentExceptionView(item))
	}
	return views
}

func SumManualAppointmentExceptionView(view *ManualAppointmentExceptionView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedPriority) + float64(parsedSequence) + float64(parsedLeadTimeDays), nil
}

// ManualAppointmentExceptionReport totals of manual appointment exceptions by segment.
type ManualAppointmentExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualAppointmentExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualAppointmentExceptionReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"segment", "count", "total", "share"})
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

func BuildManualAppointmentExceptionReport(title string, items []*ManualAppointmentException, clockValue clock.Clock) *ManualAppointmentExceptionReport {
	groups := collections.GroupBy(items, func(entry *ManualAppointmentException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualAppointmentException) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualAppointmentExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeManualAppointmentExceptionCode puts a manual appointment exception code in its canonical MAE-
// form.
func NormalizeManualAppointmentExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MAE-") {
		return clean
	}
	return fmt.Sprintf("MAE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeManualAppointmentException runs the default retry policy against a probe that succeeds late.
func ProbeManualAppointmentException() int {
	policy := retry.DefaultPolicy("manual-appointment-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ManualAppointmentExceptionBudgetFit counts how many amounts fit in a budget of 81291.0, in order.
func ManualAppointmentExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81291.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
