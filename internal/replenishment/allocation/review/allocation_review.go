// Package review holds the allocation review records of replenishment's allocation work, and the rules,
// stores, and calculations around them.
package review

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

// AllocationReviewStatus where a allocation review is in its life cycle.
type AllocationReviewStatus string

const (
	AllocationReviewStatusCreated   AllocationReviewStatus = "created"
	AllocationReviewStatusValidated AllocationReviewStatus = "validated"
	AllocationReviewStatusPublished AllocationReviewStatus = "published"
	AllocationReviewStatusRetired   AllocationReviewStatus = "retired"
)

// AllocationReview is the record of a allocation review and its current status.
type AllocationReview struct {
	Code        string
	Title       string
	Description string
	UnitPrice   float64
	Brand       string
	Score       float64
	Notes       string
	Budget      float64
	Source      string
	Priority    int
	Attempts    int
	Status      AllocationReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationReview) IsTerminal() bool {
	switch a.Status {
	case AllocationReviewStatusRetired:
		return true
	}
	return false
}

func (a *AllocationReview) CanMoveTo(next AllocationReviewStatus) bool {
	switch a.Status {
	case AllocationReviewStatusCreated:
		return next == AllocationReviewStatusValidated || next == AllocationReviewStatusRetired
	case AllocationReviewStatusValidated:
		return next == AllocationReviewStatusPublished || next == AllocationReviewStatusRetired
	case AllocationReviewStatusPublished:
		switch next {
		case AllocationReviewStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationReview) MoveTo(next AllocationReviewStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation review %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationReview) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AllocationReview) EffectiveValue() float64 {
	return math.Round((a.UnitPrice-a.Score)*100) / 100
}

func (a *AllocationReview) Copy() *AllocationReview {
	return &AllocationReview{
		Code:        a.Code,
		Title:       a.Title,
		Description: a.Description,
		UnitPrice:   a.UnitPrice,
		Brand:       a.Brand,
		Score:       a.Score,
		Notes:       a.Notes,
		Budget:      a.Budget,
		Source:      a.Source,
		Priority:    a.Priority,
		Attempts:    a.Attempts,
		Status:      a.Status,
	}
}

func (a *AllocationReview) GroupKey() string {
	return text.Normalize(a.Source)
}

// NewAllocationReview starts a allocation review in status created.
func NewAllocationReview(code string, title string) *AllocationReview {
	return &AllocationReview{
		Code:        code,
		Title:       title,
		Description: "",
		UnitPrice:   0.0,
		Brand:       "",
		Score:       0.0,
		Notes:       "",
		Budget:      0.0,
		Source:      "",
		Priority:    0,
		Attempts:    0,
		Status:      AllocationReviewStatusCreated,
	}
}

// AllocationReviewRule is a rule a allocation review must pass. Check returns its problems, or none.
type AllocationReviewRule interface {
	Check(item *AllocationReview) []string
}

type AllocationReviewRequiredTitleRule struct {
	Message string
}

var _ AllocationReviewRule = (*AllocationReviewRequiredTitleRule)(nil)

func (a *AllocationReviewRequiredTitleRule) Check(item *AllocationReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationReviewBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ AllocationReviewRule = (*AllocationReviewBudgetRangeRule)(nil)

func (a *AllocationReviewBudgetRangeRule) Check(item *AllocationReview) []string {
	value := item.Budget
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, a.Max))
	}
	return problems
}

type AllocationReviewDescriptionLengthRule struct {
	MaxLength int
}

var _ AllocationReviewRule = (*AllocationReviewDescriptionLengthRule)(nil)

