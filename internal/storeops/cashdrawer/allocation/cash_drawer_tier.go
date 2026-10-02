package allocation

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

// CashDrawerTierStatus where a cash drawer tier is in its life cycle.
type CashDrawerTierStatus string

const (
	CashDrawerTierStatusNew     CashDrawerTierStatus = "new"
	CashDrawerTierStatusQueued  CashDrawerTierStatus = "queued"
	CashDrawerTierStatusRunning CashDrawerTierStatus = "running"
	CashDrawerTierStatusDone    CashDrawerTierStatus = "done"
	CashDrawerTierStatusFailed  CashDrawerTierStatus = "failed"
)

// CashDrawerTier is the record of a cash drawer tier and its current status.
type CashDrawerTier struct {
	Code         string
	Label        string
	Pinned       bool
	PromoCode    string
	Margin       float64
	BasketSize   int
	ContactEmail string
	Archived     bool
	Notes        string
	WindowDays   int
	Summary      string
	Status       CashDrawerTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerTier) IsTerminal() bool {
	switch c.Status {
	case CashDrawerTierStatusFailed:
		return true
	}
	return false
}

func (c *CashDrawerTier) CanMoveTo(next CashDrawerTierStatus) bool {
	switch c.Status {
	case CashDrawerTierStatusNew:
		return next == CashDrawerTierStatusQueued || next == CashDrawerTierStatusRunning
	case CashDrawerTierStatusQueued:
		switch next {
		case CashDrawerTierStatusDone, CashDrawerTierStatusFailed:
			return true
		}
		return false
	case CashDrawerTierStatusRunning:
		switch next {
		case CashDrawerTierStatusDone, CashDrawerTierStatusFailed:
			return true
		}
		return false
	case CashDrawerTierStatusDone:
		return next == CashDrawerTierStatusFailed
	}
	return false
}

func (c *CashDrawerTier) MoveTo(next CashDrawerTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerTier) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cash drawer tier", c.Code)
}

func (c *CashDrawerTier) EffectiveTotal() float64 {
	return math.Round(float64(c.WindowDays)*float64(c.BasketSize)*100) / 100
}

func (c *CashDrawerTier) Copy() *CashDrawerTier {
	return &CashDrawerTier{
		Code:         c.Code,
		Label:        c.Label,
		Pinned:       c.Pinned,
		PromoCode:    c.PromoCode,
		Margin:       c.Margin,
		BasketSize:   c.BasketSize,
		ContactEmail: c.ContactEmail,
		Archived:     c.Archived,
		Notes:        c.Notes,
		WindowDays:   c.WindowDays,
		Summary:      c.Summary,
		Status:       c.Status,
	}
}

func (c *CashDrawerTier) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCashDrawerTier starts a cash drawer tier in status new.
func NewCashDrawerTier(code string, label string) *CashDrawerTier {
	return &CashDrawerTier{
		Code:         code,
		Label:        label,
		Pinned:       false,
		PromoCode:    "",
		Margin:       0.0,
		BasketSize:   0,
		ContactEmail: "",
		Archived:     false,
		Notes:        "",
		WindowDays:   0,
		Summary:      "",
		Status:       CashDrawerTierStatusNew,
	}
}

// CashDrawerTierStep is one step of the cash drawer tier calculation.
type CashDrawerTierStep interface {
	Describe() string
	Adjust(item *CashDrawerTier, value float64) float64
}

type PercentCashDrawerTierAdjuster struct {
	Percent float64
}

var _ CashDrawerTierStep = (*PercentCashDrawerTierAdjuster)(nil)

func (p *PercentCashDrawerTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCashDrawerTierAdjuster) Adjust(item *CashDrawerTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCashDrawerTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerTierStep = (*FlaggedCashDrawerTierAdjuster)(nil)

func (f *FlaggedCashDrawerTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerTierAdjuster) Adjust(item *CashDrawerTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCashDrawerTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerTierStep = (*TieredCashDrawerTierAdjuster)(nil)

func (tcdta *TieredCashDrawerTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdta.Bounds))
}

