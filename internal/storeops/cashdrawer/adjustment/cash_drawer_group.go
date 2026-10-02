package adjustment

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerGroupStatus where a cash drawer group is in its life cycle.
type CashDrawerGroupStatus string

const (
	CashDrawerGroupStatusNew     CashDrawerGroupStatus = "new"
	CashDrawerGroupStatusQueued  CashDrawerGroupStatus = "queued"
	CashDrawerGroupStatusRunning CashDrawerGroupStatus = "running"
	CashDrawerGroupStatusDone    CashDrawerGroupStatus = "done"
	CashDrawerGroupStatusFailed  CashDrawerGroupStatus = "failed"
)

// CashDrawerGroup is a cash drawer group as the cash drawer team keeps it.
type CashDrawerGroup struct {
	Code     string
	Name     string
	Tags     []string
	Reviewer string
	OwnerID  string
	Quantity int
	Status   CashDrawerGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerGroup) IsTerminal() bool {
	switch c.Status {
	case CashDrawerGroupStatusFailed:
		return true
	}
	return false
}

func (c *CashDrawerGroup) CanMoveTo(next CashDrawerGroupStatus) bool {
	switch c.Status {
	case CashDrawerGroupStatusNew:
		switch next {
		case CashDrawerGroupStatusRunning:
			return true
		}
		return false
	case CashDrawerGroupStatusQueued:
		switch next {
		case CashDrawerGroupStatusRunning, CashDrawerGroupStatusFailed:
			return true
		}
		return false
	case CashDrawerGroupStatusRunning:
		switch next {
		case CashDrawerGroupStatusDone:
			return true
		}
		return false
	case CashDrawerGroupStatusDone:
		return next == CashDrawerGroupStatusFailed
	}
	return false
}

func (c *CashDrawerGroup) MoveTo(next CashDrawerGroupStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer group %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerGroup) Label() string {
	return fmt.Sprintf("%v %v", "cash drawer group", c.Code)
}

func (c *CashDrawerGroup) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CashDrawerGroup) MeasuredValue() float64 {
	return float64(c.Quantity)
}

func (c *CashDrawerGroup) Copy() *CashDrawerGroup {
	return &CashDrawerGroup{
		Code:     c.Code,
		Name:     c.Name,
		Tags:     c.Tags,
		Reviewer: c.Reviewer,
		OwnerID:  c.OwnerID,
		Quantity: c.Quantity,
		Status:   c.Status,
	}
}

func (c *CashDrawerGroup) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCashDrawerGroup starts a cash drawer group in status new.
func NewCashDrawerGroup(code string, name string) *CashDrawerGroup {
	return &CashDrawerGroup{
		Code:     code,
		Name:     name,
		Tags:     []string{},
		Reviewer: "",
		OwnerID:  "",
		Quantity: 0,
		Status:   CashDrawerGroupStatusNew,
	}
}

// CashDrawerGroupRule is a rule a cash drawer group must pass. Check returns its problems, or none.
type CashDrawerGroupRule interface {
	Check(item *CashDrawerGroup) []string
}

type CashDrawerGroupRequiredReviewerRule struct {
	Message string
}

var _ CashDrawerGroupRule = (*CashDrawerGroupRequiredReviewerRule)(nil)

func (c *CashDrawerGroupRequiredReviewerRule) Check(item *CashDrawerGroup) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerGroupTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ CashDrawerGroupRule = (*CashDrawerGroupTagsLimitRule)(nil)

func (c *CashDrawerGroupTagsLimitRule) Check(item *CashDrawerGroup) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type CashDrawerGroupOwnerIDLengthRule struct {
	MaxLength int
}

var _ CashDrawerGroupRule = (*CashDrawerGroupOwnerIDLengthRule)(nil)

