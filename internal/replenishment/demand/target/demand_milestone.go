package target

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

// DemandMilestoneStatus where a demand milestone is in its life cycle.
type DemandMilestoneStatus string

const (
	DemandMilestoneStatusIdle     DemandMilestoneStatus = "idle"
	DemandMilestoneStatusWarming  DemandMilestoneStatus = "warming"
	DemandMilestoneStatusReady    DemandMilestoneStatus = "ready"
	DemandMilestoneStatusDraining DemandMilestoneStatus = "draining"
	DemandMilestoneStatusStopped  DemandMilestoneStatus = "stopped"
)

// DemandMilestone is a demand milestone. Its code is unique within a tenant.
type DemandMilestone struct {
	Code         string
	Label        string
	GraceDays    int
	Title        string
	ListPrice    float64
	CreatedAt    int
	OwnerID      string
	StoreID      string
	LeadTimeDays int
	Status       DemandMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandMilestone) IsTerminal() bool {
	switch d.Status {
	case DemandMilestoneStatusStopped:
		return true
	}
	return false
}

func (d *DemandMilestone) CanMoveTo(next DemandMilestoneStatus) bool {
	switch d.Status {
	case DemandMilestoneStatusIdle:
		switch next {
		case DemandMilestoneStatusWarming, DemandMilestoneStatusDraining:
			return true
		}
		return false
	case DemandMilestoneStatusWarming:
		return next == DemandMilestoneStatusDraining || next == DemandMilestoneStatusStopped
	case DemandMilestoneStatusReady:
		return next == DemandMilestoneStatusDraining || next == DemandMilestoneStatusStopped
	case DemandMilestoneStatusDraining:
		return next == DemandMilestoneStatusStopped
	}
	return false
}

func (d *DemandMilestone) MoveTo(next DemandMilestoneStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand milestone %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DemandMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Label)
}

func (d *DemandMilestone) EffectiveTotal() float64 {
	return math.Round((d.ListPrice+float64(d.GraceDays))*100) / 100
}

func (d *DemandMilestone) Copy() *DemandMilestone {
	return &DemandMilestone{
		Code:         d.Code,
		Label:        d.Label,
		GraceDays:    d.GraceDays,
		Title:        d.Title,
		ListPrice:    d.ListPrice,
		CreatedAt:    d.CreatedAt,
		OwnerID:      d.OwnerID,
		StoreID:      d.StoreID,
		LeadTimeDays: d.LeadTimeDays,
		Status:       d.Status,
	}
}

func (d *DemandMilestone) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDemandMilestone starts a demand milestone in status idle.
func NewDemandMilestone(code string, label string) *DemandMilestone {
	return &DemandMilestone{
		Code:         code,
		Label:        label,
		GraceDays:    0,
		Title:        "",
		ListPrice:    0.0,
		CreatedAt:    0,
		OwnerID:      "",
		StoreID:      "",
		LeadTimeDays: 0,
		Status:       DemandMilestoneStatusIdle,
	}
}

// DemandMilestoneRule is a rule a demand milestone must pass. Check returns its problems, or none.
type DemandMilestoneRule interface {
	Check(item *DemandMilestone) []string
}

type DemandMilestoneRequiredCodeRule struct {
	Message string
}

var _ DemandMilestoneRule = (*DemandMilestoneRequiredCodeRule)(nil)

