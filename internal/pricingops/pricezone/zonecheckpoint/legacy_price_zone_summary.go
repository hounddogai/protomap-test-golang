package zonecheckpoint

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

// LegacyPriceZoneSummaryStatus where a legacy price zone summary is in its life cycle.
type LegacyPriceZoneSummaryStatus string

const (
	LegacyPriceZoneSummaryStatusDraft     LegacyPriceZoneSummaryStatus = "draft"
	LegacyPriceZoneSummaryStatusPending   LegacyPriceZoneSummaryStatus = "pending"
	LegacyPriceZoneSummaryStatusActive    LegacyPriceZoneSummaryStatus = "active"
	LegacyPriceZoneSummaryStatusSuspended LegacyPriceZoneSummaryStatus = "suspended"
	LegacyPriceZoneSummaryStatusClosed    LegacyPriceZoneSummaryStatus = "closed"
)

// LegacyPriceZoneSummary is a legacy price zone summary as the price zone team keeps it.
type LegacyPriceZoneSummary struct {
	Code      string
	Name      string
	GraceDays int
	PromoCode string
	Archived  bool
	Status    LegacyPriceZoneSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyPriceZoneSummary) IsTerminal() bool {
	switch l.Status {
	case LegacyPriceZoneSummaryStatusClosed:
		return true
	}
	return false
}

