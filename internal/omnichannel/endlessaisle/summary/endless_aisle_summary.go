// Package summary holds the endless aisle summary records of omnichannel's endless aisle work, and the rules,
// stores, and calculations around them.
package summary

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleSummaryStatus where a endless aisle summary is in its life cycle.
type EndlessAisleSummaryStatus string

const (
	EndlessAisleSummaryStatusNew     EndlessAisleSummaryStatus = "new"
	EndlessAisleSummaryStatusQueued  EndlessAisleSummaryStatus = "queued"
	EndlessAisleSummaryStatusRunning EndlessAisleSummaryStatus = "running"
	EndlessAisleSummaryStatusDone    EndlessAisleSummaryStatus = "done"
	EndlessAisleSummaryStatusFailed  EndlessAisleSummaryStatus = "failed"
)

// EndlessAisleSummary is the record of a endless aisle summary and its current status.
type EndlessAisleSummary struct {
	Code       string
	Title      string
	Attributes map[string]string
	Capacity   int
	PromoCode  string
	Source     string
	EndsAt     int
	Status     EndlessAisleSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleSummary) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleSummaryStatusFailed:
		return true
	}
	return false
}

func (e *EndlessAisleSummary) CanMoveTo(next EndlessAisleSummaryStatus) bool {
	switch e.Status {
	case EndlessAisleSummaryStatusNew:
		switch next {
		case EndlessAisleSummaryStatusRunning:
			return true
		}
		return false
	case EndlessAisleSummaryStatusQueued:
		switch next {
		case EndlessAisleSummaryStatusDone:
			return true
		}
		return false
	case EndlessAisleSummaryStatusRunning:
		switch next {
		case EndlessAisleSummaryStatusDone, EndlessAisleSummaryStatusFailed:
			return true
		}
		return false
	case EndlessAisleSummaryStatusDone:
		switch next {
		case EndlessAisleSummaryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleSummary) MoveTo(next EndlessAisleSummaryStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle summary %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.EndsAt = int(time.Now().Unix())
	return nil
}

func (e *EndlessAisleSummary) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Title)
}

