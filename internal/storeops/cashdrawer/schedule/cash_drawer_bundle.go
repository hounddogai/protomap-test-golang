package schedule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerBundleStatus where a cash drawer bundle is in its life cycle.
type CashDrawerBundleStatus string

const (
	CashDrawerBundleStatusPlanned    CashDrawerBundleStatus = "planned"
	CashDrawerBundleStatusScheduled  CashDrawerBundleStatus = "scheduled"
	CashDrawerBundleStatusInProgress CashDrawerBundleStatus = "in_progress"
	CashDrawerBundleStatusCompleted  CashDrawerBundleStatus = "completed"
	CashDrawerBundleStatusCancelled  CashDrawerBundleStatus = "cancelled"
)

// CashDrawerBundle is a cash drawer bundle as the cash drawer team keeps it.
type CashDrawerBundle struct {
	Code            string
	Name            string
	PackSize        int
	DurationMinutes int
	Discount        float64
	Status          CashDrawerBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerBundle) IsTerminal() bool {
	switch c.Status {
	case CashDrawerBundleStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerBundle) CanMoveTo(next CashDrawerBundleStatus) bool {
	switch c.Status {
	case CashDrawerBundleStatusPlanned:
		return next == CashDrawerBundleStatusCancelled
	case CashDrawerBundleStatusScheduled:
		switch next {
		case CashDrawerBundleStatusInProgress, CashDrawerBundleStatusCompleted:
			return true
		}
		return false
	case CashDrawerBundleStatusInProgress:
		switch next {
		case CashDrawerBundleStatusCompleted:
			return true
		}
		return false
	case CashDrawerBundleStatusCompleted:
		switch next {
		case CashDrawerBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerBundle) MoveTo(next CashDrawerBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerBundle) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Name)
}

func (c *CashDrawerBundle) ProjectedLoad() float64 {
	return math.Round((float64(c.DurationMinutes)-c.Discount)*100) / 100
}

func (c *CashDrawerBundle) Copy() *CashDrawerBundle {
	return &CashDrawerBundle{
		Code:            c.Code,
		Name:            c.Name,
		PackSize:        c.PackSize,
		DurationMinutes: c.DurationMinutes,
		Discount:        c.Discount,
		Status:          c.Status,
	}
}

func (c *CashDrawerBundle) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCashDrawerBundle starts a cash drawer bundle in status planned.
func NewCashDrawerBundle(code string, name string) *CashDrawerBundle {
	return &CashDrawerBundle{
		Code:            code,
		Name:            name,
		PackSize:        0,
		DurationMinutes: 0,
		Discount:        0.0,
		Status:          CashDrawerBundleStatusPlanned,
	}
}

// CashDrawerBundleRule is a rule a cash drawer bundle must pass. Check returns its problems, or none.
type CashDrawerBundleRule interface {
	Check(item *CashDrawerBundle) []string
}

type CashDrawerBundlePackSizeRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerBundleRule = (*CashDrawerBundlePackSizeRangeRule)(nil)

func (c *CashDrawerBundlePackSizeRangeRule) Check(item *CashDrawerBundle) []string {
	value := item.PackSize
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerBundleCodeLengthRule struct {
	MaxLength int
}

var _ CashDrawerBundleRule = (*CashDrawerBundleCodeLengthRule)(nil)

func (c *CashDrawerBundleCodeLengthRule) Check(item *CashDrawerBundle) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerBundleDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerBundleRule = (*CashDrawerBundleDiscountRangeRule)(nil)

func (c *CashDrawerBundleDiscountRangeRule) Check(item *CashDrawerBundle) []string {
	value := item.Discount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerBundleRequiredNameRule struct {
	Message string
}

var _ CashDrawerBundleRule = (*CashDrawerBundleRequiredNameRule)(nil)

func (c *CashDrawerBundleRequiredNameRule) Check(item *CashDrawerBundle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerBundleAllowedCodeRule struct {
	Allowed []string
}

var _ CashDrawerBundleRule = (*CashDrawerBundleAllowedCodeRule)(nil)

func (c *CashDrawerBundleAllowedCodeRule) Check(item *CashDrawerBundle) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type CashDrawerBundleDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerBundleRule = (*CashDrawerBundleDurationMinutesRangeRule)(nil)

func (c *CashDrawerBundleDurationMinutesRangeRule) Check(item *CashDrawerBundle) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, c.Max))
	}
	return problems
}

