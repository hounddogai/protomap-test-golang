// Package ledger holds the outreach ledger records of clienteling's outreach work, and the rules, stores, and
// calculations around them.
package ledger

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

// OutreachLedgerStatus where a outreach ledger is in its life cycle.
type OutreachLedgerStatus string

const (
	OutreachLedgerStatusDraft     OutreachLedgerStatus = "draft"
	OutreachLedgerStatusPending   OutreachLedgerStatus = "pending"
	OutreachLedgerStatusActive    OutreachLedgerStatus = "active"
	OutreachLedgerStatusSuspended OutreachLedgerStatus = "suspended"
	OutreachLedgerStatusClosed    OutreachLedgerStatus = "closed"
)

// OutreachLedger is a outreach ledger. Its code is unique within a tenant.
type OutreachLedger struct {
	Code       string
	Label      string
	Reviewer   string
	Attributes map[string]string
	Locale     string
	Unit       string
	Aisle      string
	Visible    bool
	Score      float64
	Status     OutreachLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachLedger) IsTerminal() bool {
	switch o.Status {
	case OutreachLedgerStatusClosed:
		return true
	}
	return false
}

func (o *OutreachLedger) CanMoveTo(next OutreachLedgerStatus) bool {
	switch o.Status {
	case OutreachLedgerStatusDraft:
		switch next {
		case OutreachLedgerStatusSuspended:
			return true
		}
		return false
	case OutreachLedgerStatusPending:
		return next == OutreachLedgerStatusClosed
	case OutreachLedgerStatusActive:
		return next == OutreachLedgerStatusSuspended || next == OutreachLedgerStatusClosed
	case OutreachLedgerStatusSuspended:
		switch next {
		case OutreachLedgerStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachLedger) MoveTo(next OutreachLedgerStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach ledger %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachLedger) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OutreachLedger) Attribute(key string, fallback string) string {
	found, ok := o.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (o *OutreachLedger) MeasuredValue() float64 {
	return o.Score
}

func (o *OutreachLedger) Copy() *OutreachLedger {
	return &OutreachLedger{
		Code:       o.Code,
		Label:      o.Label,
		Reviewer:   o.Reviewer,
		Attributes: o.Attributes,
		Locale:     o.Locale,
		Unit:       o.Unit,
		Aisle:      o.Aisle,
		Visible:    o.Visible,
		Score:      o.Score,
		Status:     o.Status,
	}
}

func (o *OutreachLedger) GroupKey() string {
	return text.Normalize(o.Locale)
}

// NewOutreachLedger starts a outreach ledger in status draft.
func NewOutreachLedger(code string, label string) *OutreachLedger {
	return &OutreachLedger{
		Code:       code,
		Label:      label,
		Reviewer:   "",
		Attributes: map[string]string{},
		Locale:     "",
		Unit:       "",
		Aisle:      "",
		Visible:    false,
		Score:      0.0,
		Status:     OutreachLedgerStatusDraft,
	}
}

// OutreachLedgerRule is a rule a outreach ledger must pass. Check returns its problems, or none.
type OutreachLedgerRule interface {
	Check(item *OutreachLedger) []string
}

type OutreachLedgerRequiredLocaleRule struct {
	Message string
}

var _ OutreachLedgerRule = (*OutreachLedgerRequiredLocaleRule)(nil)

func (o *OutreachLedgerRequiredLocaleRule) Check(item *OutreachLedger) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachLedgerReviewerLengthRule struct {
	MaxLength int
}

var _ OutreachLedgerRule = (*OutreachLedgerReviewerLengthRule)(nil)

func (o *OutreachLedgerReviewerLengthRule) Check(item *OutreachLedger) []string {
	size := len(item.Reviewer)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachLedgerAllowedAisleRule struct {
	Allowed []string
}

var _ OutreachLedgerRule = (*OutreachLedgerAllowedAisleRule)(nil)

func (o *OutreachLedgerAllowedAisleRule) Check(item *OutreachLedger) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is missing", item.Aisle)}
	}
	return []string{}
}

// OutreachLedgerValidator runs every rule of a outreach ledger.
type OutreachLedgerValidator struct {
	Rules []OutreachLedgerRule
}

func (o *OutreachLedgerValidator) Validate(item *OutreachLedger) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachLedgerValidator) RequireValid(item *OutreachLedger) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachLedgerValidator) ValidateAll(items []*OutreachLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachLedgerValidator() *OutreachLedgerValidator {
	return &OutreachLedgerValidator{
		Rules: []OutreachLedgerRule{
			&OutreachLedgerRequiredLocaleRule{Message: "outreach ledger needs a value"},
			&OutreachLedgerReviewerLengthRule{MaxLength: 64},
			&OutreachLedgerAllowedAisleRule{Allowed: []string{"manual", "adaptive", "strict"}},
		},
	}
}

// OutreachLedgerStore keeps outreach ledgers by code.
type OutreachLedgerStore interface {
	Find(code string) (*OutreachLedger, bool)
	Save(item *OutreachLedger)
	Remove(code string) bool
	List() []*OutreachLedger
}

// MemoryOutreachLedgerStore keeps records in memory, in the order they were first saved.
type MemoryOutreachLedgerStore struct {
	Items map[string]*OutreachLedger
	Order []string
}

var _ OutreachLedgerStore = (*MemoryOutreachLedgerStore)(nil)

func (m *MemoryOutreachLedgerStore) Find(code string) (*OutreachLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachLedgerStore) Save(item *OutreachLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachLedgerStore) Remove(code string) bool {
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

func (m *MemoryOutreachLedgerStore) List() []*OutreachLedger {
	out := []*OutreachLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachLedgerStore() OutreachLedgerStore {
	return &MemoryOutreachLedgerStore{Items: map[string]*OutreachLedger{}, Order: []string{}}
}

// CachedOutreachLedgerStore serves reads from a short-lived cache in front of another store.
type CachedOutreachLedgerStore struct {
	Inner  OutreachLedgerStore
	Cache  *cache.TTLCache[*OutreachLedger]
	Hits   int
	Misses int
}

var _ OutreachLedgerStore = (*CachedOutreachLedgerStore)(nil)

func (c *CachedOutreachLedgerStore) Find(code string) (*OutreachLedger, bool) {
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

func (c *CachedOutreachLedgerStore) Save(item *OutreachLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachLedgerStore) List() []*OutreachLedger {
	return c.Inner.List()
}

func NewCachedOutreachLedgerStore(inner OutreachLedgerStore, ttl int, clockValue clock.Clock) OutreachLedgerStore {
	return &CachedOutreachLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachLedger](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachLedgerQuery selects outreach ledgers. Empty fields match all.
type OutreachLedgerQuery struct {
	Locale   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (o *OutreachLedgerQuery) Matches(item *OutreachLedger) bool {
	if o.Locale != "" && text.Normalize(item.Locale) != text.Normalize(o.Locale) {
		return false
	}
	if item.Score < o.MinScore {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachLedgerQuery) Apply(items []*OutreachLedger) []*OutreachLedger {
	matched := collections.Filter(items, func(candidate *OutreachLedger) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachLedgers(store OutreachLedgerStore, query *OutreachLedgerQuery) []*OutreachLedger {
	return query.Apply(store.List())
}

// OutreachLedgerView how screens and exports show a outreach ledger.
type OutreachLedgerView struct {
	CodeText    string
	Label       string
	Reviewer    string
	Locale      string
	UnitText    string
	Aisle       string
	Visible     string
	Score       string
	StatusLabel string
}

func ToOutreachLedgerView(item *OutreachLedger) *OutreachLedgerView {
	return &OutreachLedgerView{
		CodeText:    text.Truncate(item.Code, 64),
		Label:       item.Label,
		Reviewer:    item.Reviewer,
		Locale:      text.Truncate(item.Locale, 64),
		UnitText:    text.Truncate(item.Unit, 120),
		Aisle:       item.Aisle,
		Visible:     fmt.Sprintf("%v", item.Visible),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachLedgerViews(items []*OutreachLedger) []*OutreachLedgerView {
	views := []*OutreachLedgerView{}
	for _, item := range items {
		views = append(views, ToOutreachLedgerView(item))
	}
	return views
}

func SumOutreachLedgerView(view *OutreachLedgerView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// OutreachLedgerDesk moves outreach ledgers through their life cycle and keeps a journal of what it did.
type OutreachLedgerDesk struct {
	Store     OutreachLedgerStore
	Validator *OutreachLedgerValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OutreachLedgerDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachLedgerDesk) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach ledger %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachLedgerStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (o *OutreachLedgerDesk) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach ledger %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachLedgerStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (o *OutreachLedgerDesk) Audit(cutoff int) int {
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

func NewOutreachLedgerDesk(store OutreachLedgerStore, clockValue clock.Clock) *OutreachLedgerDesk {
	return &OutreachLedgerDesk{
		Store:     store,
		Validator: DefaultOutreachLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// OutreachLedgerBudgetFit counts how many amounts fit in a budget of 55261.0, in order.
func OutreachLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55261.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyOutreachLedger names the band a outreach ledger score falls in.
func ClassifyOutreachLedger(score float64) string {
	if score < 11.5 {
		return "elevated"
	}
	if score < 89.6 {
		return "critical"
	}
	return "medium"
}
