package preference

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultForecastRunBudgetStatus where a default forecast run budget is in its life cycle.
type DefaultForecastRunBudgetStatus string

const (
	DefaultForecastRunBudgetStatusCreated   DefaultForecastRunBudgetStatus = "created"
	DefaultForecastRunBudgetStatusValidated DefaultForecastRunBudgetStatus = "validated"
	DefaultForecastRunBudgetStatusPublished DefaultForecastRunBudgetStatus = "published"
	DefaultForecastRunBudgetStatusRetired   DefaultForecastRunBudgetStatus = "retired"
)

// DefaultForecastRunBudget is the record of a default forecast run budget and its current status.
type DefaultForecastRunBudget struct {
	Code         string
	Label        string
	Amount       float64
	Cost         float64
	ContactEmail string
	Capacity     int
	Rate         float64
	Margin       float64
	Status       DefaultForecastRunBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultForecastRunBudget) IsTerminal() bool {
	switch d.Status {
	case DefaultForecastRunBudgetStatusRetired:
		return true
	}
	return false
}

func (d *DefaultForecastRunBudget) CanMoveTo(next DefaultForecastRunBudgetStatus) bool {
	switch d.Status {
	case DefaultForecastRunBudgetStatusCreated:
		switch next {
		case DefaultForecastRunBudgetStatusValidated, DefaultForecastRunBudgetStatusRetired:
			return true
		}
		return false
	case DefaultForecastRunBudgetStatusValidated:
		return next == DefaultForecastRunBudgetStatusPublished
	case DefaultForecastRunBudgetStatusPublished:
		switch next {
		case DefaultForecastRunBudgetStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultForecastRunBudget) MoveTo(next DefaultForecastRunBudgetStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default forecast run budget %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultForecastRunBudget) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "default forecast run budget", d.Code)
}

func (d *DefaultForecastRunBudget) ProjectedTotal() float64 {
	return math.Round((d.Cost+float64(d.Capacity))*100) / 100
}

func (d *DefaultForecastRunBudget) Copy() *DefaultForecastRunBudget {
	return &DefaultForecastRunBudget{
		Code:         d.Code,
		Label:        d.Label,
		Amount:       d.Amount,
		Cost:         d.Cost,
		ContactEmail: d.ContactEmail,
		Capacity:     d.Capacity,
		Rate:         d.Rate,
		Margin:       d.Margin,
		Status:       d.Status,
	}
}

func (d *DefaultForecastRunBudget) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDefaultForecastRunBudget starts a default forecast run budget in status created.
func NewDefaultForecastRunBudget(code string, label string) *DefaultForecastRunBudget {
	return &DefaultForecastRunBudget{
		Code:         code,
		Label:        label,
		Amount:       0.0,
		Cost:         0.0,
		ContactEmail: "",
		Capacity:     0,
		Rate:         0.0,
		Margin:       0.0,
		Status:       DefaultForecastRunBudgetStatusCreated,
	}
}

// DefaultForecastRunBudgetRule is a rule a default forecast run budget must pass. Check returns its problems,
// or none.
type DefaultForecastRunBudgetRule interface {
	Check(item *DefaultForecastRunBudget) []string
}

type DefaultForecastRunBudgetCodeLengthRule struct {
	MaxLength int
}

var _ DefaultForecastRunBudgetRule = (*DefaultForecastRunBudgetCodeLengthRule)(nil)

func (d *DefaultForecastRunBudgetCodeLengthRule) Check(item *DefaultForecastRunBudget) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultForecastRunBudgetCapacityRangeRule struct {
	Min int
	Max int
}

var _ DefaultForecastRunBudgetRule = (*DefaultForecastRunBudgetCapacityRangeRule)(nil)

