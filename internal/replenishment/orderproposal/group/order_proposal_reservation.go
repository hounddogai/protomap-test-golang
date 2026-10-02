package group

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OrderProposalReservationStatus where a order proposal reservation is in its life cycle.
type OrderProposalReservationStatus string

const (
	OrderProposalReservationStatusNew     OrderProposalReservationStatus = "new"
	OrderProposalReservationStatusQueued  OrderProposalReservationStatus = "queued"
	OrderProposalReservationStatusRunning OrderProposalReservationStatus = "running"
	OrderProposalReservationStatusDone    OrderProposalReservationStatus = "done"
	OrderProposalReservationStatusFailed  OrderProposalReservationStatus = "failed"
)

// OrderProposalReservation is a order proposal reservation. Its code is unique within a tenant.
type OrderProposalReservation struct {
	Code         string
	Title        string
	Pinned       bool
	Summary      string
	Score        float64
	FloorValue   float64
	Weight       float64
	DiscountRate float64
	Category     string
	Status       OrderProposalReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OrderProposalReservation) IsTerminal() bool {
	switch o.Status {
	case OrderProposalReservationStatusFailed:
		return true
	}
	return false
}

func (o *OrderProposalReservation) CanMoveTo(next OrderProposalReservationStatus) bool {
	switch o.Status {
	case OrderProposalReservationStatusNew:
		return next == OrderProposalReservationStatusQueued
	case OrderProposalReservationStatusQueued:
		return next == OrderProposalReservationStatusRunning
	case OrderProposalReservationStatusRunning:
		return next == OrderProposalReservationStatusDone
	case OrderProposalReservationStatusDone:
		switch next {
		case OrderProposalReservationStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OrderProposalReservation) MoveTo(next OrderProposalReservationStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("order proposal reservation %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OrderProposalReservation) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OrderProposalReservation) NetLoad() float64 {
	return math.Round((o.DiscountRate-o.FloorValue)*100) / 100
}

func (o *OrderProposalReservation) Copy() *OrderProposalReservation {
	return &OrderProposalReservation{
		Code:         o.Code,
		Title:        o.Title,
		Pinned:       o.Pinned,
		Summary:      o.Summary,
		Score:        o.Score,
		FloorValue:   o.FloorValue,
		Weight:       o.Weight,
		DiscountRate: o.DiscountRate,
		Category:     o.Category,
		Status:       o.Status,
	}
}

func (o *OrderProposalReservation) GroupKey() string {
	return text.Normalize(o.Category)
}

// NewOrderProposalReservation starts a order proposal reservation in status new.
func NewOrderProposalReservation(code string, title string) *OrderProposalReservation {
	return &OrderProposalReservation{
		Code:         code,
		Title:        title,
		Pinned:       false,
		Summary:      "",
		Score:        0.0,
		FloorValue:   0.0,
		Weight:       0.0,
		DiscountRate: 0.0,
		Category:     "",
		Status:       OrderProposalReservationStatusNew,
	}
}

// OrderProposalReservationRule is a rule a order proposal reservation must pass. Check returns its problems,
// or none.
type OrderProposalReservationRule interface {
	Check(item *OrderProposalReservation) []string
}

type OrderProposalReservationScoreRangeRule struct {
	Min float64
	Max float64
}

var _ OrderProposalReservationRule = (*OrderProposalReservationScoreRangeRule)(nil)

func (o *OrderProposalReservationScoreRangeRule) Check(item *OrderProposalReservation) []string {
	value := item.Score
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, o.Max))
	}
	return problems
}

type OrderProposalReservationTitleLengthRule struct {
	MaxLength int
}

var _ OrderProposalReservationRule = (*OrderProposalReservationTitleLengthRule)(nil)

func (o *OrderProposalReservationTitleLengthRule) Check(item *OrderProposalReservation) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalReservationRequiredTitleRule struct {
	Message string
}

var _ OrderProposalReservationRule = (*OrderProposalReservationRequiredTitleRule)(nil)

