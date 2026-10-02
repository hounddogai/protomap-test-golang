// Package reservation holds the capped promo plan reservation records of pricingops's promo plan work, and
// the rules, stores, and calculations around them.
package reservation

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

// CappedPromoPlanReservationStatus where a capped promo plan reservation is in its life cycle.
type CappedPromoPlanReservationStatus string

const (
	CappedPromoPlanReservationStatusNew     CappedPromoPlanReservationStatus = "new"
	CappedPromoPlanReservationStatusQueued  CappedPromoPlanReservationStatus = "queued"
	CappedPromoPlanReservationStatusRunning CappedPromoPlanReservationStatus = "running"
	CappedPromoPlanReservationStatusDone    CappedPromoPlanReservationStatus = "done"
	CappedPromoPlanReservationStatusFailed  CappedPromoPlanReservationStatus = "failed"
)

// CappedPromoPlanReservation is a capped promo plan reservation as the promo plan team keeps it.
type CappedPromoPlanReservation struct {
	Code     string
	Title    string
	Retries  int
	Maximum  float64
	Revision int
	Reviewer string
	Weight   float64
	Name     string
	Capacity int
	Status   CappedPromoPlanReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPromoPlanReservation) IsTerminal() bool {
	switch c.Status {
	case CappedPromoPlanReservationStatusFailed:
		return true
	}
	return false
}

func (c *CappedPromoPlanReservation) CanMoveTo(next CappedPromoPlanReservationStatus) bool {
	switch c.Status {
	case CappedPromoPlanReservationStatusNew:
		return next == CappedPromoPlanReservationStatusFailed
	case CappedPromoPlanReservationStatusQueued:
		return next == CappedPromoPlanReservationStatusRunning || next == CappedPromoPlanReservationStatusFailed
	case CappedPromoPlanReservationStatusRunning:
		switch next {
		case CappedPromoPlanReservationStatusDone, CappedPromoPlanReservationStatusFailed:
			return true
		}
		return false
	case CappedPromoPlanReservationStatusDone:
		switch next {
		case CappedPromoPlanReservationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedPromoPlanReservation) MoveTo(next CappedPromoPlanReservationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped promo plan reservation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CappedPromoPlanReservation) Label() string {
	return fmt.Sprintf("%v %v", "capped promo plan reservation", c.Code)
}

func (c *CappedPromoPlanReservation) NetValue() float64 {
	return math.Round((c.Weight-float64(c.Revision))*100) / 100
}

func (c *CappedPromoPlanReservation) Copy() *CappedPromoPlanReservation {
	return &CappedPromoPlanReservation{
		Code:     c.Code,
		Title:    c.Title,
		Retries:  c.Retries,
		Maximum:  c.Maximum,
		Revision: c.Revision,
		Reviewer: c.Reviewer,
		Weight:   c.Weight,
		Name:     c.Name,
		Capacity: c.Capacity,
		Status:   c.Status,
	}
}

func (c *CappedPromoPlanReservation) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCappedPromoPlanReservation starts a capped promo plan reservation in status new.
func NewCappedPromoPlanReservation(code string, title string) *CappedPromoPlanReservation {
	return &CappedPromoPlanReservation{
		Code:     code,
		Title:    title,
		Retries:  0,
		Maximum:  0.0,
		Revision: 0,
		Reviewer: "",
		Weight:   0.0,
		Name:     "",
		Capacity: 0,
		Status:   CappedPromoPlanReservationStatusNew,
	}
}

// CappedPromoPlanReservationRule is a rule a capped promo plan reservation must pass. Check returns its
// problems, or none.
type CappedPromoPlanReservationRule interface {
	Check(item *CappedPromoPlanReservation) []string
}

type CappedPromoPlanReservationRequiredCodeRule struct {
	Message string
}

var _ CappedPromoPlanReservationRule = (*CappedPromoPlanReservationRequiredCodeRule)(nil)

func (c *CappedPromoPlanReservationRequiredCodeRule) Check(item *CappedPromoPlanReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPromoPlanReservationWeightRangeRule struct {
	Min float64
	Max float64
}

var _ CappedPromoPlanReservationRule = (*CappedPromoPlanReservationWeightRangeRule)(nil)

func (c *CappedPromoPlanReservationWeightRangeRule) Check(item *CappedPromoPlanReservation) []string {
	value := item.Weight
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, c.Max))
	}
	return problems
}

type CappedPromoPlanReservationRevisionRangeRule struct {
	Min int
	Max int
}

var _ CappedPromoPlanReservationRule = (*CappedPromoPlanReservationRevisionRangeRule)(nil)

