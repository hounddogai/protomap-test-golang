package rule

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyVarianceQuotaStatus where a legacy variance quota is in its life cycle.
type LegacyVarianceQuotaStatus string

const (
	LegacyVarianceQuotaStatusDraft     LegacyVarianceQuotaStatus = "draft"
	LegacyVarianceQuotaStatusPending   LegacyVarianceQuotaStatus = "pending"
	LegacyVarianceQuotaStatusActive    LegacyVarianceQuotaStatus = "active"
	LegacyVarianceQuotaStatusSuspended LegacyVarianceQuotaStatus = "suspended"
	LegacyVarianceQuotaStatusClosed    LegacyVarianceQuotaStatus = "closed"
)

// LegacyVarianceQuota is the record of a legacy variance quota and its current status.
type LegacyVarianceQuota struct {
	Code            string
	Name            string
	LeadTimeDays    int
	DurationMinutes int
	GraceDays       int
	BatchSize       int
	StartsAt        int
	Approved        bool
	Pinned          bool
	Unit            string
	Status          LegacyVarianceQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyVarianceQuota) IsTerminal() bool {
	switch l.Status {
	case LegacyVarianceQuotaStatusClosed:
		return true
	}
	return false
}

func (l *LegacyVarianceQuota) CanMoveTo(next LegacyVarianceQuotaStatus) bool {
	switch l.Status {
	case LegacyVarianceQuotaStatusDraft:
		switch next {
		case LegacyVarianceQuotaStatusPending, LegacyVarianceQuotaStatusSuspended:
			return true
		}
		return false
	case LegacyVarianceQuotaStatusPending:
		switch next {
		case LegacyVarianceQuotaStatusClosed:
			return true
		}
		return false
	case LegacyVarianceQuotaStatusActive:
		return next == LegacyVarianceQuotaStatusClosed
	case LegacyVarianceQuotaStatusSuspended:
		return next == LegacyVarianceQuotaStatusClosed
	}
	return false
}

func (l *LegacyVarianceQuota) MoveTo(next LegacyVarianceQuotaStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy variance quota %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	return nil
}

func (l *LegacyVarianceQuota) Label() string {
	return fmt.Sprintf("%v %v", "legacy variance quota", l.Code)
}

func (l *LegacyVarianceQuota) AdjustedExposure() float64 {
	return math.Round((float64(l.LeadTimeDays)+float64(l.GraceDays))*100) / 100
}

func (l *LegacyVarianceQuota) Copy() *LegacyVarianceQuota {
	return &LegacyVarianceQuota{
		Code:            l.Code,
		Name:            l.Name,
		LeadTimeDays:    l.LeadTimeDays,
		DurationMinutes: l.DurationMinutes,
		GraceDays:       l.GraceDays,
		BatchSize:       l.BatchSize,
		StartsAt:        l.StartsAt,
		Approved:        l.Approved,
		Pinned:          l.Pinned,
		Unit:            l.Unit,
		Status:          l.Status,
	}
}

func (l *LegacyVarianceQuota) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLegacyVarianceQuota starts a legacy variance quota in status draft.
func NewLegacyVarianceQuota(code string, name string) *LegacyVarianceQuota {
	return &LegacyVarianceQuota{
		Code:            code,
		Name:            name,
		LeadTimeDays:    0,
		DurationMinutes: 0,
		GraceDays:       0,
		BatchSize:       0,
		StartsAt:        0,
		Approved:        false,
		Pinned:          false,
		Unit:            "",
		Status:          LegacyVarianceQuotaStatusDraft,
	}
}

// LegacyVarianceQuotaRule is a rule a legacy variance quota must pass. Check returns its problems, or none.
type LegacyVarianceQuotaRule interface {
	Check(item *LegacyVarianceQuota) []string
}

type LegacyVarianceQuotaRequiredCodeRule struct {
	Message string
}

var _ LegacyVarianceQuotaRule = (*LegacyVarianceQuotaRequiredCodeRule)(nil)

func (l *LegacyVarianceQuotaRequiredCodeRule) Check(item *LegacyVarianceQuota) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyVarianceQuotaCodePrefixRule struct {
	Prefix string
}

var _ LegacyVarianceQuotaRule = (*LegacyVarianceQuotaCodePrefixRule)(nil)

func (l *LegacyVarianceQuotaCodePrefixRule) Check(item *LegacyVarianceQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyVarianceQuotaAllowedUnitRule struct {
	Allowed []string
}

var _ LegacyVarianceQuotaRule = (*LegacyVarianceQuotaAllowedUnitRule)(nil)

func (l *LegacyVarianceQuotaAllowedUnitRule) Check(item *LegacyVarianceQuota) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is blocked", item.Unit)}
	}
	return []string{}
}

type LegacyVarianceQuotaRequiredUnitRule struct {
	Message string
}

var _ LegacyVarianceQuotaRule = (*LegacyVarianceQuotaRequiredUnitRule)(nil)

func (l *LegacyVarianceQuotaRequiredUnitRule) Check(item *LegacyVarianceQuota) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyVarianceQuotaValidator runs every rule of a legacy variance quota.
type LegacyVarianceQuotaValidator struct {
	Rules []LegacyVarianceQuotaRule
}

