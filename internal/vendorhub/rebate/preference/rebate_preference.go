// Package preference holds the rebate preference records of vendorhub's rebate work, and the rules, stores,
// and calculations around them.
package preference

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

// RebatePreferenceStatus where a rebate preference is in its life cycle.
type RebatePreferenceStatus string

const (
	RebatePreferenceStatusRequested RebatePreferenceStatus = "requested"
	RebatePreferenceStatusGranted   RebatePreferenceStatus = "granted"
	RebatePreferenceStatusRevoked   RebatePreferenceStatus = "revoked"
	RebatePreferenceStatusExpired   RebatePreferenceStatus = "expired"
)

// RebatePreference is one rebate preference, with what the planners need to act on it.
type RebatePreference struct {
	Code         string
	Name         string
	ExternalRef  string
	Revision     int
	Aisle        string
	WindowDays   int
	DiscountRate float64
	Status       RebatePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebatePreference) IsTerminal() bool {
	switch r.Status {
	case RebatePreferenceStatusExpired:
		return true
	}
	return false
}

func (r *RebatePreference) CanMoveTo(next RebatePreferenceStatus) bool {
	switch r.Status {
	case RebatePreferenceStatusRequested:
		return next == RebatePreferenceStatusGranted
	case RebatePreferenceStatusGranted:
		return next == RebatePreferenceStatusRevoked || next == RebatePreferenceStatusExpired
	case RebatePreferenceStatusRevoked:
		switch next {
		case RebatePreferenceStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RebatePreference) MoveTo(next RebatePreferenceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate preference %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RebatePreference) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RebatePreference) AdjustedExposure() float64 {
	return math.Round((float64(r.WindowDays)-float64(r.Revision))*100) / 100
}

func (r *RebatePreference) Copy() *RebatePreference {
	return &RebatePreference{
		Code:         r.Code,
		Name:         r.Name,
		ExternalRef:  r.ExternalRef,
		Revision:     r.Revision,
		Aisle:        r.Aisle,
		WindowDays:   r.WindowDays,
		DiscountRate: r.DiscountRate,
		Status:       r.Status,
	}
}

func (r *RebatePreference) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebatePreference starts a rebate preference in status requested.
func NewRebatePreference(code string, name string) *RebatePreference {
	return &RebatePreference{
		Code:         code,
		Name:         name,
		ExternalRef:  "",
		Revision:     0,
		Aisle:        "",
		WindowDays:   0,
		DiscountRate: 0.0,
		Status:       RebatePreferenceStatusRequested,
	}
}

// RebatePreferenceStore keeps rebate preferences by code.
type RebatePreferenceStore interface {
	Find(code string) (*RebatePreference, bool)
	Save(item *RebatePreference)
	Remove(code string) bool
	List() []*RebatePreference
}

// MemoryRebatePreferenceStore keeps records in memory, in the order they were first saved.
type MemoryRebatePreferenceStore struct {
	Items map[string]*RebatePreference
	Order []string
}

var _ RebatePreferenceStore = (*MemoryRebatePreferenceStore)(nil)

func (m *MemoryRebatePreferenceStore) Find(code string) (*RebatePreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebatePreferenceStore) Save(item *RebatePreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebatePreferenceStore) Remove(code string) bool {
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

func (m *MemoryRebatePreferenceStore) List() []*RebatePreference {
	out := []*RebatePreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebatePreferenceStore() RebatePreferenceStore {
	return &MemoryRebatePreferenceStore{Items: map[string]*RebatePreference{}, Order: []string{}}
}

// CachedRebatePreferenceStore serves reads from a short-lived cache in front of another store.
type CachedRebatePreferenceStore struct {
	Inner  RebatePreferenceStore
	Cache  *cache.TTLCache[*RebatePreference]
	Hits   int
	Misses int
}

var _ RebatePreferenceStore = (*CachedRebatePreferenceStore)(nil)

func (c *CachedRebatePreferenceStore) Find(code string) (*RebatePreference, bool) {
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

func (c *CachedRebatePreferenceStore) Save(item *RebatePreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebatePreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebatePreferenceStore) List() []*RebatePreference {
	return c.Inner.List()
}

func NewCachedRebatePreferenceStore(inner RebatePreferenceStore, ttl int, clockValue clock.Clock) RebatePreferenceStore {
	return &CachedRebatePreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebatePreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebatePreferenceQuery selects rebate preferences. Empty fields match all.
type RebatePreferenceQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (r *RebatePreferenceQuery) Matches(item *RebatePreference) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.WindowDays < r.MinWindowDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebatePreferenceQuery) Apply(items []*RebatePreference) []*RebatePreference {
	matched := collections.Filter(items, func(candidate *RebatePreference) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebatePreferences(store RebatePreferenceStore, query *RebatePreferenceQuery) []*RebatePreference {
	return query.Apply(store.List())
}

// RebatePreferenceAdjuster is one step of the rebate preference calculation.
type RebatePreferenceAdjuster interface {
	Describe() string
	Adjust(item *RebatePreference, value float64) float64
}

type FlaggedRebatePreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebatePreferenceAdjuster = (*FlaggedRebatePreferenceAdjuster)(nil)

func (f *FlaggedRebatePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebatePreferenceAdjuster) Adjust(item *RebatePreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentRebatePreferenceAdjuster struct {
	Percent float64
}

var _ RebatePreferenceAdjuster = (*PercentRebatePreferenceAdjuster)(nil)

func (p *PercentRebatePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebatePreferenceAdjuster) Adjust(item *RebatePreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumRebatePreferenceAdjuster struct {
	Minimum float64
}

var _ RebatePreferenceAdjuster = (*MinimumRebatePreferenceAdjuster)(nil)

func (m *MinimumRebatePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebatePreferenceAdjuster) Adjust(item *RebatePreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredRebatePreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebatePreferenceAdjuster = (*TieredRebatePreferenceAdjuster)(nil)

func (trpa *TieredRebatePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trpa.Bounds))
}

func (trpa *TieredRebatePreferenceAdjuster) Adjust(item *RebatePreference, value float64) float64 {
	for index := range len(trpa.Bounds) {
		if value <= trpa.Bounds[index] && index < len(trpa.Rates) {
			return value * trpa.Rates[index]
		}
	}
	return value
}

type CapRebatePreferenceAdjuster struct {
	Cap float64
}

var _ RebatePreferenceAdjuster = (*CapRebatePreferenceAdjuster)(nil)

func (c *CapRebatePreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebatePreferenceAdjuster) Adjust(item *RebatePreference, value float64) float64 {
	return min(value, c.Cap)
}

type NameRebatePreferenceAdjuster struct {
	Factors map[string]float64
}

var _ RebatePreferenceAdjuster = (*NameRebatePreferenceAdjuster)(nil)

func (n *NameRebatePreferenceAdjuster) Describe() string {
	return "by name"
}

func (n *NameRebatePreferenceAdjuster) Adjust(item *RebatePreference, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RebatePreferenceEngine runs the rebate preference steps in order and keeps a trace of each.
type RebatePreferenceEngine struct {
	Steps   []RebatePreferenceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebatePreferenceEngine) Evaluate(item *RebatePreference) float64 {
	current := item.AdjustedExposure()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebatePreferenceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebatePreferenceEngine) EvaluateAll(items []*RebatePreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRebatePreferenceEngine(flagsValue *flags.Registry) *RebatePreferenceEngine {
	return &RebatePreferenceEngine{
		Steps: []RebatePreferenceAdjuster{
			&FlaggedRebatePreferenceAdjuster{Flags: flagsValue, Flag: "rebate-preference-strict", Percent: -1.0},
			&PercentRebatePreferenceAdjuster{Percent: -22.6},
			&MinimumRebatePreferenceAdjuster{Minimum: 2.1},
			&TieredRebatePreferenceAdjuster{
				Bounds: []float64{899.0, 3555.0, 3597.0},
				Rates:  []float64{0.86, 1.06, 0.85},
			},
			&CapRebatePreferenceAdjuster{Cap: 39433.0},
			&NameRebatePreferenceAdjuster{Factors: map[string]float64{"west": 0.9, "east": 0.81, "north": 1.35}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 37002.7,
	}
}

// RebatePreferenceReport totals of rebate preferences by name.
type RebatePreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebatePreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebatePreferenceReport) Render() string {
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

func BuildRebatePreferenceReport(title string, items []*RebatePreference, clockValue clock.Clock) *RebatePreferenceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &RebatePreferenceReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebatePreferenceBudgetFit counts how many amounts fit in a budget of 82815.0, in order.
func RebatePreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 82815.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RebatePreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeRebatePreference runs the default retry policy against a probe that succeeds late.
func ProbeRebatePreference() int {
	policy := retry.DefaultPolicy("rebate-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
