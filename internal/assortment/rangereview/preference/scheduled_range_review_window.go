package preference

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledRangeReviewWindowStatus where a scheduled range review window is in its life cycle.
type ScheduledRangeReviewWindowStatus string

const (
	ScheduledRangeReviewWindowStatusOpen     ScheduledRangeReviewWindowStatus = "open"
	ScheduledRangeReviewWindowStatusInReview ScheduledRangeReviewWindowStatus = "in_review"
	ScheduledRangeReviewWindowStatusResolved ScheduledRangeReviewWindowStatus = "resolved"
	ScheduledRangeReviewWindowStatusReopened ScheduledRangeReviewWindowStatus = "reopened"
	ScheduledRangeReviewWindowStatusArchived ScheduledRangeReviewWindowStatus = "archived"
)

// ScheduledRangeReviewWindow is the record of a scheduled range review window and its current status.
type ScheduledRangeReviewWindow struct {
	Code       string
	Name       string
	Category   string
	WindowDays int
	PackSize   int
	Label      string
	CreatedAt  int
	Attempts   int
	Attributes map[string]string
	Country    string
	Status     ScheduledRangeReviewWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledRangeReviewWindow) IsTerminal() bool {
	switch s.Status {
	case ScheduledRangeReviewWindowStatusArchived:
		return true
	}
	return false
}

func (s *ScheduledRangeReviewWindow) CanMoveTo(next ScheduledRangeReviewWindowStatus) bool {
	switch s.Status {
	case ScheduledRangeReviewWindowStatusOpen:
		return next == ScheduledRangeReviewWindowStatusReopened || next == ScheduledRangeReviewWindowStatusArchived
	case ScheduledRangeReviewWindowStatusInReview:
		return next == ScheduledRangeReviewWindowStatusResolved || next == ScheduledRangeReviewWindowStatusReopened
	case ScheduledRangeReviewWindowStatusResolved:
		switch next {
		case ScheduledRangeReviewWindowStatusReopened, ScheduledRangeReviewWindowStatusArchived:
			return true
		}
		return false
	case ScheduledRangeReviewWindowStatusReopened:
		switch next {
		case ScheduledRangeReviewWindowStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledRangeReviewWindow) MoveTo(next ScheduledRangeReviewWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled range review window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledRangeReviewWindow) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ScheduledRangeReviewWindow) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *ScheduledRangeReviewWindow) AdjustedVolume() float64 {
	return math.Round(float64(s.PackSize)*float64(s.WindowDays)*100) / 100
}

func (s *ScheduledRangeReviewWindow) Copy() *ScheduledRangeReviewWindow {
	return &ScheduledRangeReviewWindow{
		Code:       s.Code,
		Name:       s.Name,
		Category:   s.Category,
		WindowDays: s.WindowDays,
		PackSize:   s.PackSize,
		Label:      s.Label,
		CreatedAt:  s.CreatedAt,
		Attempts:   s.Attempts,
		Attributes: s.Attributes,
		Country:    s.Country,
		Status:     s.Status,
	}
}

func (s *ScheduledRangeReviewWindow) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScheduledRangeReviewWindow starts a scheduled range review window in status open.
func NewScheduledRangeReviewWindow(code string, name string) *ScheduledRangeReviewWindow {
	return &ScheduledRangeReviewWindow{
		Code:       code,
		Name:       name,
		Category:   "",
		WindowDays: 0,
		PackSize:   0,
		Label:      "",
		CreatedAt:  0,
		Attempts:   0,
		Attributes: map[string]string{},
		Country:    "",
		Status:     ScheduledRangeReviewWindowStatusOpen,
	}
}

// ScheduledRangeReviewWindowRule is a rule a scheduled range review window must pass. Check returns its
// problems, or none.
type ScheduledRangeReviewWindowRule interface {
	Check(item *ScheduledRangeReviewWindow) []string
}

type ScheduledRangeReviewWindowRequiredCategoryRule struct {
	Message string
}

var _ ScheduledRangeReviewWindowRule = (*ScheduledRangeReviewWindowRequiredCategoryRule)(nil)

func (s *ScheduledRangeReviewWindowRequiredCategoryRule) Check(item *ScheduledRangeReviewWindow) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledRangeReviewWindowRequiredCodeRule struct {
	Message string
}

var _ ScheduledRangeReviewWindowRule = (*ScheduledRangeReviewWindowRequiredCodeRule)(nil)

