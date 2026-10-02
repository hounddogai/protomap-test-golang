package entry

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerOverrideStatus where a cash drawer override is in its life cycle.
type CashDrawerOverrideStatus string

const (
	CashDrawerOverrideStatusPlanned    CashDrawerOverrideStatus = "planned"
	CashDrawerOverrideStatusScheduled  CashDrawerOverrideStatus = "scheduled"
	CashDrawerOverrideStatusInProgress CashDrawerOverrideStatus = "in_progress"
	CashDrawerOverrideStatusCompleted  CashDrawerOverrideStatus = "completed"
	CashDrawerOverrideStatusCancelled  CashDrawerOverrideStatus = "cancelled"
)

// CashDrawerOverride is the record of a cash drawer override and its current status.
type CashDrawerOverride struct {
	Code     string
	Label    string
	Unit     string
	Priority int
	Cost     float64
	Aisle    string
	Amount   float64
	Status   CashDrawerOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerOverride) IsTerminal() bool {
	switch c.Status {
	case CashDrawerOverrideStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerOverride) CanMoveTo(next CashDrawerOverrideStatus) bool {
	switch c.Status {
	case CashDrawerOverrideStatusPlanned:
		return next == CashDrawerOverrideStatusInProgress
	case CashDrawerOverrideStatusScheduled:
		switch next {
		case CashDrawerOverrideStatusCompleted:
			return true
		}
		return false
	case CashDrawerOverrideStatusInProgress:
		switch next {
		case CashDrawerOverrideStatusCancelled:
			return true
		}
		return false
	case CashDrawerOverrideStatusCompleted:
		return next == CashDrawerOverrideStatusCancelled
	}
	return false
}

func (c *CashDrawerOverride) MoveTo(next CashDrawerOverrideStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer override %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerOverride) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cash drawer override", c.Code)
}

func (c *CashDrawerOverride) NetExposure() float64 {
	return math.Round((float64(c.Priority)-c.Cost)*100) / 100
}

func (c *CashDrawerOverride) Copy() *CashDrawerOverride {
	return &CashDrawerOverride{
		Code:     c.Code,
		Label:    c.Label,
		Unit:     c.Unit,
		Priority: c.Priority,
		Cost:     c.Cost,
		Aisle:    c.Aisle,
		Amount:   c.Amount,
		Status:   c.Status,
	}
}

func (c *CashDrawerOverride) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCashDrawerOverride starts a cash drawer override in status planned.
func NewCashDrawerOverride(code string, label string) *CashDrawerOverride {
	return &CashDrawerOverride{
		Code:     code,
		Label:    label,
		Unit:     "",
		Priority: 0,
		Cost:     0.0,
		Aisle:    "",
		Amount:   0.0,
		Status:   CashDrawerOverrideStatusPlanned,
	}
}

// CashDrawerOverrideRule is a rule a cash drawer override must pass. Check returns its problems, or none.
type CashDrawerOverrideRule interface {
	Check(item *CashDrawerOverride) []string
}

type CashDrawerOverrideAisleLengthRule struct {
	MaxLength int
}

var _ CashDrawerOverrideRule = (*CashDrawerOverrideAisleLengthRule)(nil)

func (c *CashDrawerOverrideAisleLengthRule) Check(item *CashDrawerOverride) []string {
	size := len(item.Aisle)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerOverrideAllowedLabelRule struct {
	Allowed []string
}

var _ CashDrawerOverrideRule = (*CashDrawerOverrideAllowedLabelRule)(nil)

func (c *CashDrawerOverrideAllowedLabelRule) Check(item *CashDrawerOverride) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is duplicated", item.Label)}
	}
	return []string{}
}

type CashDrawerOverrideCodeLengthRule struct {
	MaxLength int
}

var _ CashDrawerOverrideRule = (*CashDrawerOverrideCodeLengthRule)(nil)

func (c *CashDrawerOverrideCodeLengthRule) Check(item *CashDrawerOverride) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerOverrideValidator runs every rule of a cash drawer override.
type CashDrawerOverrideValidator struct {
	Rules []CashDrawerOverrideRule
}

