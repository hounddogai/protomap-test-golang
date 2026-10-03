package ledger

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

// GlobalForecastRunBatchStatus where a global forecast run batch is in its life cycle.
type GlobalForecastRunBatchStatus string

const (
	GlobalForecastRunBatchStatusIdle     GlobalForecastRunBatchStatus = "idle"
	GlobalForecastRunBatchStatusWarming  GlobalForecastRunBatchStatus = "warming"
	GlobalForecastRunBatchStatusReady    GlobalForecastRunBatchStatus = "ready"
	GlobalForecastRunBatchStatusDraining GlobalForecastRunBatchStatus = "draining"
	GlobalForecastRunBatchStatusStopped  GlobalForecastRunBatchStatus = "stopped"
)

// GlobalForecastRunBatch is one global forecast run batch, with what the planners need to act on it.
type GlobalForecastRunBatch struct {
	Code       string
	Label      string
	Locale     string
	Attempts   int
	Archived   bool
	Weight     float64
	Attributes map[string]string
	PromoCode  string
	Phone      string
	Score      float64
	Status     GlobalForecastRunBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalForecastRunBatch) IsTerminal() bool {
	switch g.Status {
	case GlobalForecastRunBatchStatusStopped:
		return true
	}
	return false
}

func (g *GlobalForecastRunBatch) CanMoveTo(next GlobalForecastRunBatchStatus) bool {
	switch g.Status {
	case GlobalForecastRunBatchStatusIdle:
		switch next {
		case GlobalForecastRunBatchStatusReady, GlobalForecastRunBatchStatusStopped:
			return true
		}
		return false
	case GlobalForecastRunBatchStatusWarming:
		return next == GlobalForecastRunBatchStatusDraining || next == GlobalForecastRunBatchStatusStopped
	case GlobalForecastRunBatchStatusReady:
		switch next {
		case GlobalForecastRunBatchStatusStopped:
			return true
		}
		return false
	case GlobalForecastRunBatchStatusDraining:
		return next == GlobalForecastRunBatchStatusStopped
	}
	return false
}

func (g *GlobalForecastRunBatch) MoveTo(next GlobalForecastRunBatchStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global forecast run batch %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalForecastRunBatch) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Label)
}

