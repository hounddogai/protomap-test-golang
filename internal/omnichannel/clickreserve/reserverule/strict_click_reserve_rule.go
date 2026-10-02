// Package reserverule holds the strict click reserve rule records of omnichannel's click reserve work, and
// the rules, stores, and calculations around them.
package reserverule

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

// StrictClickReserveRuleStatus where a strict click reserve rule is in its life cycle.
type StrictClickReserveRuleStatus string

const (
	StrictClickReserveRuleStatusProposed  StrictClickReserveRuleStatus = "proposed"
	StrictClickReserveRuleStatusApproved  StrictClickReserveRuleStatus = "approved"
	StrictClickReserveRuleStatusRejected  StrictClickReserveRuleStatus = "rejected"
	StrictClickReserveRuleStatusWithdrawn StrictClickReserveRuleStatus = "withdrawn"
)

// StrictClickReserveRule is one strict click reserve rule, with what the planners need to act on it.
type StrictClickReserveRule struct {
	Code       string
	Title      string
	Weight     float64
	Tags       []string
	Reviewer   string
	Category   string
	Summary    string
	FloorValue float64
	ShelfCode  string
	Name       string
	Status     StrictClickReserveRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictClickReserveRule) IsTerminal() bool {
	switch s.Status {
	case StrictClickReserveRuleStatusWithdrawn:
		return true
	}
	return false
}

func (s *StrictClickReserveRule) CanMoveTo(next StrictClickReserveRuleStatus) bool {
	switch s.Status {
	case StrictClickReserveRuleStatusProposed:
		return next == StrictClickReserveRuleStatusRejected
	case StrictClickReserveRuleStatusApproved:
		return next == StrictClickReserveRuleStatusRejected || next == StrictClickReserveRuleStatusWithdrawn
	case StrictClickReserveRuleStatusRejected:
		return next == StrictClickReserveRuleStatusWithdrawn
	}
	return false
}

func (s *StrictClickReserveRule) MoveTo(next StrictClickReserveRuleStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict click reserve rule %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictClickReserveRule) Label() string {
	return fmt.Sprintf("%v %v", "strict click reserve rule", s.Code)
}

