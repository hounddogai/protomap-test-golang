package snapshot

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

// SafetyStockBudgetStatus where a safety stock budget is in its life cycle.
type SafetyStockBudgetStatus string

const (
	SafetyStockBudgetStatusCreated   SafetyStockBudgetStatus = "created"
	SafetyStockBudgetStatusValidated SafetyStockBudgetStatus = "validated"
	SafetyStockBudgetStatusPublished SafetyStockBudgetStatus = "published"
	SafetyStockBudgetStatusRetired   SafetyStockBudgetStatus = "retired"
)

// SafetyStockBudget is a safety stock budget as the safety stock team keeps it.
type SafetyStockBudget struct {
	Code        string
	Name        string
	Threshold   float64
	Description string
	Aisle       string
	Priority    int
	Checksum    string
	VendorID    string
	Status      SafetyStockBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockBudget) IsTerminal() bool {
	switch s.Status {
	case SafetyStockBudgetStatusRetired:
		return true
	}
	return false
}

func (s *SafetyStockBudget) CanMoveTo(next SafetyStockBudgetStatus) bool {
	switch s.Status {
	case SafetyStockBudgetStatusCreated:
		return next == SafetyStockBudgetStatusRetired
	case SafetyStockBudgetStatusValidated:
		switch next {
		case SafetyStockBudgetStatusPublished:
			return true
		}
		return false
	case SafetyStockBudgetStatusPublished:
		switch next {
		case SafetyStockBudgetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockBudget) MoveTo(next SafetyStockBudgetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock budget %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockBudget) Label() string {
	return fmt.Sprintf("%v %v", "safety stock budget", s.Code)
}

func (s *SafetyStockBudget) NetTotal() float64 {
	return math.Round(s.Threshold*float64(s.Priority)*100) / 100
}

func (s *SafetyStockBudget) Copy() *SafetyStockBudget {
	return &SafetyStockBudget{
		Code:        s.Code,
		Name:        s.Name,
		Threshold:   s.Threshold,
		Description: s.Description,
		Aisle:       s.Aisle,
		Priority:    s.Priority,
		Checksum:    s.Checksum,
		VendorID:    s.VendorID,
		Status:      s.Status,
	}
}

func (s *SafetyStockBudget) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSafetyStockBudget starts a safety stock budget in status created.
func NewSafetyStockBudget(code string, name string) *SafetyStockBudget {
	return &SafetyStockBudget{
		Code:        code,
		Name:        name,
		Threshold:   0.0,
		Description: "",
		Aisle:       "",
		Priority:    0,
		Checksum:    "",
		VendorID:    "",
		Status:      SafetyStockBudgetStatusCreated,
	}
}

// SafetyStockBudgetStore keeps safety stock budgets by code.
type SafetyStockBudgetStore interface {
	Find(code string) (*SafetyStockBudget, bool)
	Save(item *SafetyStockBudget)
	Remove(code string) bool
	List() []*SafetyStockBudget
}

// MemorySafetyStockBudgetStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockBudgetStore struct {
	Items map[string]*SafetyStockBudget
	Order []string
}

var _ SafetyStockBudgetStore = (*MemorySafetyStockBudgetStore)(nil)

func (m *MemorySafetyStockBudgetStore) Find(code string) (*SafetyStockBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockBudgetStore) Save(item *SafetyStockBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockBudgetStore) Remove(code string) bool {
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

func (m *MemorySafetyStockBudgetStore) List() []*SafetyStockBudget {
	out := []*SafetyStockBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockBudgetStore() SafetyStockBudgetStore {
	return &MemorySafetyStockBudgetStore{Items: map[string]*SafetyStockBudget{}, Order: []string{}}
}

// CachedSafetyStockBudgetStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockBudgetStore struct {
	Inner  SafetyStockBudgetStore
	Cache  *cache.TTLCache[*SafetyStockBudget]
	Hits   int
	Misses int
}

var _ SafetyStockBudgetStore = (*CachedSafetyStockBudgetStore)(nil)

func (c *CachedSafetyStockBudgetStore) Find(code string) (*SafetyStockBudget, bool) {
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

func (c *CachedSafetyStockBudgetStore) Save(item *SafetyStockBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockBudgetStore) List() []*SafetyStockBudget {
	return c.Inner.List()
}

func NewCachedSafetyStockBudgetStore(inner SafetyStockBudgetStore, ttl int, clockValue clock.Clock) SafetyStockBudgetStore {
	return &CachedSafetyStockBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockBudget](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockBudgetQuery selects safety stock budgets. Empty fields match all.
type SafetyStockBudgetQuery struct {
	Name        string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (s *SafetyStockBudgetQuery) Matches(item *SafetyStockBudget) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.Priority < s.MinPriority {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockBudgetQuery) Apply(items []*SafetyStockBudget) []*SafetyStockBudget {
	matched := collections.Filter(items, func(candidate *SafetyStockBudget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockBudgets(store SafetyStockBudgetStore, query *SafetyStockBudgetQuery) []*SafetyStockBudget {
	return query.Apply(store.List())
}

// SafetyStockBudgetView how screens and exports show a safety stock budget.
type SafetyStockBudgetView struct {
	Code         string
	Name         string
	Threshold    string
	Description  string
	AisleText    string
	Priority     string
	ChecksumText string
	VendorID     string
	StatusLabel  string
}

func ToSafetyStockBudgetView(item *SafetyStockBudget) *SafetyStockBudgetView {
	return &SafetyStockBudgetView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Description:  text.Truncate(item.Description, 40),
		AisleText:    item.Aisle,
		Priority:     strconv.Itoa(item.Priority),
		ChecksumText: text.Truncate(item.Checksum, 40),
		VendorID:     text.Truncate(item.VendorID, 80),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockBudgetViews(items []*SafetyStockBudget) []*SafetyStockBudgetView {
	views := []*SafetyStockBudgetView{}
	for _, item := range items {
		views = append(views, ToSafetyStockBudgetView(item))
	}
	return views
}

func SumSafetyStockBudgetView(view *SafetyStockBudgetView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return parsedThreshold + float64(parsedPriority), nil
}

// SafetyStockBudgetReport totals of safety stock budgets by name.
type SafetyStockBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockBudgetReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSafetyStockBudgetReport(title string, items []*SafetyStockBudget, clockValue clock.Clock) *SafetyStockBudgetReport {
	groups := collections.GroupBy(items, func(entry *SafetyStockBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SafetyStockBudget) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &SafetyStockBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func SafetyStockBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeSafetyStockBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeSafetyStockBudget runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockBudget() int {
	policy := retry.DefaultPolicy("safety-stock-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
