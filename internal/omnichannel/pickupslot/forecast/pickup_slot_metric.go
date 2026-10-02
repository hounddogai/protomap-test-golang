package forecast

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PickupSlotMetricStatus where a pickup slot metric is in its life cycle.
type PickupSlotMetricStatus string

const (
	PickupSlotMetricStatusIdle     PickupSlotMetricStatus = "idle"
	PickupSlotMetricStatusWarming  PickupSlotMetricStatus = "warming"
	PickupSlotMetricStatusReady    PickupSlotMetricStatus = "ready"
	PickupSlotMetricStatusDraining PickupSlotMetricStatus = "draining"
	PickupSlotMetricStatusStopped  PickupSlotMetricStatus = "stopped"
)

// PickupSlotMetric is a pickup slot metric. Its code is unique within a tenant.
type PickupSlotMetric struct {
	Code     string
	Label    string
	PackSize int
	Unit     string
	EndsAt   int
	Capacity int
	Tags     []string
	Status   PickupSlotMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PickupSlotMetric) IsTerminal() bool {
	switch p.Status {
	case PickupSlotMetricStatusStopped:
		return true
	}
	return false
}

func (p *PickupSlotMetric) CanMoveTo(next PickupSlotMetricStatus) bool {
	switch p.Status {
	case PickupSlotMetricStatusIdle:
		switch next {
		case PickupSlotMetricStatusDraining:
			return true
		}
		return false
	case PickupSlotMetricStatusWarming:
		return next == PickupSlotMetricStatusReady
	case PickupSlotMetricStatusReady:
		switch next {
		case PickupSlotMetricStatusStopped:
			return true
		}
		return false
	case PickupSlotMetricStatusDraining:
		return next == PickupSlotMetricStatusStopped
	}
	return false
}

func (p *PickupSlotMetric) MoveTo(next PickupSlotMetricStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pickup slot metric %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PickupSlotMetric) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PickupSlotMetric) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PickupSlotMetric) ProjectedVolume() float64 {
	return math.Round((float64(p.EndsAt)+float64(p.Capacity))*100) / 100
}

func (p *PickupSlotMetric) Copy() *PickupSlotMetric {
	return &PickupSlotMetric{
		Code:     p.Code,
		Label:    p.Label,
		PackSize: p.PackSize,
		Unit:     p.Unit,
		EndsAt:   p.EndsAt,
		Capacity: p.Capacity,
		Tags:     p.Tags,
		Status:   p.Status,
	}
}

func (p *PickupSlotMetric) GroupKey() string {
	return text.Normalize(p.Unit)
}

// NewPickupSlotMetric starts a pickup slot metric in status idle.
func NewPickupSlotMetric(code string, label string) *PickupSlotMetric {
	return &PickupSlotMetric{
		Code:     code,
		Label:    label,
		PackSize: 0,
		Unit:     "",
		EndsAt:   0,
		Capacity: 0,
		Tags:     []string{},
		Status:   PickupSlotMetricStatusIdle,
	}
}

// PickupSlotMetricRule is a rule a pickup slot metric must pass. Check returns its problems, or none.
type PickupSlotMetricRule interface {
	Check(item *PickupSlotMetric) []string
}

type PickupSlotMetricRequiredLabelRule struct {
	Message string
}

var _ PickupSlotMetricRule = (*PickupSlotMetricRequiredLabelRule)(nil)

func (p *PickupSlotMetricRequiredLabelRule) Check(item *PickupSlotMetric) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PickupSlotMetricEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotMetricRule = (*PickupSlotMetricEndsAtRangeRule)(nil)

