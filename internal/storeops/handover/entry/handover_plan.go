package entry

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

// HandoverPlanStatus where a handover plan is in its life cycle.
type HandoverPlanStatus string

const (
	HandoverPlanStatusCreated   HandoverPlanStatus = "created"
	HandoverPlanStatusValidated HandoverPlanStatus = "validated"
	HandoverPlanStatusPublished HandoverPlanStatus = "published"
	HandoverPlanStatusRetired   HandoverPlanStatus = "retired"
)

// HandoverPlan is one handover plan, with what the planners need to act on it.
type HandoverPlan struct {
	Code         string
	Title        string
	Country      string
	BasketSize   int
	Sequence     int
	ContactEmail string
	VendorID     string
	SKU          string
	Label        string
	WindowDays   int
	Timezone     string
	Status       HandoverPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverPlan) IsTerminal() bool {
	switch h.Status {
	case HandoverPlanStatusRetired:
		return true
	}
	return false
}

func (h *HandoverPlan) CanMoveTo(next HandoverPlanStatus) bool {
	switch h.Status {
	case HandoverPlanStatusCreated:
		switch next {
		case HandoverPlanStatusPublished, HandoverPlanStatusRetired:
			return true
		}
		return false
	case HandoverPlanStatusValidated:
		return next == HandoverPlanStatusRetired
	case HandoverPlanStatusPublished:
		switch next {
		case HandoverPlanStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverPlan) MoveTo(next HandoverPlanStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover plan %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverPlan) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", h.Code, h.Title)
}

func (h *HandoverPlan) AdjustedVolume() float64 {
	return math.Round(float64(h.Sequence)*float64(h.BasketSize)*100) / 100
}

func (h *HandoverPlan) Copy() *HandoverPlan {
	return &HandoverPlan{
		Code:         h.Code,
		Title:        h.Title,
		Country:      h.Country,
		BasketSize:   h.BasketSize,
		Sequence:     h.Sequence,
		ContactEmail: h.ContactEmail,
		VendorID:     h.VendorID,
		SKU:          h.SKU,
		Label:        h.Label,
		WindowDays:   h.WindowDays,
		Timezone:     h.Timezone,
		Status:       h.Status,
	}
}

func (h *HandoverPlan) GroupKey() string {
	return text.Normalize(h.Country)
}

// NewHandoverPlan starts a handover plan in status created.
func NewHandoverPlan(code string, title string) *HandoverPlan {
	return &HandoverPlan{
		Code:         code,
		Title:        title,
		Country:      "",
		BasketSize:   0,
		Sequence:     0,
		ContactEmail: "",
		VendorID:     "",
		SKU:          "",
		Label:        "",
		WindowDays:   0,
		Timezone:     "",
		Status:       HandoverPlanStatusCreated,
	}
}

// HandoverPlanRule is a rule a handover plan must pass. Check returns its problems, or none.
type HandoverPlanRule interface {
	Check(item *HandoverPlan) []string
}

type HandoverPlanCodeLengthRule struct {
	MaxLength int
}

var _ HandoverPlanRule = (*HandoverPlanCodeLengthRule)(nil)

func (h *HandoverPlanCodeLengthRule) Check(item *HandoverPlan) []string {
	size := len(item.Code)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverPlanTitleLengthRule struct {
	MaxLength int
}

var _ HandoverPlanRule = (*HandoverPlanTitleLengthRule)(nil)

func (h *HandoverPlanTitleLengthRule) Check(item *HandoverPlan) []string {
	size := len(item.Title)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverPlanWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ HandoverPlanRule = (*HandoverPlanWindowDaysRangeRule)(nil)

func (h *HandoverPlanWindowDaysRangeRule) Check(item *HandoverPlan) []string {
	value := item.WindowDays
	if value < h.Min || value > h.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, h.Min, h.Max)}
	}
	return []string{}
}

type HandoverPlanRequiredContactEmailRule struct {
	Message string
}

var _ HandoverPlanRule = (*HandoverPlanRequiredContactEmailRule)(nil)

func (h *HandoverPlanRequiredContactEmailRule) Check(item *HandoverPlan) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverPlanCountryLengthRule struct {
	MaxLength int
}

var _ HandoverPlanRule = (*HandoverPlanCountryLengthRule)(nil)

