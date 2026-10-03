// Package slot holds the demand slot records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package slot

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandSlotStatus where a demand slot is in its life cycle.
type DemandSlotStatus string

const (
	DemandSlotStatusCreated   DemandSlotStatus = "created"
	DemandSlotStatusValidated DemandSlotStatus = "validated"
	DemandSlotStatusPublished DemandSlotStatus = "published"
	DemandSlotStatusRetired   DemandSlotStatus = "retired"
)

// DemandSlot is a demand slot. Its code is unique within a tenant.
type DemandSlot struct {
	Code      string
	Name      string
	Revision  int
	Limit     int
	StartsAt  int
	ListPrice float64
	Ratio     float64
	Tags      []string
	Summary   string
	Status    DemandSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandSlot) IsTerminal() bool {
	switch d.Status {
	case DemandSlotStatusRetired:
		return true
	}
	return false
}

func (d *DemandSlot) CanMoveTo(next DemandSlotStatus) bool {
	switch d.Status {
	case DemandSlotStatusCreated:
		return next == DemandSlotStatusRetired
	case DemandSlotStatusValidated:
		switch next {
		case DemandSlotStatusPublished, DemandSlotStatusRetired:
			return true
		}
		return false
	case DemandSlotStatusPublished:
		return next == DemandSlotStatusRetired
	}
	return false
}

func (d *DemandSlot) MoveTo(next DemandSlotStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand slot %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.StartsAt = int(time.Now().Unix())
	d.Revision += 1
	return nil
}

func (d *DemandSlot) Label() string {
	return fmt.Sprintf("%v %v", "demand slot", d.Code)
}

func (d *DemandSlot) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DemandSlot) AdjustedValue() float64 {
	return math.Round((d.ListPrice-float64(d.Revision))*100) / 100
}

func (d *DemandSlot) Copy() *DemandSlot {
	return &DemandSlot{
		Code:      d.Code,
		Name:      d.Name,
		Revision:  d.Revision,
		Limit:     d.Limit,
		StartsAt:  d.StartsAt,
		ListPrice: d.ListPrice,
		Ratio:     d.Ratio,
		Tags:      d.Tags,
		Summary:   d.Summary,
		Status:    d.Status,
	}
}

func (d *DemandSlot) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDemandSlot starts a demand slot in status created.
func NewDemandSlot(code string, name string) *DemandSlot {
	return &DemandSlot{
		Code:      code,
		Name:      name,
		Revision:  0,
		Limit:     0,
		StartsAt:  0,
		ListPrice: 0.0,
		Ratio:     0.0,
		Tags:      []string{},
		Summary:   "",
		Status:    DemandSlotStatusCreated,
	}
}

// DemandSlotRule is a rule a demand slot must pass. Check returns its problems, or none.
type DemandSlotRule interface {
	Check(item *DemandSlot) []string
}

type DemandSlotStartsAtRangeRule struct {
	Min int
	Max int
}

var _ DemandSlotRule = (*DemandSlotStartsAtRangeRule)(nil)

