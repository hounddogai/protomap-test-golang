package estimate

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

// ClickReserveCycleStatus where a click reserve cycle is in its life cycle.
type ClickReserveCycleStatus string

const (
	ClickReserveCycleStatusPlanned    ClickReserveCycleStatus = "planned"
	ClickReserveCycleStatusScheduled  ClickReserveCycleStatus = "scheduled"
	ClickReserveCycleStatusInProgress ClickReserveCycleStatus = "in_progress"
	ClickReserveCycleStatusCompleted  ClickReserveCycleStatus = "completed"
	ClickReserveCycleStatusCancelled  ClickReserveCycleStatus = "cancelled"
)

// ClickReserveCycle is the record of a click reserve cycle and its current status.
type ClickReserveCycle struct {
	Code      string
	Label     string
	UpdatedAt int
	Approved  bool
	Cost      float64
	Status    ClickReserveCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClickReserveCycle) IsTerminal() bool {
	switch c.Status {
	case ClickReserveCycleStatusCancelled:
		return true
	}
	return false
}

func (c *ClickReserveCycle) CanMoveTo(next ClickReserveCycleStatus) bool {
	switch c.Status {
	case ClickReserveCycleStatusPlanned:
		return next == ClickReserveCycleStatusInProgress
	case ClickReserveCycleStatusScheduled:
		switch next {
		case ClickReserveCycleStatusInProgress:
			return true
		}
		return false
	case ClickReserveCycleStatusInProgress:
		return next == ClickReserveCycleStatusCompleted || next == ClickReserveCycleStatusCancelled
	case ClickReserveCycleStatusCompleted:
		return next == ClickReserveCycleStatusCancelled
	}
	return false
}

func (c *ClickReserveCycle) MoveTo(next ClickReserveCycleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("click reserve cycle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *ClickReserveCycle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *ClickReserveCycle) WeightedLoad() float64 {
	return math.Round((float64(c.UpdatedAt)-c.Cost)*100) / 100
}

func (c *ClickReserveCycle) Copy() *ClickReserveCycle {
	return &ClickReserveCycle{
		Code:      c.Code,
		Label:     c.Label,
		UpdatedAt: c.UpdatedAt,
		Approved:  c.Approved,
		Cost:      c.Cost,
		Status:    c.Status,
	}
}

func (c *ClickReserveCycle) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewClickReserveCycle starts a click reserve cycle in status planned.
func NewClickReserveCycle(code string, label string) *ClickReserveCycle {
	return &ClickReserveCycle{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Approved:  false,
		Cost:      0.0,
		Status:    ClickReserveCycleStatusPlanned,
	}
}

// ClickReserveCycleRule is a rule a click reserve cycle must pass. Check returns its problems, or none.
type ClickReserveCycleRule interface {
	Check(item *ClickReserveCycle) []string
}

type ClickReserveCycleRequiredCodeRule struct {
	Message string
}

var _ ClickReserveCycleRule = (*ClickReserveCycleRequiredCodeRule)(nil)

func (c *ClickReserveCycleRequiredCodeRule) Check(item *ClickReserveCycle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClickReserveCycleAllowedLabelRule struct {
	Allowed []string
}

var _ ClickReserveCycleRule = (*ClickReserveCycleAllowedLabelRule)(nil)

func (c *ClickReserveCycleAllowedLabelRule) Check(item *ClickReserveCycle) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is blocked", item.Label)}
	}
	return []string{}
}

type ClickReserveCycleUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ ClickReserveCycleRule = (*ClickReserveCycleUpdatedAtRangeRule)(nil)

func (c *ClickReserveCycleUpdatedAtRangeRule) Check(item *ClickReserveCycle) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, c.Max))
	}
	return problems
}

type ClickReserveCycleCodePrefixRule struct {
	Prefix string
}

var _ ClickReserveCycleRule = (*ClickReserveCycleCodePrefixRule)(nil)

