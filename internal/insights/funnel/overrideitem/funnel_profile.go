package overrideitem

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

// FunnelProfileStatus where a funnel profile is in its life cycle.
type FunnelProfileStatus string

const (
	FunnelProfileStatusPlanned    FunnelProfileStatus = "planned"
	FunnelProfileStatusScheduled  FunnelProfileStatus = "scheduled"
	FunnelProfileStatusInProgress FunnelProfileStatus = "in_progress"
	FunnelProfileStatusCompleted  FunnelProfileStatus = "completed"
	FunnelProfileStatusCancelled  FunnelProfileStatus = "cancelled"
)

// FunnelProfile is one funnel profile, with what the planners need to act on it.
type FunnelProfile struct {
	Code        string
	Title       string
	TaxCode     string
	Rate        float64
	Attempts    int
	ShelfCode   string
	Revision    int
	ExternalRef string
	Weight      float64
	Status      FunnelProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FunnelProfile) IsTerminal() bool {
	switch f.Status {
	case FunnelProfileStatusCancelled:
		return true
	}
	return false
}

func (f *FunnelProfile) CanMoveTo(next FunnelProfileStatus) bool {
	switch f.Status {
	case FunnelProfileStatusPlanned:
		switch next {
		case FunnelProfileStatusCompleted:
			return true
		}
		return false
	case FunnelProfileStatusScheduled:
		switch next {
		case FunnelProfileStatusInProgress:
			return true
		}
		return false
	case FunnelProfileStatusInProgress:
		switch next {
		case FunnelProfileStatusCompleted, FunnelProfileStatusCancelled:
			return true
		}
		return false
	case FunnelProfileStatusCompleted:
		switch next {
		case FunnelProfileStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FunnelProfile) MoveTo(next FunnelProfileStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("funnel profile %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Revision += 1
	return nil
}

func (f *FunnelProfile) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FunnelProfile) ProjectedVolume() float64 {
	return math.Round(float64(f.Revision)*f.Rate*100) / 100
}

func (f *FunnelProfile) Copy() *FunnelProfile {
	return &FunnelProfile{
		Code:        f.Code,
		Title:       f.Title,
		TaxCode:     f.TaxCode,
		Rate:        f.Rate,
		Attempts:    f.Attempts,
		ShelfCode:   f.ShelfCode,
		Revision:    f.Revision,
		ExternalRef: f.ExternalRef,
		Weight:      f.Weight,
		Status:      f.Status,
	}
}

func (f *FunnelProfile) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFunnelProfile starts a funnel profile in status planned.
func NewFunnelProfile(code string, title string) *FunnelProfile {
	return &FunnelProfile{
		Code:        code,
		Title:       title,
		TaxCode:     "",
		Rate:        0.0,
		Attempts:    0,
		ShelfCode:   "",
		Revision:    0,
		ExternalRef: "",
		Weight:      0.0,
		Status:      FunnelProfileStatusPlanned,
	}
}

// FunnelProfileRule is a rule a funnel profile must pass. Check returns its problems, or none.
type FunnelProfileRule interface {
	Check(item *FunnelProfile) []string
}

type FunnelProfileCodePrefixRule struct {
	Prefix string
}

var _ FunnelProfileRule = (*FunnelProfileCodePrefixRule)(nil)

func (f *FunnelProfileCodePrefixRule) Check(item *FunnelProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FunnelProfileShelfCodeLengthRule struct {
	MaxLength int
}

var _ FunnelProfileRule = (*FunnelProfileShelfCodeLengthRule)(nil)

func (f *FunnelProfileShelfCodeLengthRule) Check(item *FunnelProfile) []string {
	size := len(item.ShelfCode)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FunnelProfileRevisionRangeRule struct {
	Min int
	Max int
}

var _ FunnelProfileRule = (*FunnelProfileRevisionRangeRule)(nil)

func (f *FunnelProfileRevisionRangeRule) Check(item *FunnelProfile) []string {
	value := item.Revision
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("revision %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FunnelProfileTitleLengthRule struct {
	MaxLength int
}

var _ FunnelProfileRule = (*FunnelProfileTitleLengthRule)(nil)

func (f *FunnelProfileTitleLengthRule) Check(item *FunnelProfile) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FunnelProfileValidator runs every rule of a funnel profile.
type FunnelProfileValidator struct {
	Rules []FunnelProfileRule
}

func (f *FunnelProfileValidator) Validate(item *FunnelProfile) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FunnelProfileValidator) RequireValid(item *FunnelProfile) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FunnelProfileValidator) ValidateAll(items []*FunnelProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFunnelProfileValidator() *FunnelProfileValidator {
	return &FunnelProfileValidator{
		Rules: []FunnelProfileRule{
			&FunnelProfileCodePrefixRule{Prefix: "OPS"},
			&FunnelProfileShelfCodeLengthRule{MaxLength: 3600},
			&FunnelProfileRevisionRangeRule{Min: 120, Max: 1000},
			&FunnelProfileTitleLengthRule{MaxLength: 32},
		},
	}
}

// FunnelProfileStore keeps funnel profiles by code.
type FunnelProfileStore interface {
	Find(code string) (*FunnelProfile, bool)
	Save(item *FunnelProfile)
	Remove(code string) bool
	List() []*FunnelProfile
}

// MemoryFunnelProfileStore keeps records in memory, in the order they were first saved.
type MemoryFunnelProfileStore struct {
	Items map[string]*FunnelProfile
	Order []string
}

var _ FunnelProfileStore = (*MemoryFunnelProfileStore)(nil)

func (m *MemoryFunnelProfileStore) Find(code string) (*FunnelProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFunnelProfileStore) Save(item *FunnelProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFunnelProfileStore) Remove(code string) bool {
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

func (m *MemoryFunnelProfileStore) List() []*FunnelProfile {
	out := []*FunnelProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFunnelProfileStore() FunnelProfileStore {
	return &MemoryFunnelProfileStore{Items: map[string]*FunnelProfile{}, Order: []string{}}
}

// CachedFunnelProfileStore serves reads from a short-lived cache in front of another store.
type CachedFunnelProfileStore struct {
	Inner  FunnelProfileStore
	Cache  *cache.TTLCache[*FunnelProfile]
	Hits   int
	Misses int
}

var _ FunnelProfileStore = (*CachedFunnelProfileStore)(nil)

func (c *CachedFunnelProfileStore) Find(code string) (*FunnelProfile, bool) {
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

func (c *CachedFunnelProfileStore) Save(item *FunnelProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFunnelProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFunnelProfileStore) List() []*FunnelProfile {
	return c.Inner.List()
}

func NewCachedFunnelProfileStore(inner FunnelProfileStore, ttl int, clockValue clock.Clock) FunnelProfileStore {
	return &CachedFunnelProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FunnelProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FunnelProfileQuery selects funnel profiles. Empty fields match all.
type FunnelProfileQuery struct {
	Title    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (f *FunnelProfileQuery) Matches(item *FunnelProfile) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Rate < f.MinRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FunnelProfileQuery) Apply(items []*FunnelProfile) []*FunnelProfile {
	matched := collections.Filter(items, func(candidate *FunnelProfile) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFunnelProfiles(store FunnelProfileStore, query *FunnelProfileQuery) []*FunnelProfile {
	return query.Apply(store.List())
}

// FunnelProfileReport totals of funnel profiles by title.
type FunnelProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FunnelProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FunnelProfileReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFunnelProfileReport(title string, items []*FunnelProfile, clockValue clock.Clock) *FunnelProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &FunnelProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyFunnelProfile names the band a funnel profile score falls in.
func ClassifyFunnelProfile(score float64) string {
	if score < 53.5 {
		return "watch"
	}
	if score < 54.1 {
		return "critical"
	}
	return "minimal"
}

func FunnelProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func FunnelProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
