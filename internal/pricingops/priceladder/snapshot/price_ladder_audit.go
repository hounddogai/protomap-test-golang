package snapshot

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

// PriceLadderAuditStatus where a price ladder audit is in its life cycle.
type PriceLadderAuditStatus string

const (
	PriceLadderAuditStatusDraft     PriceLadderAuditStatus = "draft"
	PriceLadderAuditStatusPending   PriceLadderAuditStatus = "pending"
	PriceLadderAuditStatusActive    PriceLadderAuditStatus = "active"
	PriceLadderAuditStatusSuspended PriceLadderAuditStatus = "suspended"
	PriceLadderAuditStatusClosed    PriceLadderAuditStatus = "closed"
)

// PriceLadderAudit is a price ladder audit. Its code is unique within a tenant.
type PriceLadderAudit struct {
	Code      string
	Title     string
	Name      string
	Margin    float64
	Threshold float64
	Currency  string
	VendorID  string
	Status    PriceLadderAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceLadderAudit) IsTerminal() bool {
	switch p.Status {
	case PriceLadderAuditStatusClosed:
		return true
	}
	return false
}

func (p *PriceLadderAudit) CanMoveTo(next PriceLadderAuditStatus) bool {
	switch p.Status {
	case PriceLadderAuditStatusDraft:
		return next == PriceLadderAuditStatusClosed
	case PriceLadderAuditStatusPending:
		return next == PriceLadderAuditStatusSuspended
	case PriceLadderAuditStatusActive:
		switch next {
		case PriceLadderAuditStatusClosed:
			return true
		}
		return false
	case PriceLadderAuditStatusSuspended:
		switch next {
		case PriceLadderAuditStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PriceLadderAudit) MoveTo(next PriceLadderAuditStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price ladder audit %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceLadderAudit) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PriceLadderAudit) WeightedExposure() float64 {
	return math.Round((p.Threshold-p.Margin)*100) / 100
}

func (p *PriceLadderAudit) Copy() *PriceLadderAudit {
	return &PriceLadderAudit{
		Code:      p.Code,
		Title:     p.Title,
		Name:      p.Name,
		Margin:    p.Margin,
		Threshold: p.Threshold,
		Currency:  p.Currency,
		VendorID:  p.VendorID,
		Status:    p.Status,
	}
}

func (p *PriceLadderAudit) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceLadderAudit starts a price ladder audit in status draft.
func NewPriceLadderAudit(code string, title string) *PriceLadderAudit {
	return &PriceLadderAudit{
		Code:      code,
		Title:     title,
		Name:      "",
		Margin:    0.0,
		Threshold: 0.0,
		Currency:  "",
		VendorID:  "",
		Status:    PriceLadderAuditStatusDraft,
	}
}

// PriceLadderAuditModifier is one step of the price ladder audit calculation.
type PriceLadderAuditModifier interface {
	Describe() string
	Adjust(item *PriceLadderAudit, value float64) float64
}

type TitlePriceLadderAuditAdjuster struct {
	Factors map[string]float64
}

var _ PriceLadderAuditModifier = (*TitlePriceLadderAuditAdjuster)(nil)

func (tplaa *TitlePriceLadderAuditAdjuster) Describe() string {
	return "by title"
}

func (tplaa *TitlePriceLadderAuditAdjuster) Adjust(item *PriceLadderAudit, value float64) float64 {
	factor, ok := tplaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapPriceLadderAuditAdjuster struct {
	Cap float64
}

var _ PriceLadderAuditModifier = (*CapPriceLadderAuditAdjuster)(nil)

func (c *CapPriceLadderAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceLadderAuditAdjuster) Adjust(item *PriceLadderAudit, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPriceLadderAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceLadderAuditModifier = (*FlaggedPriceLadderAuditAdjuster)(nil)

func (f *FlaggedPriceLadderAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceLadderAuditAdjuster) Adjust(item *PriceLadderAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPriceLadderAuditAdjuster struct {
	Minimum float64
}

var _ PriceLadderAuditModifier = (*MinimumPriceLadderAuditAdjuster)(nil)

func (m *MinimumPriceLadderAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceLadderAuditAdjuster) Adjust(item *PriceLadderAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPriceLadderAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceLadderAuditModifier = (*TieredPriceLadderAuditAdjuster)(nil)

func (tplaa *TieredPriceLadderAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tplaa.Bounds))
}

func (tplaa *TieredPriceLadderAuditAdjuster) Adjust(item *PriceLadderAudit, value float64) float64 {
	for index := range len(tplaa.Bounds) {
		if value <= tplaa.Bounds[index] && index < len(tplaa.Rates) {
			return value * tplaa.Rates[index]
		}
	}
	return value
}

type PercentPriceLadderAuditAdjuster struct {
	Percent float64
}

var _ PriceLadderAuditModifier = (*PercentPriceLadderAuditAdjuster)(nil)

func (p *PercentPriceLadderAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceLadderAuditAdjuster) Adjust(item *PriceLadderAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PriceLadderAuditEngine runs the price ladder audit steps in order and keeps a trace of each.
type PriceLadderAuditEngine struct {
	Steps   []PriceLadderAuditModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceLadderAuditEngine) Run(item *PriceLadderAudit) float64 {
	current := item.WeightedExposure()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PriceLadderAuditEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceLadderAuditEngine) EvaluateAll(items []*PriceLadderAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPriceLadderAuditEngine(flagsValue *flags.Registry) *PriceLadderAuditEngine {
	return &PriceLadderAuditEngine{
		Steps: []PriceLadderAuditModifier{
			&TitlePriceLadderAuditAdjuster{Factors: map[string]float64{"west": 1.37, "south": 0.78}},
			&CapPriceLadderAuditAdjuster{Cap: 38344.0},
			&FlaggedPriceLadderAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "price-ladder-audit-regional",
				Percent: 4.4,
			},
			&MinimumPriceLadderAuditAdjuster{Minimum: 39.8},
			&TieredPriceLadderAuditAdjuster{
				Bounds: []float64{848.0, 6787.0, 7193.0, 9334.0},
				Rates:  []float64{0.85, 0.88, 1.07, 0.94},
			},
			&PercentPriceLadderAuditAdjuster{Percent: 11.3},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 77835.1,
	}
}

// PriceLadderAuditView how screens and exports show a price ladder audit.
type PriceLadderAuditView struct {
	Code        string
	Title       string
	NameText    string
	MarginText  string
	Threshold   string
	Currency    string
	VendorID    string
	StatusLabel string
}

func ToPriceLadderAuditView(item *PriceLadderAudit) *PriceLadderAuditView {
	return &PriceLadderAuditView{
		Code:        item.Code,
		Title:       item.Title,
		NameText:    item.Name,
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Currency:    item.Currency,
		VendorID:    text.Truncate(item.VendorID, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPriceLadderAuditViews(items []*PriceLadderAudit) []*PriceLadderAuditView {
	views := []*PriceLadderAuditView{}
	for _, item := range items {
		views = append(views, ToPriceLadderAuditView(item))
	}
	return views
}

func SumPriceLadderAuditView(view *PriceLadderAuditView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedMargin + parsedThreshold, nil
}

// PriceLadderAuditReport totals of price ladder audits by title.
type PriceLadderAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceLadderAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceLadderAuditReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPriceLadderAuditReport(title string, items []*PriceLadderAudit, clockValue clock.Clock) *PriceLadderAuditReport {
	groups := collections.GroupBy(items, func(entry *PriceLadderAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceLadderAudit) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceLadderAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func PriceLadderAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func PriceLadderAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizePriceLadderAuditCode puts a price ladder audit code in its canonical PLA- form.
func NormalizePriceLadderAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PLA-") {
		return clean
	}
	return fmt.Sprintf("PLA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PriceLadderAuditBudgetFit counts how many amounts fit in a budget of 66722.0, in order.
func PriceLadderAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 66722.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
