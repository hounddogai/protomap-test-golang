package group

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShiftBudgetStatus where a shift budget is in its life cycle.
type ShiftBudgetStatus string

const (
	ShiftBudgetStatusProposed  ShiftBudgetStatus = "proposed"
	ShiftBudgetStatusApproved  ShiftBudgetStatus = "approved"
	ShiftBudgetStatusRejected  ShiftBudgetStatus = "rejected"
	ShiftBudgetStatusWithdrawn ShiftBudgetStatus = "withdrawn"
)

// ShiftBudget is a shift budget. Its code is unique within a tenant.
type ShiftBudget struct {
	Code       string
	Name       string
	StoreID    string
	MarginRate float64
	Sequence   int
	SKU        string
	Attempts   int
	Rate       float64
	FloorValue float64
	Status     ShiftBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShiftBudget) IsTerminal() bool {
	switch s.Status {
	case ShiftBudgetStatusWithdrawn:
		return true
	}
	return false
}

func (s *ShiftBudget) CanMoveTo(next ShiftBudgetStatus) bool {
	switch s.Status {
	case ShiftBudgetStatusProposed:
		return next == ShiftBudgetStatusRejected
	case ShiftBudgetStatusApproved:
		switch next {
		case ShiftBudgetStatusRejected, ShiftBudgetStatusWithdrawn:
			return true
		}
		return false
	case ShiftBudgetStatusRejected:
		return next == ShiftBudgetStatusWithdrawn
	}
	return false
}

func (s *ShiftBudget) MoveTo(next ShiftBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shift budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ShiftBudget) Label() string {
	return fmt.Sprintf("%v %v", "shift budget", s.Code)
}

func (s *ShiftBudget) AdjustedVolume() float64 {
	return math.Round((s.MarginRate-float64(s.Attempts))*100) / 100
}

func (s *ShiftBudget) Copy() *ShiftBudget {
	return &ShiftBudget{
		Code:       s.Code,
		Name:       s.Name,
		StoreID:    s.StoreID,
		MarginRate: s.MarginRate,
		Sequence:   s.Sequence,
		SKU:        s.SKU,
		Attempts:   s.Attempts,
		Rate:       s.Rate,
		FloorValue: s.FloorValue,
		Status:     s.Status,
	}
}

func (s *ShiftBudget) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewShiftBudget starts a shift budget in status proposed.
func NewShiftBudget(code string, name string) *ShiftBudget {
	return &ShiftBudget{
		Code:       code,
		Name:       name,
		StoreID:    "",
		MarginRate: 0.0,
		Sequence:   0,
		SKU:        "",
		Attempts:   0,
		Rate:       0.0,
		FloorValue: 0.0,
		Status:     ShiftBudgetStatusProposed,
	}
}

// ShiftBudgetRule is a rule a shift budget must pass. Check returns its problems, or none.
type ShiftBudgetRule interface {
	Check(item *ShiftBudget) []string
}

type ShiftBudgetNameLengthRule struct {
	MaxLength int
}

var _ ShiftBudgetRule = (*ShiftBudgetNameLengthRule)(nil)

func (s *ShiftBudgetNameLengthRule) Check(item *ShiftBudget) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftBudgetCodeLengthRule struct {
	MaxLength int
}

var _ ShiftBudgetRule = (*ShiftBudgetCodeLengthRule)(nil)

func (s *ShiftBudgetCodeLengthRule) Check(item *ShiftBudget) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShiftBudgetAllowedNameRule struct {
	Allowed []string
}

var _ ShiftBudgetRule = (*ShiftBudgetAllowedNameRule)(nil)

func (s *ShiftBudgetAllowedNameRule) Check(item *ShiftBudget) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is too long", item.Name)}
	}
	return []string{}
}

type ShiftBudgetMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ShiftBudgetRule = (*ShiftBudgetMarginRateRangeRule)(nil)

func (s *ShiftBudgetMarginRateRangeRule) Check(item *ShiftBudget) []string {
	value := item.MarginRate
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ShiftBudgetSequenceRangeRule struct {
	Min int
	Max int
}

var _ ShiftBudgetRule = (*ShiftBudgetSequenceRangeRule)(nil)

func (s *ShiftBudgetSequenceRangeRule) Check(item *ShiftBudget) []string {
	value := item.Sequence
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, s.Max))
	}
	return problems
}

type ShiftBudgetAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ShiftBudgetRule = (*ShiftBudgetAttemptsRangeRule)(nil)

func (s *ShiftBudgetAttemptsRangeRule) Check(item *ShiftBudget) []string {
	value := item.Attempts
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, s.Max))
	}
	return problems
}

// ShiftBudgetValidator runs every rule of a shift budget.
type ShiftBudgetValidator struct {
	Rules []ShiftBudgetRule
}

func (s *ShiftBudgetValidator) Validate(item *ShiftBudget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ShiftBudgetValidator) RequireValid(item *ShiftBudget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShiftBudgetValidator) ValidateAll(items []*ShiftBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShiftBudgetValidator() *ShiftBudgetValidator {
	return &ShiftBudgetValidator{
		Rules: []ShiftBudgetRule{
			&ShiftBudgetNameLengthRule{MaxLength: 3600},
			&ShiftBudgetCodeLengthRule{MaxLength: 86400},
			&ShiftBudgetAllowedNameRule{Allowed: []string{"tiered", "manual"}},
			&ShiftBudgetMarginRateRangeRule{Min: 2.9, Max: 4023.0},
			&ShiftBudgetSequenceRangeRule{Min: 255, Max: 1000},
			&ShiftBudgetAttemptsRangeRule{Min: 32, Max: 3600},
		},
	}
}

// ShiftBudgetView how screens and exports show a shift budget.
type ShiftBudgetView struct {
	Code           string
	Name           string
	StoreID        string
	MarginRateText string
	SequenceText   string
	SKUText        string
	Attempts       string
	Rate           string
	FloorValueText string
	StatusLabel    string
}

func ToShiftBudgetView(item *ShiftBudget) *ShiftBudgetView {
	return &ShiftBudgetView{
		Code:           item.Code,
		Name:           item.Name,
		StoreID:        text.Truncate(item.StoreID, 120),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		SequenceText:   strconv.Itoa(item.Sequence),
		SKUText:        item.SKU,
		Attempts:       strconv.Itoa(item.Attempts),
		Rate:           strconv.FormatFloat(item.Rate, 'f', 2, 64),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToShiftBudgetViews(items []*ShiftBudget) []*ShiftBudgetView {
	views := []*ShiftBudgetView{}
	for _, item := range items {
		views = append(views, ToShiftBudgetView(item))
	}
	return views
}

func SumShiftBudgetView(view *ShiftBudgetView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedMarginRate + float64(parsedSequence) + float64(parsedAttempts), nil
}

func MergeShiftBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ShiftBudgetBudgetFit counts how many amounts fit in a budget of 56048.0, in order.
func ShiftBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 56048.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
