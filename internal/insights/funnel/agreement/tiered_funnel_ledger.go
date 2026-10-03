package agreement

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredFunnelLedgerStatus where a tiered funnel ledger is in its life cycle.
type TieredFunnelLedgerStatus string

const (
	TieredFunnelLedgerStatusOpen     TieredFunnelLedgerStatus = "open"
	TieredFunnelLedgerStatusInReview TieredFunnelLedgerStatus = "in_review"
	TieredFunnelLedgerStatusResolved TieredFunnelLedgerStatus = "resolved"
	TieredFunnelLedgerStatusReopened TieredFunnelLedgerStatus = "reopened"
	TieredFunnelLedgerStatusArchived TieredFunnelLedgerStatus = "archived"
)

// TieredFunnelLedger is one tiered funnel ledger, with what the planners need to act on it.
type TieredFunnelLedger struct {
	Code            string
	Label           string
	DurationMinutes int
	Source          string
	Notes           string
	WindowDays      int
	Revision        int
	PackSize        int
	Aisle           string
	StoreID         string
	Status          TieredFunnelLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tfl *TieredFunnelLedger) IsTerminal() bool {
	switch tfl.Status {
	case TieredFunnelLedgerStatusArchived:
		return true
	}
	return false
}

func (tfl *TieredFunnelLedger) CanMoveTo(next TieredFunnelLedgerStatus) bool {
	switch tfl.Status {
	case TieredFunnelLedgerStatusOpen:
		switch next {
		case TieredFunnelLedgerStatusReopened, TieredFunnelLedgerStatusArchived:
			return true
		}
		return false
	case TieredFunnelLedgerStatusInReview:
		switch next {
		case TieredFunnelLedgerStatusReopened, TieredFunnelLedgerStatusArchived:
			return true
		}
		return false
	case TieredFunnelLedgerStatusResolved:
		return next == TieredFunnelLedgerStatusReopened || next == TieredFunnelLedgerStatusArchived
	case TieredFunnelLedgerStatusReopened:
		return next == TieredFunnelLedgerStatusArchived
	}
	return false
}

func (tfl *TieredFunnelLedger) MoveTo(next TieredFunnelLedgerStatus) error {
	if !tfl.CanMoveTo(next) {
		return fmt.Errorf("tiered funnel ledger %v cannot move from %v to %v", tfl.Code, tfl.Status, next)
	}
	tfl.Status = next
	tfl.Revision += 1
	return nil
}

func (tfl *TieredFunnelLedger) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", tfl.Code, tfl.Label)
}

func (tfl *TieredFunnelLedger) NetVolume() float64 {
	return math.Round((float64(tfl.PackSize)+float64(tfl.WindowDays))*100) / 100
}

func (tfl *TieredFunnelLedger) Copy() *TieredFunnelLedger {
	return &TieredFunnelLedger{
		Code:            tfl.Code,
		Label:           tfl.Label,
		DurationMinutes: tfl.DurationMinutes,
		Source:          tfl.Source,
		Notes:           tfl.Notes,
		WindowDays:      tfl.WindowDays,
		Revision:        tfl.Revision,
		PackSize:        tfl.PackSize,
		Aisle:           tfl.Aisle,
		StoreID:         tfl.StoreID,
		Status:          tfl.Status,
	}
}

func (tfl *TieredFunnelLedger) GroupKey() string {
	return text.Normalize(tfl.Source)
}

// NewTieredFunnelLedger starts a tiered funnel ledger in status open.
func NewTieredFunnelLedger(code string, label string) *TieredFunnelLedger {
	return &TieredFunnelLedger{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		Source:          "",
		Notes:           "",
		WindowDays:      0,
		Revision:        0,
		PackSize:        0,
		Aisle:           "",
		StoreID:         "",
		Status:          TieredFunnelLedgerStatusOpen,
	}
}

// TieredFunnelLedgerRule is a rule a tiered funnel ledger must pass. Check returns its problems, or none.
type TieredFunnelLedgerRule interface {
	Check(item *TieredFunnelLedger) []string
}

type TieredFunnelLedgerRequiredNotesRule struct {
	Message string
}

var _ TieredFunnelLedgerRule = (*TieredFunnelLedgerRequiredNotesRule)(nil)

func (tflrnr *TieredFunnelLedgerRequiredNotesRule) Check(item *TieredFunnelLedger) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{tflrnr.Message}
	}
	return []string{}
}

type TieredFunnelLedgerRevisionRangeRule struct {
	Min int
	Max int
}

var _ TieredFunnelLedgerRule = (*TieredFunnelLedgerRevisionRangeRule)(nil)

func (tflrrr *TieredFunnelLedgerRevisionRangeRule) Check(item *TieredFunnelLedger) []string {
	value := item.Revision
	problems := []string{}
	if value < tflrrr.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, tflrrr.Min))
	}
	if value > tflrrr.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, tflrrr.Max))
	}
	return problems
}

type TieredFunnelLedgerNotesLengthRule struct {
	MaxLength int
}

var _ TieredFunnelLedgerRule = (*TieredFunnelLedgerNotesLengthRule)(nil)

func (tflnlr *TieredFunnelLedgerNotesLengthRule) Check(item *TieredFunnelLedger) []string {
	size := len(item.Notes)
	if size > tflnlr.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, tflnlr.MaxLength)}
	}
	return []string{}
}

