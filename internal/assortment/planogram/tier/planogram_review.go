package tier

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramReviewStatus where a planogram review is in its life cycle.
type PlanogramReviewStatus string

const (
	PlanogramReviewStatusRequested PlanogramReviewStatus = "requested"
	PlanogramReviewStatusGranted   PlanogramReviewStatus = "granted"
	PlanogramReviewStatusRevoked   PlanogramReviewStatus = "revoked"
	PlanogramReviewStatusExpired   PlanogramReviewStatus = "expired"
)

// PlanogramReview is a planogram review as the planogram team keeps it.
type PlanogramReview struct {
	Code         string
	Title        string
	Amount       float64
	UnitPrice    float64
	CreatedAt    int
	BasketSize   int
	Timezone     string
	Cost         float64
	LeadTimeDays int
	FloorValue   float64
	UpdatedAt    int
	Status       PlanogramReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramReview) IsTerminal() bool {
	switch p.Status {
	case PlanogramReviewStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramReview) CanMoveTo(next PlanogramReviewStatus) bool {
	switch p.Status {
	case PlanogramReviewStatusRequested:
		return next == PlanogramReviewStatusRevoked
	case PlanogramReviewStatusGranted:
		switch next {
		case PlanogramReviewStatusRevoked, PlanogramReviewStatusExpired:
			return true
		}
		return false
	case PlanogramReviewStatusRevoked:
		return next == PlanogramReviewStatusExpired
	}
	return false
}

func (p *PlanogramReview) MoveTo(next PlanogramReviewStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram review %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.CreatedAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramReview) Label() string {
	return fmt.Sprintf("%v %v", "planogram review", p.Code)
}

func (p *PlanogramReview) ProjectedTotal() float64 {
	return math.Round(float64(p.CreatedAt)*float64(p.LeadTimeDays)*100) / 100
}

func (p *PlanogramReview) Copy() *PlanogramReview {
	return &PlanogramReview{
		Code:         p.Code,
		Title:        p.Title,
		Amount:       p.Amount,
		UnitPrice:    p.UnitPrice,
		CreatedAt:    p.CreatedAt,
		BasketSize:   p.BasketSize,
		Timezone:     p.Timezone,
		Cost:         p.Cost,
		LeadTimeDays: p.LeadTimeDays,
		FloorValue:   p.FloorValue,
		UpdatedAt:    p.UpdatedAt,
		Status:       p.Status,
	}
}

func (p *PlanogramReview) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPlanogramReview starts a planogram review in status requested.
func NewPlanogramReview(code string, title string) *PlanogramReview {
	return &PlanogramReview{
		Code:         code,
		Title:        title,
		Amount:       0.0,
		UnitPrice:    0.0,
		CreatedAt:    0,
		BasketSize:   0,
		Timezone:     "",
		Cost:         0.0,
		LeadTimeDays: 0,
		FloorValue:   0.0,
		UpdatedAt:    0,
		Status:       PlanogramReviewStatusRequested,
	}
}

// PlanogramReviewRule is a rule a planogram review must pass. Check returns its problems, or none.
type PlanogramReviewRule interface {
	Check(item *PlanogramReview) []string
}

type PlanogramReviewRequiredTitleRule struct {
	Message string
}

var _ PlanogramReviewRule = (*PlanogramReviewRequiredTitleRule)(nil)

func (p *PlanogramReviewRequiredTitleRule) Check(item *PlanogramReview) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramReviewBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ PlanogramReviewRule = (*PlanogramReviewBasketSizeRangeRule)(nil)

func (p *PlanogramReviewBasketSizeRangeRule) Check(item *PlanogramReview) []string {
	value := item.BasketSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("basket size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramReviewTimezoneLengthRule struct {
	MaxLength int
}

var _ PlanogramReviewRule = (*PlanogramReviewTimezoneLengthRule)(nil)

func (p *PlanogramReviewTimezoneLengthRule) Check(item *PlanogramReview) []string {
	size := len(item.Timezone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramReviewUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramReviewRule = (*PlanogramReviewUnitPriceRangeRule)(nil)

func (p *PlanogramReviewUnitPriceRangeRule) Check(item *PlanogramReview) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, p.Max))
	}
	return problems
}

// PlanogramReviewValidator runs every rule of a planogram review.
type PlanogramReviewValidator struct {
	Rules []PlanogramReviewRule
}

