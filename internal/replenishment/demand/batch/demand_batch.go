// Package batch holds the demand batch records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package batch

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandBatchStatus where a demand batch is in its life cycle.
type DemandBatchStatus string

const (
	DemandBatchStatusIdle     DemandBatchStatus = "idle"
	DemandBatchStatusWarming  DemandBatchStatus = "warming"
	DemandBatchStatusReady    DemandBatchStatus = "ready"
	DemandBatchStatusDraining DemandBatchStatus = "draining"
	DemandBatchStatusStopped  DemandBatchStatus = "stopped"
)

// DemandBatch is a demand batch as the demand team keeps it.
type DemandBatch struct {
	Code            string
	Label           string
	Pinned          bool
	Currency        string
	Ceiling         float64
	Sequence        int
	ListPrice       float64
	DurationMinutes int
	UpdatedAt       int
	UnitPrice       float64
	Visible         bool
	Status          DemandBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandBatch) IsTerminal() bool {
	switch d.Status {
	case DemandBatchStatusStopped:
		return true
	}
	return false
}

func (d *DemandBatch) CanMoveTo(next DemandBatchStatus) bool {
	switch d.Status {
	case DemandBatchStatusIdle:
		return next == DemandBatchStatusWarming || next == DemandBatchStatusDraining
	case DemandBatchStatusWarming:
		return next == DemandBatchStatusReady
	case DemandBatchStatusReady:
		return next == DemandBatchStatusStopped
	case DemandBatchStatusDraining:
		switch next {
		case DemandBatchStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DemandBatch) MoveTo(next DemandBatchStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand batch %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (d *DemandBatch) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DemandBatch) AdjustedExposure() float64 {
	return math.Round((d.UnitPrice+float64(d.DurationMinutes))*100) / 100
}

func (d *DemandBatch) Copy() *DemandBatch {
	return &DemandBatch{
		Code:            d.Code,
		Label:           d.Label,
		Pinned:          d.Pinned,
		Currency:        d.Currency,
		Ceiling:         d.Ceiling,
		Sequence:        d.Sequence,
		ListPrice:       d.ListPrice,
		DurationMinutes: d.DurationMinutes,
		UpdatedAt:       d.UpdatedAt,
		UnitPrice:       d.UnitPrice,
		Visible:         d.Visible,
		Status:          d.Status,
	}
}

func (d *DemandBatch) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDemandBatch starts a demand batch in status idle.
func NewDemandBatch(code string, label string) *DemandBatch {
	return &DemandBatch{
		Code:            code,
		Label:           label,
		Pinned:          false,
		Currency:        "",
		Ceiling:         0.0,
		Sequence:        0,
		ListPrice:       0.0,
		DurationMinutes: 0,
		UpdatedAt:       0,
		UnitPrice:       0.0,
		Visible:         false,
		Status:          DemandBatchStatusIdle,
	}
}

// DemandBatchRule is a rule a demand batch must pass. Check returns its problems, or none.
type DemandBatchRule interface {
	Check(item *DemandBatch) []string
}

type DemandBatchRequiredLabelRule struct {
	Message string
}

var _ DemandBatchRule = (*DemandBatchRequiredLabelRule)(nil)

func (d *DemandBatchRequiredLabelRule) Check(item *DemandBatch) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandBatchPinnedGuardRule struct {
	Limit float64
}

var _ DemandBatchRule = (*DemandBatchPinnedGuardRule)(nil)

func (d *DemandBatchPinnedGuardRule) Check(item *DemandBatch) []string {
	if item.Pinned && item.Ceiling > d.Limit {
		return []string{fmt.Sprintf("ceiling %v exceeds %v while pinned", item.Ceiling, d.Limit)}
	}
	return []string{}
}

type DemandBatchCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ DemandBatchRule = (*DemandBatchCeilingRangeRule)(nil)

func (d *DemandBatchCeilingRangeRule) Check(item *DemandBatch) []string {
	value := item.Ceiling
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, d.Max))
	}
	return problems
}

type DemandBatchLabelLengthRule struct {
	MaxLength int
}

var _ DemandBatchRule = (*DemandBatchLabelLengthRule)(nil)

func (d *DemandBatchLabelLengthRule) Check(item *DemandBatch) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandBatchRequiredCurrencyRule struct {
	Message string
}