func (s *ScheduledRangeReviewWindowRequiredCodeRule) Check(item *ScheduledRangeReviewWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledRangeReviewWindowNameLengthRule struct {
	MaxLength int
}

var _ ScheduledRangeReviewWindowRule = (*ScheduledRangeReviewWindowNameLengthRule)(nil)

func (s *ScheduledRangeReviewWindowNameLengthRule) Check(item *ScheduledRangeReviewWindow) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// ScheduledRangeReviewWindowValidator runs every rule of a scheduled range review window.
type ScheduledRangeReviewWindowValidator struct {
	Rules []ScheduledRangeReviewWindowRule
}

func (s *ScheduledRangeReviewWindowValidator) Validate(item *ScheduledRangeReviewWindow) []string {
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

func (s *ScheduledRangeReviewWindowValidator) RequireValid(item *ScheduledRangeReviewWindow) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledRangeReviewWindowValidator) ValidateAll(items []*ScheduledRangeReviewWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledRangeReviewWindowValidator() *ScheduledRangeReviewWindowValidator {
	return &ScheduledRangeReviewWindowValidator{
		Rules: []ScheduledRangeReviewWindowRule{
			&ScheduledRangeReviewWindowRequiredCategoryRule{
				Message: "scheduled range review window needs a value",
			},
			&ScheduledRangeReviewWindowRequiredCodeRule{Message: "scheduled range review window needs a value"},
			&ScheduledRangeReviewWindowNameLengthRule{MaxLength: 1000},
		},
	}
}

// ScheduledRangeReviewWindowModifier is one step of the scheduled range review window calculation.
type ScheduledRangeReviewWindowModifier interface {
	Describe() string
	Adjust(item *ScheduledRangeReviewWindow, value float64) float64
}

type CapScheduledRangeReviewWindowAdjuster struct {
	Cap float64
}

var _ ScheduledRangeReviewWindowModifier = (*CapScheduledRangeReviewWindowAdjuster)(nil)

func (c *CapScheduledRangeReviewWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledRangeReviewWindowAdjuster) Adjust(item *ScheduledRangeReviewWindow, value float64) float64 {
	return min(value, c.Cap)
}

type TieredScheduledRangeReviewWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledRangeReviewWindowModifier = (*TieredScheduledRangeReviewWindowAdjuster)(nil)

func (tsrrwa *TieredScheduledRangeReviewWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsrrwa.Bounds))
}

func (tsrrwa *TieredScheduledRangeReviewWindowAdjuster) Adjust(item *ScheduledRangeReviewWindow, value float64) float64 {
	for index := range len(tsrrwa.Bounds) {
		if value <= tsrrwa.Bounds[index] && index < len(tsrrwa.Rates) {
			return value * tsrrwa.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledRangeReviewWindowAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledRangeReviewWindowModifier = (*FlaggedScheduledRangeReviewWindowAdjuster)(nil)

func (f *FlaggedScheduledRangeReviewWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledRangeReviewWindowAdjuster) Adjust(item *ScheduledRangeReviewWindow, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScheduledRangeReviewWindowEngine runs the scheduled range review window steps in order and keeps a trace of
// each.
type ScheduledRangeReviewWindowEngine struct {
	Steps   []ScheduledRangeReviewWindowModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledRangeReviewWindowEngine) Run(item *ScheduledRangeReviewWindow) float64 {
	current := item.AdjustedVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledRangeReviewWindowEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledRangeReviewWindowEngine) EvaluateAll(items []*ScheduledRangeReviewWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledRangeReviewWindowEngine(flagsValue *flags.Registry) *ScheduledRangeReviewWindowEngine {
	return &ScheduledRangeReviewWindowEngine{
		Steps: []ScheduledRangeReviewWindowModifier{
			&CapScheduledRangeReviewWindowAdjuster{Cap: 18705.0},
			&TieredScheduledRangeReviewWindowAdjuster{
				Bounds: []float64{8770.0, 9140.0},
				Rates:  []float64{0.8, 1.14},
			},
			&FlaggedScheduledRangeReviewWindowAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-range-review-window-lenient",
				Percent: -3.9,
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 16906.1,
	}
}

// ScheduledRangeReviewWindowBudgetFit counts how many amounts fit in a budget of 81668.0, in order.
func ScheduledRangeReviewWindowBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81668.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyScheduledRangeReviewWindow names the band a scheduled range review window score falls in.
func ClassifyScheduledRangeReviewWindow(score float64) string {
	if score < 6.3 {
		return "high"
	}
	if score < 53.0 {
		return "ok"
	}
	if score < 72.1 {
		return "medium"
	}
	return "critical"
}

func ScheduledRangeReviewWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.18
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ScheduledRangeReviewWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
