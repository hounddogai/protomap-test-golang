package claim

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneSnapshotStatus where a price zone snapshot is in its life cycle.
type PriceZoneSnapshotStatus string

const (
	PriceZoneSnapshotStatusProposed  PriceZoneSnapshotStatus = "proposed"
	PriceZoneSnapshotStatusApproved  PriceZoneSnapshotStatus = "approved"
	PriceZoneSnapshotStatusRejected  PriceZoneSnapshotStatus = "rejected"
	PriceZoneSnapshotStatusWithdrawn PriceZoneSnapshotStatus = "withdrawn"
)

// PriceZoneSnapshot is one price zone snapshot, with what the planners need to act on it.
type PriceZoneSnapshot struct {
	Code         string
	Name         string
	Budget       float64
	DiscountRate float64
	Limit        int
	Status       PriceZoneSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneSnapshot) IsTerminal() bool {
	switch p.Status {
	case PriceZoneSnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceZoneSnapshot) CanMoveTo(next PriceZoneSnapshotStatus) bool {
	switch p.Status {
	case PriceZoneSnapshotStatusProposed:
		switch next {
		case PriceZoneSnapshotStatusRejected, PriceZoneSnapshotStatusWithdrawn:
			return true
		}
		return false
	case PriceZoneSnapshotStatusApproved:
		return next == PriceZoneSnapshotStatusRejected || next == PriceZoneSnapshotStatusWithdrawn
	case PriceZoneSnapshotStatusRejected:
		switch next {
		case PriceZoneSnapshotStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneSnapshot) MoveTo(next PriceZoneSnapshotStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone snapshot %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneSnapshot) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PriceZoneSnapshot) NetVolume() float64 {
	return math.Round((float64(p.Limit)-p.Budget)*100) / 100
}

func (p *PriceZoneSnapshot) Copy() *PriceZoneSnapshot {
	return &PriceZoneSnapshot{
		Code:         p.Code,
		Name:         p.Name,
		Budget:       p.Budget,
		DiscountRate: p.DiscountRate,
		Limit:        p.Limit,
		Status:       p.Status,
	}
}

func (p *PriceZoneSnapshot) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPriceZoneSnapshot starts a price zone snapshot in status proposed.
func NewPriceZoneSnapshot(code string, name string) *PriceZoneSnapshot {
	return &PriceZoneSnapshot{
		Code:         code,
		Name:         name,
		Budget:       0.0,
		DiscountRate: 0.0,
		Limit:        0,
		Status:       PriceZoneSnapshotStatusProposed,
	}
}

// PriceZoneSnapshotRule is a rule a price zone snapshot must pass. Check returns its problems, or none.
type PriceZoneSnapshotRule interface {
	Check(item *PriceZoneSnapshot) []string
}

type PriceZoneSnapshotRequiredNameRule struct {
	Message string
}

var _ PriceZoneSnapshotRule = (*PriceZoneSnapshotRequiredNameRule)(nil)

func (p *PriceZoneSnapshotRequiredNameRule) Check(item *PriceZoneSnapshot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneSnapshotRule = (*PriceZoneSnapshotCodeLengthRule)(nil)

func (p *PriceZoneSnapshotCodeLengthRule) Check(item *PriceZoneSnapshot) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneSnapshotRequiredCodeRule struct {
	Message string
}

var _ PriceZoneSnapshotRule = (*PriceZoneSnapshotRequiredCodeRule)(nil)

func (p *PriceZoneSnapshotRequiredCodeRule) Check(item *PriceZoneSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceZoneSnapshotValidator runs every rule of a price zone snapshot.
type PriceZoneSnapshotValidator struct {
	Rules []PriceZoneSnapshotRule
}

func (p *PriceZoneSnapshotValidator) Validate(item *PriceZoneSnapshot) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceZoneSnapshotValidator) RequireValid(item *PriceZoneSnapshot) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneSnapshotValidator) ValidateAll(items []*PriceZoneSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneSnapshotValidator() *PriceZoneSnapshotValidator {
	return &PriceZoneSnapshotValidator{
		Rules: []PriceZoneSnapshotRule{
			&PriceZoneSnapshotRequiredNameRule{Message: "price zone snapshot needs a value"},
			&PriceZoneSnapshotCodeLengthRule{MaxLength: 86400},
			&PriceZoneSnapshotRequiredCodeRule{Message: "price zone snapshot needs a value"},
		},
	}
}

// PriceZoneSnapshotFactor is one step of the price zone snapshot calculation.
type PriceZoneSnapshotFactor interface {
	Describe() string
	Adjust(item *PriceZoneSnapshot, value float64) float64
}

type NamePriceZoneSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneSnapshotFactor = (*NamePriceZoneSnapshotAdjuster)(nil)

func (n *NamePriceZoneSnapshotAdjuster) Describe() string {
	return "by name"
}

func (n *NamePriceZoneSnapshotAdjuster) Adjust(item *PriceZoneSnapshot, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPriceZoneSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneSnapshotFactor = (*FlaggedPriceZoneSnapshotAdjuster)(nil)

func (f *FlaggedPriceZoneSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneSnapshotAdjuster) Adjust(item *PriceZoneSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPriceZoneSnapshotAdjuster struct {
	Minimum float64
}

var _ PriceZoneSnapshotFactor = (*MinimumPriceZoneSnapshotAdjuster)(nil)

func (m *MinimumPriceZoneSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneSnapshotAdjuster) Adjust(item *PriceZoneSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPriceZoneSnapshotAdjuster struct {
	Cap float64
}

var _ PriceZoneSnapshotFactor = (*CapPriceZoneSnapshotAdjuster)(nil)

func (c *CapPriceZoneSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneSnapshotAdjuster) Adjust(item *PriceZoneSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type PriceZoneSnapshotBudgetOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneSnapshotFactor = (*PriceZoneSnapshotBudgetOffsetAdjuster)(nil)

func (p *PriceZoneSnapshotBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", p.Weight)
}

func (p *PriceZoneSnapshotBudgetOffsetAdjuster) Adjust(item *PriceZoneSnapshot, value float64) float64 {
	return value + item.Budget*p.Weight
}

// PriceZoneSnapshotEngine runs the price zone snapshot steps in order and keeps a trace of each.
type PriceZoneSnapshotEngine struct {
	Steps   []PriceZoneSnapshotFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneSnapshotEngine) Compute(item *PriceZoneSnapshot) float64 {
	current := item.NetVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceZoneSnapshotEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneSnapshotEngine) EvaluateAll(items []*PriceZoneSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPriceZoneSnapshotEngine(flagsValue *flags.Registry) *PriceZoneSnapshotEngine {
	return &PriceZoneSnapshotEngine{
		Steps: []PriceZoneSnapshotFactor{
			&NamePriceZoneSnapshotAdjuster{Factors: map[string]float64{"online": 0.98}},
			&FlaggedPriceZoneSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "price-zone-snapshot-rolling",
				Percent: -2.4,
			},
			&MinimumPriceZoneSnapshotAdjuster{Minimum: 34.0},
			&CapPriceZoneSnapshotAdjuster{Cap: 33819.0},
			&PriceZoneSnapshotBudgetOffsetAdjuster{Weight: 0.23},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 60647.6,
	}
}

// PriceZoneSnapshotView how screens and exports show a price zone snapshot.
type PriceZoneSnapshotView struct {
	Code         string
	NameText     string
	Budget       string
	DiscountRate string
	LimitText    string
	StatusLabel  string
}

func ToPriceZoneSnapshotView(item *PriceZoneSnapshot) *PriceZoneSnapshotView {
	return &PriceZoneSnapshotView{
		Code:         item.Code,
		NameText:     item.Name,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		LimitText:    strconv.Itoa(item.Limit),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneSnapshotViews(items []*PriceZoneSnapshot) []*PriceZoneSnapshotView {
	views := []*PriceZoneSnapshotView{}
	for _, item := range items {
		views = append(views, ToPriceZoneSnapshotView(item))
	}
	return views
}

func SumPriceZoneSnapshotView(view *PriceZoneSnapshotView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedBudget + parsedDiscountRate + float64(parsedLimit), nil
}

// ProbePriceZoneSnapshot runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneSnapshot() int {
	policy := retry.DefaultPolicy("price-zone-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceZoneSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// PriceZoneSnapshotBudgetFit counts how many amounts fit in a budget of 33811.0, in order.
func PriceZoneSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 33811.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
