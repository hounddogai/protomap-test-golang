package reservation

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

// FallbackStylistDraftStatus where a fallback stylist draft is in its life cycle.
type FallbackStylistDraftStatus string

const (
	FallbackStylistDraftStatusIdle     FallbackStylistDraftStatus = "idle"
	FallbackStylistDraftStatusWarming  FallbackStylistDraftStatus = "warming"
	FallbackStylistDraftStatusReady    FallbackStylistDraftStatus = "ready"
	FallbackStylistDraftStatusDraining FallbackStylistDraftStatus = "draining"
	FallbackStylistDraftStatusStopped  FallbackStylistDraftStatus = "stopped"
)

// FallbackStylistDraft is a fallback stylist draft. Its code is unique within a tenant.
type FallbackStylistDraft struct {
	Code        string
	Name        string
	Active      bool
	Attributes  map[string]string
	Notes       string
	ExternalRef string
	Quantity    int
	Status      FallbackStylistDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackStylistDraft) IsTerminal() bool {
	switch f.Status {
	case FallbackStylistDraftStatusStopped:
		return true
	}
	return false
}

func (f *FallbackStylistDraft) CanMoveTo(next FallbackStylistDraftStatus) bool {
	switch f.Status {
	case FallbackStylistDraftStatusIdle:
		return next == FallbackStylistDraftStatusReady || next == FallbackStylistDraftStatusDraining
	case FallbackStylistDraftStatusWarming:
		return next == FallbackStylistDraftStatusReady || next == FallbackStylistDraftStatusDraining
	case FallbackStylistDraftStatusReady:
		switch next {
		case FallbackStylistDraftStatusStopped:
			return true
		}
		return false
	case FallbackStylistDraftStatusDraining:
		return next == FallbackStylistDraftStatusStopped
	}
	return false
}

func (f *FallbackStylistDraft) MoveTo(next FallbackStylistDraftStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback stylist draft %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackStylistDraft) Label() string {
	return fmt.Sprintf("%v %v", "fallback stylist draft", f.Code)
}

func (f *FallbackStylistDraft) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FallbackStylistDraft) MeasuredValue() float64 {
	return float64(f.Quantity)
}

func (f *FallbackStylistDraft) Copy() *FallbackStylistDraft {
	return &FallbackStylistDraft{
		Code:        f.Code,
		Name:        f.Name,
		Active:      f.Active,
		Attributes:  f.Attributes,
		Notes:       f.Notes,
		ExternalRef: f.ExternalRef,
		Quantity:    f.Quantity,
		Status:      f.Status,
	}
}

func (f *FallbackStylistDraft) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFallbackStylistDraft starts a fallback stylist draft in status idle.
func NewFallbackStylistDraft(code string, name string) *FallbackStylistDraft {
	return &FallbackStylistDraft{
		Code:        code,
		Name:        name,
		Active:      false,
		Attributes:  map[string]string{},
		Notes:       "",
		ExternalRef: "",
		Quantity:    0,
		Status:      FallbackStylistDraftStatusIdle,
	}
}

// FallbackStylistDraftStore keeps fallback stylist drafts by code.
type FallbackStylistDraftStore interface {
	Find(code string) (*FallbackStylistDraft, bool)
	Save(item *FallbackStylistDraft)
	Remove(code string) bool
	List() []*FallbackStylistDraft
}

// MemoryFallbackStylistDraftStore keeps records in memory, in the order they were first saved.
type MemoryFallbackStylistDraftStore struct {
	Items map[string]*FallbackStylistDraft
	Order []string
}

var _ FallbackStylistDraftStore = (*MemoryFallbackStylistDraftStore)(nil)

