package request

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunVarianceStatus where a forecast run variance is in its life cycle.
type ForecastRunVarianceStatus string

const (
	ForecastRunVarianceStatusNew     ForecastRunVarianceStatus = "new"
	ForecastRunVarianceStatusQueued  ForecastRunVarianceStatus = "queued"
	ForecastRunVarianceStatusRunning ForecastRunVarianceStatus = "running"
	ForecastRunVarianceStatusDone    ForecastRunVarianceStatus = "done"
	ForecastRunVarianceStatusFailed  ForecastRunVarianceStatus = "failed"
)

// ForecastRunVariance is a forecast run variance as the forecast run team keeps it.
type ForecastRunVariance struct {
	Code            string
	Label           string
	ExpiresAt       int
	Discount        float64
	LeadTimeDays    int
	Revision        int
	Ceiling         float64
	DurationMinutes int
	UpdatedAt       int
	Status          ForecastRunVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunVariance) IsTerminal() bool {
	switch f.Status {
	case ForecastRunVarianceStatusFailed:
		return true
	}
	return false
}

func (f *ForecastRunVariance) CanMoveTo(next ForecastRunVarianceStatus) bool {
	switch f.Status {
	case ForecastRunVarianceStatusNew:
		switch next {
		case ForecastRunVarianceStatusQueued:
			return true
		}
		return false
	case ForecastRunVarianceStatusQueued:
		return next == ForecastRunVarianceStatusRunning || next == ForecastRunVarianceStatusDone
	case ForecastRunVarianceStatusRunning:
		return next == ForecastRunVarianceStatusDone
	case ForecastRunVarianceStatusDone:
		switch next {
		case ForecastRunVarianceStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunVariance) MoveTo(next ForecastRunVarianceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run variance %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *ForecastRunVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "forecast run variance", f.Code)
}

func (f *ForecastRunVariance) EffectiveExposure() float64 {
	return math.Round(float64(f.ExpiresAt)*float64(f.LeadTimeDays)*100) / 100
}

func (f *ForecastRunVariance) Copy() *ForecastRunVariance {
	return &ForecastRunVariance{
		Code:            f.Code,
		Label:           f.Label,
		ExpiresAt:       f.ExpiresAt,
		Discount:        f.Discount,
		LeadTimeDays:    f.LeadTimeDays,
		Revision:        f.Revision,
		Ceiling:         f.Ceiling,
		DurationMinutes: f.DurationMinutes,
		UpdatedAt:       f.UpdatedAt,
		Status:          f.Status,
	}
}

func (f *ForecastRunVariance) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewForecastRunVariance starts a forecast run variance in status new.
func NewForecastRunVariance(code string, label string) *ForecastRunVariance {
	return &ForecastRunVariance{
		Code:            code,
		Label:           label,
		ExpiresAt:       0,
		Discount:        0.0,
		LeadTimeDays:    0,
		Revision:        0,
		Ceiling:         0.0,
		DurationMinutes: 0,
		UpdatedAt:       0,
		Status:          ForecastRunVarianceStatusNew,
	}
}

// ForecastRunVarianceStore keeps forecast run variances by code.
type ForecastRunVarianceStore interface {
	Find(code string) (*ForecastRunVariance, bool)
	Save(item *ForecastRunVariance)
	Remove(code string) bool
	List() []*ForecastRunVariance
}

// MemoryForecastRunVarianceStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunVarianceStore struct {
	Items map[string]*ForecastRunVariance
	Order []string
}

var _ ForecastRunVarianceStore = (*MemoryForecastRunVarianceStore)(nil)

func (m *MemoryForecastRunVarianceStore) Find(code string) (*ForecastRunVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunVarianceStore) Save(item *ForecastRunVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunVarianceStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryForecastRunVarianceStore) List() []*ForecastRunVariance {
	out := []*ForecastRunVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunVarianceStore() ForecastRunVarianceStore {
	return &MemoryForecastRunVarianceStore{Items: map[string]*ForecastRunVariance{}, Order: []string{}}
}

// CachedForecastRunVarianceStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunVarianceStore struct {
	Inner  ForecastRunVarianceStore
	Cache  *cache.TTLCache[*ForecastRunVariance]
	Hits   int
	Misses int
}

var _ ForecastRunVarianceStore = (*CachedForecastRunVarianceStore)(nil)

func (c *CachedForecastRunVarianceStore) Find(code string) (*ForecastRunVariance, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedForecastRunVarianceStore) Save(item *ForecastRunVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunVarianceStore) List() []*ForecastRunVariance {
	return c.Inner.List()
}

