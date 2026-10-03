package exception

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachEntryStatus where a outreach entry is in its life cycle.
type OutreachEntryStatus string

const (
	OutreachEntryStatusIdle     OutreachEntryStatus = "idle"
	OutreachEntryStatusWarming  OutreachEntryStatus = "warming"
	OutreachEntryStatusReady    OutreachEntryStatus = "ready"
	OutreachEntryStatusDraining OutreachEntryStatus = "draining"
	OutreachEntryStatusStopped  OutreachEntryStatus = "stopped"
)

// OutreachEntry is the record of a outreach entry and its current status.
type OutreachEntry struct {
	Code     string
	Label    string
	Timezone string
	Amount   float64
	Title    string
	Status   OutreachEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachEntry) IsTerminal() bool {
	switch o.Status {
	case OutreachEntryStatusStopped:
		return true
	}
	return false
}

func (o *OutreachEntry) CanMoveTo(next OutreachEntryStatus) bool {
	switch o.Status {
	case OutreachEntryStatusIdle:
		switch next {
		case OutreachEntryStatusDraining:
			return true
		}
		return false
	case OutreachEntryStatusWarming:
		switch next {
		case OutreachEntryStatusReady:
			return true
		}
		return false
	case OutreachEntryStatusReady:
		switch next {
		case OutreachEntryStatusDraining, OutreachEntryStatusStopped:
			return true
		}
		return false
	case OutreachEntryStatusDraining:
		return next == OutreachEntryStatusStopped
	}
	return false
}

func (o *OutreachEntry) MoveTo(next OutreachEntryStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach entry %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachEntry) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OutreachEntry) MeasuredValue() float64 {
	return o.Amount
}

func (o *OutreachEntry) Copy() *OutreachEntry {
	return &OutreachEntry{
		Code:     o.Code,
		Label:    o.Label,
		Timezone: o.Timezone,
		Amount:   o.Amount,
		Title:    o.Title,
		Status:   o.Status,
	}
}

func (o *OutreachEntry) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOutreachEntry starts a outreach entry in status idle.
func NewOutreachEntry(code string, label string) *OutreachEntry {
	return &OutreachEntry{
		Code:     code,
		Label:    label,
		Timezone: "",
		Amount:   0.0,
		Title:    "",
		Status:   OutreachEntryStatusIdle,
	}
}

// OutreachEntryRule is a rule a outreach entry must pass. Check returns its problems, or none.
type OutreachEntryRule interface {
	Check(item *OutreachEntry) []string
}

type OutreachEntryRequiredTimezoneRule struct {
	Message string
}

var _ OutreachEntryRule = (*OutreachEntryRequiredTimezoneRule)(nil)

func (o *OutreachEntryRequiredTimezoneRule) Check(item *OutreachEntry) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachEntryAllowedLabelRule struct {
	Allowed []string
}

var _ OutreachEntryRule = (*OutreachEntryAllowedLabelRule)(nil)

func (o *OutreachEntryAllowedLabelRule) Check(item *OutreachEntry) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is missing", item.Label)}
	}
	return []string{}
}

type OutreachEntryCodePrefixRule struct {
	Prefix string
}

var _ OutreachEntryRule = (*OutreachEntryCodePrefixRule)(nil)

func (o *OutreachEntryCodePrefixRule) Check(item *OutreachEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OutreachEntryRequiredTitleRule struct {
	Message string
}

var _ OutreachEntryRule = (*OutreachEntryRequiredTitleRule)(nil)

func (o *OutreachEntryRequiredTitleRule) Check(item *OutreachEntry) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachEntryValidator runs every rule of a outreach entry.
type OutreachEntryValidator struct {
	Rules []OutreachEntryRule
}

func (o *OutreachEntryValidator) Validate(item *OutreachEntry) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachEntryValidator) RequireValid(item *OutreachEntry) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachEntryValidator) ValidateAll(items []*OutreachEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachEntryValidator() *OutreachEntryValidator {
	return &OutreachEntryValidator{
		Rules: []OutreachEntryRule{
			&OutreachEntryRequiredTimezoneRule{Message: "outreach entry needs this field"},
			&OutreachEntryAllowedLabelRule{Allowed: []string{}},
			&OutreachEntryCodePrefixRule{Prefix: "ACM"},
			&OutreachEntryRequiredTitleRule{Message: "outreach entry needs an entry"},
		},
	}
}

// OutreachEntryStore keeps outreach entries by code.
type OutreachEntryStore interface {
	Find(code string) (*OutreachEntry, bool)
	Save(item *OutreachEntry)
	Remove(code string) bool
	List() []*OutreachEntry
}

// MemoryOutreachEntryStore keeps records in memory, in the order they were first saved.
type MemoryOutreachEntryStore struct {
	Items map[string]*OutreachEntry
	Order []string
}

var _ OutreachEntryStore = (*MemoryOutreachEntryStore)(nil)

func (m *MemoryOutreachEntryStore) Find(code string) (*OutreachEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachEntryStore) Save(item *OutreachEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachEntryStore) Remove(code string) bool {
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

func (m *MemoryOutreachEntryStore) List() []*OutreachEntry {
	out := []*OutreachEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachEntryStore() OutreachEntryStore {
	return &MemoryOutreachEntryStore{Items: map[string]*OutreachEntry{}, Order: []string{}}
}

// CachedOutreachEntryStore serves reads from a short-lived cache in front of another store.
type CachedOutreachEntryStore struct {
	Inner  OutreachEntryStore
	Cache  *cache.TTLCache[*OutreachEntry]
	Hits   int
	Misses int
}

var _ OutreachEntryStore = (*CachedOutreachEntryStore)(nil)

func (c *CachedOutreachEntryStore) Find(code string) (*OutreachEntry, bool) {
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

func (c *CachedOutreachEntryStore) Save(item *OutreachEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachEntryStore) List() []*OutreachEntry {
	return c.Inner.List()
}

func NewCachedOutreachEntryStore(inner OutreachEntryStore, ttl int, clockValue clock.Clock) OutreachEntryStore {
	return &CachedOutreachEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachEntry](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachEntryQuery selects outreach entries. Empty fields match all.
type OutreachEntryQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (o *OutreachEntryQuery) Matches(item *OutreachEntry) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Amount < o.MinAmount {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachEntryQuery) Apply(items []*OutreachEntry) []*OutreachEntry {
	matched := collections.Filter(items, func(candidate *OutreachEntry) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachEntries(store OutreachEntryStore, query *OutreachEntryQuery) []*OutreachEntry {
	return query.Apply(store.List())
}

// OutreachEntryManager moves outreach entries through their life cycle and keeps a journal of what it did.
type OutreachEntryManager struct {
	Store     OutreachEntryStore
	Validator *OutreachEntryValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OutreachEntryManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachEntryManager) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach entry %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachEntryStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (o *OutreachEntryManager) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach entry %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachEntryStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (o *OutreachEntryManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachEntryManager(store OutreachEntryStore, clockValue clock.Clock) *OutreachEntryManager {
	return &OutreachEntryManager{
		Store:     store,
		Validator: DefaultOutreachEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeOutreachEntryCode puts a outreach entry code in its canonical OE- form.
func NormalizeOutreachEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OE-") {
		return clean
	}
	return fmt.Sprintf("OE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeOutreachEntry runs the default retry policy against a probe that succeeds late.
func ProbeOutreachEntry() int {
	policy := retry.DefaultPolicy("outreach-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func OutreachEntryBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
