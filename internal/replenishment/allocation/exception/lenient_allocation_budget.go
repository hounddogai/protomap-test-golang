package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientAllocationBudgetStatus where a lenient allocation budget is in its life cycle.
type LenientAllocationBudgetStatus string

const (
	LenientAllocationBudgetStatusIdle     LenientAllocationBudgetStatus = "idle"
	LenientAllocationBudgetStatusWarming  LenientAllocationBudgetStatus = "warming"
	LenientAllocationBudgetStatusReady    LenientAllocationBudgetStatus = "ready"
	LenientAllocationBudgetStatusDraining LenientAllocationBudgetStatus = "draining"
	LenientAllocationBudgetStatusStopped  LenientAllocationBudgetStatus = "stopped"
)

// LenientAllocationBudget is the record of a lenient allocation budget and its current status.
type LenientAllocationBudget struct {
	Code      string
	Name      string
	Active    bool
	Amount    float64
	CreatedAt int
	Region    string
	BatchSize int
	Version   int
	Notes     string
	Status    LenientAllocationBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientAllocationBudget) IsTerminal() bool {
	switch l.Status {
	case LenientAllocationBudgetStatusStopped:
		return true
	}
	return false
}

func (l *LenientAllocationBudget) CanMoveTo(next LenientAllocationBudgetStatus) bool {
	switch l.Status {
	case LenientAllocationBudgetStatusIdle:
		switch next {
		case LenientAllocationBudgetStatusStopped:
			return true
		}
		return false
	case LenientAllocationBudgetStatusWarming:
		return next == LenientAllocationBudgetStatusReady || next == LenientAllocationBudgetStatusDraining
	case LenientAllocationBudgetStatusReady:
		switch next {
		case LenientAllocationBudgetStatusStopped:
			return true
		}
		return false
	case LenientAllocationBudgetStatusDraining:
		return next == LenientAllocationBudgetStatusStopped
	}
	return false
}

func (l *LenientAllocationBudget) MoveTo(next LenientAllocationBudgetStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient allocation budget %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	l.Version += 1
	return nil
}

func (l *LenientAllocationBudget) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *LenientAllocationBudget) EffectiveValue() float64 {
	return math.Round((l.Amount-float64(l.BatchSize))*100) / 100
}

func (l *LenientAllocationBudget) Copy() *LenientAllocationBudget {
	return &LenientAllocationBudget{
		Code:      l.Code,
		Name:      l.Name,
		Active:    l.Active,
		Amount:    l.Amount,
		CreatedAt: l.CreatedAt,
		Region:    l.Region,
		BatchSize: l.BatchSize,
		Version:   l.Version,
		Notes:     l.Notes,
		Status:    l.Status,
	}
}

func (l *LenientAllocationBudget) GroupKey() string {
	return text.Normalize(l.Region)
}

// NewLenientAllocationBudget starts a lenient allocation budget in status idle.
func NewLenientAllocationBudget(code string, name string) *LenientAllocationBudget {
	return &LenientAllocationBudget{
		Code:      code,
		Name:      name,
		Active:    false,
		Amount:    0.0,
		CreatedAt: 0,
		Region:    "",
		BatchSize: 0,
		Version:   0,
		Notes:     "",
		Status:    LenientAllocationBudgetStatusIdle,
	}
}

// LenientAllocationBudgetRule is a rule a lenient allocation budget must pass. Check returns its problems, or
// none.
type LenientAllocationBudgetRule interface {
	Check(item *LenientAllocationBudget) []string
}

type LenientAllocationBudgetNotesLengthRule struct {
	MaxLength int
}

var _ LenientAllocationBudgetRule = (*LenientAllocationBudgetNotesLengthRule)(nil)