func NewCachedForecastRunVarianceStore(inner ForecastRunVarianceStore, ttl int, clockValue clock.Clock) ForecastRunVarianceStore {
	return &CachedForecastRunVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunVariance](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunVarianceQuery selects forecast run variances. Empty fields match all.
type ForecastRunVarianceQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (f *ForecastRunVarianceQuery) Matches(item *ForecastRunVariance) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.LeadTimeDays < f.MinLeadTimeDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunVarianceQuery) Apply(items []*ForecastRunVariance) []*ForecastRunVariance {
	matched := collections.Filter(items, func(candidate *ForecastRunVariance) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunVariances(store ForecastRunVarianceStore, query *ForecastRunVarianceQuery) []*ForecastRunVariance {
	return query.Apply(store.List())
}

// ForecastRunVarianceStep is one step of the forecast run variance calculation.
type ForecastRunVarianceStep interface {
	Describe() string
	Adjust(item *ForecastRunVariance, value float64) float64
}

type ForecastRunVarianceDiscountOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunVarianceStep = (*ForecastRunVarianceDiscountOffsetAdjuster)(nil)

func (f *ForecastRunVarianceDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", f.Weight)
}

func (f *ForecastRunVarianceDiscountOffsetAdjuster) Adjust(item *ForecastRunVariance, value float64) float64 {
	return value + item.Discount*f.Weight
}

type TieredForecastRunVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ForecastRunVarianceStep = (*TieredForecastRunVarianceAdjuster)(nil)

func (tfrva *TieredForecastRunVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfrva.Bounds))
}

func (tfrva *TieredForecastRunVarianceAdjuster) Adjust(item *ForecastRunVariance, value float64) float64 {
	for index := range len(tfrva.Bounds) {
		if value <= tfrva.Bounds[index] && index < len(tfrva.Rates) {
			return value * tfrva.Rates[index]
		}
	}
	return value
}

type PercentForecastRunVarianceAdjuster struct {
	Percent float64
}

var _ ForecastRunVarianceStep = (*PercentForecastRunVarianceAdjuster)(nil)

func (p *PercentForecastRunVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunVarianceAdjuster) Adjust(item *ForecastRunVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelForecastRunVarianceAdjuster struct {
	Factors map[string]float64
}

var _ ForecastRunVarianceStep = (*LabelForecastRunVarianceAdjuster)(nil)

func (l *LabelForecastRunVarianceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelForecastRunVarianceAdjuster) Adjust(item *ForecastRunVariance, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ForecastRunVarianceEngine runs the forecast run variance steps in order and keeps a trace of each.
type ForecastRunVarianceEngine struct {
	Steps   []ForecastRunVarianceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunVarianceEngine) Price(item *ForecastRunVariance) float64 {
	current := item.EffectiveExposure()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunVarianceEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunVarianceEngine) EvaluateAll(items []*ForecastRunVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultForecastRunVarianceEngine() *ForecastRunVarianceEngine {
	return &ForecastRunVarianceEngine{
		Steps: []ForecastRunVarianceStep{
			&ForecastRunVarianceDiscountOffsetAdjuster{Weight: 1.74},
			&TieredForecastRunVarianceAdjuster{
				Bounds: []float64{2667.0, 5804.0, 9338.0},
				Rates:  []float64{1.04, 1.04, 0.92},
			},
			&PercentForecastRunVarianceAdjuster{Percent: -23.4},
			&LabelForecastRunVarianceAdjuster{Factors: map[string]float64{"online": 1.16}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 7700.6,
	}
}

// ForecastRunVarianceView how screens and exports show a forecast run variance.
type ForecastRunVarianceView struct {
	Code            string
	Label           string
	ExpiresAt       string
	Discount        string
	LeadTimeDays    string
	Revision        string
	Ceiling         string
	DurationMinutes string
	UpdatedAtText   string
	StatusLabel     string
}

func ToForecastRunVarianceView(item *ForecastRunVariance) *ForecastRunVarianceView {
	return &ForecastRunVarianceView{
		Code:            item.Code,
		Label:           item.Label,
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		LeadTimeDays:    strconv.Itoa(item.LeadTimeDays),
		Revision:        strconv.Itoa(item.Revision),
		Ceiling:         strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		UpdatedAtText:   strconv.Itoa(item.UpdatedAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunVarianceViews(items []*ForecastRunVariance) []*ForecastRunVarianceView {
	views := []*ForecastRunVarianceView{}
	for _, item := range items {
		views = append(views, ToForecastRunVarianceView(item))
	}
	return views
}

func SumForecastRunVarianceView(view *ForecastRunVarianceView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedExpiresAt) + parsedDiscount + float64(parsedLeadTimeDays), nil
}

// ForecastRunVarianceReport totals of forecast run variances by label.
type ForecastRunVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunVarianceReport) Render() string {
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

func BuildForecastRunVarianceReport(title string, items []*ForecastRunVariance, clockValue clock.Clock) *ForecastRunVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &ForecastRunVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeForecastRunVarianceCode puts a forecast run variance code in its canonical FRV- form.
func NormalizeForecastRunVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRV-") {
		return clean
	}
	return fmt.Sprintf("FRV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ForecastRunVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
