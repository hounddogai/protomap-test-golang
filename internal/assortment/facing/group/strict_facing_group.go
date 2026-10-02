// Package group holds the strict facing group records of assortment's facing work, and the rules, stores, and
// calculations around them.
package group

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

// StrictFacingGroupStatus where a strict facing group is in its life cycle.
type StrictFacingGroupStatus string

const (
	StrictFacingGroupStatusDraft     StrictFacingGroupStatus = "draft"
	StrictFacingGroupStatusPending   StrictFacingGroupStatus = "pending"
	StrictFacingGroupStatusActive    StrictFacingGroupStatus = "active"
	StrictFacingGroupStatusSuspended StrictFacingGroupStatus = "suspended"
	StrictFacingGroupStatusClosed    StrictFacingGroupStatus = "closed"
)

// StrictFacingGroup is a strict facing group as the facing team keeps it.
type StrictFacingGroup struct {
	Code         string
	Label        string
	TaxCode      string
	UnitPrice    float64
	LeadTimeDays int
	Revision     int
	Score        float64
	Status       StrictFacingGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictFacingGroup) IsTerminal() bool {
	switch s.Status {
	case StrictFacingGroupStatusClosed:
		return true
	}
	return false
}

func (s *StrictFacingGroup) CanMoveTo(next StrictFacingGroupStatus) bool {
	switch s.Status {
	case StrictFacingGroupStatusDraft:
		switch next {
		case StrictFacingGroupStatusActive, StrictFacingGroupStatusSuspended:
			return true
		}
		return false
	case StrictFacingGroupStatusPending:
		return next == StrictFacingGroupStatusClosed
	case StrictFacingGroupStatusActive:
		switch next {
		case StrictFacingGroupStatusClosed:
			return true
		}
		return false
	case StrictFacingGroupStatusSuspended:
		switch next {
		case StrictFacingGroupStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *StrictFacingGroup) MoveTo(next StrictFacingGroupStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict facing group %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.Revision += 1
	return nil
}

func (s *StrictFacingGroup) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *StrictFacingGroup) WeightedTotal() float64 {
	return math.Round((s.Score-float64(s.Revision))*100) / 100
}

func (s *StrictFacingGroup) Copy() *StrictFacingGroup {
	return &StrictFacingGroup{
		Code:         s.Code,
		Label:        s.Label,
		TaxCode:      s.TaxCode,
		UnitPrice:    s.UnitPrice,
		LeadTimeDays: s.LeadTimeDays,
		Revision:     s.Revision,
		Score:        s.Score,
		Status:       s.Status,
	}
}

func (s *StrictFacingGroup) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewStrictFacingGroup starts a strict facing group in status draft.
func NewStrictFacingGroup(code string, label string) *StrictFacingGroup {
	return &StrictFacingGroup{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		UnitPrice:    0.0,
		LeadTimeDays: 0,
		Revision:     0,
		Score:        0.0,
		Status:       StrictFacingGroupStatusDraft,
	}
}

// StrictFacingGroupRule is a rule a strict facing group must pass. Check returns its problems, or none.
type StrictFacingGroupRule interface {
	Check(item *StrictFacingGroup) []string
}

type StrictFacingGroupTaxCodeLengthRule struct {
	MaxLength int
}

var _ StrictFacingGroupRule = (*StrictFacingGroupTaxCodeLengthRule)(nil)

func (s *StrictFacingGroupTaxCodeLengthRule) Check(item *StrictFacingGroup) []string {
	size := len(item.TaxCode)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictFacingGroupScoreRangeRule struct {
	Min float64
	Max float64
}

var _ StrictFacingGroupRule = (*StrictFacingGroupScoreRangeRule)(nil)

func (s *StrictFacingGroupScoreRangeRule) Check(item *StrictFacingGroup) []string {
	value := item.Score
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, s.Max))
	}
	return problems
}

type StrictFacingGroupCodePrefixRule struct {
	Prefix string
}

var _ StrictFacingGroupRule = (*StrictFacingGroupCodePrefixRule)(nil)

