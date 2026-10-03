// Package mapping holds the demand mapping records of replenishment's demand work, and the rules, stores, and
// calculations around them.
package mapping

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

// DemandMappingStatus where a demand mapping is in its life cycle.
type DemandMappingStatus string

const (
	DemandMappingStatusPlanned    DemandMappingStatus = "planned"
	DemandMappingStatusScheduled  DemandMappingStatus = "scheduled"
	DemandMappingStatusInProgress DemandMappingStatus = "in_progress"
	DemandMappingStatusCompleted  DemandMappingStatus = "completed"
	DemandMappingStatusCancelled  DemandMappingStatus = "cancelled"
)

// DemandMapping is the record of a demand mapping and its current status.
type DemandMapping struct {
	Code       string
	Label      string
	Category   string
	GraceDays  int
	Name       string
	Unit       string
	Revision   int
	BasketSize int
	Status     DemandMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandMapping) IsTerminal() bool {
	switch d.Status {
	case DemandMappingStatusCancelled:
		return true
	}
	return false
}

func (d *DemandMapping) CanMoveTo(next DemandMappingStatus) bool {
	switch d.Status {
	case DemandMappingStatusPlanned:
		return next == DemandMappingStatusInProgress
	case DemandMappingStatusScheduled:
		switch next {
		case DemandMappingStatusInProgress, DemandMappingStatusCompleted:
			return true
		}
		return false
	case DemandMappingStatusInProgress:
		return next == DemandMappingStatusCompleted
	case DemandMappingStatusCompleted:
		switch next {
		case DemandMappingStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DemandMapping) MoveTo(next DemandMappingStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand mapping %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DemandMapping) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DemandMapping) ProjectedVolume() float64 {
	return math.Round((float64(d.BasketSize)-float64(d.GraceDays))*100) / 100
}

func (d *DemandMapping) Copy() *DemandMapping {
	return &DemandMapping{
		Code:       d.Code,
		Label:      d.Label,
		Category:   d.Category,
		GraceDays:  d.GraceDays,
		Name:       d.Name,
		Unit:       d.Unit,
		Revision:   d.Revision,
		BasketSize: d.BasketSize,
		Status:     d.Status,
	}
}

func (d *DemandMapping) GroupKey() string {
	return text.Normalize(d.Category)
}

// NewDemandMapping starts a demand mapping in status planned.
func NewDemandMapping(code string, label string) *DemandMapping {
	return &DemandMapping{
		Code:       code,
		Label:      label,
		Category:   "",
		GraceDays:  0,
		Name:       "",
		Unit:       "",
		Revision:   0,
		BasketSize: 0,
		Status:     DemandMappingStatusPlanned,
	}
}

// DemandMappingRule is a rule a demand mapping must pass. Check returns its problems, or none.
type DemandMappingRule interface {
	Check(item *DemandMapping) []string
}

type DemandMappingGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ DemandMappingRule = (*DemandMappingGraceDaysRangeRule)(nil)

func (d *DemandMappingGraceDaysRangeRule) Check(item *DemandMapping) []string {
	value := item.GraceDays
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("grace days %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("grace days %v is above %v", value, d.Max))
	}
	return problems
}

type DemandMappingRequiredLabelRule struct {
	Message string
}

var _ DemandMappingRule = (*DemandMappingRequiredLabelRule)(nil)

func (d *DemandMappingRequiredLabelRule) Check(item *DemandMapping) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandMappingCodePrefixRule struct {
	Prefix string
}

var _ DemandMappingRule = (*DemandMappingCodePrefixRule)(nil)

func (d *DemandMappingCodePrefixRule) Check(item *DemandMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

// DemandMappingValidator runs every rule of a demand mapping.
type DemandMappingValidator struct {
	Rules []DemandMappingRule
}

func (d *DemandMappingValidator) Validate(item *DemandMapping) []string {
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

func (d *DemandMappingValidator) RequireValid(item *DemandMapping) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandMappingValidator) ValidateAll(items []*DemandMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandMappingValidator() *DemandMappingValidator {
	return &DemandMappingValidator{
		Rules: []DemandMappingRule{
			&DemandMappingGraceDaysRangeRule{Min: 255, Max: 3600},
			&DemandMappingRequiredLabelRule{Message: "demand mapping needs this field"},
			&DemandMappingCodePrefixRule{Prefix: "Q"},
		},
	}
}

// DemandMappingStore keeps demand mappings by code.
type DemandMappingStore interface {
	Find(code string) (*DemandMapping, bool)
	Save(item *DemandMapping)
	Remove(code string) bool
	List() []*DemandMapping
}

// MemoryDemandMappingStore keeps records in memory, in the order they were first saved.
type MemoryDemandMappingStore struct {
	Items map[string]*DemandMapping
	Order []string
}

var _ DemandMappingStore = (*MemoryDemandMappingStore)(nil)

func (m *MemoryDemandMappingStore) Find(code string) (*DemandMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandMappingStore) Save(item *DemandMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandMappingStore) Remove(code string) bool {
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

func (m *MemoryDemandMappingStore) List() []*DemandMapping {
	out := []*DemandMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandMappingStore() DemandMappingStore {
	return &MemoryDemandMappingStore{Items: map[string]*DemandMapping{}, Order: []string{}}
}

// CachedDemandMappingStore serves reads from a short-lived cache in front of another store.
type CachedDemandMappingStore struct {
	Inner  DemandMappingStore
	Cache  *cache.TTLCache[*DemandMapping]
	Hits   int
	Misses int
}

var _ DemandMappingStore = (*CachedDemandMappingStore)(nil)

func (c *CachedDemandMappingStore) Find(code string) (*DemandMapping, bool) {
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

func (c *CachedDemandMappingStore) Save(item *DemandMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandMappingStore) List() []*DemandMapping {
	return c.Inner.List()
}

func NewCachedDemandMappingStore(inner DemandMappingStore, ttl int, clockValue clock.Clock) DemandMappingStore {
	return &CachedDemandMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandMapping](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandMappingQuery selects demand mappings. Empty fields match all.
type DemandMappingQuery struct {
	Category    string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (d *DemandMappingQuery) Matches(item *DemandMapping) bool {
	if d.Category != "" && text.Normalize(item.Category) != text.Normalize(d.Category) {
		return false
	}
	if item.Revision < d.MinRevision {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandMappingQuery) Apply(items []*DemandMapping) []*DemandMapping {
	matched := collections.Filter(items, func(candidate *DemandMapping) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandMappings(store DemandMappingStore, query *DemandMappingQuery) []*DemandMapping {
	return query.Apply(store.List())
}

// DemandMappingStep is one step of the demand mapping calculation.
type DemandMappingStep interface {
	Describe() string
	Adjust(item *DemandMapping, value float64) float64
}

type TieredDemandMappingAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandMappingStep = (*TieredDemandMappingAdjuster)(nil)

func (tdma *TieredDemandMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdma.Bounds))
}

func (tdma *TieredDemandMappingAdjuster) Adjust(item *DemandMapping, value float64) float64 {
	for index := range len(tdma.Bounds) {
		if value <= tdma.Bounds[index] && index < len(tdma.Rates) {
			return value * tdma.Rates[index]
		}
	}
	return value
}

type RoundingDemandMappingAdjuster struct {
	Step float64
}

var _ DemandMappingStep = (*RoundingDemandMappingAdjuster)(nil)

func (r *RoundingDemandMappingAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDemandMappingAdjuster) Adjust(item *DemandMapping, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDemandMappingAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandMappingStep = (*FlaggedDemandMappingAdjuster)(nil)

func (f *FlaggedDemandMappingAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandMappingAdjuster) Adjust(item *DemandMapping, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapDemandMappingAdjuster struct {
	Cap float64
}

var _ DemandMappingStep = (*CapDemandMappingAdjuster)(nil)

func (c *CapDemandMappingAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandMappingAdjuster) Adjust(item *DemandMapping, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDemandMappingAdjuster struct {
	Minimum float64
}

var _ DemandMappingStep = (*MinimumDemandMappingAdjuster)(nil)

func (m *MinimumDemandMappingAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandMappingAdjuster) Adjust(item *DemandMapping, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DemandMappingEngine runs the demand mapping steps in order and keeps a trace of each.
type DemandMappingEngine struct {
	Steps   []DemandMappingStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandMappingEngine) Price(item *DemandMapping) float64 {
	current := item.ProjectedVolume()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DemandMappingEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandMappingEngine) EvaluateAll(items []*DemandMapping) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandMappingEngine(flagsValue *flags.Registry) *DemandMappingEngine {
	return &DemandMappingEngine{
		Steps: []DemandMappingStep{
			&TieredDemandMappingAdjuster{
				Bounds: []float64{3085.0, 5570.0, 5951.0},
				Rates:  []float64{1.11, 1.19, 1.05},
			},
			&RoundingDemandMappingAdjuster{Step: 0.25},
			&FlaggedDemandMappingAdjuster{Flags: flagsValue, Flag: "demand-mapping-tiered", Percent: -6.3},
			&CapDemandMappingAdjuster{Cap: 1554.0},
			&MinimumDemandMappingAdjuster{Minimum: 26.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 81015.0,
	}
}

// DemandMappingView how screens and exports show a demand mapping.
type DemandMappingView struct {
	CodeText    string
	LabelText   string
	Category    string
	GraceDays   string
	NameText    string
	Unit        string
	Revision    string
	BasketSize  string
	StatusLabel string
}

func ToDemandMappingView(item *DemandMapping) *DemandMappingView {
	return &DemandMappingView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		Category:    item.Category,
		GraceDays:   strconv.Itoa(item.GraceDays),
		NameText:    text.Truncate(item.Name, 80),
		Unit:        item.Unit,
		Revision:    strconv.Itoa(item.Revision),
		BasketSize:  strconv.Itoa(item.BasketSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDemandMappingViews(items []*DemandMapping) []*DemandMappingView {
	views := []*DemandMappingView{}
	for _, item := range items {
		views = append(views, ToDemandMappingView(item))
	}
	return views
}

func SumDemandMappingView(view *DemandMappingView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return float64(parsedGraceDays) + float64(parsedRevision) + float64(parsedBasketSize), nil
}

// DemandMappingReport totals of demand mappings by category.
type DemandMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandMappingReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"category", "count", "total", "share"})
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

func BuildDemandMappingReport(title string, items []*DemandMapping, clockValue clock.Clock) *DemandMappingReport {
	groups := collections.GroupBy(items, func(entry *DemandMapping) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DemandMapping) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &DemandMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DemandMappingWorkflow moves demand mappings through their life cycle and keeps a journal of what it did.
type DemandMappingWorkflow struct {
	Store     DemandMappingStore
	Validator *DemandMappingValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandMappingEngine
}

func (d *DemandMappingWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandMappingWorkflow) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand mapping %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandMappingStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DemandMappingWorkflow) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand mapping %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandMappingStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DemandMappingWorkflow) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand mapping %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandMappingWorkflow) Audit(cutoff int) int {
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

func NewDemandMappingWorkflow(store DemandMappingStore, clockValue clock.Clock, flagsValue *flags.Registry) *DemandMappingWorkflow {
	return &DemandMappingWorkflow{
		Store:     store,
		Validator: DefaultDemandMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandMappingEngine(flagsValue),
	}
}

func DemandMappingSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ClassifyDemandMapping names the band a demand mapping score falls in.
func ClassifyDemandMapping(score float64) string {
	if score < 14.7 {
		return "low"
	}
	if score < 77.7 {
		return "high"
	}
	return "minimal"
}
