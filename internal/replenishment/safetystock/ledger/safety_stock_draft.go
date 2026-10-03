package ledger

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockDraftStatus where a safety stock draft is in its life cycle.
type SafetyStockDraftStatus string

const (
	SafetyStockDraftStatusNew     SafetyStockDraftStatus = "new"
	SafetyStockDraftStatusQueued  SafetyStockDraftStatus = "queued"
	SafetyStockDraftStatusRunning SafetyStockDraftStatus = "running"
	SafetyStockDraftStatusDone    SafetyStockDraftStatus = "done"
	SafetyStockDraftStatusFailed  SafetyStockDraftStatus = "failed"
)

// SafetyStockDraft is the record of a safety stock draft and its current status.
type SafetyStockDraft struct {
	Code      string
	Label     string
	Country   string
	Limit     int
	Quantity  int
	ExpiresAt int
	EndsAt    int
	Timezone  string
	PromoCode string
	Status    SafetyStockDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockDraft) IsTerminal() bool {
	switch s.Status {
	case SafetyStockDraftStatusFailed:
		return true
	}
	return false
}

func (s *SafetyStockDraft) CanMoveTo(next SafetyStockDraftStatus) bool {
	switch s.Status {
	case SafetyStockDraftStatusNew:
		switch next {
		case SafetyStockDraftStatusDone, SafetyStockDraftStatusFailed:
			return true
		}
		return false
	case SafetyStockDraftStatusQueued:
		return next == SafetyStockDraftStatusRunning || next == SafetyStockDraftStatusFailed
	case SafetyStockDraftStatusRunning:
		return next == SafetyStockDraftStatusDone || next == SafetyStockDraftStatusFailed
	case SafetyStockDraftStatusDone:
		return next == SafetyStockDraftStatusFailed
	}
	return false
}

func (s *SafetyStockDraft) MoveTo(next SafetyStockDraftStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock draft %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SafetyStockDraft) ProjectedValue() float64 {
	return math.Round(float64(s.Limit)*float64(s.ExpiresAt)*100) / 100
}

func (s *SafetyStockDraft) Copy() *SafetyStockDraft {
	return &SafetyStockDraft{
		Code:      s.Code,
		Label:     s.Label,
		Country:   s.Country,
		Limit:     s.Limit,
		Quantity:  s.Quantity,
		ExpiresAt: s.ExpiresAt,
		EndsAt:    s.EndsAt,
		Timezone:  s.Timezone,
		PromoCode: s.PromoCode,
		Status:    s.Status,
	}
}

func (s *SafetyStockDraft) GroupKey() string {
	return text.Normalize(s.Country)
}

// NewSafetyStockDraft starts a safety stock draft in status new.
func NewSafetyStockDraft(code string, label string) *SafetyStockDraft {
	return &SafetyStockDraft{
		Code:      code,
		Label:     label,
		Country:   "",
		Limit:     0,
		Quantity:  0,
		ExpiresAt: 0,
		EndsAt:    0,
		Timezone:  "",
		PromoCode: "",
		Status:    SafetyStockDraftStatusNew,
	}
}

// SafetyStockDraftRule is a rule a safety stock draft must pass. Check returns its problems, or none.
type SafetyStockDraftRule interface {
	Check(item *SafetyStockDraft) []string
}

type SafetyStockDraftExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ SafetyStockDraftRule = (*SafetyStockDraftExpiresAtRangeRule)(nil)

