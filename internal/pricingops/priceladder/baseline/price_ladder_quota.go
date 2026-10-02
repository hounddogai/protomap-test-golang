package baseline

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceLadderQuotaStatus where a price ladder quota is in its life cycle.
type PriceLadderQuotaStatus string

const (
	PriceLadderQuotaStatusProposed  PriceLadderQuotaStatus = "proposed"
	PriceLadderQuotaStatusApproved  PriceLadderQuotaStatus = "approved"
	PriceLadderQuotaStatusRejected  PriceLadderQuotaStatus = "rejected"
	PriceLadderQuotaStatusWithdrawn PriceLadderQuotaStatus = "withdrawn"
)

// PriceLadderQuota is one price ladder quota, with what the planners need to act on it.
type PriceLadderQuota struct {
	Code         string
	Name         string
	StoreID      string
	OwnerID      string
	Discount     float64
	Visible      bool
	ContactEmail string
	Retries      int
	Revision     int
	Version      int
	Category     string
	Status       PriceLadderQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderQuota) IsTerminal() bool {
	switch p.Status {
	case PriceLadderQuotaStatusWithdrawn:
		return true
	}
	return false
}

func (p *PriceLadderQuota) CanMoveTo(next PriceLadderQuotaStatus) bool {
	switch p.Status {
	case PriceLadderQuotaStatusProposed:
		switch next {
		case PriceLadderQuotaStatusRejected:
			return true
		}
		return false
	case PriceLadderQuotaStatusApproved:
		return next == PriceLadderQuotaStatusRejected || next == PriceLadderQuotaStatusWithdrawn
	case PriceLadderQuotaStatusRejected:
		return next == PriceLadderQuotaStatusWithdrawn
	}
	return false
}

func (p *PriceLadderQuota) MoveTo(next PriceLadderQuotaStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder quota %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PriceLadderQuota) Label() string {
	return fmt.Sprintf("%v %v", "price ladder quota", p.Code)
}

func (p *PriceLadderQuota) WeightedLoad() float64 {
	return math.Round((float64(p.Revision)-float64(p.Retries))*100) / 100
}

func (p *PriceLadderQuota) Copy() *PriceLadderQuota {
	return &PriceLadderQuota{
		Code:         p.Code,
		Name:         p.Name,
		StoreID:      p.StoreID,
		OwnerID:      p.OwnerID,
		Discount:     p.Discount,
		Visible:      p.Visible,
		ContactEmail: p.ContactEmail,
		Retries:      p.Retries,
		Revision:     p.Revision,
		Version:      p.Version,
		Category:     p.Category,
		Status:       p.Status,
	}
}

func (p *PriceLadderQuota) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPriceLadderQuota starts a price ladder quota in status proposed.
func NewPriceLadderQuota(code string, name string) *PriceLadderQuota {
	return &PriceLadderQuota{
		Code:         code,
		Name:         name,
		StoreID:      "",
		OwnerID:      "",
		Discount:     0.0,
		Visible:      false,
		ContactEmail: "",
		Retries:      0,
		Revision:     0,
		Version:      0,
		Category:     "",
		Status:       PriceLadderQuotaStatusProposed,
	}
}

// PriceLadderQuotaRule is a rule a price ladder quota must pass. Check returns its problems, or none.
type PriceLadderQuotaRule interface {
	Check(item *PriceLadderQuota) []string
}

type PriceLadderQuotaRequiredNameRule struct {
	Message string
}

var _ PriceLadderQuotaRule = (*PriceLadderQuotaRequiredNameRule)(nil)

func (p *PriceLadderQuotaRequiredNameRule) Check(item *PriceLadderQuota) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceLadderQuotaOwnerIDLengthRule struct {
	MaxLength int
}

var _ PriceLadderQuotaRule = (*PriceLadderQuotaOwnerIDLengthRule)(nil)

func (p *PriceLadderQuotaOwnerIDLengthRule) Check(item *PriceLadderQuota) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderQuotaCodePrefixRule struct {
	Prefix string
}

var _ PriceLadderQuotaRule = (*PriceLadderQuotaCodePrefixRule)(nil)

func (p *PriceLadderQuotaCodePrefixRule) Check(item *PriceLadderQuota) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PriceLadderQuotaVisibleGuardRule struct {
	Limit float64
}

var _ PriceLadderQuotaRule = (*PriceLadderQuotaVisibleGuardRule)(nil)

func (p *PriceLadderQuotaVisibleGuardRule) Check(item *PriceLadderQuota) []string {
	if item.Visible && item.Discount > p.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while visible", item.Discount, p.Limit)}
	}
	return []string{}
}

type PriceLadderQuotaCodeLengthRule struct {
	MaxLength int
}

var _ PriceLadderQuotaRule = (*PriceLadderQuotaCodeLengthRule)(nil)

func (p *PriceLadderQuotaCodeLengthRule) Check(item *PriceLadderQuota) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceLadderQuotaRequiredOwnerIDRule struct {
	Message string
}

var _ PriceLadderQuotaRule = (*PriceLadderQuotaRequiredOwnerIDRule)(nil)

