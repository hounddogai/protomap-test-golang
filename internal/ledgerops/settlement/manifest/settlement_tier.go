package manifest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementTierStatus where a settlement tier is in its life cycle.
type SettlementTierStatus string

const (
	SettlementTierStatusRequested SettlementTierStatus = "requested"
	SettlementTierStatusGranted   SettlementTierStatus = "granted"
	SettlementTierStatusRevoked   SettlementTierStatus = "revoked"
	SettlementTierStatusExpired   SettlementTierStatus = "expired"
)

// SettlementTier is one settlement tier, with what the planners need to act on it.
type SettlementTier struct {
	Code        string
	Name        string
	ExternalRef string
	UpdatedAt   int
	EndsAt      int
	Status      SettlementTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementTier) IsTerminal() bool {
	switch s.Status {
	case SettlementTierStatusExpired:
		return true
	}
	return false
}

func (s *SettlementTier) CanMoveTo(next SettlementTierStatus) bool {
	switch s.Status {
	case SettlementTierStatusRequested:
		return next == SettlementTierStatusGranted
	case SettlementTierStatusGranted:
		return next == SettlementTierStatusExpired
	case SettlementTierStatusRevoked:
		return next == SettlementTierStatusExpired
	}
	return false
}

func (s *SettlementTier) MoveTo(next SettlementTierStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement tier %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementTier) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *SettlementTier) NetLoad() float64 {
	return math.Round((float64(s.EndsAt)-float64(s.UpdatedAt))*100) / 100
}

func (s *SettlementTier) Copy() *SettlementTier {
	return &SettlementTier{
		Code:        s.Code,
		Name:        s.Name,
		ExternalRef: s.ExternalRef,
		UpdatedAt:   s.UpdatedAt,
		EndsAt:      s.EndsAt,
		Status:      s.Status,
	}
}

func (s *SettlementTier) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSettlementTier starts a settlement tier in status requested.
func NewSettlementTier(code string, name string) *SettlementTier {
	return &SettlementTier{
		Code:        code,
		Name:        name,
		ExternalRef: "",
		UpdatedAt:   0,
		EndsAt:      0,
		Status:      SettlementTierStatusRequested,
	}
}

// SettlementTierStore keeps settlement tiers by code.
type SettlementTierStore interface {
	Find(code string) (*SettlementTier, bool)
	Save(item *SettlementTier)
	Remove(code string) bool
	List() []*SettlementTier
}

// MemorySettlementTierStore keeps records in memory, in the order they were first saved.
type MemorySettlementTierStore struct {
	Items map[string]*SettlementTier
	Order []string
}

var _ SettlementTierStore = (*MemorySettlementTierStore)(nil)

func (m *MemorySettlementTierStore) Find(code string) (*SettlementTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementTierStore) Save(item *SettlementTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementTierStore) Remove(code string) bool {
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

func (m *MemorySettlementTierStore) List() []*SettlementTier {
	out := []*SettlementTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementTierStore() SettlementTierStore {
	return &MemorySettlementTierStore{Items: map[string]*SettlementTier{}, Order: []string{}}
}

// CachedSettlementTierStore serves reads from a short-lived cache in front of another store.
type CachedSettlementTierStore struct {
	Inner  SettlementTierStore
	Cache  *cache.TTLCache[*SettlementTier]
	Hits   int
	Misses int
}

var _ SettlementTierStore = (*CachedSettlementTierStore)(nil)

func (c *CachedSettlementTierStore) Find(code string) (*SettlementTier, bool) {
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

func (c *CachedSettlementTierStore) Save(item *SettlementTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementTierStore) List() []*SettlementTier {
	return c.Inner.List()
}

func NewCachedSettlementTierStore(inner SettlementTierStore, ttl int, clockValue clock.Clock) SettlementTierStore {
	return &CachedSettlementTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementTier](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementTierQuery selects settlement tiers. Empty fields match all.
type SettlementTierQuery struct {
	Name      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (s *SettlementTierQuery) Matches(item *SettlementTier) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.EndsAt < s.MinEndsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementTierQuery) Apply(items []*SettlementTier) []*SettlementTier {
	matched := collections.Filter(items, func(candidate *SettlementTier) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementTiers(store SettlementTierStore, query *SettlementTierQuery) []*SettlementTier {
	return query.Apply(store.List())
}

// SettlementTierStep is one step of the settlement tier calculation.
type SettlementTierStep interface {
	Describe() string
	Adjust(item *SettlementTier, value float64) float64
}

type CapSettlementTierAdjuster struct {
	Cap float64
}

var _ SettlementTierStep = (*CapSettlementTierAdjuster)(nil)

func (c *CapSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSettlementTierAdjuster) Adjust(item *SettlementTier, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedSettlementTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementTierStep = (*FlaggedSettlementTierAdjuster)(nil)

func (f *FlaggedSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementTierAdjuster) Adjust(item *SettlementTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumSettlementTierAdjuster struct {
	Minimum float64
}

var _ SettlementTierStep = (*MinimumSettlementTierAdjuster)(nil)

func (m *MinimumSettlementTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSettlementTierAdjuster) Adjust(item *SettlementTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// SettlementTierEngine runs the settlement tier steps in order and keeps a trace of each.
type SettlementTierEngine struct {
	Steps   []SettlementTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementTierEngine) Price(item *SettlementTier) float64 {
	current := item.NetLoad()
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

func (s *SettlementTierEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementTierEngine) EvaluateAll(items []*SettlementTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSettlementTierEngine(flagsValue *flags.Registry) *SettlementTierEngine {
	return &SettlementTierEngine{
		Steps: []SettlementTierStep{
			&CapSettlementTierAdjuster{Cap: 47532.0},
			&FlaggedSettlementTierAdjuster{Flags: flagsValue, Flag: "settlement-tier-default", Percent: 1.9},
			&MinimumSettlementTierAdjuster{Minimum: 10.2},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 29039.8,
	}
}

// SettlementTierBudgetFit counts how many amounts fit in a budget of 57513.0, in order.
func SettlementTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57513.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeSettlementTier runs the default retry policy against a probe that succeeds late.
func ProbeSettlementTier() int {
	policy := retry.DefaultPolicy("settlement-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SettlementTierBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeSettlementTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
