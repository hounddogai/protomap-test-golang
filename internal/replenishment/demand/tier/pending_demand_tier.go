package tier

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

// PendingDemandTierStatus where a pending demand tier is in its life cycle.
type PendingDemandTierStatus string

const (
	PendingDemandTierStatusPlanned    PendingDemandTierStatus = "planned"
	PendingDemandTierStatusScheduled  PendingDemandTierStatus = "scheduled"
	PendingDemandTierStatusInProgress PendingDemandTierStatus = "in_progress"
	PendingDemandTierStatusCompleted  PendingDemandTierStatus = "completed"
	PendingDemandTierStatusCancelled  PendingDemandTierStatus = "cancelled"
)

// PendingDemandTier is one pending demand tier, with what the planners need to act on it.
type PendingDemandTier struct {
	Code       string
	Title      string
	WindowDays int
	Pinned     bool
	Channel    string
	Locale     string
	Retries    int
	StoreID    string
	GraceDays  int
	Margin     float64
	ShelfCode  string
	Status     PendingDemandTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingDemandTier) IsTerminal() bool {
	switch p.Status {
	case PendingDemandTierStatusCancelled:
		return true
	}
	return false
}

func (p *PendingDemandTier) CanMoveTo(next PendingDemandTierStatus) bool {
	switch p.Status {
	case PendingDemandTierStatusPlanned:
		switch next {
		case PendingDemandTierStatusCompleted:
			return true
		}
		return false
	case PendingDemandTierStatusScheduled:
		return next == PendingDemandTierStatusCompleted
	case PendingDemandTierStatusInProgress:
		return next == PendingDemandTierStatusCompleted || next == PendingDemandTierStatusCancelled
	case PendingDemandTierStatusCompleted:
		switch next {
		case PendingDemandTierStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PendingDemandTier) MoveTo(next PendingDemandTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending demand tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingDemandTier) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PendingDemandTier) WeightedLoad() float64 {
	return math.Round((float64(p.GraceDays)+p.Margin)*100) / 100
}

func (p *PendingDemandTier) Copy() *PendingDemandTier {
	return &PendingDemandTier{
		Code:       p.Code,
		Title:      p.Title,
		WindowDays: p.WindowDays,
		Pinned:     p.Pinned,
		Channel:    p.Channel,
		Locale:     p.Locale,
		Retries:    p.Retries,
		StoreID:    p.StoreID,
		GraceDays:  p.GraceDays,
		Margin:     p.Margin,
		ShelfCode:  p.ShelfCode,
		Status:     p.Status,
	}
}

func (p *PendingDemandTier) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPendingDemandTier starts a pending demand tier in status planned.
func NewPendingDemandTier(code string, title string) *PendingDemandTier {
	return &PendingDemandTier{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		Pinned:     false,
		Channel:    "",
		Locale:     "",
		Retries:    0,
		StoreID:    "",
		GraceDays:  0,
		Margin:     0.0,
		ShelfCode:  "",
		Status:     PendingDemandTierStatusPlanned,
	}
}

// PendingDemandTierRule is a rule a pending demand tier must pass. Check returns its problems, or none.
type PendingDemandTierRule interface {
	Check(item *PendingDemandTier) []string
}

type PendingDemandTierLocaleLengthRule struct {
	MaxLength int
}

var _ PendingDemandTierRule = (*PendingDemandTierLocaleLengthRule)(nil)

func (p *PendingDemandTierLocaleLengthRule) Check(item *PendingDemandTier) []string {
	size := len(item.Locale)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingDemandTierChannelLengthRule struct {
	MaxLength int
}

var _ PendingDemandTierRule = (*PendingDemandTierChannelLengthRule)(nil)

func (p *PendingDemandTierChannelLengthRule) Check(item *PendingDemandTier) []string {
	size := len(item.Channel)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingDemandTierWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ PendingDemandTierRule = (*PendingDemandTierWindowDaysRangeRule)(nil)

func (p *PendingDemandTierWindowDaysRangeRule) Check(item *PendingDemandTier) []string {
	value := item.WindowDays
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, p.Max))
	}
	return problems
}

type PendingDemandTierRetriesRangeRule struct {
	Min int
	Max int
}

var _ PendingDemandTierRule = (*PendingDemandTierRetriesRangeRule)(nil)

