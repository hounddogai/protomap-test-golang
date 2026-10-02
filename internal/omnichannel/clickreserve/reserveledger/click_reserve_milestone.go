package reserveledger

import (
	"fmt"
	"maps"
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

// ClickReserveMilestoneStatus where a click reserve milestone is in its life cycle.
type ClickReserveMilestoneStatus string

const (
	ClickReserveMilestoneStatusRequested ClickReserveMilestoneStatus = "requested"
	ClickReserveMilestoneStatusGranted   ClickReserveMilestoneStatus = "granted"
	ClickReserveMilestoneStatusRevoked   ClickReserveMilestoneStatus = "revoked"
	ClickReserveMilestoneStatusExpired   ClickReserveMilestoneStatus = "expired"
)

// ClickReserveMilestone is one click reserve milestone, with what the planners need to act on it.
type ClickReserveMilestone struct {
	Code        string
	Title       string
	Locale      string
	Reviewer    string
	UpdatedAt   int
	ExternalRef string
	Country     string
	Status      ClickReserveMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveMilestone) IsTerminal() bool {
	switch c.Status {
	case ClickReserveMilestoneStatusExpired:
		return true
	}
	return false
}

func (c *ClickReserveMilestone) CanMoveTo(next ClickReserveMilestoneStatus) bool {
	switch c.Status {
	case ClickReserveMilestoneStatusRequested:
		return next == ClickReserveMilestoneStatusGranted
	case ClickReserveMilestoneStatusGranted:
		switch next {
		case ClickReserveMilestoneStatusRevoked, ClickReserveMilestoneStatusExpired:
			return true
		}
		return false
	case ClickReserveMilestoneStatusRevoked:
		switch next {
		case ClickReserveMilestoneStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveMilestone) MoveTo(next ClickReserveMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveMilestone) Label() string {
	return fmt.Sprintf("%v %v", "click reserve milestone", c.Code)
}

func (c *ClickReserveMilestone) MeasuredValue() float64 {
	return float64(c.UpdatedAt)
}

func (c *ClickReserveMilestone) Copy() *ClickReserveMilestone {
	return &ClickReserveMilestone{
		Code:        c.Code,
		Title:       c.Title,
		Locale:      c.Locale,
		Reviewer:    c.Reviewer,
		UpdatedAt:   c.UpdatedAt,
		ExternalRef: c.ExternalRef,
		Country:     c.Country,
		Status:      c.Status,
	}
}

func (c *ClickReserveMilestone) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewClickReserveMilestone starts a click reserve milestone in status requested.
func NewClickReserveMilestone(code string, title string) *ClickReserveMilestone {
	return &ClickReserveMilestone{
		Code:        code,
		Title:       title,
		Locale:      "",
		Reviewer:    "",
		UpdatedAt:   0,
		ExternalRef: "",
		Country:     "",
		Status:      ClickReserveMilestoneStatusRequested,
	}
}

// ClickReserveMilestoneRule is a rule a click reserve milestone must pass. Check returns its problems, or
// none.
type ClickReserveMilestoneRule interface {
	Check(item *ClickReserveMilestone) []string
}

type ClickReserveMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveMilestoneRule = (*ClickReserveMilestoneCodeLengthRule)(nil)

func (c *ClickReserveMilestoneCodeLengthRule) Check(item *ClickReserveMilestone) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveMilestoneRequiredLocaleRule struct {
	Message string
}

var _ ClickReserveMilestoneRule = (*ClickReserveMilestoneRequiredLocaleRule)(nil)

func (c *ClickReserveMilestoneRequiredLocaleRule) Check(item *ClickReserveMilestone) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ ClickReserveMilestoneRule = (*ClickReserveMilestoneTitleLengthRule)(nil)

func (c *ClickReserveMilestoneTitleLengthRule) Check(item *ClickReserveMilestone) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveMilestoneReviewerLengthRule struct {
	MaxLength int
}

var _ ClickReserveMilestoneRule = (*ClickReserveMilestoneReviewerLengthRule)(nil)

func (c *ClickReserveMilestoneReviewerLengthRule) Check(item *ClickReserveMilestone) []string {
	size := len(item.Reviewer)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveMilestoneRequiredCodeRule struct {
	Message string
}

var _ ClickReserveMilestoneRule = (*ClickReserveMilestoneRequiredCodeRule)(nil)

func (c *ClickReserveMilestoneRequiredCodeRule) Check(item *ClickReserveMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveMilestoneRequiredReviewerRule struct {
	Message string
}

var _ ClickReserveMilestoneRule = (*ClickReserveMilestoneRequiredReviewerRule)(nil)

func (c *ClickReserveMilestoneRequiredReviewerRule) Check(item *ClickReserveMilestone) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClickReserveMilestoneValidator runs every rule of a click reserve milestone.
type ClickReserveMilestoneValidator struct {
	Rules []ClickReserveMilestoneRule
}

func (c *ClickReserveMilestoneValidator) Validate(item *ClickReserveMilestone) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveMilestoneValidator) RequireValid(item *ClickReserveMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveMilestoneValidator) ValidateAll(items []*ClickReserveMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveMilestoneValidator() *ClickReserveMilestoneValidator {
	return &ClickReserveMilestoneValidator{
		Rules: []ClickReserveMilestoneRule{
			&ClickReserveMilestoneCodeLengthRule{MaxLength: 80},
			&ClickReserveMilestoneRequiredLocaleRule{Message: "click reserve milestone needs an entry"},
			&ClickReserveMilestoneTitleLengthRule{MaxLength: 64},
			&ClickReserveMilestoneReviewerLengthRule{MaxLength: 80},
			&ClickReserveMilestoneRequiredCodeRule{Message: "click reserve milestone needs this field"},
			&ClickReserveMilestoneRequiredReviewerRule{Message: "click reserve milestone needs a value"},
		},
	}
}

// ClickReserveMilestoneStore keeps click reserve milestones by code.
type ClickReserveMilestoneStore interface {
	Find(code string) (*ClickReserveMilestone, bool)
	Save(item *ClickReserveMilestone)
	Remove(code string) bool
	List() []*ClickReserveMilestone
}

// MemoryClickReserveMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveMilestoneStore struct {
	Items map[string]*ClickReserveMilestone
	Order []string
}

var _ ClickReserveMilestoneStore = (*MemoryClickReserveMilestoneStore)(nil)

func (m *MemoryClickReserveMilestoneStore) Find(code string) (*ClickReserveMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveMilestoneStore) Save(item *ClickReserveMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveMilestoneStore) Remove(code string) bool {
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

func (m *MemoryClickReserveMilestoneStore) List() []*ClickReserveMilestone {
	out := []*ClickReserveMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveMilestoneStore() ClickReserveMilestoneStore {
	return &MemoryClickReserveMilestoneStore{Items: map[string]*ClickReserveMilestone{}, Order: []string{}}
}

// CachedClickReserveMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveMilestoneStore struct {
	Inner  ClickReserveMilestoneStore
	Cache  *cache.TTLCache[*ClickReserveMilestone]
	Hits   int
	Misses int
}

var _ ClickReserveMilestoneStore = (*CachedClickReserveMilestoneStore)(nil)

func (c *CachedClickReserveMilestoneStore) Find(code string) (*ClickReserveMilestone, bool) {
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

func (c *CachedClickReserveMilestoneStore) Save(item *ClickReserveMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveMilestoneStore) List() []*ClickReserveMilestone {
	return c.Inner.List()
}

func NewCachedClickReserveMilestoneStore(inner ClickReserveMilestoneStore, ttl int, clockValue clock.Clock) ClickReserveMilestoneStore {
	return &CachedClickReserveMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveMilestone](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveMilestoneQuery selects click reserve milestones. Empty fields match all.
type ClickReserveMilestoneQuery struct {
	Locale       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *ClickReserveMilestoneQuery) Matches(item *ClickReserveMilestone) bool {
	if c.Locale != "" && text.Normalize(item.Locale) != text.Normalize(c.Locale) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveMilestoneQuery) Apply(items []*ClickReserveMilestone) []*ClickReserveMilestone {
	matched := collections.Filter(items, func(candidate *ClickReserveMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveMilestones(store ClickReserveMilestoneStore, query *ClickReserveMilestoneQuery) []*ClickReserveMilestone {
	return query.Apply(store.List())
}

// ClickReserveMilestoneReport totals of click reserve milestones by locale.
type ClickReserveMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveMilestoneReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"locale", "count", "total", "share"})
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

func BuildClickReserveMilestoneReport(title string, items []*ClickReserveMilestone, clockValue clock.Clock) *ClickReserveMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &ClickReserveMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveMilestoneDesk moves click reserve milestones through their life cycle and keeps a journal of
// what it did.
type ClickReserveMilestoneDesk struct {
	Store     ClickReserveMilestoneStore
	Validator *ClickReserveMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClickReserveMilestoneDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveMilestoneDesk) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve milestone %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveMilestoneStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ClickReserveMilestoneDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve milestone %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveMilestoneStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ClickReserveMilestoneDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewClickReserveMilestoneDesk(store ClickReserveMilestoneStore, clockValue clock.Clock) *ClickReserveMilestoneDesk {
	return &ClickReserveMilestoneDesk{
		Store:     store,
		Validator: DefaultClickReserveMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClickReserveMilestoneBudgetFit counts how many amounts fit in a budget of 9907.0, in order.
func ClickReserveMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 9907.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ClickReserveMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// NormalizeClickReserveMilestoneCode puts a click reserve milestone code in its canonical CRM- form.
func NormalizeClickReserveMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRM-") {
		return clean
	}
	return fmt.Sprintf("CRM-%v", strings.ReplaceAll(clean, " ", "-"))
}
