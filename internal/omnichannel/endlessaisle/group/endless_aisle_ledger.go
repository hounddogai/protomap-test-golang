package group

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// EndlessAisleLedgerStatus where a endless aisle ledger is in its life cycle.
type EndlessAisleLedgerStatus string

const (
	EndlessAisleLedgerStatusDraft     EndlessAisleLedgerStatus = "draft"
	EndlessAisleLedgerStatusPending   EndlessAisleLedgerStatus = "pending"
	EndlessAisleLedgerStatusActive    EndlessAisleLedgerStatus = "active"
	EndlessAisleLedgerStatusSuspended EndlessAisleLedgerStatus = "suspended"
	EndlessAisleLedgerStatusClosed    EndlessAisleLedgerStatus = "closed"
)

// EndlessAisleLedger is a endless aisle ledger as the endless aisle team keeps it.
type EndlessAisleLedger struct {
	Code         string
	Name         string
	DiscountRate float64
	Active       bool
	Discount     float64
	Label        string
	Revision     int
	Visible      bool
	Status       EndlessAisleLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleLedger) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleLedgerStatusClosed:
		return true
	}
	return false
}

func (e *EndlessAisleLedger) CanMoveTo(next EndlessAisleLedgerStatus) bool {
	switch e.Status {
	case EndlessAisleLedgerStatusDraft:
		switch next {
		case EndlessAisleLedgerStatusSuspended:
			return true
		}
		return false
	case EndlessAisleLedgerStatusPending:
		switch next {
		case EndlessAisleLedgerStatusSuspended:
			return true
		}
		return false
	case EndlessAisleLedgerStatusActive:
		switch next {
		case EndlessAisleLedgerStatusSuspended:
			return true
		}
		return false
	case EndlessAisleLedgerStatusSuspended:
		return next == EndlessAisleLedgerStatusClosed
	}
	return false
}

func (e *EndlessAisleLedger) MoveTo(next EndlessAisleLedgerStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle ledger %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	e.Revision += 1
	return nil
}

func (e *EndlessAisleLedger) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "endless aisle ledger", e.Code)
}

func (e *EndlessAisleLedger) ProjectedLoad() float64 {
	return math.Round(e.Discount*e.DiscountRate*100) / 100
}

func (e *EndlessAisleLedger) Copy() *EndlessAisleLedger {
	return &EndlessAisleLedger{
		Code:         e.Code,
		Name:         e.Name,
		DiscountRate: e.DiscountRate,
		Active:       e.Active,
		Discount:     e.Discount,
		Label:        e.Label,
		Revision:     e.Revision,
		Visible:      e.Visible,
		Status:       e.Status,
	}
}

func (e *EndlessAisleLedger) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewEndlessAisleLedger starts a endless aisle ledger in status draft.
func NewEndlessAisleLedger(code string, name string) *EndlessAisleLedger {
	return &EndlessAisleLedger{
		Code:         code,
		Name:         name,
		DiscountRate: 0.0,
		Active:       false,
		Discount:     0.0,
		Label:        "",
		Revision:     0,
		Visible:      false,
		Status:       EndlessAisleLedgerStatusDraft,
	}
}

// EndlessAisleLedgerRule is a rule a endless aisle ledger must pass. Check returns its problems, or none.
type EndlessAisleLedgerRule interface {
	Check(item *EndlessAisleLedger) []string
}

type EndlessAisleLedgerRevisionRangeRule struct {
	Min int
	Max int
}

var _ EndlessAisleLedgerRule = (*EndlessAisleLedgerRevisionRangeRule)(nil)

func (e *EndlessAisleLedgerRevisionRangeRule) Check(item *EndlessAisleLedger) []string {
	value := item.Revision
	problems := []string{}
	if value < e.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, e.Min))
	}
	if value > e.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, e.Max))
	}
	return problems
}

type EndlessAisleLedgerCodeLengthRule struct {
	MaxLength int
}

var _ EndlessAisleLedgerRule = (*EndlessAisleLedgerCodeLengthRule)(nil)

