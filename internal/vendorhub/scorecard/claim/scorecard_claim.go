// Package claim holds the scorecard claim records of vendorhub's scorecard work, and the rules, stores, and
// calculations around them.
package claim

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScorecardClaimStatus where a scorecard claim is in its life cycle.
type ScorecardClaimStatus string

const (
	ScorecardClaimStatusRequested ScorecardClaimStatus = "requested"
	ScorecardClaimStatusGranted   ScorecardClaimStatus = "granted"
	ScorecardClaimStatusRevoked   ScorecardClaimStatus = "revoked"
	ScorecardClaimStatusExpired   ScorecardClaimStatus = "expired"
)

// ScorecardClaim is one scorecard claim, with what the planners need to act on it.
type ScorecardClaim struct {
	Code    string
	Label   string
	Weight  float64
	Ceiling float64
	Amount  float64
	Status  ScorecardClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScorecardClaim) IsTerminal() bool {
	switch s.Status {
	case ScorecardClaimStatusExpired:
		return true
	}
	return false
}

func (s *ScorecardClaim) CanMoveTo(next ScorecardClaimStatus) bool {
	switch s.Status {
	case ScorecardClaimStatusRequested:
		switch next {
		case ScorecardClaimStatusGranted:
			return true
		}
		return false
	case ScorecardClaimStatusGranted:
		return next == ScorecardClaimStatusRevoked
	case ScorecardClaimStatusRevoked:
		return next == ScorecardClaimStatusExpired
	}
	return false
}

func (s *ScorecardClaim) MoveTo(next ScorecardClaimStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scorecard claim %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScorecardClaim) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ScorecardClaim) ProjectedLoad() float64 {
	return math.Round(s.Amount*s.Weight*100) / 100
}

func (s *ScorecardClaim) Copy() *ScorecardClaim {
	return &ScorecardClaim{
		Code:    s.Code,
		Label:   s.Label,
		Weight:  s.Weight,
		Ceiling: s.Ceiling,
		Amount:  s.Amount,
		Status:  s.Status,
	}
}

func (s *ScorecardClaim) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScorecardClaim starts a scorecard claim in status requested.
func NewScorecardClaim(code string, label string) *ScorecardClaim {
	return &ScorecardClaim{
		Code:    code,
		Label:   label,
		Weight:  0.0,
		Ceiling: 0.0,
		Amount:  0.0,
		Status:  ScorecardClaimStatusRequested,
	}
}

// ScorecardClaimRule is a rule a scorecard claim must pass. Check returns its problems, or none.
type ScorecardClaimRule interface {
	Check(item *ScorecardClaim) []string
}

type ScorecardClaimWeightRangeRule struct {
	Min float64
	Max float64
}

var _ ScorecardClaimRule = (*ScorecardClaimWeightRangeRule)(nil)

func (s *ScorecardClaimWeightRangeRule) Check(item *ScorecardClaim) []string {
	value := item.Weight
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, s.Max))
	}
	return problems
}

type ScorecardClaimLabelLengthRule struct {
	MaxLength int
}

var _ ScorecardClaimRule = (*ScorecardClaimLabelLengthRule)(nil)

func (s *ScorecardClaimLabelLengthRule) Check(item *ScorecardClaim) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardClaimCodeLengthRule struct {
	MaxLength int
}

var _ ScorecardClaimRule = (*ScorecardClaimCodeLengthRule)(nil)

func (s *ScorecardClaimCodeLengthRule) Check(item *ScorecardClaim) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScorecardClaimRequiredLabelRule struct {
	Message string
}

var _ ScorecardClaimRule = (*ScorecardClaimRequiredLabelRule)(nil)

