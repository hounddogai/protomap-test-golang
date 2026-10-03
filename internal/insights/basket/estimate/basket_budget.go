package estimate

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketBudgetStatus where a basket budget is in its life cycle.
type BasketBudgetStatus string

const (
	BasketBudgetStatusDraft     BasketBudgetStatus = "draft"
	BasketBudgetStatusPending   BasketBudgetStatus = "pending"
	BasketBudgetStatusActive    BasketBudgetStatus = "active"
	BasketBudgetStatusSuspended BasketBudgetStatus = "suspended"
	BasketBudgetStatusClosed    BasketBudgetStatus = "closed"
)

// BasketBudget is the record of a basket budget and its current status.
type BasketBudget struct {
	Code      string
	Label     string
	EndsAt    int
	Maximum   float64
	Revision  int
	Currency  string
	BatchSize int
	Aisle     string
	Status    BasketBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketBudget) IsTerminal() bool {
	switch b.Status {
	case BasketBudgetStatusClosed:
		return true
	}
	return false
}

func (b *BasketBudget) CanMoveTo(next BasketBudgetStatus) bool {
	switch b.Status {
	case BasketBudgetStatusDraft:
		switch next {
		case BasketBudgetStatusSuspended, BasketBudgetStatusClosed:
			return true
		}
		return false
	case BasketBudgetStatusPending:
		switch next {
		case BasketBudgetStatusActive, BasketBudgetStatusClosed:
			return true
		}
		return false
	case BasketBudgetStatusActive:
		return next == BasketBudgetStatusClosed
	case BasketBudgetStatusSuspended:
		return next == BasketBudgetStatusClosed
	}
	return false
}

func (b *BasketBudget) MoveTo(next BasketBudgetStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket budget %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.EndsAt = int(time.Now().Unix())
	b.Revision += 1
	return nil
}

func (b *BasketBudget) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Label)
}

func (b *BasketBudget) AdjustedValue() float64 {
	return math.Round((b.Maximum+float64(b.EndsAt))*100) / 100
}

func (b *BasketBudget) Copy() *BasketBudget {
	return &BasketBudget{
		Code:      b.Code,
		Label:     b.Label,
		EndsAt:    b.EndsAt,
		Maximum:   b.Maximum,
		Revision:  b.Revision,
		Currency:  b.Currency,
		BatchSize: b.BatchSize,
		Aisle:     b.Aisle,
		Status:    b.Status,
	}
}

func (b *BasketBudget) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBasketBudget starts a basket budget in status draft.
func NewBasketBudget(code string, label string) *BasketBudget {
	return &BasketBudget{
		Code:      code,
		Label:     label,
		EndsAt:    0,
		Maximum:   0.0,
		Revision:  0,
		Currency:  "",
		BatchSize: 0,
		Aisle:     "",
		Status:    BasketBudgetStatusDraft,
	}
}

// BasketBudgetRule is a rule a basket budget must pass. Check returns its problems, or none.
type BasketBudgetRule interface {
	Check(item *BasketBudget) []string
}

type BasketBudgetRequiredCurrencyRule struct {
	Message string
}

var _ BasketBudgetRule = (*BasketBudgetRequiredCurrencyRule)(nil)

func (b *BasketBudgetRequiredCurrencyRule) Check(item *BasketBudget) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketBudgetLabelLengthRule struct {
	MaxLength int
}

var _ BasketBudgetRule = (*BasketBudgetLabelLengthRule)(nil)

