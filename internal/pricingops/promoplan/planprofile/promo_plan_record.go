package planprofile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PromoPlanRecordStatus where a promo plan record is in its life cycle.
type PromoPlanRecordStatus string

const (
	PromoPlanRecordStatusProposed  PromoPlanRecordStatus = "proposed"
	PromoPlanRecordStatusApproved  PromoPlanRecordStatus = "approved"
	PromoPlanRecordStatusRejected  PromoPlanRecordStatus = "rejected"
	PromoPlanRecordStatusWithdrawn PromoPlanRecordStatus = "withdrawn"
)

// PromoPlanRecord is a promo plan record. Its code is unique within a tenant.
type PromoPlanRecord struct {
	Code         string
	Title        string
	StartsAt     int
	ReorderPoint int
	FloorValue   float64
	EndsAt       int
	Status       PromoPlanRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanRecord) IsTerminal() bool {
	switch p.Status {
	case PromoPlanRecordStatusWithdrawn:
		return true
	}
	return false
}

func (p *PromoPlanRecord) CanMoveTo(next PromoPlanRecordStatus) bool {
	switch p.Status {
	case PromoPlanRecordStatusProposed:
		return next == PromoPlanRecordStatusApproved || next == PromoPlanRecordStatusWithdrawn
	case PromoPlanRecordStatusApproved:
		return next == PromoPlanRecordStatusRejected
	case PromoPlanRecordStatusRejected:
		switch next {
		case PromoPlanRecordStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PromoPlanRecord) MoveTo(next PromoPlanRecordStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan record %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.StartsAt = int(time.Now().Unix())
	return nil
}

func (p *PromoPlanRecord) Label() string {
	return fmt.Sprintf("%v %v", "promo plan record", p.Code)
}

func (p *PromoPlanRecord) ProjectedExposure() float64 {
	return math.Round((float64(p.StartsAt)+float64(p.ReorderPoint))*100) / 100
}

func (p *PromoPlanRecord) Copy() *PromoPlanRecord {
	return &PromoPlanRecord{
		Code:         p.Code,
		Title:        p.Title,
		StartsAt:     p.StartsAt,
		ReorderPoint: p.ReorderPoint,
		FloorValue:   p.FloorValue,
		EndsAt:       p.EndsAt,
		Status:       p.Status,
	}
}

func (p *PromoPlanRecord) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPromoPlanRecord starts a promo plan record in status proposed.
func NewPromoPlanRecord(code string, title string) *PromoPlanRecord {
	return &PromoPlanRecord{
		Code:         code,
		Title:        title,
		StartsAt:     0,
		ReorderPoint: 0,
		FloorValue:   0.0,
		EndsAt:       0,
		Status:       PromoPlanRecordStatusProposed,
	}
}

// PromoPlanRecordRule is a rule a promo plan record must pass. Check returns its problems, or none.
type PromoPlanRecordRule interface {
	Check(item *PromoPlanRecord) []string
}

type PromoPlanRecordCodePrefixRule struct {
	Prefix string
}

var _ PromoPlanRecordRule = (*PromoPlanRecordCodePrefixRule)(nil)

func (p *PromoPlanRecordCodePrefixRule) Check(item *PromoPlanRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PromoPlanRecordAllowedTitleRule struct {
	Allowed []string
}

var _ PromoPlanRecordRule = (*PromoPlanRecordAllowedTitleRule)(nil)

func (p *PromoPlanRecordAllowedTitleRule) Check(item *PromoPlanRecord) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is out of range", item.Title)}
	}
	return []string{}
}

type PromoPlanRecordFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanRecordRule = (*PromoPlanRecordFloorValueRangeRule)(nil)

func (p *PromoPlanRecordFloorValueRangeRule) Check(item *PromoPlanRecord) []string {
	value := item.FloorValue
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanRecordTitleLengthRule struct {
	MaxLength int
}

var _ PromoPlanRecordRule = (*PromoPlanRecordTitleLengthRule)(nil)

func (p *PromoPlanRecordTitleLengthRule) Check(item *PromoPlanRecord) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanRecordStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanRecordRule = (*PromoPlanRecordStartsAtRangeRule)(nil)

func (p *PromoPlanRecordStartsAtRangeRule) Check(item *PromoPlanRecord) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PromoPlanRecordEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PromoPlanRecordRule = (*PromoPlanRecordEndsAtRangeRule)(nil)

func (p *PromoPlanRecordEndsAtRangeRule) Check(item *PromoPlanRecord) []string {
	value := item.EndsAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, p.Max))
	}
	return problems
}

