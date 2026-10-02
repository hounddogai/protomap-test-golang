package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RebateThresholdStatus where a rebate threshold is in its life cycle.
type RebateThresholdStatus string

const (
	RebateThresholdStatusNew     RebateThresholdStatus = "new"
	RebateThresholdStatusQueued  RebateThresholdStatus = "queued"
	RebateThresholdStatusRunning RebateThresholdStatus = "running"
	RebateThresholdStatusDone    RebateThresholdStatus = "done"
	RebateThresholdStatusFailed  RebateThresholdStatus = "failed"
)

// RebateThreshold is one rebate threshold, with what the planners need to act on it.
type RebateThreshold struct {
	Code        string
	Name        string
	OwnerID     string
	BasketSize  int
	Discount    float64
	Rate        float64
	Active      bool
	ExternalRef string
	Currency    string
	Status      RebateThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateThreshold) IsTerminal() bool {
	switch r.Status {
	case RebateThresholdStatusFailed:
		return true
	}
	return false
}

func (r *RebateThreshold) CanMoveTo(next RebateThresholdStatus) bool {
	switch r.Status {
	case RebateThresholdStatusNew:
		return next == RebateThresholdStatusRunning || next == RebateThresholdStatusFailed
	case RebateThresholdStatusQueued:
		return next == RebateThresholdStatusDone
	case RebateThresholdStatusRunning:
		switch next {
		case RebateThresholdStatusDone:
			return true
		}
		return false
	case RebateThresholdStatusDone:
		return next == RebateThresholdStatusFailed
	}
	return false
}

func (r *RebateThreshold) MoveTo(next RebateThresholdStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate threshold %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateThreshold) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RebateThreshold) NetVolume() float64 {
	return math.Round((r.Discount-r.Rate)*100) / 100
}

func (r *RebateThreshold) Copy() *RebateThreshold {
	return &RebateThreshold{
		Code:        r.Code,
		Name:        r.Name,
		OwnerID:     r.OwnerID,
		BasketSize:  r.BasketSize,
		Discount:    r.Discount,
		Rate:        r.Rate,
		Active:      r.Active,
		ExternalRef: r.ExternalRef,
		Currency:    r.Currency,
		Status:      r.Status,
	}
}

func (r *RebateThreshold) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebateThreshold starts a rebate threshold in status new.
func NewRebateThreshold(code string, name string) *RebateThreshold {
	return &RebateThreshold{
		Code:        code,
		Name:        name,
		OwnerID:     "",
		BasketSize:  0,
		Discount:    0.0,
		Rate:        0.0,
		Active:      false,
		ExternalRef: "",
		Currency:    "",
		Status:      RebateThresholdStatusNew,
	}
}

// RebateThresholdStore keeps rebate thresholds by code.
type RebateThresholdStore interface {
	Find(code string) (*RebateThreshold, bool)
	Save(item *RebateThreshold)
	Remove(code string) bool
	List() []*RebateThreshold
}

// MemoryRebateThresholdStore keeps records in memory, in the order they were first saved.
type MemoryRebateThresholdStore struct {
	Items map[string]*RebateThreshold
	Order []string
}

var _ RebateThresholdStore = (*MemoryRebateThresholdStore)(nil)

