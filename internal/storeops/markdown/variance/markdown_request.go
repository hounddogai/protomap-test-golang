package variance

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

// MarkdownRequestStatus where a markdown request is in its life cycle.
type MarkdownRequestStatus string

const (
	MarkdownRequestStatusOpen     MarkdownRequestStatus = "open"
	MarkdownRequestStatusInReview MarkdownRequestStatus = "in_review"
	MarkdownRequestStatusResolved MarkdownRequestStatus = "resolved"
	MarkdownRequestStatusReopened MarkdownRequestStatus = "reopened"
	MarkdownRequestStatusArchived MarkdownRequestStatus = "archived"
)

// MarkdownRequest is a markdown request. Its code is unique within a tenant.
type MarkdownRequest struct {
	Code            string
	Title           string
	Budget          float64
	Minimum         float64
	ListPrice       float64
	Discount        float64
	BatchSize       int
	DurationMinutes int
	Status          MarkdownRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownRequest) IsTerminal() bool {
	switch m.Status {
	case MarkdownRequestStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownRequest) CanMoveTo(next MarkdownRequestStatus) bool {
	switch m.Status {
	case MarkdownRequestStatusOpen:
		return next == MarkdownRequestStatusArchived
	case MarkdownRequestStatusInReview:
		switch next {
		case MarkdownRequestStatusReopened, MarkdownRequestStatusArchived:
			return true
		}
		return false
	case MarkdownRequestStatusResolved:
		return next == MarkdownRequestStatusReopened || next == MarkdownRequestStatusArchived
	case MarkdownRequestStatusReopened:
		switch next {
		case MarkdownRequestStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownRequest) MoveTo(next MarkdownRequestStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown request %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownRequest) Label() string {
	return fmt.Sprintf("%v %v", "markdown request", m.Code)
}

func (m *MarkdownRequest) NetValue() float64 {
	return math.Round((m.Budget-float64(m.BatchSize))*100) / 100
}

func (m *MarkdownRequest) Copy() *MarkdownRequest {
	return &MarkdownRequest{
		Code:            m.Code,
		Title:           m.Title,
		Budget:          m.Budget,
		Minimum:         m.Minimum,
		ListPrice:       m.ListPrice,
		Discount:        m.Discount,
		BatchSize:       m.BatchSize,
		DurationMinutes: m.DurationMinutes,
		Status:          m.Status,
	}
}

func (m *MarkdownRequest) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewMarkdownRequest starts a markdown request in status open.
func NewMarkdownRequest(code string, title string) *MarkdownRequest {
	return &MarkdownRequest{
		Code:            code,
		Title:           title,
		Budget:          0.0,
		Minimum:         0.0,
		ListPrice:       0.0,
		Discount:        0.0,
		BatchSize:       0,
		DurationMinutes: 0,
		Status:          MarkdownRequestStatusOpen,
	}
}

// MarkdownRequestStore keeps markdown requests by code.
type MarkdownRequestStore interface {
	Find(code string) (*MarkdownRequest, bool)
	Save(item *MarkdownRequest)
	Remove(code string) bool
	List() []*MarkdownRequest
}

// MemoryMarkdownRequestStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownRequestStore struct {
	Items map[string]*MarkdownRequest
	Order []string
}

var _ MarkdownRequestStore = (*MemoryMarkdownRequestStore)(nil)

func (m *MemoryMarkdownRequestStore) Find(code string) (*MarkdownRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownRequestStore) Save(item *MarkdownRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownRequestStore) Remove(code string) bool {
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

func (m *MemoryMarkdownRequestStore) List() []*MarkdownRequest {
	out := []*MarkdownRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownRequestStore() MarkdownRequestStore {
	return &MemoryMarkdownRequestStore{Items: map[string]*MarkdownRequest{}, Order: []string{}}
}

// CachedMarkdownRequestStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownRequestStore struct {
	Inner  MarkdownRequestStore
	Cache  *cache.TTLCache[*MarkdownRequest]
	Hits   int
	Misses int
}

var _ MarkdownRequestStore = (*CachedMarkdownRequestStore)(nil)

func (c *CachedMarkdownRequestStore) Find(code string) (*MarkdownRequest, bool) {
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

func (c *CachedMarkdownRequestStore) Save(item *MarkdownRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownRequestStore) List() []*MarkdownRequest {
	return c.Inner.List()
}

func NewCachedMarkdownRequestStore(inner MarkdownRequestStore, ttl int, clockValue clock.Clock) MarkdownRequestStore {
	return &CachedMarkdownRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownRequestQuery selects markdown requests. Empty fields match all.
type MarkdownRequestQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (m *MarkdownRequestQuery) Matches(item *MarkdownRequest) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.Budget < m.MinBudget {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownRequestQuery) Apply(items []*MarkdownRequest) []*MarkdownRequest {
	matched := collections.Filter(items, func(candidate *MarkdownRequest) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownRequests(store MarkdownRequestStore, query *MarkdownRequestQuery) []*MarkdownRequest {
	return query.Apply(store.List())
}

// MarkdownRequestAdjuster is one step of the markdown request calculation.
type MarkdownRequestAdjuster interface {
	Describe() string
	Adjust(item *MarkdownRequest, value float64) float64
}

type RoundingMarkdownRequestAdjuster struct {
	Step float64
}

var _ MarkdownRequestAdjuster = (*RoundingMarkdownRequestAdjuster)(nil)

func (r *RoundingMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownRequestAdjuster) Adjust(item *MarkdownRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MarkdownRequestBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownRequestAdjuster = (*MarkdownRequestBatchSizeOffsetAdjuster)(nil)

func (m *MarkdownRequestBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", m.Weight)
}

func (m *MarkdownRequestBatchSizeOffsetAdjuster) Adjust(item *MarkdownRequest, value float64) float64 {
	return value + float64(item.BatchSize)*m.Weight
}

type TieredMarkdownRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ MarkdownRequestAdjuster = (*TieredMarkdownRequestAdjuster)(nil)

func (tmra *TieredMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmra.Bounds))
}

func (tmra *TieredMarkdownRequestAdjuster) Adjust(item *MarkdownRequest, value float64) float64 {
	for index := range len(tmra.Bounds) {
		if value <= tmra.Bounds[index] && index < len(tmra.Rates) {
			return value * tmra.Rates[index]
		}
	}
	return value
}

type MinimumMarkdownRequestAdjuster struct {
	Minimum float64
}

var _ MarkdownRequestAdjuster = (*MinimumMarkdownRequestAdjuster)(nil)

func (m *MinimumMarkdownRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownRequestAdjuster) Adjust(item *MarkdownRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// MarkdownRequestEngine runs the markdown request steps in order and keeps a trace of each.
type MarkdownRequestEngine struct {
	Steps   []MarkdownRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownRequestEngine) Evaluate(item *MarkdownRequest) float64 {
	current := item.NetValue()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *MarkdownRequestEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownRequestEngine) EvaluateAll(items []*MarkdownRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultMarkdownRequestEngine() *MarkdownRequestEngine {
	return &MarkdownRequestEngine{
		Steps: []MarkdownRequestAdjuster{
			&RoundingMarkdownRequestAdjuster{Step: 5.0},
			&MarkdownRequestBatchSizeOffsetAdjuster{Weight: 0.85},
			&TieredMarkdownRequestAdjuster{
				Bounds: []float64{3189.0, 3640.0, 4819.0, 5403.0},
				Rates:  []float64{1.18, 0.99, 1.06, 0.95},
			},
			&MinimumMarkdownRequestAdjuster{Minimum: 49.1},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 90660.1,
	}
}

// ClassifyMarkdownRequest names the band a markdown request score falls in.
func ClassifyMarkdownRequest(score float64) string {
	if score < 7.2 {
		return "elevated"
	}
	if score < 45.2 {
		return "watch"
	}
	if score < 57.6 {
		return "ok"
	}
	return "low"
}

// MarkdownRequestBudgetFit counts how many amounts fit in a budget of 87824.0, in order.
func MarkdownRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87824.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MarkdownRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MarkdownRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
