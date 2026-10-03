package recorditem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualPriceZoneAuditStatus where a manual price zone audit is in its life cycle.
type ManualPriceZoneAuditStatus string

const (
	ManualPriceZoneAuditStatusRequested ManualPriceZoneAuditStatus = "requested"
	ManualPriceZoneAuditStatusGranted   ManualPriceZoneAuditStatus = "granted"
	ManualPriceZoneAuditStatusRevoked   ManualPriceZoneAuditStatus = "revoked"
	ManualPriceZoneAuditStatusExpired   ManualPriceZoneAuditStatus = "expired"
)

// ManualPriceZoneAudit is the record of a manual price zone audit and its current status.
type ManualPriceZoneAudit struct {
	Code       string
	Name       string
	Version    int
	FloorValue float64
	Capacity   int
	Status     ManualPriceZoneAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualPriceZoneAudit) IsTerminal() bool {
	switch m.Status {
	case ManualPriceZoneAuditStatusExpired:
		return true
	}
	return false
}

func (m *ManualPriceZoneAudit) CanMoveTo(next ManualPriceZoneAuditStatus) bool {
	switch m.Status {
	case ManualPriceZoneAuditStatusRequested:
		return next == ManualPriceZoneAuditStatusExpired
	case ManualPriceZoneAuditStatusGranted:
		switch next {
		case ManualPriceZoneAuditStatusRevoked, ManualPriceZoneAuditStatusExpired:
			return true
		}
		return false
	case ManualPriceZoneAuditStatusRevoked:
		return next == ManualPriceZoneAuditStatusExpired
	}
	return false
}

func (m *ManualPriceZoneAudit) MoveTo(next ManualPriceZoneAuditStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual price zone audit %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Version += 1
	return nil
}

func (m *ManualPriceZoneAudit) Label() string {
	return fmt.Sprintf("%v %v", "manual price zone audit", m.Code)
}

func (m *ManualPriceZoneAudit) EffectiveLoad() float64 {
	return math.Round((m.FloorValue-float64(m.Capacity))*100) / 100
}

func (m *ManualPriceZoneAudit) Copy() *ManualPriceZoneAudit {
	return &ManualPriceZoneAudit{
		Code:       m.Code,
		Name:       m.Name,
		Version:    m.Version,
		FloorValue: m.FloorValue,
		Capacity:   m.Capacity,
		Status:     m.Status,
	}
}

func (m *ManualPriceZoneAudit) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualPriceZoneAudit starts a manual price zone audit in status requested.
func NewManualPriceZoneAudit(code string, name string) *ManualPriceZoneAudit {
	return &ManualPriceZoneAudit{
		Code:       code,
		Name:       name,
		Version:    0,
		FloorValue: 0.0,
		Capacity:   0,
		Status:     ManualPriceZoneAuditStatusRequested,
	}
}

// ManualPriceZoneAuditRule is a rule a manual price zone audit must pass. Check returns its problems, or
// none.
type ManualPriceZoneAuditRule interface {
	Check(item *ManualPriceZoneAudit) []string
}

type ManualPriceZoneAuditRequiredCodeRule struct {
	Message string
}

var _ ManualPriceZoneAuditRule = (*ManualPriceZoneAuditRequiredCodeRule)(nil)