func (p *PriceLadderQuotaRequiredOwnerIDRule) Check(item *PriceLadderQuota) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PriceLadderQuotaValidator runs every rule of a price ladder quota.
type PriceLadderQuotaValidator struct {
	Rules []PriceLadderQuotaRule
}

func (p *PriceLadderQuotaValidator) Validate(item *PriceLadderQuota) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceLadderQuotaValidator) RequireValid(item *PriceLadderQuota) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceLadderQuotaValidator) ValidateAll(items []*PriceLadderQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceLadderQuotaValidator() *PriceLadderQuotaValidator {
	return &PriceLadderQuotaValidator{
		Rules: []PriceLadderQuotaRule{
			&PriceLadderQuotaRequiredNameRule{Message: "price ladder quota needs an entry"},
			&PriceLadderQuotaOwnerIDLengthRule{MaxLength: 16},
			&PriceLadderQuotaCodePrefixRule{Prefix: "Q"},
			&PriceLadderQuotaVisibleGuardRule{Limit: 8.7},
			&PriceLadderQuotaCodeLengthRule{MaxLength: 3600},
			&PriceLadderQuotaRequiredOwnerIDRule{Message: "price ladder quota needs a value"},
		},
	}
}

// PriceLadderQuotaModifier is one step of the price ladder quota calculation.
type PriceLadderQuotaModifier interface {
	Describe() string
	Adjust(item *PriceLadderQuota, value float64) float64
}

type MinimumPriceLadderQuotaAdjuster struct {
	Minimum float64
}

var _ PriceLadderQuotaModifier = (*MinimumPriceLadderQuotaAdjuster)(nil)

func (m *MinimumPriceLadderQuotaAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderQuotaAdjuster) Adjust(item *PriceLadderQuota, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPriceLadderQuotaAdjuster struct {
	Cap float64
}

var _ PriceLadderQuotaModifier = (*CapPriceLadderQuotaAdjuster)(nil)

func (c *CapPriceLadderQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderQuotaAdjuster) Adjust(item *PriceLadderQuota, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPriceLadderQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderQuotaModifier = (*FlaggedPriceLadderQuotaAdjuster)(nil)

func (f *FlaggedPriceLadderQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderQuotaAdjuster) Adjust(item *PriceLadderQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PriceLadderQuotaRetriesOffsetAdjuster struct {
	Weight float64
}

var _ PriceLadderQuotaModifier = (*PriceLadderQuotaRetriesOffsetAdjuster)(nil)

func (p *PriceLadderQuotaRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", p.Weight)
}

func (p *PriceLadderQuotaRetriesOffsetAdjuster) Adjust(item *PriceLadderQuota, value float64) float64 {
	return value + float64(item.Retries)*p.Weight
}

type RoundingPriceLadderQuotaAdjuster struct {
	Step float64
}

var _ PriceLadderQuotaModifier = (*RoundingPriceLadderQuotaAdjuster)(nil)

func (r *RoundingPriceLadderQuotaAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceLadderQuotaAdjuster) Adjust(item *PriceLadderQuota, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPriceLadderQuotaAdjuster struct {
	Percent float64
}

var _ PriceLadderQuotaModifier = (*PercentPriceLadderQuotaAdjuster)(nil)

func (p *PercentPriceLadderQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderQuotaAdjuster) Adjust(item *PriceLadderQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PriceLadderQuotaEngine runs the price ladder quota steps in order and keeps a trace of each.
type PriceLadderQuotaEngine struct {
	Steps   []PriceLadderQuotaModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderQuotaEngine) Evaluate(item *PriceLadderQuota) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceLadderQuotaEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderQuotaEngine) EvaluateAll(items []*PriceLadderQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceLadderQuotaEngine(flagsValue *flags.Registry) *PriceLadderQuotaEngine {
	return &PriceLadderQuotaEngine{
		Steps: []PriceLadderQuotaModifier{
			&MinimumPriceLadderQuotaAdjuster{Minimum: 15.1},
			&CapPriceLadderQuotaAdjuster{Cap: 2184.0},
			&FlaggedPriceLadderQuotaAdjuster{Flags: flagsValue, Flag: "price-ladder-quota-global", Percent: 0.7},
			&PriceLadderQuotaRetriesOffsetAdjuster{Weight: 0.36},
			&RoundingPriceLadderQuotaAdjuster{Step: 0.5},
			&PercentPriceLadderQuotaAdjuster{Percent: 0.7},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 34517.6,
	}
}

// ProbePriceLadderQuota runs the default retry policy against a probe that succeeds late.
func ProbePriceLadderQuota() int {
	policy := retry.DefaultPolicy("price-ladder-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PriceLadderQuotaBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func PriceLadderQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// NormalizePriceLadderQuotaCode puts a price ladder quota code in its canonical PLQ- form.
func NormalizePriceLadderQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLQ-") {
		return clean
	}
	return fmt.Sprintf("PLQ-%v", strings.ReplaceAll(clean, " ", "-"))
}