func (m *MemoryFallbackStylistDraftStore) Find(code string) (*FallbackStylistDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackStylistDraftStore) Save(item *FallbackStylistDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackStylistDraftStore) Remove(code string) bool {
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

func (m *MemoryFallbackStylistDraftStore) List() []*FallbackStylistDraft {
	out := []*FallbackStylistDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackStylistDraftStore() FallbackStylistDraftStore {
	return &MemoryFallbackStylistDraftStore{Items: map[string]*FallbackStylistDraft{}, Order: []string{}}
}

// CachedFallbackStylistDraftStore serves reads from a short-lived cache in front of another store.
type CachedFallbackStylistDraftStore struct {
	Inner  FallbackStylistDraftStore
	Cache  *cache.TTLCache[*FallbackStylistDraft]
	Hits   int
	Misses int
}

var _ FallbackStylistDraftStore = (*CachedFallbackStylistDraftStore)(nil)

func (c *CachedFallbackStylistDraftStore) Find(code string) (*FallbackStylistDraft, bool) {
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

func (c *CachedFallbackStylistDraftStore) Save(item *FallbackStylistDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackStylistDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackStylistDraftStore) List() []*FallbackStylistDraft {
	return c.Inner.List()
}

func NewCachedFallbackStylistDraftStore(inner FallbackStylistDraftStore, ttl int, clockValue clock.Clock) FallbackStylistDraftStore {
	return &CachedFallbackStylistDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackStylistDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackStylistDraftQuery selects fallback stylist drafts. Empty fields match all.
type FallbackStylistDraftQuery struct {
	Name        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (f *FallbackStylistDraftQuery) Matches(item *FallbackStylistDraft) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Quantity < f.MinQuantity {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackStylistDraftQuery) Apply(items []*FallbackStylistDraft) []*FallbackStylistDraft {
	matched := collections.Filter(items, func(candidate *FallbackStylistDraft) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackStylistDrafts(store FallbackStylistDraftStore, query *FallbackStylistDraftQuery) []*FallbackStylistDraft {
	return query.Apply(store.List())
}

// FallbackStylistDraftStep is one step of the fallback stylist draft calculation.
type FallbackStylistDraftStep interface {
	Describe() string
	Adjust(item *FallbackStylistDraft, value float64) float64
}

type MinimumFallbackStylistDraftAdjuster struct {
	Minimum float64
}

var _ FallbackStylistDraftStep = (*MinimumFallbackStylistDraftAdjuster)(nil)

func (m *MinimumFallbackStylistDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackStylistDraftAdjuster) Adjust(item *FallbackStylistDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFallbackStylistDraftAdjuster struct {
	Cap float64
}

var _ FallbackStylistDraftStep = (*CapFallbackStylistDraftAdjuster)(nil)

func (c *CapFallbackStylistDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackStylistDraftAdjuster) Adjust(item *FallbackStylistDraft, value float64) float64 {
	return min(value, c.Cap)
}

type PercentFallbackStylistDraftAdjuster struct {
	Percent float64
}

var _ FallbackStylistDraftStep = (*PercentFallbackStylistDraftAdjuster)(nil)

func (p *PercentFallbackStylistDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackStylistDraftAdjuster) Adjust(item *FallbackStylistDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FallbackStylistDraftQuantityOffsetAdjuster struct {
	Weight float64
}

var _ FallbackStylistDraftStep = (*FallbackStylistDraftQuantityOffsetAdjuster)(nil)

func (f *FallbackStylistDraftQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", f.Weight)
}

func (f *FallbackStylistDraftQuantityOffsetAdjuster) Adjust(item *FallbackStylistDraft, value float64) float64 {
	return value + float64(item.Quantity)*f.Weight
}

type FlaggedFallbackStylistDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackStylistDraftStep = (*FlaggedFallbackStylistDraftAdjuster)(nil)

func (f *FlaggedFallbackStylistDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackStylistDraftAdjuster) Adjust(item *FallbackStylistDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFallbackStylistDraftAdjuster struct {
	Step float64
}

var _ FallbackStylistDraftStep = (*RoundingFallbackStylistDraftAdjuster)(nil)

func (r *RoundingFallbackStylistDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackStylistDraftAdjuster) Adjust(item *FallbackStylistDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FallbackStylistDraftEngine runs the fallback stylist draft steps in order and keeps a trace of each.
type FallbackStylistDraftEngine struct {
	Steps   []FallbackStylistDraftStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackStylistDraftEngine) Evaluate(item *FallbackStylistDraft) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackStylistDraftEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackStylistDraftEngine) EvaluateAll(items []*FallbackStylistDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFallbackStylistDraftEngine(flagsValue *flags.Registry) *FallbackStylistDraftEngine {
	return &FallbackStylistDraftEngine{
		Steps: []FallbackStylistDraftStep{
			&MinimumFallbackStylistDraftAdjuster{Minimum: 22.7},
			&CapFallbackStylistDraftAdjuster{Cap: 19954.0},
			&PercentFallbackStylistDraftAdjuster{Percent: -22.9},
			&FallbackStylistDraftQuantityOffsetAdjuster{Weight: 0.17},
			&FlaggedFallbackStylistDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-stylist-draft-weighted",
				Percent: -3.7,
			},
			&RoundingFallbackStylistDraftAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 97829.2,
	}
}

// FallbackStylistDraftReport totals of fallback stylist drafts by name.
type FallbackStylistDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackStylistDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackStylistDraftReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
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

func BuildFallbackStylistDraftReport(title string, items []*FallbackStylistDraft, clockValue clock.Clock) *FallbackStylistDraftReport {
	groups := collections.GroupBy(items, func(entry *FallbackStylistDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackStylistDraft) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackStylistDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyFallbackStylistDraft names the band a fallback stylist draft score falls in.
func ClassifyFallbackStylistDraft(score float64) string {
	if score < 2.1 {
		return "minimal"
	}
	if score < 50.2 {
		return "high"
	}
	return "critical"
}

func FallbackStylistDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.14
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FallbackStylistDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}
