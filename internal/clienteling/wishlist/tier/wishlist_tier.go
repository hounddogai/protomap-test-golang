// Package tier holds the wishlist tier records of clienteling's wishlist work, and the rules, stores, and
// calculations around them.
package tier

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistTierStatus where a wishlist tier is in its life cycle.
type WishlistTierStatus string

const (
	WishlistTierStatusNew     WishlistTierStatus = "new"
	WishlistTierStatusQueued  WishlistTierStatus = "queued"
	WishlistTierStatusRunning WishlistTierStatus = "running"
	WishlistTierStatusDone    WishlistTierStatus = "done"
	WishlistTierStatusFailed  WishlistTierStatus = "failed"
)

// WishlistTier is the record of a wishlist tier and its current status.
type WishlistTier struct {
	Code         string
	Title        string
	Weight       float64
	DiscountRate float64
	Unit         string
	Channel      string
	Archived     bool
	Status       WishlistTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistTier) IsTerminal() bool {
	switch w.Status {
	case WishlistTierStatusFailed:
		return true
	}
	return false
}

func (w *WishlistTier) CanMoveTo(next WishlistTierStatus) bool {
	switch w.Status {
	case WishlistTierStatusNew:
		switch next {
		case WishlistTierStatusQueued, WishlistTierStatusFailed:
			return true
		}
		return false
	case WishlistTierStatusQueued:
		return next == WishlistTierStatusDone
	case WishlistTierStatusRunning:
		switch next {
		case WishlistTierStatusDone, WishlistTierStatusFailed:
			return true
		}
		return false
	case WishlistTierStatusDone:
		switch next {
		case WishlistTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistTier) MoveTo(next WishlistTierStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist tier %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistTier) Label() string {
	return fmt.Sprintf("%v %v", "wishlist tier", w.Code)
}

func (w *WishlistTier) AdjustedLoad() float64 {
	return math.Round((w.DiscountRate-w.Weight)*100) / 100
}

func (w *WishlistTier) Copy() *WishlistTier {
	return &WishlistTier{
		Code:         w.Code,
		Title:        w.Title,
		Weight:       w.Weight,
		DiscountRate: w.DiscountRate,
		Unit:         w.Unit,
		Channel:      w.Channel,
		Archived:     w.Archived,
		Status:       w.Status,
	}
}

func (w *WishlistTier) GroupKey() string {
	return text.Normalize(w.Unit)
}

// NewWishlistTier starts a wishlist tier in status new.
func NewWishlistTier(code string, title string) *WishlistTier {
	return &WishlistTier{
		Code:         code,
		Title:        title,
		Weight:       0.0,
		DiscountRate: 0.0,
		Unit:         "",
		Channel:      "",
		Archived:     false,
		Status:       WishlistTierStatusNew,
	}
}

// WishlistTierStore keeps wishlist tiers by code.
type WishlistTierStore interface {
	Find(code string) (*WishlistTier, bool)
	Save(item *WishlistTier)
	Remove(code string) bool
	List() []*WishlistTier
}

// MemoryWishlistTierStore keeps records in memory, in the order they were first saved.
type MemoryWishlistTierStore struct {
	Items map[string]*WishlistTier
	Order []string
}

var _ WishlistTierStore = (*MemoryWishlistTierStore)(nil)

func (m *MemoryWishlistTierStore) Find(code string) (*WishlistTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistTierStore) Save(item *WishlistTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistTierStore) Remove(code string) bool {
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

func (m *MemoryWishlistTierStore) List() []*WishlistTier {
	out := []*WishlistTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistTierStore() WishlistTierStore {
	return &MemoryWishlistTierStore{Items: map[string]*WishlistTier{}, Order: []string{}}
}

// CachedWishlistTierStore serves reads from a short-lived cache in front of another store.
type CachedWishlistTierStore struct {
	Inner  WishlistTierStore
	Cache  *cache.TTLCache[*WishlistTier]
	Hits   int
	Misses int
}

var _ WishlistTierStore = (*CachedWishlistTierStore)(nil)

func (c *CachedWishlistTierStore) Find(code string) (*WishlistTier, bool) {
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

func (c *CachedWishlistTierStore) Save(item *WishlistTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistTierStore) List() []*WishlistTier {
	return c.Inner.List()
}

func NewCachedWishlistTierStore(inner WishlistTierStore, ttl int, clockValue clock.Clock) WishlistTierStore {
	return &CachedWishlistTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistTierQuery selects wishlist tiers. Empty fields match all.
type WishlistTierQuery struct {
	Unit            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (w *WishlistTierQuery) Matches(item *WishlistTier) bool {
	if w.Unit != "" && text.Normalize(item.Unit) != text.Normalize(w.Unit) {
		return false
	}
	if item.DiscountRate < w.MinDiscountRate {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistTierQuery) Apply(items []*WishlistTier) []*WishlistTier {
	matched := collections.Filter(items, func(candidate *WishlistTier) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistTiers(store WishlistTierStore, query *WishlistTierQuery) []*WishlistTier {
	return query.Apply(store.List())
}

// WishlistTierModifier is one step of the wishlist tier calculation.
type WishlistTierModifier interface {
	Describe() string
	Adjust(item *WishlistTier, value float64) float64
}

type MinimumWishlistTierAdjuster struct {
	Minimum float64
}

var _ WishlistTierModifier = (*MinimumWishlistTierAdjuster)(nil)

func (m *MinimumWishlistTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistTierAdjuster) Adjust(item *WishlistTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentWishlistTierAdjuster struct {
	Percent float64
}

var _ WishlistTierModifier = (*PercentWishlistTierAdjuster)(nil)

func (p *PercentWishlistTierAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistTierAdjuster) Adjust(item *WishlistTier, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type WishlistTierDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ WishlistTierModifier = (*WishlistTierDiscountRateOffsetAdjuster)(nil)

func (w *WishlistTierDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", w.Weight)
}

func (w *WishlistTierDiscountRateOffsetAdjuster) Adjust(item *WishlistTier, value float64) float64 {
	return value + item.DiscountRate*w.Weight
}

type RoundingWishlistTierAdjuster struct {
	Step float64
}

var _ WishlistTierModifier = (*RoundingWishlistTierAdjuster)(nil)

func (r *RoundingWishlistTierAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistTierAdjuster) Adjust(item *WishlistTier, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapWishlistTierAdjuster struct {
	Cap float64
}

var _ WishlistTierModifier = (*CapWishlistTierAdjuster)(nil)

func (c *CapWishlistTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistTierAdjuster) Adjust(item *WishlistTier, value float64) float64 {
	return min(value, c.Cap)
}

type TieredWishlistTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistTierModifier = (*TieredWishlistTierAdjuster)(nil)

func (twta *TieredWishlistTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twta.Bounds))
}

func (twta *TieredWishlistTierAdjuster) Adjust(item *WishlistTier, value float64) float64 {
	for index := range len(twta.Bounds) {
		if value <= twta.Bounds[index] && index < len(twta.Rates) {
			return value * twta.Rates[index]
		}
	}
	return value
}

// WishlistTierEngine runs the wishlist tier steps in order and keeps a trace of each.
type WishlistTierEngine struct {
	Steps   []WishlistTierModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistTierEngine) Evaluate(item *WishlistTier) float64 {
	current := item.AdjustedLoad()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WishlistTierEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistTierEngine) EvaluateAll(items []*WishlistTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWishlistTierEngine() *WishlistTierEngine {
	return &WishlistTierEngine{
		Steps: []WishlistTierModifier{
			&MinimumWishlistTierAdjuster{Minimum: 11.6},
			&PercentWishlistTierAdjuster{Percent: 4.9},
			&WishlistTierDiscountRateOffsetAdjuster{Weight: 0.46},
			&RoundingWishlistTierAdjuster{Step: 5.0},
			&CapWishlistTierAdjuster{Cap: 48257.0},
			&TieredWishlistTierAdjuster{Bounds: []float64{2436.0, 7346.0}, Rates: []float64{1.02, 1.09}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 93065.3,
	}
}

// WishlistTierView how screens and exports show a wishlist tier.
type WishlistTierView struct {
	Code         string
	Title        string
	Weight       string
	DiscountRate string
	Unit         string
	Channel      string
	Archived     string
	StatusLabel  string
}

func ToWishlistTierView(item *WishlistTier) *WishlistTierView {
	return &WishlistTierView{
		Code:         item.Code,
		Title:        item.Title,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Unit:         item.Unit,
		Channel:      text.Truncate(item.Channel, 80),
		Archived:     fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistTierViews(items []*WishlistTier) []*WishlistTierView {
	views := []*WishlistTierView{}
	for _, item := range items {
		views = append(views, ToWishlistTierView(item))
	}
	return views
}

func SumWishlistTierView(view *WishlistTierView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedWeight + parsedDiscountRate, nil
}

func MergeWishlistTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeWishlistTier runs the default retry policy against a probe that succeeds late.
func ProbeWishlistTier() int {
	policy := retry.DefaultPolicy("wishlist-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWishlistTierCode puts a wishlist tier code in its canonical WT- form.
func NormalizeWishlistTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WT-") {
		return clean
	}
	return fmt.Sprintf("WT-%v", strings.ReplaceAll(clean, " ", "-"))
}
