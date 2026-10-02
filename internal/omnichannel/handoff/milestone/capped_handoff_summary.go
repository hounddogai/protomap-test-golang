package milestone

import (
	"fmt"
	"maps"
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

// CappedHandoffSummaryStatus where a capped handoff summary is in its life cycle.
type CappedHandoffSummaryStatus string

const (
	CappedHandoffSummaryStatusProposed  CappedHandoffSummaryStatus = "proposed"
	CappedHandoffSummaryStatusApproved  CappedHandoffSummaryStatus = "approved"
	CappedHandoffSummaryStatusRejected  CappedHandoffSummaryStatus = "rejected"
	CappedHandoffSummaryStatusWithdrawn CappedHandoffSummaryStatus = "withdrawn"
)

// CappedHandoffSummary is the record of a capped handoff summary and its current status.
type CappedHandoffSummary struct {
	Code      string
	Name      string
	Unit      string
	Reviewer  string
	Locale    string
	PromoCode string
	Quantity  int
	Status    CappedHandoffSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedHandoffSummary) IsTerminal() bool {
	switch c.Status {
	case CappedHandoffSummaryStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedHandoffSummary) CanMoveTo(next CappedHandoffSummaryStatus) bool {
	switch c.Status {
	case CappedHandoffSummaryStatusProposed:
		return next == CappedHandoffSummaryStatusRejected
	case CappedHandoffSummaryStatusApproved:
		switch next {
		case CappedHandoffSummaryStatusRejected, CappedHandoffSummaryStatusWithdrawn:
			return true
		}
		return false
	case CappedHandoffSummaryStatusRejected:
		return next == CappedHandoffSummaryStatusWithdrawn
	}
	return false
}

func (c *CappedHandoffSummary) MoveTo(next CappedHandoffSummaryStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped handoff summary %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedHandoffSummary) Label() string {
	return fmt.Sprintf("%v %v", "capped handoff summary", c.Code)
}

func (c *CappedHandoffSummary) MeasuredValue() float64 {
	return float64(c.Quantity)
}

func (c *CappedHandoffSummary) Copy() *CappedHandoffSummary {
	return &CappedHandoffSummary{
		Code:      c.Code,
		Name:      c.Name,
		Unit:      c.Unit,
		Reviewer:  c.Reviewer,
		Locale:    c.Locale,
		PromoCode: c.PromoCode,
		Quantity:  c.Quantity,
		Status:    c.Status,
	}
}

func (c *CappedHandoffSummary) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCappedHandoffSummary starts a capped handoff summary in status proposed.
func NewCappedHandoffSummary(code string, name string) *CappedHandoffSummary {
	return &CappedHandoffSummary{
		Code:      code,
		Name:      name,
		Unit:      "",
		Reviewer:  "",
		Locale:    "",
		PromoCode: "",
		Quantity:  0,
		Status:    CappedHandoffSummaryStatusProposed,
	}
}

// CappedHandoffSummaryRule is a rule a capped handoff summary must pass. Check returns its problems, or none.
type CappedHandoffSummaryRule interface {
	Check(item *CappedHandoffSummary) []string
}

type CappedHandoffSummaryCodePrefixRule struct {
	Prefix string
}

var _ CappedHandoffSummaryRule = (*CappedHandoffSummaryCodePrefixRule)(nil)

func (c *CappedHandoffSummaryCodePrefixRule) Check(item *CappedHandoffSummary) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CappedHandoffSummaryAllowedLocaleRule struct {
	Allowed []string
}

var _ CappedHandoffSummaryRule = (*CappedHandoffSummaryAllowedLocaleRule)(nil)

func (c *CappedHandoffSummaryAllowedLocaleRule) Check(item *CappedHandoffSummary) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is missing", item.Locale)}
	}
	return []string{}
}

type CappedHandoffSummaryRequiredNameRule struct {
	Message string
}

var _ CappedHandoffSummaryRule = (*CappedHandoffSummaryRequiredNameRule)(nil)

func (c *CappedHandoffSummaryRequiredNameRule) Check(item *CappedHandoffSummary) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedHandoffSummaryCodeLengthRule struct {
	MaxLength int
}

var _ CappedHandoffSummaryRule = (*CappedHandoffSummaryCodeLengthRule)(nil)

func (c *CappedHandoffSummaryCodeLengthRule) Check(item *CappedHandoffSummary) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedHandoffSummaryQuantityRangeRule struct {
	Min int
	Max int
}

