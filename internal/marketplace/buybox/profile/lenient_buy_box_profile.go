// Package profile holds the lenient buy box profile records of marketplace's buy box work, and the rules,
// stores, and calculations around them.
package profile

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

// LenientBuyBoxProfileStatus where a lenient buy box profile is in its life cycle.
type LenientBuyBoxProfileStatus string

const (
	LenientBuyBoxProfileStatusNew     LenientBuyBoxProfileStatus = "new"
	LenientBuyBoxProfileStatusQueued  LenientBuyBoxProfileStatus = "queued"
	LenientBuyBoxProfileStatusRunning LenientBuyBoxProfileStatus = "running"
	LenientBuyBoxProfileStatusDone    LenientBuyBoxProfileStatus = "done"
	LenientBuyBoxProfileStatusFailed  LenientBuyBoxProfileStatus = "failed"
)

// LenientBuyBoxProfile is one lenient buy box profile, with what the planners need to act on it.
type LenientBuyBoxProfile struct {
	Code         string
	Label        string
	UnitPrice    float64
	Source       string
	Rate         float64
	Sequence     int
	Reviewer     string
	DiscountRate float64
	Status       LenientBuyBoxProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientBuyBoxProfile) IsTerminal() bool {
	switch l.Status {
	case LenientBuyBoxProfileStatusFailed:
		return true
	}
	return false
}

func (l *LenientBuyBoxProfile) CanMoveTo(next LenientBuyBoxProfileStatus) bool {
	switch l.Status {
	case LenientBuyBoxProfileStatusNew:
		switch next {
		case LenientBuyBoxProfileStatusDone, LenientBuyBoxProfileStatusFailed:
			return true
		}
		return false
	case LenientBuyBoxProfileStatusQueued:
		return next == LenientBuyBoxProfileStatusRunning
	case LenientBuyBoxProfileStatusRunning:
		switch next {
		case LenientBuyBoxProfileStatusDone:
			return true
		}
		return false
	case LenientBuyBoxProfileStatusDone:
		return next == LenientBuyBoxProfileStatusFailed
	}
	return false
}

func (l *LenientBuyBoxProfile) MoveTo(next LenientBuyBoxProfileStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient buy box profile %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientBuyBoxProfile) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Label)
}

func (l *LenientBuyBoxProfile) EffectiveValue() float64 {
	return math.Round(float64(l.Sequence)*l.UnitPrice*100) / 100
}

func (l *LenientBuyBoxProfile) Copy() *LenientBuyBoxProfile {
	return &LenientBuyBoxProfile{
		Code:         l.Code,
		Label:        l.Label,
		UnitPrice:    l.UnitPrice,
		Source:       l.Source,
		Rate:         l.Rate,
		Sequence:     l.Sequence,
		Reviewer:     l.Reviewer,
		DiscountRate: l.DiscountRate,
		Status:       l.Status,
	}
}

func (l *LenientBuyBoxProfile) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientBuyBoxProfile starts a lenient buy box profile in status new.
func NewLenientBuyBoxProfile(code string, label string) *LenientBuyBoxProfile {
	return &LenientBuyBoxProfile{
		Code:         code,
		Label:        label,
		UnitPrice:    0.0,
		Source:       "",
		Rate:         0.0,
		Sequence:     0,
		Reviewer:     "",
		DiscountRate: 0.0,
		Status:       LenientBuyBoxProfileStatusNew,
	}
}

// LenientBuyBoxProfileRule is a rule a lenient buy box profile must pass. Check returns its problems, or
// none.
type LenientBuyBoxProfileRule interface {
	Check(item *LenientBuyBoxProfile) []string
}

type LenientBuyBoxProfileRequiredSourceRule struct {
	Message string
}

var _ LenientBuyBoxProfileRule = (*LenientBuyBoxProfileRequiredSourceRule)(nil)

func (l *LenientBuyBoxProfileRequiredSourceRule) Check(item *LenientBuyBoxProfile) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientBuyBoxProfileLabelLengthRule struct {
	MaxLength int
}

var _ LenientBuyBoxProfileRule = (*LenientBuyBoxProfileLabelLengthRule)(nil)

func (l *LenientBuyBoxProfileLabelLengthRule) Check(item *LenientBuyBoxProfile) []string {
	size := len(item.Label)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientBuyBoxProfileRateRangeRule struct {
	Min float64
	Max float64
}

var _ LenientBuyBoxProfileRule = (*LenientBuyBoxProfileRateRangeRule)(nil)

func (l *LenientBuyBoxProfileRateRangeRule) Check(item *LenientBuyBoxProfile) []string {
	value := item.Rate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, l.Max))
	}
	return problems
}

type LenientBuyBoxProfileSequenceRangeRule struct {
	Min int
	Max int
}

var _ LenientBuyBoxProfileRule = (*LenientBuyBoxProfileSequenceRangeRule)(nil)

