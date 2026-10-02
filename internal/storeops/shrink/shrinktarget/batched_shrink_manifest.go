package shrinktarget

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BatchedShrinkManifestStatus where a batched shrink manifest is in its life cycle.
type BatchedShrinkManifestStatus string

const (
	BatchedShrinkManifestStatusCreated   BatchedShrinkManifestStatus = "created"
	BatchedShrinkManifestStatusValidated BatchedShrinkManifestStatus = "validated"
	BatchedShrinkManifestStatusPublished BatchedShrinkManifestStatus = "published"
	BatchedShrinkManifestStatusRetired   BatchedShrinkManifestStatus = "retired"
)

// BatchedShrinkManifest is a batched shrink manifest. Its code is unique within a tenant.
type BatchedShrinkManifest struct {
	Code     string
	Label    string
	Quantity int
	Tags     []string
	Aisle    string
	StartsAt int
	Maximum  float64
	Status   BatchedShrinkManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedShrinkManifest) IsTerminal() bool {
	switch b.Status {
	case BatchedShrinkManifestStatusRetired:
		return true
	}
	return false
}

func (b *BatchedShrinkManifest) CanMoveTo(next BatchedShrinkManifestStatus) bool {
	switch b.Status {
	case BatchedShrinkManifestStatusCreated:
		switch next {
		case BatchedShrinkManifestStatusValidated:
			return true
		}
		return false
	case BatchedShrinkManifestStatusValidated:
		switch next {
		case BatchedShrinkManifestStatusRetired:
			return true
		}
		return false
	case BatchedShrinkManifestStatusPublished:
		return next == BatchedShrinkManifestStatusRetired
	}
	return false
}

func (b *BatchedShrinkManifest) MoveTo(next BatchedShrinkManifestStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched shrink manifest %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BatchedShrinkManifest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "batched shrink manifest", b.Code)
}

