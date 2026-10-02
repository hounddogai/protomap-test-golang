// Package target holds the fallback payout hold target records of marketplace's payout hold work, and the
// rules, stores, and calculations around them.
package target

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

// FallbackPayoutHoldTargetStatus where a fallback payout hold target is in its life cycle.
type FallbackPayoutHoldTargetStatus string

const (
	FallbackPayoutHoldTargetStatusNew     FallbackPayoutHoldTargetStatus = "new"
	FallbackPayoutHoldTargetStatusQueued  FallbackPayoutHoldTargetStatus = "queued"
	FallbackPayoutHoldTargetStatusRunning FallbackPayoutHoldTargetStatus = "running"
	FallbackPayoutHoldTargetStatusDone    FallbackPayoutHoldTargetStatus = "done"
	FallbackPayoutHoldTargetStatusFailed  FallbackPayoutHoldTargetStatus = "failed"
)

// FallbackPayoutHoldTarget is the record of a fallback payout hold target and its current status.
type FallbackPayoutHoldTarget struct {
	Code      string
	Title     string
	Region    string
	ShelfCode string
	Quantity  int
	Name      string
	UpdatedAt int
	Weight    float64
	PromoCode string
	Brand     string
	Status    FallbackPayoutHoldTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPayoutHoldTarget) IsTerminal() bool {
	switch f.Status {
	case FallbackPayoutHoldTargetStatusFailed:
		return true
	}
	return false
}

func (f *FallbackPayoutHoldTarget) CanMoveTo(next FallbackPayoutHoldTargetStatus) bool {
	switch f.Status {
	case FallbackPayoutHoldTargetStatusNew:
		switch next {
		case FallbackPayoutHoldTargetStatusQueued:
			return true
		}
		return false
	case FallbackPayoutHoldTargetStatusQueued:
		return next == FallbackPayoutHoldTargetStatusFailed
	case FallbackPayoutHoldTargetStatusRunning:
		switch next {
		case FallbackPayoutHoldTargetStatusDone:
			return true
		}
		return false
	case FallbackPayoutHoldTargetStatusDone:
		return next == FallbackPayoutHoldTargetStatusFailed
	}
	return false
}

func (f *FallbackPayoutHoldTarget) MoveTo(next FallbackPayoutHoldTargetStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback payout hold target %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackPayoutHoldTarget) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FallbackPayoutHoldTarget) AdjustedLoad() float64 {
	return math.Round((f.Weight+float64(f.UpdatedAt))*100) / 100
}

func (f *FallbackPayoutHoldTarget) Copy() *FallbackPayoutHoldTarget {
	return &FallbackPayoutHoldTarget{
		Code:      f.Code,
		Title:     f.Title,
		Region:    f.Region,
		ShelfCode: f.ShelfCode,
		Quantity:  f.Quantity,
		Name:      f.Name,
		UpdatedAt: f.UpdatedAt,
		Weight:    f.Weight,
		PromoCode: f.PromoCode,
		Brand:     f.Brand,
		Status:    f.Status,
	}
}

func (f *FallbackPayoutHoldTarget) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFallbackPayoutHoldTarget starts a fallback payout hold target in status new.
func NewFallbackPayoutHoldTarget(code string, title string) *FallbackPayoutHoldTarget {
	return &FallbackPayoutHoldTarget{
		Code:      code,
		Title:     title,
		Region:    "",
		ShelfCode: "",
		Quantity:  0,
		Name:      "",
		UpdatedAt: 0,
		Weight:    0.0,
		PromoCode: "",
		Brand:     "",
		Status:    FallbackPayoutHoldTargetStatusNew,
	}
}

// FallbackPayoutHoldTargetRule is a rule a fallback payout hold target must pass. Check returns its problems,
// or none.
type FallbackPayoutHoldTargetRule interface {
	Check(item *FallbackPayoutHoldTarget) []string
}

type FallbackPayoutHoldTargetRequiredTitleRule struct {
	Message string
}

var _ FallbackPayoutHoldTargetRule = (*FallbackPayoutHoldTargetRequiredTitleRule)(nil)

