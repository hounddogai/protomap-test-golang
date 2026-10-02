package proposal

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

// RebateSegmentStatus where a rebate segment is in its life cycle.
type RebateSegmentStatus string

const (
	RebateSegmentStatusRequested RebateSegmentStatus = "requested"
	RebateSegmentStatusGranted   RebateSegmentStatus = "granted"
	RebateSegmentStatusRevoked   RebateSegmentStatus = "revoked"
	RebateSegmentStatusExpired   RebateSegmentStatus = "expired"
)

// RebateSegment is one rebate segment, with what the planners need to act on it.
type RebateSegment struct {
	Code        string
	Title       string
	Capacity    int
	Currency    string
	Minimum     float64
	Description string
	Quantity    int
	Status      RebateSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateSegment) IsTerminal() bool {
	switch r.Status {
	case RebateSegmentStatusExpired:
		return true
	}
	return false
}

func (r *RebateSegment) CanMoveTo(next RebateSegmentStatus) bool {
	switch r.Status {
	case RebateSegmentStatusRequested:
		switch next {
		case RebateSegmentStatusRevoked, RebateSegmentStatusExpired:
			return true
		}
		return false
	case RebateSegmentStatusGranted:
		return next == RebateSegmentStatusRevoked || next == RebateSegmentStatusExpired
	case RebateSegmentStatusRevoked:
		switch next {
		case RebateSegmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RebateSegment) MoveTo(next RebateSegmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate segment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateSegment) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Title)
}

func (r *RebateSegment) ProjectedValue() float64 {
	return math.Round((float64(r.Quantity)-r.Minimum)*100) / 100
}

func (r *RebateSegment) Copy() *RebateSegment {
	return &RebateSegment{
		Code:        r.Code,
		Title:       r.Title,
		Capacity:    r.Capacity,
		Currency:    r.Currency,
		Minimum:     r.Minimum,
		Description: r.Description,
		Quantity:    r.Quantity,
		Status:      r.Status,
	}
}

func (r *RebateSegment) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRebateSegment starts a rebate segment in status requested.
func NewRebateSegment(code string, title string) *RebateSegment {
	return &RebateSegment{
		Code:        code,
		Title:       title,
		Capacity:    0,
		Currency:    "",
		Minimum:     0.0,
		Description: "",
		Quantity:    0,
		Status:      RebateSegmentStatusRequested,
	}
}

// RebateSegmentStore keeps rebate segments by code.
type RebateSegmentStore interface {
	Find(code string) (*RebateSegment, bool)
	Save(item *RebateSegment)
	Remove(code string) bool
	List() []*RebateSegment
}

// MemoryRebateSegmentStore keeps records in memory, in the order they were first saved.
type MemoryRebateSegmentStore struct {
	Items map[string]*RebateSegment
	Order []string
}

var _ RebateSegmentStore = (*MemoryRebateSegmentStore)(nil)

