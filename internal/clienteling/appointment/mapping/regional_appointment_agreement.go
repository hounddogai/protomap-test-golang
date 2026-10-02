package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalAppointmentAgreementStatus where a regional appointment agreement is in its life cycle.
type RegionalAppointmentAgreementStatus string

const (
	RegionalAppointmentAgreementStatusPlanned    RegionalAppointmentAgreementStatus = "planned"
	RegionalAppointmentAgreementStatusScheduled  RegionalAppointmentAgreementStatus = "scheduled"
	RegionalAppointmentAgreementStatusInProgress RegionalAppointmentAgreementStatus = "in_progress"
	RegionalAppointmentAgreementStatusCompleted  RegionalAppointmentAgreementStatus = "completed"
	RegionalAppointmentAgreementStatusCancelled  RegionalAppointmentAgreementStatus = "cancelled"
)

// RegionalAppointmentAgreement is the record of a regional appointment agreement and its current status.
type RegionalAppointmentAgreement struct {
	Code       string
	Label      string
	Discount   float64
	EndsAt     int
	Sequence   int
	Minimum    float64
	BasketSize int
	Currency   string
	MarginRate float64
	Status     RegionalAppointmentAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalAppointmentAgreement) IsTerminal() bool {
	switch r.Status {
	case RegionalAppointmentAgreementStatusCancelled:
		return true
	}
	return false
}

func (r *RegionalAppointmentAgreement) CanMoveTo(next RegionalAppointmentAgreementStatus) bool {
	switch r.Status {
	case RegionalAppointmentAgreementStatusPlanned:
		return next == RegionalAppointmentAgreementStatusInProgress || next == RegionalAppointmentAgreementStatusCompleted
	case RegionalAppointmentAgreementStatusScheduled:
		switch next {
		case RegionalAppointmentAgreementStatusInProgress, RegionalAppointmentAgreementStatusCancelled:
			return true
		}
		return false
	case RegionalAppointmentAgreementStatusInProgress:
		switch next {
		case RegionalAppointmentAgreementStatusCompleted:
			return true
		}
		return false
	case RegionalAppointmentAgreementStatusCompleted:
		return next == RegionalAppointmentAgreementStatusCancelled
	}
	return false
}

func (r *RegionalAppointmentAgreement) MoveTo(next RegionalAppointmentAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional appointment agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalAppointmentAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional appointment agreement", r.Code)
}

func (r *RegionalAppointmentAgreement) EffectiveVolume() float64 {
	return math.Round((r.Minimum-r.MarginRate)*100) / 100
}

func (r *RegionalAppointmentAgreement) Copy() *RegionalAppointmentAgreement {
	return &RegionalAppointmentAgreement{
		Code:       r.Code,
		Label:      r.Label,
		Discount:   r.Discount,
		EndsAt:     r.EndsAt,
		Sequence:   r.Sequence,
		Minimum:    r.Minimum,
		BasketSize: r.BasketSize,
		Currency:   r.Currency,
		MarginRate: r.MarginRate,
		Status:     r.Status,
	}
}

func (r *RegionalAppointmentAgreement) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalAppointmentAgreement starts a regional appointment agreement in status planned.
func NewRegionalAppointmentAgreement(code string, label string) *RegionalAppointmentAgreement {
	return &RegionalAppointmentAgreement{
		Code:       code,
		Label:      label,
		Discount:   0.0,
		EndsAt:     0,
		Sequence:   0,
		Minimum:    0.0,
		BasketSize: 0,
		Currency:   "",
		MarginRate: 0.0,
		Status:     RegionalAppointmentAgreementStatusPlanned,
	}
}

// RegionalAppointmentAgreementRule is a rule a regional appointment agreement must pass. Check returns its
// problems, or none.
type RegionalAppointmentAgreementRule interface {
	Check(item *RegionalAppointmentAgreement) []string
}

type RegionalAppointmentAgreementCodeLengthRule struct {
	MaxLength int
}

var _ RegionalAppointmentAgreementRule = (*RegionalAppointmentAgreementCodeLengthRule)(nil)

func (r *RegionalAppointmentAgreementCodeLengthRule) Check(item *RegionalAppointmentAgreement) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalAppointmentAgreementCodePrefixRule struct {
	Prefix string
}

var _ RegionalAppointmentAgreementRule = (*RegionalAppointmentAgreementCodePrefixRule)(nil)