func (l *LegacyVarianceQuotaValidator) Validate(item *LegacyVarianceQuota) []string {
	problems := []string{}
	for _, ruleValue := range l.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyVarianceQuotaValidator) RequireValid(item *LegacyVarianceQuota) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyVarianceQuotaValidator) ValidateAll(items []*LegacyVarianceQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyVarianceQuotaValidator() *LegacyVarianceQuotaValidator {
	return &LegacyVarianceQuotaValidator{
		Rules: []LegacyVarianceQuotaRule{
			&LegacyVarianceQuotaRequiredCodeRule{Message: "legacy variance quota needs an entry"},
			&LegacyVarianceQuotaCodePrefixRule{Prefix: "ACM"},
			&LegacyVarianceQuotaAllowedUnitRule{Allowed: []string{"regional", "batched"}},
			&LegacyVarianceQuotaRequiredUnitRule{Message: "legacy variance quota needs an entry"},
		},
	}
}

// LegacyVarianceQuotaStep is one step of the legacy variance quota calculation.
type LegacyVarianceQuotaStep interface {
	Describe() string
	Adjust(item *LegacyVarianceQuota, value float64) float64
}

type FlaggedLegacyVarianceQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyVarianceQuotaStep = (*FlaggedLegacyVarianceQuotaAdjuster)(nil)

func (f *FlaggedLegacyVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyVarianceQuotaAdjuster) Adjust(item *LegacyVarianceQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LegacyVarianceQuotaStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ LegacyVarianceQuotaStep = (*LegacyVarianceQuotaStartsAtOffsetAdjuster)(nil)

func (l *LegacyVarianceQuotaStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", l.Weight)
}

func (l *LegacyVarianceQuotaStartsAtOffsetAdjuster) Adjust(item *LegacyVarianceQuota, value float64) float64 {
	return value + float64(item.StartsAt)*l.Weight
}

type TieredLegacyVarianceQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyVarianceQuotaStep = (*TieredLegacyVarianceQuotaAdjuster)(nil)

func (tlvqa *TieredLegacyVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlvqa.Bounds))
}

func (tlvqa *TieredLegacyVarianceQuotaAdjuster) Adjust(item *LegacyVarianceQuota, value float64) float64 {
	for index := range len(tlvqa.Bounds) {
		if value <= tlvqa.Bounds[index] && index < len(tlvqa.Rates) {
			return value * tlvqa.Rates[index]
		}
	}
	return value
}

type UnitLegacyVarianceQuotaAdjuster struct {
	Factors map[string]float64
}

var _ LegacyVarianceQuotaStep = (*UnitLegacyVarianceQuotaAdjuster)(nil)

func (u *UnitLegacyVarianceQuotaAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitLegacyVarianceQuotaAdjuster) Adjust(item *LegacyVarianceQuota, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLegacyVarianceQuotaAdjuster struct {
	Percent float64
}

var _ LegacyVarianceQuotaStep = (*PercentLegacyVarianceQuotaAdjuster)(nil)

func (p *PercentLegacyVarianceQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyVarianceQuotaAdjuster) Adjust(item *LegacyVarianceQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// LegacyVarianceQuotaEngine runs the legacy variance quota steps in order and keeps a trace of each.
type LegacyVarianceQuotaEngine struct {
	Steps   []LegacyVarianceQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyVarianceQuotaEngine) Compute(item *LegacyVarianceQuota) float64 {
	current := item.AdjustedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyVarianceQuotaEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyVarianceQuotaEngine) EvaluateAll(items []*LegacyVarianceQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyVarianceQuotaEngine(flagsValue *flags.Registry) *LegacyVarianceQuotaEngine {
	return &LegacyVarianceQuotaEngine{
		Steps: []LegacyVarianceQuotaStep{
			&FlaggedLegacyVarianceQuotaAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-variance-quota-lenient",
				Percent: 4.2,
			},
			&LegacyVarianceQuotaStartsAtOffsetAdjuster{Weight: 0.14},
			&TieredLegacyVarianceQuotaAdjuster{Bounds: []float64{7644.0, 8403.0}, Rates: []float64{0.89, 1.12}},
			&UnitLegacyVarianceQuotaAdjuster{Factors: map[string]float64{"west": 1.27, "central": 1.35}},
			&PercentLegacyVarianceQuotaAdjuster{Percent: -9.1},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 23625.4,
	}
}

func LegacyVarianceQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeLegacyVarianceQuota runs the default retry policy against a probe that succeeds late.
func ProbeLegacyVarianceQuota() int {
	policy := retry.DefaultPolicy("legacy-variance-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// LegacyVarianceQuotaBudgetFit counts how many amounts fit in a budget of 57302.0, in order.
func LegacyVarianceQuotaBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57302.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLegacyVarianceQuota names the band a legacy variance quota score falls in.
func ClassifyLegacyVarianceQuota(score float64) string {
	if score < 74.3 {
		return "critical"
	}
	if score < 74.7 {
		return "elevated"
	}
	return "high"
}