// TieredFunnelLedgerValidator runs every rule of a tiered funnel ledger.
type TieredFunnelLedgerValidator struct {
	Rules []TieredFunnelLedgerRule
}

func (tflv *TieredFunnelLedgerValidator) Validate(item *TieredFunnelLedger) []string {
	problems := []string{}
	for _, rule := range tflv.Rules {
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

func (tflv *TieredFunnelLedgerValidator) RequireValid(item *TieredFunnelLedger) error {
	problems := tflv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tflv *TieredFunnelLedgerValidator) ValidateAll(items []*TieredFunnelLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tflv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredFunnelLedgerValidator() *TieredFunnelLedgerValidator {
	return &TieredFunnelLedgerValidator{
		Rules: []TieredFunnelLedgerRule{
			&TieredFunnelLedgerRequiredNotesRule{Message: "tiered funnel ledger needs this field"},
			&TieredFunnelLedgerRevisionRangeRule{Min: 120, Max: 3600},
			&TieredFunnelLedgerNotesLengthRule{MaxLength: 32},
		},
	}
}

// TieredFunnelLedgerModifier is one step of the tiered funnel ledger calculation.
type TieredFunnelLedgerModifier interface {
	Describe() string
	Adjust(item *TieredFunnelLedger, value float64) float64
}

type PercentTieredFunnelLedgerAdjuster struct {
	Percent float64
}

var _ TieredFunnelLedgerModifier = (*PercentTieredFunnelLedgerAdjuster)(nil)

func (p *PercentTieredFunnelLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredFunnelLedgerAdjuster) Adjust(item *TieredFunnelLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredFunnelLedgerWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ TieredFunnelLedgerModifier = (*TieredFunnelLedgerWindowDaysOffsetAdjuster)(nil)

func (tflwdoa *TieredFunnelLedgerWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", tflwdoa.Weight)
}

func (tflwdoa *TieredFunnelLedgerWindowDaysOffsetAdjuster) Adjust(item *TieredFunnelLedger, value float64) float64 {
	return value + float64(item.WindowDays)*tflwdoa.Weight
}

type MinimumTieredFunnelLedgerAdjuster struct {
	Minimum float64
}

var _ TieredFunnelLedgerModifier = (*MinimumTieredFunnelLedgerAdjuster)(nil)

func (m *MinimumTieredFunnelLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredFunnelLedgerAdjuster) Adjust(item *TieredFunnelLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type SourceTieredFunnelLedgerAdjuster struct {
	Factors map[string]float64
}

var _ TieredFunnelLedgerModifier = (*SourceTieredFunnelLedgerAdjuster)(nil)

func (s *SourceTieredFunnelLedgerAdjuster) Describe() string {
	return "by source"
}

func (s *SourceTieredFunnelLedgerAdjuster) Adjust(item *TieredFunnelLedger, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTieredFunnelLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredFunnelLedgerModifier = (*FlaggedTieredFunnelLedgerAdjuster)(nil)

func (f *FlaggedTieredFunnelLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredFunnelLedgerAdjuster) Adjust(item *TieredFunnelLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// TieredFunnelLedgerEngine runs the tiered funnel ledger steps in order and keeps a trace of each.
type TieredFunnelLedgerEngine struct {
	Steps   []TieredFunnelLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tfle *TieredFunnelLedgerEngine) Price(item *TieredFunnelLedger) float64 {
	current := item.NetVolume()
	tfle.Trace = []string{}
	for index := range len(tfle.Steps) {
		step := tfle.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tfle.Trace = append(tfle.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tfle.Floor {
		return tfle.Floor
	}
	if current > tfle.Ceiling {
		return tfle.Ceiling
	}
	return current
}

func (tfle *TieredFunnelLedgerEngine) Explain() string {
	return strings.Join(tfle.Trace, "\n")
}

func (tfle *TieredFunnelLedgerEngine) EvaluateAll(items []*TieredFunnelLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tfle.Price(item)
	}
	return results
}

func DefaultTieredFunnelLedgerEngine(flagsValue *flags.Registry) *TieredFunnelLedgerEngine {
	return &TieredFunnelLedgerEngine{
		Steps: []TieredFunnelLedgerModifier{
			&PercentTieredFunnelLedgerAdjuster{Percent: -4.6},
			&TieredFunnelLedgerWindowDaysOffsetAdjuster{Weight: 0.77},
			&MinimumTieredFunnelLedgerAdjuster{Minimum: 1.7},
			&SourceTieredFunnelLedgerAdjuster{
				Factors: map[string]float64{"south": 0.87, "east": 0.91, "retail": 0.75},
			},
			&FlaggedTieredFunnelLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-funnel-ledger-lenient",
				Percent: -6.6,
			},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 81757.2,
	}
}

// NormalizeTieredFunnelLedgerCode puts a tiered funnel ledger code in its canonical TFL- form.
func NormalizeTieredFunnelLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TFL-") {
		return clean
	}
	return fmt.Sprintf("TFL-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeTieredFunnelLedger runs the default retry policy against a probe that succeeds late.
func ProbeTieredFunnelLedger() int {
	policy := retry.DefaultPolicy("tiered-funnel-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