func (e *EndlessAisleLedgerCodeLengthRule) Check(item *EndlessAisleLedger) []string {
	size := len(item.Code)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleLedgerLabelLengthRule struct {
	MaxLength int
}

var _ EndlessAisleLedgerRule = (*EndlessAisleLedgerLabelLengthRule)(nil)

func (e *EndlessAisleLedgerLabelLengthRule) Check(item *EndlessAisleLedger) []string {
	size := len(item.Label)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

// EndlessAisleLedgerValidator runs every rule of a endless aisle ledger.
type EndlessAisleLedgerValidator struct {
	Rules []EndlessAisleLedgerRule
}

func (e *EndlessAisleLedgerValidator) Validate(item *EndlessAisleLedger) []string {
	problems := []string{}
	for _, rule := range e.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (e *EndlessAisleLedgerValidator) RequireValid(item *EndlessAisleLedger) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleLedgerValidator) ValidateAll(items []*EndlessAisleLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleLedgerValidator() *EndlessAisleLedgerValidator {
	return &EndlessAisleLedgerValidator{
		Rules: []EndlessAisleLedgerRule{
			&EndlessAisleLedgerRevisionRangeRule{Min: 86400, Max: 86400},
			&EndlessAisleLedgerCodeLengthRule{MaxLength: 64},
			&EndlessAisleLedgerLabelLengthRule{MaxLength: 32},
		},
	}
}

// EndlessAisleLedgerStep is one step of the endless aisle ledger calculation.
type EndlessAisleLedgerStep interface {
	Describe() string
	Adjust(item *EndlessAisleLedger, value float64) float64
}

type TieredEndlessAisleLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ EndlessAisleLedgerStep = (*TieredEndlessAisleLedgerAdjuster)(nil)

func (teala *TieredEndlessAisleLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(teala.Bounds))
}

func (teala *TieredEndlessAisleLedgerAdjuster) Adjust(item *EndlessAisleLedger, value float64) float64 {
	for index := range len(teala.Bounds) {
		if value <= teala.Bounds[index] && index < len(teala.Rates) {
			return value * teala.Rates[index]
		}
	}
	return value
}

type FlaggedEndlessAisleLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ EndlessAisleLedgerStep = (*FlaggedEndlessAisleLedgerAdjuster)(nil)

func (f *FlaggedEndlessAisleLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedEndlessAisleLedgerAdjuster) Adjust(item *EndlessAisleLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameEndlessAisleLedgerAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleLedgerStep = (*NameEndlessAisleLedgerAdjuster)(nil)

func (n *NameEndlessAisleLedgerAdjuster) Describe() string {
	return "by name"
}

func (n *NameEndlessAisleLedgerAdjuster) Adjust(item *EndlessAisleLedger, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type EndlessAisleLedgerRevisionOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleLedgerStep = (*EndlessAisleLedgerRevisionOffsetAdjuster)(nil)

func (e *EndlessAisleLedgerRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", e.Weight)
}

func (e *EndlessAisleLedgerRevisionOffsetAdjuster) Adjust(item *EndlessAisleLedger, value float64) float64 {
	return value + float64(item.Revision)*e.Weight
}

type CapEndlessAisleLedgerAdjuster struct {
	Cap float64
}

var _ EndlessAisleLedgerStep = (*CapEndlessAisleLedgerAdjuster)(nil)

func (c *CapEndlessAisleLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapEndlessAisleLedgerAdjuster) Adjust(item *EndlessAisleLedger, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingEndlessAisleLedgerAdjuster struct {
	Step float64
}

var _ EndlessAisleLedgerStep = (*RoundingEndlessAisleLedgerAdjuster)(nil)

func (r *RoundingEndlessAisleLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleLedgerAdjuster) Adjust(item *EndlessAisleLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// EndlessAisleLedgerEngine runs the endless aisle ledger steps in order and keeps a trace of each.
type EndlessAisleLedgerEngine struct {
	Steps   []EndlessAisleLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleLedgerEngine) Compute(item *EndlessAisleLedger) float64 {
	current := item.ProjectedLoad()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleLedgerEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleLedgerEngine) EvaluateAll(items []*EndlessAisleLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Compute(item)
	}
	return results
}

func DefaultEndlessAisleLedgerEngine(flagsValue *flags.Registry) *EndlessAisleLedgerEngine {
	return &EndlessAisleLedgerEngine{
		Steps: []EndlessAisleLedgerStep{
			&TieredEndlessAisleLedgerAdjuster{Bounds: []float64{3214.0, 4791.0}, Rates: []float64{0.99, 0.98}},
			&FlaggedEndlessAisleLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "endless-aisle-ledger-manual",
				Percent: 6.7,
			},
			&NameEndlessAisleLedgerAdjuster{
				Factors: map[string]float64{"south": 1.18, "central": 1.09, "north": 1.07},
			},
			&EndlessAisleLedgerRevisionOffsetAdjuster{Weight: 0.97},
			&CapEndlessAisleLedgerAdjuster{Cap: 16566.0},
			&RoundingEndlessAisleLedgerAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 40576.8,
	}
}

// EndlessAisleLedgerView how screens and exports show a endless aisle ledger.
type EndlessAisleLedgerView struct {
	Code             string
	Name             string
	DiscountRateText string
	Active           string
	Discount         string
	Label            string
	Revision         string
	Visible          string
	StatusLabel      string
}

func ToEndlessAisleLedgerView(item *EndlessAisleLedger) *EndlessAisleLedgerView {
	return &EndlessAisleLedgerView{
		Code:             item.Code,
		Name:             item.Name,
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Active:           fmt.Sprintf("%v", item.Active),
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Label:            item.Label,
		Revision:         strconv.Itoa(item.Revision),
		Visible:          fmt.Sprintf("%v", item.Visible),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToEndlessAisleLedgerViews(items []*EndlessAisleLedger) []*EndlessAisleLedgerView {
	views := []*EndlessAisleLedgerView{}
	for _, item := range items {
		views = append(views, ToEndlessAisleLedgerView(item))
	}
	return views
}

func SumEndlessAisleLedgerView(view *EndlessAisleLedgerView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedDiscountRate + parsedDiscount + float64(parsedRevision), nil
}

// ClassifyEndlessAisleLedger names the band a endless aisle ledger score falls in.
func ClassifyEndlessAisleLedger(score float64) string {
	if score < 12.6 {
		return "elevated"
	}
	if score < 12.7 {
		return "watch"
	}
	if score < 61.7 {
		return "low"
	}
	if score < 63.0 {
		return "medium"
	}
	return "ok"
}

// NormalizeEndlessAisleLedgerCode puts a endless aisle ledger code in its canonical EAL- form.
func NormalizeEndlessAisleLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAL-") {
		return clean
	}
	return fmt.Sprintf("EAL-%v", strings.ReplaceAll(clean, " ", "-"))
}
