// Package preference holds the fallback handover preference records of storeops's handover work, and the
// rules, stores, and calculations around them.
package preference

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

// FallbackHandoverPreferenceStatus where a fallback handover preference is in its life cycle.
type FallbackHandoverPreferenceStatus string

const (
	FallbackHandoverPreferenceStatusOpen     FallbackHandoverPreferenceStatus = "open"
	FallbackHandoverPreferenceStatusInReview FallbackHandoverPreferenceStatus = "in_review"
	FallbackHandoverPreferenceStatusResolved FallbackHandoverPreferenceStatus = "resolved"
	FallbackHandoverPreferenceStatusReopened FallbackHandoverPreferenceStatus = "reopened"
	FallbackHandoverPreferenceStatusArchived FallbackHandoverPreferenceStatus = "archived"
)

// FallbackHandoverPreference is one fallback handover preference, with what the planners need to act on it.
type FallbackHandoverPreference struct {
	Code            string
	Title           string
	Unit            string
	Weight          float64
	Currency        string
	Notes           string
	Aisle           string
	WindowDays      int
	DurationMinutes int
	VendorID        string
	GraceDays       int
	Status          FallbackHandoverPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackHandoverPreference) IsTerminal() bool {
	switch f.Status {
	case FallbackHandoverPreferenceStatusArchived:
		return true
	}
	return false
}

func (f *FallbackHandoverPreference) CanMoveTo(next FallbackHandoverPreferenceStatus) bool {
	switch f.Status {
	case FallbackHandoverPreferenceStatusOpen:
		return next == FallbackHandoverPreferenceStatusArchived
	case FallbackHandoverPreferenceStatusInReview:
		return next == FallbackHandoverPreferenceStatusResolved
	case FallbackHandoverPreferenceStatusResolved:
		return next == FallbackHandoverPreferenceStatusReopened || next == FallbackHandoverPreferenceStatusArchived
	case FallbackHandoverPreferenceStatusReopened:
		return next == FallbackHandoverPreferenceStatusArchived
	}
	return false
}

func (f *FallbackHandoverPreference) MoveTo(next FallbackHandoverPreferenceStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback handover preference %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackHandoverPreference) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FallbackHandoverPreference) EffectiveExposure() float64 {
	return math.Round((float64(f.WindowDays)-f.Weight)*100) / 100
}

func (f *FallbackHandoverPreference) Copy() *FallbackHandoverPreference {
	return &FallbackHandoverPreference{
		Code:            f.Code,
		Title:           f.Title,
		Unit:            f.Unit,
		Weight:          f.Weight,
		Currency:        f.Currency,
		Notes:           f.Notes,
		Aisle:           f.Aisle,
		WindowDays:      f.WindowDays,
		DurationMinutes: f.DurationMinutes,
		VendorID:        f.VendorID,
		GraceDays:       f.GraceDays,
		Status:          f.Status,
	}
}

func (f *FallbackHandoverPreference) GroupKey() string {
	return text.Normalize(f.Unit)
}

// NewFallbackHandoverPreference starts a fallback handover preference in status open.
func NewFallbackHandoverPreference(code string, title string) *FallbackHandoverPreference {
	return &FallbackHandoverPreference{
		Code:            code,
		Title:           title,
		Unit:            "",
		Weight:          0.0,
		Currency:        "",
		Notes:           "",
		Aisle:           "",
		WindowDays:      0,
		DurationMinutes: 0,
		VendorID:        "",
		GraceDays:       0,
		Status:          FallbackHandoverPreferenceStatusOpen,
	}
}

// FallbackHandoverPreferenceRule is a rule a fallback handover preference must pass. Check returns its
// problems, or none.
type FallbackHandoverPreferenceRule interface {
	Check(item *FallbackHandoverPreference) []string
}

type FallbackHandoverPreferenceWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ FallbackHandoverPreferenceRule = (*FallbackHandoverPreferenceWindowDaysRangeRule)(nil)

func (f *FallbackHandoverPreferenceWindowDaysRangeRule) Check(item *FallbackHandoverPreference) []string {
	value := item.WindowDays
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackHandoverPreferenceTitleLengthRule struct {
	MaxLength int
}

var _ FallbackHandoverPreferenceRule = (*FallbackHandoverPreferenceTitleLengthRule)(nil)

func (f *FallbackHandoverPreferenceTitleLengthRule) Check(item *FallbackHandoverPreference) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackHandoverPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ FallbackHandoverPreferenceRule = (*FallbackHandoverPreferenceCodeLengthRule)(nil)

func (f *FallbackHandoverPreferenceCodeLengthRule) Check(item *FallbackHandoverPreference) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackHandoverPreferenceValidator runs every rule of a fallback handover preference.
type FallbackHandoverPreferenceValidator struct {
	Rules []FallbackHandoverPreferenceRule
}

func (f *FallbackHandoverPreferenceValidator) Validate(item *FallbackHandoverPreference) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackHandoverPreferenceValidator) RequireValid(item *FallbackHandoverPreference) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackHandoverPreferenceValidator) ValidateAll(items []*FallbackHandoverPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackHandoverPreferenceValidator() *FallbackHandoverPreferenceValidator {
	return &FallbackHandoverPreferenceValidator{
		Rules: []FallbackHandoverPreferenceRule{
			&FallbackHandoverPreferenceWindowDaysRangeRule{Min: 32, Max: 1000},
			&FallbackHandoverPreferenceTitleLengthRule{MaxLength: 16},
			&FallbackHandoverPreferenceCodeLengthRule{MaxLength: 86400},
		},
	}
}

// FallbackHandoverPreferenceStore keeps fallback handover preferences by code.
type FallbackHandoverPreferenceStore interface {
	Find(code string) (*FallbackHandoverPreference, bool)
	Save(item *FallbackHandoverPreference)
	Remove(code string) bool
	List() []*FallbackHandoverPreference
}

// MemoryFallbackHandoverPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryFallbackHandoverPreferenceStore struct {
	Items map[string]*FallbackHandoverPreference
	Order []string
}

