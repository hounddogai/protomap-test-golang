// Package group holds the attribution group records of insights's attribution work, and the rules, stores,
// and calculations around them.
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

// AttributionGroupStatus where a attribution group is in its life cycle.
type AttributionGroupStatus string

const (
	AttributionGroupStatusIdle     AttributionGroupStatus = "idle"
	AttributionGroupStatusWarming  AttributionGroupStatus = "warming"
	AttributionGroupStatusReady    AttributionGroupStatus = "ready"
	AttributionGroupStatusDraining AttributionGroupStatus = "draining"
	AttributionGroupStatusStopped  AttributionGroupStatus = "stopped"
)

// AttributionGroup is the record of a attribution group and its current status.
type AttributionGroup struct {
	Code      string
	Title     string
	Name      string
	GraceDays int
	Ratio     float64
	Tags      []string
	Status    AttributionGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionGroup) IsTerminal() bool {
	switch a.Status {
	case AttributionGroupStatusStopped:
		return true
	}
	return false
}

func (a *AttributionGroup) CanMoveTo(next AttributionGroupStatus) bool {
	switch a.Status {
	case AttributionGroupStatusIdle:
		switch next {
		case AttributionGroupStatusWarming, AttributionGroupStatusReady:
			return true
		}
		return false
	case AttributionGroupStatusWarming:
		return next == AttributionGroupStatusReady
	case AttributionGroupStatusReady:
		switch next {
		case AttributionGroupStatusStopped:
			return true
		}
		return false
	case AttributionGroupStatusDraining:
		return next == AttributionGroupStatusStopped
	}
	return false
}

func (a *AttributionGroup) MoveTo(next AttributionGroupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution group %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionGroup) Label() string {
	return fmt.Sprintf("%v: %v", a.Code, a.Title)
}

func (a *AttributionGroup) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AttributionGroup) NetExposure() float64 {
	return math.Round((float64(a.GraceDays)-a.Ratio)*100) / 100
}

func (a *AttributionGroup) Copy() *AttributionGroup {
	return &AttributionGroup{
		Code:      a.Code,
		Title:     a.Title,
		Name:      a.Name,
		GraceDays: a.GraceDays,
		Ratio:     a.Ratio,
		Tags:      a.Tags,
		Status:    a.Status,
	}
}

func (a *AttributionGroup) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAttributionGroup starts a attribution group in status idle.
func NewAttributionGroup(code string, title string) *AttributionGroup {
	return &AttributionGroup{
		Code:      code,
		Title:     title,
		Name:      "",
		GraceDays: 0,
		Ratio:     0.0,
		Tags:      []string{},
		Status:    AttributionGroupStatusIdle,
	}
}

// AttributionGroupRule is a rule a attribution group must pass. Check returns its problems, or none.
type AttributionGroupRule interface {
	Check(item *AttributionGroup) []string
}

type AttributionGroupAllowedNameRule struct {
	Allowed []string
}

var _ AttributionGroupRule = (*AttributionGroupAllowedNameRule)(nil)

func (a *AttributionGroupAllowedNameRule) Check(item *AttributionGroup) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type AttributionGroupCodePrefixRule struct {
	Prefix string
}

var _ AttributionGroupRule = (*AttributionGroupCodePrefixRule)(nil)