func (o *OrderProposalReservationRequiredTitleRule) Check(item *OrderProposalReservation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OrderProposalReservationSummaryLengthRule struct {
	MaxLength int
}

var _ OrderProposalReservationRule = (*OrderProposalReservationSummaryLengthRule)(nil)

func (o *OrderProposalReservationSummaryLengthRule) Check(item *OrderProposalReservation) []string {
	size := len(item.Summary)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OrderProposalReservationRequiredCodeRule struct {
	Message string
}

var _ OrderProposalReservationRule = (*OrderProposalReservationRequiredCodeRule)(nil)

func (o *OrderProposalReservationRequiredCodeRule) Check(item *OrderProposalReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OrderProposalReservationValidator runs every rule of a order proposal reservation.
type OrderProposalReservationValidator struct {
	Rules []OrderProposalReservationRule
}

func (o *OrderProposalReservationValidator) Validate(item *OrderProposalReservation) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OrderProposalReservationValidator) RequireValid(item *OrderProposalReservation) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OrderProposalReservationValidator) ValidateAll(items []*OrderProposalReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOrderProposalReservationValidator() *OrderProposalReservationValidator {
	return &OrderProposalReservationValidator{
		Rules: []OrderProposalReservationRule{
			&OrderProposalReservationScoreRangeRule{Min: 5.2, Max: 2565.9},
			&OrderProposalReservationTitleLengthRule{MaxLength: 3600},
			&OrderProposalReservationRequiredTitleRule{Message: "order proposal reservation needs an entry"},
			&OrderProposalReservationSummaryLengthRule{MaxLength: 16},
			&OrderProposalReservationRequiredCodeRule{Message: "order proposal reservation needs an entry"},
		},
	}
}

// OrderProposalReservationStep is one step of the order proposal reservation calculation.
type OrderProposalReservationStep interface {
	Describe() string
	Adjust(item *OrderProposalReservation, value float64) float64
}

type PercentOrderProposalReservationAdjuster struct {
	Percent float64
}

var _ OrderProposalReservationStep = (*PercentOrderProposalReservationAdjuster)(nil)

func (p *PercentOrderProposalReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOrderProposalReservationAdjuster) Adjust(item *OrderProposalReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedOrderProposalReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OrderProposalReservationStep = (*FlaggedOrderProposalReservationAdjuster)(nil)

func (f *FlaggedOrderProposalReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOrderProposalReservationAdjuster) Adjust(item *OrderProposalReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapOrderProposalReservationAdjuster struct {
	Cap float64
}

var _ OrderProposalReservationStep = (*CapOrderProposalReservationAdjuster)(nil)

func (c *CapOrderProposalReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOrderProposalReservationAdjuster) Adjust(item *OrderProposalReservation, value float64) float64 {
	return min(value, c.Cap)
}

// OrderProposalReservationEngine runs the order proposal reservation steps in order and keeps a trace of
// each.
type OrderProposalReservationEngine struct {
	Steps   []OrderProposalReservationStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OrderProposalReservationEngine) Run(item *OrderProposalReservation) float64 {
	current := item.NetLoad()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OrderProposalReservationEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OrderProposalReservationEngine) EvaluateAll(items []*OrderProposalReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Run(item)
	}
	return results
}

func DefaultOrderProposalReservationEngine(flagsValue *flags.Registry) *OrderProposalReservationEngine {
	return &OrderProposalReservationEngine{
		Steps: []OrderProposalReservationStep{
			&PercentOrderProposalReservationAdjuster{Percent: 10.2},
			&FlaggedOrderProposalReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "order-proposal-reservation-weighted",
				Percent: -7.9,
			},
			&CapOrderProposalReservationAdjuster{Cap: 26084.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 45215.8,
	}
}

func OrderProposalReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeOrderProposalReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeOrderProposalReservation runs the default retry policy against a probe that succeeds late.
func ProbeOrderProposalReservation() int {
	policy := retry.DefaultPolicy("order-proposal-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeOrderProposalReservationCode puts a order proposal reservation code in its canonical OPR- form.
func NormalizeOrderProposalReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OPR-") {
		return clean
	}
	return fmt.Sprintf("OPR-%v", strings.ReplaceAll(clean, " ", "-"))
}
