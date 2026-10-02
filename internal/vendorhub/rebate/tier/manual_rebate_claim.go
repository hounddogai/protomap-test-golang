package tier

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualRebateClaimStatus where a manual rebate claim is in its life cycle.
type ManualRebateClaimStatus string

const (
	ManualRebateClaimStatusNew     ManualRebateClaimStatus = "new"
	ManualRebateClaimStatusQueued  ManualRebateClaimStatus = "queued"
	ManualRebateClaimStatusRunning ManualRebateClaimStatus = "running"
	ManualRebateClaimStatusDone    ManualRebateClaimStatus = "done"
	ManualRebateClaimStatusFailed  ManualRebateClaimStatus = "failed"
)

// ManualRebateClaim is a manual rebate claim. Its code is unique within a tenant.
type ManualRebateClaim struct {
	Code     string
	Name     string
	Active   bool
	Retries  int
	Attempts int
	Region   string
	Timezone string
	Sequence int
	Status   ManualRebateClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualRebateClaim) IsTerminal() bool {
	switch m.Status {
	case ManualRebateClaimStatusFailed:
		return true
	}
	return false
}

func (m *ManualRebateClaim) CanMoveTo(next ManualRebateClaimStatus) bool {
	switch m.Status {
	case ManualRebateClaimStatusNew:
		return next == ManualRebateClaimStatusQueued || next == ManualRebateClaimStatusDone
	case ManualRebateClaimStatusQueued:
		return next == ManualRebateClaimStatusRunning || next == ManualRebateClaimStatusDone
	case ManualRebateClaimStatusRunning:
		return next == ManualRebateClaimStatusDone
	case ManualRebateClaimStatusDone:
		switch next {
		case ManualRebateClaimStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (m *ManualRebateClaim) MoveTo(next ManualRebateClaimStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual rebate claim %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualRebateClaim) Label() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Name)
}

func (m *ManualRebateClaim) ProjectedValue() float64 {
	return math.Round(float64(m.Retries)*float64(m.Sequence)*100) / 100
}

func (m *ManualRebateClaim) Copy() *ManualRebateClaim {
	return &ManualRebateClaim{
		Code:     m.Code,
		Name:     m.Name,
		Active:   m.Active,
		Retries:  m.Retries,
		Attempts: m.Attempts,
		Region:   m.Region,
		Timezone: m.Timezone,
		Sequence: m.Sequence,
		Status:   m.Status,
	}
}

func (m *ManualRebateClaim) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewManualRebateClaim starts a manual rebate claim in status new.
func NewManualRebateClaim(code string, name string) *ManualRebateClaim {
	return &ManualRebateClaim{
		Code:     code,
		Name:     name,
		Active:   false,
		Retries:  0,
		Attempts: 0,
		Region:   "",
		Timezone: "",
		Sequence: 0,
		Status:   ManualRebateClaimStatusNew,
	}
}

// ManualRebateClaimRule is a rule a manual rebate claim must pass. Check returns its problems, or none.
type ManualRebateClaimRule interface {
	Check(item *ManualRebateClaim) []string
}

type ManualRebateClaimActiveGuardRule struct {
	Limit int
}

var _ ManualRebateClaimRule = (*ManualRebateClaimActiveGuardRule)(nil)

func (m *ManualRebateClaimActiveGuardRule) Check(item *ManualRebateClaim) []string {
	if item.Active && item.Retries > m.Limit {
		return []string{fmt.Sprintf("retries %v exceeds %v while active", item.Retries, m.Limit)}
	}
	return []string{}
}

type ManualRebateClaimRequiredRegionRule struct {
	Message string
}

var _ ManualRebateClaimRule = (*ManualRebateClaimRequiredRegionRule)(nil)

func (m *ManualRebateClaimRequiredRegionRule) Check(item *ManualRebateClaim) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualRebateClaimTimezoneLengthRule struct {
	MaxLength int
}

var _ ManualRebateClaimRule = (*ManualRebateClaimTimezoneLengthRule)(nil)

func (m *ManualRebateClaimTimezoneLengthRule) Check(item *ManualRebateClaim) []string {
	size := len(item.Timezone)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualRebateClaimRetriesRangeRule struct {
	Min int
	Max int
}

var _ ManualRebateClaimRule = (*ManualRebateClaimRetriesRangeRule)(nil)

func (m *ManualRebateClaimRetriesRangeRule) Check(item *ManualRebateClaim) []string {
	value := item.Retries
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualRebateClaimAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ManualRebateClaimRule = (*ManualRebateClaimAttemptsRangeRule)(nil)

func (m *ManualRebateClaimAttemptsRangeRule) Check(item *ManualRebateClaim) []string {
	value := item.Attempts
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualRebateClaimNameLengthRule struct {
	MaxLength int
}

var _ ManualRebateClaimRule = (*ManualRebateClaimNameLengthRule)(nil)

func (m *ManualRebateClaimNameLengthRule) Check(item *ManualRebateClaim) []string {
	size := len(item.Name)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualRebateClaimValidator runs every rule of a manual rebate claim.
type ManualRebateClaimValidator struct {
	Rules []ManualRebateClaimRule
}

func (m *ManualRebateClaimValidator) Validate(item *ManualRebateClaim) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualRebateClaimValidator) RequireValid(item *ManualRebateClaim) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualRebateClaimValidator) ValidateAll(items []*ManualRebateClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualRebateClaimValidator() *ManualRebateClaimValidator {
	return &ManualRebateClaimValidator{
		Rules: []ManualRebateClaimRule{
			&ManualRebateClaimActiveGuardRule{Limit: 1000},
			&ManualRebateClaimRequiredRegionRule{Message: "manual rebate claim needs an entry"},
			&ManualRebateClaimTimezoneLengthRule{MaxLength: 32},
			&ManualRebateClaimRetriesRangeRule{Min: 80, Max: 86400},
			&ManualRebateClaimAttemptsRangeRule{Min: 64, Max: 3600},
			&ManualRebateClaimNameLengthRule{MaxLength: 120},
		},
	}
}

// ManualRebateClaimModifier is one step of the manual rebate claim calculation.
type ManualRebateClaimModifier interface {
	Describe() string
	Adjust(item *ManualRebateClaim, value float64) float64
}

type PercentManualRebateClaimAdjuster struct {
	Percent float64
}

var _ ManualRebateClaimModifier = (*PercentManualRebateClaimAdjuster)(nil)

func (p *PercentManualRebateClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualRebateClaimAdjuster) Adjust(item *ManualRebateClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ManualRebateClaimAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ ManualRebateClaimModifier = (*ManualRebateClaimAttemptsOffsetAdjuster)(nil)

func (m *ManualRebateClaimAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", m.Weight)
}

func (m *ManualRebateClaimAttemptsOffsetAdjuster) Adjust(item *ManualRebateClaim, value float64) float64 {
	return value + float64(item.Attempts)*m.Weight
}

type TieredManualRebateClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualRebateClaimModifier = (*TieredManualRebateClaimAdjuster)(nil)

func (tmrca *TieredManualRebateClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmrca.Bounds))
}

func (tmrca *TieredManualRebateClaimAdjuster) Adjust(item *ManualRebateClaim, value float64) float64 {
	for index := range len(tmrca.Bounds) {
		if value <= tmrca.Bounds[index] && index < len(tmrca.Rates) {
			return value * tmrca.Rates[index]
		}
	}
	return value
}

type RegionManualRebateClaimAdjuster struct {
	Factors map[string]float64
}

var _ ManualRebateClaimModifier = (*RegionManualRebateClaimAdjuster)(nil)

func (r *RegionManualRebateClaimAdjuster) Describe() string {
	return "by region"
}

func (r *RegionManualRebateClaimAdjuster) Adjust(item *ManualRebateClaim, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapManualRebateClaimAdjuster struct {
	Cap float64
}

var _ ManualRebateClaimModifier = (*CapManualRebateClaimAdjuster)(nil)

func (c *CapManualRebateClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualRebateClaimAdjuster) Adjust(item *ManualRebateClaim, value float64) float64 {
	return min(value, c.Cap)
}

// ManualRebateClaimEngine runs the manual rebate claim steps in order and keeps a trace of each.
type ManualRebateClaimEngine struct {
	Steps   []ManualRebateClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualRebateClaimEngine) Price(item *ManualRebateClaim) float64 {
	current := item.ProjectedValue()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualRebateClaimEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualRebateClaimEngine) EvaluateAll(items []*ManualRebateClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultManualRebateClaimEngine() *ManualRebateClaimEngine {
	return &ManualRebateClaimEngine{
		Steps: []ManualRebateClaimModifier{
			&PercentManualRebateClaimAdjuster{Percent: -0.1},
			&ManualRebateClaimAttemptsOffsetAdjuster{Weight: 1.34},
			&TieredManualRebateClaimAdjuster{
				Bounds: []float64{2976.0, 4327.0, 6013.0, 8391.0},
				Rates:  []float64{1.01, 1.04, 1.2, 0.84},
			},
			&RegionManualRebateClaimAdjuster{
				Factors: map[string]float64{"central": 1.23, "west": 0.98, "online": 0.97},
			},
			&CapManualRebateClaimAdjuster{Cap: 12443.0},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 33830.9,
	}
}

// ManualRebateClaimReport totals of manual rebate claims by region.
type ManualRebateClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualRebateClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualRebateClaimReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualRebateClaimReport(title string, items []*ManualRebateClaim, clockValue clock.Clock) *ManualRebateClaimReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedValue()
		counts[key] += 1
	}
	return &ManualRebateClaimReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeManualRebateClaim runs the default retry policy against a probe that succeeds late.
func ProbeManualRebateClaim() int {
	policy := retry.DefaultPolicy("manual-rebate-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ManualRebateClaimBudgetFit counts how many amounts fit in a budget of 20349.0, in order.
func ManualRebateClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20349.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualRebateClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

// ClassifyManualRebateClaim names the band a manual rebate claim score falls in.
func ClassifyManualRebateClaim(score float64) string {
	if score < 9.4 {
		return "high"
	}
	if score < 10.8 {
		return "minimal"
	}
	if score < 62.0 {
		return "watch"
	}
	return "medium"
}
