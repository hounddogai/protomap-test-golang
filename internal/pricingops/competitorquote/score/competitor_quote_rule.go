package score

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

// CompetitorQuoteRuleStatus where a competitor quote rule is in its life cycle.
type CompetitorQuoteRuleStatus string

const (
	CompetitorQuoteRuleStatusCreated   CompetitorQuoteRuleStatus = "created"
	CompetitorQuoteRuleStatusValidated CompetitorQuoteRuleStatus = "validated"
	CompetitorQuoteRuleStatusPublished CompetitorQuoteRuleStatus = "published"
	CompetitorQuoteRuleStatusRetired   CompetitorQuoteRuleStatus = "retired"
)

// CompetitorQuoteRule is the record of a competitor quote rule and its current status.
type CompetitorQuoteRule struct {
	Code      string
	Name      string
	Minimum   float64
	PromoCode string
	UnitPrice float64
	Region    string
	Score     float64
	Budget    float64
	Aisle     string
	Status    CompetitorQuoteRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteRule) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteRuleStatusRetired:
		return true
	}
	return false
}

func (c *CompetitorQuoteRule) CanMoveTo(next CompetitorQuoteRuleStatus) bool {
	switch c.Status {
	case CompetitorQuoteRuleStatusCreated:
		switch next {
		case CompetitorQuoteRuleStatusPublished:
			return true
		}
		return false
	case CompetitorQuoteRuleStatusValidated:
		return next == CompetitorQuoteRuleStatusPublished || next == CompetitorQuoteRuleStatusRetired
	case CompetitorQuoteRuleStatusPublished:
		return next == CompetitorQuoteRuleStatusRetired
	}
	return false
}

func (c *CompetitorQuoteRule) MoveTo(next CompetitorQuoteRuleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote rule %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteRule) Label() string {
	return fmt.Sprintf("%v %v", "competitor quote rule", c.Code)
}

func (c *CompetitorQuoteRule) EffectiveVolume() float64 {
	return math.Round((c.Minimum-c.UnitPrice)*100) / 100
}

func (c *CompetitorQuoteRule) Copy() *CompetitorQuoteRule {
	return &CompetitorQuoteRule{
		Code:      c.Code,
		Name:      c.Name,
		Minimum:   c.Minimum,
		PromoCode: c.PromoCode,
		UnitPrice: c.UnitPrice,
		Region:    c.Region,
		Score:     c.Score,
		Budget:    c.Budget,
		Aisle:     c.Aisle,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteRule) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCompetitorQuoteRule starts a competitor quote rule in status created.
func NewCompetitorQuoteRule(code string, name string) *CompetitorQuoteRule {
	return &CompetitorQuoteRule{
		Code:      code,
		Name:      name,
		Minimum:   0.0,
		PromoCode: "",
		UnitPrice: 0.0,
		Region:    "",
		Score:     0.0,
		Budget:    0.0,
		Aisle:     "",
		Status:    CompetitorQuoteRuleStatusCreated,
	}
}

// CompetitorQuoteRuleRule is a rule a competitor quote rule must pass. Check returns its problems, or none.
type CompetitorQuoteRuleRule interface {
	Check(item *CompetitorQuoteRule) []string
}

type CompetitorQuoteRuleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteRuleRule = (*CompetitorQuoteRuleScoreRangeRule)(nil)

func (c *CompetitorQuoteRuleScoreRangeRule) Check(item *CompetitorQuoteRule) []string {
	value := item.Score
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CompetitorQuoteRuleMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteRuleRule = (*CompetitorQuoteRuleMinimumRangeRule)(nil)

func (c *CompetitorQuoteRuleMinimumRangeRule) Check(item *CompetitorQuoteRule) []string {
	value := item.Minimum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, c.Max))
	}
	return problems
}

type CompetitorQuoteRuleCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteRuleRule = (*CompetitorQuoteRuleCodePrefixRule)(nil)

