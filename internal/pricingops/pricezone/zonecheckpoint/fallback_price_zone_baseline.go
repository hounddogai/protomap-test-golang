package zonecheckpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackPriceZoneBaselineStatus where a fallback price zone baseline is in its life cycle.
type FallbackPriceZoneBaselineStatus string

const (
	FallbackPriceZoneBaselineStatusRequested FallbackPriceZoneBaselineStatus = "requested"
	FallbackPriceZoneBaselineStatusGranted   FallbackPriceZoneBaselineStatus = "granted"
	FallbackPriceZoneBaselineStatusRevoked   FallbackPriceZoneBaselineStatus = "revoked"
	FallbackPriceZoneBaselineStatusExpired   FallbackPriceZoneBaselineStatus = "expired"
)

// FallbackPriceZoneBaseline is one fallback price zone baseline, with what the planners need to act on it.
type FallbackPriceZoneBaseline struct {
	Code      string
	Title     string
	Discount  float64
	StoreID   string
	Minimum   float64
	Active    bool
	Ceiling   float64
	Revision  int
	Rate      float64
	Maximum   float64
	CreatedAt int
	Status    FallbackPriceZoneBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackPriceZoneBaseline) IsTerminal() bool {
	switch f.Status {
	case FallbackPriceZoneBaselineStatusExpired:
		return true
	}
	return false
}

func (f *FallbackPriceZoneBaseline) CanMoveTo(next FallbackPriceZoneBaselineStatus) bool {
	switch f.Status {
	case FallbackPriceZoneBaselineStatusRequested:
		switch next {
		case FallbackPriceZoneBaselineStatusRevoked:
			return true
		}
		return false
	case FallbackPriceZoneBaselineStatusGranted:
		return next == FallbackPriceZoneBaselineStatusRevoked || next == FallbackPriceZoneBaselineStatusExpired
	case FallbackPriceZoneBaselineStatusRevoked:
		switch next {
		case FallbackPriceZoneBaselineStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackPriceZoneBaseline) MoveTo(next FallbackPriceZoneBaselineStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback price zone baseline %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	f.Revision += 1
	return nil
}

func (f *FallbackPriceZoneBaseline) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Title)
}

func (f *FallbackPriceZoneBaseline) WeightedValue() float64 {
	return math.Round((float64(f.Revision)-f.Ceiling)*100) / 100
}

func (f *FallbackPriceZoneBaseline) Copy() *FallbackPriceZoneBaseline {
	return &FallbackPriceZoneBaseline{
		Code:      f.Code,
		Title:     f.Title,
		Discount:  f.Discount,
		StoreID:   f.StoreID,
		Minimum:   f.Minimum,
		Active:    f.Active,
		Ceiling:   f.Ceiling,
		Revision:  f.Revision,
		Rate:      f.Rate,
		Maximum:   f.Maximum,
		CreatedAt: f.CreatedAt,
		Status:    f.Status,
	}
}

func (f *FallbackPriceZoneBaseline) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFallbackPriceZoneBaseline starts a fallback price zone baseline in status requested.
func NewFallbackPriceZoneBaseline(code string, title string) *FallbackPriceZoneBaseline {
	return &FallbackPriceZoneBaseline{
		Code:      code,
		Title:     title,
		Discount:  0.0,
		StoreID:   "",
		Minimum:   0.0,
		Active:    false,
		Ceiling:   0.0,
		Revision:  0,
		Rate:      0.0,
		Maximum:   0.0,
		CreatedAt: 0,
		Status:    FallbackPriceZoneBaselineStatusRequested,
	}
}

// FallbackPriceZoneBaselineRule is a rule a fallback price zone baseline must pass. Check returns its
// problems, or none.
type FallbackPriceZoneBaselineRule interface {
	Check(item *FallbackPriceZoneBaseline) []string
}

type FallbackPriceZoneBaselineRequiredStoreIDRule struct {
	Message string
}

