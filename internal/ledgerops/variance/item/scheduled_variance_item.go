// Package item holds the scheduled variance item records of ledgerops's variance work, and the rules, stores,
// and calculations around them.
package item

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledVarianceItemStatus where a scheduled variance item is in its life cycle.
type ScheduledVarianceItemStatus string

const (
	ScheduledVarianceItemStatusOpen     ScheduledVarianceItemStatus = "open"
	ScheduledVarianceItemStatusInReview ScheduledVarianceItemStatus = "in_review"
	ScheduledVarianceItemStatusResolved ScheduledVarianceItemStatus = "resolved"
	ScheduledVarianceItemStatusReopened ScheduledVarianceItemStatus = "reopened"
	ScheduledVarianceItemStatusArchived ScheduledVarianceItemStatus = "archived"
)

// ScheduledVarianceItem is the record of a scheduled variance item and its current status.
type ScheduledVarianceItem struct {
	Code      string
	Label     string
	Retries   int
	Reviewer  string
	UpdatedAt int
	Status    ScheduledVarianceItemStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledVarianceItem) IsTerminal() bool {
	switch s.Status {
	case ScheduledVarianceItemStatusArchived:
		return true
	}
	return false
}

func (s *ScheduledVarianceItem) CanMoveTo(next ScheduledVarianceItemStatus) bool {
	switch s.Status {
	case ScheduledVarianceItemStatusOpen:
		switch next {
		case ScheduledVarianceItemStatusInReview, ScheduledVarianceItemStatusResolved:
			return true
		}
		return false
	case ScheduledVarianceItemStatusInReview:
		return next == ScheduledVarianceItemStatusResolved || next == ScheduledVarianceItemStatusReopened
	case ScheduledVarianceItemStatusResolved:
		return next == ScheduledVarianceItemStatusReopened || next == ScheduledVarianceItemStatusArchived
	case ScheduledVarianceItemStatusReopened:
		return next == ScheduledVarianceItemStatusArchived
	}
	return false
}

func (s *ScheduledVarianceItem) MoveTo(next ScheduledVarianceItemStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled variance item %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *ScheduledVarianceItem) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Label)
}

func (s *ScheduledVarianceItem) ProjectedVolume() float64 {
	return math.Round((float64(s.Retries)-float64(s.UpdatedAt))*100) / 100
}

func (s *ScheduledVarianceItem) Copy() *ScheduledVarianceItem {
	return &ScheduledVarianceItem{
		Code:      s.Code,
		Label:     s.Label,
		Retries:   s.Retries,
		Reviewer:  s.Reviewer,
		UpdatedAt: s.UpdatedAt,
		Status:    s.Status,
	}
}

func (s *ScheduledVarianceItem) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledVarianceItem starts a scheduled variance item in status open.
func NewScheduledVarianceItem(code string, label string) *ScheduledVarianceItem {
	return &ScheduledVarianceItem{
		Code:      code,
		Label:     label,
		Retries:   0,
		Reviewer:  "",
		UpdatedAt: 0,
		Status:    ScheduledVarianceItemStatusOpen,
	}
}

// ScheduledVarianceItemRule is a rule a scheduled variance item must pass. Check returns its problems, or
// none.
type ScheduledVarianceItemRule interface {
	Check(itemValue *ScheduledVarianceItem) []string
}

type ScheduledVarianceItemCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledVarianceItemRule = (*ScheduledVarianceItemCodeLengthRule)(nil)

