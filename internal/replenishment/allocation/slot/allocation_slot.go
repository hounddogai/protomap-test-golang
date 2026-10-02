// Package slot holds the allocation slot records of replenishment's allocation work, and the rules, stores,
// and calculations around them.
package slot

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AllocationSlotStatus where a allocation slot is in its life cycle.
type AllocationSlotStatus string

const (
	AllocationSlotStatusPlanned    AllocationSlotStatus = "planned"
	AllocationSlotStatusScheduled  AllocationSlotStatus = "scheduled"
	AllocationSlotStatusInProgress AllocationSlotStatus = "in_progress"
	AllocationSlotStatusCompleted  AllocationSlotStatus = "completed"
	AllocationSlotStatusCancelled  AllocationSlotStatus = "cancelled"
)

// AllocationSlot is one allocation slot, with what the planners need to act on it.
type AllocationSlot struct {
	Code         string
	Name         string
	Reviewer     string
	LeadTimeDays int
	Visible      bool
	Status       AllocationSlotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AllocationSlot) IsTerminal() bool {
	switch a.Status {
	case AllocationSlotStatusCancelled:
		return true
	}
	return false
}

func (a *AllocationSlot) CanMoveTo(next AllocationSlotStatus) bool {
	switch a.Status {
	case AllocationSlotStatusPlanned:
		return next == AllocationSlotStatusCompleted || next == AllocationSlotStatusCancelled
	case AllocationSlotStatusScheduled:
		switch next {
		case AllocationSlotStatusCancelled:
			return true
		}
		return false
	case AllocationSlotStatusInProgress:
		switch next {
		case AllocationSlotStatusCompleted, AllocationSlotStatusCancelled:
			return true
		}
		return false
	case AllocationSlotStatusCompleted:
		switch next {
		case AllocationSlotStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AllocationSlot) MoveTo(next AllocationSlotStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("allocation slot %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AllocationSlot) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AllocationSlot) MeasuredValue() float64 {
	return float64(a.LeadTimeDays)
}

func (a *AllocationSlot) Copy() *AllocationSlot {
	return &AllocationSlot{
		Code:         a.Code,
		Name:         a.Name,
		Reviewer:     a.Reviewer,
		LeadTimeDays: a.LeadTimeDays,
		Visible:      a.Visible,
		Status:       a.Status,
	}
}

func (a *AllocationSlot) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAllocationSlot starts a allocation slot in status planned.
func NewAllocationSlot(code string, name string) *AllocationSlot {
	return &AllocationSlot{
		Code:         code,
		Name:         name,
		Reviewer:     "",
		LeadTimeDays: 0,
		Visible:      false,
		Status:       AllocationSlotStatusPlanned,
	}
}

// AllocationSlotRule is a rule a allocation slot must pass. Check returns its problems, or none.
type AllocationSlotRule interface {
	Check(item *AllocationSlot) []string
}

type AllocationSlotNameLengthRule struct {
	MaxLength int
}

var _ AllocationSlotRule = (*AllocationSlotNameLengthRule)(nil)

func (a *AllocationSlotNameLengthRule) Check(item *AllocationSlot) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationSlotAllowedNameRule struct {
	Allowed []string
}

var _ AllocationSlotRule = (*AllocationSlotAllowedNameRule)(nil)

func (a *AllocationSlotAllowedNameRule) Check(item *AllocationSlot) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type AllocationSlotCodeLengthRule struct {
	MaxLength int
}

var _ AllocationSlotRule = (*AllocationSlotCodeLengthRule)(nil)

func (a *AllocationSlotCodeLengthRule) Check(item *AllocationSlot) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AllocationSlotRequiredCodeRule struct {
	Message string
}

var _ AllocationSlotRule = (*AllocationSlotRequiredCodeRule)(nil)

func (a *AllocationSlotRequiredCodeRule) Check(item *AllocationSlot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AllocationSlotValidator runs every rule of a allocation slot.
type AllocationSlotValidator struct {
	Rules []AllocationSlotRule
}

func (a *AllocationSlotValidator) Validate(item *AllocationSlot) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AllocationSlotValidator) RequireValid(item *AllocationSlot) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AllocationSlotValidator) ValidateAll(items []*AllocationSlot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAllocationSlotValidator() *AllocationSlotValidator {
	return &AllocationSlotValidator{
		Rules: []AllocationSlotRule{
			&AllocationSlotNameLengthRule{MaxLength: 32},
			&AllocationSlotAllowedNameRule{Allowed: []string{}},
			&AllocationSlotCodeLengthRule{MaxLength: 32},
			&AllocationSlotRequiredCodeRule{Message: "allocation slot needs an entry"},
		},
	}
}

// AllocationSlotStore keeps allocation slots by code.
type AllocationSlotStore interface {
	Find(code string) (*AllocationSlot, bool)
	Save(item *AllocationSlot)
	Remove(code string) bool
	List() []*AllocationSlot
}

// MemoryAllocationSlotStore keeps records in memory, in the order they were first saved.
type MemoryAllocationSlotStore struct {
	Items map[string]*AllocationSlot
	Order []string
}

var _ AllocationSlotStore = (*MemoryAllocationSlotStore)(nil)

func (m *MemoryAllocationSlotStore) Find(code string) (*AllocationSlot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAllocationSlotStore) Save(item *AllocationSlot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAllocationSlotStore) Remove(code string) bool {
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

func (m *MemoryAllocationSlotStore) List() []*AllocationSlot {
	out := []*AllocationSlot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAllocationSlotStore() AllocationSlotStore {
	return &MemoryAllocationSlotStore{Items: map[string]*AllocationSlot{}, Order: []string{}}
}

// CachedAllocationSlotStore serves reads from a short-lived cache in front of another store.
type CachedAllocationSlotStore struct {
	Inner  AllocationSlotStore
	Cache  *cache.TTLCache[*AllocationSlot]
	Hits   int
	Misses int
}

var _ AllocationSlotStore = (*CachedAllocationSlotStore)(nil)

func (c *CachedAllocationSlotStore) Find(code string) (*AllocationSlot, bool) {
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

func (c *CachedAllocationSlotStore) Save(item *AllocationSlot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAllocationSlotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAllocationSlotStore) List() []*AllocationSlot {
	return c.Inner.List()
}

func NewCachedAllocationSlotStore(inner AllocationSlotStore, ttl int, clockValue clock.Clock) AllocationSlotStore {
	return &CachedAllocationSlotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AllocationSlot](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AllocationSlotQuery selects allocation slots. Empty fields match all.
type AllocationSlotQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (a *AllocationSlotQuery) Matches(item *AllocationSlot) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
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

func (a *AllocationSlotQuery) Apply(items []*AllocationSlot) []*AllocationSlot {
	matched := collections.Filter(items, func(candidate *AllocationSlot) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAllocationSlots(store AllocationSlotStore, query *AllocationSlotQuery) []*AllocationSlot {
	return query.Apply(store.List())
}

// AllocationSlotView how screens and exports show a allocation slot.
type AllocationSlotView struct {
	Code             string
	Name             string
	Reviewer         string
	LeadTimeDaysText string
	VisibleText      string
	StatusLabel      string
}

func ToAllocationSlotView(item *AllocationSlot) *AllocationSlotView {
	return &AllocationSlotView{
		Code:             text.Truncate(item.Code, 64),
		Name:             text.Truncate(item.Name, 40),
		Reviewer:         item.Reviewer,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		VisibleText:      fmt.Sprintf("%v", item.Visible),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAllocationSlotViews(items []*AllocationSlot) []*AllocationSlotView {
	views := []*AllocationSlotView{}
	for _, item := range items {
		views = append(views, ToAllocationSlotView(item))
	}
	return views
}

func SumAllocationSlotView(view *AllocationSlotView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// ClassifyAllocationSlot names the band a allocation slot score falls in.
func ClassifyAllocationSlot(score float64) string {
	if score < 22.6 {
		return "medium"
	}
	if score < 25.9 {
		return "watch"
	}
	return "critical"
}

// NormalizeAllocationSlotCode puts a allocation slot code in its canonical AS- form.
func NormalizeAllocationSlotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AS-") {
		return clean
	}
	return fmt.Sprintf("AS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeAllocationSlot runs the default retry policy against a probe that succeeds late.
func ProbeAllocationSlot() int {
	policy := retry.DefaultPolicy("allocation-slot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// AllocationSlotBudgetFit counts how many amounts fit in a budget of 83618.0, in order.
func AllocationSlotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 83618.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
