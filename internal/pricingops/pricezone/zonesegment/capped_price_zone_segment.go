// Package zonesegment holds the capped price zone segment records of pricingops's price zone work, and the
// rules, stores, and calculations around them.
package zonesegment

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

// CappedPriceZoneSegmentStatus where a capped price zone segment is in its life cycle.
type CappedPriceZoneSegmentStatus string

const (
	CappedPriceZoneSegmentStatusNew     CappedPriceZoneSegmentStatus = "new"
	CappedPriceZoneSegmentStatusQueued  CappedPriceZoneSegmentStatus = "queued"
	CappedPriceZoneSegmentStatusRunning CappedPriceZoneSegmentStatus = "running"
	CappedPriceZoneSegmentStatusDone    CappedPriceZoneSegmentStatus = "done"
	CappedPriceZoneSegmentStatusFailed  CappedPriceZoneSegmentStatus = "failed"
)

// CappedPriceZoneSegment is one capped price zone segment, with what the planners need to act on it.
type CappedPriceZoneSegment struct {
	Code    string
	Name    string
	Retries int
	Unit    string
	Source  string
	Status  CappedPriceZoneSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedPriceZoneSegment) IsTerminal() bool {
	switch c.Status {
	case CappedPriceZoneSegmentStatusFailed:
		return true
	}
	return false
}

