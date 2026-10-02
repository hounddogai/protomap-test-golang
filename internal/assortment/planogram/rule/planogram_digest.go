package rule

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

// PlanogramDigestStatus where a planogram digest is in its life cycle.
type PlanogramDigestStatus string

const (
	PlanogramDigestStatusNew     PlanogramDigestStatus = "new"
	PlanogramDigestStatusQueued  PlanogramDigestStatus = "queued"
	PlanogramDigestStatusRunning PlanogramDigestStatus = "running"
	PlanogramDigestStatusDone    PlanogramDigestStatus = "done"
	PlanogramDigestStatusFailed  PlanogramDigestStatus = "failed"
)

// PlanogramDigest is a planogram digest. Its code is unique within a tenant.
type PlanogramDigest struct {
	Code            string
	Label           string
	Source          string
	DurationMinutes int
	Archived        bool
	Cost            float64
	Revision        int
	Attributes      map[string]string
	Status          PlanogramDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramDigest) IsTerminal() bool {
	switch p.Status {
	case PlanogramDigestStatusFailed:
		return true
	}
	return false
}

func (p *PlanogramDigest) CanMoveTo(next PlanogramDigestStatus) bool {
	switch p.Status {
	case PlanogramDigestStatusNew:
		switch next {
		case PlanogramDigestStatusQueued, PlanogramDigestStatusRunning:
			return true
		}
		return false
	case PlanogramDigestStatusQueued:
		switch next {
		case PlanogramDigestStatusRunning, PlanogramDigestStatusDone:
			return true
		}
		return false
	case PlanogramDigestStatusRunning:
		return next == PlanogramDigestStatusDone || next == PlanogramDigestStatusFailed
	case PlanogramDigestStatusDone:
		switch next {
		case PlanogramDigestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PlanogramDigest) MoveTo(next PlanogramDigestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram digest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Revision += 1
	return nil
}

func (p *PlanogramDigest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Label)
}

func (p *PlanogramDigest) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PlanogramDigest) EffectiveVolume() float64 {
	return math.Round((float64(p.Revision)+float64(p.DurationMinutes))*100) / 100
}

func (p *PlanogramDigest) Copy() *PlanogramDigest {
	return &PlanogramDigest{
		Code:            p.Code,
		Label:           p.Label,
		Source:          p.Source,
		DurationMinutes: p.DurationMinutes,
		Archived:        p.Archived,
		Cost:            p.Cost,
		Revision:        p.Revision,
		Attributes:      p.Attributes,
		Status:          p.Status,
	}
}

func (p *PlanogramDigest) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPlanogramDigest starts a planogram digest in status new.
func NewPlanogramDigest(code string, label string) *PlanogramDigest {
	return &PlanogramDigest{
		Code:            code,
		Label:           label,
		Source:          "",
		DurationMinutes: 0,
		Archived:        false,
		Cost:            0.0,
		Revision:        0,
		Attributes:      map[string]string{},
		Status:          PlanogramDigestStatusNew,
	}
}

// PlanogramDigestRule is a rule a planogram digest must pass. Check returns its problems, or none.
type PlanogramDigestRule interface {
	Check(item *PlanogramDigest) []string
}

type PlanogramDigestRequiredLabelRule struct {
	Message string
}

var _ PlanogramDigestRule = (*PlanogramDigestRequiredLabelRule)(nil)

func (p *PlanogramDigestRequiredLabelRule) Check(item *PlanogramDigest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramDigestCostRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramDigestRule = (*PlanogramDigestCostRangeRule)(nil)

func (p *PlanogramDigestCostRangeRule) Check(item *PlanogramDigest) []string {
	value := item.Cost
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramDigestSourceLengthRule struct {
	MaxLength int
}

var _ PlanogramDigestRule = (*PlanogramDigestSourceLengthRule)(nil)

func (p *PlanogramDigestSourceLengthRule) Check(item *PlanogramDigest) []string {
	size := len(item.Source)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramDigestAllowedSourceRule struct {
	Allowed []string
}

var _ PlanogramDigestRule = (*PlanogramDigestAllowedSourceRule)(nil)

func (p *PlanogramDigestAllowedSourceRule) Check(item *PlanogramDigest) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is inconsistent", item.Source)}
	}
	return []string{}
}

type PlanogramDigestDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ PlanogramDigestRule = (*PlanogramDigestDurationMinutesRangeRule)(nil)

func (p *PlanogramDigestDurationMinutesRangeRule) Check(item *PlanogramDigest) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, p.Max))
	}
	return problems
}

type PlanogramDigestRequiredCodeRule struct {
	Message string
}

var _ PlanogramDigestRule = (*PlanogramDigestRequiredCodeRule)(nil)

