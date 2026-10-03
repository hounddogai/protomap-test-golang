// Package planprofile holds the fallback promo plan profile records of pricingops's promo plan work, and the
// rules, stores, and calculations around them.
package planprofile

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackPromoPlanProfileStatus where a fallback promo plan profile is in its life cycle.
type FallbackPromoPlanProfileStatus string

const (
	FallbackPromoPlanProfileStatusCreated   FallbackPromoPlanProfileStatus = "created"
	FallbackPromoPlanProfileStatusValidated FallbackPromoPlanProfileStatus = "validated"
	FallbackPromoPlanProfileStatusPublished FallbackPromoPlanProfileStatus = "published"
	FallbackPromoPlanProfileStatusRetired   FallbackPromoPlanProfileStatus = "retired"
)

// FallbackPromoPlanProfile is the record of a fallback promo plan profile and its current status.
type FallbackPromoPlanProfile struct {
	Code       string
	Title      string
	Locale     string
	Timezone   string
	WindowDays int
	Status     FallbackPromoPlanProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPromoPlanProfile) IsTerminal() bool {
	switch f.Status {
	case FallbackPromoPlanProfileStatusRetired:
		return true
	}
	return false
}

func (f *FallbackPromoPlanProfile) CanMoveTo(next FallbackPromoPlanProfileStatus) bool {
	switch f.Status {
	case FallbackPromoPlanProfileStatusCreated:
		return next == FallbackPromoPlanProfileStatusValidated
	case FallbackPromoPlanProfileStatusValidated:
		switch next {
		case FallbackPromoPlanProfileStatusRetired:
			return true
		}
		return false
	case FallbackPromoPlanProfileStatusPublished:
		switch next {
		case FallbackPromoPlanProfileStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackPromoPlanProfile) MoveTo(next FallbackPromoPlanProfileStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback promo plan profile %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackPromoPlanProfile) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FallbackPromoPlanProfile) MeasuredValue() float64 {
	return float64(f.WindowDays)
}

func (f *FallbackPromoPlanProfile) Copy() *FallbackPromoPlanProfile {
	return &FallbackPromoPlanProfile{
		Code:       f.Code,
		Title:      f.Title,
		Locale:     f.Locale,
		Timezone:   f.Timezone,
		WindowDays: f.WindowDays,
		Status:     f.Status,
	}
}

func (f *FallbackPromoPlanProfile) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFallbackPromoPlanProfile starts a fallback promo plan profile in status created.
func NewFallbackPromoPlanProfile(code string, title string) *FallbackPromoPlanProfile {
	return &FallbackPromoPlanProfile{
		Code:       code,
		Title:      title,
		Locale:     "",
		Timezone:   "",
		WindowDays: 0,
		Status:     FallbackPromoPlanProfileStatusCreated,
	}
}

// FallbackPromoPlanProfileRule is a rule a fallback promo plan profile must pass. Check returns its problems,
// or none.
type FallbackPromoPlanProfileRule interface {
	Check(item *FallbackPromoPlanProfile) []string
}

type FallbackPromoPlanProfileLocaleLengthRule struct {
	MaxLength int
}

var _ FallbackPromoPlanProfileRule = (*FallbackPromoPlanProfileLocaleLengthRule)(nil)

func (f *FallbackPromoPlanProfileLocaleLengthRule) Check(item *FallbackPromoPlanProfile) []string {
	size := len(item.Locale)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackPromoPlanProfileAllowedLocaleRule struct {
	Allowed []string
}

var _ FallbackPromoPlanProfileRule = (*FallbackPromoPlanProfileAllowedLocaleRule)(nil)

func (f *FallbackPromoPlanProfileAllowedLocaleRule) Check(item *FallbackPromoPlanProfile) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is unknown", item.Locale)}
	}
	return []string{}
}

type FallbackPromoPlanProfileRequiredTitleRule struct {
	Message string
}

var _ FallbackPromoPlanProfileRule = (*FallbackPromoPlanProfileRequiredTitleRule)(nil)

func (f *FallbackPromoPlanProfileRequiredTitleRule) Check(item *FallbackPromoPlanProfile) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPromoPlanProfileCodePrefixRule struct {
	Prefix string
}

var _ FallbackPromoPlanProfileRule = (*FallbackPromoPlanProfileCodePrefixRule)(nil)

