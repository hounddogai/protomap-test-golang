package allocationledger

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredAllocationBatchStatus where a tiered allocation batch is in its life cycle.
type TieredAllocationBatchStatus string

const (
	TieredAllocationBatchStatusIdle     TieredAllocationBatchStatus = "idle"
	TieredAllocationBatchStatusWarming  TieredAllocationBatchStatus = "warming"
	TieredAllocationBatchStatusReady    TieredAllocationBatchStatus = "ready"
	TieredAllocationBatchStatusDraining TieredAllocationBatchStatus = "draining"
	TieredAllocationBatchStatusStopped  TieredAllocationBatchStatus = "stopped"
)

// TieredAllocationBatch is one tiered allocation batch, with what the planners need to act on it.
type TieredAllocationBatch struct {
	Code        string
	Name        string
	WindowDays  int
	Attributes  map[string]string
	Notes       string
	Category    string
	Locale      string
	Description string
	Status      TieredAllocationBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tab *TieredAllocationBatch) IsTerminal() bool {
	switch tab.Status {
	case TieredAllocationBatchStatusStopped:
		return true
	}
	return false
}

func (tab *TieredAllocationBatch) CanMoveTo(next TieredAllocationBatchStatus) bool {
	switch tab.Status {
	case TieredAllocationBatchStatusIdle:
		return next == TieredAllocationBatchStatusReady || next == TieredAllocationBatchStatusStopped
	case TieredAllocationBatchStatusWarming:
		return next == TieredAllocationBatchStatusReady
	case TieredAllocationBatchStatusReady:
		switch next {
		case TieredAllocationBatchStatusDraining, TieredAllocationBatchStatusStopped:
			return true
		}
		return false
	case TieredAllocationBatchStatusDraining:
		switch next {
		case TieredAllocationBatchStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (tab *TieredAllocationBatch) MoveTo(next TieredAllocationBatchStatus) error {
	if !tab.CanMoveTo(next) {
		return fmt.Errorf("tiered allocation batch %v cannot move from %v to %v", tab.Code, tab.Status, next)
	}
	tab.Status = next
	return nil
}

func (tab *TieredAllocationBatch) Label() string {
	return fmt.Sprintf("%v [%v]", tab.Code, tab.Name)
}

func (tab *TieredAllocationBatch) Attribute(key string, fallback string) string {
	found, ok := tab.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (tab *TieredAllocationBatch) MeasuredValue() float64 {
	return float64(tab.WindowDays)
}

func (tab *TieredAllocationBatch) Copy() *TieredAllocationBatch {
	return &TieredAllocationBatch{
		Code:        tab.Code,
		Name:        tab.Name,
		WindowDays:  tab.WindowDays,
		Attributes:  tab.Attributes,
		Notes:       tab.Notes,
		Category:    tab.Category,
		Locale:      tab.Locale,
		Description: tab.Description,
		Status:      tab.Status,
	}
}

func (tab *TieredAllocationBatch) GroupKey() string {
	return text.Normalize(tab.Category)
}

// NewTieredAllocationBatch starts a tiered allocation batch in status idle.
func NewTieredAllocationBatch(code string, name string) *TieredAllocationBatch {
	return &TieredAllocationBatch{
		Code:        code,
		Name:        name,
		WindowDays:  0,
		Attributes:  map[string]string{},
		Notes:       "",
		Category:    "",
		Locale:      "",
		Description: "",
		Status:      TieredAllocationBatchStatusIdle,
	}
}

// TieredAllocationBatchRule is a rule a tiered allocation batch must pass. Check returns its problems, or
// none.
type TieredAllocationBatchRule interface {
	Check(item *TieredAllocationBatch) []string
}

type TieredAllocationBatchRequiredNameRule struct {
	Message string
}

var _ TieredAllocationBatchRule = (*TieredAllocationBatchRequiredNameRule)(nil)

func (tabrnr *TieredAllocationBatchRequiredNameRule) Check(item *TieredAllocationBatch) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{tabrnr.Message}
	}
	return []string{}
}

type TieredAllocationBatchCategoryLengthRule struct {
	MaxLength int
}

var _ TieredAllocationBatchRule = (*TieredAllocationBatchCategoryLengthRule)(nil)

func (tabclr *TieredAllocationBatchCategoryLengthRule) Check(item *TieredAllocationBatch) []string {
	size := len(item.Category)
	if size > tabclr.MaxLength {
		return []string{fmt.Sprintf("category is %v characters, more than %v", size, tabclr.MaxLength)}
	}
	return []string{}
}

type TieredAllocationBatchCodePrefixRule struct {
	Prefix string
}

var _ TieredAllocationBatchRule = (*TieredAllocationBatchCodePrefixRule)(nil)

func (tabcpr *TieredAllocationBatchCodePrefixRule) Check(item *TieredAllocationBatch) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tabcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tabcpr.Prefix)}
	}
	return []string{}
}

type TieredAllocationBatchRequiredCodeRule struct {
	Message string
}