func (r *RegionalAppointmentAgreementCodePrefixRule) Check(item *RegionalAppointmentAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalAppointmentAgreementLabelLengthRule struct {
	MaxLength int
}

var _ RegionalAppointmentAgreementRule = (*RegionalAppointmentAgreementLabelLengthRule)(nil)

func (r *RegionalAppointmentAgreementLabelLengthRule) Check(item *RegionalAppointmentAgreement) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalAppointmentAgreementValidator runs every rule of a regional appointment agreement.
type RegionalAppointmentAgreementValidator struct {
	Rules []RegionalAppointmentAgreementRule
}

func (r *RegionalAppointmentAgreementValidator) Validate(item *RegionalAppointmentAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalAppointmentAgreementValidator) RequireValid(item *RegionalAppointmentAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalAppointmentAgreementValidator) ValidateAll(items []*RegionalAppointmentAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalAppointmentAgreementValidator() *RegionalAppointmentAgreementValidator {
	return &RegionalAppointmentAgreementValidator{
		Rules: []RegionalAppointmentAgreementRule{
			&RegionalAppointmentAgreementCodeLengthRule{MaxLength: 3600},
			&RegionalAppointmentAgreementCodePrefixRule{Prefix: "ACM"},
			&RegionalAppointmentAgreementLabelLengthRule{MaxLength: 80},
		},
	}
}

// RegionalAppointmentAgreementStore keeps regional appointment agreements by code.
type RegionalAppointmentAgreementStore interface {
	Find(code string) (*RegionalAppointmentAgreement, bool)
	Save(item *RegionalAppointmentAgreement)
	Remove(code string) bool
	List() []*RegionalAppointmentAgreement
}

// MemoryRegionalAppointmentAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRegionalAppointmentAgreementStore struct {
	Items map[string]*RegionalAppointmentAgreement
	Order []string
}

var _ RegionalAppointmentAgreementStore = (*MemoryRegionalAppointmentAgreementStore)(nil)

func (m *MemoryRegionalAppointmentAgreementStore) Find(code string) (*RegionalAppointmentAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalAppointmentAgreementStore) Save(item *RegionalAppointmentAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalAppointmentAgreementStore) Remove(code string) bool {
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

func (m *MemoryRegionalAppointmentAgreementStore) List() []*RegionalAppointmentAgreement {
	out := []*RegionalAppointmentAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalAppointmentAgreementStore() RegionalAppointmentAgreementStore {
	return &MemoryRegionalAppointmentAgreementStore{
		Items: map[string]*RegionalAppointmentAgreement{},
		Order: []string{},
	}
}

// CachedRegionalAppointmentAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRegionalAppointmentAgreementStore struct {
	Inner  RegionalAppointmentAgreementStore
	Cache  *cache.TTLCache[*RegionalAppointmentAgreement]
	Hits   int
	Misses int
}

var _ RegionalAppointmentAgreementStore = (*CachedRegionalAppointmentAgreementStore)(nil)

func (c *CachedRegionalAppointmentAgreementStore) Find(code string) (*RegionalAppointmentAgreement, bool) {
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

func (c *CachedRegionalAppointmentAgreementStore) Save(item *RegionalAppointmentAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalAppointmentAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalAppointmentAgreementStore) List() []*RegionalAppointmentAgreement {
	return c.Inner.List()
}

func NewCachedRegionalAppointmentAgreementStore(inner RegionalAppointmentAgreementStore, ttl int, clockValue clock.Clock) RegionalAppointmentAgreementStore {
	return &CachedRegionalAppointmentAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalAppointmentAgreement](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalAppointmentAgreementQuery selects regional appointment agreements. Empty fields match all.
type RegionalAppointmentAgreementQuery struct {
	Label         string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *RegionalAppointmentAgreementQuery) Matches(item *RegionalAppointmentAgreement) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalAppointmentAgreementQuery) Apply(items []*RegionalAppointmentAgreement) []*RegionalAppointmentAgreement {
	matched := collections.Filter(items, func(candidate *RegionalAppointmentAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalAppointmentAgreements(store RegionalAppointmentAgreementStore, query *RegionalAppointmentAgreementQuery) []*RegionalAppointmentAgreement {
	return query.Apply(store.List())
}

// RegionalAppointmentAgreementDesk moves regional appointment agreements through their life cycle and keeps a
// journal of what it did.
type RegionalAppointmentAgreementDesk struct {
	Store     RegionalAppointmentAgreementStore
	Validator *RegionalAppointmentAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalAppointmentAgreementDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalAppointmentAgreementDesk) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional appointment agreement %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalAppointmentAgreementStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RegionalAppointmentAgreementDesk) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional appointment agreement %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalAppointmentAgreementStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RegionalAppointmentAgreementDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewRegionalAppointmentAgreementDesk(store RegionalAppointmentAgreementStore, clockValue clock.Clock) *RegionalAppointmentAgreementDesk {
	return &RegionalAppointmentAgreementDesk{
		Store:     store,
		Validator: DefaultRegionalAppointmentAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// RegionalAppointmentAgreementBudgetFit counts how many amounts fit in a budget of 62997.0, in order.
func RegionalAppointmentAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 62997.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalAppointmentAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func RegionalAppointmentAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
