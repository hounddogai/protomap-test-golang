// Package template holds the churn template records of insights's churn work, and the rules, stores, and
// calculations around them.
package template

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

// ChurnTemplateStatus where a churn template is in its life cycle.
type ChurnTemplateStatus string

const (
	ChurnTemplateStatusOpen     ChurnTemplateStatus = "open"
	ChurnTemplateStatusInReview ChurnTemplateStatus = "in_review"
	ChurnTemplateStatusResolved ChurnTemplateStatus = "resolved"
	ChurnTemplateStatusReopened ChurnTemplateStatus = "reopened"
	ChurnTemplateStatusArchived ChurnTemplateStatus = "archived"
)

// ChurnTemplate is the record of a churn template and its current status.
type ChurnTemplate struct {
	Code      string
	Title     string
	Minimum   float64
	OwnerID   string
	ExpiresAt int
	CreatedAt int
	Quantity  int
	StoreID   string
	Ratio     float64
	Status    ChurnTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnTemplate) IsTerminal() bool {
	switch c.Status {
	case ChurnTemplateStatusArchived:
		return true
	}
	return false
}

func (c *ChurnTemplate) CanMoveTo(next ChurnTemplateStatus) bool {
	switch c.Status {
	case ChurnTemplateStatusOpen:
		return next == ChurnTemplateStatusInReview || next == ChurnTemplateStatusArchived
	case ChurnTemplateStatusInReview:
		return next == ChurnTemplateStatusResolved
	case ChurnTemplateStatusResolved:
		switch next {
		case ChurnTemplateStatusReopened, ChurnTemplateStatusArchived:
			return true
		}
		return false
	case ChurnTemplateStatusReopened:
		return next == ChurnTemplateStatusArchived
	}
	return false
}

func (c *ChurnTemplate) MoveTo(next ChurnTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnTemplate) Label() string {
	return fmt.Sprintf("%v %v", "churn template", c.Code)
}

func (c *ChurnTemplate) EffectiveTotal() float64 {
	return math.Round((float64(c.Quantity)-float64(c.CreatedAt))*100) / 100
}

func (c *ChurnTemplate) Copy() *ChurnTemplate {
	return &ChurnTemplate{
		Code:      c.Code,
		Title:     c.Title,
		Minimum:   c.Minimum,
		OwnerID:   c.OwnerID,
		ExpiresAt: c.ExpiresAt,
		CreatedAt: c.CreatedAt,
		Quantity:  c.Quantity,
		StoreID:   c.StoreID,
		Ratio:     c.Ratio,
		Status:    c.Status,
	}
}

func (c *ChurnTemplate) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChurnTemplate starts a churn template in status open.
func NewChurnTemplate(code string, title string) *ChurnTemplate {
	return &ChurnTemplate{
		Code:      code,
		Title:     title,
		Minimum:   0.0,
		OwnerID:   "",
		ExpiresAt: 0,
		CreatedAt: 0,
		Quantity:  0,
		StoreID:   "",
		Ratio:     0.0,
		Status:    ChurnTemplateStatusOpen,
	}
}

// ChurnTemplateRule is a rule a churn template must pass. Check returns its problems, or none.
type ChurnTemplateRule interface {
	Check(item *ChurnTemplate) []string
}

type ChurnTemplateRequiredTitleRule struct {
	Message string
}

var _ ChurnTemplateRule = (*ChurnTemplateRequiredTitleRule)(nil)

func (c *ChurnTemplateRequiredTitleRule) Check(item *ChurnTemplate) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnTemplateAllowedOwnerIDRule struct {
	Allowed []string
}

var _ ChurnTemplateRule = (*ChurnTemplateAllowedOwnerIDRule)(nil)

func (c *ChurnTemplateAllowedOwnerIDRule) Check(item *ChurnTemplate) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.OwnerID)) {
		return []string{fmt.Sprintf("owner id %v is missing", item.OwnerID)}
	}
	return []string{}
}

