package tier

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

// GlobalClickReserveReservationStatus where a global click reserve reservation is in its life cycle.
type GlobalClickReserveReservationStatus string

const (
	GlobalClickReserveReservationStatusNew     GlobalClickReserveReservationStatus = "new"
	GlobalClickReserveReservationStatusQueued  GlobalClickReserveReservationStatus = "queued"
	GlobalClickReserveReservationStatusRunning GlobalClickReserveReservationStatus = "running"
	GlobalClickReserveReservationStatusDone    GlobalClickReserveReservationStatus = "done"
	GlobalClickReserveReservationStatusFailed  GlobalClickReserveReservationStatus = "failed"
)

// GlobalClickReserveReservation is one global click reserve reservation, with what the planners need to act
// on it.
type GlobalClickReserveReservation struct {
	Code    string
	Label   string
	Locale  string
	Weight  float64
	Summary string
	Phone   string
	TaxCode string
	Status  GlobalClickReserveReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalClickReserveReservation) IsTerminal() bool {
	switch g.Status {
	case GlobalClickReserveReservationStatusFailed:
		return true
	}
	return false
}

func (g *GlobalClickReserveReservation) CanMoveTo(next GlobalClickReserveReservationStatus) bool {
	switch g.Status {
	case GlobalClickReserveReservationStatusNew:
		return next == GlobalClickReserveReservationStatusDone || next == GlobalClickReserveReservationStatusFailed
	case GlobalClickReserveReservationStatusQueued:
		switch next {
		case GlobalClickReserveReservationStatusFailed:
			return true
		}
		return false
	case GlobalClickReserveReservationStatusRunning:
		switch next {
		case GlobalClickReserveReservationStatusFailed:
			return true
		}
		return false
	case GlobalClickReserveReservationStatusDone:
		return next == GlobalClickReserveReservationStatusFailed
	}
	return false
}

func (g *GlobalClickReserveReservation) MoveTo(next GlobalClickReserveReservationStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global click reserve reservation %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalClickReserveReservation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global click reserve reservation", g.Code)
}

func (g *GlobalClickReserveReservation) MeasuredValue() float64 {
	return g.Weight
}

func (g *GlobalClickReserveReservation) Copy() *GlobalClickReserveReservation {
	return &GlobalClickReserveReservation{
		Code:    g.Code,
		Label:   g.Label,
		Locale:  g.Locale,
		Weight:  g.Weight,
		Summary: g.Summary,
		Phone:   g.Phone,
		TaxCode: g.TaxCode,
		Status:  g.Status,
	}
}

func (g *GlobalClickReserveReservation) GroupKey() string {
	return text.Normalize(g.Locale)
}

// NewGlobalClickReserveReservation starts a global click reserve reservation in status new.
func NewGlobalClickReserveReservation(code string, label string) *GlobalClickReserveReservation {
	return &GlobalClickReserveReservation{
		Code:    code,
		Label:   label,
		Locale:  "",
		Weight:  0.0,
		Summary: "",
		Phone:   "",
		TaxCode: "",
		Status:  GlobalClickReserveReservationStatusNew,
	}
}

// GlobalClickReserveReservationStore keeps global click reserve reservations by code.
type GlobalClickReserveReservationStore interface {
	Find(code string) (*GlobalClickReserveReservation, bool)
	Save(item *GlobalClickReserveReservation)
	Remove(code string) bool
	List() []*GlobalClickReserveReservation
}

// MemoryGlobalClickReserveReservationStore keeps records in memory, in the order they were first saved.
type MemoryGlobalClickReserveReservationStore struct {
	Items map[string]*GlobalClickReserveReservation
	Order []string
}

var _ GlobalClickReserveReservationStore = (*MemoryGlobalClickReserveReservationStore)(nil)

