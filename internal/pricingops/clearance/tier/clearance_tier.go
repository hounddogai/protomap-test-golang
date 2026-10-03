// Package tier holds the clearance tier records of pricingops's clearance work, and the rules, stores, and
// calculations around them.
package tier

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

// ClearanceTierStatus where a clearance tier is in its life cycle.
type ClearanceTierStatus string

const (
	ClearanceTierStatusNew     ClearanceTierStatus = "new"
	ClearanceTierStatusQueued  ClearanceTierStatus = "queued"
	ClearanceTierStatusRunning ClearanceTierStatus = "running"
	ClearanceTierStatusDone    ClearanceTierStatus = "done"
	ClearanceTierStatusFailed  ClearanceTierStatus = "failed"
)

// ClearanceTier is a clearance tier. Its code is unique within a tenant.
type ClearanceTier struct {
	Code         string
	Name         string
	WindowDays   int
	MarginRate   float64
	Minimum      float64
	DiscountRate float64
	Revision     int
	Status       ClearanceTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceTier) IsTerminal() bool {
	switch c.Status {
	case ClearanceTierStatusFailed:
		return true
	}
	return false
}

func (c *ClearanceTier) CanMoveTo(next ClearanceTierStatus) bool {
	switch c.Status {
	case ClearanceTierStatusNew:
		switch next {
		case ClearanceTierStatusRunning:
			return true
		}
		return false
	case ClearanceTierStatusQueued:
		return next == ClearanceTierStatusRunning
	case ClearanceTierStatusRunning:
		switch next {
		case ClearanceTierStatusDone, ClearanceTierStatusFailed:
			return true
		}
		return false
	case ClearanceTierStatusDone:
		return next == ClearanceTierStatusFailed
	}
	return false
}

func (c *ClearanceTier) MoveTo(next ClearanceTierStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance tier %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *ClearanceTier) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Name)
}

func (c *ClearanceTier) AdjustedValue() float64 {
	return math.Round((c.MarginRate-c.DiscountRate)*100) / 100
}

func (c *ClearanceTier) Copy() *ClearanceTier {
	return &ClearanceTier{
		Code:         c.Code,
		Name:         c.Name,
		WindowDays:   c.WindowDays,
		MarginRate:   c.MarginRate,
		Minimum:      c.Minimum,
		DiscountRate: c.DiscountRate,
		Revision:     c.Revision,
		Status:       c.Status,
	}
}

func (c *ClearanceTier) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewClearanceTier starts a clearance tier in status new.
func NewClearanceTier(code string, name string) *ClearanceTier {
	return &ClearanceTier{
		Code:         code,
		Name:         name,
		WindowDays:   0,
		MarginRate:   0.0,
		Minimum:      0.0,
		DiscountRate: 0.0,
		Revision:     0,
		Status:       ClearanceTierStatusNew,
	}
}

// ClearanceTierRule is a rule a clearance tier must pass. Check returns its problems, or none.
type ClearanceTierRule interface {
	Check(item *ClearanceTier) []string
}

type ClearanceTierRequiredCodeRule struct {
	Message string
}

var _ ClearanceTierRule = (*ClearanceTierRequiredCodeRule)(nil)

func (c *ClearanceTierRequiredCodeRule) Check(item *ClearanceTier) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceTierWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ ClearanceTierRule = (*ClearanceTierWindowDaysRangeRule)(nil)

func (c *ClearanceTierWindowDaysRangeRule) Check(item *ClearanceTier) []string {
	value := item.WindowDays
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, c.Max))
	}
	return problems
}

type ClearanceTierRequiredNameRule struct {
	Message string
}

var _ ClearanceTierRule = (*ClearanceTierRequiredNameRule)(nil)

func (c *ClearanceTierRequiredNameRule) Check(item *ClearanceTier) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceTierNameLengthRule struct {
	MaxLength int
}

var _ ClearanceTierRule = (*ClearanceTierNameLengthRule)(nil)

func (c *ClearanceTierNameLengthRule) Check(item *ClearanceTier) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceTierValidator runs every rule of a clearance tier.
type ClearanceTierValidator struct {
	Rules []ClearanceTierRule
}

