package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceProfileStatus where a variance profile is in its life cycle.
type VarianceProfileStatus string

const (
	VarianceProfileStatusIdle     VarianceProfileStatus = "idle"
	VarianceProfileStatusWarming  VarianceProfileStatus = "warming"
	VarianceProfileStatusReady    VarianceProfileStatus = "ready"
	VarianceProfileStatusDraining VarianceProfileStatus = "draining"
	VarianceProfileStatusStopped  VarianceProfileStatus = "stopped"
)

// VarianceProfile is a variance profile. Its code is unique within a tenant.
type VarianceProfile struct {
	Code        string
	Name        string
	Category    string
	ExternalRef string
	Priority    int
	UpdatedAt   int
	Notes       string
	PackSize    int
	ExpiresAt   int
	Status      VarianceProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceProfile) IsTerminal() bool {
	switch v.Status {
	case VarianceProfileStatusStopped:
		return true
	}
	return false
}

func (v *VarianceProfile) CanMoveTo(next VarianceProfileStatus) bool {
	switch v.Status {
	case VarianceProfileStatusIdle:
		return next == VarianceProfileStatusWarming
	case VarianceProfileStatusWarming:
		switch next {
		case VarianceProfileStatusReady, VarianceProfileStatusStopped:
			return true
		}
		return false
	case VarianceProfileStatusReady:
		switch next {
		case VarianceProfileStatusStopped:
			return true
		}
		return false
	case VarianceProfileStatusDraining:
		return next == VarianceProfileStatusStopped
	}
	return false
}

