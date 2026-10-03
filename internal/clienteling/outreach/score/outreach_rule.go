package score

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachRuleStatus where a outreach rule is in its life cycle.
type OutreachRuleStatus string

const (
	OutreachRuleStatusRequested OutreachRuleStatus = "requested"
	OutreachRuleStatusGranted   OutreachRuleStatus = "granted"
	OutreachRuleStatusRevoked   OutreachRuleStatus = "revoked"
	OutreachRuleStatusExpired   OutreachRuleStatus = "expired"
)

// OutreachRule is a outreach rule as the outreach team keeps it.
type OutreachRule struct {
	Code         string
	Title        string
	Category     string
	OwnerID      string
	Checksum     string
	ExpiresAt    int
	ReorderPoint int
	StartsAt     int
	Status       OutreachRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachRule) IsTerminal() bool {
	switch o.Status {
	case OutreachRuleStatusExpired:
		return true
	}
	return false
}

func (o *OutreachRule) CanMoveTo(next OutreachRuleStatus) bool {
	switch o.Status {
	case OutreachRuleStatusRequested:
		return next == OutreachRuleStatusExpired
	case OutreachRuleStatusGranted:
		return next == OutreachRuleStatusRevoked || next == OutreachRuleStatusExpired
	case OutreachRuleStatusRevoked:
		return next == OutreachRuleStatusExpired
	}
	return false
}

func (o *OutreachRule) MoveTo(next OutreachRuleStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach rule %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachRule) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OutreachRule) WeightedExposure() float64 {
	return math.Round(float64(o.ExpiresAt)*float64(o.StartsAt)*100) / 100
}

func (o *OutreachRule) Copy() *OutreachRule {
	return &OutreachRule{
		Code:         o.Code,
		Title:        o.Title,
		Category:     o.Category,
		OwnerID:      o.OwnerID,
		Checksum:     o.Checksum,
		ExpiresAt:    o.ExpiresAt,
		ReorderPoint: o.ReorderPoint,
		StartsAt:     o.StartsAt,
		Status:       o.Status,
	}
}

func (o *OutreachRule) GroupKey() string {
	return text.Normalize(o.Category)
}

// NewOutreachRule starts a outreach rule in status requested.
func NewOutreachRule(code string, title string) *OutreachRule {
	return &OutreachRule{
		Code:         code,
		Title:        title,
		Category:     "",
		OwnerID:      "",
		Checksum:     "",
		ExpiresAt:    0,
		ReorderPoint: 0,
		StartsAt:     0,
		Status:       OutreachRuleStatusRequested,
	}
}

// OutreachRuleRule is a rule a outreach rule must pass. Check returns its problems, or none.
type OutreachRuleRule interface {
	Check(item *OutreachRule) []string
}

type OutreachRuleOwnerIDLengthRule struct {
	MaxLength int
}

var _ OutreachRuleRule = (*OutreachRuleOwnerIDLengthRule)(nil)

