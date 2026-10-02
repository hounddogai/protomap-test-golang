// Package profile holds the lookbook profile records of clienteling's lookbook work, and the rules, stores,
// and calculations around them.
package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LookbookProfileStatus where a lookbook profile is in its life cycle.
type LookbookProfileStatus string

const (
	LookbookProfileStatusProposed  LookbookProfileStatus = "proposed"
	LookbookProfileStatusApproved  LookbookProfileStatus = "approved"
	LookbookProfileStatusRejected  LookbookProfileStatus = "rejected"
	LookbookProfileStatusWithdrawn LookbookProfileStatus = "withdrawn"
)

// LookbookProfile is a lookbook profile. Its code is unique within a tenant.
type LookbookProfile struct {
	Code     string
	Title    string
	Category string
	Visible  bool
	Retries  int
	Status   LookbookProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookProfile) IsTerminal() bool {
	switch l.Status {
	case LookbookProfileStatusWithdrawn:
		return true
	}
	return false
}

func (l *LookbookProfile) CanMoveTo(next LookbookProfileStatus) bool {
	switch l.Status {
	case LookbookProfileStatusProposed:
		switch next {
		case LookbookProfileStatusRejected:
			return true
		}
		return false
	case LookbookProfileStatusApproved:
		switch next {
		case LookbookProfileStatusRejected:
			return true
		}
		return false
	case LookbookProfileStatusRejected:
		return next == LookbookProfileStatusWithdrawn
	}
	return false
}

func (l *LookbookProfile) MoveTo(next LookbookProfileStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook profile %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LookbookProfile) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Title)
}

func (l *LookbookProfile) MeasuredValue() float64 {
	return float64(l.Retries)
}

func (l *LookbookProfile) Copy() *LookbookProfile {
	return &LookbookProfile{
		Code:     l.Code,
		Title:    l.Title,
		Category: l.Category,
		Visible:  l.Visible,
		Retries:  l.Retries,
		Status:   l.Status,
	}
}

func (l *LookbookProfile) GroupKey() string {
	return text.Normalize(l.Category)
}

// NewLookbookProfile starts a lookbook profile in status proposed.
func NewLookbookProfile(code string, title string) *LookbookProfile {
	return &LookbookProfile{
		Code:     code,
		Title:    title,
		Category: "",
		Visible:  false,
		Retries:  0,
		Status:   LookbookProfileStatusProposed,
	}
}

// LookbookProfileStore keeps lookbook profiles by code.
type LookbookProfileStore interface {
	Find(code string) (*LookbookProfile, bool)
	Save(item *LookbookProfile)
	Remove(code string) bool
	List() []*LookbookProfile
}

// MemoryLookbookProfileStore keeps records in memory, in the order they were first saved.
type MemoryLookbookProfileStore struct {
	Items map[string]*LookbookProfile
	Order []string
}

var _ LookbookProfileStore = (*MemoryLookbookProfileStore)(nil)

