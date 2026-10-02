package target

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandSnapshotStatus where a demand snapshot is in its life cycle.
type DemandSnapshotStatus string

const (
	DemandSnapshotStatusNew     DemandSnapshotStatus = "new"
	DemandSnapshotStatusQueued  DemandSnapshotStatus = "queued"
	DemandSnapshotStatusRunning DemandSnapshotStatus = "running"
	DemandSnapshotStatusDone    DemandSnapshotStatus = "done"
	DemandSnapshotStatusFailed  DemandSnapshotStatus = "failed"
)

// DemandSnapshot is the record of a demand snapshot and its current status.
type DemandSnapshot struct {
	Code         string
	Label        string
	Notes        string
	ReorderPoint int
	Maximum      float64
	Quantity     int
	ContactEmail string
	Source       string
	Priority     int
	Status       DemandSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandSnapshot) IsTerminal() bool {
	switch d.Status {
	case DemandSnapshotStatusFailed:
		return true
	}
	return false
}

func (d *DemandSnapshot) CanMoveTo(next DemandSnapshotStatus) bool {
	switch d.Status {
	case DemandSnapshotStatusNew:
		switch next {
		case DemandSnapshotStatusQueued:
			return true
		}
		return false
	case DemandSnapshotStatusQueued:
		return next == DemandSnapshotStatusDone || next == DemandSnapshotStatusFailed
	case DemandSnapshotStatusRunning:
		switch next {
		case DemandSnapshotStatusDone, DemandSnapshotStatusFailed:
			return true
		}
		return false
	case DemandSnapshotStatusDone:
		switch next {
		case DemandSnapshotStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (d *DemandSnapshot) MoveTo(next DemandSnapshotStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand snapshot %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "demand snapshot", d.Code)
}

func (d *DemandSnapshot) NetValue() float64 {
	return math.Round((d.Maximum+float64(d.Priority))*100) / 100
}

func (d *DemandSnapshot) Copy() *DemandSnapshot {
	return &DemandSnapshot{
		Code:         d.Code,
		Label:        d.Label,
		Notes:        d.Notes,
		ReorderPoint: d.ReorderPoint,
		Maximum:      d.Maximum,
		Quantity:     d.Quantity,
		ContactEmail: d.ContactEmail,
		Source:       d.Source,
		Priority:     d.Priority,
		Status:       d.Status,
	}
}

func (d *DemandSnapshot) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDemandSnapshot starts a demand snapshot in status new.
func NewDemandSnapshot(code string, label string) *DemandSnapshot {
	return &DemandSnapshot{
		Code:         code,
		Label:        label,
		Notes:        "",
		ReorderPoint: 0,
		Maximum:      0.0,
		Quantity:     0,
		ContactEmail: "",
		Source:       "",
		Priority:     0,
		Status:       DemandSnapshotStatusNew,
	}
}

// DemandSnapshotRule is a rule a demand snapshot must pass. Check returns its problems, or none.
type DemandSnapshotRule interface {
	Check(item *DemandSnapshot) []string
}

type DemandSnapshotQuantityRangeRule struct {
	Min int
	Max int
}

var _ DemandSnapshotRule = (*DemandSnapshotQuantityRangeRule)(nil)

func (d *DemandSnapshotQuantityRangeRule) Check(item *DemandSnapshot) []string {
	value := item.Quantity
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, d.Max))
	}
	return problems
}

type DemandSnapshotRequiredContactEmailRule struct {
	Message string
}

var _ DemandSnapshotRule = (*DemandSnapshotRequiredContactEmailRule)(nil)

func (d *DemandSnapshotRequiredContactEmailRule) Check(item *DemandSnapshot) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandSnapshotRequiredNotesRule struct {
	Message string
}

var _ DemandSnapshotRule = (*DemandSnapshotRequiredNotesRule)(nil)

func (d *DemandSnapshotRequiredNotesRule) Check(item *DemandSnapshot) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DemandSnapshotMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ DemandSnapshotRule = (*DemandSnapshotMaximumRangeRule)(nil)

