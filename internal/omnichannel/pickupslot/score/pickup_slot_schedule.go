package score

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

// PickupSlotScheduleStatus where a pickup slot schedule is in its life cycle.
type PickupSlotScheduleStatus string

const (
	PickupSlotScheduleStatusOpen     PickupSlotScheduleStatus = "open"
	PickupSlotScheduleStatusInReview PickupSlotScheduleStatus = "in_review"
	PickupSlotScheduleStatusResolved PickupSlotScheduleStatus = "resolved"
	PickupSlotScheduleStatusReopened PickupSlotScheduleStatus = "reopened"
	PickupSlotScheduleStatusArchived PickupSlotScheduleStatus = "archived"
)

// PickupSlotSchedule is a pickup slot schedule as the pickup slot team keeps it.
type PickupSlotSchedule struct {
	Code         string
	Label        string
	Title        string
	Sequence     int
	Brand        string
	Visible      bool
	DiscountRate float64
	TaxCode      string
	Discount     float64
	Status       PickupSlotScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotSchedule) IsTerminal() bool {
	switch p.Status {
	case PickupSlotScheduleStatusArchived:
		return true
	}
	return false
}

func (p *PickupSlotSchedule) CanMoveTo(next PickupSlotScheduleStatus) bool {
	switch p.Status {
	case PickupSlotScheduleStatusOpen:
		return next == PickupSlotScheduleStatusInReview
	case PickupSlotScheduleStatusInReview:
		return next == PickupSlotScheduleStatusReopened || next == PickupSlotScheduleStatusArchived
	case PickupSlotScheduleStatusResolved:
		return next == PickupSlotScheduleStatusReopened || next == PickupSlotScheduleStatusArchived
	case PickupSlotScheduleStatusReopened:
		return next == PickupSlotScheduleStatusArchived
	}
	return false
}

func (p *PickupSlotSchedule) MoveTo(next PickupSlotScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PickupSlotSchedule) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Label)
}

func (p *PickupSlotSchedule) EffectiveValue() float64 {
	return math.Round(p.DiscountRate*float64(p.Sequence)*100) / 100
}

func (p *PickupSlotSchedule) Copy() *PickupSlotSchedule {
	return &PickupSlotSchedule{
		Code:         p.Code,
		Label:        p.Label,
		Title:        p.Title,
		Sequence:     p.Sequence,
		Brand:        p.Brand,
		Visible:      p.Visible,
		DiscountRate: p.DiscountRate,
		TaxCode:      p.TaxCode,
		Discount:     p.Discount,
		Status:       p.Status,
	}
}

func (p *PickupSlotSchedule) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPickupSlotSchedule starts a pickup slot schedule in status open.
func NewPickupSlotSchedule(code string, label string) *PickupSlotSchedule {
	return &PickupSlotSchedule{
		Code:         code,
		Label:        label,
		Title:        "",
		Sequence:     0,
		Brand:        "",
		Visible:      false,
		DiscountRate: 0.0,
		TaxCode:      "",
		Discount:     0.0,
		Status:       PickupSlotScheduleStatusOpen,
	}
}

// PickupSlotScheduleRule is a rule a pickup slot schedule must pass. Check returns its problems, or none.
type PickupSlotScheduleRule interface {
	Check(item *PickupSlotSchedule) []string
}

type PickupSlotScheduleCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotScheduleRule = (*PickupSlotScheduleCodePrefixRule)(nil)