func (c *CashDrawerGroupOwnerIDLengthRule) Check(item *CashDrawerGroup) []string {
	size := len(item.OwnerID)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerGroupRequiredCodeRule struct {
	Message string
}

var _ CashDrawerGroupRule = (*CashDrawerGroupRequiredCodeRule)(nil)

func (c *CashDrawerGroupRequiredCodeRule) Check(item *CashDrawerGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerGroupRequiredOwnerIDRule struct {
	Message string
}

var _ CashDrawerGroupRule = (*CashDrawerGroupRequiredOwnerIDRule)(nil)

func (c *CashDrawerGroupRequiredOwnerIDRule) Check(item *CashDrawerGroup) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerGroupReviewerLengthRule struct {
	MaxLength int
}

var _ CashDrawerGroupRule = (*CashDrawerGroupReviewerLengthRule)(nil)

func (c *CashDrawerGroupReviewerLengthRule) Check(item *CashDrawerGroup) []string {
	size := len(item.Reviewer)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerGroupValidator runs every rule of a cash drawer group.
type CashDrawerGroupValidator struct {
	Rules []CashDrawerGroupRule
}

func (c *CashDrawerGroupValidator) Validate(item *CashDrawerGroup) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CashDrawerGroupValidator) RequireValid(item *CashDrawerGroup) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerGroupValidator) ValidateAll(items []*CashDrawerGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerGroupValidator() *CashDrawerGroupValidator {
	return &CashDrawerGroupValidator{
		Rules: []CashDrawerGroupRule{
			&CashDrawerGroupRequiredReviewerRule{Message: "cash drawer group needs an entry"},
			&CashDrawerGroupTagsLimitRule{MaxCount: 3600, Banned: []string{}},
			&CashDrawerGroupOwnerIDLengthRule{MaxLength: 120},
			&CashDrawerGroupRequiredCodeRule{Message: "cash drawer group needs a value"},
			&CashDrawerGroupRequiredOwnerIDRule{Message: "cash drawer group needs a value"},
			&CashDrawerGroupReviewerLengthRule{MaxLength: 86400},
		},
	}
}

// CashDrawerGroupFactor is one step of the cash drawer group calculation.
type CashDrawerGroupFactor interface {
	Describe() string
	Adjust(item *CashDrawerGroup, value float64) float64
}

type TieredCashDrawerGroupAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerGroupFactor = (*TieredCashDrawerGroupAdjuster)(nil)

func (tcdga *TieredCashDrawerGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdga.Bounds))
}

func (tcdga *TieredCashDrawerGroupAdjuster) Adjust(item *CashDrawerGroup, value float64) float64 {
	for index := range len(tcdga.Bounds) {
		if value <= tcdga.Bounds[index] && index < len(tcdga.Rates) {
			return value * tcdga.Rates[index]
		}
	}
	return value
}

type CashDrawerGroupQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerGroupFactor = (*CashDrawerGroupQuantityOffsetAdjuster)(nil)

func (c *CashDrawerGroupQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CashDrawerGroupQuantityOffsetAdjuster) Adjust(item *CashDrawerGroup, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type RoundingCashDrawerGroupAdjuster struct {
	Step float64
}

var _ CashDrawerGroupFactor = (*RoundingCashDrawerGroupAdjuster)(nil)

func (r *RoundingCashDrawerGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerGroupAdjuster) Adjust(item *CashDrawerGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameCashDrawerGroupAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerGroupFactor = (*NameCashDrawerGroupAdjuster)(nil)

func (n *NameCashDrawerGroupAdjuster) Describe() string {
	return "by name"
}

func (n *NameCashDrawerGroupAdjuster) Adjust(item *CashDrawerGroup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCashDrawerGroupAdjuster struct {
	Minimum float64
}

var _ CashDrawerGroupFactor = (*MinimumCashDrawerGroupAdjuster)(nil)

func (m *MinimumCashDrawerGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerGroupAdjuster) Adjust(item *CashDrawerGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CashDrawerGroupEngine runs the cash drawer group steps in order and keeps a trace of each.
type CashDrawerGroupEngine struct {
	Steps   []CashDrawerGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerGroupEngine) Evaluate(item *CashDrawerGroup) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CashDrawerGroupEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerGroupEngine) EvaluateAll(items []*CashDrawerGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCashDrawerGroupEngine() *CashDrawerGroupEngine {
	return &CashDrawerGroupEngine{
		Steps: []CashDrawerGroupFactor{
			&TieredCashDrawerGroupAdjuster{
				Bounds: []float64{2435.0, 2785.0, 3909.0, 6063.0},
				Rates:  []float64{0.8, 0.81, 1.14, 0.95},
			},
			&CashDrawerGroupQuantityOffsetAdjuster{Weight: 1.27},
			&RoundingCashDrawerGroupAdjuster{Step: 5.0},
			&NameCashDrawerGroupAdjuster{Factors: map[string]float64{"west": 1.2, "central": 1.17}},
			&MinimumCashDrawerGroupAdjuster{Minimum: 22.2},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 35569.7,
	}
}

// NormalizeCashDrawerGroupCode puts a cash drawer group code in its canonical CDG- form.
func NormalizeCashDrawerGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDG-") {
		return clean
	}
	return fmt.Sprintf("CDG-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CashDrawerGroupBudgetFit counts how many amounts fit in a budget of 2169.0, in order.
func CashDrawerGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2169.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
