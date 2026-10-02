package allocation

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

// FallbackShipFromStoreMilestoneStatus where a fallback ship from store milestone is in its life cycle.
type FallbackShipFromStoreMilestoneStatus string

const (
	FallbackShipFromStoreMilestoneStatusCreated   FallbackShipFromStoreMilestoneStatus = "created"
	FallbackShipFromStoreMilestoneStatusValidated FallbackShipFromStoreMilestoneStatus = "validated"
	FallbackShipFromStoreMilestoneStatusPublished FallbackShipFromStoreMilestoneStatus = "published"
	FallbackShipFromStoreMilestoneStatusRetired   FallbackShipFromStoreMilestoneStatus = "retired"
)

// FallbackShipFromStoreMilestone is a fallback ship from store milestone as the ship from store team keeps
// it.
type FallbackShipFromStoreMilestone struct {
	Code      string
	Label     string
	Minimum   float64
	UnitPrice float64
	Aisle     string
	SKU       string
	Threshold float64
	Currency  string
	UpdatedAt int
	Ratio     float64
	Status    FallbackShipFromStoreMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackShipFromStoreMilestone) IsTerminal() bool {
	switch f.Status {
	case FallbackShipFromStoreMilestoneStatusRetired:
		return true
	}
	return false
}

func (f *FallbackShipFromStoreMilestone) CanMoveTo(next FallbackShipFromStoreMilestoneStatus) bool {
	switch f.Status {
	case FallbackShipFromStoreMilestoneStatusCreated:
		switch next {
		case FallbackShipFromStoreMilestoneStatusPublished, FallbackShipFromStoreMilestoneStatusRetired:
			return true
		}
		return false
	case FallbackShipFromStoreMilestoneStatusValidated:
		switch next {
		case FallbackShipFromStoreMilestoneStatusRetired:
			return true
		}
		return false
	case FallbackShipFromStoreMilestoneStatusPublished:
		return next == FallbackShipFromStoreMilestoneStatusRetired
	}
	return false
}

func (f *FallbackShipFromStoreMilestone) MoveTo(next FallbackShipFromStoreMilestoneStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback ship from store milestone %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackShipFromStoreMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fallback ship from store milestone", f.Code)
}

func (f *FallbackShipFromStoreMilestone) WeightedValue() float64 {
	return math.Round((f.Threshold-f.UnitPrice)*100) / 100
}

func (f *FallbackShipFromStoreMilestone) Copy() *FallbackShipFromStoreMilestone {
	return &FallbackShipFromStoreMilestone{
		Code:      f.Code,
		Label:     f.Label,
		Minimum:   f.Minimum,
		UnitPrice: f.UnitPrice,
		Aisle:     f.Aisle,
		SKU:       f.SKU,
		Threshold: f.Threshold,
		Currency:  f.Currency,
		UpdatedAt: f.UpdatedAt,
		Ratio:     f.Ratio,
		Status:    f.Status,
	}
}

func (f *FallbackShipFromStoreMilestone) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackShipFromStoreMilestone starts a fallback ship from store milestone in status created.
func NewFallbackShipFromStoreMilestone(code string, label string) *FallbackShipFromStoreMilestone {
	return &FallbackShipFromStoreMilestone{
		Code:      code,
		Label:     label,
		Minimum:   0.0,
		UnitPrice: 0.0,
		Aisle:     "",
		SKU:       "",
		Threshold: 0.0,
		Currency:  "",
		UpdatedAt: 0,
		Ratio:     0.0,
		Status:    FallbackShipFromStoreMilestoneStatusCreated,
	}
}

// FallbackShipFromStoreMilestoneRule is a rule a fallback ship from store milestone must pass. Check returns
// its problems, or none.
type FallbackShipFromStoreMilestoneRule interface {
	Check(item *FallbackShipFromStoreMilestone) []string
}

type FallbackShipFromStoreMilestoneSKULengthRule struct {
	MaxLength int
}

var _ FallbackShipFromStoreMilestoneRule = (*FallbackShipFromStoreMilestoneSKULengthRule)(nil)

