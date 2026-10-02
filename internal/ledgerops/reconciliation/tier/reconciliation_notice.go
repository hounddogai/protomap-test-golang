package tier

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

// ReconciliationNoticeStatus where a reconciliation notice is in its life cycle.
type ReconciliationNoticeStatus string

const (
	ReconciliationNoticeStatusProposed  ReconciliationNoticeStatus = "proposed"
	ReconciliationNoticeStatusApproved  ReconciliationNoticeStatus = "approved"
	ReconciliationNoticeStatusRejected  ReconciliationNoticeStatus = "rejected"
	ReconciliationNoticeStatusWithdrawn ReconciliationNoticeStatus = "withdrawn"
)

// ReconciliationNotice is the record of a reconciliation notice and its current status.
type ReconciliationNotice struct {
	Code        string
	Title       string
	Approved    bool
	Channel     string
	Tags        []string
	VendorID    string
	ExternalRef string
	Checksum    string
	Visible     bool
	UnitPrice   float64
	GraceDays   int
	Status      ReconciliationNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationNotice) IsTerminal() bool {
	switch r.Status {
	case ReconciliationNoticeStatusWithdrawn:
		return true
	}
	return false
}

func (r *ReconciliationNotice) CanMoveTo(next ReconciliationNoticeStatus) bool {
	switch r.Status {
	case ReconciliationNoticeStatusProposed:
		switch next {
		case ReconciliationNoticeStatusApproved, ReconciliationNoticeStatusWithdrawn:
			return true
		}
		return false
	case ReconciliationNoticeStatusApproved:
		return next == ReconciliationNoticeStatusRejected || next == ReconciliationNoticeStatusWithdrawn
	case ReconciliationNoticeStatusRejected:
		switch next {
		case ReconciliationNoticeStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationNotice) MoveTo(next ReconciliationNoticeStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation notice %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationNotice) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Title)
}

func (r *ReconciliationNotice) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *ReconciliationNotice) NetLoad() float64 {
	return math.Round(r.UnitPrice*float64(r.GraceDays)*100) / 100
}

func (r *ReconciliationNotice) Copy() *ReconciliationNotice {
	return &ReconciliationNotice{
		Code:        r.Code,
		Title:       r.Title,
		Approved:    r.Approved,
		Channel:     r.Channel,
		Tags:        r.Tags,
		VendorID:    r.VendorID,
		ExternalRef: r.ExternalRef,
		Checksum:    r.Checksum,
		Visible:     r.Visible,
		UnitPrice:   r.UnitPrice,
		GraceDays:   r.GraceDays,
		Status:      r.Status,
	}
}

func (r *ReconciliationNotice) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewReconciliationNotice starts a reconciliation notice in status proposed.
func NewReconciliationNotice(code string, title string) *ReconciliationNotice {
	return &ReconciliationNotice{
		Code:        code,
		Title:       title,
		Approved:    false,
		Channel:     "",
		Tags:        []string{},
		VendorID:    "",
		ExternalRef: "",
		Checksum:    "",
		Visible:     false,
		UnitPrice:   0.0,
		GraceDays:   0,
		Status:      ReconciliationNoticeStatusProposed,
	}
}

// ReconciliationNoticeRule is a rule a reconciliation notice must pass. Check returns its problems, or none.
type ReconciliationNoticeRule interface {
	Check(item *ReconciliationNotice) []string
}

type ReconciliationNoticeApprovedGuardRule struct {
	Limit float64
}

var _ ReconciliationNoticeRule = (*ReconciliationNoticeApprovedGuardRule)(nil)

func (r *ReconciliationNoticeApprovedGuardRule) Check(item *ReconciliationNotice) []string {
	if item.Approved && item.UnitPrice > r.Limit {
		return []string{fmt.Sprintf("unit price %v exceeds %v while approved", item.UnitPrice, r.Limit)}
	}
	return []string{}
}

type ReconciliationNoticeChannelLengthRule struct {
	MaxLength int
}

var _ ReconciliationNoticeRule = (*ReconciliationNoticeChannelLengthRule)(nil)