var _ FallbackHandoverPreferenceStore = (*MemoryFallbackHandoverPreferenceStore)(nil)

func (m *MemoryFallbackHandoverPreferenceStore) Find(code string) (*FallbackHandoverPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackHandoverPreferenceStore) Save(item *FallbackHandoverPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackHandoverPreferenceStore) Remove(code string) bool {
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

func (m *MemoryFallbackHandoverPreferenceStore) List() []*FallbackHandoverPreference {
	out := []*FallbackHandoverPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackHandoverPreferenceStore() FallbackHandoverPreferenceStore {
	return &MemoryFallbackHandoverPreferenceStore{
		Items: map[string]*FallbackHandoverPreference{},
		Order: []string{},
	}
}

// CachedFallbackHandoverPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedFallbackHandoverPreferenceStore struct {
	Inner  FallbackHandoverPreferenceStore
	Cache  *cache.TTLCache[*FallbackHandoverPreference]
	Hits   int
	Misses int
}

var _ FallbackHandoverPreferenceStore = (*CachedFallbackHandoverPreferenceStore)(nil)

func (c *CachedFallbackHandoverPreferenceStore) Find(code string) (*FallbackHandoverPreference, bool) {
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

func (c *CachedFallbackHandoverPreferenceStore) Save(item *FallbackHandoverPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackHandoverPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackHandoverPreferenceStore) List() []*FallbackHandoverPreference {
	return c.Inner.List()
}

func NewCachedFallbackHandoverPreferenceStore(inner FallbackHandoverPreferenceStore, ttl int, clockValue clock.Clock) FallbackHandoverPreferenceStore {
	return &CachedFallbackHandoverPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackHandoverPreference](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackHandoverPreferenceQuery selects fallback handover preferences. Empty fields match all.
type FallbackHandoverPreferenceQuery struct {
	Unit         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (f *FallbackHandoverPreferenceQuery) Matches(item *FallbackHandoverPreference) bool {
	if f.Unit != "" && text.Normalize(item.Unit) != text.Normalize(f.Unit) {
		return false
	}
	if item.GraceDays < f.MinGraceDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackHandoverPreferenceQuery) Apply(items []*FallbackHandoverPreference) []*FallbackHandoverPreference {
	matched := collections.Filter(items, func(candidate *FallbackHandoverPreference) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackHandoverPreferences(store FallbackHandoverPreferenceStore, query *FallbackHandoverPreferenceQuery) []*FallbackHandoverPreference {
	return query.Apply(store.List())
}

// FallbackHandoverPreferenceView how screens and exports show a fallback handover preference.
type FallbackHandoverPreferenceView struct {
	CodeText        string
	Title           string
	Unit            string
	Weight          string
	Currency        string
	Notes           string
	Aisle           string
	WindowDays      string
	DurationMinutes string
	VendorIDText    string
	GraceDays       string
	StatusLabel     string
}

func ToFallbackHandoverPreferenceView(item *FallbackHandoverPreference) *FallbackHandoverPreferenceView {
	return &FallbackHandoverPreferenceView{
		CodeText:        text.Truncate(item.Code, 40),
		Title:           item.Title,
		Unit:            item.Unit,
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Currency:        item.Currency,
		Notes:           item.Notes,
		Aisle:           item.Aisle,
		WindowDays:      strconv.Itoa(item.WindowDays),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		VendorIDText:    text.Truncate(item.VendorID, 40),
		GraceDays:       strconv.Itoa(item.GraceDays),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackHandoverPreferenceViews(items []*FallbackHandoverPreference) []*FallbackHandoverPreferenceView {
	views := []*FallbackHandoverPreferenceView{}
	for _, item := range items {
		views = append(views, ToFallbackHandoverPreferenceView(item))
	}
	return views
}

func SumFallbackHandoverPreferenceView(view *FallbackHandoverPreferenceView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedWeight + float64(parsedWindowDays) + float64(parsedDurationMinutes), nil
}

// FallbackHandoverPreferenceDesk moves fallback handover preferences through their life cycle and keeps a
// journal of what it did.
type FallbackHandoverPreferenceDesk struct {
	Store     FallbackHandoverPreferenceStore
	Validator *FallbackHandoverPreferenceValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FallbackHandoverPreferenceDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackHandoverPreferenceDesk) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback handover preference %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackHandoverPreferenceStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FallbackHandoverPreferenceDesk) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback handover preference %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackHandoverPreferenceStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FallbackHandoverPreferenceDesk) Sweep(cutoff int) int {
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

func NewFallbackHandoverPreferenceDesk(store FallbackHandoverPreferenceStore, clockValue clock.Clock) *FallbackHandoverPreferenceDesk {
	return &FallbackHandoverPreferenceDesk{
		Store:     store,
		Validator: DefaultFallbackHandoverPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeFallbackHandoverPreferenceCode puts a fallback handover preference code in its canonical FHP-
// form.
func NormalizeFallbackHandoverPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FHP-") {
		return clean
	}
	return fmt.Sprintf("FHP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFallbackHandoverPreference runs the default retry policy against a probe that succeeds late.
func ProbeFallbackHandoverPreference() int {
	policy := retry.DefaultPolicy("fallback-handover-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackHandoverPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// ClassifyFallbackHandoverPreference names the band a fallback handover preference score falls in.
func ClassifyFallbackHandoverPreference(score float64) string {
	if score < 25.2 {
		return "critical"
	}
	if score < 53.8 {
		return "ok"
	}
	return "minimal"
}
