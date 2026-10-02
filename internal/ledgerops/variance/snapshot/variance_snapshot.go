// Package snapshot holds the variance snapshot records of ledgerops's variance work, and the rules, stores,
// and calculations around them.
package snapshot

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

// VarianceSnapshotStatus where a variance snapshot is in its life cycle.
type VarianceSnapshotStatus string

const (
	VarianceSnapshotStatusProposed  VarianceSnapshotStatus = "proposed"
	VarianceSnapshotStatusApproved  VarianceSnapshotStatus = "approved"
	VarianceSnapshotStatusRejected  VarianceSnapshotStatus = "rejected"
	VarianceSnapshotStatusWithdrawn VarianceSnapshotStatus = "withdrawn"
)

// VarianceSnapshot is one variance snapshot, with what the planners need to act on it.
type VarianceSnapshot struct {
	Code      string
	Label     string
	StartsAt  int
	Attempts  int
	Unit      string
	ListPrice float64
	Threshold float64
	Discount  float64
	Revision  int
	Status    VarianceSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceSnapshot) IsTerminal() bool {
	switch v.Status {
	case VarianceSnapshotStatusWithdrawn:
		return true
	}
	return false
}

func (v *VarianceSnapshot) CanMoveTo(next VarianceSnapshotStatus) bool {
	switch v.Status {
	case VarianceSnapshotStatusProposed:
		return next == VarianceSnapshotStatusApproved || next == VarianceSnapshotStatusRejected
	case VarianceSnapshotStatusApproved:
		return next == VarianceSnapshotStatusRejected || next == VarianceSnapshotStatusWithdrawn
	case VarianceSnapshotStatusRejected:
		return next == VarianceSnapshotStatusWithdrawn
	}
	return false
}

func (v *VarianceSnapshot) MoveTo(next VarianceSnapshotStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance snapshot %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.StartsAt = int(time.Now().Unix())
	v.Revision += 1
	return nil
}

func (v *VarianceSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "variance snapshot", v.Code)
}

func (v *VarianceSnapshot) ProjectedLoad() float64 {
	return math.Round((float64(v.Attempts)+float64(v.StartsAt))*100) / 100
}

func (v *VarianceSnapshot) Copy() *VarianceSnapshot {
	return &VarianceSnapshot{
		Code:      v.Code,
		Label:     v.Label,
		StartsAt:  v.StartsAt,
		Attempts:  v.Attempts,
		Unit:      v.Unit,
		ListPrice: v.ListPrice,
		Threshold: v.Threshold,
		Discount:  v.Discount,
		Revision:  v.Revision,
		Status:    v.Status,
	}
}

func (v *VarianceSnapshot) GroupKey() string {
	return text.Normalize(v.Unit)
}

// NewVarianceSnapshot starts a variance snapshot in status proposed.
func NewVarianceSnapshot(code string, label string) *VarianceSnapshot {
	return &VarianceSnapshot{
		Code:      code,
		Label:     label,
		StartsAt:  0,
		Attempts:  0,
		Unit:      "",
		ListPrice: 0.0,
		Threshold: 0.0,
		Discount:  0.0,
		Revision:  0,
		Status:    VarianceSnapshotStatusProposed,
	}
}

// VarianceSnapshotRule is a rule a variance snapshot must pass. Check returns its problems, or none.
type VarianceSnapshotRule interface {
	Check(item *VarianceSnapshot) []string
}

type VarianceSnapshotAllowedLabelRule struct {
	Allowed []string
}

var _ VarianceSnapshotRule = (*VarianceSnapshotAllowedLabelRule)(nil)

func (v *VarianceSnapshotAllowedLabelRule) Check(item *VarianceSnapshot) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is below minimum", item.Label)}
	}
	return []string{}
}

type VarianceSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ VarianceSnapshotRule = (*VarianceSnapshotCodeLengthRule)(nil)