func (s *ScorecardClaimRequiredLabelRule) Check(item *ScorecardClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScorecardClaimValidator runs every rule of a scorecard claim.
type ScorecardClaimValidator struct {
	Rules []ScorecardClaimRule
}

func (s *ScorecardClaimValidator) Validate(item *ScorecardClaim) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScorecardClaimValidator) RequireValid(item *ScorecardClaim) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScorecardClaimValidator) ValidateAll(items []*ScorecardClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScorecardClaimValidator() *ScorecardClaimValidator {
	return &ScorecardClaimValidator{
		Rules: []ScorecardClaimRule{
			&ScorecardClaimWeightRangeRule{Min: 7.5, Max: 4766.6},
			&ScorecardClaimLabelLengthRule{MaxLength: 64},
			&ScorecardClaimCodeLengthRule{MaxLength: 1000},
			&ScorecardClaimRequiredLabelRule{Message: "scorecard claim needs a value"},
		},
	}
}

// ScorecardClaimFactor is one step of the scorecard claim calculation.
type ScorecardClaimFactor interface {
	Describe() string
	Adjust(item *ScorecardClaim, value float64) float64
}

type CapScorecardClaimAdjuster struct {
	Cap float64
}

var _ ScorecardClaimFactor = (*CapScorecardClaimAdjuster)(nil)

func (c *CapScorecardClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScorecardClaimAdjuster) Adjust(item *ScorecardClaim, value float64) float64 {
	return min(value, c.Cap)
}

type ScorecardClaimWeightOffsetAdjuster struct {
	Weight float64
}

var _ ScorecardClaimFactor = (*ScorecardClaimWeightOffsetAdjuster)(nil)

func (s *ScorecardClaimWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", s.Weight)
}

func (s *ScorecardClaimWeightOffsetAdjuster) Adjust(item *ScorecardClaim, value float64) float64 {
	return value + item.Weight*s.Weight
}

type TieredScorecardClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScorecardClaimFactor = (*TieredScorecardClaimAdjuster)(nil)

func (tsca *TieredScorecardClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsca.Bounds))
}

func (tsca *TieredScorecardClaimAdjuster) Adjust(item *ScorecardClaim, value float64) float64 {
	for index := range len(tsca.Bounds) {
		if value <= tsca.Bounds[index] && index < len(tsca.Rates) {
			return value * tsca.Rates[index]
		}
	}
	return value
}

type MinimumScorecardClaimAdjuster struct {
	Minimum float64
}

var _ ScorecardClaimFactor = (*MinimumScorecardClaimAdjuster)(nil)

func (m *MinimumScorecardClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScorecardClaimAdjuster) Adjust(item *ScorecardClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedScorecardClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScorecardClaimFactor = (*FlaggedScorecardClaimAdjuster)(nil)

func (f *FlaggedScorecardClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScorecardClaimAdjuster) Adjust(item *ScorecardClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScorecardClaimEngine runs the scorecard claim steps in order and keeps a trace of each.
type ScorecardClaimEngine struct {
	Steps   []ScorecardClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScorecardClaimEngine) Run(item *ScorecardClaim) float64 {
	current := item.ProjectedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScorecardClaimEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScorecardClaimEngine) EvaluateAll(items []*ScorecardClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScorecardClaimEngine(flagsValue *flags.Registry) *ScorecardClaimEngine {
	return &ScorecardClaimEngine{
		Steps: []ScorecardClaimFactor{
			&CapScorecardClaimAdjuster{Cap: 19065.0},
			&ScorecardClaimWeightOffsetAdjuster{Weight: 0.54},
			&TieredScorecardClaimAdjuster{
				Bounds: []float64{3495.0, 7133.0, 9485.0},
				Rates:  []float64{0.99, 0.98, 0.94},
			},
			&MinimumScorecardClaimAdjuster{Minimum: 15.8},
			&FlaggedScorecardClaimAdjuster{Flags: flagsValue, Flag: "scorecard-claim-seasonal", Percent: 3.7},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 82139.8,
	}
}

// ScorecardClaimView how screens and exports show a scorecard claim.
type ScorecardClaimView struct {
	CodeText    string
	Label       string
	WeightText  string
	Ceiling     string
	Amount      string
	StatusLabel string
}

func ToScorecardClaimView(item *ScorecardClaim) *ScorecardClaimView {
	return &ScorecardClaimView{
		CodeText:    item.Code,
		Label:       item.Label,
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScorecardClaimViews(items []*ScorecardClaim) []*ScorecardClaimView {
	views := []*ScorecardClaimView{}
	for _, item := range items {
		views = append(views, ToScorecardClaimView(item))
	}
	return views
}

func SumScorecardClaimView(view *ScorecardClaimView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedWeight + parsedCeiling + parsedAmount, nil
}

// ScorecardClaimReport totals of scorecard claims by label.
type ScorecardClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScorecardClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScorecardClaimReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScorecardClaimReport(title string, items []*ScorecardClaim, clockValue clock.Clock) *ScorecardClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &ScorecardClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ScorecardClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// NormalizeScorecardClaimCode puts a scorecard claim code in its canonical SC- form.
func NormalizeScorecardClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SC-") {
		return clean
	}
	return fmt.Sprintf("SC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ScorecardClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