func (c *CappedPriceZoneSegment) CanMoveTo(next CappedPriceZoneSegmentStatus) bool {
	switch c.Status {
	case CappedPriceZoneSegmentStatusNew:
		switch next {
		case CappedPriceZoneSegmentStatusRunning, CappedPriceZoneSegmentStatusDone:
			return true
		}
		return false
	case CappedPriceZoneSegmentStatusQueued:
		return next == CappedPriceZoneSegmentStatusRunning || next == CappedPriceZoneSegmentStatusDone
	case CappedPriceZoneSegmentStatusRunning:
		return next == CappedPriceZoneSegmentStatusFailed
	case CappedPriceZoneSegmentStatusDone:
		switch next {
		case CappedPriceZoneSegmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CappedPriceZoneSegment) MoveTo(next CappedPriceZoneSegmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped price zone segment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedPriceZoneSegment) Label() string {
	return fmt.Sprintf("%v %v", "capped price zone segment", c.Code)
}

func (c *CappedPriceZoneSegment) MeasuredValue() float64 {
	return float64(c.Retries)
}

func (c *CappedPriceZoneSegment) Copy() *CappedPriceZoneSegment {
	return &CappedPriceZoneSegment{
		Code:    c.Code,
		Name:    c.Name,
		Retries: c.Retries,
		Unit:    c.Unit,
		Source:  c.Source,
		Status:  c.Status,
	}
}

func (c *CappedPriceZoneSegment) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedPriceZoneSegment starts a capped price zone segment in status new.
func NewCappedPriceZoneSegment(code string, name string) *CappedPriceZoneSegment {
	return &CappedPriceZoneSegment{
		Code:    code,
		Name:    name,
		Retries: 0,
		Unit:    "",
		Source:  "",
		Status:  CappedPriceZoneSegmentStatusNew,
	}
}

// CappedPriceZoneSegmentRule is a rule a capped price zone segment must pass. Check returns its problems, or
// none.
type CappedPriceZoneSegmentRule interface {
	Check(item *CappedPriceZoneSegment) []string
}

type CappedPriceZoneSegmentRequiredCodeRule struct {
	Message string
}

var _ CappedPriceZoneSegmentRule = (*CappedPriceZoneSegmentRequiredCodeRule)(nil)

func (c *CappedPriceZoneSegmentRequiredCodeRule) Check(item *CappedPriceZoneSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedPriceZoneSegmentRetriesRangeRule struct {
	Min int
	Max int
}

var _ CappedPriceZoneSegmentRule = (*CappedPriceZoneSegmentRetriesRangeRule)(nil)

func (c *CappedPriceZoneSegmentRetriesRangeRule) Check(item *CappedPriceZoneSegment) []string {
	value := item.Retries
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedPriceZoneSegmentRequiredUnitRule struct {
	Message string
}

var _ CappedPriceZoneSegmentRule = (*CappedPriceZoneSegmentRequiredUnitRule)(nil)

func (c *CappedPriceZoneSegmentRequiredUnitRule) Check(item *CappedPriceZoneSegment) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedPriceZoneSegmentValidator runs every rule of a capped price zone segment.
type CappedPriceZoneSegmentValidator struct {
	Rules []CappedPriceZoneSegmentRule
}

func (c *CappedPriceZoneSegmentValidator) Validate(item *CappedPriceZoneSegment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedPriceZoneSegmentValidator) RequireValid(item *CappedPriceZoneSegment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedPriceZoneSegmentValidator) ValidateAll(items []*CappedPriceZoneSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedPriceZoneSegmentValidator() *CappedPriceZoneSegmentValidator {
	return &CappedPriceZoneSegmentValidator{
		Rules: []CappedPriceZoneSegmentRule{
			&CappedPriceZoneSegmentRequiredCodeRule{Message: "capped price zone segment needs a value"},
			&CappedPriceZoneSegmentRetriesRangeRule{Min: 255, Max: 86400},
			&CappedPriceZoneSegmentRequiredUnitRule{Message: "capped price zone segment needs a value"},
		},
	}
}

// CappedPriceZoneSegmentStore keeps capped price zone segments by code.
type CappedPriceZoneSegmentStore interface {
	Find(code string) (*CappedPriceZoneSegment, bool)
	Save(item *CappedPriceZoneSegment)
	Remove(code string) bool
	List() []*CappedPriceZoneSegment
}

// MemoryCappedPriceZoneSegmentStore keeps records in memory, in the order they were first saved.
type MemoryCappedPriceZoneSegmentStore struct {
	Items map[string]*CappedPriceZoneSegment
	Order []string
}

var _ CappedPriceZoneSegmentStore = (*MemoryCappedPriceZoneSegmentStore)(nil)

func (m *MemoryCappedPriceZoneSegmentStore) Find(code string) (*CappedPriceZoneSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedPriceZoneSegmentStore) Save(item *CappedPriceZoneSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedPriceZoneSegmentStore) Remove(code string) bool {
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

func (m *MemoryCappedPriceZoneSegmentStore) List() []*CappedPriceZoneSegment {
	out := []*CappedPriceZoneSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedPriceZoneSegmentStore() CappedPriceZoneSegmentStore {
	return &MemoryCappedPriceZoneSegmentStore{Items: map[string]*CappedPriceZoneSegment{}, Order: []string{}}
}

// CachedCappedPriceZoneSegmentStore serves reads from a short-lived cache in front of another store.
type CachedCappedPriceZoneSegmentStore struct {
	Inner  CappedPriceZoneSegmentStore
	Cache  *cache.TTLCache[*CappedPriceZoneSegment]
	Hits   int
	Misses int
}

var _ CappedPriceZoneSegmentStore = (*CachedCappedPriceZoneSegmentStore)(nil)

func (c *CachedCappedPriceZoneSegmentStore) Find(code string) (*CappedPriceZoneSegment, bool) {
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

func (c *CachedCappedPriceZoneSegmentStore) Save(item *CappedPriceZoneSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedPriceZoneSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedPriceZoneSegmentStore) List() []*CappedPriceZoneSegment {
	return c.Inner.List()
}

func NewCachedCappedPriceZoneSegmentStore(inner CappedPriceZoneSegmentStore, ttl int, clockValue clock.Clock) CappedPriceZoneSegmentStore {
	return &CachedCappedPriceZoneSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedPriceZoneSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedPriceZoneSegmentQuery selects capped price zone segments. Empty fields match all.
type CappedPriceZoneSegmentQuery struct {
	Unit       string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (c *CappedPriceZoneSegmentQuery) Matches(item *CappedPriceZoneSegment) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Retries < c.MinRetries {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedPriceZoneSegmentQuery) Apply(items []*CappedPriceZoneSegment) []*CappedPriceZoneSegment {
	matched := collections.Filter(items, func(candidate *CappedPriceZoneSegment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedPriceZoneSegments(store CappedPriceZoneSegmentStore, query *CappedPriceZoneSegmentQuery) []*CappedPriceZoneSegment {
	return query.Apply(store.List())
}

// CappedPriceZoneSegmentView how screens and exports show a capped price zone segment.
type CappedPriceZoneSegmentView struct {
	Code        string
	Name        string
	Retries     string
	Unit        string
	Source      string
	StatusLabel string
}

func ToCappedPriceZoneSegmentView(item *CappedPriceZoneSegment) *CappedPriceZoneSegmentView {
	return &CappedPriceZoneSegmentView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 80),
		Retries:     strconv.Itoa(item.Retries),
		Unit:        item.Unit,
		Source:      item.Source,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedPriceZoneSegmentViews(items []*CappedPriceZoneSegment) []*CappedPriceZoneSegmentView {
	views := []*CappedPriceZoneSegmentView{}
	for _, item := range items {
		views = append(views, ToCappedPriceZoneSegmentView(item))
	}
	return views
}

func SumCappedPriceZoneSegmentView(view *CappedPriceZoneSegmentView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedRetries), nil
}

// CappedPriceZoneSegmentReport totals of capped price zone segments by unit.
type CappedPriceZoneSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedPriceZoneSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedPriceZoneSegmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildCappedPriceZoneSegmentReport(title string, items []*CappedPriceZoneSegment, clockValue clock.Clock) *CappedPriceZoneSegmentReport {
	groups := collections.GroupBy(items, func(entry *CappedPriceZoneSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CappedPriceZoneSegment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CappedPriceZoneSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedPriceZoneSegmentBudgetFit counts how many amounts fit in a budget of 83935.0, in order.
func CappedPriceZoneSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 83935.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedPriceZoneSegmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.2
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
