// Package segment holds the wishlist segment records of clienteling's wishlist work, and the rules, stores,
// and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistSegmentStatus where a wishlist segment is in its life cycle.
type WishlistSegmentStatus string

const (
	WishlistSegmentStatusCreated   WishlistSegmentStatus = "created"
	WishlistSegmentStatusValidated WishlistSegmentStatus = "validated"
	WishlistSegmentStatusPublished WishlistSegmentStatus = "published"
	WishlistSegmentStatusRetired   WishlistSegmentStatus = "retired"
)

// WishlistSegment is a wishlist segment. Its code is unique within a tenant.
type WishlistSegment struct {
	Code       string
	Title      string
	TaxCode    string
	Segment    string
	PromoCode  string
	Attributes map[string]string
	Score      float64
	Status     WishlistSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistSegment) IsTerminal() bool {
	switch w.Status {
	case WishlistSegmentStatusRetired:
		return true
	}
	return false
}

func (w *WishlistSegment) CanMoveTo(next WishlistSegmentStatus) bool {
	switch w.Status {
	case WishlistSegmentStatusCreated:
		switch next {
		case WishlistSegmentStatusValidated:
			return true
		}
		return false
	case WishlistSegmentStatusValidated:
		return next == WishlistSegmentStatusPublished
	case WishlistSegmentStatusPublished:
		switch next {
		case WishlistSegmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistSegment) MoveTo(next WishlistSegmentStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist segment %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistSegment) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Title)
}

