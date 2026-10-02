package plan

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldTierStatus where a payout hold tier is in its life cycle.
type PayoutHoldTierStatus string

const (
	PayoutHoldTierStatusNew     PayoutHoldTierStatus = "new"
	PayoutHoldTierStatusQueued  PayoutHoldTierStatus = "queued"
	PayoutHoldTierStatusRunning PayoutHoldTierStatus = "running"
	PayoutHoldTierStatusDone    PayoutHoldTierStatus = "done"
	PayoutHoldTierStatusFailed  PayoutHoldTierStatus = "failed"
)

// PayoutHoldTier is one payout hold tier, with what the planners need to act on it.
type PayoutHoldTier struct {
	Code         string
	Name         string
	Pinned       bool
	Priority     int
	ReorderPoint int
	ShelfCode    string
	Active       bool
	Category     string
	LeadTimeDays int
	Locale       string
	Status       PayoutHoldTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldTier) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldTierStatusFailed:
		return true
	}
	return false
}

func (p *PayoutHoldTier) CanMoveTo(next PayoutHoldTierStatus) bool {
	switch p.Status {
	case PayoutHoldTierStatusNew:
		switch next {
		case PayoutHoldTierStatusRunning, PayoutHoldTierStatusDone:
			return true
		}
		return false
	case PayoutHoldTierStatusQueued:
		return next == PayoutHoldTierStatusDone || next == PayoutHoldTierStatusFailed
	case PayoutHoldTierStatusRunning:
		switch next {
		case PayoutHoldTierStatusDone:
			return true
		}
		return false
	case PayoutHoldTierStatusDone:
		switch next {
		case PayoutHoldTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PayoutHoldTier) MoveTo(next PayoutHoldTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldTier) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PayoutHoldTier) EffectiveExposure() float64 {
	return math.Round((float64(p.LeadTimeDays)+float64(p.ReorderPoint))*100) / 100
}

func (p *PayoutHoldTier) Copy() *PayoutHoldTier {
	return &PayoutHoldTier{
		Code:         p.Code,
		Name:         p.Name,
		Pinned:       p.Pinned,
		Priority:     p.Priority,
		ReorderPoint: p.ReorderPoint,
		ShelfCode:    p.ShelfCode,
		Active:       p.Active,
		Category:     p.Category,
		LeadTimeDays: p.LeadTimeDays,
		Locale:       p.Locale,
		Status:       p.Status,
	}
}

func (p *PayoutHoldTier) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPayoutHoldTier starts a payout hold tier in status new.
func NewPayoutHoldTier(code string, name string) *PayoutHoldTier {
	return &PayoutHoldTier{
		Code:         code,
		Name:         name,
		Pinned:       false,
		Priority:     0,
		ReorderPoint: 0,
		ShelfCode:    "",
		Active:       false,
		Category:     "",
		LeadTimeDays: 0,
		Locale:       "",
		Status:       PayoutHoldTierStatusNew,
	}
}

// PayoutHoldTierRule is a rule a payout hold tier must pass. Check returns its problems, or none.
type PayoutHoldTierRule interface {
	Check(item *PayoutHoldTier) []string
}

type PayoutHoldTierPriorityRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldTierRule = (*PayoutHoldTierPriorityRangeRule)(nil)

func (p *PayoutHoldTierPriorityRangeRule) Check(item *PayoutHoldTier) []string {
	value := item.Priority
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldTierCategoryLengthRule struct {
	MaxLength int
}

var _ PayoutHoldTierRule = (*PayoutHoldTierCategoryLengthRule)(nil)

func (p *PayoutHoldTierCategoryLengthRule) Check(item *PayoutHoldTier) []string {
	size := len(item.Category)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldTierReorderPointRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldTierRule = (*PayoutHoldTierReorderPointRangeRule)(nil)

func (p *PayoutHoldTierReorderPointRangeRule) Check(item *PayoutHoldTier) []string {
	value := item.ReorderPoint
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldTierAllowedLocaleRule struct {
	Allowed []string
}

var _ PayoutHoldTierRule = (*PayoutHoldTierAllowedLocaleRule)(nil)

func (p *PayoutHoldTierAllowedLocaleRule) Check(item *PayoutHoldTier) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is inconsistent", item.Locale)}
	}
	return []string{}
}

type PayoutHoldTierNameLengthRule struct {
	MaxLength int
}

var _ PayoutHoldTierRule = (*PayoutHoldTierNameLengthRule)(nil)

func (p *PayoutHoldTierNameLengthRule) Check(item *PayoutHoldTier) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldTierValidator runs every rule of a payout hold tier.
type PayoutHoldTierValidator struct {
	Rules []PayoutHoldTierRule
}

func (p *PayoutHoldTierValidator) Validate(item *PayoutHoldTier) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldTierValidator) RequireValid(item *PayoutHoldTier) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldTierValidator) ValidateAll(items []*PayoutHoldTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldTierValidator() *PayoutHoldTierValidator {
	return &PayoutHoldTierValidator{
		Rules: []PayoutHoldTierRule{
			&PayoutHoldTierPriorityRangeRule{Min: 16, Max: 32},
			&PayoutHoldTierCategoryLengthRule{MaxLength: 3600},
			&PayoutHoldTierReorderPointRangeRule{Min: 120, Max: 86400},
			&PayoutHoldTierAllowedLocaleRule{Allowed: []string{}},
			&PayoutHoldTierNameLengthRule{MaxLength: 32},
		},
	}
}

// PayoutHoldTierStore keeps payout hold tiers by code.
type PayoutHoldTierStore interface {
	Find(code string) (*PayoutHoldTier, bool)
	Save(item *PayoutHoldTier)
	Remove(code string) bool
	List() []*PayoutHoldTier
}

// MemoryPayoutHoldTierStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldTierStore struct {
	Items map[string]*PayoutHoldTier
	Order []string
}