func (s *StrictFacingGroupCodePrefixRule) Check(item *StrictFacingGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

// StrictFacingGroupValidator runs every rule of a strict facing group.
type StrictFacingGroupValidator struct {
	Rules []StrictFacingGroupRule
}

func (s *StrictFacingGroupValidator) Validate(item *StrictFacingGroup) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *StrictFacingGroupValidator) RequireValid(item *StrictFacingGroup) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictFacingGroupValidator) ValidateAll(items []*StrictFacingGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictFacingGroupValidator() *StrictFacingGroupValidator {
	return &StrictFacingGroupValidator{
		Rules: []StrictFacingGroupRule{
			&StrictFacingGroupTaxCodeLengthRule{MaxLength: 120},
			&StrictFacingGroupScoreRangeRule{Min: 0.3, Max: 283.5},
			&StrictFacingGroupCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// StrictFacingGroupStore keeps strict facing groups by code.
type StrictFacingGroupStore interface {
	Find(code string) (*StrictFacingGroup, bool)
	Save(item *StrictFacingGroup)
	Remove(code string) bool
	List() []*StrictFacingGroup
}

// MemoryStrictFacingGroupStore keeps records in memory, in the order they were first saved.
type MemoryStrictFacingGroupStore struct {
	Items map[string]*StrictFacingGroup
	Order []string
}

var _ StrictFacingGroupStore = (*MemoryStrictFacingGroupStore)(nil)

func (m *MemoryStrictFacingGroupStore) Find(code string) (*StrictFacingGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictFacingGroupStore) Save(item *StrictFacingGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictFacingGroupStore) Remove(code string) bool {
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

func (m *MemoryStrictFacingGroupStore) List() []*StrictFacingGroup {
	out := []*StrictFacingGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictFacingGroupStore() StrictFacingGroupStore {
	return &MemoryStrictFacingGroupStore{Items: map[string]*StrictFacingGroup{}, Order: []string{}}
}

// CachedStrictFacingGroupStore serves reads from a short-lived cache in front of another store.
type CachedStrictFacingGroupStore struct {
	Inner  StrictFacingGroupStore
	Cache  *cache.TTLCache[*StrictFacingGroup]
	Hits   int
	Misses int
}

var _ StrictFacingGroupStore = (*CachedStrictFacingGroupStore)(nil)

func (c *CachedStrictFacingGroupStore) Find(code string) (*StrictFacingGroup, bool) {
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

func (c *CachedStrictFacingGroupStore) Save(item *StrictFacingGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictFacingGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictFacingGroupStore) List() []*StrictFacingGroup {
	return c.Inner.List()
}

func NewCachedStrictFacingGroupStore(inner StrictFacingGroupStore, ttl int, clockValue clock.Clock) StrictFacingGroupStore {
	return &CachedStrictFacingGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictFacingGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictFacingGroupQuery selects strict facing groups. Empty fields match all.
type StrictFacingGroupQuery struct {
	Label    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *StrictFacingGroupQuery) Matches(item *StrictFacingGroup) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictFacingGroupQuery) Apply(items []*StrictFacingGroup) []*StrictFacingGroup {
	matched := collections.Filter(items, func(candidate *StrictFacingGroup) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictFacingGroups(store StrictFacingGroupStore, query *StrictFacingGroupQuery) []*StrictFacingGroup {
	return query.Apply(store.List())
}

// StrictFacingGroupStep is one step of the strict facing group calculation.
type StrictFacingGroupStep interface {
	Describe() string
	Adjust(item *StrictFacingGroup, value float64) float64
}

type LabelStrictFacingGroupAdjuster struct {
	Factors map[string]float64
}

var _ StrictFacingGroupStep = (*LabelStrictFacingGroupAdjuster)(nil)

func (l *LabelStrictFacingGroupAdjuster) Describe() string {
	return "by label"
}

func (l *LabelStrictFacingGroupAdjuster) Adjust(item *StrictFacingGroup, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedStrictFacingGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictFacingGroupStep = (*FlaggedStrictFacingGroupAdjuster)(nil)

func (f *FlaggedStrictFacingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictFacingGroupAdjuster) Adjust(item *StrictFacingGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentStrictFacingGroupAdjuster struct {
	Percent float64
}

var _ StrictFacingGroupStep = (*PercentStrictFacingGroupAdjuster)(nil)

func (p *PercentStrictFacingGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStrictFacingGroupAdjuster) Adjust(item *StrictFacingGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// StrictFacingGroupEngine runs the strict facing group steps in order and keeps a trace of each.
type StrictFacingGroupEngine struct {
	Steps   []StrictFacingGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictFacingGroupEngine) Compute(item *StrictFacingGroup) float64 {
	current := item.WeightedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictFacingGroupEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictFacingGroupEngine) EvaluateAll(items []*StrictFacingGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultStrictFacingGroupEngine(flagsValue *flags.Registry) *StrictFacingGroupEngine {
	return &StrictFacingGroupEngine{
		Steps: []StrictFacingGroupStep{
			&LabelStrictFacingGroupAdjuster{Factors: map[string]float64{"east": 0.83, "west": 1.06}},
			&FlaggedStrictFacingGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-facing-group-strict",
				Percent: 3.1,
			},
			&PercentStrictFacingGroupAdjuster{Percent: -15.7},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 5781.9,
	}
}

// StrictFacingGroupReport totals of strict facing groups by label.
type StrictFacingGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictFacingGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictFacingGroupReport) Render() string {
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

func BuildStrictFacingGroupReport(title string, items []*StrictFacingGroup, clockValue clock.Clock) *StrictFacingGroupReport {
	groups := collections.GroupBy(items, func(entry *StrictFacingGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *StrictFacingGroup) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &StrictFacingGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// NormalizeStrictFacingGroupCode puts a strict facing group code in its canonical SFG- form.
func NormalizeStrictFacingGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFG-") {
		return clean
	}
	return fmt.Sprintf("SFG-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeStrictFacingGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
