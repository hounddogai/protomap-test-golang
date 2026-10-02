package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelAuditStatus where a funnel audit is in its life cycle.
type FunnelAuditStatus string

const (
	FunnelAuditStatusOpen     FunnelAuditStatus = "open"
	FunnelAuditStatusInReview FunnelAuditStatus = "in_review"
	FunnelAuditStatusResolved FunnelAuditStatus = "resolved"
	FunnelAuditStatusReopened FunnelAuditStatus = "reopened"
	FunnelAuditStatusArchived FunnelAuditStatus = "archived"
)

// FunnelAudit is the record of a funnel audit and its current status.
type FunnelAudit struct {
	Code        string
	Label       string
	ShelfCode   string
	PromoCode   string
	ExpiresAt   int
	Phone       string
	Attributes  map[string]string
	Notes       string
	Description string
	Title       string
	Status      FunnelAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelAudit) IsTerminal() bool {
	switch f.Status {
	case FunnelAuditStatusArchived:
		return true
	}
	return false
}

func (f *FunnelAudit) CanMoveTo(next FunnelAuditStatus) bool {
	switch f.Status {
	case FunnelAuditStatusOpen:
		return next == FunnelAuditStatusArchived
	case FunnelAuditStatusInReview:
		return next == FunnelAuditStatusResolved
	case FunnelAuditStatusResolved:
		return next == FunnelAuditStatusReopened
	case FunnelAuditStatusReopened:
		switch next {
		case FunnelAuditStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelAudit) MoveTo(next FunnelAuditStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel audit %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelAudit) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "funnel audit", f.Code)
}

func (f *FunnelAudit) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FunnelAudit) MeasuredValue() float64 {
	return float64(f.ExpiresAt)
}

func (f *FunnelAudit) Copy() *FunnelAudit {
	return &FunnelAudit{
		Code:        f.Code,
		Label:       f.Label,
		ShelfCode:   f.ShelfCode,
		PromoCode:   f.PromoCode,
		ExpiresAt:   f.ExpiresAt,
		Phone:       f.Phone,
		Attributes:  f.Attributes,
		Notes:       f.Notes,
		Description: f.Description,
		Title:       f.Title,
		Status:      f.Status,
	}
}

func (f *FunnelAudit) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelAudit starts a funnel audit in status open.
func NewFunnelAudit(code string, label string) *FunnelAudit {
	return &FunnelAudit{
		Code:        code,
		Label:       label,
		ShelfCode:   "",
		PromoCode:   "",
		ExpiresAt:   0,
		Phone:       "",
		Attributes:  map[string]string{},
		Notes:       "",
		Description: "",
		Title:       "",
		Status:      FunnelAuditStatusOpen,
	}
}

// FunnelAuditModifier is one step of the funnel audit calculation.
type FunnelAuditModifier interface {
	Describe() string
	Adjust(item *FunnelAudit, value float64) float64
}

type PercentFunnelAuditAdjuster struct {
	Percent float64
}

var _ FunnelAuditModifier = (*PercentFunnelAuditAdjuster)(nil)

func (p *PercentFunnelAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFunnelAuditAdjuster) Adjust(item *FunnelAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredFunnelAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FunnelAuditModifier = (*TieredFunnelAuditAdjuster)(nil)

func (tfaa *TieredFunnelAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfaa.Bounds))
}

func (tfaa *TieredFunnelAuditAdjuster) Adjust(item *FunnelAudit, value float64) float64 {
	for index := range len(tfaa.Bounds) {
		if value <= tfaa.Bounds[index] && index < len(tfaa.Rates) {
			return value * tfaa.Rates[index]
		}
	}
	return value
}

type MinimumFunnelAuditAdjuster struct {
	Minimum float64
}

var _ FunnelAuditModifier = (*MinimumFunnelAuditAdjuster)(nil)

func (m *MinimumFunnelAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFunnelAuditAdjuster) Adjust(item *FunnelAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelFunnelAuditAdjuster struct {
	Factors map[string]float64
}

var _ FunnelAuditModifier = (*LabelFunnelAuditAdjuster)(nil)

func (l *LabelFunnelAuditAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFunnelAuditAdjuster) Adjust(item *FunnelAudit, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FunnelAuditEngine runs the funnel audit steps in order and keeps a trace of each.
type FunnelAuditEngine struct {
	Steps   []FunnelAuditModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FunnelAuditEngine) Compute(item *FunnelAudit) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FunnelAuditEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FunnelAuditEngine) EvaluateAll(items []*FunnelAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFunnelAuditEngine() *FunnelAuditEngine {
	return &FunnelAuditEngine{
		Steps: []FunnelAuditModifier{
			&PercentFunnelAuditAdjuster{Percent: -23.4},
			&TieredFunnelAuditAdjuster{
				Bounds: []float64{3771.0, 5705.0, 6913.0},
				Rates:  []float64{0.84, 0.94, 1.06},
			},
			&MinimumFunnelAuditAdjuster{Minimum: 42.8},
			&LabelFunnelAuditAdjuster{Factors: map[string]float64{"online": 0.86, "east": 0.79}},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 11573.1,
	}
}

// FunnelAuditReport totals of funnel audits by label.
type FunnelAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelAuditReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFunnelAuditReport(title string, items []*FunnelAudit, clockValue clock.Clock) *FunnelAuditReport {
	groups := collections.GroupBy(items, func(entry *FunnelAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FunnelAudit) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FunnelAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeFunnelAuditCode puts a funnel audit code in its canonical FA- form.
func NormalizeFunnelAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FA-") {
		return clean
	}
	return fmt.Sprintf("FA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyFunnelAudit names the band a funnel audit score falls in.
func ClassifyFunnelAudit(score float64) string {
	if score < 23.4 {
		return "medium"
	}
	if score < 94.3 {
		return "critical"
	}
	return "high"
}

func FunnelAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
