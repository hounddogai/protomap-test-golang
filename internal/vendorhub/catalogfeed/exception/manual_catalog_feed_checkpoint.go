package exception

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

// ManualCatalogFeedCheckpointStatus where a manual catalog feed checkpoint is in its life cycle.
type ManualCatalogFeedCheckpointStatus string

const (
	ManualCatalogFeedCheckpointStatusProposed  ManualCatalogFeedCheckpointStatus = "proposed"
	ManualCatalogFeedCheckpointStatusApproved  ManualCatalogFeedCheckpointStatus = "approved"
	ManualCatalogFeedCheckpointStatusRejected  ManualCatalogFeedCheckpointStatus = "rejected"
	ManualCatalogFeedCheckpointStatusWithdrawn ManualCatalogFeedCheckpointStatus = "withdrawn"
)

// ManualCatalogFeedCheckpoint is a manual catalog feed checkpoint as the catalog feed team keeps it.
type ManualCatalogFeedCheckpoint struct {
	Code      string
	Title     string
	ListPrice float64
	TaxCode   string
	VendorID  string
	Source    string
	Tags      []string
	Status    ManualCatalogFeedCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualCatalogFeedCheckpoint) IsTerminal() bool {
	switch m.Status {
	case ManualCatalogFeedCheckpointStatusWithdrawn:
		return true
	}
	return false
}

func (m *ManualCatalogFeedCheckpoint) CanMoveTo(next ManualCatalogFeedCheckpointStatus) bool {
	switch m.Status {
	case ManualCatalogFeedCheckpointStatusProposed:
		return next == ManualCatalogFeedCheckpointStatusWithdrawn
	case ManualCatalogFeedCheckpointStatusApproved:
		return next == ManualCatalogFeedCheckpointStatusWithdrawn
	case ManualCatalogFeedCheckpointStatusRejected:
		switch next {
		case ManualCatalogFeedCheckpointStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *ManualCatalogFeedCheckpoint) MoveTo(next ManualCatalogFeedCheckpointStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual catalog feed checkpoint %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualCatalogFeedCheckpoint) Label() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Title)
}