func (s *SafetyStockDraftExpiresAtRangeRule) Check(item *SafetyStockDraft) []string {
	value := item.ExpiresAt
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockDraftRequiredCountryRule struct {
	Message string
}

var _ SafetyStockDraftRule = (*SafetyStockDraftRequiredCountryRule)(nil)

func (s *SafetyStockDraftRequiredCountryRule) Check(item *SafetyStockDraft) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockDraftRequiredCodeRule struct {
	Message string
}

var _ SafetyStockDraftRule = (*SafetyStockDraftRequiredCodeRule)(nil)

func (s *SafetyStockDraftRequiredCodeRule) Check(item *SafetyStockDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockDraftAllowedCodeRule struct {
	Allowed []string
}

var _ SafetyStockDraftRule = (*SafetyStockDraftAllowedCodeRule)(nil)

func (s *SafetyStockDraftAllowedCodeRule) Check(item *SafetyStockDraft) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

// SafetyStockDraftValidator runs every rule of a safety stock draft.
type SafetyStockDraftValidator struct {
	Rules []SafetyStockDraftRule
}

func (s *SafetyStockDraftValidator) Validate(item *SafetyStockDraft) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SafetyStockDraftValidator) RequireValid(item *SafetyStockDraft) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockDraftValidator) ValidateAll(items []*SafetyStockDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockDraftValidator() *SafetyStockDraftValidator {
	return &SafetyStockDraftValidator{
		Rules: []SafetyStockDraftRule{
			&SafetyStockDraftExpiresAtRangeRule{Min: 16, Max: 255},
			&SafetyStockDraftRequiredCountryRule{Message: "safety stock draft needs a value"},
			&SafetyStockDraftRequiredCodeRule{Message: "safety stock draft needs an entry"},
			&SafetyStockDraftAllowedCodeRule{Allowed: []string{"weighted", "global", "primary"}},
		},
	}
}

// SafetyStockDraftAdjuster is one step of the safety stock draft calculation.
type SafetyStockDraftAdjuster interface {
	Describe() string
	Adjust(item *SafetyStockDraft, value float64) float64
}

type RoundingSafetyStockDraftAdjuster struct {
	Step float64
}

var _ SafetyStockDraftAdjuster = (*RoundingSafetyStockDraftAdjuster)(nil)

func (r *RoundingSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockDraftAdjuster) Adjust(item *SafetyStockDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapSafetyStockDraftAdjuster struct {
	Cap float64
}

var _ SafetyStockDraftAdjuster = (*CapSafetyStockDraftAdjuster)(nil)

func (c *CapSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockDraftAdjuster) Adjust(item *SafetyStockDraft, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSafetyStockDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SafetyStockDraftAdjuster = (*FlaggedSafetyStockDraftAdjuster)(nil)

func (f *FlaggedSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSafetyStockDraftAdjuster) Adjust(item *SafetyStockDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSafetyStockDraftAdjuster struct {
	Minimum float64
}

var _ SafetyStockDraftAdjuster = (*MinimumSafetyStockDraftAdjuster)(nil)

func (m *MinimumSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSafetyStockDraftAdjuster) Adjust(item *SafetyStockDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CountrySafetyStockDraftAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockDraftAdjuster = (*CountrySafetyStockDraftAdjuster)(nil)

func (c *CountrySafetyStockDraftAdjuster) Describe() string {
	return "by country"
}

func (c *CountrySafetyStockDraftAdjuster) Adjust(item *SafetyStockDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentSafetyStockDraftAdjuster struct {
	Percent float64
}

var _ SafetyStockDraftAdjuster = (*PercentSafetyStockDraftAdjuster)(nil)

func (p *PercentSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockDraftAdjuster) Adjust(item *SafetyStockDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// SafetyStockDraftEngine runs the safety stock draft steps in order and keeps a trace of each.
type SafetyStockDraftEngine struct {
	Steps   []SafetyStockDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockDraftEngine) Price(item *SafetyStockDraft) float64 {
	current := item.ProjectedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SafetyStockDraftEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockDraftEngine) EvaluateAll(items []*SafetyStockDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSafetyStockDraftEngine(flagsValue *flags.Registry) *SafetyStockDraftEngine {
	return &SafetyStockDraftEngine{
		Steps: []SafetyStockDraftAdjuster{
			&RoundingSafetyStockDraftAdjuster{Step: 1.0},
			&CapSafetyStockDraftAdjuster{Cap: 33543.0},
			&FlaggedSafetyStockDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "safety-stock-draft-rolling",
				Percent: 9.7,
			},
			&MinimumSafetyStockDraftAdjuster{Minimum: 9.8},
			&CountrySafetyStockDraftAdjuster{Factors: map[string]float64{"retail": 1.2, "online": 1.32}},
			&PercentSafetyStockDraftAdjuster{Percent: -5.9},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 96207.9,
	}
}

// SafetyStockDraftReport totals of safety stock drafts by country.
type SafetyStockDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockDraftReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"country", "count", "total", "share"})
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

func BuildSafetyStockDraftReport(title string, items []*SafetyStockDraft, clockValue clock.Clock) *SafetyStockDraftReport {
	groups := collections.GroupBy(items, func(entry *SafetyStockDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SafetyStockDraft) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &SafetyStockDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func SafetyStockDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func SafetyStockDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeSafetyStockDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
