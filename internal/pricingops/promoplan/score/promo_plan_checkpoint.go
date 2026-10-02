package score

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

// PromoPlanCheckpointStatus where a promo plan checkpoint is in its life cycle.
type PromoPlanCheckpointStatus string

const (
	PromoPlanCheckpointStatusOpen     PromoPlanCheckpointStatus = "open"
	PromoPlanCheckpointStatusInReview PromoPlanCheckpointStatus = "in_review"
	PromoPlanCheckpointStatusResolved PromoPlanCheckpointStatus = "resolved"
	PromoPlanCheckpointStatusReopened PromoPlanCheckpointStatus = "reopened"
	PromoPlanCheckpointStatusArchived PromoPlanCheckpointStatus = "archived"
)

// PromoPlanCheckpoint is a promo plan checkpoint. Its code is unique within a tenant.
type PromoPlanCheckpoint struct {
	Code         string
	Name         string
	Attempts     int
	Threshold    float64
	Notes        string
	DiscountRate float64
	Title        string
	UnitPrice    float64
	GraceDays    int
	Status       PromoPlanCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanCheckpoint) IsTerminal() bool {
	switch p.Status {
	case PromoPlanCheckpointStatusArchived:
		return true
	}
	return false
}

func (p *PromoPlanCheckpoint) CanMoveTo(next PromoPlanCheckpointStatus) bool {
	switch p.Status {
	case PromoPlanCheckpointStatusOpen:
		switch next {
		case PromoPlanCheckpointStatusReopened, PromoPlanCheckpointStatusArchived:
			return true
		}
		return false
	case PromoPlanCheckpointStatusInReview:
		return next == PromoPlanCheckpointStatusArchived
	case PromoPlanCheckpointStatusResolved:
		switch next {
		case PromoPlanCheckpointStatusReopened, PromoPlanCheckpointStatusArchived:
			return true
		}
		return false
	case PromoPlanCheckpointStatusReopened:
		return next == PromoPlanCheckpointStatusArchived
	}
	return false
}

func (p *PromoPlanCheckpoint) MoveTo(next PromoPlanCheckpointStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan checkpoint %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanCheckpoint) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PromoPlanCheckpoint) ProjectedLoad() float64 {
	return math.Round((p.DiscountRate-float64(p.Attempts))*100) / 100
}

func (p *PromoPlanCheckpoint) Copy() *PromoPlanCheckpoint {
	return &PromoPlanCheckpoint{
		Code:         p.Code,
		Name:         p.Name,
		Attempts:     p.Attempts,
		Threshold:    p.Threshold,
		Notes:        p.Notes,
		DiscountRate: p.DiscountRate,
		Title:        p.Title,
		UnitPrice:    p.UnitPrice,
		GraceDays:    p.GraceDays,
		Status:       p.Status,
	}
}

func (p *PromoPlanCheckpoint) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPromoPlanCheckpoint starts a promo plan checkpoint in status open.
func NewPromoPlanCheckpoint(code string, name string) *PromoPlanCheckpoint {
	return &PromoPlanCheckpoint{
		Code:         code,
		Name:         name,
		Attempts:     0,
		Threshold:    0.0,
		Notes:        "",
		DiscountRate: 0.0,
		Title:        "",
		UnitPrice:    0.0,
		GraceDays:    0,
		Status:       PromoPlanCheckpointStatusOpen,
	}
}

// PromoPlanCheckpointRule is a rule a promo plan checkpoint must pass. Check returns its problems, or none.
type PromoPlanCheckpointRule interface {
	Check(item *PromoPlanCheckpoint) []string
}

type PromoPlanCheckpointDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanCheckpointRule = (*PromoPlanCheckpointDiscountRateRangeRule)(nil)

