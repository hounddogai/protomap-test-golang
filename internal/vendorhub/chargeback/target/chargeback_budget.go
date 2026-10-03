package target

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

// ChargebackBudgetStatus where a chargeback budget is in its life cycle.
type ChargebackBudgetStatus string

const (
	ChargebackBudgetStatusRequested ChargebackBudgetStatus = "requested"
	ChargebackBudgetStatusGranted   ChargebackBudgetStatus = "granted"
	ChargebackBudgetStatusRevoked   ChargebackBudgetStatus = "revoked"
	ChargebackBudgetStatusExpired   ChargebackBudgetStatus = "expired"
)

// ChargebackBudget is a chargeback budget as the chargeback team keeps it.
type ChargebackBudget struct {
	Code         string
	Name         string
	LeadTimeDays int
	Channel      string
	Label        string
	Margin       float64
	Unit         string
	Archived     bool
	GraceDays    int
	Status       ChargebackBudgetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackBudget) IsTerminal() bool {
	switch c.Status {
	case ChargebackBudgetStatusExpired:
		return true
	}
	return false
}

func (c *ChargebackBudget) CanMoveTo(next ChargebackBudgetStatus) bool {
	switch c.Status {
	case ChargebackBudgetStatusRequested:
		return next == ChargebackBudgetStatusRevoked
	case ChargebackBudgetStatusGranted:
		switch next {
		case ChargebackBudgetStatusRevoked:
			return true
		}
		return false
	case ChargebackBudgetStatusRevoked:
		return next == ChargebackBudgetStatusExpired
	}
	return false
}

func (c *ChargebackBudget) MoveTo(next ChargebackBudgetStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback budget %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ChargebackBudget) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *ChargebackBudget) EffectiveVolume() float64 {
	return math.Round(float64(c.LeadTimeDays)*float64(c.GraceDays)*100) / 100
}

func (c *ChargebackBudget) Copy() *ChargebackBudget {
	return &ChargebackBudget{
		Code:         c.Code,
		Name:         c.Name,
		LeadTimeDays: c.LeadTimeDays,
		Channel:      c.Channel,
		Label:        c.Label,
		Margin:       c.Margin,
		Unit:         c.Unit,
		Archived:     c.Archived,
		GraceDays:    c.GraceDays,
		Status:       c.Status,
	}
}

func (c *ChargebackBudget) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewChargebackBudget starts a chargeback budget in status requested.
func NewChargebackBudget(code string, name string) *ChargebackBudget {
	return &ChargebackBudget{
		Code:         code,
		Name:         name,
		LeadTimeDays: 0,
		Channel:      "",
		Label:        "",
		Margin:       0.0,
		Unit:         "",
		Archived:     false,
		GraceDays:    0,
		Status:       ChargebackBudgetStatusRequested,
	}
}

// ChargebackBudgetRule is a rule a chargeback budget must pass. Check returns its problems, or none.
type ChargebackBudgetRule interface {
	Check(item *ChargebackBudget) []string
}

type ChargebackBudgetRequiredChannelRule struct {
	Message string
}

var _ ChargebackBudgetRule = (*ChargebackBudgetRequiredChannelRule)(nil)

func (c *ChargebackBudgetRequiredChannelRule) Check(item *ChargebackBudget) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackBudgetRequiredCodeRule struct {
	Message string
}

var _ ChargebackBudgetRule = (*ChargebackBudgetRequiredCodeRule)(nil)

func (c *ChargebackBudgetRequiredCodeRule) Check(item *ChargebackBudget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackBudgetNameLengthRule struct {
	MaxLength int
}

var _ ChargebackBudgetRule = (*ChargebackBudgetNameLengthRule)(nil)

func (c *ChargebackBudgetNameLengthRule) Check(item *ChargebackBudget) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackBudgetLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ ChargebackBudgetRule = (*ChargebackBudgetLeadTimeDaysRangeRule)(nil)

func (c *ChargebackBudgetLeadTimeDaysRangeRule) Check(item *ChargebackBudget) []string {
	value := item.LeadTimeDays
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("lead time days %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackBudgetAllowedLabelRule struct {
	Allowed []string
}

var _ ChargebackBudgetRule = (*ChargebackBudgetAllowedLabelRule)(nil)

func (c *ChargebackBudgetAllowedLabelRule) Check(item *ChargebackBudget) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is expired", item.Label)}
	}
	return []string{}
}