func (a *AllocationReviewDescriptionLengthRule) Check(item *AllocationReview) []string {
	size := len(item.Description)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AllocationReviewValidator runs every rule of a allocation review.
type AllocationReviewValidator struct {
	Rules []AllocationReviewRule
}

func (a *AllocationReviewValidator) Validate(item *AllocationReview) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationReviewValidator) RequireValid(item *AllocationReview) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationReviewValidator) ValidateAll(items []*AllocationReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationReviewValidator() *AllocationReviewValidator {
	return &AllocationReviewValidator{
		Rules: []AllocationReviewRule{
			&AllocationReviewRequiredTitleRule{Message: "allocation review needs a value"},
			&AllocationReviewBudgetRangeRule{Min: 4.2, Max: 2955.8},
			&AllocationReviewDescriptionLengthRule{MaxLength: 3600},
		},
	}
}

// AllocationReviewFactor is one step of the allocation review calculation.
type AllocationReviewFactor interface {
	Describe() string
	Adjust(item *AllocationReview, value float64) float64
}

type SourceAllocationReviewAdjuster struct {
	Factors map[string]float64
}

var _ AllocationReviewFactor = (*SourceAllocationReviewAdjuster)(nil)

func (s *SourceAllocationReviewAdjuster) Describe() string {
	return "by source"
}

func (s *SourceAllocationReviewAdjuster) Adjust(item *AllocationReview, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingAllocationReviewAdjuster struct {
	Step float64
}

var _ AllocationReviewFactor = (*RoundingAllocationReviewAdjuster)(nil)

func (r *RoundingAllocationReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAllocationReviewAdjuster) Adjust(item *AllocationReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapAllocationReviewAdjuster struct {
	Cap float64
}

var _ AllocationReviewFactor = (*CapAllocationReviewAdjuster)(nil)

func (c *CapAllocationReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAllocationReviewAdjuster) Adjust(item *AllocationReview, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumAllocationReviewAdjuster struct {
	Minimum float64
}

var _ AllocationReviewFactor = (*MinimumAllocationReviewAdjuster)(nil)

func (m *MinimumAllocationReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAllocationReviewAdjuster) Adjust(item *AllocationReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AllocationReviewEngine runs the allocation review steps in order and keeps a trace of each.
type AllocationReviewEngine struct {
	Steps   []AllocationReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AllocationReviewEngine) Run(item *AllocationReview) float64 {
	current := item.EffectiveValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AllocationReviewEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AllocationReviewEngine) EvaluateAll(items []*AllocationReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAllocationReviewEngine() *AllocationReviewEngine {
	return &AllocationReviewEngine{
		Steps: []AllocationReviewFactor{
			&SourceAllocationReviewAdjuster{Factors: map[string]float64{"south": 0.95, "east": 0.85}},
			&RoundingAllocationReviewAdjuster{Step: 0.05},
			&CapAllocationReviewAdjuster{Cap: 32173.0},
			&MinimumAllocationReviewAdjuster{Minimum: 25.6},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 65427.4,
	}
}

// AllocationReviewView how screens and exports show a allocation review.
type AllocationReviewView struct {
	Code        string
	Title       string
	Description string
	UnitPrice   string
	Brand       string
	ScoreText   string
	NotesText   string
	Budget      string
	Source      string
	Priority    string
	Attempts    string
	StatusLabel string
}

func ToAllocationReviewView(item *AllocationReview) *AllocationReviewView {
	return &AllocationReviewView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 120),
		Description: item.Description,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Brand:       item.Brand,
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		NotesText:   item.Notes,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Source:      item.Source,
		Priority:    strconv.Itoa(item.Priority),
		Attempts:    strconv.Itoa(item.Attempts),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationReviewViews(items []*AllocationReview) []*AllocationReviewView {
	views := []*AllocationReviewView{}
	for _, item := range items {
		views = append(views, ToAllocationReviewView(item))
	}
	return views
}

func SumAllocationReviewView(view *AllocationReviewView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedUnitPrice + parsedScore + parsedBudget, nil
}

// AllocationReviewReport totals of allocation reviews by source.
type AllocationReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationReviewReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationReviewReport(title string, items []*AllocationReview, clockValue clock.Clock) *AllocationReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &AllocationReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeAllocationReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAllocationReviewCode puts a allocation review code in its canonical AR- form.
func NormalizeAllocationReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AR-") {
		return clean
	}
	return fmt.Sprintf("AR-%v", strings.ReplaceAll(clean, " ", "-"))
}
