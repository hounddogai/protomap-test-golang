package chargebackpreference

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

// ChargebackCycleStatus where a chargeback cycle is in its life cycle.
type ChargebackCycleStatus string

const (
	ChargebackCycleStatusNew     ChargebackCycleStatus = "new"
	ChargebackCycleStatusQueued  ChargebackCycleStatus = "queued"
	ChargebackCycleStatusRunning ChargebackCycleStatus = "running"
	ChargebackCycleStatusDone    ChargebackCycleStatus = "done"
	ChargebackCycleStatusFailed  ChargebackCycleStatus = "failed"
)

// ChargebackCycle is the record of a chargeback cycle and its current status.
type ChargebackCycle struct {
	Code      string
	Name      string
	PromoCode string
	Amount    float64
	Notes     string
	Status    ChargebackCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackCycle) IsTerminal() bool {
	switch c.Status {
	case ChargebackCycleStatusFailed:
		return true
	}
	return false
}

func (c *ChargebackCycle) CanMoveTo(next ChargebackCycleStatus) bool {
	switch c.Status {
	case ChargebackCycleStatusNew:
		return next == ChargebackCycleStatusRunning || next == ChargebackCycleStatusFailed
	case ChargebackCycleStatusQueued:
		switch next {
		case ChargebackCycleStatusRunning, ChargebackCycleStatusFailed:
			return true
		}
		return false
	case ChargebackCycleStatusRunning:
		return next == ChargebackCycleStatusDone || next == ChargebackCycleStatusFailed
	case ChargebackCycleStatusDone:
		switch next {
		case ChargebackCycleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *ChargebackCycle) MoveTo(next ChargebackCycleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback cycle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackCycle) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ChargebackCycle) MeasuredValue() float64 {
	return c.Amount
}

func (c *ChargebackCycle) Copy() *ChargebackCycle {
	return &ChargebackCycle{
		Code:      c.Code,
		Name:      c.Name,
		PromoCode: c.PromoCode,
		Amount:    c.Amount,
		Notes:     c.Notes,
		Status:    c.Status,
	}
}

func (c *ChargebackCycle) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewChargebackCycle starts a chargeback cycle in status new.
func NewChargebackCycle(code string, name string) *ChargebackCycle {
	return &ChargebackCycle{
		Code:      code,
		Name:      name,
		PromoCode: "",
		Amount:    0.0,
		Notes:     "",
		Status:    ChargebackCycleStatusNew,
	}
}

// ChargebackCycleRule is a rule a chargeback cycle must pass. Check returns its problems, or none.
type ChargebackCycleRule interface {
	Check(item *ChargebackCycle) []string
}

type ChargebackCyclePromoCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackCycleRule = (*ChargebackCyclePromoCodeLengthRule)(nil)

func (c *ChargebackCyclePromoCodeLengthRule) Check(item *ChargebackCycle) []string {
	size := len(item.PromoCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackCycleAmountRangeRule struct {
	Min float64
	Max float64
}

var _ ChargebackCycleRule = (*ChargebackCycleAmountRangeRule)(nil)

func (c *ChargebackCycleAmountRangeRule) Check(item *ChargebackCycle) []string {
	value := item.Amount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackCycleCodePrefixRule struct {
	Prefix string
}

var _ ChargebackCycleRule = (*ChargebackCycleCodePrefixRule)(nil)

func (c *ChargebackCycleCodePrefixRule) Check(item *ChargebackCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ChargebackCycleValidator runs every rule of a chargeback cycle.
type ChargebackCycleValidator struct {
	Rules []ChargebackCycleRule
}

func (c *ChargebackCycleValidator) Validate(item *ChargebackCycle) []string {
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

func (c *ChargebackCycleValidator) RequireValid(item *ChargebackCycle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackCycleValidator) ValidateAll(items []*ChargebackCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackCycleValidator() *ChargebackCycleValidator {
	return &ChargebackCycleValidator{
		Rules: []ChargebackCycleRule{
			&ChargebackCyclePromoCodeLengthRule{MaxLength: 120},
			&ChargebackCycleAmountRangeRule{Min: 5.8, Max: 4071.8},
			&ChargebackCycleCodePrefixRule{Prefix: "Q"},
		},
	}
}

// ChargebackCycleStore keeps chargeback cycles by code.
type ChargebackCycleStore interface {
	Find(code string) (*ChargebackCycle, bool)
	Save(item *ChargebackCycle)
	Remove(code string) bool
	List() []*ChargebackCycle
}

// MemoryChargebackCycleStore keeps records in memory, in the order they were first saved.
type MemoryChargebackCycleStore struct {
	Items map[string]*ChargebackCycle
	Order []string
}

var _ ChargebackCycleStore = (*MemoryChargebackCycleStore)(nil)

func (m *MemoryChargebackCycleStore) Find(code string) (*ChargebackCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackCycleStore) Save(item *ChargebackCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackCycleStore) Remove(code string) bool {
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

func (m *MemoryChargebackCycleStore) List() []*ChargebackCycle {
	out := []*ChargebackCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackCycleStore() ChargebackCycleStore {
	return &MemoryChargebackCycleStore{Items: map[string]*ChargebackCycle{}, Order: []string{}}
}

// CachedChargebackCycleStore serves reads from a short-lived cache in front of another store.
type CachedChargebackCycleStore struct {
	Inner  ChargebackCycleStore
	Cache  *cache.TTLCache[*ChargebackCycle]
	Hits   int
	Misses int
}

var _ ChargebackCycleStore = (*CachedChargebackCycleStore)(nil)

func (c *CachedChargebackCycleStore) Find(code string) (*ChargebackCycle, bool) {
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

func (c *CachedChargebackCycleStore) Save(item *ChargebackCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackCycleStore) List() []*ChargebackCycle {
	return c.Inner.List()
}

func NewCachedChargebackCycleStore(inner ChargebackCycleStore, ttl int, clockValue clock.Clock) ChargebackCycleStore {
	return &CachedChargebackCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackCycleQuery selects chargeback cycles. Empty fields match all.
type ChargebackCycleQuery struct {
	Name      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *ChargebackCycleQuery) Matches(item *ChargebackCycle) bool {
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

func (c *ChargebackCycleQuery) Apply(items []*ChargebackCycle) []*ChargebackCycle {
	matched := collections.Filter(items, func(candidate *ChargebackCycle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackCycles(store ChargebackCycleStore, query *ChargebackCycleQuery) []*ChargebackCycle {
	return query.Apply(store.List())
}

// ChargebackCycleStep is one step of the chargeback cycle calculation.
type ChargebackCycleStep interface {
	Describe() string
	Adjust(item *ChargebackCycle, value float64) float64
}

type PercentChargebackCycleAdjuster struct {
	Percent float64
}

var _ ChargebackCycleStep = (*PercentChargebackCycleAdjuster)(nil)

func (p *PercentChargebackCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackCycleAdjuster) Adjust(item *ChargebackCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumChargebackCycleAdjuster struct {
	Minimum float64
}

var _ ChargebackCycleStep = (*MinimumChargebackCycleAdjuster)(nil)

func (m *MinimumChargebackCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumChargebackCycleAdjuster) Adjust(item *ChargebackCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameChargebackCycleAdjuster struct {
	Factors map[string]float64
}

var _ ChargebackCycleStep = (*NameChargebackCycleAdjuster)(nil)

func (n *NameChargebackCycleAdjuster) Describe() string {
	return "by name"
}

func (n *NameChargebackCycleAdjuster) Adjust(item *ChargebackCycle, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedChargebackCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackCycleStep = (*FlaggedChargebackCycleAdjuster)(nil)

func (f *FlaggedChargebackCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackCycleAdjuster) Adjust(item *ChargebackCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingChargebackCycleAdjuster struct {
	Step float64
}

var _ ChargebackCycleStep = (*RoundingChargebackCycleAdjuster)(nil)

func (r *RoundingChargebackCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackCycleAdjuster) Adjust(item *ChargebackCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ChargebackCycleEngine runs the chargeback cycle steps in order and keeps a trace of each.
type ChargebackCycleEngine struct {
	Steps   []ChargebackCycleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackCycleEngine) Compute(item *ChargebackCycle) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackCycleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackCycleEngine) EvaluateAll(items []*ChargebackCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultChargebackCycleEngine(flagsValue *flags.Registry) *ChargebackCycleEngine {
	return &ChargebackCycleEngine{
		Steps: []ChargebackCycleStep{
			&PercentChargebackCycleAdjuster{Percent: 6.4},
			&MinimumChargebackCycleAdjuster{Minimum: 38.5},
			&NameChargebackCycleAdjuster{Factors: map[string]float64{"north": 1.12, "east": 1.28, "west": 0.85}},
			&FlaggedChargebackCycleAdjuster{Flags: flagsValue, Flag: "chargeback-cycle-strict", Percent: 8.0},
			&RoundingChargebackCycleAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 4724.3,
	}
}

// ChargebackCycleView how screens and exports show a chargeback cycle.
type ChargebackCycleView struct {
	CodeText    string
	Name        string
	PromoCode   string
	Amount      string
	Notes       string
	StatusLabel string
}

func ToChargebackCycleView(item *ChargebackCycle) *ChargebackCycleView {
	return &ChargebackCycleView{
		CodeText:    item.Code,
		Name:        text.Truncate(item.Name, 80),
		PromoCode:   item.PromoCode,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackCycleViews(items []*ChargebackCycle) []*ChargebackCycleView {
	views := []*ChargebackCycleView{}
	for _, item := range items {
		views = append(views, ToChargebackCycleView(item))
	}
	return views
}

func SumChargebackCycleView(view *ChargebackCycleView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// ChargebackCycleService moves chargeback cycles through their life cycle and keeps a journal of what it did.
type ChargebackCycleService struct {
	Store     ChargebackCycleStore
	Validator *ChargebackCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackCycleEngine
}

func (c *ChargebackCycleService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackCycleService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback cycle %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackCycleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ChargebackCycleService) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback cycle %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackCycleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ChargebackCycleService) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback cycle %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackCycleService) ReviewStale(cutoff int) int {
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

func NewChargebackCycleService(store ChargebackCycleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChargebackCycleService {
	return &ChargebackCycleService{
		Store:     store,
		Validator: DefaultChargebackCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackCycleEngine(flagsValue),
	}
}

func MergeChargebackCycleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ChargebackCycleBudgetFit counts how many amounts fit in a budget of 50818.0, in order.
func ChargebackCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 50818.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyChargebackCycle names the band a chargeback cycle score falls in.
func ClassifyChargebackCycle(score float64) string {
	if score < 20.4 {
		return "high"
	}
	if score < 50.5 {
		return "elevated"
	}
	if score < 92.3 {
		return "watch"
	}
	if score < 96.9 {
		return "critical"
	}
	return "low"
}

func ChargebackCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