func (l *LenientBuyBoxProfileSequenceRangeRule) Check(item *LenientBuyBoxProfile) []string {
	value := item.Sequence
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LenientBuyBoxProfileRequiredLabelRule struct {
	Message string
}

var _ LenientBuyBoxProfileRule = (*LenientBuyBoxProfileRequiredLabelRule)(nil)

func (l *LenientBuyBoxProfileRequiredLabelRule) Check(item *LenientBuyBoxProfile) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientBuyBoxProfileValidator runs every rule of a lenient buy box profile.
type LenientBuyBoxProfileValidator struct {
	Rules []LenientBuyBoxProfileRule
}

func (l *LenientBuyBoxProfileValidator) Validate(item *LenientBuyBoxProfile) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientBuyBoxProfileValidator) RequireValid(item *LenientBuyBoxProfile) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientBuyBoxProfileValidator) ValidateAll(items []*LenientBuyBoxProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientBuyBoxProfileValidator() *LenientBuyBoxProfileValidator {
	return &LenientBuyBoxProfileValidator{
		Rules: []LenientBuyBoxProfileRule{
			&LenientBuyBoxProfileRequiredSourceRule{Message: "lenient buy box profile needs a value"},
			&LenientBuyBoxProfileLabelLengthRule{MaxLength: 120},
			&LenientBuyBoxProfileRateRangeRule{Min: 3.2, Max: 4410.3},
			&LenientBuyBoxProfileSequenceRangeRule{Min: 64, Max: 120},
			&LenientBuyBoxProfileRequiredLabelRule{Message: "lenient buy box profile needs a value"},
		},
	}
}

// LenientBuyBoxProfileStore keeps lenient buy box profiles by code.
type LenientBuyBoxProfileStore interface {
	Find(code string) (*LenientBuyBoxProfile, bool)
	Save(item *LenientBuyBoxProfile)
	Remove(code string) bool
	List() []*LenientBuyBoxProfile
}

// MemoryLenientBuyBoxProfileStore keeps records in memory, in the order they were first saved.
type MemoryLenientBuyBoxProfileStore struct {
	Items map[string]*LenientBuyBoxProfile
	Order []string
}

var _ LenientBuyBoxProfileStore = (*MemoryLenientBuyBoxProfileStore)(nil)

func (m *MemoryLenientBuyBoxProfileStore) Find(code string) (*LenientBuyBoxProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientBuyBoxProfileStore) Save(item *LenientBuyBoxProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientBuyBoxProfileStore) Remove(code string) bool {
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

func (m *MemoryLenientBuyBoxProfileStore) List() []*LenientBuyBoxProfile {
	out := []*LenientBuyBoxProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientBuyBoxProfileStore() LenientBuyBoxProfileStore {
	return &MemoryLenientBuyBoxProfileStore{Items: map[string]*LenientBuyBoxProfile{}, Order: []string{}}
}

// CachedLenientBuyBoxProfileStore serves reads from a short-lived cache in front of another store.
type CachedLenientBuyBoxProfileStore struct {
	Inner  LenientBuyBoxProfileStore
	Cache  *cache.TTLCache[*LenientBuyBoxProfile]
	Hits   int
	Misses int
}

var _ LenientBuyBoxProfileStore = (*CachedLenientBuyBoxProfileStore)(nil)

func (c *CachedLenientBuyBoxProfileStore) Find(code string) (*LenientBuyBoxProfile, bool) {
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

func (c *CachedLenientBuyBoxProfileStore) Save(item *LenientBuyBoxProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientBuyBoxProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientBuyBoxProfileStore) List() []*LenientBuyBoxProfile {
	return c.Inner.List()
}

func NewCachedLenientBuyBoxProfileStore(inner LenientBuyBoxProfileStore, ttl int, clockValue clock.Clock) LenientBuyBoxProfileStore {
	return &CachedLenientBuyBoxProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientBuyBoxProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientBuyBoxProfileQuery selects lenient buy box profiles. Empty fields match all.
type LenientBuyBoxProfileQuery struct {
	Source          string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (l *LenientBuyBoxProfileQuery) Matches(item *LenientBuyBoxProfile) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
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

func (l *LenientBuyBoxProfileQuery) Apply(items []*LenientBuyBoxProfile) []*LenientBuyBoxProfile {
	matched := collections.Filter(items, func(candidate *LenientBuyBoxProfile) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientBuyBoxProfiles(store LenientBuyBoxProfileStore, query *LenientBuyBoxProfileQuery) []*LenientBuyBoxProfile {
	return query.Apply(store.List())
}

// LenientBuyBoxProfileReport totals of lenient buy box profiles by source.
type LenientBuyBoxProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientBuyBoxProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientBuyBoxProfileReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientBuyBoxProfileReport(title string, items []*LenientBuyBoxProfile, clockValue clock.Clock) *LenientBuyBoxProfileReport {
	groups := collections.GroupBy(items, func(entry *LenientBuyBoxProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientBuyBoxProfile) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientBuyBoxProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientBuyBoxProfileManager moves lenient buy box profiles through their life cycle and keeps a journal of
// what it did.
type LenientBuyBoxProfileManager struct {
	Store     LenientBuyBoxProfileStore
	Validator *LenientBuyBoxProfileValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LenientBuyBoxProfileManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientBuyBoxProfileManager) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient buy box profile %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientBuyBoxProfileStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LenientBuyBoxProfileManager) Close(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient buy box profile %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientBuyBoxProfileStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LenientBuyBoxProfileManager) ReviewStale(cutoff int) int {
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

func NewLenientBuyBoxProfileManager(store LenientBuyBoxProfileStore, clockValue clock.Clock) *LenientBuyBoxProfileManager {
	return &LenientBuyBoxProfileManager{
		Store:     store,
		Validator: DefaultLenientBuyBoxProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyLenientBuyBoxProfile names the band a lenient buy box profile score falls in.
func ClassifyLenientBuyBoxProfile(score float64) string {
	if score < 18.7 {
		return "critical"
	}
	if score < 46.2 {
		return "ok"
	}
	if score < 62.9 {
		return "watch"
	}
	if score < 83.2 {
		return "high"
	}
	return "medium"
}

func LenientBuyBoxProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

// LenientBuyBoxProfileBudgetFit counts how many amounts fit in a budget of 61181.0, in order.
func LenientBuyBoxProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 61181.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeLenientBuyBoxProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
