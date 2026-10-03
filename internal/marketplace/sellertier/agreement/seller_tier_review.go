package agreement

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierReviewStatus where a seller tier review is in its life cycle.
type SellerTierReviewStatus string

const (
	SellerTierReviewStatusIdle     SellerTierReviewStatus = "idle"
	SellerTierReviewStatusWarming  SellerTierReviewStatus = "warming"
	SellerTierReviewStatusReady    SellerTierReviewStatus = "ready"
	SellerTierReviewStatusDraining SellerTierReviewStatus = "draining"
	SellerTierReviewStatusStopped  SellerTierReviewStatus = "stopped"
)

// SellerTierReview is one seller tier review, with what the planners need to act on it.
type SellerTierReview struct {
	Code            string
	Title           string
	Ratio           float64
	Weight          float64
	DurationMinutes int
	Status          SellerTierReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierReview) IsTerminal() bool {
	switch s.Status {
	case SellerTierReviewStatusStopped:
		return true
	}
	return false
}

func (s *SellerTierReview) CanMoveTo(next SellerTierReviewStatus) bool {
	switch s.Status {
	case SellerTierReviewStatusIdle:
		return next == SellerTierReviewStatusWarming || next == SellerTierReviewStatusDraining
	case SellerTierReviewStatusWarming:
		switch next {
		case SellerTierReviewStatusDraining, SellerTierReviewStatusStopped:
			return true
		}
		return false
	case SellerTierReviewStatusReady:
		return next == SellerTierReviewStatusDraining || next == SellerTierReviewStatusStopped
	case SellerTierReviewStatusDraining:
		return next == SellerTierReviewStatusStopped
	}
	return false
}

func (s *SellerTierReview) MoveTo(next SellerTierReviewStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier review %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SellerTierReview) Label() string {
	return fmt.Sprintf("%v %v", "seller tier review", s.Code)
}

func (s *SellerTierReview) EffectiveTotal() float64 {
	return math.Round(s.Ratio*s.Weight*100) / 100
}

func (s *SellerTierReview) Copy() *SellerTierReview {
	return &SellerTierReview{
		Code:            s.Code,
		Title:           s.Title,
		Ratio:           s.Ratio,
		Weight:          s.Weight,
		DurationMinutes: s.DurationMinutes,
		Status:          s.Status,
	}
}

func (s *SellerTierReview) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSellerTierReview starts a seller tier review in status idle.
func NewSellerTierReview(code string, title string) *SellerTierReview {
	return &SellerTierReview{
		Code:            code,
		Title:           title,
		Ratio:           0.0,
		Weight:          0.0,
		DurationMinutes: 0,
		Status:          SellerTierReviewStatusIdle,
	}
}

// SellerTierReviewStore keeps seller tier reviews by code.
type SellerTierReviewStore interface {
	Find(code string) (*SellerTierReview, bool)
	Save(item *SellerTierReview)
	Remove(code string) bool
	List() []*SellerTierReview
}

// MemorySellerTierReviewStore keeps records in memory, in the order they were first saved.
type MemorySellerTierReviewStore struct {
	Items map[string]*SellerTierReview
	Order []string
}

var _ SellerTierReviewStore = (*MemorySellerTierReviewStore)(nil)