func (p *PendingDemandTierRetriesRangeRule) Check(item *PendingDemandTier) []string {
	value := item.Retries
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingDemandTierGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ PendingDemandTierRule = (*PendingDemandTierGraceDaysRangeRule)(nil)

func (p *PendingDemandTierGraceDaysRangeRule) Check(item *PendingDemandTier) []string {
	value := item.GraceDays
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, p.Max))
	}
	return problems
}

// PendingDemandTierValidator runs every rule of a pending demand tier.
type PendingDemandTierValidator struct {
	Rules []PendingDemandTierRule
}

func (p *PendingDemandTierValidator) Validate(item *PendingDemandTier) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PendingDemandTierValidator) RequireValid(item *PendingDemandTier) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingDemandTierValidator) ValidateAll(items []*PendingDemandTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingDemandTierValidator() *PendingDemandTierValidator {
	return &PendingDemandTierValidator{
		Rules: []PendingDemandTierRule{
			&PendingDemandTierLocaleLengthRule{MaxLength: 255},
			&PendingDemandTierChannelLengthRule{MaxLength: 1000},
			&PendingDemandTierWindowDaysRangeRule{Min: 32, Max: 3600},
			&PendingDemandTierRetriesRangeRule{Min: 16, Max: 86400},
			&PendingDemandTierGraceDaysRangeRule{Min: 64, Max: 255},
		},
	}
}

// PendingDemandTierStore keeps pending demand tiers by code.
type PendingDemandTierStore interface {
	Find(code string) (*PendingDemandTier, bool)
	Save(item *PendingDemandTier)
	Remove(code string) bool
	List() []*PendingDemandTier
}

// MemoryPendingDemandTierStore keeps records in memory, in the order they were first saved.
type MemoryPendingDemandTierStore struct {
	Items map[string]*PendingDemandTier
	Order []string
}

var _ PendingDemandTierStore = (*MemoryPendingDemandTierStore)(nil)

func (m *MemoryPendingDemandTierStore) Find(code string) (*PendingDemandTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingDemandTierStore) Save(item *PendingDemandTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingDemandTierStore) Remove(code string) bool {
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

func (m *MemoryPendingDemandTierStore) List() []*PendingDemandTier {
	out := []*PendingDemandTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingDemandTierStore() PendingDemandTierStore {
	return &MemoryPendingDemandTierStore{Items: map[string]*PendingDemandTier{}, Order: []string{}}
}

// CachedPendingDemandTierStore serves reads from a short-lived cache in front of another store.
type CachedPendingDemandTierStore struct {
	Inner  PendingDemandTierStore
	Cache  *cache.TTLCache[*PendingDemandTier]
	Hits   int
	Misses int
}

var _ PendingDemandTierStore = (*CachedPendingDemandTierStore)(nil)

func (c *CachedPendingDemandTierStore) Find(code string) (*PendingDemandTier, bool) {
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

func (c *CachedPendingDemandTierStore) Save(item *PendingDemandTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingDemandTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingDemandTierStore) List() []*PendingDemandTier {
	return c.Inner.List()
}

func NewCachedPendingDemandTierStore(inner PendingDemandTierStore, ttl int, clockValue clock.Clock) PendingDemandTierStore {
	return &CachedPendingDemandTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingDemandTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingDemandTierQuery selects pending demand tiers. Empty fields match all.
type PendingDemandTierQuery struct {
	Channel    string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (p *PendingDemandTierQuery) Matches(item *PendingDemandTier) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.Retries < p.MinRetries {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingDemandTierQuery) Apply(items []*PendingDemandTier) []*PendingDemandTier {
	matched := collections.Filter(items, func(candidate *PendingDemandTier) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingDemandTiers(store PendingDemandTierStore, query *PendingDemandTierQuery) []*PendingDemandTier {
	return query.Apply(store.List())
}

// PendingDemandTierDesk moves pending demand tiers through their life cycle and keeps a journal of what it
// did.
type PendingDemandTierDesk struct {
	Store     PendingDemandTierStore
	Validator *PendingDemandTierValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PendingDemandTierDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingDemandTierDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending demand tier %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingDemandTierStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PendingDemandTierDesk) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending demand tier %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingDemandTierStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PendingDemandTierDesk) Scan(cutoff int) int {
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

func NewPendingDemandTierDesk(store PendingDemandTierStore, clockValue clock.Clock) *PendingDemandTierDesk {
	return &PendingDemandTierDesk{
		Store:     store,
		Validator: DefaultPendingDemandTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PendingDemandTierBudgetFit counts how many amounts fit in a budget of 10359.0, in order.
func PendingDemandTierBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 10359.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingDemandTierBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
