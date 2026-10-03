package proposal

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

// PickupSlotEntryStatus where a pickup slot entry is in its life cycle.
type PickupSlotEntryStatus string

const (
	PickupSlotEntryStatusPlanned    PickupSlotEntryStatus = "planned"
	PickupSlotEntryStatusScheduled  PickupSlotEntryStatus = "scheduled"
	PickupSlotEntryStatusInProgress PickupSlotEntryStatus = "in_progress"
	PickupSlotEntryStatusCompleted  PickupSlotEntryStatus = "completed"
	PickupSlotEntryStatusCancelled  PickupSlotEntryStatus = "cancelled"
)

// PickupSlotEntry is a pickup slot entry as the pickup slot team keeps it.
type PickupSlotEntry struct {
	Code       string
	Name       string
	FloorValue float64
	PromoCode  string
	Active     bool
	Status     PickupSlotEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotEntry) IsTerminal() bool {
	switch p.Status {
	case PickupSlotEntryStatusCancelled:
		return true
	}
	return false
}

func (p *PickupSlotEntry) CanMoveTo(next PickupSlotEntryStatus) bool {
	switch p.Status {
	case PickupSlotEntryStatusPlanned:
		switch next {
		case PickupSlotEntryStatusInProgress, PickupSlotEntryStatusCompleted:
			return true
		}
		return false
	case PickupSlotEntryStatusScheduled:
		return next == PickupSlotEntryStatusCompleted || next == PickupSlotEntryStatusCancelled
	case PickupSlotEntryStatusInProgress:
		switch next {
		case PickupSlotEntryStatusCompleted, PickupSlotEntryStatusCancelled:
			return true
		}
		return false
	case PickupSlotEntryStatusCompleted:
		switch next {
		case PickupSlotEntryStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotEntry) MoveTo(next PickupSlotEntryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot entry %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotEntry) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PickupSlotEntry) MeasuredValue() float64 {
	return p.FloorValue
}

func (p *PickupSlotEntry) Copy() *PickupSlotEntry {
	return &PickupSlotEntry{
		Code:       p.Code,
		Name:       p.Name,
		FloorValue: p.FloorValue,
		PromoCode:  p.PromoCode,
		Active:     p.Active,
		Status:     p.Status,
	}
}

func (p *PickupSlotEntry) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPickupSlotEntry starts a pickup slot entry in status planned.
func NewPickupSlotEntry(code string, name string) *PickupSlotEntry {
	return &PickupSlotEntry{
		Code:       code,
		Name:       name,
		FloorValue: 0.0,
		PromoCode:  "",
		Active:     false,
		Status:     PickupSlotEntryStatusPlanned,
	}
}

// PickupSlotEntryRule is a rule a pickup slot entry must pass. Check returns its problems, or none.
type PickupSlotEntryRule interface {
	Check(item *PickupSlotEntry) []string
}

type PickupSlotEntryCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotEntryRule = (*PickupSlotEntryCodePrefixRule)(nil)

func (p *PickupSlotEntryCodePrefixRule) Check(item *PickupSlotEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotEntryActiveGuardRule struct {
	Limit float64
}

var _ PickupSlotEntryRule = (*PickupSlotEntryActiveGuardRule)(nil)

func (p *PickupSlotEntryActiveGuardRule) Check(item *PickupSlotEntry) []string {
	if item.Active && item.FloorValue > p.Limit {
		return []string{fmt.Sprintf("floor value %v exceeds %v while active", item.FloorValue, p.Limit)}
	}
	return []string{}
}

type PickupSlotEntryNameLengthRule struct {
	MaxLength int
}

var _ PickupSlotEntryRule = (*PickupSlotEntryNameLengthRule)(nil)

func (p *PickupSlotEntryNameLengthRule) Check(item *PickupSlotEntry) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotEntryValidator runs every rule of a pickup slot entry.
type PickupSlotEntryValidator struct {
	Rules []PickupSlotEntryRule
}

func (p *PickupSlotEntryValidator) Validate(item *PickupSlotEntry) []string {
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

func (p *PickupSlotEntryValidator) RequireValid(item *PickupSlotEntry) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotEntryValidator) ValidateAll(items []*PickupSlotEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotEntryValidator() *PickupSlotEntryValidator {
	return &PickupSlotEntryValidator{
		Rules: []PickupSlotEntryRule{
			&PickupSlotEntryCodePrefixRule{Prefix: "X"},
			&PickupSlotEntryActiveGuardRule{Limit: 6.3},
			&PickupSlotEntryNameLengthRule{MaxLength: 120},
		},
	}
}

// PickupSlotEntryStore keeps pickup slot entries by code.
type PickupSlotEntryStore interface {
	Find(code string) (*PickupSlotEntry, bool)
	Save(item *PickupSlotEntry)
	Remove(code string) bool
	List() []*PickupSlotEntry
}

// MemoryPickupSlotEntryStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotEntryStore struct {
	Items map[string]*PickupSlotEntry
	Order []string
}

var _ PickupSlotEntryStore = (*MemoryPickupSlotEntryStore)(nil)

func (m *MemoryPickupSlotEntryStore) Find(code string) (*PickupSlotEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotEntryStore) Save(item *PickupSlotEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotEntryStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotEntryStore) List() []*PickupSlotEntry {
	out := []*PickupSlotEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotEntryStore() PickupSlotEntryStore {
	return &MemoryPickupSlotEntryStore{Items: map[string]*PickupSlotEntry{}, Order: []string{}}
}

// CachedPickupSlotEntryStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotEntryStore struct {
	Inner  PickupSlotEntryStore
	Cache  *cache.TTLCache[*PickupSlotEntry]
	Hits   int
	Misses int
}

var _ PickupSlotEntryStore = (*CachedPickupSlotEntryStore)(nil)

func (c *CachedPickupSlotEntryStore) Find(code string) (*PickupSlotEntry, bool) {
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

func (c *CachedPickupSlotEntryStore) Save(item *PickupSlotEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotEntryStore) List() []*PickupSlotEntry {
	return c.Inner.List()
}

func NewCachedPickupSlotEntryStore(inner PickupSlotEntryStore, ttl int, clockValue clock.Clock) PickupSlotEntryStore {
	return &CachedPickupSlotEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotEntryQuery selects pickup slot entries. Empty fields match all.
type PickupSlotEntryQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (p *PickupSlotEntryQuery) Matches(item *PickupSlotEntry) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.FloorValue < p.MinFloorValue {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotEntryQuery) Apply(items []*PickupSlotEntry) []*PickupSlotEntry {
	matched := collections.Filter(items, func(candidate *PickupSlotEntry) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotEntries(store PickupSlotEntryStore, query *PickupSlotEntryQuery) []*PickupSlotEntry {
	return query.Apply(store.List())
}

// PickupSlotEntryView how screens and exports show a pickup slot entry.
type PickupSlotEntryView struct {
	Code        string
	NameText    string
	FloorValue  string
	PromoCode   string
	Active      string
	StatusLabel string
}

func ToPickupSlotEntryView(item *PickupSlotEntry) *PickupSlotEntryView {
	return &PickupSlotEntryView{
		Code:        item.Code,
		NameText:    item.Name,
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		PromoCode:   text.Truncate(item.PromoCode, 40),
		Active:      fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotEntryViews(items []*PickupSlotEntry) []*PickupSlotEntryView {
	views := []*PickupSlotEntryView{}
	for _, item := range items {
		views = append(views, ToPickupSlotEntryView(item))
	}
	return views
}

func SumPickupSlotEntryView(view *PickupSlotEntryView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedFloorValue, nil
}

// PickupSlotEntryDesk moves pickup slot entries through their life cycle and keeps a journal of what it did.
type PickupSlotEntryDesk struct {
	Store     PickupSlotEntryStore
	Validator *PickupSlotEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotEntryDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotEntryDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot entry %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotEntryStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PickupSlotEntryDesk) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot entry %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotEntryStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PickupSlotEntryDesk) ReviewStale(cutoff int) int {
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

func NewPickupSlotEntryDesk(store PickupSlotEntryStore, clockValue clock.Clock) *PickupSlotEntryDesk {
	return &PickupSlotEntryDesk{
		Store:     store,
		Validator: DefaultPickupSlotEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// PickupSlotEntryBudgetFit counts how many amounts fit in a budget of 9723.0, in order.
func PickupSlotEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9723.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizePickupSlotEntryCode puts a pickup slot entry code in its canonical PSE- form.
func NormalizePickupSlotEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSE-") {
		return clean
	}
	return fmt.Sprintf("PSE-%v", strings.ReplaceAll(clean, " ", "-"))
}
