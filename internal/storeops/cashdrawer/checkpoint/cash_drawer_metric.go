package checkpoint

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

// CashDrawerMetricStatus where a cash drawer metric is in its life cycle.
type CashDrawerMetricStatus string

const (
	CashDrawerMetricStatusCreated   CashDrawerMetricStatus = "created"
	CashDrawerMetricStatusValidated CashDrawerMetricStatus = "validated"
	CashDrawerMetricStatusPublished CashDrawerMetricStatus = "published"
	CashDrawerMetricStatusRetired   CashDrawerMetricStatus = "retired"
)

// CashDrawerMetric is the record of a cash drawer metric and its current status.
type CashDrawerMetric struct {
	Code     string
	Title    string
	SKU      string
	Discount float64
	Priority int
	Category string
	Status   CashDrawerMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerMetric) IsTerminal() bool {
	switch c.Status {
	case CashDrawerMetricStatusRetired:
		return true
	}
	return false
}

func (c *CashDrawerMetric) CanMoveTo(next CashDrawerMetricStatus) bool {
	switch c.Status {
	case CashDrawerMetricStatusCreated:
		return next == CashDrawerMetricStatusRetired
	case CashDrawerMetricStatusValidated:
		switch next {
		case CashDrawerMetricStatusRetired:
			return true
		}
		return false
	case CashDrawerMetricStatusPublished:
		switch next {
		case CashDrawerMetricStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerMetric) MoveTo(next CashDrawerMetricStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer metric %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerMetric) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CashDrawerMetric) NetExposure() float64 {
	return math.Round(float64(c.Priority)*c.Discount*100) / 100
}

func (c *CashDrawerMetric) Copy() *CashDrawerMetric {
	return &CashDrawerMetric{
		Code:     c.Code,
		Title:    c.Title,
		SKU:      c.SKU,
		Discount: c.Discount,
		Priority: c.Priority,
		Category: c.Category,
		Status:   c.Status,
	}
}

func (c *CashDrawerMetric) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCashDrawerMetric starts a cash drawer metric in status created.
func NewCashDrawerMetric(code string, title string) *CashDrawerMetric {
	return &CashDrawerMetric{
		Code:     code,
		Title:    title,
		SKU:      "",
		Discount: 0.0,
		Priority: 0,
		Category: "",
		Status:   CashDrawerMetricStatusCreated,
	}
}

// CashDrawerMetricRule is a rule a cash drawer metric must pass. Check returns its problems, or none.
type CashDrawerMetricRule interface {
	Check(item *CashDrawerMetric) []string
}

type CashDrawerMetricPriorityRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerMetricRule = (*CashDrawerMetricPriorityRangeRule)(nil)

func (c *CashDrawerMetricPriorityRangeRule) Check(item *CashDrawerMetric) []string {
	value := item.Priority
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerMetricRequiredCategoryRule struct {
	Message string
}

var _ CashDrawerMetricRule = (*CashDrawerMetricRequiredCategoryRule)(nil)

func (c *CashDrawerMetricRequiredCategoryRule) Check(item *CashDrawerMetric) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerMetricRequiredCodeRule struct {
	Message string
}

var _ CashDrawerMetricRule = (*CashDrawerMetricRequiredCodeRule)(nil)

func (c *CashDrawerMetricRequiredCodeRule) Check(item *CashDrawerMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CashDrawerMetricValidator runs every rule of a cash drawer metric.
type CashDrawerMetricValidator struct {
	Rules []CashDrawerMetricRule
}

func (c *CashDrawerMetricValidator) Validate(item *CashDrawerMetric) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CashDrawerMetricValidator) RequireValid(item *CashDrawerMetric) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerMetricValidator) ValidateAll(items []*CashDrawerMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerMetricValidator() *CashDrawerMetricValidator {
	return &CashDrawerMetricValidator{
		Rules: []CashDrawerMetricRule{
			&CashDrawerMetricPriorityRangeRule{Min: 32, Max: 80},
			&CashDrawerMetricRequiredCategoryRule{Message: "cash drawer metric needs a value"},
			&CashDrawerMetricRequiredCodeRule{Message: "cash drawer metric needs a value"},
		},
	}
}

// CashDrawerMetricStore keeps cash drawer metrics by code.
type CashDrawerMetricStore interface {
	Find(code string) (*CashDrawerMetric, bool)
	Save(item *CashDrawerMetric)
	Remove(code string) bool
	List() []*CashDrawerMetric
}

// MemoryCashDrawerMetricStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerMetricStore struct {
	Items map[string]*CashDrawerMetric
	Order []string
}

var _ CashDrawerMetricStore = (*MemoryCashDrawerMetricStore)(nil)

func (m *MemoryCashDrawerMetricStore) Find(code string) (*CashDrawerMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerMetricStore) Save(item *CashDrawerMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerMetricStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerMetricStore) List() []*CashDrawerMetric {
	out := []*CashDrawerMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerMetricStore() CashDrawerMetricStore {
	return &MemoryCashDrawerMetricStore{Items: map[string]*CashDrawerMetric{}, Order: []string{}}
}

// CachedCashDrawerMetricStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerMetricStore struct {
	Inner  CashDrawerMetricStore
	Cache  *cache.TTLCache[*CashDrawerMetric]
	Hits   int
	Misses int
}

var _ CashDrawerMetricStore = (*CachedCashDrawerMetricStore)(nil)

func (c *CachedCashDrawerMetricStore) Find(code string) (*CashDrawerMetric, bool) {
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

func (c *CachedCashDrawerMetricStore) Save(item *CashDrawerMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerMetricStore) List() []*CashDrawerMetric {
	return c.Inner.List()
}

func NewCachedCashDrawerMetricStore(inner CashDrawerMetricStore, ttl int, clockValue clock.Clock) CashDrawerMetricStore {
	return &CachedCashDrawerMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerMetric](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerMetricQuery selects cash drawer metrics. Empty fields match all.
type CashDrawerMetricQuery struct {
	Category    string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (c *CashDrawerMetricQuery) Matches(item *CashDrawerMetric) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.Discount < c.MinDiscount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerMetricQuery) Apply(items []*CashDrawerMetric) []*CashDrawerMetric {
	matched := collections.Filter(items, func(candidate *CashDrawerMetric) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerMetrics(store CashDrawerMetricStore, query *CashDrawerMetricQuery) []*CashDrawerMetric {
	return query.Apply(store.List())
}

// CashDrawerMetricFactor is one step of the cash drawer metric calculation.
type CashDrawerMetricFactor interface {
	Describe() string
	Adjust(item *CashDrawerMetric, value float64) float64
}

type PercentCashDrawerMetricAdjuster struct {
	Percent float64
}

var _ CashDrawerMetricFactor = (*PercentCashDrawerMetricAdjuster)(nil)

func (p *PercentCashDrawerMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCashDrawerMetricAdjuster) Adjust(item *CashDrawerMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapCashDrawerMetricAdjuster struct {
	Cap float64
}

var _ CashDrawerMetricFactor = (*CapCashDrawerMetricAdjuster)(nil)

func (c *CapCashDrawerMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerMetricAdjuster) Adjust(item *CashDrawerMetric, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCashDrawerMetricAdjuster struct {
	Step float64
}

var _ CashDrawerMetricFactor = (*RoundingCashDrawerMetricAdjuster)(nil)

func (r *RoundingCashDrawerMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerMetricAdjuster) Adjust(item *CashDrawerMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCashDrawerMetricAdjuster struct {
	Minimum float64
}

var _ CashDrawerMetricFactor = (*MinimumCashDrawerMetricAdjuster)(nil)

func (m *MinimumCashDrawerMetricAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCashDrawerMetricAdjuster) Adjust(item *CashDrawerMetric, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CategoryCashDrawerMetricAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerMetricFactor = (*CategoryCashDrawerMetricAdjuster)(nil)

func (c *CategoryCashDrawerMetricAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryCashDrawerMetricAdjuster) Adjust(item *CashDrawerMetric, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCashDrawerMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerMetricFactor = (*TieredCashDrawerMetricAdjuster)(nil)

func (tcdma *TieredCashDrawerMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdma.Bounds))
}

func (tcdma *TieredCashDrawerMetricAdjuster) Adjust(item *CashDrawerMetric, value float64) float64 {
	for index := range len(tcdma.Bounds) {
		if value <= tcdma.Bounds[index] && index < len(tcdma.Rates) {
			return value * tcdma.Rates[index]
		}
	}
	return value
}

// CashDrawerMetricEngine runs the cash drawer metric steps in order and keeps a trace of each.
type CashDrawerMetricEngine struct {
	Steps   []CashDrawerMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerMetricEngine) Evaluate(item *CashDrawerMetric) float64 {
	current := item.NetExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CashDrawerMetricEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerMetricEngine) EvaluateAll(items []*CashDrawerMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCashDrawerMetricEngine() *CashDrawerMetricEngine {
	return &CashDrawerMetricEngine{
		Steps: []CashDrawerMetricFactor{
			&PercentCashDrawerMetricAdjuster{Percent: 11.2},
			&CapCashDrawerMetricAdjuster{Cap: 15749.0},
			&RoundingCashDrawerMetricAdjuster{Step: 5.0},
			&MinimumCashDrawerMetricAdjuster{Minimum: 36.6},
			&CategoryCashDrawerMetricAdjuster{Factors: map[string]float64{"south": 0.91, "online": 0.9}},
			&TieredCashDrawerMetricAdjuster{
				Bounds: []float64{2638.0, 3541.0, 5896.0},
				Rates:  []float64{1.18, 1.1, 1.09},
			},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 64605.4,
	}
}

// CashDrawerMetricReport totals of cash drawer metrics by category.
type CashDrawerMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerMetricReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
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

func BuildCashDrawerMetricReport(title string, items []*CashDrawerMetric, clockValue clock.Clock) *CashDrawerMetricReport {
	groups := collections.GroupBy(items, func(entry *CashDrawerMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CashDrawerMetric) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CashDrawerMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CashDrawerMetricDesk moves cash drawer metrics through their life cycle and keeps a journal of what it did.
type CashDrawerMetricDesk struct {
	Store     CashDrawerMetricStore
	Validator *CashDrawerMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CashDrawerMetricEngine
}

func (c *CashDrawerMetricDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerMetricDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer metric %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerMetricStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CashDrawerMetricDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer metric %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerMetricStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CashDrawerMetricDesk) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cash drawer metric %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CashDrawerMetricDesk) Scan(cutoff int) int {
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

func NewCashDrawerMetricDesk(store CashDrawerMetricStore, clockValue clock.Clock) *CashDrawerMetricDesk {
	return &CashDrawerMetricDesk{
		Store:     store,
		Validator: DefaultCashDrawerMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCashDrawerMetricEngine(),
	}
}

// NormalizeCashDrawerMetricCode puts a cash drawer metric code in its canonical CDM- form.
func NormalizeCashDrawerMetricCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDM-") {
		return clean
	}
	return fmt.Sprintf("CDM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CashDrawerMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