var _ FallbackPriceZoneBaselineRule = (*FallbackPriceZoneBaselineRequiredStoreIDRule)(nil)

func (f *FallbackPriceZoneBaselineRequiredStoreIDRule) Check(item *FallbackPriceZoneBaseline) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPriceZoneBaselineRequiredCodeRule struct {
	Message string
}

var _ FallbackPriceZoneBaselineRule = (*FallbackPriceZoneBaselineRequiredCodeRule)(nil)

func (f *FallbackPriceZoneBaselineRequiredCodeRule) Check(item *FallbackPriceZoneBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackPriceZoneBaselineAllowedTitleRule struct {
	Allowed []string
}

var _ FallbackPriceZoneBaselineRule = (*FallbackPriceZoneBaselineAllowedTitleRule)(nil)

func (f *FallbackPriceZoneBaselineAllowedTitleRule) Check(item *FallbackPriceZoneBaseline) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

type FallbackPriceZoneBaselineCodeLengthRule struct {
	MaxLength int
}

var _ FallbackPriceZoneBaselineRule = (*FallbackPriceZoneBaselineCodeLengthRule)(nil)

func (f *FallbackPriceZoneBaselineCodeLengthRule) Check(item *FallbackPriceZoneBaseline) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackPriceZoneBaselineRevisionRangeRule struct {
	Min int
	Max int
}

var _ FallbackPriceZoneBaselineRule = (*FallbackPriceZoneBaselineRevisionRangeRule)(nil)

func (f *FallbackPriceZoneBaselineRevisionRangeRule) Check(item *FallbackPriceZoneBaseline) []string {
	value := item.Revision
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, f.Max))
	}
	return problems
}

type FallbackPriceZoneBaselineTitleLengthRule struct {
	MaxLength int
}

var _ FallbackPriceZoneBaselineRule = (*FallbackPriceZoneBaselineTitleLengthRule)(nil)

func (f *FallbackPriceZoneBaselineTitleLengthRule) Check(item *FallbackPriceZoneBaseline) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackPriceZoneBaselineValidator runs every rule of a fallback price zone baseline.
type FallbackPriceZoneBaselineValidator struct {
	Rules []FallbackPriceZoneBaselineRule
}

