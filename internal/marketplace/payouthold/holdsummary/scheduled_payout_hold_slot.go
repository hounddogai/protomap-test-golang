package holdsummary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledPayoutHoldSlotStatus where a scheduled payout hold slot is in its life cycle.
type ScheduledPayoutHoldSlotStatus string

const (
	ScheduledPayoutHoldSlotStatusIdle     ScheduledPayoutHoldSlotStatus = "idle"
	ScheduledPayoutHoldSlotStatusWarming  ScheduledPayoutHoldSlotStatus = "warming"
	ScheduledPayoutHoldSlotStatusReady    ScheduledPayoutHoldSlotStatus = "ready"
	ScheduledPayoutHoldSlotStatusDraining ScheduledPayoutHoldSlotStatus = "draining"
	ScheduledPayoutHoldSlotStatusStopped  ScheduledPayoutHoldSlotStatus = "stopped"
)

// ScheduledPayoutHoldSlot is a scheduled payout hold slot. Its code is unique within a tenant.
type ScheduledPayoutHoldSlot struct {
	Code      string
	Name      string
	BatchSize int
	Approved  bool
	Minimum   float64
	Source    string
	Visible   bool
	Score     float64
	Amount    float64
	Title     string
	Threshold float64
	Status    ScheduledPayoutHoldSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledPayoutHoldSlot) IsTerminal() bool {
	switch s.Status {
	case ScheduledPayoutHoldSlotStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledPayoutHoldSlot) CanMoveTo(next ScheduledPayoutHoldSlotStatus) bool {
	switch s.Status {
	case ScheduledPayoutHoldSlotStatusIdle:
		switch next {
		case ScheduledPayoutHoldSlotStatusStopped:
			return true
		}
		return false
	case ScheduledPayoutHoldSlotStatusWarming:
		switch next {
		case ScheduledPayoutHoldSlotStatusDraining:
			return true
		}
		return false
	case ScheduledPayoutHoldSlotStatusReady:
		return next == ScheduledPayoutHoldSlotStatusDraining
	case ScheduledPayoutHoldSlotStatusDraining:
		return next == ScheduledPayoutHoldSlotStatusStopped
	}
	return false
}

func (s *ScheduledPayoutHoldSlot) MoveTo(next ScheduledPayoutHoldSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled payout hold slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledPayoutHoldSlot) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScheduledPayoutHoldSlot) WeightedVolume() float64 {
	return math.Round((s.Score+s.Threshold)*100) / 100
}

func (s *ScheduledPayoutHoldSlot) Copy() *ScheduledPayoutHoldSlot {
	return &ScheduledPayoutHoldSlot{
		Code:      s.Code,
		Name:      s.Name,
		BatchSize: s.BatchSize,
		Approved:  s.Approved,
		Minimum:   s.Minimum,
		Source:    s.Source,
		Visible:   s.Visible,
		Score:     s.Score,
		Amount:    s.Amount,
		Title:     s.Title,
		Threshold: s.Threshold,
		Status:    s.Status,
	}
}

func (s *ScheduledPayoutHoldSlot) GroupKey() string {
	return text.Normalize(s.Source)
}

// NewScheduledPayoutHoldSlot starts a scheduled payout hold slot in status idle.
func NewScheduledPayoutHoldSlot(code string, name string) *ScheduledPayoutHoldSlot {
	return &ScheduledPayoutHoldSlot{
		Code:      code,
		Name:      name,
		BatchSize: 0,
		Approved:  false,
		Minimum:   0.0,
		Source:    "",
		Visible:   false,
		Score:     0.0,
		Amount:    0.0,
		Title:     "",
		Threshold: 0.0,
		Status:    ScheduledPayoutHoldSlotStatusIdle,
	}
}

// ScheduledPayoutHoldSlotRule is a rule a scheduled payout hold slot must pass. Check returns its problems,
// or none.
type ScheduledPayoutHoldSlotRule interface {
	Check(item *ScheduledPayoutHoldSlot) []string
}

type ScheduledPayoutHoldSlotRequiredTitleRule struct {
	Message string
}

var _ ScheduledPayoutHoldSlotRule = (*ScheduledPayoutHoldSlotRequiredTitleRule)(nil)

func (s *ScheduledPayoutHoldSlotRequiredTitleRule) Check(item *ScheduledPayoutHoldSlot) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPayoutHoldSlotCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledPayoutHoldSlotRule = (*ScheduledPayoutHoldSlotCodeLengthRule)(nil)

