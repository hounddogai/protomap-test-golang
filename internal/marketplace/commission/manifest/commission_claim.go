package manifest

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

// CommissionClaimStatus where a commission claim is in its life cycle.
type CommissionClaimStatus string

const (
	CommissionClaimStatusNew     CommissionClaimStatus = "new"
	CommissionClaimStatusQueued  CommissionClaimStatus = "queued"
	CommissionClaimStatusRunning CommissionClaimStatus = "running"
	CommissionClaimStatusDone    CommissionClaimStatus = "done"
	CommissionClaimStatusFailed  CommissionClaimStatus = "failed"
)

// CommissionClaim is the record of a commission claim and its current status.
type CommissionClaim struct {
	Code     string
	Name     string
	Amount   float64
	Tags     []string
	Quantity int
	Status   CommissionClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionClaim) IsTerminal() bool {
	switch c.Status {
	case CommissionClaimStatusFailed:
		return true
	}
	return false
}

func (c *CommissionClaim) CanMoveTo(next CommissionClaimStatus) bool {
	switch c.Status {
	case CommissionClaimStatusNew:
		return next == CommissionClaimStatusFailed
	case CommissionClaimStatusQueued:
		switch next {
		case CommissionClaimStatusFailed:
			return true
		}
		return false
	case CommissionClaimStatusRunning:
		switch next {
		case CommissionClaimStatusDone:
			return true
		}
		return false
	case CommissionClaimStatusDone:
		return next == CommissionClaimStatusFailed
	}
	return false
}

func (c *CommissionClaim) MoveTo(next CommissionClaimStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission claim %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionClaim) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CommissionClaim) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CommissionClaim) NetLoad() float64 {
	return math.Round((float64(c.Quantity)+c.Amount)*100) / 100
}

func (c *CommissionClaim) Copy() *CommissionClaim {
	return &CommissionClaim{
		Code:     c.Code,
		Name:     c.Name,
		Amount:   c.Amount,
		Tags:     c.Tags,
		Quantity: c.Quantity,
		Status:   c.Status,
	}
}

func (c *CommissionClaim) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCommissionClaim starts a commission claim in status new.
func NewCommissionClaim(code string, name string) *CommissionClaim {
	return &CommissionClaim{
		Code:     code,
		Name:     name,
		Amount:   0.0,
		Tags:     []string{},
		Quantity: 0,
		Status:   CommissionClaimStatusNew,
	}
}

// CommissionClaimRule is a rule a commission claim must pass. Check returns its problems, or none.
type CommissionClaimRule interface {
	Check(item *CommissionClaim) []string
}

type CommissionClaimNameLengthRule struct {
	MaxLength int
}

var _ CommissionClaimRule = (*CommissionClaimNameLengthRule)(nil)

func (c *CommissionClaimNameLengthRule) Check(item *CommissionClaim) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionClaimTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ CommissionClaimRule = (*CommissionClaimTagsLimitRule)(nil)

