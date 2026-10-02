package group

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleThresholdStatus where a endless aisle threshold is in its life cycle.
type EndlessAisleThresholdStatus string

const (
	EndlessAisleThresholdStatusDraft     EndlessAisleThresholdStatus = "draft"
	EndlessAisleThresholdStatusPending   EndlessAisleThresholdStatus = "pending"
	EndlessAisleThresholdStatusActive    EndlessAisleThresholdStatus = "active"
	EndlessAisleThresholdStatusSuspended EndlessAisleThresholdStatus = "suspended"
	EndlessAisleThresholdStatusClosed    EndlessAisleThresholdStatus = "closed"
)

// EndlessAisleThreshold is a endless aisle threshold. Its code is unique within a tenant.
type EndlessAisleThreshold struct {
	Code       string
	Label      string
	Aisle      string
	Channel    string
	Budget     float64
	TaxCode    string
	Score      float64
	Sequence   int
	Unit       string
	FloorValue float64
	Status     EndlessAisleThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleThreshold) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleThresholdStatusClosed:
		return true
	}
	return false
}

func (e *EndlessAisleThreshold) CanMoveTo(next EndlessAisleThresholdStatus) bool {
	switch e.Status {
	case EndlessAisleThresholdStatusDraft:
		switch next {
		case EndlessAisleThresholdStatusActive, EndlessAisleThresholdStatusClosed:
			return true
		}
		return false
	case EndlessAisleThresholdStatusPending:
		return next == EndlessAisleThresholdStatusClosed
	case EndlessAisleThresholdStatusActive:
		switch next {
		case EndlessAisleThresholdStatusSuspended, EndlessAisleThresholdStatusClosed:
			return true
		}
		return false
	case EndlessAisleThresholdStatusSuspended:
		switch next {
		case EndlessAisleThresholdStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleThreshold) MoveTo(next EndlessAisleThresholdStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle threshold %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Label)
}

func (e *EndlessAisleThreshold) EffectiveExposure() float64 {
	return math.Round((e.Score-e.Budget)*100) / 100
}

func (e *EndlessAisleThreshold) Copy() *EndlessAisleThreshold {
	return &EndlessAisleThreshold{
		Code:       e.Code,
		Label:      e.Label,
		Aisle:      e.Aisle,
		Channel:    e.Channel,
		Budget:     e.Budget,
		TaxCode:    e.TaxCode,
		Score:      e.Score,
		Sequence:   e.Sequence,
		Unit:       e.Unit,
		FloorValue: e.FloorValue,
		Status:     e.Status,
	}
}

func (e *EndlessAisleThreshold) GroupKey() string {
	return text.Normalize(e.Channel)
}

// NewEndlessAisleThreshold starts a endless aisle threshold in status draft.
func NewEndlessAisleThreshold(code string, label string) *EndlessAisleThreshold {
	return &EndlessAisleThreshold{
		Code:       code,
		Label:      label,
		Aisle:      "",
		Channel:    "",
		Budget:     0.0,
		TaxCode:    "",
		Score:      0.0,
		Sequence:   0,
		Unit:       "",
		FloorValue: 0.0,
		Status:     EndlessAisleThresholdStatusDraft,
	}
}

// EndlessAisleThresholdRule is a rule a endless aisle threshold must pass. Check returns its problems, or
// none.
type EndlessAisleThresholdRule interface {
	Check(item *EndlessAisleThreshold) []string
}

type EndlessAisleThresholdCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleThresholdRule = (*EndlessAisleThresholdCodePrefixRule)(nil)

func (e *EndlessAisleThresholdCodePrefixRule) Check(item *EndlessAisleThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

type EndlessAisleThresholdRequiredLabelRule struct {
	Message string
}

var _ EndlessAisleThresholdRule = (*EndlessAisleThresholdRequiredLabelRule)(nil)

func (e *EndlessAisleThresholdRequiredLabelRule) Check(item *EndlessAisleThreshold) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleThresholdSequenceRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleThresholdRule = (*EndlessAisleThresholdSequenceRangeRule)(nil)

func (e *EndlessAisleThresholdSequenceRangeRule) Check(item *EndlessAisleThreshold) []string {
	value := item.Sequence
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleThresholdBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ EndlessAisleThresholdRule = (*EndlessAisleThresholdBudgetRangeRule)(nil)

func (e *EndlessAisleThresholdBudgetRangeRule) Check(item *EndlessAisleThreshold) []string {
	value := item.Budget
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, e.Max))
	}
	return problems
}

// EndlessAisleThresholdValidator runs every rule of a endless aisle threshold.
type EndlessAisleThresholdValidator struct {
	Rules []EndlessAisleThresholdRule
}

func (e *EndlessAisleThresholdValidator) Validate(item *EndlessAisleThreshold) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAisleThresholdValidator) RequireValid(item *EndlessAisleThreshold) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleThresholdValidator) ValidateAll(items []*EndlessAisleThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleThresholdValidator() *EndlessAisleThresholdValidator {
	return &EndlessAisleThresholdValidator{
		Rules: []EndlessAisleThresholdRule{
			&EndlessAisleThresholdCodePrefixRule{Prefix: "X"},
			&EndlessAisleThresholdRequiredLabelRule{Message: "endless aisle threshold needs this field"},
			&EndlessAisleThresholdSequenceRangeRule{Min: 120, Max: 1000},
			&EndlessAisleThresholdBudgetRangeRule{Min: 2.3, Max: 4728.1},
		},
	}
}

// EndlessAisleThresholdView how screens and exports show a endless aisle threshold.
type EndlessAisleThresholdView struct {
	Code           string
	LabelText      string
	AisleText      string
	Channel        string
	Budget         string
	TaxCode        string
	ScoreText      string
	Sequence       string
	Unit           string
	FloorValueText string
	StatusLabel    string
}

func ToEndlessAisleThresholdView(item *EndlessAisleThreshold) *EndlessAisleThresholdView {
	return &EndlessAisleThresholdView{
		Code:           item.Code,
		LabelText:      item.Label,
		AisleText:      item.Aisle,
		Channel:        item.Channel,
		Budget:         strconv.FormatFloat(item.Budget, 'f', 2, 64),
		TaxCode:        item.TaxCode,
		ScoreText:      strconv.FormatFloat(item.Score, 'f', 2, 64),
		Sequence:       strconv.Itoa(item.Sequence),
		Unit:           text.Truncate(item.Unit, 40),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleThresholdViews(items []*EndlessAisleThreshold) []*EndlessAisleThresholdView {
	views := []*EndlessAisleThresholdView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleThresholdView(item))
	}
	return views
}

func SumEndlessAisleThresholdView(view *EndlessAisleThresholdView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedBudget + parsedScore + float64(parsedSequence), nil
}

func EndlessAisleThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func EndlessAisleThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyEndlessAisleThreshold names the band a endless aisle threshold score falls in.
func ClassifyEndlessAisleThreshold(score float64) string {
	if score < 46.9 {
		return "medium"
	}
	if score < 51.9 {
		return "elevated"
	}
	if score < 52.6 {
		return "minimal"
	}
	return "critical"
}