func (f *FallbackPriceZoneBaselineValidator) Validate(item *FallbackPriceZoneBaseline) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackPriceZoneBaselineValidator) RequireValid(item *FallbackPriceZoneBaseline) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackPriceZoneBaselineValidator) ValidateAll(items []*FallbackPriceZoneBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackPriceZoneBaselineValidator() *FallbackPriceZoneBaselineValidator {
	return &FallbackPriceZoneBaselineValidator{
		Rules: []FallbackPriceZoneBaselineRule{
			&FallbackPriceZoneBaselineRequiredStoreIDRule{
				Message: "fallback price zone baseline needs this field",
			},
			&FallbackPriceZoneBaselineRequiredCodeRule{Message: "fallback price zone baseline needs an entry"},
			&FallbackPriceZoneBaselineAllowedTitleRule{Allowed: []string{"strict", "adaptive", "weighted"}},
			&FallbackPriceZoneBaselineCodeLengthRule{MaxLength: 64},
			&FallbackPriceZoneBaselineRevisionRangeRule{Min: 120, Max: 3600},
			&FallbackPriceZoneBaselineTitleLengthRule{MaxLength: 16},
		},
	}
}

// FallbackPriceZoneBaselineStore keeps fallback price zone baselines by code.
type FallbackPriceZoneBaselineStore interface {
	Find(code string) (*FallbackPriceZoneBaseline, bool)
	Save(item *FallbackPriceZoneBaseline)
	Remove(code string) bool
	List() []*FallbackPriceZoneBaseline
}

// MemoryFallbackPriceZoneBaselineStore keeps records in memory, in the order they were first saved.
type MemoryFallbackPriceZoneBaselineStore struct {
	Items map[string]*FallbackPriceZoneBaseline
	Order []string
}

var _ FallbackPriceZoneBaselineStore = (*MemoryFallbackPriceZoneBaselineStore)(nil)

func (m *MemoryFallbackPriceZoneBaselineStore) Find(code string) (*FallbackPriceZoneBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackPriceZoneBaselineStore) Save(item *FallbackPriceZoneBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackPriceZoneBaselineStore) Remove(code string) bool {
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

func (m *MemoryFallbackPriceZoneBaselineStore) List() []*FallbackPriceZoneBaseline {
	out := []*FallbackPriceZoneBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackPriceZoneBaselineStore() FallbackPriceZoneBaselineStore {
	return &MemoryFallbackPriceZoneBaselineStore{
		Items: map[string]*FallbackPriceZoneBaseline{},
		Order: []string{},
	}
}

// CachedFallbackPriceZoneBaselineStore serves reads from a short-lived cache in front of another store.
type CachedFallbackPriceZoneBaselineStore struct {
	Inner  FallbackPriceZoneBaselineStore
	Cache  *cache.TTLCache[*FallbackPriceZoneBaseline]
	Hits   int
	Misses int
}

var _ FallbackPriceZoneBaselineStore = (*CachedFallbackPriceZoneBaselineStore)(nil)

func (c *CachedFallbackPriceZoneBaselineStore) Find(code string) (*FallbackPriceZoneBaseline, bool) {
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

func (c *CachedFallbackPriceZoneBaselineStore) Save(item *FallbackPriceZoneBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackPriceZoneBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackPriceZoneBaselineStore) List() []*FallbackPriceZoneBaseline {
	return c.Inner.List()
}

func NewCachedFallbackPriceZoneBaselineStore(inner FallbackPriceZoneBaselineStore, ttl int, clockValue clock.Clock) FallbackPriceZoneBaselineStore {
	return &CachedFallbackPriceZoneBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackPriceZoneBaseline](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackPriceZoneBaselineQuery selects fallback price zone baselines. Empty fields match all.
type FallbackPriceZoneBaselineQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (f *FallbackPriceZoneBaselineQuery) Matches(item *FallbackPriceZoneBaseline) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Rate < f.MinRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackPriceZoneBaselineQuery) Apply(items []*FallbackPriceZoneBaseline) []*FallbackPriceZoneBaseline {
	matched := collections.Filter(items, func(candidate *FallbackPriceZoneBaseline) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackPriceZoneBaselines(store FallbackPriceZoneBaselineStore, query *FallbackPriceZoneBaselineQuery) []*FallbackPriceZoneBaseline {
	return query.Apply(store.List())
}

// FallbackPriceZoneBaselineDesk moves fallback price zone baselines through their life cycle and keeps a
// journal of what it did.
type FallbackPriceZoneBaselineDesk struct {
	Store     FallbackPriceZoneBaselineStore
	Validator *FallbackPriceZoneBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FallbackPriceZoneBaselineDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackPriceZoneBaselineDesk) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback price zone baseline %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackPriceZoneBaselineStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FallbackPriceZoneBaselineDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback price zone baseline %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackPriceZoneBaselineStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FallbackPriceZoneBaselineDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewFallbackPriceZoneBaselineDesk(store FallbackPriceZoneBaselineStore, clockValue clock.Clock) *FallbackPriceZoneBaselineDesk {
	return &FallbackPriceZoneBaselineDesk{
		Store:     store,
		Validator: DefaultFallbackPriceZoneBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeFallbackPriceZoneBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FallbackPriceZoneBaselineBudgetFit counts how many amounts fit in a budget of 65102.0, in order.
func FallbackPriceZoneBaselineBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 65102.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeFallbackPriceZoneBaseline runs the default retry policy against a probe that succeeds late.
func ProbeFallbackPriceZoneBaseline() int {
	policy := retry.DefaultPolicy("fallback-price-zone-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FallbackPriceZoneBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
