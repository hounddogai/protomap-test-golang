// Package overrideitem holds the seller tier override records of marketplace's seller tier work, and the
// rules, stores, and calculations around them.
package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierOverrideStatus where a seller tier override is in its life cycle.
type SellerTierOverrideStatus string

const (
	SellerTierOverrideStatusOpen     SellerTierOverrideStatus = "open"
	SellerTierOverrideStatusInReview SellerTierOverrideStatus = "in_review"
	SellerTierOverrideStatusResolved SellerTierOverrideStatus = "resolved"
	SellerTierOverrideStatusReopened SellerTierOverrideStatus = "reopened"
	SellerTierOverrideStatusArchived SellerTierOverrideStatus = "archived"
)

// SellerTierOverride is a seller tier override as the seller tier team keeps it.
type SellerTierOverride struct {
	Code         string
	Name         string
	Summary      string
	Weight       float64
	Retries      int
	ContactEmail string
	ReorderPoint int
	Visible      bool
	Checksum     string
	Currency     string
	CreatedAt    int
	Status       SellerTierOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierOverride) IsTerminal() bool {
	switch s.Status {
	case SellerTierOverrideStatusArchived:
		return true
	}
	return false
}

func (s *SellerTierOverride) CanMoveTo(next SellerTierOverrideStatus) bool {
	switch s.Status {
	case SellerTierOverrideStatusOpen:
		switch next {
		case SellerTierOverrideStatusArchived:
			return true
		}
		return false
	case SellerTierOverrideStatusInReview:
		switch next {
		case SellerTierOverrideStatusReopened:
			return true
		}
		return false
	case SellerTierOverrideStatusResolved:
		return next == SellerTierOverrideStatusReopened
	case SellerTierOverrideStatusReopened:
		switch next {
		case SellerTierOverrideStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierOverride) MoveTo(next SellerTierOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierOverride) Label() string {
	return fmt.Sprintf("%v %v", "seller tier override", s.Code)
}

func (s *SellerTierOverride) NetExposure() float64 {
	return math.Round((float64(s.ReorderPoint)-float64(s.Retries))*100) / 100
}

func (s *SellerTierOverride) Copy() *SellerTierOverride {
	return &SellerTierOverride{
		Code:         s.Code,
		Name:         s.Name,
		Summary:      s.Summary,
		Weight:       s.Weight,
		Retries:      s.Retries,
		ContactEmail: s.ContactEmail,
		ReorderPoint: s.ReorderPoint,
		Visible:      s.Visible,
		Checksum:     s.Checksum,
		Currency:     s.Currency,
		CreatedAt:    s.CreatedAt,
		Status:       s.Status,
	}
}

func (s *SellerTierOverride) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSellerTierOverride starts a seller tier override in status open.
func NewSellerTierOverride(code string, name string) *SellerTierOverride {
	return &SellerTierOverride{
		Code:         code,
		Name:         name,
		Summary:      "",
		Weight:       0.0,
		Retries:      0,
		ContactEmail: "",
		ReorderPoint: 0,
		Visible:      false,
		Checksum:     "",
		Currency:     "",
		CreatedAt:    0,
		Status:       SellerTierOverrideStatusOpen,
	}
}

// SellerTierOverrideStore keeps seller tier overrides by code.
type SellerTierOverrideStore interface {
	Find(code string) (*SellerTierOverride, bool)
	Save(item *SellerTierOverride)
	Remove(code string) bool
	List() []*SellerTierOverride
}

// MemorySellerTierOverrideStore keeps records in memory, in the order they were first saved.
type MemorySellerTierOverrideStore struct {
	Items map[string]*SellerTierOverride
	Order []string
}

var _ SellerTierOverrideStore = (*MemorySellerTierOverrideStore)(nil)

func (m *MemorySellerTierOverrideStore) Find(code string) (*SellerTierOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierOverrideStore) Save(item *SellerTierOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierOverrideStore) Remove(code string) bool {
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

func (m *MemorySellerTierOverrideStore) List() []*SellerTierOverride {
	out := []*SellerTierOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierOverrideStore() SellerTierOverrideStore {
	return &MemorySellerTierOverrideStore{Items: map[string]*SellerTierOverride{}, Order: []string{}}
}

// CachedSellerTierOverrideStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierOverrideStore struct {
	Inner  SellerTierOverrideStore
	Cache  *cache.TTLCache[*SellerTierOverride]
	Hits   int
	Misses int
}

var _ SellerTierOverrideStore = (*CachedSellerTierOverrideStore)(nil)

func (c *CachedSellerTierOverrideStore) Find(code string) (*SellerTierOverride, bool) {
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

func (c *CachedSellerTierOverrideStore) Save(item *SellerTierOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierOverrideStore) List() []*SellerTierOverride {
	return c.Inner.List()
}

func NewCachedSellerTierOverrideStore(inner SellerTierOverrideStore, ttl int, clockValue clock.Clock) SellerTierOverrideStore {
	return &CachedSellerTierOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierOverrideQuery selects seller tier overrides. Empty fields match all.
type SellerTierOverrideQuery struct {
	Name       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *SellerTierOverrideQuery) Matches(item *SellerTierOverride) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Retries < s.MinRetries {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierOverrideQuery) Apply(items []*SellerTierOverride) []*SellerTierOverride {
	matched := collections.Filter(items, func(candidate *SellerTierOverride) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierOverrides(store SellerTierOverrideStore, query *SellerTierOverrideQuery) []*SellerTierOverride {
	return query.Apply(store.List())
}

// SellerTierOverrideFactor is one step of the seller tier override calculation.
type SellerTierOverrideFactor interface {
	Describe() string
	Adjust(item *SellerTierOverride, value float64) float64
}

type SellerTierOverrideRetriesOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierOverrideFactor = (*SellerTierOverrideRetriesOffsetAdjuster)(nil)

func (s *SellerTierOverrideRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", s.Weight)
}

func (s *SellerTierOverrideRetriesOffsetAdjuster) Adjust(item *SellerTierOverride, value float64) float64 {
	return value + float64(item.Retries)*s.Weight
}

type PercentSellerTierOverrideAdjuster struct {
	Percent float64
}

var _ SellerTierOverrideFactor = (*PercentSellerTierOverrideAdjuster)(nil)

func (p *PercentSellerTierOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierOverrideAdjuster) Adjust(item *SellerTierOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingSellerTierOverrideAdjuster struct {
	Step float64
}

var _ SellerTierOverrideFactor = (*RoundingSellerTierOverrideAdjuster)(nil)

func (r *RoundingSellerTierOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierOverrideAdjuster) Adjust(item *SellerTierOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// SellerTierOverrideEngine runs the seller tier override steps in order and keeps a trace of each.
type SellerTierOverrideEngine struct {
	Steps   []SellerTierOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierOverrideEngine) Evaluate(item *SellerTierOverride) float64 {
	current := item.NetExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SellerTierOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierOverrideEngine) EvaluateAll(items []*SellerTierOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierOverrideEngine() *SellerTierOverrideEngine {
	return &SellerTierOverrideEngine{
		Steps: []SellerTierOverrideFactor{
			&SellerTierOverrideRetriesOffsetAdjuster{Weight: 1.15},
			&PercentSellerTierOverrideAdjuster{Percent: 18.9},
			&RoundingSellerTierOverrideAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 19249.4,
	}
}

// SellerTierOverrideView how screens and exports show a seller tier override.
type SellerTierOverrideView struct {
	CodeText      string
	Name          string
	Summary       string
	WeightText    string
	Retries       string
	ContactEmail  string
	ReorderPoint  string
	VisibleText   string
	Checksum      string
	Currency      string
	CreatedAtText string
	StatusLabel   string
}

func ToSellerTierOverrideView(item *SellerTierOverride) *SellerTierOverrideView {
	return &SellerTierOverrideView{
		CodeText:      item.Code,
		Name:          text.Truncate(item.Name, 120),
		Summary:       text.Truncate(item.Summary, 120),
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Retries:       strconv.Itoa(item.Retries),
		ContactEmail:  text.Truncate(item.ContactEmail, 120),
		ReorderPoint:  strconv.Itoa(item.ReorderPoint),
		VisibleText:   fmt.Sprintf("%v", item.Visible),
		Checksum:      text.Truncate(item.Checksum, 40),
		Currency:      text.Truncate(item.Currency, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierOverrideViews(items []*SellerTierOverride) []*SellerTierOverrideView {
	views := []*SellerTierOverrideView{}
	for _, item := range items {
		views = append(views, ToSellerTierOverrideView(item))
	}
	return views
}

func SumSellerTierOverrideView(view *SellerTierOverrideView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedWeight + float64(parsedRetries) + float64(parsedReorderPoint), nil
}

// SellerTierOverrideBudgetFit counts how many amounts fit in a budget of 21784.0, in order.
func SellerTierOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21784.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SellerTierOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func SellerTierOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.7
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SellerTierOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
