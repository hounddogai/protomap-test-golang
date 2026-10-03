// Package bundle holds the regional cash drawer bundle records of storeops's cash drawer work, and the rules,
// stores, and calculations around them.
package bundle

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

// RegionalCashDrawerBundleStatus where a regional cash drawer bundle is in its life cycle.
type RegionalCashDrawerBundleStatus string

const (
	RegionalCashDrawerBundleStatusRequested RegionalCashDrawerBundleStatus = "requested"
	RegionalCashDrawerBundleStatusGranted   RegionalCashDrawerBundleStatus = "granted"
	RegionalCashDrawerBundleStatusRevoked   RegionalCashDrawerBundleStatus = "revoked"
	RegionalCashDrawerBundleStatusExpired   RegionalCashDrawerBundleStatus = "expired"
)

// RegionalCashDrawerBundle is a regional cash drawer bundle. Its code is unique within a tenant.
type RegionalCashDrawerBundle struct {
	Code         string
	Title        string
	EndsAt       int
	ExternalRef  string
	ReorderPoint int
	Capacity     int
	Status       RegionalCashDrawerBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCashDrawerBundle) IsTerminal() bool {
	switch r.Status {
	case RegionalCashDrawerBundleStatusExpired:
		return true
	}
	return false
}

func (r *RegionalCashDrawerBundle) CanMoveTo(next RegionalCashDrawerBundleStatus) bool {
	switch r.Status {
	case RegionalCashDrawerBundleStatusRequested:
		return next == RegionalCashDrawerBundleStatusRevoked
	case RegionalCashDrawerBundleStatusGranted:
		switch next {
		case RegionalCashDrawerBundleStatusExpired:
			return true
		}
		return false
	case RegionalCashDrawerBundleStatusRevoked:
		switch next {
		case RegionalCashDrawerBundleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCashDrawerBundle) MoveTo(next RegionalCashDrawerBundleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional cash drawer bundle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *RegionalCashDrawerBundle) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RegionalCashDrawerBundle) NetVolume() float64 {
	return math.Round((float64(r.Capacity)+float64(r.ReorderPoint))*100) / 100
}

func (r *RegionalCashDrawerBundle) Copy() *RegionalCashDrawerBundle {
	return &RegionalCashDrawerBundle{
		Code:         r.Code,
		Title:        r.Title,
		EndsAt:       r.EndsAt,
		ExternalRef:  r.ExternalRef,
		ReorderPoint: r.ReorderPoint,
		Capacity:     r.Capacity,
		Status:       r.Status,
	}
}

func (r *RegionalCashDrawerBundle) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRegionalCashDrawerBundle starts a regional cash drawer bundle in status requested.
func NewRegionalCashDrawerBundle(code string, title string) *RegionalCashDrawerBundle {
	return &RegionalCashDrawerBundle{
		Code:         code,
		Title:        title,
		EndsAt:       0,
		ExternalRef:  "",
		ReorderPoint: 0,
		Capacity:     0,
		Status:       RegionalCashDrawerBundleStatusRequested,
	}
}

// RegionalCashDrawerBundleRule is a rule a regional cash drawer bundle must pass. Check returns its problems,
// or none.
type RegionalCashDrawerBundleRule interface {
	Check(item *RegionalCashDrawerBundle) []string
}

type RegionalCashDrawerBundleRequiredCodeRule struct {
	Message string
}

var _ RegionalCashDrawerBundleRule = (*RegionalCashDrawerBundleRequiredCodeRule)(nil)

func (r *RegionalCashDrawerBundleRequiredCodeRule) Check(item *RegionalCashDrawerBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCashDrawerBundleTitleLengthRule struct {
	MaxLength int
}

var _ RegionalCashDrawerBundleRule = (*RegionalCashDrawerBundleTitleLengthRule)(nil)

func (r *RegionalCashDrawerBundleTitleLengthRule) Check(item *RegionalCashDrawerBundle) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCashDrawerBundleCodeLengthRule struct {
	MaxLength int
}

var _ RegionalCashDrawerBundleRule = (*RegionalCashDrawerBundleCodeLengthRule)(nil)

func (r *RegionalCashDrawerBundleCodeLengthRule) Check(item *RegionalCashDrawerBundle) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCashDrawerBundleReorderPointRangeRule struct {
	Min int
	Max int
}

var _ RegionalCashDrawerBundleRule = (*RegionalCashDrawerBundleReorderPointRangeRule)(nil)

func (r *RegionalCashDrawerBundleReorderPointRangeRule) Check(item *RegionalCashDrawerBundle) []string {
	value := item.ReorderPoint
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("reorder point %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalCashDrawerBundleCapacityRangeRule struct {
	Min int
	Max int
}

var _ RegionalCashDrawerBundleRule = (*RegionalCashDrawerBundleCapacityRangeRule)(nil)

func (r *RegionalCashDrawerBundleCapacityRangeRule) Check(item *RegionalCashDrawerBundle) []string {
	value := item.Capacity
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("capacity %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("capacity %v is above %v", value, r.Max))
	}
	return problems
}

// RegionalCashDrawerBundleValidator runs every rule of a regional cash drawer bundle.
type RegionalCashDrawerBundleValidator struct {
	Rules []RegionalCashDrawerBundleRule
}

func (r *RegionalCashDrawerBundleValidator) Validate(item *RegionalCashDrawerBundle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalCashDrawerBundleValidator) RequireValid(item *RegionalCashDrawerBundle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCashDrawerBundleValidator) ValidateAll(items []*RegionalCashDrawerBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCashDrawerBundleValidator() *RegionalCashDrawerBundleValidator {
	return &RegionalCashDrawerBundleValidator{
		Rules: []RegionalCashDrawerBundleRule{
			&RegionalCashDrawerBundleRequiredCodeRule{Message: "regional cash drawer bundle needs a value"},
			&RegionalCashDrawerBundleTitleLengthRule{MaxLength: 16},
			&RegionalCashDrawerBundleCodeLengthRule{MaxLength: 255},
			&RegionalCashDrawerBundleReorderPointRangeRule{Min: 16, Max: 80},
			&RegionalCashDrawerBundleCapacityRangeRule{Min: 32, Max: 255},
		},
	}
}

// RegionalCashDrawerBundleStore keeps regional cash drawer bundles by code.
type RegionalCashDrawerBundleStore interface {
	Find(code string) (*RegionalCashDrawerBundle, bool)
	Save(item *RegionalCashDrawerBundle)
	Remove(code string) bool
	List() []*RegionalCashDrawerBundle
}

// MemoryRegionalCashDrawerBundleStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCashDrawerBundleStore struct {
	Items map[string]*RegionalCashDrawerBundle
	Order []string
}

var _ RegionalCashDrawerBundleStore = (*MemoryRegionalCashDrawerBundleStore)(nil)

func (m *MemoryRegionalCashDrawerBundleStore) Find(code string) (*RegionalCashDrawerBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCashDrawerBundleStore) Save(item *RegionalCashDrawerBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCashDrawerBundleStore) Remove(code string) bool {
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

func (m *MemoryRegionalCashDrawerBundleStore) List() []*RegionalCashDrawerBundle {
	out := []*RegionalCashDrawerBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCashDrawerBundleStore() RegionalCashDrawerBundleStore {
	return &MemoryRegionalCashDrawerBundleStore{
		Items: map[string]*RegionalCashDrawerBundle{},
		Order: []string{},
	}
}

// CachedRegionalCashDrawerBundleStore serves reads from a short-lived cache in front of another store.
type CachedRegionalCashDrawerBundleStore struct {
	Inner  RegionalCashDrawerBundleStore
	Cache  *cache.TTLCache[*RegionalCashDrawerBundle]
	Hits   int
	Misses int
}

var _ RegionalCashDrawerBundleStore = (*CachedRegionalCashDrawerBundleStore)(nil)

func (c *CachedRegionalCashDrawerBundleStore) Find(code string) (*RegionalCashDrawerBundle, bool) {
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

func (c *CachedRegionalCashDrawerBundleStore) Save(item *RegionalCashDrawerBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCashDrawerBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCashDrawerBundleStore) List() []*RegionalCashDrawerBundle {
	return c.Inner.List()
}

func NewCachedRegionalCashDrawerBundleStore(inner RegionalCashDrawerBundleStore, ttl int, clockValue clock.Clock) RegionalCashDrawerBundleStore {
	return &CachedRegionalCashDrawerBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCashDrawerBundle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCashDrawerBundleQuery selects regional cash drawer bundles. Empty fields match all.
type RegionalCashDrawerBundleQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (r *RegionalCashDrawerBundleQuery) Matches(item *RegionalCashDrawerBundle) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.ReorderPoint < r.MinReorderPoint {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCashDrawerBundleQuery) Apply(items []*RegionalCashDrawerBundle) []*RegionalCashDrawerBundle {
	matched := collections.Filter(items, func(candidate *RegionalCashDrawerBundle) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCashDrawerBundles(store RegionalCashDrawerBundleStore, query *RegionalCashDrawerBundleQuery) []*RegionalCashDrawerBundle {
	return query.Apply(store.List())
}

// RegionalCashDrawerBundleModifier is one step of the regional cash drawer bundle calculation.
type RegionalCashDrawerBundleModifier interface {
	Describe() string
	Adjust(item *RegionalCashDrawerBundle, value float64) float64
}

type RoundingRegionalCashDrawerBundleAdjuster struct {
	Step float64
}

var _ RegionalCashDrawerBundleModifier = (*RoundingRegionalCashDrawerBundleAdjuster)(nil)

func (r *RoundingRegionalCashDrawerBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalCashDrawerBundleAdjuster) Adjust(item *RegionalCashDrawerBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRegionalCashDrawerBundleAdjuster struct {
	Percent float64
}

var _ RegionalCashDrawerBundleModifier = (*PercentRegionalCashDrawerBundleAdjuster)(nil)

func (p *PercentRegionalCashDrawerBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCashDrawerBundleAdjuster) Adjust(item *RegionalCashDrawerBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapRegionalCashDrawerBundleAdjuster struct {
	Cap float64
}

var _ RegionalCashDrawerBundleModifier = (*CapRegionalCashDrawerBundleAdjuster)(nil)

func (c *CapRegionalCashDrawerBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalCashDrawerBundleAdjuster) Adjust(item *RegionalCashDrawerBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRegionalCashDrawerBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RegionalCashDrawerBundleModifier = (*TieredRegionalCashDrawerBundleAdjuster)(nil)

func (trcdba *TieredRegionalCashDrawerBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trcdba.Bounds))
}

func (trcdba *TieredRegionalCashDrawerBundleAdjuster) Adjust(item *RegionalCashDrawerBundle, value float64) float64 {
	for index := range len(trcdba.Bounds) {
		if value <= trcdba.Bounds[index] && index < len(trcdba.Rates) {
			return value * trcdba.Rates[index]
		}
	}
	return value
}

type RegionalCashDrawerBundleEndsAtOffsetAdjuster struct {
	Weight float64
}

var _ RegionalCashDrawerBundleModifier = (*RegionalCashDrawerBundleEndsAtOffsetAdjuster)(nil)

func (r *RegionalCashDrawerBundleEndsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ends at times %v", r.Weight)
}

func (r *RegionalCashDrawerBundleEndsAtOffsetAdjuster) Adjust(item *RegionalCashDrawerBundle, value float64) float64 {
	return value + float64(item.EndsAt)*r.Weight
}

// RegionalCashDrawerBundleEngine runs the regional cash drawer bundle steps in order and keeps a trace of
// each.
type RegionalCashDrawerBundleEngine struct {
	Steps   []RegionalCashDrawerBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCashDrawerBundleEngine) Price(item *RegionalCashDrawerBundle) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalCashDrawerBundleEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCashDrawerBundleEngine) EvaluateAll(items []*RegionalCashDrawerBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRegionalCashDrawerBundleEngine() *RegionalCashDrawerBundleEngine {
	return &RegionalCashDrawerBundleEngine{
		Steps: []RegionalCashDrawerBundleModifier{
			&RoundingRegionalCashDrawerBundleAdjuster{Step: 0.05},
			&PercentRegionalCashDrawerBundleAdjuster{Percent: -12.3},
			&CapRegionalCashDrawerBundleAdjuster{Cap: 45527.0},
			&TieredRegionalCashDrawerBundleAdjuster{
				Bounds: []float64{176.0, 2396.0, 6752.0},
				Rates:  []float64{0.87, 1.14, 0.81},
			},
			&RegionalCashDrawerBundleEndsAtOffsetAdjuster{Weight: 0.63},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 12135.8,
	}
}

// RegionalCashDrawerBundleReport totals of regional cash drawer bundles by title.
type RegionalCashDrawerBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalCashDrawerBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalCashDrawerBundleReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRegionalCashDrawerBundleReport(title string, items []*RegionalCashDrawerBundle, clockValue clock.Clock) *RegionalCashDrawerBundleReport {
	groups := collections.GroupBy(items, func(entry *RegionalCashDrawerBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RegionalCashDrawerBundle) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RegionalCashDrawerBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalCashDrawerBundleWorkflow moves regional cash drawer bundles through their life cycle and keeps a
// journal of what it did.
type RegionalCashDrawerBundleWorkflow struct {
	Store     RegionalCashDrawerBundleStore
	Validator *RegionalCashDrawerBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalCashDrawerBundleEngine
}

func (r *RegionalCashDrawerBundleWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalCashDrawerBundleWorkflow) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional cash drawer bundle %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalCashDrawerBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (r *RegionalCashDrawerBundleWorkflow) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional cash drawer bundle %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalCashDrawerBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (r *RegionalCashDrawerBundleWorkflow) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional cash drawer bundle %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalCashDrawerBundleWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRegionalCashDrawerBundleWorkflow(store RegionalCashDrawerBundleStore, clockValue clock.Clock) *RegionalCashDrawerBundleWorkflow {
	return &RegionalCashDrawerBundleWorkflow{
		Store:     store,
		Validator: DefaultRegionalCashDrawerBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalCashDrawerBundleEngine(),
	}
}

// ClassifyRegionalCashDrawerBundle names the band a regional cash drawer bundle score falls in.
func ClassifyRegionalCashDrawerBundle(score float64) string {
	if score < 6.0 {
		return "ok"
	}
	if score < 60.6 {
		return "minimal"
	}
	return "critical"
}

func RegionalCashDrawerBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeRegionalCashDrawerBundleCode puts a regional cash drawer bundle code in its canonical RCDB- form.
func NormalizeRegionalCashDrawerBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCDB-") {
		return clean
	}
	return fmt.Sprintf("RCDB-%v", strings.ReplaceAll(clean, " ", "-"))
}

// RegionalCashDrawerBundleBudgetFit counts how many amounts fit in a budget of 75729.0, in order.
func RegionalCashDrawerBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75729.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
