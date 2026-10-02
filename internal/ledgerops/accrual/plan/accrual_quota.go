package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualQuotaStatus where a accrual quota is in its life cycle.
type AccrualQuotaStatus string

const (
	AccrualQuotaStatusDraft     AccrualQuotaStatus = "draft"
	AccrualQuotaStatusPending   AccrualQuotaStatus = "pending"
	AccrualQuotaStatusActive    AccrualQuotaStatus = "active"
	AccrualQuotaStatusSuspended AccrualQuotaStatus = "suspended"
	AccrualQuotaStatusClosed    AccrualQuotaStatus = "closed"
)

// AccrualQuota is one accrual quota, with what the planners need to act on it.
type AccrualQuota struct {
	Code         string
	Label        string
	EndsAt       int
	ReorderPoint int
	Revision     int
	Status       AccrualQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualQuota) IsTerminal() bool {
	switch a.Status {
	case AccrualQuotaStatusClosed:
		return true
	}
	return false
}

func (a *AccrualQuota) CanMoveTo(next AccrualQuotaStatus) bool {
	switch a.Status {
	case AccrualQuotaStatusDraft:
		return next == AccrualQuotaStatusActive
	case AccrualQuotaStatusPending:
		return next == AccrualQuotaStatusSuspended || next == AccrualQuotaStatusClosed
	case AccrualQuotaStatusActive:
		switch next {
		case AccrualQuotaStatusClosed:
			return true
		}
		return false
	case AccrualQuotaStatusSuspended:
		switch next {
		case AccrualQuotaStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualQuota) MoveTo(next AccrualQuotaStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual quota %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.EndsAt = int(time.Now().Unix())
	a.Revision += 1
	return nil
}

func (a *AccrualQuota) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "accrual quota", a.Code)
}

func (a *AccrualQuota) WeightedLoad() float64 {
	return math.Round(float64(a.ReorderPoint)*float64(a.EndsAt)*100) / 100
}

func (a *AccrualQuota) Copy() *AccrualQuota {
	return &AccrualQuota{
		Code:         a.Code,
		Label:        a.Label,
		EndsAt:       a.EndsAt,
		ReorderPoint: a.ReorderPoint,
		Revision:     a.Revision,
		Status:       a.Status,
	}
}

func (a *AccrualQuota) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAccrualQuota starts a accrual quota in status draft.
func NewAccrualQuota(code string, label string) *AccrualQuota {
	return &AccrualQuota{
		Code:         code,
		Label:        label,
		EndsAt:       0,
		ReorderPoint: 0,
		Revision:     0,
		Status:       AccrualQuotaStatusDraft,
	}
}

// AccrualQuotaStore keeps accrual quotas by code.
type AccrualQuotaStore interface {
	Find(code string) (*AccrualQuota, bool)
	Save(item *AccrualQuota)
	Remove(code string) bool
	List() []*AccrualQuota
}

// MemoryAccrualQuotaStore keeps records in memory, in the order they were first saved.
type MemoryAccrualQuotaStore struct {
	Items map[string]*AccrualQuota
	Order []string
}

var _ AccrualQuotaStore = (*MemoryAccrualQuotaStore)(nil)

