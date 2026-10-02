package agreement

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

// GlobalCompetitorQuoteMappingStatus where a global competitor quote mapping is in its life cycle.
type GlobalCompetitorQuoteMappingStatus string

const (
	GlobalCompetitorQuoteMappingStatusCreated   GlobalCompetitorQuoteMappingStatus = "created"
	GlobalCompetitorQuoteMappingStatusValidated GlobalCompetitorQuoteMappingStatus = "validated"
	GlobalCompetitorQuoteMappingStatusPublished GlobalCompetitorQuoteMappingStatus = "published"
	GlobalCompetitorQuoteMappingStatusRetired   GlobalCompetitorQuoteMappingStatus = "retired"
)

// GlobalCompetitorQuoteMapping is one global competitor quote mapping, with what the planners need to act on
// it.
type GlobalCompetitorQuoteMapping struct {
	Code            string
	Label           string
	DurationMinutes int
	Region          string
	VendorID        string
	Visible         bool
	Cost            float64
	Minimum         float64
	Status          GlobalCompetitorQuoteMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalCompetitorQuoteMapping) IsTerminal() bool {
	switch g.Status {
	case GlobalCompetitorQuoteMappingStatusRetired:
		return true
	}
	return false
}

func (g *GlobalCompetitorQuoteMapping) CanMoveTo(next GlobalCompetitorQuoteMappingStatus) bool {
	switch g.Status {
	case GlobalCompetitorQuoteMappingStatusCreated:
		switch next {
		case GlobalCompetitorQuoteMappingStatusValidated, GlobalCompetitorQuoteMappingStatusPublished:
			return true
		}
		return false
	case GlobalCompetitorQuoteMappingStatusValidated:
		return next == GlobalCompetitorQuoteMappingStatusPublished || next == GlobalCompetitorQuoteMappingStatusRetired
	case GlobalCompetitorQuoteMappingStatusPublished:
		switch next {
		case GlobalCompetitorQuoteMappingStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalCompetitorQuoteMapping) MoveTo(next GlobalCompetitorQuoteMappingStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global competitor quote mapping %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalCompetitorQuoteMapping) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Label)
}

func (g *GlobalCompetitorQuoteMapping) AdjustedValue() float64 {
	return math.Round(g.Minimum*g.Cost*100) / 100
}

func (g *GlobalCompetitorQuoteMapping) Copy() *GlobalCompetitorQuoteMapping {
	return &GlobalCompetitorQuoteMapping{
		Code:            g.Code,
		Label:           g.Label,
		DurationMinutes: g.DurationMinutes,
		Region:          g.Region,
		VendorID:        g.VendorID,
		Visible:         g.Visible,
		Cost:            g.Cost,
		Minimum:         g.Minimum,
		Status:          g.Status,
	}
}

func (g *GlobalCompetitorQuoteMapping) GroupKey() string {
	return text.Normalize(g.Region)
}

// NewGlobalCompetitorQuoteMapping starts a global competitor quote mapping in status created.
func NewGlobalCompetitorQuoteMapping(code string, label string) *GlobalCompetitorQuoteMapping {
	return &GlobalCompetitorQuoteMapping{
		Code:            code,
		Label:           label,
		DurationMinutes: 0,
		Region:          "",
		VendorID:        "",
		Visible:         false,
		Cost:            0.0,
		Minimum:         0.0,
		Status:          GlobalCompetitorQuoteMappingStatusCreated,
	}
}

// GlobalCompetitorQuoteMappingRule is a rule a global competitor quote mapping must pass. Check returns its
// problems, or none.
type GlobalCompetitorQuoteMappingRule interface {
	Check(item *GlobalCompetitorQuoteMapping) []string
}

type GlobalCompetitorQuoteMappingLabelLengthRule struct {
	MaxLength int
}

var _ GlobalCompetitorQuoteMappingRule = (*GlobalCompetitorQuoteMappingLabelLengthRule)(nil)

func (g *GlobalCompetitorQuoteMappingLabelLengthRule) Check(item *GlobalCompetitorQuoteMapping) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCompetitorQuoteMappingVendorIDLengthRule struct {
	MaxLength int
}

var _ GlobalCompetitorQuoteMappingRule = (*GlobalCompetitorQuoteMappingVendorIDLengthRule)(nil)

