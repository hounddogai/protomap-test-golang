// Package checkpoint holds the lookbook checkpoint records of clienteling's lookbook work, and the rules,
// stores, and calculations around them.
package checkpoint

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookCheckpointStatus where a lookbook checkpoint is in its life cycle.
type LookbookCheckpointStatus string

const (
	LookbookCheckpointStatusNew     LookbookCheckpointStatus = "new"
	LookbookCheckpointStatusQueued  LookbookCheckpointStatus = "queued"
	LookbookCheckpointStatusRunning LookbookCheckpointStatus = "running"
	LookbookCheckpointStatusDone    LookbookCheckpointStatus = "done"
	LookbookCheckpointStatusFailed  LookbookCheckpointStatus = "failed"
)

// LookbookCheckpoint is one lookbook checkpoint, with what the planners need to act on it.
type LookbookCheckpoint struct {
	Code         string
	Label        string
	ExternalRef  string
	Discount     float64
	Name         string
	Pinned       bool
	WindowDays   int
	ReorderPoint int
	Status       LookbookCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookCheckpoint) IsTerminal() bool {
	switch l.Status {
	case LookbookCheckpointStatusFailed:
		return true
	}
	return false
}

func (l *LookbookCheckpoint) CanMoveTo(next LookbookCheckpointStatus) bool {
	switch l.Status {
	case LookbookCheckpointStatusNew:
		switch next {
		case LookbookCheckpointStatusQueued, LookbookCheckpointStatusFailed:
			return true
		}
		return false
	case LookbookCheckpointStatusQueued:
		switch next {
		case LookbookCheckpointStatusRunning, LookbookCheckpointStatusDone:
			return true
		}
		return false
	case LookbookCheckpointStatusRunning:
		return next == LookbookCheckpointStatusDone || next == LookbookCheckpointStatusFailed
	case LookbookCheckpointStatusDone:
		switch next {
		case LookbookCheckpointStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookCheckpoint) MoveTo(next LookbookCheckpointStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook checkpoint %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Label)
}

func (l *LookbookCheckpoint) EffectiveLoad() float64 {
	return math.Round((float64(l.ReorderPoint)-float64(l.WindowDays))*100) / 100
}

func (l *LookbookCheckpoint) Copy() *LookbookCheckpoint {
	return &LookbookCheckpoint{
		Code:         l.Code,
		Label:        l.Label,
		ExternalRef:  l.ExternalRef,
		Discount:     l.Discount,
		Name:         l.Name,
		Pinned:       l.Pinned,
		WindowDays:   l.WindowDays,
		ReorderPoint: l.ReorderPoint,
		Status:       l.Status,
	}
}

func (l *LookbookCheckpoint) GroupKey() string {
	return text.Normalize(l.Label)
}

// NewLookbookCheckpoint starts a lookbook checkpoint in status new.
func NewLookbookCheckpoint(code string, label string) *LookbookCheckpoint {
	return &LookbookCheckpoint{
		Code:         code,
		Label:        label,
		ExternalRef:  "",
		Discount:     0.0,
		Name:         "",
		Pinned:       false,
		WindowDays:   0,
		ReorderPoint: 0,
		Status:       LookbookCheckpointStatusNew,
	}
}

// LookbookCheckpointStore keeps lookbook checkpoints by code.
type LookbookCheckpointStore interface {
	Find(code string) (*LookbookCheckpoint, bool)
	Save(item *LookbookCheckpoint)
	Remove(code string) bool
	List() []*LookbookCheckpoint
}

// MemoryLookbookCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryLookbookCheckpointStore struct {
	Items map[string]*LookbookCheckpoint
	Order []string
}

var _ LookbookCheckpointStore = (*MemoryLookbookCheckpointStore)(nil)