func (m *ManualCatalogFeedCheckpoint) HasTag(tag string) bool {
	for _, candidate := range m.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (m *ManualCatalogFeedCheckpoint) MeasuredValue() float64 {
	return m.ListPrice
}

func (m *ManualCatalogFeedCheckpoint) Copy() *ManualCatalogFeedCheckpoint {
	return &ManualCatalogFeedCheckpoint{
		Code:      m.Code,
		Title:     m.Title,
		ListPrice: m.ListPrice,
		TaxCode:   m.TaxCode,
		VendorID:  m.VendorID,
		Source:    m.Source,
		Tags:      m.Tags,
		Status:    m.Status,
	}
}

func (m *ManualCatalogFeedCheckpoint) GroupKey() string {
	return text.Normalize(m.Source)
}

// NewManualCatalogFeedCheckpoint starts a manual catalog feed checkpoint in status proposed.
func NewManualCatalogFeedCheckpoint(code string, title string) *ManualCatalogFeedCheckpoint {
	return &ManualCatalogFeedCheckpoint{
		Code:      code,
		Title:     title,
		ListPrice: 0.0,
		TaxCode:   "",
		VendorID:  "",
		Source:    "",
		Tags:      []string{},
		Status:    ManualCatalogFeedCheckpointStatusProposed,
	}
}

// ManualCatalogFeedCheckpointRule is a rule a manual catalog feed checkpoint must pass. Check returns its
// problems, or none.
type ManualCatalogFeedCheckpointRule interface {
	Check(item *ManualCatalogFeedCheckpoint) []string
}

type ManualCatalogFeedCheckpointTaxCodeLengthRule struct {
	MaxLength int
}

var _ ManualCatalogFeedCheckpointRule = (*ManualCatalogFeedCheckpointTaxCodeLengthRule)(nil)

func (m *ManualCatalogFeedCheckpointTaxCodeLengthRule) Check(item *ManualCatalogFeedCheckpoint) []string {
	size := len(item.TaxCode)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualCatalogFeedCheckpointRequiredTaxCodeRule struct {
	Message string
}

var _ ManualCatalogFeedCheckpointRule = (*ManualCatalogFeedCheckpointRequiredTaxCodeRule)(nil)

func (m *ManualCatalogFeedCheckpointRequiredTaxCodeRule) Check(item *ManualCatalogFeedCheckpoint) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualCatalogFeedCheckpointTitleLengthRule struct {
	MaxLength int
}

var _ ManualCatalogFeedCheckpointRule = (*ManualCatalogFeedCheckpointTitleLengthRule)(nil)

func (m *ManualCatalogFeedCheckpointTitleLengthRule) Check(item *ManualCatalogFeedCheckpoint) []string {
	size := len(item.Title)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualCatalogFeedCheckpointValidator runs every rule of a manual catalog feed checkpoint.
type ManualCatalogFeedCheckpointValidator struct {
	Rules []ManualCatalogFeedCheckpointRule
}

func (m *ManualCatalogFeedCheckpointValidator) Validate(item *ManualCatalogFeedCheckpoint) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualCatalogFeedCheckpointValidator) RequireValid(item *ManualCatalogFeedCheckpoint) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualCatalogFeedCheckpointValidator) ValidateAll(items []*ManualCatalogFeedCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualCatalogFeedCheckpointValidator() *ManualCatalogFeedCheckpointValidator {
	return &ManualCatalogFeedCheckpointValidator{
		Rules: []ManualCatalogFeedCheckpointRule{
			&ManualCatalogFeedCheckpointTaxCodeLengthRule{MaxLength: 32},
			&ManualCatalogFeedCheckpointRequiredTaxCodeRule{
				Message: "manual catalog feed checkpoint needs an entry",
			},
			&ManualCatalogFeedCheckpointTitleLengthRule{MaxLength: 80},
		},
	}
}

// ManualCatalogFeedCheckpointModifier is one step of the manual catalog feed checkpoint calculation.
type ManualCatalogFeedCheckpointModifier interface {
	Describe() string
	Adjust(item *ManualCatalogFeedCheckpoint, value float64) float64
}

type FlaggedManualCatalogFeedCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualCatalogFeedCheckpointModifier = (*FlaggedManualCatalogFeedCheckpointAdjuster)(nil)

func (f *FlaggedManualCatalogFeedCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualCatalogFeedCheckpointAdjuster) Adjust(item *ManualCatalogFeedCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentManualCatalogFeedCheckpointAdjuster struct {
	Percent float64
}

var _ ManualCatalogFeedCheckpointModifier = (*PercentManualCatalogFeedCheckpointAdjuster)(nil)

func (p *PercentManualCatalogFeedCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualCatalogFeedCheckpointAdjuster) Adjust(item *ManualCatalogFeedCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SourceManualCatalogFeedCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ ManualCatalogFeedCheckpointModifier = (*SourceManualCatalogFeedCheckpointAdjuster)(nil)

func (s *SourceManualCatalogFeedCheckpointAdjuster) Describe() string {
	return "by source"
}

func (s *SourceManualCatalogFeedCheckpointAdjuster) Adjust(item *ManualCatalogFeedCheckpoint, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ManualCatalogFeedCheckpointListPriceOffsetAdjuster struct {
	Weight float64
}

var _ ManualCatalogFeedCheckpointModifier = (*ManualCatalogFeedCheckpointListPriceOffsetAdjuster)(nil)

func (m *ManualCatalogFeedCheckpointListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", m.Weight)
}

func (m *ManualCatalogFeedCheckpointListPriceOffsetAdjuster) Adjust(item *ManualCatalogFeedCheckpoint, value float64) float64 {
	return value + item.ListPrice*m.Weight
}

// ManualCatalogFeedCheckpointEngine runs the manual catalog feed checkpoint steps in order and keeps a trace
// of each.
type ManualCatalogFeedCheckpointEngine struct {
	Steps   []ManualCatalogFeedCheckpointModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualCatalogFeedCheckpointEngine) Compute(item *ManualCatalogFeedCheckpoint) float64 {
	current := item.MeasuredValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualCatalogFeedCheckpointEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualCatalogFeedCheckpointEngine) EvaluateAll(items []*ManualCatalogFeedCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualCatalogFeedCheckpointEngine(flagsValue *flags.Registry) *ManualCatalogFeedCheckpointEngine {
	return &ManualCatalogFeedCheckpointEngine{
		Steps: []ManualCatalogFeedCheckpointModifier{
			&FlaggedManualCatalogFeedCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-catalog-feed-checkpoint-regional",
				Percent: 10.0,
			},
			&PercentManualCatalogFeedCheckpointAdjuster{Percent: 3.3},
			&SourceManualCatalogFeedCheckpointAdjuster{Factors: map[string]float64{"online": 0.75}},
			&ManualCatalogFeedCheckpointListPriceOffsetAdjuster{Weight: 0.04},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 3928.8,
	}
}

// ManualCatalogFeedCheckpointReport totals of manual catalog feed checkpoints by source.
type ManualCatalogFeedCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualCatalogFeedCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualCatalogFeedCheckpointReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"source", "count", "total", "share"})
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

func BuildManualCatalogFeedCheckpointReport(title string, items []*ManualCatalogFeedCheckpoint, clockValue clock.Clock) *ManualCatalogFeedCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ManualCatalogFeedCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualCatalogFeedCheckpointBudgetFit counts how many amounts fit in a budget of 18899.0, in order.
func ManualCatalogFeedCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 18899.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualCatalogFeedCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ManualCatalogFeedCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