func (v *VarianceSnapshotCodeLengthRule) Check(item *VarianceSnapshot) []string {
	size := len(item.Code)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceSnapshotCodePrefixRule struct {
	Prefix string
}

var _ VarianceSnapshotRule = (*VarianceSnapshotCodePrefixRule)(nil)

func (v *VarianceSnapshotCodePrefixRule) Check(item *VarianceSnapshot) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceSnapshotRequiredUnitRule struct {
	Message string
}

var _ VarianceSnapshotRule = (*VarianceSnapshotRequiredUnitRule)(nil)

func (v *VarianceSnapshotRequiredUnitRule) Check(item *VarianceSnapshot) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceSnapshotThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceSnapshotRule = (*VarianceSnapshotThresholdRangeRule)(nil)

func (v *VarianceSnapshotThresholdRangeRule) Check(item *VarianceSnapshot) []string {
	value := item.Threshold
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

// VarianceSnapshotValidator runs every rule of a variance snapshot.
type VarianceSnapshotValidator struct {
	Rules []VarianceSnapshotRule
}

func (v *VarianceSnapshotValidator) Validate(item *VarianceSnapshot) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceSnapshotValidator) RequireValid(item *VarianceSnapshot) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceSnapshotValidator) ValidateAll(items []*VarianceSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceSnapshotValidator() *VarianceSnapshotValidator {
	return &VarianceSnapshotValidator{
		Rules: []VarianceSnapshotRule{
			&VarianceSnapshotAllowedLabelRule{Allowed: []string{}},
			&VarianceSnapshotCodeLengthRule{MaxLength: 255},
			&VarianceSnapshotCodePrefixRule{Prefix: "X"},
			&VarianceSnapshotRequiredUnitRule{Message: "variance snapshot needs a value"},
			&VarianceSnapshotThresholdRangeRule{Min: 6.2, Max: 3526.1},
		},
	}
}

// VarianceSnapshotStore keeps variance snapshots by code.
type VarianceSnapshotStore interface {
	Find(code string) (*VarianceSnapshot, bool)
	Save(item *VarianceSnapshot)
	Remove(code string) bool
	List() []*VarianceSnapshot
}

// MemoryVarianceSnapshotStore keeps records in memory, in the order they were first saved.
type MemoryVarianceSnapshotStore struct {
	Items map[string]*VarianceSnapshot
	Order []string
}

var _ VarianceSnapshotStore = (*MemoryVarianceSnapshotStore)(nil)

func (m *MemoryVarianceSnapshotStore) Find(code string) (*VarianceSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceSnapshotStore) Save(item *VarianceSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceSnapshotStore) Remove(code string) bool {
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

func (m *MemoryVarianceSnapshotStore) List() []*VarianceSnapshot {
	out := []*VarianceSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceSnapshotStore() VarianceSnapshotStore {
	return &MemoryVarianceSnapshotStore{Items: map[string]*VarianceSnapshot{}, Order: []string{}}
}

// CachedVarianceSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedVarianceSnapshotStore struct {
	Inner  VarianceSnapshotStore
	Cache  *cache.TTLCache[*VarianceSnapshot]
	Hits   int
	Misses int
}

var _ VarianceSnapshotStore = (*CachedVarianceSnapshotStore)(nil)

func (c *CachedVarianceSnapshotStore) Find(code string) (*VarianceSnapshot, bool) {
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

func (c *CachedVarianceSnapshotStore) Save(item *VarianceSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceSnapshotStore) List() []*VarianceSnapshot {
	return c.Inner.List()
}

func NewCachedVarianceSnapshotStore(inner VarianceSnapshotStore, ttl int, clockValue clock.Clock) VarianceSnapshotStore {
	return &CachedVarianceSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceSnapshot](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceSnapshotQuery selects variance snapshots. Empty fields match all.
type VarianceSnapshotQuery struct {
	Unit        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (v *VarianceSnapshotQuery) Matches(item *VarianceSnapshot) bool {
	if v.Unit != "" && text.Normalize(item.Unit) != text.Normalize(v.Unit) {
		return false
	}
	if item.StartsAt < v.MinStartsAt {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceSnapshotQuery) Apply(items []*VarianceSnapshot) []*VarianceSnapshot {
	matched := collections.Filter(items, func(candidate *VarianceSnapshot) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceSnapshots(store VarianceSnapshotStore, query *VarianceSnapshotQuery) []*VarianceSnapshot {
	return query.Apply(store.List())
}

// VarianceSnapshotStep is one step of the variance snapshot calculation.
type VarianceSnapshotStep interface {
	Describe() string
	Adjust(item *VarianceSnapshot, value float64) float64
}

type VarianceSnapshotStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ VarianceSnapshotStep = (*VarianceSnapshotStartsAtOffsetAdjuster)(nil)

func (v *VarianceSnapshotStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", v.Weight)
}

func (v *VarianceSnapshotStartsAtOffsetAdjuster) Adjust(item *VarianceSnapshot, value float64) float64 {
	return value + float64(item.StartsAt)*v.Weight
}

type FlaggedVarianceSnapshotAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceSnapshotStep = (*FlaggedVarianceSnapshotAdjuster)(nil)

func (f *FlaggedVarianceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceSnapshotAdjuster) Adjust(item *VarianceSnapshot, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapVarianceSnapshotAdjuster struct {
	Cap float64
}

var _ VarianceSnapshotStep = (*CapVarianceSnapshotAdjuster)(nil)

func (c *CapVarianceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceSnapshotAdjuster) Adjust(item *VarianceSnapshot, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingVarianceSnapshotAdjuster struct {
	Step float64
}

var _ VarianceSnapshotStep = (*RoundingVarianceSnapshotAdjuster)(nil)

func (r *RoundingVarianceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVarianceSnapshotAdjuster) Adjust(item *VarianceSnapshot, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredVarianceSnapshotAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ VarianceSnapshotStep = (*TieredVarianceSnapshotAdjuster)(nil)

func (tvsa *TieredVarianceSnapshotAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tvsa.Bounds))
}

func (tvsa *TieredVarianceSnapshotAdjuster) Adjust(item *VarianceSnapshot, value float64) float64 {
	for index := range len(tvsa.Bounds) {
		if value <= tvsa.Bounds[index] && index < len(tvsa.Rates) {
			return value * tvsa.Rates[index]
		}
	}
	return value
}

// VarianceSnapshotEngine runs the variance snapshot steps in order and keeps a trace of each.
type VarianceSnapshotEngine struct {
	Steps   []VarianceSnapshotStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceSnapshotEngine) Compute(item *VarianceSnapshot) float64 {
	current := item.ProjectedLoad()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceSnapshotEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceSnapshotEngine) EvaluateAll(items []*VarianceSnapshot) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Compute(item)
	}
	return results
}

func DefaultVarianceSnapshotEngine(flagsValue *flags.Registry) *VarianceSnapshotEngine {
	return &VarianceSnapshotEngine{
		Steps: []VarianceSnapshotStep{
			&VarianceSnapshotStartsAtOffsetAdjuster{Weight: 1.41},
			&FlaggedVarianceSnapshotAdjuster{
				Flags:   flagsValue,
				Flag:    "variance-snapshot-regional",
				Percent: -0.4,
			},
			&CapVarianceSnapshotAdjuster{Cap: 35026.0},
			&RoundingVarianceSnapshotAdjuster{Step: 5.0},
			&TieredVarianceSnapshotAdjuster{
				Bounds: []float64{2542.0, 5978.0, 8578.0},
				Rates:  []float64{1.15, 1.19, 0.94},
			},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 50412.2,
	}
}

// VarianceSnapshotView how screens and exports show a variance snapshot.
type VarianceSnapshotView struct {
	CodeText     string
	Label        string
	StartsAt     string
	AttemptsText string
	UnitText     string
	ListPrice    string
	Threshold    string
	DiscountText string
	Revision     string
	StatusLabel  string
}

func ToVarianceSnapshotView(item *VarianceSnapshot) *VarianceSnapshotView {
	return &VarianceSnapshotView{
		CodeText:     text.Truncate(item.Code, 120),
		Label:        item.Label,
		StartsAt:     strconv.Itoa(item.StartsAt),
		AttemptsText: strconv.Itoa(item.Attempts),
		UnitText:     item.Unit,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Revision:     strconv.Itoa(item.Revision),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceSnapshotViews(items []*VarianceSnapshot) []*VarianceSnapshotView {
	views := []*VarianceSnapshotView{}
	for _, item := range items {
		views = append(views, ToVarianceSnapshotView(item))
	}
	return views
}

func SumVarianceSnapshotView(view *VarianceSnapshotView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedAttempts) + parsedListPrice, nil
}

// VarianceSnapshotReport totals of variance snapshots by unit.
type VarianceSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceSnapshotReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceSnapshotReport(title string, items []*VarianceSnapshot, clockValue clock.Clock) *VarianceSnapshotReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedLoad()
		counts[key] += 1
	}
	return &VarianceSnapshotReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceSnapshotDesk moves variance snapshots through their life cycle and keeps a journal of what it did.
type VarianceSnapshotDesk struct {
	Store     VarianceSnapshotStore
	Validator *VarianceSnapshotValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceSnapshotEngine
}

func (v *VarianceSnapshotDesk) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceSnapshotDesk) Start(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance snapshot %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceSnapshotStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (v *VarianceSnapshotDesk) Finish(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance snapshot %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceSnapshotStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (v *VarianceSnapshotDesk) Quote(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance snapshot %v not found", code)
	}
	result := v.Engine.Compute(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceSnapshotDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceSnapshotDesk(store VarianceSnapshotStore, clockValue clock.Clock, flagsValue *flags.Registry) *VarianceSnapshotDesk {
	return &VarianceSnapshotDesk{
		Store:     store,
		Validator: DefaultVarianceSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceSnapshotEngine(flagsValue),
	}
}

// VarianceSnapshotBudgetFit counts how many amounts fit in a budget of 51614.0, in order.
func VarianceSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 51614.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeVarianceSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeVarianceSnapshot() int {
	policy := retry.DefaultPolicy("variance-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func VarianceSnapshotSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}

// NormalizeVarianceSnapshotCode puts a variance snapshot code in its canonical VS- form.
func NormalizeVarianceSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VS-") {
		return clean
	}
	return fmt.Sprintf("VS-%v", strings.ReplaceAll(clean, " ", "-"))
}
