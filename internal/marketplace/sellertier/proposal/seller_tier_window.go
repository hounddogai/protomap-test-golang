package proposal

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierWindowStatus where a seller tier window is in its life cycle.
type SellerTierWindowStatus string

const (
	SellerTierWindowStatusProposed  SellerTierWindowStatus = "proposed"
	SellerTierWindowStatusApproved  SellerTierWindowStatus = "approved"
	SellerTierWindowStatusRejected  SellerTierWindowStatus = "rejected"
	SellerTierWindowStatusWithdrawn SellerTierWindowStatus = "withdrawn"
)

// SellerTierWindow is a seller tier window. Its code is unique within a tenant.
type SellerTierWindow struct {
	Code    string
	Name    string
	Rate    float64
	Region  string
	Ceiling float64
	Status  SellerTierWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierWindow) IsTerminal() bool {
	switch s.Status {
	case SellerTierWindowStatusWithdrawn:
		return true
	}
	return false
}

func (s *SellerTierWindow) CanMoveTo(next SellerTierWindowStatus) bool {
	switch s.Status {
	case SellerTierWindowStatusProposed:
		return next == SellerTierWindowStatusApproved || next == SellerTierWindowStatusRejected
	case SellerTierWindowStatusApproved:
		switch next {
		case SellerTierWindowStatusRejected, SellerTierWindowStatusWithdrawn:
			return true
		}
		return false
	case SellerTierWindowStatusRejected:
		switch next {
		case SellerTierWindowStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierWindow) MoveTo(next SellerTierWindowStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier window %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierWindow) Label() string {
	return fmt.Sprintf("%v %v", "seller tier window", s.Code)
}

func (s *SellerTierWindow) ProjectedValue() float64 {
	return math.Round(s.Ceiling*s.Rate*100) / 100
}

func (s *SellerTierWindow) Copy() *SellerTierWindow {
	return &SellerTierWindow{
		Code:    s.Code,
		Name:    s.Name,
		Rate:    s.Rate,
		Region:  s.Region,
		Ceiling: s.Ceiling,
		Status:  s.Status,
	}
}

func (s *SellerTierWindow) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewSellerTierWindow starts a seller tier window in status proposed.
func NewSellerTierWindow(code string, name string) *SellerTierWindow {
	return &SellerTierWindow{
		Code:    code,
		Name:    name,
		Rate:    0.0,
		Region:  "",
		Ceiling: 0.0,
		Status:  SellerTierWindowStatusProposed,
	}
}

// SellerTierWindowStore keeps seller tier windows by code.
type SellerTierWindowStore interface {
	Find(code string) (*SellerTierWindow, bool)
	Save(item *SellerTierWindow)
	Remove(code string) bool
	List() []*SellerTierWindow
}

// MemorySellerTierWindowStore keeps records in memory, in the order they were first saved.
type MemorySellerTierWindowStore struct {
	Items map[string]*SellerTierWindow
	Order []string
}

var _ SellerTierWindowStore = (*MemorySellerTierWindowStore)(nil)

func (m *MemorySellerTierWindowStore) Find(code string) (*SellerTierWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierWindowStore) Save(item *SellerTierWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierWindowStore) Remove(code string) bool {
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

func (m *MemorySellerTierWindowStore) List() []*SellerTierWindow {
	out := []*SellerTierWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierWindowStore() SellerTierWindowStore {
	return &MemorySellerTierWindowStore{Items: map[string]*SellerTierWindow{}, Order: []string{}}
}

// CachedSellerTierWindowStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierWindowStore struct {
	Inner  SellerTierWindowStore
	Cache  *cache.TTLCache[*SellerTierWindow]
	Hits   int
	Misses int
}

var _ SellerTierWindowStore = (*CachedSellerTierWindowStore)(nil)

func (c *CachedSellerTierWindowStore) Find(code string) (*SellerTierWindow, bool) {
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

func (c *CachedSellerTierWindowStore) Save(item *SellerTierWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierWindowStore) List() []*SellerTierWindow {
	return c.Inner.List()
}

func NewCachedSellerTierWindowStore(inner SellerTierWindowStore, ttl int, clockValue clock.Clock) SellerTierWindowStore {
	return &CachedSellerTierWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierWindowQuery selects seller tier windows. Empty fields match all.
type SellerTierWindowQuery struct {
	Region   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (s *SellerTierWindowQuery) Matches(item *SellerTierWindow) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.Rate < s.MinRate {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierWindowQuery) Apply(items []*SellerTierWindow) []*SellerTierWindow {
	matched := collections.Filter(items, func(candidate *SellerTierWindow) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierWindows(store SellerTierWindowStore, query *SellerTierWindowQuery) []*SellerTierWindow {
	return query.Apply(store.List())
}

// SellerTierWindowAdjuster is one step of the seller tier window calculation.
type SellerTierWindowAdjuster interface {
	Describe() string
	Adjust(item *SellerTierWindow, value float64) float64
}

type RegionSellerTierWindowAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierWindowAdjuster = (*RegionSellerTierWindowAdjuster)(nil)

func (r *RegionSellerTierWindowAdjuster) Describe() string {
	return "by region"
}

func (r *RegionSellerTierWindowAdjuster) Adjust(item *SellerTierWindow, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingSellerTierWindowAdjuster struct {
	Step float64
}

var _ SellerTierWindowAdjuster = (*RoundingSellerTierWindowAdjuster)(nil)

func (r *RoundingSellerTierWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierWindowAdjuster) Adjust(item *SellerTierWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentSellerTierWindowAdjuster struct {
	Percent float64
}

var _ SellerTierWindowAdjuster = (*PercentSellerTierWindowAdjuster)(nil)

func (p *PercentSellerTierWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierWindowAdjuster) Adjust(item *SellerTierWindow, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredSellerTierWindowAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierWindowAdjuster = (*TieredSellerTierWindowAdjuster)(nil)

func (tstwa *TieredSellerTierWindowAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstwa.Bounds))
}

func (tstwa *TieredSellerTierWindowAdjuster) Adjust(item *SellerTierWindow, value float64) float64 {
	for index := range len(tstwa.Bounds) {
		if value <= tstwa.Bounds[index] && index < len(tstwa.Rates) {
			return value * tstwa.Rates[index]
		}
	}
	return value
}

type CapSellerTierWindowAdjuster struct {
	Cap float64
}

var _ SellerTierWindowAdjuster = (*CapSellerTierWindowAdjuster)(nil)

func (c *CapSellerTierWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierWindowAdjuster) Adjust(item *SellerTierWindow, value float64) float64 {
	return min(value, c.Cap)
}

// SellerTierWindowEngine runs the seller tier window steps in order and keeps a trace of each.
type SellerTierWindowEngine struct {
	Steps   []SellerTierWindowAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierWindowEngine) Run(item *SellerTierWindow) float64 {
	current := item.ProjectedValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *SellerTierWindowEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierWindowEngine) EvaluateAll(items []*SellerTierWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultSellerTierWindowEngine() *SellerTierWindowEngine {
	return &SellerTierWindowEngine{
		Steps: []SellerTierWindowAdjuster{
			&RegionSellerTierWindowAdjuster{
				Factors: map[string]float64{"south": 1.25, "north": 1.22, "retail": 0.74},
			},
			&RoundingSellerTierWindowAdjuster{Step: 0.05},
			&PercentSellerTierWindowAdjuster{Percent: -9.1},
			&TieredSellerTierWindowAdjuster{
				Bounds: []float64{4753.0, 6322.0, 6739.0, 9408.0},
				Rates:  []float64{0.98, 1.17, 1.16, 1.12},
			},
			&CapSellerTierWindowAdjuster{Cap: 25802.0},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 35835.4,
	}
}

// SellerTierWindowView how screens and exports show a seller tier window.
type SellerTierWindowView struct {
	Code        string
	Name        string
	RateText    string
	Region      string
	Ceiling     string
	StatusLabel string
}

func ToSellerTierWindowView(item *SellerTierWindow) *SellerTierWindowView {
	return &SellerTierWindowView{
		Code:        item.Code,
		Name:        item.Name,
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Region:      item.Region,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierWindowViews(items []*SellerTierWindow) []*SellerTierWindowView {
	views := []*SellerTierWindowView{}
	for _, item := range items {
		views = append(views, ToSellerTierWindowView(item))
	}
	return views
}

func SumSellerTierWindowView(view *SellerTierWindowView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedRate + parsedCeiling, nil
}

func SellerTierWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeSellerTierWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SellerTierWindowSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeSellerTierWindow runs the default retry policy against a probe that succeeds late.
func ProbeSellerTierWindow() int {
	policy := retry.DefaultPolicy("seller-tier-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
