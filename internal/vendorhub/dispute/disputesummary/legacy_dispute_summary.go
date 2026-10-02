// Package disputesummary holds the legacy dispute summary records of vendorhub's dispute work, and the rules,
// stores, and calculations around them.
package disputesummary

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

// LegacyDisputeSummaryStatus where a legacy dispute summary is in its life cycle.
type LegacyDisputeSummaryStatus string

const (
	LegacyDisputeSummaryStatusPlanned    LegacyDisputeSummaryStatus = "planned"
	LegacyDisputeSummaryStatusScheduled  LegacyDisputeSummaryStatus = "scheduled"
	LegacyDisputeSummaryStatusInProgress LegacyDisputeSummaryStatus = "in_progress"
	LegacyDisputeSummaryStatusCompleted  LegacyDisputeSummaryStatus = "completed"
	LegacyDisputeSummaryStatusCancelled  LegacyDisputeSummaryStatus = "cancelled"
)

// LegacyDisputeSummary is the record of a legacy dispute summary and its current status.
type LegacyDisputeSummary struct {
	Code         string
	Title        string
	Score        float64
	ListPrice    float64
	DiscountRate float64
	Revision     int
	Ratio        float64
	Version      int
	UnitPrice    float64
	Status       LegacyDisputeSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyDisputeSummary) IsTerminal() bool {
	switch l.Status {
	case LegacyDisputeSummaryStatusCancelled:
		return true
	}
	return false
}