func (v *VarianceProfile) MoveTo(next VarianceProfileStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance profile %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (v *VarianceProfile) Label() string {
	return fmt.Sprintf("%v: %v", v.Code, v.Name)
}

func (v *VarianceProfile) ProjectedValue() float64 {
	return math.Round(float64(v.PackSize)*float64(v.UpdatedAt)*100) / 100
}

func (v *VarianceProfile) Copy() *VarianceProfile {
	return &VarianceProfile{
		Code:        v.Code,
		Name:        v.Name,
		Category:    v.Category,
		ExternalRef: v.ExternalRef,
		Priority:    v.Priority,
		UpdatedAt:   v.UpdatedAt,
		Notes:       v.Notes,
		PackSize:    v.PackSize,
		ExpiresAt:   v.ExpiresAt,
		Status:      v.Status,
	}
}

func (v *VarianceProfile) GroupKey() string {
	return text.Normalize(v.Category)
}

// NewVarianceProfile starts a variance profile in status idle.
func NewVarianceProfile(code string, name string) *VarianceProfile {
	return &VarianceProfile{
		Code:        code,
		Name:        name,
		Category:    "",
		ExternalRef: "",
		Priority:    0,
		UpdatedAt:   0,
		Notes:       "",
		PackSize:    0,
		ExpiresAt:   0,
		Status:      VarianceProfileStatusIdle,
	}
}

// VarianceProfileRule is a rule a variance profile must pass. Check returns its problems, or none.
type VarianceProfileRule interface {
	Check(item *VarianceProfile) []string
}

type VarianceProfileRequiredCategoryRule struct {
	Message string
}

var _ VarianceProfileRule = (*VarianceProfileRequiredCategoryRule)(nil)

func (v *VarianceProfileRequiredCategoryRule) Check(item *VarianceProfile) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceProfileUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ VarianceProfileRule = (*VarianceProfileUpdatedAtRangeRule)(nil)

func (v *VarianceProfileUpdatedAtRangeRule) Check(item *VarianceProfile) []string {
	value := item.UpdatedAt
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceProfilePriorityRangeRule struct {
	Min int
	Max int
}

var _ VarianceProfileRule = (*VarianceProfilePriorityRangeRule)(nil)

func (v *VarianceProfilePriorityRangeRule) Check(item *VarianceProfile) []string {
	value := item.Priority
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceProfileCodePrefixRule struct {
	Prefix string
}

var _ VarianceProfileRule = (*VarianceProfileCodePrefixRule)(nil)

func (v *VarianceProfileCodePrefixRule) Check(item *VarianceProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceProfilePackSizeRangeRule struct {
	Min int
	Max int
}

var _ VarianceProfileRule = (*VarianceProfilePackSizeRangeRule)(nil)

func (v *VarianceProfilePackSizeRangeRule) Check(item *VarianceProfile) []string {
	value := item.PackSize
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

// VarianceProfileValidator runs every rule of a variance profile.
type VarianceProfileValidator struct {
	Rules []VarianceProfileRule
}

func (v *VarianceProfileValidator) Validate(item *VarianceProfile) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceProfileValidator) RequireValid(item *VarianceProfile) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceProfileValidator) ValidateAll(items []*VarianceProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceProfileValidator() *VarianceProfileValidator {
	return &VarianceProfileValidator{
		Rules: []VarianceProfileRule{
			&VarianceProfileRequiredCategoryRule{Message: "variance profile needs this field"},
			&VarianceProfileUpdatedAtRangeRule{Min: 80, Max: 120},
			&VarianceProfilePriorityRangeRule{Min: 32, Max: 1000},
			&VarianceProfileCodePrefixRule{Prefix: "Q"},
			&VarianceProfilePackSizeRangeRule{Min: 64, Max: 86400},
		},
	}
}

// VarianceProfileStore keeps variance profiles by code.
type VarianceProfileStore interface {
	Find(code string) (*VarianceProfile, bool)
	Save(item *VarianceProfile)
	Remove(code string) bool
	List() []*VarianceProfile
}

// MemoryVarianceProfileStore keeps records in memory, in the order they were first saved.
type MemoryVarianceProfileStore struct {
	Items map[string]*VarianceProfile
	Order []string
}

var _ VarianceProfileStore = (*MemoryVarianceProfileStore)(nil)

func (m *MemoryVarianceProfileStore) Find(code string) (*VarianceProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceProfileStore) Save(item *VarianceProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceProfileStore) Remove(code string) bool {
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

func (m *MemoryVarianceProfileStore) List() []*VarianceProfile {
	out := []*VarianceProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceProfileStore() VarianceProfileStore {
	return &MemoryVarianceProfileStore{Items: map[string]*VarianceProfile{}, Order: []string{}}
}

// CachedVarianceProfileStore serves reads from a short-lived cache in front of another store.
type CachedVarianceProfileStore struct {
	Inner  VarianceProfileStore
	Cache  *cache.TTLCache[*VarianceProfile]
	Hits   int
	Misses int
}

var _ VarianceProfileStore = (*CachedVarianceProfileStore)(nil)

func (c *CachedVarianceProfileStore) Find(code string) (*VarianceProfile, bool) {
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

func (c *CachedVarianceProfileStore) Save(item *VarianceProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceProfileStore) List() []*VarianceProfile {
	return c.Inner.List()
}

func NewCachedVarianceProfileStore(inner VarianceProfileStore, ttl int, clockValue clock.Clock) VarianceProfileStore {
	return &CachedVarianceProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceProfileQuery selects variance profiles. Empty fields match all.
type VarianceProfileQuery struct {
	Category     string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (v *VarianceProfileQuery) Matches(item *VarianceProfile) bool {
	if v.Category != "" && text.Normalize(item.Category) != text.Normalize(v.Category) {
		return false
	}
	if item.UpdatedAt < v.MinUpdatedAt {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceProfileQuery) Apply(items []*VarianceProfile) []*VarianceProfile {
	matched := collections.Filter(items, func(candidate *VarianceProfile) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceProfiles(store VarianceProfileStore, query *VarianceProfileQuery) []*VarianceProfile {
	return query.Apply(store.List())
}

// VarianceProfileReport totals of variance profiles by category.
type VarianceProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceProfileReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"category", "count", "total", "share"})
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

func BuildVarianceProfileReport(title string, items []*VarianceProfile, clockValue clock.Clock) *VarianceProfileReport {
	groups := collections.GroupBy(items, func(entry *VarianceProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceProfile) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeVarianceProfile runs the default retry policy against a probe that succeeds late.
func ProbeVarianceProfile() int {
	policy := retry.DefaultPolicy("variance-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func VarianceProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeVarianceProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