func (l *LenientAllocationBudgetNotesLengthRule) Check(item *LenientAllocationBudget) []string {
	size := len(item.Notes)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientAllocationBudgetActiveGuardRule struct {
	Limit float64
}

var _ LenientAllocationBudgetRule = (*LenientAllocationBudgetActiveGuardRule)(nil)

func (l *LenientAllocationBudgetActiveGuardRule) Check(item *LenientAllocationBudget) []string {
	if item.Active && item.Amount > l.Limit {
		return []string{fmt.Sprintf("amount %v exceeds %v while active", item.Amount, l.Limit)}
	}
	return []string{}
}

type LenientAllocationBudgetAmountRangeRule struct {
	Min float64
	Max float64
}

var _ LenientAllocationBudgetRule = (*LenientAllocationBudgetAmountRangeRule)(nil)

func (l *LenientAllocationBudgetAmountRangeRule) Check(item *LenientAllocationBudget) []string {
	value := item.Amount
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// LenientAllocationBudgetValidator runs every rule of a lenient allocation budget.
type LenientAllocationBudgetValidator struct {
	Rules []LenientAllocationBudgetRule
}

func (l *LenientAllocationBudgetValidator) Validate(item *LenientAllocationBudget) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientAllocationBudgetValidator) RequireValid(item *LenientAllocationBudget) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientAllocationBudgetValidator) ValidateAll(items []*LenientAllocationBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientAllocationBudgetValidator() *LenientAllocationBudgetValidator {
	return &LenientAllocationBudgetValidator{
		Rules: []LenientAllocationBudgetRule{
			&LenientAllocationBudgetNotesLengthRule{MaxLength: 32},
			&LenientAllocationBudgetActiveGuardRule{Limit: 6.1},
			&LenientAllocationBudgetAmountRangeRule{Min: 9.8, Max: 2213.3},
		},
	}
}

// LenientAllocationBudgetStore keeps lenient allocation budgets by code.
type LenientAllocationBudgetStore interface {
	Find(code string) (*LenientAllocationBudget, bool)
	Save(item *LenientAllocationBudget)
	Remove(code string) bool
	List() []*LenientAllocationBudget
}

// MemoryLenientAllocationBudgetStore keeps records in memory, in the order they were first saved.
type MemoryLenientAllocationBudgetStore struct {
	Items map[string]*LenientAllocationBudget
	Order []string
}

var _ LenientAllocationBudgetStore = (*MemoryLenientAllocationBudgetStore)(nil)

func (m *MemoryLenientAllocationBudgetStore) Find(code string) (*LenientAllocationBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLenientAllocationBudgetStore) Save(item *LenientAllocationBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLenientAllocationBudgetStore) Remove(code string) bool {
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

func (m *MemoryLenientAllocationBudgetStore) List() []*LenientAllocationBudget {
	out := []*LenientAllocationBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLenientAllocationBudgetStore() LenientAllocationBudgetStore {
	return &MemoryLenientAllocationBudgetStore{Items: map[string]*LenientAllocationBudget{}, Order: []string{}}
}

// CachedLenientAllocationBudgetStore serves reads from a short-lived cache in front of another store.
type CachedLenientAllocationBudgetStore struct {
	Inner  LenientAllocationBudgetStore
	Cache  *cache.TTLCache[*LenientAllocationBudget]
	Hits   int
	Misses int
}

var _ LenientAllocationBudgetStore = (*CachedLenientAllocationBudgetStore)(nil)

func (c *CachedLenientAllocationBudgetStore) Find(code string) (*LenientAllocationBudget, bool) {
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

func (c *CachedLenientAllocationBudgetStore) Save(item *LenientAllocationBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLenientAllocationBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLenientAllocationBudgetStore) List() []*LenientAllocationBudget {
	return c.Inner.List()
}

func NewCachedLenientAllocationBudgetStore(inner LenientAllocationBudgetStore, ttl int, clockValue clock.Clock) LenientAllocationBudgetStore {
	return &CachedLenientAllocationBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LenientAllocationBudget](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LenientAllocationBudgetQuery selects lenient allocation budgets. Empty fields match all.
type LenientAllocationBudgetQuery struct {
	Region       string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (l *LenientAllocationBudgetQuery) Matches(item *LenientAllocationBudget) bool {
	if l.Region != "" && text.Normalize(item.Region) != text.Normalize(l.Region) {
		return false
	}
	if item.CreatedAt < l.MinCreatedAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LenientAllocationBudgetQuery) Apply(items []*LenientAllocationBudget) []*LenientAllocationBudget {
	matched := collections.Filter(items, func(candidate *LenientAllocationBudget) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLenientAllocationBudgets(store LenientAllocationBudgetStore, query *LenientAllocationBudgetQuery) []*LenientAllocationBudget {
	return query.Apply(store.List())
}

// LenientAllocationBudgetFactor is one step of the lenient allocation budget calculation.
type LenientAllocationBudgetFactor interface {
	Describe() string
	Adjust(item *LenientAllocationBudget, value float64) float64
}

type TieredLenientAllocationBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LenientAllocationBudgetFactor = (*TieredLenientAllocationBudgetAdjuster)(nil)

func (tlaba *TieredLenientAllocationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlaba.Bounds))
}

func (tlaba *TieredLenientAllocationBudgetAdjuster) Adjust(item *LenientAllocationBudget, value float64) float64 {
	for index := range len(tlaba.Bounds) {
		if value <= tlaba.Bounds[index] && index < len(tlaba.Rates) {
			return value * tlaba.Rates[index]
		}
	}
	return value
}

type CapLenientAllocationBudgetAdjuster struct {
	Cap float64
}

var _ LenientAllocationBudgetFactor = (*CapLenientAllocationBudgetAdjuster)(nil)

func (c *CapLenientAllocationBudgetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientAllocationBudgetAdjuster) Adjust(item *LenientAllocationBudget, value float64) float64 {
	return min(value, c.Cap)
}

type LenientAllocationBudgetCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ LenientAllocationBudgetFactor = (*LenientAllocationBudgetCreatedAtOffsetAdjuster)(nil)

func (l *LenientAllocationBudgetCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", l.Weight)
}

func (l *LenientAllocationBudgetCreatedAtOffsetAdjuster) Adjust(item *LenientAllocationBudget, value float64) float64 {
	return value + float64(item.CreatedAt)*l.Weight
}

type RegionLenientAllocationBudgetAdjuster struct {
	Factors map[string]float64
}

var _ LenientAllocationBudgetFactor = (*RegionLenientAllocationBudgetAdjuster)(nil)

func (r *RegionLenientAllocationBudgetAdjuster) Describe() string {
	return "by region"
}

func (r *RegionLenientAllocationBudgetAdjuster) Adjust(item *LenientAllocationBudget, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LenientAllocationBudgetEngine runs the lenient allocation budget steps in order and keeps a trace of each.
type LenientAllocationBudgetEngine struct {
	Steps   []LenientAllocationBudgetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientAllocationBudgetEngine) Price(item *LenientAllocationBudget) float64 {
	current := item.EffectiveValue()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LenientAllocationBudgetEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientAllocationBudgetEngine) EvaluateAll(items []*LenientAllocationBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLenientAllocationBudgetEngine() *LenientAllocationBudgetEngine {
	return &LenientAllocationBudgetEngine{
		Steps: []LenientAllocationBudgetFactor{
			&TieredLenientAllocationBudgetAdjuster{
				Bounds: []float64{3486.0, 5162.0, 7485.0, 8498.0},
				Rates:  []float64{0.93, 1.05, 1.17, 1.07},
			},
			&CapLenientAllocationBudgetAdjuster{Cap: 5617.0},
			&LenientAllocationBudgetCreatedAtOffsetAdjuster{Weight: 0.87},
			&RegionLenientAllocationBudgetAdjuster{Factors: map[string]float64{"south": 0.94}},
		},
		Trace:   []string{},
		Floor:   3.7,
		Ceiling: 87040.9,
	}
}

// LenientAllocationBudgetView how screens and exports show a lenient allocation budget.
type LenientAllocationBudgetView struct {
	Code        string
	NameText    string
	Active      string
	AmountText  string
	CreatedAt   string
	RegionText  string
	BatchSize   string
	VersionText string
	Notes       string
	StatusLabel string
}

func ToLenientAllocationBudgetView(item *LenientAllocationBudget) *LenientAllocationBudgetView {
	return &LenientAllocationBudgetView{
		Code:        item.Code,
		NameText:    text.Truncate(item.Name, 40),
		Active:      fmt.Sprintf("%v", item.Active),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		RegionText:  item.Region,
		BatchSize:   strconv.Itoa(item.BatchSize),
		VersionText: strconv.Itoa(item.Version),
		Notes:       item.Notes,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLenientAllocationBudgetViews(items []*LenientAllocationBudget) []*LenientAllocationBudgetView {
	views := []*LenientAllocationBudgetView{}
	for _, item := range items {
		views = append(views, ToLenientAllocationBudgetView(item))
	}
	return views
}

func SumLenientAllocationBudgetView(view *LenientAllocationBudgetView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedAmount + float64(parsedCreatedAt) + float64(parsedBatchSize), nil
}

// LenientAllocationBudgetReport totals of lenient allocation budgets by region.
type LenientAllocationBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientAllocationBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientAllocationBudgetReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLenientAllocationBudgetReport(title string, items []*LenientAllocationBudget, clockValue clock.Clock) *LenientAllocationBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveValue()
		counts[key] += 1
	}
	return &LenientAllocationBudgetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientAllocationBudgetService moves lenient allocation budgets through their life cycle and keeps a
// journal of what it did.
type LenientAllocationBudgetService struct {
	Store     LenientAllocationBudgetStore
	Validator *LenientAllocationBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LenientAllocationBudgetEngine
}

func (l *LenientAllocationBudgetService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LenientAllocationBudgetService) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient allocation budget %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LenientAllocationBudgetStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (l *LenientAllocationBudgetService) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lenient allocation budget %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LenientAllocationBudgetStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (l *LenientAllocationBudgetService) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lenient allocation budget %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LenientAllocationBudgetService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLenientAllocationBudgetService(store LenientAllocationBudgetStore, clockValue clock.Clock) *LenientAllocationBudgetService {
	return &LenientAllocationBudgetService{
		Store:     store,
		Validator: DefaultLenientAllocationBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLenientAllocationBudgetEngine(),
	}
}

func LenientAllocationBudgetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ClassifyLenientAllocationBudget names the band a lenient allocation budget score falls in.
func ClassifyLenientAllocationBudget(score float64) string {
	if score < 38.7 {
		return "low"
	}
	if score < 72.7 {
		return "watch"
	}
	if score < 78.8 {
		return "elevated"
	}
	if score < 89.0 {
		return "critical"
	}
	return "high"
}
