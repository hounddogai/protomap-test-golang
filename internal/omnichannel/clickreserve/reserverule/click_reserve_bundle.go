package reserverule

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveBundleStatus where a click reserve bundle is in its life cycle.
type ClickReserveBundleStatus string

const (
	ClickReserveBundleStatusRequested ClickReserveBundleStatus = "requested"
	ClickReserveBundleStatusGranted   ClickReserveBundleStatus = "granted"
	ClickReserveBundleStatusRevoked   ClickReserveBundleStatus = "revoked"
	ClickReserveBundleStatusExpired   ClickReserveBundleStatus = "expired"
)

// ClickReserveBundle is the record of a click reserve bundle and its current status.
type ClickReserveBundle struct {
	Code     string
	Name     string
	Summary  string
	OwnerID  string
	Approved bool
	StoreID  string
	SKU      string
	Currency string
	Brand    string
	Amount   float64
	Status   ClickReserveBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveBundle) IsTerminal() bool {
	switch c.Status {
	case ClickReserveBundleStatusExpired:
		return true
	}
	return false
}

func (c *ClickReserveBundle) CanMoveTo(next ClickReserveBundleStatus) bool {
	switch c.Status {
	case ClickReserveBundleStatusRequested:
		return next == ClickReserveBundleStatusExpired
	case ClickReserveBundleStatusGranted:
		switch next {
		case ClickReserveBundleStatusRevoked, ClickReserveBundleStatusExpired:
			return true
		}
		return false
	case ClickReserveBundleStatusRevoked:
		return next == ClickReserveBundleStatusExpired
	}
	return false
}

func (c *ClickReserveBundle) MoveTo(next ClickReserveBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveBundle) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *ClickReserveBundle) MeasuredValue() float64 {
	return c.Amount
}

func (c *ClickReserveBundle) Copy() *ClickReserveBundle {
	return &ClickReserveBundle{
		Code:     c.Code,
		Name:     c.Name,
		Summary:  c.Summary,
		OwnerID:  c.OwnerID,
		Approved: c.Approved,
		StoreID:  c.StoreID,
		SKU:      c.SKU,
		Currency: c.Currency,
		Brand:    c.Brand,
		Amount:   c.Amount,
		Status:   c.Status,
	}
}

func (c *ClickReserveBundle) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClickReserveBundle starts a click reserve bundle in status requested.
func NewClickReserveBundle(code string, name string) *ClickReserveBundle {
	return &ClickReserveBundle{
		Code:     code,
		Name:     name,
		Summary:  "",
		OwnerID:  "",
		Approved: false,
		StoreID:  "",
		SKU:      "",
		Currency: "",
		Brand:    "",
		Amount:   0.0,
		Status:   ClickReserveBundleStatusRequested,
	}
}

// ClickReserveBundleRule is a rule a click reserve bundle must pass. Check returns its problems, or none.
type ClickReserveBundleRule interface {
	Check(item *ClickReserveBundle) []string
}

type ClickReserveBundleRequiredSummaryRule struct {
	Message string
}

var _ ClickReserveBundleRule = (*ClickReserveBundleRequiredSummaryRule)(nil)

func (c *ClickReserveBundleRequiredSummaryRule) Check(item *ClickReserveBundle) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveBundleCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveBundleRule = (*ClickReserveBundleCodePrefixRule)(nil)

