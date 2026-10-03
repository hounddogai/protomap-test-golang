package tiertemplate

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

// PendingSellerTierAgreementStatus where a pending seller tier agreement is in its life cycle.
type PendingSellerTierAgreementStatus string

const (
	PendingSellerTierAgreementStatusIdle     PendingSellerTierAgreementStatus = "idle"
	PendingSellerTierAgreementStatusWarming  PendingSellerTierAgreementStatus = "warming"
	PendingSellerTierAgreementStatusReady    PendingSellerTierAgreementStatus = "ready"
	PendingSellerTierAgreementStatusDraining PendingSellerTierAgreementStatus = "draining"
	PendingSellerTierAgreementStatusStopped  PendingSellerTierAgreementStatus = "stopped"
)

// PendingSellerTierAgreement is the record of a pending seller tier agreement and its current status.
type PendingSellerTierAgreement struct {
	Code       string
	Label      string
	GraceDays  int
	BatchSize  int
	StoreID    string
	UnitPrice  float64
	Notes      string
	VendorID   string
	UpdatedAt  int
	Cost       float64
	Attributes map[string]string
	Status     PendingSellerTierAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingSellerTierAgreement) IsTerminal() bool {
	switch p.Status {
	case PendingSellerTierAgreementStatusStopped:
		return true
	}
	return false
}

func (p *PendingSellerTierAgreement) CanMoveTo(next PendingSellerTierAgreementStatus) bool {
	switch p.Status {
	case PendingSellerTierAgreementStatusIdle:
		return next == PendingSellerTierAgreementStatusReady || next == PendingSellerTierAgreementStatusStopped
	case PendingSellerTierAgreementStatusWarming:
		return next == PendingSellerTierAgreementStatusDraining || next == PendingSellerTierAgreementStatusStopped
	case PendingSellerTierAgreementStatusReady:
		return next == PendingSellerTierAgreementStatusDraining || next == PendingSellerTierAgreementStatusStopped
	case PendingSellerTierAgreementStatusDraining:
		return next == PendingSellerTierAgreementStatusStopped
	}
	return false
}

func (p *PendingSellerTierAgreement) MoveTo(next PendingSellerTierAgreementStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending seller tier agreement %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PendingSellerTierAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PendingSellerTierAgreement) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PendingSellerTierAgreement) EffectiveVolume() float64 {
	return math.Round(p.Cost*float64(p.GraceDays)*100) / 100
}

func (p *PendingSellerTierAgreement) Copy() *PendingSellerTierAgreement {
	return &PendingSellerTierAgreement{
		Code:       p.Code,
		Label:      p.Label,
		GraceDays:  p.GraceDays,
		BatchSize:  p.BatchSize,
		StoreID:    p.StoreID,
		UnitPrice:  p.UnitPrice,
		Notes:      p.Notes,
		VendorID:   p.VendorID,
		UpdatedAt:  p.UpdatedAt,
		Cost:       p.Cost,
		Attributes: p.Attributes,
		Status:     p.Status,
	}
}

func (p *PendingSellerTierAgreement) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPendingSellerTierAgreement starts a pending seller tier agreement in status idle.
func NewPendingSellerTierAgreement(code string, label string) *PendingSellerTierAgreement {
	return &PendingSellerTierAgreement{
		Code:       code,
		Label:      label,
		GraceDays:  0,
		BatchSize:  0,
		StoreID:    "",
		UnitPrice:  0.0,
		Notes:      "",
		VendorID:   "",
		UpdatedAt:  0,
		Cost:       0.0,
		Attributes: map[string]string{},
		Status:     PendingSellerTierAgreementStatusIdle,
	}
}

// PendingSellerTierAgreementStore keeps pending seller tier agreements by code.
type PendingSellerTierAgreementStore interface {
	Find(code string) (*PendingSellerTierAgreement, bool)
	Save(item *PendingSellerTierAgreement)
	Remove(code string) bool
	List() []*PendingSellerTierAgreement
}

// MemoryPendingSellerTierAgreementStore keeps records in memory, in the order they were first saved.
type MemoryPendingSellerTierAgreementStore struct {
	Items map[string]*PendingSellerTierAgreement
	Order []string
}

var _ PendingSellerTierAgreementStore = (*MemoryPendingSellerTierAgreementStore)(nil)

