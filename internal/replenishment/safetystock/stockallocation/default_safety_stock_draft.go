package stockallocation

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

// DefaultSafetyStockDraftStatus where a default safety stock draft is in its life cycle.
type DefaultSafetyStockDraftStatus string

const (
	DefaultSafetyStockDraftStatusDraft     DefaultSafetyStockDraftStatus = "draft"
	DefaultSafetyStockDraftStatusPending   DefaultSafetyStockDraftStatus = "pending"
	DefaultSafetyStockDraftStatusActive    DefaultSafetyStockDraftStatus = "active"
	DefaultSafetyStockDraftStatusSuspended DefaultSafetyStockDraftStatus = "suspended"
	DefaultSafetyStockDraftStatusClosed    DefaultSafetyStockDraftStatus = "closed"
)

// DefaultSafetyStockDraft is the record of a default safety stock draft and its current status.
type DefaultSafetyStockDraft struct {
	Code         string
	Name         string
	Brand        string
	Unit         string
	Limit        int
	Ceiling      float64
	DiscountRate float64
	Status       DefaultSafetyStockDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultSafetyStockDraft) IsTerminal() bool {
	switch d.Status {
	case DefaultSafetyStockDraftStatusClosed:
		return true
	}
	return false
}

func (d *DefaultSafetyStockDraft) CanMoveTo(next DefaultSafetyStockDraftStatus) bool {
	switch d.Status {
	case DefaultSafetyStockDraftStatusDraft:
		return next == DefaultSafetyStockDraftStatusPending || next == DefaultSafetyStockDraftStatusClosed
	case DefaultSafetyStockDraftStatusPending:
		return next == DefaultSafetyStockDraftStatusActive
	case DefaultSafetyStockDraftStatusActive:
		switch next {
		case DefaultSafetyStockDraftStatusSuspended, DefaultSafetyStockDraftStatusClosed:
			return true
		}
		return false
	case DefaultSafetyStockDraftStatusSuspended:
		return next == DefaultSafetyStockDraftStatusClosed
	}
	return false
}

func (d *DefaultSafetyStockDraft) MoveTo(next DefaultSafetyStockDraftStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default safety stock draft %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultSafetyStockDraft) Label() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Name)
}

func (d *DefaultSafetyStockDraft) WeightedValue() float64 {
	return math.Round((float64(d.Limit)+d.Ceiling)*100) / 100
}

func (d *DefaultSafetyStockDraft) Copy() *DefaultSafetyStockDraft {
	return &DefaultSafetyStockDraft{
		Code:         d.Code,
		Name:         d.Name,
		Brand:        d.Brand,
		Unit:         d.Unit,
		Limit:        d.Limit,
		Ceiling:      d.Ceiling,
		DiscountRate: d.DiscountRate,
		Status:       d.Status,
	}
}

func (d *DefaultSafetyStockDraft) GroupKey() string {
	return text.Normalize(d.Unit)
}

// NewDefaultSafetyStockDraft starts a default safety stock draft in status draft.
func NewDefaultSafetyStockDraft(code string, name string) *DefaultSafetyStockDraft {
	return &DefaultSafetyStockDraft{
		Code:         code,
		Name:         name,
		Brand:        "",
		Unit:         "",
		Limit:        0,
		Ceiling:      0.0,
		DiscountRate: 0.0,
		Status:       DefaultSafetyStockDraftStatusDraft,
	}
}

// DefaultSafetyStockDraftRule is a rule a default safety stock draft must pass. Check returns its problems,
// or none.
type DefaultSafetyStockDraftRule interface {
	Check(item *DefaultSafetyStockDraft) []string
}

type DefaultSafetyStockDraftCodeLengthRule struct {
	MaxLength int
}

var _ DefaultSafetyStockDraftRule = (*DefaultSafetyStockDraftCodeLengthRule)(nil)

func (d *DefaultSafetyStockDraftCodeLengthRule) Check(item *DefaultSafetyStockDraft) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultSafetyStockDraftRequiredNameRule struct {
	Message string
}

