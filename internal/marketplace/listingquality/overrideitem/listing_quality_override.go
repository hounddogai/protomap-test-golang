// Package overrideitem holds the listing quality override records of marketplace's listing quality work, and
// the rules, stores, and calculations around them.
package overrideitem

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

// ListingQualityOverrideStatus where a listing quality override is in its life cycle.
type ListingQualityOverrideStatus string

const (
	ListingQualityOverrideStatusDraft     ListingQualityOverrideStatus = "draft"
	ListingQualityOverrideStatusPending   ListingQualityOverrideStatus = "pending"
	ListingQualityOverrideStatusActive    ListingQualityOverrideStatus = "active"
	ListingQualityOverrideStatusSuspended ListingQualityOverrideStatus = "suspended"
	ListingQualityOverrideStatusClosed    ListingQualityOverrideStatus = "closed"
)

// ListingQualityOverride is a listing quality override. Its code is unique within a tenant.
type ListingQualityOverride struct {
	Code       string
	Label      string
	Category   string
	Cost       float64
	Ceiling    float64
	WindowDays int
	Rate       float64
	Margin     float64
	Score      float64
	Status     ListingQualityOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityOverride) IsTerminal() bool {
	switch l.Status {
	case ListingQualityOverrideStatusClosed:
		return true
	}
	return false
}

func (l *ListingQualityOverride) CanMoveTo(next ListingQualityOverrideStatus) bool {
	switch l.Status {
	case ListingQualityOverrideStatusDraft:
		switch next {
		case ListingQualityOverrideStatusPending, ListingQualityOverrideStatusActive:
			return true
		}
		return false
	case ListingQualityOverrideStatusPending:
		switch next {
		case ListingQualityOverrideStatusActive:
			return true
		}
		return false
	case ListingQualityOverrideStatusActive:
		switch next {
		case ListingQualityOverrideStatusSuspended:
			return true
		}
		return false
	case ListingQualityOverrideStatusSuspended:
		return next == ListingQualityOverrideStatusClosed
	}
	return false
}

func (l *ListingQualityOverride) MoveTo(next ListingQualityOverrideStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality override %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityOverride) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "listing quality override", l.Code)
}

func (l *ListingQualityOverride) AdjustedLoad() float64 {
	return math.Round(l.Ceiling*float64(l.WindowDays)*100) / 100
}

func (l *ListingQualityOverride) Copy() *ListingQualityOverride {
	return &ListingQualityOverride{
		Code:       l.Code,
		Label:      l.Label,
		Category:   l.Category,
		Cost:       l.Cost,
		Ceiling:    l.Ceiling,
		WindowDays: l.WindowDays,
		Rate:       l.Rate,
		Margin:     l.Margin,
		Score:      l.Score,
		Status:     l.Status,
	}
}

func (l *ListingQualityOverride) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewListingQualityOverride starts a listing quality override in status draft.
func NewListingQualityOverride(code string, label string) *ListingQualityOverride {
	return &ListingQualityOverride{
		Code:       code,
		Label:      label,
		Category:   "",
		Cost:       0.0,
		Ceiling:    0.0,
		WindowDays: 0,
		Rate:       0.0,
		Margin:     0.0,
		Score:      0.0,
		Status:     ListingQualityOverrideStatusDraft,
	}
}

// ListingQualityOverrideRule is a rule a listing quality override must pass. Check returns its problems, or
// none.
type ListingQualityOverrideRule interface {
	Check(item *ListingQualityOverride) []string
}

type ListingQualityOverrideCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityOverrideRule = (*ListingQualityOverrideCeilingRangeRule)(nil)

