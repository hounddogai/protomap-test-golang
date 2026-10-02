// Package shiftgroup holds the global shift group records of storeops's shift work, and the rules, stores,
// and calculations around them.
package shiftgroup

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

// GlobalShiftGroupStatus where a global shift group is in its life cycle.
type GlobalShiftGroupStatus string

const (
	GlobalShiftGroupStatusProposed  GlobalShiftGroupStatus = "proposed"
	GlobalShiftGroupStatusApproved  GlobalShiftGroupStatus = "approved"
	GlobalShiftGroupStatusRejected  GlobalShiftGroupStatus = "rejected"
	GlobalShiftGroupStatusWithdrawn GlobalShiftGroupStatus = "withdrawn"
)

// GlobalShiftGroup is one global shift group, with what the planners need to act on it.
type GlobalShiftGroup struct {
	Code         string
	Name         string
	MarginRate   float64
	Approved     bool
	Country      string
	ExternalRef  string
	Score        float64
	DiscountRate float64
	Maximum      float64
	ExpiresAt    int
	Status       GlobalShiftGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalShiftGroup) IsTerminal() bool {
	switch g.Status {
	case GlobalShiftGroupStatusWithdrawn:
		return true
	}
	return false
}

func (g *GlobalShiftGroup) CanMoveTo(next GlobalShiftGroupStatus) bool {
	switch g.Status {
	case GlobalShiftGroupStatusProposed:
		switch next {
		case GlobalShiftGroupStatusWithdrawn:
			return true
		}
		return false
	case GlobalShiftGroupStatusApproved:
		switch next {
		case GlobalShiftGroupStatusRejected, GlobalShiftGroupStatusWithdrawn:
			return true
		}
		return false
	case GlobalShiftGroupStatusRejected:
		return next == GlobalShiftGroupStatusWithdrawn
	}
	return false
}

func (g *GlobalShiftGroup) MoveTo(next GlobalShiftGroupStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global shift group %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalShiftGroup) Label() string {
	return fmt.Sprintf("%v (%v)", g.Code, g.Name)
}

func (g *GlobalShiftGroup) EffectiveTotal() float64 {
	return math.Round((g.Score+g.Maximum)*100) / 100
}

func (g *GlobalShiftGroup) Copy() *GlobalShiftGroup {
	return &GlobalShiftGroup{
		Code:         g.Code,
		Name:         g.Name,
		MarginRate:   g.MarginRate,
		Approved:     g.Approved,
		Country:      g.Country,
		ExternalRef:  g.ExternalRef,
		Score:        g.Score,
		DiscountRate: g.DiscountRate,
		Maximum:      g.Maximum,
		ExpiresAt:    g.ExpiresAt,
		Status:       g.Status,
	}
}

func (g *GlobalShiftGroup) GroupKey() string {
	return text.Normalize(g.Country)
}

// NewGlobalShiftGroup starts a global shift group in status proposed.
func NewGlobalShiftGroup(code string, name string) *GlobalShiftGroup {
	return &GlobalShiftGroup{
		Code:         code,
		Name:         name,
		MarginRate:   0.0,
		Approved:     false,
		Country:      "",
		ExternalRef:  "",
		Score:        0.0,
		DiscountRate: 0.0,
		Maximum:      0.0,
		ExpiresAt:    0,
		Status:       GlobalShiftGroupStatusProposed,
	}
}

// GlobalShiftGroupRule is a rule a global shift group must pass. Check returns its problems, or none.
type GlobalShiftGroupRule interface {
	Check(item *GlobalShiftGroup) []string
}

type GlobalShiftGroupScoreRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalShiftGroupRule = (*GlobalShiftGroupScoreRangeRule)(nil)