func (o *OutreachRuleOwnerIDLengthRule) Check(item *OutreachRule) []string {
	size := len(item.OwnerID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachRuleReorderPointRangeRule struct {
	Min int
	Max int
}

var _ OutreachRuleRule = (*OutreachRuleReorderPointRangeRule)(nil)

func (o *OutreachRuleReorderPointRangeRule) Check(item *OutreachRule) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachRuleRequiredOwnerIDRule struct {
	Message string
}

var _ OutreachRuleRule = (*OutreachRuleRequiredOwnerIDRule)(nil)

func (o *OutreachRuleRequiredOwnerIDRule) Check(item *OutreachRule) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachRuleValidator runs every rule of a outreach rule.
type OutreachRuleValidator struct {
	Rules []OutreachRuleRule
}

func (o *OutreachRuleValidator) Validate(item *OutreachRule) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachRuleValidator) RequireValid(item *OutreachRule) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachRuleValidator) ValidateAll(items []*OutreachRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachRuleValidator() *OutreachRuleValidator {
	return &OutreachRuleValidator{
		Rules: []OutreachRuleRule{
			&OutreachRuleOwnerIDLengthRule{MaxLength: 80},
			&OutreachRuleReorderPointRangeRule{Min: 32, Max: 1000},
			&OutreachRuleRequiredOwnerIDRule{Message: "outreach rule needs a value"},
		},
	}
}

// OutreachRuleFactor is one step of the outreach rule calculation.
type OutreachRuleFactor interface {
	Describe() string
	Adjust(item *OutreachRule, value float64) float64
}

type MinimumOutreachRuleAdjuster struct {
	Minimum float64
}

var _ OutreachRuleFactor = (*MinimumOutreachRuleAdjuster)(nil)

func (m *MinimumOutreachRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachRuleAdjuster) Adjust(item *OutreachRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapOutreachRuleAdjuster struct {
	Cap float64
}

var _ OutreachRuleFactor = (*CapOutreachRuleAdjuster)(nil)

func (c *CapOutreachRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachRuleAdjuster) Adjust(item *OutreachRule, value float64) float64 {
	return min(value, c.Cap)
}

type OutreachRuleExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ OutreachRuleFactor = (*OutreachRuleExpiresAtOffsetAdjuster)(nil)

func (o *OutreachRuleExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", o.Weight)
}

func (o *OutreachRuleExpiresAtOffsetAdjuster) Adjust(item *OutreachRule, value float64) float64 {
	return value + float64(item.ExpiresAt)*o.Weight
}

type RoundingOutreachRuleAdjuster struct {
	Step float64
}

var _ OutreachRuleFactor = (*RoundingOutreachRuleAdjuster)(nil)

func (r *RoundingOutreachRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachRuleAdjuster) Adjust(item *OutreachRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategoryOutreachRuleAdjuster struct {
	Factors map[string]float64
}

var _ OutreachRuleFactor = (*CategoryOutreachRuleAdjuster)(nil)

func (c *CategoryOutreachRuleAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryOutreachRuleAdjuster) Adjust(item *OutreachRule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentOutreachRuleAdjuster struct {
	Percent float64
}

var _ OutreachRuleFactor = (*PercentOutreachRuleAdjuster)(nil)

func (p *PercentOutreachRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachRuleAdjuster) Adjust(item *OutreachRule, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OutreachRuleEngine runs the outreach rule steps in order and keeps a trace of each.
type OutreachRuleEngine struct {
	Steps   []OutreachRuleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachRuleEngine) Evaluate(item *OutreachRule) float64 {
	current := item.WeightedExposure()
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

func (o *OutreachRuleEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachRuleEngine) EvaluateAll(items []*OutreachRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOutreachRuleEngine() *OutreachRuleEngine {
	return &OutreachRuleEngine{
		Steps: []OutreachRuleFactor{
			&MinimumOutreachRuleAdjuster{Minimum: 31.7},
			&CapOutreachRuleAdjuster{Cap: 10930.0},
			&OutreachRuleExpiresAtOffsetAdjuster{Weight: 0.76},
			&RoundingOutreachRuleAdjuster{Step: 1.0},
			&CategoryOutreachRuleAdjuster{Factors: map[string]float64{"online": 1.32, "south": 1.37}},
			&PercentOutreachRuleAdjuster{Percent: -3.1},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 48125.2,
	}
}

// ClassifyOutreachRule names the band a outreach rule score falls in.
func ClassifyOutreachRule(scoreValue float64) string {
	if scoreValue < 10.3 {
		return "critical"
	}
	if scoreValue < 24.4 {
		return "low"
	}
	if scoreValue < 50.1 {
		return "high"
	}
	if scoreValue < 55.0 {
		return "elevated"
	}
	return "minimal"
}

func MergeOutreachRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OutreachRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