func (m *MemoryRebateSegmentStore) Find(code string) (*RebateSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateSegmentStore) Save(item *RebateSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateSegmentStore) Remove(code string) bool {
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

func (m *MemoryRebateSegmentStore) List() []*RebateSegment {
	out := []*RebateSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateSegmentStore() RebateSegmentStore {
	return &MemoryRebateSegmentStore{Items: map[string]*RebateSegment{}, Order: []string{}}
}

// CachedRebateSegmentStore serves reads from a short-lived cache in front of another store.
type CachedRebateSegmentStore struct {
	Inner  RebateSegmentStore
	Cache  *cache.TTLCache[*RebateSegment]
	Hits   int
	Misses int
}

var _ RebateSegmentStore = (*CachedRebateSegmentStore)(nil)

func (c *CachedRebateSegmentStore) Find(code string) (*RebateSegment, bool) {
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

func (c *CachedRebateSegmentStore) Save(item *RebateSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateSegmentStore) List() []*RebateSegment {
	return c.Inner.List()
}

func NewCachedRebateSegmentStore(inner RebateSegmentStore, ttl int, clockValue clock.Clock) RebateSegmentStore {
	return &CachedRebateSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateSegmentQuery selects rebate segments. Empty fields match all.
type RebateSegmentQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (r *RebateSegmentQuery) Matches(item *RebateSegment) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.Minimum < r.MinMinimum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateSegmentQuery) Apply(items []*RebateSegment) []*RebateSegment {
	matched := collections.Filter(items, func(candidate *RebateSegment) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateSegments(store RebateSegmentStore, query *RebateSegmentQuery) []*RebateSegment {
	return query.Apply(store.List())
}

// RebateSegmentModifier is one step of the rebate segment calculation.
type RebateSegmentModifier interface {
	Describe() string
	Adjust(item *RebateSegment, value float64) float64
}

type TitleRebateSegmentAdjuster struct {
	Factors map[string]float64
}

var _ RebateSegmentModifier = (*TitleRebateSegmentAdjuster)(nil)

func (trsa *TitleRebateSegmentAdjuster) Describe() string {
	return "by title"
}

func (trsa *TitleRebateSegmentAdjuster) Adjust(item *RebateSegment, value float64) float64 {
	factor, ok := trsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRebateSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateSegmentModifier = (*TieredRebateSegmentAdjuster)(nil)

func (trsa *TieredRebateSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trsa.Bounds))
}

func (trsa *TieredRebateSegmentAdjuster) Adjust(item *RebateSegment, value float64) float64 {
	for index := range len(trsa.Bounds) {
		if value <= trsa.Bounds[index] && index < len(trsa.Rates) {
			return value * trsa.Rates[index]
		}
	}
	return value
}

type CapRebateSegmentAdjuster struct {
	Cap float64
}

var _ RebateSegmentModifier = (*CapRebateSegmentAdjuster)(nil)

func (c *CapRebateSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRebateSegmentAdjuster) Adjust(item *RebateSegment, value float64) float64 {
	return min(value, c.Cap)
}

type RebateSegmentMinimumOffsetAdjuster struct {
	Weight float64
}

var _ RebateSegmentModifier = (*RebateSegmentMinimumOffsetAdjuster)(nil)

func (r *RebateSegmentMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", r.Weight)
}

func (r *RebateSegmentMinimumOffsetAdjuster) Adjust(item *RebateSegment, value float64) float64 {
	return value + item.Minimum*r.Weight
}

type PercentRebateSegmentAdjuster struct {
	Percent float64
}

var _ RebateSegmentModifier = (*PercentRebateSegmentAdjuster)(nil)

func (p *PercentRebateSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateSegmentAdjuster) Adjust(item *RebateSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingRebateSegmentAdjuster struct {
	Step float64
}

var _ RebateSegmentModifier = (*RoundingRebateSegmentAdjuster)(nil)

func (r *RoundingRebateSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateSegmentAdjuster) Adjust(item *RebateSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RebateSegmentEngine runs the rebate segment steps in order and keeps a trace of each.
type RebateSegmentEngine struct {
	Steps   []RebateSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateSegmentEngine) Compute(item *RebateSegment) float64 {
	current := item.ProjectedValue()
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

func (r *RebateSegmentEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateSegmentEngine) EvaluateAll(items []*RebateSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRebateSegmentEngine() *RebateSegmentEngine {
	return &RebateSegmentEngine{
		Steps: []RebateSegmentModifier{
			&TitleRebateSegmentAdjuster{
				Factors: map[string]float64{"central": 0.72, "north": 1.12, "east": 1.11},
			},
			&TieredRebateSegmentAdjuster{Bounds: []float64{1254.0, 3530.0}, Rates: []float64{0.96, 1.17}},
			&CapRebateSegmentAdjuster{Cap: 16526.0},
			&RebateSegmentMinimumOffsetAdjuster{Weight: 1.85},
			&PercentRebateSegmentAdjuster{Percent: 2.6},
			&RoundingRebateSegmentAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 72021.1,
	}
}

// RebateSegmentReport totals of rebate segments by title.
type RebateSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateSegmentReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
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

func BuildRebateSegmentReport(title string, items []*RebateSegment, clockValue clock.Clock) *RebateSegmentReport {
	groups := collections.GroupBy(items, func(entry *RebateSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateSegment) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateSegmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func RebateSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeRebateSegmentCode puts a rebate segment code in its canonical RS- form.
func NormalizeRebateSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RS-") {
		return clean
	}
	return fmt.Sprintf("RS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeRebateSegment runs the default retry policy against a probe that succeeds late.
func ProbeRebateSegment() int {
	policy := retry.DefaultPolicy("rebate-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
