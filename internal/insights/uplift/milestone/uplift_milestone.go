// Package milestone holds the uplift milestone records of insights's uplift work, and the rules, stores, and
// calculations around them.
package milestone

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

// UpliftMilestoneStatus where a uplift milestone is in its life cycle.
type UpliftMilestoneStatus string

const (
	UpliftMilestoneStatusPlanned    UpliftMilestoneStatus = "planned"
	UpliftMilestoneStatusScheduled  UpliftMilestoneStatus = "scheduled"
	UpliftMilestoneStatusInProgress UpliftMilestoneStatus = "in_progress"
	UpliftMilestoneStatusCompleted  UpliftMilestoneStatus = "completed"
	UpliftMilestoneStatusCancelled  UpliftMilestoneStatus = "cancelled"
)

// UpliftMilestone is a uplift milestone. Its code is unique within a tenant.
type UpliftMilestone struct {
	Code       string
	Name       string
	Retries    int
	Ceiling    float64
	FloorValue float64
	Cost       float64
	Capacity   int
	UpdatedAt  int
	StoreID    string
	Status     UpliftMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftMilestone) IsTerminal() bool {
	switch u.Status {
	case UpliftMilestoneStatusCancelled:
		return true
	}
	return false
}

func (u *UpliftMilestone) CanMoveTo(next UpliftMilestoneStatus) bool {
	switch u.Status {
	case UpliftMilestoneStatusPlanned:
		switch next {
		case UpliftMilestoneStatusScheduled:
			return true
		}
		return false
	case UpliftMilestoneStatusScheduled:
		switch next {
		case UpliftMilestoneStatusCompleted:
			return true
		}
		return false
	case UpliftMilestoneStatusInProgress:
		switch next {
		case UpliftMilestoneStatusCompleted, UpliftMilestoneStatusCancelled:
			return true
		}
		return false
	case UpliftMilestoneStatusCompleted:
		switch next {
		case UpliftMilestoneStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftMilestone) MoveTo(next UpliftMilestoneStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift milestone %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	u.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (u *UpliftMilestone) Label() string {
	return fmt.Sprintf("%v %v", "uplift milestone", u.Code)
}

func (u *UpliftMilestone) NetVolume() float64 {
	return math.Round((float64(u.Capacity)+u.FloorValue)*100) / 100
}

func (u *UpliftMilestone) Copy() *UpliftMilestone {
	return &UpliftMilestone{
		Code:       u.Code,
		Name:       u.Name,
		Retries:    u.Retries,
		Ceiling:    u.Ceiling,
		FloorValue: u.FloorValue,
		Cost:       u.Cost,
		Capacity:   u.Capacity,
		UpdatedAt:  u.UpdatedAt,
		StoreID:    u.StoreID,
		Status:     u.Status,
	}
}

func (u *UpliftMilestone) GroupKey() string {
	return text.Normalize(u.Name)
}

// NewUpliftMilestone starts a uplift milestone in status planned.
func NewUpliftMilestone(code string, name string) *UpliftMilestone {
	return &UpliftMilestone{
		Code:       code,
		Name:       name,
		Retries:    0,
		Ceiling:    0.0,
		FloorValue: 0.0,
		Cost:       0.0,
		Capacity:   0,
		UpdatedAt:  0,
		StoreID:    "",
		Status:     UpliftMilestoneStatusPlanned,
	}
}

// UpliftMilestoneRule is a rule a uplift milestone must pass. Check returns its problems, or none.
type UpliftMilestoneRule interface {
	Check(item *UpliftMilestone) []string
}

type UpliftMilestoneRequiredCodeRule struct {
	Message string
}

var _ UpliftMilestoneRule = (*UpliftMilestoneRequiredCodeRule)(nil)

func (u *UpliftMilestoneRequiredCodeRule) Check(item *UpliftMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ UpliftMilestoneRule = (*UpliftMilestoneCodeLengthRule)(nil)

func (u *UpliftMilestoneCodeLengthRule) Check(item *UpliftMilestone) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftMilestoneAllowedStoreIDRule struct {
	Allowed []string
}

var _ UpliftMilestoneRule = (*UpliftMilestoneAllowedStoreIDRule)(nil)

func (u *UpliftMilestoneAllowedStoreIDRule) Check(item *UpliftMilestone) []string {
	if len(u.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(u.Allowed, text.Normalize(item.StoreID)) {
		return []string{fmt.Sprintf("store id %v is blocked", item.StoreID)}
	}
	return []string{}
}

// UpliftMilestoneValidator runs every rule of a uplift milestone.
type UpliftMilestoneValidator struct {
	Rules []UpliftMilestoneRule
}

func (u *UpliftMilestoneValidator) Validate(item *UpliftMilestone) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftMilestoneValidator) RequireValid(item *UpliftMilestone) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftMilestoneValidator) ValidateAll(items []*UpliftMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftMilestoneValidator() *UpliftMilestoneValidator {
	return &UpliftMilestoneValidator{
		Rules: []UpliftMilestoneRule{
			&UpliftMilestoneRequiredCodeRule{Message: "uplift milestone needs an entry"},
			&UpliftMilestoneCodeLengthRule{MaxLength: 64},
			&UpliftMilestoneAllowedStoreIDRule{Allowed: []string{}},
		},
	}
}

// UpliftMilestoneStore keeps uplift milestones by code.
type UpliftMilestoneStore interface {
	Find(code string) (*UpliftMilestone, bool)
	Save(item *UpliftMilestone)
	Remove(code string) bool
	List() []*UpliftMilestone
}

// MemoryUpliftMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryUpliftMilestoneStore struct {
	Items map[string]*UpliftMilestone
	Order []string
}

var _ UpliftMilestoneStore = (*MemoryUpliftMilestoneStore)(nil)

func (m *MemoryUpliftMilestoneStore) Find(code string) (*UpliftMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftMilestoneStore) Save(item *UpliftMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftMilestoneStore) Remove(code string) bool {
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

func (m *MemoryUpliftMilestoneStore) List() []*UpliftMilestone {
	out := []*UpliftMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftMilestoneStore() UpliftMilestoneStore {
	return &MemoryUpliftMilestoneStore{Items: map[string]*UpliftMilestone{}, Order: []string{}}
}

// CachedUpliftMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedUpliftMilestoneStore struct {
	Inner  UpliftMilestoneStore
	Cache  *cache.TTLCache[*UpliftMilestone]
	Hits   int
	Misses int
}

var _ UpliftMilestoneStore = (*CachedUpliftMilestoneStore)(nil)

func (c *CachedUpliftMilestoneStore) Find(code string) (*UpliftMilestone, bool) {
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

func (c *CachedUpliftMilestoneStore) Save(item *UpliftMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftMilestoneStore) List() []*UpliftMilestone {
	return c.Inner.List()
}

func NewCachedUpliftMilestoneStore(inner UpliftMilestoneStore, ttl int, clockValue clock.Clock) UpliftMilestoneStore {
	return &CachedUpliftMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftMilestoneQuery selects uplift milestones. Empty fields match all.
type UpliftMilestoneQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (u *UpliftMilestoneQuery) Matches(item *UpliftMilestone) bool {
	if u.Name != "" && text.Normalize(item.Name) != text.Normalize(u.Name) {
		return false
	}
	if item.UpdatedAt < u.MinUpdatedAt {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftMilestoneQuery) Apply(items []*UpliftMilestone) []*UpliftMilestone {
	matched := collections.Filter(items, func(candidate *UpliftMilestone) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftMilestones(store UpliftMilestoneStore, query *UpliftMilestoneQuery) []*UpliftMilestone {
	return query.Apply(store.List())
}

// UpliftMilestoneReport totals of uplift milestones by name.
type UpliftMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftMilestoneReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(u.Totals)) {
		total := u.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(u.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildUpliftMilestoneReport(title string, items []*UpliftMilestone, clockValue clock.Clock) *UpliftMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &UpliftMilestoneReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyUpliftMilestone names the band a uplift milestone score falls in.
func ClassifyUpliftMilestone(score float64) string {
	if score < 53.6 {
		return "watch"
	}
	if score < 79.0 {
		return "low"
	}
	if score < 98.6 {
		return "elevated"
	}
	return "medium"
}

// UpliftMilestoneBudgetFit counts how many amounts fit in a budget of 75671.0, in order.
func UpliftMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75671.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func UpliftMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
