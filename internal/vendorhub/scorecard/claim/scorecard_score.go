package claim

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardScoreStatus where a scorecard score is in its life cycle.
type ScorecardScoreStatus string

const (
	ScorecardScoreStatusIdle     ScorecardScoreStatus = "idle"
	ScorecardScoreStatusWarming  ScorecardScoreStatus = "warming"
	ScorecardScoreStatusReady    ScorecardScoreStatus = "ready"
	ScorecardScoreStatusDraining ScorecardScoreStatus = "draining"
	ScorecardScoreStatusStopped  ScorecardScoreStatus = "stopped"
)

// ScorecardScore is one scorecard score, with what the planners need to act on it.
type ScorecardScore struct {
	Code     string
	Name     string
	Category string
	Minimum  float64
	Quantity int
	Status   ScorecardScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardScore) IsTerminal() bool {
	switch s.Status {
	case ScorecardScoreStatusStopped:
		return true
	}
	return false
}

func (s *ScorecardScore) CanMoveTo(next ScorecardScoreStatus) bool {
	switch s.Status {
	case ScorecardScoreStatusIdle:
		switch next {
		case ScorecardScoreStatusReady:
			return true
		}
		return false
	case ScorecardScoreStatusWarming:
		return next == ScorecardScoreStatusReady || next == ScorecardScoreStatusDraining
	case ScorecardScoreStatusReady:
		switch next {
		case ScorecardScoreStatusStopped:
			return true
		}
		return false
	case ScorecardScoreStatusDraining:
		return next == ScorecardScoreStatusStopped
	}
	return false
}

func (s *ScorecardScore) MoveTo(next ScorecardScoreStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard score %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardScore) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScorecardScore) WeightedLoad() float64 {
	return math.Round(s.Minimum*float64(s.Quantity)*100) / 100
}

func (s *ScorecardScore) Copy() *ScorecardScore {
	return &ScorecardScore{
		Code:     s.Code,
		Name:     s.Name,
		Category: s.Category,
		Minimum:  s.Minimum,
		Quantity: s.Quantity,
		Status:   s.Status,
	}
}

func (s *ScorecardScore) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScorecardScore starts a scorecard score in status idle.
func NewScorecardScore(code string, name string) *ScorecardScore {
	return &ScorecardScore{
		Code:     code,
		Name:     name,
		Category: "",
		Minimum:  0.0,
		Quantity: 0,
		Status:   ScorecardScoreStatusIdle,
	}
}

// ScorecardScoreRule is a rule a scorecard score must pass. Check returns its problems, or none.
type ScorecardScoreRule interface {
	Check(item *ScorecardScore) []string
}

type ScorecardScoreQuantityRangeRule struct {
	Min int
	Max int
}

var _ ScorecardScoreRule = (*ScorecardScoreQuantityRangeRule)(nil)

func (s *ScorecardScoreQuantityRangeRule) Check(item *ScorecardScore) []string {
	value := item.Quantity
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScorecardScoreRequiredCategoryRule struct {
	Message string
}

var _ ScorecardScoreRule = (*ScorecardScoreRequiredCategoryRule)(nil)

func (s *ScorecardScoreRequiredCategoryRule) Check(item *ScorecardScore) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardScoreAllowedCodeRule struct {
	Allowed []string
}

var _ ScorecardScoreRule = (*ScorecardScoreAllowedCodeRule)(nil)

func (s *ScorecardScoreAllowedCodeRule) Check(item *ScorecardScore) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type ScorecardScoreRequiredNameRule struct {
	Message string
}

var _ ScorecardScoreRule = (*ScorecardScoreRequiredNameRule)(nil)

func (s *ScorecardScoreRequiredNameRule) Check(item *ScorecardScore) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScorecardScoreCategoryLengthRule struct {
	MaxLength int
}

var _ ScorecardScoreRule = (*ScorecardScoreCategoryLengthRule)(nil)

func (s *ScorecardScoreCategoryLengthRule) Check(item *ScorecardScore) []string {
	size := len(item.Category)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardScoreNameLengthRule struct {
	MaxLength int
}

var _ ScorecardScoreRule = (*ScorecardScoreNameLengthRule)(nil)

func (s *ScorecardScoreNameLengthRule) Check(item *ScorecardScore) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScorecardScoreValidator runs every rule of a scorecard score.
type ScorecardScoreValidator struct {
	Rules []ScorecardScoreRule
}

func (s *ScorecardScoreValidator) Validate(item *ScorecardScore) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScorecardScoreValidator) RequireValid(item *ScorecardScore) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardScoreValidator) ValidateAll(items []*ScorecardScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardScoreValidator() *ScorecardScoreValidator {
	return &ScorecardScoreValidator{
		Rules: []ScorecardScoreRule{
			&ScorecardScoreQuantityRangeRule{Min: 3600, Max: 86400},
			&ScorecardScoreRequiredCategoryRule{Message: "scorecard score needs a value"},
			&ScorecardScoreAllowedCodeRule{Allowed: []string{}},
			&ScorecardScoreRequiredNameRule{Message: "scorecard score needs an entry"},
			&ScorecardScoreCategoryLengthRule{MaxLength: 1000},
			&ScorecardScoreNameLengthRule{MaxLength: 1000},
		},
	}
}

// ScorecardScoreFactor is one step of the scorecard score calculation.
type ScorecardScoreFactor interface {
	Describe() string
	Adjust(item *ScorecardScore, value float64) float64
}

type TieredScorecardScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardScoreFactor = (*TieredScorecardScoreAdjuster)(nil)

func (tssa *TieredScorecardScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssa.Bounds))
}