func (m *MemoryGlobalClickReserveReservationStore) Find(code string) (*GlobalClickReserveReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalClickReserveReservationStore) Save(item *GlobalClickReserveReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalClickReserveReservationStore) Remove(code string) bool {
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

func (m *MemoryGlobalClickReserveReservationStore) List() []*GlobalClickReserveReservation {
	out := []*GlobalClickReserveReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalClickReserveReservationStore() GlobalClickReserveReservationStore {
	return &MemoryGlobalClickReserveReservationStore{
		Items: map[string]*GlobalClickReserveReservation{},
		Order: []string{},
	}
}

// CachedGlobalClickReserveReservationStore serves reads from a short-lived cache in front of another store.
type CachedGlobalClickReserveReservationStore struct {
	Inner  GlobalClickReserveReservationStore
	Cache  *cache.TTLCache[*GlobalClickReserveReservation]
	Hits   int
	Misses int
}

var _ GlobalClickReserveReservationStore = (*CachedGlobalClickReserveReservationStore)(nil)

func (c *CachedGlobalClickReserveReservationStore) Find(code string) (*GlobalClickReserveReservation, bool) {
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

func (c *CachedGlobalClickReserveReservationStore) Save(item *GlobalClickReserveReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalClickReserveReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalClickReserveReservationStore) List() []*GlobalClickReserveReservation {
	return c.Inner.List()
}

func NewCachedGlobalClickReserveReservationStore(inner GlobalClickReserveReservationStore, ttl int, clockValue clock.Clock) GlobalClickReserveReservationStore {
	return &CachedGlobalClickReserveReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalClickReserveReservation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalClickReserveReservationQuery selects global click reserve reservations. Empty fields match all.
type GlobalClickReserveReservationQuery struct {
	Locale    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (g *GlobalClickReserveReservationQuery) Matches(item *GlobalClickReserveReservation) bool {
	if g.Locale != "" && text.Normalize(item.Locale) != text.Normalize(g.Locale) {
		return false
	}
	if item.Weight < g.MinWeight {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalClickReserveReservationQuery) Apply(items []*GlobalClickReserveReservation) []*GlobalClickReserveReservation {
	matched := collections.Filter(items, func(candidate *GlobalClickReserveReservation) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalClickReserveReservations(store GlobalClickReserveReservationStore, query *GlobalClickReserveReservationQuery) []*GlobalClickReserveReservation {
	return query.Apply(store.List())
}

// GlobalClickReserveReservationAdjuster is one step of the global click reserve reservation calculation.
type GlobalClickReserveReservationAdjuster interface {
	Describe() string
	Adjust(item *GlobalClickReserveReservation, value float64) float64
}

type PercentGlobalClickReserveReservationAdjuster struct {
	Percent float64
}

var _ GlobalClickReserveReservationAdjuster = (*PercentGlobalClickReserveReservationAdjuster)(nil)

func (p *PercentGlobalClickReserveReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalClickReserveReservationAdjuster) Adjust(item *GlobalClickReserveReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedGlobalClickReserveReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalClickReserveReservationAdjuster = (*FlaggedGlobalClickReserveReservationAdjuster)(nil)

func (f *FlaggedGlobalClickReserveReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalClickReserveReservationAdjuster) Adjust(item *GlobalClickReserveReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumGlobalClickReserveReservationAdjuster struct {
	Minimum float64
}

var _ GlobalClickReserveReservationAdjuster = (*MinimumGlobalClickReserveReservationAdjuster)(nil)

func (m *MinimumGlobalClickReserveReservationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalClickReserveReservationAdjuster) Adjust(item *GlobalClickReserveReservation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingGlobalClickReserveReservationAdjuster struct {
	Step float64
}

var _ GlobalClickReserveReservationAdjuster = (*RoundingGlobalClickReserveReservationAdjuster)(nil)

func (r *RoundingGlobalClickReserveReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalClickReserveReservationAdjuster) Adjust(item *GlobalClickReserveReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type GlobalClickReserveReservationWeightOffsetAdjuster struct {
	Weight float64
}

var _ GlobalClickReserveReservationAdjuster = (*GlobalClickReserveReservationWeightOffsetAdjuster)(nil)

func (g *GlobalClickReserveReservationWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", g.Weight)
}

func (g *GlobalClickReserveReservationWeightOffsetAdjuster) Adjust(item *GlobalClickReserveReservation, value float64) float64 {
	return value + item.Weight*g.Weight
}

// GlobalClickReserveReservationEngine runs the global click reserve reservation steps in order and keeps a
// trace of each.
type GlobalClickReserveReservationEngine struct {
	Steps   []GlobalClickReserveReservationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalClickReserveReservationEngine) Evaluate(item *GlobalClickReserveReservation) float64 {
	current := item.MeasuredValue()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalClickReserveReservationEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalClickReserveReservationEngine) EvaluateAll(items []*GlobalClickReserveReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalClickReserveReservationEngine(flagsValue *flags.Registry) *GlobalClickReserveReservationEngine {
	return &GlobalClickReserveReservationEngine{
		Steps: []GlobalClickReserveReservationAdjuster{
			&PercentGlobalClickReserveReservationAdjuster{Percent: 15.3},
			&FlaggedGlobalClickReserveReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "global-click-reserve-reservation-batched",
				Percent: -9.6,
			},
			&MinimumGlobalClickReserveReservationAdjuster{Minimum: 27.2},
			&RoundingGlobalClickReserveReservationAdjuster{Step: 5.0},
			&GlobalClickReserveReservationWeightOffsetAdjuster{Weight: 0.24},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 5780.6,
	}
}

// GlobalClickReserveReservationReport totals of global click reserve reservations by locale.
type GlobalClickReserveReservationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalClickReserveReservationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalClickReserveReservationReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalClickReserveReservationReport(title string, items []*GlobalClickReserveReservation, clockValue clock.Clock) *GlobalClickReserveReservationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &GlobalClickReserveReservationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalClickReserveReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeGlobalClickReserveReservation runs the default retry policy against a probe that succeeds late.
func ProbeGlobalClickReserveReservation() int {
	policy := retry.DefaultPolicy("global-click-reserve-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalClickReserveReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func GlobalClickReserveReservationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
