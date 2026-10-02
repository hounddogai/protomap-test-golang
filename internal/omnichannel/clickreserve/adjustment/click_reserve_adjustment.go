// Package adjustment holds the click reserve adjustment records of omnichannel's click reserve work, and the
// rules, stores, and calculations around them.
package adjustment

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClickReserveAdjustmentStatus where a click reserve adjustment is in its life cycle.
type ClickReserveAdjustmentStatus string

const (
	ClickReserveAdjustmentStatusRequested ClickReserveAdjustmentStatus = "requested"
	ClickReserveAdjustmentStatusGranted   ClickReserveAdjustmentStatus = "granted"
	ClickReserveAdjustmentStatusRevoked   ClickReserveAdjustmentStatus = "revoked"
	ClickReserveAdjustmentStatusExpired   ClickReserveAdjustmentStatus = "expired"
)

// ClickReserveAdjustment is one click reserve adjustment, with what the planners need to act on it.
type ClickReserveAdjustment struct {
	Code     string
	Title    string
	Minimum  float64
	Brand    string
	Amount   float64
	Notes    string
	Checksum string
	Label    string
	Attempts int
	Status   ClickReserveAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveAdjustment) IsTerminal() bool {
	switch c.Status {
	case ClickReserveAdjustmentStatusExpired:
		return true
	}
	return false
}

