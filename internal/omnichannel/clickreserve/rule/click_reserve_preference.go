package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReservePreferenceStatus where a click reserve preference is in its life cycle.
type ClickReservePreferenceStatus string

const (
	ClickReservePreferenceStatusDraft     ClickReservePreferenceStatus = "draft"
	ClickReservePreferenceStatusPending   ClickReservePreferenceStatus = "pending"
	ClickReservePreferenceStatusActive    ClickReservePreferenceStatus = "active"
	ClickReservePreferenceStatusSuspended ClickReservePreferenceStatus = "suspended"
	ClickReservePreferenceStatusClosed    ClickReservePreferenceStatus = "closed"
)

// ClickReservePreference is the record of a click reserve preference and its current status.
type ClickReservePreference struct {
	Code            string
	Title           string
	Attempts        int
	Active          bool
	DurationMinutes int
	Status          ClickReservePreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReservePreference) IsTerminal() bool {
	switch c.Status {
	case ClickReservePreferenceStatusClosed:
		return true
	}
	return false
}

func (c *ClickReservePreference) CanMoveTo(next ClickReservePreferenceStatus) bool {
	switch c.Status {
	case ClickReservePreferenceStatusDraft:
		return next == ClickReservePreferenceStatusPending || next == ClickReservePreferenceStatusActive
	case ClickReservePreferenceStatusPending:
		return next == ClickReservePreferenceStatusActive || next == ClickReservePreferenceStatusClosed
	case ClickReservePreferenceStatusActive:
		return next == ClickReservePreferenceStatusSuspended
	case ClickReservePreferenceStatusSuspended:
		return next == ClickReservePreferenceStatusClosed
	}
	return false
}

func (c *ClickReservePreference) MoveTo(next ClickReservePreferenceStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve preference %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReservePreference) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *ClickReservePreference) EffectiveValue() float64 {
	return math.Round((float64(c.Attempts)+float64(c.DurationMinutes))*100) / 100
}

func (c *ClickReservePreference) Copy() *ClickReservePreference {
	return &ClickReservePreference{
		Code:            c.Code,
		Title:           c.Title,
		Attempts:        c.Attempts,
		Active:          c.Active,
		DurationMinutes: c.DurationMinutes,
		Status:          c.Status,
	}
}

func (c *ClickReservePreference) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClickReservePreference starts a click reserve preference in status draft.
func NewClickReservePreference(code string, title string) *ClickReservePreference {
	return &ClickReservePreference{
		Code:            code,
		Title:           title,
		Attempts:        0,
		Active:          false,
		DurationMinutes: 0,
		Status:          ClickReservePreferenceStatusDraft,
	}
}

// ClickReservePreferenceRule is a rule a click reserve preference must pass. Check returns its problems, or
// none.
type ClickReservePreferenceRule interface {
	Check(item *ClickReservePreference) []string
}

type ClickReservePreferenceCodePrefixRule struct {
	Prefix string
}

var _ ClickReservePreferenceRule = (*ClickReservePreferenceCodePrefixRule)(nil)