var _ TieredAllocationBatchRule = (*TieredAllocationBatchRequiredCodeRule)(nil)

func (tabrcr *TieredAllocationBatchRequiredCodeRule) Check(item *TieredAllocationBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tabrcr.Message}
	}
	return []string{}
}

// TieredAllocationBatchValidator runs every rule of a tiered allocation batch.
type TieredAllocationBatchValidator struct {
	Rules []TieredAllocationBatchRule
}

func (tabv *TieredAllocationBatchValidator) Validate(item *TieredAllocationBatch) []string {
	problems := []string{}
	for _, rule := range tabv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tabv *TieredAllocationBatchValidator) RequireValid(item *TieredAllocationBatch) error {
	problems := tabv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tabv *TieredAllocationBatchValidator) ValidateAll(items []*TieredAllocationBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tabv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredAllocationBatchValidator() *TieredAllocationBatchValidator {
	return &TieredAllocationBatchValidator{
		Rules: []TieredAllocationBatchRule{
			&TieredAllocationBatchRequiredNameRule{Message: "tiered allocation batch needs an entry"},
			&TieredAllocationBatchCategoryLengthRule{MaxLength: 86400},
			&TieredAllocationBatchCodePrefixRule{Prefix: "X"},
			&TieredAllocationBatchRequiredCodeRule{Message: "tiered allocation batch needs a value"},
		},
	}
}

// TieredAllocationBatchStore keeps tiered allocation batches by code.
type TieredAllocationBatchStore interface {
	Find(code string) (*TieredAllocationBatch, bool)
	Save(item *TieredAllocationBatch)
	Remove(code string) bool
	List() []*TieredAllocationBatch
}

// MemoryTieredAllocationBatchStore keeps records in memory, in the order they were first saved.
type MemoryTieredAllocationBatchStore struct {
	Items map[string]*TieredAllocationBatch
	Order []string
}

var _ TieredAllocationBatchStore = (*MemoryTieredAllocationBatchStore)(nil)

func (m *MemoryTieredAllocationBatchStore) Find(code string) (*TieredAllocationBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredAllocationBatchStore) Save(item *TieredAllocationBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredAllocationBatchStore) Remove(code string) bool {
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

func (m *MemoryTieredAllocationBatchStore) List() []*TieredAllocationBatch {
	out := []*TieredAllocationBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredAllocationBatchStore() TieredAllocationBatchStore {
	return &MemoryTieredAllocationBatchStore{Items: map[string]*TieredAllocationBatch{}, Order: []string{}}
}

// CachedTieredAllocationBatchStore serves reads from a short-lived cache in front of another store.
type CachedTieredAllocationBatchStore struct {
	Inner  TieredAllocationBatchStore
	Cache  *cache.TTLCache[*TieredAllocationBatch]
	Hits   int
	Misses int
}

var _ TieredAllocationBatchStore = (*CachedTieredAllocationBatchStore)(nil)

func (c *CachedTieredAllocationBatchStore) Find(code string) (*TieredAllocationBatch, bool) {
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

func (c *CachedTieredAllocationBatchStore) Save(item *TieredAllocationBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredAllocationBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredAllocationBatchStore) List() []*TieredAllocationBatch {
	return c.Inner.List()
}

func NewCachedTieredAllocationBatchStore(inner TieredAllocationBatchStore, ttl int, clockValue clock.Clock) TieredAllocationBatchStore {
	return &CachedTieredAllocationBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredAllocationBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredAllocationBatchQuery selects tiered allocation batches. Empty fields match all.
type TieredAllocationBatchQuery struct {
	Category      string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (tabq *TieredAllocationBatchQuery) Matches(item *TieredAllocationBatch) bool {
	if tabq.Category != "" && text.Normalize(item.Category) != text.Normalize(tabq.Category) {
		return false
	}
	if item.WindowDays < tabq.MinWindowDays {
		return false
	}
	if len(tabq.Statuses) > 0 && !slices.Contains(tabq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tabq *TieredAllocationBatchQuery) Apply(items []*TieredAllocationBatch) []*TieredAllocationBatch {
	matched := collections.Filter(items, func(candidate *TieredAllocationBatch) bool { return tabq.Matches(candidate) })
	if tabq.Limit > 0 && len(matched) > tabq.Limit {
		return collections.Take(matched, tabq.Limit)
	}
	return matched
}

func FindTieredAllocationBatches(store TieredAllocationBatchStore, query *TieredAllocationBatchQuery) []*TieredAllocationBatch {
	return query.Apply(store.List())
}

// TieredAllocationBatchStep is one step of the tiered allocation batch calculation.
type TieredAllocationBatchStep interface {
	Describe() string
	Adjust(item *TieredAllocationBatch, value float64) float64
}

type RoundingTieredAllocationBatchAdjuster struct {
	Step float64
}

var _ TieredAllocationBatchStep = (*RoundingTieredAllocationBatchAdjuster)(nil)

func (r *RoundingTieredAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredAllocationBatchAdjuster) Adjust(item *TieredAllocationBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CategoryTieredAllocationBatchAdjuster struct {
	Factors map[string]float64
}

var _ TieredAllocationBatchStep = (*CategoryTieredAllocationBatchAdjuster)(nil)

func (c *CategoryTieredAllocationBatchAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryTieredAllocationBatchAdjuster) Adjust(item *TieredAllocationBatch, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTieredAllocationBatchAdjuster struct {
	Percent float64
}

var _ TieredAllocationBatchStep = (*PercentTieredAllocationBatchAdjuster)(nil)

func (p *PercentTieredAllocationBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredAllocationBatchAdjuster) Adjust(item *TieredAllocationBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TieredAllocationBatchEngine runs the tiered allocation batch steps in order and keeps a trace of each.
type TieredAllocationBatchEngine struct {
	Steps   []TieredAllocationBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tabe *TieredAllocationBatchEngine) Compute(item *TieredAllocationBatch) float64 {
	current := item.MeasuredValue()
	tabe.Trace = []string{}
	for _, step := range tabe.Steps {
		next := step.Adjust(item, current)
		tabe.Trace = append(tabe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tabe.Floor, tabe.Ceiling)
}

func (tabe *TieredAllocationBatchEngine) Explain() string {
	return strings.Join(tabe.Trace, "\n")
}

func (tabe *TieredAllocationBatchEngine) EvaluateAll(items []*TieredAllocationBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tabe.Compute(item)
	}
	return results
}

func DefaultTieredAllocationBatchEngine() *TieredAllocationBatchEngine {
	return &TieredAllocationBatchEngine{
		Steps: []TieredAllocationBatchStep{
			&RoundingTieredAllocationBatchAdjuster{Step: 0.25},
			&CategoryTieredAllocationBatchAdjuster{
				Factors: map[string]float64{"east": 0.97, "retail": 0.87, "central": 1.18},
			},
			&PercentTieredAllocationBatchAdjuster{Percent: -10.4},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 72946.5,
	}
}

// TieredAllocationBatchView how screens and exports show a tiered allocation batch.
type TieredAllocationBatchView struct {
	CodeText    string
	Name        string
	WindowDays  string
	NotesText   string
	Category    string
	Locale      string
	Description string
	StatusLabel string
}

func ToTieredAllocationBatchView(item *TieredAllocationBatch) *TieredAllocationBatchView {
	return &TieredAllocationBatchView{
		CodeText:    item.Code,
		Name:        item.Name,
		WindowDays:  strconv.Itoa(item.WindowDays),
		NotesText:   item.Notes,
		Category:    item.Category,
		Locale:      text.Truncate(item.Locale, 80),
		Description: text.Truncate(item.Description, 40),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToTieredAllocationBatchViews(items []*TieredAllocationBatch) []*TieredAllocationBatchView {
	views := []*TieredAllocationBatchView{}
	for _, item := range items {
		views = append(views, ToTieredAllocationBatchView(item))
	}
	return views
}

func SumTieredAllocationBatchView(view *TieredAllocationBatchView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedWindowDays), nil
}

// TieredAllocationBatchCoordinator moves tiered allocation batches through their life cycle and keeps a
// journal of what it did.
type TieredAllocationBatchCoordinator struct {
	Store     TieredAllocationBatchStore
	Validator *TieredAllocationBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredAllocationBatchEngine
}

func (tabc *TieredAllocationBatchCoordinator) note(message string) {
	tabc.Journal = append(tabc.Journal, fmt.Sprintf("%v %v", tabc.Clock.Now(), message))
}

func (tabc *TieredAllocationBatchCoordinator) Submit(code string) error {
	item, ok := tabc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered allocation batch %v not found", code)
	}
	if err := tabc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredAllocationBatchStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tabc.Store.Save(item)
	tabc.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tabc *TieredAllocationBatchCoordinator) Close(code string, reason string) error {
	item, ok := tabc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered allocation batch %v not found", code)
	}
	if item.IsTerminal() {
		tabc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredAllocationBatchStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tabc.Store.Save(item)
	tabc.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tabc *TieredAllocationBatchCoordinator) Estimate(code string) (float64, error) {
	item, ok := tabc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered allocation batch %v not found", code)
	}
	result := tabc.Engine.Compute(item)
	tabc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tabc *TieredAllocationBatchCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tabc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tabc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tabc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredAllocationBatchCoordinator(store TieredAllocationBatchStore, clockValue clock.Clock) *TieredAllocationBatchCoordinator {
	return &TieredAllocationBatchCoordinator{
		Store:     store,
		Validator: DefaultTieredAllocationBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredAllocationBatchEngine(),
	}
}

func MergeTieredAllocationBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeTieredAllocationBatch runs the default retry policy against a probe that succeeds late.
func ProbeTieredAllocationBatch() int {
	policy := retry.DefaultPolicy("tiered-allocation-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