func (c *ClickReserveCycleCodePrefixRule) Check(item *ClickReserveCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// ClickReserveCycleValidator runs every rule of a click reserve cycle.
type ClickReserveCycleValidator struct {
	Rules []ClickReserveCycleRule
}

func (c *ClickReserveCycleValidator) Validate(item *ClickReserveCycle) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClickReserveCycleValidator) RequireValid(item *ClickReserveCycle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClickReserveCycleValidator) ValidateAll(items []*ClickReserveCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClickReserveCycleValidator() *ClickReserveCycleValidator {
	return &ClickReserveCycleValidator{
		Rules: []ClickReserveCycleRule{
			&ClickReserveCycleRequiredCodeRule{Message: "click reserve cycle needs this field"},
			&ClickReserveCycleAllowedLabelRule{Allowed: []string{"tiered", "fallback"}},
			&ClickReserveCycleUpdatedAtRangeRule{Min: 16, Max: 1000},
			&ClickReserveCycleCodePrefixRule{Prefix: "REF"},
		},
	}
}

// ClickReserveCycleStore keeps click reserve cycles by code.
type ClickReserveCycleStore interface {
	Find(code string) (*ClickReserveCycle, bool)
	Save(item *ClickReserveCycle)
	Remove(code string) bool
	List() []*ClickReserveCycle
}

// MemoryClickReserveCycleStore keeps records in memory, in the order they were first saved.
type MemoryClickReserveCycleStore struct {
	Items map[string]*ClickReserveCycle
	Order []string
}

var _ ClickReserveCycleStore = (*MemoryClickReserveCycleStore)(nil)

func (m *MemoryClickReserveCycleStore) Find(code string) (*ClickReserveCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClickReserveCycleStore) Save(item *ClickReserveCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClickReserveCycleStore) Remove(code string) bool {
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

func (m *MemoryClickReserveCycleStore) List() []*ClickReserveCycle {
	out := []*ClickReserveCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClickReserveCycleStore() ClickReserveCycleStore {
	return &MemoryClickReserveCycleStore{Items: map[string]*ClickReserveCycle{}, Order: []string{}}
}

// CachedClickReserveCycleStore serves reads from a short-lived cache in front of another store.
type CachedClickReserveCycleStore struct {
	Inner  ClickReserveCycleStore
	Cache  *cache.TTLCache[*ClickReserveCycle]
	Hits   int
	Misses int
}

var _ ClickReserveCycleStore = (*CachedClickReserveCycleStore)(nil)

func (c *CachedClickReserveCycleStore) Find(code string) (*ClickReserveCycle, bool) {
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

func (c *CachedClickReserveCycleStore) Save(item *ClickReserveCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClickReserveCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClickReserveCycleStore) List() []*ClickReserveCycle {
	return c.Inner.List()
}

func NewCachedClickReserveCycleStore(inner ClickReserveCycleStore, ttl int, clockValue clock.Clock) ClickReserveCycleStore {
	return &CachedClickReserveCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClickReserveCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClickReserveCycleQuery selects click reserve cycles. Empty fields match all.
type ClickReserveCycleQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *ClickReserveCycleQuery) Matches(item *ClickReserveCycle) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Cost < c.MinCost {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClickReserveCycleQuery) Apply(items []*ClickReserveCycle) []*ClickReserveCycle {
	matched := collections.Filter(items, func(candidate *ClickReserveCycle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClickReserveCycles(store ClickReserveCycleStore, query *ClickReserveCycleQuery) []*ClickReserveCycle {
	return query.Apply(store.List())
}

// ClickReserveCycleFactor is one step of the click reserve cycle calculation.
type ClickReserveCycleFactor interface {
	Describe() string
	Adjust(item *ClickReserveCycle, value float64) float64
}

type PercentClickReserveCycleAdjuster struct {
	Percent float64
}

var _ ClickReserveCycleFactor = (*PercentClickReserveCycleAdjuster)(nil)

func (p *PercentClickReserveCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClickReserveCycleAdjuster) Adjust(item *ClickReserveCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelClickReserveCycleAdjuster struct {
	Factors map[string]float64
}

var _ ClickReserveCycleFactor = (*LabelClickReserveCycleAdjuster)(nil)

func (l *LabelClickReserveCycleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelClickReserveCycleAdjuster) Adjust(item *ClickReserveCycle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapClickReserveCycleAdjuster struct {
	Cap float64
}

var _ ClickReserveCycleFactor = (*CapClickReserveCycleAdjuster)(nil)

func (c *CapClickReserveCycleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClickReserveCycleAdjuster) Adjust(item *ClickReserveCycle, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingClickReserveCycleAdjuster struct {
	Step float64
}

var _ ClickReserveCycleFactor = (*RoundingClickReserveCycleAdjuster)(nil)

func (r *RoundingClickReserveCycleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClickReserveCycleAdjuster) Adjust(item *ClickReserveCycle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedClickReserveCycleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClickReserveCycleFactor = (*FlaggedClickReserveCycleAdjuster)(nil)

func (f *FlaggedClickReserveCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClickReserveCycleAdjuster) Adjust(item *ClickReserveCycle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredClickReserveCycleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClickReserveCycleFactor = (*TieredClickReserveCycleAdjuster)(nil)

func (tcrca *TieredClickReserveCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcrca.Bounds))
}

func (tcrca *TieredClickReserveCycleAdjuster) Adjust(item *ClickReserveCycle, value float64) float64 {
	for index := range len(tcrca.Bounds) {
		if value <= tcrca.Bounds[index] && index < len(tcrca.Rates) {
			return value * tcrca.Rates[index]
		}
	}
	return value
}

// ClickReserveCycleEngine runs the click reserve cycle steps in order and keeps a trace of each.
type ClickReserveCycleEngine struct {
	Steps   []ClickReserveCycleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClickReserveCycleEngine) Price(item *ClickReserveCycle) float64 {
	current := item.WeightedLoad()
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

func (c *ClickReserveCycleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClickReserveCycleEngine) EvaluateAll(items []*ClickReserveCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClickReserveCycleEngine(flagsValue *flags.Registry) *ClickReserveCycleEngine {
	return &ClickReserveCycleEngine{
		Steps: []ClickReserveCycleFactor{
			&PercentClickReserveCycleAdjuster{Percent: -2.7},
			&LabelClickReserveCycleAdjuster{Factors: map[string]float64{"online": 0.83}},
			&CapClickReserveCycleAdjuster{Cap: 27005.0},
			&RoundingClickReserveCycleAdjuster{Step: 0.1},
			&FlaggedClickReserveCycleAdjuster{
				Flags:   flagsValue,
				Flag:    "click-reserve-cycle-primary",
				Percent: -3.2,
			},
			&TieredClickReserveCycleAdjuster{
				Bounds: []float64{3955.0, 4301.0, 6641.0, 8318.0},
				Rates:  []float64{1.04, 0.82, 1.02, 1.2},
			},
		},
		Trace:   []string{},
		Floor:   0.0,
		Ceiling: 29036.0,
	}
}

// ClickReserveCycleView how screens and exports show a click reserve cycle.
type ClickReserveCycleView struct {
	Code        string
	Label       string
	UpdatedAt   string
	Approved    string
	CostText    string
	StatusLabel string
}

func ToClickReserveCycleView(item *ClickReserveCycle) *ClickReserveCycleView {
	return &ClickReserveCycleView{
		Code:        item.Code,
		Label:       item.Label,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Approved:    fmt.Sprintf("%v", item.Approved),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToClickReserveCycleViews(items []*ClickReserveCycle) []*ClickReserveCycleView {
	views := []*ClickReserveCycleView{}
	for _, item := range items {
		views = append(views, ToClickReserveCycleView(item))
	}
	return views
}

func SumClickReserveCycleView(view *ClickReserveCycleView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedCost, nil
}

// ClickReserveCycleManager moves click reserve cycles through their life cycle and keeps a journal of what it
// did.
type ClickReserveCycleManager struct {
	Store     ClickReserveCycleStore
	Validator *ClickReserveCycleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClickReserveCycleEngine
}

func (c *ClickReserveCycleManager) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClickReserveCycleManager) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve cycle %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClickReserveCycleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *ClickReserveCycleManager) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("click reserve cycle %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClickReserveCycleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *ClickReserveCycleManager) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("click reserve cycle %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClickReserveCycleManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewClickReserveCycleManager(store ClickReserveCycleStore, clockValue clock.Clock, flagsValue *flags.Registry) *ClickReserveCycleManager {
	return &ClickReserveCycleManager{
		Store:     store,
		Validator: DefaultClickReserveCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClickReserveCycleEngine(flagsValue),
	}
}

// NormalizeClickReserveCycleCode puts a click reserve cycle code in its canonical CRC- form.
func NormalizeClickReserveCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CRC-") {
		return clean
	}
	return fmt.Sprintf("CRC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ClickReserveCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.54
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ClickReserveCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ClassifyClickReserveCycle names the band a click reserve cycle score falls in.
func ClassifyClickReserveCycle(score float64) string {
	if score < 4.6 {
		return "ok"
	}
	if score < 64.6 {
		return "high"
	}
	if score < 69.9 {
		return "elevated"
	}
	if score < 72.9 {
		return "low"
	}
	return "watch"
}
