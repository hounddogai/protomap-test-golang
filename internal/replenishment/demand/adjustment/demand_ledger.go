package adjustment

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

// DemandLedgerStatus where a demand ledger is in its life cycle.
type DemandLedgerStatus string

const (
	DemandLedgerStatusCreated   DemandLedgerStatus = "created"
	DemandLedgerStatusValidated DemandLedgerStatus = "validated"
	DemandLedgerStatusPublished DemandLedgerStatus = "published"
	DemandLedgerStatusRetired   DemandLedgerStatus = "retired"
)

// DemandLedger is a demand ledger as the demand team keeps it.
type DemandLedger struct {
	Code            string
	Name            string
	Capacity        int
	Revision        int
	DurationMinutes int
	ListPrice       float64
	LeadTimeDays    int
	ReorderPoint    int
	Status          DemandLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandLedger) IsTerminal() bool {
	switch d.Status {
	case DemandLedgerStatusRetired:
		return true
	}
	return false
}

func (d *DemandLedger) CanMoveTo(next DemandLedgerStatus) bool {
	switch d.Status {
	case DemandLedgerStatusCreated:
		switch next {
		case DemandLedgerStatusPublished, DemandLedgerStatusRetired:
			return true
		}
		return false
	case DemandLedgerStatusValidated:
		switch next {
		case DemandLedgerStatusPublished, DemandLedgerStatusRetired:
			return true
		}
		return false
	case DemandLedgerStatusPublished:
		return next == DemandLedgerStatusRetired
	}
	return false
}

func (d *DemandLedger) MoveTo(next DemandLedgerStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand ledger %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.Revision += 1
	return nil
}

func (d *DemandLedger) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Name)
}

func (d *DemandLedger) ProjectedExposure() float64 {
	return math.Round((float64(d.ReorderPoint)+float64(d.LeadTimeDays))*100) / 100
}

func (d *DemandLedger) Copy() *DemandLedger {
	return &DemandLedger{
		Code:            d.Code,
		Name:            d.Name,
		Capacity:        d.Capacity,
		Revision:        d.Revision,
		DurationMinutes: d.DurationMinutes,
		ListPrice:       d.ListPrice,
		LeadTimeDays:    d.LeadTimeDays,
		ReorderPoint:    d.ReorderPoint,
		Status:          d.Status,
	}
}

func (d *DemandLedger) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDemandLedger starts a demand ledger in status created.
func NewDemandLedger(code string, name string) *DemandLedger {
	return &DemandLedger{
		Code:            code,
		Name:            name,
		Capacity:        0,
		Revision:        0,
		DurationMinutes: 0,
		ListPrice:       0.0,
		LeadTimeDays:    0,
		ReorderPoint:    0,
		Status:          DemandLedgerStatusCreated,
	}
}

// DemandLedgerRule is a rule a demand ledger must pass. Check returns its problems, or none.
type DemandLedgerRule interface {
	Check(item *DemandLedger) []string
}

type DemandLedgerNameLengthRule struct {
	MaxLength int
}

var _ DemandLedgerRule = (*DemandLedgerNameLengthRule)(nil)

func (d *DemandLedgerNameLengthRule) Check(item *DemandLedger) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandLedgerRequiredNameRule struct {
	Message string
}

var _ DemandLedgerRule = (*DemandLedgerRequiredNameRule)(nil)

func (d *DemandLedgerRequiredNameRule) Check(item *DemandLedger) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandLedgerRequiredCodeRule struct {
	Message string
}

var _ DemandLedgerRule = (*DemandLedgerRequiredCodeRule)(nil)

func (d *DemandLedgerRequiredCodeRule) Check(item *DemandLedger) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandLedgerDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ DemandLedgerRule = (*DemandLedgerDurationMinutesRangeRule)(nil)

func (d *DemandLedgerDurationMinutesRangeRule) Check(item *DemandLedger) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, d.Max))
	}
	return problems
}

type DemandLedgerCapacityRangeRule struct {
	Min int
	Max int
}

var _ DemandLedgerRule = (*DemandLedgerCapacityRangeRule)(nil)

func (d *DemandLedgerCapacityRangeRule) Check(item *DemandLedger) []string {
	value := item.Capacity
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, d.Max))
	}
	return problems
}

// DemandLedgerValidator runs every rule of a demand ledger.
type DemandLedgerValidator struct {
	Rules []DemandLedgerRule
}

func (d *DemandLedgerValidator) Validate(item *DemandLedger) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DemandLedgerValidator) RequireValid(item *DemandLedger) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandLedgerValidator) ValidateAll(items []*DemandLedger) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandLedgerValidator() *DemandLedgerValidator {
	return &DemandLedgerValidator{
		Rules: []DemandLedgerRule{
			&DemandLedgerNameLengthRule{MaxLength: 32},
			&DemandLedgerRequiredNameRule{Message: "demand ledger needs this field"},
			&DemandLedgerRequiredCodeRule{Message: "demand ledger needs this field"},
			&DemandLedgerDurationMinutesRangeRule{Min: 16, Max: 86400},
			&DemandLedgerCapacityRangeRule{Min: 32, Max: 3600},
		},
	}
}

// DemandLedgerStore keeps demand ledgers by code.
type DemandLedgerStore interface {
	Find(code string) (*DemandLedger, bool)
	Save(item *DemandLedger)
	Remove(code string) bool
	List() []*DemandLedger
}

// MemoryDemandLedgerStore keeps records in memory, in the order they were first saved.
type MemoryDemandLedgerStore struct {
	Items map[string]*DemandLedger
	Order []string
}

var _ DemandLedgerStore = (*MemoryDemandLedgerStore)(nil)

