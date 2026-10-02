package slot

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferCycleStatus where a transfer cycle is in its life cycle.
type TransferCycleStatus string

const (
	TransferCycleStatusPlanned    TransferCycleStatus = "planned"
	TransferCycleStatusScheduled  TransferCycleStatus = "scheduled"
	TransferCycleStatusInProgress TransferCycleStatus = "in_progress"
	TransferCycleStatusCompleted  TransferCycleStatus = "completed"
	TransferCycleStatusCancelled  TransferCycleStatus = "cancelled"
)

// TransferCycle is the record of a transfer cycle and its current status.
type TransferCycle struct {
	Code       string
	Title      string
	Timezone   string
	Score      float64
	UnitPrice  float64
	Label      string
	BasketSize int
	Source     string
	StartsAt   int
	Currency   string
	Retries    int
	Status     TransferCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tc *TransferCycle) IsTerminal() bool {
	switch tc.Status {
	case TransferCycleStatusCancelled:
		return true
	}
	return false
}

func (tc *TransferCycle) CanMoveTo(next TransferCycleStatus) bool {
	switch tc.Status {
	case TransferCycleStatusPlanned:
		switch next {
		case TransferCycleStatusInProgress, TransferCycleStatusCompleted:
			return true
		}
		return false
	case TransferCycleStatusScheduled:
		return next == TransferCycleStatusInProgress
	case TransferCycleStatusInProgress:
		switch next {
		case TransferCycleStatusCancelled:
			return true
		}
		return false
	case TransferCycleStatusCompleted:
		switch next {
		case TransferCycleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tc *TransferCycle) MoveTo(next TransferCycleStatus) error {
	if !tc.CanMoveTo(next) {
		return fmt.Errorf("transfer cycle %v cannot move from %v to %v", tc.Code, tc.Status, next)
	}
	tc.Status = next
	tc.StartsAt = int(time.Now().Unix())
	return nil
}

func (tc *TransferCycle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "transfer cycle", tc.Code)
}

func (tc *TransferCycle) AdjustedValue() float64 {
	return math.Round(tc.UnitPrice*float64(tc.Retries)*100) / 100
}

func (tc *TransferCycle) Copy() *TransferCycle {
	return &TransferCycle{
		Code:       tc.Code,
		Title:      tc.Title,
		Timezone:   tc.Timezone,
		Score:      tc.Score,
		UnitPrice:  tc.UnitPrice,
		Label:      tc.Label,
		BasketSize: tc.BasketSize,
		Source:     tc.Source,
		StartsAt:   tc.StartsAt,
		Currency:   tc.Currency,
		Retries:    tc.Retries,
		Status:     tc.Status,
	}
}

func (tc *TransferCycle) GroupKey() string {
	return text.Normalize(tc.Source)
}

// NewTransferCycle starts a transfer cycle in status planned.
func NewTransferCycle(code string, title string) *TransferCycle {
	return &TransferCycle{
		Code:       code,
		Title:      title,
		Timezone:   "",
		Score:      0.0,
		UnitPrice:  0.0,
		Label:      "",
		BasketSize: 0,
		Source:     "",
		StartsAt:   0,
		Currency:   "",
		Retries:    0,
		Status:     TransferCycleStatusPlanned,
	}
}

// TransferCycleRule is a rule a transfer cycle must pass. Check returns its problems, or none.
type TransferCycleRule interface {
	Check(item *TransferCycle) []string
}

type TransferCycleTitleLengthRule struct {
	MaxLength int
}

var _ TransferCycleRule = (*TransferCycleTitleLengthRule)(nil)

func (tctlr *TransferCycleTitleLengthRule) Check(item *TransferCycle) []string {
	size := len(item.Title)
	if size > tctlr.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, tctlr.MaxLength)}
	}
	return []string{}
}

type TransferCycleAllowedCurrencyRule struct {
	Allowed []string
}

var _ TransferCycleRule = (*TransferCycleAllowedCurrencyRule)(nil)

func (tcacr *TransferCycleAllowedCurrencyRule) Check(item *TransferCycle) []string {
	if len(tcacr.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tcacr.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is below minimum", item.Currency)}
	}
	return []string{}
}

type TransferCycleCodePrefixRule struct {
	Prefix string
}

var _ TransferCycleRule = (*TransferCycleCodePrefixRule)(nil)

func (tccpr *TransferCycleCodePrefixRule) Check(item *TransferCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tccpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tccpr.Prefix)}
	}
	return []string{}
}

// TransferCycleValidator runs every rule of a transfer cycle.
type TransferCycleValidator struct {
	Rules []TransferCycleRule
}

func (tcv *TransferCycleValidator) Validate(item *TransferCycle) []string {
	problems := []string{}
	for _, rule := range tcv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tcv *TransferCycleValidator) RequireValid(item *TransferCycle) error {
	problems := tcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tcv *TransferCycleValidator) ValidateAll(items []*TransferCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferCycleValidator() *TransferCycleValidator {
	return &TransferCycleValidator{
		Rules: []TransferCycleRule{
			&TransferCycleTitleLengthRule{MaxLength: 3600},
			&TransferCycleAllowedCurrencyRule{Allowed: []string{"manual", "manual", "primary"}},
			&TransferCycleCodePrefixRule{Prefix: "X"},
		},
	}
}

// TransferCycleFactor is one step of the transfer cycle calculation.
type TransferCycleFactor interface {
	Describe() string
	Adjust(item *TransferCycle, value float64) float64
}

type TieredTransferCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ TransferCycleFactor = (*TieredTransferCycleAdjuster)(nil)

func (ttca *TieredTransferCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(ttca.Bounds))
}