func (f *FallbackPayoutHoldTargetRequiredTitleRule) Check(item *FallbackPayoutHoldTarget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPayoutHoldTargetCodePrefixRule struct {
	Prefix string
}

var _ FallbackPayoutHoldTargetRule = (*FallbackPayoutHoldTargetCodePrefixRule)(nil)

func (f *FallbackPayoutHoldTargetCodePrefixRule) Check(item *FallbackPayoutHoldTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackPayoutHoldTargetCodeLengthRule struct {
	MaxLength int
}

var _ FallbackPayoutHoldTargetRule = (*FallbackPayoutHoldTargetCodeLengthRule)(nil)

func (f *FallbackPayoutHoldTargetCodeLengthRule) Check(item *FallbackPayoutHoldTarget) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackPayoutHoldTargetRegionLengthRule struct {
	MaxLength int
}

var _ FallbackPayoutHoldTargetRule = (*FallbackPayoutHoldTargetRegionLengthRule)(nil)

func (f *FallbackPayoutHoldTargetRegionLengthRule) Check(item *FallbackPayoutHoldTarget) []string {
	size := len(item.Region)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackPayoutHoldTargetRequiredShelfCodeRule struct {
	Message string
}

var _ FallbackPayoutHoldTargetRule = (*FallbackPayoutHoldTargetRequiredShelfCodeRule)(nil)

func (f *FallbackPayoutHoldTargetRequiredShelfCodeRule) Check(item *FallbackPayoutHoldTarget) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FallbackPayoutHoldTargetValidator runs every rule of a fallback payout hold target.
type FallbackPayoutHoldTargetValidator struct {
	Rules []FallbackPayoutHoldTargetRule
}

func (f *FallbackPayoutHoldTargetValidator) Validate(item *FallbackPayoutHoldTarget) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackPayoutHoldTargetValidator) RequireValid(item *FallbackPayoutHoldTarget) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPayoutHoldTargetValidator) ValidateAll(items []*FallbackPayoutHoldTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPayoutHoldTargetValidator() *FallbackPayoutHoldTargetValidator {
	return &FallbackPayoutHoldTargetValidator{
		Rules: []FallbackPayoutHoldTargetRule{
			&FallbackPayoutHoldTargetRequiredTitleRule{Message: "fallback payout hold target needs a value"},
			&FallbackPayoutHoldTargetCodePrefixRule{Prefix: "X"},
			&FallbackPayoutHoldTargetCodeLengthRule{MaxLength: 16},
			&FallbackPayoutHoldTargetRegionLengthRule{MaxLength: 16},
			&FallbackPayoutHoldTargetRequiredShelfCodeRule{
				Message: "fallback payout hold target needs this field",
			},
		},
	}
}

// FallbackPayoutHoldTargetModifier is one step of the fallback payout hold target calculation.
type FallbackPayoutHoldTargetModifier interface {
	Describe() string
	Adjust(item *FallbackPayoutHoldTarget, value float64) float64
}

type CapFallbackPayoutHoldTargetAdjuster struct {
	Cap float64
}

var _ FallbackPayoutHoldTargetModifier = (*CapFallbackPayoutHoldTargetAdjuster)(nil)

func (c *CapFallbackPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackPayoutHoldTargetAdjuster) Adjust(item *FallbackPayoutHoldTarget, value float64) float64 {
	return min(value, c.Cap)
}

type FallbackPayoutHoldTargetUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ FallbackPayoutHoldTargetModifier = (*FallbackPayoutHoldTargetUpdatedAtOffsetAdjuster)(nil)

func (f *FallbackPayoutHoldTargetUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", f.Weight)
}

func (f *FallbackPayoutHoldTargetUpdatedAtOffsetAdjuster) Adjust(item *FallbackPayoutHoldTarget, value float64) float64 {
	return value + float64(item.UpdatedAt)*f.Weight
}

type MinimumFallbackPayoutHoldTargetAdjuster struct {
	Minimum float64
}

var _ FallbackPayoutHoldTargetModifier = (*MinimumFallbackPayoutHoldTargetAdjuster)(nil)

func (m *MinimumFallbackPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackPayoutHoldTargetAdjuster) Adjust(item *FallbackPayoutHoldTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionFallbackPayoutHoldTargetAdjuster struct {
	Factors map[string]float64
}

var _ FallbackPayoutHoldTargetModifier = (*RegionFallbackPayoutHoldTargetAdjuster)(nil)

func (r *RegionFallbackPayoutHoldTargetAdjuster) Describe() string {
	return "by region"
}

func (r *RegionFallbackPayoutHoldTargetAdjuster) Adjust(item *FallbackPayoutHoldTarget, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFallbackPayoutHoldTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackPayoutHoldTargetModifier = (*FlaggedFallbackPayoutHoldTargetAdjuster)(nil)

func (f *FlaggedFallbackPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackPayoutHoldTargetAdjuster) Adjust(item *FallbackPayoutHoldTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentFallbackPayoutHoldTargetAdjuster struct {
	Percent float64
}

var _ FallbackPayoutHoldTargetModifier = (*PercentFallbackPayoutHoldTargetAdjuster)(nil)

func (p *PercentFallbackPayoutHoldTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackPayoutHoldTargetAdjuster) Adjust(item *FallbackPayoutHoldTarget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FallbackPayoutHoldTargetEngine runs the fallback payout hold target steps in order and keeps a trace of
// each.
type FallbackPayoutHoldTargetEngine struct {
	Steps   []FallbackPayoutHoldTargetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackPayoutHoldTargetEngine) Compute(item *FallbackPayoutHoldTarget) float64 {
	current := item.AdjustedLoad()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackPayoutHoldTargetEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackPayoutHoldTargetEngine) EvaluateAll(items []*FallbackPayoutHoldTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackPayoutHoldTargetEngine(flagsValue *flags.Registry) *FallbackPayoutHoldTargetEngine {
	return &FallbackPayoutHoldTargetEngine{
		Steps: []FallbackPayoutHoldTargetModifier{
			&CapFallbackPayoutHoldTargetAdjuster{Cap: 36759.0},
			&FallbackPayoutHoldTargetUpdatedAtOffsetAdjuster{Weight: 1.77},
			&MinimumFallbackPayoutHoldTargetAdjuster{Minimum: 17.7},
			&RegionFallbackPayoutHoldTargetAdjuster{Factors: map[string]float64{"north": 1.04}},
			&FlaggedFallbackPayoutHoldTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-payout-hold-target-seasonal",
				Percent: -1.1,
			},
			&PercentFallbackPayoutHoldTargetAdjuster{Percent: -15.8},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 34359.1,
	}
}

// FallbackPayoutHoldTargetView how screens and exports show a fallback payout hold target.
type FallbackPayoutHoldTargetView struct {
	Code        string
	Title       string
	Region      string
	ShelfCode   string
	Quantity    string
	Name        string
	UpdatedAt   string
	WeightText  string
	PromoCode   string
	BrandText   string
	StatusLabel string
}

func ToFallbackPayoutHoldTargetView(item *FallbackPayoutHoldTarget) *FallbackPayoutHoldTargetView {
	return &FallbackPayoutHoldTargetView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 80),
		Region:      item.Region,
		ShelfCode:   item.ShelfCode,
		Quantity:    strconv.Itoa(item.Quantity),
		Name:        item.Name,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		PromoCode:   item.PromoCode,
		BrandText:   item.Brand,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackPayoutHoldTargetViews(items []*FallbackPayoutHoldTarget) []*FallbackPayoutHoldTargetView {
	views := []*FallbackPayoutHoldTargetView{}
	for _, item := range items {
		views = append(views, ToFallbackPayoutHoldTargetView(item))
	}
	return views
}

func SumFallbackPayoutHoldTargetView(view *FallbackPayoutHoldTargetView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedUpdatedAt) + parsedWeight, nil
}

func FallbackPayoutHoldTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyFallbackPayoutHoldTarget names the band a fallback payout hold target score falls in.
func ClassifyFallbackPayoutHoldTarget(score float64) string {
	if score < 2.5 {
		return "watch"
	}
	if score < 41.9 {
		return "ok"
	}
	return "high"
}

func FallbackPayoutHoldTargetBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
