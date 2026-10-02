package recorditem

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneSummaryStatus where a price zone summary is in its life cycle.
type PriceZoneSummaryStatus string

const (
	PriceZoneSummaryStatusCreated   PriceZoneSummaryStatus = "created"
	PriceZoneSummaryStatusValidated PriceZoneSummaryStatus = "validated"
	PriceZoneSummaryStatusPublished PriceZoneSummaryStatus = "published"
	PriceZoneSummaryStatusRetired   PriceZoneSummaryStatus = "retired"
)

// PriceZoneSummary is the record of a price zone summary and its current status.
type PriceZoneSummary struct {
	Code         string
	Title        string
	Region       string
	ReorderPoint int
	Quantity     int
	ListPrice    float64
	Attributes   map[string]string
	Status       PriceZoneSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneSummary) IsTerminal() bool {
	switch p.Status {
	case PriceZoneSummaryStatusRetired:
		return true
	}
	return false
}

func (p *PriceZoneSummary) CanMoveTo(next PriceZoneSummaryStatus) bool {
	switch p.Status {
	case PriceZoneSummaryStatusCreated:
		return next == PriceZoneSummaryStatusPublished || next == PriceZoneSummaryStatusRetired
	case PriceZoneSummaryStatusValidated:
		switch next {
		case PriceZoneSummaryStatusRetired:
			return true
		}
		return false
	case PriceZoneSummaryStatusPublished:
		return next == PriceZoneSummaryStatusRetired
	}
	return false
}

func (p *PriceZoneSummary) MoveTo(next PriceZoneSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneSummary) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PriceZoneSummary) Attribute(key string, fallback string) string {
	found, ok := p.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (p *PriceZoneSummary) AdjustedVolume() float64 {
	return math.Round(float64(p.ReorderPoint)*float64(p.Quantity)*100) / 100
}

func (p *PriceZoneSummary) Copy() *PriceZoneSummary {
	return &PriceZoneSummary{
		Code:         p.Code,
		Title:        p.Title,
		Region:       p.Region,
		ReorderPoint: p.ReorderPoint,
		Quantity:     p.Quantity,
		ListPrice:    p.ListPrice,
		Attributes:   p.Attributes,
		Status:       p.Status,
	}
}

func (p *PriceZoneSummary) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPriceZoneSummary starts a price zone summary in status created.
func NewPriceZoneSummary(code string, title string) *PriceZoneSummary {
	return &PriceZoneSummary{
		Code:         code,
		Title:        title,
		Region:       "",
		ReorderPoint: 0,
		Quantity:     0,
		ListPrice:    0.0,
		Attributes:   map[string]string{},
		Status:       PriceZoneSummaryStatusCreated,
	}
}

// PriceZoneSummaryRule is a rule a price zone summary must pass. Check returns its problems, or none.
type PriceZoneSummaryRule interface {
	Check(item *PriceZoneSummary) []string
}

type PriceZoneSummaryListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneSummaryRule = (*PriceZoneSummaryListPriceRangeRule)(nil)

func (p *PriceZoneSummaryListPriceRangeRule) Check(item *PriceZoneSummary) []string {
	value := item.ListPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneSummaryAllowedRegionRule struct {
	Allowed []string
}

var _ PriceZoneSummaryRule = (*PriceZoneSummaryAllowedRegionRule)(nil)

func (p *PriceZoneSummaryAllowedRegionRule) Check(item *PriceZoneSummary) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is out of range", item.Region)}
	}
	return []string{}
}

type PriceZoneSummaryRequiredRegionRule struct {
	Message string
}

var _ PriceZoneSummaryRule = (*PriceZoneSummaryRequiredRegionRule)(nil)

func (p *PriceZoneSummaryRequiredRegionRule) Check(item *PriceZoneSummary) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneSummaryRequiredCodeRule struct {
	Message string
}

var _ PriceZoneSummaryRule = (*PriceZoneSummaryRequiredCodeRule)(nil)

