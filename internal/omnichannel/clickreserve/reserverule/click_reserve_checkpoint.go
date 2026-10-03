package reserverule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveCheckpointStatus where a click reserve checkpoint is in its life cycle.
type ClickReserveCheckpointStatus string

const (
	ClickReserveCheckpointStatusRequested ClickReserveCheckpointStatus = "requested"
	ClickReserveCheckpointStatusGranted   ClickReserveCheckpointStatus = "granted"
	ClickReserveCheckpointStatusRevoked   ClickReserveCheckpointStatus = "revoked"
	ClickReserveCheckpointStatusExpired   ClickReserveCheckpointStatus = "expired"
)

// ClickReserveCheckpoint is a click reserve checkpoint. Its code is unique within a tenant.
type ClickReserveCheckpoint struct {
	Code      string
	Label     string
	Summary   string
	Sequence  int
	Budget    float64
	GraceDays int
	ExpiresAt int
	Status    ClickReserveCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveCheckpoint) IsTerminal() bool {
	switch c.Status {
	case ClickReserveCheckpointStatusExpired:
		return true
	}
	return false
}

func (c *ClickReserveCheckpoint) CanMoveTo(next ClickReserveCheckpointStatus) bool {
	switch c.Status {
	case ClickReserveCheckpointStatusRequested:
		switch next {
		case ClickReserveCheckpointStatusGranted, ClickReserveCheckpointStatusExpired:
			return true
		}
		return false
	case ClickReserveCheckpointStatusGranted:
		switch next {
		case ClickReserveCheckpointStatusExpired:
			return true
		}
		return false
	case ClickReserveCheckpointStatusRevoked:
		switch next {
		case ClickReserveCheckpointStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveCheckpoint) MoveTo(next ClickReserveCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "click reserve checkpoint", c.Code)
}

func (c *ClickReserveCheckpoint) NetExposure() float64 {
	return math.Round(c.Budget*float64(c.Sequence)*100) / 100
}

func (c *ClickReserveCheckpoint) Copy() *ClickReserveCheckpoint {
	return &ClickReserveCheckpoint{
		Code:      c.Code,
		Label:     c.Label,
		Summary:   c.Summary,
		Sequence:  c.Sequence,
		Budget:    c.Budget,
		GraceDays: c.GraceDays,
		ExpiresAt: c.ExpiresAt,
		Status:    c.Status,
	}
}

func (c *ClickReserveCheckpoint) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClickReserveCheckpoint starts a click reserve checkpoint in status requested.
func NewClickReserveCheckpoint(code string, label string) *ClickReserveCheckpoint {
	return &ClickReserveCheckpoint{
		Code:      code,
		Label:     label,
		Summary:   "",
		Sequence:  0,
		Budget:    0.0,
		GraceDays: 0,
		ExpiresAt: 0,
		Status:    ClickReserveCheckpointStatusRequested,
	}
}

// ClickReserveCheckpointStore keeps click reserve checkpoints by code.
type ClickReserveCheckpointStore interface {
	Find(code string) (*ClickReserveCheckpoint, bool)
	Save(item *ClickReserveCheckpoint)
	Remove(code string) bool
	List() []*ClickReserveCheckpoint
}

// MemoryClickReserveCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveCheckpointStore struct {
	Items map[string]*ClickReserveCheckpoint
	Order []string
}

var _ ClickReserveCheckpointStore = (*MemoryClickReserveCheckpointStore)(nil)