func (m *MemorySellerTierReviewStore) Find(code string) (*SellerTierReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierReviewStore) Save(item *SellerTierReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierReviewStore) Remove(code string) bool {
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

func (m *MemorySellerTierReviewStore) List() []*SellerTierReview {
	out := []*SellerTierReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierReviewStore() SellerTierReviewStore {
	return &MemorySellerTierReviewStore{Items: map[string]*SellerTierReview{}, Order: []string{}}
}

// CachedSellerTierReviewStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierReviewStore struct {
	Inner  SellerTierReviewStore
	Cache  *cache.TTLCache[*SellerTierReview]
	Hits   int
	Misses int
}

var _ SellerTierReviewStore = (*CachedSellerTierReviewStore)(nil)

func (c *CachedSellerTierReviewStore) Find(code string) (*SellerTierReview, bool) {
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

func (c *CachedSellerTierReviewStore) Save(item *SellerTierReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierReviewStore) List() []*SellerTierReview {
	return c.Inner.List()
}

func NewCachedSellerTierReviewStore(inner SellerTierReviewStore, ttl int, clockValue clock.Clock) SellerTierReviewStore {
	return &CachedSellerTierReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierReview](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierReviewQuery selects seller tier reviews. Empty fields match all.
type SellerTierReviewQuery struct {
	Title              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (s *SellerTierReviewQuery) Matches(item *SellerTierReview) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.DurationMinutes < s.MinDurationMinutes {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierReviewQuery) Apply(items []*SellerTierReview) []*SellerTierReview {
	matched := collections.Filter(items, func(candidate *SellerTierReview) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierReviews(store SellerTierReviewStore, query *SellerTierReviewQuery) []*SellerTierReview {
	return query.Apply(store.List())
}

// SellerTierReviewModifier is one step of the seller tier review calculation.
type SellerTierReviewModifier interface {
	Describe() string
	Adjust(item *SellerTierReview, value float64) float64
}

type MinimumSellerTierReviewAdjuster struct {
	Minimum float64
}

var _ SellerTierReviewModifier = (*MinimumSellerTierReviewAdjuster)(nil)

func (m *MinimumSellerTierReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSellerTierReviewAdjuster) Adjust(item *SellerTierReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedSellerTierReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierReviewModifier = (*FlaggedSellerTierReviewAdjuster)(nil)

func (f *FlaggedSellerTierReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierReviewAdjuster) Adjust(item *SellerTierReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleSellerTierReviewAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierReviewModifier = (*TitleSellerTierReviewAdjuster)(nil)

func (tstra *TitleSellerTierReviewAdjuster) Describe() string {
	return "by title"
}

func (tstra *TitleSellerTierReviewAdjuster) Adjust(item *SellerTierReview, value float64) float64 {
	factor, ok := tstra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentSellerTierReviewAdjuster struct {
	Percent float64
}

var _ SellerTierReviewModifier = (*PercentSellerTierReviewAdjuster)(nil)

func (p *PercentSellerTierReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSellerTierReviewAdjuster) Adjust(item *SellerTierReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSellerTierReviewAdjuster struct {
	Cap float64
}

var _ SellerTierReviewModifier = (*CapSellerTierReviewAdjuster)(nil)

func (c *CapSellerTierReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierReviewAdjuster) Adjust(item *SellerTierReview, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSellerTierReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierReviewModifier = (*TieredSellerTierReviewAdjuster)(nil)

func (tstra *TieredSellerTierReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstra.Bounds))
}

func (tstra *TieredSellerTierReviewAdjuster) Adjust(item *SellerTierReview, value float64) float64 {
	for index := range len(tstra.Bounds) {
		if value <= tstra.Bounds[index] && index < len(tstra.Rates) {
			return value * tstra.Rates[index]
		}
	}
	return value
}

// SellerTierReviewEngine runs the seller tier review steps in order and keeps a trace of each.
type SellerTierReviewEngine struct {
	Steps   []SellerTierReviewModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierReviewEngine) Evaluate(item *SellerTierReview) float64 {
	current := item.EffectiveTotal()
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

func (s *SellerTierReviewEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierReviewEngine) EvaluateAll(items []*SellerTierReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierReviewEngine(flagsValue *flags.Registry) *SellerTierReviewEngine {
	return &SellerTierReviewEngine{
		Steps: []SellerTierReviewModifier{
			&MinimumSellerTierReviewAdjuster{Minimum: 2.6},
			&FlaggedSellerTierReviewAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-review-tiered",
				Percent: -0.7,
			},
			&TitleSellerTierReviewAdjuster{Factors: map[string]float64{"north": 1.21}},
			&PercentSellerTierReviewAdjuster{Percent: -19.4},
			&CapSellerTierReviewAdjuster{Cap: 48340.0},
			&TieredSellerTierReviewAdjuster{Bounds: []float64{682.0, 687.0}, Rates: []float64{1.04, 1.14}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 66971.6,
	}
}

// SellerTierReviewView how screens and exports show a seller tier review.
type SellerTierReviewView struct {
	Code            string
	Title           string
	Ratio           string
	Weight          string
	DurationMinutes string
	StatusLabel     string
}

func ToSellerTierReviewView(item *SellerTierReview) *SellerTierReviewView {
	return &SellerTierReviewView{
		Code:            item.Code,
		Title:           item.Title,
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToSellerTierReviewViews(items []*SellerTierReview) []*SellerTierReviewView {
	views := []*SellerTierReviewView{}
	for _, item := range items {
		views = append(views, ToSellerTierReviewView(item))
	}
	return views
}

func SumSellerTierReviewView(view *SellerTierReviewView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedRatio + parsedWeight + float64(parsedDurationMinutes), nil
}

func MergeSellerTierReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifySellerTierReview names the band a seller tier review score falls in.
func ClassifySellerTierReview(score float64) string {
	if score < 3.9 {
		return "medium"
	}
	if score < 24.5 {
		return "elevated"
	}
	return "ok"
}