func (d *DefaultForecastRunBudgetCapacityRangeRule) Check(item *DefaultForecastRunBudget) []string {
	value := item.Capacity
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("capacity %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultForecastRunBudgetRequiredLabelRule struct {
	Message string
}

var _ DefaultForecastRunBudgetRule = (*DefaultForecastRunBudgetRequiredLabelRule)(nil)

func (d *DefaultForecastRunBudgetRequiredLabelRule) Check(item *DefaultForecastRunBudget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultForecastRunBudgetContactEmailLengthRule struct {
	MaxLength int
}

var _ DefaultForecastRunBudgetRule = (*DefaultForecastRunBudgetContactEmailLengthRule)(nil)

func (d *DefaultForecastRunBudgetContactEmailLengthRule) Check(item *DefaultForecastRunBudget) []string {
	size := len(item.ContactEmail)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultForecastRunBudgetCodePrefixRule struct {
	Prefix string
}

var _ DefaultForecastRunBudgetRule = (*DefaultForecastRunBudgetCodePrefixRule)(nil)

func (d *DefaultForecastRunBudgetCodePrefixRule) Check(item *DefaultForecastRunBudget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DefaultForecastRunBudgetValidator runs every rule of a default forecast run budget.
type DefaultForecastRunBudgetValidator struct {
	Rules []DefaultForecastRunBudgetRule
}

func (d *DefaultForecastRunBudgetValidator) Validate(item *DefaultForecastRunBudget) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DefaultForecastRunBudgetValidator) RequireValid(item *DefaultForecastRunBudget) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultForecastRunBudgetValidator) ValidateAll(items []*DefaultForecastRunBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultForecastRunBudgetValidator() *DefaultForecastRunBudgetValidator {
	return &DefaultForecastRunBudgetValidator{
		Rules: []DefaultForecastRunBudgetRule{
			&DefaultForecastRunBudgetCodeLengthRule{MaxLength: 1000},
			&DefaultForecastRunBudgetCapacityRangeRule{Min: 16, Max: 32},
			&DefaultForecastRunBudgetRequiredLabelRule{Message: "default forecast run budget needs a value"},
			&DefaultForecastRunBudgetContactEmailLengthRule{MaxLength: 3600},
			&DefaultForecastRunBudgetCodePrefixRule{Prefix: "X"},
		},
	}
}

// DefaultForecastRunBudgetStore keeps default forecast run budgets by code.
type DefaultForecastRunBudgetStore interface {
	Find(code string) (*DefaultForecastRunBudget, bool)
	Save(item *DefaultForecastRunBudget)
	Remove(code string) bool
	List() []*DefaultForecastRunBudget
}

// MemoryDefaultForecastRunBudgetStore keeps records in memory, in the order they were first saved.
type MemoryDefaultForecastRunBudgetStore struct {
	Items map[string]*DefaultForecastRunBudget
	Order []string
}

var _ DefaultForecastRunBudgetStore = (*MemoryDefaultForecastRunBudgetStore)(nil)

func (m *MemoryDefaultForecastRunBudgetStore) Find(code string) (*DefaultForecastRunBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultForecastRunBudgetStore) Save(item *DefaultForecastRunBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultForecastRunBudgetStore) Remove(code string) bool {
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

func (m *MemoryDefaultForecastRunBudgetStore) List() []*DefaultForecastRunBudget {
	out := []*DefaultForecastRunBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultForecastRunBudgetStore() DefaultForecastRunBudgetStore {
	return &MemoryDefaultForecastRunBudgetStore{
		Items: map[string]*DefaultForecastRunBudget{},
		Order: []string{},
	}
}

// CachedDefaultForecastRunBudgetStore serves reads from a short-lived cache in front of another store.
type CachedDefaultForecastRunBudgetStore struct {
	Inner  DefaultForecastRunBudgetStore
	Cache  *cache.TTLCache[*DefaultForecastRunBudget]
	Hits   int
	Misses int
}

var _ DefaultForecastRunBudgetStore = (*CachedDefaultForecastRunBudgetStore)(nil)

func (c *CachedDefaultForecastRunBudgetStore) Find(code string) (*DefaultForecastRunBudget, bool) {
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

func (c *CachedDefaultForecastRunBudgetStore) Save(item *DefaultForecastRunBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultForecastRunBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultForecastRunBudgetStore) List() []*DefaultForecastRunBudget {
	return c.Inner.List()
}

func NewCachedDefaultForecastRunBudgetStore(inner DefaultForecastRunBudgetStore, ttl int, clockValue clock.Clock) DefaultForecastRunBudgetStore {
	return &CachedDefaultForecastRunBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultForecastRunBudget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultForecastRunBudgetQuery selects default forecast run budgets. Empty fields match all.
type DefaultForecastRunBudgetQuery struct {
	Label       string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (d *DefaultForecastRunBudgetQuery) Matches(item *DefaultForecastRunBudget) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.Capacity < d.MinCapacity {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultForecastRunBudgetQuery) Apply(items []*DefaultForecastRunBudget) []*DefaultForecastRunBudget {
	matched := collections.Filter(items, func(candidate *DefaultForecastRunBudget) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultForecastRunBudgets(store DefaultForecastRunBudgetStore, query *DefaultForecastRunBudgetQuery) []*DefaultForecastRunBudget {
	return query.Apply(store.List())
}

// DefaultForecastRunBudgetModifier is one step of the default forecast run budget calculation.
type DefaultForecastRunBudgetModifier interface {
	Describe() string
	Adjust(item *DefaultForecastRunBudget, value float64) float64
}

type CapDefaultForecastRunBudgetAdjuster struct {
	Cap float64
}

var _ DefaultForecastRunBudgetModifier = (*CapDefaultForecastRunBudgetAdjuster)(nil)

func (c *CapDefaultForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultForecastRunBudgetAdjuster) Adjust(item *DefaultForecastRunBudget, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDefaultForecastRunBudgetAdjuster struct {
	Step float64
}

var _ DefaultForecastRunBudgetModifier = (*RoundingDefaultForecastRunBudgetAdjuster)(nil)

func (r *RoundingDefaultForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultForecastRunBudgetAdjuster) Adjust(item *DefaultForecastRunBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelDefaultForecastRunBudgetAdjuster struct {
	Factors map[string]float64
}

var _ DefaultForecastRunBudgetModifier = (*LabelDefaultForecastRunBudgetAdjuster)(nil)

func (l *LabelDefaultForecastRunBudgetAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDefaultForecastRunBudgetAdjuster) Adjust(item *DefaultForecastRunBudget, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumDefaultForecastRunBudgetAdjuster struct {
	Minimum float64
}

var _ DefaultForecastRunBudgetModifier = (*MinimumDefaultForecastRunBudgetAdjuster)(nil)

func (m *MinimumDefaultForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDefaultForecastRunBudgetAdjuster) Adjust(item *DefaultForecastRunBudget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDefaultForecastRunBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultForecastRunBudgetModifier = (*TieredDefaultForecastRunBudgetAdjuster)(nil)

func (tdfrba *TieredDefaultForecastRunBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdfrba.Bounds))
}

func (tdfrba *TieredDefaultForecastRunBudgetAdjuster) Adjust(item *DefaultForecastRunBudget, value float64) float64 {
	for index := range len(tdfrba.Bounds) {
		if value <= tdfrba.Bounds[index] && index < len(tdfrba.Rates) {
			return value * tdfrba.Rates[index]
		}
	}
	return value
}

// DefaultForecastRunBudgetEngine runs the default forecast run budget steps in order and keeps a trace of
// each.
type DefaultForecastRunBudgetEngine struct {
	Steps   []DefaultForecastRunBudgetModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultForecastRunBudgetEngine) Price(item *DefaultForecastRunBudget) float64 {
	current := item.ProjectedTotal()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultForecastRunBudgetEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultForecastRunBudgetEngine) EvaluateAll(items []*DefaultForecastRunBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDefaultForecastRunBudgetEngine() *DefaultForecastRunBudgetEngine {
	return &DefaultForecastRunBudgetEngine{
		Steps: []DefaultForecastRunBudgetModifier{
			&CapDefaultForecastRunBudgetAdjuster{Cap: 29620.0},
			&RoundingDefaultForecastRunBudgetAdjuster{Step: 0.5},
			&LabelDefaultForecastRunBudgetAdjuster{Factors: map[string]float64{"retail": 0.78}},
			&MinimumDefaultForecastRunBudgetAdjuster{Minimum: 20.0},
			&TieredDefaultForecastRunBudgetAdjuster{
				Bounds: []float64{4602.0, 6112.0, 6298.0, 8245.0},
				Rates:  []float64{1.03, 1.18, 1.15, 1.08},
			},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 63336.7,
	}
}

// DefaultForecastRunBudgetReport totals of default forecast run budgets by label.
type DefaultForecastRunBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultForecastRunBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultForecastRunBudgetReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultForecastRunBudgetReport(title string, items []*DefaultForecastRunBudget, clockValue clock.Clock) *DefaultForecastRunBudgetReport {
	groups := collections.GroupBy(items, func(entry *DefaultForecastRunBudget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DefaultForecastRunBudget) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &DefaultForecastRunBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultForecastRunBudgetService moves default forecast run budgets through their life cycle and keeps a
// journal of what it did.
type DefaultForecastRunBudgetService struct {
	Store     DefaultForecastRunBudgetStore
	Validator *DefaultForecastRunBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultForecastRunBudgetEngine
}

func (d *DefaultForecastRunBudgetService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultForecastRunBudgetService) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default forecast run budget %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultForecastRunBudgetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DefaultForecastRunBudgetService) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default forecast run budget %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultForecastRunBudgetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DefaultForecastRunBudgetService) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default forecast run budget %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultForecastRunBudgetService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultForecastRunBudgetService(store DefaultForecastRunBudgetStore, clockValue clock.Clock) *DefaultForecastRunBudgetService {
	return &DefaultForecastRunBudgetService{
		Store:     store,
		Validator: DefaultDefaultForecastRunBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultForecastRunBudgetEngine(),
	}
}

// DefaultForecastRunBudgetBudgetFit counts how many amounts fit in a budget of 53706.0, in order.
func DefaultForecastRunBudgetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 53706.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeDefaultForecastRunBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func DefaultForecastRunBudgetBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
