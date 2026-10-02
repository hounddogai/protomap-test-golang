package snapshot

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionQuotaStatus where a attribution quota is in its life cycle.
type AttributionQuotaStatus string

const (
	AttributionQuotaStatusPlanned    AttributionQuotaStatus = "planned"
	AttributionQuotaStatusScheduled  AttributionQuotaStatus = "scheduled"
	AttributionQuotaStatusInProgress AttributionQuotaStatus = "in_progress"
	AttributionQuotaStatusCompleted  AttributionQuotaStatus = "completed"
	AttributionQuotaStatusCancelled  AttributionQuotaStatus = "cancelled"
)

// AttributionQuota is the record of a attribution quota and its current status.
type AttributionQuota struct {
	Code         string
	Name         string
	LeadTimeDays int
	Phone        string
	UpdatedAt    int
	Timezone     string
	StoreID      string
	PackSize     int
	Approved     bool
	Country      string
	Reviewer     string
	Status       AttributionQuotaStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionQuota) IsTerminal() bool {
	switch a.Status {
	case AttributionQuotaStatusCancelled:
		return true
	}
	return false
}

func (a *AttributionQuota) CanMoveTo(next AttributionQuotaStatus) bool {
	switch a.Status {
	case AttributionQuotaStatusPlanned:
		switch next {
		case AttributionQuotaStatusScheduled, AttributionQuotaStatusInProgress:
			return true
		}
		return false
	case AttributionQuotaStatusScheduled:
		switch next {
		case AttributionQuotaStatusCompleted:
			return true
		}
		return false
	case AttributionQuotaStatusInProgress:
		switch next {
		case AttributionQuotaStatusCancelled:
			return true
		}
		return false
	case AttributionQuotaStatusCompleted:
		switch next {
		case AttributionQuotaStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionQuota) MoveTo(next AttributionQuotaStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution quota %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (a *AttributionQuota) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AttributionQuota) AdjustedValue() float64 {
	return math.Round((float64(a.UpdatedAt)-float64(a.PackSize))*100) / 100
}

func (a *AttributionQuota) Copy() *AttributionQuota {
	return &AttributionQuota{
		Code:         a.Code,
		Name:         a.Name,
		LeadTimeDays: a.LeadTimeDays,
		Phone:        a.Phone,
		UpdatedAt:    a.UpdatedAt,
		Timezone:     a.Timezone,
		StoreID:      a.StoreID,
		PackSize:     a.PackSize,
		Approved:     a.Approved,
		Country:      a.Country,
		Reviewer:     a.Reviewer,
		Status:       a.Status,
	}
}

func (a *AttributionQuota) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAttributionQuota starts a attribution quota in status planned.
func NewAttributionQuota(code string, name string) *AttributionQuota {
	return &AttributionQuota{
		Code:         code,
		Name:         name,
		LeadTimeDays: 0,
		Phone:        "",
		UpdatedAt:    0,
		Timezone:     "",
		StoreID:      "",
		PackSize:     0,
		Approved:     false,
		Country:      "",
		Reviewer:     "",
		Status:       AttributionQuotaStatusPlanned,
	}
}

// AttributionQuotaRule is a rule a attribution quota must pass. Check returns its problems, or none.
type AttributionQuotaRule interface {
	Check(item *AttributionQuota) []string
}

type AttributionQuotaAllowedTimezoneRule struct {
	Allowed []string
}

var _ AttributionQuotaRule = (*AttributionQuotaAllowedTimezoneRule)(nil)

func (a *AttributionQuotaAllowedTimezoneRule) Check(item *AttributionQuota) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Timezone)) {
		return []string{fmt.Sprintf("timezone %v is expired", item.Timezone)}
	}
	return []string{}
}

type AttributionQuotaPhoneLengthRule struct {
	MaxLength int
}

var _ AttributionQuotaRule = (*AttributionQuotaPhoneLengthRule)(nil)

