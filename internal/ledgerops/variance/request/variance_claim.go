package request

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

// VarianceClaimStatus where a variance claim is in its life cycle.
type VarianceClaimStatus string

const (
	VarianceClaimStatusIdle     VarianceClaimStatus = "idle"
	VarianceClaimStatusWarming  VarianceClaimStatus = "warming"
	VarianceClaimStatusReady    VarianceClaimStatus = "ready"
	VarianceClaimStatusDraining VarianceClaimStatus = "draining"
	VarianceClaimStatusStopped  VarianceClaimStatus = "stopped"
)

// VarianceClaim is the record of a variance claim and its current status.
type VarianceClaim struct {
	Code     string
	Name     string
	Region   string
	Budget   float64
	Version  int
	Ceiling  float64
	Notes    string
	Checksum string
	Currency string
	Retries  int
	Status   VarianceClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceClaim) IsTerminal() bool {
	switch v.Status {
	case VarianceClaimStatusStopped:
		return true
	}
	return false
}

func (v *VarianceClaim) CanMoveTo(next VarianceClaimStatus) bool {
	switch v.Status {
	case VarianceClaimStatusIdle:
		switch next {
		case VarianceClaimStatusReady, VarianceClaimStatusStopped:
			return true
		}
		return false
	case VarianceClaimStatusWarming:
		switch next {
		case VarianceClaimStatusReady, VarianceClaimStatusStopped:
			return true
		}
		return false
	case VarianceClaimStatusReady:
		switch next {
		case VarianceClaimStatusDraining, VarianceClaimStatusStopped:
			return true
		}
		return false
	case VarianceClaimStatusDraining:
		return next == VarianceClaimStatusStopped
	}
	return false
}

func (v *VarianceClaim) MoveTo(next VarianceClaimStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance claim %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.Version += 1
	return nil
}

func (v *VarianceClaim) Label() string {
	return fmt.Sprintf("%v %v", "variance claim", v.Code)
}

func (v *VarianceClaim) AdjustedExposure() float64 {
	return math.Round((float64(v.Retries)-v.Budget)*100) / 100
}

func (v *VarianceClaim) Copy() *VarianceClaim {
	return &VarianceClaim{
		Code:     v.Code,
		Name:     v.Name,
		Region:   v.Region,
		Budget:   v.Budget,
		Version:  v.Version,
		Ceiling:  v.Ceiling,
		Notes:    v.Notes,
		Checksum: v.Checksum,
		Currency: v.Currency,
		Retries:  v.Retries,
		Status:   v.Status,
	}
}

func (v *VarianceClaim) GroupKey() string {
	return text.Normalize(v.Region)
}

// NewVarianceClaim starts a variance claim in status idle.
func NewVarianceClaim(code string, name string) *VarianceClaim {
	return &VarianceClaim{
		Code:     code,
		Name:     name,
		Region:   "",
		Budget:   0.0,
		Version:  0,
		Ceiling:  0.0,
		Notes:    "",
		Checksum: "",
		Currency: "",
		Retries:  0,
		Status:   VarianceClaimStatusIdle,
	}
}

// VarianceClaimRule is a rule a variance claim must pass. Check returns its problems, or none.
type VarianceClaimRule interface {
	Check(item *VarianceClaim) []string
}

type VarianceClaimNotesLengthRule struct {
	MaxLength int
}

var _ VarianceClaimRule = (*VarianceClaimNotesLengthRule)(nil)