func (c *CommissionClaimTagsLimitRule) Check(item *CommissionClaim) []string {
	problems := []string{}
	if len(item.Tags) > c.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), c.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(c.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type CommissionClaimCodePrefixRule struct {
	Prefix string
}

var _ CommissionClaimRule = (*CommissionClaimCodePrefixRule)(nil)

func (c *CommissionClaimCodePrefixRule) Check(item *CommissionClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionClaimCodeLengthRule struct {
	MaxLength int
}

var _ CommissionClaimRule = (*CommissionClaimCodeLengthRule)(nil)

func (c *CommissionClaimCodeLengthRule) Check(item *CommissionClaim) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionClaimQuantityRangeRule struct {
	Min int
	Max int
}

var _ CommissionClaimRule = (*CommissionClaimQuantityRangeRule)(nil)

func (c *CommissionClaimQuantityRangeRule) Check(item *CommissionClaim) []string {
	value := item.Quantity
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

// CommissionClaimValidator runs every rule of a commission claim.
type CommissionClaimValidator struct {
	Rules []CommissionClaimRule
}

func (c *CommissionClaimValidator) Validate(item *CommissionClaim) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionClaimValidator) RequireValid(item *CommissionClaim) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionClaimValidator) ValidateAll(items []*CommissionClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionClaimValidator() *CommissionClaimValidator {
	return &CommissionClaimValidator{
		Rules: []CommissionClaimRule{
			&CommissionClaimNameLengthRule{MaxLength: 80},
			&CommissionClaimTagsLimitRule{MaxCount: 64, Banned: []string{}},
			&CommissionClaimCodePrefixRule{Prefix: "X"},
			&CommissionClaimCodeLengthRule{MaxLength: 64},
			&CommissionClaimQuantityRangeRule{Min: 32, Max: 1000},
		},
	}
}

// CommissionClaimStore keeps commission claims by code.
type CommissionClaimStore interface {
	Find(code string) (*CommissionClaim, bool)
	Save(item *CommissionClaim)
	Remove(code string) bool
	List() []*CommissionClaim
}

// MemoryCommissionClaimStore keeps records in memory, in the order they were first saved.
type MemoryCommissionClaimStore struct {
	Items map[string]*CommissionClaim
	Order []string
}

var _ CommissionClaimStore = (*MemoryCommissionClaimStore)(nil)

func (m *MemoryCommissionClaimStore) Find(code string) (*CommissionClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionClaimStore) Save(item *CommissionClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionClaimStore) Remove(code string) bool {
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

func (m *MemoryCommissionClaimStore) List() []*CommissionClaim {
	out := []*CommissionClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionClaimStore() CommissionClaimStore {
	return &MemoryCommissionClaimStore{Items: map[string]*CommissionClaim{}, Order: []string{}}
}

// CachedCommissionClaimStore serves reads from a short-lived cache in front of another store.
type CachedCommissionClaimStore struct {
	Inner  CommissionClaimStore
	Cache  *cache.TTLCache[*CommissionClaim]
	Hits   int
	Misses int
}

var _ CommissionClaimStore = (*CachedCommissionClaimStore)(nil)

func (c *CachedCommissionClaimStore) Find(code string) (*CommissionClaim, bool) {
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

func (c *CachedCommissionClaimStore) Save(item *CommissionClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionClaimStore) List() []*CommissionClaim {
	return c.Inner.List()
}

func NewCachedCommissionClaimStore(inner CommissionClaimStore, ttl int, clockValue clock.Clock) CommissionClaimStore {
	return &CachedCommissionClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionClaimQuery selects commission claims. Empty fields match all.
type CommissionClaimQuery struct {
	Name      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CommissionClaimQuery) Matches(item *CommissionClaim) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionClaimQuery) Apply(items []*CommissionClaim) []*CommissionClaim {
	matched := collections.Filter(items, func(candidate *CommissionClaim) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionClaims(store CommissionClaimStore, query *CommissionClaimQuery) []*CommissionClaim {
	return query.Apply(store.List())
}

// CommissionClaimModifier is one step of the commission claim calculation.
type CommissionClaimModifier interface {
	Describe() string
	Adjust(item *CommissionClaim, value float64) float64
}

type PercentCommissionClaimAdjuster struct {
	Percent float64
}

var _ CommissionClaimModifier = (*PercentCommissionClaimAdjuster)(nil)

func (p *PercentCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionClaimAdjuster) Adjust(item *CommissionClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapCommissionClaimAdjuster struct {
	Cap float64
}

var _ CommissionClaimModifier = (*CapCommissionClaimAdjuster)(nil)

func (c *CapCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionClaimAdjuster) Adjust(item *CommissionClaim, value float64) float64 {
	return min(value, c.Cap)
}

type CommissionClaimQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CommissionClaimModifier = (*CommissionClaimQuantityOffsetAdjuster)(nil)

func (c *CommissionClaimQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CommissionClaimQuantityOffsetAdjuster) Adjust(item *CommissionClaim, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type MinimumCommissionClaimAdjuster struct {
	Minimum float64
}

var _ CommissionClaimModifier = (*MinimumCommissionClaimAdjuster)(nil)

func (m *MinimumCommissionClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionClaimAdjuster) Adjust(item *CommissionClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameCommissionClaimAdjuster struct {
	Factors map[string]float64
}

var _ CommissionClaimModifier = (*NameCommissionClaimAdjuster)(nil)

func (n *NameCommissionClaimAdjuster) Describe() string {
	return "by name"
}

func (n *NameCommissionClaimAdjuster) Adjust(item *CommissionClaim, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CommissionClaimEngine runs the commission claim steps in order and keeps a trace of each.
type CommissionClaimEngine struct {
	Steps   []CommissionClaimModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionClaimEngine) Price(item *CommissionClaim) float64 {
	current := item.NetLoad()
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

func (c *CommissionClaimEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionClaimEngine) EvaluateAll(items []*CommissionClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCommissionClaimEngine() *CommissionClaimEngine {
	return &CommissionClaimEngine{
		Steps: []CommissionClaimModifier{
			&PercentCommissionClaimAdjuster{Percent: 0.1},
			&CapCommissionClaimAdjuster{Cap: 27660.0},
			&CommissionClaimQuantityOffsetAdjuster{Weight: 1.45},
			&MinimumCommissionClaimAdjuster{Minimum: 42.5},
			&NameCommissionClaimAdjuster{
				Factors: map[string]float64{"east": 0.97, "online": 1.13, "south": 0.9},
			},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 57791.1,
	}
}

// CommissionClaimView how screens and exports show a commission claim.
type CommissionClaimView struct {
	Code        string
	Name        string
	AmountText  string
	Quantity    string
	StatusLabel string
}

func ToCommissionClaimView(item *CommissionClaim) *CommissionClaimView {
	return &CommissionClaimView{
		Code:        text.Truncate(item.Code, 40),
		Name:        item.Name,
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Quantity:    strconv.Itoa(item.Quantity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionClaimViews(items []*CommissionClaim) []*CommissionClaimView {
	views := []*CommissionClaimView{}
	for _, item := range items {
		views = append(views, ToCommissionClaimView(item))
	}
	return views
}

func SumCommissionClaimView(view *CommissionClaimView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedAmount + float64(parsedQuantity), nil
}

// CommissionClaimWorkflow moves commission claims through their life cycle and keeps a journal of what it
// did.
type CommissionClaimWorkflow struct {
	Store     CommissionClaimStore
	Validator *CommissionClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionClaimEngine
}

func (c *CommissionClaimWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionClaimWorkflow) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission claim %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionClaimStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *CommissionClaimWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission claim %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionClaimStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *CommissionClaimWorkflow) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission claim %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionClaimWorkflow) Scan(cutoff int) int {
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

func NewCommissionClaimWorkflow(store CommissionClaimStore, clockValue clock.Clock) *CommissionClaimWorkflow {
	return &CommissionClaimWorkflow{
		Store:     store,
		Validator: DefaultCommissionClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionClaimEngine(),
	}
}

func CommissionClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func CommissionClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.99
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CommissionClaimBudgetFit counts how many amounts fit in a budget of 17106.0, in order.
func CommissionClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17106.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