func (m *MemoryDemandLedgerStore) Find(code string) (*DemandLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandLedgerStore) Save(item *DemandLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandLedgerStore) Remove(code string) bool {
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

func (m *MemoryDemandLedgerStore) List() []*DemandLedger {
	out := []*DemandLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandLedgerStore() DemandLedgerStore {
	return &MemoryDemandLedgerStore{Items: map[string]*DemandLedger{}, Order: []string{}}
}

// CachedDemandLedgerStore serves reads from a short-lived cache in front of another store.
type CachedDemandLedgerStore struct {
	Inner  DemandLedgerStore
	Cache  *cache.TTLCache[*DemandLedger]
	Hits   int
	Misses int
}

var _ DemandLedgerStore = (*CachedDemandLedgerStore)(nil)

func (c *CachedDemandLedgerStore) Find(code string) (*DemandLedger, bool) {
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

func (c *CachedDemandLedgerStore) Save(item *DemandLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandLedgerStore) List() []*DemandLedger {
	return c.Inner.List()
}

func NewCachedDemandLedgerStore(inner DemandLedgerStore, ttl int, clockValue clock.Clock) DemandLedgerStore {
	return &CachedDemandLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandLedger](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandLedgerQuery selects demand ledgers. Empty fields match all.
type DemandLedgerQuery struct {
	Name               string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (d *DemandLedgerQuery) Matches(item *DemandLedger) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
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

func (d *DemandLedgerQuery) Apply(items []*DemandLedger) []*DemandLedger {
	matched := collections.Filter(items, func(candidate *DemandLedger) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandLedgers(store DemandLedgerStore, query *DemandLedgerQuery) []*DemandLedger {
	return query.Apply(store.List())
}

// DemandLedgerStep is one step of the demand ledger calculation.
type DemandLedgerStep interface {
	Describe() string
	Adjust(item *DemandLedger, value float64) float64
}

type CapDemandLedgerAdjuster struct {
	Cap float64
}

var _ DemandLedgerStep = (*CapDemandLedgerAdjuster)(nil)

func (c *CapDemandLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandLedgerAdjuster) Adjust(item *DemandLedger, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedDemandLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandLedgerStep = (*FlaggedDemandLedgerAdjuster)(nil)

func (f *FlaggedDemandLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandLedgerAdjuster) Adjust(item *DemandLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumDemandLedgerAdjuster struct {
	Minimum float64
}

var _ DemandLedgerStep = (*MinimumDemandLedgerAdjuster)(nil)

func (m *MinimumDemandLedgerAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandLedgerAdjuster) Adjust(item *DemandLedger, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentDemandLedgerAdjuster struct {
	Percent float64
}

var _ DemandLedgerStep = (*PercentDemandLedgerAdjuster)(nil)

func (p *PercentDemandLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandLedgerAdjuster) Adjust(item *DemandLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// DemandLedgerEngine runs the demand ledger steps in order and keeps a trace of each.
type DemandLedgerEngine struct {
	Steps   []DemandLedgerStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandLedgerEngine) Evaluate(item *DemandLedger) float64 {
	current := item.ProjectedExposure()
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

func (d *DemandLedgerEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandLedgerEngine) EvaluateAll(items []*DemandLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDemandLedgerEngine(flagsValue *flags.Registry) *DemandLedgerEngine {
	return &DemandLedgerEngine{
		Steps: []DemandLedgerStep{
			&CapDemandLedgerAdjuster{Cap: 31077.0},
			&FlaggedDemandLedgerAdjuster{Flags: flagsValue, Flag: "demand-ledger-strict", Percent: 6.9},
			&MinimumDemandLedgerAdjuster{Minimum: 8.6},
			&PercentDemandLedgerAdjuster{Percent: 13.1},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 35614.9,
	}
}

// DemandLedgerReport totals of demand ledgers by name.
type DemandLedgerReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandLedgerReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandLedgerReport) Render() string {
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

func BuildDemandLedgerReport(title string, items []*DemandLedger, clockValue clock.Clock) *DemandLedgerReport {
	groups := collections.GroupBy(items, func(entry *DemandLedger) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *DemandLedger) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &DemandLedgerReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DemandLedgerCoordinator moves demand ledgers through their life cycle and keeps a journal of what it did.
type DemandLedgerCoordinator struct {
	Store     DemandLedgerStore
	Validator *DemandLedgerValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandLedgerEngine
}

func (d *DemandLedgerCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandLedgerCoordinator) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand ledger %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandLedgerStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DemandLedgerCoordinator) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand ledger %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandLedgerStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DemandLedgerCoordinator) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand ledger %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandLedgerCoordinator) Audit(cutoff int) int {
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

func NewDemandLedgerCoordinator(store DemandLedgerStore, clockValue clock.Clock, flagsValue *flags.Registry) *DemandLedgerCoordinator {
	return &DemandLedgerCoordinator{
		Store:     store,
		Validator: DefaultDemandLedgerValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandLedgerEngine(flagsValue),
	}
}

func DemandLedgerBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeDemandLedgerCode puts a demand ledger code in its canonical DL- form.
func NormalizeDemandLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DL-") {
		return clean
	}
	return fmt.Sprintf("DL-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyDemandLedger names the band a demand ledger score falls in.
func ClassifyDemandLedger(score float64) string {
	if score < 13.7 {
		return "elevated"
	}
	if score < 15.2 {
		return "critical"
	}
	if score < 39.8 {
		return "watch"
	}
	if score < 80.3 {
		return "medium"
	}
	return "ok"
}

func MergeDemandLedgerLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