func (b *BasketBudgetLabelLengthRule) Check(item *BasketBudget) []string {
	size := len(item.Label)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketBudgetBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ BasketBudgetRule = (*BasketBudgetBatchSizeRangeRule)(nil)

func (b *BasketBudgetBatchSizeRangeRule) Check(item *BasketBudget) []string {
	value := item.BatchSize
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

// BasketBudgetValidator runs every rule of a basket budget.
type BasketBudgetValidator struct {
	Rules []BasketBudgetRule
}

func (b *BasketBudgetValidator) Validate(item *BasketBudget) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketBudgetValidator) RequireValid(item *BasketBudget) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketBudgetValidator) ValidateAll(items []*BasketBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketBudgetValidator() *BasketBudgetValidator {
	return &BasketBudgetValidator{
		Rules: []BasketBudgetRule{
			&BasketBudgetRequiredCurrencyRule{Message: "basket budget needs a value"},
			&BasketBudgetLabelLengthRule{MaxLength: 86400},
			&BasketBudgetBatchSizeRangeRule{Min: 16, Max: 64},
		},
	}
}

// BasketBudgetStore keeps basket budgets by code.
type BasketBudgetStore interface {
	Find(code string) (*BasketBudget, bool)
	Save(item *BasketBudget)
	Remove(code string) bool
	List() []*BasketBudget
}

// MemoryBasketBudgetStore keeps records in memory, in the order they were first saved.
type MemoryBasketBudgetStore struct {
	Items map[string]*BasketBudget
	Order []string
}

var _ BasketBudgetStore = (*MemoryBasketBudgetStore)(nil)

func (m *MemoryBasketBudgetStore) Find(code string) (*BasketBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketBudgetStore) Save(item *BasketBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketBudgetStore) Remove(code string) bool {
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

func (m *MemoryBasketBudgetStore) List() []*BasketBudget {
	out := []*BasketBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketBudgetStore() BasketBudgetStore {
	return &MemoryBasketBudgetStore{Items: map[string]*BasketBudget{}, Order: []string{}}
}

// CachedBasketBudgetStore serves reads from a short-lived cache in front of another store.
type CachedBasketBudgetStore struct {
	Inner  BasketBudgetStore
	Cache  *cache.TTLCache[*BasketBudget]
	Hits   int
	Misses int
}

var _ BasketBudgetStore = (*CachedBasketBudgetStore)(nil)

func (c *CachedBasketBudgetStore) Find(code string) (*BasketBudget, bool) {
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

func (c *CachedBasketBudgetStore) Save(item *BasketBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketBudgetStore) List() []*BasketBudget {
	return c.Inner.List()
}

func NewCachedBasketBudgetStore(inner BasketBudgetStore, ttl int, clockValue clock.Clock) BasketBudgetStore {
	return &CachedBasketBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketBudget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketBudgetQuery selects basket budgets. Empty fields match all.
type BasketBudgetQuery struct {
	Label      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (b *BasketBudgetQuery) Matches(item *BasketBudget) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.Maximum < b.MinMaximum {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketBudgetQuery) Apply(items []*BasketBudget) []*BasketBudget {
	matched := collections.Filter(items, func(candidate *BasketBudget) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketBudgets(store BasketBudgetStore, query *BasketBudgetQuery) []*BasketBudget {
	return query.Apply(store.List())
}

// BasketBudgetAdjuster is one step of the basket budget calculation.
type BasketBudgetAdjuster interface {
	Describe() string
	Adjust(item *BasketBudget, value float64) float64
}

type BasketBudgetMaximumOffsetAdjuster struct {
	Weight float64
}

var _ BasketBudgetAdjuster = (*BasketBudgetMaximumOffsetAdjuster)(nil)

func (b *BasketBudgetMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", b.Weight)
}

func (b *BasketBudgetMaximumOffsetAdjuster) Adjust(item *BasketBudget, value float64) float64 {
	return value + item.Maximum*b.Weight
}

type RoundingBasketBudgetAdjuster struct {
	Step float64
}

var _ BasketBudgetAdjuster = (*RoundingBasketBudgetAdjuster)(nil)

func (r *RoundingBasketBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingBasketBudgetAdjuster) Adjust(item *BasketBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapBasketBudgetAdjuster struct {
	Cap float64
}

var _ BasketBudgetAdjuster = (*CapBasketBudgetAdjuster)(nil)

func (c *CapBasketBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapBasketBudgetAdjuster) Adjust(item *BasketBudget, value float64) float64 {
	return min(value, c.Cap)
}

type PercentBasketBudgetAdjuster struct {
	Percent float64
}

var _ BasketBudgetAdjuster = (*PercentBasketBudgetAdjuster)(nil)

func (p *PercentBasketBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketBudgetAdjuster) Adjust(item *BasketBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredBasketBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ BasketBudgetAdjuster = (*TieredBasketBudgetAdjuster)(nil)

func (tbba *TieredBasketBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tbba.Bounds))
}

func (tbba *TieredBasketBudgetAdjuster) Adjust(item *BasketBudget, value float64) float64 {
	for index := range len(tbba.Bounds) {
		if value <= tbba.Bounds[index] && index < len(tbba.Rates) {
			return value * tbba.Rates[index]
		}
	}
	return value
}

type MinimumBasketBudgetAdjuster struct {
	Minimum float64
}

var _ BasketBudgetAdjuster = (*MinimumBasketBudgetAdjuster)(nil)

func (m *MinimumBasketBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketBudgetAdjuster) Adjust(item *BasketBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// BasketBudgetEngine runs the basket budget steps in order and keeps a trace of each.
type BasketBudgetEngine struct {
	Steps   []BasketBudgetAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketBudgetEngine) Evaluate(item *BasketBudget) float64 {
	current := item.AdjustedValue()
	b.Trace = []string{}
	for _, step := range b.Steps {
		next := step.Adjust(item, current)
		b.Trace = append(b.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, b.Floor, b.Ceiling)
}

func (b *BasketBudgetEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketBudgetEngine) EvaluateAll(items []*BasketBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Evaluate(item)
	}
	return results
}

func DefaultBasketBudgetEngine() *BasketBudgetEngine {
	return &BasketBudgetEngine{
		Steps: []BasketBudgetAdjuster{
			&BasketBudgetMaximumOffsetAdjuster{Weight: 1.12},
			&RoundingBasketBudgetAdjuster{Step: 0.25},
			&CapBasketBudgetAdjuster{Cap: 22972.0},
			&PercentBasketBudgetAdjuster{Percent: -15.3},
			&TieredBasketBudgetAdjuster{
				Bounds: []float64{2391.0, 4052.0, 6434.0, 6754.0},
				Rates:  []float64{0.97, 1.1, 0.89, 1.13},
			},
			&MinimumBasketBudgetAdjuster{Minimum: 11.5},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 97750.7,
	}
}

// BasketBudgetView how screens and exports show a basket budget.
type BasketBudgetView struct {
	Code        string
	Label       string
	EndsAtText  string
	Maximum     string
	Revision    string
	Currency    string
	BatchSize   string
	Aisle       string
	StatusLabel string
}

func ToBasketBudgetView(item *BasketBudget) *BasketBudgetView {
	return &BasketBudgetView{
		Code:        item.Code,
		Label:       item.Label,
		EndsAtText:  strconv.Itoa(item.EndsAt),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Revision:    strconv.Itoa(item.Revision),
		Currency:    text.Truncate(item.Currency, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		Aisle:       item.Aisle,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBasketBudgetViews(items []*BasketBudget) []*BasketBudgetView {
	views := []*BasketBudgetView{}
	for _, item := range items {
		views = append(views, ToBasketBudgetView(item))
	}
	return views
}

func SumBasketBudgetView(view *BasketBudgetView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedEndsAt) + parsedMaximum + float64(parsedRevision), nil
}

// BasketBudgetReport totals of basket budgets by label.
type BasketBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketBudgetReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketBudgetReport(title string, items []*BasketBudget, clockValue clock.Clock) *BasketBudgetReport {
	groups := collections.GroupBy(items, func(entry *BasketBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BasketBudget) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &BasketBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BasketBudgetDesk moves basket budgets through their life cycle and keeps a journal of what it did.
type BasketBudgetDesk struct {
	Store     BasketBudgetStore
	Validator *BasketBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketBudgetEngine
}

func (b *BasketBudgetDesk) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketBudgetDesk) Start(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket budget %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketBudgetStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (b *BasketBudgetDesk) Close(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket budget %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketBudgetStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (b *BasketBudgetDesk) Quote(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket budget %v not found", code)
	}
	result := b.Engine.Evaluate(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketBudgetDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketBudgetDesk(store BasketBudgetStore, clockValue clock.Clock) *BasketBudgetDesk {
	return &BasketBudgetDesk{
		Store:     store,
		Validator: DefaultBasketBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketBudgetEngine(),
	}
}

// ProbeBasketBudget runs the default retry policy against a probe that succeeds late.
func ProbeBasketBudget() int {
	policy := retry.DefaultPolicy("basket-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// BasketBudgetBudgetFit counts how many amounts fit in a budget of 84915.0, in order.
func BasketBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84915.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BasketBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