func (e *EndlessAisleSummary) Attribute(key string, fallback string) string {
	found, ok := e.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (e *EndlessAisleSummary) AdjustedExposure() float64 {
	return math.Round((float64(e.Capacity)-float64(e.EndsAt))*100) / 100
}

func (e *EndlessAisleSummary) Copy() *EndlessAisleSummary {
	return &EndlessAisleSummary{
		Code:       e.Code,
		Title:      e.Title,
		Attributes: e.Attributes,
		Capacity:   e.Capacity,
		PromoCode:  e.PromoCode,
		Source:     e.Source,
		EndsAt:     e.EndsAt,
		Status:     e.Status,
	}
}

func (e *EndlessAisleSummary) GroupKey() string {
	return text.Normalize(e.Source)
}

// NewEndlessAisleSummary starts a endless aisle summary in status new.
func NewEndlessAisleSummary(code string, title string) *EndlessAisleSummary {
	return &EndlessAisleSummary{
		Code:       code,
		Title:      title,
		Attributes: map[string]string{},
		Capacity:   0,
		PromoCode:  "",
		Source:     "",
		EndsAt:     0,
		Status:     EndlessAisleSummaryStatusNew,
	}
}

// EndlessAisleSummaryRule is a rule a endless aisle summary must pass. Check returns its problems, or none.
type EndlessAisleSummaryRule interface {
	Check(item *EndlessAisleSummary) []string
}

type EndlessAisleSummaryEndsAtRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleSummaryRule = (*EndlessAisleSummaryEndsAtRangeRule)(nil)

func (e *EndlessAisleSummaryEndsAtRangeRule) Check(item *EndlessAisleSummary) []string {
	value := item.EndsAt
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleSummaryPromoCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleSummaryRule = (*EndlessAisleSummaryPromoCodeLengthRule)(nil)

func (e *EndlessAisleSummaryPromoCodeLengthRule) Check(item *EndlessAisleSummary) []string {
	size := len(item.PromoCode)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleSummaryRequiredTitleRule struct {
	Message string
}

var _ EndlessAisleSummaryRule = (*EndlessAisleSummaryRequiredTitleRule)(nil)

func (e *EndlessAisleSummaryRequiredTitleRule) Check(item *EndlessAisleSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleSummaryRequiredPromoCodeRule struct {
	Message string
}

var _ EndlessAisleSummaryRule = (*EndlessAisleSummaryRequiredPromoCodeRule)(nil)

func (e *EndlessAisleSummaryRequiredPromoCodeRule) Check(item *EndlessAisleSummary) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleSummaryCapacityRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleSummaryRule = (*EndlessAisleSummaryCapacityRangeRule)(nil)

func (e *EndlessAisleSummaryCapacityRangeRule) Check(item *EndlessAisleSummary) []string {
	value := item.Capacity
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type EndlessAisleSummaryCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleSummaryRule = (*EndlessAisleSummaryCodeLengthRule)(nil)

func (e *EndlessAisleSummaryCodeLengthRule) Check(item *EndlessAisleSummary) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAisleSummaryValidator runs every rule of a endless aisle summary.
type EndlessAisleSummaryValidator struct {
	Rules []EndlessAisleSummaryRule
}

func (e *EndlessAisleSummaryValidator) Validate(item *EndlessAisleSummary) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleSummaryValidator) RequireValid(item *EndlessAisleSummary) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleSummaryValidator) ValidateAll(items []*EndlessAisleSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleSummaryValidator() *EndlessAisleSummaryValidator {
	return &EndlessAisleSummaryValidator{
		Rules: []EndlessAisleSummaryRule{
			&EndlessAisleSummaryEndsAtRangeRule{Min: 32, Max: 3600},
			&EndlessAisleSummaryPromoCodeLengthRule{MaxLength: 120},
			&EndlessAisleSummaryRequiredTitleRule{Message: "endless aisle summary needs a value"},
			&EndlessAisleSummaryRequiredPromoCodeRule{Message: "endless aisle summary needs an entry"},
			&EndlessAisleSummaryCapacityRangeRule{Min: 80, Max: 86400},
			&EndlessAisleSummaryCodeLengthRule{MaxLength: 120},
		},
	}
}

// EndlessAisleSummaryModifier is one step of the endless aisle summary calculation.
type EndlessAisleSummaryModifier interface {
	Describe() string
	Adjust(item *EndlessAisleSummary, value float64) float64
}

type EndlessAisleSummaryCapacityOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleSummaryModifier = (*EndlessAisleSummaryCapacityOffsetAdjuster)(nil)

func (e *EndlessAisleSummaryCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", e.Weight)
}

func (e *EndlessAisleSummaryCapacityOffsetAdjuster) Adjust(item *EndlessAisleSummary, value float64) float64 {
	return value + float64(item.Capacity)*e.Weight
}

type CapEndlessAisleSummaryAdjuster struct {
	Cap float64
}

var _ EndlessAisleSummaryModifier = (*CapEndlessAisleSummaryAdjuster)(nil)

func (c *CapEndlessAisleSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleSummaryAdjuster) Adjust(item *EndlessAisleSummary, value float64) float64 {
	return min(value, c.Cap)
}

type SourceEndlessAisleSummaryAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleSummaryModifier = (*SourceEndlessAisleSummaryAdjuster)(nil)

func (s *SourceEndlessAisleSummaryAdjuster) Describe() string {
	return "by source"
}

func (s *SourceEndlessAisleSummaryAdjuster) Adjust(item *EndlessAisleSummary, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumEndlessAisleSummaryAdjuster struct {
	Minimum float64
}

var _ EndlessAisleSummaryModifier = (*MinimumEndlessAisleSummaryAdjuster)(nil)

func (m *MinimumEndlessAisleSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumEndlessAisleSummaryAdjuster) Adjust(item *EndlessAisleSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedEndlessAisleSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleSummaryModifier = (*FlaggedEndlessAisleSummaryAdjuster)(nil)

func (f *FlaggedEndlessAisleSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleSummaryAdjuster) Adjust(item *EndlessAisleSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// EndlessAisleSummaryEngine runs the endless aisle summary steps in order and keeps a trace of each.
type EndlessAisleSummaryEngine struct {
	Steps   []EndlessAisleSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleSummaryEngine) Evaluate(item *EndlessAisleSummary) float64 {
	current := item.AdjustedExposure()
	e.Trace = []string{}
	for _, step := range e.Steps {
		next := step.Adjust(item, current)
		e.Trace = append(e.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, e.Floor, e.Ceiling)
}

func (e *EndlessAisleSummaryEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleSummaryEngine) EvaluateAll(items []*EndlessAisleSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Evaluate(item)
	}
	return results
}

func DefaultEndlessAisleSummaryEngine(flagsValue *flags.Registry) *EndlessAisleSummaryEngine {
	return &EndlessAisleSummaryEngine{
		Steps: []EndlessAisleSummaryModifier{
			&EndlessAisleSummaryCapacityOffsetAdjuster{Weight: 1.5},
			&CapEndlessAisleSummaryAdjuster{Cap: 40419.0},
			&SourceEndlessAisleSummaryAdjuster{Factors: map[string]float64{"east": 0.93}},
			&MinimumEndlessAisleSummaryAdjuster{Minimum: 19.2},
			&FlaggedEndlessAisleSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-summary-regional",
				Percent: -3.7,
			},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 58386.9,
	}
}

// EndlessAisleSummaryView how screens and exports show a endless aisle summary.
type EndlessAisleSummaryView struct {
	Code          string
	Title         string
	Capacity      string
	PromoCodeText string
	Source        string
	EndsAtText    string
	StatusLabel   string
}

func ToEndlessAisleSummaryView(item *EndlessAisleSummary) *EndlessAisleSummaryView {
	return &EndlessAisleSummaryView{
		Code:          item.Code,
		Title:         item.Title,
		Capacity:      strconv.Itoa(item.Capacity),
		PromoCodeText: item.PromoCode,
		Source:        item.Source,
		EndsAtText:    strconv.Itoa(item.EndsAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleSummaryViews(items []*EndlessAisleSummary) []*EndlessAisleSummaryView {
	views := []*EndlessAisleSummaryView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleSummaryView(item))
	}
	return views
}

func SumEndlessAisleSummaryView(view *EndlessAisleSummaryView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedEndsAt), nil
}

func EndlessAisleSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func EndlessAisleSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.49
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func EndlessAisleSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeEndlessAisleSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
