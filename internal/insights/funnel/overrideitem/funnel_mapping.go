package overrideitem

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FunnelMappingStatus where a funnel mapping is in its life cycle.
type FunnelMappingStatus string

const (
	FunnelMappingStatusRequested FunnelMappingStatus = "requested"
	FunnelMappingStatusGranted   FunnelMappingStatus = "granted"
	FunnelMappingStatusRevoked   FunnelMappingStatus = "revoked"
	FunnelMappingStatusExpired   FunnelMappingStatus = "expired"
)

// FunnelMapping is the record of a funnel mapping and its current status.
type FunnelMapping struct {
	Code            string
	Label           string
	WindowDays      int
	Capacity        int
	ExpiresAt       int
	Active          bool
	DurationMinutes int
	Attempts        int
	ExternalRef     string
	Status          FunnelMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelMapping) IsTerminal() bool {
	switch f.Status {
	case FunnelMappingStatusExpired:
		return true
	}
	return false
}

func (f *FunnelMapping) CanMoveTo(next FunnelMappingStatus) bool {
	switch f.Status {
	case FunnelMappingStatusRequested:
		switch next {
		case FunnelMappingStatusRevoked, FunnelMappingStatusExpired:
			return true
		}
		return false
	case FunnelMappingStatusGranted:
		return next == FunnelMappingStatusRevoked
	case FunnelMappingStatusRevoked:
		return next == FunnelMappingStatusExpired
	}
	return false
}

func (f *FunnelMapping) MoveTo(next FunnelMappingStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel mapping %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FunnelMapping) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Label)
}

func (f *FunnelMapping) ProjectedValue() float64 {
	return math.Round(float64(f.Capacity)*float64(f.Attempts)*100) / 100
}

func (f *FunnelMapping) Copy() *FunnelMapping {
	return &FunnelMapping{
		Code:            f.Code,
		Label:           f.Label,
		WindowDays:      f.WindowDays,
		Capacity:        f.Capacity,
		ExpiresAt:       f.ExpiresAt,
		Active:          f.Active,
		DurationMinutes: f.DurationMinutes,
		Attempts:        f.Attempts,
		ExternalRef:     f.ExternalRef,
		Status:          f.Status,
	}
}

func (f *FunnelMapping) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFunnelMapping starts a funnel mapping in status requested.
func NewFunnelMapping(code string, label string) *FunnelMapping {
	return &FunnelMapping{
		Code:            code,
		Label:           label,
		WindowDays:      0,
		Capacity:        0,
		ExpiresAt:       0,
		Active:          false,
		DurationMinutes: 0,
		Attempts:        0,
		ExternalRef:     "",
		Status:          FunnelMappingStatusRequested,
	}
}

// FunnelMappingRule is a rule a funnel mapping must pass. Check returns its problems, or none.
type FunnelMappingRule interface {
	Check(item *FunnelMapping) []string
}

type FunnelMappingExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ FunnelMappingRule = (*FunnelMappingExpiresAtRangeRule)(nil)

func (f *FunnelMappingExpiresAtRangeRule) Check(item *FunnelMapping) []string {
	value := item.ExpiresAt
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelMappingRequiredCodeRule struct {
	Message string
}

var _ FunnelMappingRule = (*FunnelMappingRequiredCodeRule)(nil)

func (f *FunnelMappingRequiredCodeRule) Check(item *FunnelMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FunnelMappingExternalRefLengthRule struct {
	MaxLength int
}

var _ FunnelMappingRule = (*FunnelMappingExternalRefLengthRule)(nil)

func (f *FunnelMappingExternalRefLengthRule) Check(item *FunnelMapping) []string {
	size := len(item.ExternalRef)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelMappingCapacityRangeRule struct {
	Min int
	Max int
}

var _ FunnelMappingRule = (*FunnelMappingCapacityRangeRule)(nil)

func (f *FunnelMappingCapacityRangeRule) Check(item *FunnelMapping) []string {
	value := item.Capacity
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, f.Max))
	}
	return problems
}

type FunnelMappingLabelLengthRule struct {
	MaxLength int
}

var _ FunnelMappingRule = (*FunnelMappingLabelLengthRule)(nil)

func (f *FunnelMappingLabelLengthRule) Check(item *FunnelMapping) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelMappingRequiredLabelRule struct {
	Message string
}

var _ FunnelMappingRule = (*FunnelMappingRequiredLabelRule)(nil)

