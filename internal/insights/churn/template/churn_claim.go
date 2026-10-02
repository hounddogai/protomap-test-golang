package template

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnClaimStatus where a churn claim is in its life cycle.
type ChurnClaimStatus string

const (
	ChurnClaimStatusCreated   ChurnClaimStatus = "created"
	ChurnClaimStatusValidated ChurnClaimStatus = "validated"
	ChurnClaimStatusPublished ChurnClaimStatus = "published"
	ChurnClaimStatusRetired   ChurnClaimStatus = "retired"
)

// ChurnClaim is a churn claim as the churn team keeps it.
type ChurnClaim struct {
	Code         string
	Label        string
	Sequence     int
	DiscountRate float64
	Budget       float64
	Capacity     int
	Segment      string
	SKU          string
	Source       string
	Locale       string
	BasketSize   int
	Status       ChurnClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnClaim) IsTerminal() bool {
	switch c.Status {
	case ChurnClaimStatusRetired:
		return true
	}
	return false
}

func (c *ChurnClaim) CanMoveTo(next ChurnClaimStatus) bool {
	switch c.Status {
	case ChurnClaimStatusCreated:
		switch next {
		case ChurnClaimStatusValidated:
			return true
		}
		return false
	case ChurnClaimStatusValidated:
		return next == ChurnClaimStatusPublished || next == ChurnClaimStatusRetired
	case ChurnClaimStatusPublished:
		return next == ChurnClaimStatusRetired
	}
	return false
}

func (c *ChurnClaim) MoveTo(next ChurnClaimStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn claim %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnClaim) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *ChurnClaim) AdjustedValue() float64 {
	return math.Round(c.DiscountRate*float64(c.Sequence)*100) / 100
}

func (c *ChurnClaim) Copy() *ChurnClaim {
	return &ChurnClaim{
		Code:         c.Code,
		Label:        c.Label,
		Sequence:     c.Sequence,
		DiscountRate: c.DiscountRate,
		Budget:       c.Budget,
		Capacity:     c.Capacity,
		Segment:      c.Segment,
		SKU:          c.SKU,
		Source:       c.Source,
		Locale:       c.Locale,
		BasketSize:   c.BasketSize,
		Status:       c.Status,
	}
}

func (c *ChurnClaim) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewChurnClaim starts a churn claim in status created.
func NewChurnClaim(code string, label string) *ChurnClaim {
	return &ChurnClaim{
		Code:         code,
		Label:        label,
		Sequence:     0,
		DiscountRate: 0.0,
		Budget:       0.0,
		Capacity:     0,
		Segment:      "",
		SKU:          "",
		Source:       "",
		Locale:       "",
		BasketSize:   0,
		Status:       ChurnClaimStatusCreated,
	}
}

// ChurnClaimRule is a rule a churn claim must pass. Check returns its problems, or none.
type ChurnClaimRule interface {
	Check(item *ChurnClaim) []string
}

type ChurnClaimAllowedSourceRule struct {
	Allowed []string
}

var _ ChurnClaimRule = (*ChurnClaimAllowedSourceRule)(nil)

func (c *ChurnClaimAllowedSourceRule) Check(item *ChurnClaim) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Source)) {
		return []string{fmt.Sprintf("source %v is stale", item.Source)}
	}
	return []string{}
}

type ChurnClaimCodeLengthRule struct {
	MaxLength int
}

var _ ChurnClaimRule = (*ChurnClaimCodeLengthRule)(nil)

func (c *ChurnClaimCodeLengthRule) Check(item *ChurnClaim) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnClaimRequiredSegmentRule struct {
	Message string
}

var _ ChurnClaimRule = (*ChurnClaimRequiredSegmentRule)(nil)

func (c *ChurnClaimRequiredSegmentRule) Check(item *ChurnClaim) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// ChurnClaimValidator runs every rule of a churn claim.
type ChurnClaimValidator struct {
	Rules []ChurnClaimRule
}