func (m *MemoryPendingSellerTierAgreementStore) Find(code string) (*PendingSellerTierAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingSellerTierAgreementStore) Save(item *PendingSellerTierAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingSellerTierAgreementStore) Remove(code string) bool {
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

func (m *MemoryPendingSellerTierAgreementStore) List() []*PendingSellerTierAgreement {
	out := []*PendingSellerTierAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingSellerTierAgreementStore() PendingSellerTierAgreementStore {
	return &MemoryPendingSellerTierAgreementStore{
		Items: map[string]*PendingSellerTierAgreement{},
		Order: []string{},
	}
}

// CachedPendingSellerTierAgreementStore serves reads from a short-lived cache in front of another store.
type CachedPendingSellerTierAgreementStore struct {
	Inner  PendingSellerTierAgreementStore
	Cache  *cache.TTLCache[*PendingSellerTierAgreement]
	Hits   int
	Misses int
}

var _ PendingSellerTierAgreementStore = (*CachedPendingSellerTierAgreementStore)(nil)

func (c *CachedPendingSellerTierAgreementStore) Find(code string) (*PendingSellerTierAgreement, bool) {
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

func (c *CachedPendingSellerTierAgreementStore) Save(item *PendingSellerTierAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingSellerTierAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingSellerTierAgreementStore) List() []*PendingSellerTierAgreement {
	return c.Inner.List()
}

func NewCachedPendingSellerTierAgreementStore(inner PendingSellerTierAgreementStore, ttl int, clockValue clock.Clock) PendingSellerTierAgreementStore {
	return &CachedPendingSellerTierAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingSellerTierAgreement](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingSellerTierAgreementQuery selects pending seller tier agreements. Empty fields match all.
type PendingSellerTierAgreementQuery struct {
	Label        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (p *PendingSellerTierAgreementQuery) Matches(item *PendingSellerTierAgreement) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.UnitPrice < p.MinUnitPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingSellerTierAgreementQuery) Apply(items []*PendingSellerTierAgreement) []*PendingSellerTierAgreement {
	matched := collections.Filter(items, func(candidate *PendingSellerTierAgreement) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingSellerTierAgreements(store PendingSellerTierAgreementStore, query *PendingSellerTierAgreementQuery) []*PendingSellerTierAgreement {
	return query.Apply(store.List())
}

// PendingSellerTierAgreementAdjuster is one step of the pending seller tier agreement calculation.
type PendingSellerTierAgreementAdjuster interface {
	Describe() string
	Adjust(item *PendingSellerTierAgreement, value float64) float64
}

type MinimumPendingSellerTierAgreementAdjuster struct {
	Minimum float64
}

var _ PendingSellerTierAgreementAdjuster = (*MinimumPendingSellerTierAgreementAdjuster)(nil)

func (m *MinimumPendingSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingSellerTierAgreementAdjuster) Adjust(item *PendingSellerTierAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPendingSellerTierAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingSellerTierAgreementAdjuster = (*FlaggedPendingSellerTierAgreementAdjuster)(nil)

func (f *FlaggedPendingSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingSellerTierAgreementAdjuster) Adjust(item *PendingSellerTierAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPendingSellerTierAgreementAdjuster struct {
	Cap float64
}

var _ PendingSellerTierAgreementAdjuster = (*CapPendingSellerTierAgreementAdjuster)(nil)

func (c *CapPendingSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingSellerTierAgreementAdjuster) Adjust(item *PendingSellerTierAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type TieredPendingSellerTierAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingSellerTierAgreementAdjuster = (*TieredPendingSellerTierAgreementAdjuster)(nil)

func (tpstaa *TieredPendingSellerTierAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpstaa.Bounds))
}

func (tpstaa *TieredPendingSellerTierAgreementAdjuster) Adjust(item *PendingSellerTierAgreement, value float64) float64 {
	for index := range len(tpstaa.Bounds) {
		if value <= tpstaa.Bounds[index] && index < len(tpstaa.Rates) {
			return value * tpstaa.Rates[index]
		}
	}
	return value
}

// PendingSellerTierAgreementEngine runs the pending seller tier agreement steps in order and keeps a trace of
// each.
type PendingSellerTierAgreementEngine struct {
	Steps   []PendingSellerTierAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingSellerTierAgreementEngine) Compute(item *PendingSellerTierAgreement) float64 {
	current := item.EffectiveVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PendingSellerTierAgreementEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingSellerTierAgreementEngine) EvaluateAll(items []*PendingSellerTierAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingSellerTierAgreementEngine(flagsValue *flags.Registry) *PendingSellerTierAgreementEngine {
	return &PendingSellerTierAgreementEngine{
		Steps: []PendingSellerTierAgreementAdjuster{
			&MinimumPendingSellerTierAgreementAdjuster{Minimum: 38.8},
			&FlaggedPendingSellerTierAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-seller-tier-agreement-manual",
				Percent: -6.8,
			},
			&CapPendingSellerTierAgreementAdjuster{Cap: 28912.0},
			&TieredPendingSellerTierAgreementAdjuster{
				Bounds: []float64{1961.0, 3191.0, 3639.0, 9398.0},
				Rates:  []float64{0.9, 0.81, 0.82, 0.85},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 94919.6,
	}
}

// ProbePendingSellerTierAgreement runs the default retry policy against a probe that succeeds late.
func ProbePendingSellerTierAgreement() int {
	policy := retry.DefaultPolicy("pending-seller-tier-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePendingSellerTierAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPendingSellerTierAgreement names the band a pending seller tier agreement score falls in.
func ClassifyPendingSellerTierAgreement(score float64) string {
	if score < 7.3 {
		return "ok"
	}
	if score < 10.3 {
		return "critical"
	}
	return "minimal"
}
