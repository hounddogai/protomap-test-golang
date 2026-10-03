package plan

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

// StrictReconciliationSlotStatus where a strict reconciliation slot is in its life cycle.
type StrictReconciliationSlotStatus string

const (
	StrictReconciliationSlotStatusCreated   StrictReconciliationSlotStatus = "created"
	StrictReconciliationSlotStatusValidated StrictReconciliationSlotStatus = "validated"
	StrictReconciliationSlotStatusPublished StrictReconciliationSlotStatus = "published"
	StrictReconciliationSlotStatusRetired   StrictReconciliationSlotStatus = "retired"
)

// StrictReconciliationSlot is the record of a strict reconciliation slot and its current status.
type StrictReconciliationSlot struct {
	Code         string
	Name         string
	Attributes   map[string]string
	Visible      bool
	Active       bool
	Checksum     string
	ReorderPoint int
	Rate         float64
	PromoCode    string
	Brand        string
	Sequence     int
	Status       StrictReconciliationSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictReconciliationSlot) IsTerminal() bool {
	switch s.Status {
	case StrictReconciliationSlotStatusRetired:
		return true
	}
	return false
}

func (s *StrictReconciliationSlot) CanMoveTo(next StrictReconciliationSlotStatus) bool {
	switch s.Status {
	case StrictReconciliationSlotStatusCreated:
		return next == StrictReconciliationSlotStatusValidated || next == StrictReconciliationSlotStatusPublished
	case StrictReconciliationSlotStatusValidated:
		switch next {
		case StrictReconciliationSlotStatusPublished, StrictReconciliationSlotStatusRetired:
			return true
		}
		return false
	case StrictReconciliationSlotStatusPublished:
		switch next {
		case StrictReconciliationSlotStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *StrictReconciliationSlot) MoveTo(next StrictReconciliationSlotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict reconciliation slot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictReconciliationSlot) Label() string {
	return fmt.Sprintf("%v %v", "strict reconciliation slot", s.Code)
}

func (s *StrictReconciliationSlot) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *StrictReconciliationSlot) EffectiveLoad() float64 {
	return math.Round((float64(s.ReorderPoint)-float64(s.Sequence))*100) / 100
}

func (s *StrictReconciliationSlot) Copy() *StrictReconciliationSlot {
	return &StrictReconciliationSlot{
		Code:         s.Code,
		Name:         s.Name,
		Attributes:   s.Attributes,
		Visible:      s.Visible,
		Active:       s.Active,
		Checksum:     s.Checksum,
		ReorderPoint: s.ReorderPoint,
		Rate:         s.Rate,
		PromoCode:    s.PromoCode,
		Brand:        s.Brand,
		Sequence:     s.Sequence,
		Status:       s.Status,
	}
}

func (s *StrictReconciliationSlot) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewStrictReconciliationSlot starts a strict reconciliation slot in status created.
func NewStrictReconciliationSlot(code string, name string) *StrictReconciliationSlot {
	return &StrictReconciliationSlot{
		Code:         code,
		Name:         name,
		Attributes:   map[string]string{},
		Visible:      false,
		Active:       false,
		Checksum:     "",
		ReorderPoint: 0,
		Rate:         0.0,
		PromoCode:    "",
		Brand:        "",
		Sequence:     0,
		Status:       StrictReconciliationSlotStatusCreated,
	}
}

// StrictReconciliationSlotStore keeps strict reconciliation slots by code.
type StrictReconciliationSlotStore interface {
	Find(code string) (*StrictReconciliationSlot, bool)
	Save(item *StrictReconciliationSlot)
	Remove(code string) bool
	List() []*StrictReconciliationSlot
}

// MemoryStrictReconciliationSlotStore keeps records in memory, in the order they were first saved.
type MemoryStrictReconciliationSlotStore struct {
	Items map[string]*StrictReconciliationSlot
	Order []string
}

var _ StrictReconciliationSlotStore = (*MemoryStrictReconciliationSlotStore)(nil)

func (m *MemoryStrictReconciliationSlotStore) Find(code string) (*StrictReconciliationSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictReconciliationSlotStore) Save(item *StrictReconciliationSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictReconciliationSlotStore) Remove(code string) bool {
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

func (m *MemoryStrictReconciliationSlotStore) List() []*StrictReconciliationSlot {
	out := []*StrictReconciliationSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictReconciliationSlotStore() StrictReconciliationSlotStore {
	return &MemoryStrictReconciliationSlotStore{
		Items: map[string]*StrictReconciliationSlot{},
		Order: []string{},
	}
}

// CachedStrictReconciliationSlotStore serves reads from a short-lived cache in front of another store.
type CachedStrictReconciliationSlotStore struct {
	Inner  StrictReconciliationSlotStore
	Cache  *cache.TTLCache[*StrictReconciliationSlot]
	Hits   int
	Misses int
}

var _ StrictReconciliationSlotStore = (*CachedStrictReconciliationSlotStore)(nil)

func (c *CachedStrictReconciliationSlotStore) Find(code string) (*StrictReconciliationSlot, bool) {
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

func (c *CachedStrictReconciliationSlotStore) Save(item *StrictReconciliationSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictReconciliationSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictReconciliationSlotStore) List() []*StrictReconciliationSlot {
	return c.Inner.List()
}

func NewCachedStrictReconciliationSlotStore(inner StrictReconciliationSlotStore, ttl int, clockValue clock.Clock) StrictReconciliationSlotStore {
	return &CachedStrictReconciliationSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictReconciliationSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictReconciliationSlotQuery selects strict reconciliation slots. Empty fields match all.
type StrictReconciliationSlotQuery struct {
	Name            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *StrictReconciliationSlotQuery) Matches(item *StrictReconciliationSlot) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictReconciliationSlotQuery) Apply(items []*StrictReconciliationSlot) []*StrictReconciliationSlot {
	matched := collections.Filter(items, func(candidate *StrictReconciliationSlot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictReconciliationSlots(store StrictReconciliationSlotStore, query *StrictReconciliationSlotQuery) []*StrictReconciliationSlot {
	return query.Apply(store.List())
}

// StrictReconciliationSlotStep is one step of the strict reconciliation slot calculation.
type StrictReconciliationSlotStep interface {
	Describe() string
	Adjust(item *StrictReconciliationSlot, value float64) float64
}

type PercentStrictReconciliationSlotAdjuster struct {
	Percent float64
}

var _ StrictReconciliationSlotStep = (*PercentStrictReconciliationSlotAdjuster)(nil)

func (p *PercentStrictReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictReconciliationSlotAdjuster) Adjust(item *StrictReconciliationSlot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingStrictReconciliationSlotAdjuster struct {
	Step float64
}

var _ StrictReconciliationSlotStep = (*RoundingStrictReconciliationSlotAdjuster)(nil)

func (r *RoundingStrictReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictReconciliationSlotAdjuster) Adjust(item *StrictReconciliationSlot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumStrictReconciliationSlotAdjuster struct {
	Minimum float64
}

var _ StrictReconciliationSlotStep = (*MinimumStrictReconciliationSlotAdjuster)(nil)

func (m *MinimumStrictReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictReconciliationSlotAdjuster) Adjust(item *StrictReconciliationSlot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapStrictReconciliationSlotAdjuster struct {
	Cap float64
}

var _ StrictReconciliationSlotStep = (*CapStrictReconciliationSlotAdjuster)(nil)

func (c *CapStrictReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictReconciliationSlotAdjuster) Adjust(item *StrictReconciliationSlot, value float64) float64 {
	return min(value, c.Cap)
}

type NameStrictReconciliationSlotAdjuster struct {
	Factors map[string]float64
}

var _ StrictReconciliationSlotStep = (*NameStrictReconciliationSlotAdjuster)(nil)

func (n *NameStrictReconciliationSlotAdjuster) Describe() string {
	return "by name"
}

func (n *NameStrictReconciliationSlotAdjuster) Adjust(item *StrictReconciliationSlot, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStrictReconciliationSlotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictReconciliationSlotStep = (*FlaggedStrictReconciliationSlotAdjuster)(nil)

func (f *FlaggedStrictReconciliationSlotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictReconciliationSlotAdjuster) Adjust(item *StrictReconciliationSlot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// StrictReconciliationSlotEngine runs the strict reconciliation slot steps in order and keeps a trace of
// each.
type StrictReconciliationSlotEngine struct {
	Steps   []StrictReconciliationSlotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictReconciliationSlotEngine) Price(item *StrictReconciliationSlot) float64 {
	current := item.EffectiveLoad()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *StrictReconciliationSlotEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictReconciliationSlotEngine) EvaluateAll(items []*StrictReconciliationSlot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStrictReconciliationSlotEngine(flagsValue *flags.Registry) *StrictReconciliationSlotEngine {
	return &StrictReconciliationSlotEngine{
		Steps: []StrictReconciliationSlotStep{
			&PercentStrictReconciliationSlotAdjuster{Percent: 3.9},
			&RoundingStrictReconciliationSlotAdjuster{Step: 5.0},
			&MinimumStrictReconciliationSlotAdjuster{Minimum: 11.3},
			&CapStrictReconciliationSlotAdjuster{Cap: 23312.0},
			&NameStrictReconciliationSlotAdjuster{
				Factors: map[string]float64{"south": 1.07, "east": 1.11, "central": 1.18},
			},
			&FlaggedStrictReconciliationSlotAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-reconciliation-slot-batched",
				Percent: -3.1,
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 92166.1,
	}
}

// StrictReconciliationSlotReport totals of strict reconciliation slots by name.
type StrictReconciliationSlotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictReconciliationSlotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictReconciliationSlotReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildStrictReconciliationSlotReport(title string, items []*StrictReconciliationSlot, clockValue clock.Clock) *StrictReconciliationSlotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveLoad()
		counts[key] += 1
	}
	return &StrictReconciliationSlotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeStrictReconciliationSlot runs the default retry policy against a probe that succeeds late.
func ProbeStrictReconciliationSlot() int {
	policy := retry.DefaultPolicy("strict-reconciliation-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StrictReconciliationSlotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.76
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func StrictReconciliationSlotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// StrictReconciliationSlotBudgetFit counts how many amounts fit in a budget of 40206.0, in order.
func StrictReconciliationSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40206.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
