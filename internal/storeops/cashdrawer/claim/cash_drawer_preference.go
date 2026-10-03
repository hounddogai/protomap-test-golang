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

// CashDrawerPreferenceStatus where a cash drawer preference is in its life cycle.
type CashDrawerPreferenceStatus string

const (
	CashDrawerPreferenceStatusRequested CashDrawerPreferenceStatus = "requested"
	CashDrawerPreferenceStatusGranted   CashDrawerPreferenceStatus = "granted"
	CashDrawerPreferenceStatusRevoked   CashDrawerPreferenceStatus = "revoked"
	CashDrawerPreferenceStatusExpired   CashDrawerPreferenceStatus = "expired"
)

// CashDrawerPreference is one cash drawer preference, with what the planners need to act on it.
type CashDrawerPreference struct {
	Code     string
	Name     string
	PackSize int
	Discount float64
	Visible  bool
	Budget   float64
	Amount   float64
	Country  string
	Channel  string
	Maximum  float64
	Minimum  float64
	Status   CashDrawerPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerPreference) IsTerminal() bool {
	switch c.Status {
	case CashDrawerPreferenceStatusExpired:
		return true
	}
	return false
}

func (c *CashDrawerPreference) CanMoveTo(next CashDrawerPreferenceStatus) bool {
	switch c.Status {
	case CashDrawerPreferenceStatusRequested:
		return next == CashDrawerPreferenceStatusGranted || next == CashDrawerPreferenceStatusRevoked
	case CashDrawerPreferenceStatusGranted:
		return next == CashDrawerPreferenceStatusExpired
	case CashDrawerPreferenceStatusRevoked:
		switch next {
		case CashDrawerPreferenceStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerPreference) MoveTo(next CashDrawerPreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerPreference) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CashDrawerPreference) AdjustedValue() float64 {
	return math.Round((c.Discount+c.Maximum)*100) / 100
}

func (c *CashDrawerPreference) Copy() *CashDrawerPreference {
	return &CashDrawerPreference{
		Code:     c.Code,
		Name:     c.Name,
		PackSize: c.PackSize,
		Discount: c.Discount,
		Visible:  c.Visible,
		Budget:   c.Budget,
		Amount:   c.Amount,
		Country:  c.Country,
		Channel:  c.Channel,
		Maximum:  c.Maximum,
		Minimum:  c.Minimum,
		Status:   c.Status,
	}
}

func (c *CashDrawerPreference) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewCashDrawerPreference starts a cash drawer preference in status requested.
func NewCashDrawerPreference(code string, name string) *CashDrawerPreference {
	return &CashDrawerPreference{
		Code:     code,
		Name:     name,
		PackSize: 0,
		Discount: 0.0,
		Visible:  false,
		Budget:   0.0,
		Amount:   0.0,
		Country:  "",
		Channel:  "",
		Maximum:  0.0,
		Minimum:  0.0,
		Status:   CashDrawerPreferenceStatusRequested,
	}
}

// CashDrawerPreferenceFactor is one step of the cash drawer preference calculation.
type CashDrawerPreferenceFactor interface {
	Describe() string
	Adjust(item *CashDrawerPreference, value float64) float64
}

type TieredCashDrawerPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerPreferenceFactor = (*TieredCashDrawerPreferenceAdjuster)(nil)

func (tcdpa *TieredCashDrawerPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdpa.Bounds))
}

func (tcdpa *TieredCashDrawerPreferenceAdjuster) Adjust(item *CashDrawerPreference, value float64) float64 {
	for index := range len(tcdpa.Bounds) {
		if value <= tcdpa.Bounds[index] && index < len(tcdpa.Rates) {
			return value * tcdpa.Rates[index]
		}
	}
	return value
}

type PercentCashDrawerPreferenceAdjuster struct {
	Percent float64
}

var _ CashDrawerPreferenceFactor = (*PercentCashDrawerPreferenceAdjuster)(nil)

