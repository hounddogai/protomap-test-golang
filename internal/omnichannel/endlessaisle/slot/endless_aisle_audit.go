package slot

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

// EndlessAisleAuditStatus where a endless aisle audit is in its life cycle.
type EndlessAisleAuditStatus string

const (
	EndlessAisleAuditStatusIdle     EndlessAisleAuditStatus = "idle"
	EndlessAisleAuditStatusWarming  EndlessAisleAuditStatus = "warming"
	EndlessAisleAuditStatusReady    EndlessAisleAuditStatus = "ready"
	EndlessAisleAuditStatusDraining EndlessAisleAuditStatus = "draining"
	EndlessAisleAuditStatusStopped  EndlessAisleAuditStatus = "stopped"
)

// EndlessAisleAudit is the record of a endless aisle audit and its current status.
type EndlessAisleAudit struct {
	Code       string
	Title      string
	Minimum    float64
	Sequence   int
	Rate       float64
	Locale     string
	FloorValue float64
	Ceiling    float64
	GraceDays  int
	Status     EndlessAisleAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleAudit) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleAuditStatusStopped:
		return true
	}
	return false
}

func (e *EndlessAisleAudit) CanMoveTo(next EndlessAisleAuditStatus) bool {
	switch e.Status {
	case EndlessAisleAuditStatusIdle:
		return next == EndlessAisleAuditStatusWarming || next == EndlessAisleAuditStatusReady
	case EndlessAisleAuditStatusWarming:
		return next == EndlessAisleAuditStatusReady
	case EndlessAisleAuditStatusReady:
		return next == EndlessAisleAuditStatusDraining || next == EndlessAisleAuditStatusStopped
	case EndlessAisleAuditStatusDraining:
		switch next {
		case EndlessAisleAuditStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleAudit) MoveTo(next EndlessAisleAuditStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle audit %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleAudit) Label() string {
	return fmt.Sprintf("%v: %v", e.Code, e.Title)
}

func (e *EndlessAisleAudit) AdjustedVolume() float64 {
	return math.Round((e.Ceiling+e.Rate)*100) / 100
}

func (e *EndlessAisleAudit) Copy() *EndlessAisleAudit {
	return &EndlessAisleAudit{
		Code:       e.Code,
		Title:      e.Title,
		Minimum:    e.Minimum,
		Sequence:   e.Sequence,
		Rate:       e.Rate,
		Locale:     e.Locale,
		FloorValue: e.FloorValue,
		Ceiling:    e.Ceiling,
		GraceDays:  e.GraceDays,
		Status:     e.Status,
	}
}

func (e *EndlessAisleAudit) GroupKey() string {
	return text.Normalize(e.Locale)
}

// NewEndlessAisleAudit starts a endless aisle audit in status idle.
func NewEndlessAisleAudit(code string, title string) *EndlessAisleAudit {
	return &EndlessAisleAudit{
		Code:       code,
		Title:      title,
		Minimum:    0.0,
		Sequence:   0,
		Rate:       0.0,
		Locale:     "",
		FloorValue: 0.0,
		Ceiling:    0.0,
		GraceDays:  0,
		Status:     EndlessAisleAuditStatusIdle,
	}
}

// EndlessAisleAuditStore keeps endless aisle audits by code.
type EndlessAisleAuditStore interface {
	Find(code string) (*EndlessAisleAudit, bool)
	Save(item *EndlessAisleAudit)
	Remove(code string) bool
	List() []*EndlessAisleAudit
}

// MemoryEndlessAisleAuditStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleAuditStore struct {
	Items map[string]*EndlessAisleAudit
	Order []string
}

var _ EndlessAisleAuditStore = (*MemoryEndlessAisleAuditStore)(nil)

func (m *MemoryEndlessAisleAuditStore) Find(code string) (*EndlessAisleAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleAuditStore) Save(item *EndlessAisleAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleAuditStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleAuditStore) List() []*EndlessAisleAudit {
	out := []*EndlessAisleAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleAuditStore() EndlessAisleAuditStore {
	return &MemoryEndlessAisleAuditStore{Items: map[string]*EndlessAisleAudit{}, Order: []string{}}
}

// CachedEndlessAisleAuditStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleAuditStore struct {
	Inner  EndlessAisleAuditStore
	Cache  *cache.TTLCache[*EndlessAisleAudit]
	Hits   int
	Misses int
}

var _ EndlessAisleAuditStore = (*CachedEndlessAisleAuditStore)(nil)

func (c *CachedEndlessAisleAuditStore) Find(code string) (*EndlessAisleAudit, bool) {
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

func (c *CachedEndlessAisleAuditStore) Save(item *EndlessAisleAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleAuditStore) List() []*EndlessAisleAudit {
	return c.Inner.List()
}

func NewCachedEndlessAisleAuditStore(inner EndlessAisleAuditStore, ttl int, clockValue clock.Clock) EndlessAisleAuditStore {
	return &CachedEndlessAisleAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleAuditQuery selects endless aisle audits. Empty fields match all.
type EndlessAisleAuditQuery struct {
	Locale   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (e *EndlessAisleAuditQuery) Matches(item *EndlessAisleAudit) bool {
	if e.Locale != "" && text.Normalize(item.Locale) != text.Normalize(e.Locale) {
		return false
	}
	if item.Rate < e.MinRate {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleAuditQuery) Apply(items []*EndlessAisleAudit) []*EndlessAisleAudit {
	matched := collections.Filter(items, func(candidate *EndlessAisleAudit) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleAudits(store EndlessAisleAuditStore, query *EndlessAisleAuditQuery) []*EndlessAisleAudit {
	return query.Apply(store.List())
}

// EndlessAisleAuditAdjuster is one step of the endless aisle audit calculation.
type EndlessAisleAuditAdjuster interface {
	Describe() string
	Adjust(item *EndlessAisleAudit, value float64) float64
}

type RoundingEndlessAisleAuditAdjuster struct {
	Step float64
}

var _ EndlessAisleAuditAdjuster = (*RoundingEndlessAisleAuditAdjuster)(nil)

func (r *RoundingEndlessAisleAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingEndlessAisleAuditAdjuster) Adjust(item *EndlessAisleAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LocaleEndlessAisleAuditAdjuster struct {
	Factors map[string]float64
}

var _ EndlessAisleAuditAdjuster = (*LocaleEndlessAisleAuditAdjuster)(nil)

func (l *LocaleEndlessAisleAuditAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleEndlessAisleAuditAdjuster) Adjust(item *EndlessAisleAudit, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type EndlessAisleAuditMinimumOffsetAdjuster struct {
	Weight float64
}

var _ EndlessAisleAuditAdjuster = (*EndlessAisleAuditMinimumOffsetAdjuster)(nil)

func (e *EndlessAisleAuditMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", e.Weight)
}

func (e *EndlessAisleAuditMinimumOffsetAdjuster) Adjust(item *EndlessAisleAudit, value float64) float64 {
	return value + item.Minimum*e.Weight
}

// EndlessAisleAuditEngine runs the endless aisle audit steps in order and keeps a trace of each.
type EndlessAisleAuditEngine struct {
	Steps   []EndlessAisleAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (e *EndlessAisleAuditEngine) Run(item *EndlessAisleAudit) float64 {
	current := item.AdjustedVolume()
	e.Trace = []string{}
	for index := range len(e.Steps) {
		step := e.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			e.Trace = append(e.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < e.Floor {
		return e.Floor
	}
	if current > e.Ceiling {
		return e.Ceiling
	}
	return current
}

func (e *EndlessAisleAuditEngine) Explain() string {
	return strings.Join(e.Trace, "\n")
}

func (e *EndlessAisleAuditEngine) EvaluateAll(items []*EndlessAisleAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = e.Run(item)
	}
	return results
}

func DefaultEndlessAisleAuditEngine() *EndlessAisleAuditEngine {
	return &EndlessAisleAuditEngine{
		Steps: []EndlessAisleAuditAdjuster{
			&RoundingEndlessAisleAuditAdjuster{Step: 0.25},
			&LocaleEndlessAisleAuditAdjuster{Factors: map[string]float64{"east": 1.08}},
			&EndlessAisleAuditMinimumOffsetAdjuster{Weight: 1.19},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 50824.3,
	}
}

func EndlessAisleAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.52
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// EndlessAisleAuditBudgetFit counts how many amounts fit in a budget of 23810.0, in order.
func EndlessAisleAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 23810.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeEndlessAisleAudit runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleAudit() int {
	policy := retry.DefaultPolicy("endless-aisle-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