func (p *PlanogramReviewValidator) Validate(item *PlanogramReview) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PlanogramReviewValidator) RequireValid(item *PlanogramReview) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramReviewValidator) ValidateAll(items []*PlanogramReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramReviewValidator() *PlanogramReviewValidator {
	return &PlanogramReviewValidator{
		Rules: []PlanogramReviewRule{
			&PlanogramReviewRequiredTitleRule{Message: "planogram review needs this field"},
			&PlanogramReviewBasketSizeRangeRule{Min: 120, Max: 120},
			&PlanogramReviewTimezoneLengthRule{MaxLength: 16},
			&PlanogramReviewUnitPriceRangeRule{Min: 6.1, Max: 4063.7},
		},
	}
}

// PlanogramReviewStore keeps planogram reviews by code.
type PlanogramReviewStore interface {
	Find(code string) (*PlanogramReview, bool)
	Save(item *PlanogramReview)
	Remove(code string) bool
	List() []*PlanogramReview
}

// MemoryPlanogramReviewStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramReviewStore struct {
	Items map[string]*PlanogramReview
	Order []string
}

var _ PlanogramReviewStore = (*MemoryPlanogramReviewStore)(nil)

func (m *MemoryPlanogramReviewStore) Find(code string) (*PlanogramReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramReviewStore) Save(item *PlanogramReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramReviewStore) Remove(code string) bool {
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

func (m *MemoryPlanogramReviewStore) List() []*PlanogramReview {
	out := []*PlanogramReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramReviewStore() PlanogramReviewStore {
	return &MemoryPlanogramReviewStore{Items: map[string]*PlanogramReview{}, Order: []string{}}
}

// CachedPlanogramReviewStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramReviewStore struct {
	Inner  PlanogramReviewStore
	Cache  *cache.TTLCache[*PlanogramReview]
	Hits   int
	Misses int
}

var _ PlanogramReviewStore = (*CachedPlanogramReviewStore)(nil)

func (c *CachedPlanogramReviewStore) Find(code string) (*PlanogramReview, bool) {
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

func (c *CachedPlanogramReviewStore) Save(item *PlanogramReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramReviewStore) List() []*PlanogramReview {
	return c.Inner.List()
}

func NewCachedPlanogramReviewStore(inner PlanogramReviewStore, ttl int, clockValue clock.Clock) PlanogramReviewStore {
	return &CachedPlanogramReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramReview](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramReviewQuery selects planogram reviews. Empty fields match all.
type PlanogramReviewQuery struct {
	Title        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (p *PlanogramReviewQuery) Matches(item *PlanogramReview) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.UpdatedAt < p.MinUpdatedAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramReviewQuery) Apply(items []*PlanogramReview) []*PlanogramReview {
	matched := collections.Filter(items, func(candidate *PlanogramReview) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramReviews(store PlanogramReviewStore, query *PlanogramReviewQuery) []*PlanogramReview {
	return query.Apply(store.List())
}

// PlanogramReviewAdjuster is one step of the planogram review calculation.
type PlanogramReviewAdjuster interface {
	Describe() string
	Adjust(item *PlanogramReview, value float64) float64
}

type TitlePlanogramReviewAdjuster struct {
	Factors map[string]float64
}

var _ PlanogramReviewAdjuster = (*TitlePlanogramReviewAdjuster)(nil)

func (tpra *TitlePlanogramReviewAdjuster) Describe() string {
	return "by title"
}

func (tpra *TitlePlanogramReviewAdjuster) Adjust(item *PlanogramReview, value float64) float64 {
	factor, ok := tpra.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPlanogramReviewAdjuster struct {
	Minimum float64
}

var _ PlanogramReviewAdjuster = (*MinimumPlanogramReviewAdjuster)(nil)

func (m *MinimumPlanogramReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPlanogramReviewAdjuster) Adjust(item *PlanogramReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPlanogramReviewAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramReviewAdjuster = (*FlaggedPlanogramReviewAdjuster)(nil)

func (f *FlaggedPlanogramReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramReviewAdjuster) Adjust(item *PlanogramReview, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingPlanogramReviewAdjuster struct {
	Step float64
}

var _ PlanogramReviewAdjuster = (*RoundingPlanogramReviewAdjuster)(nil)

func (r *RoundingPlanogramReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramReviewAdjuster) Adjust(item *PlanogramReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredPlanogramReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PlanogramReviewAdjuster = (*TieredPlanogramReviewAdjuster)(nil)

func (tpra *TieredPlanogramReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpra.Bounds))
}

func (tpra *TieredPlanogramReviewAdjuster) Adjust(item *PlanogramReview, value float64) float64 {
	for index := range len(tpra.Bounds) {
		if value <= tpra.Bounds[index] && index < len(tpra.Rates) {
			return value * tpra.Rates[index]
		}
	}
	return value
}

type PercentPlanogramReviewAdjuster struct {
	Percent float64
}

var _ PlanogramReviewAdjuster = (*PercentPlanogramReviewAdjuster)(nil)

func (p *PercentPlanogramReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPlanogramReviewAdjuster) Adjust(item *PlanogramReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PlanogramReviewEngine runs the planogram review steps in order and keeps a trace of each.
type PlanogramReviewEngine struct {
	Steps   []PlanogramReviewAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramReviewEngine) Price(item *PlanogramReview) float64 {
	current := item.ProjectedTotal()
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

func (p *PlanogramReviewEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramReviewEngine) EvaluateAll(items []*PlanogramReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPlanogramReviewEngine(flagsValue *flags.Registry) *PlanogramReviewEngine {
	return &PlanogramReviewEngine{
		Steps: []PlanogramReviewAdjuster{
			&TitlePlanogramReviewAdjuster{Factors: map[string]float64{"west": 0.7}},
			&MinimumPlanogramReviewAdjuster{Minimum: 42.7},
			&FlaggedPlanogramReviewAdjuster{Flags: flagsValue, Flag: "planogram-review-seasonal", Percent: -6.4},
			&RoundingPlanogramReviewAdjuster{Step: 1.0},
			&TieredPlanogramReviewAdjuster{Bounds: []float64{2998.0, 6442.0}, Rates: []float64{1.17, 1.07}},
			&PercentPlanogramReviewAdjuster{Percent: 2.7},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 98648.9,
	}
}

// PlanogramReviewView how screens and exports show a planogram review.
type PlanogramReviewView struct {
	Code          string
	Title         string
	Amount        string
	UnitPriceText string
	CreatedAt     string
	BasketSize    string
	TimezoneText  string
	CostText      string
	LeadTimeDays  string
	FloorValue    string
	UpdatedAt     string
	StatusLabel   string
}

func ToPlanogramReviewView(item *PlanogramReview) *PlanogramReviewView {
	return &PlanogramReviewView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 80),
		Amount:        strconv.FormatFloat(item.Amount, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		BasketSize:    strconv.Itoa(item.BasketSize),
		TimezoneText:  item.Timezone,
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramReviewViews(items []*PlanogramReview) []*PlanogramReviewView {
	views := []*PlanogramReviewView{}
	for _, item := range items {
		views = append(views, ToPlanogramReviewView(item))
	}
	return views
}

func SumPlanogramReviewView(view *PlanogramReviewView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedAmount + parsedUnitPrice + float64(parsedCreatedAt), nil
}

// PlanogramReviewCoordinator moves planogram reviews through their life cycle and keeps a journal of what it
// did.
type PlanogramReviewCoordinator struct {
	Store     PlanogramReviewStore
	Validator *PlanogramReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PlanogramReviewEngine
}

func (p *PlanogramReviewCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramReviewCoordinator) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram review %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramReviewStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PlanogramReviewCoordinator) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram review %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramReviewStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PlanogramReviewCoordinator) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("planogram review %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PlanogramReviewCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewPlanogramReviewCoordinator(store PlanogramReviewStore, clockValue clock.Clock, flagsValue *flags.Registry) *PlanogramReviewCoordinator {
	return &PlanogramReviewCoordinator{
		Store:     store,
		Validator: DefaultPlanogramReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPlanogramReviewEngine(flagsValue),
	}
}

func PlanogramReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// NormalizePlanogramReviewCode puts a planogram review code in its canonical PR- form.
func NormalizePlanogramReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PR-") {
		return clean
	}
	return fmt.Sprintf("PR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// PlanogramReviewBudgetFit counts how many amounts fit in a budget of 1222.0, in order.
func PlanogramReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1222.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbePlanogramReview runs the default retry policy against a probe that succeeds late.
func ProbePlanogramReview() int {
	policy := retry.DefaultPolicy("planogram-review")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