func (g *GlobalForecastRunBatch) Attribute(key string, fallback string) string {
	found, ok := g.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (g *GlobalForecastRunBatch) WeightedVolume() float64 {
	return math.Round((g.Weight+g.Score)*100) / 100
}

func (g *GlobalForecastRunBatch) Copy() *GlobalForecastRunBatch {
	return &GlobalForecastRunBatch{
		Code:       g.Code,
		Label:      g.Label,
		Locale:     g.Locale,
		Attempts:   g.Attempts,
		Archived:   g.Archived,
		Weight:     g.Weight,
		Attributes: g.Attributes,
		PromoCode:  g.PromoCode,
		Phone:      g.Phone,
		Score:      g.Score,
		Status:     g.Status,
	}
}

func (g *GlobalForecastRunBatch) GroupKey() string {
	return text.Normalize(g.Locale)
}

// NewGlobalForecastRunBatch starts a global forecast run batch in status idle.
func NewGlobalForecastRunBatch(code string, label string) *GlobalForecastRunBatch {
	return &GlobalForecastRunBatch{
		Code:       code,
		Label:      label,
		Locale:     "",
		Attempts:   0,
		Archived:   false,
		Weight:     0.0,
		Attributes: map[string]string{},
		PromoCode:  "",
		Phone:      "",
		Score:      0.0,
		Status:     GlobalForecastRunBatchStatusIdle,
	}
}

// GlobalForecastRunBatchRule is a rule a global forecast run batch must pass. Check returns its problems, or
// none.
type GlobalForecastRunBatchRule interface {
	Check(item *GlobalForecastRunBatch) []string
}

type GlobalForecastRunBatchLocaleLengthRule struct {
	MaxLength int
}

var _ GlobalForecastRunBatchRule = (*GlobalForecastRunBatchLocaleLengthRule)(nil)

func (g *GlobalForecastRunBatchLocaleLengthRule) Check(item *GlobalForecastRunBatch) []string {
	size := len(item.Locale)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalForecastRunBatchWeightRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalForecastRunBatchRule = (*GlobalForecastRunBatchWeightRangeRule)(nil)

func (g *GlobalForecastRunBatchWeightRangeRule) Check(item *GlobalForecastRunBatch) []string {
	value := item.Weight
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalForecastRunBatchCodeLengthRule struct {
	MaxLength int
}

var _ GlobalForecastRunBatchRule = (*GlobalForecastRunBatchCodeLengthRule)(nil)

func (g *GlobalForecastRunBatchCodeLengthRule) Check(item *GlobalForecastRunBatch) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalForecastRunBatchAttemptsRangeRule struct {
	Min int
	Max int
}

var _ GlobalForecastRunBatchRule = (*GlobalForecastRunBatchAttemptsRangeRule)(nil)

func (g *GlobalForecastRunBatchAttemptsRangeRule) Check(item *GlobalForecastRunBatch) []string {
	value := item.Attempts
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

// GlobalForecastRunBatchValidator runs every rule of a global forecast run batch.
type GlobalForecastRunBatchValidator struct {
	Rules []GlobalForecastRunBatchRule
}

func (g *GlobalForecastRunBatchValidator) Validate(item *GlobalForecastRunBatch) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalForecastRunBatchValidator) RequireValid(item *GlobalForecastRunBatch) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalForecastRunBatchValidator) ValidateAll(items []*GlobalForecastRunBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalForecastRunBatchValidator() *GlobalForecastRunBatchValidator {
	return &GlobalForecastRunBatchValidator{
		Rules: []GlobalForecastRunBatchRule{
			&GlobalForecastRunBatchLocaleLengthRule{MaxLength: 3600},
			&GlobalForecastRunBatchWeightRangeRule{Min: 5.1, Max: 161.5},
			&GlobalForecastRunBatchCodeLengthRule{MaxLength: 120},
			&GlobalForecastRunBatchAttemptsRangeRule{Min: 255, Max: 3600},
		},
	}
}

// GlobalForecastRunBatchStore keeps global forecast run batches by code.
type GlobalForecastRunBatchStore interface {
	Find(code string) (*GlobalForecastRunBatch, bool)
	Save(item *GlobalForecastRunBatch)
	Remove(code string) bool
	List() []*GlobalForecastRunBatch
}

// MemoryGlobalForecastRunBatchStore keeps records in memory, in the order they were first saved.
type MemoryGlobalForecastRunBatchStore struct {
	Items map[string]*GlobalForecastRunBatch
	Order []string
}

var _ GlobalForecastRunBatchStore = (*MemoryGlobalForecastRunBatchStore)(nil)

func (m *MemoryGlobalForecastRunBatchStore) Find(code string) (*GlobalForecastRunBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalForecastRunBatchStore) Save(item *GlobalForecastRunBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalForecastRunBatchStore) Remove(code string) bool {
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

func (m *MemoryGlobalForecastRunBatchStore) List() []*GlobalForecastRunBatch {
	out := []*GlobalForecastRunBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalForecastRunBatchStore() GlobalForecastRunBatchStore {
	return &MemoryGlobalForecastRunBatchStore{Items: map[string]*GlobalForecastRunBatch{}, Order: []string{}}
}

// CachedGlobalForecastRunBatchStore serves reads from a short-lived cache in front of another store.
type CachedGlobalForecastRunBatchStore struct {
	Inner  GlobalForecastRunBatchStore
	Cache  *cache.TTLCache[*GlobalForecastRunBatch]
	Hits   int
	Misses int
}

var _ GlobalForecastRunBatchStore = (*CachedGlobalForecastRunBatchStore)(nil)

func (c *CachedGlobalForecastRunBatchStore) Find(code string) (*GlobalForecastRunBatch, bool) {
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

func (c *CachedGlobalForecastRunBatchStore) Save(item *GlobalForecastRunBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalForecastRunBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalForecastRunBatchStore) List() []*GlobalForecastRunBatch {
	return c.Inner.List()
}

func NewCachedGlobalForecastRunBatchStore(inner GlobalForecastRunBatchStore, ttl int, clockValue clock.Clock) GlobalForecastRunBatchStore {
	return &CachedGlobalForecastRunBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalForecastRunBatch](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalForecastRunBatchQuery selects global forecast run batches. Empty fields match all.
type GlobalForecastRunBatchQuery struct {
	Locale   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (g *GlobalForecastRunBatchQuery) Matches(item *GlobalForecastRunBatch) bool {
	if g.Locale != "" && text.Normalize(item.Locale) != text.Normalize(g.Locale) {
		return false
	}
	if item.Score < g.MinScore {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalForecastRunBatchQuery) Apply(items []*GlobalForecastRunBatch) []*GlobalForecastRunBatch {
	matched := collections.Filter(items, func(candidate *GlobalForecastRunBatch) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalForecastRunBatches(store GlobalForecastRunBatchStore, query *GlobalForecastRunBatchQuery) []*GlobalForecastRunBatch {
	return query.Apply(store.List())
}

// GlobalForecastRunBatchFactor is one step of the global forecast run batch calculation.
type GlobalForecastRunBatchFactor interface {
	Describe() string
	Adjust(item *GlobalForecastRunBatch, value float64) float64
}

type LocaleGlobalForecastRunBatchAdjuster struct {
	Factors map[string]float64
}

var _ GlobalForecastRunBatchFactor = (*LocaleGlobalForecastRunBatchAdjuster)(nil)

func (l *LocaleGlobalForecastRunBatchAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleGlobalForecastRunBatchAdjuster) Adjust(item *GlobalForecastRunBatch, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type GlobalForecastRunBatchScoreOffsetAdjuster struct {
	Weight float64
}

var _ GlobalForecastRunBatchFactor = (*GlobalForecastRunBatchScoreOffsetAdjuster)(nil)

func (g *GlobalForecastRunBatchScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", g.Weight)
}

func (g *GlobalForecastRunBatchScoreOffsetAdjuster) Adjust(item *GlobalForecastRunBatch, value float64) float64 {
	return value + item.Score*g.Weight
}

type RoundingGlobalForecastRunBatchAdjuster struct {
	Step float64
}

var _ GlobalForecastRunBatchFactor = (*RoundingGlobalForecastRunBatchAdjuster)(nil)

func (r *RoundingGlobalForecastRunBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalForecastRunBatchAdjuster) Adjust(item *GlobalForecastRunBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentGlobalForecastRunBatchAdjuster struct {
	Percent float64
}

var _ GlobalForecastRunBatchFactor = (*PercentGlobalForecastRunBatchAdjuster)(nil)

func (p *PercentGlobalForecastRunBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalForecastRunBatchAdjuster) Adjust(item *GlobalForecastRunBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapGlobalForecastRunBatchAdjuster struct {
	Cap float64
}

var _ GlobalForecastRunBatchFactor = (*CapGlobalForecastRunBatchAdjuster)(nil)

func (c *CapGlobalForecastRunBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalForecastRunBatchAdjuster) Adjust(item *GlobalForecastRunBatch, value float64) float64 {
	return min(value, c.Cap)
}

// GlobalForecastRunBatchEngine runs the global forecast run batch steps in order and keeps a trace of each.
type GlobalForecastRunBatchEngine struct {
	Steps   []GlobalForecastRunBatchFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalForecastRunBatchEngine) Compute(item *GlobalForecastRunBatch) float64 {
	current := item.WeightedVolume()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalForecastRunBatchEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalForecastRunBatchEngine) EvaluateAll(items []*GlobalForecastRunBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalForecastRunBatchEngine() *GlobalForecastRunBatchEngine {
	return &GlobalForecastRunBatchEngine{
		Steps: []GlobalForecastRunBatchFactor{
			&LocaleGlobalForecastRunBatchAdjuster{Factors: map[string]float64{"east": 0.86}},
			&GlobalForecastRunBatchScoreOffsetAdjuster{Weight: 1.68},
			&RoundingGlobalForecastRunBatchAdjuster{Step: 5.0},
			&PercentGlobalForecastRunBatchAdjuster{Percent: -19.1},
			&CapGlobalForecastRunBatchAdjuster{Cap: 15771.0},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 65481.8,
	}
}

// GlobalForecastRunBatchReport totals of global forecast run batches by locale.
type GlobalForecastRunBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalForecastRunBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalForecastRunBatchReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"locale", "count", "total", "share"})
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

func BuildGlobalForecastRunBatchReport(title string, items []*GlobalForecastRunBatch, clockValue clock.Clock) *GlobalForecastRunBatchReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedVolume()
		counts[key] += 1
	}
	return &GlobalForecastRunBatchReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalForecastRunBatchService moves global forecast run batches through their life cycle and keeps a
// journal of what it did.
type GlobalForecastRunBatchService struct {
	Store     GlobalForecastRunBatchStore
	Validator *GlobalForecastRunBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *GlobalForecastRunBatchEngine
}

func (g *GlobalForecastRunBatchService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalForecastRunBatchService) Start(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global forecast run batch %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalForecastRunBatchStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (g *GlobalForecastRunBatchService) Complete(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global forecast run batch %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalForecastRunBatchStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (g *GlobalForecastRunBatchService) Quote(code string) (float64, error) {
	item, ok := g.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("global forecast run batch %v not found", code)
	}
	result := g.Engine.Compute(item)
	g.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (g *GlobalForecastRunBatchService) ReviewStale(cutoff int) int {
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

func NewGlobalForecastRunBatchService(store GlobalForecastRunBatchStore, clockValue clock.Clock) *GlobalForecastRunBatchService {
	return &GlobalForecastRunBatchService{
		Store:     store,
		Validator: DefaultGlobalForecastRunBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultGlobalForecastRunBatchEngine(),
	}
}

// GlobalForecastRunBatchBudgetFit counts how many amounts fit in a budget of 78241.0, in order.
func GlobalForecastRunBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 78241.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func GlobalForecastRunBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.51
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeGlobalForecastRunBatchCode puts a global forecast run batch code in its canonical GFRB- form.
func NormalizeGlobalForecastRunBatchCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GFRB-") {
		return clean
	}
	return fmt.Sprintf("GFRB-%v", strings.ReplaceAll(clean, " ", "-"))
}
