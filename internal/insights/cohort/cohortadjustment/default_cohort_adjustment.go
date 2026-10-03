// Package cohortadjustment holds the default cohort adjustment records of insights's cohort work, and the
// rules, stores, and calculations around them.
package cohortadjustment

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultCohortAdjustmentStatus where a default cohort adjustment is in its life cycle.
type DefaultCohortAdjustmentStatus string

const (
	DefaultCohortAdjustmentStatusDraft     DefaultCohortAdjustmentStatus = "draft"
	DefaultCohortAdjustmentStatusPending   DefaultCohortAdjustmentStatus = "pending"
	DefaultCohortAdjustmentStatusActive    DefaultCohortAdjustmentStatus = "active"
	DefaultCohortAdjustmentStatusSuspended DefaultCohortAdjustmentStatus = "suspended"
	DefaultCohortAdjustmentStatusClosed    DefaultCohortAdjustmentStatus = "closed"
)

// DefaultCohortAdjustment is a default cohort adjustment as the cohort team keeps it.
type DefaultCohortAdjustment struct {
	Code     string
	Label    string
	VendorID string
	Limit    int
	Channel  string
	Status   DefaultCohortAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultCohortAdjustment) IsTerminal() bool {
	switch d.Status {
	case DefaultCohortAdjustmentStatusClosed:
		return true
	}
	return false
}