func (a *AttributionQuotaPhoneLengthRule) Check(item *AttributionQuota) []string {
	size := len(item.Phone)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionQuotaLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ AttributionQuotaRule = (*AttributionQuotaLeadTimeDaysRangeRule)(nil)

func (a *AttributionQuotaLeadTimeDaysRangeRule) Check(item *AttributionQuota) []string {
	value := item.LeadTimeDays
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AttributionQuotaValidator runs every rule of a attribution quota.
type AttributionQuotaValidator struct {
	Rules []AttributionQuotaRule
}

func (a *AttributionQuotaValidator) Validate(item *AttributionQuota) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AttributionQuotaValidator) RequireValid(item *AttributionQuota) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionQuotaValidator) ValidateAll(items []*AttributionQuota) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionQuotaValidator() *AttributionQuotaValidator {
	return &AttributionQuotaValidator{
		Rules: []AttributionQuotaRule{
			&AttributionQuotaAllowedTimezoneRule{Allowed: []string{}},
			&AttributionQuotaPhoneLengthRule{MaxLength: 64},
			&AttributionQuotaLeadTimeDaysRangeRule{Min: 32, Max: 64},
		},
	}
}

// AttributionQuotaStore keeps attribution quotas by code.
type AttributionQuotaStore interface {
	Find(code string) (*AttributionQuota, bool)
	Save(item *AttributionQuota)
	Remove(code string) bool
	List() []*AttributionQuota
}

// MemoryAttributionQuotaStore keeps records in memory, in the order they were first saved.
type MemoryAttributionQuotaStore struct {
	Items map[string]*AttributionQuota
	Order []string
}

var _ AttributionQuotaStore = (*MemoryAttributionQuotaStore)(nil)

func (m *MemoryAttributionQuotaStore) Find(code string) (*AttributionQuota, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionQuotaStore) Save(item *AttributionQuota) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionQuotaStore) Remove(code string) bool {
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

func (m *MemoryAttributionQuotaStore) List() []*AttributionQuota {
	out := []*AttributionQuota{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionQuotaStore() AttributionQuotaStore {
	return &MemoryAttributionQuotaStore{Items: map[string]*AttributionQuota{}, Order: []string{}}
}

// CachedAttributionQuotaStore serves reads from a short-lived cache in front of another store.
type CachedAttributionQuotaStore struct {
	Inner  AttributionQuotaStore
	Cache  *cache.TTLCache[*AttributionQuota]
	Hits   int
	Misses int
}

var _ AttributionQuotaStore = (*CachedAttributionQuotaStore)(nil)

func (c *CachedAttributionQuotaStore) Find(code string) (*AttributionQuota, bool) {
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

func (c *CachedAttributionQuotaStore) Save(item *AttributionQuota) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionQuotaStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionQuotaStore) List() []*AttributionQuota {
	return c.Inner.List()
}

func NewCachedAttributionQuotaStore(inner AttributionQuotaStore, ttl int, clockValue clock.Clock) AttributionQuotaStore {
	return &CachedAttributionQuotaStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionQuota](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionQuotaQuery selects attribution quotas. Empty fields match all.
type AttributionQuotaQuery struct {
	Country      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (a *AttributionQuotaQuery) Matches(item *AttributionQuota) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.UpdatedAt < a.MinUpdatedAt {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionQuotaQuery) Apply(items []*AttributionQuota) []*AttributionQuota {
	matched := collections.Filter(items, func(candidate *AttributionQuota) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionQuotas(store AttributionQuotaStore, query *AttributionQuotaQuery) []*AttributionQuota {
	return query.Apply(store.List())
}

// AttributionQuotaManager moves attribution quotas through their life cycle and keeps a journal of what it
// did.
type AttributionQuotaManager struct {
	Store     AttributionQuotaStore
	Validator *AttributionQuotaValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AttributionQuotaManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionQuotaManager) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution quota %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionQuotaStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AttributionQuotaManager) Complete(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution quota %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionQuotaStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AttributionQuotaManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAttributionQuotaManager(store AttributionQuotaStore, clockValue clock.Clock) *AttributionQuotaManager {
	return &AttributionQuotaManager{
		Store:     store,
		Validator: DefaultAttributionQuotaValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func AttributionQuotaSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeAttributionQuota runs the default retry policy against a probe that succeeds late.
func ProbeAttributionQuota() int {
	policy := retry.DefaultPolicy("attribution-quota")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeAttributionQuotaCode puts a attribution quota code in its canonical AQ- form.
func NormalizeAttributionQuotaCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AQ-") {
		return clean
	}
	return fmt.Sprintf("AQ-%v", strings.ReplaceAll(clean, " ", "-"))
}
