package exception

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotEstimateStatus where a pickup slot estimate is in its life cycle.
type PickupSlotEstimateStatus string

const (
	PickupSlotEstimateStatusProposed  PickupSlotEstimateStatus = "proposed"
	PickupSlotEstimateStatusApproved  PickupSlotEstimateStatus = "approved"
	PickupSlotEstimateStatusRejected  PickupSlotEstimateStatus = "rejected"
	PickupSlotEstimateStatusWithdrawn PickupSlotEstimateStatus = "withdrawn"
)

// PickupSlotEstimate is the record of a pickup slot estimate and its current status.
type PickupSlotEstimate struct {
	Code       string
	Title      string
	Source     string
	MarginRate float64
	Active     bool
	BasketSize int
	Pinned     bool
	StartsAt   int
	Rate       float64
	Reviewer   string
	Status     PickupSlotEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotEstimate) IsTerminal() bool {
	switch p.Status {
	case PickupSlotEstimateStatusWithdrawn:
		return true
	}
	return false
}

func (p *PickupSlotEstimate) CanMoveTo(next PickupSlotEstimateStatus) bool {
	switch p.Status {
	case PickupSlotEstimateStatusProposed:
		switch next {
		case PickupSlotEstimateStatusRejected, PickupSlotEstimateStatusWithdrawn:
			return true
		}
		return false
	case PickupSlotEstimateStatusApproved:
		return next == PickupSlotEstimateStatusRejected || next == PickupSlotEstimateStatusWithdrawn
	case PickupSlotEstimateStatusRejected:
		switch next {
		case PickupSlotEstimateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PickupSlotEstimate) MoveTo(next PickupSlotEstimateStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot estimate %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotEstimate) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Title)
}

func (p *PickupSlotEstimate) EffectiveValue() float64 {
	return math.Round((float64(p.BasketSize)+p.Rate)*100) / 100
}

func (p *PickupSlotEstimate) Copy() *PickupSlotEstimate {
	return &PickupSlotEstimate{
		Code:       p.Code,
		Title:      p.Title,
		Source:     p.Source,
		MarginRate: p.MarginRate,
		Active:     p.Active,
		BasketSize: p.BasketSize,
		Pinned:     p.Pinned,
		StartsAt:   p.StartsAt,
		Rate:       p.Rate,
		Reviewer:   p.Reviewer,
		Status:     p.Status,
	}
}

func (p *PickupSlotEstimate) GroupKey() string {
	return text.Normalize(p.Source)
}

// NewPickupSlotEstimate starts a pickup slot estimate in status proposed.
func NewPickupSlotEstimate(code string, title string) *PickupSlotEstimate {
	return &PickupSlotEstimate{
		Code:       code,
		Title:      title,
		Source:     "",
		MarginRate: 0.0,
		Active:     false,
		BasketSize: 0,
		Pinned:     false,
		StartsAt:   0,
		Rate:       0.0,
		Reviewer:   "",
		Status:     PickupSlotEstimateStatusProposed,
	}
}

// PickupSlotEstimateRule is a rule a pickup slot estimate must pass. Check returns its problems, or none.
type PickupSlotEstimateRule interface {
	Check(item *PickupSlotEstimate) []string
}

type PickupSlotEstimateCodePrefixRule struct {
	Prefix string
}

var _ PickupSlotEstimateRule = (*PickupSlotEstimateCodePrefixRule)(nil)

