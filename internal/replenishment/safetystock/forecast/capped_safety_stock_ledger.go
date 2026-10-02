package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CappedSafetyStockLedgerStatus where a capped safety stock ledger is in its life cycle.
type CappedSafetyStockLedgerStatus string

const (
	CappedSafetyStockLedgerStatusCreated   CappedSafetyStockLedgerStatus = "created"
	CappedSafetyStockLedgerStatusValidated CappedSafetyStockLedgerStatus = "validated"
	CappedSafetyStockLedgerStatusPublished CappedSafetyStockLedgerStatus = "published"
	CappedSafetyStockLedgerStatusRetired   CappedSafetyStockLedgerStatus = "retired"
)

// CappedSafetyStockLedger is a capped safety stock ledger. Its code is unique within a tenant.
type CappedSafetyStockLedger struct {
	Code     string
	Label    string
	Tags     []string
	Maximum  float64
	Capacity int
	Category string
	Status   CappedSafetyStockLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedSafetyStockLedger) IsTerminal() bool {
	switch c.Status {
	case CappedSafetyStockLedgerStatusRetired:
		return true
	}
	return false
}

func (c *CappedSafetyStockLedger) CanMoveTo(next CappedSafetyStockLedgerStatus) bool {
	switch c.Status {
	case CappedSafetyStockLedgerStatusCreated:
		return next == CappedSafetyStockLedgerStatusRetired
	case CappedSafetyStockLedgerStatusValidated:
		switch next {
		case CappedSafetyStockLedgerStatusPublished, CappedSafetyStockLedgerStatusRetired:
			return true
		}
		return false
	case CappedSafetyStockLedgerStatusPublished:
		switch next {
		case CappedSafetyStockLedgerStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedSafetyStockLedger) MoveTo(next CappedSafetyStockLedgerStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped safety stock ledger %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedSafetyStockLedger) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CappedSafetyStockLedger) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CappedSafetyStockLedger) EffectiveTotal() float64 {
	return math.Round((c.Maximum+float64(c.Capacity))*100) / 100
}

func (c *CappedSafetyStockLedger) Copy() *CappedSafetyStockLedger {
	return &CappedSafetyStockLedger{
		Code:     c.Code,
		Label:    c.Label,
		Tags:     c.Tags,
		Maximum:  c.Maximum,
		Capacity: c.Capacity,
		Category: c.Category,
		Status:   c.Status,
	}
}

func (c *CappedSafetyStockLedger) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCappedSafetyStockLedger starts a capped safety stock ledger in status created.
func NewCappedSafetyStockLedger(code string, label string) *CappedSafetyStockLedger {
	return &CappedSafetyStockLedger{
		Code:     code,
		Label:    label,
		Tags:     []string{},
		Maximum:  0.0,
		Capacity: 0,
		Category: "",
		Status:   CappedSafetyStockLedgerStatusCreated,
	}
}

// CappedSafetyStockLedgerRule is a rule a capped safety stock ledger must pass. Check returns its problems,
// or none.
type CappedSafetyStockLedgerRule interface {
	Check(item *CappedSafetyStockLedger) []string
}

type CappedSafetyStockLedgerMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ CappedSafetyStockLedgerRule = (*CappedSafetyStockLedgerMaximumRangeRule)(nil)

func (c *CappedSafetyStockLedgerMaximumRangeRule) Check(item *CappedSafetyStockLedger) []string {
	value := item.Maximum
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, c.Max))
	}
	return problems
}

type CappedSafetyStockLedgerRequiredCodeRule struct {
	Message string
}

var _ CappedSafetyStockLedgerRule = (*CappedSafetyStockLedgerRequiredCodeRule)(nil)

