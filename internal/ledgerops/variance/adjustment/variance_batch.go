package adjustment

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

// VarianceBatchStatus where a variance batch is in its life cycle.
type VarianceBatchStatus string

const (
	VarianceBatchStatusPlanned    VarianceBatchStatus = "planned"
	VarianceBatchStatusScheduled  VarianceBatchStatus = "scheduled"
	VarianceBatchStatusInProgress VarianceBatchStatus = "in_progress"
	VarianceBatchStatusCompleted  VarianceBatchStatus = "completed"
	VarianceBatchStatusCancelled  VarianceBatchStatus = "cancelled"
)

// VarianceBatch is a variance batch as the variance team keeps it.
type VarianceBatch struct {
	Code      string
	Label     string
	Archived  bool
	UpdatedAt int
	Version   int
	Unit      string
	Name      string
	Cost      float64
	Revision  int
	VendorID  string
	Attempts  int
	Status    VarianceBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceBatch) IsTerminal() bool {
	switch v.Status {
	case VarianceBatchStatusCancelled:
		return true
	}
	return false
}

func (v *VarianceBatch) CanMoveTo(next VarianceBatchStatus) bool {
	switch v.Status {
	case VarianceBatchStatusPlanned:
		switch next {
		case VarianceBatchStatusScheduled:
			return true
		}
		return false
	case VarianceBatchStatusScheduled:
		switch next {
		case VarianceBatchStatusCompleted:
			return true
		}
		return false
	case VarianceBatchStatusInProgress:
		return next == VarianceBatchStatusCompleted
	case VarianceBatchStatusCompleted:
		return next == VarianceBatchStatusCancelled
	}
	return false
}

func (v *VarianceBatch) MoveTo(next VarianceBatchStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance batch %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.UpdatedAt = int(time.Now().Unix())
	v.Version += 1
	return nil
}

func (v *VarianceBatch) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", v.Code, v.Label)
}

func (v *VarianceBatch) WeightedTotal() float64 {
	return math.Round((float64(v.Revision)-float64(v.Version))*100) / 100
}

func (v *VarianceBatch) Copy() *VarianceBatch {
	return &VarianceBatch{
		Code:      v.Code,
		Label:     v.Label,
		Archived:  v.Archived,
		UpdatedAt: v.UpdatedAt,
		Version:   v.Version,
		Unit:      v.Unit,
		Name:      v.Name,
		Cost:      v.Cost,
		Revision:  v.Revision,
		VendorID:  v.VendorID,
		Attempts:  v.Attempts,
		Status:    v.Status,
	}
}

func (v *VarianceBatch) GroupKey() string {
	return text.Normalize(v.Unit)
}

// NewVarianceBatch starts a variance batch in status planned.
func NewVarianceBatch(code string, label string) *VarianceBatch {
	return &VarianceBatch{
		Code:      code,
		Label:     label,
		Archived:  false,
		UpdatedAt: 0,
		Version:   0,
		Unit:      "",
		Name:      "",
		Cost:      0.0,
		Revision:  0,
		VendorID:  "",
		Attempts:  0,
		Status:    VarianceBatchStatusPlanned,
	}
}

// VarianceBatchRule is a rule a variance batch must pass. Check returns its problems, or none.
type VarianceBatchRule interface {
	Check(item *VarianceBatch) []string
}

type VarianceBatchRevisionRangeRule struct {
	Min int
	Max int
}

var _ VarianceBatchRule = (*VarianceBatchRevisionRangeRule)(nil)

func (v *VarianceBatchRevisionRangeRule) Check(item *VarianceBatch) []string {
	value := item.Revision
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceBatchAllowedUnitRule struct {
	Allowed []string
}

var _ VarianceBatchRule = (*VarianceBatchAllowedUnitRule)(nil)

func (v *VarianceBatchAllowedUnitRule) Check(item *VarianceBatch) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is expired", item.Unit)}
	}
	return []string{}
}

type VarianceBatchLabelLengthRule struct {
	MaxLength int
}

var _ VarianceBatchRule = (*VarianceBatchLabelLengthRule)(nil)