func (tssa *TieredScorecardScoreAdjuster) Adjust(item *ScorecardScore, value float64) float64 {
	for index := range len(tssa.Bounds) {
		if value <= tssa.Bounds[index] && index < len(tssa.Rates) {
			return value * tssa.Rates[index]
		}
	}
	return value
}

type CategoryScorecardScoreAdjuster struct {
	Factors map[string]float64
}

var _ ScorecardScoreFactor = (*CategoryScorecardScoreAdjuster)(nil)

func (c *CategoryScorecardScoreAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryScorecardScoreAdjuster) Adjust(item *ScorecardScore, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumScorecardScoreAdjuster struct {
	Minimum float64
}

var _ ScorecardScoreFactor = (*MinimumScorecardScoreAdjuster)(nil)

func (m *MinimumScorecardScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardScoreAdjuster) Adjust(item *ScorecardScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScorecardScoreEngine runs the scorecard score steps in order and keeps a trace of each.
type ScorecardScoreEngine struct {
	Steps   []ScorecardScoreFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardScoreEngine) Run(item *ScorecardScore) float64 {
	current := item.WeightedLoad()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScorecardScoreEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardScoreEngine) EvaluateAll(items []*ScorecardScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScorecardScoreEngine() *ScorecardScoreEngine {
	return &ScorecardScoreEngine{
		Steps: []ScorecardScoreFactor{
			&TieredScorecardScoreAdjuster{
				Bounds: []float64{1605.0, 5899.0, 7174.0},
				Rates:  []float64{1.04, 0.88, 0.85},
			},
			&CategoryScorecardScoreAdjuster{
				Factors: map[string]float64{"north": 1.21, "south": 0.95, "online": 0.82},
			},
			&MinimumScorecardScoreAdjuster{Minimum: 12.9},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 56527.6,
	}
}

// ScorecardScoreView how screens and exports show a scorecard score.
type ScorecardScoreView struct {
	Code         string
	NameText     string
	Category     string
	MinimumText  string
	QuantityText string
	StatusLabel  string
}

func ToScorecardScoreView(item *ScorecardScore) *ScorecardScoreView {
	return &ScorecardScoreView{
		Code:         item.Code,
		NameText:     item.Name,
		Category:     item.Category,
		MinimumText:  strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		QuantityText: strconv.Itoa(item.Quantity),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardScoreViews(items []*ScorecardScore) []*ScorecardScoreView {
	views := []*ScorecardScoreView{}
	for _, item := range items {
		views = append(views, ToScorecardScoreView(item))
	}
	return views
}

func SumScorecardScoreView(view *ScorecardScoreView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedMinimum + float64(parsedQuantity), nil
}

// ProbeScorecardScore runs the default retry policy against a probe that succeeds late.
func ProbeScorecardScore() int {
	policy := retry.DefaultPolicy("scorecard-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScorecardScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// NormalizeScorecardScoreCode puts a scorecard score code in its canonical SS- form.
func NormalizeScorecardScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SS-") {
		return clean
	}
	return fmt.Sprintf("SS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScorecardScoreWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