func (ttca *TieredTransferCycleAdjuster) Adjust(item *TransferCycle, value float64) float64 {
	for index := range len(ttca.Bounds) {
		if value <= ttca.Bounds[index] && index < len(ttca.Rates) {
			return value * ttca.Rates[index]
		}
	}
	return value
}

type CapTransferCycleAdjuster struct {
	Cap float64
}

var _ TransferCycleFactor = (*CapTransferCycleAdjuster)(nil)

func (c *CapTransferCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferCycleAdjuster) Adjust(item *TransferCycle, value float64) float64 {
	return min(value, c.Cap)
}

type TransferCycleBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ TransferCycleFactor = (*TransferCycleBasketSizeOffsetAdjuster)(nil)

func (tcbsoa *TransferCycleBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", tcbsoa.Weight)
}

func (tcbsoa *TransferCycleBasketSizeOffsetAdjuster) Adjust(item *TransferCycle, value float64) float64 {
	return value + float64(item.BasketSize)*tcbsoa.Weight
}

type MinimumTransferCycleAdjuster struct {
	Minimum float64
}

var _ TransferCycleFactor = (*MinimumTransferCycleAdjuster)(nil)

func (m *MinimumTransferCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferCycleAdjuster) Adjust(item *TransferCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentTransferCycleAdjuster struct {
	Percent float64
}

var _ TransferCycleFactor = (*PercentTransferCycleAdjuster)(nil)

func (p *PercentTransferCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferCycleAdjuster) Adjust(item *TransferCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceTransferCycleAdjuster struct {
	Factors map[string]float64
}

var _ TransferCycleFactor = (*SourceTransferCycleAdjuster)(nil)

func (s *SourceTransferCycleAdjuster) Describe() string {
	return "by source"
}

func (s *SourceTransferCycleAdjuster) Adjust(item *TransferCycle, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// TransferCycleEngine runs the transfer cycle steps in order and keeps a trace of each.
type TransferCycleEngine struct {
	Steps   []TransferCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tce *TransferCycleEngine) Evaluate(item *TransferCycle) float64 {
	current := item.AdjustedValue()
	tce.Trace = []string{}
	for _, step := range tce.Steps {
		next := step.Adjust(item, current)
		tce.Trace = append(tce.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tce.Floor, tce.Ceiling)
}

func (tce *TransferCycleEngine) Explain() string {
	return strings.Join(tce.Trace, "\n")
}

func (tce *TransferCycleEngine) EvaluateAll(items []*TransferCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tce.Evaluate(item)
	}
	return results
}

func DefaultTransferCycleEngine() *TransferCycleEngine {
	return &TransferCycleEngine{
		Steps: []TransferCycleFactor{
			&TieredTransferCycleAdjuster{
				Bounds: []float64{4148.0, 4683.0, 6669.0, 9761.0},
				Rates:  []float64{1.1, 1.1, 1.2, 0.98},
			},
			&CapTransferCycleAdjuster{Cap: 10920.0},
			&TransferCycleBasketSizeOffsetAdjuster{Weight: 1.52},
			&MinimumTransferCycleAdjuster{Minimum: 46.0},
			&PercentTransferCycleAdjuster{Percent: -0.8},
			&SourceTransferCycleAdjuster{
				Factors: map[string]float64{"north": 1.19, "retail": 1.19, "online": 1.12},
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 80377.5,
	}
}

// TransferCycleView how screens and exports show a transfer cycle.
type TransferCycleView struct {
	Code          string
	TitleText     string
	TimezoneText  string
	Score         string
	UnitPriceText string
	Label         string
	BasketSize    string
	Source        string
	StartsAt      string
	CurrencyText  string
	Retries       string
	StatusLabel   string
}

func ToTransferCycleView(item *TransferCycle) *TransferCycleView {
	return &TransferCycleView{
		Code:          item.Code,
		TitleText:     item.Title,
		TimezoneText:  text.Truncate(item.Timezone, 40),
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Label:         item.Label,
		BasketSize:    strconv.Itoa(item.BasketSize),
		Source:        item.Source,
		StartsAt:      strconv.Itoa(item.StartsAt),
		CurrencyText:  item.Currency,
		Retries:       strconv.Itoa(item.Retries),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToTransferCycleViews(items []*TransferCycle) []*TransferCycleView {
	views := []*TransferCycleView{}
	for _, item := range items {
		views = append(views, ToTransferCycleView(item))
	}
	return views
}

func SumTransferCycleView(view *TransferCycleView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedScore + parsedUnitPrice + float64(parsedBasketSize), nil
}

// NormalizeTransferCycleCode puts a transfer cycle code in its canonical TC- form.
func NormalizeTransferCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TC-") {
		return clean
	}
	return fmt.Sprintf("TC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TransferCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