func (h *HandoverPlanCountryLengthRule) Check(item *HandoverPlan) []string {
	size := len(item.Country)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

// HandoverPlanValidator runs every rule of a handover plan.
type HandoverPlanValidator struct {
	Rules []HandoverPlanRule
}

func (h *HandoverPlanValidator) Validate(item *HandoverPlan) []string {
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

func (h *HandoverPlanValidator) RequireValid(item *HandoverPlan) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverPlanValidator) ValidateAll(items []*HandoverPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverPlanValidator() *HandoverPlanValidator {
	return &HandoverPlanValidator{
		Rules: []HandoverPlanRule{
			&HandoverPlanCodeLengthRule{MaxLength: 255},
			&HandoverPlanTitleLengthRule{MaxLength: 32},
			&HandoverPlanWindowDaysRangeRule{Min: 80, Max: 3600},
			&HandoverPlanRequiredContactEmailRule{Message: "handover plan needs an entry"},
			&HandoverPlanCountryLengthRule{MaxLength: 80},
		},
	}
}

// HandoverPlanStep is one step of the handover plan calculation.
type HandoverPlanStep interface {
	Describe() string
	Adjust(item *HandoverPlan, value float64) float64
}

type MinimumHandoverPlanAdjuster struct {
	Minimum float64
}

var _ HandoverPlanStep = (*MinimumHandoverPlanAdjuster)(nil)

func (m *MinimumHandoverPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumHandoverPlanAdjuster) Adjust(item *HandoverPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredHandoverPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ HandoverPlanStep = (*TieredHandoverPlanAdjuster)(nil)

func (thpa *TieredHandoverPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(thpa.Bounds))
}

func (thpa *TieredHandoverPlanAdjuster) Adjust(item *HandoverPlan, value float64) float64 {
	for index := range len(thpa.Bounds) {
		if value <= thpa.Bounds[index] && index < len(thpa.Rates) {
			return value * thpa.Rates[index]
		}
	}
	return value
}

type PercentHandoverPlanAdjuster struct {
	Percent float64
}

var _ HandoverPlanStep = (*PercentHandoverPlanAdjuster)(nil)

func (p *PercentHandoverPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverPlanAdjuster) Adjust(item *HandoverPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// HandoverPlanEngine runs the handover plan steps in order and keeps a trace of each.
type HandoverPlanEngine struct {
	Steps   []HandoverPlanStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverPlanEngine) Price(item *HandoverPlan) float64 {
	current := item.AdjustedVolume()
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

func (h *HandoverPlanEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverPlanEngine) EvaluateAll(items []*HandoverPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoverPlanEngine() *HandoverPlanEngine {
	return &HandoverPlanEngine{
		Steps: []HandoverPlanStep{
			&MinimumHandoverPlanAdjuster{Minimum: 6.9},
			&TieredHandoverPlanAdjuster{Bounds: []float64{1574.0, 9547.0}, Rates: []float64{0.95, 1.06}},
			&PercentHandoverPlanAdjuster{Percent: 9.6},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 55863.4,
	}
}

// HandoverPlanView how screens and exports show a handover plan.
type HandoverPlanView struct {
	Code         string
	TitleText    string
	Country      string
	BasketSize   string
	Sequence     string
	ContactEmail string
	VendorID     string
	SKUText      string
	LabelText    string
	WindowDays   string
	Timezone     string
	StatusLabel  string
}

func ToHandoverPlanView(item *HandoverPlan) *HandoverPlanView {
	return &HandoverPlanView{
		Code:         item.Code,
		TitleText:    item.Title,
		Country:      item.Country,
		BasketSize:   strconv.Itoa(item.BasketSize),
		Sequence:     strconv.Itoa(item.Sequence),
		ContactEmail: item.ContactEmail,
		VendorID:     text.Truncate(item.VendorID, 64),
		SKUText:      item.SKU,
		LabelText:    item.Label,
		WindowDays:   strconv.Itoa(item.WindowDays),
		Timezone:     item.Timezone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverPlanViews(items []*HandoverPlan) []*HandoverPlanView {
	views := []*HandoverPlanView{}
	for _, item := range items {
		views = append(views, ToHandoverPlanView(item))
	}
	return views
}

func SumHandoverPlanView(view *HandoverPlanView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedBasketSize) + float64(parsedSequence) + float64(parsedWindowDays), nil
}

// HandoverPlanReport totals of handover plans by country.
type HandoverPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (h *HandoverPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(h.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return h.Totals[key] })
	return collections.Take(ranked, count)
}

func (h *HandoverPlanReport) Render() string {
	tableValue := table.NewTable(h.Title, []string{"country", "count", "total", "share"})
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

func BuildHandoverPlanReport(title string, items []*HandoverPlan, clockValue clock.Clock) *HandoverPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &HandoverPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeHandoverPlan runs the default retry policy against a probe that succeeds late.
func ProbeHandoverPlan() int {
	policy := retry.DefaultPolicy("handover-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func HandoverPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.88
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