var _ DemandBatchRule = (*DemandBatchRequiredCurrencyRule)(nil)

func (d *DemandBatchRequiredCurrencyRule) Check(item *DemandBatch) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandBatchSequenceRangeRule struct {
	Min int
	Max int
}

var _ DemandBatchRule = (*DemandBatchSequenceRangeRule)(nil)

func (d *DemandBatchSequenceRangeRule) Check(item *DemandBatch) []string {
	value := item.Sequence
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, d.Max))
	}
	return problems
}

// DemandBatchValidator runs every rule of a demand batch.
type DemandBatchValidator struct {
	Rules []DemandBatchRule
}

func (d *DemandBatchValidator) Validate(item *DemandBatch) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DemandBatchValidator) RequireValid(item *DemandBatch) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandBatchValidator) ValidateAll(items []*DemandBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandBatchValidator() *DemandBatchValidator {
	return &DemandBatchValidator{
		Rules: []DemandBatchRule{
			&DemandBatchRequiredLabelRule{Message: "demand batch needs this field"},
			&DemandBatchPinnedGuardRule{Limit: 4.8},
			&DemandBatchCeilingRangeRule{Min: 0.9, Max: 3327.7},
			&DemandBatchLabelLengthRule{MaxLength: 86400},
			&DemandBatchRequiredCurrencyRule{Message: "demand batch needs a value"},
			&DemandBatchSequenceRangeRule{Min: 120, Max: 86400},
		},
	}
}

// DemandBatchStore keeps demand batches by code.
type DemandBatchStore interface {
	Find(code string) (*DemandBatch, bool)
	Save(item *DemandBatch)
	Remove(code string) bool
	List() []*DemandBatch
}

// MemoryDemandBatchStore keeps records in memory, in the order they were first saved.
type MemoryDemandBatchStore struct {
	Items map[string]*DemandBatch
	Order []string
}

var _ DemandBatchStore = (*MemoryDemandBatchStore)(nil)

func (m *MemoryDemandBatchStore) Find(code string) (*DemandBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandBatchStore) Save(item *DemandBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandBatchStore) Remove(code string) bool {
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

func (m *MemoryDemandBatchStore) List() []*DemandBatch {
	out := []*DemandBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandBatchStore() DemandBatchStore {
	return &MemoryDemandBatchStore{Items: map[string]*DemandBatch{}, Order: []string{}}
}

// CachedDemandBatchStore serves reads from a short-lived cache in front of another store.
type CachedDemandBatchStore struct {
	Inner  DemandBatchStore
	Cache  *cache.TTLCache[*DemandBatch]
	Hits   int
	Misses int
}

var _ DemandBatchStore = (*CachedDemandBatchStore)(nil)

func (c *CachedDemandBatchStore) Find(code string) (*DemandBatch, bool) {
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

func (c *CachedDemandBatchStore) Save(item *DemandBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandBatchStore) List() []*DemandBatch {
	return c.Inner.List()
}

func NewCachedDemandBatchStore(inner DemandBatchStore, ttl int, clockValue clock.Clock) DemandBatchStore {
	return &CachedDemandBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandBatch](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandBatchQuery selects demand batches. Empty fields match all.
type DemandBatchQuery struct {
	Label              string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (d *DemandBatchQuery) Matches(item *DemandBatch) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.DurationMinutes < d.MinDurationMinutes {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandBatchQuery) Apply(items []*DemandBatch) []*DemandBatch {
	matched := collections.Filter(items, func(candidate *DemandBatch) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandBatches(store DemandBatchStore, query *DemandBatchQuery) []*DemandBatch {
	return query.Apply(store.List())
}

// DemandBatchFactor is one step of the demand batch calculation.
type DemandBatchFactor interface {
	Describe() string
	Adjust(item *DemandBatch, value float64) float64
}

type PercentDemandBatchAdjuster struct {
	Percent float64
}

var _ DemandBatchFactor = (*PercentDemandBatchAdjuster)(nil)

func (p *PercentDemandBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandBatchAdjuster) Adjust(item *DemandBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDemandBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandBatchFactor = (*TieredDemandBatchAdjuster)(nil)

func (tdba *TieredDemandBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdba.Bounds))
}

func (tdba *TieredDemandBatchAdjuster) Adjust(item *DemandBatch, value float64) float64 {
	for index := range len(tdba.Bounds) {
		if value <= tdba.Bounds[index] && index < len(tdba.Rates) {
			return value * tdba.Rates[index]
		}
	}
	return value
}

type CapDemandBatchAdjuster struct {
	Cap float64
}

var _ DemandBatchFactor = (*CapDemandBatchAdjuster)(nil)

func (c *CapDemandBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandBatchAdjuster) Adjust(item *DemandBatch, value float64) float64 {
	return min(value, c.Cap)
}

type LabelDemandBatchAdjuster struct {
	Factors map[string]float64
}

var _ DemandBatchFactor = (*LabelDemandBatchAdjuster)(nil)

func (l *LabelDemandBatchAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDemandBatchAdjuster) Adjust(item *DemandBatch, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingDemandBatchAdjuster struct {
	Step float64
}

var _ DemandBatchFactor = (*RoundingDemandBatchAdjuster)(nil)

func (r *RoundingDemandBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandBatchAdjuster) Adjust(item *DemandBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// DemandBatchEngine runs the demand batch steps in order and keeps a trace of each.
type DemandBatchEngine struct {
	Steps   []DemandBatchFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandBatchEngine) Price(item *DemandBatch) float64 {
	current := item.AdjustedExposure()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DemandBatchEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandBatchEngine) EvaluateAll(items []*DemandBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandBatchEngine() *DemandBatchEngine {
	return &DemandBatchEngine{
		Steps: []DemandBatchFactor{
			&PercentDemandBatchAdjuster{Percent: 2.7},
			&TieredDemandBatchAdjuster{Bounds: []float64{1282.0, 9498.0}, Rates: []float64{1.0, 1.05}},
			&CapDemandBatchAdjuster{Cap: 44971.0},
			&LabelDemandBatchAdjuster{Factors: map[string]float64{"online": 0.84, "east": 1.29}},
			&RoundingDemandBatchAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 24764.4,
	}
}

// DemandBatchView how screens and exports show a demand batch.
type DemandBatchView struct {
	Code            string
	LabelText       string
	Pinned          string
	CurrencyText    string
	CeilingText     string
	Sequence        string
	ListPriceText   string
	DurationMinutes string
	UpdatedAt       string
	UnitPrice       string
	VisibleText     string
	StatusLabel     string
}

func ToDemandBatchView(item *DemandBatch) *DemandBatchView {
	return &DemandBatchView{
		Code:            item.Code,
		LabelText:       item.Label,
		Pinned:          fmt.Sprintf("%v", item.Pinned),
		CurrencyText:    item.Currency,
		CeilingText:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Sequence:        strconv.Itoa(item.Sequence),
		ListPriceText:   strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		UpdatedAt:       strconv.Itoa(item.UpdatedAt),
		UnitPrice:       strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		VisibleText:     fmt.Sprintf("%v", item.Visible),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToDemandBatchViews(items []*DemandBatch) []*DemandBatchView {
	views := []*DemandBatchView{}
	for _, item := range items {
		views = append(views, ToDemandBatchView(item))
	}
	return views
}

func SumDemandBatchView(view *DemandBatchView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedCeiling + float64(parsedSequence) + parsedListPrice, nil
}

// DemandBatchManager moves demand batches through their life cycle and keeps a journal of what it did.
type DemandBatchManager struct {
	Store     DemandBatchStore
	Validator *DemandBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandBatchEngine
}

func (d *DemandBatchManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandBatchManager) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand batch %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandBatchStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DemandBatchManager) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand batch %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandBatchStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DemandBatchManager) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand batch %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandBatchManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDemandBatchManager(store DemandBatchStore, clockValue clock.Clock) *DemandBatchManager {
	return &DemandBatchManager{
		Store:     store,
		Validator: DefaultDemandBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandBatchEngine(),
	}
}

// DemandBatchBudgetFit counts how many amounts fit in a budget of 45323.0, in order.
func DemandBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45323.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func DemandBatchBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeDemandBatch runs the default retry policy against a probe that succeeds late.
func ProbeDemandBatch() int {
	policy := retry.DefaultPolicy("demand-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