func (c *CashDrawerOverrideValidator) Validate(item *CashDrawerOverride) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerOverrideValidator) RequireValid(item *CashDrawerOverride) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerOverrideValidator) ValidateAll(items []*CashDrawerOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerOverrideValidator() *CashDrawerOverrideValidator {
	return &CashDrawerOverrideValidator{
		Rules: []CashDrawerOverrideRule{
			&CashDrawerOverrideAisleLengthRule{MaxLength: 86400},
			&CashDrawerOverrideAllowedLabelRule{Allowed: []string{"primary"}},
			&CashDrawerOverrideCodeLengthRule{MaxLength: 120},
		},
	}
}

// CashDrawerOverrideStore keeps cash drawer overrides by code.
type CashDrawerOverrideStore interface {
	Find(code string) (*CashDrawerOverride, bool)
	Save(item *CashDrawerOverride)
	Remove(code string) bool
	List() []*CashDrawerOverride
}

// MemoryCashDrawerOverrideStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerOverrideStore struct {
	Items map[string]*CashDrawerOverride
	Order []string
}

var _ CashDrawerOverrideStore = (*MemoryCashDrawerOverrideStore)(nil)

func (m *MemoryCashDrawerOverrideStore) Find(code string) (*CashDrawerOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerOverrideStore) Save(item *CashDrawerOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerOverrideStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerOverrideStore) List() []*CashDrawerOverride {
	out := []*CashDrawerOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerOverrideStore() CashDrawerOverrideStore {
	return &MemoryCashDrawerOverrideStore{Items: map[string]*CashDrawerOverride{}, Order: []string{}}
}

// CachedCashDrawerOverrideStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerOverrideStore struct {
	Inner  CashDrawerOverrideStore
	Cache  *cache.TTLCache[*CashDrawerOverride]
	Hits   int
	Misses int
}

var _ CashDrawerOverrideStore = (*CachedCashDrawerOverrideStore)(nil)

