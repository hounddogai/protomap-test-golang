// Package drawermilestone holds the fallback cash drawer milestone records of storeops's cash drawer work,
// and the rules, stores, and calculations around them.
package drawermilestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackCashDrawerMilestoneStatus where a fallback cash drawer milestone is in its life cycle.
type FallbackCashDrawerMilestoneStatus string

const (
	FallbackCashDrawerMilestoneStatusProposed  FallbackCashDrawerMilestoneStatus = "proposed"
	FallbackCashDrawerMilestoneStatusApproved  FallbackCashDrawerMilestoneStatus = "approved"
	FallbackCashDrawerMilestoneStatusRejected  FallbackCashDrawerMilestoneStatus = "rejected"
	FallbackCashDrawerMilestoneStatusWithdrawn FallbackCashDrawerMilestoneStatus = "withdrawn"
)

// FallbackCashDrawerMilestone is one fallback cash drawer milestone, with what the planners need to act on
// it.
type FallbackCashDrawerMilestone struct {
	Code      string
	Name      string
	Region    string
	OwnerID   string
	Timezone  string
	Minimum   float64
	GraceDays int
	Ceiling   float64
	PromoCode string
	Status    FallbackCashDrawerMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackCashDrawerMilestone) IsTerminal() bool {
	switch f.Status {
	case FallbackCashDrawerMilestoneStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackCashDrawerMilestone) CanMoveTo(next FallbackCashDrawerMilestoneStatus) bool {
	switch f.Status {
	case FallbackCashDrawerMilestoneStatusProposed:
		return next == FallbackCashDrawerMilestoneStatusApproved || next == FallbackCashDrawerMilestoneStatusRejected
	case FallbackCashDrawerMilestoneStatusApproved:
		return next == FallbackCashDrawerMilestoneStatusRejected
	case FallbackCashDrawerMilestoneStatusRejected:
		return next == FallbackCashDrawerMilestoneStatusWithdrawn
	}
	return false
}

func (f *FallbackCashDrawerMilestone) MoveTo(next FallbackCashDrawerMilestoneStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback cash drawer milestone %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackCashDrawerMilestone) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FallbackCashDrawerMilestone) EffectiveExposure() float64 {
	return math.Round((float64(f.GraceDays)+f.Ceiling)*100) / 100
}

func (f *FallbackCashDrawerMilestone) Copy() *FallbackCashDrawerMilestone {
	return &FallbackCashDrawerMilestone{
		Code:      f.Code,
		Name:      f.Name,
		Region:    f.Region,
		OwnerID:   f.OwnerID,
		Timezone:  f.Timezone,
		Minimum:   f.Minimum,
		GraceDays: f.GraceDays,
		Ceiling:   f.Ceiling,
		PromoCode: f.PromoCode,
		Status:    f.Status,
	}
}

func (f *FallbackCashDrawerMilestone) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFallbackCashDrawerMilestone starts a fallback cash drawer milestone in status proposed.
func NewFallbackCashDrawerMilestone(code string, name string) *FallbackCashDrawerMilestone {
	return &FallbackCashDrawerMilestone{
		Code:      code,
		Name:      name,
		Region:    "",
		OwnerID:   "",
		Timezone:  "",
		Minimum:   0.0,
		GraceDays: 0,
		Ceiling:   0.0,
		PromoCode: "",
		Status:    FallbackCashDrawerMilestoneStatusProposed,
	}
}

// FallbackCashDrawerMilestoneRule is a rule a fallback cash drawer milestone must pass. Check returns its
// problems, or none.
type FallbackCashDrawerMilestoneRule interface {
	Check(item *FallbackCashDrawerMilestone) []string
}

type FallbackCashDrawerMilestoneNameLengthRule struct {
	MaxLength int
}

var _ FallbackCashDrawerMilestoneRule = (*FallbackCashDrawerMilestoneNameLengthRule)(nil)

func (f *FallbackCashDrawerMilestoneNameLengthRule) Check(item *FallbackCashDrawerMilestone) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackCashDrawerMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ FallbackCashDrawerMilestoneRule = (*FallbackCashDrawerMilestoneCodeLengthRule)(nil)

func (f *FallbackCashDrawerMilestoneCodeLengthRule) Check(item *FallbackCashDrawerMilestone) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackCashDrawerMilestoneOwnerIDLengthRule struct {
	MaxLength int
}

var _ FallbackCashDrawerMilestoneRule = (*FallbackCashDrawerMilestoneOwnerIDLengthRule)(nil)

