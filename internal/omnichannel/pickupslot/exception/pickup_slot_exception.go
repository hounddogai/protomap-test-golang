// Package exception holds the pickup slot exception records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package exception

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

// PickupSlotExceptionStatus where a pickup slot exception is in its life cycle.
type PickupSlotExceptionStatus string

const (
	PickupSlotExceptionStatusProposed  PickupSlotExceptionStatus = "proposed"
	PickupSlotExceptionStatusApproved  PickupSlotExceptionStatus = "approved"
	PickupSlotExceptionStatusRejected  PickupSlotExceptionStatus = "rejected"
	PickupSlotExceptionStatusWithdrawn PickupSlotExceptionStatus = "withdrawn"
)

// PickupSlotException is one pickup slot exception, with what the planners need to act on it.
type PickupSlotException struct {
	Code       string
	Title      string
	Checksum   string
	Budget     float64
	Rate       float64
	Notes      string
	Channel    string
	Country    string
	Discount   float64
	MarginRate float64
	Aisle      string
	Status     PickupSlotExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotException) IsTerminal() bool {
	switch p.Status {
	case PickupSlotExceptionStatusWithdrawn:
		return true
	}
	return false
}

func (p *PickupSlotException) CanMoveTo(next PickupSlotExceptionStatus) bool {
	switch p.Status {
	case PickupSlotExceptionStatusProposed:
		switch next {
		case PickupSlotExceptionStatusRejected, PickupSlotExceptionStatusWithdrawn:
			return true
		}
		return false
	case PickupSlotExceptionStatusApproved:
		switch next {
		case PickupSlotExceptionStatusRejected:
			return true
		}
		return false
	case PickupSlotExceptionStatusRejected:
		switch next {
		case PickupSlotExceptionStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotException) MoveTo(next PickupSlotExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotException) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PickupSlotException) NetValue() float64 {
	return math.Round(p.Budget*p.MarginRate*100) / 100
}

func (p *PickupSlotException) Copy() *PickupSlotException {
	return &PickupSlotException{
		Code:       p.Code,
		Title:      p.Title,
		Checksum:   p.Checksum,
		Budget:     p.Budget,
		Rate:       p.Rate,
		Notes:      p.Notes,
		Channel:    p.Channel,
		Country:    p.Country,
		Discount:   p.Discount,
		MarginRate: p.MarginRate,
		Aisle:      p.Aisle,
		Status:     p.Status,
	}
}

func (p *PickupSlotException) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPickupSlotException starts a pickup slot exception in status proposed.
func NewPickupSlotException(code string, title string) *PickupSlotException {
	return &PickupSlotException{
		Code:       code,
		Title:      title,
		Checksum:   "",
		Budget:     0.0,
		Rate:       0.0,
		Notes:      "",
		Channel:    "",
		Country:    "",
		Discount:   0.0,
		MarginRate: 0.0,
		Aisle:      "",
		Status:     PickupSlotExceptionStatusProposed,
	}
}

// PickupSlotExceptionRule is a rule a pickup slot exception must pass. Check returns its problems, or none.
type PickupSlotExceptionRule interface {
	Check(item *PickupSlotException) []string
}

type PickupSlotExceptionRequiredTitleRule struct {
	Message string
}

var _ PickupSlotExceptionRule = (*PickupSlotExceptionRequiredTitleRule)(nil)

func (p *PickupSlotExceptionRequiredTitleRule) Check(item *PickupSlotException) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotExceptionCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotExceptionRule = (*PickupSlotExceptionCodePrefixRule)(nil)

func (p *PickupSlotExceptionCodePrefixRule) Check(item *PickupSlotException) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotExceptionTitleLengthRule struct {
	MaxLength int
}

var _ PickupSlotExceptionRule = (*PickupSlotExceptionTitleLengthRule)(nil)

func (p *PickupSlotExceptionTitleLengthRule) Check(item *PickupSlotException) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotExceptionRateRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotExceptionRule = (*PickupSlotExceptionRateRangeRule)(nil)

func (p *PickupSlotExceptionRateRangeRule) Check(item *PickupSlotException) []string {
	value := item.Rate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PickupSlotExceptionValidator runs every rule of a pickup slot exception.
type PickupSlotExceptionValidator struct {
	Rules []PickupSlotExceptionRule
}

func (p *PickupSlotExceptionValidator) Validate(item *PickupSlotException) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotExceptionValidator) RequireValid(item *PickupSlotException) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotExceptionValidator) ValidateAll(items []*PickupSlotException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotExceptionValidator() *PickupSlotExceptionValidator {
	return &PickupSlotExceptionValidator{
		Rules: []PickupSlotExceptionRule{
			&PickupSlotExceptionRequiredTitleRule{Message: "pickup slot exception needs an entry"},
			&PickupSlotExceptionCodePrefixRule{Prefix: "OPS"},
			&PickupSlotExceptionTitleLengthRule{MaxLength: 120},
			&PickupSlotExceptionRateRangeRule{Min: 5.5, Max: 1077.1},
		},
	}
}

// PickupSlotExceptionStore keeps pickup slot exceptions by code.
type PickupSlotExceptionStore interface {
	Find(code string) (*PickupSlotException, bool)
	Save(item *PickupSlotException)
	Remove(code string) bool
	List() []*PickupSlotException
}

// MemoryPickupSlotExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotExceptionStore struct {
	Items map[string]*PickupSlotException
	Order []string
}