func (p *PriceZoneSummaryRequiredCodeRule) Check(item *PriceZoneSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneSummaryQuantityRangeRule struct {
	Min int
	Max int
}

var _ PriceZoneSummaryRule = (*PriceZoneSummaryQuantityRangeRule)(nil)

func (p *PriceZoneSummaryQuantityRangeRule) Check(item *PriceZoneSummary) []string {
	value := item.Quantity
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, p.Max))
	}
	return problems
}

// PriceZoneSummaryValidator runs every rule of a price zone summary.
type PriceZoneSummaryValidator struct {
	Rules []PriceZoneSummaryRule
}

func (p *PriceZoneSummaryValidator) Validate(item *PriceZoneSummary) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PriceZoneSummaryValidator) RequireValid(item *PriceZoneSummary) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneSummaryValidator) ValidateAll(items []*PriceZoneSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneSummaryValidator() *PriceZoneSummaryValidator {
	return &PriceZoneSummaryValidator{
		Rules: []PriceZoneSummaryRule{
			&PriceZoneSummaryListPriceRangeRule{Min: 5.9, Max: 2658.7},
			&PriceZoneSummaryAllowedRegionRule{Allowed: []string{"batched", "legacy"}},
			&PriceZoneSummaryRequiredRegionRule{Message: "price zone summary needs an entry"},
			&PriceZoneSummaryRequiredCodeRule{Message: "price zone summary needs this field"},
			&PriceZoneSummaryQuantityRangeRule{Min: 16, Max: 120},
		},
	}
}

// PriceZoneSummaryStore keeps price zone summaries by code.
type PriceZoneSummaryStore interface {
	Find(code string) (*PriceZoneSummary, bool)
	Save(item *PriceZoneSummary)
	Remove(code string) bool
	List() []*PriceZoneSummary
}

// MemoryPriceZoneSummaryStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneSummaryStore struct {
	Items map[string]*PriceZoneSummary
	Order []string
}

var _ PriceZoneSummaryStore = (*MemoryPriceZoneSummaryStore)(nil)

func (m *MemoryPriceZoneSummaryStore) Find(code string) (*PriceZoneSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneSummaryStore) Save(item *PriceZoneSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneSummaryStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneSummaryStore) List() []*PriceZoneSummary {
	out := []*PriceZoneSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneSummaryStore() PriceZoneSummaryStore {
	return &MemoryPriceZoneSummaryStore{Items: map[string]*PriceZoneSummary{}, Order: []string{}}
}

// CachedPriceZoneSummaryStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneSummaryStore struct {
	Inner  PriceZoneSummaryStore
	Cache  *cache.TTLCache[*PriceZoneSummary]
	Hits   int
	Misses int
}

var _ PriceZoneSummaryStore = (*CachedPriceZoneSummaryStore)(nil)