func (c *CappedPromoPlanReservationRevisionRangeRule) Check(item *CappedPromoPlanReservation) []string {
	value := item.Revision
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CappedPromoPlanReservationValidator runs every rule of a capped promo plan reservation.
type CappedPromoPlanReservationValidator struct {
	Rules []CappedPromoPlanReservationRule
}

func (c *CappedPromoPlanReservationValidator) Validate(item *CappedPromoPlanReservation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedPromoPlanReservationValidator) RequireValid(item *CappedPromoPlanReservation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPromoPlanReservationValidator) ValidateAll(items []*CappedPromoPlanReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPromoPlanReservationValidator() *CappedPromoPlanReservationValidator {
	return &CappedPromoPlanReservationValidator{
		Rules: []CappedPromoPlanReservationRule{
			&CappedPromoPlanReservationRequiredCodeRule{Message: "capped promo plan reservation needs an entry"},
			&CappedPromoPlanReservationWeightRangeRule{Min: 7.1, Max: 3906.2},
			&CappedPromoPlanReservationRevisionRangeRule{Min: 32, Max: 80},
		},
	}
}

// CappedPromoPlanReservationModifier is one step of the capped promo plan reservation calculation.
type CappedPromoPlanReservationModifier interface {
	Describe() string
	Adjust(item *CappedPromoPlanReservation, value float64) float64
}

type TitleCappedPromoPlanReservationAdjuster struct {
	Factors map[string]float64
}

var _ CappedPromoPlanReservationModifier = (*TitleCappedPromoPlanReservationAdjuster)(nil)

func (tcppra *TitleCappedPromoPlanReservationAdjuster) Describe() string {
	return "by title"
}

func (tcppra *TitleCappedPromoPlanReservationAdjuster) Adjust(item *CappedPromoPlanReservation, value float64) float64 {
	factor, ok := tcppra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CappedPromoPlanReservationRevisionOffsetAdjuster struct {
	Weight float64
}

var _ CappedPromoPlanReservationModifier = (*CappedPromoPlanReservationRevisionOffsetAdjuster)(nil)

func (c *CappedPromoPlanReservationRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", c.Weight)
}

func (c *CappedPromoPlanReservationRevisionOffsetAdjuster) Adjust(item *CappedPromoPlanReservation, value float64) float64 {
	return value + float64(item.Revision)*c.Weight
}

type CapCappedPromoPlanReservationAdjuster struct {
	Cap float64
}

var _ CappedPromoPlanReservationModifier = (*CapCappedPromoPlanReservationAdjuster)(nil)

func (c *CapCappedPromoPlanReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedPromoPlanReservationAdjuster) Adjust(item *CappedPromoPlanReservation, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedCappedPromoPlanReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedPromoPlanReservationModifier = (*FlaggedCappedPromoPlanReservationAdjuster)(nil)

func (f *FlaggedCappedPromoPlanReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedPromoPlanReservationAdjuster) Adjust(item *CappedPromoPlanReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCappedPromoPlanReservationAdjuster struct {
	Step float64
}

var _ CappedPromoPlanReservationModifier = (*RoundingCappedPromoPlanReservationAdjuster)(nil)

func (r *RoundingCappedPromoPlanReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedPromoPlanReservationAdjuster) Adjust(item *CappedPromoPlanReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCappedPromoPlanReservationAdjuster struct {
	Minimum float64
}

var _ CappedPromoPlanReservationModifier = (*MinimumCappedPromoPlanReservationAdjuster)(nil)

func (m *MinimumCappedPromoPlanReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedPromoPlanReservationAdjuster) Adjust(item *CappedPromoPlanReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CappedPromoPlanReservationEngine runs the capped promo plan reservation steps in order and keeps a trace of
// each.
type CappedPromoPlanReservationEngine struct {
	Steps   []CappedPromoPlanReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedPromoPlanReservationEngine) Compute(item *CappedPromoPlanReservation) float64 {
	current := item.NetValue()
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

func (c *CappedPromoPlanReservationEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedPromoPlanReservationEngine) EvaluateAll(items []*CappedPromoPlanReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedPromoPlanReservationEngine(flagsValue *flags.Registry) *CappedPromoPlanReservationEngine {
	return &CappedPromoPlanReservationEngine{
		Steps: []CappedPromoPlanReservationModifier{
			&TitleCappedPromoPlanReservationAdjuster{
				Factors: map[string]float64{"east": 1.29, "online": 1.34, "south": 0.97},
			},
			&CappedPromoPlanReservationRevisionOffsetAdjuster{Weight: 0.81},
			&CapCappedPromoPlanReservationAdjuster{Cap: 4022.0},
			&FlaggedCappedPromoPlanReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-promo-plan-reservation-batched",
				Percent: 5.6,
			},
			&RoundingCappedPromoPlanReservationAdjuster{Step: 0.05},
			&MinimumCappedPromoPlanReservationAdjuster{Minimum: 44.3},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 6035.8,
	}
}

// CappedPromoPlanReservationView how screens and exports show a capped promo plan reservation.
type CappedPromoPlanReservationView struct {
	Code         string
	TitleText    string
	RetriesText  string
	MaximumText  string
	RevisionText string
	Reviewer     string
	WeightText   string
	Name         string
	Capacity     string
	StatusLabel  string
}

func ToCappedPromoPlanReservationView(item *CappedPromoPlanReservation) *CappedPromoPlanReservationView {
	return &CappedPromoPlanReservationView{
		Code:         item.Code,
		TitleText:    item.Title,
		RetriesText:  strconv.Itoa(item.Retries),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		RevisionText: strconv.Itoa(item.Revision),
		Reviewer:     item.Reviewer,
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Name:         item.Name,
		Capacity:     strconv.Itoa(item.Capacity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCappedPromoPlanReservationViews(items []*CappedPromoPlanReservation) []*CappedPromoPlanReservationView {
	views := []*CappedPromoPlanReservationView{}
	for _, item := range items {
		views = append(views, ToCappedPromoPlanReservationView(item))
	}
	return views
}

func SumCappedPromoPlanReservationView(view *CappedPromoPlanReservationView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedRetries) + parsedMaximum + float64(parsedRevision), nil
}

// CappedPromoPlanReservationReport totals of capped promo plan reservations by title.
type CappedPromoPlanReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedPromoPlanReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedPromoPlanReservationReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCappedPromoPlanReservationReport(title string, items []*CappedPromoPlanReservation, clockValue clock.Clock) *CappedPromoPlanReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetValue()
		counts[key] += 1
	}
	return &CappedPromoPlanReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func CappedPromoPlanReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func MergeCappedPromoPlanReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
