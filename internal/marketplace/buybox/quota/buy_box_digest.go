package quota

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BuyBoxDigestStatus where a buy box digest is in its life cycle.
type BuyBoxDigestStatus string

const (
	BuyBoxDigestStatusProposed  BuyBoxDigestStatus = "proposed"
	BuyBoxDigestStatusApproved  BuyBoxDigestStatus = "approved"
	BuyBoxDigestStatusRejected  BuyBoxDigestStatus = "rejected"
	BuyBoxDigestStatusWithdrawn BuyBoxDigestStatus = "withdrawn"
)

// BuyBoxDigest is a buy box digest. Its code is unique within a tenant.
type BuyBoxDigest struct {
	Code        string
	Label       string
	Description string
	Unit        string
	FloorValue  float64
	Status      BuyBoxDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BuyBoxDigest) IsTerminal() bool {
	switch b.Status {
	case BuyBoxDigestStatusWithdrawn:
		return true
	}
	return false
}

func (b *BuyBoxDigest) CanMoveTo(next BuyBoxDigestStatus) bool {
	switch b.Status {
	case BuyBoxDigestStatusProposed:
		return next == BuyBoxDigestStatusApproved
	case BuyBoxDigestStatusApproved:
		return next == BuyBoxDigestStatusRejected
	case BuyBoxDigestStatusRejected:
		switch next {
		case BuyBoxDigestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (b *BuyBoxDigest) MoveTo(next BuyBoxDigestStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("buy box digest %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BuyBoxDigest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "buy box digest", b.Code)
}

func (b *BuyBoxDigest) MeasuredValue() float64 {
	return b.FloorValue
}

func (b *BuyBoxDigest) Copy() *BuyBoxDigest {
	return &BuyBoxDigest{
		Code:        b.Code,
		Label:       b.Label,
		Description: b.Description,
		Unit:        b.Unit,
		FloorValue:  b.FloorValue,
		Status:      b.Status,
	}
}

func (b *BuyBoxDigest) GroupKey() string {
	return text.Normalize(b.Unit)
}

// NewBuyBoxDigest starts a buy box digest in status proposed.
func NewBuyBoxDigest(code string, label string) *BuyBoxDigest {
	return &BuyBoxDigest{
		Code:        code,
		Label:       label,
		Description: "",
		Unit:        "",
		FloorValue:  0.0,
		Status:      BuyBoxDigestStatusProposed,
	}
}

// BuyBoxDigestRule is a rule a buy box digest must pass. Check returns its problems, or none.
type BuyBoxDigestRule interface {
	Check(item *BuyBoxDigest) []string
}

type BuyBoxDigestAllowedCodeRule struct {
	Allowed []string
}

var _ BuyBoxDigestRule = (*BuyBoxDigestAllowedCodeRule)(nil)

func (b *BuyBoxDigestAllowedCodeRule) Check(item *BuyBoxDigest) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type BuyBoxDigestRequiredDescriptionRule struct {
	Message string
}

var _ BuyBoxDigestRule = (*BuyBoxDigestRequiredDescriptionRule)(nil)

func (b *BuyBoxDigestRequiredDescriptionRule) Check(item *BuyBoxDigest) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxDigestRequiredLabelRule struct {
	Message string
}

var _ BuyBoxDigestRule = (*BuyBoxDigestRequiredLabelRule)(nil)

func (b *BuyBoxDigestRequiredLabelRule) Check(item *BuyBoxDigest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BuyBoxDigestLabelLengthRule struct {
	MaxLength int
}

var _ BuyBoxDigestRule = (*BuyBoxDigestLabelLengthRule)(nil)

func (b *BuyBoxDigestLabelLengthRule) Check(item *BuyBoxDigest) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BuyBoxDigestUnitLengthRule struct {
	MaxLength int
}

var _ BuyBoxDigestRule = (*BuyBoxDigestUnitLengthRule)(nil)

func (b *BuyBoxDigestUnitLengthRule) Check(item *BuyBoxDigest) []string {
	size := len(item.Unit)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

// BuyBoxDigestValidator runs every rule of a buy box digest.
type BuyBoxDigestValidator struct {
	Rules []BuyBoxDigestRule
}

func (b *BuyBoxDigestValidator) Validate(item *BuyBoxDigest) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BuyBoxDigestValidator) RequireValid(item *BuyBoxDigest) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BuyBoxDigestValidator) ValidateAll(items []*BuyBoxDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBuyBoxDigestValidator() *BuyBoxDigestValidator {
	return &BuyBoxDigestValidator{
		Rules: []BuyBoxDigestRule{
			&BuyBoxDigestAllowedCodeRule{Allowed: []string{"seasonal"}},
			&BuyBoxDigestRequiredDescriptionRule{Message: "buy box digest needs a value"},
			&BuyBoxDigestRequiredLabelRule{Message: "buy box digest needs an entry"},
			&BuyBoxDigestLabelLengthRule{MaxLength: 86400},
			&BuyBoxDigestUnitLengthRule{MaxLength: 86400},
		},
	}
}

// BuyBoxDigestFactor is one step of the buy box digest calculation.
type BuyBoxDigestFactor interface {
	Describe() string
	Adjust(item *BuyBoxDigest, value float64) float64
}

type TieredBuyBoxDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BuyBoxDigestFactor = (*TieredBuyBoxDigestAdjuster)(nil)

func (tbbda *TieredBuyBoxDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbbda.Bounds))
}

func (tbbda *TieredBuyBoxDigestAdjuster) Adjust(item *BuyBoxDigest, value float64) float64 {
	for index := range len(tbbda.Bounds) {
		if value <= tbbda.Bounds[index] && index < len(tbbda.Rates) {
			return value * tbbda.Rates[index]
		}
	}
	return value
}

type FlaggedBuyBoxDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BuyBoxDigestFactor = (*FlaggedBuyBoxDigestAdjuster)(nil)

func (f *FlaggedBuyBoxDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBuyBoxDigestAdjuster) Adjust(item *BuyBoxDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumBuyBoxDigestAdjuster struct {
	Minimum float64
}

var _ BuyBoxDigestFactor = (*MinimumBuyBoxDigestAdjuster)(nil)

func (m *MinimumBuyBoxDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBuyBoxDigestAdjuster) Adjust(item *BuyBoxDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingBuyBoxDigestAdjuster struct {
	Step float64
}

var _ BuyBoxDigestFactor = (*RoundingBuyBoxDigestAdjuster)(nil)

func (r *RoundingBuyBoxDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBuyBoxDigestAdjuster) Adjust(item *BuyBoxDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BuyBoxDigestEngine runs the buy box digest steps in order and keeps a trace of each.
type BuyBoxDigestEngine struct {
	Steps   []BuyBoxDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BuyBoxDigestEngine) Compute(item *BuyBoxDigest) float64 {
	current := item.MeasuredValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BuyBoxDigestEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BuyBoxDigestEngine) EvaluateAll(items []*BuyBoxDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Compute(item)
	}
	return results
}

func DefaultBuyBoxDigestEngine(flagsValue *flags.Registry) *BuyBoxDigestEngine {
	return &BuyBoxDigestEngine{
		Steps: []BuyBoxDigestFactor{
			&TieredBuyBoxDigestAdjuster{
				Bounds: []float64{2414.0, 2552.0, 3225.0, 3415.0},
				Rates:  []float64{1.11, 1.07, 1.14, 1.07},
			},
			&FlaggedBuyBoxDigestAdjuster{Flags: flagsValue, Flag: "buy-box-digest-primary", Percent: -6.8},
			&MinimumBuyBoxDigestAdjuster{Minimum: 22.2},
			&RoundingBuyBoxDigestAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 5056.4,
	}
}

// NormalizeBuyBoxDigestCode puts a buy box digest code in its canonical BBD- form.
func NormalizeBuyBoxDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BBD-") {
		return clean
	}
	return fmt.Sprintf("BBD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeBuyBoxDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
