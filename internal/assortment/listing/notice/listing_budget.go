package notice

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingBudgetStatus where a listing budget is in its life cycle.
type ListingBudgetStatus string

const (
	ListingBudgetStatusNew     ListingBudgetStatus = "new"
	ListingBudgetStatusQueued  ListingBudgetStatus = "queued"
	ListingBudgetStatusRunning ListingBudgetStatus = "running"
	ListingBudgetStatusDone    ListingBudgetStatus = "done"
	ListingBudgetStatusFailed  ListingBudgetStatus = "failed"
)

// ListingBudget is a listing budget as the listing team keeps it.
type ListingBudget struct {
	Code     string
	Name     string
	Discount float64
	Revision int
	StartsAt int
	Status   ListingBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingBudget) IsTerminal() bool {
	switch l.Status {
	case ListingBudgetStatusFailed:
		return true
	}
	return false
}

func (l *ListingBudget) CanMoveTo(next ListingBudgetStatus) bool {
	switch l.Status {
	case ListingBudgetStatusNew:
		return next == ListingBudgetStatusFailed
	case ListingBudgetStatusQueued:
		return next == ListingBudgetStatusDone || next == ListingBudgetStatusFailed
	case ListingBudgetStatusRunning:
		return next == ListingBudgetStatusFailed
	case ListingBudgetStatusDone:
		switch next {
		case ListingBudgetStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *ListingBudget) MoveTo(next ListingBudgetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing budget %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.StartsAt = int(time.Now().Unix())
	l.Revision += 1
	return nil
}

func (l *ListingBudget) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *ListingBudget) EffectiveVolume() float64 {
	return math.Round(float64(l.StartsAt)*l.Discount*100) / 100
}

func (l *ListingBudget) Copy() *ListingBudget {
	return &ListingBudget{
		Code:     l.Code,
		Name:     l.Name,
		Discount: l.Discount,
		Revision: l.Revision,
		StartsAt: l.StartsAt,
		Status:   l.Status,
	}
}

func (l *ListingBudget) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingBudget starts a listing budget in status new.
func NewListingBudget(code string, name string) *ListingBudget {
	return &ListingBudget{
		Code:     code,
		Name:     name,
		Discount: 0.0,
		Revision: 0,
		StartsAt: 0,
		Status:   ListingBudgetStatusNew,
	}
}

// ListingBudgetRule is a rule a listing budget must pass. Check returns its problems, or none.
type ListingBudgetRule interface {
	Check(item *ListingBudget) []string
}

type ListingBudgetDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ ListingBudgetRule = (*ListingBudgetDiscountRangeRule)(nil)

func (l *ListingBudgetDiscountRangeRule) Check(item *ListingBudget) []string {
	value := item.Discount
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingBudgetNameLengthRule struct {
	MaxLength int
}

var _ ListingBudgetRule = (*ListingBudgetNameLengthRule)(nil)

func (l *ListingBudgetNameLengthRule) Check(item *ListingBudget) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingBudgetRequiredCodeRule struct {
	Message string
}

var _ ListingBudgetRule = (*ListingBudgetRequiredCodeRule)(nil)

func (l *ListingBudgetRequiredCodeRule) Check(item *ListingBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingBudgetAllowedCodeRule struct {
	Allowed []string
}

var _ ListingBudgetRule = (*ListingBudgetAllowedCodeRule)(nil)

func (l *ListingBudgetAllowedCodeRule) Check(item *ListingBudget) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type ListingBudgetCodePrefixRule struct {
	Prefix string
}

var _ ListingBudgetRule = (*ListingBudgetCodePrefixRule)(nil)

func (l *ListingBudgetCodePrefixRule) Check(item *ListingBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// ListingBudgetValidator runs every rule of a listing budget.
type ListingBudgetValidator struct {
	Rules []ListingBudgetRule
}

func (l *ListingBudgetValidator) Validate(item *ListingBudget) []string {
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

func (l *ListingBudgetValidator) RequireValid(item *ListingBudget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingBudgetValidator) ValidateAll(items []*ListingBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingBudgetValidator() *ListingBudgetValidator {
	return &ListingBudgetValidator{
		Rules: []ListingBudgetRule{
			&ListingBudgetDiscountRangeRule{Min: 4.7, Max: 3498.2},
			&ListingBudgetNameLengthRule{MaxLength: 1000},
			&ListingBudgetRequiredCodeRule{Message: "listing budget needs a value"},
			&ListingBudgetAllowedCodeRule{Allowed: []string{"regional"}},
			&ListingBudgetCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// ListingBudgetStore keeps listing budgets by code.
type ListingBudgetStore interface {
	Find(code string) (*ListingBudget, bool)
	Save(item *ListingBudget)
	Remove(code string) bool
	List() []*ListingBudget
}

// MemoryListingBudgetStore keeps records in memory, in the order they were first saved.
type MemoryListingBudgetStore struct {
	Items map[string]*ListingBudget
	Order []string
}

var _ ListingBudgetStore = (*MemoryListingBudgetStore)(nil)

func (m *MemoryListingBudgetStore) Find(code string) (*ListingBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingBudgetStore) Save(item *ListingBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingBudgetStore) Remove(code string) bool {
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

func (m *MemoryListingBudgetStore) List() []*ListingBudget {
	out := []*ListingBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingBudgetStore() ListingBudgetStore {
	return &MemoryListingBudgetStore{Items: map[string]*ListingBudget{}, Order: []string{}}
}

// CachedListingBudgetStore serves reads from a short-lived cache in front of another store.
type CachedListingBudgetStore struct {
	Inner  ListingBudgetStore
	Cache  *cache.TTLCache[*ListingBudget]
	Hits   int
	Misses int
}

var _ ListingBudgetStore = (*CachedListingBudgetStore)(nil)

func (c *CachedListingBudgetStore) Find(code string) (*ListingBudget, bool) {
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

func (c *CachedListingBudgetStore) Save(item *ListingBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingBudgetStore) List() []*ListingBudget {
	return c.Inner.List()
}

func NewCachedListingBudgetStore(inner ListingBudgetStore, ttl int, clockValue clock.Clock) ListingBudgetStore {
	return &CachedListingBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingBudget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingBudgetQuery selects listing budgets. Empty fields match all.
type ListingBudgetQuery struct {
	Name        string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (l *ListingBudgetQuery) Matches(item *ListingBudget) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.Discount < l.MinDiscount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingBudgetQuery) Apply(items []*ListingBudget) []*ListingBudget {
	matched := collections.Filter(items, func(candidate *ListingBudget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingBudgets(store ListingBudgetStore, query *ListingBudgetQuery) []*ListingBudget {
	return query.Apply(store.List())
}

// ListingBudgetModifier is one step of the listing budget calculation.
type ListingBudgetModifier interface {
	Describe() string
	Adjust(item *ListingBudget, value float64) float64
}

type MinimumListingBudgetAdjuster struct {
	Minimum float64
}

var _ ListingBudgetModifier = (*MinimumListingBudgetAdjuster)(nil)

func (m *MinimumListingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumListingBudgetAdjuster) Adjust(item *ListingBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentListingBudgetAdjuster struct {
	Percent float64
}

var _ ListingBudgetModifier = (*PercentListingBudgetAdjuster)(nil)

func (p *PercentListingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentListingBudgetAdjuster) Adjust(item *ListingBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapListingBudgetAdjuster struct {
	Cap float64
}

var _ ListingBudgetModifier = (*CapListingBudgetAdjuster)(nil)

func (c *CapListingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapListingBudgetAdjuster) Adjust(item *ListingBudget, value float64) float64 {
	return min(value, c.Cap)
}

type TieredListingBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ListingBudgetModifier = (*TieredListingBudgetAdjuster)(nil)

func (tlba *TieredListingBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlba.Bounds))
}

func (tlba *TieredListingBudgetAdjuster) Adjust(item *ListingBudget, value float64) float64 {
	for index := range len(tlba.Bounds) {
		if value <= tlba.Bounds[index] && index < len(tlba.Rates) {
			return value * tlba.Rates[index]
		}
	}
	return value
}

// ListingBudgetEngine runs the listing budget steps in order and keeps a trace of each.
type ListingBudgetEngine struct {
	Steps   []ListingBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *ListingBudgetEngine) Compute(item *ListingBudget) float64 {
	current := item.EffectiveVolume()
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

func (l *ListingBudgetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *ListingBudgetEngine) EvaluateAll(items []*ListingBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultListingBudgetEngine() *ListingBudgetEngine {
	return &ListingBudgetEngine{
		Steps: []ListingBudgetModifier{
			&MinimumListingBudgetAdjuster{Minimum: 43.8},
			&PercentListingBudgetAdjuster{Percent: 2.9},
			&CapListingBudgetAdjuster{Cap: 34248.0},
			&TieredListingBudgetAdjuster{Bounds: []float64{3942.0, 7629.0}, Rates: []float64{1.0, 1.11}},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 56428.2,
	}
}

// ListingBudgetManager moves listing budgets through their life cycle and keeps a journal of what it did.
type ListingBudgetManager struct {
	Store     ListingBudgetStore
	Validator *ListingBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ListingBudgetEngine
}

func (l *ListingBudgetManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingBudgetManager) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing budget %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingBudgetStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *ListingBudgetManager) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing budget %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingBudgetStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *ListingBudgetManager) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("listing budget %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *ListingBudgetManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewListingBudgetManager(store ListingBudgetStore, clockValue clock.Clock) *ListingBudgetManager {
	return &ListingBudgetManager{
		Store:     store,
		Validator: DefaultListingBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultListingBudgetEngine(),
	}
}

// ProbeListingBudget runs the default retry policy against a probe that succeeds late.
func ProbeListingBudget() int {
	policy := retry.DefaultPolicy("listing-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ListingBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ListingBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ListingBudgetBudgetFit counts how many amounts fit in a budget of 2011.0, in order.
func ListingBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2011.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