// PromoPlanRecordValidator runs every rule of a promo plan record.
type PromoPlanRecordValidator struct {
	Rules []PromoPlanRecordRule
}

func (p *PromoPlanRecordValidator) Validate(item *PromoPlanRecord) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanRecordValidator) RequireValid(item *PromoPlanRecord) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanRecordValidator) ValidateAll(items []*PromoPlanRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanRecordValidator() *PromoPlanRecordValidator {
	return &PromoPlanRecordValidator{
		Rules: []PromoPlanRecordRule{
			&PromoPlanRecordCodePrefixRule{Prefix: "OPS"},
			&PromoPlanRecordAllowedTitleRule{Allowed: []string{"fallback", "pending", "pending"}},
			&PromoPlanRecordFloorValueRangeRule{Min: 8.8, Max: 4870.2},
			&PromoPlanRecordTitleLengthRule{MaxLength: 255},
			&PromoPlanRecordStartsAtRangeRule{Min: 80, Max: 1000},
			&PromoPlanRecordEndsAtRangeRule{Min: 16, Max: 1000},
		},
	}
}

// PromoPlanRecordStore keeps promo plan records by code.
type PromoPlanRecordStore interface {
	Find(code string) (*PromoPlanRecord, bool)
	Save(item *PromoPlanRecord)
	Remove(code string) bool
	List() []*PromoPlanRecord
}

// MemoryPromoPlanRecordStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanRecordStore struct {
	Items map[string]*PromoPlanRecord
	Order []string
}

var _ PromoPlanRecordStore = (*MemoryPromoPlanRecordStore)(nil)

func (m *MemoryPromoPlanRecordStore) Find(code string) (*PromoPlanRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanRecordStore) Save(item *PromoPlanRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanRecordStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanRecordStore) List() []*PromoPlanRecord {
	out := []*PromoPlanRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanRecordStore() PromoPlanRecordStore {
	return &MemoryPromoPlanRecordStore{Items: map[string]*PromoPlanRecord{}, Order: []string{}}
}

// CachedPromoPlanRecordStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanRecordStore struct {
	Inner  PromoPlanRecordStore
	Cache  *cache.TTLCache[*PromoPlanRecord]
	Hits   int
	Misses int
}

var _ PromoPlanRecordStore = (*CachedPromoPlanRecordStore)(nil)