func (d *DemandMilestoneRequiredCodeRule) Check(item *DemandMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandMilestoneRequiredTitleRule struct {
	Message string
}

var _ DemandMilestoneRule = (*DemandMilestoneRequiredTitleRule)(nil)

func (d *DemandMilestoneRequiredTitleRule) Check(item *DemandMilestone) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandMilestoneRequiredOwnerIDRule struct {
	Message string
}

var _ DemandMilestoneRule = (*DemandMilestoneRequiredOwnerIDRule)(nil)

func (d *DemandMilestoneRequiredOwnerIDRule) Check(item *DemandMilestone) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandMilestoneCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ DemandMilestoneRule = (*DemandMilestoneCreatedAtRangeRule)(nil)

func (d *DemandMilestoneCreatedAtRangeRule) Check(item *DemandMilestone) []string {
	value := item.CreatedAt
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ DemandMilestoneRule = (*DemandMilestoneLabelLengthRule)(nil)

func (d *DemandMilestoneLabelLengthRule) Check(item *DemandMilestone) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DemandMilestoneGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ DemandMilestoneRule = (*DemandMilestoneGraceDaysRangeRule)(nil)

func (d *DemandMilestoneGraceDaysRangeRule) Check(item *DemandMilestone) []string {
	value := item.GraceDays
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DemandMilestoneValidator runs every rule of a demand milestone.
type DemandMilestoneValidator struct {
	Rules []DemandMilestoneRule
}

func (d *DemandMilestoneValidator) Validate(item *DemandMilestone) []string {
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

func (d *DemandMilestoneValidator) RequireValid(item *DemandMilestone) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandMilestoneValidator) ValidateAll(items []*DemandMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandMilestoneValidator() *DemandMilestoneValidator {
	return &DemandMilestoneValidator{
		Rules: []DemandMilestoneRule{
			&DemandMilestoneRequiredCodeRule{Message: "demand milestone needs this field"},
			&DemandMilestoneRequiredTitleRule{Message: "demand milestone needs this field"},
			&DemandMilestoneRequiredOwnerIDRule{Message: "demand milestone needs an entry"},
			&DemandMilestoneCreatedAtRangeRule{Min: 1000, Max: 86400},
			&DemandMilestoneLabelLengthRule{MaxLength: 16},
			&DemandMilestoneGraceDaysRangeRule{Min: 120, Max: 3600},
		},
	}
}

// DemandMilestoneStore keeps demand milestones by code.
type DemandMilestoneStore interface {
	Find(code string) (*DemandMilestone, bool)
	Save(item *DemandMilestone)
	Remove(code string) bool
	List() []*DemandMilestone
}

// MemoryDemandMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryDemandMilestoneStore struct {
	Items map[string]*DemandMilestone
	Order []string
}

var _ DemandMilestoneStore = (*MemoryDemandMilestoneStore)(nil)

func (m *MemoryDemandMilestoneStore) Find(code string) (*DemandMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandMilestoneStore) Save(item *DemandMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandMilestoneStore) Remove(code string) bool {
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

func (m *MemoryDemandMilestoneStore) List() []*DemandMilestone {
	out := []*DemandMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandMilestoneStore() DemandMilestoneStore {
	return &MemoryDemandMilestoneStore{Items: map[string]*DemandMilestone{}, Order: []string{}}
}

// CachedDemandMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedDemandMilestoneStore struct {
	Inner  DemandMilestoneStore
	Cache  *cache.TTLCache[*DemandMilestone]
	Hits   int
	Misses int
}

var _ DemandMilestoneStore = (*CachedDemandMilestoneStore)(nil)

func (c *CachedDemandMilestoneStore) Find(code string) (*DemandMilestone, bool) {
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

func (c *CachedDemandMilestoneStore) Save(item *DemandMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandMilestoneStore) List() []*DemandMilestone {
	return c.Inner.List()
}

func NewCachedDemandMilestoneStore(inner DemandMilestoneStore, ttl int, clockValue clock.Clock) DemandMilestoneStore {
	return &CachedDemandMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandMilestoneQuery selects demand milestones. Empty fields match all.
type DemandMilestoneQuery struct {
	Label           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DemandMilestoneQuery) Matches(item *DemandMilestone) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandMilestoneQuery) Apply(items []*DemandMilestone) []*DemandMilestone {
	matched := collections.Filter(items, func(candidate *DemandMilestone) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandMilestones(store DemandMilestoneStore, query *DemandMilestoneQuery) []*DemandMilestone {
	return query.Apply(store.List())
}

// DemandMilestoneModifier is one step of the demand milestone calculation.
type DemandMilestoneModifier interface {
	Describe() string
	Adjust(item *DemandMilestone, value float64) float64
}

type DemandMilestoneCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ DemandMilestoneModifier = (*DemandMilestoneCreatedAtOffsetAdjuster)(nil)

func (d *DemandMilestoneCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", d.Weight)
}

func (d *DemandMilestoneCreatedAtOffsetAdjuster) Adjust(item *DemandMilestone, value float64) float64 {
	return value + float64(item.CreatedAt)*d.Weight
}

type PercentDemandMilestoneAdjuster struct {
	Percent float64
}

var _ DemandMilestoneModifier = (*PercentDemandMilestoneAdjuster)(nil)

func (p *PercentDemandMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandMilestoneAdjuster) Adjust(item *DemandMilestone, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDemandMilestoneAdjuster struct {
	Cap float64
}

var _ DemandMilestoneModifier = (*CapDemandMilestoneAdjuster)(nil)

func (c *CapDemandMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDemandMilestoneAdjuster) Adjust(item *DemandMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumDemandMilestoneAdjuster struct {
	Minimum float64
}

var _ DemandMilestoneModifier = (*MinimumDemandMilestoneAdjuster)(nil)

func (m *MinimumDemandMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandMilestoneAdjuster) Adjust(item *DemandMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// DemandMilestoneEngine runs the demand milestone steps in order and keeps a trace of each.
type DemandMilestoneEngine struct {
	Steps   []DemandMilestoneModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandMilestoneEngine) Price(item *DemandMilestone) float64 {
	current := item.EffectiveTotal()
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

func (d *DemandMilestoneEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandMilestoneEngine) EvaluateAll(items []*DemandMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandMilestoneEngine() *DemandMilestoneEngine {
	return &DemandMilestoneEngine{
		Steps: []DemandMilestoneModifier{
			&DemandMilestoneCreatedAtOffsetAdjuster{Weight: 0.22},
			&PercentDemandMilestoneAdjuster{Percent: 15.4},
			&CapDemandMilestoneAdjuster{Cap: 49134.0},
			&MinimumDemandMilestoneAdjuster{Minimum: 16.2},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 28670.5,
	}
}

// DemandMilestoneReport totals of demand milestones by label.
type DemandMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DemandMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DemandMilestoneReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"label", "count", "total", "share"})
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

func BuildDemandMilestoneReport(title string, items []*DemandMilestone, clockValue clock.Clock) *DemandMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &DemandMilestoneReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DemandMilestoneWorkflow moves demand milestones through their life cycle and keeps a journal of what it
// did.
type DemandMilestoneWorkflow struct {
	Store     DemandMilestoneStore
	Validator *DemandMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandMilestoneEngine
}

func (d *DemandMilestoneWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandMilestoneWorkflow) Submit(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand milestone %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandMilestoneStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (d *DemandMilestoneWorkflow) Settle(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand milestone %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandMilestoneStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (d *DemandMilestoneWorkflow) Score(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand milestone %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandMilestoneWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewDemandMilestoneWorkflow(store DemandMilestoneStore, clockValue clock.Clock) *DemandMilestoneWorkflow {
	return &DemandMilestoneWorkflow{
		Store:     store,
		Validator: DefaultDemandMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandMilestoneEngine(),
	}
}

// ClassifyDemandMilestone names the band a demand milestone score falls in.
func ClassifyDemandMilestone(score float64) string {
	if score < 4.6 {
		return "minimal"
	}
	if score < 13.8 {
		return "ok"
	}
	if score < 61.1 {
		return "high"
	}
	if score < 84.3 {
		return "critical"
	}
	return "watch"
}

// DemandMilestoneBudgetFit counts how many amounts fit in a budget of 55362.0, in order.
func DemandMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55362.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
