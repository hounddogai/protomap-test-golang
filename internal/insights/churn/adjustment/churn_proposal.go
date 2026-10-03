package adjustment

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnProposalStatus where a churn proposal is in its life cycle.
type ChurnProposalStatus string

const (
	ChurnProposalStatusRequested ChurnProposalStatus = "requested"
	ChurnProposalStatusGranted   ChurnProposalStatus = "granted"
	ChurnProposalStatusRevoked   ChurnProposalStatus = "revoked"
	ChurnProposalStatusExpired   ChurnProposalStatus = "expired"
)

// ChurnProposal is a churn proposal. Its code is unique within a tenant.
type ChurnProposal struct {
	Code         string
	Name         string
	BasketSize   int
	DiscountRate float64
	Currency     string
	GraceDays    int
	Status       ChurnProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnProposal) IsTerminal() bool {
	switch c.Status {
	case ChurnProposalStatusExpired:
		return true
	}
	return false
}

func (c *ChurnProposal) CanMoveTo(next ChurnProposalStatus) bool {
	switch c.Status {
	case ChurnProposalStatusRequested:
		switch next {
		case ChurnProposalStatusRevoked, ChurnProposalStatusExpired:
			return true
		}
		return false
	case ChurnProposalStatusGranted:
		return next == ChurnProposalStatusRevoked || next == ChurnProposalStatusExpired
	case ChurnProposalStatusRevoked:
		return next == ChurnProposalStatusExpired
	}
	return false
}

func (c *ChurnProposal) MoveTo(next ChurnProposalStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn proposal %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnProposal) Label() string {
	return fmt.Sprintf("%v %v", "churn proposal", c.Code)
}

func (c *ChurnProposal) NetTotal() float64 {
	return math.Round((float64(c.BasketSize)+float64(c.GraceDays))*100) / 100
}

func (c *ChurnProposal) Copy() *ChurnProposal {
	return &ChurnProposal{
		Code:         c.Code,
		Name:         c.Name,
		BasketSize:   c.BasketSize,
		DiscountRate: c.DiscountRate,
		Currency:     c.Currency,
		GraceDays:    c.GraceDays,
		Status:       c.Status,
	}
}

func (c *ChurnProposal) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewChurnProposal starts a churn proposal in status requested.
func NewChurnProposal(code string, name string) *ChurnProposal {
	return &ChurnProposal{
		Code:         code,
		Name:         name,
		BasketSize:   0,
		DiscountRate: 0.0,
		Currency:     "",
		GraceDays:    0,
		Status:       ChurnProposalStatusRequested,
	}
}

// ChurnProposalStore keeps churn proposals by code.
type ChurnProposalStore interface {
	Find(code string) (*ChurnProposal, bool)
	Save(item *ChurnProposal)
	Remove(code string) bool
	List() []*ChurnProposal
}

// MemoryChurnProposalStore keeps records in memory, in the order they were first saved.
type MemoryChurnProposalStore struct {
	Items map[string]*ChurnProposal
	Order []string
}

var _ ChurnProposalStore = (*MemoryChurnProposalStore)(nil)

func (m *MemoryChurnProposalStore) Find(code string) (*ChurnProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnProposalStore) Save(item *ChurnProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnProposalStore) Remove(code string) bool {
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

func (m *MemoryChurnProposalStore) List() []*ChurnProposal {
	out := []*ChurnProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnProposalStore() ChurnProposalStore {
	return &MemoryChurnProposalStore{Items: map[string]*ChurnProposal{}, Order: []string{}}
}

// CachedChurnProposalStore serves reads from a short-lived cache in front of another store.
type CachedChurnProposalStore struct {
	Inner  ChurnProposalStore
	Cache  *cache.TTLCache[*ChurnProposal]
	Hits   int
	Misses int
}

var _ ChurnProposalStore = (*CachedChurnProposalStore)(nil)

func (c *CachedChurnProposalStore) Find(code string) (*ChurnProposal, bool) {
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

func (c *CachedChurnProposalStore) Save(item *ChurnProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnProposalStore) List() []*ChurnProposal {
	return c.Inner.List()
}

func NewCachedChurnProposalStore(inner ChurnProposalStore, ttl int, clockValue clock.Clock) ChurnProposalStore {
	return &CachedChurnProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnProposal](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnProposalQuery selects churn proposals. Empty fields match all.
type ChurnProposalQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (c *ChurnProposalQuery) Matches(item *ChurnProposal) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.DiscountRate < c.MinDiscountRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnProposalQuery) Apply(items []*ChurnProposal) []*ChurnProposal {
	matched := collections.Filter(items, func(candidate *ChurnProposal) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnProposals(store ChurnProposalStore, query *ChurnProposalQuery) []*ChurnProposal {
	return query.Apply(store.List())
}

// ChurnProposalAdjuster is one step of the churn proposal calculation.
type ChurnProposalAdjuster interface {
	Describe() string
	Adjust(item *ChurnProposal, value float64) float64
}

type NameChurnProposalAdjuster struct {
	Factors map[string]float64
}

var _ ChurnProposalAdjuster = (*NameChurnProposalAdjuster)(nil)

func (n *NameChurnProposalAdjuster) Describe() string {
	return "by name"
}

func (n *NameChurnProposalAdjuster) Adjust(item *ChurnProposal, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentChurnProposalAdjuster struct {
	Percent float64
}

var _ ChurnProposalAdjuster = (*PercentChurnProposalAdjuster)(nil)

func (p *PercentChurnProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChurnProposalAdjuster) Adjust(item *ChurnProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumChurnProposalAdjuster struct {
	Minimum float64
}

var _ ChurnProposalAdjuster = (*MinimumChurnProposalAdjuster)(nil)

func (m *MinimumChurnProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnProposalAdjuster) Adjust(item *ChurnProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ChurnProposalEngine runs the churn proposal steps in order and keeps a trace of each.
type ChurnProposalEngine struct {
	Steps   []ChurnProposalAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnProposalEngine) Compute(item *ChurnProposal) float64 {
	current := item.NetTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnProposalEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnProposalEngine) EvaluateAll(items []*ChurnProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChurnProposalEngine() *ChurnProposalEngine {
	return &ChurnProposalEngine{
		Steps: []ChurnProposalAdjuster{
			&NameChurnProposalAdjuster{
				Factors: map[string]float64{"east": 0.92, "retail": 0.78, "online": 1.23},
			},
			&PercentChurnProposalAdjuster{Percent: -19.9},
			&MinimumChurnProposalAdjuster{Minimum: 38.5},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 19270.0,
	}
}

func ChurnProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ChurnProposalBudgetFit counts how many amounts fit in a budget of 13681.0, in order.
func ChurnProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13681.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeChurnProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeChurnProposal runs the default retry policy against a probe that succeeds late.
func ProbeChurnProposal() int {
	policy := retry.DefaultPolicy("churn-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
