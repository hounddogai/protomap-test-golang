package claim

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PriceZoneProposalStatus where a price zone proposal is in its life cycle.
type PriceZoneProposalStatus string

const (
	PriceZoneProposalStatusPlanned    PriceZoneProposalStatus = "planned"
	PriceZoneProposalStatusScheduled  PriceZoneProposalStatus = "scheduled"
	PriceZoneProposalStatusInProgress PriceZoneProposalStatus = "in_progress"
	PriceZoneProposalStatusCompleted  PriceZoneProposalStatus = "completed"
	PriceZoneProposalStatusCancelled  PriceZoneProposalStatus = "cancelled"
)

// PriceZoneProposal is one price zone proposal, with what the planners need to act on it.
type PriceZoneProposal struct {
	Code      string
	Title     string
	PromoCode string
	Sequence  int
	Discount  float64
	Status    PriceZoneProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PriceZoneProposal) IsTerminal() bool {
	switch p.Status {
	case PriceZoneProposalStatusCancelled:
		return true
	}
	return false
}

func (p *PriceZoneProposal) CanMoveTo(next PriceZoneProposalStatus) bool {
	switch p.Status {
	case PriceZoneProposalStatusPlanned:
		return next == PriceZoneProposalStatusScheduled || next == PriceZoneProposalStatusInProgress
	case PriceZoneProposalStatusScheduled:
		return next == PriceZoneProposalStatusCompleted || next == PriceZoneProposalStatusCancelled
	case PriceZoneProposalStatusInProgress:
		switch next {
		case PriceZoneProposalStatusCancelled:
			return true
		}
		return false
	case PriceZoneProposalStatusCompleted:
		switch next {
		case PriceZoneProposalStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (p *PriceZoneProposal) MoveTo(next PriceZoneProposalStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("price zone proposal %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PriceZoneProposal) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PriceZoneProposal) ProjectedLoad() float64 {
	return math.Round(float64(p.Sequence)*p.Discount*100) / 100
}

func (p *PriceZoneProposal) Copy() *PriceZoneProposal {
	return &PriceZoneProposal{
		Code:      p.Code,
		Title:     p.Title,
		PromoCode: p.PromoCode,
		Sequence:  p.Sequence,
		Discount:  p.Discount,
		Status:    p.Status,
	}
}

func (p *PriceZoneProposal) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPriceZoneProposal starts a price zone proposal in status planned.
func NewPriceZoneProposal(code string, title string) *PriceZoneProposal {
	return &PriceZoneProposal{
		Code:      code,
		Title:     title,
		PromoCode: "",
		Sequence:  0,
		Discount:  0.0,
		Status:    PriceZoneProposalStatusPlanned,
	}
}

// PriceZoneProposalRule is a rule a price zone proposal must pass. Check returns its problems, or none.
type PriceZoneProposalRule interface {
	Check(item *PriceZoneProposal) []string
}

type PriceZoneProposalDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ PriceZoneProposalRule = (*PriceZoneProposalDiscountRangeRule)(nil)

func (p *PriceZoneProposalDiscountRangeRule) Check(item *PriceZoneProposal) []string {
	value := item.Discount
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, p.Max))
	}
	return problems
}

type PriceZoneProposalAllowedTitleRule struct {
	Allowed []string
}

var _ PriceZoneProposalRule = (*PriceZoneProposalAllowedTitleRule)(nil)

func (p *PriceZoneProposalAllowedTitleRule) Check(item *PriceZoneProposal) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is blocked", item.Title)}
	}
	return []string{}
}

type PriceZoneProposalPromoCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneProposalRule = (*PriceZoneProposalPromoCodeLengthRule)(nil)