func (m *MemoryLookbookProfileStore) Find(code string) (*LookbookProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookProfileStore) Save(item *LookbookProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookProfileStore) Remove(code string) bool {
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

func (m *MemoryLookbookProfileStore) List() []*LookbookProfile {
	out := []*LookbookProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookProfileStore() LookbookProfileStore {
	return &MemoryLookbookProfileStore{Items: map[string]*LookbookProfile{}, Order: []string{}}
}

// CachedLookbookProfileStore serves reads from a short-lived cache in front of another store.
type CachedLookbookProfileStore struct {
	Inner  LookbookProfileStore
	Cache  *cache.TTLCache[*LookbookProfile]
	Hits   int
	Misses int
}

var _ LookbookProfileStore = (*CachedLookbookProfileStore)(nil)

func (c *CachedLookbookProfileStore) Find(code string) (*LookbookProfile, bool) {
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

func (c *CachedLookbookProfileStore) Save(item *LookbookProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookProfileStore) List() []*LookbookProfile {
	return c.Inner.List()
}

func NewCachedLookbookProfileStore(inner LookbookProfileStore, ttl int, clockValue clock.Clock) LookbookProfileStore {
	return &CachedLookbookProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookProfile](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookProfileQuery selects lookbook profiles. Empty fields match all.
type LookbookProfileQuery struct {
	Category   string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (l *LookbookProfileQuery) Matches(item *LookbookProfile) bool {
	if l.Category != "" && text.Normalize(item.Category) != text.Normalize(l.Category) {
		return false
	}
	if item.Retries < l.MinRetries {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookProfileQuery) Apply(items []*LookbookProfile) []*LookbookProfile {
	matched := collections.Filter(items, func(candidate *LookbookProfile) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookProfiles(store LookbookProfileStore, query *LookbookProfileQuery) []*LookbookProfile {
	return query.Apply(store.List())
}

// LookbookProfileStep is one step of the lookbook profile calculation.
type LookbookProfileStep interface {
	Describe() string
	Adjust(item *LookbookProfile, value float64) float64
}

type FlaggedLookbookProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookProfileStep = (*FlaggedLookbookProfileAdjuster)(nil)

func (f *FlaggedLookbookProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookProfileAdjuster) Adjust(item *LookbookProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingLookbookProfileAdjuster struct {
	Step float64
}

var _ LookbookProfileStep = (*RoundingLookbookProfileAdjuster)(nil)

func (r *RoundingLookbookProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookProfileAdjuster) Adjust(item *LookbookProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LookbookProfileRetriesOffsetAdjuster struct {
	Weight float64
}

var _ LookbookProfileStep = (*LookbookProfileRetriesOffsetAdjuster)(nil)

func (l *LookbookProfileRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", l.Weight)
}

func (l *LookbookProfileRetriesOffsetAdjuster) Adjust(item *LookbookProfile, value float64) float64 {
	return value + float64(item.Retries)*l.Weight
}

// LookbookProfileEngine runs the lookbook profile steps in order and keeps a trace of each.
type LookbookProfileEngine struct {
	Steps   []LookbookProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookProfileEngine) Compute(item *LookbookProfile) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LookbookProfileEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookProfileEngine) EvaluateAll(items []*LookbookProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLookbookProfileEngine(flagsValue *flags.Registry) *LookbookProfileEngine {
	return &LookbookProfileEngine{
		Steps: []LookbookProfileStep{
			&FlaggedLookbookProfileAdjuster{Flags: flagsValue, Flag: "lookbook-profile-weighted", Percent: -0.6},
			&RoundingLookbookProfileAdjuster{Step: 0.5},
			&LookbookProfileRetriesOffsetAdjuster{Weight: 0.46},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 94903.4,
	}
}

// LookbookProfileView how screens and exports show a lookbook profile.
type LookbookProfileView struct {
	Code        string
	Title       string
	Category    string
	Visible     string
	Retries     string
	StatusLabel string
}

func ToLookbookProfileView(item *LookbookProfile) *LookbookProfileView {
	return &LookbookProfileView{
		Code:        item.Code,
		Title:       item.Title,
		Category:    text.Truncate(item.Category, 80),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Retries:     strconv.Itoa(item.Retries),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLookbookProfileViews(items []*LookbookProfile) []*LookbookProfileView {
	views := []*LookbookProfileView{}
	for _, item := range items {
		views = append(views, ToLookbookProfileView(item))
	}
	return views
}

func SumLookbookProfileView(view *LookbookProfileView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedRetries), nil
}

// LookbookProfileReport totals of lookbook profiles by category.
type LookbookProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookProfileReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLookbookProfileReport(title string, items []*LookbookProfile, clockValue clock.Clock) *LookbookProfileReport {
	groups := collections.GroupBy(items, func(entry *LookbookProfile) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LookbookProfile) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LookbookProfileReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClassifyLookbookProfile names the band a lookbook profile score falls in.
func ClassifyLookbookProfile(score float64) string {
	if score < 84.1 {
		return "ok"
	}
	if score < 84.3 {
		return "critical"
	}
	return "minimal"
}

func MergeLookbookProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// LookbookProfileBudgetFit counts how many amounts fit in a budget of 4379.0, in order.
func LookbookProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4379.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