func (p *PromoPlanCheckpointDiscountRateRangeRule) Check(item *PromoPlanCheckpoint) []string {
	value := item.DiscountRate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanCheckpointUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanCheckpointRule = (*PromoPlanCheckpointUnitPriceRangeRule)(nil)

func (p *PromoPlanCheckpointUnitPriceRangeRule) Check(item *PromoPlanCheckpoint) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanCheckpointTitleLengthRule struct {
	MaxLength int
}

var _ PromoPlanCheckpointRule = (*PromoPlanCheckpointTitleLengthRule)(nil)

func (p *PromoPlanCheckpointTitleLengthRule) Check(item *PromoPlanCheckpoint) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanCheckpointRequiredTitleRule struct {
	Message string
}

var _ PromoPlanCheckpointRule = (*PromoPlanCheckpointRequiredTitleRule)(nil)

func (p *PromoPlanCheckpointRequiredTitleRule) Check(item *PromoPlanCheckpoint) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanCheckpointValidator runs every rule of a promo plan checkpoint.
type PromoPlanCheckpointValidator struct {
	Rules []PromoPlanCheckpointRule
}

func (p *PromoPlanCheckpointValidator) Validate(item *PromoPlanCheckpoint) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PromoPlanCheckpointValidator) RequireValid(item *PromoPlanCheckpoint) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanCheckpointValidator) ValidateAll(items []*PromoPlanCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanCheckpointValidator() *PromoPlanCheckpointValidator {
	return &PromoPlanCheckpointValidator{
		Rules: []PromoPlanCheckpointRule{
			&PromoPlanCheckpointDiscountRateRangeRule{Min: 3.3, Max: 987.6},
			&PromoPlanCheckpointUnitPriceRangeRule{Min: 4.1, Max: 2911.3},
			&PromoPlanCheckpointTitleLengthRule{MaxLength: 64},
			&PromoPlanCheckpointRequiredTitleRule{Message: "promo plan checkpoint needs this field"},
		},
	}
}

// PromoPlanCheckpointFactor is one step of the promo plan checkpoint calculation.
type PromoPlanCheckpointFactor interface {
	Describe() string
	Adjust(item *PromoPlanCheckpoint, value float64) float64
}

type RoundingPromoPlanCheckpointAdjuster struct {
	Step float64
}

var _ PromoPlanCheckpointFactor = (*RoundingPromoPlanCheckpointAdjuster)(nil)

func (r *RoundingPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPromoPlanCheckpointAdjuster) Adjust(item *PromoPlanCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NamePromoPlanCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanCheckpointFactor = (*NamePromoPlanCheckpointAdjuster)(nil)

func (n *NamePromoPlanCheckpointAdjuster) Describe() string {
	return "by name"
}

func (n *NamePromoPlanCheckpointAdjuster) Adjust(item *PromoPlanCheckpoint, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPromoPlanCheckpointAdjuster struct {
	Minimum float64
}

var _ PromoPlanCheckpointFactor = (*MinimumPromoPlanCheckpointAdjuster)(nil)

func (m *MinimumPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanCheckpointAdjuster) Adjust(item *PromoPlanCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PromoPlanCheckpointEngine runs the promo plan checkpoint steps in order and keeps a trace of each.
type PromoPlanCheckpointEngine struct {
	Steps   []PromoPlanCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanCheckpointEngine) Price(item *PromoPlanCheckpoint) float64 {
	current := item.ProjectedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PromoPlanCheckpointEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanCheckpointEngine) EvaluateAll(items []*PromoPlanCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPromoPlanCheckpointEngine() *PromoPlanCheckpointEngine {
	return &PromoPlanCheckpointEngine{
		Steps: []PromoPlanCheckpointFactor{
			&RoundingPromoPlanCheckpointAdjuster{Step: 0.1},
			&NamePromoPlanCheckpointAdjuster{Factors: map[string]float64{"south": 0.92, "central": 1.25}},
			&MinimumPromoPlanCheckpointAdjuster{Minimum: 31.3},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 3647.1,
	}
}

// PromoPlanCheckpointView how screens and exports show a promo plan checkpoint.
type PromoPlanCheckpointView struct {
	Code             string
	Name             string
	Attempts         string
	ThresholdText    string
	Notes            string
	DiscountRateText string
	Title            string
	UnitPriceText    string
	GraceDays        string
	StatusLabel      string
}

func ToPromoPlanCheckpointView(item *PromoPlanCheckpoint) *PromoPlanCheckpointView {
	return &PromoPlanCheckpointView{
		Code:             item.Code,
		Name:             text.Truncate(item.Name, 120),
		Attempts:         strconv.Itoa(item.Attempts),
		ThresholdText:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Notes:            text.Truncate(item.Notes, 80),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Title:            item.Title,
		UnitPriceText:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		GraceDays:        strconv.Itoa(item.GraceDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanCheckpointViews(items []*PromoPlanCheckpoint) []*PromoPlanCheckpointView {
	views := []*PromoPlanCheckpointView{}
	for _, item := range items {
		views = append(views, ToPromoPlanCheckpointView(item))
	}
	return views
}

func SumPromoPlanCheckpointView(view *PromoPlanCheckpointView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedAttempts) + parsedThreshold + parsedDiscountRate, nil
}

// PromoPlanCheckpointReport totals of promo plan checkpoints by name.
type PromoPlanCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanCheckpointReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanCheckpointReport(title string, items []*PromoPlanCheckpoint, clockValue clock.Clock) *PromoPlanCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &PromoPlanCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyPromoPlanCheckpoint names the band a promo plan checkpoint score falls in.
func ClassifyPromoPlanCheckpoint(scoreValue float64) string {
	if scoreValue < 28.9 {
		return "elevated"
	}
	if scoreValue < 46.3 {
		return "high"
	}
	if scoreValue < 70.6 {
		return "ok"
	}
	if scoreValue < 99.2 {
		return "low"
	}
	return "medium"
}

func PromoPlanCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizePromoPlanCheckpointCode puts a promo plan checkpoint code in its canonical PPC- form.
func NormalizePromoPlanCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PPC-") {
		return clean
	}
	return fmt.Sprintf("PPC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PromoPlanCheckpointBudgetFit counts how many amounts fit in a budget of 74840.0, in order.
func PromoPlanCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74840.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