func (c *CachedPromoPlanRecordStore) Find(code string) (*PromoPlanRecord, bool) {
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

func (c *CachedPromoPlanRecordStore) Save(item *PromoPlanRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanRecordStore) List() []*PromoPlanRecord {
	return c.Inner.List()
}

func NewCachedPromoPlanRecordStore(inner PromoPlanRecordStore, ttl int, clockValue clock.Clock) PromoPlanRecordStore {
	return &CachedPromoPlanRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanRecord](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanRecordQuery selects promo plan records. Empty fields match all.
type PromoPlanRecordQuery struct {
	Title         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (p *PromoPlanRecordQuery) Matches(item *PromoPlanRecord) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.FloorValue < p.MinFloorValue {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanRecordQuery) Apply(items []*PromoPlanRecord) []*PromoPlanRecord {
	matched := collections.Filter(items, func(candidate *PromoPlanRecord) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanRecords(store PromoPlanRecordStore, query *PromoPlanRecordQuery) []*PromoPlanRecord {
	return query.Apply(store.List())
}

// PromoPlanRecordModifier is one step of the promo plan record calculation.
type PromoPlanRecordModifier interface {
	Describe() string
	Adjust(item *PromoPlanRecord, value float64) float64
}

type MinimumPromoPlanRecordAdjuster struct {
	Minimum float64
}

var _ PromoPlanRecordModifier = (*MinimumPromoPlanRecordAdjuster)(nil)

func (m *MinimumPromoPlanRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPromoPlanRecordAdjuster) Adjust(item *PromoPlanRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedPromoPlanRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PromoPlanRecordModifier = (*FlaggedPromoPlanRecordAdjuster)(nil)

func (f *FlaggedPromoPlanRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPromoPlanRecordAdjuster) Adjust(item *PromoPlanRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PromoPlanRecordFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ PromoPlanRecordModifier = (*PromoPlanRecordFloorValueOffsetAdjuster)(nil)

func (p *PromoPlanRecordFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", p.Weight)
}

func (p *PromoPlanRecordFloorValueOffsetAdjuster) Adjust(item *PromoPlanRecord, value float64) float64 {
	return value + item.FloorValue*p.Weight
}

type TieredPromoPlanRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PromoPlanRecordModifier = (*TieredPromoPlanRecordAdjuster)(nil)

func (tppra *TieredPromoPlanRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppra.Bounds))
}

func (tppra *TieredPromoPlanRecordAdjuster) Adjust(item *PromoPlanRecord, value float64) float64 {
	for index := range len(tppra.Bounds) {
		if value <= tppra.Bounds[index] && index < len(tppra.Rates) {
			return value * tppra.Rates[index]
		}
	}
	return value
}

// PromoPlanRecordEngine runs the promo plan record steps in order and keeps a trace of each.
type PromoPlanRecordEngine struct {
	Steps   []PromoPlanRecordModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PromoPlanRecordEngine) Price(item *PromoPlanRecord) float64 {
	current := item.ProjectedExposure()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PromoPlanRecordEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PromoPlanRecordEngine) EvaluateAll(items []*PromoPlanRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPromoPlanRecordEngine(flagsValue *flags.Registry) *PromoPlanRecordEngine {
	return &PromoPlanRecordEngine{
		Steps: []PromoPlanRecordModifier{
			&MinimumPromoPlanRecordAdjuster{Minimum: 26.7},
			&FlaggedPromoPlanRecordAdjuster{Flags: flagsValue, Flag: "promo-plan-record-legacy", Percent: 3.2},
			&PromoPlanRecordFloorValueOffsetAdjuster{Weight: 0.74},
			&TieredPromoPlanRecordAdjuster{Bounds: []float64{1604.0, 8324.0}, Rates: []float64{0.87, 1.1}},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 92430.5,
	}
}

// PromoPlanRecordView how screens and exports show a promo plan record.
type PromoPlanRecordView struct {
	Code         string
	Title        string
	StartsAt     string
	ReorderPoint string
	FloorValue   string
	EndsAt       string
	StatusLabel  string
}

func ToPromoPlanRecordView(item *PromoPlanRecord) *PromoPlanRecordView {
	return &PromoPlanRecordView{
		Code:         item.Code,
		Title:        item.Title,
		StartsAt:     strconv.Itoa(item.StartsAt),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		EndsAt:       strconv.Itoa(item.EndsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanRecordViews(items []*PromoPlanRecord) []*PromoPlanRecordView {
	views := []*PromoPlanRecordView{}
	for _, item := range items {
		views = append(views, ToPromoPlanRecordView(item))
	}
	return views
}

func SumPromoPlanRecordView(view *PromoPlanRecordView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedReorderPoint) + parsedFloorValue, nil
}

// PromoPlanRecordReport totals of promo plan records by title.
type PromoPlanRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanRecordReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanRecordReport(title string, items []*PromoPlanRecord, clockValue clock.Clock) *PromoPlanRecordReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &PromoPlanRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanRecordWorkflow moves promo plan records through their life cycle and keeps a journal of what it
// did.
type PromoPlanRecordWorkflow struct {
	Store     PromoPlanRecordStore
	Validator *PromoPlanRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PromoPlanRecordEngine
}

func (p *PromoPlanRecordWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanRecordWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan record %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanRecordStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PromoPlanRecordWorkflow) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan record %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanRecordStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PromoPlanRecordWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("promo plan record %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PromoPlanRecordWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPromoPlanRecordWorkflow(store PromoPlanRecordStore, clockValue clock.Clock, flagsValue *flags.Registry) *PromoPlanRecordWorkflow {
	return &PromoPlanRecordWorkflow{
		Store:     store,
		Validator: DefaultPromoPlanRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPromoPlanRecordEngine(flagsValue),
	}
}

// ProbePromoPlanRecord runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanRecord() int {
	policy := retry.DefaultPolicy("promo-plan-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func PromoPlanRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
