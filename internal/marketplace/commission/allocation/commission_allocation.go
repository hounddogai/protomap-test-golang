// Package allocation holds the commission allocation records of marketplace's commission work, and the rules,
// stores, and calculations around them.
package allocation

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

// CommissionAllocationStatus where a commission allocation is in its life cycle.
type CommissionAllocationStatus string

const (
	CommissionAllocationStatusOpen     CommissionAllocationStatus = "open"
	CommissionAllocationStatusInReview CommissionAllocationStatus = "in_review"
	CommissionAllocationStatusResolved CommissionAllocationStatus = "resolved"
	CommissionAllocationStatusReopened CommissionAllocationStatus = "reopened"
	CommissionAllocationStatusArchived CommissionAllocationStatus = "archived"
)

// CommissionAllocation is one commission allocation, with what the planners need to act on it.
type CommissionAllocation struct {
	Code         string
	Name         string
	ExternalRef  string
	Quantity     int
	ExpiresAt    int
	Attempts     int
	ContactEmail string
	WindowDays   int
	Status       CommissionAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionAllocation) IsTerminal() bool {
	switch c.Status {
	case CommissionAllocationStatusArchived:
		return true
	}
	return false
}

func (c *CommissionAllocation) CanMoveTo(next CommissionAllocationStatus) bool {
	switch c.Status {
	case CommissionAllocationStatusOpen:
		switch next {
		case CommissionAllocationStatusReopened:
			return true
		}
		return false
	case CommissionAllocationStatusInReview:
		switch next {
		case CommissionAllocationStatusResolved, CommissionAllocationStatusArchived:
			return true
		}
		return false
	case CommissionAllocationStatusResolved:
		return next == CommissionAllocationStatusReopened || next == CommissionAllocationStatusArchived
	case CommissionAllocationStatusReopened:
		switch next {
		case CommissionAllocationStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *CommissionAllocation) MoveTo(next CommissionAllocationStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission allocation %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CommissionAllocation) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *CommissionAllocation) AdjustedExposure() float64 {
	return math.Round(float64(c.Quantity)*float64(c.WindowDays)*100) / 100
}

func (c *CommissionAllocation) Copy() *CommissionAllocation {
	return &CommissionAllocation{
		Code:         c.Code,
		Name:         c.Name,
		ExternalRef:  c.ExternalRef,
		Quantity:     c.Quantity,
		ExpiresAt:    c.ExpiresAt,
		Attempts:     c.Attempts,
		ContactEmail: c.ContactEmail,
		WindowDays:   c.WindowDays,
		Status:       c.Status,
	}
}

func (c *CommissionAllocation) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionAllocation starts a commission allocation in status open.
func NewCommissionAllocation(code string, name string) *CommissionAllocation {
	return &CommissionAllocation{
		Code:         code,
		Name:         name,
		ExternalRef:  "",
		Quantity:     0,
		ExpiresAt:    0,
		Attempts:     0,
		ContactEmail: "",
		WindowDays:   0,
		Status:       CommissionAllocationStatusOpen,
	}
}

// CommissionAllocationRule is a rule a commission allocation must pass. Check returns its problems, or none.
type CommissionAllocationRule interface {
	Check(item *CommissionAllocation) []string
}

type CommissionAllocationRequiredNameRule struct {
	Message string
}

var _ CommissionAllocationRule = (*CommissionAllocationRequiredNameRule)(nil)

func (c *CommissionAllocationRequiredNameRule) Check(item *CommissionAllocation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionAllocationWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ CommissionAllocationRule = (*CommissionAllocationWindowDaysRangeRule)(nil)

func (c *CommissionAllocationWindowDaysRangeRule) Check(item *CommissionAllocation) []string {
	value := item.WindowDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionAllocationContactEmailLengthRule struct {
	MaxLength int
}

var _ CommissionAllocationRule = (*CommissionAllocationContactEmailLengthRule)(nil)

func (c *CommissionAllocationContactEmailLengthRule) Check(item *CommissionAllocation) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionAllocationRequiredContactEmailRule struct {
	Message string
}

var _ CommissionAllocationRule = (*CommissionAllocationRequiredContactEmailRule)(nil)

func (c *CommissionAllocationRequiredContactEmailRule) Check(item *CommissionAllocation) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionAllocationValidator runs every rule of a commission allocation.
type CommissionAllocationValidator struct {
	Rules []CommissionAllocationRule
}

func (c *CommissionAllocationValidator) Validate(item *CommissionAllocation) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionAllocationValidator) RequireValid(item *CommissionAllocation) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionAllocationValidator) ValidateAll(items []*CommissionAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionAllocationValidator() *CommissionAllocationValidator {
	return &CommissionAllocationValidator{
		Rules: []CommissionAllocationRule{
			&CommissionAllocationRequiredNameRule{Message: "commission allocation needs an entry"},
			&CommissionAllocationWindowDaysRangeRule{Min: 32, Max: 255},
			&CommissionAllocationContactEmailLengthRule{MaxLength: 86400},
			&CommissionAllocationRequiredContactEmailRule{Message: "commission allocation needs an entry"},
		},
	}
}

// CommissionAllocationStore keeps commission allocations by code.
type CommissionAllocationStore interface {
	Find(code string) (*CommissionAllocation, bool)
	Save(item *CommissionAllocation)
	Remove(code string) bool
	List() []*CommissionAllocation
}

// MemoryCommissionAllocationStore keeps records in memory, in the order they were first saved.
type MemoryCommissionAllocationStore struct {
	Items map[string]*CommissionAllocation
	Order []string
}

var _ CommissionAllocationStore = (*MemoryCommissionAllocationStore)(nil)

func (m *MemoryCommissionAllocationStore) Find(code string) (*CommissionAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionAllocationStore) Save(item *CommissionAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionAllocationStore) Remove(code string) bool {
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

func (m *MemoryCommissionAllocationStore) List() []*CommissionAllocation {
	out := []*CommissionAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionAllocationStore() CommissionAllocationStore {
	return &MemoryCommissionAllocationStore{Items: map[string]*CommissionAllocation{}, Order: []string{}}
}

// CachedCommissionAllocationStore serves reads from a short-lived cache in front of another store.
type CachedCommissionAllocationStore struct {
	Inner  CommissionAllocationStore
	Cache  *cache.TTLCache[*CommissionAllocation]
	Hits   int
	Misses int
}

var _ CommissionAllocationStore = (*CachedCommissionAllocationStore)(nil)

func (c *CachedCommissionAllocationStore) Find(code string) (*CommissionAllocation, bool) {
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

func (c *CachedCommissionAllocationStore) Save(item *CommissionAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionAllocationStore) List() []*CommissionAllocation {
	return c.Inner.List()
}

func NewCachedCommissionAllocationStore(inner CommissionAllocationStore, ttl int, clockValue clock.Clock) CommissionAllocationStore {
	return &CachedCommissionAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionAllocation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionAllocationQuery selects commission allocations. Empty fields match all.
type CommissionAllocationQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (c *CommissionAllocationQuery) Matches(item *CommissionAllocation) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Attempts < c.MinAttempts {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionAllocationQuery) Apply(items []*CommissionAllocation) []*CommissionAllocation {
	matched := collections.Filter(items, func(candidate *CommissionAllocation) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionAllocations(store CommissionAllocationStore, query *CommissionAllocationQuery) []*CommissionAllocation {
	return query.Apply(store.List())
}

// CommissionAllocationView how screens and exports show a commission allocation.
type CommissionAllocationView struct {
	CodeText     string
	Name         string
	ExternalRef  string
	Quantity     string
	ExpiresAt    string
	AttemptsText string
	ContactEmail string
	WindowDays   string
	StatusLabel  string
}

func ToCommissionAllocationView(item *CommissionAllocation) *CommissionAllocationView {
	return &CommissionAllocationView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 80),
		ExternalRef:  item.ExternalRef,
		Quantity:     strconv.Itoa(item.Quantity),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		AttemptsText: strconv.Itoa(item.Attempts),
		ContactEmail: item.ContactEmail,
		WindowDays:   strconv.Itoa(item.WindowDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionAllocationViews(items []*CommissionAllocation) []*CommissionAllocationView {
	views := []*CommissionAllocationView{}
	for _, item := range items {
		views = append(views, ToCommissionAllocationView(item))
	}
	return views
}

func SumCommissionAllocationView(view *CommissionAllocationView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedExpiresAt) + float64(parsedAttempts), nil
}

// CommissionAllocationReport totals of commission allocations by name.
type CommissionAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionAllocationReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionAllocationReport(title string, items []*CommissionAllocation, clockValue clock.Clock) *CommissionAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &CommissionAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CommissionAllocationDesk moves commission allocations through their life cycle and keeps a journal of what
// it did.
type CommissionAllocationDesk struct {
	Store     CommissionAllocationStore
	Validator *CommissionAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CommissionAllocationDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionAllocationDesk) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission allocation %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionAllocationStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CommissionAllocationDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission allocation %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionAllocationStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CommissionAllocationDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCommissionAllocationDesk(store CommissionAllocationStore, clockValue clock.Clock) *CommissionAllocationDesk {
	return &CommissionAllocationDesk{
		Store:     store,
		Validator: DefaultCommissionAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeCommissionAllocationCode puts a commission allocation code in its canonical CA- form.
func NormalizeCommissionAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CommissionAllocationBudgetFit counts how many amounts fit in a budget of 52333.0, in order.
func CommissionAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 52333.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
