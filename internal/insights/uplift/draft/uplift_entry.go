package draft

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

// UpliftEntryStatus where a uplift entry is in its life cycle.
type UpliftEntryStatus string

const (
	UpliftEntryStatusOpen     UpliftEntryStatus = "open"
	UpliftEntryStatusInReview UpliftEntryStatus = "in_review"
	UpliftEntryStatusResolved UpliftEntryStatus = "resolved"
	UpliftEntryStatusReopened UpliftEntryStatus = "reopened"
	UpliftEntryStatusArchived UpliftEntryStatus = "archived"
)

// UpliftEntry is a uplift entry. Its code is unique within a tenant.
type UpliftEntry struct {
	Code       string
	Label      string
	Region     string
	Unit       string
	FloorValue float64
	Status     UpliftEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftEntry) IsTerminal() bool {
	switch u.Status {
	case UpliftEntryStatusArchived:
		return true
	}
	return false
}

func (u *UpliftEntry) CanMoveTo(next UpliftEntryStatus) bool {
	switch u.Status {
	case UpliftEntryStatusOpen:
		return next == UpliftEntryStatusReopened
	case UpliftEntryStatusInReview:
		return next == UpliftEntryStatusResolved || next == UpliftEntryStatusReopened
	case UpliftEntryStatusResolved:
		return next == UpliftEntryStatusReopened
	case UpliftEntryStatusReopened:
		return next == UpliftEntryStatusArchived
	}
	return false
}

func (u *UpliftEntry) MoveTo(next UpliftEntryStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift entry %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftEntry) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", u.Code, u.Label)
}

func (u *UpliftEntry) MeasuredValue() float64 {
	return u.FloorValue
}

func (u *UpliftEntry) Copy() *UpliftEntry {
	return &UpliftEntry{
		Code:       u.Code,
		Label:      u.Label,
		Region:     u.Region,
		Unit:       u.Unit,
		FloorValue: u.FloorValue,
		Status:     u.Status,
	}
}

func (u *UpliftEntry) GroupKey() string {
	return text.Normalize(u.Region)
}

// NewUpliftEntry starts a uplift entry in status open.
func NewUpliftEntry(code string, label string) *UpliftEntry {
	return &UpliftEntry{
		Code:       code,
		Label:      label,
		Region:     "",
		Unit:       "",
		FloorValue: 0.0,
		Status:     UpliftEntryStatusOpen,
	}
}

// UpliftEntryRule is a rule a uplift entry must pass. Check returns its problems, or none.
type UpliftEntryRule interface {
	Check(item *UpliftEntry) []string
}

type UpliftEntryUnitLengthRule struct {
	MaxLength int
}

var _ UpliftEntryRule = (*UpliftEntryUnitLengthRule)(nil)

func (u *UpliftEntryUnitLengthRule) Check(item *UpliftEntry) []string {
	size := len(item.Unit)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftEntryRequiredUnitRule struct {
	Message string
}

var _ UpliftEntryRule = (*UpliftEntryRequiredUnitRule)(nil)

func (u *UpliftEntryRequiredUnitRule) Check(item *UpliftEntry) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftEntryCodePrefixRule struct {
	Prefix string
}

var _ UpliftEntryRule = (*UpliftEntryCodePrefixRule)(nil)

func (u *UpliftEntryCodePrefixRule) Check(item *UpliftEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

type UpliftEntryFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ UpliftEntryRule = (*UpliftEntryFloorValueRangeRule)(nil)

func (u *UpliftEntryFloorValueRangeRule) Check(item *UpliftEntry) []string {
	value := item.FloorValue
	problems := []string{}
	if value < u.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, u.Min))
	}
	if value > u.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, u.Max))
	}
	return problems
}

type UpliftEntryRequiredLabelRule struct {
	Message string
}

var _ UpliftEntryRule = (*UpliftEntryRequiredLabelRule)(nil)

func (u *UpliftEntryRequiredLabelRule) Check(item *UpliftEntry) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{u.Message}
	}
	return []string{}
}

// UpliftEntryValidator runs every rule of a uplift entry.
type UpliftEntryValidator struct {
	Rules []UpliftEntryRule
}

