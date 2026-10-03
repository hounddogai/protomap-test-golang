package policy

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

// HandoffScheduleStatus where a handoff schedule is in its life cycle.
type HandoffScheduleStatus string

const (
	HandoffScheduleStatusDraft     HandoffScheduleStatus = "draft"
	HandoffScheduleStatusPending   HandoffScheduleStatus = "pending"
	HandoffScheduleStatusActive    HandoffScheduleStatus = "active"
	HandoffScheduleStatusSuspended HandoffScheduleStatus = "suspended"
	HandoffScheduleStatusClosed    HandoffScheduleStatus = "closed"
)

// HandoffSchedule is the record of a handoff schedule and its current status.
type HandoffSchedule struct {
	Code        string
	Title       string
	Brand       string
	FloorValue  float64
	Ceiling     float64
	Description string
	Status      HandoffScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoffSchedule) IsTerminal() bool {
	switch h.Status {
	case HandoffScheduleStatusClosed:
		return true
	}
	return false
}

func (h *HandoffSchedule) CanMoveTo(next HandoffScheduleStatus) bool {
	switch h.Status {
	case HandoffScheduleStatusDraft:
		return next == HandoffScheduleStatusPending
	case HandoffScheduleStatusPending:
		return next == HandoffScheduleStatusSuspended || next == HandoffScheduleStatusClosed
	case HandoffScheduleStatusActive:
		return next == HandoffScheduleStatusSuspended || next == HandoffScheduleStatusClosed
	case HandoffScheduleStatusSuspended:
		switch next {
		case HandoffScheduleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (h *HandoffSchedule) MoveTo(next HandoffScheduleStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handoff schedule %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoffSchedule) Label() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Title)
}

func (h *HandoffSchedule) EffectiveValue() float64 {
	return math.Round(h.Ceiling*h.FloorValue*100) / 100
}

func (h *HandoffSchedule) Copy() *HandoffSchedule {
	return &HandoffSchedule{
		Code:        h.Code,
		Title:       h.Title,
		Brand:       h.Brand,
		FloorValue:  h.FloorValue,
		Ceiling:     h.Ceiling,
		Description: h.Description,
		Status:      h.Status,
	}
}

func (h *HandoffSchedule) GroupKey() string {
	return text.Normalize(h.Title)
}

// NewHandoffSchedule starts a handoff schedule in status draft.
func NewHandoffSchedule(code string, title string) *HandoffSchedule {
	return &HandoffSchedule{
		Code:        code,
		Title:       title,
		Brand:       "",
		FloorValue:  0.0,
		Ceiling:     0.0,
		Description: "",
		Status:      HandoffScheduleStatusDraft,
	}
}

// HandoffScheduleRule is a rule a handoff schedule must pass. Check returns its problems, or none.
type HandoffScheduleRule interface {
	Check(item *HandoffSchedule) []string
}

type HandoffScheduleRequiredCodeRule struct {
	Message string
}

var _ HandoffScheduleRule = (*HandoffScheduleRequiredCodeRule)(nil)

func (h *HandoffScheduleRequiredCodeRule) Check(item *HandoffSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffScheduleBrandLengthRule struct {
	MaxLength int
}

var _ HandoffScheduleRule = (*HandoffScheduleBrandLengthRule)(nil)

func (h *HandoffScheduleBrandLengthRule) Check(item *HandoffSchedule) []string {
	size := len(item.Brand)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoffScheduleRequiredBrandRule struct {
	Message string
}

var _ HandoffScheduleRule = (*HandoffScheduleRequiredBrandRule)(nil)

func (h *HandoffScheduleRequiredBrandRule) Check(item *HandoffSchedule) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoffScheduleDescriptionLengthRule struct {
	MaxLength int
}

var _ HandoffScheduleRule = (*HandoffScheduleDescriptionLengthRule)(nil)

func (h *HandoffScheduleDescriptionLengthRule) Check(item *HandoffSchedule) []string {
	size := len(item.Description)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoffScheduleValidator runs every rule of a handoff schedule.
type HandoffScheduleValidator struct {
	Rules []HandoffScheduleRule
}

func (h *HandoffScheduleValidator) Validate(item *HandoffSchedule) []string {
	problems := []string{}
	for _, rule := range h.Rules {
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

func (h *HandoffScheduleValidator) RequireValid(item *HandoffSchedule) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoffScheduleValidator) ValidateAll(items []*HandoffSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoffScheduleValidator() *HandoffScheduleValidator {
	return &HandoffScheduleValidator{
		Rules: []HandoffScheduleRule{
			&HandoffScheduleRequiredCodeRule{Message: "handoff schedule needs this field"},
			&HandoffScheduleBrandLengthRule{MaxLength: 3600},
			&HandoffScheduleRequiredBrandRule{Message: "handoff schedule needs an entry"},
			&HandoffScheduleDescriptionLengthRule{MaxLength: 255},
		},
	}
}

// HandoffScheduleModifier is one step of the handoff schedule calculation.
type HandoffScheduleModifier interface {
	Describe() string
	Adjust(item *HandoffSchedule, value float64) float64
}

type TieredHandoffScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoffScheduleModifier = (*TieredHandoffScheduleAdjuster)(nil)

func (thsa *TieredHandoffScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thsa.Bounds))
}

func (thsa *TieredHandoffScheduleAdjuster) Adjust(item *HandoffSchedule, value float64) float64 {
	for index := range len(thsa.Bounds) {
		if value <= thsa.Bounds[index] && index < len(thsa.Rates) {
			return value * thsa.Rates[index]
		}
	}
	return value
}

type CapHandoffScheduleAdjuster struct {
	Cap float64
}

var _ HandoffScheduleModifier = (*CapHandoffScheduleAdjuster)(nil)

func (c *CapHandoffScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapHandoffScheduleAdjuster) Adjust(item *HandoffSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumHandoffScheduleAdjuster struct {
	Minimum float64
}

var _ HandoffScheduleModifier = (*MinimumHandoffScheduleAdjuster)(nil)

func (m *MinimumHandoffScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoffScheduleAdjuster) Adjust(item *HandoffSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitleHandoffScheduleAdjuster struct {
	Factors map[string]float64
}

var _ HandoffScheduleModifier = (*TitleHandoffScheduleAdjuster)(nil)

func (thsa *TitleHandoffScheduleAdjuster) Describe() string {
	return "by title"
}

func (thsa *TitleHandoffScheduleAdjuster) Adjust(item *HandoffSchedule, value float64) float64 {
	factor, ok := thsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingHandoffScheduleAdjuster struct {
	Step float64
}

var _ HandoffScheduleModifier = (*RoundingHandoffScheduleAdjuster)(nil)

func (r *RoundingHandoffScheduleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoffScheduleAdjuster) Adjust(item *HandoffSchedule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// HandoffScheduleEngine runs the handoff schedule steps in order and keeps a trace of each.
type HandoffScheduleEngine struct {
	Steps   []HandoffScheduleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoffScheduleEngine) Evaluate(item *HandoffSchedule) float64 {
	current := item.EffectiveValue()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoffScheduleEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoffScheduleEngine) EvaluateAll(items []*HandoffSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Evaluate(item)
	}
	return results
}

func DefaultHandoffScheduleEngine() *HandoffScheduleEngine {
	return &HandoffScheduleEngine{
		Steps: []HandoffScheduleModifier{
			&TieredHandoffScheduleAdjuster{
				Bounds: []float64{32.0, 738.0, 1829.0, 4613.0},
				Rates:  []float64{0.82, 0.92, 1.02, 1.06},
			},
			&CapHandoffScheduleAdjuster{Cap: 44351.0},
			&MinimumHandoffScheduleAdjuster{Minimum: 47.4},
			&TitleHandoffScheduleAdjuster{Factors: map[string]float64{"online": 1.28}},
			&RoundingHandoffScheduleAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 93786.5,
	}
}

// HandoffScheduleView how screens and exports show a handoff schedule.
type HandoffScheduleView struct {
	Code           string
	Title          string
	BrandText      string
	FloorValueText string
	Ceiling        string
	Description    string
	StatusLabel    string
}

func ToHandoffScheduleView(item *HandoffSchedule) *HandoffScheduleView {
	return &HandoffScheduleView{
		Code:           item.Code,
		Title:          item.Title,
		BrandText:      item.Brand,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Ceiling:        strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Description:    text.Truncate(item.Description, 80),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToHandoffScheduleViews(items []*HandoffSchedule) []*HandoffScheduleView {
	views := []*HandoffScheduleView{}
	for _, item := range items {
		views = append(views, ToHandoffScheduleView(item))
	}
	return views
}

func SumHandoffScheduleView(view *HandoffScheduleView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedFloorValue + parsedCeiling, nil
}

// HandoffScheduleReport totals of handoff schedules by title.
type HandoffScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoffScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoffScheduleReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(h.Totals)) {
		total := h.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(h.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildHandoffScheduleReport(title string, items []*HandoffSchedule, clockValue clock.Clock) *HandoffScheduleReport {
	groups := collections.GroupBy(items, func(entry *HandoffSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *HandoffSchedule) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &HandoffScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeHandoffSchedule runs the default retry policy against a probe that succeeds late.
func ProbeHandoffSchedule() int {
	policyValue := retry.DefaultPolicy("handoff-schedule")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeHandoffScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func HandoffScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
