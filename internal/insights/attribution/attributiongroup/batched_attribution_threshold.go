package attributiongroup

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

// BatchedAttributionThresholdStatus where a batched attribution threshold is in its life cycle.
type BatchedAttributionThresholdStatus string

const (
	BatchedAttributionThresholdStatusProposed  BatchedAttributionThresholdStatus = "proposed"
	BatchedAttributionThresholdStatusApproved  BatchedAttributionThresholdStatus = "approved"
	BatchedAttributionThresholdStatusRejected  BatchedAttributionThresholdStatus = "rejected"
	BatchedAttributionThresholdStatusWithdrawn BatchedAttributionThresholdStatus = "withdrawn"
)

// BatchedAttributionThreshold is the record of a batched attribution threshold and its current status.
type BatchedAttributionThreshold struct {
	Code         string
	Label        string
	Notes        string
	Approved     bool
	PackSize     int
	Revision     int
	ReorderPoint int
	ListPrice    float64
	Status       BatchedAttributionThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedAttributionThreshold) IsTerminal() bool {
	switch b.Status {
	case BatchedAttributionThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (b *BatchedAttributionThreshold) CanMoveTo(next BatchedAttributionThresholdStatus) bool {
	switch b.Status {
	case BatchedAttributionThresholdStatusProposed:
		return next == BatchedAttributionThresholdStatusApproved || next == BatchedAttributionThresholdStatusWithdrawn
	case BatchedAttributionThresholdStatusApproved:
		return next == BatchedAttributionThresholdStatusRejected || next == BatchedAttributionThresholdStatusWithdrawn
	case BatchedAttributionThresholdStatusRejected:
		switch next {
		case BatchedAttributionThresholdStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedAttributionThreshold) MoveTo(next BatchedAttributionThresholdStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched attribution threshold %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.Revision += 1
	return nil
}

func (b *BatchedAttributionThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", b.Code, b.Label)
}

func (b *BatchedAttributionThreshold) ProjectedVolume() float64 {
	return math.Round((float64(b.Revision)+float64(b.PackSize))*100) / 100
}

func (b *BatchedAttributionThreshold) Copy() *BatchedAttributionThreshold {
	return &BatchedAttributionThreshold{
		Code:         b.Code,
		Label:        b.Label,
		Notes:        b.Notes,
		Approved:     b.Approved,
		PackSize:     b.PackSize,
		Revision:     b.Revision,
		ReorderPoint: b.ReorderPoint,
		ListPrice:    b.ListPrice,
		Status:       b.Status,
	}
}

func (b *BatchedAttributionThreshold) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedAttributionThreshold starts a batched attribution threshold in status proposed.
func NewBatchedAttributionThreshold(code string, label string) *BatchedAttributionThreshold {
	return &BatchedAttributionThreshold{
		Code:         code,
		Label:        label,
		Notes:        "",
		Approved:     false,
		PackSize:     0,
		Revision:     0,
		ReorderPoint: 0,
		ListPrice:    0.0,
		Status:       BatchedAttributionThresholdStatusProposed,
	}
}

// BatchedAttributionThresholdStore keeps batched attribution thresholds by code.
type BatchedAttributionThresholdStore interface {
	Find(code string) (*BatchedAttributionThreshold, bool)
	Save(item *BatchedAttributionThreshold)
	Remove(code string) bool
	List() []*BatchedAttributionThreshold
}

// MemoryBatchedAttributionThresholdStore keeps records in memory, in the order they were first saved.
type MemoryBatchedAttributionThresholdStore struct {
	Items map[string]*BatchedAttributionThreshold
	Order []string
}

var _ BatchedAttributionThresholdStore = (*MemoryBatchedAttributionThresholdStore)(nil)

func (m *MemoryBatchedAttributionThresholdStore) Find(code string) (*BatchedAttributionThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedAttributionThresholdStore) Save(item *BatchedAttributionThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedAttributionThresholdStore) Remove(code string) bool {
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

func (m *MemoryBatchedAttributionThresholdStore) List() []*BatchedAttributionThreshold {
	out := []*BatchedAttributionThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedAttributionThresholdStore() BatchedAttributionThresholdStore {
	return &MemoryBatchedAttributionThresholdStore{
		Items: map[string]*BatchedAttributionThreshold{},
		Order: []string{},
	}
}

// CachedBatchedAttributionThresholdStore serves reads from a short-lived cache in front of another store.
type CachedBatchedAttributionThresholdStore struct {
	Inner  BatchedAttributionThresholdStore
	Cache  *cache.TTLCache[*BatchedAttributionThreshold]
	Hits   int
	Misses int
}

var _ BatchedAttributionThresholdStore = (*CachedBatchedAttributionThresholdStore)(nil)

func (c *CachedBatchedAttributionThresholdStore) Find(code string) (*BatchedAttributionThreshold, bool) {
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

func (c *CachedBatchedAttributionThresholdStore) Save(item *BatchedAttributionThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedAttributionThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedAttributionThresholdStore) List() []*BatchedAttributionThreshold {
	return c.Inner.List()
}

func NewCachedBatchedAttributionThresholdStore(inner BatchedAttributionThresholdStore, ttl int, clockValue clock.Clock) BatchedAttributionThresholdStore {
	return &CachedBatchedAttributionThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedAttributionThreshold](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedAttributionThresholdQuery selects batched attribution thresholds. Empty fields match all.
type BatchedAttributionThresholdQuery struct {
	Label       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (b *BatchedAttributionThresholdQuery) Matches(item *BatchedAttributionThreshold) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.Revision < b.MinRevision {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedAttributionThresholdQuery) Apply(items []*BatchedAttributionThreshold) []*BatchedAttributionThreshold {
	matched := collections.Filter(items, func(candidate *BatchedAttributionThreshold) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedAttributionThresholds(store BatchedAttributionThresholdStore, query *BatchedAttributionThresholdQuery) []*BatchedAttributionThreshold {
	return query.Apply(store.List())
}

// BatchedAttributionThresholdModifier is one step of the batched attribution threshold calculation.
type BatchedAttributionThresholdModifier interface {
	Describe() string
	Adjust(item *BatchedAttributionThreshold, value float64) float64
}

type RoundingBatchedAttributionThresholdAdjuster struct {
	Step float64
}

var _ BatchedAttributionThresholdModifier = (*RoundingBatchedAttributionThresholdAdjuster)(nil)

func (r *RoundingBatchedAttributionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedAttributionThresholdAdjuster) Adjust(item *BatchedAttributionThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapBatchedAttributionThresholdAdjuster struct {
	Cap float64
}

var _ BatchedAttributionThresholdModifier = (*CapBatchedAttributionThresholdAdjuster)(nil)

func (c *CapBatchedAttributionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBatchedAttributionThresholdAdjuster) Adjust(item *BatchedAttributionThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedBatchedAttributionThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BatchedAttributionThresholdModifier = (*FlaggedBatchedAttributionThresholdAdjuster)(nil)

func (f *FlaggedBatchedAttributionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBatchedAttributionThresholdAdjuster) Adjust(item *BatchedAttributionThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumBatchedAttributionThresholdAdjuster struct {
	Minimum float64
}

var _ BatchedAttributionThresholdModifier = (*MinimumBatchedAttributionThresholdAdjuster)(nil)

func (m *MinimumBatchedAttributionThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedAttributionThresholdAdjuster) Adjust(item *BatchedAttributionThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BatchedAttributionThresholdEngine runs the batched attribution threshold steps in order and keeps a trace
// of each.
type BatchedAttributionThresholdEngine struct {
	Steps   []BatchedAttributionThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedAttributionThresholdEngine) Run(item *BatchedAttributionThreshold) float64 {
	current := item.ProjectedVolume()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BatchedAttributionThresholdEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedAttributionThresholdEngine) EvaluateAll(items []*BatchedAttributionThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBatchedAttributionThresholdEngine(flagsValue *flags.Registry) *BatchedAttributionThresholdEngine {
	return &BatchedAttributionThresholdEngine{
		Steps: []BatchedAttributionThresholdModifier{
			&RoundingBatchedAttributionThresholdAdjuster{Step: 0.1},
			&CapBatchedAttributionThresholdAdjuster{Cap: 30916.0},
			&FlaggedBatchedAttributionThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "batched-attribution-threshold-strict",
				Percent: 5.7,
			},
			&MinimumBatchedAttributionThresholdAdjuster{Minimum: 46.6},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 78668.3,
	}
}

func BatchedAttributionThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.78
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BatchedAttributionThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func BatchedAttributionThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeBatchedAttributionThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
