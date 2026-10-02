// Package digest holds the promo plan digest records of pricingops's promo plan work, and the rules, stores,
// and calculations around them.
package digest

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

// PromoPlanDigestStatus where a promo plan digest is in its life cycle.
type PromoPlanDigestStatus string

const (
	PromoPlanDigestStatusPlanned    PromoPlanDigestStatus = "planned"
	PromoPlanDigestStatusScheduled  PromoPlanDigestStatus = "scheduled"
	PromoPlanDigestStatusInProgress PromoPlanDigestStatus = "in_progress"
	PromoPlanDigestStatusCompleted  PromoPlanDigestStatus = "completed"
	PromoPlanDigestStatusCancelled  PromoPlanDigestStatus = "cancelled"
)

// PromoPlanDigest is a promo plan digest as the promo plan team keeps it.
type PromoPlanDigest struct {
	Code      string
	Name      string
	Summary   string
	Ceiling   float64
	Threshold float64
	Archived  bool
	Weight    float64
	Score     float64
	Category  string
	Budget    float64
	Status    PromoPlanDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanDigest) IsTerminal() bool {
	switch p.Status {
	case PromoPlanDigestStatusCancelled:
		return true
	}
	return false
}

func (p *PromoPlanDigest) CanMoveTo(next PromoPlanDigestStatus) bool {
	switch p.Status {
	case PromoPlanDigestStatusPlanned:
		switch next {
		case PromoPlanDigestStatusScheduled, PromoPlanDigestStatusCompleted:
			return true
		}
		return false
	case PromoPlanDigestStatusScheduled:
		return next == PromoPlanDigestStatusInProgress
	case PromoPlanDigestStatusInProgress:
		switch next {
		case PromoPlanDigestStatusCompleted, PromoPlanDigestStatusCancelled:
			return true
		}
		return false
	case PromoPlanDigestStatusCompleted:
		switch next {
		case PromoPlanDigestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanDigest) MoveTo(next PromoPlanDigestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan digest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanDigest) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PromoPlanDigest) AdjustedVolume() float64 {
	return math.Round(p.Score*p.Ceiling*100) / 100
}

func (p *PromoPlanDigest) Copy() *PromoPlanDigest {
	return &PromoPlanDigest{
		Code:      p.Code,
		Name:      p.Name,
		Summary:   p.Summary,
		Ceiling:   p.Ceiling,
		Threshold: p.Threshold,
		Archived:  p.Archived,
		Weight:    p.Weight,
		Score:     p.Score,
		Category:  p.Category,
		Budget:    p.Budget,
		Status:    p.Status,
	}
}

func (p *PromoPlanDigest) GroupKey() string {
	return text.Normalize(p.Category)
}

// NewPromoPlanDigest starts a promo plan digest in status planned.
func NewPromoPlanDigest(code string, name string) *PromoPlanDigest {
	return &PromoPlanDigest{
		Code:      code,
		Name:      name,
		Summary:   "",
		Ceiling:   0.0,
		Threshold: 0.0,
		Archived:  false,
		Weight:    0.0,
		Score:     0.0,
		Category:  "",
		Budget:    0.0,
		Status:    PromoPlanDigestStatusPlanned,
	}
}

// PromoPlanDigestRule is a rule a promo plan digest must pass. Check returns its problems, or none.
type PromoPlanDigestRule interface {
	Check(item *PromoPlanDigest) []string
}

type PromoPlanDigestAllowedNameRule struct {
	Allowed []string
}

var _ PromoPlanDigestRule = (*PromoPlanDigestAllowedNameRule)(nil)

func (p *PromoPlanDigestAllowedNameRule) Check(item *PromoPlanDigest) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is missing", item.Name)}
	}
	return []string{}
}

type PromoPlanDigestCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanDigestRule = (*PromoPlanDigestCodeLengthRule)(nil)

func (p *PromoPlanDigestCodeLengthRule) Check(item *PromoPlanDigest) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanDigestRequiredCodeRule struct {
	Message string
}