func (f *FallbackShipFromStoreMilestoneSKULengthRule) Check(item *FallbackShipFromStoreMilestone) []string {
	size := len(item.SKU)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackShipFromStoreMilestoneRequiredSKURule struct {
	Message string
}

var _ FallbackShipFromStoreMilestoneRule = (*FallbackShipFromStoreMilestoneRequiredSKURule)(nil)

func (f *FallbackShipFromStoreMilestoneRequiredSKURule) Check(item *FallbackShipFromStoreMilestone) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackShipFromStoreMilestoneRequiredAisleRule struct {
	Message string
}

var _ FallbackShipFromStoreMilestoneRule = (*FallbackShipFromStoreMilestoneRequiredAisleRule)(nil)

func (f *FallbackShipFromStoreMilestoneRequiredAisleRule) Check(item *FallbackShipFromStoreMilestone) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FallbackShipFromStoreMilestoneValidator runs every rule of a fallback ship from store milestone.
type FallbackShipFromStoreMilestoneValidator struct {
	Rules []FallbackShipFromStoreMilestoneRule
}

func (f *FallbackShipFromStoreMilestoneValidator) Validate(item *FallbackShipFromStoreMilestone) []string {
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

func (f *FallbackShipFromStoreMilestoneValidator) RequireValid(item *FallbackShipFromStoreMilestone) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackShipFromStoreMilestoneValidator) ValidateAll(items []*FallbackShipFromStoreMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackShipFromStoreMilestoneValidator() *FallbackShipFromStoreMilestoneValidator {
	return &FallbackShipFromStoreMilestoneValidator{
		Rules: []FallbackShipFromStoreMilestoneRule{
			&FallbackShipFromStoreMilestoneSKULengthRule{MaxLength: 3600},
			&FallbackShipFromStoreMilestoneRequiredSKURule{
				Message: "fallback ship from store milestone needs a value",
			},
			&FallbackShipFromStoreMilestoneRequiredAisleRule{
				Message: "fallback ship from store milestone needs an entry",
			},
		},
	}
}

// FallbackShipFromStoreMilestoneStore keeps fallback ship from store milestones by code.
type FallbackShipFromStoreMilestoneStore interface {
	Find(code string) (*FallbackShipFromStoreMilestone, bool)
	Save(item *FallbackShipFromStoreMilestone)
	Remove(code string) bool
	List() []*FallbackShipFromStoreMilestone
}

// MemoryFallbackShipFromStoreMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryFallbackShipFromStoreMilestoneStore struct {
	Items map[string]*FallbackShipFromStoreMilestone
	Order []string
}

var _ FallbackShipFromStoreMilestoneStore = (*MemoryFallbackShipFromStoreMilestoneStore)(nil)

func (m *MemoryFallbackShipFromStoreMilestoneStore) Find(code string) (*FallbackShipFromStoreMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackShipFromStoreMilestoneStore) Save(item *FallbackShipFromStoreMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackShipFromStoreMilestoneStore) Remove(code string) bool {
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

func (m *MemoryFallbackShipFromStoreMilestoneStore) List() []*FallbackShipFromStoreMilestone {
	out := []*FallbackShipFromStoreMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackShipFromStoreMilestoneStore() FallbackShipFromStoreMilestoneStore {
	return &MemoryFallbackShipFromStoreMilestoneStore{
		Items: map[string]*FallbackShipFromStoreMilestone{},
		Order: []string{},
	}
}

// CachedFallbackShipFromStoreMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedFallbackShipFromStoreMilestoneStore struct {
	Inner  FallbackShipFromStoreMilestoneStore
	Cache  *cache.TTLCache[*FallbackShipFromStoreMilestone]
	Hits   int
	Misses int
}

var _ FallbackShipFromStoreMilestoneStore = (*CachedFallbackShipFromStoreMilestoneStore)(nil)

func (c *CachedFallbackShipFromStoreMilestoneStore) Find(code string) (*FallbackShipFromStoreMilestone, bool) {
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

func (c *CachedFallbackShipFromStoreMilestoneStore) Save(item *FallbackShipFromStoreMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackShipFromStoreMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackShipFromStoreMilestoneStore) List() []*FallbackShipFromStoreMilestone {
	return c.Inner.List()
}

func NewCachedFallbackShipFromStoreMilestoneStore(inner FallbackShipFromStoreMilestoneStore, ttl int, clockValue clock.Clock) FallbackShipFromStoreMilestoneStore {
	return &CachedFallbackShipFromStoreMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackShipFromStoreMilestone](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackShipFromStoreMilestoneQuery selects fallback ship from store milestones. Empty fields match all.
type FallbackShipFromStoreMilestoneQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (f *FallbackShipFromStoreMilestoneQuery) Matches(item *FallbackShipFromStoreMilestone) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Ratio < f.MinRatio {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackShipFromStoreMilestoneQuery) Apply(items []*FallbackShipFromStoreMilestone) []*FallbackShipFromStoreMilestone {
	matched := collections.Filter(items, func(candidate *FallbackShipFromStoreMilestone) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackShipFromStoreMilestones(store FallbackShipFromStoreMilestoneStore, query *FallbackShipFromStoreMilestoneQuery) []*FallbackShipFromStoreMilestone {
	return query.Apply(store.List())
}

// FallbackShipFromStoreMilestoneStep is one step of the fallback ship from store milestone calculation.
type FallbackShipFromStoreMilestoneStep interface {
	Describe() string
	Adjust(item *FallbackShipFromStoreMilestone, value float64) float64
}

type RoundingFallbackShipFromStoreMilestoneAdjuster struct {
	Step float64
}

var _ FallbackShipFromStoreMilestoneStep = (*RoundingFallbackShipFromStoreMilestoneAdjuster)(nil)

func (r *RoundingFallbackShipFromStoreMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackShipFromStoreMilestoneAdjuster) Adjust(item *FallbackShipFromStoreMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelFallbackShipFromStoreMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ FallbackShipFromStoreMilestoneStep = (*LabelFallbackShipFromStoreMilestoneAdjuster)(nil)

func (l *LabelFallbackShipFromStoreMilestoneAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFallbackShipFromStoreMilestoneAdjuster) Adjust(item *FallbackShipFromStoreMilestone, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FallbackShipFromStoreMilestoneUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ FallbackShipFromStoreMilestoneStep = (*FallbackShipFromStoreMilestoneUnitPriceOffsetAdjuster)(nil)

func (f *FallbackShipFromStoreMilestoneUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", f.Weight)
}

func (f *FallbackShipFromStoreMilestoneUnitPriceOffsetAdjuster) Adjust(item *FallbackShipFromStoreMilestone, value float64) float64 {
	return value + item.UnitPrice*f.Weight
}

// FallbackShipFromStoreMilestoneEngine runs the fallback ship from store milestone steps in order and keeps a
// trace of each.
type FallbackShipFromStoreMilestoneEngine struct {
	Steps   []FallbackShipFromStoreMilestoneStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackShipFromStoreMilestoneEngine) Price(item *FallbackShipFromStoreMilestone) float64 {
	current := item.WeightedValue()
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

func (f *FallbackShipFromStoreMilestoneEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackShipFromStoreMilestoneEngine) EvaluateAll(items []*FallbackShipFromStoreMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackShipFromStoreMilestoneEngine() *FallbackShipFromStoreMilestoneEngine {
	return &FallbackShipFromStoreMilestoneEngine{
		Steps: []FallbackShipFromStoreMilestoneStep{
			&RoundingFallbackShipFromStoreMilestoneAdjuster{Step: 5.0},
			&LabelFallbackShipFromStoreMilestoneAdjuster{Factors: map[string]float64{"north": 0.76}},
			&FallbackShipFromStoreMilestoneUnitPriceOffsetAdjuster{Weight: 1.63},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 29671.5,
	}
}

// FallbackShipFromStoreMilestoneReport totals of fallback ship from store milestones by label.
type FallbackShipFromStoreMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FallbackShipFromStoreMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FallbackShipFromStoreMilestoneReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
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

func BuildFallbackShipFromStoreMilestoneReport(title string, items []*FallbackShipFromStoreMilestone, clockValue clock.Clock) *FallbackShipFromStoreMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &FallbackShipFromStoreMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// FallbackShipFromStoreMilestoneDesk moves fallback ship from store milestones through their life cycle and
// keeps a journal of what it did.
type FallbackShipFromStoreMilestoneDesk struct {
	Store     FallbackShipFromStoreMilestoneStore
	Validator *FallbackShipFromStoreMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackShipFromStoreMilestoneEngine
}

func (f *FallbackShipFromStoreMilestoneDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackShipFromStoreMilestoneDesk) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback ship from store milestone %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackShipFromStoreMilestoneStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (f *FallbackShipFromStoreMilestoneDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback ship from store milestone %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackShipFromStoreMilestoneStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (f *FallbackShipFromStoreMilestoneDesk) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback ship from store milestone %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackShipFromStoreMilestoneDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewFallbackShipFromStoreMilestoneDesk(store FallbackShipFromStoreMilestoneStore, clockValue clock.Clock) *FallbackShipFromStoreMilestoneDesk {
	return &FallbackShipFromStoreMilestoneDesk{
		Store:     store,
		Validator: DefaultFallbackShipFromStoreMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackShipFromStoreMilestoneEngine(),
	}
}

// NormalizeFallbackShipFromStoreMilestoneCode puts a fallback ship from store milestone code in its canonical
// FSFSM- form.
func NormalizeFallbackShipFromStoreMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FSFSM-") {
		return clean
	}
	return fmt.Sprintf("FSFSM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FallbackShipFromStoreMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.32
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyFallbackShipFromStoreMilestone names the band a fallback ship from store milestone score falls in.
func ClassifyFallbackShipFromStoreMilestone(score float64) string {
	if score < 22.9 {
		return "medium"
	}
	if score < 30.3 {
		return "watch"
	}
	if score < 32.4 {
		return "minimal"
	}
	if score < 90.6 {
		return "low"
	}
	return "high"
}

func FallbackShipFromStoreMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
