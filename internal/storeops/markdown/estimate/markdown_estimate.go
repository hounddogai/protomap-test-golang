// Package estimate holds the markdown estimate records of storeops's markdown work, and the rules, stores,
// and calculations around them.
package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownEstimateStatus where a markdown estimate is in its life cycle.
type MarkdownEstimateStatus string

const (
	MarkdownEstimateStatusOpen     MarkdownEstimateStatus = "open"
	MarkdownEstimateStatusInReview MarkdownEstimateStatus = "in_review"
	MarkdownEstimateStatusResolved MarkdownEstimateStatus = "resolved"
	MarkdownEstimateStatusReopened MarkdownEstimateStatus = "reopened"
	MarkdownEstimateStatusArchived MarkdownEstimateStatus = "archived"
)

// MarkdownEstimate is a markdown estimate as the markdown team keeps it.
type MarkdownEstimate struct {
	Code      string
	Name      string
	Quantity  int
	Threshold float64
	UnitPrice float64
	ListPrice float64
	Status    MarkdownEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownEstimate) IsTerminal() bool {
	switch m.Status {
	case MarkdownEstimateStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownEstimate) CanMoveTo(next MarkdownEstimateStatus) bool {
	switch m.Status {
	case MarkdownEstimateStatusOpen:
		switch next {
		case MarkdownEstimateStatusInReview, MarkdownEstimateStatusReopened:
			return true
		}
		return false
	case MarkdownEstimateStatusInReview:
		switch next {
		case MarkdownEstimateStatusReopened:
			return true
		}
		return false
	case MarkdownEstimateStatusResolved:
		return next == MarkdownEstimateStatusReopened
	case MarkdownEstimateStatusReopened:
		switch next {
		case MarkdownEstimateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownEstimate) MoveTo(next MarkdownEstimateStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown estimate %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *MarkdownEstimate) Label() string {
	return fmt.Sprintf("%v (%v)", m.Code, m.Name)
}

func (m *MarkdownEstimate) NetVolume() float64 {
	return math.Round((m.Threshold+m.UnitPrice)*100) / 100
}

func (m *MarkdownEstimate) Copy() *MarkdownEstimate {
	return &MarkdownEstimate{
		Code:      m.Code,
		Name:      m.Name,
		Quantity:  m.Quantity,
		Threshold: m.Threshold,
		UnitPrice: m.UnitPrice,
		ListPrice: m.ListPrice,
		Status:    m.Status,
	}
}

func (m *MarkdownEstimate) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewMarkdownEstimate starts a markdown estimate in status open.
func NewMarkdownEstimate(code string, name string) *MarkdownEstimate {
	return &MarkdownEstimate{
		Code:      code,
		Name:      name,
		Quantity:  0,
		Threshold: 0.0,
		UnitPrice: 0.0,
		ListPrice: 0.0,
		Status:    MarkdownEstimateStatusOpen,
	}
}

// MarkdownEstimateRule is a rule a markdown estimate must pass. Check returns its problems, or none.
type MarkdownEstimateRule interface {
	Check(item *MarkdownEstimate) []string
}

type MarkdownEstimateAllowedNameRule struct {
	Allowed []string
}

var _ MarkdownEstimateRule = (*MarkdownEstimateAllowedNameRule)(nil)

func (m *MarkdownEstimateAllowedNameRule) Check(item *MarkdownEstimate) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type MarkdownEstimateQuantityRangeRule struct {
	Min int
	Max int
}

var _ MarkdownEstimateRule = (*MarkdownEstimateQuantityRangeRule)(nil)

func (m *MarkdownEstimateQuantityRangeRule) Check(item *MarkdownEstimate) []string {
	value := item.Quantity
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownEstimateUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownEstimateRule = (*MarkdownEstimateUnitPriceRangeRule)(nil)

func (m *MarkdownEstimateUnitPriceRangeRule) Check(item *MarkdownEstimate) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownEstimateRequiredCodeRule struct {
	Message string
}

var _ MarkdownEstimateRule = (*MarkdownEstimateRequiredCodeRule)(nil)

func (m *MarkdownEstimateRequiredCodeRule) Check(item *MarkdownEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownEstimateThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownEstimateRule = (*MarkdownEstimateThresholdRangeRule)(nil)

func (m *MarkdownEstimateThresholdRangeRule) Check(item *MarkdownEstimate) []string {
	value := item.Threshold
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownEstimateRequiredNameRule struct {
	Message string
}

var _ MarkdownEstimateRule = (*MarkdownEstimateRequiredNameRule)(nil)

func (m *MarkdownEstimateRequiredNameRule) Check(item *MarkdownEstimate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownEstimateValidator runs every rule of a markdown estimate.
type MarkdownEstimateValidator struct {
	Rules []MarkdownEstimateRule
}

func (m *MarkdownEstimateValidator) Validate(item *MarkdownEstimate) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *MarkdownEstimateValidator) RequireValid(item *MarkdownEstimate) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownEstimateValidator) ValidateAll(items []*MarkdownEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownEstimateValidator() *MarkdownEstimateValidator {
	return &MarkdownEstimateValidator{
		Rules: []MarkdownEstimateRule{
			&MarkdownEstimateAllowedNameRule{Allowed: []string{"regional", "rolling", "batched"}},
			&MarkdownEstimateQuantityRangeRule{Min: 1000, Max: 3600},
			&MarkdownEstimateUnitPriceRangeRule{Min: 2.9, Max: 4070.4},
			&MarkdownEstimateRequiredCodeRule{Message: "markdown estimate needs this field"},
			&MarkdownEstimateThresholdRangeRule{Min: 3.5, Max: 1669.9},
			&MarkdownEstimateRequiredNameRule{Message: "markdown estimate needs a value"},
		},
	}
}

// MarkdownEstimateStore keeps markdown estimates by code.
type MarkdownEstimateStore interface {
	Find(code string) (*MarkdownEstimate, bool)
	Save(item *MarkdownEstimate)
	Remove(code string) bool
	List() []*MarkdownEstimate
}

// MemoryMarkdownEstimateStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownEstimateStore struct {
	Items map[string]*MarkdownEstimate
	Order []string
}

var _ MarkdownEstimateStore = (*MemoryMarkdownEstimateStore)(nil)

func (m *MemoryMarkdownEstimateStore) Find(code string) (*MarkdownEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownEstimateStore) Save(item *MarkdownEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownEstimateStore) Remove(code string) bool {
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

func (m *MemoryMarkdownEstimateStore) List() []*MarkdownEstimate {
	out := []*MarkdownEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownEstimateStore() MarkdownEstimateStore {
	return &MemoryMarkdownEstimateStore{Items: map[string]*MarkdownEstimate{}, Order: []string{}}
}

// CachedMarkdownEstimateStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownEstimateStore struct {
	Inner  MarkdownEstimateStore
	Cache  *cache.TTLCache[*MarkdownEstimate]
	Hits   int
	Misses int
}

var _ MarkdownEstimateStore = (*CachedMarkdownEstimateStore)(nil)

func (c *CachedMarkdownEstimateStore) Find(code string) (*MarkdownEstimate, bool) {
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

func (c *CachedMarkdownEstimateStore) Save(item *MarkdownEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownEstimateStore) List() []*MarkdownEstimate {
	return c.Inner.List()
}

func NewCachedMarkdownEstimateStore(inner MarkdownEstimateStore, ttl int, clockValue clock.Clock) MarkdownEstimateStore {
	return &CachedMarkdownEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownEstimateQuery selects markdown estimates. Empty fields match all.
type MarkdownEstimateQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (m *MarkdownEstimateQuery) Matches(item *MarkdownEstimate) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.UnitPrice < m.MinUnitPrice {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownEstimateQuery) Apply(items []*MarkdownEstimate) []*MarkdownEstimate {
	matched := collections.Filter(items, func(candidate *MarkdownEstimate) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownEstimates(store MarkdownEstimateStore, query *MarkdownEstimateQuery) []*MarkdownEstimate {
	return query.Apply(store.List())
}

// MarkdownEstimateReport totals of markdown estimates by name.
type MarkdownEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownEstimateReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownEstimateReport(title string, items []*MarkdownEstimate, clockValue clock.Clock) *MarkdownEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &MarkdownEstimateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// MarkdownEstimateCoordinator moves markdown estimates through their life cycle and keeps a journal of what
// it did.
type MarkdownEstimateCoordinator struct {
	Store     MarkdownEstimateStore
	Validator *MarkdownEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (m *MarkdownEstimateCoordinator) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *MarkdownEstimateCoordinator) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown estimate %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(MarkdownEstimateStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (m *MarkdownEstimateCoordinator) Retire(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("markdown estimate %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(MarkdownEstimateStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (m *MarkdownEstimateCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewMarkdownEstimateCoordinator(store MarkdownEstimateStore, clockValue clock.Clock) *MarkdownEstimateCoordinator {
	return &MarkdownEstimateCoordinator{
		Store:     store,
		Validator: DefaultMarkdownEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// MarkdownEstimateBudgetFit counts how many amounts fit in a budget of 87375.0, in order.
func MarkdownEstimateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87375.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MarkdownEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeMarkdownEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