func (d *DemandSnapshotMaximumRangeRule) Check(item *DemandSnapshot) []string {
	value := item.Maximum
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DemandSnapshotRequiredCodeRule struct {
	Message string
}

var _ DemandSnapshotRule = (*DemandSnapshotRequiredCodeRule)(nil)

func (d *DemandSnapshotRequiredCodeRule) Check(item *DemandSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DemandSnapshotValidator runs every rule of a demand snapshot.
type DemandSnapshotValidator struct {
	Rules []DemandSnapshotRule
}

func (d *DemandSnapshotValidator) Validate(item *DemandSnapshot) []string {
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

func (d *DemandSnapshotValidator) RequireValid(item *DemandSnapshot) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DemandSnapshotValidator) ValidateAll(items []*DemandSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDemandSnapshotValidator() *DemandSnapshotValidator {
	return &DemandSnapshotValidator{
		Rules: []DemandSnapshotRule{
			&DemandSnapshotQuantityRangeRule{Min: 64, Max: 120},
			&DemandSnapshotRequiredContactEmailRule{Message: "demand snapshot needs this field"},
			&DemandSnapshotRequiredNotesRule{Message: "demand snapshot needs an entry"},
			&DemandSnapshotMaximumRangeRule{Min: 2.7, Max: 4492.1},
			&DemandSnapshotRequiredCodeRule{Message: "demand snapshot needs this field"},
		},
	}
}

// DemandSnapshotStore keeps demand snapshots by code.
type DemandSnapshotStore interface {
	Find(code string) (*DemandSnapshot, bool)
	Save(item *DemandSnapshot)
	Remove(code string) bool
	List() []*DemandSnapshot
}

// MemoryDemandSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryDemandSnapshotStore struct {
	Items map[string]*DemandSnapshot
	Order []string
}

var _ DemandSnapshotStore = (*MemoryDemandSnapshotStore)(nil)

func (m *MemoryDemandSnapshotStore) Find(code string) (*DemandSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandSnapshotStore) Save(item *DemandSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandSnapshotStore) Remove(code string) bool {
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

func (m *MemoryDemandSnapshotStore) List() []*DemandSnapshot {
	out := []*DemandSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandSnapshotStore() DemandSnapshotStore {
	return &MemoryDemandSnapshotStore{Items: map[string]*DemandSnapshot{}, Order: []string{}}
}

// CachedDemandSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedDemandSnapshotStore struct {
	Inner  DemandSnapshotStore
	Cache  *cache.TTLCache[*DemandSnapshot]
	Hits   int
	Misses int
}

var _ DemandSnapshotStore = (*CachedDemandSnapshotStore)(nil)

func (c *CachedDemandSnapshotStore) Find(code string) (*DemandSnapshot, bool) {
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

func (c *CachedDemandSnapshotStore) Save(item *DemandSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandSnapshotStore) List() []*DemandSnapshot {
	return c.Inner.List()
}

func NewCachedDemandSnapshotStore(inner DemandSnapshotStore, ttl int, clockValue clock.Clock) DemandSnapshotStore {
	return &CachedDemandSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandSnapshot](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandSnapshotQuery selects demand snapshots. Empty fields match all.
type DemandSnapshotQuery struct {
	Source          string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (d *DemandSnapshotQuery) Matches(item *DemandSnapshot) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
		return false
	}
	if item.ReorderPoint < d.MinReorderPoint {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandSnapshotQuery) Apply(items []*DemandSnapshot) []*DemandSnapshot {
	matched := collections.Filter(items, func(candidate *DemandSnapshot) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandSnapshots(store DemandSnapshotStore, query *DemandSnapshotQuery) []*DemandSnapshot {
	return query.Apply(store.List())
}

// DemandSnapshotAdjuster is one step of the demand snapshot calculation.
type DemandSnapshotAdjuster interface {
	Describe() string
	Adjust(item *DemandSnapshot, value float64) float64
}

type DemandSnapshotPriorityOffsetAdjuster struct {
	Weight float64
}

var _ DemandSnapshotAdjuster = (*DemandSnapshotPriorityOffsetAdjuster)(nil)

func (d *DemandSnapshotPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", d.Weight)
}

func (d *DemandSnapshotPriorityOffsetAdjuster) Adjust(item *DemandSnapshot, value float64) float64 {
	return value + float64(item.Priority)*d.Weight
}

type PercentDemandSnapshotAdjuster struct {
	Percent float64
}

var _ DemandSnapshotAdjuster = (*PercentDemandSnapshotAdjuster)(nil)

func (p *PercentDemandSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDemandSnapshotAdjuster) Adjust(item *DemandSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumDemandSnapshotAdjuster struct {
	Minimum float64
}

var _ DemandSnapshotAdjuster = (*MinimumDemandSnapshotAdjuster)(nil)

func (m *MinimumDemandSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDemandSnapshotAdjuster) Adjust(item *DemandSnapshot, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDemandSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DemandSnapshotAdjuster = (*TieredDemandSnapshotAdjuster)(nil)

func (tdsa *TieredDemandSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdsa.Bounds))
}

func (tdsa *TieredDemandSnapshotAdjuster) Adjust(item *DemandSnapshot, value float64) float64 {
	for index := range len(tdsa.Bounds) {
		if value <= tdsa.Bounds[index] && index < len(tdsa.Rates) {
			return value * tdsa.Rates[index]
		}
	}
	return value
}

type SourceDemandSnapshotAdjuster struct {
	Factors map[string]float64
}

var _ DemandSnapshotAdjuster = (*SourceDemandSnapshotAdjuster)(nil)

func (s *SourceDemandSnapshotAdjuster) Describe() string {
	return "by source"
}

func (s *SourceDemandSnapshotAdjuster) Adjust(item *DemandSnapshot, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedDemandSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DemandSnapshotAdjuster = (*FlaggedDemandSnapshotAdjuster)(nil)

func (f *FlaggedDemandSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDemandSnapshotAdjuster) Adjust(item *DemandSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// DemandSnapshotEngine runs the demand snapshot steps in order and keeps a trace of each.
type DemandSnapshotEngine struct {
	Steps   []DemandSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DemandSnapshotEngine) Price(item *DemandSnapshot) float64 {
	current := item.NetValue()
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

func (d *DemandSnapshotEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DemandSnapshotEngine) EvaluateAll(items []*DemandSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Price(item)
	}
	return results
}

func DefaultDemandSnapshotEngine(flagsValue *flags.Registry) *DemandSnapshotEngine {
	return &DemandSnapshotEngine{
		Steps: []DemandSnapshotAdjuster{
			&DemandSnapshotPriorityOffsetAdjuster{Weight: 0.94},
			&PercentDemandSnapshotAdjuster{Percent: -5.3},
			&MinimumDemandSnapshotAdjuster{Minimum: 11.2},
			&TieredDemandSnapshotAdjuster{
				Bounds: []float64{626.0, 3949.0, 8538.0},
				Rates:  []float64{0.99, 0.81, 1.14},
			},
			&SourceDemandSnapshotAdjuster{
				Factors: map[string]float64{"central": 0.85, "east": 0.94, "south": 1.16},
			},
			&FlaggedDemandSnapshotAdjuster{Flags: flagsValue, Flag: "demand-snapshot-global", Percent: -7.5},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 34548.1,
	}
}

// DemandSnapshotManager moves demand snapshots through their life cycle and keeps a journal of what it did.
type DemandSnapshotManager struct {
	Store     DemandSnapshotStore
	Validator *DemandSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DemandSnapshotEngine
}

func (d *DemandSnapshotManager) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DemandSnapshotManager) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand snapshot %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DemandSnapshotStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (d *DemandSnapshotManager) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("demand snapshot %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DemandSnapshotStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (d *DemandSnapshotManager) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("demand snapshot %v not found", code)
	}
	result := d.Engine.Price(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DemandSnapshotManager) Audit(cutoff int) int {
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

func NewDemandSnapshotManager(store DemandSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *DemandSnapshotManager {
	return &DemandSnapshotManager{
		Store:     store,
		Validator: DefaultDemandSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDemandSnapshotEngine(flagsValue),
	}
}

// ProbeDemandSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeDemandSnapshot() int {
	policy := retry.DefaultPolicy("demand-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeDemandSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// DemandSnapshotBudgetFit counts how many amounts fit in a budget of 49507.0, in order.
func DemandSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 49507.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