func (c *ClickReserveBundleCodePrefixRule) Check(item *ClickReserveBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveBundleNameLengthRule struct {
	MaxLength int
}

var _ ClickReserveBundleRule = (*ClickReserveBundleNameLengthRule)(nil)

func (c *ClickReserveBundleNameLengthRule) Check(item *ClickReserveBundle) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveBundleSummaryLengthRule struct {
	MaxLength int
}

var _ ClickReserveBundleRule = (*ClickReserveBundleSummaryLengthRule)(nil)

func (c *ClickReserveBundleSummaryLengthRule) Check(item *ClickReserveBundle) []string {
	size := len(item.Summary)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveBundleRequiredCodeRule struct {
	Message string
}

var _ ClickReserveBundleRule = (*ClickReserveBundleRequiredCodeRule)(nil)

func (c *ClickReserveBundleRequiredCodeRule) Check(item *ClickReserveBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClickReserveBundleValidator runs every rule of a click reserve bundle.
type ClickReserveBundleValidator struct {
	Rules []ClickReserveBundleRule
}

func (c *ClickReserveBundleValidator) Validate(item *ClickReserveBundle) []string {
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

func (c *ClickReserveBundleValidator) RequireValid(item *ClickReserveBundle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveBundleValidator) ValidateAll(items []*ClickReserveBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveBundleValidator() *ClickReserveBundleValidator {
	return &ClickReserveBundleValidator{
		Rules: []ClickReserveBundleRule{
			&ClickReserveBundleRequiredSummaryRule{Message: "click reserve bundle needs this field"},
			&ClickReserveBundleCodePrefixRule{Prefix: "X"},
			&ClickReserveBundleNameLengthRule{MaxLength: 3600},
			&ClickReserveBundleSummaryLengthRule{MaxLength: 255},
			&ClickReserveBundleRequiredCodeRule{Message: "click reserve bundle needs a value"},
		},
	}
}

// ClickReserveBundleStep is one step of the click reserve bundle calculation.
type ClickReserveBundleStep interface {
	Describe() string
	Adjust(item *ClickReserveBundle, value float64) float64
}

type MinimumClickReserveBundleAdjuster struct {
	Minimum float64
}

var _ ClickReserveBundleStep = (*MinimumClickReserveBundleAdjuster)(nil)

func (m *MinimumClickReserveBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClickReserveBundleAdjuster) Adjust(item *ClickReserveBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentClickReserveBundleAdjuster struct {
	Percent float64
}

var _ ClickReserveBundleStep = (*PercentClickReserveBundleAdjuster)(nil)

func (p *PercentClickReserveBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveBundleAdjuster) Adjust(item *ClickReserveBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameClickReserveBundleAdjuster struct {
	Factors map[string]float64
}

var _ ClickReserveBundleStep = (*NameClickReserveBundleAdjuster)(nil)

func (n *NameClickReserveBundleAdjuster) Describe() string {
	return "by name"
}

func (n *NameClickReserveBundleAdjuster) Adjust(item *ClickReserveBundle, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapClickReserveBundleAdjuster struct {
	Cap float64
}

var _ ClickReserveBundleStep = (*CapClickReserveBundleAdjuster)(nil)

func (c *CapClickReserveBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveBundleAdjuster) Adjust(item *ClickReserveBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredClickReserveBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveBundleStep = (*TieredClickReserveBundleAdjuster)(nil)

func (tcrba *TieredClickReserveBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrba.Bounds))
}

func (tcrba *TieredClickReserveBundleAdjuster) Adjust(item *ClickReserveBundle, value float64) float64 {
	for index := range len(tcrba.Bounds) {
		if value <= tcrba.Bounds[index] && index < len(tcrba.Rates) {
			return value * tcrba.Rates[index]
		}
	}
	return value
}

// ClickReserveBundleEngine runs the click reserve bundle steps in order and keeps a trace of each.
type ClickReserveBundleEngine struct {
	Steps   []ClickReserveBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveBundleEngine) Run(item *ClickReserveBundle) float64 {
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

func (c *ClickReserveBundleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveBundleEngine) EvaluateAll(items []*ClickReserveBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultClickReserveBundleEngine() *ClickReserveBundleEngine {
	return &ClickReserveBundleEngine{
		Steps: []ClickReserveBundleStep{
			&MinimumClickReserveBundleAdjuster{Minimum: 4.5},
			&PercentClickReserveBundleAdjuster{Percent: 23.5},
			&NameClickReserveBundleAdjuster{Factors: map[string]float64{"north": 1.2, "east": 1.2}},
			&CapClickReserveBundleAdjuster{Cap: 47079.0},
			&TieredClickReserveBundleAdjuster{
				Bounds: []float64{2250.0, 4979.0, 9471.0},
				Rates:  []float64{0.87, 0.94, 1.09},
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 83377.9,
	}
}

// ClassifyClickReserveBundle names the band a click reserve bundle score falls in.
func ClassifyClickReserveBundle(score float64) string {
	if score < 4.7 {
		return "minimal"
	}
	if score < 31.1 {
		return "elevated"
	}
	if score < 51.8 {
		return "watch"
	}
	if score < 85.3 {
		return "low"
	}
	return "high"
}

func ClickReserveBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeClickReserveBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClickReserveBundleBudgetFit counts how many amounts fit in a budget of 82790.0, in order.
func ClickReserveBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82790.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