func (p *PriceZoneProposalPromoCodeLengthRule) Check(item *PriceZoneProposal) []string {
	size := len(item.PromoCode)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PriceZoneProposalRequiredTitleRule struct {
	Message string
}

var _ PriceZoneProposalRule = (*PriceZoneProposalRequiredTitleRule)(nil)

func (p *PriceZoneProposalRequiredTitleRule) Check(item *PriceZoneProposal) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneProposalRequiredPromoCodeRule struct {
	Message string
}

var _ PriceZoneProposalRule = (*PriceZoneProposalRequiredPromoCodeRule)(nil)

func (p *PriceZoneProposalRequiredPromoCodeRule) Check(item *PriceZoneProposal) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PriceZoneProposalCodeLengthRule struct {
	MaxLength int
}

var _ PriceZoneProposalRule = (*PriceZoneProposalCodeLengthRule)(nil)

func (p *PriceZoneProposalCodeLengthRule) Check(item *PriceZoneProposal) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PriceZoneProposalValidator runs every rule of a price zone proposal.
type PriceZoneProposalValidator struct {
	Rules []PriceZoneProposalRule
}

func (p *PriceZoneProposalValidator) Validate(item *PriceZoneProposal) []string {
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

func (p *PriceZoneProposalValidator) RequireValid(item *PriceZoneProposal) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PriceZoneProposalValidator) ValidateAll(items []*PriceZoneProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPriceZoneProposalValidator() *PriceZoneProposalValidator {
	return &PriceZoneProposalValidator{
		Rules: []PriceZoneProposalRule{
			&PriceZoneProposalDiscountRangeRule{Min: 7.5, Max: 3087.2},
			&PriceZoneProposalAllowedTitleRule{Allowed: []string{"scheduled", "legacy"}},
			&PriceZoneProposalPromoCodeLengthRule{MaxLength: 64},
			&PriceZoneProposalRequiredTitleRule{Message: "price zone proposal needs this field"},
			&PriceZoneProposalRequiredPromoCodeRule{Message: "price zone proposal needs this field"},
			&PriceZoneProposalCodeLengthRule{MaxLength: 1000},
		},
	}
}

// PriceZoneProposalStore keeps price zone proposals by code.
type PriceZoneProposalStore interface {
	Find(code string) (*PriceZoneProposal, bool)
	Save(item *PriceZoneProposal)
	Remove(code string) bool
	List() []*PriceZoneProposal
}

// MemoryPriceZoneProposalStore keeps records in memory, in the order they were first saved.
type MemoryPriceZoneProposalStore struct {
	Items map[string]*PriceZoneProposal
	Order []string
}

var _ PriceZoneProposalStore = (*MemoryPriceZoneProposalStore)(nil)

func (m *MemoryPriceZoneProposalStore) Find(code string) (*PriceZoneProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPriceZoneProposalStore) Save(item *PriceZoneProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPriceZoneProposalStore) Remove(code string) bool {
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

func (m *MemoryPriceZoneProposalStore) List() []*PriceZoneProposal {
	out := []*PriceZoneProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPriceZoneProposalStore() PriceZoneProposalStore {
	return &MemoryPriceZoneProposalStore{Items: map[string]*PriceZoneProposal{}, Order: []string{}}
}

// CachedPriceZoneProposalStore serves reads from a short-lived cache in front of another store.
type CachedPriceZoneProposalStore struct {
	Inner  PriceZoneProposalStore
	Cache  *cache.TTLCache[*PriceZoneProposal]
	Hits   int
	Misses int
}

var _ PriceZoneProposalStore = (*CachedPriceZoneProposalStore)(nil)

func (c *CachedPriceZoneProposalStore) Find(code string) (*PriceZoneProposal, bool) {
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

func (c *CachedPriceZoneProposalStore) Save(item *PriceZoneProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPriceZoneProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPriceZoneProposalStore) List() []*PriceZoneProposal {
	return c.Inner.List()
}

func NewCachedPriceZoneProposalStore(inner PriceZoneProposalStore, ttl int, clockValue clock.Clock) PriceZoneProposalStore {
	return &CachedPriceZoneProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PriceZoneProposal](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PriceZoneProposalQuery selects price zone proposals. Empty fields match all.
type PriceZoneProposalQuery struct {
	Title       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (p *PriceZoneProposalQuery) Matches(item *PriceZoneProposal) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.Sequence < p.MinSequence {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PriceZoneProposalQuery) Apply(items []*PriceZoneProposal) []*PriceZoneProposal {
	matched := collections.Filter(items, func(candidate *PriceZoneProposal) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPriceZoneProposals(store PriceZoneProposalStore, query *PriceZoneProposalQuery) []*PriceZoneProposal {
	return query.Apply(store.List())
}

// PriceZoneProposalStep is one step of the price zone proposal calculation.
type PriceZoneProposalStep interface {
	Describe() string
	Adjust(item *PriceZoneProposal, value float64) float64
}

type PercentPriceZoneProposalAdjuster struct {
	Percent float64
}

var _ PriceZoneProposalStep = (*PercentPriceZoneProposalAdjuster)(nil)

func (p *PercentPriceZoneProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPriceZoneProposalAdjuster) Adjust(item *PriceZoneProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumPriceZoneProposalAdjuster struct {
	Minimum float64
}

var _ PriceZoneProposalStep = (*MinimumPriceZoneProposalAdjuster)(nil)

func (m *MinimumPriceZoneProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPriceZoneProposalAdjuster) Adjust(item *PriceZoneProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TitlePriceZoneProposalAdjuster struct {
	Factors map[string]float64
}

var _ PriceZoneProposalStep = (*TitlePriceZoneProposalAdjuster)(nil)

func (tpzpa *TitlePriceZoneProposalAdjuster) Describe() string {
	return "by title"
}

func (tpzpa *TitlePriceZoneProposalAdjuster) Adjust(item *PriceZoneProposal, value float64) float64 {
	factor, ok := tpzpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PriceZoneProposalDiscountOffsetAdjuster struct {
	Weight float64
}

var _ PriceZoneProposalStep = (*PriceZoneProposalDiscountOffsetAdjuster)(nil)

func (p *PriceZoneProposalDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", p.Weight)
}

func (p *PriceZoneProposalDiscountOffsetAdjuster) Adjust(item *PriceZoneProposal, value float64) float64 {
	return value + item.Discount*p.Weight
}

type RoundingPriceZoneProposalAdjuster struct {
	Step float64
}

var _ PriceZoneProposalStep = (*RoundingPriceZoneProposalAdjuster)(nil)

func (r *RoundingPriceZoneProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPriceZoneProposalAdjuster) Adjust(item *PriceZoneProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPriceZoneProposalAdjuster struct {
	Cap float64
}

var _ PriceZoneProposalStep = (*CapPriceZoneProposalAdjuster)(nil)

func (c *CapPriceZoneProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPriceZoneProposalAdjuster) Adjust(item *PriceZoneProposal, value float64) float64 {
	return min(value, c.Cap)
}

// PriceZoneProposalEngine runs the price zone proposal steps in order and keeps a trace of each.
type PriceZoneProposalEngine struct {
	Steps   []PriceZoneProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PriceZoneProposalEngine) Price(item *PriceZoneProposal) float64 {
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

func (p *PriceZoneProposalEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PriceZoneProposalEngine) EvaluateAll(items []*PriceZoneProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPriceZoneProposalEngine() *PriceZoneProposalEngine {
	return &PriceZoneProposalEngine{
		Steps: []PriceZoneProposalStep{
			&PercentPriceZoneProposalAdjuster{Percent: -7.6},
			&MinimumPriceZoneProposalAdjuster{Minimum: 12.3},
			&TitlePriceZoneProposalAdjuster{Factors: map[string]float64{"online": 0.79}},
			&PriceZoneProposalDiscountOffsetAdjuster{Weight: 1.05},
			&RoundingPriceZoneProposalAdjuster{Step: 5.0},
			&CapPriceZoneProposalAdjuster{Cap: 35248.0},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 81647.2,
	}
}

// PriceZoneProposalView how screens and exports show a price zone proposal.
type PriceZoneProposalView struct {
	CodeText      string
	Title         string
	PromoCodeText string
	Sequence      string
	DiscountText  string
	StatusLabel   string
}

func ToPriceZoneProposalView(item *PriceZoneProposal) *PriceZoneProposalView {
	return &PriceZoneProposalView{
		CodeText:      item.Code,
		Title:         text.Truncate(item.Title, 64),
		PromoCodeText: item.PromoCode,
		Sequence:      strconv.Itoa(item.Sequence),
		DiscountText:  strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPriceZoneProposalViews(items []*PriceZoneProposal) []*PriceZoneProposalView {
	views := []*PriceZoneProposalView{}
	for _, item := range items {
		views = append(views, ToPriceZoneProposalView(item))
	}
	return views
}

func SumPriceZoneProposalView(view *PriceZoneProposalView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedSequence) + parsedDiscount, nil
}

// PriceZoneProposalDesk moves price zone proposals through their life cycle and keeps a journal of what it
// did.
type PriceZoneProposalDesk struct {
	Store     PriceZoneProposalStore
	Validator *PriceZoneProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PriceZoneProposalEngine
}

func (p *PriceZoneProposalDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PriceZoneProposalDesk) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone proposal %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PriceZoneProposalStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (p *PriceZoneProposalDesk) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("price zone proposal %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PriceZoneProposalStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (p *PriceZoneProposalDesk) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("price zone proposal %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PriceZoneProposalDesk) ReviewStale(cutoff int) int {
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

func NewPriceZoneProposalDesk(store PriceZoneProposalStore, clockValue clock.Clock) *PriceZoneProposalDesk {
	return &PriceZoneProposalDesk{
		Store:     store,
		Validator: DefaultPriceZoneProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPriceZoneProposalEngine(),
	}
}

// PriceZoneProposalBudgetFit counts how many amounts fit in a budget of 80773.0, in order.
func PriceZoneProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80773.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePriceZoneProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PriceZoneProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PriceZoneProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}