func (c *CachedCashDrawerOverrideStore) Find(code string) (*CashDrawerOverride, bool) {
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

func (c *CachedCashDrawerOverrideStore) Save(item *CashDrawerOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerOverrideStore) List() []*CashDrawerOverride {
	return c.Inner.List()
}

func NewCachedCashDrawerOverrideStore(inner CashDrawerOverrideStore, ttl int, clockValue clock.Clock) CashDrawerOverrideStore {
	return &CachedCashDrawerOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerOverride](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerOverrideQuery selects cash drawer overrides. Empty fields match all.
type CashDrawerOverrideQuery struct {
	Unit      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CashDrawerOverrideQuery) Matches(item *CashDrawerOverride) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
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

func (c *CashDrawerOverrideQuery) Apply(items []*CashDrawerOverride) []*CashDrawerOverride {
	matched := collections.Filter(items, func(candidate *CashDrawerOverride) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerOverrides(store CashDrawerOverrideStore, query *CashDrawerOverrideQuery) []*CashDrawerOverride {
	return query.Apply(store.List())
}

// CashDrawerOverrideFactor is one step of the cash drawer override calculation.
type CashDrawerOverrideFactor interface {
	Describe() string
	Adjust(item *CashDrawerOverride, value float64) float64
}

type TieredCashDrawerOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerOverrideFactor = (*TieredCashDrawerOverrideAdjuster)(nil)

func (tcdoa *TieredCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdoa.Bounds))
}

func (tcdoa *TieredCashDrawerOverrideAdjuster) Adjust(item *CashDrawerOverride, value float64) float64 {
	for index := range len(tcdoa.Bounds) {
		if value <= tcdoa.Bounds[index] && index < len(tcdoa.Rates) {
			return value * tcdoa.Rates[index]
		}
	}
	return value
}

type MinimumCashDrawerOverrideAdjuster struct {
	Minimum float64
}

var _ CashDrawerOverrideFactor = (*MinimumCashDrawerOverrideAdjuster)(nil)

func (m *MinimumCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerOverrideAdjuster) Adjust(item *CashDrawerOverride, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCashDrawerOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CashDrawerOverrideFactor = (*FlaggedCashDrawerOverrideAdjuster)(nil)

func (f *FlaggedCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCashDrawerOverrideAdjuster) Adjust(item *CashDrawerOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CashDrawerOverridePriorityOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerOverrideFactor = (*CashDrawerOverridePriorityOffsetAdjuster)(nil)

func (c *CashDrawerOverridePriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", c.Weight)
}

func (c *CashDrawerOverridePriorityOffsetAdjuster) Adjust(item *CashDrawerOverride, value float64) float64 {
	return value + float64(item.Priority)*c.Weight
}

type CapCashDrawerOverrideAdjuster struct {
	Cap float64
}

var _ CashDrawerOverrideFactor = (*CapCashDrawerOverrideAdjuster)(nil)

func (c *CapCashDrawerOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerOverrideAdjuster) Adjust(item *CashDrawerOverride, value float64) float64 {
	return min(value, c.Cap)
}

type UnitCashDrawerOverrideAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerOverrideFactor = (*UnitCashDrawerOverrideAdjuster)(nil)

func (u *UnitCashDrawerOverrideAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitCashDrawerOverrideAdjuster) Adjust(item *CashDrawerOverride, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CashDrawerOverrideEngine runs the cash drawer override steps in order and keeps a trace of each.
type CashDrawerOverrideEngine struct {
	Steps   []CashDrawerOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerOverrideEngine) Compute(item *CashDrawerOverride) float64 {
	current := item.NetExposure()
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

func (c *CashDrawerOverrideEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerOverrideEngine) EvaluateAll(items []*CashDrawerOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCashDrawerOverrideEngine(flagsValue *flags.Registry) *CashDrawerOverrideEngine {
	return &CashDrawerOverrideEngine{
		Steps: []CashDrawerOverrideFactor{
			&TieredCashDrawerOverrideAdjuster{Bounds: []float64{501.0, 8852.0}, Rates: []float64{1.09, 0.83}},
			&MinimumCashDrawerOverrideAdjuster{Minimum: 36.1},
			&FlaggedCashDrawerOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "cash-drawer-override-capped",
				Percent: 4.4,
			},
			&CashDrawerOverridePriorityOffsetAdjuster{Weight: 1.78},
			&CapCashDrawerOverrideAdjuster{Cap: 47149.0},
			&UnitCashDrawerOverrideAdjuster{Factors: map[string]float64{"online": 0.81, "retail": 1.36}},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 89836.1,
	}
}

// CashDrawerOverrideView how screens and exports show a cash drawer override.
type CashDrawerOverrideView struct {
	Code         string
	Label        string
	Unit         string
	PriorityText string
	Cost         string
	Aisle        string
	Amount       string
	StatusLabel  string
}

func ToCashDrawerOverrideView(item *CashDrawerOverride) *CashDrawerOverrideView {
	return &CashDrawerOverrideView{
		Code:         text.Truncate(item.Code, 64),
		Label:        text.Truncate(item.Label, 40),
		Unit:         item.Unit,
		PriorityText: strconv.Itoa(item.Priority),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Aisle:        text.Truncate(item.Aisle, 40),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerOverrideViews(items []*CashDrawerOverride) []*CashDrawerOverrideView {
	views := []*CashDrawerOverrideView{}
	for _, item := range items {
		views = append(views, ToCashDrawerOverrideView(item))
	}
	return views
}

func SumCashDrawerOverrideView(view *CashDrawerOverrideView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedPriority) + parsedCost + parsedAmount, nil
}

// CashDrawerOverrideReport totals of cash drawer overrides by unit.
type CashDrawerOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerOverrideReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCashDrawerOverrideReport(title string, items []*CashDrawerOverride, clockValue clock.Clock) *CashDrawerOverrideReport {
	groups := collections.GroupBy(items, func(entryValue *CashDrawerOverride) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *CashDrawerOverride) float64 { return entryValue.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CashDrawerOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CashDrawerOverrideDesk moves cash drawer overrides through their life cycle and keeps a journal of what it
// did.
type CashDrawerOverrideDesk struct {
	Store     CashDrawerOverrideStore
	Validator *CashDrawerOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CashDrawerOverrideEngine
}

func (c *CashDrawerOverrideDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerOverrideDesk) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer override %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerOverrideStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CashDrawerOverrideDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer override %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerOverrideStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CashDrawerOverrideDesk) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cash drawer override %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CashDrawerOverrideDesk) Audit(cutoff int) int {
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

func NewCashDrawerOverrideDesk(store CashDrawerOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *CashDrawerOverrideDesk {
	return &CashDrawerOverrideDesk{
		Store:     store,
		Validator: DefaultCashDrawerOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCashDrawerOverrideEngine(flagsValue),
	}
}

// ClassifyCashDrawerOverride names the band a cash drawer override score falls in.
func ClassifyCashDrawerOverride(score float64) string {
	if score < 21.7 {
		return "elevated"
	}
	if score < 74.8 {
		return "critical"
	}
	return "minimal"
}

// CashDrawerOverrideBudgetFit counts how many amounts fit in a budget of 71908.0, in order.
func CashDrawerOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71908.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CashDrawerOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.17
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