func (r *ReconciliationNoticeChannelLengthRule) Check(item *ReconciliationNotice) []string {
	size := len(item.Channel)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationNoticeRequiredChannelRule struct {
	Message string
}

var _ ReconciliationNoticeRule = (*ReconciliationNoticeRequiredChannelRule)(nil)

func (r *ReconciliationNoticeRequiredChannelRule) Check(item *ReconciliationNotice) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// ReconciliationNoticeValidator runs every rule of a reconciliation notice.
type ReconciliationNoticeValidator struct {
	Rules []ReconciliationNoticeRule
}

func (r *ReconciliationNoticeValidator) Validate(item *ReconciliationNotice) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationNoticeValidator) RequireValid(item *ReconciliationNotice) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationNoticeValidator) ValidateAll(items []*ReconciliationNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationNoticeValidator() *ReconciliationNoticeValidator {
	return &ReconciliationNoticeValidator{
		Rules: []ReconciliationNoticeRule{
			&ReconciliationNoticeApprovedGuardRule{Limit: 2.5},
			&ReconciliationNoticeChannelLengthRule{MaxLength: 86400},
			&ReconciliationNoticeRequiredChannelRule{Message: "reconciliation notice needs a value"},
		},
	}
}

// ReconciliationNoticeStore keeps reconciliation notices by code.
type ReconciliationNoticeStore interface {
	Find(code string) (*ReconciliationNotice, bool)
	Save(item *ReconciliationNotice)
	Remove(code string) bool
	List() []*ReconciliationNotice
}

// MemoryReconciliationNoticeStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationNoticeStore struct {
	Items map[string]*ReconciliationNotice
	Order []string
}

var _ ReconciliationNoticeStore = (*MemoryReconciliationNoticeStore)(nil)

func (m *MemoryReconciliationNoticeStore) Find(code string) (*ReconciliationNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationNoticeStore) Save(item *ReconciliationNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationNoticeStore) Remove(code string) bool {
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

func (m *MemoryReconciliationNoticeStore) List() []*ReconciliationNotice {
	out := []*ReconciliationNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationNoticeStore() ReconciliationNoticeStore {
	return &MemoryReconciliationNoticeStore{Items: map[string]*ReconciliationNotice{}, Order: []string{}}
}

// CachedReconciliationNoticeStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationNoticeStore struct {
	Inner  ReconciliationNoticeStore
	Cache  *cache.TTLCache[*ReconciliationNotice]
	Hits   int
	Misses int
}

var _ ReconciliationNoticeStore = (*CachedReconciliationNoticeStore)(nil)

func (c *CachedReconciliationNoticeStore) Find(code string) (*ReconciliationNotice, bool) {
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

func (c *CachedReconciliationNoticeStore) Save(item *ReconciliationNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationNoticeStore) List() []*ReconciliationNotice {
	return c.Inner.List()
}

func NewCachedReconciliationNoticeStore(inner ReconciliationNoticeStore, ttl int, clockValue clock.Clock) ReconciliationNoticeStore {
	return &CachedReconciliationNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationNotice](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationNoticeQuery selects reconciliation notices. Empty fields match all.
type ReconciliationNoticeQuery struct {
	Channel      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (r *ReconciliationNoticeQuery) Matches(item *ReconciliationNotice) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.UnitPrice < r.MinUnitPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationNoticeQuery) Apply(items []*ReconciliationNotice) []*ReconciliationNotice {
	matched := collections.Filter(items, func(candidate *ReconciliationNotice) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationNotices(store ReconciliationNoticeStore, query *ReconciliationNoticeQuery) []*ReconciliationNotice {
	return query.Apply(store.List())
}

// ReconciliationNoticeWorkflow moves reconciliation notices through their life cycle and keeps a journal of
// what it did.
type ReconciliationNoticeWorkflow struct {
	Store     ReconciliationNoticeStore
	Validator *ReconciliationNoticeValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *ReconciliationNoticeWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationNoticeWorkflow) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation notice %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationNoticeStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *ReconciliationNoticeWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation notice %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationNoticeStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *ReconciliationNoticeWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewReconciliationNoticeWorkflow(store ReconciliationNoticeStore, clockValue clock.Clock) *ReconciliationNoticeWorkflow {
	return &ReconciliationNoticeWorkflow{
		Store:     store,
		Validator: DefaultReconciliationNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeReconciliationNoticeCode puts a reconciliation notice code in its canonical RN- form.
func NormalizeReconciliationNoticeCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RN-") {
		return clean
	}
	return fmt.Sprintf("RN-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeReconciliationNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
