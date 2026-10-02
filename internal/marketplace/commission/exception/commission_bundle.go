package exception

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

// CommissionBundleStatus where a commission bundle is in its life cycle.
type CommissionBundleStatus string

const (
	CommissionBundleStatusProposed  CommissionBundleStatus = "proposed"
	CommissionBundleStatusApproved  CommissionBundleStatus = "approved"
	CommissionBundleStatusRejected  CommissionBundleStatus = "rejected"
	CommissionBundleStatusWithdrawn CommissionBundleStatus = "withdrawn"
)

// CommissionBundle is one commission bundle, with what the planners need to act on it.
type CommissionBundle struct {
	Code      string
	Title     string
	Revision  int
	Ratio     float64
	PromoCode string
	Score     float64
	VendorID  string
	Currency  string
	PackSize  int
	Margin    float64
	Status    CommissionBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionBundle) IsTerminal() bool {
	switch c.Status {
	case CommissionBundleStatusWithdrawn:
		return true
	}
	return false
}

func (c *CommissionBundle) CanMoveTo(next CommissionBundleStatus) bool {
	switch c.Status {
	case CommissionBundleStatusProposed:
		return next == CommissionBundleStatusApproved || next == CommissionBundleStatusWithdrawn
	case CommissionBundleStatusApproved:
		return next == CommissionBundleStatusRejected || next == CommissionBundleStatusWithdrawn
	case CommissionBundleStatusRejected:
		return next == CommissionBundleStatusWithdrawn
	}
	return false
}

func (c *CommissionBundle) MoveTo(next CommissionBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CommissionBundle) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CommissionBundle) AdjustedValue() float64 {
	return math.Round((c.Ratio-float64(c.PackSize))*100) / 100
}

func (c *CommissionBundle) Copy() *CommissionBundle {
	return &CommissionBundle{
		Code:      c.Code,
		Title:     c.Title,
		Revision:  c.Revision,
		Ratio:     c.Ratio,
		PromoCode: c.PromoCode,
		Score:     c.Score,
		VendorID:  c.VendorID,
		Currency:  c.Currency,
		PackSize:  c.PackSize,
		Margin:    c.Margin,
		Status:    c.Status,
	}
}

func (c *CommissionBundle) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCommissionBundle starts a commission bundle in status proposed.
func NewCommissionBundle(code string, title string) *CommissionBundle {
	return &CommissionBundle{
		Code:      code,
		Title:     title,
		Revision:  0,
		Ratio:     0.0,
		PromoCode: "",
		Score:     0.0,
		VendorID:  "",
		Currency:  "",
		PackSize:  0,
		Margin:    0.0,
		Status:    CommissionBundleStatusProposed,
	}
}

// CommissionBundleRule is a rule a commission bundle must pass. Check returns its problems, or none.
type CommissionBundleRule interface {
	Check(item *CommissionBundle) []string
}

type CommissionBundleCodePrefixRule struct {
	Prefix string
}

var _ CommissionBundleRule = (*CommissionBundleCodePrefixRule)(nil)

func (c *CommissionBundleCodePrefixRule) Check(item *CommissionBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionBundlePackSizeRangeRule struct {
	Min int
	Max int
}

var _ CommissionBundleRule = (*CommissionBundlePackSizeRangeRule)(nil)

func (c *CommissionBundlePackSizeRangeRule) Check(item *CommissionBundle) []string {
	value := item.PackSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, c.Max))
	}
	return problems
}

type CommissionBundleRequiredPromoCodeRule struct {
	Message string
}

var _ CommissionBundleRule = (*CommissionBundleRequiredPromoCodeRule)(nil)

func (c *CommissionBundleRequiredPromoCodeRule) Check(item *CommissionBundle) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionBundleCodeLengthRule struct {
	MaxLength int
}

var _ CommissionBundleRule = (*CommissionBundleCodeLengthRule)(nil)

func (c *CommissionBundleCodeLengthRule) Check(item *CommissionBundle) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionBundleRatioRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionBundleRule = (*CommissionBundleRatioRangeRule)(nil)

