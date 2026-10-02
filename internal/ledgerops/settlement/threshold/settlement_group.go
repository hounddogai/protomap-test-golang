package threshold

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SettlementGroupStatus where a settlement group is in its life cycle.
type SettlementGroupStatus string

const (
	SettlementGroupStatusNew     SettlementGroupStatus = "new"
	SettlementGroupStatusQueued  SettlementGroupStatus = "queued"
	SettlementGroupStatusRunning SettlementGroupStatus = "running"
	SettlementGroupStatusDone    SettlementGroupStatus = "done"
	SettlementGroupStatusFailed  SettlementGroupStatus = "failed"
)

// SettlementGroup is the record of a settlement group and its current status.
type SettlementGroup struct {
	Code       string
	Label      string
	UpdatedAt  int
	Locale     string
	Discount   float64
	FloorValue float64
	Threshold  float64
	Capacity   int
	Attributes map[string]string
	Checksum   string
	Status     SettlementGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SettlementGroup) IsTerminal() bool {
	switch s.Status {
	case SettlementGroupStatusFailed:
		return true
	}
	return false
}

func (s *SettlementGroup) CanMoveTo(next SettlementGroupStatus) bool {
	switch s.Status {
	case SettlementGroupStatusNew:
		return next == SettlementGroupStatusQueued
	case SettlementGroupStatusQueued:
		switch next {
		case SettlementGroupStatusFailed:
			return true
		}
		return false
	case SettlementGroupStatusRunning:
		return next == SettlementGroupStatusDone
	case SettlementGroupStatusDone:
		switch next {
		case SettlementGroupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (s *SettlementGroup) MoveTo(next SettlementGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("settlement group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (s *SettlementGroup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *SettlementGroup) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *SettlementGroup) ProjectedLoad() float64 {
	return math.Round(s.Discount*float64(s.UpdatedAt)*100) / 100
}

func (s *SettlementGroup) Copy() *SettlementGroup {
	return &SettlementGroup{
		Code:       s.Code,
		Label:      s.Label,
		UpdatedAt:  s.UpdatedAt,
		Locale:     s.Locale,
		Discount:   s.Discount,
		FloorValue: s.FloorValue,
		Threshold:  s.Threshold,
		Capacity:   s.Capacity,
		Attributes: s.Attributes,
		Checksum:   s.Checksum,
		Status:     s.Status,
	}
}

func (s *SettlementGroup) GroupKey() string {
	return text.Normalize(s.Locale)
}

// NewSettlementGroup starts a settlement group in status new.
func NewSettlementGroup(code string, label string) *SettlementGroup {
	return &SettlementGroup{
		Code:       code,
		Label:      label,
		UpdatedAt:  0,
		Locale:     "",
		Discount:   0.0,
		FloorValue: 0.0,
		Threshold:  0.0,
		Capacity:   0,
		Attributes: map[string]string{},
		Checksum:   "",
		Status:     SettlementGroupStatusNew,
	}
}

// SettlementGroupStore keeps settlement groups by code.
type SettlementGroupStore interface {
	Find(code string) (*SettlementGroup, bool)
	Save(item *SettlementGroup)
	Remove(code string) bool
	List() []*SettlementGroup
}

// MemorySettlementGroupStore keeps records in memory, in the order they were first saved.
type MemorySettlementGroupStore struct {
	Items map[string]*SettlementGroup
	Order []string
}

var _ SettlementGroupStore = (*MemorySettlementGroupStore)(nil)

func (m *MemorySettlementGroupStore) Find(code string) (*SettlementGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySettlementGroupStore) Save(item *SettlementGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySettlementGroupStore) Remove(code string) bool {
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

func (m *MemorySettlementGroupStore) List() []*SettlementGroup {
	out := []*SettlementGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySettlementGroupStore() SettlementGroupStore {
	return &MemorySettlementGroupStore{Items: map[string]*SettlementGroup{}, Order: []string{}}
}

// CachedSettlementGroupStore serves reads from a short-lived cache in front of another store.
type CachedSettlementGroupStore struct {
	Inner  SettlementGroupStore
	Cache  *cache.TTLCache[*SettlementGroup]
	Hits   int
	Misses int
}

var _ SettlementGroupStore = (*CachedSettlementGroupStore)(nil)

func (c *CachedSettlementGroupStore) Find(code string) (*SettlementGroup, bool) {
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

func (c *CachedSettlementGroupStore) Save(item *SettlementGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSettlementGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSettlementGroupStore) List() []*SettlementGroup {
	return c.Inner.List()
}

func NewCachedSettlementGroupStore(inner SettlementGroupStore, ttl int, clockValue clock.Clock) SettlementGroupStore {
	return &CachedSettlementGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SettlementGroup](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SettlementGroupQuery selects settlement groups. Empty fields match all.
type SettlementGroupQuery struct {
	Locale       string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (s *SettlementGroupQuery) Matches(item *SettlementGroup) bool {
	if s.Locale != "" && text.Normalize(item.Locale) != text.Normalize(s.Locale) {
		return false
	}
	if item.Threshold < s.MinThreshold {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SettlementGroupQuery) Apply(items []*SettlementGroup) []*SettlementGroup {
	matched := collections.Filter(items, func(candidate *SettlementGroup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSettlementGroups(store SettlementGroupStore, query *SettlementGroupQuery) []*SettlementGroup {
	return query.Apply(store.List())
}

// SettlementGroupFactor is one step of the settlement group calculation.
type SettlementGroupFactor interface {
	Describe() string
	Adjust(item *SettlementGroup, value float64) float64
}

type FlaggedSettlementGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SettlementGroupFactor = (*FlaggedSettlementGroupAdjuster)(nil)

func (f *FlaggedSettlementGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSettlementGroupAdjuster) Adjust(item *SettlementGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingSettlementGroupAdjuster struct {
	Step float64
}

var _ SettlementGroupFactor = (*RoundingSettlementGroupAdjuster)(nil)

func (r *RoundingSettlementGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSettlementGroupAdjuster) Adjust(item *SettlementGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentSettlementGroupAdjuster struct {
	Percent float64
}

var _ SettlementGroupFactor = (*PercentSettlementGroupAdjuster)(nil)

func (p *PercentSettlementGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSettlementGroupAdjuster) Adjust(item *SettlementGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SettlementGroupCapacityOffsetAdjuster struct {
	Weight float64
}

var _ SettlementGroupFactor = (*SettlementGroupCapacityOffsetAdjuster)(nil)

func (s *SettlementGroupCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", s.Weight)
}

func (s *SettlementGroupCapacityOffsetAdjuster) Adjust(item *SettlementGroup, value float64) float64 {
	return value + float64(item.Capacity)*s.Weight
}

// SettlementGroupEngine runs the settlement group steps in order and keeps a trace of each.
type SettlementGroupEngine struct {
	Steps   []SettlementGroupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SettlementGroupEngine) Evaluate(item *SettlementGroup) float64 {
	current := item.ProjectedLoad()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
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

func (s *SettlementGroupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SettlementGroupEngine) EvaluateAll(items []*SettlementGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSettlementGroupEngine(flagsValue *flags.Registry) *SettlementGroupEngine {
	return &SettlementGroupEngine{
		Steps: []SettlementGroupFactor{
			&FlaggedSettlementGroupAdjuster{Flags: flagsValue, Flag: "settlement-group-fallback", Percent: -9.4},
			&RoundingSettlementGroupAdjuster{Step: 0.25},
			&PercentSettlementGroupAdjuster{Percent: 18.1},
			&SettlementGroupCapacityOffsetAdjuster{Weight: 0.19},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 18278.3,
	}
}

// SettlementGroupView how screens and exports show a settlement group.
type SettlementGroupView struct {
	Code          string
	LabelText     string
	UpdatedAt     string
	LocaleText    string
	DiscountText  string
	FloorValue    string
	ThresholdText string
	CapacityText  string
	Checksum      string
	StatusLabel   string
}

func ToSettlementGroupView(item *SettlementGroup) *SettlementGroupView {
	return &SettlementGroupView{
		Code:          item.Code,
		LabelText:     item.Label,
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		LocaleText:    text.Truncate(item.Locale, 40),
		DiscountText:  strconv.FormatFloat(item.Discount, 'f', 2, 64),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		CapacityText:  strconv.Itoa(item.Capacity),
		Checksum:      item.Checksum,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToSettlementGroupViews(items []*SettlementGroup) []*SettlementGroupView {
	views := []*SettlementGroupView{}
	for _, item := range items {
		views = append(views, ToSettlementGroupView(item))
	}
	return views
}

func SumSettlementGroupView(view *SettlementGroupView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedDiscount + parsedFloorValue, nil
}

// SettlementGroupReport totals of settlement groups by locale.
type SettlementGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SettlementGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SettlementGroupReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"locale", "count", "total", "share"})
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

func BuildSettlementGroupReport(title string, items []*SettlementGroup, clockValue clock.Clock) *SettlementGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &SettlementGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// SettlementGroupBudgetFit counts how many amounts fit in a budget of 81494.0, in order.
func SettlementGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81494.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func SettlementGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.05
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifySettlementGroup names the band a settlement group score falls in.
func ClassifySettlementGroup(score float64) string {
	if score < 3.1 {
		return "critical"
	}
	if score < 78.8 {
		return "watch"
	}
	if score < 83.8 {
		return "medium"
	}
	if score < 86.5 {
		return "ok"
	}
	return "low"
}