func (g *GlobalShiftGroupScoreRangeRule) Check(item *GlobalShiftGroup) []string {
	value := item.Score
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalShiftGroupDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalShiftGroupRule = (*GlobalShiftGroupDiscountRateRangeRule)(nil)

func (g *GlobalShiftGroupDiscountRateRangeRule) Check(item *GlobalShiftGroup) []string {
	value := item.DiscountRate
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalShiftGroupAllowedCodeRule struct {
	Allowed []string
}

var _ GlobalShiftGroupRule = (*GlobalShiftGroupAllowedCodeRule)(nil)

func (g *GlobalShiftGroupAllowedCodeRule) Check(item *GlobalShiftGroup) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

// GlobalShiftGroupValidator runs every rule of a global shift group.
type GlobalShiftGroupValidator struct {
	Rules []GlobalShiftGroupRule
}

func (g *GlobalShiftGroupValidator) Validate(item *GlobalShiftGroup) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalShiftGroupValidator) RequireValid(item *GlobalShiftGroup) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalShiftGroupValidator) ValidateAll(items []*GlobalShiftGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalShiftGroupValidator() *GlobalShiftGroupValidator {
	return &GlobalShiftGroupValidator{
		Rules: []GlobalShiftGroupRule{
			&GlobalShiftGroupScoreRangeRule{Min: 8.2, Max: 2836.5},
			&GlobalShiftGroupDiscountRateRangeRule{Min: 0.5, Max: 4366.6},
			&GlobalShiftGroupAllowedCodeRule{Allowed: []string{"rolling", "adaptive", "scheduled"}},
		},
	}
}

// GlobalShiftGroupStore keeps global shift groups by code.
type GlobalShiftGroupStore interface {
	Find(code string) (*GlobalShiftGroup, bool)
	Save(item *GlobalShiftGroup)
	Remove(code string) bool
	List() []*GlobalShiftGroup
}

// MemoryGlobalShiftGroupStore keeps records in memory, in the order they were first saved.
type MemoryGlobalShiftGroupStore struct {
	Items map[string]*GlobalShiftGroup
	Order []string
}

var _ GlobalShiftGroupStore = (*MemoryGlobalShiftGroupStore)(nil)

func (m *MemoryGlobalShiftGroupStore) Find(code string) (*GlobalShiftGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalShiftGroupStore) Save(item *GlobalShiftGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalShiftGroupStore) Remove(code string) bool {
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

func (m *MemoryGlobalShiftGroupStore) List() []*GlobalShiftGroup {
	out := []*GlobalShiftGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalShiftGroupStore() GlobalShiftGroupStore {
	return &MemoryGlobalShiftGroupStore{Items: map[string]*GlobalShiftGroup{}, Order: []string{}}
}

// CachedGlobalShiftGroupStore serves reads from a short-lived cache in front of another store.
type CachedGlobalShiftGroupStore struct {
	Inner  GlobalShiftGroupStore
	Cache  *cache.TTLCache[*GlobalShiftGroup]
	Hits   int
	Misses int
}

var _ GlobalShiftGroupStore = (*CachedGlobalShiftGroupStore)(nil)

func (c *CachedGlobalShiftGroupStore) Find(code string) (*GlobalShiftGroup, bool) {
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

func (c *CachedGlobalShiftGroupStore) Save(item *GlobalShiftGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalShiftGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalShiftGroupStore) List() []*GlobalShiftGroup {
	return c.Inner.List()
}

func NewCachedGlobalShiftGroupStore(inner GlobalShiftGroupStore, ttl int, clockValue clock.Clock) GlobalShiftGroupStore {
	return &CachedGlobalShiftGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalShiftGroup](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalShiftGroupQuery selects global shift groups. Empty fields match all.
type GlobalShiftGroupQuery struct {
	Country  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (g *GlobalShiftGroupQuery) Matches(item *GlobalShiftGroup) bool {
	if g.Country != "" && text.Normalize(item.Country) != text.Normalize(g.Country) {
		return false
	}
	if item.Score < g.MinScore {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalShiftGroupQuery) Apply(items []*GlobalShiftGroup) []*GlobalShiftGroup {
	matched := collections.Filter(items, func(candidate *GlobalShiftGroup) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalShiftGroups(store GlobalShiftGroupStore, query *GlobalShiftGroupQuery) []*GlobalShiftGroup {
	return query.Apply(store.List())
}

// GlobalShiftGroupAdjuster is one step of the global shift group calculation.
type GlobalShiftGroupAdjuster interface {
	Describe() string
	Adjust(item *GlobalShiftGroup, value float64) float64
}

type MinimumGlobalShiftGroupAdjuster struct {
	Minimum float64
}

var _ GlobalShiftGroupAdjuster = (*MinimumGlobalShiftGroupAdjuster)(nil)

func (m *MinimumGlobalShiftGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalShiftGroupAdjuster) Adjust(item *GlobalShiftGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type GlobalShiftGroupScoreOffsetAdjuster struct {
	Weight float64
}

var _ GlobalShiftGroupAdjuster = (*GlobalShiftGroupScoreOffsetAdjuster)(nil)

func (g *GlobalShiftGroupScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", g.Weight)
}

func (g *GlobalShiftGroupScoreOffsetAdjuster) Adjust(item *GlobalShiftGroup, value float64) float64 {
	return value + item.Score*g.Weight
}

type PercentGlobalShiftGroupAdjuster struct {
	Percent float64
}

var _ GlobalShiftGroupAdjuster = (*PercentGlobalShiftGroupAdjuster)(nil)

func (p *PercentGlobalShiftGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalShiftGroupAdjuster) Adjust(item *GlobalShiftGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingGlobalShiftGroupAdjuster struct {
	Step float64
}

var _ GlobalShiftGroupAdjuster = (*RoundingGlobalShiftGroupAdjuster)(nil)

func (r *RoundingGlobalShiftGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalShiftGroupAdjuster) Adjust(item *GlobalShiftGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// GlobalShiftGroupEngine runs the global shift group steps in order and keeps a trace of each.
type GlobalShiftGroupEngine struct {
	Steps   []GlobalShiftGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalShiftGroupEngine) Compute(item *GlobalShiftGroup) float64 {
	current := item.EffectiveTotal()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalShiftGroupEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalShiftGroupEngine) EvaluateAll(items []*GlobalShiftGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalShiftGroupEngine() *GlobalShiftGroupEngine {
	return &GlobalShiftGroupEngine{
		Steps: []GlobalShiftGroupAdjuster{
			&MinimumGlobalShiftGroupAdjuster{Minimum: 19.6},
			&GlobalShiftGroupScoreOffsetAdjuster{Weight: 1.27},
			&PercentGlobalShiftGroupAdjuster{Percent: 6.1},
			&RoundingGlobalShiftGroupAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 90404.9,
	}
}

// GlobalShiftGroupView how screens and exports show a global shift group.
type GlobalShiftGroupView struct {
	CodeText     string
	Name         string
	MarginRate   string
	Approved     string
	Country      string
	ExternalRef  string
	ScoreText    string
	DiscountRate string
	Maximum      string
	ExpiresAt    string
	StatusLabel  string
}

func ToGlobalShiftGroupView(item *GlobalShiftGroup) *GlobalShiftGroupView {
	return &GlobalShiftGroupView{
		CodeText:     item.Code,
		Name:         item.Name,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		Country:      item.Country,
		ExternalRef:  item.ExternalRef,
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalShiftGroupViews(items []*GlobalShiftGroup) []*GlobalShiftGroupView {
	views := []*GlobalShiftGroupView{}
	for _, item := range items {
		views = append(views, ToGlobalShiftGroupView(item))
	}
	return views
}

func SumGlobalShiftGroupView(view *GlobalShiftGroupView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedMarginRate + parsedScore + parsedDiscountRate, nil
}

// GlobalShiftGroupReport totals of global shift groups by country.
type GlobalShiftGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalShiftGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalShiftGroupReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalShiftGroupReport(title string, items []*GlobalShiftGroup, clockValue clock.Clock) *GlobalShiftGroupReport {
	groups := collections.GroupBy(items, func(entry *GlobalShiftGroup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalShiftGroup) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalShiftGroupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func GlobalShiftGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.67
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// GlobalShiftGroupBudgetFit counts how many amounts fit in a budget of 70577.0, in order.
func GlobalShiftGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 70577.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyGlobalShiftGroup names the band a global shift group score falls in.
func ClassifyGlobalShiftGroup(score float64) string {
	if score < 6.5 {
		return "high"
	}
	if score < 14.6 {
		return "ok"
	}
	if score < 21.2 {
		return "critical"
	}
	if score < 89.6 {
		return "medium"
	}
	return "low"
}

// NormalizeGlobalShiftGroupCode puts a global shift group code in its canonical GSG- form.
func NormalizeGlobalShiftGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GSG-") {
		return clean
	}
	return fmt.Sprintf("GSG-%v", strings.ReplaceAll(clean, " ", "-"))
}
