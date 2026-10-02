package tier

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferSegmentStatus where a transfer segment is in its life cycle.
type TransferSegmentStatus string

const (
	TransferSegmentStatusPlanned    TransferSegmentStatus = "planned"
	TransferSegmentStatusScheduled  TransferSegmentStatus = "scheduled"
	TransferSegmentStatusInProgress TransferSegmentStatus = "in_progress"
	TransferSegmentStatusCompleted  TransferSegmentStatus = "completed"
	TransferSegmentStatusCancelled  TransferSegmentStatus = "cancelled"
)

// TransferSegment is a transfer segment as the transfer team keeps it.
type TransferSegment struct {
	Code     string
	Label    string
	Approved bool
	Capacity int
	Attempts int
	TaxCode  string
	Status   TransferSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ts *TransferSegment) IsTerminal() bool {
	switch ts.Status {
	case TransferSegmentStatusCancelled:
		return true
	}
	return false
}

func (ts *TransferSegment) CanMoveTo(next TransferSegmentStatus) bool {
	switch ts.Status {
	case TransferSegmentStatusPlanned:
		return next == TransferSegmentStatusCompleted
	case TransferSegmentStatusScheduled:
		return next == TransferSegmentStatusInProgress || next == TransferSegmentStatusCompleted
	case TransferSegmentStatusInProgress:
		switch next {
		case TransferSegmentStatusCompleted:
			return true
		}
		return false
	case TransferSegmentStatusCompleted:
		switch next {
		case TransferSegmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (ts *TransferSegment) MoveTo(next TransferSegmentStatus) error {
	if !ts.CanMoveTo(next) {
		return fmt.Errorf("transfer segment %v cannot move from %v to %v", ts.Code, ts.Status, next)
	}
	ts.Status = next
	return nil
}

func (ts *TransferSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "transfer segment", ts.Code)
}

func (ts *TransferSegment) ProjectedValue() float64 {
	return math.Round(float64(ts.Capacity)*float64(ts.Attempts)*100) / 100
}

func (ts *TransferSegment) Copy() *TransferSegment {
	return &TransferSegment{
		Code:     ts.Code,
		Label:    ts.Label,
		Approved: ts.Approved,
		Capacity: ts.Capacity,
		Attempts: ts.Attempts,
		TaxCode:  ts.TaxCode,
		Status:   ts.Status,
	}
}

func (ts *TransferSegment) GroupKey() string {
	return text.Normalize(ts.Label)
}

// NewTransferSegment starts a transfer segment in status planned.
func NewTransferSegment(code string, label string) *TransferSegment {
	return &TransferSegment{
		Code:     code,
		Label:    label,
		Approved: false,
		Capacity: 0,
		Attempts: 0,
		TaxCode:  "",
		Status:   TransferSegmentStatusPlanned,
	}
}

// TransferSegmentStore keeps transfer segments by code.
type TransferSegmentStore interface {
	Find(code string) (*TransferSegment, bool)
	Save(item *TransferSegment)
	Remove(code string) bool
	List() []*TransferSegment
}

// MemoryTransferSegmentStore keeps records in memory, in the order they were first saved.
type MemoryTransferSegmentStore struct {
	Items map[string]*TransferSegment
	Order []string
}

var _ TransferSegmentStore = (*MemoryTransferSegmentStore)(nil)

func (m *MemoryTransferSegmentStore) Find(code string) (*TransferSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTransferSegmentStore) Save(item *TransferSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTransferSegmentStore) Remove(code string) bool {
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

func (m *MemoryTransferSegmentStore) List() []*TransferSegment {
	out := []*TransferSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTransferSegmentStore() TransferSegmentStore {
	return &MemoryTransferSegmentStore{Items: map[string]*TransferSegment{}, Order: []string{}}
}

// CachedTransferSegmentStore serves reads from a short-lived cache in front of another store.
type CachedTransferSegmentStore struct {
	Inner  TransferSegmentStore
	Cache  *cache.TTLCache[*TransferSegment]
	Hits   int
	Misses int
}

var _ TransferSegmentStore = (*CachedTransferSegmentStore)(nil)

func (c *CachedTransferSegmentStore) Find(code string) (*TransferSegment, bool) {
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

func (c *CachedTransferSegmentStore) Save(item *TransferSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTransferSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTransferSegmentStore) List() []*TransferSegment {
	return c.Inner.List()
}

func NewCachedTransferSegmentStore(inner TransferSegmentStore, ttl int, clockValue clock.Clock) TransferSegmentStore {
	return &CachedTransferSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TransferSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TransferSegmentQuery selects transfer segments. Empty fields match all.
type TransferSegmentQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (tsq *TransferSegmentQuery) Matches(item *TransferSegment) bool {
	if tsq.Label != "" && text.Normalize(item.Label) != text.Normalize(tsq.Label) {
		return false
	}
	if item.Attempts < tsq.MinAttempts {
		return false
	}
	if len(tsq.Statuses) > 0 && !slices.Contains(tsq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsq *TransferSegmentQuery) Apply(items []*TransferSegment) []*TransferSegment {
	matched := collections.Filter(items, func(candidate *TransferSegment) bool { return tsq.Matches(candidate) })
	if tsq.Limit > 0 && len(matched) > tsq.Limit {
		return collections.Take(matched, tsq.Limit)
	}
	return matched
}

func FindTransferSegments(store TransferSegmentStore, query *TransferSegmentQuery) []*TransferSegment {
	return query.Apply(store.List())
}

// TransferSegmentModifier is one step of the transfer segment calculation.
type TransferSegmentModifier interface {
	Describe() string
	Adjust(item *TransferSegment, value float64) float64
}

type CapTransferSegmentAdjuster struct {
	Cap float64
}

var _ TransferSegmentModifier = (*CapTransferSegmentAdjuster)(nil)

func (c *CapTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTransferSegmentAdjuster) Adjust(item *TransferSegment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentTransferSegmentAdjuster struct {
	Percent float64
}

var _ TransferSegmentModifier = (*PercentTransferSegmentAdjuster)(nil)

func (p *PercentTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTransferSegmentAdjuster) Adjust(item *TransferSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumTransferSegmentAdjuster struct {
	Minimum float64
}

var _ TransferSegmentModifier = (*MinimumTransferSegmentAdjuster)(nil)

func (m *MinimumTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTransferSegmentAdjuster) Adjust(item *TransferSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTransferSegmentAdjuster struct {
	Step float64
}

var _ TransferSegmentModifier = (*RoundingTransferSegmentAdjuster)(nil)

func (r *RoundingTransferSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTransferSegmentAdjuster) Adjust(item *TransferSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TransferSegmentCapacityOffsetAdjuster struct {
	Weight float64
}

var _ TransferSegmentModifier = (*TransferSegmentCapacityOffsetAdjuster)(nil)

func (tscoa *TransferSegmentCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", tscoa.Weight)
}

func (tscoa *TransferSegmentCapacityOffsetAdjuster) Adjust(item *TransferSegment, value float64) float64 {
	return value + float64(item.Capacity)*tscoa.Weight
}

// TransferSegmentEngine runs the transfer segment steps in order and keeps a trace of each.
type TransferSegmentEngine struct {
	Steps   []TransferSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tse *TransferSegmentEngine) Price(item *TransferSegment) float64 {
	current := item.ProjectedValue()
	tse.Trace = []string{}
	for index := range len(tse.Steps) {
		step := tse.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tse.Trace = append(tse.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tse.Floor {
		return tse.Floor
	}
	if current > tse.Ceiling {
		return tse.Ceiling
	}
	return current
}

func (tse *TransferSegmentEngine) Explain() string {
	return strings.Join(tse.Trace, "\n")
}

func (tse *TransferSegmentEngine) EvaluateAll(items []*TransferSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tse.Price(item)
	}
	return results
}

func DefaultTransferSegmentEngine() *TransferSegmentEngine {
	return &TransferSegmentEngine{
		Steps: []TransferSegmentModifier{
			&CapTransferSegmentAdjuster{Cap: 3090.0},
			&PercentTransferSegmentAdjuster{Percent: 15.6},
			&MinimumTransferSegmentAdjuster{Minimum: 18.7},
			&RoundingTransferSegmentAdjuster{Step: 0.1},
			&TransferSegmentCapacityOffsetAdjuster{Weight: 1.63},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 11839.3,
	}
}

func TransferSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// TransferSegmentBudgetFit counts how many amounts fit in a budget of 29297.0, in order.
func TransferSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29297.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeTransferSegmentCode puts a transfer segment code in its canonical TS- form.
func NormalizeTransferSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TS-") {
		return clean
	}
	return fmt.Sprintf("TS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TransferSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