func (l *LegacyPriceZoneSummary) CanMoveTo(next LegacyPriceZoneSummaryStatus) bool {
	switch l.Status {
	case LegacyPriceZoneSummaryStatusDraft:
		switch next {
		case LegacyPriceZoneSummaryStatusSuspended:
			return true
		}
		return false
	case LegacyPriceZoneSummaryStatusPending:
		return next == LegacyPriceZoneSummaryStatusSuspended || next == LegacyPriceZoneSummaryStatusClosed
	case LegacyPriceZoneSummaryStatusActive:
		switch next {
		case LegacyPriceZoneSummaryStatusClosed:
			return true
		}
		return false
	case LegacyPriceZoneSummaryStatusSuspended:
		switch next {
		case LegacyPriceZoneSummaryStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyPriceZoneSummary) MoveTo(next LegacyPriceZoneSummaryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy price zone summary %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyPriceZoneSummary) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LegacyPriceZoneSummary) MeasuredValue() float64 {
	return float64(l.GraceDays)
}

func (l *LegacyPriceZoneSummary) Copy() *LegacyPriceZoneSummary {
	return &LegacyPriceZoneSummary{
		Code:      l.Code,
		Name:      l.Name,
		GraceDays: l.GraceDays,
		PromoCode: l.PromoCode,
		Archived:  l.Archived,
		Status:    l.Status,
	}
}

func (l *LegacyPriceZoneSummary) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyPriceZoneSummary starts a legacy price zone summary in status draft.
func NewLegacyPriceZoneSummary(code string, name string) *LegacyPriceZoneSummary {
	return &LegacyPriceZoneSummary{
		Code:      code,
		Name:      name,
		GraceDays: 0,
		PromoCode: "",
		Archived:  false,
		Status:    LegacyPriceZoneSummaryStatusDraft,
	}
}

// LegacyPriceZoneSummaryRule is a rule a legacy price zone summary must pass. Check returns its problems, or
// none.
type LegacyPriceZoneSummaryRule interface {
	Check(item *LegacyPriceZoneSummary) []string
}

type LegacyPriceZoneSummaryRequiredPromoCodeRule struct {
	Message string
}

var _ LegacyPriceZoneSummaryRule = (*LegacyPriceZoneSummaryRequiredPromoCodeRule)(nil)

func (l *LegacyPriceZoneSummaryRequiredPromoCodeRule) Check(item *LegacyPriceZoneSummary) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyPriceZoneSummaryNameLengthRule struct {
	MaxLength int
}

var _ LegacyPriceZoneSummaryRule = (*LegacyPriceZoneSummaryNameLengthRule)(nil)

func (l *LegacyPriceZoneSummaryNameLengthRule) Check(item *LegacyPriceZoneSummary) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyPriceZoneSummaryRequiredCodeRule struct {
	Message string
}

var _ LegacyPriceZoneSummaryRule = (*LegacyPriceZoneSummaryRequiredCodeRule)(nil)

func (l *LegacyPriceZoneSummaryRequiredCodeRule) Check(item *LegacyPriceZoneSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyPriceZoneSummaryArchivedGuardRule struct {
	Limit int
}

var _ LegacyPriceZoneSummaryRule = (*LegacyPriceZoneSummaryArchivedGuardRule)(nil)

func (l *LegacyPriceZoneSummaryArchivedGuardRule) Check(item *LegacyPriceZoneSummary) []string {
	if item.Archived && item.GraceDays > l.Limit {
		return []string{fmt.Sprintf("grace days %v exceeds %v while archived", item.GraceDays, l.Limit)}
	}
	return []string{}
}

// LegacyPriceZoneSummaryValidator runs every rule of a legacy price zone summary.
type LegacyPriceZoneSummaryValidator struct {
	Rules []LegacyPriceZoneSummaryRule
}

func (l *LegacyPriceZoneSummaryValidator) Validate(item *LegacyPriceZoneSummary) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (l *LegacyPriceZoneSummaryValidator) RequireValid(item *LegacyPriceZoneSummary) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyPriceZoneSummaryValidator) ValidateAll(items []*LegacyPriceZoneSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyPriceZoneSummaryValidator() *LegacyPriceZoneSummaryValidator {
	return &LegacyPriceZoneSummaryValidator{
		Rules: []LegacyPriceZoneSummaryRule{
			&LegacyPriceZoneSummaryRequiredPromoCodeRule{Message: "legacy price zone summary needs a value"},
			&LegacyPriceZoneSummaryNameLengthRule{MaxLength: 86400},
			&LegacyPriceZoneSummaryRequiredCodeRule{Message: "legacy price zone summary needs this field"},
			&LegacyPriceZoneSummaryArchivedGuardRule{Limit: 1000},
		},
	}
}

// LegacyPriceZoneSummaryStore keeps legacy price zone summaries by code.
type LegacyPriceZoneSummaryStore interface {
	Find(code string) (*LegacyPriceZoneSummary, bool)
	Save(item *LegacyPriceZoneSummary)
	Remove(code string) bool
	List() []*LegacyPriceZoneSummary
}

// MemoryLegacyPriceZoneSummaryStore keeps records in memory, in the order they were first saved.
type MemoryLegacyPriceZoneSummaryStore struct {
	Items map[string]*LegacyPriceZoneSummary
	Order []string
}

var _ LegacyPriceZoneSummaryStore = (*MemoryLegacyPriceZoneSummaryStore)(nil)

func (m *MemoryLegacyPriceZoneSummaryStore) Find(code string) (*LegacyPriceZoneSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyPriceZoneSummaryStore) Save(item *LegacyPriceZoneSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyPriceZoneSummaryStore) Remove(code string) bool {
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

func (m *MemoryLegacyPriceZoneSummaryStore) List() []*LegacyPriceZoneSummary {
	out := []*LegacyPriceZoneSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyPriceZoneSummaryStore() LegacyPriceZoneSummaryStore {
	return &MemoryLegacyPriceZoneSummaryStore{Items: map[string]*LegacyPriceZoneSummary{}, Order: []string{}}
}

// CachedLegacyPriceZoneSummaryStore serves reads from a short-lived cache in front of another store.
type CachedLegacyPriceZoneSummaryStore struct {
	Inner  LegacyPriceZoneSummaryStore
	Cache  *cache.TTLCache[*LegacyPriceZoneSummary]
	Hits   int
	Misses int
}

var _ LegacyPriceZoneSummaryStore = (*CachedLegacyPriceZoneSummaryStore)(nil)

func (c *CachedLegacyPriceZoneSummaryStore) Find(code string) (*LegacyPriceZoneSummary, bool) {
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

func (c *CachedLegacyPriceZoneSummaryStore) Save(item *LegacyPriceZoneSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyPriceZoneSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyPriceZoneSummaryStore) List() []*LegacyPriceZoneSummary {
	return c.Inner.List()
}

func NewCachedLegacyPriceZoneSummaryStore(inner LegacyPriceZoneSummaryStore, ttl int, clockValue clock.Clock) LegacyPriceZoneSummaryStore {
	return &CachedLegacyPriceZoneSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyPriceZoneSummary](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyPriceZoneSummaryQuery selects legacy price zone summaries. Empty fields match all.
type LegacyPriceZoneSummaryQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (l *LegacyPriceZoneSummaryQuery) Matches(item *LegacyPriceZoneSummary) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.GraceDays < l.MinGraceDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyPriceZoneSummaryQuery) Apply(items []*LegacyPriceZoneSummary) []*LegacyPriceZoneSummary {
	matched := collections.Filter(items, func(candidate *LegacyPriceZoneSummary) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyPriceZoneSummaries(store LegacyPriceZoneSummaryStore, query *LegacyPriceZoneSummaryQuery) []*LegacyPriceZoneSummary {
	return query.Apply(store.List())
}

// LegacyPriceZoneSummaryView how screens and exports show a legacy price zone summary.
type LegacyPriceZoneSummaryView struct {
	Code        string
	Name        string
	GraceDays   string
	PromoCode   string
	Archived    string
	StatusLabel string
}

func ToLegacyPriceZoneSummaryView(item *LegacyPriceZoneSummary) *LegacyPriceZoneSummaryView {
	return &LegacyPriceZoneSummaryView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 80),
		GraceDays:   strconv.Itoa(item.GraceDays),
		PromoCode:   text.Truncate(item.PromoCode, 80),
		Archived:    fmt.Sprintf("%v", item.Archived),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyPriceZoneSummaryViews(items []*LegacyPriceZoneSummary) []*LegacyPriceZoneSummaryView {
	views := []*LegacyPriceZoneSummaryView{}
	for _, item := range items {
		views = append(views, ToLegacyPriceZoneSummaryView(item))
	}
	return views
}

func SumLegacyPriceZoneSummaryView(view *LegacyPriceZoneSummaryView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedGraceDays), nil
}

// ProbeLegacyPriceZoneSummary runs the default retry policy against a probe that succeeds late.
func ProbeLegacyPriceZoneSummary() int {
	policy := retry.DefaultPolicy("legacy-price-zone-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LegacyPriceZoneSummaryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.12
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