func (c *ClearanceTierValidator) Validate(item *ClearanceTier) []string {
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

func (c *ClearanceTierValidator) RequireValid(item *ClearanceTier) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceTierValidator) ValidateAll(items []*ClearanceTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceTierValidator() *ClearanceTierValidator {
	return &ClearanceTierValidator{
		Rules: []ClearanceTierRule{
			&ClearanceTierRequiredCodeRule{Message: "clearance tier needs a value"},
			&ClearanceTierWindowDaysRangeRule{Min: 1000, Max: 86400},
			&ClearanceTierRequiredNameRule{Message: "clearance tier needs an entry"},
			&ClearanceTierNameLengthRule{MaxLength: 16},
		},
	}
}

// ClearanceTierStore keeps clearance tiers by code.
type ClearanceTierStore interface {
	Find(code string) (*ClearanceTier, bool)
	Save(item *ClearanceTier)
	Remove(code string) bool
	List() []*ClearanceTier
}

// MemoryClearanceTierStore keeps records in memory, in the order they were first saved.
type MemoryClearanceTierStore struct {
	Items map[string]*ClearanceTier
	Order []string
}

var _ ClearanceTierStore = (*MemoryClearanceTierStore)(nil)

func (m *MemoryClearanceTierStore) Find(code string) (*ClearanceTier, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceTierStore) Save(item *ClearanceTier) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceTierStore) Remove(code string) bool {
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

func (m *MemoryClearanceTierStore) List() []*ClearanceTier {
	out := []*ClearanceTier{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceTierStore() ClearanceTierStore {
	return &MemoryClearanceTierStore{Items: map[string]*ClearanceTier{}, Order: []string{}}
}

// CachedClearanceTierStore serves reads from a short-lived cache in front of another store.
type CachedClearanceTierStore struct {
	Inner  ClearanceTierStore
	Cache  *cache.TTLCache[*ClearanceTier]
	Hits   int
	Misses int
}

var _ ClearanceTierStore = (*CachedClearanceTierStore)(nil)

func (c *CachedClearanceTierStore) Find(code string) (*ClearanceTier, bool) {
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

func (c *CachedClearanceTierStore) Save(item *ClearanceTier) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceTierStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceTierStore) List() []*ClearanceTier {
	return c.Inner.List()
}

func NewCachedClearanceTierStore(inner ClearanceTierStore, ttl int, clockValue clock.Clock) ClearanceTierStore {
	return &CachedClearanceTierStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceTier](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceTierQuery selects clearance tiers. Empty fields match all.
type ClearanceTierQuery struct {
	Name        string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (c *ClearanceTierQuery) Matches(item *ClearanceTier) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Revision < c.MinRevision {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceTierQuery) Apply(items []*ClearanceTier) []*ClearanceTier {
	matched := collections.Filter(items, func(candidate *ClearanceTier) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceTiers(store ClearanceTierStore, query *ClearanceTierQuery) []*ClearanceTier {
	return query.Apply(store.List())
}

// ClearanceTierStep is one step of the clearance tier calculation.
type ClearanceTierStep interface {
	Describe() string
	Adjust(item *ClearanceTier, value float64) float64
}

type MinimumClearanceTierAdjuster struct {
	Minimum float64
}

var _ ClearanceTierStep = (*MinimumClearanceTierAdjuster)(nil)

func (m *MinimumClearanceTierAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumClearanceTierAdjuster) Adjust(item *ClearanceTier, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameClearanceTierAdjuster struct {
	Factors map[string]float64
}

var _ ClearanceTierStep = (*NameClearanceTierAdjuster)(nil)

func (n *NameClearanceTierAdjuster) Describe() string {
	return "by name"
}

func (n *NameClearanceTierAdjuster) Adjust(item *ClearanceTier, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedClearanceTierAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceTierStep = (*FlaggedClearanceTierAdjuster)(nil)

func (f *FlaggedClearanceTierAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceTierAdjuster) Adjust(item *ClearanceTier, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredClearanceTierAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceTierStep = (*TieredClearanceTierAdjuster)(nil)

func (tcta *TieredClearanceTierAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcta.Bounds))
}

func (tcta *TieredClearanceTierAdjuster) Adjust(item *ClearanceTier, value float64) float64 {
	for index := range len(tcta.Bounds) {
		if value <= tcta.Bounds[index] && index < len(tcta.Rates) {
			return value * tcta.Rates[index]
		}
	}
	return value
}

type CapClearanceTierAdjuster struct {
	Cap float64
}

var _ ClearanceTierStep = (*CapClearanceTierAdjuster)(nil)

func (c *CapClearanceTierAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceTierAdjuster) Adjust(item *ClearanceTier, value float64) float64 {
	return min(value, c.Cap)
}

// ClearanceTierEngine runs the clearance tier steps in order and keeps a trace of each.
type ClearanceTierEngine struct {
	Steps   []ClearanceTierStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceTierEngine) Compute(item *ClearanceTier) float64 {
	current := item.AdjustedValue()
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

func (c *ClearanceTierEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceTierEngine) EvaluateAll(items []*ClearanceTier) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultClearanceTierEngine(flagsValue *flags.Registry) *ClearanceTierEngine {
	return &ClearanceTierEngine{
		Steps: []ClearanceTierStep{
			&MinimumClearanceTierAdjuster{Minimum: 42.7},
			&NameClearanceTierAdjuster{Factors: map[string]float64{"retail": 1.32, "west": 1.08}},
			&FlaggedClearanceTierAdjuster{Flags: flagsValue, Flag: "clearance-tier-default", Percent: 6.9},
			&TieredClearanceTierAdjuster{
				Bounds: []float64{4118.0, 6111.0, 6602.0},
				Rates:  []float64{1.16, 0.82, 0.97},
			},
			&CapClearanceTierAdjuster{Cap: 49153.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 39667.3,
	}
}

// ClearanceTierReport totals of clearance tiers by name.
type ClearanceTierReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceTierReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceTierReport) Render() string {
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

func BuildClearanceTierReport(title string, items []*ClearanceTier, clockValue clock.Clock) *ClearanceTierReport {
	groups := collections.GroupBy(items, func(entry *ClearanceTier) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceTier) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceTierReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClearanceTierService moves clearance tiers through their life cycle and keeps a journal of what it did.
type ClearanceTierService struct {
	Store     ClearanceTierStore
	Validator *ClearanceTierValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClearanceTierEngine
}

func (c *ClearanceTierService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearanceTierService) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance tier %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearanceTierStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ClearanceTierService) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance tier %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearanceTierStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ClearanceTierService) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("clearance tier %v not found", code)
	}
	result := c.Engine.Compute(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClearanceTierService) Audit(cutoff int) int {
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

func NewClearanceTierService(store ClearanceTierStore, clockValue clock.Clock, flagsValue *flags.Registry) *ClearanceTierService {
	return &ClearanceTierService{
		Store:     store,
		Validator: DefaultClearanceTierValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClearanceTierEngine(flagsValue),
	}
}

func ClearanceTierSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func MergeClearanceTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeClearanceTierCode puts a clearance tier code in its canonical CT- form.
func NormalizeClearanceTierCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CT-") {
		return clean
	}
	return fmt.Sprintf("CT-%v", strings.ReplaceAll(clean, " ", "-"))
}