func (c *ChurnClaimValidator) Validate(item *ChurnClaim) []string {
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

func (c *ChurnClaimValidator) RequireValid(item *ChurnClaim) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnClaimValidator) ValidateAll(items []*ChurnClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnClaimValidator() *ChurnClaimValidator {
	return &ChurnClaimValidator{
		Rules: []ChurnClaimRule{
			&ChurnClaimAllowedSourceRule{Allowed: []string{"default"}},
			&ChurnClaimCodeLengthRule{MaxLength: 80},
			&ChurnClaimRequiredSegmentRule{Message: "churn claim needs this field"},
		},
	}
}

// ChurnClaimStore keeps churn claims by code.
type ChurnClaimStore interface {
	Find(code string) (*ChurnClaim, bool)
	Save(item *ChurnClaim)
	Remove(code string) bool
	List() []*ChurnClaim
}

// MemoryChurnClaimStore keeps records in memory, in the order they were first saved.
type MemoryChurnClaimStore struct {
	Items map[string]*ChurnClaim
	Order []string
}

var _ ChurnClaimStore = (*MemoryChurnClaimStore)(nil)

func (m *MemoryChurnClaimStore) Find(code string) (*ChurnClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnClaimStore) Save(item *ChurnClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnClaimStore) Remove(code string) bool {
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

func (m *MemoryChurnClaimStore) List() []*ChurnClaim {
	out := []*ChurnClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnClaimStore() ChurnClaimStore {
	return &MemoryChurnClaimStore{Items: map[string]*ChurnClaim{}, Order: []string{}}
}

// CachedChurnClaimStore serves reads from a short-lived cache in front of another store.
type CachedChurnClaimStore struct {
	Inner  ChurnClaimStore
	Cache  *cache.TTLCache[*ChurnClaim]
	Hits   int
	Misses int
}

var _ ChurnClaimStore = (*CachedChurnClaimStore)(nil)

func (c *CachedChurnClaimStore) Find(code string) (*ChurnClaim, bool) {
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

func (c *CachedChurnClaimStore) Save(item *ChurnClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnClaimStore) List() []*ChurnClaim {
	return c.Inner.List()
}

func NewCachedChurnClaimStore(inner ChurnClaimStore, ttl int, clockValue clock.Clock) ChurnClaimStore {
	return &CachedChurnClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnClaim](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnClaimQuery selects churn claims. Empty fields match all.
type ChurnClaimQuery struct {
	Segment     string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (c *ChurnClaimQuery) Matches(item *ChurnClaim) bool {
	if c.Segment != "" && text.Normalize(item.Segment) != text.Normalize(c.Segment) {
		return false
	}
	if item.Sequence < c.MinSequence {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnClaimQuery) Apply(items []*ChurnClaim) []*ChurnClaim {
	matched := collections.Filter(items, func(candidate *ChurnClaim) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnClaims(store ChurnClaimStore, query *ChurnClaimQuery) []*ChurnClaim {
	return query.Apply(store.List())
}

// ChurnClaimModifier is one step of the churn claim calculation.
type ChurnClaimModifier interface {
	Describe() string
	Adjust(item *ChurnClaim, value float64) float64
}

type FlaggedChurnClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChurnClaimModifier = (*FlaggedChurnClaimAdjuster)(nil)

func (f *FlaggedChurnClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChurnClaimAdjuster) Adjust(item *ChurnClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumChurnClaimAdjuster struct {
	Minimum float64
}

var _ ChurnClaimModifier = (*MinimumChurnClaimAdjuster)(nil)

func (m *MinimumChurnClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnClaimAdjuster) Adjust(item *ChurnClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type ChurnClaimBudgetOffsetAdjuster struct {
	Weight float64
}

var _ ChurnClaimModifier = (*ChurnClaimBudgetOffsetAdjuster)(nil)

func (c *ChurnClaimBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", c.Weight)
}

func (c *ChurnClaimBudgetOffsetAdjuster) Adjust(item *ChurnClaim, value float64) float64 {
	return value + item.Budget*c.Weight
}

type SegmentChurnClaimAdjuster struct {
	Factors map[string]float64
}

var _ ChurnClaimModifier = (*SegmentChurnClaimAdjuster)(nil)

func (s *SegmentChurnClaimAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentChurnClaimAdjuster) Adjust(item *ChurnClaim, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredChurnClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnClaimModifier = (*TieredChurnClaimAdjuster)(nil)

func (tcca *TieredChurnClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcca.Bounds))
}

func (tcca *TieredChurnClaimAdjuster) Adjust(item *ChurnClaim, value float64) float64 {
	for index := range len(tcca.Bounds) {
		if value <= tcca.Bounds[index] && index < len(tcca.Rates) {
			return value * tcca.Rates[index]
		}
	}
	return value
}

type RoundingChurnClaimAdjuster struct {
	Step float64
}

var _ ChurnClaimModifier = (*RoundingChurnClaimAdjuster)(nil)

func (r *RoundingChurnClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnClaimAdjuster) Adjust(item *ChurnClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ChurnClaimEngine runs the churn claim steps in order and keeps a trace of each.
type ChurnClaimEngine struct {
	Steps   []ChurnClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnClaimEngine) Compute(item *ChurnClaim) float64 {
	current := item.AdjustedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnClaimEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnClaimEngine) EvaluateAll(items []*ChurnClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChurnClaimEngine(flagsValue *flags.Registry) *ChurnClaimEngine {
	return &ChurnClaimEngine{
		Steps: []ChurnClaimModifier{
			&FlaggedChurnClaimAdjuster{Flags: flagsValue, Flag: "churn-claim-weighted", Percent: -2.9},
			&MinimumChurnClaimAdjuster{Minimum: 22.1},
			&ChurnClaimBudgetOffsetAdjuster{Weight: 0.93},
			&SegmentChurnClaimAdjuster{Factors: map[string]float64{"west": 1.39}},
			&TieredChurnClaimAdjuster{
				Bounds: []float64{6902.0, 7295.0, 9627.0},
				Rates:  []float64{1.03, 1.12, 0.84},
			},
			&RoundingChurnClaimAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 98818.9,
	}
}

// ChurnClaimView how screens and exports show a churn claim.
type ChurnClaimView struct {
	CodeText     string
	Label        string
	SequenceText string
	DiscountRate string
	Budget       string
	CapacityText string
	Segment      string
	SKU          string
	Source       string
	LocaleText   string
	BasketSize   string
	StatusLabel  string
}

func ToChurnClaimView(item *ChurnClaim) *ChurnClaimView {
	return &ChurnClaimView{
		CodeText:     text.Truncate(item.Code, 80),
		Label:        text.Truncate(item.Label, 40),
		SequenceText: strconv.Itoa(item.Sequence),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		CapacityText: strconv.Itoa(item.Capacity),
		Segment:      item.Segment,
		SKU:          item.SKU,
		Source:       item.Source,
		LocaleText:   text.Truncate(item.Locale, 120),
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChurnClaimViews(items []*ChurnClaim) []*ChurnClaimView {
	views := []*ChurnClaimView{}
	for _, item := range items {
		views = append(views, ToChurnClaimView(item))
	}
	return views
}

func SumChurnClaimView(view *ChurnClaimView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedSequence) + parsedDiscountRate + parsedBudget, nil
}

// ChurnClaimService moves churn claims through their life cycle and keeps a journal of what it did.
type ChurnClaimService struct {
	Store     ChurnClaimStore
	Validator *ChurnClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnClaimEngine
}

func (c *ChurnClaimService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnClaimService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn claim %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnClaimStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *ChurnClaimService) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn claim %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnClaimStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *ChurnClaimService) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn claim %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnClaimService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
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

func NewChurnClaimService(store ChurnClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChurnClaimService {
	return &ChurnClaimService{
		Store:     store,
		Validator: DefaultChurnClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnClaimEngine(flagsValue),
	}
}

func ChurnClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyChurnClaim names the band a churn claim score falls in.
func ClassifyChurnClaim(score float64) string {
	if score < 42.2 {
		return "elevated"
	}
	if score < 47.2 {
		return "medium"
	}
	if score < 53.3 {
		return "critical"
	}
	if score < 58.2 {
		return "low"
	}
	return "watch"
}