func (v *VarianceBatchLabelLengthRule) Check(item *VarianceBatch) []string {
	size := len(item.Label)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceBatchArchivedGuardRule struct {
	Limit int
}

var _ VarianceBatchRule = (*VarianceBatchArchivedGuardRule)(nil)

func (v *VarianceBatchArchivedGuardRule) Check(item *VarianceBatch) []string {
	if item.Archived && item.UpdatedAt > v.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while archived", item.UpdatedAt, v.Limit)}
	}
	return []string{}
}

// VarianceBatchValidator runs every rule of a variance batch.
type VarianceBatchValidator struct {
	Rules []VarianceBatchRule
}

func (v *VarianceBatchValidator) Validate(item *VarianceBatch) []string {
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

func (v *VarianceBatchValidator) RequireValid(item *VarianceBatch) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceBatchValidator) ValidateAll(items []*VarianceBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceBatchValidator() *VarianceBatchValidator {
	return &VarianceBatchValidator{
		Rules: []VarianceBatchRule{
			&VarianceBatchRevisionRangeRule{Min: 32, Max: 32},
			&VarianceBatchAllowedUnitRule{Allowed: []string{}},
			&VarianceBatchLabelLengthRule{MaxLength: 255},
			&VarianceBatchArchivedGuardRule{Limit: 32},
		},
	}
}

// VarianceBatchStore keeps variance batches by code.
type VarianceBatchStore interface {
	Find(code string) (*VarianceBatch, bool)
	Save(item *VarianceBatch)
	Remove(code string) bool
	List() []*VarianceBatch
}

// MemoryVarianceBatchStore keeps records in memory, in the order they were first saved.
type MemoryVarianceBatchStore struct {
	Items map[string]*VarianceBatch
	Order []string
}

var _ VarianceBatchStore = (*MemoryVarianceBatchStore)(nil)

func (m *MemoryVarianceBatchStore) Find(code string) (*VarianceBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceBatchStore) Save(item *VarianceBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceBatchStore) Remove(code string) bool {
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

func (m *MemoryVarianceBatchStore) List() []*VarianceBatch {
	out := []*VarianceBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceBatchStore() VarianceBatchStore {
	return &MemoryVarianceBatchStore{Items: map[string]*VarianceBatch{}, Order: []string{}}
}

// CachedVarianceBatchStore serves reads from a short-lived cache in front of another store.
type CachedVarianceBatchStore struct {
	Inner  VarianceBatchStore
	Cache  *cache.TTLCache[*VarianceBatch]
	Hits   int
	Misses int
}

var _ VarianceBatchStore = (*CachedVarianceBatchStore)(nil)

func (c *CachedVarianceBatchStore) Find(code string) (*VarianceBatch, bool) {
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

func (c *CachedVarianceBatchStore) Save(item *VarianceBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceBatchStore) List() []*VarianceBatch {
	return c.Inner.List()
}

func NewCachedVarianceBatchStore(inner VarianceBatchStore, ttl int, clockValue clock.Clock) VarianceBatchStore {
	return &CachedVarianceBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceBatch](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceBatchQuery selects variance batches. Empty fields match all.
type VarianceBatchQuery struct {
	Unit     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (v *VarianceBatchQuery) Matches(item *VarianceBatch) bool {
	if v.Unit != "" && text.Normalize(item.Unit) != text.Normalize(v.Unit) {
		return false
	}
	if item.Cost < v.MinCost {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceBatchQuery) Apply(items []*VarianceBatch) []*VarianceBatch {
	matched := collections.Filter(items, func(candidate *VarianceBatch) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceBatches(store VarianceBatchStore, query *VarianceBatchQuery) []*VarianceBatch {
	return query.Apply(store.List())
}

// VarianceBatchFactor is one step of the variance batch calculation.
type VarianceBatchFactor interface {
	Describe() string
	Adjust(item *VarianceBatch, value float64) float64
}

type RoundingVarianceBatchAdjuster struct {
	Step float64
}

var _ VarianceBatchFactor = (*RoundingVarianceBatchAdjuster)(nil)

func (r *RoundingVarianceBatchAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingVarianceBatchAdjuster) Adjust(item *VarianceBatch, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumVarianceBatchAdjuster struct {
	Minimum float64
}

var _ VarianceBatchFactor = (*MinimumVarianceBatchAdjuster)(nil)

func (m *MinimumVarianceBatchAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumVarianceBatchAdjuster) Adjust(item *VarianceBatch, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedVarianceBatchAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceBatchFactor = (*FlaggedVarianceBatchAdjuster)(nil)

func (f *FlaggedVarianceBatchAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceBatchAdjuster) Adjust(item *VarianceBatch, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapVarianceBatchAdjuster struct {
	Cap float64
}

var _ VarianceBatchFactor = (*CapVarianceBatchAdjuster)(nil)

func (c *CapVarianceBatchAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceBatchAdjuster) Adjust(item *VarianceBatch, value float64) float64 {
	return min(value, c.Cap)
}

// VarianceBatchEngine runs the variance batch steps in order and keeps a trace of each.
type VarianceBatchEngine struct {
	Steps   []VarianceBatchFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceBatchEngine) Price(item *VarianceBatch) float64 {
	current := item.WeightedTotal()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceBatchEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceBatchEngine) EvaluateAll(items []*VarianceBatch) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Price(item)
	}
	return results
}

func DefaultVarianceBatchEngine(flagsValue *flags.Registry) *VarianceBatchEngine {
	return &VarianceBatchEngine{
		Steps: []VarianceBatchFactor{
			&RoundingVarianceBatchAdjuster{Step: 0.25},
			&MinimumVarianceBatchAdjuster{Minimum: 19.5},
			&FlaggedVarianceBatchAdjuster{Flags: flagsValue, Flag: "variance-batch-global", Percent: -9.4},
			&CapVarianceBatchAdjuster{Cap: 13156.0},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 47388.3,
	}
}

// VarianceBatchView how screens and exports show a variance batch.
type VarianceBatchView struct {
	Code         string
	Label        string
	ArchivedText string
	UpdatedAt    string
	VersionText  string
	Unit         string
	Name         string
	Cost         string
	Revision     string
	VendorIDText string
	AttemptsText string
	StatusLabel  string
}

func ToVarianceBatchView(item *VarianceBatch) *VarianceBatchView {
	return &VarianceBatchView{
		Code:         text.Truncate(item.Code, 40),
		Label:        item.Label,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		VersionText:  strconv.Itoa(item.Version),
		Unit:         item.Unit,
		Name:         item.Name,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Revision:     strconv.Itoa(item.Revision),
		VendorIDText: text.Truncate(item.VendorID, 64),
		AttemptsText: strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceBatchViews(items []*VarianceBatch) []*VarianceBatchView {
	views := []*VarianceBatchView{}
	for _, item := range items {
		views = append(views, ToVarianceBatchView(item))
	}
	return views
}

func SumVarianceBatchView(view *VarianceBatchView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedUpdatedAt) + float64(parsedVersion) + parsedCost, nil
}

// VarianceBatchReport totals of variance batches by unit.
type VarianceBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceBatchReport) Render() string {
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

func BuildVarianceBatchReport(title string, items []*VarianceBatch, clockValue clock.Clock) *VarianceBatchReport {
	groups := collections.GroupBy(items, func(entry *VarianceBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceBatch) float64 { return entry.WeightedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceBatchCoordinator moves variance batches through their life cycle and keeps a journal of what it
// did.
type VarianceBatchCoordinator struct {
	Store     VarianceBatchStore
	Validator *VarianceBatchValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceBatchEngine
}

func (v *VarianceBatchCoordinator) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceBatchCoordinator) Advance(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance batch %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceBatchStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (v *VarianceBatchCoordinator) Complete(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance batch %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceBatchStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (v *VarianceBatchCoordinator) Quote(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance batch %v not found", code)
	}
	result := v.Engine.Price(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceBatchCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewVarianceBatchCoordinator(store VarianceBatchStore, clockValue clock.Clock, flagsValue *flags.Registry) *VarianceBatchCoordinator {
	return &VarianceBatchCoordinator{
		Store:     store,
		Validator: DefaultVarianceBatchValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceBatchEngine(flagsValue),
	}
}

func MergeVarianceBatchLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func VarianceBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// VarianceBatchBudgetFit counts how many amounts fit in a budget of 60909.0, in order.
func VarianceBatchBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60909.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