func (c *CommissionBundleRatioRangeRule) Check(item *CommissionBundle) []string {
	value := item.Ratio
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionBundlePromoCodeLengthRule struct {
	MaxLength int
}

var _ CommissionBundleRule = (*CommissionBundlePromoCodeLengthRule)(nil)

func (c *CommissionBundlePromoCodeLengthRule) Check(item *CommissionBundle) []string {
	size := len(item.PromoCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CommissionBundleValidator runs every rule of a commission bundle.
type CommissionBundleValidator struct {
	Rules []CommissionBundleRule
}

func (c *CommissionBundleValidator) Validate(item *CommissionBundle) []string {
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

func (c *CommissionBundleValidator) RequireValid(item *CommissionBundle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionBundleValidator) ValidateAll(items []*CommissionBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionBundleValidator() *CommissionBundleValidator {
	return &CommissionBundleValidator{
		Rules: []CommissionBundleRule{
			&CommissionBundleCodePrefixRule{Prefix: "X"},
			&CommissionBundlePackSizeRangeRule{Min: 32, Max: 64},
			&CommissionBundleRequiredPromoCodeRule{Message: "commission bundle needs a value"},
			&CommissionBundleCodeLengthRule{MaxLength: 16},
			&CommissionBundleRatioRangeRule{Min: 0.0, Max: 1429.3},
			&CommissionBundlePromoCodeLengthRule{MaxLength: 1000},
		},
	}
}

// CommissionBundleStore keeps commission bundles by code.
type CommissionBundleStore interface {
	Find(code string) (*CommissionBundle, bool)
	Save(item *CommissionBundle)
	Remove(code string) bool
	List() []*CommissionBundle
}

// MemoryCommissionBundleStore keeps records in memory, in the order they were first saved.
type MemoryCommissionBundleStore struct {
	Items map[string]*CommissionBundle
	Order []string
}

var _ CommissionBundleStore = (*MemoryCommissionBundleStore)(nil)

func (m *MemoryCommissionBundleStore) Find(code string) (*CommissionBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionBundleStore) Save(item *CommissionBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionBundleStore) Remove(code string) bool {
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

func (m *MemoryCommissionBundleStore) List() []*CommissionBundle {
	out := []*CommissionBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionBundleStore() CommissionBundleStore {
	return &MemoryCommissionBundleStore{Items: map[string]*CommissionBundle{}, Order: []string{}}
}

// CachedCommissionBundleStore serves reads from a short-lived cache in front of another store.
type CachedCommissionBundleStore struct {
	Inner  CommissionBundleStore
	Cache  *cache.TTLCache[*CommissionBundle]
	Hits   int
	Misses int
}

var _ CommissionBundleStore = (*CachedCommissionBundleStore)(nil)

func (c *CachedCommissionBundleStore) Find(code string) (*CommissionBundle, bool) {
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

func (c *CachedCommissionBundleStore) Save(item *CommissionBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionBundleStore) List() []*CommissionBundle {
	return c.Inner.List()
}

func NewCachedCommissionBundleStore(inner CommissionBundleStore, ttl int, clockValue clock.Clock) CommissionBundleStore {
	return &CachedCommissionBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionBundle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionBundleQuery selects commission bundles. Empty fields match all.
type CommissionBundleQuery struct {
	Title    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (c *CommissionBundleQuery) Matches(item *CommissionBundle) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Ratio < c.MinRatio {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionBundleQuery) Apply(items []*CommissionBundle) []*CommissionBundle {
	matched := collections.Filter(items, func(candidate *CommissionBundle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionBundles(store CommissionBundleStore, query *CommissionBundleQuery) []*CommissionBundle {
	return query.Apply(store.List())
}

// CommissionBundleModifier is one step of the commission bundle calculation.
type CommissionBundleModifier interface {
	Describe() string
	Adjust(item *CommissionBundle, value float64) float64
}

type TieredCommissionBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionBundleModifier = (*TieredCommissionBundleAdjuster)(nil)

func (tcba *TieredCommissionBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcba.Bounds))
}

func (tcba *TieredCommissionBundleAdjuster) Adjust(item *CommissionBundle, value float64) float64 {
	for index := range len(tcba.Bounds) {
		if value <= tcba.Bounds[index] && index < len(tcba.Rates) {
			return value * tcba.Rates[index]
		}
	}
	return value
}

type MinimumCommissionBundleAdjuster struct {
	Minimum float64
}

var _ CommissionBundleModifier = (*MinimumCommissionBundleAdjuster)(nil)

func (m *MinimumCommissionBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionBundleAdjuster) Adjust(item *CommissionBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCommissionBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionBundleModifier = (*FlaggedCommissionBundleAdjuster)(nil)

func (f *FlaggedCommissionBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionBundleAdjuster) Adjust(item *CommissionBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CommissionBundleEngine runs the commission bundle steps in order and keeps a trace of each.
type CommissionBundleEngine struct {
	Steps   []CommissionBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionBundleEngine) Run(item *CommissionBundle) float64 {
	current := item.AdjustedValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CommissionBundleEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionBundleEngine) EvaluateAll(items []*CommissionBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCommissionBundleEngine(flagsValue *flags.Registry) *CommissionBundleEngine {
	return &CommissionBundleEngine{
		Steps: []CommissionBundleModifier{
			&TieredCommissionBundleAdjuster{
				Bounds: []float64{2620.0, 3079.0, 4633.0, 8177.0},
				Rates:  []float64{1.06, 1.19, 1.13, 1.06},
			},
			&MinimumCommissionBundleAdjuster{Minimum: 29.2},
			&FlaggedCommissionBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-bundle-pending",
				Percent: -3.2,
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 20878.5,
	}
}

// CommissionBundleReport totals of commission bundles by title.
type CommissionBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionBundleReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCommissionBundleReport(title string, items []*CommissionBundle, clockValue clock.Clock) *CommissionBundleReport {
	groups := collections.GroupBy(items, func(entry *CommissionBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionBundle) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CommissionBundleWorkflow moves commission bundles through their life cycle and keeps a journal of what it
// did.
type CommissionBundleWorkflow struct {
	Store     CommissionBundleStore
	Validator *CommissionBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionBundleEngine
}

func (c *CommissionBundleWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionBundleWorkflow) Advance(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission bundle %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionBundleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CommissionBundleWorkflow) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission bundle %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionBundleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CommissionBundleWorkflow) Estimate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission bundle %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionBundleWorkflow) Scan(cutoff int) int {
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

func NewCommissionBundleWorkflow(store CommissionBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *CommissionBundleWorkflow {
	return &CommissionBundleWorkflow{
		Store:     store,
		Validator: DefaultCommissionBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionBundleEngine(flagsValue),
	}
}

// ClassifyCommissionBundle names the band a commission bundle score falls in.
func ClassifyCommissionBundle(score float64) string {
	if score < 39.4 {
		return "minimal"
	}
	if score < 75.6 {
		return "ok"
	}
	if score < 76.0 {
		return "low"
	}
	if score < 84.5 {
		return "elevated"
	}
	return "watch"
}

func CommissionBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.08
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CommissionBundleBudgetFit counts how many amounts fit in a budget of 95805.0, in order.
func CommissionBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95805.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
