package threshold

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

// ForecastRunProposalStatus where a forecast run proposal is in its life cycle.
type ForecastRunProposalStatus string

const (
	ForecastRunProposalStatusNew     ForecastRunProposalStatus = "new"
	ForecastRunProposalStatusQueued  ForecastRunProposalStatus = "queued"
	ForecastRunProposalStatusRunning ForecastRunProposalStatus = "running"
	ForecastRunProposalStatusDone    ForecastRunProposalStatus = "done"
	ForecastRunProposalStatusFailed  ForecastRunProposalStatus = "failed"
)

// ForecastRunProposal is a forecast run proposal as the forecast run team keeps it.
type ForecastRunProposal struct {
	Code     string
	Name     string
	Limit    int
	Margin   float64
	Pinned   bool
	Revision int
	Ceiling  float64
	Maximum  float64
	Weight   float64
	Status   ForecastRunProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunProposal) IsTerminal() bool {
	switch f.Status {
	case ForecastRunProposalStatusFailed:
		return true
	}
	return false
}

func (f *ForecastRunProposal) CanMoveTo(next ForecastRunProposalStatus) bool {
	switch f.Status {
	case ForecastRunProposalStatusNew:
		return next == ForecastRunProposalStatusDone || next == ForecastRunProposalStatusFailed
	case ForecastRunProposalStatusQueued:
		return next == ForecastRunProposalStatusDone
	case ForecastRunProposalStatusRunning:
		switch next {
		case ForecastRunProposalStatusFailed:
			return true
		}
		return false
	case ForecastRunProposalStatusDone:
		return next == ForecastRunProposalStatusFailed
	}
	return false
}

func (f *ForecastRunProposal) MoveTo(next ForecastRunProposalStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run proposal %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *ForecastRunProposal) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *ForecastRunProposal) EffectiveValue() float64 {
	return math.Round((float64(f.Limit)+f.Ceiling)*100) / 100
}

func (f *ForecastRunProposal) Copy() *ForecastRunProposal {
	return &ForecastRunProposal{
		Code:     f.Code,
		Name:     f.Name,
		Limit:    f.Limit,
		Margin:   f.Margin,
		Pinned:   f.Pinned,
		Revision: f.Revision,
		Ceiling:  f.Ceiling,
		Maximum:  f.Maximum,
		Weight:   f.Weight,
		Status:   f.Status,
	}
}

func (f *ForecastRunProposal) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewForecastRunProposal starts a forecast run proposal in status new.
func NewForecastRunProposal(code string, name string) *ForecastRunProposal {
	return &ForecastRunProposal{
		Code:     code,
		Name:     name,
		Limit:    0,
		Margin:   0.0,
		Pinned:   false,
		Revision: 0,
		Ceiling:  0.0,
		Maximum:  0.0,
		Weight:   0.0,
		Status:   ForecastRunProposalStatusNew,
	}
}

// ForecastRunProposalStore keeps forecast run proposals by code.
type ForecastRunProposalStore interface {
	Find(code string) (*ForecastRunProposal, bool)
	Save(item *ForecastRunProposal)
	Remove(code string) bool
	List() []*ForecastRunProposal
}

// MemoryForecastRunProposalStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunProposalStore struct {
	Items map[string]*ForecastRunProposal
	Order []string
}

var _ ForecastRunProposalStore = (*MemoryForecastRunProposalStore)(nil)

func (m *MemoryForecastRunProposalStore) Find(code string) (*ForecastRunProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunProposalStore) Save(item *ForecastRunProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunProposalStore) Remove(code string) bool {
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

func (m *MemoryForecastRunProposalStore) List() []*ForecastRunProposal {
	out := []*ForecastRunProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunProposalStore() ForecastRunProposalStore {
	return &MemoryForecastRunProposalStore{Items: map[string]*ForecastRunProposal{}, Order: []string{}}
}

// CachedForecastRunProposalStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunProposalStore struct {
	Inner  ForecastRunProposalStore
	Cache  *cache.TTLCache[*ForecastRunProposal]
	Hits   int
	Misses int
}

var _ ForecastRunProposalStore = (*CachedForecastRunProposalStore)(nil)

func (c *CachedForecastRunProposalStore) Find(code string) (*ForecastRunProposal, bool) {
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

func (c *CachedForecastRunProposalStore) Save(item *ForecastRunProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunProposalStore) List() []*ForecastRunProposal {
	return c.Inner.List()
}

func NewCachedForecastRunProposalStore(inner ForecastRunProposalStore, ttl int, clockValue clock.Clock) ForecastRunProposalStore {
	return &CachedForecastRunProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunProposalQuery selects forecast run proposals. Empty fields match all.
type ForecastRunProposalQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (f *ForecastRunProposalQuery) Matches(item *ForecastRunProposal) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Weight < f.MinWeight {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunProposalQuery) Apply(items []*ForecastRunProposal) []*ForecastRunProposal {
	matched := collections.Filter(items, func(candidate *ForecastRunProposal) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunProposals(store ForecastRunProposalStore, query *ForecastRunProposalQuery) []*ForecastRunProposal {
	return query.Apply(store.List())
}

// ForecastRunProposalModifier is one step of the forecast run proposal calculation.
type ForecastRunProposalModifier interface {
	Describe() string
	Adjust(item *ForecastRunProposal, value float64) float64
}

type RoundingForecastRunProposalAdjuster struct {
	Step float64
}

var _ ForecastRunProposalModifier = (*RoundingForecastRunProposalAdjuster)(nil)

func (r *RoundingForecastRunProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunProposalAdjuster) Adjust(item *ForecastRunProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumForecastRunProposalAdjuster struct {
	Minimum float64
}

var _ ForecastRunProposalModifier = (*MinimumForecastRunProposalAdjuster)(nil)

func (m *MinimumForecastRunProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunProposalAdjuster) Adjust(item *ForecastRunProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ForecastRunProposalMaximumOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunProposalModifier = (*ForecastRunProposalMaximumOffsetAdjuster)(nil)

func (f *ForecastRunProposalMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", f.Weight)
}

func (f *ForecastRunProposalMaximumOffsetAdjuster) Adjust(item *ForecastRunProposal, value float64) float64 {
	return value + item.Maximum*f.Weight
}

// ForecastRunProposalEngine runs the forecast run proposal steps in order and keeps a trace of each.
type ForecastRunProposalEngine struct {
	Steps   []ForecastRunProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunProposalEngine) Run(item *ForecastRunProposal) float64 {
	current := item.EffectiveValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunProposalEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunProposalEngine) EvaluateAll(items []*ForecastRunProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultForecastRunProposalEngine() *ForecastRunProposalEngine {
	return &ForecastRunProposalEngine{
		Steps: []ForecastRunProposalModifier{
			&RoundingForecastRunProposalAdjuster{Step: 0.1},
			&MinimumForecastRunProposalAdjuster{Minimum: 27.3},
			&ForecastRunProposalMaximumOffsetAdjuster{Weight: 1.74},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 85231.9,
	}
}

// ProbeForecastRunProposal runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunProposal() int {
	policy := retry.DefaultPolicy("forecast-run-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeForecastRunProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ForecastRunProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
