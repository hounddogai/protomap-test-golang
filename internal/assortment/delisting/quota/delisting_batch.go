package quota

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

// DelistingBatchStatus where a delisting batch is in its life cycle.
type DelistingBatchStatus string

const (
	DelistingBatchStatusNew     DelistingBatchStatus = "new"
	DelistingBatchStatusQueued  DelistingBatchStatus = "queued"
	DelistingBatchStatusRunning DelistingBatchStatus = "running"
	DelistingBatchStatusDone    DelistingBatchStatus = "done"
	DelistingBatchStatusFailed  DelistingBatchStatus = "failed"
)

// DelistingBatch is the record of a delisting batch and its current status.
type DelistingBatch struct {
	Code      string
	Name      string
	OwnerID   string
	Active    bool
	BatchSize int
	Status    DelistingBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingBatch) IsTerminal() bool {
	switch d.Status {
	case DelistingBatchStatusFailed:
		return true
	}
	return false
}

func (d *DelistingBatch) CanMoveTo(next DelistingBatchStatus) bool {
	switch d.Status {
	case DelistingBatchStatusNew:
		return next == DelistingBatchStatusDone
	case DelistingBatchStatusQueued:
		return next == DelistingBatchStatusRunning
	case DelistingBatchStatusRunning:
		return next == DelistingBatchStatusDone
	case DelistingBatchStatusDone:
		return next == DelistingBatchStatusFailed
	}
	return false
}

func (d *DelistingBatch) MoveTo(next DelistingBatchStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting batch %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingBatch) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DelistingBatch) MeasuredValue() float64 {
	return float64(d.BatchSize)
}

func (d *DelistingBatch) Copy() *DelistingBatch {
	return &DelistingBatch{
		Code:      d.Code,
		Name:      d.Name,
		OwnerID:   d.OwnerID,
		Active:    d.Active,
		BatchSize: d.BatchSize,
		Status:    d.Status,
	}
}

func (d *DelistingBatch) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDelistingBatch starts a delisting batch in status new.
func NewDelistingBatch(code string, name string) *DelistingBatch {
	return &DelistingBatch{
		Code:      code,
		Name:      name,
		OwnerID:   "",
		Active:    false,
		BatchSize: 0,
		Status:    DelistingBatchStatusNew,
	}
}

// DelistingBatchRule is a rule a delisting batch must pass. Check returns its problems, or none.
type DelistingBatchRule interface {
	Check(item *DelistingBatch) []string
}

type DelistingBatchBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ DelistingBatchRule = (*DelistingBatchBatchSizeRangeRule)(nil)

func (d *DelistingBatchBatchSizeRangeRule) Check(item *DelistingBatch) []string {
	value := item.BatchSize
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, d.Max))
	}
	return problems
}

type DelistingBatchActiveGuardRule struct {
	Limit int
}

var _ DelistingBatchRule = (*DelistingBatchActiveGuardRule)(nil)

func (d *DelistingBatchActiveGuardRule) Check(item *DelistingBatch) []string {
	if item.Active && item.BatchSize > d.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while active", item.BatchSize, d.Limit)}
	}
	return []string{}
}

type DelistingBatchOwnerIDLengthRule struct {
	MaxLength int
}

var _ DelistingBatchRule = (*DelistingBatchOwnerIDLengthRule)(nil)

