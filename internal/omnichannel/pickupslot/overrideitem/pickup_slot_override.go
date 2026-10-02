// Package overrideitem holds the pickup slot override records of omnichannel's pickup slot work, and the
// rules, stores, and calculations around them.
package overrideitem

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotOverrideStatus where a pickup slot override is in its life cycle.
type PickupSlotOverrideStatus string

const (
	PickupSlotOverrideStatusDraft     PickupSlotOverrideStatus = "draft"
	PickupSlotOverrideStatusPending   PickupSlotOverrideStatus = "pending"
	PickupSlotOverrideStatusActive    PickupSlotOverrideStatus = "active"
	PickupSlotOverrideStatusSuspended PickupSlotOverrideStatus = "suspended"
	PickupSlotOverrideStatusClosed    PickupSlotOverrideStatus = "closed"
)

// PickupSlotOverride is one pickup slot override, with what the planners need to act on it.
type PickupSlotOverride struct {
	Code      string
	Label     string
	Checksum  string
	GraceDays int
	TaxCode   string
	Country   string
	Archived  bool
	Name      string
	Status    PickupSlotOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotOverride) IsTerminal() bool {
	switch p.Status {
	case PickupSlotOverrideStatusClosed:
		return true
	}
	return false
}

func (p *PickupSlotOverride) CanMoveTo(next PickupSlotOverrideStatus) bool {
	switch p.Status {
	case PickupSlotOverrideStatusDraft:
		switch next {
		case PickupSlotOverrideStatusPending:
			return true
		}
		return false
	case PickupSlotOverrideStatusPending:
		switch next {
		case PickupSlotOverrideStatusClosed:
			return true
		}
		return false
	case PickupSlotOverrideStatusActive:
		return next == PickupSlotOverrideStatusSuspended || next == PickupSlotOverrideStatusClosed
	case PickupSlotOverrideStatusSuspended:
		switch next {
		case PickupSlotOverrideStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotOverride) MoveTo(next PickupSlotOverrideStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot override %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotOverride) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PickupSlotOverride) MeasuredValue() float64 {
	return float64(p.GraceDays)
}

func (p *PickupSlotOverride) Copy() *PickupSlotOverride {
	return &PickupSlotOverride{
		Code:      p.Code,
		Label:     p.Label,
		Checksum:  p.Checksum,
		GraceDays: p.GraceDays,
		TaxCode:   p.TaxCode,
		Country:   p.Country,
		Archived:  p.Archived,
		Name:      p.Name,
		Status:    p.Status,
	}
}

func (p *PickupSlotOverride) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPickupSlotOverride starts a pickup slot override in status draft.
func NewPickupSlotOverride(code string, label string) *PickupSlotOverride {
	return &PickupSlotOverride{
		Code:      code,
		Label:     label,
		Checksum:  "",
		GraceDays: 0,
		TaxCode:   "",
		Country:   "",
		Archived:  false,
		Name:      "",
		Status:    PickupSlotOverrideStatusDraft,
	}
}

// PickupSlotOverrideRule is a rule a pickup slot override must pass. Check returns its problems, or none.
type PickupSlotOverrideRule interface {
	Check(item *PickupSlotOverride) []string
}

type PickupSlotOverrideCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotOverrideRule = (*PickupSlotOverrideCodePrefixRule)(nil)

func (p *PickupSlotOverrideCodePrefixRule) Check(item *PickupSlotOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotOverrideTaxCodeLengthRule struct {
	MaxLength int
}

var _ PickupSlotOverrideRule = (*PickupSlotOverrideTaxCodeLengthRule)(nil)

func (p *PickupSlotOverrideTaxCodeLengthRule) Check(item *PickupSlotOverride) []string {
	size := len(item.TaxCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotOverrideRequiredChecksumRule struct {
	Message string
}

var _ PickupSlotOverrideRule = (*PickupSlotOverrideRequiredChecksumRule)(nil)

func (p *PickupSlotOverrideRequiredChecksumRule) Check(item *PickupSlotOverride) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotOverrideGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotOverrideRule = (*PickupSlotOverrideGraceDaysRangeRule)(nil)

func (p *PickupSlotOverrideGraceDaysRangeRule) Check(item *PickupSlotOverride) []string {
	value := item.GraceDays
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotOverrideChecksumLengthRule struct {
	MaxLength int
}

var _ PickupSlotOverrideRule = (*PickupSlotOverrideChecksumLengthRule)(nil)

func (p *PickupSlotOverrideChecksumLengthRule) Check(item *PickupSlotOverride) []string {
	size := len(item.Checksum)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PickupSlotOverrideValidator runs every rule of a pickup slot override.
type PickupSlotOverrideValidator struct {
	Rules []PickupSlotOverrideRule
}

func (p *PickupSlotOverrideValidator) Validate(item *PickupSlotOverride) []string {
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

func (p *PickupSlotOverrideValidator) RequireValid(item *PickupSlotOverride) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotOverrideValidator) ValidateAll(items []*PickupSlotOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotOverrideValidator() *PickupSlotOverrideValidator {
	return &PickupSlotOverrideValidator{
		Rules: []PickupSlotOverrideRule{
			&PickupSlotOverrideCodePrefixRule{Prefix: "X"},
			&PickupSlotOverrideTaxCodeLengthRule{MaxLength: 86400},
			&PickupSlotOverrideRequiredChecksumRule{Message: "pickup slot override needs an entry"},
			&PickupSlotOverrideGraceDaysRangeRule{Min: 255, Max: 255},
			&PickupSlotOverrideChecksumLengthRule{MaxLength: 86400},
		},
	}
}

// PickupSlotOverrideStore keeps pickup slot overrides by code.
type PickupSlotOverrideStore interface {
	Find(code string) (*PickupSlotOverride, bool)
	Save(item *PickupSlotOverride)
	Remove(code string) bool
	List() []*PickupSlotOverride
}

// MemoryPickupSlotOverrideStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotOverrideStore struct {
	Items map[string]*PickupSlotOverride
	Order []string
}

var _ PickupSlotOverrideStore = (*MemoryPickupSlotOverrideStore)(nil)

func (m *MemoryPickupSlotOverrideStore) Find(code string) (*PickupSlotOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotOverrideStore) Save(item *PickupSlotOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotOverrideStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotOverrideStore) List() []*PickupSlotOverride {
	out := []*PickupSlotOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotOverrideStore() PickupSlotOverrideStore {
	return &MemoryPickupSlotOverrideStore{Items: map[string]*PickupSlotOverride{}, Order: []string{}}
}

// CachedPickupSlotOverrideStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotOverrideStore struct {
	Inner  PickupSlotOverrideStore
	Cache  *cache.TTLCache[*PickupSlotOverride]
	Hits   int
	Misses int
}

var _ PickupSlotOverrideStore = (*CachedPickupSlotOverrideStore)(nil)

func (c *CachedPickupSlotOverrideStore) Find(code string) (*PickupSlotOverride, bool) {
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

func (c *CachedPickupSlotOverrideStore) Save(item *PickupSlotOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotOverrideStore) List() []*PickupSlotOverride {
	return c.Inner.List()
}

func NewCachedPickupSlotOverrideStore(inner PickupSlotOverrideStore, ttl int, clockValue clock.Clock) PickupSlotOverrideStore {
	return &CachedPickupSlotOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotOverride](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotOverrideQuery selects pickup slot overrides. Empty fields match all.
type PickupSlotOverrideQuery struct {
	Country      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PickupSlotOverrideQuery) Matches(item *PickupSlotOverride) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotOverrideQuery) Apply(items []*PickupSlotOverride) []*PickupSlotOverride {
	matched := collections.Filter(items, func(candidate *PickupSlotOverride) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotOverrides(store PickupSlotOverrideStore, query *PickupSlotOverrideQuery) []*PickupSlotOverride {
	return query.Apply(store.List())
}

// PickupSlotOverrideView how screens and exports show a pickup slot override.
type PickupSlotOverrideView struct {
	Code         string
	LabelText    string
	ChecksumText string
	GraceDays    string
	TaxCode      string
	CountryText  string
	Archived     string
	NameText     string
	StatusLabel  string
}

func ToPickupSlotOverrideView(item *PickupSlotOverride) *PickupSlotOverrideView {
	return &PickupSlotOverrideView{
		Code:         item.Code,
		LabelText:    text.Truncate(item.Label, 40),
		ChecksumText: item.Checksum,
		GraceDays:    strconv.Itoa(item.GraceDays),
		TaxCode:      text.Truncate(item.TaxCode, 120),
		CountryText:  text.Truncate(item.Country, 80),
		Archived:     fmt.Sprintf("%v", item.Archived),
		NameText:     text.Truncate(item.Name, 40),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotOverrideViews(items []*PickupSlotOverride) []*PickupSlotOverrideView {
	views := []*PickupSlotOverrideView{}
	for _, item := range items {
		views = append(views, ToPickupSlotOverrideView(item))
	}
	return views
}

func SumPickupSlotOverrideView(view *PickupSlotOverrideView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedGraceDays), nil
}

// PickupSlotOverrideDesk moves pickup slot overrides through their life cycle and keeps a journal of what it
// did.
type PickupSlotOverrideDesk struct {
	Store     PickupSlotOverrideStore
	Validator *PickupSlotOverrideValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PickupSlotOverrideDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotOverrideDesk) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot override %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotOverrideStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PickupSlotOverrideDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot override %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotOverrideStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PickupSlotOverrideDesk) Sweep(cutoff int) int {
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

func NewPickupSlotOverrideDesk(store PickupSlotOverrideStore, clockValue clock.Clock) *PickupSlotOverrideDesk {
	return &PickupSlotOverrideDesk{
		Store:     store,
		Validator: DefaultPickupSlotOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PickupSlotOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PickupSlotOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
