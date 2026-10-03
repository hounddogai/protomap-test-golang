// Package overrideitem holds the pending cash drawer override records of storeops's cash drawer work, and the
// rules, stores, and calculations around them.
package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingCashDrawerOverrideStatus where a pending cash drawer override is in its life cycle.
type PendingCashDrawerOverrideStatus string

const (
	PendingCashDrawerOverrideStatusOpen     PendingCashDrawerOverrideStatus = "open"
	PendingCashDrawerOverrideStatusInReview PendingCashDrawerOverrideStatus = "in_review"
	PendingCashDrawerOverrideStatusResolved PendingCashDrawerOverrideStatus = "resolved"
	PendingCashDrawerOverrideStatusReopened PendingCashDrawerOverrideStatus = "reopened"
	PendingCashDrawerOverrideStatusArchived PendingCashDrawerOverrideStatus = "archived"
)

// PendingCashDrawerOverride is one pending cash drawer override, with what the planners need to act on it.
type PendingCashDrawerOverride struct {
	Code       string
	Label      string
	Pinned     bool
	Capacity   int
	PackSize   int
	Aisle      string
	PromoCode  string
	FloorValue float64
	Limit      int
	Timezone   string
	Status     PendingCashDrawerOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingCashDrawerOverride) IsTerminal() bool {
	switch p.Status {
	case PendingCashDrawerOverrideStatusArchived:
		return true
	}
	return false
}