func (c *CappedSafetyStockLedgerRequiredCodeRule) Check(item *CappedSafetyStockLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedSafetyStockLedgerCodePrefixRule struct {
	Prefix string
}

var _ CappedSafetyStockLedgerRule = (*CappedSafetyStockLedgerCodePrefixRule)(nil)

func (c *CappedSafetyStockLedgerCodePrefixRule) Check(item *CappedSafetyStockLedger) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedSafetyStockLedgerCategoryLengthRule struct {
	MaxLength int
}

var _ CappedSafetyStockLedgerRule = (*CappedSafetyStockLedgerCategoryLengthRule)(nil)

func (c *CappedSafetyStockLedgerCategoryLengthRule) Check(item *CappedSafetyStockLedger) []string {
	size := len(item.Category)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedSafetyStockLedgerValidator runs every rule of a capped safety stock ledger.
type CappedSafetyStockLedgerValidator struct {
	Rules []CappedSafetyStockLedgerRule
}

func (c *CappedSafetyStockLedgerValidator) Validate(item *CappedSafetyStockLedger) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CappedSafetyStockLedgerValidator) RequireValid(item *CappedSafetyStockLedger) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedSafetyStockLedgerValidator) ValidateAll(items []*CappedSafetyStockLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedSafetyStockLedgerValidator() *CappedSafetyStockLedgerValidator {
	return &CappedSafetyStockLedgerValidator{
		Rules: []CappedSafetyStockLedgerRule{
			&CappedSafetyStockLedgerMaximumRangeRule{Min: 10.0, Max: 2944.4},
			&CappedSafetyStockLedgerRequiredCodeRule{Message: "capped safety stock ledger needs a value"},
			&CappedSafetyStockLedgerCodePrefixRule{Prefix: "X"},
			&CappedSafetyStockLedgerCategoryLengthRule{MaxLength: 255},
		},
	}
}

// CappedSafetyStockLedgerStore keeps capped safety stock ledgers by code.
type CappedSafetyStockLedgerStore interface {
	Find(code string) (*CappedSafetyStockLedger, bool)
	Save(item *CappedSafetyStockLedger)
	Remove(code string) bool
	List() []*CappedSafetyStockLedger
}

// MemoryCappedSafetyStockLedgerStore keeps records in memory, in the order they were first saved.
type MemoryCappedSafetyStockLedgerStore struct {
	Items map[string]*CappedSafetyStockLedger
	Order []string
}

var _ CappedSafetyStockLedgerStore = (*MemoryCappedSafetyStockLedgerStore)(nil)

func (m *MemoryCappedSafetyStockLedgerStore) Find(code string) (*CappedSafetyStockLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedSafetyStockLedgerStore) Save(item *CappedSafetyStockLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedSafetyStockLedgerStore) Remove(code string) bool {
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

func (m *MemoryCappedSafetyStockLedgerStore) List() []*CappedSafetyStockLedger {
	out := []*CappedSafetyStockLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedSafetyStockLedgerStore() CappedSafetyStockLedgerStore {
	return &MemoryCappedSafetyStockLedgerStore{Items: map[string]*CappedSafetyStockLedger{}, Order: []string{}}
}

// CachedCappedSafetyStockLedgerStore serves reads from a short-lived cache in front of another store.
type CachedCappedSafetyStockLedgerStore struct {
	Inner  CappedSafetyStockLedgerStore
	Cache  *cache.TTLCache[*CappedSafetyStockLedger]
	Hits   int
	Misses int
}

var _ CappedSafetyStockLedgerStore = (*CachedCappedSafetyStockLedgerStore)(nil)

func (c *CachedCappedSafetyStockLedgerStore) Find(code string) (*CappedSafetyStockLedger, bool) {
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

func (c *CachedCappedSafetyStockLedgerStore) Save(item *CappedSafetyStockLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedSafetyStockLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedSafetyStockLedgerStore) List() []*CappedSafetyStockLedger {
	return c.Inner.List()
}

func NewCachedCappedSafetyStockLedgerStore(inner CappedSafetyStockLedgerStore, ttl int, clockValue clock.Clock) CappedSafetyStockLedgerStore {
	return &CachedCappedSafetyStockLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedSafetyStockLedger](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedSafetyStockLedgerQuery selects capped safety stock ledgers. Empty fields match all.
type CappedSafetyStockLedgerQuery struct {
	Category    string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (c *CappedSafetyStockLedgerQuery) Matches(item *CappedSafetyStockLedger) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.Capacity < c.MinCapacity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedSafetyStockLedgerQuery) Apply(items []*CappedSafetyStockLedger) []*CappedSafetyStockLedger {
	matched := collections.Filter(items, func(candidate *CappedSafetyStockLedger) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedSafetyStockLedgers(store CappedSafetyStockLedgerStore, query *CappedSafetyStockLedgerQuery) []*CappedSafetyStockLedger {
	return query.Apply(store.List())
}

// CappedSafetyStockLedgerModifier is one step of the capped safety stock ledger calculation.
type CappedSafetyStockLedgerModifier interface {
	Describe() string
	Adjust(item *CappedSafetyStockLedger, value float64) float64
}

type RoundingCappedSafetyStockLedgerAdjuster struct {
	Step float64
}

var _ CappedSafetyStockLedgerModifier = (*RoundingCappedSafetyStockLedgerAdjuster)(nil)

func (r *RoundingCappedSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedSafetyStockLedgerAdjuster) Adjust(item *CappedSafetyStockLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumCappedSafetyStockLedgerAdjuster struct {
	Minimum float64
}

var _ CappedSafetyStockLedgerModifier = (*MinimumCappedSafetyStockLedgerAdjuster)(nil)

func (m *MinimumCappedSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedSafetyStockLedgerAdjuster) Adjust(item *CappedSafetyStockLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCappedSafetyStockLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedSafetyStockLedgerModifier = (*FlaggedCappedSafetyStockLedgerAdjuster)(nil)

func (f *FlaggedCappedSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedSafetyStockLedgerAdjuster) Adjust(item *CappedSafetyStockLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentCappedSafetyStockLedgerAdjuster struct {
	Percent float64
}

var _ CappedSafetyStockLedgerModifier = (*PercentCappedSafetyStockLedgerAdjuster)(nil)

func (p *PercentCappedSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCappedSafetyStockLedgerAdjuster) Adjust(item *CappedSafetyStockLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCappedSafetyStockLedgerAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedSafetyStockLedgerModifier = (*TieredCappedSafetyStockLedgerAdjuster)(nil)

func (tcssla *TieredCappedSafetyStockLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcssla.Bounds))
}

func (tcssla *TieredCappedSafetyStockLedgerAdjuster) Adjust(item *CappedSafetyStockLedger, value float64) float64 {
	for index := range len(tcssla.Bounds) {
		if value <= tcssla.Bounds[index] && index < len(tcssla.Rates) {
			return value * tcssla.Rates[index]
		}
	}
	return value
}

// CappedSafetyStockLedgerEngine runs the capped safety stock ledger steps in order and keeps a trace of each.
type CappedSafetyStockLedgerEngine struct {
	Steps   []CappedSafetyStockLedgerModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedSafetyStockLedgerEngine) Run(item *CappedSafetyStockLedger) float64 {
	current := item.EffectiveTotal()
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

func (c *CappedSafetyStockLedgerEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedSafetyStockLedgerEngine) EvaluateAll(items []*CappedSafetyStockLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCappedSafetyStockLedgerEngine(flagsValue *flags.Registry) *CappedSafetyStockLedgerEngine {
	return &CappedSafetyStockLedgerEngine{
		Steps: []CappedSafetyStockLedgerModifier{
			&RoundingCappedSafetyStockLedgerAdjuster{Step: 0.1},
			&MinimumCappedSafetyStockLedgerAdjuster{Minimum: 12.4},
			&FlaggedCappedSafetyStockLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-safety-stock-ledger-lenient",
				Percent: -5.4,
			},
			&PercentCappedSafetyStockLedgerAdjuster{Percent: 4.2},
			&TieredCappedSafetyStockLedgerAdjuster{
				Bounds: []float64{4266.0, 7844.0, 8210.0, 9945.0},
				Rates:  []float64{1.03, 1.13, 1.07, 1.13},
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 34893.9,
	}
}

// CappedSafetyStockLedgerReport totals of capped safety stock ledgers by category.
type CappedSafetyStockLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedSafetyStockLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedSafetyStockLedgerReport) Render() string {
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

func BuildCappedSafetyStockLedgerReport(title string, items []*CappedSafetyStockLedger, clockValue clock.Clock) *CappedSafetyStockLedgerReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &CappedSafetyStockLedgerReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeCappedSafetyStockLedger runs the default retry policy against a probe that succeeds late.
func ProbeCappedSafetyStockLedger() int {
	policy := retry.DefaultPolicy("capped-safety-stock-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// CappedSafetyStockLedgerBudgetFit counts how many amounts fit in a budget of 27314.0, in order.
func CappedSafetyStockLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 27314.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CappedSafetyStockLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}