func (tcdta *TieredCashDrawerTierAdjuster) Adjust(item *CashDrawerTier, value float64) float64 {
	for index := range len(tcdta.Bounds) {
		if value <= tcdta.Bounds[index] && index < len(tcdta.Rates) {
			return value * tcdta.Rates[index]
		}
	}
	return value
}

type MinimumCashDrawerTierAdjuster struct {
	Minimum float64
}

var _ CashDrawerTierStep = (*MinimumCashDrawerTierAdjuster)(nil)

func (m *MinimumCashDrawerTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerTierAdjuster) Adjust(item *CashDrawerTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelCashDrawerTierAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerTierStep = (*LabelCashDrawerTierAdjuster)(nil)

func (l *LabelCashDrawerTierAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCashDrawerTierAdjuster) Adjust(item *CashDrawerTier, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CashDrawerTierEngine runs the cash drawer tier steps in order and keeps a trace of each.
type CashDrawerTierEngine struct {
	Steps   []CashDrawerTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerTierEngine) Compute(item *CashDrawerTier) float64 {
	current := item.EffectiveTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CashDrawerTierEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerTierEngine) EvaluateAll(items []*CashDrawerTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCashDrawerTierEngine(flagsValue *flags.Registry) *CashDrawerTierEngine {
	return &CashDrawerTierEngine{
		Steps: []CashDrawerTierStep{
			&PercentCashDrawerTierAdjuster{Percent: 11.5},
			&FlaggedCashDrawerTierAdjuster{Flags: flagsValue, Flag: "cash-drawer-tier-legacy", Percent: -6.8},
			&TieredCashDrawerTierAdjuster{
				Bounds: []float64{567.0, 3536.0, 9822.0},
				Rates:  []float64{1.2, 1.15, 1.12},
			},
			&MinimumCashDrawerTierAdjuster{Minimum: 16.4},
			&LabelCashDrawerTierAdjuster{
				Factors: map[string]float64{"west": 1.32, "online": 1.09, "north": 1.06},
			},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 78754.8,
	}
}

// CashDrawerTierView how screens and exports show a cash drawer tier.
type CashDrawerTierView struct {
	Code           string
	Label          string
	Pinned         string
	PromoCodeText  string
	Margin         string
	BasketSizeText string
	ContactEmail   string
	Archived       string
	Notes          string
	WindowDaysText string
	SummaryText    string
	StatusLabel    string
}

func ToCashDrawerTierView(item *CashDrawerTier) *CashDrawerTierView {
	return &CashDrawerTierView{
		Code:           item.Code,
		Label:          item.Label,
		Pinned:         fmt.Sprintf("%v", item.Pinned),
		PromoCodeText:  item.PromoCode,
		Margin:         strconv.FormatFloat(item.Margin, 'f', 2, 64),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		ContactEmail:   item.ContactEmail,
		Archived:       fmt.Sprintf("%v", item.Archived),
		Notes:          item.Notes,
		WindowDaysText: strconv.Itoa(item.WindowDays),
		SummaryText:    text.Truncate(item.Summary, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerTierViews(items []*CashDrawerTier) []*CashDrawerTierView {
	views := []*CashDrawerTierView{}
	for _, item := range items {
		views = append(views, ToCashDrawerTierView(item))
	}
	return views
}

func SumCashDrawerTierView(view *CashDrawerTierView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedMargin + float64(parsedBasketSize) + float64(parsedWindowDays), nil
}

// CashDrawerTierReport totals of cash drawer tiers by label.
type CashDrawerTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerTierReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCashDrawerTierReport(title string, items []*CashDrawerTier, clockValue clock.Clock) *CashDrawerTierReport {
	groups := collections.GroupBy(items, func(entry *CashDrawerTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CashDrawerTier) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &CashDrawerTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func CashDrawerTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// NormalizeCashDrawerTierCode puts a cash drawer tier code in its canonical CDT- form.
func NormalizeCashDrawerTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDT-") {
		return clean
	}
	return fmt.Sprintf("CDT-%v", strings.ReplaceAll(clean, " ", "-"))
}