var _ PayoutHoldTierStore = (*MemoryPayoutHoldTierStore)(nil)

func (m *MemoryPayoutHoldTierStore) Find(code string) (*PayoutHoldTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldTierStore) Save(item *PayoutHoldTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldTierStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldTierStore) List() []*PayoutHoldTier {
	out := []*PayoutHoldTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldTierStore() PayoutHoldTierStore {
	return &MemoryPayoutHoldTierStore{Items: map[string]*PayoutHoldTier{}, Order: []string{}}
}

// CachedPayoutHoldTierStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldTierStore struct {
	Inner  PayoutHoldTierStore
	Cache  *cache.TTLCache[*PayoutHoldTier]
	Hits   int
	Misses int
}

var _ PayoutHoldTierStore = (*CachedPayoutHoldTierStore)(nil)

func (c *CachedPayoutHoldTierStore) Find(code string) (*PayoutHoldTier, bool) {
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

func (c *CachedPayoutHoldTierStore) Save(item *PayoutHoldTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldTierStore) List() []*PayoutHoldTier {
	return c.Inner.List()
}

func NewCachedPayoutHoldTierStore(inner PayoutHoldTierStore, ttl int, clockValue clock.Clock) PayoutHoldTierStore {
	return &CachedPayoutHoldTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldTier](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldTierQuery selects payout hold tiers. Empty fields match all.
type PayoutHoldTierQuery struct {
	Category        string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (p *PayoutHoldTierQuery) Matches(item *PayoutHoldTier) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.LeadTimeDays < p.MinLeadTimeDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldTierQuery) Apply(items []*PayoutHoldTier) []*PayoutHoldTier {
	matched := collections.Filter(items, func(candidate *PayoutHoldTier) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldTiers(store PayoutHoldTierStore, query *PayoutHoldTierQuery) []*PayoutHoldTier {
	return query.Apply(store.List())
}

// PayoutHoldTierDesk moves payout hold tiers through their life cycle and keeps a journal of what it did.
type PayoutHoldTierDesk struct {
	Store     PayoutHoldTierStore
	Validator *PayoutHoldTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldTierDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldTierDesk) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold tier %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldTierStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PayoutHoldTierDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold tier %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldTierStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PayoutHoldTierDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPayoutHoldTierDesk(store PayoutHoldTierStore, clockValue clock.Clock) *PayoutHoldTierDesk {
	return &PayoutHoldTierDesk{
		Store:     store,
		Validator: DefaultPayoutHoldTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PayoutHoldTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func PayoutHoldTierBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// PayoutHoldTierBudgetFit counts how many amounts fit in a budget of 20422.0, in order.
func PayoutHoldTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20422.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