func (f *FallbackCashDrawerMilestoneOwnerIDLengthRule) Check(item *FallbackCashDrawerMilestone) []string {
	size := len(item.OwnerID)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackCashDrawerMilestoneRequiredCodeRule struct {
	Message string
}

var _ FallbackCashDrawerMilestoneRule = (*FallbackCashDrawerMilestoneRequiredCodeRule)(nil)

func (f *FallbackCashDrawerMilestoneRequiredCodeRule) Check(item *FallbackCashDrawerMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackCashDrawerMilestoneCodePrefixRule struct {
	Prefix string
}

var _ FallbackCashDrawerMilestoneRule = (*FallbackCashDrawerMilestoneCodePrefixRule)(nil)

func (f *FallbackCashDrawerMilestoneCodePrefixRule) Check(item *FallbackCashDrawerMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackCashDrawerMilestoneRegionLengthRule struct {
	MaxLength int
}

var _ FallbackCashDrawerMilestoneRule = (*FallbackCashDrawerMilestoneRegionLengthRule)(nil)

func (f *FallbackCashDrawerMilestoneRegionLengthRule) Check(item *FallbackCashDrawerMilestone) []string {
	size := len(item.Region)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackCashDrawerMilestoneValidator runs every rule of a fallback cash drawer milestone.
type FallbackCashDrawerMilestoneValidator struct {
	Rules []FallbackCashDrawerMilestoneRule
}

func (f *FallbackCashDrawerMilestoneValidator) Validate(item *FallbackCashDrawerMilestone) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FallbackCashDrawerMilestoneValidator) RequireValid(item *FallbackCashDrawerMilestone) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackCashDrawerMilestoneValidator) ValidateAll(items []*FallbackCashDrawerMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackCashDrawerMilestoneValidator() *FallbackCashDrawerMilestoneValidator {
	return &FallbackCashDrawerMilestoneValidator{
		Rules: []FallbackCashDrawerMilestoneRule{
			&FallbackCashDrawerMilestoneNameLengthRule{MaxLength: 1000},
			&FallbackCashDrawerMilestoneCodeLengthRule{MaxLength: 16},
			&FallbackCashDrawerMilestoneOwnerIDLengthRule{MaxLength: 32},
			&FallbackCashDrawerMilestoneRequiredCodeRule{
				Message: "fallback cash drawer milestone needs an entry",
			},
			&FallbackCashDrawerMilestoneCodePrefixRule{Prefix: "X"},
			&FallbackCashDrawerMilestoneRegionLengthRule{MaxLength: 86400},
		},
	}
}

// FallbackCashDrawerMilestoneStore keeps fallback cash drawer milestones by code.
type FallbackCashDrawerMilestoneStore interface {
	Find(code string) (*FallbackCashDrawerMilestone, bool)
	Save(item *FallbackCashDrawerMilestone)
	Remove(code string) bool
	List() []*FallbackCashDrawerMilestone
}

// MemoryFallbackCashDrawerMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryFallbackCashDrawerMilestoneStore struct {
	Items map[string]*FallbackCashDrawerMilestone
	Order []string
}

var _ FallbackCashDrawerMilestoneStore = (*MemoryFallbackCashDrawerMilestoneStore)(nil)

func (m *MemoryFallbackCashDrawerMilestoneStore) Find(code string) (*FallbackCashDrawerMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackCashDrawerMilestoneStore) Save(item *FallbackCashDrawerMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackCashDrawerMilestoneStore) Remove(code string) bool {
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

func (m *MemoryFallbackCashDrawerMilestoneStore) List() []*FallbackCashDrawerMilestone {
	out := []*FallbackCashDrawerMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackCashDrawerMilestoneStore() FallbackCashDrawerMilestoneStore {
	return &MemoryFallbackCashDrawerMilestoneStore{
		Items: map[string]*FallbackCashDrawerMilestone{},
		Order: []string{},
	}
}

// CachedFallbackCashDrawerMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedFallbackCashDrawerMilestoneStore struct {
	Inner  FallbackCashDrawerMilestoneStore
	Cache  *cache.TTLCache[*FallbackCashDrawerMilestone]
	Hits   int
	Misses int
}

var _ FallbackCashDrawerMilestoneStore = (*CachedFallbackCashDrawerMilestoneStore)(nil)

func (c *CachedFallbackCashDrawerMilestoneStore) Find(code string) (*FallbackCashDrawerMilestone, bool) {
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

func (c *CachedFallbackCashDrawerMilestoneStore) Save(item *FallbackCashDrawerMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackCashDrawerMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackCashDrawerMilestoneStore) List() []*FallbackCashDrawerMilestone {
	return c.Inner.List()
}

func NewCachedFallbackCashDrawerMilestoneStore(inner FallbackCashDrawerMilestoneStore, ttl int, clockValue clock.Clock) FallbackCashDrawerMilestoneStore {
	return &CachedFallbackCashDrawerMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackCashDrawerMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackCashDrawerMilestoneQuery selects fallback cash drawer milestones. Empty fields match all.
type FallbackCashDrawerMilestoneQuery struct {
	Region     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (f *FallbackCashDrawerMilestoneQuery) Matches(item *FallbackCashDrawerMilestone) bool {
	if f.Region != "" && text.Normalize(item.Region) != text.Normalize(f.Region) {
		return false
	}
	if item.Minimum < f.MinMinimum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackCashDrawerMilestoneQuery) Apply(items []*FallbackCashDrawerMilestone) []*FallbackCashDrawerMilestone {
	matched := collections.Filter(items, func(candidate *FallbackCashDrawerMilestone) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackCashDrawerMilestones(store FallbackCashDrawerMilestoneStore, query *FallbackCashDrawerMilestoneQuery) []*FallbackCashDrawerMilestone {
	return query.Apply(store.List())
}

// FallbackCashDrawerMilestoneFactor is one step of the fallback cash drawer milestone calculation.
type FallbackCashDrawerMilestoneFactor interface {
	Describe() string
	Adjust(item *FallbackCashDrawerMilestone, value float64) float64
}

type MinimumFallbackCashDrawerMilestoneAdjuster struct {
	Minimum float64
}

var _ FallbackCashDrawerMilestoneFactor = (*MinimumFallbackCashDrawerMilestoneAdjuster)(nil)

func (m *MinimumFallbackCashDrawerMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackCashDrawerMilestoneAdjuster) Adjust(item *FallbackCashDrawerMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionFallbackCashDrawerMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ FallbackCashDrawerMilestoneFactor = (*RegionFallbackCashDrawerMilestoneAdjuster)(nil)

func (r *RegionFallbackCashDrawerMilestoneAdjuster) Describe() string {
	return "by region"
}

func (r *RegionFallbackCashDrawerMilestoneAdjuster) Adjust(item *FallbackCashDrawerMilestone, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFallbackCashDrawerMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackCashDrawerMilestoneFactor = (*TieredFallbackCashDrawerMilestoneAdjuster)(nil)

func (tfcdma *TieredFallbackCashDrawerMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfcdma.Bounds))
}

func (tfcdma *TieredFallbackCashDrawerMilestoneAdjuster) Adjust(item *FallbackCashDrawerMilestone, value float64) float64 {
	for index := range len(tfcdma.Bounds) {
		if value <= tfcdma.Bounds[index] && index < len(tfcdma.Rates) {
			return value * tfcdma.Rates[index]
		}
	}
	return value
}

// FallbackCashDrawerMilestoneEngine runs the fallback cash drawer milestone steps in order and keeps a trace
// of each.
type FallbackCashDrawerMilestoneEngine struct {
	Steps   []FallbackCashDrawerMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackCashDrawerMilestoneEngine) Evaluate(item *FallbackCashDrawerMilestone) float64 {
	current := item.EffectiveExposure()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FallbackCashDrawerMilestoneEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackCashDrawerMilestoneEngine) EvaluateAll(items []*FallbackCashDrawerMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFallbackCashDrawerMilestoneEngine() *FallbackCashDrawerMilestoneEngine {
	return &FallbackCashDrawerMilestoneEngine{
		Steps: []FallbackCashDrawerMilestoneFactor{
			&MinimumFallbackCashDrawerMilestoneAdjuster{Minimum: 14.9},
			&RegionFallbackCashDrawerMilestoneAdjuster{
				Factors: map[string]float64{"online": 1.08, "north": 1.05},
			},
			&TieredFallbackCashDrawerMilestoneAdjuster{
				Bounds: []float64{6615.0, 6680.0},
				Rates:  []float64{0.96, 1.09},
			},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 85556.6,
	}
}

// FallbackCashDrawerMilestoneReport totals of fallback cash drawer milestones by region.
type FallbackCashDrawerMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackCashDrawerMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackCashDrawerMilestoneReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFallbackCashDrawerMilestoneReport(title string, items []*FallbackCashDrawerMilestone, clockValue clock.Clock) *FallbackCashDrawerMilestoneReport {
	groups := collections.GroupBy(items, func(entry *FallbackCashDrawerMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FallbackCashDrawerMilestone) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &FallbackCashDrawerMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackCashDrawerMilestoneManager moves fallback cash drawer milestones through their life cycle and keeps
// a journal of what it did.
type FallbackCashDrawerMilestoneManager struct {
	Store     FallbackCashDrawerMilestoneStore
	Validator *FallbackCashDrawerMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackCashDrawerMilestoneEngine
}

func (f *FallbackCashDrawerMilestoneManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackCashDrawerMilestoneManager) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback cash drawer milestone %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackCashDrawerMilestoneStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FallbackCashDrawerMilestoneManager) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback cash drawer milestone %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackCashDrawerMilestoneStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FallbackCashDrawerMilestoneManager) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback cash drawer milestone %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackCashDrawerMilestoneManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFallbackCashDrawerMilestoneManager(store FallbackCashDrawerMilestoneStore, clockValue clock.Clock) *FallbackCashDrawerMilestoneManager {
	return &FallbackCashDrawerMilestoneManager{
		Store:     store,
		Validator: DefaultFallbackCashDrawerMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackCashDrawerMilestoneEngine(),
	}
}

// ClassifyFallbackCashDrawerMilestone names the band a fallback cash drawer milestone score falls in.
func ClassifyFallbackCashDrawerMilestone(score float64) string {
	if score < 41.5 {
		return "ok"
	}
	if score < 48.2 {
		return "critical"
	}
	if score < 54.9 {
		return "medium"
	}
	return "elevated"
}

// NormalizeFallbackCashDrawerMilestoneCode puts a fallback cash drawer milestone code in its canonical FCDM-
// form.
func NormalizeFallbackCashDrawerMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FCDM-") {
		return clean
	}
	return fmt.Sprintf("FCDM-%v", strings.ReplaceAll(clean, " ", "-"))
}
