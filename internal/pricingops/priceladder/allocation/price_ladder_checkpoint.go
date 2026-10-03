package allocation

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderCheckpointStatus where a price ladder checkpoint is in its life cycle.
type PriceLadderCheckpointStatus string

const (
	PriceLadderCheckpointStatusCreated   PriceLadderCheckpointStatus = "created"
	PriceLadderCheckpointStatusValidated PriceLadderCheckpointStatus = "validated"
	PriceLadderCheckpointStatusPublished PriceLadderCheckpointStatus = "published"
	PriceLadderCheckpointStatusRetired   PriceLadderCheckpointStatus = "retired"
)

// PriceLadderCheckpoint is the record of a price ladder checkpoint and its current status.
type PriceLadderCheckpoint struct {
	Code         string
	Title        string
	Tags         []string
	Quantity     int
	Ceiling      float64
	Score        float64
	ContactEmail string
	Discount     float64
	Phone        string
	Unit         string
	Approved     bool
	Status       PriceLadderCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderCheckpoint) IsTerminal() bool {
	switch p.Status {
	case PriceLadderCheckpointStatusRetired:
		return true
	}
	return false
}

func (p *PriceLadderCheckpoint) CanMoveTo(next PriceLadderCheckpointStatus) bool {
	switch p.Status {
	case PriceLadderCheckpointStatusCreated:
		return next == PriceLadderCheckpointStatusValidated || next == PriceLadderCheckpointStatusRetired
	case PriceLadderCheckpointStatusValidated:
		return next == PriceLadderCheckpointStatusPublished || next == PriceLadderCheckpointStatusRetired
	case PriceLadderCheckpointStatusPublished:
		return next == PriceLadderCheckpointStatusRetired
	}
	return false
}

func (p *PriceLadderCheckpoint) MoveTo(next PriceLadderCheckpointStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder checkpoint %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderCheckpoint) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PriceLadderCheckpoint) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PriceLadderCheckpoint) EffectiveTotal() float64 {
	return math.Round(p.Score*p.Discount*100) / 100
}

func (p *PriceLadderCheckpoint) Copy() *PriceLadderCheckpoint {
	return &PriceLadderCheckpoint{
		Code:         p.Code,
		Title:        p.Title,
		Tags:         p.Tags,
		Quantity:     p.Quantity,
		Ceiling:      p.Ceiling,
		Score:        p.Score,
		ContactEmail: p.ContactEmail,
		Discount:     p.Discount,
		Phone:        p.Phone,
		Unit:         p.Unit,
		Approved:     p.Approved,
		Status:       p.Status,
	}
}

func (p *PriceLadderCheckpoint) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPriceLadderCheckpoint starts a price ladder checkpoint in status created.
func NewPriceLadderCheckpoint(code string, title string) *PriceLadderCheckpoint {
	return &PriceLadderCheckpoint{
		Code:         code,
		Title:        title,
		Tags:         []string{},
		Quantity:     0,
		Ceiling:      0.0,
		Score:        0.0,
		ContactEmail: "",
		Discount:     0.0,
		Phone:        "",
		Unit:         "",
		Approved:     false,
		Status:       PriceLadderCheckpointStatusCreated,
	}
}

// PriceLadderCheckpointRule is a rule a price ladder checkpoint must pass. Check returns its problems, or
// none.
type PriceLadderCheckpointRule interface {
	Check(item *PriceLadderCheckpoint) []string
}

type PriceLadderCheckpointPhoneLengthRule struct {
	MaxLength int
}

var _ PriceLadderCheckpointRule = (*PriceLadderCheckpointPhoneLengthRule)(nil)