func (m *MemoryRebateThresholdStore) Find(code string) (*RebateThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateThresholdStore) Save(item *RebateThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateThresholdStore) Remove(code string) bool {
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

func (m *MemoryRebateThresholdStore) List() []*RebateThreshold {
	out := []*RebateThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateThresholdStore() RebateThresholdStore {
	return &MemoryRebateThresholdStore{Items: map[string]*RebateThreshold{}, Order: []string{}}
}

// CachedRebateThresholdStore serves reads from a short-lived cache in front of another store.
type CachedRebateThresholdStore struct {
	Inner  RebateThresholdStore
	Cache  *cache.TTLCache[*RebateThreshold]
	Hits   int
	Misses int
}

var _ RebateThresholdStore = (*CachedRebateThresholdStore)(nil)

func (c *CachedRebateThresholdStore) Find(code string) (*RebateThreshold, bool) {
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

func (c *CachedRebateThresholdStore) Save(item *RebateThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateThresholdStore) List() []*RebateThreshold {
	return c.Inner.List()
}

func NewCachedRebateThresholdStore(inner RebateThresholdStore, ttl int, clockValue clock.Clock) RebateThresholdStore {
	return &CachedRebateThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateThreshold](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateThresholdQuery selects rebate thresholds. Empty fields match all.
type RebateThresholdQuery struct {
	Name          string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (r *RebateThresholdQuery) Matches(item *RebateThreshold) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.BasketSize < r.MinBasketSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateThresholdQuery) Apply(items []*RebateThreshold) []*RebateThreshold {
	matched := collections.Filter(items, func(candidate *RebateThreshold) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateThresholds(store RebateThresholdStore, query *RebateThresholdQuery) []*RebateThreshold {
	return query.Apply(store.List())
}

// RebateThresholdModifier is one step of the rebate threshold calculation.
type RebateThresholdModifier interface {
	Describe() string
	Adjust(item *RebateThreshold, value float64) float64
}

type PercentRebateThresholdAdjuster struct {
	Percent float64
}

var _ RebateThresholdModifier = (*PercentRebateThresholdAdjuster)(nil)

func (p *PercentRebateThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateThresholdAdjuster) Adjust(item *RebateThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumRebateThresholdAdjuster struct {
	Minimum float64
}

var _ RebateThresholdModifier = (*MinimumRebateThresholdAdjuster)(nil)

func (m *MinimumRebateThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateThresholdAdjuster) Adjust(item *RebateThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RebateThresholdRateOffsetAdjuster struct {
	Weight float64
}

var _ RebateThresholdModifier = (*RebateThresholdRateOffsetAdjuster)(nil)

func (r *RebateThresholdRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", r.Weight)
}

func (r *RebateThresholdRateOffsetAdjuster) Adjust(item *RebateThreshold, value float64) float64 {
	return value + item.Rate*r.Weight
}

type TieredRebateThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateThresholdModifier = (*TieredRebateThresholdAdjuster)(nil)

func (trta *TieredRebateThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trta.Bounds))
}

func (trta *TieredRebateThresholdAdjuster) Adjust(item *RebateThreshold, value float64) float64 {
	for index := range len(trta.Bounds) {
		if value <= trta.Bounds[index] && index < len(trta.Rates) {
			return value * trta.Rates[index]
		}
	}
	return value
}

type NameRebateThresholdAdjuster struct {
	Factors map[string]float64
}

var _ RebateThresholdModifier = (*NameRebateThresholdAdjuster)(nil)

func (n *NameRebateThresholdAdjuster) Describe() string {
	return "by name"
}

func (n *NameRebateThresholdAdjuster) Adjust(item *RebateThreshold, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RebateThresholdEngine runs the rebate threshold steps in order and keeps a trace of each.
type RebateThresholdEngine struct {
	Steps   []RebateThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateThresholdEngine) Evaluate(item *RebateThreshold) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateThresholdEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateThresholdEngine) EvaluateAll(items []*RebateThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebateThresholdEngine() *RebateThresholdEngine {
	return &RebateThresholdEngine{
		Steps: []RebateThresholdModifier{
			&PercentRebateThresholdAdjuster{Percent: -3.8},
			&MinimumRebateThresholdAdjuster{Minimum: 15.0},
			&RebateThresholdRateOffsetAdjuster{Weight: 1.0},
			&TieredRebateThresholdAdjuster{Bounds: []float64{1017.0, 8360.0}, Rates: []float64{1.09, 1.1}},
			&NameRebateThresholdAdjuster{Factors: map[string]float64{"online": 1.37}},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 93830.7,
	}
}

// RebateThresholdView how screens and exports show a rebate threshold.
type RebateThresholdView struct {
	Code           string
	Name           string
	OwnerIDText    string
	BasketSizeText string
	DiscountText   string
	RateText       string
	ActiveText     string
	ExternalRef    string
	CurrencyText   string
	StatusLabel    string
}

func ToRebateThresholdView(item *RebateThreshold) *RebateThresholdView {
	return &RebateThresholdView{
		Code:           text.Truncate(item.Code, 80),
		Name:           item.Name,
		OwnerIDText:    text.Truncate(item.OwnerID, 120),
		BasketSizeText: strconv.Itoa(item.BasketSize),
		DiscountText:   strconv.FormatFloat(item.Discount, 'f', 2, 64),
		RateText:       strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ActiveText:     fmt.Sprintf("%v", item.Active),
		ExternalRef:    text.Truncate(item.ExternalRef, 64),
		CurrencyText:   item.Currency,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRebateThresholdViews(items []*RebateThreshold) []*RebateThresholdView {
	views := []*RebateThresholdView{}
	for _, item := range items {
		views = append(views, ToRebateThresholdView(item))
	}
	return views
}

func SumRebateThresholdView(view *RebateThresholdView) (float64, error) {
	parsedBasketSize, err := strconv.Atoi(view.BasketSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedBasketSize) + parsedDiscount + parsedRate, nil
}

// RebateThresholdReport totals of rebate thresholds by name.
type RebateThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateThresholdReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateThresholdReport(title string, items []*RebateThreshold, clockValue clock.Clock) *RebateThresholdReport {
	groups := collections.GroupBy(items, func(entry *RebateThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateThreshold) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateThresholdReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateThresholdBudgetFit counts how many amounts fit in a budget of 78144.0, in order.
func RebateThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78144.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeRebateThreshold runs the default retry policy against a probe that succeeds late.
func ProbeRebateThreshold() int {
	policy := retry.DefaultPolicy("rebate-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