func (s *ScheduledPayoutHoldSlotCodeLengthRule) Check(item *ScheduledPayoutHoldSlot) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledPayoutHoldSlotRequiredSourceRule struct {
	Message string
}

var _ ScheduledPayoutHoldSlotRule = (*ScheduledPayoutHoldSlotRequiredSourceRule)(nil)

func (s *ScheduledPayoutHoldSlotRequiredSourceRule) Check(item *ScheduledPayoutHoldSlot) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledPayoutHoldSlotBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ ScheduledPayoutHoldSlotRule = (*ScheduledPayoutHoldSlotBatchSizeRangeRule)(nil)

func (s *ScheduledPayoutHoldSlotBatchSizeRangeRule) Check(item *ScheduledPayoutHoldSlot) []string {
	value := item.BatchSize
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, s.Max))
	}
	return problems
}

type ScheduledPayoutHoldSlotAmountRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledPayoutHoldSlotRule = (*ScheduledPayoutHoldSlotAmountRangeRule)(nil)

func (s *ScheduledPayoutHoldSlotAmountRangeRule) Check(item *ScheduledPayoutHoldSlot) []string {
	value := item.Amount
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledPayoutHoldSlotSourceLengthRule struct {
	MaxLength int
}

var _ ScheduledPayoutHoldSlotRule = (*ScheduledPayoutHoldSlotSourceLengthRule)(nil)

func (s *ScheduledPayoutHoldSlotSourceLengthRule) Check(item *ScheduledPayoutHoldSlot) []string {
	size := len(item.Source)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledPayoutHoldSlotValidator runs every rule of a scheduled payout hold slot.
type ScheduledPayoutHoldSlotValidator struct {
	Rules []ScheduledPayoutHoldSlotRule
}

func (s *ScheduledPayoutHoldSlotValidator) Validate(item *ScheduledPayoutHoldSlot) []string {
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

func (s *ScheduledPayoutHoldSlotValidator) RequireValid(item *ScheduledPayoutHoldSlot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledPayoutHoldSlotValidator) ValidateAll(items []*ScheduledPayoutHoldSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledPayoutHoldSlotValidator() *ScheduledPayoutHoldSlotValidator {
	return &ScheduledPayoutHoldSlotValidator{
		Rules: []ScheduledPayoutHoldSlotRule{
			&ScheduledPayoutHoldSlotRequiredTitleRule{Message: "scheduled payout hold slot needs an entry"},
			&ScheduledPayoutHoldSlotCodeLengthRule{MaxLength: 16},
			&ScheduledPayoutHoldSlotRequiredSourceRule{Message: "scheduled payout hold slot needs a value"},
			&ScheduledPayoutHoldSlotBatchSizeRangeRule{Min: 1000, Max: 3600},
			&ScheduledPayoutHoldSlotAmountRangeRule{Min: 1.4, Max: 4275.8},
			&ScheduledPayoutHoldSlotSourceLengthRule{MaxLength: 120},
		},
	}
}

// ScheduledPayoutHoldSlotView how screens and exports show a scheduled payout hold slot.
type ScheduledPayoutHoldSlotView struct {
	Code          string
	NameText      string
	BatchSizeText string
	Approved      string
	Minimum       string
	Source        string
	Visible       string
	Score         string
	AmountText    string
	Title         string
	Threshold     string
	StatusLabel   string
}

func ToScheduledPayoutHoldSlotView(item *ScheduledPayoutHoldSlot) *ScheduledPayoutHoldSlotView {
	return &ScheduledPayoutHoldSlotView{
		Code:          item.Code,
		NameText:      item.Name,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		Approved:      fmt.Sprintf("%v", item.Approved),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Source:        text.Truncate(item.Source, 80),
		Visible:       fmt.Sprintf("%v", item.Visible),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		AmountText:    strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Title:         item.Title,
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledPayoutHoldSlotViews(items []*ScheduledPayoutHoldSlot) []*ScheduledPayoutHoldSlotView {
	views := []*ScheduledPayoutHoldSlotView{}
	for _, item := range items {
		views = append(views, ToScheduledPayoutHoldSlotView(item))
	}
	return views
}

func SumScheduledPayoutHoldSlotView(view *ScheduledPayoutHoldSlotView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedBatchSize) + parsedMinimum + parsedScore, nil
}

// ScheduledPayoutHoldSlotBudgetFit counts how many amounts fit in a budget of 1843.0, in order.
func ScheduledPayoutHoldSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1843.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeScheduledPayoutHoldSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