func (d *DefaultCohortAdjustment) CanMoveTo(next DefaultCohortAdjustmentStatus) bool {
	switch d.Status {
	case DefaultCohortAdjustmentStatusDraft:
		switch next {
		case DefaultCohortAdjustmentStatusSuspended, DefaultCohortAdjustmentStatusClosed:
			return true
		}
		return false
	case DefaultCohortAdjustmentStatusPending:
		switch next {
		case DefaultCohortAdjustmentStatusActive, DefaultCohortAdjustmentStatusClosed:
			return true
		}
		return false
	case DefaultCohortAdjustmentStatusActive:
		switch next {
		case DefaultCohortAdjustmentStatusSuspended, DefaultCohortAdjustmentStatusClosed:
			return true
		}
		return false
	case DefaultCohortAdjustmentStatusSuspended:
		switch next {
		case DefaultCohortAdjustmentStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultCohortAdjustment) MoveTo(next DefaultCohortAdjustmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default cohort adjustment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultCohortAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Label)
}

func (d *DefaultCohortAdjustment) MeasuredValue() float64 {
	return float64(d.Limit)
}

func (d *DefaultCohortAdjustment) Copy() *DefaultCohortAdjustment {
	return &DefaultCohortAdjustment{
		Code:     d.Code,
		Label:    d.Label,
		VendorID: d.VendorID,
		Limit:    d.Limit,
		Channel:  d.Channel,
		Status:   d.Status,
	}
}

func (d *DefaultCohortAdjustment) GroupKey() string {
	return text.Normalize(d.Channel)
}

// NewDefaultCohortAdjustment starts a default cohort adjustment in status draft.
func NewDefaultCohortAdjustment(code string, label string) *DefaultCohortAdjustment {
	return &DefaultCohortAdjustment{
		Code:     code,
		Label:    label,
		VendorID: "",
		Limit:    0,
		Channel:  "",
		Status:   DefaultCohortAdjustmentStatusDraft,
	}
}

// DefaultCohortAdjustmentRule is a rule a default cohort adjustment must pass. Check returns its problems, or
// none.
type DefaultCohortAdjustmentRule interface {
	Check(item *DefaultCohortAdjustment) []string
}

type DefaultCohortAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ DefaultCohortAdjustmentRule = (*DefaultCohortAdjustmentCodePrefixRule)(nil)

func (d *DefaultCohortAdjustmentCodePrefixRule) Check(item *DefaultCohortAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DefaultCohortAdjustmentLimitRangeRule struct {
	Min int
	Max int
}

var _ DefaultCohortAdjustmentRule = (*DefaultCohortAdjustmentLimitRangeRule)(nil)

func (d *DefaultCohortAdjustmentLimitRangeRule) Check(item *DefaultCohortAdjustment) []string {
	value := item.Limit
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("limit %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("limit %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultCohortAdjustmentRequiredCodeRule struct {
	Message string
}

var _ DefaultCohortAdjustmentRule = (*DefaultCohortAdjustmentRequiredCodeRule)(nil)

func (d *DefaultCohortAdjustmentRequiredCodeRule) Check(item *DefaultCohortAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultCohortAdjustmentValidator runs every rule of a default cohort adjustment.
type DefaultCohortAdjustmentValidator struct {
	Rules []DefaultCohortAdjustmentRule
}

func (d *DefaultCohortAdjustmentValidator) Validate(item *DefaultCohortAdjustment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultCohortAdjustmentValidator) RequireValid(item *DefaultCohortAdjustment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultCohortAdjustmentValidator) ValidateAll(items []*DefaultCohortAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultCohortAdjustmentValidator() *DefaultCohortAdjustmentValidator {
	return &DefaultCohortAdjustmentValidator{
		Rules: []DefaultCohortAdjustmentRule{
			&DefaultCohortAdjustmentCodePrefixRule{Prefix: "ACM"},
			&DefaultCohortAdjustmentLimitRangeRule{Min: 32, Max: 64},
			&DefaultCohortAdjustmentRequiredCodeRule{Message: "default cohort adjustment needs this field"},
		},
	}
}

// DefaultCohortAdjustmentStore keeps default cohort adjustments by code.
type DefaultCohortAdjustmentStore interface {
	Find(code string) (*DefaultCohortAdjustment, bool)
	Save(item *DefaultCohortAdjustment)
	Remove(code string) bool
	List() []*DefaultCohortAdjustment
}

// MemoryDefaultCohortAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryDefaultCohortAdjustmentStore struct {
	Items map[string]*DefaultCohortAdjustment
	Order []string
}

var _ DefaultCohortAdjustmentStore = (*MemoryDefaultCohortAdjustmentStore)(nil)

func (m *MemoryDefaultCohortAdjustmentStore) Find(code string) (*DefaultCohortAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultCohortAdjustmentStore) Save(item *DefaultCohortAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultCohortAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryDefaultCohortAdjustmentStore) List() []*DefaultCohortAdjustment {
	out := []*DefaultCohortAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultCohortAdjustmentStore() DefaultCohortAdjustmentStore {
	return &MemoryDefaultCohortAdjustmentStore{Items: map[string]*DefaultCohortAdjustment{}, Order: []string{}}
}

// CachedDefaultCohortAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedDefaultCohortAdjustmentStore struct {
	Inner  DefaultCohortAdjustmentStore
	Cache  *cache.TTLCache[*DefaultCohortAdjustment]
	Hits   int
	Misses int
}

var _ DefaultCohortAdjustmentStore = (*CachedDefaultCohortAdjustmentStore)(nil)

func (c *CachedDefaultCohortAdjustmentStore) Find(code string) (*DefaultCohortAdjustment, bool) {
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

func (c *CachedDefaultCohortAdjustmentStore) Save(item *DefaultCohortAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultCohortAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultCohortAdjustmentStore) List() []*DefaultCohortAdjustment {
	return c.Inner.List()
}

func NewCachedDefaultCohortAdjustmentStore(inner DefaultCohortAdjustmentStore, ttl int, clockValue clock.Clock) DefaultCohortAdjustmentStore {
	return &CachedDefaultCohortAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultCohortAdjustment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultCohortAdjustmentQuery selects default cohort adjustments. Empty fields match all.
type DefaultCohortAdjustmentQuery struct {
	Channel  string
	MinLimit int
	Statuses []string
	Limit    int
}

func (d *DefaultCohortAdjustmentQuery) Matches(item *DefaultCohortAdjustment) bool {
	if d.Channel != "" && text.Normalize(item.Channel) != text.Normalize(d.Channel) {
		return false
	}
	if item.Limit < d.MinLimit {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultCohortAdjustmentQuery) Apply(items []*DefaultCohortAdjustment) []*DefaultCohortAdjustment {
	matched := collections.Filter(items, func(candidate *DefaultCohortAdjustment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultCohortAdjustments(store DefaultCohortAdjustmentStore, query *DefaultCohortAdjustmentQuery) []*DefaultCohortAdjustment {
	return query.Apply(store.List())
}

// DefaultCohortAdjustmentManager moves default cohort adjustments through their life cycle and keeps a
// journal of what it did.
type DefaultCohortAdjustmentManager struct {
	Store     DefaultCohortAdjustmentStore
	Validator *DefaultCohortAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultCohortAdjustmentManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultCohortAdjustmentManager) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default cohort adjustment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultCohortAdjustmentStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DefaultCohortAdjustmentManager) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default cohort adjustment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultCohortAdjustmentStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DefaultCohortAdjustmentManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultCohortAdjustmentManager(store DefaultCohortAdjustmentStore, clockValue clock.Clock) *DefaultCohortAdjustmentManager {
	return &DefaultCohortAdjustmentManager{
		Store:     store,
		Validator: DefaultDefaultCohortAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyDefaultCohortAdjustment names the band a default cohort adjustment score falls in.
func ClassifyDefaultCohortAdjustment(score float64) string {
	if score < 23.2 {
		return "minimal"
	}
	if score < 73.8 {
		return "ok"
	}
	if score < 88.2 {
		return "critical"
	}
	if score < 93.3 {
		return "high"
	}
	return "low"
}

func DefaultCohortAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// DefaultCohortAdjustmentBudgetFit counts how many amounts fit in a budget of 41312.0, in order.
func DefaultCohortAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 41312.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