func (b *BatchedShrinkManifest) HasTag(tag string) bool {
	for _, candidate := range b.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (b *BatchedShrinkManifest) NetTotal() float64 {
	return math.Round((float64(b.Quantity)-float64(b.StartsAt))*100) / 100
}

func (b *BatchedShrinkManifest) Copy() *BatchedShrinkManifest {
	return &BatchedShrinkManifest{
		Code:     b.Code,
		Label:    b.Label,
		Quantity: b.Quantity,
		Tags:     b.Tags,
		Aisle:    b.Aisle,
		StartsAt: b.StartsAt,
		Maximum:  b.Maximum,
		Status:   b.Status,
	}
}

func (b *BatchedShrinkManifest) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBatchedShrinkManifest starts a batched shrink manifest in status created.
func NewBatchedShrinkManifest(code string, label string) *BatchedShrinkManifest {
	return &BatchedShrinkManifest{
		Code:     code,
		Label:    label,
		Quantity: 0,
		Tags:     []string{},
		Aisle:    "",
		StartsAt: 0,
		Maximum:  0.0,
		Status:   BatchedShrinkManifestStatusCreated,
	}
}

// BatchedShrinkManifestStore keeps batched shrink manifests by code.
type BatchedShrinkManifestStore interface {
	Find(code string) (*BatchedShrinkManifest, bool)
	Save(item *BatchedShrinkManifest)
	Remove(code string) bool
	List() []*BatchedShrinkManifest
}

// MemoryBatchedShrinkManifestStore keeps records in memory, in the order they were first saved.
type MemoryBatchedShrinkManifestStore struct {
	Items map[string]*BatchedShrinkManifest
	Order []string
}

var _ BatchedShrinkManifestStore = (*MemoryBatchedShrinkManifestStore)(nil)

func (m *MemoryBatchedShrinkManifestStore) Find(code string) (*BatchedShrinkManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedShrinkManifestStore) Save(item *BatchedShrinkManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedShrinkManifestStore) Remove(code string) bool {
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

func (m *MemoryBatchedShrinkManifestStore) List() []*BatchedShrinkManifest {
	out := []*BatchedShrinkManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedShrinkManifestStore() BatchedShrinkManifestStore {
	return &MemoryBatchedShrinkManifestStore{Items: map[string]*BatchedShrinkManifest{}, Order: []string{}}
}

// CachedBatchedShrinkManifestStore serves reads from a short-lived cache in front of another store.
type CachedBatchedShrinkManifestStore struct {
	Inner  BatchedShrinkManifestStore
	Cache  *cache.TTLCache[*BatchedShrinkManifest]
	Hits   int
	Misses int
}

var _ BatchedShrinkManifestStore = (*CachedBatchedShrinkManifestStore)(nil)

func (c *CachedBatchedShrinkManifestStore) Find(code string) (*BatchedShrinkManifest, bool) {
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

func (c *CachedBatchedShrinkManifestStore) Save(item *BatchedShrinkManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedShrinkManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedShrinkManifestStore) List() []*BatchedShrinkManifest {
	return c.Inner.List()
}

func NewCachedBatchedShrinkManifestStore(inner BatchedShrinkManifestStore, ttl int, clockValue clock.Clock) BatchedShrinkManifestStore {
	return &CachedBatchedShrinkManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedShrinkManifest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedShrinkManifestQuery selects batched shrink manifests. Empty fields match all.
type BatchedShrinkManifestQuery struct {
	Label       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (b *BatchedShrinkManifestQuery) Matches(item *BatchedShrinkManifest) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.Quantity < b.MinQuantity {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedShrinkManifestQuery) Apply(items []*BatchedShrinkManifest) []*BatchedShrinkManifest {
	matched := collections.Filter(items, func(candidate *BatchedShrinkManifest) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedShrinkManifests(store BatchedShrinkManifestStore, query *BatchedShrinkManifestQuery) []*BatchedShrinkManifest {
	return query.Apply(store.List())
}

// BatchedShrinkManifestModifier is one step of the batched shrink manifest calculation.
type BatchedShrinkManifestModifier interface {
	Describe() string
	Adjust(item *BatchedShrinkManifest, value float64) float64
}

type BatchedShrinkManifestMaximumOffsetAdjuster struct {
	Weight float64
}

var _ BatchedShrinkManifestModifier = (*BatchedShrinkManifestMaximumOffsetAdjuster)(nil)

func (b *BatchedShrinkManifestMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", b.Weight)
}

func (b *BatchedShrinkManifestMaximumOffsetAdjuster) Adjust(item *BatchedShrinkManifest, value float64) float64 {
	return value + item.Maximum*b.Weight
}

type LabelBatchedShrinkManifestAdjuster struct {
	Factors map[string]float64
}

var _ BatchedShrinkManifestModifier = (*LabelBatchedShrinkManifestAdjuster)(nil)

func (l *LabelBatchedShrinkManifestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelBatchedShrinkManifestAdjuster) Adjust(item *BatchedShrinkManifest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumBatchedShrinkManifestAdjuster struct {
	Minimum float64
}

var _ BatchedShrinkManifestModifier = (*MinimumBatchedShrinkManifestAdjuster)(nil)

func (m *MinimumBatchedShrinkManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBatchedShrinkManifestAdjuster) Adjust(item *BatchedShrinkManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingBatchedShrinkManifestAdjuster struct {
	Step float64
}

var _ BatchedShrinkManifestModifier = (*RoundingBatchedShrinkManifestAdjuster)(nil)

func (r *RoundingBatchedShrinkManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBatchedShrinkManifestAdjuster) Adjust(item *BatchedShrinkManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// BatchedShrinkManifestEngine runs the batched shrink manifest steps in order and keeps a trace of each.
type BatchedShrinkManifestEngine struct {
	Steps   []BatchedShrinkManifestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BatchedShrinkManifestEngine) Evaluate(item *BatchedShrinkManifest) float64 {
	current := item.NetTotal()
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

func (b *BatchedShrinkManifestEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BatchedShrinkManifestEngine) EvaluateAll(items []*BatchedShrinkManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBatchedShrinkManifestEngine() *BatchedShrinkManifestEngine {
	return &BatchedShrinkManifestEngine{
		Steps: []BatchedShrinkManifestModifier{
			&BatchedShrinkManifestMaximumOffsetAdjuster{Weight: 1.26},
			&LabelBatchedShrinkManifestAdjuster{Factors: map[string]float64{"online": 0.93, "east": 0.87}},
			&MinimumBatchedShrinkManifestAdjuster{Minimum: 21.1},
			&RoundingBatchedShrinkManifestAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 67425.9,
	}
}

// BatchedShrinkManifestBudgetFit counts how many amounts fit in a budget of 54241.0, in order.
func BatchedShrinkManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 54241.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeBatchedShrinkManifest runs the default retry policy against a probe that succeeds late.
func ProbeBatchedShrinkManifest() int {
	policy := retry.DefaultPolicy("batched-shrink-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func BatchedShrinkManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