func (p *PickupSlotScheduleCodePrefixRule) Check(item *PickupSlotSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotScheduleRequiredTitleRule struct {
	Message string
}

var _ PickupSlotScheduleRule = (*PickupSlotScheduleRequiredTitleRule)(nil)

func (p *PickupSlotScheduleRequiredTitleRule) Check(item *PickupSlotSchedule) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotScheduleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotScheduleRule = (*PickupSlotScheduleDiscountRangeRule)(nil)

func (p *PickupSlotScheduleDiscountRangeRule) Check(item *PickupSlotSchedule) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

// PickupSlotScheduleValidator runs every rule of a pickup slot schedule.
type PickupSlotScheduleValidator struct {
	Rules []PickupSlotScheduleRule
}

func (p *PickupSlotScheduleValidator) Validate(item *PickupSlotSchedule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotScheduleValidator) RequireValid(item *PickupSlotSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotScheduleValidator) ValidateAll(items []*PickupSlotSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotScheduleValidator() *PickupSlotScheduleValidator {
	return &PickupSlotScheduleValidator{
		Rules: []PickupSlotScheduleRule{
			&PickupSlotScheduleCodePrefixRule{Prefix: "ACM"},
			&PickupSlotScheduleRequiredTitleRule{Message: "pickup slot schedule needs a value"},
			&PickupSlotScheduleDiscountRangeRule{Min: 6.2, Max: 216.1},
		},
	}
}

// PickupSlotScheduleStore keeps pickup slot schedules by code.
type PickupSlotScheduleStore interface {
	Find(code string) (*PickupSlotSchedule, bool)
	Save(item *PickupSlotSchedule)
	Remove(code string) bool
	List() []*PickupSlotSchedule
}

// MemoryPickupSlotScheduleStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotScheduleStore struct {
	Items map[string]*PickupSlotSchedule
	Order []string
}

var _ PickupSlotScheduleStore = (*MemoryPickupSlotScheduleStore)(nil)

func (m *MemoryPickupSlotScheduleStore) Find(code string) (*PickupSlotSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotScheduleStore) Save(item *PickupSlotSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotScheduleStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotScheduleStore) List() []*PickupSlotSchedule {
	out := []*PickupSlotSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotScheduleStore() PickupSlotScheduleStore {
	return &MemoryPickupSlotScheduleStore{Items: map[string]*PickupSlotSchedule{}, Order: []string{}}
}

// CachedPickupSlotScheduleStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotScheduleStore struct {
	Inner  PickupSlotScheduleStore
	Cache  *cache.TTLCache[*PickupSlotSchedule]
	Hits   int
	Misses int
}

var _ PickupSlotScheduleStore = (*CachedPickupSlotScheduleStore)(nil)

func (c *CachedPickupSlotScheduleStore) Find(code string) (*PickupSlotSchedule, bool) {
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

func (c *CachedPickupSlotScheduleStore) Save(item *PickupSlotSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotScheduleStore) List() []*PickupSlotSchedule {
	return c.Inner.List()
}

func NewCachedPickupSlotScheduleStore(inner PickupSlotScheduleStore, ttl int, clockValue clock.Clock) PickupSlotScheduleStore {
	return &CachedPickupSlotScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotSchedule](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotScheduleQuery selects pickup slot schedules. Empty fields match all.
type PickupSlotScheduleQuery struct {
	Label           string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (p *PickupSlotScheduleQuery) Matches(item *PickupSlotSchedule) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.DiscountRate < p.MinDiscountRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotScheduleQuery) Apply(items []*PickupSlotSchedule) []*PickupSlotSchedule {
	matched := collections.Filter(items, func(candidate *PickupSlotSchedule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotSchedules(store PickupSlotScheduleStore, query *PickupSlotScheduleQuery) []*PickupSlotSchedule {
	return query.Apply(store.List())
}

// PickupSlotScheduleReport totals of pickup slot schedules by label.
type PickupSlotScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotScheduleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPickupSlotScheduleReport(title string, items []*PickupSlotSchedule, clockValue clock.Clock) *PickupSlotScheduleReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotSchedule) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotScheduleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbePickupSlotSchedule runs the default retry policy against a probe that succeeds late.
func ProbePickupSlotSchedule() int {
	policy := retry.DefaultPolicy("pickup-slot-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PickupSlotScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func PickupSlotScheduleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.98
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
