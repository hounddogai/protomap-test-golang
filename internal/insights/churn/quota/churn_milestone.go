package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnMilestoneStatus where a churn milestone is in its life cycle.
type ChurnMilestoneStatus string

const (
	ChurnMilestoneStatusOpen     ChurnMilestoneStatus = "open"
	ChurnMilestoneStatusInReview ChurnMilestoneStatus = "in_review"
	ChurnMilestoneStatusResolved ChurnMilestoneStatus = "resolved"
	ChurnMilestoneStatusReopened ChurnMilestoneStatus = "reopened"
	ChurnMilestoneStatusArchived ChurnMilestoneStatus = "archived"
)

// ChurnMilestone is a churn milestone. Its code is unique within a tenant.
type ChurnMilestone struct {
	Code        string
	Title       string
	Description string
	PackSize    int
	MarginRate  float64
	BasketSize  int
	Approved    bool
	TaxCode     string
	Cost        float64
	Amount      float64
	Status      ChurnMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnMilestone) IsTerminal() bool {
	switch c.Status {
	case ChurnMilestoneStatusArchived:
		return true
	}
	return false
}

func (c *ChurnMilestone) CanMoveTo(next ChurnMilestoneStatus) bool {
	switch c.Status {
	case ChurnMilestoneStatusOpen:
		return next == ChurnMilestoneStatusResolved || next == ChurnMilestoneStatusArchived
	case ChurnMilestoneStatusInReview:
		return next == ChurnMilestoneStatusArchived
	case ChurnMilestoneStatusResolved:
		return next == ChurnMilestoneStatusReopened || next == ChurnMilestoneStatusArchived
	case ChurnMilestoneStatusReopened:
		switch next {
		case ChurnMilestoneStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnMilestone) MoveTo(next ChurnMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChurnMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *ChurnMilestone) ProjectedTotal() float64 {
	return math.Round((c.Cost-float64(c.PackSize))*100) / 100
}

func (c *ChurnMilestone) Copy() *ChurnMilestone {
	return &ChurnMilestone{
		Code:        c.Code,
		Title:       c.Title,
		Description: c.Description,
		PackSize:    c.PackSize,
		MarginRate:  c.MarginRate,
		BasketSize:  c.BasketSize,
		Approved:    c.Approved,
		TaxCode:     c.TaxCode,
		Cost:        c.Cost,
		Amount:      c.Amount,
		Status:      c.Status,
	}
}

func (c *ChurnMilestone) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewChurnMilestone starts a churn milestone in status open.
func NewChurnMilestone(code string, title string) *ChurnMilestone {
	return &ChurnMilestone{
		Code:        code,
		Title:       title,
		Description: "",
		PackSize:    0,
		MarginRate:  0.0,
		BasketSize:  0,
		Approved:    false,
		TaxCode:     "",
		Cost:        0.0,
		Amount:      0.0,
		Status:      ChurnMilestoneStatusOpen,
	}
}

// ChurnMilestoneRule is a rule a churn milestone must pass. Check returns its problems, or none.
type ChurnMilestoneRule interface {
	Check(item *ChurnMilestone) []string
}

type ChurnMilestoneTitleLengthRule struct {
	MaxLength int
}

var _ ChurnMilestoneRule = (*ChurnMilestoneTitleLengthRule)(nil)

func (c *ChurnMilestoneTitleLengthRule) Check(item *ChurnMilestone) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnMilestoneDescriptionLengthRule struct {
	MaxLength int
}

var _ ChurnMilestoneRule = (*ChurnMilestoneDescriptionLengthRule)(nil)

func (c *ChurnMilestoneDescriptionLengthRule) Check(item *ChurnMilestone) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChurnMilestoneRequiredCodeRule struct {
	Message string
}

var _ ChurnMilestoneRule = (*ChurnMilestoneRequiredCodeRule)(nil)

func (c *ChurnMilestoneRequiredCodeRule) Check(item *ChurnMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChurnMilestoneTaxCodeLengthRule struct {
	MaxLength int
}

var _ ChurnMilestoneRule = (*ChurnMilestoneTaxCodeLengthRule)(nil)

func (c *ChurnMilestoneTaxCodeLengthRule) Check(item *ChurnMilestone) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ChurnMilestoneValidator runs every rule of a churn milestone.
type ChurnMilestoneValidator struct {
	Rules []ChurnMilestoneRule
}

func (c *ChurnMilestoneValidator) Validate(item *ChurnMilestone) []string {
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

func (c *ChurnMilestoneValidator) RequireValid(item *ChurnMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChurnMilestoneValidator) ValidateAll(items []*ChurnMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChurnMilestoneValidator() *ChurnMilestoneValidator {
	return &ChurnMilestoneValidator{
		Rules: []ChurnMilestoneRule{
			&ChurnMilestoneTitleLengthRule{MaxLength: 80},
			&ChurnMilestoneDescriptionLengthRule{MaxLength: 120},
			&ChurnMilestoneRequiredCodeRule{Message: "churn milestone needs a value"},
			&ChurnMilestoneTaxCodeLengthRule{MaxLength: 1000},
		},
	}
}

// ChurnMilestoneStore keeps churn milestones by code.
type ChurnMilestoneStore interface {
	Find(code string) (*ChurnMilestone, bool)
	Save(item *ChurnMilestone)
	Remove(code string) bool
	List() []*ChurnMilestone
}

// MemoryChurnMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryChurnMilestoneStore struct {
	Items map[string]*ChurnMilestone
	Order []string
}

var _ ChurnMilestoneStore = (*MemoryChurnMilestoneStore)(nil)

func (m *MemoryChurnMilestoneStore) Find(code string) (*ChurnMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnMilestoneStore) Save(item *ChurnMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnMilestoneStore) Remove(code string) bool {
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

func (m *MemoryChurnMilestoneStore) List() []*ChurnMilestone {
	out := []*ChurnMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnMilestoneStore() ChurnMilestoneStore {
	return &MemoryChurnMilestoneStore{Items: map[string]*ChurnMilestone{}, Order: []string{}}
}

// CachedChurnMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedChurnMilestoneStore struct {
	Inner  ChurnMilestoneStore
	Cache  *cache.TTLCache[*ChurnMilestone]
	Hits   int
	Misses int
}

var _ ChurnMilestoneStore = (*CachedChurnMilestoneStore)(nil)

func (c *CachedChurnMilestoneStore) Find(code string) (*ChurnMilestone, bool) {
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

func (c *CachedChurnMilestoneStore) Save(item *ChurnMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnMilestoneStore) List() []*ChurnMilestone {
	return c.Inner.List()
}

func NewCachedChurnMilestoneStore(inner ChurnMilestoneStore, ttl int, clockValue clock.Clock) ChurnMilestoneStore {
	return &CachedChurnMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnMilestone](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnMilestoneQuery selects churn milestones. Empty fields match all.
type ChurnMilestoneQuery struct {
	Title         string
	MinBasketSize int
	Statuses      []string
	Limit         int
}

func (c *ChurnMilestoneQuery) Matches(item *ChurnMilestone) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.BasketSize < c.MinBasketSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnMilestoneQuery) Apply(items []*ChurnMilestone) []*ChurnMilestone {
	matched := collections.Filter(items, func(candidate *ChurnMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnMilestones(store ChurnMilestoneStore, query *ChurnMilestoneQuery) []*ChurnMilestone {
	return query.Apply(store.List())
}

// ChurnMilestoneStep is one step of the churn milestone calculation.
type ChurnMilestoneStep interface {
	Describe() string
	Adjust(item *ChurnMilestone, value float64) float64
}

type MinimumChurnMilestoneAdjuster struct {
	Minimum float64
}

var _ ChurnMilestoneStep = (*MinimumChurnMilestoneAdjuster)(nil)

func (m *MinimumChurnMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChurnMilestoneAdjuster) Adjust(item *ChurnMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapChurnMilestoneAdjuster struct {
	Cap float64
}

var _ ChurnMilestoneStep = (*CapChurnMilestoneAdjuster)(nil)

func (c *CapChurnMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChurnMilestoneAdjuster) Adjust(item *ChurnMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingChurnMilestoneAdjuster struct {
	Step float64
}

var _ ChurnMilestoneStep = (*RoundingChurnMilestoneAdjuster)(nil)

func (r *RoundingChurnMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChurnMilestoneAdjuster) Adjust(item *ChurnMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredChurnMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChurnMilestoneStep = (*TieredChurnMilestoneAdjuster)(nil)

func (tcma *TieredChurnMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcma.Bounds))
}

func (tcma *TieredChurnMilestoneAdjuster) Adjust(item *ChurnMilestone, value float64) float64 {
	for index := range len(tcma.Bounds) {
		if value <= tcma.Bounds[index] && index < len(tcma.Rates) {
			return value * tcma.Rates[index]
		}
	}
	return value
}

// ChurnMilestoneEngine runs the churn milestone steps in order and keeps a trace of each.
type ChurnMilestoneEngine struct {
	Steps   []ChurnMilestoneStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChurnMilestoneEngine) Price(item *ChurnMilestone) float64 {
	current := item.ProjectedTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChurnMilestoneEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChurnMilestoneEngine) EvaluateAll(items []*ChurnMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultChurnMilestoneEngine() *ChurnMilestoneEngine {
	return &ChurnMilestoneEngine{
		Steps: []ChurnMilestoneStep{
			&MinimumChurnMilestoneAdjuster{Minimum: 41.2},
			&CapChurnMilestoneAdjuster{Cap: 29027.0},
			&RoundingChurnMilestoneAdjuster{Step: 1.0},
			&TieredChurnMilestoneAdjuster{
				Bounds: []float64{3280.0, 5366.0, 9978.0},
				Rates:  []float64{1.17, 0.83, 0.83},
			},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 9694.7,
	}
}

// ChurnMilestoneView how screens and exports show a churn milestone.
type ChurnMilestoneView struct {
	Code         string
	Title        string
	Description  string
	PackSizeText string
	MarginRate   string
	BasketSize   string
	Approved     string
	TaxCode      string
	Cost         string
	Amount       string
	StatusLabel  string
}

func ToChurnMilestoneView(item *ChurnMilestone) *ChurnMilestoneView {
	return &ChurnMilestoneView{
		Code:         item.Code,
		Title:        item.Title,
		Description:  text.Truncate(item.Description, 120),
		PackSizeText: strconv.Itoa(item.PackSize),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		Approved:     fmt.Sprintf("%v", item.Approved),
		TaxCode:      item.TaxCode,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChurnMilestoneViews(items []*ChurnMilestone) []*ChurnMilestoneView {
	views := []*ChurnMilestoneView{}
	for _, item := range items {
		views = append(views, ToChurnMilestoneView(item))
	}
	return views
}

func SumChurnMilestoneView(view *ChurnMilestoneView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedPackSize) + parsedMarginRate + float64(parsedBasketSize), nil
}

// ChurnMilestoneService moves churn milestones through their life cycle and keeps a journal of what it did.
type ChurnMilestoneService struct {
	Store     ChurnMilestoneStore
	Validator *ChurnMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChurnMilestoneEngine
}

func (c *ChurnMilestoneService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChurnMilestoneService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn milestone %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChurnMilestoneStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *ChurnMilestoneService) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("churn milestone %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChurnMilestoneStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *ChurnMilestoneService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("churn milestone %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChurnMilestoneService) Audit(cutoff int) int {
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

func NewChurnMilestoneService(store ChurnMilestoneStore, clockValue clock.Clock) *ChurnMilestoneService {
	return &ChurnMilestoneService{
		Store:     store,
		Validator: DefaultChurnMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChurnMilestoneEngine(),
	}
}

// ProbeChurnMilestone runs the default retry policy against a probe that succeeds late.
func ProbeChurnMilestone() int {
	policy := retry.DefaultPolicy("churn-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ChurnMilestoneBudgetFit counts how many amounts fit in a budget of 51337.0, in order.
func ChurnMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51337.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ChurnMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

func ChurnMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.7
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