func (c *CompetitorQuoteRuleCodePrefixRule) Check(item *CompetitorQuoteRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CompetitorQuoteRuleValidator runs every rule of a competitor quote rule.
type CompetitorQuoteRuleValidator struct {
	Rules []CompetitorQuoteRuleRule
}

func (c *CompetitorQuoteRuleValidator) Validate(item *CompetitorQuoteRule) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteRuleValidator) RequireValid(item *CompetitorQuoteRule) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteRuleValidator) ValidateAll(items []*CompetitorQuoteRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteRuleValidator() *CompetitorQuoteRuleValidator {
	return &CompetitorQuoteRuleValidator{
		Rules: []CompetitorQuoteRuleRule{
			&CompetitorQuoteRuleScoreRangeRule{Min: 6.0, Max: 3342.3},
			&CompetitorQuoteRuleMinimumRangeRule{Min: 1.5, Max: 3512.9},
			&CompetitorQuoteRuleCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// CompetitorQuoteRuleStore keeps competitor quote rules by code.
type CompetitorQuoteRuleStore interface {
	Find(code string) (*CompetitorQuoteRule, bool)
	Save(item *CompetitorQuoteRule)
	Remove(code string) bool
	List() []*CompetitorQuoteRule
}

// MemoryCompetitorQuoteRuleStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteRuleStore struct {
	Items map[string]*CompetitorQuoteRule
	Order []string
}

var _ CompetitorQuoteRuleStore = (*MemoryCompetitorQuoteRuleStore)(nil)

func (m *MemoryCompetitorQuoteRuleStore) Find(code string) (*CompetitorQuoteRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteRuleStore) Save(item *CompetitorQuoteRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteRuleStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteRuleStore) List() []*CompetitorQuoteRule {
	out := []*CompetitorQuoteRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteRuleStore() CompetitorQuoteRuleStore {
	return &MemoryCompetitorQuoteRuleStore{Items: map[string]*CompetitorQuoteRule{}, Order: []string{}}
}

// CachedCompetitorQuoteRuleStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteRuleStore struct {
	Inner  CompetitorQuoteRuleStore
	Cache  *cache.TTLCache[*CompetitorQuoteRule]
	Hits   int
	Misses int
}

var _ CompetitorQuoteRuleStore = (*CachedCompetitorQuoteRuleStore)(nil)

func (c *CachedCompetitorQuoteRuleStore) Find(code string) (*CompetitorQuoteRule, bool) {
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

func (c *CachedCompetitorQuoteRuleStore) Save(item *CompetitorQuoteRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteRuleStore) List() []*CompetitorQuoteRule {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteRuleStore(inner CompetitorQuoteRuleStore, ttl int, clockValue clock.Clock) CompetitorQuoteRuleStore {
	return &CachedCompetitorQuoteRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteRule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteRuleQuery selects competitor quote rules. Empty fields match all.
type CompetitorQuoteRuleQuery struct {
	Region    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (c *CompetitorQuoteRuleQuery) Matches(item *CompetitorQuoteRule) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Budget < c.MinBudget {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteRuleQuery) Apply(items []*CompetitorQuoteRule) []*CompetitorQuoteRule {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteRule) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteRules(store CompetitorQuoteRuleStore, query *CompetitorQuoteRuleQuery) []*CompetitorQuoteRule {
	return query.Apply(store.List())
}

// CompetitorQuoteRuleStep is one step of the competitor quote rule calculation.
type CompetitorQuoteRuleStep interface {
	Describe() string
	Adjust(item *CompetitorQuoteRule, value float64) float64
}

type CapCompetitorQuoteRuleAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteRuleStep = (*CapCompetitorQuoteRuleAdjuster)(nil)

func (c *CapCompetitorQuoteRuleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteRuleAdjuster) Adjust(item *CompetitorQuoteRule, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCompetitorQuoteRuleAdjuster struct {
	Step float64
}

var _ CompetitorQuoteRuleStep = (*RoundingCompetitorQuoteRuleAdjuster)(nil)

func (r *RoundingCompetitorQuoteRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteRuleAdjuster) Adjust(item *CompetitorQuoteRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RegionCompetitorQuoteRuleAdjuster struct {
	Factors map[string]float64
}

var _ CompetitorQuoteRuleStep = (*RegionCompetitorQuoteRuleAdjuster)(nil)

func (r *RegionCompetitorQuoteRuleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionCompetitorQuoteRuleAdjuster) Adjust(item *CompetitorQuoteRule, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CompetitorQuoteRuleEngine runs the competitor quote rule steps in order and keeps a trace of each.
type CompetitorQuoteRuleEngine struct {
	Steps   []CompetitorQuoteRuleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteRuleEngine) Run(item *CompetitorQuoteRule) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteRuleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteRuleEngine) EvaluateAll(items []*CompetitorQuoteRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCompetitorQuoteRuleEngine() *CompetitorQuoteRuleEngine {
	return &CompetitorQuoteRuleEngine{
		Steps: []CompetitorQuoteRuleStep{
			&CapCompetitorQuoteRuleAdjuster{Cap: 35620.0},
			&RoundingCompetitorQuoteRuleAdjuster{Step: 0.05},
			&RegionCompetitorQuoteRuleAdjuster{Factors: map[string]float64{"south": 0.94, "east": 1.18}},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 42865.9,
	}
}

// CompetitorQuoteRuleReport totals of competitor quote rules by region.
type CompetitorQuoteRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CompetitorQuoteRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CompetitorQuoteRuleReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCompetitorQuoteRuleReport(title string, items []*CompetitorQuoteRule, clockValue clock.Clock) *CompetitorQuoteRuleReport {
	groups := collections.GroupBy(items, func(entry *CompetitorQuoteRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CompetitorQuoteRule) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &CompetitorQuoteRuleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CompetitorQuoteRuleBudgetFit counts how many amounts fit in a budget of 50825.0, in order.
func CompetitorQuoteRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50825.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCompetitorQuoteRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
