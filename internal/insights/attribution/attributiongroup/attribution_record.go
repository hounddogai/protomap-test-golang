package attributiongroup

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionRecordStatus where a attribution record is in its life cycle.
type AttributionRecordStatus string

const (
	AttributionRecordStatusIdle     AttributionRecordStatus = "idle"
	AttributionRecordStatusWarming  AttributionRecordStatus = "warming"
	AttributionRecordStatusReady    AttributionRecordStatus = "ready"
	AttributionRecordStatusDraining AttributionRecordStatus = "draining"
	AttributionRecordStatusStopped  AttributionRecordStatus = "stopped"
)

// AttributionRecord is a attribution record. Its code is unique within a tenant.
type AttributionRecord struct {
	Code       string
	Name       string
	Ratio      float64
	FloorValue float64
	Region     string
	Limit      int
	Timezone   string
	StoreID    string
	CreatedAt  int
	Status     AttributionRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionRecord) IsTerminal() bool {
	switch a.Status {
	case AttributionRecordStatusStopped:
		return true
	}
	return false
}

func (a *AttributionRecord) CanMoveTo(next AttributionRecordStatus) bool {
	switch a.Status {
	case AttributionRecordStatusIdle:
		return next == AttributionRecordStatusDraining || next == AttributionRecordStatusStopped
	case AttributionRecordStatusWarming:
		switch next {
		case AttributionRecordStatusStopped:
			return true
		}
		return false
	case AttributionRecordStatusReady:
		return next == AttributionRecordStatusDraining || next == AttributionRecordStatusStopped
	case AttributionRecordStatusDraining:
		return next == AttributionRecordStatusStopped
	}
	return false
}

func (a *AttributionRecord) MoveTo(next AttributionRecordStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution record %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AttributionRecord) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Name)
}

func (a *AttributionRecord) WeightedExposure() float64 {
	return math.Round((a.Ratio-float64(a.CreatedAt))*100) / 100
}

func (a *AttributionRecord) Copy() *AttributionRecord {
	return &AttributionRecord{
		Code:       a.Code,
		Name:       a.Name,
		Ratio:      a.Ratio,
		FloorValue: a.FloorValue,
		Region:     a.Region,
		Limit:      a.Limit,
		Timezone:   a.Timezone,
		StoreID:    a.StoreID,
		CreatedAt:  a.CreatedAt,
		Status:     a.Status,
	}
}

func (a *AttributionRecord) GroupKey() string {
	return text.Normalize(a.Region)
}

// NewAttributionRecord starts a attribution record in status idle.
func NewAttributionRecord(code string, name string) *AttributionRecord {
	return &AttributionRecord{
		Code:       code,
		Name:       name,
		Ratio:      0.0,
		FloorValue: 0.0,
		Region:     "",
		Limit:      0,
		Timezone:   "",
		StoreID:    "",
		CreatedAt:  0,
		Status:     AttributionRecordStatusIdle,
	}
}

// AttributionRecordRule is a rule a attribution record must pass. Check returns its problems, or none.
type AttributionRecordRule interface {
	Check(item *AttributionRecord) []string
}

type AttributionRecordAllowedNameRule struct {
	Allowed []string
}

var _ AttributionRecordRule = (*AttributionRecordAllowedNameRule)(nil)

func (a *AttributionRecordAllowedNameRule) Check(item *AttributionRecord) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is duplicated", item.Name)}
	}
	return []string{}
}

type AttributionRecordCodePrefixRule struct {
	Prefix string
}

var _ AttributionRecordRule = (*AttributionRecordCodePrefixRule)(nil)

