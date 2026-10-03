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

// GlobalSellerTierAllocationStatus where a global seller tier allocation is in its life cycle.
type GlobalSellerTierAllocationStatus string

const (
	GlobalSellerTierAllocationStatusCreated   GlobalSellerTierAllocationStatus = "created"
	GlobalSellerTierAllocationStatusValidated GlobalSellerTierAllocationStatus = "validated"
	GlobalSellerTierAllocationStatusPublished GlobalSellerTierAllocationStatus = "published"
	GlobalSellerTierAllocationStatusRetired   GlobalSellerTierAllocationStatus = "retired"
)

// GlobalSellerTierAllocation is one global seller tier allocation, with what the planners need to act on it.
type GlobalSellerTierAllocation struct {
	Code      string
	Label     string
	StartsAt  int
	UpdatedAt int
	CreatedAt int
	Status    GlobalSellerTierAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalSellerTierAllocation) IsTerminal() bool {
	switch g.Status {
	case GlobalSellerTierAllocationStatusRetired:
		return true
	}
	return false
}

func (g *GlobalSellerTierAllocation) CanMoveTo(next GlobalSellerTierAllocationStatus) bool {
	switch g.Status {
	case GlobalSellerTierAllocationStatusCreated:
		return next == GlobalSellerTierAllocationStatusPublished || next == GlobalSellerTierAllocationStatusRetired
	case GlobalSellerTierAllocationStatusValidated:
		return next == GlobalSellerTierAllocationStatusPublished || next == GlobalSellerTierAllocationStatusRetired
	case GlobalSellerTierAllocationStatusPublished:
		return next == GlobalSellerTierAllocationStatusRetired
	}
	return false
}

func (g *GlobalSellerTierAllocation) MoveTo(next GlobalSellerTierAllocationStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global seller tier allocation %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.StartsAt = int(time.Now().Unix())
	return nil
}

func (g *GlobalSellerTierAllocation) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global seller tier allocation", g.Code)
}

func (g *GlobalSellerTierAllocation) ProjectedVolume() float64 {
	return math.Round(float64(g.UpdatedAt)*float64(g.StartsAt)*100) / 100
}

func (g *GlobalSellerTierAllocation) Copy() *GlobalSellerTierAllocation {
	return &GlobalSellerTierAllocation{
		Code:      g.Code,
		Label:     g.Label,
		StartsAt:  g.StartsAt,
		UpdatedAt: g.UpdatedAt,
		CreatedAt: g.CreatedAt,
		Status:    g.Status,
	}
}

func (g *GlobalSellerTierAllocation) GroupKey() string {
	return text.Normalize(g.Label)
}

// NewGlobalSellerTierAllocation starts a global seller tier allocation in status created.
func NewGlobalSellerTierAllocation(code string, label string) *GlobalSellerTierAllocation {
	return &GlobalSellerTierAllocation{
		Code:      code,
		Label:     label,
		StartsAt:  0,
		UpdatedAt: 0,
		CreatedAt: 0,
		Status:    GlobalSellerTierAllocationStatusCreated,
	}
}

// GlobalSellerTierAllocationRule is a rule a global seller tier allocation must pass. Check returns its
// problems, or none.
type GlobalSellerTierAllocationRule interface {
	Check(item *GlobalSellerTierAllocation) []string
}

type GlobalSellerTierAllocationStartsAtRangeRule struct {
	Min int
	Max int
}

var _ GlobalSellerTierAllocationRule = (*GlobalSellerTierAllocationStartsAtRangeRule)(nil)