func (m *MemoryAccrualQuotaStore) Find(code string) (*AccrualQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualQuotaStore) Save(item *AccrualQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualQuotaStore) Remove(code string) bool {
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

func (m *MemoryAccrualQuotaStore) List() []*AccrualQuota {
	out := []*AccrualQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualQuotaStore() AccrualQuotaStore {
	return &MemoryAccrualQuotaStore{Items: map[string]*AccrualQuota{}, Order: []string{}}
}

// CachedAccrualQuotaStore serves reads from a short-lived cache in front of another store.
type CachedAccrualQuotaStore struct {
	Inner  AccrualQuotaStore
	Cache  *cache.TTLCache[*AccrualQuota]
	Hits   int
	Misses int
}

var _ AccrualQuotaStore = (*CachedAccrualQuotaStore)(nil)

func (c *CachedAccrualQuotaStore) Find(code string) (*AccrualQuota, bool) {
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

func (c *CachedAccrualQuotaStore) Save(item *AccrualQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualQuotaStore) List() []*AccrualQuota {
	return c.Inner.List()
}

func NewCachedAccrualQuotaStore(inner AccrualQuotaStore, ttl int, clockValue clock.Clock) AccrualQuotaStore {
	return &CachedAccrualQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualQuota](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualQuotaQuery selects accrual quotas. Empty fields match all.
type AccrualQuotaQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (a *AccrualQuotaQuery) Matches(item *AccrualQuota) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.ReorderPoint < a.MinReorderPoint {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualQuotaQuery) Apply(items []*AccrualQuota) []*AccrualQuota {
	matched := collections.Filter(items, func(candidate *AccrualQuota) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualQuotas(store AccrualQuotaStore, query *AccrualQuotaQuery) []*AccrualQuota {
	return query.Apply(store.List())
}

// AccrualQuotaStep is one step of the accrual quota calculation.
type AccrualQuotaStep interface {
	Describe() string
	Adjust(item *AccrualQuota, value float64) float64
}

type TieredAccrualQuotaAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AccrualQuotaStep = (*TieredAccrualQuotaAdjuster)(nil)

func (taqa *TieredAccrualQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taqa.Bounds))
}

func (taqa *TieredAccrualQuotaAdjuster) Adjust(item *AccrualQuota, value float64) float64 {
	for index := range len(taqa.Bounds) {
		if value <= taqa.Bounds[index] && index < len(taqa.Rates) {
			return value * taqa.Rates[index]
		}
	}
	return value
}

type CapAccrualQuotaAdjuster struct {
	Cap float64
}

var _ AccrualQuotaStep = (*CapAccrualQuotaAdjuster)(nil)

func (c *CapAccrualQuotaAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAccrualQuotaAdjuster) Adjust(item *AccrualQuota, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedAccrualQuotaAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AccrualQuotaStep = (*FlaggedAccrualQuotaAdjuster)(nil)

func (f *FlaggedAccrualQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAccrualQuotaAdjuster) Adjust(item *AccrualQuota, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type AccrualQuotaEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ AccrualQuotaStep = (*AccrualQuotaEndsAtOffsetAdjuster)(nil)

func (a *AccrualQuotaEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", a.Weight)
}

func (a *AccrualQuotaEndsAtOffsetAdjuster) Adjust(item *AccrualQuota, value float64) float64 {
	return value + float64(item.EndsAt)*a.Weight
}

type PercentAccrualQuotaAdjuster struct {
	Percent float64
}

var _ AccrualQuotaStep = (*PercentAccrualQuotaAdjuster)(nil)

func (p *PercentAccrualQuotaAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAccrualQuotaAdjuster) Adjust(item *AccrualQuota, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AccrualQuotaEngine runs the accrual quota steps in order and keeps a trace of each.
type AccrualQuotaEngine struct {
	Steps   []AccrualQuotaStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AccrualQuotaEngine) Compute(item *AccrualQuota) float64 {
	current := item.WeightedLoad()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AccrualQuotaEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AccrualQuotaEngine) EvaluateAll(items []*AccrualQuota) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Compute(item)
	}
	return results
}

func DefaultAccrualQuotaEngine(flagsValue *flags.Registry) *AccrualQuotaEngine {
	return &AccrualQuotaEngine{
		Steps: []AccrualQuotaStep{
			&TieredAccrualQuotaAdjuster{Bounds: []float64{4278.0, 7595.0}, Rates: []float64{1.07, 1.15}},
			&CapAccrualQuotaAdjuster{Cap: 1580.0},
			&FlaggedAccrualQuotaAdjuster{Flags: flagsValue, Flag: "accrual-quota-global", Percent: -2.8},
			&AccrualQuotaEndsAtOffsetAdjuster{Weight: 1.35},
			&PercentAccrualQuotaAdjuster{Percent: -19.9},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 97794.7,
	}
}

func MergeAccrualQuotaLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeAccrualQuota runs the default retry policy against a probe that succeeds late.
func ProbeAccrualQuota() int {
	policy := retry.DefaultPolicy("accrual-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyAccrualQuota names the band a accrual quota score falls in.
func ClassifyAccrualQuota(score float64) string {
	if score < 9.6 {
		return "elevated"
	}
	if score < 42.2 {
		return "critical"
	}
	if score < 59.7 {
		return "minimal"
	}
	if score < 99.4 {
		return "high"
	}
	return "ok"
}

func AccrualQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
