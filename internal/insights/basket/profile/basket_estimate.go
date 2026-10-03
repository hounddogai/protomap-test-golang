package profile

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketEstimateStatus where a basket estimate is in its life cycle.
type BasketEstimateStatus string

const (
	BasketEstimateStatusIdle     BasketEstimateStatus = "idle"
	BasketEstimateStatusWarming  BasketEstimateStatus = "warming"
	BasketEstimateStatusReady    BasketEstimateStatus = "ready"
	BasketEstimateStatusDraining BasketEstimateStatus = "draining"
	BasketEstimateStatusStopped  BasketEstimateStatus = "stopped"
)

// BasketEstimate is the record of a basket estimate and its current status.
type BasketEstimate struct {
	Code        string
	Label       string
	Description string
	Source      string
	Discount    float64
	GraceDays   int
	ExternalRef string
	Rate        float64
	StoreID     string
	Status      BasketEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketEstimate) IsTerminal() bool {
	switch b.Status {
	case BasketEstimateStatusStopped:
		return true
	}
	return false
}

func (b *BasketEstimate) CanMoveTo(next BasketEstimateStatus) bool {
	switch b.Status {
	case BasketEstimateStatusIdle:
		switch next {
		case BasketEstimateStatusReady, BasketEstimateStatusDraining:
			return true
		}
		return false
	case BasketEstimateStatusWarming:
		switch next {
		case BasketEstimateStatusReady, BasketEstimateStatusStopped:
			return true
		}
		return false
	case BasketEstimateStatusReady:
		switch next {
		case BasketEstimateStatusDraining, BasketEstimateStatusStopped:
			return true
		}
		return false
	case BasketEstimateStatusDraining:
		switch next {
		case BasketEstimateStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BasketEstimate) MoveTo(next BasketEstimateStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket estimate %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BasketEstimate) NetTotal() float64 {
	return math.Round((b.Rate-b.Discount)*100) / 100
}

func (b *BasketEstimate) Copy() *BasketEstimate {
	return &BasketEstimate{
		Code:        b.Code,
		Label:       b.Label,
		Description: b.Description,
		Source:      b.Source,
		Discount:    b.Discount,
		GraceDays:   b.GraceDays,
		ExternalRef: b.ExternalRef,
		Rate:        b.Rate,
		StoreID:     b.StoreID,
		Status:      b.Status,
	}
}

func (b *BasketEstimate) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBasketEstimate starts a basket estimate in status idle.
func NewBasketEstimate(code string, label string) *BasketEstimate {
	return &BasketEstimate{
		Code:        code,
		Label:       label,
		Description: "",
		Source:      "",
		Discount:    0.0,
		GraceDays:   0,
		ExternalRef: "",
		Rate:        0.0,
		StoreID:     "",
		Status:      BasketEstimateStatusIdle,
	}
}

// BasketEstimateStore keeps basket estimates by code.
type BasketEstimateStore interface {
	Find(code string) (*BasketEstimate, bool)
	Save(item *BasketEstimate)
	Remove(code string) bool
	List() []*BasketEstimate
}

// MemoryBasketEstimateStore keeps records in memory, in the order they were first saved.
type MemoryBasketEstimateStore struct {
	Items map[string]*BasketEstimate
	Order []string
}

var _ BasketEstimateStore = (*MemoryBasketEstimateStore)(nil)

func (m *MemoryBasketEstimateStore) Find(code string) (*BasketEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketEstimateStore) Save(item *BasketEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketEstimateStore) Remove(code string) bool {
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

func (m *MemoryBasketEstimateStore) List() []*BasketEstimate {
	out := []*BasketEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketEstimateStore() BasketEstimateStore {
	return &MemoryBasketEstimateStore{Items: map[string]*BasketEstimate{}, Order: []string{}}
}

// CachedBasketEstimateStore serves reads from a short-lived cache in front of another store.
type CachedBasketEstimateStore struct {
	Inner  BasketEstimateStore
	Cache  *cache.TTLCache[*BasketEstimate]
	Hits   int
	Misses int
}

var _ BasketEstimateStore = (*CachedBasketEstimateStore)(nil)

func (c *CachedBasketEstimateStore) Find(code string) (*BasketEstimate, bool) {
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

func (c *CachedBasketEstimateStore) Save(item *BasketEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketEstimateStore) List() []*BasketEstimate {
	return c.Inner.List()
}

func NewCachedBasketEstimateStore(inner BasketEstimateStore, ttl int, clockValue clock.Clock) BasketEstimateStore {
	return &CachedBasketEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketEstimate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketEstimateQuery selects basket estimates. Empty fields match all.
type BasketEstimateQuery struct {
	Source       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (b *BasketEstimateQuery) Matches(item *BasketEstimate) bool {
	if b.Source != "" && text.Normalize(item.Source) != text.Normalize(b.Source) {
		return false
	}
	if item.GraceDays < b.MinGraceDays {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketEstimateQuery) Apply(items []*BasketEstimate) []*BasketEstimate {
	matched := collections.Filter(items, func(candidate *BasketEstimate) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketEstimates(store BasketEstimateStore, query *BasketEstimateQuery) []*BasketEstimate {
	return query.Apply(store.List())
}

// BasketEstimateFactor is one step of the basket estimate calculation.
type BasketEstimateFactor interface {
	Describe() string
	Adjust(item *BasketEstimate, value float64) float64
}

type RoundingBasketEstimateAdjuster struct {
	Step float64
}

var _ BasketEstimateFactor = (*RoundingBasketEstimateAdjuster)(nil)

func (r *RoundingBasketEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketEstimateAdjuster) Adjust(item *BasketEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredBasketEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketEstimateFactor = (*TieredBasketEstimateAdjuster)(nil)

func (tbea *TieredBasketEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbea.Bounds))
}

func (tbea *TieredBasketEstimateAdjuster) Adjust(item *BasketEstimate, value float64) float64 {
	for index := range len(tbea.Bounds) {
		if value <= tbea.Bounds[index] && index < len(tbea.Rates) {
			return value * tbea.Rates[index]
		}
	}
	return value
}

type BasketEstimateRateOffsetAdjuster struct {
	Weight float64
}

var _ BasketEstimateFactor = (*BasketEstimateRateOffsetAdjuster)(nil)

func (b *BasketEstimateRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", b.Weight)
}

func (b *BasketEstimateRateOffsetAdjuster) Adjust(item *BasketEstimate, value float64) float64 {
	return value + item.Rate*b.Weight
}

// BasketEstimateEngine runs the basket estimate steps in order and keeps a trace of each.
type BasketEstimateEngine struct {
	Steps   []BasketEstimateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketEstimateEngine) Run(item *BasketEstimate) float64 {
	current := item.NetTotal()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketEstimateEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketEstimateEngine) EvaluateAll(items []*BasketEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBasketEstimateEngine() *BasketEstimateEngine {
	return &BasketEstimateEngine{
		Steps: []BasketEstimateFactor{
			&RoundingBasketEstimateAdjuster{Step: 0.5},
			&TieredBasketEstimateAdjuster{
				Bounds: []float64{467.0, 5726.0, 6920.0, 7424.0},
				Rates:  []float64{0.88, 0.91, 0.86, 1.17},
			},
			&BasketEstimateRateOffsetAdjuster{Weight: 0.59},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 55944.9,
	}
}

// BasketEstimateView how screens and exports show a basket estimate.
type BasketEstimateView struct {
	CodeText        string
	LabelText       string
	Description     string
	Source          string
	Discount        string
	GraceDaysText   string
	ExternalRefText string
	Rate            string
	StoreID         string
	StatusLabel     string
}

func ToBasketEstimateView(item *BasketEstimate) *BasketEstimateView {
	return &BasketEstimateView{
		CodeText:        text.Truncate(item.Code, 120),
		LabelText:       item.Label,
		Description:     item.Description,
		Source:          text.Truncate(item.Source, 64),
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		GraceDaysText:   strconv.Itoa(item.GraceDays),
		ExternalRefText: item.ExternalRef,
		Rate:            strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StoreID:         item.StoreID,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToBasketEstimateViews(items []*BasketEstimate) []*BasketEstimateView {
	views := []*BasketEstimateView{}
	for _, item := range items {
		views = append(views, ToBasketEstimateView(item))
	}
	return views
}

func SumBasketEstimateView(view *BasketEstimateView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedDiscount + float64(parsedGraceDays) + parsedRate, nil
}

// BasketEstimateReport totals of basket estimates by source.
type BasketEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketEstimateReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketEstimateReport(title string, items []*BasketEstimate, clockValue clock.Clock) *BasketEstimateReport {
	groups := collections.GroupBy(items, func(entry *BasketEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BasketEstimate) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BasketEstimateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func BasketEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// BasketEstimateBudgetFit counts how many amounts fit in a budget of 87056.0, in order.
func BasketEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87056.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeBasketEstimateCode puts a basket estimate code in its canonical BE- form.
func NormalizeBasketEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BE-") {
		return clean
	}
	return fmt.Sprintf("BE-%v", strings.ReplaceAll(clean, " ", "-"))
}