func (a *AttributionRecordCodePrefixRule) Check(item *AttributionRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AttributionRecordLimitRangeRule struct {
	Min int
	Max int
}

var _ AttributionRecordRule = (*AttributionRecordLimitRangeRule)(nil)

func (a *AttributionRecordLimitRangeRule) Check(item *AttributionRecord) []string {
	value := item.Limit
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AttributionRecordTimezoneLengthRule struct {
	MaxLength int
}

var _ AttributionRecordRule = (*AttributionRecordTimezoneLengthRule)(nil)

func (a *AttributionRecordTimezoneLengthRule) Check(item *AttributionRecord) []string {
	size := len(item.Timezone)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionRecordRequiredCodeRule struct {
	Message string
}

var _ AttributionRecordRule = (*AttributionRecordRequiredCodeRule)(nil)

func (a *AttributionRecordRequiredCodeRule) Check(item *AttributionRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionRecordValidator runs every rule of a attribution record.
type AttributionRecordValidator struct {
	Rules []AttributionRecordRule
}

func (a *AttributionRecordValidator) Validate(item *AttributionRecord) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionRecordValidator) RequireValid(item *AttributionRecord) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionRecordValidator) ValidateAll(items []*AttributionRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionRecordValidator() *AttributionRecordValidator {
	return &AttributionRecordValidator{
		Rules: []AttributionRecordRule{
			&AttributionRecordAllowedNameRule{Allowed: []string{}},
			&AttributionRecordCodePrefixRule{Prefix: "Q"},
			&AttributionRecordLimitRangeRule{Min: 16, Max: 3600},
			&AttributionRecordTimezoneLengthRule{MaxLength: 255},
			&AttributionRecordRequiredCodeRule{Message: "attribution record needs this field"},
		},
	}
}

// AttributionRecordAdjuster is one step of the attribution record calculation.
type AttributionRecordAdjuster interface {
	Describe() string
	Adjust(item *AttributionRecord, value float64) float64
}

type MinimumAttributionRecordAdjuster struct {
	Minimum float64
}

var _ AttributionRecordAdjuster = (*MinimumAttributionRecordAdjuster)(nil)

func (m *MinimumAttributionRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionRecordAdjuster) Adjust(item *AttributionRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAttributionRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionRecordAdjuster = (*FlaggedAttributionRecordAdjuster)(nil)

func (f *FlaggedAttributionRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionRecordAdjuster) Adjust(item *AttributionRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredAttributionRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionRecordAdjuster = (*TieredAttributionRecordAdjuster)(nil)

func (tara *TieredAttributionRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tara.Bounds))
}

func (tara *TieredAttributionRecordAdjuster) Adjust(item *AttributionRecord, value float64) float64 {
	for index := range len(tara.Bounds) {
		if value <= tara.Bounds[index] && index < len(tara.Rates) {
			return value * tara.Rates[index]
		}
	}
	return value
}

type CapAttributionRecordAdjuster struct {
	Cap float64
}

var _ AttributionRecordAdjuster = (*CapAttributionRecordAdjuster)(nil)

func (c *CapAttributionRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionRecordAdjuster) Adjust(item *AttributionRecord, value float64) float64 {
	return min(value, c.Cap)
}

type PercentAttributionRecordAdjuster struct {
	Percent float64
}

var _ AttributionRecordAdjuster = (*PercentAttributionRecordAdjuster)(nil)

func (p *PercentAttributionRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionRecordAdjuster) Adjust(item *AttributionRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionAttributionRecordAdjuster struct {
	Factors map[string]float64
}

var _ AttributionRecordAdjuster = (*RegionAttributionRecordAdjuster)(nil)

func (r *RegionAttributionRecordAdjuster) Describe() string {
	return "by region"
}

func (r *RegionAttributionRecordAdjuster) Adjust(item *AttributionRecord, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// AttributionRecordEngine runs the attribution record steps in order and keeps a trace of each.
type AttributionRecordEngine struct {
	Steps   []AttributionRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionRecordEngine) Price(item *AttributionRecord) float64 {
	current := item.WeightedExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionRecordEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionRecordEngine) EvaluateAll(items []*AttributionRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAttributionRecordEngine(flagsValue *flags.Registry) *AttributionRecordEngine {
	return &AttributionRecordEngine{
		Steps: []AttributionRecordAdjuster{
			&MinimumAttributionRecordAdjuster{Minimum: 6.3},
			&FlaggedAttributionRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-record-pending",
				Percent: -1.9,
			},
			&TieredAttributionRecordAdjuster{
				Bounds: []float64{1116.0, 1617.0, 3007.0, 6018.0},
				Rates:  []float64{1.14, 0.81, 1.0, 0.91},
			},
			&CapAttributionRecordAdjuster{Cap: 18383.0},
			&PercentAttributionRecordAdjuster{Percent: -18.0},
			&RegionAttributionRecordAdjuster{Factors: map[string]float64{"online": 0.8}},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 54043.4,
	}
}

// NormalizeAttributionRecordCode puts a attribution record code in its canonical AR- form.
func NormalizeAttributionRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AR-") {
		return clean
	}
	return fmt.Sprintf("AR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AttributionRecordBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
