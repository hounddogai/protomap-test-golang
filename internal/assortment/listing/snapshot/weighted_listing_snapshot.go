// Package snapshot holds the weighted listing snapshot records of assortment's listing work, and the rules,
// stores, and calculations around them.
package snapshot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedListingSnapshotStatus where a weighted listing snapshot is in its life cycle.
type WeightedListingSnapshotStatus string

const (
	WeightedListingSnapshotStatusProposed  WeightedListingSnapshotStatus = "proposed"
	WeightedListingSnapshotStatusApproved  WeightedListingSnapshotStatus = "approved"
	WeightedListingSnapshotStatusRejected  WeightedListingSnapshotStatus = "rejected"
	WeightedListingSnapshotStatusWithdrawn WeightedListingSnapshotStatus = "withdrawn"
)

// WeightedListingSnapshot is a weighted listing snapshot. Its code is unique within a tenant.
type WeightedListingSnapshot struct {
	Code      string
	Name      string
	Region    string
	Timezone  string
	BatchSize int
	Unit      string
	OwnerID   string
	VendorID  string
	Status    WeightedListingSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedListingSnapshot) IsTerminal() bool {
	switch w.Status {
	case WeightedListingSnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (w *WeightedListingSnapshot) CanMoveTo(next WeightedListingSnapshotStatus) bool {
	switch w.Status {
	case WeightedListingSnapshotStatusProposed:
		return next == WeightedListingSnapshotStatusRejected
	case WeightedListingSnapshotStatusApproved:
		switch next {
		case WeightedListingSnapshotStatusWithdrawn:
			return true
		}
		return false
	case WeightedListingSnapshotStatusRejected:
		return next == WeightedListingSnapshotStatusWithdrawn
	}
	return false
}

func (w *WeightedListingSnapshot) MoveTo(next WeightedListingSnapshotStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted listing snapshot %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedListingSnapshot) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Name)
}

func (w *WeightedListingSnapshot) MeasuredValue() float64 {
	return float64(w.BatchSize)
}

func (w *WeightedListingSnapshot) Copy() *WeightedListingSnapshot {
	return &WeightedListingSnapshot{
		Code:      w.Code,
		Name:      w.Name,
		Region:    w.Region,
		Timezone:  w.Timezone,
		BatchSize: w.BatchSize,
		Unit:      w.Unit,
		OwnerID:   w.OwnerID,
		VendorID:  w.VendorID,
		Status:    w.Status,
	}
}

func (w *WeightedListingSnapshot) GroupKey() string {
	return text.Normalize(w.Region)
}

// NewWeightedListingSnapshot starts a weighted listing snapshot in status proposed.
func NewWeightedListingSnapshot(code string, name string) *WeightedListingSnapshot {
	return &WeightedListingSnapshot{
		Code:      code,
		Name:      name,
		Region:    "",
		Timezone:  "",
		BatchSize: 0,
		Unit:      "",
		OwnerID:   "",
		VendorID:  "",
		Status:    WeightedListingSnapshotStatusProposed,
	}
}

// WeightedListingSnapshotRule is a rule a weighted listing snapshot must pass. Check returns its problems, or
// none.
type WeightedListingSnapshotRule interface {
	Check(item *WeightedListingSnapshot) []string
}

type WeightedListingSnapshotRequiredNameRule struct {
	Message string
}

var _ WeightedListingSnapshotRule = (*WeightedListingSnapshotRequiredNameRule)(nil)

func (w *WeightedListingSnapshotRequiredNameRule) Check(item *WeightedListingSnapshot) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedListingSnapshotBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ WeightedListingSnapshotRule = (*WeightedListingSnapshotBatchSizeRangeRule)(nil)

func (w *WeightedListingSnapshotBatchSizeRangeRule) Check(item *WeightedListingSnapshot) []string {
	value := item.BatchSize
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, w.Max))
	}
	return problems
}

type WeightedListingSnapshotCodePrefixRule struct {
	Prefix string
}

var _ WeightedListingSnapshotRule = (*WeightedListingSnapshotCodePrefixRule)(nil)