type ChurnTemplateQuantityRangeRule struct {
	Min int
	Max int
}

var _ ChurnTemplateRule = (*ChurnTemplateQuantityRangeRule)(nil)

func (c *ChurnTemplateQuantityRangeRule) Check(item *ChurnTemplate) []string {
	value := item.Quantity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// ChurnTemplateValidator runs every rule of a churn template.
type ChurnTemplateValidator struct {
	Rules []ChurnTemplateRule
}

func (c *ChurnTemplateValidator) Validate(item *ChurnTemplate) []string {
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

func (c *ChurnTemplateValidator) RequireValid(item *ChurnTemplate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnTemplateValidator) ValidateAll(items []*ChurnTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnTemplateValidator() *ChurnTemplateValidator {
	return &ChurnTemplateValidator{
		Rules: []ChurnTemplateRule{
			&ChurnTemplateRequiredTitleRule{Message: "churn template needs this field"},
			&ChurnTemplateAllowedOwnerIDRule{Allowed: []string{"default"}},
			&ChurnTemplateQuantityRangeRule{Min: 120, Max: 120},
		},
	}
}

// ChurnTemplateStore keeps churn templates by code.
type ChurnTemplateStore interface {
	Find(code string) (*ChurnTemplate, bool)
	Save(item *ChurnTemplate)
	Remove(code string) bool
	List() []*ChurnTemplate
}

// MemoryChurnTemplateStore keeps records in memory, in the order they were first saved.
type MemoryChurnTemplateStore struct {
	Items map[string]*ChurnTemplate
	Order []string
}

var _ ChurnTemplateStore = (*MemoryChurnTemplateStore)(nil)

func (m *MemoryChurnTemplateStore) Find(code string) (*ChurnTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnTemplateStore) Save(item *ChurnTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnTemplateStore) Remove(code string) bool {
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

func (m *MemoryChurnTemplateStore) List() []*ChurnTemplate {
	out := []*ChurnTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnTemplateStore() ChurnTemplateStore {
	return &MemoryChurnTemplateStore{Items: map[string]*ChurnTemplate{}, Order: []string{}}
}

// CachedChurnTemplateStore serves reads from a short-lived cache in front of another store.
type CachedChurnTemplateStore struct {
	Inner  ChurnTemplateStore
	Cache  *cache.TTLCache[*ChurnTemplate]
	Hits   int
	Misses int
}

var _ ChurnTemplateStore = (*CachedChurnTemplateStore)(nil)

func (c *CachedChurnTemplateStore) Find(code string) (*ChurnTemplate, bool) {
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

func (c *CachedChurnTemplateStore) Save(item *ChurnTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnTemplateStore) List() []*ChurnTemplate {
	return c.Inner.List()
}

func NewCachedChurnTemplateStore(inner ChurnTemplateStore, ttl int, clockValue clock.Clock) ChurnTemplateStore {
	return &CachedChurnTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnTemplate](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnTemplateQuery selects churn templates. Empty fields match all.
type ChurnTemplateQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (c *ChurnTemplateQuery) Matches(item *ChurnTemplate) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Minimum < c.MinMinimum {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnTemplateQuery) Apply(items []*ChurnTemplate) []*ChurnTemplate {
	matched := collections.Filter(items, func(candidate *ChurnTemplate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnTemplates(store ChurnTemplateStore, query *ChurnTemplateQuery) []*ChurnTemplate {
	return query.Apply(store.List())
}

// ChurnTemplateAdjuster is one step of the churn template calculation.
type ChurnTemplateAdjuster interface {
	Describe() string
	Adjust(item *ChurnTemplate, value float64) float64
}

type RoundingChurnTemplateAdjuster struct {
	Step float64
}

var _ ChurnTemplateAdjuster = (*RoundingChurnTemplateAdjuster)(nil)

func (r *RoundingChurnTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnTemplateAdjuster) Adjust(item *ChurnTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedChurnTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnTemplateAdjuster = (*FlaggedChurnTemplateAdjuster)(nil)

func (f *FlaggedChurnTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnTemplateAdjuster) Adjust(item *ChurnTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapChurnTemplateAdjuster struct {
	Cap float64
}

var _ ChurnTemplateAdjuster = (*CapChurnTemplateAdjuster)(nil)

func (c *CapChurnTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnTemplateAdjuster) Adjust(item *ChurnTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type TieredChurnTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnTemplateAdjuster = (*TieredChurnTemplateAdjuster)(nil)

func (tcta *TieredChurnTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcta.Bounds))
}

func (tcta *TieredChurnTemplateAdjuster) Adjust(item *ChurnTemplate, value float64) float64 {
	for index := range len(tcta.Bounds) {
		if value <= tcta.Bounds[index] && index < len(tcta.Rates) {
			return value * tcta.Rates[index]
		}
	}
	return value
}

type TitleChurnTemplateAdjuster struct {
	Factors map[string]float64
}

var _ ChurnTemplateAdjuster = (*TitleChurnTemplateAdjuster)(nil)

func (tcta *TitleChurnTemplateAdjuster) Describe() string {
	return "by title"
}

func (tcta *TitleChurnTemplateAdjuster) Adjust(item *ChurnTemplate, value float64) float64 {
	factor, ok := tcta.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ChurnTemplateEngine runs the churn template steps in order and keeps a trace of each.
type ChurnTemplateEngine struct {
	Steps   []ChurnTemplateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnTemplateEngine) Compute(item *ChurnTemplate) float64 {
	current := item.EffectiveTotal()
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

func (c *ChurnTemplateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnTemplateEngine) EvaluateAll(items []*ChurnTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChurnTemplateEngine(flagsValue *flags.Registry) *ChurnTemplateEngine {
	return &ChurnTemplateEngine{
		Steps: []ChurnTemplateAdjuster{
			&RoundingChurnTemplateAdjuster{Step: 0.05},
			&FlaggedChurnTemplateAdjuster{Flags: flagsValue, Flag: "churn-template-seasonal", Percent: 8.4},
			&CapChurnTemplateAdjuster{Cap: 44279.0},
			&TieredChurnTemplateAdjuster{
				Bounds: []float64{5391.0, 8261.0, 8842.0, 9743.0},
				Rates:  []float64{1.16, 1.19, 1.15, 1.15},
			},
			&TitleChurnTemplateAdjuster{Factors: map[string]float64{"east": 0.74, "south": 1.28}},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 84492.2,
	}
}

// ChurnTemplateReport totals of churn templates by title.
type ChurnTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnTemplateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildChurnTemplateReport(title string, items []*ChurnTemplate, clockValue clock.Clock) *ChurnTemplateReport {
	groups := collections.GroupBy(items, func(entry *ChurnTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnTemplate) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnTemplateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChurnTemplateCoordinator moves churn templates through their life cycle and keeps a journal of what it did.
type ChurnTemplateCoordinator struct {
	Store     ChurnTemplateStore
	Validator *ChurnTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnTemplateEngine
}

func (c *ChurnTemplateCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnTemplateCoordinator) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn template %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnTemplateStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *ChurnTemplateCoordinator) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn template %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnTemplateStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *ChurnTemplateCoordinator) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn template %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnTemplateCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewChurnTemplateCoordinator(store ChurnTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnTemplateCoordinator {
	return &ChurnTemplateCoordinator{
		Store:     store,
		Validator: DefaultChurnTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnTemplateEngine(flagsValue),
	}
}

// ClassifyChurnTemplate names the band a churn template score falls in.
func ClassifyChurnTemplate(score float64) string {
	if score < 81.4 {
		return "critical"
	}
	if score < 98.0 {
		return "ok"
	}
	return "minimal"
}

func ChurnTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.59
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