func (a *AttributionGroupCodePrefixRule) Check(item *AttributionGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AttributionGroupRequiredCodeRule struct {
	Message string
}

var _ AttributionGroupRule = (*AttributionGroupRequiredCodeRule)(nil)

func (a *AttributionGroupRequiredCodeRule) Check(item *AttributionGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionGroupValidator runs every rule of a attribution group.
type AttributionGroupValidator struct {
	Rules []AttributionGroupRule
}

func (a *AttributionGroupValidator) Validate(item *AttributionGroup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (a *AttributionGroupValidator) RequireValid(item *AttributionGroup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionGroupValidator) ValidateAll(items []*AttributionGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionGroupValidator() *AttributionGroupValidator {
	return &AttributionGroupValidator{
		Rules: []AttributionGroupRule{
			&AttributionGroupAllowedNameRule{Allowed: []string{"global", "legacy", "rolling"}},
			&AttributionGroupCodePrefixRule{Prefix: "OPS"},
			&AttributionGroupRequiredCodeRule{Message: "attribution group needs this field"},
		},
	}
}

// AttributionGroupStore keeps attribution groups by code.
type AttributionGroupStore interface {
	Find(code string) (*AttributionGroup, bool)
	Save(item *AttributionGroup)
	Remove(code string) bool
	List() []*AttributionGroup
}

// MemoryAttributionGroupStore keeps records in memory, in the order they were first saved.
type MemoryAttributionGroupStore struct {
	Items map[string]*AttributionGroup
	Order []string
}

var _ AttributionGroupStore = (*MemoryAttributionGroupStore)(nil)

func (m *MemoryAttributionGroupStore) Find(code string) (*AttributionGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionGroupStore) Save(item *AttributionGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionGroupStore) Remove(code string) bool {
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

func (m *MemoryAttributionGroupStore) List() []*AttributionGroup {
	out := []*AttributionGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionGroupStore() AttributionGroupStore {
	return &MemoryAttributionGroupStore{Items: map[string]*AttributionGroup{}, Order: []string{}}
}

// CachedAttributionGroupStore serves reads from a short-lived cache in front of another store.
type CachedAttributionGroupStore struct {
	Inner  AttributionGroupStore
	Cache  *cache.TTLCache[*AttributionGroup]
	Hits   int
	Misses int
}

var _ AttributionGroupStore = (*CachedAttributionGroupStore)(nil)

func (c *CachedAttributionGroupStore) Find(code string) (*AttributionGroup, bool) {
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

func (c *CachedAttributionGroupStore) Save(item *AttributionGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionGroupStore) List() []*AttributionGroup {
	return c.Inner.List()
}

func NewCachedAttributionGroupStore(inner AttributionGroupStore, ttl int, clockValue clock.Clock) AttributionGroupStore {
	return &CachedAttributionGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionGroup](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionGroupQuery selects attribution groups. Empty fields match all.
type AttributionGroupQuery struct {
	Title        string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (a *AttributionGroupQuery) Matches(item *AttributionGroup) bool {
	if a.Title != "" && text.Normalize(item.Title) != text.Normalize(a.Title) {
		return false
	}
	if item.GraceDays < a.MinGraceDays {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionGroupQuery) Apply(items []*AttributionGroup) []*AttributionGroup {
	matched := collections.Filter(items, func(candidate *AttributionGroup) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionGroups(store AttributionGroupStore, query *AttributionGroupQuery) []*AttributionGroup {
	return query.Apply(store.List())
}

// AttributionGroupModifier is one step of the attribution group calculation.
type AttributionGroupModifier interface {
	Describe() string
	Adjust(item *AttributionGroup, value float64) float64
}

type TitleAttributionGroupAdjuster struct {
	Factors map[string]float64
}

var _ AttributionGroupModifier = (*TitleAttributionGroupAdjuster)(nil)

func (taga *TitleAttributionGroupAdjuster) Describe() string {
	return "by title"
}

func (taga *TitleAttributionGroupAdjuster) Adjust(item *AttributionGroup, value float64) float64 {
	factor, ok := taga.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAttributionGroupAdjuster struct {
	Percent float64
}

var _ AttributionGroupModifier = (*PercentAttributionGroupAdjuster)(nil)

func (p *PercentAttributionGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionGroupAdjuster) Adjust(item *AttributionGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAttributionGroupAdjuster struct {
	Step float64
}

var _ AttributionGroupModifier = (*RoundingAttributionGroupAdjuster)(nil)

func (r *RoundingAttributionGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionGroupAdjuster) Adjust(item *AttributionGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedAttributionGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionGroupModifier = (*FlaggedAttributionGroupAdjuster)(nil)

func (f *FlaggedAttributionGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionGroupAdjuster) Adjust(item *AttributionGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AttributionGroupEngine runs the attribution group steps in order and keeps a trace of each.
type AttributionGroupEngine struct {
	Steps   []AttributionGroupModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionGroupEngine) Run(item *AttributionGroup) float64 {
	current := item.NetExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionGroupEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionGroupEngine) EvaluateAll(items []*AttributionGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAttributionGroupEngine(flagsValue *flags.Registry) *AttributionGroupEngine {
	return &AttributionGroupEngine{
		Steps: []AttributionGroupModifier{
			&TitleAttributionGroupAdjuster{
				Factors: map[string]float64{"south": 1.22, "north": 1.07, "central": 0.75},
			},
			&PercentAttributionGroupAdjuster{Percent: -16.9},
			&RoundingAttributionGroupAdjuster{Step: 1.0},
			&FlaggedAttributionGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-group-scheduled",
				Percent: -8.4,
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 4978.7,
	}
}

// AttributionGroupView how screens and exports show a attribution group.
type AttributionGroupView struct {
	Code        string
	TitleText   string
	NameText    string
	GraceDays   string
	Ratio       string
	StatusLabel string
}

func ToAttributionGroupView(item *AttributionGroup) *AttributionGroupView {
	return &AttributionGroupView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 80),
		NameText:    item.Name,
		GraceDays:   strconv.Itoa(item.GraceDays),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionGroupViews(items []*AttributionGroup) []*AttributionGroupView {
	views := []*AttributionGroupView{}
	for _, item := range items {
		views = append(views, ToAttributionGroupView(item))
	}
	return views
}

func SumAttributionGroupView(view *AttributionGroupView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedGraceDays) + parsedRatio, nil
}

// AttributionGroupReport totals of attribution groups by title.
type AttributionGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionGroupReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAttributionGroupReport(title string, items []*AttributionGroup, clockValue clock.Clock) *AttributionGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &AttributionGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func AttributionGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func MergeAttributionGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AttributionGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func AttributionGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.09
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