func (w *WishlistSegment) Attribute(key string, fallback string) string {
	found, ok := w.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (w *WishlistSegment) MeasuredValue() float64 {
	return w.Score
}

func (w *WishlistSegment) Copy() *WishlistSegment {
	return &WishlistSegment{
		Code:       w.Code,
		Title:      w.Title,
		TaxCode:    w.TaxCode,
		Segment:    w.Segment,
		PromoCode:  w.PromoCode,
		Attributes: w.Attributes,
		Score:      w.Score,
		Status:     w.Status,
	}
}

func (w *WishlistSegment) GroupKey() string {
	return text.Normalize(w.Segment)
}

// NewWishlistSegment starts a wishlist segment in status created.
func NewWishlistSegment(code string, title string) *WishlistSegment {
	return &WishlistSegment{
		Code:       code,
		Title:      title,
		TaxCode:    "",
		Segment:    "",
		PromoCode:  "",
		Attributes: map[string]string{},
		Score:      0.0,
		Status:     WishlistSegmentStatusCreated,
	}
}

// WishlistSegmentStore keeps wishlist segments by code.
type WishlistSegmentStore interface {
	Find(code string) (*WishlistSegment, bool)
	Save(item *WishlistSegment)
	Remove(code string) bool
	List() []*WishlistSegment
}

// MemoryWishlistSegmentStore keeps records in memory, in the order they were first saved.
type MemoryWishlistSegmentStore struct {
	Items map[string]*WishlistSegment
	Order []string
}

var _ WishlistSegmentStore = (*MemoryWishlistSegmentStore)(nil)

func (m *MemoryWishlistSegmentStore) Find(code string) (*WishlistSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWishlistSegmentStore) Save(item *WishlistSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWishlistSegmentStore) Remove(code string) bool {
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

func (m *MemoryWishlistSegmentStore) List() []*WishlistSegment {
	out := []*WishlistSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWishlistSegmentStore() WishlistSegmentStore {
	return &MemoryWishlistSegmentStore{Items: map[string]*WishlistSegment{}, Order: []string{}}
}

// CachedWishlistSegmentStore serves reads from a short-lived cache in front of another store.
type CachedWishlistSegmentStore struct {
	Inner  WishlistSegmentStore
	Cache  *cache.TTLCache[*WishlistSegment]
	Hits   int
	Misses int
}

var _ WishlistSegmentStore = (*CachedWishlistSegmentStore)(nil)

func (c *CachedWishlistSegmentStore) Find(code string) (*WishlistSegment, bool) {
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

func (c *CachedWishlistSegmentStore) Save(item *WishlistSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWishlistSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWishlistSegmentStore) List() []*WishlistSegment {
	return c.Inner.List()
}

func NewCachedWishlistSegmentStore(inner WishlistSegmentStore, ttl int, clockValue clock.Clock) WishlistSegmentStore {
	return &CachedWishlistSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WishlistSegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WishlistSegmentQuery selects wishlist segments. Empty fields match all.
type WishlistSegmentQuery struct {
	Segment  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (w *WishlistSegmentQuery) Matches(item *WishlistSegment) bool {
	if w.Segment != "" && text.Normalize(item.Segment) != text.Normalize(w.Segment) {
		return false
	}
	if item.Score < w.MinScore {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WishlistSegmentQuery) Apply(items []*WishlistSegment) []*WishlistSegment {
	matched := collections.Filter(items, func(candidate *WishlistSegment) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWishlistSegments(store WishlistSegmentStore, query *WishlistSegmentQuery) []*WishlistSegment {
	return query.Apply(store.List())
}

// WishlistSegmentStep is one step of the wishlist segment calculation.
type WishlistSegmentStep interface {
	Describe() string
	Adjust(item *WishlistSegment, value float64) float64
}

type SegmentWishlistSegmentAdjuster struct {
	Factors map[string]float64
}

var _ WishlistSegmentStep = (*SegmentWishlistSegmentAdjuster)(nil)

func (s *SegmentWishlistSegmentAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentWishlistSegmentAdjuster) Adjust(item *WishlistSegment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedWishlistSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistSegmentStep = (*FlaggedWishlistSegmentAdjuster)(nil)

func (f *FlaggedWishlistSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistSegmentAdjuster) Adjust(item *WishlistSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingWishlistSegmentAdjuster struct {
	Step float64
}

var _ WishlistSegmentStep = (*RoundingWishlistSegmentAdjuster)(nil)

func (r *RoundingWishlistSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistSegmentAdjuster) Adjust(item *WishlistSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumWishlistSegmentAdjuster struct {
	Minimum float64
}

var _ WishlistSegmentStep = (*MinimumWishlistSegmentAdjuster)(nil)

func (m *MinimumWishlistSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWishlistSegmentAdjuster) Adjust(item *WishlistSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredWishlistSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WishlistSegmentStep = (*TieredWishlistSegmentAdjuster)(nil)

func (twsa *TieredWishlistSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twsa.Bounds))
}

func (twsa *TieredWishlistSegmentAdjuster) Adjust(item *WishlistSegment, value float64) float64 {
	for index := range len(twsa.Bounds) {
		if value <= twsa.Bounds[index] && index < len(twsa.Rates) {
			return value * twsa.Rates[index]
		}
	}
	return value
}

type PercentWishlistSegmentAdjuster struct {
	Percent float64
}

var _ WishlistSegmentStep = (*PercentWishlistSegmentAdjuster)(nil)

func (p *PercentWishlistSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWishlistSegmentAdjuster) Adjust(item *WishlistSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// WishlistSegmentEngine runs the wishlist segment steps in order and keeps a trace of each.
type WishlistSegmentEngine struct {
	Steps   []WishlistSegmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistSegmentEngine) Evaluate(item *WishlistSegment) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WishlistSegmentEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistSegmentEngine) EvaluateAll(items []*WishlistSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWishlistSegmentEngine(flagsValue *flags.Registry) *WishlistSegmentEngine {
	return &WishlistSegmentEngine{
		Steps: []WishlistSegmentStep{
			&SegmentWishlistSegmentAdjuster{Factors: map[string]float64{"west": 1.26}},
			&FlaggedWishlistSegmentAdjuster{Flags: flagsValue, Flag: "wishlist-segment-default", Percent: -3.7},
			&RoundingWishlistSegmentAdjuster{Step: 0.5},
			&MinimumWishlistSegmentAdjuster{Minimum: 39.2},
			&TieredWishlistSegmentAdjuster{
				Bounds: []float64{4372.0, 6492.0, 9455.0},
				Rates:  []float64{0.84, 1.06, 0.97},
			},
			&PercentWishlistSegmentAdjuster{Percent: 23.5},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 82807.6,
	}
}

// WishlistSegmentReport totals of wishlist segments by segment.
type WishlistSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistSegmentReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWishlistSegmentReport(title string, items []*WishlistSegment, clockValue clock.Clock) *WishlistSegmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &WishlistSegmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeWishlistSegmentCode puts a wishlist segment code in its canonical WS- form.
func NormalizeWishlistSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WS-") {
		return clean
	}
	return fmt.Sprintf("WS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWishlistSegment runs the default retry policy against a probe that succeeds late.
func ProbeWishlistSegment() int {
	policy := retry.DefaultPolicy("wishlist-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// WishlistSegmentBudgetFit counts how many amounts fit in a budget of 30367.0, in order.
func WishlistSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30367.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func WishlistSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
