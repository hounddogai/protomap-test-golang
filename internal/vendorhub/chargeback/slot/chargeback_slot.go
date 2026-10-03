// Package slot holds the chargeback slot records of vendorhub's chargeback work, and the rules, stores, and
// calculations around them.
package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackSlotStatus where a chargeback slot is in its life cycle.
type ChargebackSlotStatus string

const (
	ChargebackSlotStatusRequested ChargebackSlotStatus = "requested"
	ChargebackSlotStatusGranted   ChargebackSlotStatus = "granted"
	ChargebackSlotStatusRevoked   ChargebackSlotStatus = "revoked"
	ChargebackSlotStatusExpired   ChargebackSlotStatus = "expired"
)

// ChargebackSlot is a chargeback slot. Its code is unique within a tenant.
type ChargebackSlot struct {
	Code         string
	Label        string
	Active       bool
	UpdatedAt    int
	UnitPrice    float64
	Country      string
	Notes        string
	TaxCode      string
	ContactEmail string
	Maximum      float64
	Score        float64
	Status       ChargebackSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackSlot) IsTerminal() bool {
	switch c.Status {
	case ChargebackSlotStatusExpired:
		return true
	}
	return false
}

func (c *ChargebackSlot) CanMoveTo(next ChargebackSlotStatus) bool {
	switch c.Status {
	case ChargebackSlotStatusRequested:
		return next == ChargebackSlotStatusGranted || next == ChargebackSlotStatusRevoked
	case ChargebackSlotStatusGranted:
		return next == ChargebackSlotStatusRevoked
	case ChargebackSlotStatusRevoked:
		return next == ChargebackSlotStatusExpired
	}
	return false
}

func (c *ChargebackSlot) MoveTo(next ChargebackSlotStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback slot %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackSlot) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ChargebackSlot) NetVolume() float64 {
	return math.Round((c.Maximum-float64(c.UpdatedAt))*100) / 100
}

func (c *ChargebackSlot) Copy() *ChargebackSlot {
	return &ChargebackSlot{
		Code:         c.Code,
		Label:        c.Label,
		Active:       c.Active,
		UpdatedAt:    c.UpdatedAt,
		UnitPrice:    c.UnitPrice,
		Country:      c.Country,
		Notes:        c.Notes,
		TaxCode:      c.TaxCode,
		ContactEmail: c.ContactEmail,
		Maximum:      c.Maximum,
		Score:        c.Score,
		Status:       c.Status,
	}
}

func (c *ChargebackSlot) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewChargebackSlot starts a chargeback slot in status requested.
func NewChargebackSlot(code string, label string) *ChargebackSlot {
	return &ChargebackSlot{
		Code:         code,
		Label:        label,
		Active:       false,
		UpdatedAt:    0,
		UnitPrice:    0.0,
		Country:      "",
		Notes:        "",
		TaxCode:      "",
		ContactEmail: "",
		Maximum:      0.0,
		Score:        0.0,
		Status:       ChargebackSlotStatusRequested,
	}
}

// ChargebackSlotModifier is one step of the chargeback slot calculation.
type ChargebackSlotModifier interface {
	Describe() string
	Adjust(item *ChargebackSlot, value float64) float64
}

type CapChargebackSlotAdjuster struct {
	Cap float64
}

var _ ChargebackSlotModifier = (*CapChargebackSlotAdjuster)(nil)

func (c *CapChargebackSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackSlotAdjuster) Adjust(item *ChargebackSlot, value float64) float64 {
	return min(value, c.Cap)
}

type PercentChargebackSlotAdjuster struct {
	Percent float64
}

var _ ChargebackSlotModifier = (*PercentChargebackSlotAdjuster)(nil)