func (m *MemoryLookbookCheckpointStore) Find(code string) (*LookbookCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookCheckpointStore) Save(item *LookbookCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookCheckpointStore) Remove(code string) bool {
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

func (m *MemoryLookbookCheckpointStore) List() []*LookbookCheckpoint {
	out := []*LookbookCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookCheckpointStore() LookbookCheckpointStore {
	return &MemoryLookbookCheckpointStore{Items: map[string]*LookbookCheckpoint{}, Order: []string{}}
}

// CachedLookbookCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedLookbookCheckpointStore struct {
	Inner  LookbookCheckpointStore
	Cache  *cache.TTLCache[*LookbookCheckpoint]
	Hits   int
	Misses int
}

var _ LookbookCheckpointStore = (*CachedLookbookCheckpointStore)(nil)

func (c *CachedLookbookCheckpointStore) Find(code string) (*LookbookCheckpoint, bool) {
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

func (c *CachedLookbookCheckpointStore) Save(item *LookbookCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookCheckpointStore) List() []*LookbookCheckpoint {
	return c.Inner.List()
}

func NewCachedLookbookCheckpointStore(inner LookbookCheckpointStore, ttl int, clockValue clock.Clock) LookbookCheckpointStore {
	return &CachedLookbookCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookCheckpointQuery selects lookbook checkpoints. Empty fields match all.
type LookbookCheckpointQuery struct {
	Label           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (l *LookbookCheckpointQuery) Matches(item *LookbookCheckpoint) bool {
	if l.Label != "" && text.Normalize(item.Label) != text.Normalize(l.Label) {
		return false
	}
	if item.ReorderPoint < l.MinReorderPoint {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookCheckpointQuery) Apply(items []*LookbookCheckpoint) []*LookbookCheckpoint {
	matched := collections.Filter(items, func(candidate *LookbookCheckpoint) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookCheckpoints(store LookbookCheckpointStore, query *LookbookCheckpointQuery) []*LookbookCheckpoint {
	return query.Apply(store.List())
}

// LookbookCheckpointFactor is one step of the lookbook checkpoint calculation.
type LookbookCheckpointFactor interface {
	Describe() string
	Adjust(item *LookbookCheckpoint, value float64) float64
}

type RoundingLookbookCheckpointAdjuster struct {
	Step float64
}

var _ LookbookCheckpointFactor = (*RoundingLookbookCheckpointAdjuster)(nil)

func (r *RoundingLookbookCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookCheckpointAdjuster) Adjust(item *LookbookCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LookbookCheckpointReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ LookbookCheckpointFactor = (*LookbookCheckpointReorderPointOffsetAdjuster)(nil)

func (l *LookbookCheckpointReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", l.Weight)
}

func (l *LookbookCheckpointReorderPointOffsetAdjuster) Adjust(item *LookbookCheckpoint, value float64) float64 {
	return value + float64(item.ReorderPoint)*l.Weight
}

type CapLookbookCheckpointAdjuster struct {
	Cap float64
}

var _ LookbookCheckpointFactor = (*CapLookbookCheckpointAdjuster)(nil)

func (c *CapLookbookCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookCheckpointAdjuster) Adjust(item *LookbookCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type TieredLookbookCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LookbookCheckpointFactor = (*TieredLookbookCheckpointAdjuster)(nil)

func (tlca *TieredLookbookCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlca.Bounds))
}

func (tlca *TieredLookbookCheckpointAdjuster) Adjust(item *LookbookCheckpoint, value float64) float64 {
	for index := range len(tlca.Bounds) {
		if value <= tlca.Bounds[index] && index < len(tlca.Rates) {
			return value * tlca.Rates[index]
		}
	}
	return value
}

type FlaggedLookbookCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookCheckpointFactor = (*FlaggedLookbookCheckpointAdjuster)(nil)

func (f *FlaggedLookbookCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookCheckpointAdjuster) Adjust(item *LookbookCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LookbookCheckpointEngine runs the lookbook checkpoint steps in order and keeps a trace of each.
type LookbookCheckpointEngine struct {
	Steps   []LookbookCheckpointFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookCheckpointEngine) Compute(item *LookbookCheckpoint) float64 {
	current := item.EffectiveLoad()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookCheckpointEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookCheckpointEngine) EvaluateAll(items []*LookbookCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLookbookCheckpointEngine(flagsValue *flags.Registry) *LookbookCheckpointEngine {
	return &LookbookCheckpointEngine{
		Steps: []LookbookCheckpointFactor{
			&RoundingLookbookCheckpointAdjuster{Step: 0.1},
			&LookbookCheckpointReorderPointOffsetAdjuster{Weight: 1.78},
			&CapLookbookCheckpointAdjuster{Cap: 14259.0},
			&TieredLookbookCheckpointAdjuster{Bounds: []float64{1809.0, 3830.0}, Rates: []float64{0.97, 0.93}},
			&FlaggedLookbookCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "lookbook-checkpoint-lenient",
				Percent: 1.8,
			},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 16661.6,
	}
}

// LookbookCheckpointBudgetFit counts how many amounts fit in a budget of 35438.0, in order.
func LookbookCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 35438.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeLookbookCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeLookbookCheckpoint() int {
	policy := retry.DefaultPolicy("lookbook-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeLookbookCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