func (s *ScheduledVarianceItemCodeLengthRule) Check(itemValue *ScheduledVarianceItem) []string {
	size := len(itemValue.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledVarianceItemReviewerLengthRule struct {
	MaxLength int
}

var _ ScheduledVarianceItemRule = (*ScheduledVarianceItemReviewerLengthRule)(nil)

func (s *ScheduledVarianceItemReviewerLengthRule) Check(itemValue *ScheduledVarianceItem) []string {
	size := len(itemValue.Reviewer)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledVarianceItemRequiredLabelRule struct {
	Message string
}

var _ ScheduledVarianceItemRule = (*ScheduledVarianceItemRequiredLabelRule)(nil)

func (s *ScheduledVarianceItemRequiredLabelRule) Check(itemValue *ScheduledVarianceItem) []string {
	if strings.TrimSpace(itemValue.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledVarianceItemValidator runs every rule of a scheduled variance item.
type ScheduledVarianceItemValidator struct {
	Rules []ScheduledVarianceItemRule
}

func (s *ScheduledVarianceItemValidator) Validate(itemValue *ScheduledVarianceItem) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(itemValue) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledVarianceItemValidator) RequireValid(itemValue *ScheduledVarianceItem) error {
	problems := s.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledVarianceItemValidator) ValidateAll(items []*ScheduledVarianceItem) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := s.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultScheduledVarianceItemValidator() *ScheduledVarianceItemValidator {
	return &ScheduledVarianceItemValidator{
		Rules: []ScheduledVarianceItemRule{
			&ScheduledVarianceItemCodeLengthRule{MaxLength: 3600},
			&ScheduledVarianceItemReviewerLengthRule{MaxLength: 64},
			&ScheduledVarianceItemRequiredLabelRule{Message: "scheduled variance item needs a value"},
		},
	}
}

// ScheduledVarianceItemStore keeps scheduled variance items by code.
type ScheduledVarianceItemStore interface {
	Find(code string) (*ScheduledVarianceItem, bool)
	Save(itemValue *ScheduledVarianceItem)
	Remove(code string) bool
	List() []*ScheduledVarianceItem
}

// MemoryScheduledVarianceItemStore keeps records in memory, in the order they were first saved.
type MemoryScheduledVarianceItemStore struct {
	Items map[string]*ScheduledVarianceItem
	Order []string
}

var _ ScheduledVarianceItemStore = (*MemoryScheduledVarianceItemStore)(nil)

func (m *MemoryScheduledVarianceItemStore) Find(code string) (*ScheduledVarianceItem, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledVarianceItemStore) Save(itemValue *ScheduledVarianceItem) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryScheduledVarianceItemStore) Remove(code string) bool {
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

func (m *MemoryScheduledVarianceItemStore) List() []*ScheduledVarianceItem {
	out := []*ScheduledVarianceItem{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledVarianceItemStore() ScheduledVarianceItemStore {
	return &MemoryScheduledVarianceItemStore{Items: map[string]*ScheduledVarianceItem{}, Order: []string{}}
}

// CachedScheduledVarianceItemStore serves reads from a short-lived cache in front of another store.
type CachedScheduledVarianceItemStore struct {
	Inner  ScheduledVarianceItemStore
	Cache  *cache.TTLCache[*ScheduledVarianceItem]
	Hits   int
	Misses int
}

var _ ScheduledVarianceItemStore = (*CachedScheduledVarianceItemStore)(nil)

func (c *CachedScheduledVarianceItemStore) Find(code string) (*ScheduledVarianceItem, bool) {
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

func (c *CachedScheduledVarianceItemStore) Save(itemValue *ScheduledVarianceItem) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedScheduledVarianceItemStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledVarianceItemStore) List() []*ScheduledVarianceItem {
	return c.Inner.List()
}

func NewCachedScheduledVarianceItemStore(inner ScheduledVarianceItemStore, ttl int, clockValue clock.Clock) ScheduledVarianceItemStore {
	return &CachedScheduledVarianceItemStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledVarianceItem](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledVarianceItemQuery selects scheduled variance items. Empty fields match all.
type ScheduledVarianceItemQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (s *ScheduledVarianceItemQuery) Matches(itemValue *ScheduledVarianceItem) bool {
	if s.Label != "" && text.Normalize(itemValue.Label) != text.Normalize(s.Label) {
		return false
	}
	if itemValue.Retries < s.MinRetries {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (s *ScheduledVarianceItemQuery) Apply(items []*ScheduledVarianceItem) []*ScheduledVarianceItem {
	matched := collections.Filter(items, func(candidate *ScheduledVarianceItem) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledVarianceItems(store ScheduledVarianceItemStore, query *ScheduledVarianceItemQuery) []*ScheduledVarianceItem {
	return query.Apply(store.List())
}

// ScheduledVarianceItemModifier is one step of the scheduled variance item calculation.
type ScheduledVarianceItemModifier interface {
	Describe() string
	Adjust(itemValue *ScheduledVarianceItem, value float64) float64
}

type RoundingScheduledVarianceItemAdjuster struct {
	Step float64
}

var _ ScheduledVarianceItemModifier = (*RoundingScheduledVarianceItemAdjuster)(nil)

func (r *RoundingScheduledVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledVarianceItemAdjuster) Adjust(itemValue *ScheduledVarianceItem, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentScheduledVarianceItemAdjuster struct {
	Percent float64
}

var _ ScheduledVarianceItemModifier = (*PercentScheduledVarianceItemAdjuster)(nil)

func (p *PercentScheduledVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledVarianceItemAdjuster) Adjust(itemValue *ScheduledVarianceItem, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumScheduledVarianceItemAdjuster struct {
	Minimum float64
}

var _ ScheduledVarianceItemModifier = (*MinimumScheduledVarianceItemAdjuster)(nil)

func (m *MinimumScheduledVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledVarianceItemAdjuster) Adjust(itemValue *ScheduledVarianceItem, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ScheduledVarianceItemUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledVarianceItemModifier = (*ScheduledVarianceItemUpdatedAtOffsetAdjuster)(nil)

func (s *ScheduledVarianceItemUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", s.Weight)
}

func (s *ScheduledVarianceItemUpdatedAtOffsetAdjuster) Adjust(itemValue *ScheduledVarianceItem, value float64) float64 {
	return value + float64(itemValue.UpdatedAt)*s.Weight
}

type TieredScheduledVarianceItemAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledVarianceItemModifier = (*TieredScheduledVarianceItemAdjuster)(nil)

func (tsvia *TieredScheduledVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsvia.Bounds))
}

func (tsvia *TieredScheduledVarianceItemAdjuster) Adjust(itemValue *ScheduledVarianceItem, value float64) float64 {
	for index := range len(tsvia.Bounds) {
		if value <= tsvia.Bounds[index] && index < len(tsvia.Rates) {
			return value * tsvia.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledVarianceItemAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledVarianceItemModifier = (*FlaggedScheduledVarianceItemAdjuster)(nil)

func (f *FlaggedScheduledVarianceItemAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledVarianceItemAdjuster) Adjust(itemValue *ScheduledVarianceItem, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, itemValue.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScheduledVarianceItemEngine runs the scheduled variance item steps in order and keeps a trace of each.
type ScheduledVarianceItemEngine struct {
	Steps   []ScheduledVarianceItemModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledVarianceItemEngine) Price(itemValue *ScheduledVarianceItem) float64 {
	current := itemValue.ProjectedVolume()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(itemValue, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScheduledVarianceItemEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledVarianceItemEngine) EvaluateAll(items []*ScheduledVarianceItem) map[string]float64 {
	results := map[string]float64{}
	for _, itemValue := range items {
		results[itemValue.Code] = s.Price(itemValue)
	}
	return results
}

func DefaultScheduledVarianceItemEngine(flagsValue *flags.Registry) *ScheduledVarianceItemEngine {
	return &ScheduledVarianceItemEngine{
		Steps: []ScheduledVarianceItemModifier{
			&RoundingScheduledVarianceItemAdjuster{Step: 0.05},
			&PercentScheduledVarianceItemAdjuster{Percent: 18.9},
			&MinimumScheduledVarianceItemAdjuster{Minimum: 44.3},
			&ScheduledVarianceItemUpdatedAtOffsetAdjuster{Weight: 0.21},
			&TieredScheduledVarianceItemAdjuster{
				Bounds: []float64{6411.0, 7981.0, 9486.0},
				Rates:  []float64{0.88, 1.14, 0.96},
			},
			&FlaggedScheduledVarianceItemAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-variance-item-manual",
				Percent: -0.8,
			},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 38341.9,
	}
}

// ScheduledVarianceItemReport totals of scheduled variance items by label.
type ScheduledVarianceItemReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledVarianceItemReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledVarianceItemReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildScheduledVarianceItemReport(title string, items []*ScheduledVarianceItem, clockValue clock.Clock) *ScheduledVarianceItemReport {
	groups := collections.GroupBy(items, func(entry *ScheduledVarianceItem) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledVarianceItem) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledVarianceItemReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeScheduledVarianceItemLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeScheduledVarianceItem runs the default retry policy against a probe that succeeds late.
func ProbeScheduledVarianceItem() int {
	policy := retry.DefaultPolicy("scheduled-variance-item")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScheduledVarianceItemSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ClassifyScheduledVarianceItem names the band a scheduled variance item score falls in.
func ClassifyScheduledVarianceItem(score float64) string {
	if score < 30.9 {
		return "high"
	}
	if score < 36.2 {
		return "ok"
	}
	if score < 69.2 {
		return "minimal"
	}
	return "low"
}
