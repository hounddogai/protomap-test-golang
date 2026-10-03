// Package audit holds the allocation audit records of replenishment's allocation work, and the rules, stores,
// and calculations around them.
package audit

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationAuditStatus where a allocation audit is in its life cycle.
type AllocationAuditStatus string

const (
	AllocationAuditStatusPlanned    AllocationAuditStatus = "planned"
	AllocationAuditStatusScheduled  AllocationAuditStatus = "scheduled"
	AllocationAuditStatusInProgress AllocationAuditStatus = "in_progress"
	AllocationAuditStatusCompleted  AllocationAuditStatus = "completed"
	AllocationAuditStatusCancelled  AllocationAuditStatus = "cancelled"
)

// AllocationAudit is the record of a allocation audit and its current status.
type AllocationAudit struct {
	Code            string
	Title           string
	DurationMinutes int
	Country         string
	OwnerID         string
	ExpiresAt       int
	WindowDays      int
	Ratio           float64
	LeadTimeDays    int
	PromoCode       string
	Description     string
	Status          AllocationAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationAudit) IsTerminal() bool {
	switch a.Status {
	case AllocationAuditStatusCancelled:
		return true
	}
	return false
}

func (a *AllocationAudit) CanMoveTo(next AllocationAuditStatus) bool {
	switch a.Status {
	case AllocationAuditStatusPlanned:
		switch next {
		case AllocationAuditStatusScheduled:
			return true
		}
		return false
	case AllocationAuditStatusScheduled:
		return next == AllocationAuditStatusInProgress
	case AllocationAuditStatusInProgress:
		return next == AllocationAuditStatusCancelled
	case AllocationAuditStatusCompleted:
		switch next {
		case AllocationAuditStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationAudit) MoveTo(next AllocationAuditStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation audit %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (a *AllocationAudit) Label() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Title)
}

func (a *AllocationAudit) AdjustedValue() float64 {
	return math.Round((float64(a.ExpiresAt)+float64(a.WindowDays))*100) / 100
}

func (a *AllocationAudit) Copy() *AllocationAudit {
	return &AllocationAudit{
		Code:            a.Code,
		Title:           a.Title,
		DurationMinutes: a.DurationMinutes,
		Country:         a.Country,
		OwnerID:         a.OwnerID,
		ExpiresAt:       a.ExpiresAt,
		WindowDays:      a.WindowDays,
		Ratio:           a.Ratio,
		LeadTimeDays:    a.LeadTimeDays,
		PromoCode:       a.PromoCode,
		Description:     a.Description,
		Status:          a.Status,
	}
}

func (a *AllocationAudit) GroupKey() string {
	return text.Normalize(a.Country)
}

// NewAllocationAudit starts a allocation audit in status planned.
func NewAllocationAudit(code string, title string) *AllocationAudit {
	return &AllocationAudit{
		Code:            code,
		Title:           title,
		DurationMinutes: 0,
		Country:         "",
		OwnerID:         "",
		ExpiresAt:       0,
		WindowDays:      0,
		Ratio:           0.0,
		LeadTimeDays:    0,
		PromoCode:       "",
		Description:     "",
		Status:          AllocationAuditStatusPlanned,
	}
}

// AllocationAuditRule is a rule a allocation audit must pass. Check returns its problems, or none.
type AllocationAuditRule interface {
	Check(item *AllocationAudit) []string
}

type AllocationAuditExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ AllocationAuditRule = (*AllocationAuditExpiresAtRangeRule)(nil)

func (a *AllocationAuditExpiresAtRangeRule) Check(item *AllocationAudit) []string {
	value := item.ExpiresAt
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AllocationAuditCodePrefixRule struct {
	Prefix string
}

var _ AllocationAuditRule = (*AllocationAuditCodePrefixRule)(nil)

func (a *AllocationAuditCodePrefixRule) Check(item *AllocationAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AllocationAuditCountryLengthRule struct {
	MaxLength int
}

var _ AllocationAuditRule = (*AllocationAuditCountryLengthRule)(nil)

func (a *AllocationAuditCountryLengthRule) Check(item *AllocationAudit) []string {
	size := len(item.Country)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationAuditRequiredTitleRule struct {
	Message string
}

var _ AllocationAuditRule = (*AllocationAuditRequiredTitleRule)(nil)

func (a *AllocationAuditRequiredTitleRule) Check(item *AllocationAudit) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AllocationAuditCodeLengthRule struct {
	MaxLength int
}

var _ AllocationAuditRule = (*AllocationAuditCodeLengthRule)(nil)

func (a *AllocationAuditCodeLengthRule) Check(item *AllocationAudit) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationAuditDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ AllocationAuditRule = (*AllocationAuditDurationMinutesRangeRule)(nil)

func (a *AllocationAuditDurationMinutesRangeRule) Check(item *AllocationAudit) []string {
	value := item.DurationMinutes
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("duration minutes %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AllocationAuditValidator runs every rule of a allocation audit.
type AllocationAuditValidator struct {
	Rules []AllocationAuditRule
}

func (a *AllocationAuditValidator) Validate(item *AllocationAudit) []string {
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

func (a *AllocationAuditValidator) RequireValid(item *AllocationAudit) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationAuditValidator) ValidateAll(items []*AllocationAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationAuditValidator() *AllocationAuditValidator {
	return &AllocationAuditValidator{
		Rules: []AllocationAuditRule{
			&AllocationAuditExpiresAtRangeRule{Min: 120, Max: 255},
			&AllocationAuditCodePrefixRule{Prefix: "X"},
			&AllocationAuditCountryLengthRule{MaxLength: 86400},
			&AllocationAuditRequiredTitleRule{Message: "allocation audit needs this field"},
			&AllocationAuditCodeLengthRule{MaxLength: 64},
			&AllocationAuditDurationMinutesRangeRule{Min: 16, Max: 86400},
		},
	}
}

// AllocationAuditStore keeps allocation audits by code.
type AllocationAuditStore interface {
	Find(code string) (*AllocationAudit, bool)
	Save(item *AllocationAudit)
	Remove(code string) bool
	List() []*AllocationAudit
}

// MemoryAllocationAuditStore keeps records in memory, in the order they were first saved.
type MemoryAllocationAuditStore struct {
	Items map[string]*AllocationAudit
	Order []string
}

var _ AllocationAuditStore = (*MemoryAllocationAuditStore)(nil)

func (m *MemoryAllocationAuditStore) Find(code string) (*AllocationAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationAuditStore) Save(item *AllocationAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationAuditStore) Remove(code string) bool {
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

func (m *MemoryAllocationAuditStore) List() []*AllocationAudit {
	out := []*AllocationAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationAuditStore() AllocationAuditStore {
	return &MemoryAllocationAuditStore{Items: map[string]*AllocationAudit{}, Order: []string{}}
}

// CachedAllocationAuditStore serves reads from a short-lived cache in front of another store.
type CachedAllocationAuditStore struct {
	Inner  AllocationAuditStore
	Cache  *cache.TTLCache[*AllocationAudit]
	Hits   int
	Misses int
}

var _ AllocationAuditStore = (*CachedAllocationAuditStore)(nil)

func (c *CachedAllocationAuditStore) Find(code string) (*AllocationAudit, bool) {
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

func (c *CachedAllocationAuditStore) Save(item *AllocationAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationAuditStore) List() []*AllocationAudit {
	return c.Inner.List()
}

func NewCachedAllocationAuditStore(inner AllocationAuditStore, ttl int, clockValue clock.Clock) AllocationAuditStore {
	return &CachedAllocationAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationAudit](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationAuditQuery selects allocation audits. Empty fields match all.
type AllocationAuditQuery struct {
	Country         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (a *AllocationAuditQuery) Matches(item *AllocationAudit) bool {
	if a.Country != "" && text.Normalize(item.Country) != text.Normalize(a.Country) {
		return false
	}
	if item.LeadTimeDays < a.MinLeadTimeDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AllocationAuditQuery) Apply(items []*AllocationAudit) []*AllocationAudit {
	matched := collections.Filter(items, func(candidate *AllocationAudit) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationAudits(store AllocationAuditStore, query *AllocationAuditQuery) []*AllocationAudit {
	return query.Apply(store.List())
}

// AllocationAuditReport totals of allocation audits by country.
type AllocationAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AllocationAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AllocationAuditReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAllocationAuditReport(title string, items []*AllocationAudit, clockValue clock.Clock) *AllocationAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &AllocationAuditReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AllocationAuditWorkflow moves allocation audits through their life cycle and keeps a journal of what it
// did.
type AllocationAuditWorkflow struct {
	Store     AllocationAuditStore
	Validator *AllocationAuditValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AllocationAuditWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AllocationAuditWorkflow) Advance(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation audit %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AllocationAuditStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AllocationAuditWorkflow) Settle(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("allocation audit %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AllocationAuditStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AllocationAuditWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewAllocationAuditWorkflow(store AllocationAuditStore, clockValue clock.Clock) *AllocationAuditWorkflow {
	return &AllocationAuditWorkflow{
		Store:     store,
		Validator: DefaultAllocationAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeAllocationAuditCode puts a allocation audit code in its canonical AA- form.
func NormalizeAllocationAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AA-") {
		return clean
	}
	return fmt.Sprintf("AA-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAllocationAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
