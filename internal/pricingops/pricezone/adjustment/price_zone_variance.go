package adjustment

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

// PriceZoneVarianceStatus where a price zone variance is in its life cycle.
type PriceZoneVarianceStatus string

const (
	PriceZoneVarianceStatusIdle     PriceZoneVarianceStatus = "idle"
	PriceZoneVarianceStatusWarming  PriceZoneVarianceStatus = "warming"
	PriceZoneVarianceStatusReady    PriceZoneVarianceStatus = "ready"
	PriceZoneVarianceStatusDraining PriceZoneVarianceStatus = "draining"
	PriceZoneVarianceStatusStopped  PriceZoneVarianceStatus = "stopped"
)

// PriceZoneVariance is a price zone variance as the price zone team keeps it.
type PriceZoneVariance struct {
	Code         string
	Title        string
	ReorderPoint int
	Sequence     int
	BatchSize    int
	Description  string
	StartsAt     int
	Status       PriceZoneVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneVariance) IsTerminal() bool {
	switch p.Status {
	case PriceZoneVarianceStatusStopped:
		return true
	}
	return false
}

func (p *PriceZoneVariance) CanMoveTo(next PriceZoneVarianceStatus) bool {
	switch p.Status {
	case PriceZoneVarianceStatusIdle:
		switch next {
		case PriceZoneVarianceStatusWarming:
			return true
		}
		return false
	case PriceZoneVarianceStatusWarming:
		switch next {
		case PriceZoneVarianceStatusDraining:
			return true
		}
		return false
	case PriceZoneVarianceStatusReady:
		return next == PriceZoneVarianceStatusDraining
	case PriceZoneVarianceStatusDraining:
		switch next {
		case PriceZoneVarianceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneVariance) MoveTo(next PriceZoneVarianceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone variance %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PriceZoneVariance) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PriceZoneVariance) ProjectedLoad() float64 {
	return math.Round(float64(p.Sequence)*float64(p.ReorderPoint)*100) / 100
}

func (p *PriceZoneVariance) Copy() *PriceZoneVariance {
	return &PriceZoneVariance{
		Code:         p.Code,
		Title:        p.Title,
		ReorderPoint: p.ReorderPoint,
		Sequence:     p.Sequence,
		BatchSize:    p.BatchSize,
		Description:  p.Description,
		StartsAt:     p.StartsAt,
		Status:       p.Status,
	}
}

func (p *PriceZoneVariance) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceZoneVariance starts a price zone variance in status idle.
func NewPriceZoneVariance(code string, title string) *PriceZoneVariance {
	return &PriceZoneVariance{
		Code:         code,
		Title:        title,
		ReorderPoint: 0,
		Sequence:     0,
		BatchSize:    0,
		Description:  "",
		StartsAt:     0,
		Status:       PriceZoneVarianceStatusIdle,
	}
}

// PriceZoneVarianceRule is a rule a price zone variance must pass. Check returns its problems, or none.
type PriceZoneVarianceRule interface {
	Check(item *PriceZoneVariance) []string
}

type PriceZoneVarianceRequiredDescriptionRule struct {
	Message string
}

var _ PriceZoneVarianceRule = (*PriceZoneVarianceRequiredDescriptionRule)(nil)

func (p *PriceZoneVarianceRequiredDescriptionRule) Check(item *PriceZoneVariance) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneVarianceCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneVarianceRule = (*PriceZoneVarianceCodeLengthRule)(nil)

func (p *PriceZoneVarianceCodeLengthRule) Check(item *PriceZoneVariance) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneVarianceRequiredCodeRule struct {
	Message string
}

var _ PriceZoneVarianceRule = (*PriceZoneVarianceRequiredCodeRule)(nil)

func (p *PriceZoneVarianceRequiredCodeRule) Check(item *PriceZoneVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneVarianceRequiredTitleRule struct {
	Message string
}

var _ PriceZoneVarianceRule = (*PriceZoneVarianceRequiredTitleRule)(nil)

func (p *PriceZoneVarianceRequiredTitleRule) Check(item *PriceZoneVariance) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneVarianceSequenceRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneVarianceRule = (*PriceZoneVarianceSequenceRangeRule)(nil)

func (p *PriceZoneVarianceSequenceRangeRule) Check(item *PriceZoneVariance) []string {
	value := item.Sequence
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PriceZoneVarianceValidator runs every rule of a price zone variance.
type PriceZoneVarianceValidator struct {
	Rules []PriceZoneVarianceRule
}

func (p *PriceZoneVarianceValidator) Validate(item *PriceZoneVariance) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PriceZoneVarianceValidator) RequireValid(item *PriceZoneVariance) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneVarianceValidator) ValidateAll(items []*PriceZoneVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneVarianceValidator() *PriceZoneVarianceValidator {
	return &PriceZoneVarianceValidator{
		Rules: []PriceZoneVarianceRule{
			&PriceZoneVarianceRequiredDescriptionRule{Message: "price zone variance needs a value"},
			&PriceZoneVarianceCodeLengthRule{MaxLength: 64},
			&PriceZoneVarianceRequiredCodeRule{Message: "price zone variance needs an entry"},
			&PriceZoneVarianceRequiredTitleRule{Message: "price zone variance needs a value"},
			&PriceZoneVarianceSequenceRangeRule{Min: 80, Max: 3600},
		},
	}
}

// PriceZoneVarianceStore keeps price zone variances by code.
type PriceZoneVarianceStore interface {
	Find(code string) (*PriceZoneVariance, bool)
	Save(item *PriceZoneVariance)
	Remove(code string) bool
	List() []*PriceZoneVariance
}

// MemoryPriceZoneVarianceStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneVarianceStore struct {
	Items map[string]*PriceZoneVariance
	Order []string
}

var _ PriceZoneVarianceStore = (*MemoryPriceZoneVarianceStore)(nil)

func (m *MemoryPriceZoneVarianceStore) Find(code string) (*PriceZoneVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneVarianceStore) Save(item *PriceZoneVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneVarianceStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneVarianceStore) List() []*PriceZoneVariance {
	out := []*PriceZoneVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneVarianceStore() PriceZoneVarianceStore {
	return &MemoryPriceZoneVarianceStore{Items: map[string]*PriceZoneVariance{}, Order: []string{}}
}

// CachedPriceZoneVarianceStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneVarianceStore struct {
	Inner  PriceZoneVarianceStore
	Cache  *cache.TTLCache[*PriceZoneVariance]
	Hits   int
	Misses int
}

var _ PriceZoneVarianceStore = (*CachedPriceZoneVarianceStore)(nil)

func (c *CachedPriceZoneVarianceStore) Find(code string) (*PriceZoneVariance, bool) {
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

func (c *CachedPriceZoneVarianceStore) Save(item *PriceZoneVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneVarianceStore) List() []*PriceZoneVariance {
	return c.Inner.List()
}

func NewCachedPriceZoneVarianceStore(inner PriceZoneVarianceStore, ttl int, clockValue clock.Clock) PriceZoneVarianceStore {
	return &CachedPriceZoneVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneVarianceQuery selects price zone variances. Empty fields match all.
type PriceZoneVarianceQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (p *PriceZoneVarianceQuery) Matches(item *PriceZoneVariance) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.BatchSize < p.MinBatchSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneVarianceQuery) Apply(items []*PriceZoneVariance) []*PriceZoneVariance {
	matched := collections.Filter(items, func(candidate *PriceZoneVariance) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneVariances(store PriceZoneVarianceStore, query *PriceZoneVarianceQuery) []*PriceZoneVariance {
	return query.Apply(store.List())
}

// PriceZoneVarianceModifier is one step of the price zone variance calculation.
type PriceZoneVarianceModifier interface {
	Describe() string
	Adjust(item *PriceZoneVariance, value float64) float64
}

type PercentPriceZoneVarianceAdjuster struct {
	Percent float64
}

var _ PriceZoneVarianceModifier = (*PercentPriceZoneVarianceAdjuster)(nil)

func (p *PercentPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneVarianceAdjuster) Adjust(item *PriceZoneVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedPriceZoneVarianceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PriceZoneVarianceModifier = (*FlaggedPriceZoneVarianceAdjuster)(nil)

func (f *FlaggedPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPriceZoneVarianceAdjuster) Adjust(item *PriceZoneVariance, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapPriceZoneVarianceAdjuster struct {
	Cap float64
}

var _ PriceZoneVarianceModifier = (*CapPriceZoneVarianceAdjuster)(nil)

func (c *CapPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneVarianceAdjuster) Adjust(item *PriceZoneVariance, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPriceZoneVarianceAdjuster struct {
	Minimum float64
}

var _ PriceZoneVarianceModifier = (*MinimumPriceZoneVarianceAdjuster)(nil)

func (m *MinimumPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneVarianceAdjuster) Adjust(item *PriceZoneVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPriceZoneVarianceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneVarianceModifier = (*TieredPriceZoneVarianceAdjuster)(nil)

func (tpzva *TieredPriceZoneVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzva.Bounds))
}

func (tpzva *TieredPriceZoneVarianceAdjuster) Adjust(item *PriceZoneVariance, value float64) float64 {
	for index := range len(tpzva.Bounds) {
		if value <= tpzva.Bounds[index] && index < len(tpzva.Rates) {
			return value * tpzva.Rates[index]
		}
	}
	return value
}

type PriceZoneVarianceStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneVarianceModifier = (*PriceZoneVarianceStartsAtOffsetAdjuster)(nil)

func (p *PriceZoneVarianceStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", p.Weight)
}

func (p *PriceZoneVarianceStartsAtOffsetAdjuster) Adjust(item *PriceZoneVariance, value float64) float64 {
	return value + float64(item.StartsAt)*p.Weight
}

// PriceZoneVarianceEngine runs the price zone variance steps in order and keeps a trace of each.
type PriceZoneVarianceEngine struct {
	Steps   []PriceZoneVarianceModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneVarianceEngine) Evaluate(item *PriceZoneVariance) float64 {
	current := item.ProjectedLoad()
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

func (p *PriceZoneVarianceEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneVarianceEngine) EvaluateAll(items []*PriceZoneVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceZoneVarianceEngine(flagsValue *flags.Registry) *PriceZoneVarianceEngine {
	return &PriceZoneVarianceEngine{
		Steps: []PriceZoneVarianceModifier{
			&PercentPriceZoneVarianceAdjuster{Percent: 6.7},
			&FlaggedPriceZoneVarianceAdjuster{
				Flags:   flagsValue,
				Flag:    "price-zone-variance-lenient",
				Percent: -9.3,
			},
			&CapPriceZoneVarianceAdjuster{Cap: 44203.0},
			&MinimumPriceZoneVarianceAdjuster{Minimum: 45.8},
			&TieredPriceZoneVarianceAdjuster{Bounds: []float64{2332.0, 3239.0}, Rates: []float64{0.82, 1.03}},
			&PriceZoneVarianceStartsAtOffsetAdjuster{Weight: 1.9},
		},
		Trace:   []string{},
		Floor:   1.5,
		Ceiling: 31283.8,
	}
}

// PriceZoneVarianceReport totals of price zone variances by title.
type PriceZoneVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PriceZoneVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PriceZoneVarianceReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPriceZoneVarianceReport(title string, items []*PriceZoneVariance, clockValue clock.Clock) *PriceZoneVarianceReport {
	groups := collections.GroupBy(items, func(entry *PriceZoneVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PriceZoneVariance) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &PriceZoneVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PriceZoneVarianceService moves price zone variances through their life cycle and keeps a journal of what it
// did.
type PriceZoneVarianceService struct {
	Store     PriceZoneVarianceStore
	Validator *PriceZoneVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneVarianceEngine
}

func (p *PriceZoneVarianceService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneVarianceService) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone variance %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneVarianceStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PriceZoneVarianceService) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone variance %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneVarianceStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PriceZoneVarianceService) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone variance %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneVarianceService) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewPriceZoneVarianceService(store PriceZoneVarianceStore, clockValue clock.Clock, flagsValue *flags.Registry) *PriceZoneVarianceService {
	return &PriceZoneVarianceService{
		Store:     store,
		Validator: DefaultPriceZoneVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneVarianceEngine(flagsValue),
	}
}

// ClassifyPriceZoneVariance names the band a price zone variance score falls in.
func ClassifyPriceZoneVariance(score float64) string {
	if score < 7.8 {
		return "elevated"
	}
	if score < 41.9 {
		return "low"
	}
	if score < 94.4 {
		return "high"
	}
	return "medium"
}

// ProbePriceZoneVariance runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneVariance() int {
	policy := retry.DefaultPolicy("price-zone-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