func (f *FallbackPromoPlanProfileCodePrefixRule) Check(item *FallbackPromoPlanProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackPromoPlanProfileCodeLengthRule struct {
	MaxLength int
}

var _ FallbackPromoPlanProfileRule = (*FallbackPromoPlanProfileCodeLengthRule)(nil)

func (f *FallbackPromoPlanProfileCodeLengthRule) Check(item *FallbackPromoPlanProfile) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackPromoPlanProfileValidator runs every rule of a fallback promo plan profile.
type FallbackPromoPlanProfileValidator struct {
	Rules []FallbackPromoPlanProfileRule
}

func (f *FallbackPromoPlanProfileValidator) Validate(item *FallbackPromoPlanProfile) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackPromoPlanProfileValidator) RequireValid(item *FallbackPromoPlanProfile) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPromoPlanProfileValidator) ValidateAll(items []*FallbackPromoPlanProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPromoPlanProfileValidator() *FallbackPromoPlanProfileValidator {
	return &FallbackPromoPlanProfileValidator{
		Rules: []FallbackPromoPlanProfileRule{
			&FallbackPromoPlanProfileLocaleLengthRule{MaxLength: 255},
			&FallbackPromoPlanProfileAllowedLocaleRule{Allowed: []string{"seasonal"}},
			&FallbackPromoPlanProfileRequiredTitleRule{Message: "fallback promo plan profile needs this field"},
			&FallbackPromoPlanProfileCodePrefixRule{Prefix: "REF"},
			&FallbackPromoPlanProfileCodeLengthRule{MaxLength: 16},
		},
	}
}

// FallbackPromoPlanProfileStore keeps fallback promo plan profiles by code.
type FallbackPromoPlanProfileStore interface {
	Find(code string) (*FallbackPromoPlanProfile, bool)
	Save(item *FallbackPromoPlanProfile)
	Remove(code string) bool
	List() []*FallbackPromoPlanProfile
}

// MemoryFallbackPromoPlanProfileStore keeps records in memory, in the order they were first saved.
type MemoryFallbackPromoPlanProfileStore struct {
	Items map[string]*FallbackPromoPlanProfile
	Order []string
}

var _ FallbackPromoPlanProfileStore = (*MemoryFallbackPromoPlanProfileStore)(nil)

func (m *MemoryFallbackPromoPlanProfileStore) Find(code string) (*FallbackPromoPlanProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackPromoPlanProfileStore) Save(item *FallbackPromoPlanProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackPromoPlanProfileStore) Remove(code string) bool {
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

func (m *MemoryFallbackPromoPlanProfileStore) List() []*FallbackPromoPlanProfile {
	out := []*FallbackPromoPlanProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackPromoPlanProfileStore() FallbackPromoPlanProfileStore {
	return &MemoryFallbackPromoPlanProfileStore{
		Items: map[string]*FallbackPromoPlanProfile{},
		Order: []string{},
	}
}

// CachedFallbackPromoPlanProfileStore serves reads from a short-lived cache in front of another store.
type CachedFallbackPromoPlanProfileStore struct {
	Inner  FallbackPromoPlanProfileStore
	Cache  *cache.TTLCache[*FallbackPromoPlanProfile]
	Hits   int
	Misses int
}

var _ FallbackPromoPlanProfileStore = (*CachedFallbackPromoPlanProfileStore)(nil)

func (c *CachedFallbackPromoPlanProfileStore) Find(code string) (*FallbackPromoPlanProfile, bool) {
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

func (c *CachedFallbackPromoPlanProfileStore) Save(item *FallbackPromoPlanProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackPromoPlanProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackPromoPlanProfileStore) List() []*FallbackPromoPlanProfile {
	return c.Inner.List()
}

func NewCachedFallbackPromoPlanProfileStore(inner FallbackPromoPlanProfileStore, ttl int, clockValue clock.Clock) FallbackPromoPlanProfileStore {
	return &CachedFallbackPromoPlanProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackPromoPlanProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackPromoPlanProfileQuery selects fallback promo plan profiles. Empty fields match all.
type FallbackPromoPlanProfileQuery struct {
	Locale        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (f *FallbackPromoPlanProfileQuery) Matches(item *FallbackPromoPlanProfile) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.WindowDays < f.MinWindowDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackPromoPlanProfileQuery) Apply(items []*FallbackPromoPlanProfile) []*FallbackPromoPlanProfile {
	matched := collections.Filter(items, func(candidate *FallbackPromoPlanProfile) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackPromoPlanProfiles(store FallbackPromoPlanProfileStore, query *FallbackPromoPlanProfileQuery) []*FallbackPromoPlanProfile {
	return query.Apply(store.List())
}

// FallbackPromoPlanProfileView how screens and exports show a fallback promo plan profile.
type FallbackPromoPlanProfileView struct {
	Code        string
	Title       string
	LocaleText  string
	Timezone    string
	WindowDays  string
	StatusLabel string
}

func ToFallbackPromoPlanProfileView(item *FallbackPromoPlanProfile) *FallbackPromoPlanProfileView {
	return &FallbackPromoPlanProfileView{
		Code:        item.Code,
		Title:       item.Title,
		LocaleText:  item.Locale,
		Timezone:    item.Timezone,
		WindowDays:  strconv.Itoa(item.WindowDays),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackPromoPlanProfileViews(items []*FallbackPromoPlanProfile) []*FallbackPromoPlanProfileView {
	views := []*FallbackPromoPlanProfileView{}
	for _, item := range items {
		views = append(views, ToFallbackPromoPlanProfileView(item))
	}
	return views
}

func SumFallbackPromoPlanProfileView(view *FallbackPromoPlanProfileView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// ClassifyFallbackPromoPlanProfile names the band a fallback promo plan profile score falls in.
func ClassifyFallbackPromoPlanProfile(score float64) string {
	if score < 35.9 {
		return "medium"
	}
	if score < 72.7 {
		return "low"
	}
	return "minimal"
}

func FallbackPromoPlanProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeFallbackPromoPlanProfileCode puts a fallback promo plan profile code in its canonical FPPP- form.
func NormalizeFallbackPromoPlanProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FPPP-") {
		return clean
	}
	return fmt.Sprintf("FPPP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// FallbackPromoPlanProfileBudgetFit counts how many amounts fit in a budget of 10589.0, in order.
func FallbackPromoPlanProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 10589.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