func (p *PriceLadderCheckpointPhoneLengthRule) Check(item *PriceLadderCheckpoint) []string {
	size := len(item.Phone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderCheckpointRequiredContactEmailRule struct {
	Message string
}

var _ PriceLadderCheckpointRule = (*PriceLadderCheckpointRequiredContactEmailRule)(nil)

func (p *PriceLadderCheckpointRequiredContactEmailRule) Check(item *PriceLadderCheckpoint) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderCheckpointCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderCheckpointRule = (*PriceLadderCheckpointCodePrefixRule)(nil)

func (p *PriceLadderCheckpointCodePrefixRule) Check(item *PriceLadderCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceLadderCheckpointQuantityRangeRule struct {
	Min int
	Max int
}

var _ PriceLadderCheckpointRule = (*PriceLadderCheckpointQuantityRangeRule)(nil)

func (p *PriceLadderCheckpointQuantityRangeRule) Check(item *PriceLadderCheckpoint) []string {
	value := item.Quantity
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, p.Max))
	}
	return problems
}

// PriceLadderCheckpointValidator runs every rule of a price ladder checkpoint.
type PriceLadderCheckpointValidator struct {
	Rules []PriceLadderCheckpointRule
}

func (p *PriceLadderCheckpointValidator) Validate(item *PriceLadderCheckpoint) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderCheckpointValidator) RequireValid(item *PriceLadderCheckpoint) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderCheckpointValidator) ValidateAll(items []*PriceLadderCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderCheckpointValidator() *PriceLadderCheckpointValidator {
	return &PriceLadderCheckpointValidator{
		Rules: []PriceLadderCheckpointRule{
			&PriceLadderCheckpointPhoneLengthRule{MaxLength: 16},
			&PriceLadderCheckpointRequiredContactEmailRule{Message: "price ladder checkpoint needs an entry"},
			&PriceLadderCheckpointCodePrefixRule{Prefix: "OPS"},
			&PriceLadderCheckpointQuantityRangeRule{Min: 32, Max: 120},
		},
	}
}

// PriceLadderCheckpointFactor is one step of the price ladder checkpoint calculation.
type PriceLadderCheckpointFactor interface {
	Describe() string
	Adjust(item *PriceLadderCheckpoint, value float64) float64
}

type CapPriceLadderCheckpointAdjuster struct {
	Cap float64
}

var _ PriceLadderCheckpointFactor = (*CapPriceLadderCheckpointAdjuster)(nil)

func (c *CapPriceLadderCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderCheckpointAdjuster) Adjust(item *PriceLadderCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type PercentPriceLadderCheckpointAdjuster struct {
	Percent float64
}

var _ PriceLadderCheckpointFactor = (*PercentPriceLadderCheckpointAdjuster)(nil)

func (p *PercentPriceLadderCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderCheckpointAdjuster) Adjust(item *PriceLadderCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PriceLadderCheckpointCeilingOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderCheckpointFactor = (*PriceLadderCheckpointCeilingOffsetAdjuster)(nil)

func (p *PriceLadderCheckpointCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", p.Weight)
}

func (p *PriceLadderCheckpointCeilingOffsetAdjuster) Adjust(item *PriceLadderCheckpoint, value float64) float64 {
	return value + item.Ceiling*p.Weight
}

type RoundingPriceLadderCheckpointAdjuster struct {
	Step float64
}

var _ PriceLadderCheckpointFactor = (*RoundingPriceLadderCheckpointAdjuster)(nil)

func (r *RoundingPriceLadderCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderCheckpointAdjuster) Adjust(item *PriceLadderCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// PriceLadderCheckpointEngine runs the price ladder checkpoint steps in order and keeps a trace of each.
type PriceLadderCheckpointEngine struct {
	Steps   []PriceLadderCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderCheckpointEngine) Run(item *PriceLadderCheckpoint) float64 {
	current := item.EffectiveTotal()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderCheckpointEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderCheckpointEngine) EvaluateAll(items []*PriceLadderCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceLadderCheckpointEngine() *PriceLadderCheckpointEngine {
	return &PriceLadderCheckpointEngine{
		Steps: []PriceLadderCheckpointFactor{
			&CapPriceLadderCheckpointAdjuster{Cap: 1710.0},
			&PercentPriceLadderCheckpointAdjuster{Percent: -7.4},
			&PriceLadderCheckpointCeilingOffsetAdjuster{Weight: 0.64},
			&RoundingPriceLadderCheckpointAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 59853.5,
	}
}

func PriceLadderCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PriceLadderCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergePriceLadderCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