func (f *FunnelMappingRequiredLabelRule) Check(item *FunnelMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FunnelMappingValidator runs every rule of a funnel mapping.
type FunnelMappingValidator struct {
	Rules []FunnelMappingRule
}

func (f *FunnelMappingValidator) Validate(item *FunnelMapping) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelMappingValidator) RequireValid(item *FunnelMapping) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelMappingValidator) ValidateAll(items []*FunnelMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelMappingValidator() *FunnelMappingValidator {
	return &FunnelMappingValidator{
		Rules: []FunnelMappingRule{
			&FunnelMappingExpiresAtRangeRule{Min: 32, Max: 64},
			&FunnelMappingRequiredCodeRule{Message: "funnel mapping needs an entry"},
			&FunnelMappingExternalRefLengthRule{MaxLength: 3600},
			&FunnelMappingCapacityRangeRule{Min: 16, Max: 80},
			&FunnelMappingLabelLengthRule{MaxLength: 64},
			&FunnelMappingRequiredLabelRule{Message: "funnel mapping needs an entry"},
		},
	}
}

// FunnelMappingStore keeps funnel mappings by code.
type FunnelMappingStore interface {
	Find(code string) (*FunnelMapping, bool)
	Save(item *FunnelMapping)
	Remove(code string) bool
	List() []*FunnelMapping
}

// MemoryFunnelMappingStore keeps records in memory, in the order they were first saved.
type MemoryFunnelMappingStore struct {
	Items map[string]*FunnelMapping
	Order []string
}

var _ FunnelMappingStore = (*MemoryFunnelMappingStore)(nil)

func (m *MemoryFunnelMappingStore) Find(code string) (*FunnelMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelMappingStore) Save(item *FunnelMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelMappingStore) Remove(code string) bool {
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

func (m *MemoryFunnelMappingStore) List() []*FunnelMapping {
	out := []*FunnelMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelMappingStore() FunnelMappingStore {
	return &MemoryFunnelMappingStore{Items: map[string]*FunnelMapping{}, Order: []string{}}
}

// CachedFunnelMappingStore serves reads from a short-lived cache in front of another store.
type CachedFunnelMappingStore struct {
	Inner  FunnelMappingStore
	Cache  *cache.TTLCache[*FunnelMapping]
	Hits   int
	Misses int
}

var _ FunnelMappingStore = (*CachedFunnelMappingStore)(nil)

func (c *CachedFunnelMappingStore) Find(code string) (*FunnelMapping, bool) {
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

func (c *CachedFunnelMappingStore) Save(item *FunnelMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelMappingStore) List() []*FunnelMapping {
	return c.Inner.List()
}

func NewCachedFunnelMappingStore(inner FunnelMappingStore, ttl int, clockValue clock.Clock) FunnelMappingStore {
	return &CachedFunnelMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelMapping](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelMappingQuery selects funnel mappings. Empty fields match all.
type FunnelMappingQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (f *FunnelMappingQuery) Matches(item *FunnelMapping) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Capacity < f.MinCapacity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelMappingQuery) Apply(items []*FunnelMapping) []*FunnelMapping {
	matched := collections.Filter(items, func(candidate *FunnelMapping) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelMappings(store FunnelMappingStore, query *FunnelMappingQuery) []*FunnelMapping {
	return query.Apply(store.List())
}

// FunnelMappingView how screens and exports show a funnel mapping.
type FunnelMappingView struct {
	Code            string
	LabelText       string
	WindowDays      string
	Capacity        string
	ExpiresAt       string
	Active          string
	DurationMinutes string
	Attempts        string
	ExternalRef     string
	StatusLabel     string
}

func ToFunnelMappingView(item *FunnelMapping) *FunnelMappingView {
	return &FunnelMappingView{
		Code:            item.Code,
		LabelText:       item.Label,
		WindowDays:      strconv.Itoa(item.WindowDays),
		Capacity:        strconv.Itoa(item.Capacity),
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		Active:          fmt.Sprintf("%v", item.Active),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Attempts:        strconv.Itoa(item.Attempts),
		ExternalRef:     text.Truncate(item.ExternalRef, 80),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFunnelMappingViews(items []*FunnelMapping) []*FunnelMappingView {
	views := []*FunnelMappingView{}
	for _, item := range items {
		views = append(views, ToFunnelMappingView(item))
	}
	return views
}

func SumFunnelMappingView(view *FunnelMappingView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedCapacity) + float64(parsedExpiresAt), nil
}

// FunnelMappingCoordinator moves funnel mappings through their life cycle and keeps a journal of what it did.
type FunnelMappingCoordinator struct {
	Store     FunnelMappingStore
	Validator *FunnelMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FunnelMappingCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FunnelMappingCoordinator) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel mapping %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FunnelMappingStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FunnelMappingCoordinator) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("funnel mapping %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FunnelMappingStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FunnelMappingCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewFunnelMappingCoordinator(store FunnelMappingStore, clockValue clock.Clock) *FunnelMappingCoordinator {
	return &FunnelMappingCoordinator{
		Store:     store,
		Validator: DefaultFunnelMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func FunnelMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func MergeFunnelMappingLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func FunnelMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ProbeFunnelMapping runs the default retry policy against a probe that succeeds late.
func ProbeFunnelMapping() int {
	policy := retry.DefaultPolicy("funnel-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
