// Package preference holds the forecast run preference records of replenishment's forecast run work, and the
// rules, stores, and calculations around them.
package preference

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

// ForecastRunPreferenceStatus where a forecast run preference is in its life cycle.
type ForecastRunPreferenceStatus string

const (
	ForecastRunPreferenceStatusRequested ForecastRunPreferenceStatus = "requested"
	ForecastRunPreferenceStatusGranted   ForecastRunPreferenceStatus = "granted"
	ForecastRunPreferenceStatusRevoked   ForecastRunPreferenceStatus = "revoked"
	ForecastRunPreferenceStatusExpired   ForecastRunPreferenceStatus = "expired"
)

// ForecastRunPreference is a forecast run preference. Its code is unique within a tenant.
type ForecastRunPreference struct {
	Code     string
	Name     string
	Ceiling  float64
	Timezone string
	Active   bool
	Approved bool
	Status   ForecastRunPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunPreference) IsTerminal() bool {
	switch f.Status {
	case ForecastRunPreferenceStatusExpired:
		return true
	}
	return false
}

func (f *ForecastRunPreference) CanMoveTo(next ForecastRunPreferenceStatus) bool {
	switch f.Status {
	case ForecastRunPreferenceStatusRequested:
		return next == ForecastRunPreferenceStatusGranted
	case ForecastRunPreferenceStatusGranted:
		switch next {
		case ForecastRunPreferenceStatusRevoked, ForecastRunPreferenceStatusExpired:
			return true
		}
		return false
	case ForecastRunPreferenceStatusRevoked:
		switch next {
		case ForecastRunPreferenceStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunPreference) MoveTo(next ForecastRunPreferenceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run preference %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunPreference) Label() string {
	return fmt.Sprintf("%v %v", "forecast run preference", f.Code)
}

func (f *ForecastRunPreference) MeasuredValue() float64 {
	return f.Ceiling
}

func (f *ForecastRunPreference) Copy() *ForecastRunPreference {
	return &ForecastRunPreference{
		Code:     f.Code,
		Name:     f.Name,
		Ceiling:  f.Ceiling,
		Timezone: f.Timezone,
		Active:   f.Active,
		Approved: f.Approved,
		Status:   f.Status,
	}
}

func (f *ForecastRunPreference) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewForecastRunPreference starts a forecast run preference in status requested.
func NewForecastRunPreference(code string, name string) *ForecastRunPreference {
	return &ForecastRunPreference{
		Code:     code,
		Name:     name,
		Ceiling:  0.0,
		Timezone: "",
		Active:   false,
		Approved: false,
		Status:   ForecastRunPreferenceStatusRequested,
	}
}

// ForecastRunPreferenceRule is a rule a forecast run preference must pass. Check returns its problems, or
// none.
type ForecastRunPreferenceRule interface {
	Check(item *ForecastRunPreference) []string
}

type ForecastRunPreferenceRequiredNameRule struct {
	Message string
}

var _ ForecastRunPreferenceRule = (*ForecastRunPreferenceRequiredNameRule)(nil)

func (f *ForecastRunPreferenceRequiredNameRule) Check(item *ForecastRunPreference) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunPreferenceRequiredCodeRule struct {
	Message string
}

var _ ForecastRunPreferenceRule = (*ForecastRunPreferenceRequiredCodeRule)(nil)

func (f *ForecastRunPreferenceRequiredCodeRule) Check(item *ForecastRunPreference) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunPreferenceRule = (*ForecastRunPreferenceCodeLengthRule)(nil)

func (f *ForecastRunPreferenceCodeLengthRule) Check(item *ForecastRunPreference) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunPreferenceTimezoneLengthRule struct {
	MaxLength int
}

var _ ForecastRunPreferenceRule = (*ForecastRunPreferenceTimezoneLengthRule)(nil)

func (f *ForecastRunPreferenceTimezoneLengthRule) Check(item *ForecastRunPreference) []string {
	size := len(item.Timezone)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunPreferenceCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunPreferenceRule = (*ForecastRunPreferenceCodePrefixRule)(nil)

func (f *ForecastRunPreferenceCodePrefixRule) Check(item *ForecastRunPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// ForecastRunPreferenceValidator runs every rule of a forecast run preference.
type ForecastRunPreferenceValidator struct {
	Rules []ForecastRunPreferenceRule
}

func (f *ForecastRunPreferenceValidator) Validate(item *ForecastRunPreference) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunPreferenceValidator) RequireValid(item *ForecastRunPreference) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunPreferenceValidator) ValidateAll(items []*ForecastRunPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunPreferenceValidator() *ForecastRunPreferenceValidator {
	return &ForecastRunPreferenceValidator{
		Rules: []ForecastRunPreferenceRule{
			&ForecastRunPreferenceRequiredNameRule{Message: "forecast run preference needs an entry"},
			&ForecastRunPreferenceRequiredCodeRule{Message: "forecast run preference needs a value"},
			&ForecastRunPreferenceCodeLengthRule{MaxLength: 16},
			&ForecastRunPreferenceTimezoneLengthRule{MaxLength: 64},
			&ForecastRunPreferenceCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ForecastRunPreferenceStore keeps forecast run preferences by code.
type ForecastRunPreferenceStore interface {
	Find(code string) (*ForecastRunPreference, bool)
	Save(item *ForecastRunPreference)
	Remove(code string) bool
	List() []*ForecastRunPreference
}

// MemoryForecastRunPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunPreferenceStore struct {
	Items map[string]*ForecastRunPreference
	Order []string
}

var _ ForecastRunPreferenceStore = (*MemoryForecastRunPreferenceStore)(nil)

func (m *MemoryForecastRunPreferenceStore) Find(code string) (*ForecastRunPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunPreferenceStore) Save(item *ForecastRunPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunPreferenceStore) Remove(code string) bool {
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

func (m *MemoryForecastRunPreferenceStore) List() []*ForecastRunPreference {
	out := []*ForecastRunPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunPreferenceStore() ForecastRunPreferenceStore {
	return &MemoryForecastRunPreferenceStore{Items: map[string]*ForecastRunPreference{}, Order: []string{}}
}

// CachedForecastRunPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunPreferenceStore struct {
	Inner  ForecastRunPreferenceStore
	Cache  *cache.TTLCache[*ForecastRunPreference]
	Hits   int
	Misses int
}

var _ ForecastRunPreferenceStore = (*CachedForecastRunPreferenceStore)(nil)

func (c *CachedForecastRunPreferenceStore) Find(code string) (*ForecastRunPreference, bool) {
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

func (c *CachedForecastRunPreferenceStore) Save(item *ForecastRunPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunPreferenceStore) List() []*ForecastRunPreference {
	return c.Inner.List()
}

func NewCachedForecastRunPreferenceStore(inner ForecastRunPreferenceStore, ttl int, clockValue clock.Clock) ForecastRunPreferenceStore {
	return &CachedForecastRunPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunPreferenceQuery selects forecast run preferences. Empty fields match all.
type ForecastRunPreferenceQuery struct {
	Name       string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (f *ForecastRunPreferenceQuery) Matches(item *ForecastRunPreference) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Ceiling < f.MinCeiling {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunPreferenceQuery) Apply(items []*ForecastRunPreference) []*ForecastRunPreference {
	matched := collections.Filter(items, func(candidate *ForecastRunPreference) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunPreferences(store ForecastRunPreferenceStore, query *ForecastRunPreferenceQuery) []*ForecastRunPreference {
	return query.Apply(store.List())
}

// ForecastRunPreferenceView how screens and exports show a forecast run preference.
type ForecastRunPreferenceView struct {
	Code         string
	Name         string
	Ceiling      string
	Timezone     string
	Active       string
	ApprovedText string
	StatusLabel  string
}

func ToForecastRunPreferenceView(item *ForecastRunPreference) *ForecastRunPreferenceView {
	return &ForecastRunPreferenceView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 120),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Timezone:     item.Timezone,
		Active:       fmt.Sprintf("%v", item.Active),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunPreferenceViews(items []*ForecastRunPreference) []*ForecastRunPreferenceView {
	views := []*ForecastRunPreferenceView{}
	for _, item := range items {
		views = append(views, ToForecastRunPreferenceView(item))
	}
	return views
}

func SumForecastRunPreferenceView(view *ForecastRunPreferenceView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return parsedCeiling, nil
}

// ForecastRunPreferenceReport totals of forecast run preferences by name.
type ForecastRunPreferenceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunPreferenceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunPreferenceReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildForecastRunPreferenceReport(title string, items []*ForecastRunPreference, clockValue clock.Clock) *ForecastRunPreferenceReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunPreference) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunPreference) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunPreferenceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ForecastRunPreferenceDesk moves forecast run preferences through their life cycle and keeps a journal of
// what it did.
type ForecastRunPreferenceDesk struct {
	Store     ForecastRunPreferenceStore
	Validator *ForecastRunPreferenceValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *ForecastRunPreferenceDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunPreferenceDesk) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run preference %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunPreferenceStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *ForecastRunPreferenceDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run preference %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunPreferenceStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *ForecastRunPreferenceDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewForecastRunPreferenceDesk(store ForecastRunPreferenceStore, clockValue clock.Clock) *ForecastRunPreferenceDesk {
	return &ForecastRunPreferenceDesk{
		Store:     store,
		Validator: DefaultForecastRunPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeForecastRunPreference runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunPreference() int {
	policy := retry.DefaultPolicy("forecast-run-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ForecastRunPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func ForecastRunPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