func (u *UpliftEntryValidator) Validate(item *UpliftEntry) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (u *UpliftEntryValidator) RequireValid(item *UpliftEntry) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftEntryValidator) ValidateAll(items []*UpliftEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftEntryValidator() *UpliftEntryValidator {
	return &UpliftEntryValidator{
		Rules: []UpliftEntryRule{
			&UpliftEntryUnitLengthRule{MaxLength: 255},
			&UpliftEntryRequiredUnitRule{Message: "uplift entry needs an entry"},
			&UpliftEntryCodePrefixRule{Prefix: "X"},
			&UpliftEntryFloorValueRangeRule{Min: 8.7, Max: 3383.0},
			&UpliftEntryRequiredLabelRule{Message: "uplift entry needs an entry"},
		},
	}
}

// UpliftEntryStore keeps uplift entries by code.
type UpliftEntryStore interface {
	Find(code string) (*UpliftEntry, bool)
	Save(item *UpliftEntry)
	Remove(code string) bool
	List() []*UpliftEntry
}

// MemoryUpliftEntryStore keeps records in memory, in the order they were first saved.
type MemoryUpliftEntryStore struct {
	Items map[string]*UpliftEntry
	Order []string
}

var _ UpliftEntryStore = (*MemoryUpliftEntryStore)(nil)

func (m *MemoryUpliftEntryStore) Find(code string) (*UpliftEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftEntryStore) Save(item *UpliftEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftEntryStore) Remove(code string) bool {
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

func (m *MemoryUpliftEntryStore) List() []*UpliftEntry {
	out := []*UpliftEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftEntryStore() UpliftEntryStore {
	return &MemoryUpliftEntryStore{Items: map[string]*UpliftEntry{}, Order: []string{}}
}

// CachedUpliftEntryStore serves reads from a short-lived cache in front of another store.
type CachedUpliftEntryStore struct {
	Inner  UpliftEntryStore
	Cache  *cache.TTLCache[*UpliftEntry]
	Hits   int
	Misses int
}

var _ UpliftEntryStore = (*CachedUpliftEntryStore)(nil)

func (c *CachedUpliftEntryStore) Find(code string) (*UpliftEntry, bool) {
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

func (c *CachedUpliftEntryStore) Save(item *UpliftEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftEntryStore) List() []*UpliftEntry {
	return c.Inner.List()
}

func NewCachedUpliftEntryStore(inner UpliftEntryStore, ttl int, clockValue clock.Clock) UpliftEntryStore {
	return &CachedUpliftEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftEntry](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftEntryQuery selects uplift entries. Empty fields match all.
type UpliftEntryQuery struct {
	Region        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (u *UpliftEntryQuery) Matches(item *UpliftEntry) bool {
	if u.Region != "" && text.Normalize(item.Region) != text.Normalize(u.Region) {
		return false
	}
	if item.FloorValue < u.MinFloorValue {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftEntryQuery) Apply(items []*UpliftEntry) []*UpliftEntry {
	matched := collections.Filter(items, func(candidate *UpliftEntry) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftEntries(store UpliftEntryStore, query *UpliftEntryQuery) []*UpliftEntry {
	return query.Apply(store.List())
}

// UpliftEntryReport totals of uplift entries by region.
type UpliftEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (u *UpliftEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(u.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return u.Totals[key] })
	return collections.Take(ranked, count)
}

func (u *UpliftEntryReport) Render() string {
	tableValue := table.NewTable(u.Title, []string{"region", "count", "total", "share"})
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

func BuildUpliftEntryReport(title string, items []*UpliftEntry, clockValue clock.Clock) *UpliftEntryReport {
	groups := collections.GroupBy(items, func(entry *UpliftEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *UpliftEntry) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &UpliftEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeUpliftEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func UpliftEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyUpliftEntry names the band a uplift entry score falls in.
func ClassifyUpliftEntry(score float64) string {
	if score < 4.3 {
		return "low"
	}
	if score < 29.0 {
		return "ok"
	}
	if score < 76.5 {
		return "minimal"
	}
	return "watch"
}

// ProbeUpliftEntry runs the default retry policy against a probe that succeeds late.
func ProbeUpliftEntry() int {
	policy := retry.DefaultPolicy("uplift-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