func (l *LegacyDisputeSummary) CanMoveTo(next LegacyDisputeSummaryStatus) bool {
	switch l.Status {
	case LegacyDisputeSummaryStatusPlanned:
		return next == LegacyDisputeSummaryStatusCompleted || next == LegacyDisputeSummaryStatusCancelled
	case LegacyDisputeSummaryStatusScheduled:
		return next == LegacyDisputeSummaryStatusInProgress || next == LegacyDisputeSummaryStatusCancelled
	case LegacyDisputeSummaryStatusInProgress:
		switch next {
		case LegacyDisputeSummaryStatusCompleted, LegacyDisputeSummaryStatusCancelled:
			return true
		}
		return false
	case LegacyDisputeSummaryStatusCompleted:
		switch next {
		case LegacyDisputeSummaryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyDisputeSummary) MoveTo(next LegacyDisputeSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy dispute summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *LegacyDisputeSummary) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LegacyDisputeSummary) AdjustedValue() float64 {
	return math.Round((float64(l.Revision)-l.ListPrice)*100) / 100
}

func (l *LegacyDisputeSummary) Copy() *LegacyDisputeSummary {
	return &LegacyDisputeSummary{
		Code:         l.Code,
		Title:        l.Title,
		Score:        l.Score,
		ListPrice:    l.ListPrice,
		DiscountRate: l.DiscountRate,
		Revision:     l.Revision,
		Ratio:        l.Ratio,
		Version:      l.Version,
		UnitPrice:    l.UnitPrice,
		Status:       l.Status,
	}
}

func (l *LegacyDisputeSummary) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyDisputeSummary starts a legacy dispute summary in status planned.
func NewLegacyDisputeSummary(code string, title string) *LegacyDisputeSummary {
	return &LegacyDisputeSummary{
		Code:         code,
		Title:        title,
		Score:        0.0,
		ListPrice:    0.0,
		DiscountRate: 0.0,
		Revision:     0,
		Ratio:        0.0,
		Version:      0,
		UnitPrice:    0.0,
		Status:       LegacyDisputeSummaryStatusPlanned,
	}
}

// LegacyDisputeSummaryRule is a rule a legacy dispute summary must pass. Check returns its problems, or none.
type LegacyDisputeSummaryRule interface {
	Check(item *LegacyDisputeSummary) []string
}

type LegacyDisputeSummaryCodePrefixRule struct {
	Prefix string
}

var _ LegacyDisputeSummaryRule = (*LegacyDisputeSummaryCodePrefixRule)(nil)

func (l *LegacyDisputeSummaryCodePrefixRule) Check(item *LegacyDisputeSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyDisputeSummaryRequiredTitleRule struct {
	Message string
}

var _ LegacyDisputeSummaryRule = (*LegacyDisputeSummaryRequiredTitleRule)(nil)

func (l *LegacyDisputeSummaryRequiredTitleRule) Check(item *LegacyDisputeSummary) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyDisputeSummaryCodeLengthRule struct {
	MaxLength int
}

var _ LegacyDisputeSummaryRule = (*LegacyDisputeSummaryCodeLengthRule)(nil)

func (l *LegacyDisputeSummaryCodeLengthRule) Check(item *LegacyDisputeSummary) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyDisputeSummaryDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ LegacyDisputeSummaryRule = (*LegacyDisputeSummaryDiscountRateRangeRule)(nil)

func (l *LegacyDisputeSummaryDiscountRateRangeRule) Check(item *LegacyDisputeSummary) []string {
	value := item.DiscountRate
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LegacyDisputeSummaryRevisionRangeRule struct {
	Min int
	Max int
}

var _ LegacyDisputeSummaryRule = (*LegacyDisputeSummaryRevisionRangeRule)(nil)

func (l *LegacyDisputeSummaryRevisionRangeRule) Check(item *LegacyDisputeSummary) []string {
	value := item.Revision
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LegacyDisputeSummaryValidator runs every rule of a legacy dispute summary.
type LegacyDisputeSummaryValidator struct {
	Rules []LegacyDisputeSummaryRule
}

func (l *LegacyDisputeSummaryValidator) Validate(item *LegacyDisputeSummary) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyDisputeSummaryValidator) RequireValid(item *LegacyDisputeSummary) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyDisputeSummaryValidator) ValidateAll(items []*LegacyDisputeSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyDisputeSummaryValidator() *LegacyDisputeSummaryValidator {
	return &LegacyDisputeSummaryValidator{
		Rules: []LegacyDisputeSummaryRule{
			&LegacyDisputeSummaryCodePrefixRule{Prefix: "ACM"},
			&LegacyDisputeSummaryRequiredTitleRule{Message: "legacy dispute summary needs an entry"},
			&LegacyDisputeSummaryCodeLengthRule{MaxLength: 80},
			&LegacyDisputeSummaryDiscountRateRangeRule{Min: 2.9, Max: 3152.5},
			&LegacyDisputeSummaryRevisionRangeRule{Min: 16, Max: 255},
		},
	}
}

// LegacyDisputeSummaryStore keeps legacy dispute summaries by code.
type LegacyDisputeSummaryStore interface {
	Find(code string) (*LegacyDisputeSummary, bool)
	Save(item *LegacyDisputeSummary)
	Remove(code string) bool
	List() []*LegacyDisputeSummary
}

// MemoryLegacyDisputeSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLegacyDisputeSummaryStore struct {
	Items map[string]*LegacyDisputeSummary
	Order []string
}

var _ LegacyDisputeSummaryStore = (*MemoryLegacyDisputeSummaryStore)(nil)

func (m *MemoryLegacyDisputeSummaryStore) Find(code string) (*LegacyDisputeSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyDisputeSummaryStore) Save(item *LegacyDisputeSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyDisputeSummaryStore) Remove(code string) bool {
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

func (m *MemoryLegacyDisputeSummaryStore) List() []*LegacyDisputeSummary {
	out := []*LegacyDisputeSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyDisputeSummaryStore() LegacyDisputeSummaryStore {
	return &MemoryLegacyDisputeSummaryStore{Items: map[string]*LegacyDisputeSummary{}, Order: []string{}}
}

// CachedLegacyDisputeSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLegacyDisputeSummaryStore struct {
	Inner  LegacyDisputeSummaryStore
	Cache  *cache.TTLCache[*LegacyDisputeSummary]
	Hits   int
	Misses int
}

var _ LegacyDisputeSummaryStore = (*CachedLegacyDisputeSummaryStore)(nil)

func (c *CachedLegacyDisputeSummaryStore) Find(code string) (*LegacyDisputeSummary, bool) {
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

func (c *CachedLegacyDisputeSummaryStore) Save(item *LegacyDisputeSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyDisputeSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyDisputeSummaryStore) List() []*LegacyDisputeSummary {
	return c.Inner.List()
}

func NewCachedLegacyDisputeSummaryStore(inner LegacyDisputeSummaryStore, ttl int, clockValue clock.Clock) LegacyDisputeSummaryStore {
	return &CachedLegacyDisputeSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyDisputeSummary](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyDisputeSummaryQuery selects legacy dispute summaries. Empty fields match all.
type LegacyDisputeSummaryQuery struct {
	Title           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (l *LegacyDisputeSummaryQuery) Matches(item *LegacyDisputeSummary) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.DiscountRate < l.MinDiscountRate {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyDisputeSummaryQuery) Apply(items []*LegacyDisputeSummary) []*LegacyDisputeSummary {
	matched := collections.Filter(items, func(candidate *LegacyDisputeSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyDisputeSummaries(store LegacyDisputeSummaryStore, query *LegacyDisputeSummaryQuery) []*LegacyDisputeSummary {
	return query.Apply(store.List())
}

// LegacyDisputeSummaryModifier is one step of the legacy dispute summary calculation.
type LegacyDisputeSummaryModifier interface {
	Describe() string
	Adjust(item *LegacyDisputeSummary, value float64) float64
}

type LegacyDisputeSummaryUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ LegacyDisputeSummaryModifier = (*LegacyDisputeSummaryUnitPriceOffsetAdjuster)(nil)

func (l *LegacyDisputeSummaryUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", l.Weight)
}

func (l *LegacyDisputeSummaryUnitPriceOffsetAdjuster) Adjust(item *LegacyDisputeSummary, value float64) float64 {
	return value + item.UnitPrice*l.Weight
}

type TitleLegacyDisputeSummaryAdjuster struct {
	Factors map[string]float64
}

var _ LegacyDisputeSummaryModifier = (*TitleLegacyDisputeSummaryAdjuster)(nil)

func (tldsa *TitleLegacyDisputeSummaryAdjuster) Describe() string {
	return "by title"
}

func (tldsa *TitleLegacyDisputeSummaryAdjuster) Adjust(item *LegacyDisputeSummary, value float64) float64 {
	factor, ok := tldsa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLegacyDisputeSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyDisputeSummaryModifier = (*TieredLegacyDisputeSummaryAdjuster)(nil)

func (tldsa *TieredLegacyDisputeSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tldsa.Bounds))
}

func (tldsa *TieredLegacyDisputeSummaryAdjuster) Adjust(item *LegacyDisputeSummary, value float64) float64 {
	for index := range len(tldsa.Bounds) {
		if value <= tldsa.Bounds[index] && index < len(tldsa.Rates) {
			return value * tldsa.Rates[index]
		}
	}
	return value
}

// LegacyDisputeSummaryEngine runs the legacy dispute summary steps in order and keeps a trace of each.
type LegacyDisputeSummaryEngine struct {
	Steps   []LegacyDisputeSummaryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyDisputeSummaryEngine) Price(item *LegacyDisputeSummary) float64 {
	current := item.AdjustedValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyDisputeSummaryEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyDisputeSummaryEngine) EvaluateAll(items []*LegacyDisputeSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyDisputeSummaryEngine() *LegacyDisputeSummaryEngine {
	return &LegacyDisputeSummaryEngine{
		Steps: []LegacyDisputeSummaryModifier{
			&LegacyDisputeSummaryUnitPriceOffsetAdjuster{Weight: 0.77},
			&TitleLegacyDisputeSummaryAdjuster{
				Factors: map[string]float64{"central": 0.9, "north": 0.72, "west": 0.93},
			},
			&TieredLegacyDisputeSummaryAdjuster{Bounds: []float64{3173.0, 5843.0}, Rates: []float64{1.18, 1.09}},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 12874.2,
	}
}

// LegacyDisputeSummaryCoordinator moves legacy dispute summaries through their life cycle and keeps a journal
// of what it did.
type LegacyDisputeSummaryCoordinator struct {
	Store     LegacyDisputeSummaryStore
	Validator *LegacyDisputeSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyDisputeSummaryEngine
}

func (l *LegacyDisputeSummaryCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyDisputeSummaryCoordinator) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy dispute summary %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyDisputeSummaryStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (l *LegacyDisputeSummaryCoordinator) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy dispute summary %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyDisputeSummaryStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (l *LegacyDisputeSummaryCoordinator) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy dispute summary %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyDisputeSummaryCoordinator) Audit(cutoff int) int {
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

func NewLegacyDisputeSummaryCoordinator(store LegacyDisputeSummaryStore, clockValue clock.Clock) *LegacyDisputeSummaryCoordinator {
	return &LegacyDisputeSummaryCoordinator{
		Store:     store,
		Validator: DefaultLegacyDisputeSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyDisputeSummaryEngine(),
	}
}

func MergeLegacyDisputeSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLegacyDisputeSummaryCode puts a legacy dispute summary code in its canonical LDS- form.
func NormalizeLegacyDisputeSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LDS-") {
		return clean
	}
	return fmt.Sprintf("LDS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func LegacyDisputeSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LegacyDisputeSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
