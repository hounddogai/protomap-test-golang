package rule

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

// AttributionBatchStatus where a attribution batch is in its life cycle.
type AttributionBatchStatus string

const (
	AttributionBatchStatusPlanned    AttributionBatchStatus = "planned"
	AttributionBatchStatusScheduled  AttributionBatchStatus = "scheduled"
	AttributionBatchStatusInProgress AttributionBatchStatus = "in_progress"
	AttributionBatchStatusCompleted  AttributionBatchStatus = "completed"
	AttributionBatchStatusCancelled  AttributionBatchStatus = "cancelled"
)

// AttributionBatch is the record of a attribution batch and its current status.
type AttributionBatch struct {
	Code        string
	Name        string
	Description string
	SKU         string
	ExternalRef string
	WindowDays  int
	Phone       string
	GraceDays   int
	Quantity    int
	Notes       string
	Category    string
	Status      AttributionBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionBatch) IsTerminal() bool {
	switch a.Status {
	case AttributionBatchStatusCancelled:
		return true
	}
	return false
}

func (a *AttributionBatch) CanMoveTo(next AttributionBatchStatus) bool {
	switch a.Status {
	case AttributionBatchStatusPlanned:
		return next == AttributionBatchStatusInProgress || next == AttributionBatchStatusCompleted
	case AttributionBatchStatusScheduled:
		switch next {
		case AttributionBatchStatusInProgress, AttributionBatchStatusCompleted:
			return true
		}
		return false
	case AttributionBatchStatusInProgress:
		return next == AttributionBatchStatusCompleted || next == AttributionBatchStatusCancelled
	case AttributionBatchStatusCompleted:
		switch next {
		case AttributionBatchStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionBatch) MoveTo(next AttributionBatchStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution batch %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionBatch) Label() string {
	return fmt.Sprintf("%v %v", "attribution batch", a.Code)
}

func (a *AttributionBatch) AdjustedExposure() float64 {
	return math.Round((float64(a.Quantity)-float64(a.GraceDays))*100) / 100
}

func (a *AttributionBatch) Copy() *AttributionBatch {
	return &AttributionBatch{
		Code:        a.Code,
		Name:        a.Name,
		Description: a.Description,
		SKU:         a.SKU,
		ExternalRef: a.ExternalRef,
		WindowDays:  a.WindowDays,
		Phone:       a.Phone,
		GraceDays:   a.GraceDays,
		Quantity:    a.Quantity,
		Notes:       a.Notes,
		Category:    a.Category,
		Status:      a.Status,
	}
}

func (a *AttributionBatch) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAttributionBatch starts a attribution batch in status planned.
func NewAttributionBatch(code string, name string) *AttributionBatch {
	return &AttributionBatch{
		Code:        code,
		Name:        name,
		Description: "",
		SKU:         "",
		ExternalRef: "",
		WindowDays:  0,
		Phone:       "",
		GraceDays:   0,
		Quantity:    0,
		Notes:       "",
		Category:    "",
		Status:      AttributionBatchStatusPlanned,
	}
}

// AttributionBatchRule is a rule a attribution batch must pass. Check returns its problems, or none.
type AttributionBatchRule interface {
	Check(item *AttributionBatch) []string
}

type AttributionBatchQuantityRangeRule struct {
	Min int
	Max int
}

var _ AttributionBatchRule = (*AttributionBatchQuantityRangeRule)(nil)

func (a *AttributionBatchQuantityRangeRule) Check(item *AttributionBatch) []string {
	value := item.Quantity
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, a.Max))
	}
	return problems
}

type AttributionBatchNameLengthRule struct {
	MaxLength int
}

var _ AttributionBatchRule = (*AttributionBatchNameLengthRule)(nil)

func (a *AttributionBatchNameLengthRule) Check(item *AttributionBatch) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionBatchRequiredDescriptionRule struct {
	Message string
}

var _ AttributionBatchRule = (*AttributionBatchRequiredDescriptionRule)(nil)

func (a *AttributionBatchRequiredDescriptionRule) Check(item *AttributionBatch) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionBatchValidator runs every rule of a attribution batch.
type AttributionBatchValidator struct {
	Rules []AttributionBatchRule
}