func (w *WeightedListingSnapshotCodePrefixRule) Check(item *WeightedListingSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WeightedListingSnapshotRegionLengthRule struct {
	MaxLength int
}

var _ WeightedListingSnapshotRule = (*WeightedListingSnapshotRegionLengthRule)(nil)

func (w *WeightedListingSnapshotRegionLengthRule) Check(item *WeightedListingSnapshot) []string {
	size := len(item.Region)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WeightedListingSnapshotRequiredTimezoneRule struct {
	Message string
}

var _ WeightedListingSnapshotRule = (*WeightedListingSnapshotRequiredTimezoneRule)(nil)

func (w *WeightedListingSnapshotRequiredTimezoneRule) Check(item *WeightedListingSnapshot) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedListingSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ WeightedListingSnapshotRule = (*WeightedListingSnapshotCodeLengthRule)(nil)

func (w *WeightedListingSnapshotCodeLengthRule) Check(item *WeightedListingSnapshot) []string {
	size := len(item.Code)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

// WeightedListingSnapshotValidator runs every rule of a weighted listing snapshot.
type WeightedListingSnapshotValidator struct {
	Rules []WeightedListingSnapshotRule
}

func (w *WeightedListingSnapshotValidator) Validate(item *WeightedListingSnapshot) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedListingSnapshotValidator) RequireValid(item *WeightedListingSnapshot) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedListingSnapshotValidator) ValidateAll(items []*WeightedListingSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedListingSnapshotValidator() *WeightedListingSnapshotValidator {
	return &WeightedListingSnapshotValidator{
		Rules: []WeightedListingSnapshotRule{
			&WeightedListingSnapshotRequiredNameRule{Message: "weighted listing snapshot needs this field"},
			&WeightedListingSnapshotBatchSizeRangeRule{Min: 80, Max: 3600},
			&WeightedListingSnapshotCodePrefixRule{Prefix: "X"},
			&WeightedListingSnapshotRegionLengthRule{MaxLength: 120},
			&WeightedListingSnapshotRequiredTimezoneRule{Message: "weighted listing snapshot needs a value"},
			&WeightedListingSnapshotCodeLengthRule{MaxLength: 255},
		},
	}
}

// WeightedListingSnapshotStore keeps weighted listing snapshots by code.
type WeightedListingSnapshotStore interface {
	Find(code string) (*WeightedListingSnapshot, bool)
	Save(item *WeightedListingSnapshot)
	Remove(code string) bool
	List() []*WeightedListingSnapshot
}

// MemoryWeightedListingSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryWeightedListingSnapshotStore struct {
	Items map[string]*WeightedListingSnapshot
	Order []string
}

var _ WeightedListingSnapshotStore = (*MemoryWeightedListingSnapshotStore)(nil)

func (m *MemoryWeightedListingSnapshotStore) Find(code string) (*WeightedListingSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedListingSnapshotStore) Save(item *WeightedListingSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedListingSnapshotStore) Remove(code string) bool {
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

func (m *MemoryWeightedListingSnapshotStore) List() []*WeightedListingSnapshot {
	out := []*WeightedListingSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedListingSnapshotStore() WeightedListingSnapshotStore {
	return &MemoryWeightedListingSnapshotStore{Items: map[string]*WeightedListingSnapshot{}, Order: []string{}}
}

// CachedWeightedListingSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedWeightedListingSnapshotStore struct {
	Inner  WeightedListingSnapshotStore
	Cache  *cache.TTLCache[*WeightedListingSnapshot]
	Hits   int
	Misses int
}

var _ WeightedListingSnapshotStore = (*CachedWeightedListingSnapshotStore)(nil)

func (c *CachedWeightedListingSnapshotStore) Find(code string) (*WeightedListingSnapshot, bool) {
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

func (c *CachedWeightedListingSnapshotStore) Save(item *WeightedListingSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedListingSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedListingSnapshotStore) List() []*WeightedListingSnapshot {
	return c.Inner.List()
}

func NewCachedWeightedListingSnapshotStore(inner WeightedListingSnapshotStore, ttl int, clockValue clock.Clock) WeightedListingSnapshotStore {
	return &CachedWeightedListingSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedListingSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedListingSnapshotQuery selects weighted listing snapshots. Empty fields match all.
type WeightedListingSnapshotQuery struct {
	Region       string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (w *WeightedListingSnapshotQuery) Matches(item *WeightedListingSnapshot) bool {
	if w.Region != "" && text.Normalize(item.Region) != text.Normalize(w.Region) {
		return false
	}
	if item.BatchSize < w.MinBatchSize {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedListingSnapshotQuery) Apply(items []*WeightedListingSnapshot) []*WeightedListingSnapshot {
	matched := collections.Filter(items, func(candidate *WeightedListingSnapshot) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedListingSnapshots(store WeightedListingSnapshotStore, query *WeightedListingSnapshotQuery) []*WeightedListingSnapshot {
	return query.Apply(store.List())
}

// WeightedListingSnapshotAdjuster is one step of the weighted listing snapshot calculation.
type WeightedListingSnapshotAdjuster interface {
	Describe() string
	Adjust(item *WeightedListingSnapshot, value float64) float64
}

type PercentWeightedListingSnapshotAdjuster struct {
	Percent float64
}

var _ WeightedListingSnapshotAdjuster = (*PercentWeightedListingSnapshotAdjuster)(nil)

func (p *PercentWeightedListingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedListingSnapshotAdjuster) Adjust(item *WeightedListingSnapshot, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingWeightedListingSnapshotAdjuster struct {
	Step float64
}

var _ WeightedListingSnapshotAdjuster = (*RoundingWeightedListingSnapshotAdjuster)(nil)

func (r *RoundingWeightedListingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedListingSnapshotAdjuster) Adjust(item *WeightedListingSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type WeightedListingSnapshotBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ WeightedListingSnapshotAdjuster = (*WeightedListingSnapshotBatchSizeOffsetAdjuster)(nil)

func (w *WeightedListingSnapshotBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", w.Weight)
}

func (w *WeightedListingSnapshotBatchSizeOffsetAdjuster) Adjust(item *WeightedListingSnapshot, value float64) float64 {
	return value + float64(item.BatchSize)*w.Weight
}

type TieredWeightedListingSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedListingSnapshotAdjuster = (*TieredWeightedListingSnapshotAdjuster)(nil)

func (twlsa *TieredWeightedListingSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twlsa.Bounds))
}

func (twlsa *TieredWeightedListingSnapshotAdjuster) Adjust(item *WeightedListingSnapshot, value float64) float64 {
	for index := range len(twlsa.Bounds) {
		if value <= twlsa.Bounds[index] && index < len(twlsa.Rates) {
			return value * twlsa.Rates[index]
		}
	}
	return value
}

// WeightedListingSnapshotEngine runs the weighted listing snapshot steps in order and keeps a trace of each.
type WeightedListingSnapshotEngine struct {
	Steps   []WeightedListingSnapshotAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedListingSnapshotEngine) Evaluate(item *WeightedListingSnapshot) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedListingSnapshotEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedListingSnapshotEngine) EvaluateAll(items []*WeightedListingSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedListingSnapshotEngine() *WeightedListingSnapshotEngine {
	return &WeightedListingSnapshotEngine{
		Steps: []WeightedListingSnapshotAdjuster{
			&PercentWeightedListingSnapshotAdjuster{Percent: -20.3},
			&RoundingWeightedListingSnapshotAdjuster{Step: 0.25},
			&WeightedListingSnapshotBatchSizeOffsetAdjuster{Weight: 0.63},
			&TieredWeightedListingSnapshotAdjuster{
				Bounds: []float64{419.0, 462.0, 1612.0, 1724.0},
				Rates:  []float64{0.96, 0.97, 1.16, 0.9},
			},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 71754.5,
	}
}

// WeightedListingSnapshotReport totals of weighted listing snapshots by region.
type WeightedListingSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedListingSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedListingSnapshotReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedListingSnapshotReport(title string, items []*WeightedListingSnapshot, clockValue clock.Clock) *WeightedListingSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &WeightedListingSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedListingSnapshotService moves weighted listing snapshots through their life cycle and keeps a
// journal of what it did.
type WeightedListingSnapshotService struct {
	Store     WeightedListingSnapshotStore
	Validator *WeightedListingSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedListingSnapshotEngine
}

func (w *WeightedListingSnapshotService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedListingSnapshotService) Submit(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted listing snapshot %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedListingSnapshotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (w *WeightedListingSnapshotService) Complete(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted listing snapshot %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedListingSnapshotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (w *WeightedListingSnapshotService) Evaluate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted listing snapshot %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedListingSnapshotService) Audit(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedListingSnapshotService(store WeightedListingSnapshotStore, clockValue clock.Clock) *WeightedListingSnapshotService {
	return &WeightedListingSnapshotService{
		Store:     store,
		Validator: DefaultWeightedListingSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedListingSnapshotEngine(),
	}
}

// NormalizeWeightedListingSnapshotCode puts a weighted listing snapshot code in its canonical WLS- form.
func NormalizeWeightedListingSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WLS-") {
		return clean
	}
	return fmt.Sprintf("WLS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeWeightedListingSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeWeightedListingSnapshot() int {
	policy := retry.DefaultPolicy("weighted-listing-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeWeightedListingSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func WeightedListingSnapshotWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.38
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