func (p *PlanogramDigestRequiredCodeRule) Check(item *PlanogramDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramDigestValidator runs every rule of a planogram digest.
type PlanogramDigestValidator struct {
	Rules []PlanogramDigestRule
}

func (p *PlanogramDigestValidator) Validate(item *PlanogramDigest) []string {
	problems := []string{}
	for _, ruleValue := range p.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramDigestValidator) RequireValid(item *PlanogramDigest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramDigestValidator) ValidateAll(items []*PlanogramDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramDigestValidator() *PlanogramDigestValidator {
	return &PlanogramDigestValidator{
		Rules: []PlanogramDigestRule{
			&PlanogramDigestRequiredLabelRule{Message: "planogram digest needs a value"},
			&PlanogramDigestCostRangeRule{Min: 4.4, Max: 1748.4},
			&PlanogramDigestSourceLengthRule{MaxLength: 1000},
			&PlanogramDigestAllowedSourceRule{Allowed: []string{}},
			&PlanogramDigestDurationMinutesRangeRule{Min: 255, Max: 255},
			&PlanogramDigestRequiredCodeRule{Message: "planogram digest needs a value"},
		},
	}
}

// PlanogramDigestStore keeps planogram digests by code.
type PlanogramDigestStore interface {
	Find(code string) (*PlanogramDigest, bool)
	Save(item *PlanogramDigest)
	Remove(code string) bool
	List() []*PlanogramDigest
}

// MemoryPlanogramDigestStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramDigestStore struct {
	Items map[string]*PlanogramDigest
	Order []string
}

var _ PlanogramDigestStore = (*MemoryPlanogramDigestStore)(nil)

func (m *MemoryPlanogramDigestStore) Find(code string) (*PlanogramDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramDigestStore) Save(item *PlanogramDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramDigestStore) Remove(code string) bool {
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

func (m *MemoryPlanogramDigestStore) List() []*PlanogramDigest {
	out := []*PlanogramDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramDigestStore() PlanogramDigestStore {
	return &MemoryPlanogramDigestStore{Items: map[string]*PlanogramDigest{}, Order: []string{}}
}

// CachedPlanogramDigestStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramDigestStore struct {
	Inner  PlanogramDigestStore
	Cache  *cache.TTLCache[*PlanogramDigest]
	Hits   int
	Misses int
}

var _ PlanogramDigestStore = (*CachedPlanogramDigestStore)(nil)

func (c *CachedPlanogramDigestStore) Find(code string) (*PlanogramDigest, bool) {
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

func (c *CachedPlanogramDigestStore) Save(item *PlanogramDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramDigestStore) List() []*PlanogramDigest {
	return c.Inner.List()
}

func NewCachedPlanogramDigestStore(inner PlanogramDigestStore, ttl int, clockValue clock.Clock) PlanogramDigestStore {
	return &CachedPlanogramDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramDigest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramDigestQuery selects planogram digests. Empty fields match all.
type PlanogramDigestQuery struct {
	Source      string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (p *PlanogramDigestQuery) Matches(item *PlanogramDigest) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.Revision < p.MinRevision {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramDigestQuery) Apply(items []*PlanogramDigest) []*PlanogramDigest {
	matched := collections.Filter(items, func(candidate *PlanogramDigest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramDigests(store PlanogramDigestStore, query *PlanogramDigestQuery) []*PlanogramDigest {
	return query.Apply(store.List())
}

// PlanogramDigestModifier is one step of the planogram digest calculation.
type PlanogramDigestModifier interface {
	Describe() string
	Adjust(item *PlanogramDigest, value float64) float64
}

type RoundingPlanogramDigestAdjuster struct {
	Step float64
}

var _ PlanogramDigestModifier = (*RoundingPlanogramDigestAdjuster)(nil)

func (r *RoundingPlanogramDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramDigestAdjuster) Adjust(item *PlanogramDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPlanogramDigestAdjuster struct {
	Percent float64
}

var _ PlanogramDigestModifier = (*PercentPlanogramDigestAdjuster)(nil)

func (p *PercentPlanogramDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramDigestAdjuster) Adjust(item *PlanogramDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapPlanogramDigestAdjuster struct {
	Cap float64
}

var _ PlanogramDigestModifier = (*CapPlanogramDigestAdjuster)(nil)

func (c *CapPlanogramDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPlanogramDigestAdjuster) Adjust(item *PlanogramDigest, value float64) float64 {
	return min(value, c.Cap)
}

// PlanogramDigestEngine runs the planogram digest steps in order and keeps a trace of each.
type PlanogramDigestEngine struct {
	Steps   []PlanogramDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramDigestEngine) Evaluate(item *PlanogramDigest) float64 {
	current := item.EffectiveVolume()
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

func (p *PlanogramDigestEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramDigestEngine) EvaluateAll(items []*PlanogramDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPlanogramDigestEngine() *PlanogramDigestEngine {
	return &PlanogramDigestEngine{
		Steps: []PlanogramDigestModifier{
			&RoundingPlanogramDigestAdjuster{Step: 1.0},
			&PercentPlanogramDigestAdjuster{Percent: 12.0},
			&CapPlanogramDigestAdjuster{Cap: 44938.0},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 47264.0,
	}
}

// PlanogramDigestReport totals of planogram digests by source.
type PlanogramDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramDigestReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"source", "count", "total", "share"})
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

func BuildPlanogramDigestReport(title string, items []*PlanogramDigest, clockValue clock.Clock) *PlanogramDigestReport {
	groups := collections.GroupBy(items, func(entry *PlanogramDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PlanogramDigest) float64 { return entry.EffectiveVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PlanogramDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PlanogramDigestDesk moves planogram digests through their life cycle and keeps a journal of what it did.
type PlanogramDigestDesk struct {
	Store     PlanogramDigestStore
	Validator *PlanogramDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PlanogramDigestEngine
}

func (p *PlanogramDigestDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramDigestDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram digest %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramDigestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PlanogramDigestDesk) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram digest %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramDigestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PlanogramDigestDesk) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("planogram digest %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PlanogramDigestDesk) ReviewStale(cutoff int) int {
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

func NewPlanogramDigestDesk(store PlanogramDigestStore, clockValue clock.Clock) *PlanogramDigestDesk {
	return &PlanogramDigestDesk{
		Store:     store,
		Validator: DefaultPlanogramDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPlanogramDigestEngine(),
	}
}

func PlanogramDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// PlanogramDigestBudgetFit counts how many amounts fit in a budget of 55917.0, in order.
func PlanogramDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55917.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