var _ DefaultSafetyStockDraftRule = (*DefaultSafetyStockDraftRequiredNameRule)(nil)

func (d *DefaultSafetyStockDraftRequiredNameRule) Check(item *DefaultSafetyStockDraft) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DefaultSafetyStockDraftDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultSafetyStockDraftRule = (*DefaultSafetyStockDraftDiscountRateRangeRule)(nil)

func (d *DefaultSafetyStockDraftDiscountRateRangeRule) Check(item *DefaultSafetyStockDraft) []string {
	value := item.DiscountRate
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DefaultSafetyStockDraftCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ DefaultSafetyStockDraftRule = (*DefaultSafetyStockDraftCeilingRangeRule)(nil)

func (d *DefaultSafetyStockDraftCeilingRangeRule) Check(item *DefaultSafetyStockDraft) []string {
	value := item.Ceiling
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("ceiling %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DefaultSafetyStockDraftValidator runs every rule of a default safety stock draft.
type DefaultSafetyStockDraftValidator struct {
	Rules []DefaultSafetyStockDraftRule
}

func (d *DefaultSafetyStockDraftValidator) Validate(item *DefaultSafetyStockDraft) []string {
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

func (d *DefaultSafetyStockDraftValidator) RequireValid(item *DefaultSafetyStockDraft) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultSafetyStockDraftValidator) ValidateAll(items []*DefaultSafetyStockDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultSafetyStockDraftValidator() *DefaultSafetyStockDraftValidator {
	return &DefaultSafetyStockDraftValidator{
		Rules: []DefaultSafetyStockDraftRule{
			&DefaultSafetyStockDraftCodeLengthRule{MaxLength: 3600},
			&DefaultSafetyStockDraftRequiredNameRule{Message: "default safety stock draft needs this field"},
			&DefaultSafetyStockDraftDiscountRateRangeRule{Min: 7.0, Max: 2661.4},
			&DefaultSafetyStockDraftCeilingRangeRule{Min: 8.5, Max: 3293.3},
		},
	}
}

// DefaultSafetyStockDraftStore keeps default safety stock drafts by code.
type DefaultSafetyStockDraftStore interface {
	Find(code string) (*DefaultSafetyStockDraft, bool)
	Save(item *DefaultSafetyStockDraft)
	Remove(code string) bool
	List() []*DefaultSafetyStockDraft
}

// MemoryDefaultSafetyStockDraftStore keeps records in memory, in the order they were first saved.
type MemoryDefaultSafetyStockDraftStore struct {
	Items map[string]*DefaultSafetyStockDraft
	Order []string
}

var _ DefaultSafetyStockDraftStore = (*MemoryDefaultSafetyStockDraftStore)(nil)

func (m *MemoryDefaultSafetyStockDraftStore) Find(code string) (*DefaultSafetyStockDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultSafetyStockDraftStore) Save(item *DefaultSafetyStockDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultSafetyStockDraftStore) Remove(code string) bool {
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

func (m *MemoryDefaultSafetyStockDraftStore) List() []*DefaultSafetyStockDraft {
	out := []*DefaultSafetyStockDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultSafetyStockDraftStore() DefaultSafetyStockDraftStore {
	return &MemoryDefaultSafetyStockDraftStore{Items: map[string]*DefaultSafetyStockDraft{}, Order: []string{}}
}

// CachedDefaultSafetyStockDraftStore serves reads from a short-lived cache in front of another store.
type CachedDefaultSafetyStockDraftStore struct {
	Inner  DefaultSafetyStockDraftStore
	Cache  *cache.TTLCache[*DefaultSafetyStockDraft]
	Hits   int
	Misses int
}

var _ DefaultSafetyStockDraftStore = (*CachedDefaultSafetyStockDraftStore)(nil)

func (c *CachedDefaultSafetyStockDraftStore) Find(code string) (*DefaultSafetyStockDraft, bool) {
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

func (c *CachedDefaultSafetyStockDraftStore) Save(item *DefaultSafetyStockDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultSafetyStockDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultSafetyStockDraftStore) List() []*DefaultSafetyStockDraft {
	return c.Inner.List()
}

func NewCachedDefaultSafetyStockDraftStore(inner DefaultSafetyStockDraftStore, ttl int, clockValue clock.Clock) DefaultSafetyStockDraftStore {
	return &CachedDefaultSafetyStockDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultSafetyStockDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultSafetyStockDraftQuery selects default safety stock drafts. Empty fields match all.
type DefaultSafetyStockDraftQuery struct {
	Unit     string
	MinLimit int
	Statuses []string
	Limit    int
}

func (d *DefaultSafetyStockDraftQuery) Matches(item *DefaultSafetyStockDraft) bool {
	if d.Unit != "" && text.Normalize(item.Unit) != text.Normalize(d.Unit) {
		return false
	}
	if item.Limit < d.MinLimit {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultSafetyStockDraftQuery) Apply(items []*DefaultSafetyStockDraft) []*DefaultSafetyStockDraft {
	matched := collections.Filter(items, func(candidate *DefaultSafetyStockDraft) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultSafetyStockDrafts(store DefaultSafetyStockDraftStore, query *DefaultSafetyStockDraftQuery) []*DefaultSafetyStockDraft {
	return query.Apply(store.List())
}

// DefaultSafetyStockDraftAdjuster is one step of the default safety stock draft calculation.
type DefaultSafetyStockDraftAdjuster interface {
	Describe() string
	Adjust(item *DefaultSafetyStockDraft, value float64) float64
}

type FlaggedDefaultSafetyStockDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DefaultSafetyStockDraftAdjuster = (*FlaggedDefaultSafetyStockDraftAdjuster)(nil)

func (f *FlaggedDefaultSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDefaultSafetyStockDraftAdjuster) Adjust(item *DefaultSafetyStockDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type DefaultSafetyStockDraftLimitOffsetAdjuster struct {
	Weight float64
}

var _ DefaultSafetyStockDraftAdjuster = (*DefaultSafetyStockDraftLimitOffsetAdjuster)(nil)

func (d *DefaultSafetyStockDraftLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", d.Weight)
}

func (d *DefaultSafetyStockDraftLimitOffsetAdjuster) Adjust(item *DefaultSafetyStockDraft, value float64) float64 {
	return value + float64(item.Limit)*d.Weight
}

type UnitDefaultSafetyStockDraftAdjuster struct {
	Factors map[string]float64
}

var _ DefaultSafetyStockDraftAdjuster = (*UnitDefaultSafetyStockDraftAdjuster)(nil)

func (u *UnitDefaultSafetyStockDraftAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitDefaultSafetyStockDraftAdjuster) Adjust(item *DefaultSafetyStockDraft, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredDefaultSafetyStockDraftAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultSafetyStockDraftAdjuster = (*TieredDefaultSafetyStockDraftAdjuster)(nil)

func (tdssda *TieredDefaultSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdssda.Bounds))
}

func (tdssda *TieredDefaultSafetyStockDraftAdjuster) Adjust(item *DefaultSafetyStockDraft, value float64) float64 {
	for index := range len(tdssda.Bounds) {
		if value <= tdssda.Bounds[index] && index < len(tdssda.Rates) {
			return value * tdssda.Rates[index]
		}
	}
	return value
}

type PercentDefaultSafetyStockDraftAdjuster struct {
	Percent float64
}

var _ DefaultSafetyStockDraftAdjuster = (*PercentDefaultSafetyStockDraftAdjuster)(nil)

func (p *PercentDefaultSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultSafetyStockDraftAdjuster) Adjust(item *DefaultSafetyStockDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapDefaultSafetyStockDraftAdjuster struct {
	Cap float64
}

var _ DefaultSafetyStockDraftAdjuster = (*CapDefaultSafetyStockDraftAdjuster)(nil)

func (c *CapDefaultSafetyStockDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultSafetyStockDraftAdjuster) Adjust(item *DefaultSafetyStockDraft, value float64) float64 {
	return min(value, c.Cap)
}

// DefaultSafetyStockDraftEngine runs the default safety stock draft steps in order and keeps a trace of each.
type DefaultSafetyStockDraftEngine struct {
	Steps   []DefaultSafetyStockDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultSafetyStockDraftEngine) Run(item *DefaultSafetyStockDraft) float64 {
	current := item.WeightedValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DefaultSafetyStockDraftEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultSafetyStockDraftEngine) EvaluateAll(items []*DefaultSafetyStockDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Run(item)
	}
	return results
}

func DefaultDefaultSafetyStockDraftEngine(flagsValue *flags.Registry) *DefaultSafetyStockDraftEngine {
	return &DefaultSafetyStockDraftEngine{
		Steps: []DefaultSafetyStockDraftAdjuster{
			&FlaggedDefaultSafetyStockDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "default-safety-stock-draft-fallback",
				Percent: 3.7,
			},
			&DefaultSafetyStockDraftLimitOffsetAdjuster{Weight: 0.36},
			&UnitDefaultSafetyStockDraftAdjuster{
				Factors: map[string]float64{"central": 1.2, "north": 1.19, "west": 1.18},
			},
			&TieredDefaultSafetyStockDraftAdjuster{
				Bounds: []float64{2042.0, 9915.0},
				Rates:  []float64{1.17, 0.81},
			},
			&PercentDefaultSafetyStockDraftAdjuster{Percent: 7.1},
			&CapDefaultSafetyStockDraftAdjuster{Cap: 22335.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 46974.8,
	}
}

// DefaultSafetyStockDraftReport totals of default safety stock drafts by unit.
type DefaultSafetyStockDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultSafetyStockDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultSafetyStockDraftReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"unit", "count", "total", "share"})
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

func BuildDefaultSafetyStockDraftReport(title string, items []*DefaultSafetyStockDraft, clockValue clock.Clock) *DefaultSafetyStockDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &DefaultSafetyStockDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultSafetyStockDraftCoordinator moves default safety stock drafts through their life cycle and keeps a
// journal of what it did.
type DefaultSafetyStockDraftCoordinator struct {
	Store     DefaultSafetyStockDraftStore
	Validator *DefaultSafetyStockDraftValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DefaultSafetyStockDraftEngine
}

func (d *DefaultSafetyStockDraftCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultSafetyStockDraftCoordinator) Start(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default safety stock draft %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultSafetyStockDraftStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (d *DefaultSafetyStockDraftCoordinator) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default safety stock draft %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultSafetyStockDraftStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (d *DefaultSafetyStockDraftCoordinator) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("default safety stock draft %v not found", code)
	}
	result := d.Engine.Run(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DefaultSafetyStockDraftCoordinator) Sweep(cutoff int) int {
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

func NewDefaultSafetyStockDraftCoordinator(store DefaultSafetyStockDraftStore, clockValue clock.Clock, flagsValue *flags.Registry) *DefaultSafetyStockDraftCoordinator {
	return &DefaultSafetyStockDraftCoordinator{
		Store:     store,
		Validator: DefaultDefaultSafetyStockDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDefaultSafetyStockDraftEngine(flagsValue),
	}
}

func DefaultSafetyStockDraftBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeDefaultSafetyStockDraftCode puts a default safety stock draft code in its canonical DSSD- form.
func NormalizeDefaultSafetyStockDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DSSD-") {
		return clean
	}
	return fmt.Sprintf("DSSD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyDefaultSafetyStockDraft names the band a default safety stock draft score falls in.
func ClassifyDefaultSafetyStockDraft(score float64) string {
	if score < 13.0 {
		return "ok"
	}
	if score < 36.9 {
		return "high"
	}
	if score < 73.2 {
		return "watch"
	}
	if score < 89.2 {
		return "minimal"
	}
	return "medium"
}

// DefaultSafetyStockDraftBudgetFit counts how many amounts fit in a budget of 17984.0, in order.
func DefaultSafetyStockDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 17984.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