func (p *PickupSlotMetricEndsAtRangeRule) Check(item *PickupSlotMetric) []string {
	value := item.EndsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PickupSlotMetricTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ PickupSlotMetricRule = (*PickupSlotMetricTagsLimitRule)(nil)

func (p *PickupSlotMetricTagsLimitRule) Check(item *PickupSlotMetric) []string {
	problems := []string{}
	if len(item.Tags) > p.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), p.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(p.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type PickupSlotMetricLabelLengthRule struct {
	MaxLength int
}

var _ PickupSlotMetricRule = (*PickupSlotMetricLabelLengthRule)(nil)

func (p *PickupSlotMetricLabelLengthRule) Check(item *PickupSlotMetric) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PickupSlotMetricPackSizeRangeRule struct {
	Min int
	Max int
}

var _ PickupSlotMetricRule = (*PickupSlotMetricPackSizeRangeRule)(nil)

func (p *PickupSlotMetricPackSizeRangeRule) Check(item *PickupSlotMetric) []string {
	value := item.PackSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PickupSlotMetricValidator runs every rule of a pickup slot metric.
type PickupSlotMetricValidator struct {
	Rules []PickupSlotMetricRule
}

func (p *PickupSlotMetricValidator) Validate(item *PickupSlotMetric) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PickupSlotMetricValidator) RequireValid(item *PickupSlotMetric) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PickupSlotMetricValidator) ValidateAll(items []*PickupSlotMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPickupSlotMetricValidator() *PickupSlotMetricValidator {
	return &PickupSlotMetricValidator{
		Rules: []PickupSlotMetricRule{
			&PickupSlotMetricRequiredLabelRule{Message: "pickup slot metric needs an entry"},
			&PickupSlotMetricEndsAtRangeRule{Min: 16, Max: 80},
			&PickupSlotMetricTagsLimitRule{MaxCount: 80, Banned: []string{"adaptive", "tiered", "fallback"}},
			&PickupSlotMetricLabelLengthRule{MaxLength: 120},
			&PickupSlotMetricPackSizeRangeRule{Min: 64, Max: 255},
		},
	}
}

// PickupSlotMetricStore keeps pickup slot metrics by code.
type PickupSlotMetricStore interface {
	Find(code string) (*PickupSlotMetric, bool)
	Save(item *PickupSlotMetric)
	Remove(code string) bool
	List() []*PickupSlotMetric
}

// MemoryPickupSlotMetricStore keeps records in memory, in the order they were first saved.
type MemoryPickupSlotMetricStore struct {
	Items map[string]*PickupSlotMetric
	Order []string
}

var _ PickupSlotMetricStore = (*MemoryPickupSlotMetricStore)(nil)

func (m *MemoryPickupSlotMetricStore) Find(code string) (*PickupSlotMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPickupSlotMetricStore) Save(item *PickupSlotMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPickupSlotMetricStore) Remove(code string) bool {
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

func (m *MemoryPickupSlotMetricStore) List() []*PickupSlotMetric {
	out := []*PickupSlotMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPickupSlotMetricStore() PickupSlotMetricStore {
	return &MemoryPickupSlotMetricStore{Items: map[string]*PickupSlotMetric{}, Order: []string{}}
}

// CachedPickupSlotMetricStore serves reads from a short-lived cache in front of another store.
type CachedPickupSlotMetricStore struct {
	Inner  PickupSlotMetricStore
	Cache  *cache.TTLCache[*PickupSlotMetric]
	Hits   int
	Misses int
}

var _ PickupSlotMetricStore = (*CachedPickupSlotMetricStore)(nil)

func (c *CachedPickupSlotMetricStore) Find(code string) (*PickupSlotMetric, bool) {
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

func (c *CachedPickupSlotMetricStore) Save(item *PickupSlotMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPickupSlotMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPickupSlotMetricStore) List() []*PickupSlotMetric {
	return c.Inner.List()
}

func NewCachedPickupSlotMetricStore(inner PickupSlotMetricStore, ttl int, clockValue clock.Clock) PickupSlotMetricStore {
	return &CachedPickupSlotMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PickupSlotMetric](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PickupSlotMetricQuery selects pickup slot metrics. Empty fields match all.
type PickupSlotMetricQuery struct {
	Unit      string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PickupSlotMetricQuery) Matches(item *PickupSlotMetric) bool {
	if p.Unit != "" && text.Normalize(item.Unit) != text.Normalize(p.Unit) {
		return false
	}
	if item.EndsAt < p.MinEndsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PickupSlotMetricQuery) Apply(items []*PickupSlotMetric) []*PickupSlotMetric {
	matched := collections.Filter(items, func(candidate *PickupSlotMetric) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPickupSlotMetrics(store PickupSlotMetricStore, query *PickupSlotMetricQuery) []*PickupSlotMetric {
	return query.Apply(store.List())
}

// PickupSlotMetricFactor is one step of the pickup slot metric calculation.
type PickupSlotMetricFactor interface {
	Describe() string
	Adjust(item *PickupSlotMetric, value float64) float64
}

type TieredPickupSlotMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PickupSlotMetricFactor = (*TieredPickupSlotMetricAdjuster)(nil)

func (tpsma *TieredPickupSlotMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tpsma.Bounds))
}

func (tpsma *TieredPickupSlotMetricAdjuster) Adjust(item *PickupSlotMetric, value float64) float64 {
	for index := range len(tpsma.Bounds) {
		if value <= tpsma.Bounds[index] && index < len(tpsma.Rates) {
			return value * tpsma.Rates[index]
		}
	}
	return value
}

type PickupSlotMetricCapacityOffsetAdjuster struct {
	Weight float64
}

var _ PickupSlotMetricFactor = (*PickupSlotMetricCapacityOffsetAdjuster)(nil)

func (p *PickupSlotMetricCapacityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus capacity times %v", p.Weight)
}

func (p *PickupSlotMetricCapacityOffsetAdjuster) Adjust(item *PickupSlotMetric, value float64) float64 {
	return value + float64(item.Capacity)*p.Weight
}

type FlaggedPickupSlotMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PickupSlotMetricFactor = (*FlaggedPickupSlotMetricAdjuster)(nil)

func (f *FlaggedPickupSlotMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPickupSlotMetricAdjuster) Adjust(item *PickupSlotMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentPickupSlotMetricAdjuster struct {
	Percent float64
}

var _ PickupSlotMetricFactor = (*PercentPickupSlotMetricAdjuster)(nil)

func (p *PercentPickupSlotMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPickupSlotMetricAdjuster) Adjust(item *PickupSlotMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// PickupSlotMetricEngine runs the pickup slot metric steps in order and keeps a trace of each.
type PickupSlotMetricEngine struct {
	Steps   []PickupSlotMetricFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PickupSlotMetricEngine) Price(item *PickupSlotMetric) float64 {
	current := item.ProjectedVolume()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PickupSlotMetricEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PickupSlotMetricEngine) EvaluateAll(items []*PickupSlotMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPickupSlotMetricEngine(flagsValue *flags.Registry) *PickupSlotMetricEngine {
	return &PickupSlotMetricEngine{
		Steps: []PickupSlotMetricFactor{
			&TieredPickupSlotMetricAdjuster{Bounds: []float64{2990.0, 9727.0}, Rates: []float64{0.95, 1.07}},
			&PickupSlotMetricCapacityOffsetAdjuster{Weight: 1.7},
			&FlaggedPickupSlotMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "pickup-slot-metric-tiered",
				Percent: -8.6,
			},
			&PercentPickupSlotMetricAdjuster{Percent: 11.7},
		},
		Trace:   []string{},
		Floor:   3.5,
		Ceiling: 93971.4,
	}
}

// PickupSlotMetricView how screens and exports show a pickup slot metric.
type PickupSlotMetricView struct {
	Code        string
	Label       string
	PackSize    string
	Unit        string
	EndsAt      string
	Capacity    string
	StatusLabel string
}

func ToPickupSlotMetricView(item *PickupSlotMetric) *PickupSlotMetricView {
	return &PickupSlotMetricView{
		Code:        item.Code,
		Label:       item.Label,
		PackSize:    strconv.Itoa(item.PackSize),
		Unit:        text.Truncate(item.Unit, 120),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Capacity:    strconv.Itoa(item.Capacity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPickupSlotMetricViews(items []*PickupSlotMetric) []*PickupSlotMetricView {
	views := []*PickupSlotMetricView{}
	for _, item := range items {
		views = append(views, ToPickupSlotMetricView(item))
	}
	return views
}

func SumPickupSlotMetricView(view *PickupSlotMetricView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedEndsAt) + float64(parsedCapacity), nil
}

// PickupSlotMetricReport totals of pickup slot metrics by unit.
type PickupSlotMetricReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PickupSlotMetricReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PickupSlotMetricReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"unit", "count", "total", "share"})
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

func BuildPickupSlotMetricReport(title string, items []*PickupSlotMetric, clockValue clock.Clock) *PickupSlotMetricReport {
	groups := collections.GroupBy(items, func(entry *PickupSlotMetric) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PickupSlotMetric) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &PickupSlotMetricReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PickupSlotMetricService moves pickup slot metrics through their life cycle and keeps a journal of what it
// did.
type PickupSlotMetricService struct {
	Store     PickupSlotMetricStore
	Validator *PickupSlotMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PickupSlotMetricEngine
}

func (p *PickupSlotMetricService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PickupSlotMetricService) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot metric %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PickupSlotMetricStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PickupSlotMetricService) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pickup slot metric %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PickupSlotMetricStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PickupSlotMetricService) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pickup slot metric %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PickupSlotMetricService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPickupSlotMetricService(store PickupSlotMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *PickupSlotMetricService {
	return &PickupSlotMetricService{
		Store:     store,
		Validator: DefaultPickupSlotMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPickupSlotMetricEngine(flagsValue),
	}
}

// ClassifyPickupSlotMetric names the band a pickup slot metric score falls in.
func ClassifyPickupSlotMetric(score float64) string {
	if score < 37.8 {
		return "ok"
	}
	if score < 60.5 {
		return "low"
	}
	return "elevated"
}

func PickupSlotMetricBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// PickupSlotMetricBudgetFit counts how many amounts fit in a budget of 11168.0, in order.
func PickupSlotMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 11168.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