func (c *CachedPriceZoneSummaryStore) Find(code string) (*PriceZoneSummary, bool) {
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

func (c *CachedPriceZoneSummaryStore) Save(item *PriceZoneSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneSummaryStore) List() []*PriceZoneSummary {
	return c.Inner.List()
}

func NewCachedPriceZoneSummaryStore(inner PriceZoneSummaryStore, ttl int, clockValue clock.Clock) PriceZoneSummaryStore {
	return &CachedPriceZoneSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneSummaryQuery selects price zone summaries. Empty fields match all.
type PriceZoneSummaryQuery struct {
	Region       string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (p *PriceZoneSummaryQuery) Matches(item *PriceZoneSummary) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.ListPrice < p.MinListPrice {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneSummaryQuery) Apply(items []*PriceZoneSummary) []*PriceZoneSummary {
	matched := collections.Filter(items, func(candidate *PriceZoneSummary) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneSummaries(store PriceZoneSummaryStore, query *PriceZoneSummaryQuery) []*PriceZoneSummary {
	return query.Apply(store.List())
}

// PriceZoneSummaryStep is one step of the price zone summary calculation.
type PriceZoneSummaryStep interface {
	Describe() string
	Adjust(item *PriceZoneSummary, value float64) float64
}

type RoundingPriceZoneSummaryAdjuster struct {
	Step float64
}

var _ PriceZoneSummaryStep = (*RoundingPriceZoneSummaryAdjuster)(nil)

func (r *RoundingPriceZoneSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneSummaryAdjuster) Adjust(item *PriceZoneSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumPriceZoneSummaryAdjuster struct {
	Minimum float64
}

var _ PriceZoneSummaryStep = (*MinimumPriceZoneSummaryAdjuster)(nil)

func (m *MinimumPriceZoneSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneSummaryAdjuster) Adjust(item *PriceZoneSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentPriceZoneSummaryAdjuster struct {
	Percent float64
}

var _ PriceZoneSummaryStep = (*PercentPriceZoneSummaryAdjuster)(nil)

func (p *PercentPriceZoneSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneSummaryAdjuster) Adjust(item *PriceZoneSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionPriceZoneSummaryAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneSummaryStep = (*RegionPriceZoneSummaryAdjuster)(nil)

func (r *RegionPriceZoneSummaryAdjuster) Describe() string {
	return "by region"
}

func (r *RegionPriceZoneSummaryAdjuster) Adjust(item *PriceZoneSummary, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredPriceZoneSummaryAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PriceZoneSummaryStep = (*TieredPriceZoneSummaryAdjuster)(nil)

func (tpzsa *TieredPriceZoneSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpzsa.Bounds))
}

func (tpzsa *TieredPriceZoneSummaryAdjuster) Adjust(item *PriceZoneSummary, value float64) float64 {
	for index := range len(tpzsa.Bounds) {
		if value <= tpzsa.Bounds[index] && index < len(tpzsa.Rates) {
			return value * tpzsa.Rates[index]
		}
	}
	return value
}

// PriceZoneSummaryEngine runs the price zone summary steps in order and keeps a trace of each.
type PriceZoneSummaryEngine struct {
	Steps   []PriceZoneSummaryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneSummaryEngine) Evaluate(item *PriceZoneSummary) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PriceZoneSummaryEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneSummaryEngine) EvaluateAll(items []*PriceZoneSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPriceZoneSummaryEngine() *PriceZoneSummaryEngine {
	return &PriceZoneSummaryEngine{
		Steps: []PriceZoneSummaryStep{
			&RoundingPriceZoneSummaryAdjuster{Step: 0.5},
			&MinimumPriceZoneSummaryAdjuster{Minimum: 4.1},
			&PercentPriceZoneSummaryAdjuster{Percent: -3.8},
			&RegionPriceZoneSummaryAdjuster{Factors: map[string]float64{"south": 1.01}},
			&TieredPriceZoneSummaryAdjuster{
				Bounds: []float64{243.0, 5995.0, 7985.0, 8864.0},
				Rates:  []float64{1.04, 1.05, 0.87, 0.99},
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 51846.2,
	}
}

// PriceZoneSummaryService moves price zone summaries through their life cycle and keeps a journal of what it
// did.
type PriceZoneSummaryService struct {
	Store     PriceZoneSummaryStore
	Validator *PriceZoneSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneSummaryEngine
}

func (p *PriceZoneSummaryService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneSummaryService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone summary %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneSummaryStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PriceZoneSummaryService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone summary %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneSummaryStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PriceZoneSummaryService) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone summary %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneSummaryService) Sweep(cutoff int) int {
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

func NewPriceZoneSummaryService(store PriceZoneSummaryStore, clockValue clock.Clock) *PriceZoneSummaryService {
	return &PriceZoneSummaryService{
		Store:     store,
		Validator: DefaultPriceZoneSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneSummaryEngine(),
	}
}

func MergePriceZoneSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceZoneSummarySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbePriceZoneSummary runs the default retry policy against a probe that succeeds late.
func ProbePriceZoneSummary() int {
	policy := retry.DefaultPolicy("price-zone-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