func (d *DemandSlotStartsAtRangeRule) Check(item *DemandSlot) []string {
	value := item.StartsAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandSlotRevisionRangeRule struct {
	Min int
	Max int
}

var _ DemandSlotRule = (*DemandSlotRevisionRangeRule)(nil)

func (d *DemandSlotRevisionRangeRule) Check(item *DemandSlot) []string {
	value := item.Revision
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandSlotListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ DemandSlotRule = (*DemandSlotListPriceRangeRule)(nil)

func (d *DemandSlotListPriceRangeRule) Check(item *DemandSlot) []string {
	value := item.ListPrice
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandSlotRequiredCodeRule struct {
	Message string
}

var _ DemandSlotRule = (*DemandSlotRequiredCodeRule)(nil)

func (d *DemandSlotRequiredCodeRule) Check(item *DemandSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DemandSlotValidator runs every rule of a demand slot.
type DemandSlotValidator struct {
	Rules []DemandSlotRule
}

func (d *DemandSlotValidator) Validate(item *DemandSlot) []string {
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

func (d *DemandSlotValidator) RequireValid(item *DemandSlot) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandSlotValidator) ValidateAll(items []*DemandSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandSlotValidator() *DemandSlotValidator {
	return &DemandSlotValidator{
		Rules: []DemandSlotRule{
			&DemandSlotStartsAtRangeRule{Min: 64, Max: 80},
			&DemandSlotRevisionRangeRule{Min: 80, Max: 255},
			&DemandSlotListPriceRangeRule{Min: 8.4, Max: 4372.4},
			&DemandSlotRequiredCodeRule{Message: "demand slot needs this field"},
		},
	}
}

// DemandSlotAdjuster is one step of the demand slot calculation.
type DemandSlotAdjuster interface {
	Describe() string
	Adjust(item *DemandSlot, value float64) float64
}

type CapDemandSlotAdjuster struct {
	Cap float64
}

var _ DemandSlotAdjuster = (*CapDemandSlotAdjuster)(nil)

func (c *CapDemandSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandSlotAdjuster) Adjust(item *DemandSlot, value float64) float64 {
	return min(value, c.Cap)
}

type DemandSlotRatioOffsetAdjuster struct {
	Weight float64
}

var _ DemandSlotAdjuster = (*DemandSlotRatioOffsetAdjuster)(nil)

func (d *DemandSlotRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", d.Weight)
}

func (d *DemandSlotRatioOffsetAdjuster) Adjust(item *DemandSlot, value float64) float64 {
	return value + item.Ratio*d.Weight
}

type FlaggedDemandSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandSlotAdjuster = (*FlaggedDemandSlotAdjuster)(nil)

func (f *FlaggedDemandSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandSlotAdjuster) Adjust(item *DemandSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DemandSlotEngine runs the demand slot steps in order and keeps a trace of each.
type DemandSlotEngine struct {
	Steps   []DemandSlotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandSlotEngine) Run(item *DemandSlot) float64 {
	current := item.AdjustedValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandSlotEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandSlotEngine) EvaluateAll(items []*DemandSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDemandSlotEngine(flagsValue *flags.Registry) *DemandSlotEngine {
	return &DemandSlotEngine{
		Steps: []DemandSlotAdjuster{
			&CapDemandSlotAdjuster{Cap: 21231.0},
			&DemandSlotRatioOffsetAdjuster{Weight: 1.03},
			&FlaggedDemandSlotAdjuster{Flags: flagsValue, Flag: "demand-slot-seasonal", Percent: 8.8},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 67718.5,
	}
}

// DemandSlotView how screens and exports show a demand slot.
type DemandSlotView struct {
	CodeText    string
	Name        string
	Revision    string
	Limit       string
	StartsAt    string
	ListPrice   string
	Ratio       string
	SummaryText string
	StatusLabel string
}

func ToDemandSlotView(item *DemandSlot) *DemandSlotView {
	return &DemandSlotView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 80),
		Revision:    strconv.Itoa(item.Revision),
		Limit:       strconv.Itoa(item.Limit),
		StartsAt:    strconv.Itoa(item.StartsAt),
		ListPrice:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SummaryText: item.Summary,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDemandSlotViews(items []*DemandSlot) []*DemandSlotView {
	views := []*DemandSlotView{}
	for _, item := range items {
		views = append(views, ToDemandSlotView(item))
	}
	return views
}

func SumDemandSlotView(view *DemandSlotView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedRevision) + float64(parsedLimit) + float64(parsedStartsAt), nil
}

// ClassifyDemandSlot names the band a demand slot score falls in.
func ClassifyDemandSlot(score float64) string {
	if score < 6.8 {
		return "ok"
	}
	if score < 42.5 {
		return "watch"
	}
	if score < 85.8 {
		return "medium"
	}
	return "critical"
}

func DemandSlotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// DemandSlotBudgetFit counts how many amounts fit in a budget of 73040.0, in order.
func DemandSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 73040.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