func (m *MemoryClickReserveCheckpointStore) Find(code string) (*ClickReserveCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveCheckpointStore) Save(item *ClickReserveCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveCheckpointStore) Remove(code string) bool {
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

func (m *MemoryClickReserveCheckpointStore) List() []*ClickReserveCheckpoint {
	out := []*ClickReserveCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveCheckpointStore() ClickReserveCheckpointStore {
	return &MemoryClickReserveCheckpointStore{Items: map[string]*ClickReserveCheckpoint{}, Order: []string{}}
}

// CachedClickReserveCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveCheckpointStore struct {
	Inner  ClickReserveCheckpointStore
	Cache  *cache.TTLCache[*ClickReserveCheckpoint]
	Hits   int
	Misses int
}

var _ ClickReserveCheckpointStore = (*CachedClickReserveCheckpointStore)(nil)

func (c *CachedClickReserveCheckpointStore) Find(code string) (*ClickReserveCheckpoint, bool) {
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

func (c *CachedClickReserveCheckpointStore) Save(item *ClickReserveCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveCheckpointStore) List() []*ClickReserveCheckpoint {
	return c.Inner.List()
}

func NewCachedClickReserveCheckpointStore(inner ClickReserveCheckpointStore, ttl int, clockValue clock.Clock) ClickReserveCheckpointStore {
	return &CachedClickReserveCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveCheckpoint](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveCheckpointQuery selects click reserve checkpoints. Empty fields match all.
type ClickReserveCheckpointQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (c *ClickReserveCheckpointQuery) Matches(item *ClickReserveCheckpoint) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.ExpiresAt < c.MinExpiresAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveCheckpointQuery) Apply(items []*ClickReserveCheckpoint) []*ClickReserveCheckpoint {
	matched := collections.Filter(items, func(candidate *ClickReserveCheckpoint) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveCheckpoints(store ClickReserveCheckpointStore, query *ClickReserveCheckpointQuery) []*ClickReserveCheckpoint {
	return query.Apply(store.List())
}

// ClickReserveCheckpointStep is one step of the click reserve checkpoint calculation.
type ClickReserveCheckpointStep interface {
	Describe() string
	Adjust(item *ClickReserveCheckpoint, value float64) float64
}

type CapClickReserveCheckpointAdjuster struct {
	Cap float64
}

var _ ClickReserveCheckpointStep = (*CapClickReserveCheckpointAdjuster)(nil)

func (c *CapClickReserveCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveCheckpointAdjuster) Adjust(item *ClickReserveCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type PercentClickReserveCheckpointAdjuster struct {
	Percent float64
}

var _ ClickReserveCheckpointStep = (*PercentClickReserveCheckpointAdjuster)(nil)

func (p *PercentClickReserveCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveCheckpointAdjuster) Adjust(item *ClickReserveCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingClickReserveCheckpointAdjuster struct {
	Step float64
}

var _ ClickReserveCheckpointStep = (*RoundingClickReserveCheckpointAdjuster)(nil)

func (r *RoundingClickReserveCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveCheckpointAdjuster) Adjust(item *ClickReserveCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ClickReserveCheckpointEngine runs the click reserve checkpoint steps in order and keeps a trace of each.
type ClickReserveCheckpointEngine struct {
	Steps   []ClickReserveCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveCheckpointEngine) Price(item *ClickReserveCheckpoint) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClickReserveCheckpointEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveCheckpointEngine) EvaluateAll(items []*ClickReserveCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClickReserveCheckpointEngine() *ClickReserveCheckpointEngine {
	return &ClickReserveCheckpointEngine{
		Steps: []ClickReserveCheckpointStep{
			&CapClickReserveCheckpointAdjuster{Cap: 40506.0},
			&PercentClickReserveCheckpointAdjuster{Percent: 0.2},
			&RoundingClickReserveCheckpointAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 10108.0,
	}
}

func MergeClickReserveCheckpointLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyClickReserveCheckpoint names the band a click reserve checkpoint score falls in.
func ClassifyClickReserveCheckpoint(score float64) string {
	if score < 31.6 {
		return "low"
	}
	if score < 32.4 {
		return "high"
	}
	if score < 58.9 {
		return "ok"
	}
	return "minimal"
}

// ClickReserveCheckpointBudgetFit counts how many amounts fit in a budget of 56906.0, in order.
func ClickReserveCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 56906.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeClickReserveCheckpointCode puts a click reserve checkpoint code in its canonical CRC- form.
func NormalizeClickReserveCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRC-") {
		return clean
	}
	return fmt.Sprintf("CRC-%v", strings.ReplaceAll(clean, " ", "-"))
}
