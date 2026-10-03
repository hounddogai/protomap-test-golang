package mapping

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

// VarianceAdjustmentStatus where a variance adjustment is in its life cycle.
type VarianceAdjustmentStatus string

const (
	VarianceAdjustmentStatusProposed  VarianceAdjustmentStatus = "proposed"
	VarianceAdjustmentStatusApproved  VarianceAdjustmentStatus = "approved"
	VarianceAdjustmentStatusRejected  VarianceAdjustmentStatus = "rejected"
	VarianceAdjustmentStatusWithdrawn VarianceAdjustmentStatus = "withdrawn"
)

// VarianceAdjustment is a variance adjustment as the variance team keeps it.
type VarianceAdjustment struct {
	Code         string
	Name         string
	Currency     string
	MarginRate   float64
	Attempts     int
	Segment      string
	Attributes   map[string]string
	Reviewer     string
	Sequence     int
	DiscountRate float64
	Status       VarianceAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceAdjustment) IsTerminal() bool {
	switch v.Status {
	case VarianceAdjustmentStatusWithdrawn:
		return true
	}
	return false
}

func (v *VarianceAdjustment) CanMoveTo(next VarianceAdjustmentStatus) bool {
	switch v.Status {
	case VarianceAdjustmentStatusProposed:
		return next == VarianceAdjustmentStatusApproved
	case VarianceAdjustmentStatusApproved:
		return next == VarianceAdjustmentStatusRejected || next == VarianceAdjustmentStatusWithdrawn
	case VarianceAdjustmentStatusRejected:
		return next == VarianceAdjustmentStatusWithdrawn
	}
	return false
}

func (v *VarianceAdjustment) MoveTo(next VarianceAdjustmentStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance adjustment %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceAdjustment) Label() string {
	return fmt.Sprintf("%v (%v)", v.Code, v.Name)
}