func (g *GlobalSellerTierAllocationStartsAtRangeRule) Check(item *GlobalSellerTierAllocation) []string {
	value := item.StartsAt
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalSellerTierAllocationRequiredCodeRule struct {
	Message string
}

var _ GlobalSellerTierAllocationRule = (*GlobalSellerTierAllocationRequiredCodeRule)(nil)

func (g *GlobalSellerTierAllocationRequiredCodeRule) Check(item *GlobalSellerTierAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalSellerTierAllocationCodeLengthRule struct {
	MaxLength int
}

var _ GlobalSellerTierAllocationRule = (*GlobalSellerTierAllocationCodeLengthRule)(nil)

func (g *GlobalSellerTierAllocationCodeLengthRule) Check(item *GlobalSellerTierAllocation) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalSellerTierAllocationLabelLengthRule struct {
	MaxLength int
}

var _ GlobalSellerTierAllocationRule = (*GlobalSellerTierAllocationLabelLengthRule)(nil)

func (g *GlobalSellerTierAllocationLabelLengthRule) Check(item *GlobalSellerTierAllocation) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalSellerTierAllocationAllowedLabelRule struct {
	Allowed []string
}

var _ GlobalSellerTierAllocationRule = (*GlobalSellerTierAllocationAllowedLabelRule)(nil)

func (g *GlobalSellerTierAllocationAllowedLabelRule) Check(item *GlobalSellerTierAllocation) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

// GlobalSellerTierAllocationValidator runs every rule of a global seller tier allocation.
type GlobalSellerTierAllocationValidator struct {
	Rules []GlobalSellerTierAllocationRule
}

func (g *GlobalSellerTierAllocationValidator) Validate(item *GlobalSellerTierAllocation) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalSellerTierAllocationValidator) RequireValid(item *GlobalSellerTierAllocation) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalSellerTierAllocationValidator) ValidateAll(items []*GlobalSellerTierAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalSellerTierAllocationValidator() *GlobalSellerTierAllocationValidator {
	return &GlobalSellerTierAllocationValidator{
		Rules: []GlobalSellerTierAllocationRule{
			&GlobalSellerTierAllocationStartsAtRangeRule{Min: 80, Max: 1000},
			&GlobalSellerTierAllocationRequiredCodeRule{Message: "global seller tier allocation needs an entry"},
			&GlobalSellerTierAllocationCodeLengthRule{MaxLength: 86400},
			&GlobalSellerTierAllocationLabelLengthRule{MaxLength: 86400},
			&GlobalSellerTierAllocationAllowedLabelRule{Allowed: []string{"scheduled", "strict", "tiered"}},
		},
	}
}

// GlobalSellerTierAllocationStore keeps global seller tier allocations by code.
type GlobalSellerTierAllocationStore interface {
	Find(code string) (*GlobalSellerTierAllocation, bool)
	Save(item *GlobalSellerTierAllocation)
	Remove(code string) bool
	List() []*GlobalSellerTierAllocation
}

// MemoryGlobalSellerTierAllocationStore keeps records in memory, in the order they were first saved.
type MemoryGlobalSellerTierAllocationStore struct {
	Items map[string]*GlobalSellerTierAllocation
	Order []string
}

var _ GlobalSellerTierAllocationStore = (*MemoryGlobalSellerTierAllocationStore)(nil)

func (m *MemoryGlobalSellerTierAllocationStore) Find(code string) (*GlobalSellerTierAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalSellerTierAllocationStore) Save(item *GlobalSellerTierAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalSellerTierAllocationStore) Remove(code string) bool {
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

func (m *MemoryGlobalSellerTierAllocationStore) List() []*GlobalSellerTierAllocation {
	out := []*GlobalSellerTierAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalSellerTierAllocationStore() GlobalSellerTierAllocationStore {
	return &MemoryGlobalSellerTierAllocationStore{
		Items: map[string]*GlobalSellerTierAllocation{},
		Order: []string{},
	}
}

// CachedGlobalSellerTierAllocationStore serves reads from a short-lived cache in front of another store.
type CachedGlobalSellerTierAllocationStore struct {
	Inner  GlobalSellerTierAllocationStore
	Cache  *cache.TTLCache[*GlobalSellerTierAllocation]
	Hits   int
	Misses int
}

var _ GlobalSellerTierAllocationStore = (*CachedGlobalSellerTierAllocationStore)(nil)

func (c *CachedGlobalSellerTierAllocationStore) Find(code string) (*GlobalSellerTierAllocation, bool) {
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

func (c *CachedGlobalSellerTierAllocationStore) Save(item *GlobalSellerTierAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalSellerTierAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalSellerTierAllocationStore) List() []*GlobalSellerTierAllocation {
	return c.Inner.List()
}

func NewCachedGlobalSellerTierAllocationStore(inner GlobalSellerTierAllocationStore, ttl int, clockValue clock.Clock) GlobalSellerTierAllocationStore {
	return &CachedGlobalSellerTierAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalSellerTierAllocation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalSellerTierAllocationQuery selects global seller tier allocations. Empty fields match all.
type GlobalSellerTierAllocationQuery struct {
	Label        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (g *GlobalSellerTierAllocationQuery) Matches(item *GlobalSellerTierAllocation) bool {
	if g.Label != "" && text.Normalize(item.Label) != text.Normalize(g.Label) {
		return false
	}
	if item.CreatedAt < g.MinCreatedAt {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalSellerTierAllocationQuery) Apply(items []*GlobalSellerTierAllocation) []*GlobalSellerTierAllocation {
	matched := collections.Filter(items, func(candidate *GlobalSellerTierAllocation) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalSellerTierAllocations(store GlobalSellerTierAllocationStore, query *GlobalSellerTierAllocationQuery) []*GlobalSellerTierAllocation {
	return query.Apply(store.List())
}

// GlobalSellerTierAllocationAdjuster is one step of the global seller tier allocation calculation.
type GlobalSellerTierAllocationAdjuster interface {
	Describe() string
	Adjust(item *GlobalSellerTierAllocation, value float64) float64
}

type GlobalSellerTierAllocationUpdatedAtOffsetAdjuster struct {
	Weight float64
}

var _ GlobalSellerTierAllocationAdjuster = (*GlobalSellerTierAllocationUpdatedAtOffsetAdjuster)(nil)

func (g *GlobalSellerTierAllocationUpdatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus updated at times %v", g.Weight)
}

func (g *GlobalSellerTierAllocationUpdatedAtOffsetAdjuster) Adjust(item *GlobalSellerTierAllocation, value float64) float64 {
	return value + float64(item.UpdatedAt)*g.Weight
}

type MinimumGlobalSellerTierAllocationAdjuster struct {
	Minimum float64
}

var _ GlobalSellerTierAllocationAdjuster = (*MinimumGlobalSellerTierAllocationAdjuster)(nil)

func (m *MinimumGlobalSellerTierAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalSellerTierAllocationAdjuster) Adjust(item *GlobalSellerTierAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredGlobalSellerTierAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalSellerTierAllocationAdjuster = (*TieredGlobalSellerTierAllocationAdjuster)(nil)

func (tgstaa *TieredGlobalSellerTierAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgstaa.Bounds))
}

func (tgstaa *TieredGlobalSellerTierAllocationAdjuster) Adjust(item *GlobalSellerTierAllocation, value float64) float64 {
	for index := range len(tgstaa.Bounds) {
		if value <= tgstaa.Bounds[index] && index < len(tgstaa.Rates) {
			return value * tgstaa.Rates[index]
		}
	}
	return value
}

type LabelGlobalSellerTierAllocationAdjuster struct {
	Factors map[string]float64
}

var _ GlobalSellerTierAllocationAdjuster = (*LabelGlobalSellerTierAllocationAdjuster)(nil)

func (l *LabelGlobalSellerTierAllocationAdjuster) Describe() string {
	return "by label"
}

func (l *LabelGlobalSellerTierAllocationAdjuster) Adjust(item *GlobalSellerTierAllocation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingGlobalSellerTierAllocationAdjuster struct {
	Step float64
}

var _ GlobalSellerTierAllocationAdjuster = (*RoundingGlobalSellerTierAllocationAdjuster)(nil)

func (r *RoundingGlobalSellerTierAllocationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalSellerTierAllocationAdjuster) Adjust(item *GlobalSellerTierAllocation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// GlobalSellerTierAllocationEngine runs the global seller tier allocation steps in order and keeps a trace of
// each.
type GlobalSellerTierAllocationEngine struct {
	Steps   []GlobalSellerTierAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalSellerTierAllocationEngine) Evaluate(item *GlobalSellerTierAllocation) float64 {
	current := item.ProjectedVolume()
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

func (g *GlobalSellerTierAllocationEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalSellerTierAllocationEngine) EvaluateAll(items []*GlobalSellerTierAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalSellerTierAllocationEngine() *GlobalSellerTierAllocationEngine {
	return &GlobalSellerTierAllocationEngine{
		Steps: []GlobalSellerTierAllocationAdjuster{
			&GlobalSellerTierAllocationUpdatedAtOffsetAdjuster{Weight: 0.66},
			&MinimumGlobalSellerTierAllocationAdjuster{Minimum: 33.4},
			&TieredGlobalSellerTierAllocationAdjuster{
				Bounds: []float64{263.0, 3581.0, 8651.0},
				Rates:  []float64{1.0, 1.11, 1.0},
			},
			&LabelGlobalSellerTierAllocationAdjuster{Factors: map[string]float64{"east": 0.87, "west": 1.38}},
			&RoundingGlobalSellerTierAllocationAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 38793.4,
	}
}

// GlobalSellerTierAllocationReport totals of global seller tier allocations by label.
type GlobalSellerTierAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalSellerTierAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalSellerTierAllocationReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"label", "count", "total", "share"})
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

func BuildGlobalSellerTierAllocationReport(title string, items []*GlobalSellerTierAllocation, clockValue clock.Clock) *GlobalSellerTierAllocationReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &GlobalSellerTierAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalSellerTierAllocationService moves global seller tier allocations through their life cycle and keeps a
// journal of what it did.
type GlobalSellerTierAllocationService struct {
	Store     GlobalSellerTierAllocationStore
	Validator *GlobalSellerTierAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalSellerTierAllocationEngine
}

func (g *GlobalSellerTierAllocationService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalSellerTierAllocationService) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global seller tier allocation %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalSellerTierAllocationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (g *GlobalSellerTierAllocationService) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global seller tier allocation %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalSellerTierAllocationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (g *GlobalSellerTierAllocationService) Estimate(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global seller tier allocation %v not found", code)
	}
	result := g.Engine.Evaluate(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalSellerTierAllocationService) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewGlobalSellerTierAllocationService(store GlobalSellerTierAllocationStore, clockValue clock.Clock) *GlobalSellerTierAllocationService {
	return &GlobalSellerTierAllocationService{
		Store:     store,
		Validator: DefaultGlobalSellerTierAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalSellerTierAllocationEngine(),
	}
}

func GlobalSellerTierAllocationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// NormalizeGlobalSellerTierAllocationCode puts a global seller tier allocation code in its canonical GSTA-
// form.
func NormalizeGlobalSellerTierAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GSTA-") {
		return clean
	}
	return fmt.Sprintf("GSTA-%v", strings.ReplaceAll(clean, " ", "-"))
}