func (a *AttributionBatchValidator) Validate(item *AttributionBatch) []string {
	problems := []string{}
	for _, ruleValue := range a.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (a *AttributionBatchValidator) RequireValid(item *AttributionBatch) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionBatchValidator) ValidateAll(items []*AttributionBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionBatchValidator() *AttributionBatchValidator {
	return &AttributionBatchValidator{
		Rules: []AttributionBatchRule{
			&AttributionBatchQuantityRangeRule{Min: 1000, Max: 3600},
			&AttributionBatchNameLengthRule{MaxLength: 32},
			&AttributionBatchRequiredDescriptionRule{Message: "attribution batch needs an entry"},
		},
	}
}

// AttributionBatchStore keeps attribution batches by code.
type AttributionBatchStore interface {
	Find(code string) (*AttributionBatch, bool)
	Save(item *AttributionBatch)
	Remove(code string) bool
	List() []*AttributionBatch
}

// MemoryAttributionBatchStore keeps records in memory, in the order they were first saved.
type MemoryAttributionBatchStore struct {
	Items map[string]*AttributionBatch
	Order []string
}

var _ AttributionBatchStore = (*MemoryAttributionBatchStore)(nil)

func (m *MemoryAttributionBatchStore) Find(code string) (*AttributionBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionBatchStore) Save(item *AttributionBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionBatchStore) Remove(code string) bool {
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

func (m *MemoryAttributionBatchStore) List() []*AttributionBatch {
	out := []*AttributionBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionBatchStore() AttributionBatchStore {
	return &MemoryAttributionBatchStore{Items: map[string]*AttributionBatch{}, Order: []string{}}
}

// CachedAttributionBatchStore serves reads from a short-lived cache in front of another store.
type CachedAttributionBatchStore struct {
	Inner  AttributionBatchStore
	Cache  *cache.TTLCache[*AttributionBatch]
	Hits   int
	Misses int
}

var _ AttributionBatchStore = (*CachedAttributionBatchStore)(nil)

func (c *CachedAttributionBatchStore) Find(code string) (*AttributionBatch, bool) {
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

func (c *CachedAttributionBatchStore) Save(item *AttributionBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionBatchStore) List() []*AttributionBatch {
	return c.Inner.List()
}

func NewCachedAttributionBatchStore(inner AttributionBatchStore, ttl int, clockValue clock.Clock) AttributionBatchStore {
	return &CachedAttributionBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionBatch](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionBatchQuery selects attribution batches. Empty fields match all.
type AttributionBatchQuery struct {
	Category    string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (a *AttributionBatchQuery) Matches(item *AttributionBatch) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.Quantity < a.MinQuantity {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionBatchQuery) Apply(items []*AttributionBatch) []*AttributionBatch {
	matched := collections.Filter(items, func(candidate *AttributionBatch) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionBatches(store AttributionBatchStore, query *AttributionBatchQuery) []*AttributionBatch {
	return query.Apply(store.List())
}

// AttributionBatchModifier is one step of the attribution batch calculation.
type AttributionBatchModifier interface {
	Describe() string
	Adjust(item *AttributionBatch, value float64) float64
}

type FlaggedAttributionBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionBatchModifier = (*FlaggedAttributionBatchAdjuster)(nil)

func (f *FlaggedAttributionBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionBatchAdjuster) Adjust(item *AttributionBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapAttributionBatchAdjuster struct {
	Cap float64
}

var _ AttributionBatchModifier = (*CapAttributionBatchAdjuster)(nil)

func (c *CapAttributionBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAttributionBatchAdjuster) Adjust(item *AttributionBatch, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAttributionBatchAdjuster struct {
	Step float64
}

var _ AttributionBatchModifier = (*RoundingAttributionBatchAdjuster)(nil)

func (r *RoundingAttributionBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionBatchAdjuster) Adjust(item *AttributionBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredAttributionBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionBatchModifier = (*TieredAttributionBatchAdjuster)(nil)

func (taba *TieredAttributionBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taba.Bounds))
}

func (taba *TieredAttributionBatchAdjuster) Adjust(item *AttributionBatch, value float64) float64 {
	for index := range len(taba.Bounds) {
		if value <= taba.Bounds[index] && index < len(taba.Rates) {
			return value * taba.Rates[index]
		}
	}
	return value
}

// AttributionBatchEngine runs the attribution batch steps in order and keeps a trace of each.
type AttributionBatchEngine struct {
	Steps   []AttributionBatchModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionBatchEngine) Evaluate(item *AttributionBatch) float64 {
	current := item.AdjustedExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AttributionBatchEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionBatchEngine) EvaluateAll(items []*AttributionBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAttributionBatchEngine(flagsValue *flags.Registry) *AttributionBatchEngine {
	return &AttributionBatchEngine{
		Steps: []AttributionBatchModifier{
			&FlaggedAttributionBatchAdjuster{Flags: flagsValue, Flag: "attribution-batch-pending", Percent: 2.8},
			&CapAttributionBatchAdjuster{Cap: 46902.0},
			&RoundingAttributionBatchAdjuster{Step: 0.25},
			&TieredAttributionBatchAdjuster{
				Bounds: []float64{2605.0, 3422.0, 4089.0},
				Rates:  []float64{1.2, 1.16, 1.03},
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 74413.0,
	}
}

// AttributionBatchReport totals of attribution batches by category.
type AttributionBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionBatchReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAttributionBatchReport(title string, items []*AttributionBatch, clockValue clock.Clock) *AttributionBatchReport {
	groups := collections.GroupBy(items, func(entry *AttributionBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AttributionBatch) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &AttributionBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AttributionBatchManager moves attribution batches through their life cycle and keeps a journal of what it
// did.
type AttributionBatchManager struct {
	Store     AttributionBatchStore
	Validator *AttributionBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionBatchEngine
}

func (a *AttributionBatchManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionBatchManager) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution batch %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionBatchStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (a *AttributionBatchManager) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution batch %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionBatchStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (a *AttributionBatchManager) Score(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution batch %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionBatchManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAttributionBatchManager(store AttributionBatchStore, clockValue clock.Clock, flagsValue *flags.Registry) *AttributionBatchManager {
	return &AttributionBatchManager{
		Store:     store,
		Validator: DefaultAttributionBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionBatchEngine(flagsValue),
	}
}

func AttributionBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyAttributionBatch names the band a attribution batch score falls in.
func ClassifyAttributionBatch(score float64) string {
	if score < 74.9 {
		return "watch"
	}
	if score < 92.6 {
		return "ok"
	}
	return "high"
}

func AttributionBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAttributionBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