func (s *StrictClickReserveRule) HasTag(tag string) bool {
	for _, candidate := range s.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (s *StrictClickReserveRule) AdjustedVolume() float64 {
	return math.Round(s.Weight*s.FloorValue*100) / 100
}

func (s *StrictClickReserveRule) Copy() *StrictClickReserveRule {
	return &StrictClickReserveRule{
		Code:       s.Code,
		Title:      s.Title,
		Weight:     s.Weight,
		Tags:       s.Tags,
		Reviewer:   s.Reviewer,
		Category:   s.Category,
		Summary:    s.Summary,
		FloorValue: s.FloorValue,
		ShelfCode:  s.ShelfCode,
		Name:       s.Name,
		Status:     s.Status,
	}
}

func (s *StrictClickReserveRule) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewStrictClickReserveRule starts a strict click reserve rule in status proposed.
func NewStrictClickReserveRule(code string, title string) *StrictClickReserveRule {
	return &StrictClickReserveRule{
		Code:       code,
		Title:      title,
		Weight:     0.0,
		Tags:       []string{},
		Reviewer:   "",
		Category:   "",
		Summary:    "",
		FloorValue: 0.0,
		ShelfCode:  "",
		Name:       "",
		Status:     StrictClickReserveRuleStatusProposed,
	}
}

// StrictClickReserveRuleStore keeps strict click reserve rules by code.
type StrictClickReserveRuleStore interface {
	Find(code string) (*StrictClickReserveRule, bool)
	Save(item *StrictClickReserveRule)
	Remove(code string) bool
	List() []*StrictClickReserveRule
}

// MemoryStrictClickReserveRuleStore keeps records in memory, in the order they were first saved.
type MemoryStrictClickReserveRuleStore struct {
	Items map[string]*StrictClickReserveRule
	Order []string
}

var _ StrictClickReserveRuleStore = (*MemoryStrictClickReserveRuleStore)(nil)

func (m *MemoryStrictClickReserveRuleStore) Find(code string) (*StrictClickReserveRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictClickReserveRuleStore) Save(item *StrictClickReserveRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictClickReserveRuleStore) Remove(code string) bool {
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

func (m *MemoryStrictClickReserveRuleStore) List() []*StrictClickReserveRule {
	out := []*StrictClickReserveRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictClickReserveRuleStore() StrictClickReserveRuleStore {
	return &MemoryStrictClickReserveRuleStore{Items: map[string]*StrictClickReserveRule{}, Order: []string{}}
}

// CachedStrictClickReserveRuleStore serves reads from a short-lived cache in front of another store.
type CachedStrictClickReserveRuleStore struct {
	Inner  StrictClickReserveRuleStore
	Cache  *cache.TTLCache[*StrictClickReserveRule]
	Hits   int
	Misses int
}

var _ StrictClickReserveRuleStore = (*CachedStrictClickReserveRuleStore)(nil)

func (c *CachedStrictClickReserveRuleStore) Find(code string) (*StrictClickReserveRule, bool) {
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

func (c *CachedStrictClickReserveRuleStore) Save(item *StrictClickReserveRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictClickReserveRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictClickReserveRuleStore) List() []*StrictClickReserveRule {
	return c.Inner.List()
}

func NewCachedStrictClickReserveRuleStore(inner StrictClickReserveRuleStore, ttl int, clockValue clock.Clock) StrictClickReserveRuleStore {
	return &CachedStrictClickReserveRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictClickReserveRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictClickReserveRuleQuery selects strict click reserve rules. Empty fields match all.
type StrictClickReserveRuleQuery struct {
	Category  string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *StrictClickReserveRuleQuery) Matches(item *StrictClickReserveRule) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictClickReserveRuleQuery) Apply(items []*StrictClickReserveRule) []*StrictClickReserveRule {
	matched := collections.Filter(items, func(candidate *StrictClickReserveRule) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictClickReserveRules(store StrictClickReserveRuleStore, query *StrictClickReserveRuleQuery) []*StrictClickReserveRule {
	return query.Apply(store.List())
}

// StrictClickReserveRuleFactor is one step of the strict click reserve rule calculation.
type StrictClickReserveRuleFactor interface {
	Describe() string
	Adjust(item *StrictClickReserveRule, value float64) float64
}

type RoundingStrictClickReserveRuleAdjuster struct {
	Step float64
}

var _ StrictClickReserveRuleFactor = (*RoundingStrictClickReserveRuleAdjuster)(nil)

func (r *RoundingStrictClickReserveRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictClickReserveRuleAdjuster) Adjust(item *StrictClickReserveRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedStrictClickReserveRuleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictClickReserveRuleFactor = (*FlaggedStrictClickReserveRuleAdjuster)(nil)

func (f *FlaggedStrictClickReserveRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictClickReserveRuleAdjuster) Adjust(item *StrictClickReserveRule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CategoryStrictClickReserveRuleAdjuster struct {
	Factors map[string]float64
}

var _ StrictClickReserveRuleFactor = (*CategoryStrictClickReserveRuleAdjuster)(nil)

func (c *CategoryStrictClickReserveRuleAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryStrictClickReserveRuleAdjuster) Adjust(item *StrictClickReserveRule, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type StrictClickReserveRuleWeightOffsetAdjuster struct {
	Weight float64
}

var _ StrictClickReserveRuleFactor = (*StrictClickReserveRuleWeightOffsetAdjuster)(nil)

func (s *StrictClickReserveRuleWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", s.Weight)
}

func (s *StrictClickReserveRuleWeightOffsetAdjuster) Adjust(item *StrictClickReserveRule, value float64) float64 {
	return value + item.Weight*s.Weight
}

// StrictClickReserveRuleEngine runs the strict click reserve rule steps in order and keeps a trace of each.
type StrictClickReserveRuleEngine struct {
	Steps   []StrictClickReserveRuleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictClickReserveRuleEngine) Compute(item *StrictClickReserveRule) float64 {
	current := item.AdjustedVolume()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictClickReserveRuleEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictClickReserveRuleEngine) EvaluateAll(items []*StrictClickReserveRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictClickReserveRuleEngine(flagsValue *flags.Registry) *StrictClickReserveRuleEngine {
	return &StrictClickReserveRuleEngine{
		Steps: []StrictClickReserveRuleFactor{
			&RoundingStrictClickReserveRuleAdjuster{Step: 5.0},
			&FlaggedStrictClickReserveRuleAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-click-reserve-rule-batched",
				Percent: -5.8,
			},
			&CategoryStrictClickReserveRuleAdjuster{Factors: map[string]float64{"online": 0.86, "east": 0.86}},
			&StrictClickReserveRuleWeightOffsetAdjuster{Weight: 0.16},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 33752.8,
	}
}

// StrictClickReserveRuleReport totals of strict click reserve rules by category.
type StrictClickReserveRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictClickReserveRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictClickReserveRuleReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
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

func BuildStrictClickReserveRuleReport(title string, items []*StrictClickReserveRule, clockValue clock.Clock) *StrictClickReserveRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &StrictClickReserveRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func StrictClickReserveRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.1
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeStrictClickReserveRule runs the default retry policy against a probe that succeeds late.
func ProbeStrictClickReserveRule() int {
	policy := retry.DefaultPolicy("strict-click-reserve-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func StrictClickReserveRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