var _ CappedHandoffSummaryRule = (*CappedHandoffSummaryQuantityRangeRule)(nil)

func (c *CappedHandoffSummaryQuantityRangeRule) Check(item *CappedHandoffSummary) []string {
	value := item.Quantity
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, c.Max))
	}
	return problems
}

type CappedHandoffSummaryRequiredCodeRule struct {
	Message string
}

var _ CappedHandoffSummaryRule = (*CappedHandoffSummaryRequiredCodeRule)(nil)

func (c *CappedHandoffSummaryRequiredCodeRule) Check(item *CappedHandoffSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CappedHandoffSummaryValidator runs every rule of a capped handoff summary.
type CappedHandoffSummaryValidator struct {
	Rules []CappedHandoffSummaryRule
}

func (c *CappedHandoffSummaryValidator) Validate(item *CappedHandoffSummary) []string {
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

func (c *CappedHandoffSummaryValidator) RequireValid(item *CappedHandoffSummary) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedHandoffSummaryValidator) ValidateAll(items []*CappedHandoffSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedHandoffSummaryValidator() *CappedHandoffSummaryValidator {
	return &CappedHandoffSummaryValidator{
		Rules: []CappedHandoffSummaryRule{
			&CappedHandoffSummaryCodePrefixRule{Prefix: "X"},
			&CappedHandoffSummaryAllowedLocaleRule{Allowed: []string{"regional"}},
			&CappedHandoffSummaryRequiredNameRule{Message: "capped handoff summary needs a value"},
			&CappedHandoffSummaryCodeLengthRule{MaxLength: 16},
			&CappedHandoffSummaryQuantityRangeRule{Min: 16, Max: 16},
			&CappedHandoffSummaryRequiredCodeRule{Message: "capped handoff summary needs an entry"},
		},
	}
}

// CappedHandoffSummaryStore keeps capped handoff summaries by code.
type CappedHandoffSummaryStore interface {
	Find(code string) (*CappedHandoffSummary, bool)
	Save(item *CappedHandoffSummary)
	Remove(code string) bool
	List() []*CappedHandoffSummary
}

// MemoryCappedHandoffSummaryStore keeps records in memory, in the order they were first saved.
type MemoryCappedHandoffSummaryStore struct {
	Items map[string]*CappedHandoffSummary
	Order []string
}

var _ CappedHandoffSummaryStore = (*MemoryCappedHandoffSummaryStore)(nil)

func (m *MemoryCappedHandoffSummaryStore) Find(code string) (*CappedHandoffSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedHandoffSummaryStore) Save(item *CappedHandoffSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedHandoffSummaryStore) Remove(code string) bool {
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

func (m *MemoryCappedHandoffSummaryStore) List() []*CappedHandoffSummary {
	out := []*CappedHandoffSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedHandoffSummaryStore() CappedHandoffSummaryStore {
	return &MemoryCappedHandoffSummaryStore{Items: map[string]*CappedHandoffSummary{}, Order: []string{}}
}

// CachedCappedHandoffSummaryStore serves reads from a short-lived cache in front of another store.
type CachedCappedHandoffSummaryStore struct {
	Inner  CappedHandoffSummaryStore
	Cache  *cache.TTLCache[*CappedHandoffSummary]
	Hits   int
	Misses int
}

var _ CappedHandoffSummaryStore = (*CachedCappedHandoffSummaryStore)(nil)

func (c *CachedCappedHandoffSummaryStore) Find(code string) (*CappedHandoffSummary, bool) {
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

func (c *CachedCappedHandoffSummaryStore) Save(item *CappedHandoffSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedHandoffSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedHandoffSummaryStore) List() []*CappedHandoffSummary {
	return c.Inner.List()
}

func NewCachedCappedHandoffSummaryStore(inner CappedHandoffSummaryStore, ttl int, clockValue clock.Clock) CappedHandoffSummaryStore {
	return &CachedCappedHandoffSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedHandoffSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedHandoffSummaryQuery selects capped handoff summaries. Empty fields match all.
type CappedHandoffSummaryQuery struct {
	Unit        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *CappedHandoffSummaryQuery) Matches(item *CappedHandoffSummary) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedHandoffSummaryQuery) Apply(items []*CappedHandoffSummary) []*CappedHandoffSummary {
	matched := collections.Filter(items, func(candidate *CappedHandoffSummary) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedHandoffSummaries(store CappedHandoffSummaryStore, query *CappedHandoffSummaryQuery) []*CappedHandoffSummary {
	return query.Apply(store.List())
}

// CappedHandoffSummaryFactor is one step of the capped handoff summary calculation.
type CappedHandoffSummaryFactor interface {
	Describe() string
	Adjust(item *CappedHandoffSummary, value float64) float64
}

type CappedHandoffSummaryQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CappedHandoffSummaryFactor = (*CappedHandoffSummaryQuantityOffsetAdjuster)(nil)

func (c *CappedHandoffSummaryQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CappedHandoffSummaryQuantityOffsetAdjuster) Adjust(item *CappedHandoffSummary, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type MinimumCappedHandoffSummaryAdjuster struct {
	Minimum float64
}

var _ CappedHandoffSummaryFactor = (*MinimumCappedHandoffSummaryAdjuster)(nil)

func (m *MinimumCappedHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedHandoffSummaryAdjuster) Adjust(item *CappedHandoffSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCappedHandoffSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedHandoffSummaryFactor = (*FlaggedCappedHandoffSummaryAdjuster)(nil)

func (f *FlaggedCappedHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedHandoffSummaryAdjuster) Adjust(item *CappedHandoffSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingCappedHandoffSummaryAdjuster struct {
	Step float64
}

var _ CappedHandoffSummaryFactor = (*RoundingCappedHandoffSummaryAdjuster)(nil)

func (r *RoundingCappedHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCappedHandoffSummaryAdjuster) Adjust(item *CappedHandoffSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapCappedHandoffSummaryAdjuster struct {
	Cap float64
}

var _ CappedHandoffSummaryFactor = (*CapCappedHandoffSummaryAdjuster)(nil)

func (c *CapCappedHandoffSummaryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedHandoffSummaryAdjuster) Adjust(item *CappedHandoffSummary, value float64) float64 {
	return min(value, c.Cap)
}

// CappedHandoffSummaryEngine runs the capped handoff summary steps in order and keeps a trace of each.
type CappedHandoffSummaryEngine struct {
	Steps   []CappedHandoffSummaryFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedHandoffSummaryEngine) Evaluate(item *CappedHandoffSummary) float64 {
	current := item.MeasuredValue()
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

func (c *CappedHandoffSummaryEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedHandoffSummaryEngine) EvaluateAll(items []*CappedHandoffSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCappedHandoffSummaryEngine(flagsValue *flags.Registry) *CappedHandoffSummaryEngine {
	return &CappedHandoffSummaryEngine{
		Steps: []CappedHandoffSummaryFactor{
			&CappedHandoffSummaryQuantityOffsetAdjuster{Weight: 0.38},
			&MinimumCappedHandoffSummaryAdjuster{Minimum: 43.9},
			&FlaggedCappedHandoffSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-handoff-summary-adaptive",
				Percent: 8.2,
			},
			&RoundingCappedHandoffSummaryAdjuster{Step: 1.0},
			&CapCappedHandoffSummaryAdjuster{Cap: 10927.0},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 32313.4,
	}
}

// CappedHandoffSummaryReport totals of capped handoff summaries by unit.
type CappedHandoffSummaryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CappedHandoffSummaryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CappedHandoffSummaryReport) Render() string {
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

func BuildCappedHandoffSummaryReport(title string, items []*CappedHandoffSummary, clockValue clock.Clock) *CappedHandoffSummaryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &CappedHandoffSummaryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CappedHandoffSummaryBudgetFit counts how many amounts fit in a budget of 21569.0, in order.
func CappedHandoffSummaryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 21569.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCappedHandoffSummary runs the default retry policy against a probe that succeeds late.
func ProbeCappedHandoffSummary() int {
	policy := retry.DefaultPolicy("capped-handoff-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyCappedHandoffSummary names the band a capped handoff summary score falls in.
func ClassifyCappedHandoffSummary(score float64) string {
	if score < 9.9 {
		return "minimal"
	}
	if score < 28.6 {
		return "medium"
	}
	return "watch"
}

// NormalizeCappedHandoffSummaryCode puts a capped handoff summary code in its canonical CHS- form.
func NormalizeCappedHandoffSummaryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CHS-") {
		return clean
	}
	return fmt.Sprintf("CHS-%v", strings.ReplaceAll(clean, " ", "-"))
}