func (p *PickupSlotEstimateCodePrefixRule) Check(item *PickupSlotEstimate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PickupSlotEstimateMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotEstimateRule = (*PickupSlotEstimateMarginRateRangeRule)(nil)

func (p *PickupSlotEstimateMarginRateRangeRule) Check(item *PickupSlotEstimate) []string {
	value := item.MarginRate
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotEstimateBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotEstimateRule = (*PickupSlotEstimateBasketSizeRangeRule)(nil)

func (p *PickupSlotEstimateBasketSizeRangeRule) Check(item *PickupSlotEstimate) []string {
	value := item.BasketSize
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotEstimateRateRangeRule struct {
	Min float64
	Max float64
}

var _ PickupSlotEstimateRule = (*PickupSlotEstimateRateRangeRule)(nil)

func (p *PickupSlotEstimateRateRangeRule) Check(item *PickupSlotEstimate) []string {
	value := item.Rate
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("rate %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("rate %v is above %v", value, p.Max))
	}
	return problems
}

type PickupSlotEstimateRequiredSourceRule struct {
	Message string
}

var _ PickupSlotEstimateRule = (*PickupSlotEstimateRequiredSourceRule)(nil)

func (p *PickupSlotEstimateRequiredSourceRule) Check(item *PickupSlotEstimate) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotEstimateRequiredCodeRule struct {
	Message string
}

var _ PickupSlotEstimateRule = (*PickupSlotEstimateRequiredCodeRule)(nil)

func (p *PickupSlotEstimateRequiredCodeRule) Check(item *PickupSlotEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PickupSlotEstimateValidator runs every rule of a pickup slot estimate.
type PickupSlotEstimateValidator struct {
	Rules []PickupSlotEstimateRule
}

func (p *PickupSlotEstimateValidator) Validate(item *PickupSlotEstimate) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotEstimateValidator) RequireValid(item *PickupSlotEstimate) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotEstimateValidator) ValidateAll(items []*PickupSlotEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotEstimateValidator() *PickupSlotEstimateValidator {
	return &PickupSlotEstimateValidator{
		Rules: []PickupSlotEstimateRule{
			&PickupSlotEstimateCodePrefixRule{Prefix: "REF"},
			&PickupSlotEstimateMarginRateRangeRule{Min: 2.0, Max: 2912.9},
			&PickupSlotEstimateBasketSizeRangeRule{Min: 32, Max: 86400},
			&PickupSlotEstimateRateRangeRule{Min: 4.5, Max: 820.6},
			&PickupSlotEstimateRequiredSourceRule{Message: "pickup slot estimate needs a value"},
			&PickupSlotEstimateRequiredCodeRule{Message: "pickup slot estimate needs an entry"},
		},
	}
}

// PickupSlotEstimateStore keeps pickup slot estimates by code.
type PickupSlotEstimateStore interface {
	Find(code string) (*PickupSlotEstimate, bool)
	Save(item *PickupSlotEstimate)
	Remove(code string) bool
	List() []*PickupSlotEstimate
}

// MemoryPickupSlotEstimateStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotEstimateStore struct {
	Items map[string]*PickupSlotEstimate
	Order []string
}

var _ PickupSlotEstimateStore = (*MemoryPickupSlotEstimateStore)(nil)

func (m *MemoryPickupSlotEstimateStore) Find(code string) (*PickupSlotEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotEstimateStore) Save(item *PickupSlotEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotEstimateStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotEstimateStore) List() []*PickupSlotEstimate {
	out := []*PickupSlotEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotEstimateStore() PickupSlotEstimateStore {
	return &MemoryPickupSlotEstimateStore{Items: map[string]*PickupSlotEstimate{}, Order: []string{}}
}

// CachedPickupSlotEstimateStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotEstimateStore struct {
	Inner  PickupSlotEstimateStore
	Cache  *cache.TTLCache[*PickupSlotEstimate]
	Hits   int
	Misses int
}

var _ PickupSlotEstimateStore = (*CachedPickupSlotEstimateStore)(nil)

func (c *CachedPickupSlotEstimateStore) Find(code string) (*PickupSlotEstimate, bool) {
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

func (c *CachedPickupSlotEstimateStore) Save(item *PickupSlotEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotEstimateStore) List() []*PickupSlotEstimate {
	return c.Inner.List()
}

func NewCachedPickupSlotEstimateStore(inner PickupSlotEstimateStore, ttl int, clockValue clock.Clock) PickupSlotEstimateStore {
	return &CachedPickupSlotEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotEstimateQuery selects pickup slot estimates. Empty fields match all.
type PickupSlotEstimateQuery struct {
	Source        string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (p *PickupSlotEstimateQuery) Matches(item *PickupSlotEstimate) bool {
	if p.Source != "" && text.Normalize(item.Source) != text.Normalize(p.Source) {
		return false
	}
	if item.MarginRate < p.MinMarginRate {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotEstimateQuery) Apply(items []*PickupSlotEstimate) []*PickupSlotEstimate {
	matched := collections.Filter(items, func(candidate *PickupSlotEstimate) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotEstimates(store PickupSlotEstimateStore, query *PickupSlotEstimateQuery) []*PickupSlotEstimate {
	return query.Apply(store.List())
}

// PickupSlotEstimateStep is one step of the pickup slot estimate calculation.
type PickupSlotEstimateStep interface {
	Describe() string
	Adjust(item *PickupSlotEstimate, value float64) float64
}

type FlaggedPickupSlotEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotEstimateStep = (*FlaggedPickupSlotEstimateAdjuster)(nil)

func (f *FlaggedPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotEstimateAdjuster) Adjust(item *PickupSlotEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SourcePickupSlotEstimateAdjuster struct {
	Factors map[string]float64
}

var _ PickupSlotEstimateStep = (*SourcePickupSlotEstimateAdjuster)(nil)

func (s *SourcePickupSlotEstimateAdjuster) Describe() string {
	return "by source"
}

func (s *SourcePickupSlotEstimateAdjuster) Adjust(item *PickupSlotEstimate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PickupSlotEstimateBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotEstimateStep = (*PickupSlotEstimateBasketSizeOffsetAdjuster)(nil)

func (p *PickupSlotEstimateBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", p.Weight)
}

func (p *PickupSlotEstimateBasketSizeOffsetAdjuster) Adjust(item *PickupSlotEstimate, value float64) float64 {
	return value + float64(item.BasketSize)*p.Weight
}

type TieredPickupSlotEstimateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotEstimateStep = (*TieredPickupSlotEstimateAdjuster)(nil)

func (tpsea *TieredPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsea.Bounds))
}

func (tpsea *TieredPickupSlotEstimateAdjuster) Adjust(item *PickupSlotEstimate, value float64) float64 {
	for index := range len(tpsea.Bounds) {
		if value <= tpsea.Bounds[index] && index < len(tpsea.Rates) {
			return value * tpsea.Rates[index]
		}
	}
	return value
}

type RoundingPickupSlotEstimateAdjuster struct {
	Step float64
}

var _ PickupSlotEstimateStep = (*RoundingPickupSlotEstimateAdjuster)(nil)

func (r *RoundingPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPickupSlotEstimateAdjuster) Adjust(item *PickupSlotEstimate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentPickupSlotEstimateAdjuster struct {
	Percent float64
}

var _ PickupSlotEstimateStep = (*PercentPickupSlotEstimateAdjuster)(nil)

func (p *PercentPickupSlotEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotEstimateAdjuster) Adjust(item *PickupSlotEstimate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PickupSlotEstimateEngine runs the pickup slot estimate steps in order and keeps a trace of each.
type PickupSlotEstimateEngine struct {
	Steps   []PickupSlotEstimateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotEstimateEngine) Price(item *PickupSlotEstimate) float64 {
	current := item.EffectiveValue()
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

func (p *PickupSlotEstimateEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotEstimateEngine) EvaluateAll(items []*PickupSlotEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPickupSlotEstimateEngine(flagsValue *flags.Registry) *PickupSlotEstimateEngine {
	return &PickupSlotEstimateEngine{
		Steps: []PickupSlotEstimateStep{
			&FlaggedPickupSlotEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "pickup-slot-estimate-manual",
				Percent: -6.0,
			},
			&SourcePickupSlotEstimateAdjuster{
				Factors: map[string]float64{"online": 0.94, "north": 0.71, "east": 1.03},
			},
			&PickupSlotEstimateBasketSizeOffsetAdjuster{Weight: 0.2},
			&TieredPickupSlotEstimateAdjuster{
				Bounds: []float64{5425.0, 5561.0, 6990.0, 9514.0},
				Rates:  []float64{1.03, 0.85, 0.86, 1.02},
			},
			&RoundingPickupSlotEstimateAdjuster{Step: 0.5},
			&PercentPickupSlotEstimateAdjuster{Percent: 9.4},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 23355.2,
	}
}

// PickupSlotEstimateView how screens and exports show a pickup slot estimate.
type PickupSlotEstimateView struct {
	Code         string
	TitleText    string
	SourceText   string
	MarginRate   string
	Active       string
	BasketSize   string
	Pinned       string
	StartsAtText string
	Rate         string
	Reviewer     string
	StatusLabel  string
}

func ToPickupSlotEstimateView(item *PickupSlotEstimate) *PickupSlotEstimateView {
	return &PickupSlotEstimateView{
		Code:         text.Truncate(item.Code, 120),
		TitleText:    item.Title,
		SourceText:   item.Source,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StartsAtText: strconv.Itoa(item.StartsAt),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Reviewer:     text.Truncate(item.Reviewer, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotEstimateViews(items []*PickupSlotEstimate) []*PickupSlotEstimateView {
	views := []*PickupSlotEstimateView{}
	for _, item := range items {
		views = append(views, ToPickupSlotEstimateView(item))
	}
	return views
}

func SumPickupSlotEstimateView(view *PickupSlotEstimateView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedMarginRate + float64(parsedBasketSize) + float64(parsedStartsAt), nil
}

// PickupSlotEstimateService moves pickup slot estimates through their life cycle and keeps a journal of what
// it did.
type PickupSlotEstimateService struct {
	Store     PickupSlotEstimateStore
	Validator *PickupSlotEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotEstimateEngine
}

func (p *PickupSlotEstimateService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotEstimateService) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot estimate %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotEstimateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PickupSlotEstimateService) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot estimate %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotEstimateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PickupSlotEstimateService) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot estimate %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotEstimateService) Scan(cutoff int) int {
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

func NewPickupSlotEstimateService(store PickupSlotEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *PickupSlotEstimateService {
	return &PickupSlotEstimateService{
		Store:     store,
		Validator: DefaultPickupSlotEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotEstimateEngine(flagsValue),
	}
}

// ClassifyPickupSlotEstimate names the band a pickup slot estimate score falls in.
func ClassifyPickupSlotEstimate(score float64) string {
	if score < 4.9 {
		return "watch"
	}
	if score < 41.3 {
		return "critical"
	}
	if score < 49.4 {
		return "low"
	}
	if score < 80.3 {
		return "elevated"
	}
	return "minimal"
}

// NormalizePickupSlotEstimateCode puts a pickup slot estimate code in its canonical PSE- form.
func NormalizePickupSlotEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PSE-") {
		return clean
	}
	return fmt.Sprintf("PSE-%v", strings.ReplaceAll(clean, " ", "-"))
}
