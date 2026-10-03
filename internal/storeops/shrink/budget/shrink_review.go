package budget

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkReviewStatus where a shrink review is in its life cycle.
type ShrinkReviewStatus string

const (
	ShrinkReviewStatusIdle     ShrinkReviewStatus = "idle"
	ShrinkReviewStatusWarming  ShrinkReviewStatus = "warming"
	ShrinkReviewStatusReady    ShrinkReviewStatus = "ready"
	ShrinkReviewStatusDraining ShrinkReviewStatus = "draining"
	ShrinkReviewStatusStopped  ShrinkReviewStatus = "stopped"
)

// ShrinkReview is the record of a shrink review and its current status.
type ShrinkReview struct {
	Code   string
	Name   string
	Rate   float64
	Cost   float64
	Label  string
	Status ShrinkReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkReview) IsTerminal() bool {
	switch s.Status {
	case ShrinkReviewStatusStopped:
		return true
	}
	return false
}

func (s *ShrinkReview) CanMoveTo(next ShrinkReviewStatus) bool {
	switch s.Status {
	case ShrinkReviewStatusIdle:
		switch next {
		case ShrinkReviewStatusWarming, ShrinkReviewStatusStopped:
			return true
		}
		return false
	case ShrinkReviewStatusWarming:
		return next == ShrinkReviewStatusReady
	case ShrinkReviewStatusReady:
		return next == ShrinkReviewStatusDraining
	case ShrinkReviewStatusDraining:
		switch next {
		case ShrinkReviewStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ShrinkReview) MoveTo(next ShrinkReviewStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink review %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShrinkReview) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "shrink review", s.Code)
}

func (s *ShrinkReview) WeightedLoad() float64 {
	return math.Round((s.Cost+s.Rate)*100) / 100
}

func (s *ShrinkReview) Copy() *ShrinkReview {
	return &ShrinkReview{
		Code:   s.Code,
		Name:   s.Name,
		Rate:   s.Rate,
		Cost:   s.Cost,
		Label:  s.Label,
		Status: s.Status,
	}
}

func (s *ShrinkReview) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShrinkReview starts a shrink review in status idle.
func NewShrinkReview(code string, name string) *ShrinkReview {
	return &ShrinkReview{
		Code:   code,
		Name:   name,
		Rate:   0.0,
		Cost:   0.0,
		Label:  "",
		Status: ShrinkReviewStatusIdle,
	}
}

// ShrinkReviewRule is a rule a shrink review must pass. Check returns its problems, or none.
type ShrinkReviewRule interface {
	Check(item *ShrinkReview) []string
}

type ShrinkReviewNameLengthRule struct {
	MaxLength int
}

var _ ShrinkReviewRule = (*ShrinkReviewNameLengthRule)(nil)

func (s *ShrinkReviewNameLengthRule) Check(item *ShrinkReview) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShrinkReviewCostRangeRule struct {
	Min float64
	Max float64
}

var _ ShrinkReviewRule = (*ShrinkReviewCostRangeRule)(nil)

func (s *ShrinkReviewCostRangeRule) Check(item *ShrinkReview) []string {
	value := item.Cost
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, s.Max))
	}
	return problems
}

type ShrinkReviewAllowedNameRule struct {
	Allowed []string
}

var _ ShrinkReviewRule = (*ShrinkReviewAllowedNameRule)(nil)

func (s *ShrinkReviewAllowedNameRule) Check(item *ShrinkReview) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type ShrinkReviewRequiredCodeRule struct {
	Message string
}

var _ ShrinkReviewRule = (*ShrinkReviewRequiredCodeRule)(nil)

func (s *ShrinkReviewRequiredCodeRule) Check(item *ShrinkReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShrinkReviewValidator runs every rule of a shrink review.
type ShrinkReviewValidator struct {
	Rules []ShrinkReviewRule
}

func (s *ShrinkReviewValidator) Validate(item *ShrinkReview) []string {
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

func (s *ShrinkReviewValidator) RequireValid(item *ShrinkReview) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkReviewValidator) ValidateAll(items []*ShrinkReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkReviewValidator() *ShrinkReviewValidator {
	return &ShrinkReviewValidator{
		Rules: []ShrinkReviewRule{
			&ShrinkReviewNameLengthRule{MaxLength: 80},
			&ShrinkReviewCostRangeRule{Min: 7.0, Max: 4295.2},
			&ShrinkReviewAllowedNameRule{Allowed: []string{"primary", "capped"}},
			&ShrinkReviewRequiredCodeRule{Message: "shrink review needs an entry"},
		},
	}
}

// ShrinkReviewView how screens and exports show a shrink review.
type ShrinkReviewView struct {
	Code        string
	Name        string
	Rate        string
	Cost        string
	Label       string
	StatusLabel string
}

func ToShrinkReviewView(item *ShrinkReview) *ShrinkReviewView {
	return &ShrinkReviewView{
		Code:        text.Truncate(item.Code, 120),
		Name:        text.Truncate(item.Name, 80),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Label:       text.Truncate(item.Label, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkReviewViews(items []*ShrinkReview) []*ShrinkReviewView {
	views := []*ShrinkReviewView{}
	for _, item := range items {
		views = append(views, ToShrinkReviewView(item))
	}
	return views
}

func SumShrinkReviewView(view *ShrinkReviewView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedRate + parsedCost, nil
}

func ShrinkReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// ShrinkReviewBudgetFit counts how many amounts fit in a budget of 75874.0, in order.
func ShrinkReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75874.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyShrinkReview names the band a shrink review score falls in.
func ClassifyShrinkReview(score float64) string {
	if score < 5.1 {
		return "critical"
	}
	if score < 93.7 {
		return "watch"
	}
	return "minimal"
}
