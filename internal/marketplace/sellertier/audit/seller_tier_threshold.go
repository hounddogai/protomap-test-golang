package audit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierThresholdStatus where a seller tier threshold is in its life cycle.
type SellerTierThresholdStatus string

const (
	SellerTierThresholdStatusNew     SellerTierThresholdStatus = "new"
	SellerTierThresholdStatusQueued  SellerTierThresholdStatus = "queued"
	SellerTierThresholdStatusRunning SellerTierThresholdStatus = "running"
	SellerTierThresholdStatusDone    SellerTierThresholdStatus = "done"
	SellerTierThresholdStatusFailed  SellerTierThresholdStatus = "failed"
)

// SellerTierThreshold is a seller tier threshold as the seller tier team keeps it.
type SellerTierThreshold struct {
	Code         string
	Title        string
	Revision     int
	Margin       float64
	DiscountRate float64
	ContactEmail string
	ListPrice    float64
	Status       SellerTierThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierThreshold) IsTerminal() bool {
	switch s.Status {
	case SellerTierThresholdStatusFailed:
		return true
	}
	return false
}

func (s *SellerTierThreshold) CanMoveTo(next SellerTierThresholdStatus) bool {
	switch s.Status {
	case SellerTierThresholdStatusNew:
		switch next {
		case SellerTierThresholdStatusRunning, SellerTierThresholdStatusDone:
			return true
		}
		return false
	case SellerTierThresholdStatusQueued:
		return next == SellerTierThresholdStatusRunning || next == SellerTierThresholdStatusDone
	case SellerTierThresholdStatusRunning:
		return next == SellerTierThresholdStatusDone
	case SellerTierThresholdStatusDone:
		return next == SellerTierThresholdStatusFailed
	}
	return false
}

func (s *SellerTierThreshold) MoveTo(next SellerTierThresholdStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier threshold %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *SellerTierThreshold) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *SellerTierThreshold) EffectiveValue() float64 {
	return math.Round(float64(s.Revision)*s.DiscountRate*100) / 100
}

func (s *SellerTierThreshold) Copy() *SellerTierThreshold {
	return &SellerTierThreshold{
		Code:         s.Code,
		Title:        s.Title,
		Revision:     s.Revision,
		Margin:       s.Margin,
		DiscountRate: s.DiscountRate,
		ContactEmail: s.ContactEmail,
		ListPrice:    s.ListPrice,
		Status:       s.Status,
	}
}

func (s *SellerTierThreshold) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSellerTierThreshold starts a seller tier threshold in status new.
func NewSellerTierThreshold(code string, title string) *SellerTierThreshold {
	return &SellerTierThreshold{
		Code:         code,
		Title:        title,
		Revision:     0,
		Margin:       0.0,
		DiscountRate: 0.0,
		ContactEmail: "",
		ListPrice:    0.0,
		Status:       SellerTierThresholdStatusNew,
	}
}

// SellerTierThresholdStore keeps seller tier thresholds by code.
type SellerTierThresholdStore interface {
	Find(code string) (*SellerTierThreshold, bool)
	Save(item *SellerTierThreshold)
	Remove(code string) bool
	List() []*SellerTierThreshold
}

// MemorySellerTierThresholdStore keeps records in memory, in the order they were first saved.
type MemorySellerTierThresholdStore struct {
	Items map[string]*SellerTierThreshold
	Order []string
}

var _ SellerTierThresholdStore = (*MemorySellerTierThresholdStore)(nil)