func (c *ClickReserveAdjustment) CanMoveTo(next ClickReserveAdjustmentStatus) bool {
	switch c.Status {
	case ClickReserveAdjustmentStatusRequested:
		switch next {
		case ClickReserveAdjustmentStatusRevoked:
			return true
		}
		return false
	case ClickReserveAdjustmentStatusGranted:
		return next == ClickReserveAdjustmentStatusRevoked
	case ClickReserveAdjustmentStatusRevoked:
		switch next {
		case ClickReserveAdjustmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *ClickReserveAdjustment) MoveTo(next ClickReserveAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClickReserveAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *ClickReserveAdjustment) AdjustedLoad() float64 {
	return math.Round((c.Amount+c.Minimum)*100) / 100
}

func (c *ClickReserveAdjustment) Copy() *ClickReserveAdjustment {
	return &ClickReserveAdjustment{
		Code:     c.Code,
		Title:    c.Title,
		Minimum:  c.Minimum,
		Brand:    c.Brand,
		Amount:   c.Amount,
		Notes:    c.Notes,
		Checksum: c.Checksum,
		Label:    c.Label,
		Attempts: c.Attempts,
		Status:   c.Status,
	}
}

func (c *ClickReserveAdjustment) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewClickReserveAdjustment starts a click reserve adjustment in status requested.
func NewClickReserveAdjustment(code string, title string) *ClickReserveAdjustment {
	return &ClickReserveAdjustment{
		Code:     code,
		Title:    title,
		Minimum:  0.0,
		Brand:    "",
		Amount:   0.0,
		Notes:    "",
		Checksum: "",
		Label:    "",
		Attempts: 0,
		Status:   ClickReserveAdjustmentStatusRequested,
	}
}

// ClickReserveAdjustmentRule is a rule a click reserve adjustment must pass. Check returns its problems, or
// none.
type ClickReserveAdjustmentRule interface {
	Check(item *ClickReserveAdjustment) []string
}

type ClickReserveAdjustmentBrandLengthRule struct {
	MaxLength int
}

var _ ClickReserveAdjustmentRule = (*ClickReserveAdjustmentBrandLengthRule)(nil)

func (c *ClickReserveAdjustmentBrandLengthRule) Check(item *ClickReserveAdjustment) []string {
	size := len(item.Brand)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveAdjustmentRule = (*ClickReserveAdjustmentCodePrefixRule)(nil)

func (c *ClickReserveAdjustmentCodePrefixRule) Check(item *ClickReserveAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ClickReserveAdjustmentCodeLengthRule struct {
	MaxLength int
}

var _ ClickReserveAdjustmentRule = (*ClickReserveAdjustmentCodeLengthRule)(nil)

func (c *ClickReserveAdjustmentCodeLengthRule) Check(item *ClickReserveAdjustment) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClickReserveAdjustmentAllowedLabelRule struct {
	Allowed []string
}

var _ ClickReserveAdjustmentRule = (*ClickReserveAdjustmentAllowedLabelRule)(nil)

func (c *ClickReserveAdjustmentAllowedLabelRule) Check(item *ClickReserveAdjustment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is unknown", item.Label)}
	}
	return []string{}
}

type ClickReserveAdjustmentRequiredNotesRule struct {
	Message string
}

var _ ClickReserveAdjustmentRule = (*ClickReserveAdjustmentRequiredNotesRule)(nil)

func (c *ClickReserveAdjustmentRequiredNotesRule) Check(item *ClickReserveAdjustment) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveAdjustmentRequiredTitleRule struct {
	Message string
}

var _ ClickReserveAdjustmentRule = (*ClickReserveAdjustmentRequiredTitleRule)(nil)

func (c *ClickReserveAdjustmentRequiredTitleRule) Check(item *ClickReserveAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ClickReserveAdjustmentValidator runs every rule of a click reserve adjustment.
type ClickReserveAdjustmentValidator struct {
	Rules []ClickReserveAdjustmentRule
}

func (c *ClickReserveAdjustmentValidator) Validate(item *ClickReserveAdjustment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveAdjustmentValidator) RequireValid(item *ClickReserveAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveAdjustmentValidator) ValidateAll(items []*ClickReserveAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveAdjustmentValidator() *ClickReserveAdjustmentValidator {
	return &ClickReserveAdjustmentValidator{
		Rules: []ClickReserveAdjustmentRule{
			&ClickReserveAdjustmentBrandLengthRule{MaxLength: 1000},
			&ClickReserveAdjustmentCodePrefixRule{Prefix: "ACM"},
			&ClickReserveAdjustmentCodeLengthRule{MaxLength: 64},
			&ClickReserveAdjustmentAllowedLabelRule{Allowed: []string{"capped", "primary"}},
			&ClickReserveAdjustmentRequiredNotesRule{Message: "click reserve adjustment needs an entry"},
			&ClickReserveAdjustmentRequiredTitleRule{Message: "click reserve adjustment needs a value"},
		},
	}
}

// ClickReserveAdjustmentStore keeps click reserve adjustments by code.
type ClickReserveAdjustmentStore interface {
	Find(code string) (*ClickReserveAdjustment, bool)
	Save(item *ClickReserveAdjustment)
	Remove(code string) bool
	List() []*ClickReserveAdjustment
}

// MemoryClickReserveAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveAdjustmentStore struct {
	Items map[string]*ClickReserveAdjustment
	Order []string
}

var _ ClickReserveAdjustmentStore = (*MemoryClickReserveAdjustmentStore)(nil)

func (m *MemoryClickReserveAdjustmentStore) Find(code string) (*ClickReserveAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveAdjustmentStore) Save(item *ClickReserveAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryClickReserveAdjustmentStore) List() []*ClickReserveAdjustment {
	out := []*ClickReserveAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveAdjustmentStore() ClickReserveAdjustmentStore {
	return &MemoryClickReserveAdjustmentStore{Items: map[string]*ClickReserveAdjustment{}, Order: []string{}}
}

// CachedClickReserveAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveAdjustmentStore struct {
	Inner  ClickReserveAdjustmentStore
	Cache  *cache.TTLCache[*ClickReserveAdjustment]
	Hits   int
	Misses int
}

var _ ClickReserveAdjustmentStore = (*CachedClickReserveAdjustmentStore)(nil)

func (c *CachedClickReserveAdjustmentStore) Find(code string) (*ClickReserveAdjustment, bool) {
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

func (c *CachedClickReserveAdjustmentStore) Save(item *ClickReserveAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveAdjustmentStore) List() []*ClickReserveAdjustment {
	return c.Inner.List()
}

func NewCachedClickReserveAdjustmentStore(inner ClickReserveAdjustmentStore, ttl int, clockValue clock.Clock) ClickReserveAdjustmentStore {
	return &CachedClickReserveAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveAdjustmentQuery selects click reserve adjustments. Empty fields match all.
type ClickReserveAdjustmentQuery struct {
	Title     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *ClickReserveAdjustmentQuery) Matches(item *ClickReserveAdjustment) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveAdjustmentQuery) Apply(items []*ClickReserveAdjustment) []*ClickReserveAdjustment {
	matched := collections.Filter(items, func(candidate *ClickReserveAdjustment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveAdjustments(store ClickReserveAdjustmentStore, query *ClickReserveAdjustmentQuery) []*ClickReserveAdjustment {
	return query.Apply(store.List())
}

// ClickReserveAdjustmentReport totals of click reserve adjustments by title.
type ClickReserveAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClickReserveAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClickReserveAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildClickReserveAdjustmentReport(title string, items []*ClickReserveAdjustment, clockValue clock.Clock) *ClickReserveAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *ClickReserveAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClickReserveAdjustment) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ClickReserveAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClickReserveAdjustmentDesk moves click reserve adjustments through their life cycle and keeps a journal of
// what it did.
type ClickReserveAdjustmentDesk struct {
	Store     ClickReserveAdjustmentStore
	Validator *ClickReserveAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClickReserveAdjustmentDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveAdjustmentDesk) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve adjustment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveAdjustmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ClickReserveAdjustmentDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve adjustment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveAdjustmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ClickReserveAdjustmentDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewClickReserveAdjustmentDesk(store ClickReserveAdjustmentStore, clockValue clock.Clock) *ClickReserveAdjustmentDesk {
	return &ClickReserveAdjustmentDesk{
		Store:     store,
		Validator: DefaultClickReserveAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClickReserveAdjustmentBudgetFit counts how many amounts fit in a budget of 29610.0, in order.
func ClickReserveAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 29610.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeClickReserveAdjustment runs the default retry policy against a probe that succeeds late.
func ProbeClickReserveAdjustment() int {
	policy := retry.DefaultPolicy("click-reserve-adjustment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ClickReserveAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func ClickReserveAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.37
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