func (g *GlobalCompetitorQuoteMappingVendorIDLengthRule) Check(item *GlobalCompetitorQuoteMapping) []string {
	size := len(item.VendorID)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCompetitorQuoteMappingCodeLengthRule struct {
	MaxLength int
}

var _ GlobalCompetitorQuoteMappingRule = (*GlobalCompetitorQuoteMappingCodeLengthRule)(nil)

func (g *GlobalCompetitorQuoteMappingCodeLengthRule) Check(item *GlobalCompetitorQuoteMapping) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalCompetitorQuoteMappingCodePrefixRule struct {
	Prefix string
}

var _ GlobalCompetitorQuoteMappingRule = (*GlobalCompetitorQuoteMappingCodePrefixRule)(nil)

func (g *GlobalCompetitorQuoteMappingCodePrefixRule) Check(item *GlobalCompetitorQuoteMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalCompetitorQuoteMappingCostRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalCompetitorQuoteMappingRule = (*GlobalCompetitorQuoteMappingCostRangeRule)(nil)

func (g *GlobalCompetitorQuoteMappingCostRangeRule) Check(item *GlobalCompetitorQuoteMapping) []string {
	value := item.Cost
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalCompetitorQuoteMappingRequiredCodeRule struct {
	Message string
}

var _ GlobalCompetitorQuoteMappingRule = (*GlobalCompetitorQuoteMappingRequiredCodeRule)(nil)

func (g *GlobalCompetitorQuoteMappingRequiredCodeRule) Check(item *GlobalCompetitorQuoteMapping) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalCompetitorQuoteMappingValidator runs every rule of a global competitor quote mapping.
type GlobalCompetitorQuoteMappingValidator struct {
	Rules []GlobalCompetitorQuoteMappingRule
}

func (g *GlobalCompetitorQuoteMappingValidator) Validate(item *GlobalCompetitorQuoteMapping) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalCompetitorQuoteMappingValidator) RequireValid(item *GlobalCompetitorQuoteMapping) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalCompetitorQuoteMappingValidator) ValidateAll(items []*GlobalCompetitorQuoteMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalCompetitorQuoteMappingValidator() *GlobalCompetitorQuoteMappingValidator {
	return &GlobalCompetitorQuoteMappingValidator{
		Rules: []GlobalCompetitorQuoteMappingRule{
			&GlobalCompetitorQuoteMappingLabelLengthRule{MaxLength: 255},
			&GlobalCompetitorQuoteMappingVendorIDLengthRule{MaxLength: 80},
			&GlobalCompetitorQuoteMappingCodeLengthRule{MaxLength: 16},
			&GlobalCompetitorQuoteMappingCodePrefixRule{Prefix: "X"},
			&GlobalCompetitorQuoteMappingCostRangeRule{Min: 7.8, Max: 1663.5},
			&GlobalCompetitorQuoteMappingRequiredCodeRule{
				Message: "global competitor quote mapping needs an entry",
			},
		},
	}
}

// GlobalCompetitorQuoteMappingStore keeps global competitor quote mappings by code.
type GlobalCompetitorQuoteMappingStore interface {
	Find(code string) (*GlobalCompetitorQuoteMapping, bool)
	Save(item *GlobalCompetitorQuoteMapping)
	Remove(code string) bool
	List() []*GlobalCompetitorQuoteMapping
}

// MemoryGlobalCompetitorQuoteMappingStore keeps records in memory, in the order they were first saved.
type MemoryGlobalCompetitorQuoteMappingStore struct {
	Items map[string]*GlobalCompetitorQuoteMapping
	Order []string
}

var _ GlobalCompetitorQuoteMappingStore = (*MemoryGlobalCompetitorQuoteMappingStore)(nil)

func (m *MemoryGlobalCompetitorQuoteMappingStore) Find(code string) (*GlobalCompetitorQuoteMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalCompetitorQuoteMappingStore) Save(item *GlobalCompetitorQuoteMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalCompetitorQuoteMappingStore) Remove(code string) bool {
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

func (m *MemoryGlobalCompetitorQuoteMappingStore) List() []*GlobalCompetitorQuoteMapping {
	out := []*GlobalCompetitorQuoteMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalCompetitorQuoteMappingStore() GlobalCompetitorQuoteMappingStore {
	return &MemoryGlobalCompetitorQuoteMappingStore{
		Items: map[string]*GlobalCompetitorQuoteMapping{},
		Order: []string{},
	}
}

// CachedGlobalCompetitorQuoteMappingStore serves reads from a short-lived cache in front of another store.
type CachedGlobalCompetitorQuoteMappingStore struct {
	Inner  GlobalCompetitorQuoteMappingStore
	Cache  *cache.TTLCache[*GlobalCompetitorQuoteMapping]
	Hits   int
	Misses int
}

var _ GlobalCompetitorQuoteMappingStore = (*CachedGlobalCompetitorQuoteMappingStore)(nil)

func (c *CachedGlobalCompetitorQuoteMappingStore) Find(code string) (*GlobalCompetitorQuoteMapping, bool) {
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

func (c *CachedGlobalCompetitorQuoteMappingStore) Save(item *GlobalCompetitorQuoteMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalCompetitorQuoteMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalCompetitorQuoteMappingStore) List() []*GlobalCompetitorQuoteMapping {
	return c.Inner.List()
}

func NewCachedGlobalCompetitorQuoteMappingStore(inner GlobalCompetitorQuoteMappingStore, ttl int, clockValue clock.Clock) GlobalCompetitorQuoteMappingStore {
	return &CachedGlobalCompetitorQuoteMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalCompetitorQuoteMapping](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalCompetitorQuoteMappingQuery selects global competitor quote mappings. Empty fields match all.
type GlobalCompetitorQuoteMappingQuery struct {
	Region     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (g *GlobalCompetitorQuoteMappingQuery) Matches(item *GlobalCompetitorQuoteMapping) bool {
	if g.Region != "" && text.Normalize(item.Region) != text.Normalize(g.Region) {
		return false
	}
	if item.Minimum < g.MinMinimum {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalCompetitorQuoteMappingQuery) Apply(items []*GlobalCompetitorQuoteMapping) []*GlobalCompetitorQuoteMapping {
	matched := collections.Filter(items, func(candidate *GlobalCompetitorQuoteMapping) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalCompetitorQuoteMappings(store GlobalCompetitorQuoteMappingStore, query *GlobalCompetitorQuoteMappingQuery) []*GlobalCompetitorQuoteMapping {
	return query.Apply(store.List())
}

// GlobalCompetitorQuoteMappingStep is one step of the global competitor quote mapping calculation.
type GlobalCompetitorQuoteMappingStep interface {
	Describe() string
	Adjust(item *GlobalCompetitorQuoteMapping, value float64) float64
}

type RoundingGlobalCompetitorQuoteMappingAdjuster struct {
	Step float64
}

var _ GlobalCompetitorQuoteMappingStep = (*RoundingGlobalCompetitorQuoteMappingAdjuster)(nil)

func (r *RoundingGlobalCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalCompetitorQuoteMappingAdjuster) Adjust(item *GlobalCompetitorQuoteMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumGlobalCompetitorQuoteMappingAdjuster struct {
	Minimum float64
}

var _ GlobalCompetitorQuoteMappingStep = (*MinimumGlobalCompetitorQuoteMappingAdjuster)(nil)

func (m *MinimumGlobalCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalCompetitorQuoteMappingAdjuster) Adjust(item *GlobalCompetitorQuoteMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredGlobalCompetitorQuoteMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalCompetitorQuoteMappingStep = (*TieredGlobalCompetitorQuoteMappingAdjuster)(nil)

func (tgcqma *TieredGlobalCompetitorQuoteMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgcqma.Bounds))
}

func (tgcqma *TieredGlobalCompetitorQuoteMappingAdjuster) Adjust(item *GlobalCompetitorQuoteMapping, value float64) float64 {
	for index := range len(tgcqma.Bounds) {
		if value <= tgcqma.Bounds[index] && index < len(tgcqma.Rates) {
			return value * tgcqma.Rates[index]
		}
	}
	return value
}

// GlobalCompetitorQuoteMappingEngine runs the global competitor quote mapping steps in order and keeps a
// trace of each.
type GlobalCompetitorQuoteMappingEngine struct {
	Steps   []GlobalCompetitorQuoteMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalCompetitorQuoteMappingEngine) Compute(item *GlobalCompetitorQuoteMapping) float64 {
	current := item.AdjustedValue()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalCompetitorQuoteMappingEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalCompetitorQuoteMappingEngine) EvaluateAll(items []*GlobalCompetitorQuoteMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalCompetitorQuoteMappingEngine() *GlobalCompetitorQuoteMappingEngine {
	return &GlobalCompetitorQuoteMappingEngine{
		Steps: []GlobalCompetitorQuoteMappingStep{
			&RoundingGlobalCompetitorQuoteMappingAdjuster{Step: 0.1},
			&MinimumGlobalCompetitorQuoteMappingAdjuster{Minimum: 20.6},
			&TieredGlobalCompetitorQuoteMappingAdjuster{
				Bounds: []float64{149.0, 1236.0, 1815.0},
				Rates:  []float64{1.02, 1.18, 1.06},
			},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 4236.7,
	}
}

// GlobalCompetitorQuoteMappingView how screens and exports show a global competitor quote mapping.
type GlobalCompetitorQuoteMappingView struct {
	CodeText        string
	Label           string
	DurationMinutes string
	RegionText      string
	VendorID        string
	Visible         string
	Cost            string
	MinimumText     string
	StatusLabel     string
}

func ToGlobalCompetitorQuoteMappingView(item *GlobalCompetitorQuoteMapping) *GlobalCompetitorQuoteMappingView {
	return &GlobalCompetitorQuoteMappingView{
		CodeText:        text.Truncate(item.Code, 40),
		Label:           text.Truncate(item.Label, 40),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		RegionText:      text.Truncate(item.Region, 120),
		VendorID:        item.VendorID,
		Visible:         fmt.Sprintf("%v", item.Visible),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		MinimumText:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalCompetitorQuoteMappingViews(items []*GlobalCompetitorQuoteMapping) []*GlobalCompetitorQuoteMappingView {
	views := []*GlobalCompetitorQuoteMappingView{}
	for _, item := range items {
		views = append(views, ToGlobalCompetitorQuoteMappingView(item))
	}
	return views
}

func SumGlobalCompetitorQuoteMappingView(view *GlobalCompetitorQuoteMappingView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedDurationMinutes) + parsedCost + parsedMinimum, nil
}

// GlobalCompetitorQuoteMappingReport totals of global competitor quote mappings by region.
type GlobalCompetitorQuoteMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalCompetitorQuoteMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalCompetitorQuoteMappingReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalCompetitorQuoteMappingReport(title string, items []*GlobalCompetitorQuoteMapping, clockValue clock.Clock) *GlobalCompetitorQuoteMappingReport {
	groups := collections.GroupBy(items, func(entry *GlobalCompetitorQuoteMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalCompetitorQuoteMapping) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalCompetitorQuoteMappingReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalCompetitorQuoteMappingManager moves global competitor quote mappings through their life cycle and
// keeps a journal of what it did.
type GlobalCompetitorQuoteMappingManager struct {
	Store     GlobalCompetitorQuoteMappingStore
	Validator *GlobalCompetitorQuoteMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalCompetitorQuoteMappingEngine
}

func (g *GlobalCompetitorQuoteMappingManager) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalCompetitorQuoteMappingManager) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global competitor quote mapping %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalCompetitorQuoteMappingStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (g *GlobalCompetitorQuoteMappingManager) Settle(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global competitor quote mapping %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalCompetitorQuoteMappingStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (g *GlobalCompetitorQuoteMappingManager) Evaluate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global competitor quote mapping %v not found", code)
	}
	result := g.Engine.Compute(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalCompetitorQuoteMappingManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalCompetitorQuoteMappingManager(store GlobalCompetitorQuoteMappingStore, clockValue clock.Clock) *GlobalCompetitorQuoteMappingManager {
	return &GlobalCompetitorQuoteMappingManager{
		Store:     store,
		Validator: DefaultGlobalCompetitorQuoteMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalCompetitorQuoteMappingEngine(),
	}
}

// ProbeGlobalCompetitorQuoteMapping runs the default retry policy against a probe that succeeds late.
func ProbeGlobalCompetitorQuoteMapping() int {
	policy := retry.DefaultPolicy("global-competitor-quote-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalCompetitorQuoteMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}