func (m *ManualPriceZoneAuditRequiredCodeRule) Check(item *ManualPriceZoneAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPriceZoneAuditRequiredNameRule struct {
	Message string
}

var _ ManualPriceZoneAuditRule = (*ManualPriceZoneAuditRequiredNameRule)(nil)

func (m *ManualPriceZoneAuditRequiredNameRule) Check(item *ManualPriceZoneAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualPriceZoneAuditCapacityRangeRule struct {
	Min int
	Max int
}

var _ ManualPriceZoneAuditRule = (*ManualPriceZoneAuditCapacityRangeRule)(nil)

func (m *ManualPriceZoneAuditCapacityRangeRule) Check(item *ManualPriceZoneAudit) []string {
	value := item.Capacity
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

// ManualPriceZoneAuditValidator runs every rule of a manual price zone audit.
type ManualPriceZoneAuditValidator struct {
	Rules []ManualPriceZoneAuditRule
}

func (m *ManualPriceZoneAuditValidator) Validate(item *ManualPriceZoneAudit) []string {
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

func (m *ManualPriceZoneAuditValidator) RequireValid(item *ManualPriceZoneAudit) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualPriceZoneAuditValidator) ValidateAll(items []*ManualPriceZoneAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualPriceZoneAuditValidator() *ManualPriceZoneAuditValidator {
	return &ManualPriceZoneAuditValidator{
		Rules: []ManualPriceZoneAuditRule{
			&ManualPriceZoneAuditRequiredCodeRule{Message: "manual price zone audit needs a value"},
			&ManualPriceZoneAuditRequiredNameRule{Message: "manual price zone audit needs a value"},
			&ManualPriceZoneAuditCapacityRangeRule{Min: 64, Max: 3600},
		},
	}
}

// ManualPriceZoneAuditFactor is one step of the manual price zone audit calculation.
type ManualPriceZoneAuditFactor interface {
	Describe() string
	Adjust(item *ManualPriceZoneAudit, value float64) float64
}

type NameManualPriceZoneAuditAdjuster struct {
	Factors map[string]float64
}

var _ ManualPriceZoneAuditFactor = (*NameManualPriceZoneAuditAdjuster)(nil)

func (n *NameManualPriceZoneAuditAdjuster) Describe() string {
	return "by name"
}

func (n *NameManualPriceZoneAuditAdjuster) Adjust(item *ManualPriceZoneAudit, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredManualPriceZoneAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualPriceZoneAuditFactor = (*TieredManualPriceZoneAuditAdjuster)(nil)

func (tmpzaa *TieredManualPriceZoneAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmpzaa.Bounds))
}

func (tmpzaa *TieredManualPriceZoneAuditAdjuster) Adjust(item *ManualPriceZoneAudit, value float64) float64 {
	for index := range len(tmpzaa.Bounds) {
		if value <= tmpzaa.Bounds[index] && index < len(tmpzaa.Rates) {
			return value * tmpzaa.Rates[index]
		}
	}
	return value
}

type RoundingManualPriceZoneAuditAdjuster struct {
	Step float64
}

var _ ManualPriceZoneAuditFactor = (*RoundingManualPriceZoneAuditAdjuster)(nil)

func (r *RoundingManualPriceZoneAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualPriceZoneAuditAdjuster) Adjust(item *ManualPriceZoneAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedManualPriceZoneAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualPriceZoneAuditFactor = (*FlaggedManualPriceZoneAuditAdjuster)(nil)

func (f *FlaggedManualPriceZoneAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualPriceZoneAuditAdjuster) Adjust(item *ManualPriceZoneAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentManualPriceZoneAuditAdjuster struct {
	Percent float64
}

var _ ManualPriceZoneAuditFactor = (*PercentManualPriceZoneAuditAdjuster)(nil)

func (p *PercentManualPriceZoneAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualPriceZoneAuditAdjuster) Adjust(item *ManualPriceZoneAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ManualPriceZoneAuditFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ManualPriceZoneAuditFactor = (*ManualPriceZoneAuditFloorValueOffsetAdjuster)(nil)

func (m *ManualPriceZoneAuditFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", m.Weight)
}

func (m *ManualPriceZoneAuditFloorValueOffsetAdjuster) Adjust(item *ManualPriceZoneAudit, value float64) float64 {
	return value + item.FloorValue*m.Weight
}

// ManualPriceZoneAuditEngine runs the manual price zone audit steps in order and keeps a trace of each.
type ManualPriceZoneAuditEngine struct {
	Steps   []ManualPriceZoneAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualPriceZoneAuditEngine) Evaluate(item *ManualPriceZoneAudit) float64 {
	current := item.EffectiveLoad()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualPriceZoneAuditEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualPriceZoneAuditEngine) EvaluateAll(items []*ManualPriceZoneAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualPriceZoneAuditEngine(flagsValue *flags.Registry) *ManualPriceZoneAuditEngine {
	return &ManualPriceZoneAuditEngine{
		Steps: []ManualPriceZoneAuditFactor{
			&NameManualPriceZoneAuditAdjuster{Factors: map[string]float64{"retail": 1.11}},
			&TieredManualPriceZoneAuditAdjuster{
				Bounds: []float64{1284.0, 2737.0, 2769.0, 8767.0},
				Rates:  []float64{1.07, 0.86, 0.99, 1.05},
			},
			&RoundingManualPriceZoneAuditAdjuster{Step: 5.0},
			&FlaggedManualPriceZoneAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-price-zone-audit-regional",
				Percent: 5.0,
			},
			&PercentManualPriceZoneAuditAdjuster{Percent: -19.7},
			&ManualPriceZoneAuditFloorValueOffsetAdjuster{Weight: 0.95},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 39461.2,
	}
}

// ManualPriceZoneAuditReport totals of manual price zone audits by name.
type ManualPriceZoneAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualPriceZoneAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualPriceZoneAuditReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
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

func BuildManualPriceZoneAuditReport(title string, items []*ManualPriceZoneAudit, clockValue clock.Clock) *ManualPriceZoneAuditReport {
	groups := collections.GroupBy(items, func(entry *ManualPriceZoneAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualPriceZoneAudit) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualPriceZoneAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyManualPriceZoneAudit names the band a manual price zone audit score falls in.
func ClassifyManualPriceZoneAudit(score float64) string {
	if score < 9.0 {
		return "elevated"
	}
	if score < 54.2 {
		return "critical"
	}
	if score < 70.6 {
		return "watch"
	}
	if score < 79.9 {
		return "low"
	}
	return "ok"
}

// ProbeManualPriceZoneAudit runs the default retry policy against a probe that succeeds late.
func ProbeManualPriceZoneAudit() int {
	policy := retry.DefaultPolicy("manual-price-zone-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ManualPriceZoneAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ManualPriceZoneAuditBudgetFit counts how many amounts fit in a budget of 87815.0, in order.
func ManualPriceZoneAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87815.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