func (v *VarianceAdjustment) Attribute(key string, fallback string) string {
	found, ok := v.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (v *VarianceAdjustment) NetValue() float64 {
	return math.Round((v.MarginRate+float64(v.Sequence))*100) / 100
}

func (v *VarianceAdjustment) Copy() *VarianceAdjustment {
	return &VarianceAdjustment{
		Code:         v.Code,
		Name:         v.Name,
		Currency:     v.Currency,
		MarginRate:   v.MarginRate,
		Attempts:     v.Attempts,
		Segment:      v.Segment,
		Attributes:   v.Attributes,
		Reviewer:     v.Reviewer,
		Sequence:     v.Sequence,
		DiscountRate: v.DiscountRate,
		Status:       v.Status,
	}
}

func (v *VarianceAdjustment) GroupKey() string {
	return text.Normalize(v.Segment)
}

// NewVarianceAdjustment starts a variance adjustment in status proposed.
func NewVarianceAdjustment(code string, name string) *VarianceAdjustment {
	return &VarianceAdjustment{
		Code:         code,
		Name:         name,
		Currency:     "",
		MarginRate:   0.0,
		Attempts:     0,
		Segment:      "",
		Attributes:   map[string]string{},
		Reviewer:     "",
		Sequence:     0,
		DiscountRate: 0.0,
		Status:       VarianceAdjustmentStatusProposed,
	}
}

// VarianceAdjustmentRule is a rule a variance adjustment must pass. Check returns its problems, or none.
type VarianceAdjustmentRule interface {
	Check(item *VarianceAdjustment) []string
}

type VarianceAdjustmentRequiredSegmentRule struct {
	Message string
}

var _ VarianceAdjustmentRule = (*VarianceAdjustmentRequiredSegmentRule)(nil)

func (v *VarianceAdjustmentRequiredSegmentRule) Check(item *VarianceAdjustment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceAdjustmentRequiredNameRule struct {
	Message string
}

var _ VarianceAdjustmentRule = (*VarianceAdjustmentRequiredNameRule)(nil)

func (v *VarianceAdjustmentRequiredNameRule) Check(item *VarianceAdjustment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ VarianceAdjustmentRule = (*VarianceAdjustmentCodePrefixRule)(nil)

func (v *VarianceAdjustmentCodePrefixRule) Check(item *VarianceAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceAdjustmentDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceAdjustmentRule = (*VarianceAdjustmentDiscountRateRangeRule)(nil)

func (v *VarianceAdjustmentDiscountRateRangeRule) Check(item *VarianceAdjustment) []string {
	value := item.DiscountRate
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

// VarianceAdjustmentValidator runs every rule of a variance adjustment.
type VarianceAdjustmentValidator struct {
	Rules []VarianceAdjustmentRule
}

func (v *VarianceAdjustmentValidator) Validate(item *VarianceAdjustment) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceAdjustmentValidator) RequireValid(item *VarianceAdjustment) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceAdjustmentValidator) ValidateAll(items []*VarianceAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceAdjustmentValidator() *VarianceAdjustmentValidator {
	return &VarianceAdjustmentValidator{
		Rules: []VarianceAdjustmentRule{
			&VarianceAdjustmentRequiredSegmentRule{Message: "variance adjustment needs an entry"},
			&VarianceAdjustmentRequiredNameRule{Message: "variance adjustment needs an entry"},
			&VarianceAdjustmentCodePrefixRule{Prefix: "REF"},
			&VarianceAdjustmentDiscountRateRangeRule{Min: 5.9, Max: 1283.5},
		},
	}
}

// VarianceAdjustmentStore keeps variance adjustments by code.
type VarianceAdjustmentStore interface {
	Find(code string) (*VarianceAdjustment, bool)
	Save(item *VarianceAdjustment)
	Remove(code string) bool
	List() []*VarianceAdjustment
}

// MemoryVarianceAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryVarianceAdjustmentStore struct {
	Items map[string]*VarianceAdjustment
	Order []string
}

var _ VarianceAdjustmentStore = (*MemoryVarianceAdjustmentStore)(nil)

func (m *MemoryVarianceAdjustmentStore) Find(code string) (*VarianceAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceAdjustmentStore) Save(item *VarianceAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryVarianceAdjustmentStore) List() []*VarianceAdjustment {
	out := []*VarianceAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceAdjustmentStore() VarianceAdjustmentStore {
	return &MemoryVarianceAdjustmentStore{Items: map[string]*VarianceAdjustment{}, Order: []string{}}
}

// CachedVarianceAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedVarianceAdjustmentStore struct {
	Inner  VarianceAdjustmentStore
	Cache  *cache.TTLCache[*VarianceAdjustment]
	Hits   int
	Misses int
}

var _ VarianceAdjustmentStore = (*CachedVarianceAdjustmentStore)(nil)

func (c *CachedVarianceAdjustmentStore) Find(code string) (*VarianceAdjustment, bool) {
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

func (c *CachedVarianceAdjustmentStore) Save(item *VarianceAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceAdjustmentStore) List() []*VarianceAdjustment {
	return c.Inner.List()
}

func NewCachedVarianceAdjustmentStore(inner VarianceAdjustmentStore, ttl int, clockValue clock.Clock) VarianceAdjustmentStore {
	return &CachedVarianceAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceAdjustmentQuery selects variance adjustments. Empty fields match all.
type VarianceAdjustmentQuery struct {
	Segment         string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (v *VarianceAdjustmentQuery) Matches(item *VarianceAdjustment) bool {
	if v.Segment != "" && text.Normalize(item.Segment) != text.Normalize(v.Segment) {
		return false
	}
	if item.DiscountRate < v.MinDiscountRate {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceAdjustmentQuery) Apply(items []*VarianceAdjustment) []*VarianceAdjustment {
	matched := collections.Filter(items, func(candidate *VarianceAdjustment) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceAdjustments(store VarianceAdjustmentStore, query *VarianceAdjustmentQuery) []*VarianceAdjustment {
	return query.Apply(store.List())
}

// VarianceAdjustmentReport totals of variance adjustments by segment.
type VarianceAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceAdjustmentReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceAdjustmentReport(title string, items []*VarianceAdjustment, clockValue clock.Clock) *VarianceAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *VarianceAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceAdjustment) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// VarianceAdjustmentService moves variance adjustments through their life cycle and keeps a journal of what
// it did.
type VarianceAdjustmentService struct {
	Store     VarianceAdjustmentStore
	Validator *VarianceAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceAdjustmentService) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceAdjustmentService) Start(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance adjustment %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceAdjustmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (v *VarianceAdjustmentService) Settle(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance adjustment %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceAdjustmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (v *VarianceAdjustmentService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceAdjustmentService(store VarianceAdjustmentStore, clockValue clock.Clock) *VarianceAdjustmentService {
	return &VarianceAdjustmentService{
		Store:     store,
		Validator: DefaultVarianceAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// VarianceAdjustmentBudgetFit counts how many amounts fit in a budget of 74863.0, in order.
func VarianceAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74863.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func VarianceAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