var _ PromoPlanDigestRule = (*PromoPlanDigestRequiredCodeRule)(nil)

func (p *PromoPlanDigestRequiredCodeRule) Check(item *PromoPlanDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanDigestRequiredNameRule struct {
	Message string
}

var _ PromoPlanDigestRule = (*PromoPlanDigestRequiredNameRule)(nil)

func (p *PromoPlanDigestRequiredNameRule) Check(item *PromoPlanDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PromoPlanDigestValidator runs every rule of a promo plan digest.
type PromoPlanDigestValidator struct {
	Rules []PromoPlanDigestRule
}

func (p *PromoPlanDigestValidator) Validate(item *PromoPlanDigest) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanDigestValidator) RequireValid(item *PromoPlanDigest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanDigestValidator) ValidateAll(items []*PromoPlanDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanDigestValidator() *PromoPlanDigestValidator {
	return &PromoPlanDigestValidator{
		Rules: []PromoPlanDigestRule{
			&PromoPlanDigestAllowedNameRule{Allowed: []string{"adaptive"}},
			&PromoPlanDigestCodeLengthRule{MaxLength: 80},
			&PromoPlanDigestRequiredCodeRule{Message: "promo plan digest needs an entry"},
			&PromoPlanDigestRequiredNameRule{Message: "promo plan digest needs a value"},
		},
	}
}

// PromoPlanDigestStore keeps promo plan digests by code.
type PromoPlanDigestStore interface {
	Find(code string) (*PromoPlanDigest, bool)
	Save(item *PromoPlanDigest)
	Remove(code string) bool
	List() []*PromoPlanDigest
}

// MemoryPromoPlanDigestStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanDigestStore struct {
	Items map[string]*PromoPlanDigest
	Order []string
}

var _ PromoPlanDigestStore = (*MemoryPromoPlanDigestStore)(nil)

func (m *MemoryPromoPlanDigestStore) Find(code string) (*PromoPlanDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanDigestStore) Save(item *PromoPlanDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanDigestStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanDigestStore) List() []*PromoPlanDigest {
	out := []*PromoPlanDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanDigestStore() PromoPlanDigestStore {
	return &MemoryPromoPlanDigestStore{Items: map[string]*PromoPlanDigest{}, Order: []string{}}
}

// CachedPromoPlanDigestStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanDigestStore struct {
	Inner  PromoPlanDigestStore
	Cache  *cache.TTLCache[*PromoPlanDigest]
	Hits   int
	Misses int
}

var _ PromoPlanDigestStore = (*CachedPromoPlanDigestStore)(nil)

func (c *CachedPromoPlanDigestStore) Find(code string) (*PromoPlanDigest, bool) {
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

func (c *CachedPromoPlanDigestStore) Save(item *PromoPlanDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanDigestStore) List() []*PromoPlanDigest {
	return c.Inner.List()
}

func NewCachedPromoPlanDigestStore(inner PromoPlanDigestStore, ttl int, clockValue clock.Clock) PromoPlanDigestStore {
	return &CachedPromoPlanDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanDigestQuery selects promo plan digests. Empty fields match all.
type PromoPlanDigestQuery struct {
	Category  string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (p *PromoPlanDigestQuery) Matches(item *PromoPlanDigest) bool {
	if p.Category != "" && text.Normalize(item.Category) != text.Normalize(p.Category) {
		return false
	}
	if item.Budget < p.MinBudget {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanDigestQuery) Apply(items []*PromoPlanDigest) []*PromoPlanDigest {
	matched := collections.Filter(items, func(candidate *PromoPlanDigest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanDigests(store PromoPlanDigestStore, query *PromoPlanDigestQuery) []*PromoPlanDigest {
	return query.Apply(store.List())
}

// PromoPlanDigestModifier is one step of the promo plan digest calculation.
type PromoPlanDigestModifier interface {
	Describe() string
	Adjust(item *PromoPlanDigest, value float64) float64
}

type CategoryPromoPlanDigestAdjuster struct {
	Factors map[string]float64
}

var _ PromoPlanDigestModifier = (*CategoryPromoPlanDigestAdjuster)(nil)

func (c *CategoryPromoPlanDigestAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryPromoPlanDigestAdjuster) Adjust(item *PromoPlanDigest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPromoPlanDigestAdjuster struct {
	Minimum float64
}

var _ PromoPlanDigestModifier = (*MinimumPromoPlanDigestAdjuster)(nil)

func (m *MinimumPromoPlanDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanDigestAdjuster) Adjust(item *PromoPlanDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PromoPlanDigestBudgetOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanDigestModifier = (*PromoPlanDigestBudgetOffsetAdjuster)(nil)

func (p *PromoPlanDigestBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", p.Weight)
}

func (p *PromoPlanDigestBudgetOffsetAdjuster) Adjust(item *PromoPlanDigest, value float64) float64 {
	return value + item.Budget*p.Weight
}

// PromoPlanDigestEngine runs the promo plan digest steps in order and keeps a trace of each.
type PromoPlanDigestEngine struct {
	Steps   []PromoPlanDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanDigestEngine) Evaluate(item *PromoPlanDigest) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PromoPlanDigestEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanDigestEngine) EvaluateAll(items []*PromoPlanDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPromoPlanDigestEngine() *PromoPlanDigestEngine {
	return &PromoPlanDigestEngine{
		Steps: []PromoPlanDigestModifier{
			&CategoryPromoPlanDigestAdjuster{Factors: map[string]float64{"central": 1.03, "east": 0.72}},
			&MinimumPromoPlanDigestAdjuster{Minimum: 26.5},
			&PromoPlanDigestBudgetOffsetAdjuster{Weight: 0.91},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 42554.6,
	}
}

// PromoPlanDigestView how screens and exports show a promo plan digest.
type PromoPlanDigestView struct {
	CodeText      string
	Name          string
	SummaryText   string
	Ceiling       string
	ThresholdText string
	Archived      string
	Weight        string
	ScoreText     string
	Category      string
	BudgetText    string
	StatusLabel   string
}

func ToPromoPlanDigestView(item *PromoPlanDigest) *PromoPlanDigestView {
	return &PromoPlanDigestView{
		CodeText:      text.Truncate(item.Code, 120),
		Name:          item.Name,
		SummaryText:   text.Truncate(item.Summary, 80),
		Ceiling:       strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Archived:      fmt.Sprintf("%v", item.Archived),
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		Category:      item.Category,
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanDigestViews(items []*PromoPlanDigest) []*PromoPlanDigestView {
	views := []*PromoPlanDigestView{}
	for _, item := range items {
		views = append(views, ToPromoPlanDigestView(item))
	}
	return views
}

func SumPromoPlanDigestView(view *PromoPlanDigestView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedCeiling + parsedThreshold + parsedWeight, nil
}

// PromoPlanDigestReport totals of promo plan digests by category.
type PromoPlanDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanDigestReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanDigestReport(title string, items []*PromoPlanDigest, clockValue clock.Clock) *PromoPlanDigestReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanDigest) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanDigestService moves promo plan digests through their life cycle and keeps a journal of what it
// did.
type PromoPlanDigestService struct {
	Store     PromoPlanDigestStore
	Validator *PromoPlanDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PromoPlanDigestEngine
}

func (p *PromoPlanDigestService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanDigestService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan digest %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanDigestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PromoPlanDigestService) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan digest %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanDigestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PromoPlanDigestService) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("promo plan digest %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PromoPlanDigestService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPromoPlanDigestService(store PromoPlanDigestStore, clockValue clock.Clock) *PromoPlanDigestService {
	return &PromoPlanDigestService{
		Store:     store,
		Validator: DefaultPromoPlanDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPromoPlanDigestEngine(),
	}
}

func PromoPlanDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// PromoPlanDigestBudgetFit counts how many amounts fit in a budget of 40881.0, in order.
func PromoPlanDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40881.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PromoPlanDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
