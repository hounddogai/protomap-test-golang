// Package recorditem holds the delisting record records of assortment's delisting work, and the rules,
// stores, and calculations around them.
package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingRecordStatus where a delisting record is in its life cycle.
type DelistingRecordStatus string

const (
	DelistingRecordStatusIdle     DelistingRecordStatus = "idle"
	DelistingRecordStatusWarming  DelistingRecordStatus = "warming"
	DelistingRecordStatusReady    DelistingRecordStatus = "ready"
	DelistingRecordStatusDraining DelistingRecordStatus = "draining"
	DelistingRecordStatusStopped  DelistingRecordStatus = "stopped"
)

// DelistingRecord is one delisting record, with what the planners need to act on it.
type DelistingRecord struct {
	Code      string
	Title     string
	PromoCode string
	Threshold float64
	Budget    float64
	StoreID   string
	EndsAt    int
	Rate      float64
	OwnerID   string
	SKU       string
	UpdatedAt int
	Status    DelistingRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingRecord) IsTerminal() bool {
	switch d.Status {
	case DelistingRecordStatusStopped:
		return true
	}
	return false
}

func (d *DelistingRecord) CanMoveTo(next DelistingRecordStatus) bool {
	switch d.Status {
	case DelistingRecordStatusIdle:
		switch next {
		case DelistingRecordStatusWarming:
			return true
		}
		return false
	case DelistingRecordStatusWarming:
		switch next {
		case DelistingRecordStatusStopped:
			return true
		}
		return false
	case DelistingRecordStatusReady:
		switch next {
		case DelistingRecordStatusDraining, DelistingRecordStatusStopped:
			return true
		}
		return false
	case DelistingRecordStatusDraining:
		switch next {
		case DelistingRecordStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingRecord) MoveTo(next DelistingRecordStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting record %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DelistingRecord) Label() string {
	return fmt.Sprintf("%v %v", "delisting record", d.Code)
}

func (d *DelistingRecord) AdjustedTotal() float64 {
	return math.Round((d.Rate+float64(d.EndsAt))*100) / 100
}

func (d *DelistingRecord) Copy() *DelistingRecord {
	return &DelistingRecord{
		Code:      d.Code,
		Title:     d.Title,
		PromoCode: d.PromoCode,
		Threshold: d.Threshold,
		Budget:    d.Budget,
		StoreID:   d.StoreID,
		EndsAt:    d.EndsAt,
		Rate:      d.Rate,
		OwnerID:   d.OwnerID,
		SKU:       d.SKU,
		UpdatedAt: d.UpdatedAt,
		Status:    d.Status,
	}
}

func (d *DelistingRecord) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDelistingRecord starts a delisting record in status idle.
func NewDelistingRecord(code string, title string) *DelistingRecord {
	return &DelistingRecord{
		Code:      code,
		Title:     title,
		PromoCode: "",
		Threshold: 0.0,
		Budget:    0.0,
		StoreID:   "",
		EndsAt:    0,
		Rate:      0.0,
		OwnerID:   "",
		SKU:       "",
		UpdatedAt: 0,
		Status:    DelistingRecordStatusIdle,
	}
}

// DelistingRecordRule is a rule a delisting record must pass. Check returns its problems, or none.
type DelistingRecordRule interface {
	Check(item *DelistingRecord) []string
}

type DelistingRecordThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingRecordRule = (*DelistingRecordThresholdRangeRule)(nil)

func (d *DelistingRecordThresholdRangeRule) Check(item *DelistingRecord) []string {
	value := item.Threshold
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingRecordRequiredCodeRule struct {
	Message string
}

var _ DelistingRecordRule = (*DelistingRecordRequiredCodeRule)(nil)

func (d *DelistingRecordRequiredCodeRule) Check(item *DelistingRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingRecordRequiredStoreIDRule struct {
	Message string
}

var _ DelistingRecordRule = (*DelistingRecordRequiredStoreIDRule)(nil)

func (d *DelistingRecordRequiredStoreIDRule) Check(item *DelistingRecord) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingRecordRequiredTitleRule struct {
	Message string
}

var _ DelistingRecordRule = (*DelistingRecordRequiredTitleRule)(nil)

func (d *DelistingRecordRequiredTitleRule) Check(item *DelistingRecord) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingRecordRequiredPromoCodeRule struct {
	Message string
}

var _ DelistingRecordRule = (*DelistingRecordRequiredPromoCodeRule)(nil)

func (d *DelistingRecordRequiredPromoCodeRule) Check(item *DelistingRecord) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingRecordStoreIDLengthRule struct {
	MaxLength int
}

var _ DelistingRecordRule = (*DelistingRecordStoreIDLengthRule)(nil)

func (d *DelistingRecordStoreIDLengthRule) Check(item *DelistingRecord) []string {
	size := len(item.StoreID)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingRecordValidator runs every rule of a delisting record.
type DelistingRecordValidator struct {
	Rules []DelistingRecordRule
}

func (d *DelistingRecordValidator) Validate(item *DelistingRecord) []string {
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

func (d *DelistingRecordValidator) RequireValid(item *DelistingRecord) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingRecordValidator) ValidateAll(items []*DelistingRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingRecordValidator() *DelistingRecordValidator {
	return &DelistingRecordValidator{
		Rules: []DelistingRecordRule{
			&DelistingRecordThresholdRangeRule{Min: 7.3, Max: 1548.4},
			&DelistingRecordRequiredCodeRule{Message: "delisting record needs an entry"},
			&DelistingRecordRequiredStoreIDRule{Message: "delisting record needs this field"},
			&DelistingRecordRequiredTitleRule{Message: "delisting record needs a value"},
			&DelistingRecordRequiredPromoCodeRule{Message: "delisting record needs this field"},
			&DelistingRecordStoreIDLengthRule{MaxLength: 86400},
		},
	}
}

// DelistingRecordModifier is one step of the delisting record calculation.
type DelistingRecordModifier interface {
	Describe() string
	Adjust(item *DelistingRecord, value float64) float64
}

type FlaggedDelistingRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingRecordModifier = (*FlaggedDelistingRecordAdjuster)(nil)

func (f *FlaggedDelistingRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingRecordAdjuster) Adjust(item *DelistingRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleDelistingRecordAdjuster struct {
	Factors map[string]float64
}

var _ DelistingRecordModifier = (*TitleDelistingRecordAdjuster)(nil)

func (tdra *TitleDelistingRecordAdjuster) Describe() string {
	return "by title"
}

func (tdra *TitleDelistingRecordAdjuster) Adjust(item *DelistingRecord, value float64) float64 {
	factor, ok := tdra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DelistingRecordEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ DelistingRecordModifier = (*DelistingRecordEndsAtOffsetAdjuster)(nil)

func (d *DelistingRecordEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", d.Weight)
}

func (d *DelistingRecordEndsAtOffsetAdjuster) Adjust(item *DelistingRecord, value float64) float64 {
	return value + float64(item.EndsAt)*d.Weight
}

type TieredDelistingRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingRecordModifier = (*TieredDelistingRecordAdjuster)(nil)

func (tdra *TieredDelistingRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdra.Bounds))
}

func (tdra *TieredDelistingRecordAdjuster) Adjust(item *DelistingRecord, value float64) float64 {
	for index := range len(tdra.Bounds) {
		if value <= tdra.Bounds[index] && index < len(tdra.Rates) {
			return value * tdra.Rates[index]
		}
	}
	return value
}

// DelistingRecordEngine runs the delisting record steps in order and keeps a trace of each.
type DelistingRecordEngine struct {
	Steps   []DelistingRecordModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingRecordEngine) Evaluate(item *DelistingRecord) float64 {
	current := item.AdjustedTotal()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DelistingRecordEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingRecordEngine) EvaluateAll(items []*DelistingRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingRecordEngine(flagsValue *flags.Registry) *DelistingRecordEngine {
	return &DelistingRecordEngine{
		Steps: []DelistingRecordModifier{
			&FlaggedDelistingRecordAdjuster{Flags: flagsValue, Flag: "delisting-record-batched", Percent: -1.8},
			&TitleDelistingRecordAdjuster{Factors: map[string]float64{"north": 1.21, "online": 0.75}},
			&DelistingRecordEndsAtOffsetAdjuster{Weight: 0.09},
			&TieredDelistingRecordAdjuster{Bounds: []float64{1497.0, 9663.0}, Rates: []float64{1.1, 1.06}},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 97657.9,
	}
}

func DelistingRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func MergeDelistingRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeDelistingRecord runs the default retry policy against a probe that succeeds late.
func ProbeDelistingRecord() int {
	policy := retry.DefaultPolicy("delisting-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DelistingRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