func (l *ListingQualityOverrideCeilingRangeRule) Check(item *ListingQualityOverride) []string {
	value := item.Ceiling
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityOverrideLabelLengthRule struct {
	MaxLength int
}

var _ ListingQualityOverrideRule = (*ListingQualityOverrideLabelLengthRule)(nil)

func (l *ListingQualityOverrideLabelLengthRule) Check(item *ListingQualityOverride) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityOverrideRequiredCodeRule struct {
	Message string
}

var _ ListingQualityOverrideRule = (*ListingQualityOverrideRequiredCodeRule)(nil)

func (l *ListingQualityOverrideRequiredCodeRule) Check(item *ListingQualityOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityOverrideValidator runs every rule of a listing quality override.
type ListingQualityOverrideValidator struct {
	Rules []ListingQualityOverrideRule
}

func (l *ListingQualityOverrideValidator) Validate(item *ListingQualityOverride) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *ListingQualityOverrideValidator) RequireValid(item *ListingQualityOverride) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityOverrideValidator) ValidateAll(items []*ListingQualityOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityOverrideValidator() *ListingQualityOverrideValidator {
	return &ListingQualityOverrideValidator{
		Rules: []ListingQualityOverrideRule{
			&ListingQualityOverrideCeilingRangeRule{Min: 8.7, Max: 4630.4},
			&ListingQualityOverrideLabelLengthRule{MaxLength: 255},
			&ListingQualityOverrideRequiredCodeRule{Message: "listing quality override needs a value"},
		},
	}
}

// ListingQualityOverrideStore keeps listing quality overrides by code.
type ListingQualityOverrideStore interface {
	Find(code string) (*ListingQualityOverride, bool)
	Save(item *ListingQualityOverride)
	Remove(code string) bool
	List() []*ListingQualityOverride
}

// MemoryListingQualityOverrideStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityOverrideStore struct {
	Items map[string]*ListingQualityOverride
	Order []string
}

var _ ListingQualityOverrideStore = (*MemoryListingQualityOverrideStore)(nil)

