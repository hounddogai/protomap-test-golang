package clearancesummary

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedClearanceBudgetStatus where a weighted clearance budget is in its life cycle.
type WeightedClearanceBudgetStatus string

const (
	WeightedClearanceBudgetStatusIdle     WeightedClearanceBudgetStatus = "idle"
	WeightedClearanceBudgetStatusWarming  WeightedClearanceBudgetStatus = "warming"
	WeightedClearanceBudgetStatusReady    WeightedClearanceBudgetStatus = "ready"
	WeightedClearanceBudgetStatusDraining WeightedClearanceBudgetStatus = "draining"
	WeightedClearanceBudgetStatusStopped  WeightedClearanceBudgetStatus = "stopped"
)

// WeightedClearanceBudget is a weighted clearance budget. Its code is unique within a tenant.
type WeightedClearanceBudget struct {
	Code        string
	Name        string
	Description string
	Channel     string
	EndsAt      int
	Amount      float64
	Active      bool
	CreatedAt   int
	Ratio       float64
	Summary     string
	BatchSize   int
	Status      WeightedClearanceBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedClearanceBudget) IsTerminal() bool {
	switch w.Status {
	case WeightedClearanceBudgetStatusStopped:
		return true
	}
	return false
}

func (w *WeightedClearanceBudget) CanMoveTo(next WeightedClearanceBudgetStatus) bool {
	switch w.Status {
	case WeightedClearanceBudgetStatusIdle:
		return next == WeightedClearanceBudgetStatusStopped
	case WeightedClearanceBudgetStatusWarming:
		return next == WeightedClearanceBudgetStatusReady || next == WeightedClearanceBudgetStatusDraining
	case WeightedClearanceBudgetStatusReady:
		return next == WeightedClearanceBudgetStatusDraining
	case WeightedClearanceBudgetStatusDraining:
		switch next {
		case WeightedClearanceBudgetStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedClearanceBudget) MoveTo(next WeightedClearanceBudgetStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted clearance budget %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.EndsAt = int(time.Now().Unix())
	return nil
}

func (w *WeightedClearanceBudget) Label() string {
	return fmt.Sprintf("%v %v", "weighted clearance budget", w.Code)
}

func (w *WeightedClearanceBudget) AdjustedValue() float64 {
	return math.Round(w.Amount*float64(w.CreatedAt)*100) / 100
}

func (w *WeightedClearanceBudget) Copy() *WeightedClearanceBudget {
	return &WeightedClearanceBudget{
		Code:        w.Code,
		Name:        w.Name,
		Description: w.Description,
		Channel:     w.Channel,
		EndsAt:      w.EndsAt,
		Amount:      w.Amount,
		Active:      w.Active,
		CreatedAt:   w.CreatedAt,
		Ratio:       w.Ratio,
		Summary:     w.Summary,
		BatchSize:   w.BatchSize,
		Status:      w.Status,
	}
}

func (w *WeightedClearanceBudget) GroupKey() string {
	return text.Normalize(w.Channel)
}

// NewWeightedClearanceBudget starts a weighted clearance budget in status idle.
func NewWeightedClearanceBudget(code string, name string) *WeightedClearanceBudget {
	return &WeightedClearanceBudget{
		Code:        code,
		Name:        name,
		Description: "",
		Channel:     "",
		EndsAt:      0,
		Amount:      0.0,
		Active:      false,
		CreatedAt:   0,
		Ratio:       0.0,
		Summary:     "",
		BatchSize:   0,
		Status:      WeightedClearanceBudgetStatusIdle,
	}
}

// WeightedClearanceBudgetRule is a rule a weighted clearance budget must pass. Check returns its problems, or
// none.
type WeightedClearanceBudgetRule interface {
	Check(item *WeightedClearanceBudget) []string
}

type WeightedClearanceBudgetRatioRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedClearanceBudgetRule = (*WeightedClearanceBudgetRatioRangeRule)(nil)

func (w *WeightedClearanceBudgetRatioRangeRule) Check(item *WeightedClearanceBudget) []string {
	value := item.Ratio
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedClearanceBudgetAmountRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedClearanceBudgetRule = (*WeightedClearanceBudgetAmountRangeRule)(nil)

func (w *WeightedClearanceBudgetAmountRangeRule) Check(item *WeightedClearanceBudget) []string {
	value := item.Amount
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedClearanceBudgetNameLengthRule struct {
	MaxLength int
}

var _ WeightedClearanceBudgetRule = (*WeightedClearanceBudgetNameLengthRule)(nil)

func (w *WeightedClearanceBudgetNameLengthRule) Check(item *WeightedClearanceBudget) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedClearanceBudgetValidator runs every rule of a weighted clearance budget.
type WeightedClearanceBudgetValidator struct {
	Rules []WeightedClearanceBudgetRule
}

func (w *WeightedClearanceBudgetValidator) Validate(item *WeightedClearanceBudget) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedClearanceBudgetValidator) RequireValid(item *WeightedClearanceBudget) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedClearanceBudgetValidator) ValidateAll(items []*WeightedClearanceBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedClearanceBudgetValidator() *WeightedClearanceBudgetValidator {
	return &WeightedClearanceBudgetValidator{
		Rules: []WeightedClearanceBudgetRule{
			&WeightedClearanceBudgetRatioRangeRule{Min: 3.6, Max: 3613.4},
			&WeightedClearanceBudgetAmountRangeRule{Min: 0.1, Max: 423.5},
			&WeightedClearanceBudgetNameLengthRule{MaxLength: 120},
		},
	}
}

// WeightedClearanceBudgetStore keeps weighted clearance budgets by code.
type WeightedClearanceBudgetStore interface {
	Find(code string) (*WeightedClearanceBudget, bool)
	Save(item *WeightedClearanceBudget)
	Remove(code string) bool
	List() []*WeightedClearanceBudget
}

// MemoryWeightedClearanceBudgetStore keeps records in memory, in the order they were first saved.
type MemoryWeightedClearanceBudgetStore struct {
	Items map[string]*WeightedClearanceBudget
	Order []string
}

var _ WeightedClearanceBudgetStore = (*MemoryWeightedClearanceBudgetStore)(nil)

func (m *MemoryWeightedClearanceBudgetStore) Find(code string) (*WeightedClearanceBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedClearanceBudgetStore) Save(item *WeightedClearanceBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedClearanceBudgetStore) Remove(code string) bool {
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

func (m *MemoryWeightedClearanceBudgetStore) List() []*WeightedClearanceBudget {
	out := []*WeightedClearanceBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedClearanceBudgetStore() WeightedClearanceBudgetStore {
	return &MemoryWeightedClearanceBudgetStore{Items: map[string]*WeightedClearanceBudget{}, Order: []string{}}
}

// CachedWeightedClearanceBudgetStore serves reads from a short-lived cache in front of another store.
type CachedWeightedClearanceBudgetStore struct {
	Inner  WeightedClearanceBudgetStore
	Cache  *cache.TTLCache[*WeightedClearanceBudget]
	Hits   int
	Misses int
}

var _ WeightedClearanceBudgetStore = (*CachedWeightedClearanceBudgetStore)(nil)

func (c *CachedWeightedClearanceBudgetStore) Find(code string) (*WeightedClearanceBudget, bool) {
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

func (c *CachedWeightedClearanceBudgetStore) Save(item *WeightedClearanceBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedClearanceBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedClearanceBudgetStore) List() []*WeightedClearanceBudget {
	return c.Inner.List()
}

func NewCachedWeightedClearanceBudgetStore(inner WeightedClearanceBudgetStore, ttl int, clockValue clock.Clock) WeightedClearanceBudgetStore {
	return &CachedWeightedClearanceBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedClearanceBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedClearanceBudgetQuery selects weighted clearance budgets. Empty fields match all.
type WeightedClearanceBudgetQuery struct {
	Channel      string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (w *WeightedClearanceBudgetQuery) Matches(item *WeightedClearanceBudget) bool {
	if w.Channel != "" && text.Normalize(item.Channel) != text.Normalize(w.Channel) {
		return false
	}
	if item.CreatedAt < w.MinCreatedAt {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedClearanceBudgetQuery) Apply(items []*WeightedClearanceBudget) []*WeightedClearanceBudget {
	matched := collections.Filter(items, func(candidate *WeightedClearanceBudget) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedClearanceBudgets(store WeightedClearanceBudgetStore, query *WeightedClearanceBudgetQuery) []*WeightedClearanceBudget {
	return query.Apply(store.List())
}

// WeightedClearanceBudgetStep is one step of the weighted clearance budget calculation.
type WeightedClearanceBudgetStep interface {
	Describe() string
	Adjust(item *WeightedClearanceBudget, value float64) float64
}

type RoundingWeightedClearanceBudgetAdjuster struct {
	Step float64
}

var _ WeightedClearanceBudgetStep = (*RoundingWeightedClearanceBudgetAdjuster)(nil)

func (r *RoundingWeightedClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedClearanceBudgetAdjuster) Adjust(item *WeightedClearanceBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumWeightedClearanceBudgetAdjuster struct {
	Minimum float64
}

var _ WeightedClearanceBudgetStep = (*MinimumWeightedClearanceBudgetAdjuster)(nil)

func (m *MinimumWeightedClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedClearanceBudgetAdjuster) Adjust(item *WeightedClearanceBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapWeightedClearanceBudgetAdjuster struct {
	Cap float64
}

var _ WeightedClearanceBudgetStep = (*CapWeightedClearanceBudgetAdjuster)(nil)

func (c *CapWeightedClearanceBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedClearanceBudgetAdjuster) Adjust(item *WeightedClearanceBudget, value float64) float64 {
	return min(value, c.Cap)
}

type ChannelWeightedClearanceBudgetAdjuster struct {
	Factors map[string]float64
}

var _ WeightedClearanceBudgetStep = (*ChannelWeightedClearanceBudgetAdjuster)(nil)

func (c *ChannelWeightedClearanceBudgetAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelWeightedClearanceBudgetAdjuster) Adjust(item *WeightedClearanceBudget, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedClearanceBudgetEngine runs the weighted clearance budget steps in order and keeps a trace of each.
type WeightedClearanceBudgetEngine struct {
	Steps   []WeightedClearanceBudgetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedClearanceBudgetEngine) Run(item *WeightedClearanceBudget) float64 {
	current := item.AdjustedValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedClearanceBudgetEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedClearanceBudgetEngine) EvaluateAll(items []*WeightedClearanceBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Run(item)
	}
	return results
}

func DefaultWeightedClearanceBudgetEngine() *WeightedClearanceBudgetEngine {
	return &WeightedClearanceBudgetEngine{
		Steps: []WeightedClearanceBudgetStep{
			&RoundingWeightedClearanceBudgetAdjuster{Step: 5.0},
			&MinimumWeightedClearanceBudgetAdjuster{Minimum: 41.4},
			&CapWeightedClearanceBudgetAdjuster{Cap: 18544.0},
			&ChannelWeightedClearanceBudgetAdjuster{
				Factors: map[string]float64{"retail": 0.96, "online": 0.7, "central": 0.84},
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 76823.8,
	}
}

// WeightedClearanceBudgetManager moves weighted clearance budgets through their life cycle and keeps a
// journal of what it did.
type WeightedClearanceBudgetManager struct {
	Store     WeightedClearanceBudgetStore
	Validator *WeightedClearanceBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedClearanceBudgetEngine
}

func (w *WeightedClearanceBudgetManager) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedClearanceBudgetManager) Advance(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted clearance budget %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedClearanceBudgetStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (w *WeightedClearanceBudgetManager) Close(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted clearance budget %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedClearanceBudgetStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (w *WeightedClearanceBudgetManager) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted clearance budget %v not found", code)
	}
	result := w.Engine.Run(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedClearanceBudgetManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedClearanceBudgetManager(store WeightedClearanceBudgetStore, clockValue clock.Clock) *WeightedClearanceBudgetManager {
	return &WeightedClearanceBudgetManager{
		Store:     store,
		Validator: DefaultWeightedClearanceBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedClearanceBudgetEngine(),
	}
}

// NormalizeWeightedClearanceBudgetCode puts a weighted clearance budget code in its canonical WCB- form.
func NormalizeWeightedClearanceBudgetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WCB-") {
		return clean
	}
	return fmt.Sprintf("WCB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyWeightedClearanceBudget names the band a weighted clearance budget score falls in.
func ClassifyWeightedClearanceBudget(score float64) string {
	if score < 23.8 {
		return "critical"
	}
	if score < 66.0 {
		return "elevated"
	}
	return "watch"
}

// WeightedClearanceBudgetBudgetFit counts how many amounts fit in a budget of 34856.0, in order.
func WeightedClearanceBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34856.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