func (c *ClickReservePreferenceCodePrefixRule) Check(item *ClickReservePreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReservePreferenceAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ClickReservePreferenceRule = (*ClickReservePreferenceAttemptsRangeRule)(nil)

func (c *ClickReservePreferenceAttemptsRangeRule) Check(item *ClickReservePreference) []string {
	value := item.Attempts
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClickReservePreferenceCodeLengthRule struct {
	MaxLength int
}

var _ ClickReservePreferenceRule = (*ClickReservePreferenceCodeLengthRule)(nil)

func (c *ClickReservePreferenceCodeLengthRule) Check(item *ClickReservePreference) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReservePreferenceTitleLengthRule struct {
	MaxLength int
}

var _ ClickReservePreferenceRule = (*ClickReservePreferenceTitleLengthRule)(nil)

func (c *ClickReservePreferenceTitleLengthRule) Check(item *ClickReservePreference) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReservePreferenceActiveGuardRule struct {
	Limit int
}

var _ ClickReservePreferenceRule = (*ClickReservePreferenceActiveGuardRule)(nil)

func (c *ClickReservePreferenceActiveGuardRule) Check(item *ClickReservePreference) []string {
	if item.Active && item.Attempts > c.Limit {
		return []string{fmt.Sprintf("attempts %v exceeds %v while active", item.Attempts, c.Limit)}
	}
	return []string{}
}

// ClickReservePreferenceValidator runs every rule of a click reserve preference.
type ClickReservePreferenceValidator struct {
	Rules []ClickReservePreferenceRule
}

func (c *ClickReservePreferenceValidator) Validate(item *ClickReservePreference) []string {
	problems := []string{}
	for _, ruleValue := range c.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (c *ClickReservePreferenceValidator) RequireValid(item *ClickReservePreference) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReservePreferenceValidator) ValidateAll(items []*ClickReservePreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReservePreferenceValidator() *ClickReservePreferenceValidator {
	return &ClickReservePreferenceValidator{
		Rules: []ClickReservePreferenceRule{
			&ClickReservePreferenceCodePrefixRule{Prefix: "ACM"},
			&ClickReservePreferenceAttemptsRangeRule{Min: 1000, Max: 1000},
			&ClickReservePreferenceCodeLengthRule{MaxLength: 86400},
			&ClickReservePreferenceTitleLengthRule{MaxLength: 16},
			&ClickReservePreferenceActiveGuardRule{Limit: 86400},
		},
	}
}

// ClickReservePreferenceStore keeps click reserve preferences by code.
type ClickReservePreferenceStore interface {
	Find(code string) (*ClickReservePreference, bool)
	Save(item *ClickReservePreference)
	Remove(code string) bool
	List() []*ClickReservePreference
}

// MemoryClickReservePreferenceStore keeps records in memory, in the order they were first saved.
type MemoryClickReservePreferenceStore struct {
	Items map[string]*ClickReservePreference
	Order []string
}

var _ ClickReservePreferenceStore = (*MemoryClickReservePreferenceStore)(nil)

func (m *MemoryClickReservePreferenceStore) Find(code string) (*ClickReservePreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReservePreferenceStore) Save(item *ClickReservePreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReservePreferenceStore) Remove(code string) bool {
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

func (m *MemoryClickReservePreferenceStore) List() []*ClickReservePreference {
	out := []*ClickReservePreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReservePreferenceStore() ClickReservePreferenceStore {
	return &MemoryClickReservePreferenceStore{Items: map[string]*ClickReservePreference{}, Order: []string{}}
}

// CachedClickReservePreferenceStore serves reads from a short-lived cache in front of another store.
type CachedClickReservePreferenceStore struct {
	Inner  ClickReservePreferenceStore
	Cache  *cache.TTLCache[*ClickReservePreference]
	Hits   int
	Misses int
}

var _ ClickReservePreferenceStore = (*CachedClickReservePreferenceStore)(nil)

func (c *CachedClickReservePreferenceStore) Find(code string) (*ClickReservePreference, bool) {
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

func (c *CachedClickReservePreferenceStore) Save(item *ClickReservePreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReservePreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReservePreferenceStore) List() []*ClickReservePreference {
	return c.Inner.List()
}

func NewCachedClickReservePreferenceStore(inner ClickReservePreferenceStore, ttl int, clockValue clock.Clock) ClickReservePreferenceStore {
	return &CachedClickReservePreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReservePreference](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReservePreferenceQuery selects click reserve preferences. Empty fields match all.
type ClickReservePreferenceQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (c *ClickReservePreferenceQuery) Matches(item *ClickReservePreference) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Attempts < c.MinAttempts {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReservePreferenceQuery) Apply(items []*ClickReservePreference) []*ClickReservePreference {
	matched := collections.Filter(items, func(candidate *ClickReservePreference) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReservePreferences(store ClickReservePreferenceStore, query *ClickReservePreferenceQuery) []*ClickReservePreference {
	return query.Apply(store.List())
}

// ClickReservePreferenceReport totals of click reserve preferences by title.
type ClickReservePreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReservePreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReservePreferenceReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildClickReservePreferenceReport(title string, items []*ClickReservePreference, clockValue clock.Clock) *ClickReservePreferenceReport {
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
	return &ClickReservePreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReservePreferenceBudgetFit counts how many amounts fit in a budget of 90572.0, in order.
func ClickReservePreferenceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90572.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReservePreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeClickReservePreference runs the default retry policy against a probe that succeeds late.
func ProbeClickReservePreference() int {
	policy := retry.DefaultPolicy("click-reserve-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyClickReservePreference names the band a click reserve preference score falls in.
func ClassifyClickReservePreference(score float64) string {
	if score < 18.1 {
		return "high"
	}
	if score < 28.9 {
		return "minimal"
	}
	if score < 51.7 {
		return "low"
	}
	if score < 71.5 {
		return "elevated"
	}
	return "ok"
}