func (p *PendingCashDrawerOverride) CanMoveTo(next PendingCashDrawerOverrideStatus) bool {
	switch p.Status {
	case PendingCashDrawerOverrideStatusOpen:
		return next == PendingCashDrawerOverrideStatusInReview || next == PendingCashDrawerOverrideStatusReopened
	case PendingCashDrawerOverrideStatusInReview:
		switch next {
		case PendingCashDrawerOverrideStatusReopened:
			return true
		}
		return false
	case PendingCashDrawerOverrideStatusResolved:
		switch next {
		case PendingCashDrawerOverrideStatusReopened, PendingCashDrawerOverrideStatusArchived:
			return true
		}
		return false
	case PendingCashDrawerOverrideStatusReopened:
		switch next {
		case PendingCashDrawerOverrideStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (p *PendingCashDrawerOverride) MoveTo(next PendingCashDrawerOverrideStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending cash drawer override %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingCashDrawerOverride) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PendingCashDrawerOverride) WeightedLoad() float64 {
	return math.Round((float64(p.PackSize)+float64(p.Limit))*100) / 100
}

func (p *PendingCashDrawerOverride) Copy() *PendingCashDrawerOverride {
	return &PendingCashDrawerOverride{
		Code:       p.Code,
		Label:      p.Label,
		Pinned:     p.Pinned,
		Capacity:   p.Capacity,
		PackSize:   p.PackSize,
		Aisle:      p.Aisle,
		PromoCode:  p.PromoCode,
		FloorValue: p.FloorValue,
		Limit:      p.Limit,
		Timezone:   p.Timezone,
		Status:     p.Status,
	}
}

func (p *PendingCashDrawerOverride) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingCashDrawerOverride starts a pending cash drawer override in status open.
func NewPendingCashDrawerOverride(code string, label string) *PendingCashDrawerOverride {
	return &PendingCashDrawerOverride{
		Code:       code,
		Label:      label,
		Pinned:     false,
		Capacity:   0,
		PackSize:   0,
		Aisle:      "",
		PromoCode:  "",
		FloorValue: 0.0,
		Limit:      0,
		Timezone:   "",
		Status:     PendingCashDrawerOverrideStatusOpen,
	}
}

// PendingCashDrawerOverrideStore keeps pending cash drawer overrides by code.
type PendingCashDrawerOverrideStore interface {
	Find(code string) (*PendingCashDrawerOverride, bool)
	Save(item *PendingCashDrawerOverride)
	Remove(code string) bool
	List() []*PendingCashDrawerOverride
}

// MemoryPendingCashDrawerOverrideStore keeps records in memory, in the order they were first saved.
type MemoryPendingCashDrawerOverrideStore struct {
	Items map[string]*PendingCashDrawerOverride
	Order []string
}

var _ PendingCashDrawerOverrideStore = (*MemoryPendingCashDrawerOverrideStore)(nil)

func (m *MemoryPendingCashDrawerOverrideStore) Find(code string) (*PendingCashDrawerOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingCashDrawerOverrideStore) Save(item *PendingCashDrawerOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingCashDrawerOverrideStore) Remove(code string) bool {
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

func (m *MemoryPendingCashDrawerOverrideStore) List() []*PendingCashDrawerOverride {
	out := []*PendingCashDrawerOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingCashDrawerOverrideStore() PendingCashDrawerOverrideStore {
	return &MemoryPendingCashDrawerOverrideStore{
		Items: map[string]*PendingCashDrawerOverride{},
		Order: []string{},
	}
}

// CachedPendingCashDrawerOverrideStore serves reads from a short-lived cache in front of another store.
type CachedPendingCashDrawerOverrideStore struct {
	Inner  PendingCashDrawerOverrideStore
	Cache  *cache.TTLCache[*PendingCashDrawerOverride]
	Hits   int
	Misses int
}

var _ PendingCashDrawerOverrideStore = (*CachedPendingCashDrawerOverrideStore)(nil)

func (c *CachedPendingCashDrawerOverrideStore) Find(code string) (*PendingCashDrawerOverride, bool) {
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

func (c *CachedPendingCashDrawerOverrideStore) Save(item *PendingCashDrawerOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingCashDrawerOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingCashDrawerOverrideStore) List() []*PendingCashDrawerOverride {
	return c.Inner.List()
}

func NewCachedPendingCashDrawerOverrideStore(inner PendingCashDrawerOverrideStore, ttl int, clockValue clock.Clock) PendingCashDrawerOverrideStore {
	return &CachedPendingCashDrawerOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingCashDrawerOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingCashDrawerOverrideQuery selects pending cash drawer overrides. Empty fields match all.
type PendingCashDrawerOverrideQuery struct {
	Label       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PendingCashDrawerOverrideQuery) Matches(item *PendingCashDrawerOverride) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingCashDrawerOverrideQuery) Apply(items []*PendingCashDrawerOverride) []*PendingCashDrawerOverride {
	matched := collections.Filter(items, func(candidate *PendingCashDrawerOverride) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingCashDrawerOverrides(store PendingCashDrawerOverrideStore, query *PendingCashDrawerOverrideQuery) []*PendingCashDrawerOverride {
	return query.Apply(store.List())
}

// PendingCashDrawerOverrideStep is one step of the pending cash drawer override calculation.
type PendingCashDrawerOverrideStep interface {
	Describe() string
	Adjust(item *PendingCashDrawerOverride, value float64) float64
}

type LabelPendingCashDrawerOverrideAdjuster struct {
	Factors map[string]float64
}

var _ PendingCashDrawerOverrideStep = (*LabelPendingCashDrawerOverrideAdjuster)(nil)

func (l *LabelPendingCashDrawerOverrideAdjuster) Describe() string {
	return "by label"
}

func (l *LabelPendingCashDrawerOverrideAdjuster) Adjust(item *PendingCashDrawerOverride, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedPendingCashDrawerOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingCashDrawerOverrideStep = (*FlaggedPendingCashDrawerOverrideAdjuster)(nil)

func (f *FlaggedPendingCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingCashDrawerOverrideAdjuster) Adjust(item *PendingCashDrawerOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPendingCashDrawerOverrideAdjuster struct {
	Percent float64
}

var _ PendingCashDrawerOverrideStep = (*PercentPendingCashDrawerOverrideAdjuster)(nil)

func (p *PercentPendingCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingCashDrawerOverrideAdjuster) Adjust(item *PendingCashDrawerOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPendingCashDrawerOverrideAdjuster struct {
	Minimum float64
}

var _ PendingCashDrawerOverrideStep = (*MinimumPendingCashDrawerOverrideAdjuster)(nil)

func (m *MinimumPendingCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingCashDrawerOverrideAdjuster) Adjust(item *PendingCashDrawerOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PendingCashDrawerOverrideEngine runs the pending cash drawer override steps in order and keeps a trace of
// each.
type PendingCashDrawerOverrideEngine struct {
	Steps   []PendingCashDrawerOverrideStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingCashDrawerOverrideEngine) Compute(item *PendingCashDrawerOverride) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingCashDrawerOverrideEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingCashDrawerOverrideEngine) EvaluateAll(items []*PendingCashDrawerOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingCashDrawerOverrideEngine(flagsValue *flags.Registry) *PendingCashDrawerOverrideEngine {
	return &PendingCashDrawerOverrideEngine{
		Steps: []PendingCashDrawerOverrideStep{
			&LabelPendingCashDrawerOverrideAdjuster{Factors: map[string]float64{"south": 0.89, "north": 1.12}},
			&FlaggedPendingCashDrawerOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-cash-drawer-override-tiered",
				Percent: -8.2,
			},
			&PercentPendingCashDrawerOverrideAdjuster{Percent: -2.6},
			&MinimumPendingCashDrawerOverrideAdjuster{Minimum: 47.5},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 88935.8,
	}
}

func PendingCashDrawerOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// NormalizePendingCashDrawerOverrideCode puts a pending cash drawer override code in its canonical PCDO-
// form.
func NormalizePendingCashDrawerOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PCDO-") {
		return clean
	}
	return fmt.Sprintf("PCDO-%v", strings.ReplaceAll(clean, " ", "-"))
}
