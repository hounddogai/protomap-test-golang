// Package cycle holds the dispute cycle records of vendorhub's dispute work, and the rules, stores, and
// calculations around them.
package cycle

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeCycleStatus where a dispute cycle is in its life cycle.
type DisputeCycleStatus string

const (
	DisputeCycleStatusDraft     DisputeCycleStatus = "draft"
	DisputeCycleStatusPending   DisputeCycleStatus = "pending"
	DisputeCycleStatusActive    DisputeCycleStatus = "active"
	DisputeCycleStatusSuspended DisputeCycleStatus = "suspended"
	DisputeCycleStatusClosed    DisputeCycleStatus = "closed"
)

// DisputeCycle is one dispute cycle, with what the planners need to act on it.
type DisputeCycle struct {
	Code         string
	Name         string
	Locale       string
	StoreID      string
	PackSize     int
	Category     string
	ListPrice    float64
	VendorID     string
	Timezone     string
	Cost         float64
	DiscountRate float64
	Status       DisputeCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeCycle) IsTerminal() bool {
	switch d.Status {
	case DisputeCycleStatusClosed:
		return true
	}
	return false
}

func (d *DisputeCycle) CanMoveTo(next DisputeCycleStatus) bool {
	switch d.Status {
	case DisputeCycleStatusDraft:
		return next == DisputeCycleStatusPending
	case DisputeCycleStatusPending:
		return next == DisputeCycleStatusSuspended
	case DisputeCycleStatusActive:
		return next == DisputeCycleStatusSuspended || next == DisputeCycleStatusClosed
	case DisputeCycleStatusSuspended:
		switch next {
		case DisputeCycleStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeCycle) MoveTo(next DisputeCycleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute cycle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeCycle) Label() string {
	return fmt.Sprintf("%v %v", "dispute cycle", d.Code)
}

func (d *DisputeCycle) WeightedValue() float64 {
	return math.Round(float64(d.PackSize)*d.Cost*100) / 100
}

func (d *DisputeCycle) Copy() *DisputeCycle {
	return &DisputeCycle{
		Code:         d.Code,
		Name:         d.Name,
		Locale:       d.Locale,
		StoreID:      d.StoreID,
		PackSize:     d.PackSize,
		Category:     d.Category,
		ListPrice:    d.ListPrice,
		VendorID:     d.VendorID,
		Timezone:     d.Timezone,
		Cost:         d.Cost,
		DiscountRate: d.DiscountRate,
		Status:       d.Status,
	}
}

func (d *DisputeCycle) GroupKey() string {
	return text.Normalize(d.Locale)
}

// NewDisputeCycle starts a dispute cycle in status draft.
func NewDisputeCycle(code string, name string) *DisputeCycle {
	return &DisputeCycle{
		Code:         code,
		Name:         name,
		Locale:       "",
		StoreID:      "",
		PackSize:     0,
		Category:     "",
		ListPrice:    0.0,
		VendorID:     "",
		Timezone:     "",
		Cost:         0.0,
		DiscountRate: 0.0,
		Status:       DisputeCycleStatusDraft,
	}
}

// DisputeCycleRule is a rule a dispute cycle must pass. Check returns its problems, or none.
type DisputeCycleRule interface {
	Check(item *DisputeCycle) []string
}

type DisputeCycleCodePrefixRule struct {
	Prefix string
}

var _ DisputeCycleRule = (*DisputeCycleCodePrefixRule)(nil)

func (d *DisputeCycleCodePrefixRule) Check(item *DisputeCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DisputeCycleNameLengthRule struct {
	MaxLength int
}

var _ DisputeCycleRule = (*DisputeCycleNameLengthRule)(nil)

func (d *DisputeCycleNameLengthRule) Check(item *DisputeCycle) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeCycleRequiredNameRule struct {
	Message string
}

var _ DisputeCycleRule = (*DisputeCycleRequiredNameRule)(nil)

func (d *DisputeCycleRequiredNameRule) Check(item *DisputeCycle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeCycleRequiredCodeRule struct {
	Message string
}

var _ DisputeCycleRule = (*DisputeCycleRequiredCodeRule)(nil)

func (d *DisputeCycleRequiredCodeRule) Check(item *DisputeCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeCycleValidator runs every rule of a dispute cycle.
type DisputeCycleValidator struct {
	Rules []DisputeCycleRule
}

func (d *DisputeCycleValidator) Validate(item *DisputeCycle) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DisputeCycleValidator) RequireValid(item *DisputeCycle) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeCycleValidator) ValidateAll(items []*DisputeCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeCycleValidator() *DisputeCycleValidator {
	return &DisputeCycleValidator{
		Rules: []DisputeCycleRule{
			&DisputeCycleCodePrefixRule{Prefix: "REF"},
			&DisputeCycleNameLengthRule{MaxLength: 3600},
			&DisputeCycleRequiredNameRule{Message: "dispute cycle needs a value"},
			&DisputeCycleRequiredCodeRule{Message: "dispute cycle needs this field"},
		},
	}
}

// DisputeCycleModifier is one step of the dispute cycle calculation.
type DisputeCycleModifier interface {
	Describe() string
	Adjust(item *DisputeCycle, value float64) float64
}

type FlaggedDisputeCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeCycleModifier = (*FlaggedDisputeCycleAdjuster)(nil)

func (f *FlaggedDisputeCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeCycleAdjuster) Adjust(item *DisputeCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredDisputeCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeCycleModifier = (*TieredDisputeCycleAdjuster)(nil)

func (tdca *TieredDisputeCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdca.Bounds))
}

func (tdca *TieredDisputeCycleAdjuster) Adjust(item *DisputeCycle, value float64) float64 {
	for index := range len(tdca.Bounds) {
		if value <= tdca.Bounds[index] && index < len(tdca.Rates) {
			return value * tdca.Rates[index]
		}
	}
	return value
}

type RoundingDisputeCycleAdjuster struct {
	Step float64
}

var _ DisputeCycleModifier = (*RoundingDisputeCycleAdjuster)(nil)

func (r *RoundingDisputeCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeCycleAdjuster) Adjust(item *DisputeCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapDisputeCycleAdjuster struct {
	Cap float64
}

var _ DisputeCycleModifier = (*CapDisputeCycleAdjuster)(nil)

func (c *CapDisputeCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeCycleAdjuster) Adjust(item *DisputeCycle, value float64) float64 {
	return min(value, c.Cap)
}

// DisputeCycleEngine runs the dispute cycle steps in order and keeps a trace of each.
type DisputeCycleEngine struct {
	Steps   []DisputeCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeCycleEngine) Price(item *DisputeCycle) float64 {
	current := item.WeightedValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeCycleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeCycleEngine) EvaluateAll(items []*DisputeCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDisputeCycleEngine(flagsValue *flags.Registry) *DisputeCycleEngine {
	return &DisputeCycleEngine{
		Steps: []DisputeCycleModifier{
			&FlaggedDisputeCycleAdjuster{Flags: flagsValue, Flag: "dispute-cycle-lenient", Percent: -1.3},
			&TieredDisputeCycleAdjuster{
				Bounds: []float64{2328.0, 3821.0, 6536.0},
				Rates:  []float64{1.15, 1.0, 0.85},
			},
			&RoundingDisputeCycleAdjuster{Step: 5.0},
			&CapDisputeCycleAdjuster{Cap: 25381.0},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 63959.1,
	}
}

// DisputeCycleView how screens and exports show a dispute cycle.
type DisputeCycleView struct {
	CodeText     string
	Name         string
	Locale       string
	StoreID      string
	PackSize     string
	CategoryText string
	ListPrice    string
	VendorIDText string
	TimezoneText string
	Cost         string
	DiscountRate string
	StatusLabel  string
}

func ToDisputeCycleView(item *DisputeCycle) *DisputeCycleView {
	return &DisputeCycleView{
		CodeText:     item.Code,
		Name:         item.Name,
		Locale:       item.Locale,
		StoreID:      item.StoreID,
		PackSize:     strconv.Itoa(item.PackSize),
		CategoryText: text.Truncate(item.Category, 120),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		VendorIDText: item.VendorID,
		TimezoneText: text.Truncate(item.Timezone, 64),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeCycleViews(items []*DisputeCycle) []*DisputeCycleView {
	views := []*DisputeCycleView{}
	for _, item := range items {
		views = append(views, ToDisputeCycleView(item))
	}
	return views
}

func SumDisputeCycleView(view *DisputeCycleView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedPackSize) + parsedListPrice + parsedCost, nil
}

// ClassifyDisputeCycle names the band a dispute cycle score falls in.
func ClassifyDisputeCycle(score float64) string {
	if score < 77.4 {
		return "elevated"
	}
	if score < 92.1 {
		return "ok"
	}
	if score < 97.4 {
		return "minimal"
	}
	return "high"
}

func DisputeCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func DisputeCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