func (m *MemoryListingQualityOverrideStore) Find(code string) (*ListingQualityOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityOverrideStore) Save(item *ListingQualityOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityOverrideStore) Remove(code string) bool {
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

func (m *MemoryListingQualityOverrideStore) List() []*ListingQualityOverride {
	out := []*ListingQualityOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityOverrideStore() ListingQualityOverrideStore {
	return &MemoryListingQualityOverrideStore{Items: map[string]*ListingQualityOverride{}, Order: []string{}}
}

// CachedListingQualityOverrideStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityOverrideStore struct {
	Inner  ListingQualityOverrideStore
	Cache  *cache.TTLCache[*ListingQualityOverride]
	Hits   int
	Misses int
}

var _ ListingQualityOverrideStore = (*CachedListingQualityOverrideStore)(nil)

func (c *CachedListingQualityOverrideStore) Find(code string) (*ListingQualityOverride, bool) {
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

func (c *CachedListingQualityOverrideStore) Save(item *ListingQualityOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityOverrideStore) List() []*ListingQualityOverride {
	return c.Inner.List()
}

func NewCachedListingQualityOverrideStore(inner ListingQualityOverrideStore, ttl int, clockValue clock.Clock) ListingQualityOverrideStore {
	return &CachedListingQualityOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityOverride](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityOverrideQuery selects listing quality overrides. Empty fields match all.
type ListingQualityOverrideQuery struct {
	Category  string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (l *ListingQualityOverrideQuery) Matches(item *ListingQualityOverride) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Margin < l.MinMargin {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityOverrideQuery) Apply(items []*ListingQualityOverride) []*ListingQualityOverride {
	matched := collections.Filter(items, func(candidate *ListingQualityOverride) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityOverrides(store ListingQualityOverrideStore, query *ListingQualityOverrideQuery) []*ListingQualityOverride {
	return query.Apply(store.List())
}

// ListingQualityOverrideAdjuster is one step of the listing quality override calculation.
type ListingQualityOverrideAdjuster interface {
	Describe() string
	Adjust(item *ListingQualityOverride, value float64) float64
}

type CategoryListingQualityOverrideAdjuster struct {
	Factors map[string]float64
}

var _ ListingQualityOverrideAdjuster = (*CategoryListingQualityOverrideAdjuster)(nil)

func (c *CategoryListingQualityOverrideAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryListingQualityOverrideAdjuster) Adjust(item *ListingQualityOverride, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type ListingQualityOverrideMarginOffsetAdjuster struct {
	Weight float64
}

var _ ListingQualityOverrideAdjuster = (*ListingQualityOverrideMarginOffsetAdjuster)(nil)

func (l *ListingQualityOverrideMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", l.Weight)
}

func (l *ListingQualityOverrideMarginOffsetAdjuster) Adjust(item *ListingQualityOverride, value float64) float64 {
	return value + item.Margin*l.Weight
}

type PercentListingQualityOverrideAdjuster struct {
	Percent float64
}

var _ ListingQualityOverrideAdjuster = (*PercentListingQualityOverrideAdjuster)(nil)

func (p *PercentListingQualityOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingQualityOverrideAdjuster) Adjust(item *ListingQualityOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingListingQualityOverrideAdjuster struct {
	Step float64
}

var _ ListingQualityOverrideAdjuster = (*RoundingListingQualityOverrideAdjuster)(nil)

func (r *RoundingListingQualityOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingListingQualityOverrideAdjuster) Adjust(item *ListingQualityOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapListingQualityOverrideAdjuster struct {
	Cap float64
}

var _ ListingQualityOverrideAdjuster = (*CapListingQualityOverrideAdjuster)(nil)

func (c *CapListingQualityOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingQualityOverrideAdjuster) Adjust(item *ListingQualityOverride, value float64) float64 {
	return min(value, c.Cap)
}

// ListingQualityOverrideEngine runs the listing quality override steps in order and keeps a trace of each.
type ListingQualityOverrideEngine struct {
	Steps   []ListingQualityOverrideAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingQualityOverrideEngine) Evaluate(item *ListingQualityOverride) float64 {
	current := item.AdjustedLoad()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *ListingQualityOverrideEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingQualityOverrideEngine) EvaluateAll(items []*ListingQualityOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingQualityOverrideEngine() *ListingQualityOverrideEngine {
	return &ListingQualityOverrideEngine{
		Steps: []ListingQualityOverrideAdjuster{
			&CategoryListingQualityOverrideAdjuster{Factors: map[string]float64{"west": 1.19}},
			&ListingQualityOverrideMarginOffsetAdjuster{Weight: 0.16},
			&PercentListingQualityOverrideAdjuster{Percent: -6.7},
			&RoundingListingQualityOverrideAdjuster{Step: 0.1},
			&CapListingQualityOverrideAdjuster{Cap: 28648.0},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 37743.8,
	}
}

// ListingQualityOverrideService moves listing quality overrides through their life cycle and keeps a journal
// of what it did.
type ListingQualityOverrideService struct {
	Store     ListingQualityOverrideStore
	Validator *ListingQualityOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingQualityOverrideEngine
}

func (l *ListingQualityOverrideService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityOverrideService) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality override %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityOverrideStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (l *ListingQualityOverrideService) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality override %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityOverrideStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (l *ListingQualityOverrideService) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing quality override %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingQualityOverrideService) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewListingQualityOverrideService(store ListingQualityOverrideStore, clockValue clock.Clock) *ListingQualityOverrideService {
	return &ListingQualityOverrideService{
		Store:     store,
		Validator: DefaultListingQualityOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingQualityOverrideEngine(),
	}
}

// ClassifyListingQualityOverride names the band a listing quality override score falls in.
func ClassifyListingQualityOverride(score float64) string {
	if score < 7.6 {
		return "ok"
	}
	if score < 35.7 {
		return "watch"
	}
	return "critical"
}

func ListingQualityOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeListingQualityOverride runs the default retry policy against a probe that succeeds late.
func ProbeListingQualityOverride() int {
	policy := retry.DefaultPolicy("listing-quality-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