func (m *MemorySellerTierThresholdStore) Find(code string) (*SellerTierThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierThresholdStore) Save(item *SellerTierThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierThresholdStore) Remove(code string) bool {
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

func (m *MemorySellerTierThresholdStore) List() []*SellerTierThreshold {
	out := []*SellerTierThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierThresholdStore() SellerTierThresholdStore {
	return &MemorySellerTierThresholdStore{Items: map[string]*SellerTierThreshold{}, Order: []string{}}
}

// CachedSellerTierThresholdStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierThresholdStore struct {
	Inner  SellerTierThresholdStore
	Cache  *cache.TTLCache[*SellerTierThreshold]
	Hits   int
	Misses int
}

var _ SellerTierThresholdStore = (*CachedSellerTierThresholdStore)(nil)

func (c *CachedSellerTierThresholdStore) Find(code string) (*SellerTierThreshold, bool) {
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

func (c *CachedSellerTierThresholdStore) Save(item *SellerTierThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierThresholdStore) List() []*SellerTierThreshold {
	return c.Inner.List()
}

func NewCachedSellerTierThresholdStore(inner SellerTierThresholdStore, ttl int, clockValue clock.Clock) SellerTierThresholdStore {
	return &CachedSellerTierThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierThresholdQuery selects seller tier thresholds. Empty fields match all.
type SellerTierThresholdQuery struct {
	Title        string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (s *SellerTierThresholdQuery) Matches(item *SellerTierThreshold) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.ListPrice < s.MinListPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierThresholdQuery) Apply(items []*SellerTierThreshold) []*SellerTierThreshold {
	matched := collections.Filter(items, func(candidate *SellerTierThreshold) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierThresholds(store SellerTierThresholdStore, query *SellerTierThresholdQuery) []*SellerTierThreshold {
	return query.Apply(store.List())
}

// SellerTierThresholdStep is one step of the seller tier threshold calculation.
type SellerTierThresholdStep interface {
	Describe() string
	Adjust(item *SellerTierThreshold, value float64) float64
}

type TitleSellerTierThresholdAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierThresholdStep = (*TitleSellerTierThresholdAdjuster)(nil)

func (tstta *TitleSellerTierThresholdAdjuster) Describe() string {
	return "by title"
}

func (tstta *TitleSellerTierThresholdAdjuster) Adjust(item *SellerTierThreshold, value float64) float64 {
	factor, ok := tstta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapSellerTierThresholdAdjuster struct {
	Cap float64
}

var _ SellerTierThresholdStep = (*CapSellerTierThresholdAdjuster)(nil)

func (c *CapSellerTierThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierThresholdAdjuster) Adjust(item *SellerTierThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumSellerTierThresholdAdjuster struct {
	Minimum float64
}

var _ SellerTierThresholdStep = (*MinimumSellerTierThresholdAdjuster)(nil)

func (m *MinimumSellerTierThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierThresholdAdjuster) Adjust(item *SellerTierThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredSellerTierThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierThresholdStep = (*TieredSellerTierThresholdAdjuster)(nil)

func (tstta *TieredSellerTierThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstta.Bounds))
}

func (tstta *TieredSellerTierThresholdAdjuster) Adjust(item *SellerTierThreshold, value float64) float64 {
	for index := range len(tstta.Bounds) {
		if value <= tstta.Bounds[index] && index < len(tstta.Rates) {
			return value * tstta.Rates[index]
		}
	}
	return value
}

// SellerTierThresholdEngine runs the seller tier threshold steps in order and keeps a trace of each.
type SellerTierThresholdEngine struct {
	Steps   []SellerTierThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierThresholdEngine) Compute(item *SellerTierThreshold) float64 {
	current := item.EffectiveValue()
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

func (s *SellerTierThresholdEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierThresholdEngine) EvaluateAll(items []*SellerTierThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultSellerTierThresholdEngine() *SellerTierThresholdEngine {
	return &SellerTierThresholdEngine{
		Steps: []SellerTierThresholdStep{
			&TitleSellerTierThresholdAdjuster{Factors: map[string]float64{"retail": 1.18, "west": 0.83}},
			&CapSellerTierThresholdAdjuster{Cap: 21418.0},
			&MinimumSellerTierThresholdAdjuster{Minimum: 37.2},
			&TieredSellerTierThresholdAdjuster{
				Bounds: []float64{3311.0, 8315.0, 8543.0, 8952.0},
				Rates:  []float64{0.82, 1.12, 1.17, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 77817.9,
	}
}

// SellerTierThresholdView how screens and exports show a seller tier threshold.
type SellerTierThresholdView struct {
	Code             string
	Title            string
	Revision         string
	Margin           string
	DiscountRateText string
	ContactEmail     string
	ListPrice        string
	StatusLabel      string
}

func ToSellerTierThresholdView(item *SellerTierThreshold) *SellerTierThresholdView {
	return &SellerTierThresholdView{
		Code:             item.Code,
		Title:            item.Title,
		Revision:         strconv.Itoa(item.Revision),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		ContactEmail:     item.ContactEmail,
		ListPrice:        strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierThresholdViews(items []*SellerTierThreshold) []*SellerTierThresholdView {
	views := []*SellerTierThresholdView{}
	for _, item := range items {
		views = append(views, ToSellerTierThresholdView(item))
	}
	return views
}

func SumSellerTierThresholdView(view *SellerTierThresholdView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedRevision) + parsedMargin + parsedDiscountRate, nil
}

// SellerTierThresholdReport totals of seller tier thresholds by title.
type SellerTierThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SellerTierThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SellerTierThresholdReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSellerTierThresholdReport(title string, items []*SellerTierThreshold, clockValue clock.Clock) *SellerTierThresholdReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &SellerTierThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SellerTierThresholdBudgetFit counts how many amounts fit in a budget of 41718.0, in order.
func SellerTierThresholdBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41718.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeSellerTierThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
