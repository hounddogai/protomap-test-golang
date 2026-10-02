package audit

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingThresholdStatus where a listing threshold is in its life cycle.
type ListingThresholdStatus string

const (
	ListingThresholdStatusProposed  ListingThresholdStatus = "proposed"
	ListingThresholdStatusApproved  ListingThresholdStatus = "approved"
	ListingThresholdStatusRejected  ListingThresholdStatus = "rejected"
	ListingThresholdStatusWithdrawn ListingThresholdStatus = "withdrawn"
)

// ListingThreshold is one listing threshold, with what the planners need to act on it.
type ListingThreshold struct {
	Code      string
	Title     string
	Source    string
	Currency  string
	VendorID  string
	Revision  int
	Approved  bool
	Locale    string
	Retries   int
	Attempts  int
	BatchSize int
	Status    ListingThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingThreshold) IsTerminal() bool {
	switch l.Status {
	case ListingThresholdStatusWithdrawn:
		return true
	}
	return false
}

func (l *ListingThreshold) CanMoveTo(next ListingThresholdStatus) bool {
	switch l.Status {
	case ListingThresholdStatusProposed:
		return next == ListingThresholdStatusApproved || next == ListingThresholdStatusWithdrawn
	case ListingThresholdStatusApproved:
		switch next {
		case ListingThresholdStatusRejected:
			return true
		}
		return false
	case ListingThresholdStatusRejected:
		switch next {
		case ListingThresholdStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *ListingThreshold) MoveTo(next ListingThresholdStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing threshold %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *ListingThreshold) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *ListingThreshold) NetTotal() float64 {
	return math.Round((float64(l.Revision)+float64(l.BatchSize))*100) / 100
}

func (l *ListingThreshold) Copy() *ListingThreshold {
	return &ListingThreshold{
		Code:      l.Code,
		Title:     l.Title,
		Source:    l.Source,
		Currency:  l.Currency,
		VendorID:  l.VendorID,
		Revision:  l.Revision,
		Approved:  l.Approved,
		Locale:    l.Locale,
		Retries:   l.Retries,
		Attempts:  l.Attempts,
		BatchSize: l.BatchSize,
		Status:    l.Status,
	}
}

func (l *ListingThreshold) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewListingThreshold starts a listing threshold in status proposed.
func NewListingThreshold(code string, title string) *ListingThreshold {
	return &ListingThreshold{
		Code:      code,
		Title:     title,
		Source:    "",
		Currency:  "",
		VendorID:  "",
		Revision:  0,
		Approved:  false,
		Locale:    "",
		Retries:   0,
		Attempts:  0,
		BatchSize: 0,
		Status:    ListingThresholdStatusProposed,
	}
}

// ListingThresholdRule is a rule a listing threshold must pass. Check returns its problems, or none.
type ListingThresholdRule interface {
	Check(item *ListingThreshold) []string
}

type ListingThresholdRequiredCurrencyRule struct {
	Message string
}

var _ ListingThresholdRule = (*ListingThresholdRequiredCurrencyRule)(nil)

func (l *ListingThresholdRequiredCurrencyRule) Check(item *ListingThreshold) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingThresholdCodePrefixRule struct {
	Prefix string
}

var _ ListingThresholdRule = (*ListingThresholdCodePrefixRule)(nil)

func (l *ListingThresholdCodePrefixRule) Check(item *ListingThreshold) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingThresholdRequiredCodeRule struct {
	Message string
}

var _ ListingThresholdRule = (*ListingThresholdRequiredCodeRule)(nil)

func (l *ListingThresholdRequiredCodeRule) Check(item *ListingThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingThresholdTitleLengthRule struct {
	MaxLength int
}

var _ ListingThresholdRule = (*ListingThresholdTitleLengthRule)(nil)

func (l *ListingThresholdTitleLengthRule) Check(item *ListingThreshold) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingThresholdRequiredTitleRule struct {
	Message string
}

var _ ListingThresholdRule = (*ListingThresholdRequiredTitleRule)(nil)

func (l *ListingThresholdRequiredTitleRule) Check(item *ListingThreshold) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingThresholdRevisionRangeRule struct {
	Min int
	Max int
}

var _ ListingThresholdRule = (*ListingThresholdRevisionRangeRule)(nil)

func (l *ListingThresholdRevisionRangeRule) Check(item *ListingThreshold) []string {
	value := item.Revision
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// ListingThresholdValidator runs every rule of a listing threshold.
type ListingThresholdValidator struct {
	Rules []ListingThresholdRule
}

func (l *ListingThresholdValidator) Validate(item *ListingThreshold) []string {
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

func (l *ListingThresholdValidator) RequireValid(item *ListingThreshold) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingThresholdValidator) ValidateAll(items []*ListingThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingThresholdValidator() *ListingThresholdValidator {
	return &ListingThresholdValidator{
		Rules: []ListingThresholdRule{
			&ListingThresholdRequiredCurrencyRule{Message: "listing threshold needs an entry"},
			&ListingThresholdCodePrefixRule{Prefix: "REF"},
			&ListingThresholdRequiredCodeRule{Message: "listing threshold needs an entry"},
			&ListingThresholdTitleLengthRule{MaxLength: 16},
			&ListingThresholdRequiredTitleRule{Message: "listing threshold needs an entry"},
			&ListingThresholdRevisionRangeRule{Min: 80, Max: 3600},
		},
	}
}

// ListingThresholdStore keeps listing thresholds by code.
type ListingThresholdStore interface {
	Find(code string) (*ListingThreshold, bool)
	Save(item *ListingThreshold)
	Remove(code string) bool
	List() []*ListingThreshold
}

// MemoryListingThresholdStore keeps records in memory, in the order they were first saved.
type MemoryListingThresholdStore struct {
	Items map[string]*ListingThreshold
	Order []string
}

var _ ListingThresholdStore = (*MemoryListingThresholdStore)(nil)

func (m *MemoryListingThresholdStore) Find(code string) (*ListingThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingThresholdStore) Save(item *ListingThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingThresholdStore) Remove(code string) bool {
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

func (m *MemoryListingThresholdStore) List() []*ListingThreshold {
	out := []*ListingThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingThresholdStore() ListingThresholdStore {
	return &MemoryListingThresholdStore{Items: map[string]*ListingThreshold{}, Order: []string{}}
}

// CachedListingThresholdStore serves reads from a short-lived cache in front of another store.
type CachedListingThresholdStore struct {
	Inner  ListingThresholdStore
	Cache  *cache.TTLCache[*ListingThreshold]
	Hits   int
	Misses int
}

var _ ListingThresholdStore = (*CachedListingThresholdStore)(nil)

func (c *CachedListingThresholdStore) Find(code string) (*ListingThreshold, bool) {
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

func (c *CachedListingThresholdStore) Save(item *ListingThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingThresholdStore) List() []*ListingThreshold {
	return c.Inner.List()
}

func NewCachedListingThresholdStore(inner ListingThresholdStore, ttl int, clockValue clock.Clock) ListingThresholdStore {
	return &CachedListingThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingThreshold](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingThresholdQuery selects listing thresholds. Empty fields match all.
type ListingThresholdQuery struct {
	Source     string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (l *ListingThresholdQuery) Matches(item *ListingThreshold) bool {
	if l.Source != "" && text.Normalize(item.Source) != text.Normalize(l.Source) {
		return false
	}
	if item.Retries < l.MinRetries {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingThresholdQuery) Apply(items []*ListingThreshold) []*ListingThreshold {
	matched := collections.Filter(items, func(candidate *ListingThreshold) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingThresholds(store ListingThresholdStore, query *ListingThresholdQuery) []*ListingThreshold {
	return query.Apply(store.List())
}

// ListingThresholdStep is one step of the listing threshold calculation.
type ListingThresholdStep interface {
	Describe() string
	Adjust(item *ListingThreshold, value float64) float64
}

type MinimumListingThresholdAdjuster struct {
	Minimum float64
}

var _ ListingThresholdStep = (*MinimumListingThresholdAdjuster)(nil)

func (m *MinimumListingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingThresholdAdjuster) Adjust(item *ListingThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredListingThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingThresholdStep = (*TieredListingThresholdAdjuster)(nil)

func (tlta *TieredListingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlta.Bounds))
}

func (tlta *TieredListingThresholdAdjuster) Adjust(item *ListingThreshold, value float64) float64 {
	for index := range len(tlta.Bounds) {
		if value <= tlta.Bounds[index] && index < len(tlta.Rates) {
			return value * tlta.Rates[index]
		}
	}
	return value
}

type PercentListingThresholdAdjuster struct {
	Percent float64
}

var _ ListingThresholdStep = (*PercentListingThresholdAdjuster)(nil)

func (p *PercentListingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingThresholdAdjuster) Adjust(item *ListingThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ListingThresholdEngine runs the listing threshold steps in order and keeps a trace of each.
type ListingThresholdEngine struct {
	Steps   []ListingThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingThresholdEngine) Evaluate(item *ListingThreshold) float64 {
	current := item.NetTotal()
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

func (l *ListingThresholdEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingThresholdEngine) EvaluateAll(items []*ListingThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultListingThresholdEngine() *ListingThresholdEngine {
	return &ListingThresholdEngine{
		Steps: []ListingThresholdStep{
			&MinimumListingThresholdAdjuster{Minimum: 24.8},
			&TieredListingThresholdAdjuster{
				Bounds: []float64{5445.0, 6910.0, 9270.0},
				Rates:  []float64{0.98, 1.0, 0.99},
			},
			&PercentListingThresholdAdjuster{Percent: -16.1},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 27715.9,
	}
}

// ListingThresholdDesk moves listing thresholds through their life cycle and keeps a journal of what it did.
type ListingThresholdDesk struct {
	Store     ListingThresholdStore
	Validator *ListingThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingThresholdEngine
}

func (l *ListingThresholdDesk) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingThresholdDesk) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing threshold %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingThresholdStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *ListingThresholdDesk) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing threshold %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingThresholdStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *ListingThresholdDesk) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing threshold %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingThresholdDesk) Sweep(cutoff int) int {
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

func NewListingThresholdDesk(store ListingThresholdStore, clockValue clock.Clock) *ListingThresholdDesk {
	return &ListingThresholdDesk{
		Store:     store,
		Validator: DefaultListingThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingThresholdEngine(),
	}
}

func ListingThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func MergeListingThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