// CashDrawerBundleValidator runs every rule of a cash drawer bundle.
type CashDrawerBundleValidator struct {
	Rules []CashDrawerBundleRule
}

func (c *CashDrawerBundleValidator) Validate(item *CashDrawerBundle) []string {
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

func (c *CashDrawerBundleValidator) RequireValid(item *CashDrawerBundle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerBundleValidator) ValidateAll(items []*CashDrawerBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerBundleValidator() *CashDrawerBundleValidator {
	return &CashDrawerBundleValidator{
		Rules: []CashDrawerBundleRule{
			&CashDrawerBundlePackSizeRangeRule{Min: 32, Max: 255},
			&CashDrawerBundleCodeLengthRule{MaxLength: 120},
			&CashDrawerBundleDiscountRangeRule{Min: 2.3, Max: 3275.4},
			&CashDrawerBundleRequiredNameRule{Message: "cash drawer bundle needs an entry"},
			&CashDrawerBundleAllowedCodeRule{Allowed: []string{}},
			&CashDrawerBundleDurationMinutesRangeRule{Min: 120, Max: 86400},
		},
	}
}

// CashDrawerBundleStore keeps cash drawer bundles by code.
type CashDrawerBundleStore interface {
	Find(code string) (*CashDrawerBundle, bool)
	Save(item *CashDrawerBundle)
	Remove(code string) bool
	List() []*CashDrawerBundle
}

// MemoryCashDrawerBundleStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerBundleStore struct {
	Items map[string]*CashDrawerBundle
	Order []string
}

var _ CashDrawerBundleStore = (*MemoryCashDrawerBundleStore)(nil)

func (m *MemoryCashDrawerBundleStore) Find(code string) (*CashDrawerBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerBundleStore) Save(item *CashDrawerBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerBundleStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerBundleStore) List() []*CashDrawerBundle {
	out := []*CashDrawerBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerBundleStore() CashDrawerBundleStore {
	return &MemoryCashDrawerBundleStore{Items: map[string]*CashDrawerBundle{}, Order: []string{}}
}

// CachedCashDrawerBundleStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerBundleStore struct {
	Inner  CashDrawerBundleStore
	Cache  *cache.TTLCache[*CashDrawerBundle]
	Hits   int
	Misses int
}

var _ CashDrawerBundleStore = (*CachedCashDrawerBundleStore)(nil)

func (c *CachedCashDrawerBundleStore) Find(code string) (*CashDrawerBundle, bool) {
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

func (c *CachedCashDrawerBundleStore) Save(item *CashDrawerBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerBundleStore) List() []*CashDrawerBundle {
	return c.Inner.List()
}

func NewCachedCashDrawerBundleStore(inner CashDrawerBundleStore, ttl int, clockValue clock.Clock) CashDrawerBundleStore {
	return &CachedCashDrawerBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerBundle](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerBundleQuery selects cash drawer bundles. Empty fields match all.
type CashDrawerBundleQuery struct {
	Name        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (c *CashDrawerBundleQuery) Matches(item *CashDrawerBundle) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.PackSize < c.MinPackSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerBundleQuery) Apply(items []*CashDrawerBundle) []*CashDrawerBundle {
	matched := collections.Filter(items, func(candidate *CashDrawerBundle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerBundles(store CashDrawerBundleStore, query *CashDrawerBundleQuery) []*CashDrawerBundle {
	return query.Apply(store.List())
}

// CashDrawerBundleStep is one step of the cash drawer bundle calculation.
type CashDrawerBundleStep interface {
	Describe() string
	Adjust(item *CashDrawerBundle, value float64) float64
}

type NameCashDrawerBundleAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerBundleStep = (*NameCashDrawerBundleAdjuster)(nil)

func (n *NameCashDrawerBundleAdjuster) Describe() string {
	return "by name"
}

func (n *NameCashDrawerBundleAdjuster) Adjust(item *CashDrawerBundle, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCashDrawerBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerBundleStep = (*TieredCashDrawerBundleAdjuster)(nil)

func (tcdba *TieredCashDrawerBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdba.Bounds))
}

func (tcdba *TieredCashDrawerBundleAdjuster) Adjust(item *CashDrawerBundle, value float64) float64 {
	for index := range len(tcdba.Bounds) {
		if value <= tcdba.Bounds[index] && index < len(tcdba.Rates) {
			return value * tcdba.Rates[index]
		}
	}
	return value
}

type CashDrawerBundleDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerBundleStep = (*CashDrawerBundleDurationMinutesOffsetAdjuster)(nil)

func (c *CashDrawerBundleDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", c.Weight)
}

func (c *CashDrawerBundleDurationMinutesOffsetAdjuster) Adjust(item *CashDrawerBundle, value float64) float64 {
	return value + float64(item.DurationMinutes)*c.Weight
}

// CashDrawerBundleEngine runs the cash drawer bundle steps in order and keeps a trace of each.
type CashDrawerBundleEngine struct {
	Steps   []CashDrawerBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerBundleEngine) Evaluate(item *CashDrawerBundle) float64 {
	current := item.ProjectedLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CashDrawerBundleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerBundleEngine) EvaluateAll(items []*CashDrawerBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCashDrawerBundleEngine() *CashDrawerBundleEngine {
	return &CashDrawerBundleEngine{
		Steps: []CashDrawerBundleStep{
			&NameCashDrawerBundleAdjuster{
				Factors: map[string]float64{"north": 0.85, "retail": 1.29, "east": 1.03},
			},
			&TieredCashDrawerBundleAdjuster{
				Bounds: []float64{1867.0, 5910.0, 7886.0},
				Rates:  []float64{1.1, 0.96, 0.82},
			},
			&CashDrawerBundleDurationMinutesOffsetAdjuster{Weight: 1.15},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 77794.7,
	}
}

// CashDrawerBundleView how screens and exports show a cash drawer bundle.
type CashDrawerBundleView struct {
	Code            string
	Name            string
	PackSize        string
	DurationMinutes string
	Discount        string
	StatusLabel     string
}

func ToCashDrawerBundleView(item *CashDrawerBundle) *CashDrawerBundleView {
	return &CashDrawerBundleView{
		Code:            text.Truncate(item.Code, 40),
		Name:            text.Truncate(item.Name, 80),
		PackSize:        strconv.Itoa(item.PackSize),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerBundleViews(items []*CashDrawerBundle) []*CashDrawerBundleView {
	views := []*CashDrawerBundleView{}
	for _, item := range items {
		views = append(views, ToCashDrawerBundleView(item))
	}
	return views
}

func SumCashDrawerBundleView(view *CashDrawerBundleView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedDurationMinutes) + parsedDiscount, nil
}

// CashDrawerBundleReport totals of cash drawer bundles by name.
type CashDrawerBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerBundleReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCashDrawerBundleReport(title string, items []*CashDrawerBundle, clockValue clock.Clock) *CashDrawerBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &CashDrawerBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CashDrawerBundleCoordinator moves cash drawer bundles through their life cycle and keeps a journal of what
// it did.
type CashDrawerBundleCoordinator struct {
	Store     CashDrawerBundleStore
	Validator *CashDrawerBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CashDrawerBundleEngine
}

func (c *CashDrawerBundleCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerBundleCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer bundle %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CashDrawerBundleCoordinator) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer bundle %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CashDrawerBundleCoordinator) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cash drawer bundle %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CashDrawerBundleCoordinator) Sweep(cutoff int) int {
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

func NewCashDrawerBundleCoordinator(store CashDrawerBundleStore, clockValue clock.Clock) *CashDrawerBundleCoordinator {
	return &CashDrawerBundleCoordinator{
		Store:     store,
		Validator: DefaultCashDrawerBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCashDrawerBundleEngine(),
	}
}

// CashDrawerBundleBudgetFit counts how many amounts fit in a budget of 14964.0, in order.
func CashDrawerBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14964.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCashDrawerBundle runs the default retry policy against a probe that succeeds late.
func ProbeCashDrawerBundle() int {
	policy := retry.DefaultPolicy("cash-drawer-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