func (d *DelistingBatchOwnerIDLengthRule) Check(item *DelistingBatch) []string {
	size := len(item.OwnerID)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingBatchRequiredCodeRule struct {
	Message string
}

var _ DelistingBatchRule = (*DelistingBatchRequiredCodeRule)(nil)

func (d *DelistingBatchRequiredCodeRule) Check(item *DelistingBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingBatchNameLengthRule struct {
	MaxLength int
}

var _ DelistingBatchRule = (*DelistingBatchNameLengthRule)(nil)

func (d *DelistingBatchNameLengthRule) Check(item *DelistingBatch) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingBatchValidator runs every rule of a delisting batch.
type DelistingBatchValidator struct {
	Rules []DelistingBatchRule
}

func (d *DelistingBatchValidator) Validate(item *DelistingBatch) []string {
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

func (d *DelistingBatchValidator) RequireValid(item *DelistingBatch) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingBatchValidator) ValidateAll(items []*DelistingBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingBatchValidator() *DelistingBatchValidator {
	return &DelistingBatchValidator{
		Rules: []DelistingBatchRule{
			&DelistingBatchBatchSizeRangeRule{Min: 255, Max: 86400},
			&DelistingBatchActiveGuardRule{Limit: 1000},
			&DelistingBatchOwnerIDLengthRule{MaxLength: 64},
			&DelistingBatchRequiredCodeRule{Message: "delisting batch needs a value"},
			&DelistingBatchNameLengthRule{MaxLength: 64},
		},
	}
}

// DelistingBatchStore keeps delisting batches by code.
type DelistingBatchStore interface {
	Find(code string) (*DelistingBatch, bool)
	Save(item *DelistingBatch)
	Remove(code string) bool
	List() []*DelistingBatch
}

// MemoryDelistingBatchStore keeps records in memory, in the order they were first saved.
type MemoryDelistingBatchStore struct {
	Items map[string]*DelistingBatch
	Order []string
}

var _ DelistingBatchStore = (*MemoryDelistingBatchStore)(nil)

func (m *MemoryDelistingBatchStore) Find(code string) (*DelistingBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingBatchStore) Save(item *DelistingBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingBatchStore) Remove(code string) bool {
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

func (m *MemoryDelistingBatchStore) List() []*DelistingBatch {
	out := []*DelistingBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingBatchStore() DelistingBatchStore {
	return &MemoryDelistingBatchStore{Items: map[string]*DelistingBatch{}, Order: []string{}}
}

// CachedDelistingBatchStore serves reads from a short-lived cache in front of another store.
type CachedDelistingBatchStore struct {
	Inner  DelistingBatchStore
	Cache  *cache.TTLCache[*DelistingBatch]
	Hits   int
	Misses int
}

var _ DelistingBatchStore = (*CachedDelistingBatchStore)(nil)

func (c *CachedDelistingBatchStore) Find(code string) (*DelistingBatch, bool) {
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

func (c *CachedDelistingBatchStore) Save(item *DelistingBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingBatchStore) List() []*DelistingBatch {
	return c.Inner.List()
}

func NewCachedDelistingBatchStore(inner DelistingBatchStore, ttl int, clockValue clock.Clock) DelistingBatchStore {
	return &CachedDelistingBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingBatchQuery selects delisting batches. Empty fields match all.
type DelistingBatchQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (d *DelistingBatchQuery) Matches(item *DelistingBatch) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.BatchSize < d.MinBatchSize {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingBatchQuery) Apply(items []*DelistingBatch) []*DelistingBatch {
	matched := collections.Filter(items, func(candidate *DelistingBatch) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingBatches(store DelistingBatchStore, query *DelistingBatchQuery) []*DelistingBatch {
	return query.Apply(store.List())
}

// DelistingBatchStep is one step of the delisting batch calculation.
type DelistingBatchStep interface {
	Describe() string
	Adjust(item *DelistingBatch, value float64) float64
}

type TieredDelistingBatchAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingBatchStep = (*TieredDelistingBatchAdjuster)(nil)

func (tdba *TieredDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdba.Bounds))
}

func (tdba *TieredDelistingBatchAdjuster) Adjust(item *DelistingBatch, value float64) float64 {
	for index := range len(tdba.Bounds) {
		if value <= tdba.Bounds[index] && index < len(tdba.Rates) {
			return value * tdba.Rates[index]
		}
	}
	return value
}

type DelistingBatchBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ DelistingBatchStep = (*DelistingBatchBatchSizeOffsetAdjuster)(nil)

func (d *DelistingBatchBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", d.Weight)
}

func (d *DelistingBatchBatchSizeOffsetAdjuster) Adjust(item *DelistingBatch, value float64) float64 {
	return value + float64(item.BatchSize)*d.Weight
}

type FlaggedDelistingBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingBatchStep = (*FlaggedDelistingBatchAdjuster)(nil)

func (f *FlaggedDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingBatchAdjuster) Adjust(item *DelistingBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentDelistingBatchAdjuster struct {
	Percent float64
}

var _ DelistingBatchStep = (*PercentDelistingBatchAdjuster)(nil)

func (p *PercentDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingBatchAdjuster) Adjust(item *DelistingBatch, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type NameDelistingBatchAdjuster struct {
	Factors map[string]float64
}

var _ DelistingBatchStep = (*NameDelistingBatchAdjuster)(nil)

func (n *NameDelistingBatchAdjuster) Describe() string {
	return "by name"
}

func (n *NameDelistingBatchAdjuster) Adjust(item *DelistingBatch, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumDelistingBatchAdjuster struct {
	Minimum float64
}

var _ DelistingBatchStep = (*MinimumDelistingBatchAdjuster)(nil)

func (m *MinimumDelistingBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingBatchAdjuster) Adjust(item *DelistingBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DelistingBatchEngine runs the delisting batch steps in order and keeps a trace of each.
type DelistingBatchEngine struct {
	Steps   []DelistingBatchStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingBatchEngine) Run(item *DelistingBatch) float64 {
	current := item.MeasuredValue()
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

func (d *DelistingBatchEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingBatchEngine) EvaluateAll(items []*DelistingBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDelistingBatchEngine(flagsValue *flags.Registry) *DelistingBatchEngine {
	return &DelistingBatchEngine{
		Steps: []DelistingBatchStep{
			&TieredDelistingBatchAdjuster{Bounds: []float64{117.0, 4393.0}, Rates: []float64{0.92, 0.86}},
			&DelistingBatchBatchSizeOffsetAdjuster{Weight: 1.95},
			&FlaggedDelistingBatchAdjuster{Flags: flagsValue, Flag: "delisting-batch-adaptive", Percent: -4.1},
			&PercentDelistingBatchAdjuster{Percent: -0.0},
			&NameDelistingBatchAdjuster{Factors: map[string]float64{"retail": 0.78}},
			&MinimumDelistingBatchAdjuster{Minimum: 28.6},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 8460.3,
	}
}

// DelistingBatchView how screens and exports show a delisting batch.
type DelistingBatchView struct {
	CodeText    string
	Name        string
	OwnerID     string
	Active      string
	BatchSize   string
	StatusLabel string
}

func ToDelistingBatchView(item *DelistingBatch) *DelistingBatchView {
	return &DelistingBatchView{
		CodeText:    item.Code,
		Name:        item.Name,
		OwnerID:     item.OwnerID,
		Active:      fmt.Sprintf("%v", item.Active),
		BatchSize:   strconv.Itoa(item.BatchSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingBatchViews(items []*DelistingBatch) []*DelistingBatchView {
	views := []*DelistingBatchView{}
	for _, item := range items {
		views = append(views, ToDelistingBatchView(item))
	}
	return views
}

func SumDelistingBatchView(view *DelistingBatchView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedBatchSize), nil
}

// DelistingBatchReport totals of delisting batches by name.
type DelistingBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DelistingBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DelistingBatchReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDelistingBatchReport(title string, items []*DelistingBatch, clockValue clock.Clock) *DelistingBatchReport {
	groups := collections.GroupBy(items, func(entry *DelistingBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DelistingBatch) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &DelistingBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DelistingBatchService moves delisting batches through their life cycle and keeps a journal of what it did.
type DelistingBatchService struct {
	Store     DelistingBatchStore
	Validator *DelistingBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingBatchEngine
}

func (d *DelistingBatchService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingBatchService) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting batch %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingBatchStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (d *DelistingBatchService) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting batch %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingBatchStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (d *DelistingBatchService) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting batch %v not found", code)
	}
	result := d.Engine.Run(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingBatchService) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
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

func NewDelistingBatchService(store DelistingBatchStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingBatchService {
	return &DelistingBatchService{
		Store:     store,
		Validator: DefaultDelistingBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingBatchEngine(flagsValue),
	}
}

func DelistingBatchWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeDelistingBatch runs the default retry policy against a probe that succeeds late.
func ProbeDelistingBatch() int {
	policy := retry.DefaultPolicy("delisting-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