func (v *VarianceClaimNotesLengthRule) Check(item *VarianceClaim) []string {
	size := len(item.Notes)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceClaimCodePrefixRule struct {
	Prefix string
}

var _ VarianceClaimRule = (*VarianceClaimCodePrefixRule)(nil)

func (v *VarianceClaimCodePrefixRule) Check(item *VarianceClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(v.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", v.Prefix)}
	}
	return []string{}
}

type VarianceClaimRequiredCodeRule struct {
	Message string
}

var _ VarianceClaimRule = (*VarianceClaimRequiredCodeRule)(nil)

func (v *VarianceClaimRequiredCodeRule) Check(item *VarianceClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceClaimVersionRangeRule struct {
	Min int
	Max int
}

var _ VarianceClaimRule = (*VarianceClaimVersionRangeRule)(nil)

func (v *VarianceClaimVersionRangeRule) Check(item *VarianceClaim) []string {
	value := item.Version
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

type VarianceClaimCodeLengthRule struct {
	MaxLength int
}

var _ VarianceClaimRule = (*VarianceClaimCodeLengthRule)(nil)

func (v *VarianceClaimCodeLengthRule) Check(item *VarianceClaim) []string {
	size := len(item.Code)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceClaimRetriesRangeRule struct {
	Min int
	Max int
}

var _ VarianceClaimRule = (*VarianceClaimRetriesRangeRule)(nil)

func (v *VarianceClaimRetriesRangeRule) Check(item *VarianceClaim) []string {
	value := item.Retries
	if value < v.Min || value > v.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, v.Min, v.Max)}
	}
	return []string{}
}

// VarianceClaimValidator runs every rule of a variance claim.
type VarianceClaimValidator struct {
	Rules []VarianceClaimRule
}

func (v *VarianceClaimValidator) Validate(item *VarianceClaim) []string {
	problems := []string{}
	for _, rule := range v.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (v *VarianceClaimValidator) RequireValid(item *VarianceClaim) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceClaimValidator) ValidateAll(items []*VarianceClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceClaimValidator() *VarianceClaimValidator {
	return &VarianceClaimValidator{
		Rules: []VarianceClaimRule{
			&VarianceClaimNotesLengthRule{MaxLength: 32},
			&VarianceClaimCodePrefixRule{Prefix: "OPS"},
			&VarianceClaimRequiredCodeRule{Message: "variance claim needs a value"},
			&VarianceClaimVersionRangeRule{Min: 120, Max: 3600},
			&VarianceClaimCodeLengthRule{MaxLength: 80},
			&VarianceClaimRetriesRangeRule{Min: 64, Max: 120},
		},
	}
}

// VarianceClaimStore keeps variance claims by code.
type VarianceClaimStore interface {
	Find(code string) (*VarianceClaim, bool)
	Save(item *VarianceClaim)
	Remove(code string) bool
	List() []*VarianceClaim
}

// MemoryVarianceClaimStore keeps records in memory, in the order they were first saved.
type MemoryVarianceClaimStore struct {
	Items map[string]*VarianceClaim
	Order []string
}

var _ VarianceClaimStore = (*MemoryVarianceClaimStore)(nil)

func (m *MemoryVarianceClaimStore) Find(code string) (*VarianceClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceClaimStore) Save(item *VarianceClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceClaimStore) Remove(code string) bool {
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

func (m *MemoryVarianceClaimStore) List() []*VarianceClaim {
	out := []*VarianceClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceClaimStore() VarianceClaimStore {
	return &MemoryVarianceClaimStore{Items: map[string]*VarianceClaim{}, Order: []string{}}
}

// CachedVarianceClaimStore serves reads from a short-lived cache in front of another store.
type CachedVarianceClaimStore struct {
	Inner  VarianceClaimStore
	Cache  *cache.TTLCache[*VarianceClaim]
	Hits   int
	Misses int
}

var _ VarianceClaimStore = (*CachedVarianceClaimStore)(nil)

func (c *CachedVarianceClaimStore) Find(code string) (*VarianceClaim, bool) {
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

func (c *CachedVarianceClaimStore) Save(item *VarianceClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceClaimStore) List() []*VarianceClaim {
	return c.Inner.List()
}

func NewCachedVarianceClaimStore(inner VarianceClaimStore, ttl int, clockValue clock.Clock) VarianceClaimStore {
	return &CachedVarianceClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceClaim](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceClaimQuery selects variance claims. Empty fields match all.
type VarianceClaimQuery struct {
	Region     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (v *VarianceClaimQuery) Matches(item *VarianceClaim) bool {
	if v.Region != "" && text.Normalize(item.Region) != text.Normalize(v.Region) {
		return false
	}
	if item.Ceiling < v.MinCeiling {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceClaimQuery) Apply(items []*VarianceClaim) []*VarianceClaim {
	matched := collections.Filter(items, func(candidate *VarianceClaim) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceClaims(store VarianceClaimStore, query *VarianceClaimQuery) []*VarianceClaim {
	return query.Apply(store.List())
}

// VarianceClaimFactor is one step of the variance claim calculation.
type VarianceClaimFactor interface {
	Describe() string
	Adjust(item *VarianceClaim, value float64) float64
}

type MinimumVarianceClaimAdjuster struct {
	Minimum float64
}

var _ VarianceClaimFactor = (*MinimumVarianceClaimAdjuster)(nil)

func (m *MinimumVarianceClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumVarianceClaimAdjuster) Adjust(item *VarianceClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type VarianceClaimVersionOffsetAdjuster struct {
	Weight float64
}

var _ VarianceClaimFactor = (*VarianceClaimVersionOffsetAdjuster)(nil)

func (v *VarianceClaimVersionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus version times %v", v.Weight)
}

func (v *VarianceClaimVersionOffsetAdjuster) Adjust(item *VarianceClaim, value float64) float64 {
	return value + float64(item.Version)*v.Weight
}

type CapVarianceClaimAdjuster struct {
	Cap float64
}

var _ VarianceClaimFactor = (*CapVarianceClaimAdjuster)(nil)

func (c *CapVarianceClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceClaimAdjuster) Adjust(item *VarianceClaim, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedVarianceClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ VarianceClaimFactor = (*FlaggedVarianceClaimAdjuster)(nil)

func (f *FlaggedVarianceClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedVarianceClaimAdjuster) Adjust(item *VarianceClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredVarianceClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ VarianceClaimFactor = (*TieredVarianceClaimAdjuster)(nil)

func (tvca *TieredVarianceClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tvca.Bounds))
}

func (tvca *TieredVarianceClaimAdjuster) Adjust(item *VarianceClaim, value float64) float64 {
	for index := range len(tvca.Bounds) {
		if value <= tvca.Bounds[index] && index < len(tvca.Rates) {
			return value * tvca.Rates[index]
		}
	}
	return value
}

type PercentVarianceClaimAdjuster struct {
	Percent float64
}

var _ VarianceClaimFactor = (*PercentVarianceClaimAdjuster)(nil)

func (p *PercentVarianceClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceClaimAdjuster) Adjust(item *VarianceClaim, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// VarianceClaimEngine runs the variance claim steps in order and keeps a trace of each.
type VarianceClaimEngine struct {
	Steps   []VarianceClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceClaimEngine) Compute(item *VarianceClaim) float64 {
	current := item.AdjustedExposure()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceClaimEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceClaimEngine) EvaluateAll(items []*VarianceClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Compute(item)
	}
	return results
}

func DefaultVarianceClaimEngine(flagsValue *flags.Registry) *VarianceClaimEngine {
	return &VarianceClaimEngine{
		Steps: []VarianceClaimFactor{
			&MinimumVarianceClaimAdjuster{Minimum: 41.7},
			&VarianceClaimVersionOffsetAdjuster{Weight: 0.06},
			&CapVarianceClaimAdjuster{Cap: 26610.0},
			&FlaggedVarianceClaimAdjuster{Flags: flagsValue, Flag: "variance-claim-strict", Percent: -4.1},
			&TieredVarianceClaimAdjuster{
				Bounds: []float64{3805.0, 7409.0, 8826.0},
				Rates:  []float64{1.11, 0.85, 1.02},
			},
			&PercentVarianceClaimAdjuster{Percent: 2.5},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 47663.1,
	}
}

// VarianceClaimReport totals of variance claims by region.
type VarianceClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceClaimReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"region", "count", "total", "share"})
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

func BuildVarianceClaimReport(title string, items []*VarianceClaim, clockValue clock.Clock) *VarianceClaimReport {
	groups := collections.GroupBy(items, func(entry *VarianceClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceClaim) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// VarianceClaimCoordinator moves variance claims through their life cycle and keeps a journal of what it did.
type VarianceClaimCoordinator struct {
	Store     VarianceClaimStore
	Validator *VarianceClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceClaimEngine
}

func (v *VarianceClaimCoordinator) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceClaimCoordinator) Open(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance claim %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceClaimStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (v *VarianceClaimCoordinator) Retire(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance claim %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceClaimStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (v *VarianceClaimCoordinator) Quote(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance claim %v not found", code)
	}
	result := v.Engine.Compute(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceClaimCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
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

func NewVarianceClaimCoordinator(store VarianceClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *VarianceClaimCoordinator {
	return &VarianceClaimCoordinator{
		Store:     store,
		Validator: DefaultVarianceClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceClaimEngine(flagsValue),
	}
}

func MergeVarianceClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func VarianceClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// VarianceClaimBudgetFit counts how many amounts fit in a budget of 13002.0, in order.
func VarianceClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13002.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeVarianceClaim runs the default retry policy against a probe that succeeds late.
func ProbeVarianceClaim() int {
	policy := retry.DefaultPolicy("variance-claim")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