var _ PickupSlotExceptionStore = (*MemoryPickupSlotExceptionStore)(nil)

func (m *MemoryPickupSlotExceptionStore) Find(code string) (*PickupSlotException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotExceptionStore) Save(item *PickupSlotException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotExceptionStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotExceptionStore) List() []*PickupSlotException {
	out := []*PickupSlotException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotExceptionStore() PickupSlotExceptionStore {
	return &MemoryPickupSlotExceptionStore{Items: map[string]*PickupSlotException{}, Order: []string{}}
}

// CachedPickupSlotExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotExceptionStore struct {
	Inner  PickupSlotExceptionStore
	Cache  *cache.TTLCache[*PickupSlotException]
	Hits   int
	Misses int
}

var _ PickupSlotExceptionStore = (*CachedPickupSlotExceptionStore)(nil)

func (c *CachedPickupSlotExceptionStore) Find(code string) (*PickupSlotException, bool) {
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

func (c *CachedPickupSlotExceptionStore) Save(item *PickupSlotException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotExceptionStore) List() []*PickupSlotException {
	return c.Inner.List()
}

func NewCachedPickupSlotExceptionStore(inner PickupSlotExceptionStore, ttl int, clockValue clock.Clock) PickupSlotExceptionStore {
	return &CachedPickupSlotExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotException](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotExceptionQuery selects pickup slot exceptions. Empty fields match all.
type PickupSlotExceptionQuery struct {
	Channel       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PickupSlotExceptionQuery) Matches(item *PickupSlotException) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotExceptionQuery) Apply(items []*PickupSlotException) []*PickupSlotException {
	matched := collections.Filter(items, func(candidate *PickupSlotException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotExceptions(store PickupSlotExceptionStore, query *PickupSlotExceptionQuery) []*PickupSlotException {
	return query.Apply(store.List())
}

// PickupSlotExceptionManager moves pickup slot exceptions through their life cycle and keeps a journal of
// what it did.
type PickupSlotExceptionManager struct {
	Store     PickupSlotExceptionStore
	Validator *PickupSlotExceptionValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotExceptionManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotExceptionManager) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot exception %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotExceptionStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PickupSlotExceptionManager) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot exception %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotExceptionStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PickupSlotExceptionManager) ReviewStale(cutoff int) int {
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

func NewPickupSlotExceptionManager(store PickupSlotExceptionStore, clockValue clock.Clock) *PickupSlotExceptionManager {
	return &PickupSlotExceptionManager{
		Store:     store,
		Validator: DefaultPickupSlotExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizePickupSlotExceptionCode puts a pickup slot exception code in its canonical PSE- form.
func NormalizePickupSlotExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSE-") {
		return clean
	}
	return fmt.Sprintf("PSE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyPickupSlotException names the band a pickup slot exception score falls in.
func ClassifyPickupSlotException(score float64) string {
	if score < 14.2 {
		return "high"
	}
	if score < 36.3 {
		return "low"
	}
	if score < 55.7 {
		return "elevated"
	}
	if score < 91.0 {
		return "watch"
	}
	return "ok"
}