// ChargebackBudgetValidator runs every rule of a chargeback budget.
type ChargebackBudgetValidator struct {
	Rules []ChargebackBudgetRule
}

func (c *ChargebackBudgetValidator) Validate(item *ChargebackBudget) []string {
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

func (c *ChargebackBudgetValidator) RequireValid(item *ChargebackBudget) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackBudgetValidator) ValidateAll(items []*ChargebackBudget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackBudgetValidator() *ChargebackBudgetValidator {
	return &ChargebackBudgetValidator{
		Rules: []ChargebackBudgetRule{
			&ChargebackBudgetRequiredChannelRule{Message: "chargeback budget needs this field"},
			&ChargebackBudgetRequiredCodeRule{Message: "chargeback budget needs this field"},
			&ChargebackBudgetNameLengthRule{MaxLength: 16},
			&ChargebackBudgetLeadTimeDaysRangeRule{Min: 16, Max: 80},
			&ChargebackBudgetAllowedLabelRule{Allowed: []string{"legacy", "primary"}},
		},
	}
}

// ChargebackBudgetStore keeps chargeback budgets by code.
type ChargebackBudgetStore interface {
	Find(code string) (*ChargebackBudget, bool)
	Save(item *ChargebackBudget)
	Remove(code string) bool
	List() []*ChargebackBudget
}

// MemoryChargebackBudgetStore keeps records in memory, in the order they were first saved.
type MemoryChargebackBudgetStore struct {
	Items map[string]*ChargebackBudget
	Order []string
}

var _ ChargebackBudgetStore = (*MemoryChargebackBudgetStore)(nil)

func (m *MemoryChargebackBudgetStore) Find(code string) (*ChargebackBudget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackBudgetStore) Save(item *ChargebackBudget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackBudgetStore) Remove(code string) bool {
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

func (m *MemoryChargebackBudgetStore) List() []*ChargebackBudget {
	out := []*ChargebackBudget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackBudgetStore() ChargebackBudgetStore {
	return &MemoryChargebackBudgetStore{Items: map[string]*ChargebackBudget{}, Order: []string{}}
}

// CachedChargebackBudgetStore serves reads from a short-lived cache in front of another store.
type CachedChargebackBudgetStore struct {
	Inner  ChargebackBudgetStore
	Cache  *cache.TTLCache[*ChargebackBudget]
	Hits   int
	Misses int
}

var _ ChargebackBudgetStore = (*CachedChargebackBudgetStore)(nil)

func (c *CachedChargebackBudgetStore) Find(code string) (*ChargebackBudget, bool) {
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

func (c *CachedChargebackBudgetStore) Save(item *ChargebackBudget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackBudgetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackBudgetStore) List() []*ChargebackBudget {
	return c.Inner.List()
}

func NewCachedChargebackBudgetStore(inner ChargebackBudgetStore, ttl int, clockValue clock.Clock) ChargebackBudgetStore {
	return &CachedChargebackBudgetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackBudget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackBudgetQuery selects chargeback budgets. Empty fields match all.
type ChargebackBudgetQuery struct {
	Channel      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (c *ChargebackBudgetQuery) Matches(item *ChargebackBudget) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.GraceDays < c.MinGraceDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackBudgetQuery) Apply(items []*ChargebackBudget) []*ChargebackBudget {
	matched := collections.Filter(items, func(candidate *ChargebackBudget) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackBudgets(store ChargebackBudgetStore, query *ChargebackBudgetQuery) []*ChargebackBudget {
	return query.Apply(store.List())
}

// ChargebackBudgetFactor is one step of the chargeback budget calculation.
type ChargebackBudgetFactor interface {
	Describe() string
	Adjust(item *ChargebackBudget, value float64) float64
}

type PercentChargebackBudgetAdjuster struct {
	Percent float64
}

var _ ChargebackBudgetFactor = (*PercentChargebackBudgetAdjuster)(nil)

func (p *PercentChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackBudgetAdjuster) Adjust(item *ChargebackBudget, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingChargebackBudgetAdjuster struct {
	Step float64
}

var _ ChargebackBudgetFactor = (*RoundingChargebackBudgetAdjuster)(nil)

func (r *RoundingChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackBudgetAdjuster) Adjust(item *ChargebackBudget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedChargebackBudgetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackBudgetFactor = (*FlaggedChargebackBudgetAdjuster)(nil)

func (f *FlaggedChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackBudgetAdjuster) Adjust(item *ChargebackBudget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredChargebackBudgetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackBudgetFactor = (*TieredChargebackBudgetAdjuster)(nil)

func (tcba *TieredChargebackBudgetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcba.Bounds))
}

func (tcba *TieredChargebackBudgetAdjuster) Adjust(item *ChargebackBudget, value float64) float64 {
	for index := range len(tcba.Bounds) {
		if value <= tcba.Bounds[index] && index < len(tcba.Rates) {
			return value * tcba.Rates[index]
		}
	}
	return value
}

// ChargebackBudgetEngine runs the chargeback budget steps in order and keeps a trace of each.
type ChargebackBudgetEngine struct {
	Steps   []ChargebackBudgetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackBudgetEngine) Run(item *ChargebackBudget) float64 {
	current := item.EffectiveVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackBudgetEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackBudgetEngine) EvaluateAll(items []*ChargebackBudget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChargebackBudgetEngine(flagsValue *flags.Registry) *ChargebackBudgetEngine {
	return &ChargebackBudgetEngine{
		Steps: []ChargebackBudgetFactor{
			&PercentChargebackBudgetAdjuster{Percent: -11.9},
			&RoundingChargebackBudgetAdjuster{Step: 0.5},
			&FlaggedChargebackBudgetAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-budget-pending",
				Percent: -8.2,
			},
			&TieredChargebackBudgetAdjuster{Bounds: []float64{4485.0, 4806.0}, Rates: []float64{0.95, 0.98}},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 64412.9,
	}
}

// ChargebackBudgetReport totals of chargeback budgets by channel.
type ChargebackBudgetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackBudgetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackBudgetReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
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

func BuildChargebackBudgetReport(title string, items []*ChargebackBudget, clockValue clock.Clock) *ChargebackBudgetReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &ChargebackBudgetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ChargebackBudgetCoordinator moves chargeback budgets through their life cycle and keeps a journal of what
// it did.
type ChargebackBudgetCoordinator struct {
	Store     ChargebackBudgetStore
	Validator *ChargebackBudgetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackBudgetEngine
}

func (c *ChargebackBudgetCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackBudgetCoordinator) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback budget %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackBudgetStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *ChargebackBudgetCoordinator) Complete(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback budget %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackBudgetStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *ChargebackBudgetCoordinator) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback budget %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackBudgetCoordinator) ReviewStale(cutoff int) int {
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

func NewChargebackBudgetCoordinator(store ChargebackBudgetStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChargebackBudgetCoordinator {
	return &ChargebackBudgetCoordinator{
		Store:     store,
		Validator: DefaultChargebackBudgetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackBudgetEngine(flagsValue),
	}
}

func MergeChargebackBudgetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeChargebackBudget runs the default retry policy against a probe that succeeds late.
func ProbeChargebackBudget() int {
	policy := retry.DefaultPolicy("chargeback-budget")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