func (p *PercentChargebackSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackSlotAdjuster) Adjust(item *ChargebackSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChargebackSlotMaximumOffsetAdjuster struct {
	Weight float64
}

var _ ChargebackSlotModifier = (*ChargebackSlotMaximumOffsetAdjuster)(nil)

func (c *ChargebackSlotMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", c.Weight)
}

func (c *ChargebackSlotMaximumOffsetAdjuster) Adjust(item *ChargebackSlot, value float64) float64 {
	return value + item.Maximum*c.Weight
}

type TieredChargebackSlotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackSlotModifier = (*TieredChargebackSlotAdjuster)(nil)

func (tcsa *TieredChargebackSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcsa.Bounds))
}

func (tcsa *TieredChargebackSlotAdjuster) Adjust(item *ChargebackSlot, value float64) float64 {
	for index := range len(tcsa.Bounds) {
		if value <= tcsa.Bounds[index] && index < len(tcsa.Rates) {
			return value * tcsa.Rates[index]
		}
	}
	return value
}

type CountryChargebackSlotAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackSlotModifier = (*CountryChargebackSlotAdjuster)(nil)

func (c *CountryChargebackSlotAdjuster) Describe() string {
	return "by country"
}

func (c *CountryChargebackSlotAdjuster) Adjust(item *ChargebackSlot, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingChargebackSlotAdjuster struct {
	Step float64
}

var _ ChargebackSlotModifier = (*RoundingChargebackSlotAdjuster)(nil)

func (r *RoundingChargebackSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackSlotAdjuster) Adjust(item *ChargebackSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ChargebackSlotEngine runs the chargeback slot steps in order and keeps a trace of each.
type ChargebackSlotEngine struct {
	Steps   []ChargebackSlotModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackSlotEngine) Evaluate(item *ChargebackSlot) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackSlotEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackSlotEngine) EvaluateAll(items []*ChargebackSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultChargebackSlotEngine() *ChargebackSlotEngine {
	return &ChargebackSlotEngine{
		Steps: []ChargebackSlotModifier{
			&CapChargebackSlotAdjuster{Cap: 26939.0},
			&PercentChargebackSlotAdjuster{Percent: -9.9},
			&ChargebackSlotMaximumOffsetAdjuster{Weight: 1.68},
			&TieredChargebackSlotAdjuster{
				Bounds: []float64{1571.0, 3627.0, 7297.0},
				Rates:  []float64{1.14, 1.17, 0.81},
			},
			&CountryChargebackSlotAdjuster{Factors: map[string]float64{"retail": 0.94}},
			&RoundingChargebackSlotAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.8,
		Ceiling: 29744.3,
	}
}

// ChargebackSlotView how screens and exports show a chargeback slot.
type ChargebackSlotView struct {
	Code          string
	LabelText     string
	ActiveText    string
	UpdatedAtText string
	UnitPrice     string
	Country       string
	Notes         string
	TaxCodeText   string
	ContactEmail  string
	Maximum       string
	ScoreText     string
	StatusLabel   string
}

func ToChargebackSlotView(item *ChargebackSlot) *ChargebackSlotView {
	return &ChargebackSlotView{
		Code:          item.Code,
		LabelText:     item.Label,
		ActiveText:    fmt.Sprintf("%v", item.Active),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		UnitPrice:     strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Country:       text.Truncate(item.Country, 64),
		Notes:         item.Notes,
		TaxCodeText:   item.TaxCode,
		ContactEmail:  text.Truncate(item.ContactEmail, 120),
		Maximum:       strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackSlotViews(items []*ChargebackSlot) []*ChargebackSlotView {
	views := []*ChargebackSlotView{}
	for _, item := range items {
		views = append(views, ToChargebackSlotView(item))
	}
	return views
}

func SumChargebackSlotView(view *ChargebackSlotView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedUnitPrice + parsedMaximum, nil
}

func ChargebackSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ProbeChargebackSlot runs the default retry policy against a probe that succeeds late.
func ProbeChargebackSlot() int {
	policy := retry.DefaultPolicy("chargeback-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ChargebackSlotBudgetFit counts how many amounts fit in a budget of 74532.0, in order.
func ChargebackSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74532.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeChargebackSlotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