func (p *PercentCashDrawerPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCashDrawerPreferenceAdjuster) Adjust(item *CashDrawerPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedCashDrawerPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerPreferenceFactor = (*FlaggedCashDrawerPreferenceAdjuster)(nil)

func (f *FlaggedCashDrawerPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerPreferenceAdjuster) Adjust(item *CashDrawerPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountryCashDrawerPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerPreferenceFactor = (*CountryCashDrawerPreferenceAdjuster)(nil)

func (c *CountryCashDrawerPreferenceAdjuster) Describe() string {
	return "by country"
}

func (c *CountryCashDrawerPreferenceAdjuster) Adjust(item *CashDrawerPreference, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CashDrawerPreferenceDiscountOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerPreferenceFactor = (*CashDrawerPreferenceDiscountOffsetAdjuster)(nil)

func (c *CashDrawerPreferenceDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", c.Weight)
}

func (c *CashDrawerPreferenceDiscountOffsetAdjuster) Adjust(item *CashDrawerPreference, value float64) float64 {
	return value + item.Discount*c.Weight
}

type CapCashDrawerPreferenceAdjuster struct {
	Cap float64
}

var _ CashDrawerPreferenceFactor = (*CapCashDrawerPreferenceAdjuster)(nil)

func (c *CapCashDrawerPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerPreferenceAdjuster) Adjust(item *CashDrawerPreference, value float64) float64 {
	return min(value, c.Cap)
}

// CashDrawerPreferenceEngine runs the cash drawer preference steps in order and keeps a trace of each.
type CashDrawerPreferenceEngine struct {
	Steps   []CashDrawerPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerPreferenceEngine) Compute(item *CashDrawerPreference) float64 {
	current := item.AdjustedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CashDrawerPreferenceEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerPreferenceEngine) EvaluateAll(items []*CashDrawerPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCashDrawerPreferenceEngine(flagsValue *flags.Registry) *CashDrawerPreferenceEngine {
	return &CashDrawerPreferenceEngine{
		Steps: []CashDrawerPreferenceFactor{
			&TieredCashDrawerPreferenceAdjuster{
				Bounds: []float64{575.0, 2178.0, 6297.0},
				Rates:  []float64{0.85, 1.12, 1.14},
			},
			&PercentCashDrawerPreferenceAdjuster{Percent: 19.6},
			&FlaggedCashDrawerPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "cash-drawer-preference-default",
				Percent: 7.2,
			},
			&CountryCashDrawerPreferenceAdjuster{Factors: map[string]float64{"west": 0.79}},
			&CashDrawerPreferenceDiscountOffsetAdjuster{Weight: 0.98},
			&CapCashDrawerPreferenceAdjuster{Cap: 24853.0},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 86470.8,
	}
}

// CashDrawerPreferenceView how screens and exports show a cash drawer preference.
type CashDrawerPreferenceView struct {
	Code         string
	Name         string
	PackSizeText string
	Discount     string
	Visible      string
	Budget       string
	AmountText   string
	CountryText  string
	Channel      string
	MaximumText  string
	Minimum      string
	StatusLabel  string
}

func ToCashDrawerPreferenceView(item *CashDrawerPreference) *CashDrawerPreferenceView {
	return &CashDrawerPreferenceView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 64),
		PackSizeText: strconv.Itoa(item.PackSize),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Visible:      fmt.Sprintf("%v", item.Visible),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		AmountText:   strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CountryText:  text.Truncate(item.Country, 120),
		Channel:      text.Truncate(item.Channel, 40),
		MaximumText:  strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerPreferenceViews(items []*CashDrawerPreference) []*CashDrawerPreferenceView {
	views := []*CashDrawerPreferenceView{}
	for _, item := range items {
		views = append(views, ToCashDrawerPreferenceView(item))
	}
	return views
}

func SumCashDrawerPreferenceView(view *CashDrawerPreferenceView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedPackSize) + parsedDiscount + parsedBudget, nil
}

// CashDrawerPreferenceReport totals of cash drawer preferences by country.
type CashDrawerPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerPreferenceReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"country", "count", "total", "share"})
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

func BuildCashDrawerPreferenceReport(title string, items []*CashDrawerPreference, clockValue clock.Clock) *CashDrawerPreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &CashDrawerPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeCashDrawerPreferenceCode puts a cash drawer preference code in its canonical CDP- form.
func NormalizeCashDrawerPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDP-") {
		return clean
	}
	return fmt.Sprintf("CDP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CashDrawerPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// CashDrawerPreferenceBudgetFit counts how many amounts fit in a budget of 95024.0, in order.
func CashDrawerPreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95024.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCashDrawerPreference names the band a cash drawer preference score falls in.
func ClassifyCashDrawerPreference(score float64) string {
	if score < 19.6 {
		return "low"
	}
	if score < 42.0 {
		return "minimal"
	}
	if score < 48.6 {
		return "watch"
	}
	if score < 56.3 {
		return "medium"
	}
	return "ok"
}
