package entry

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingListingQualityBundleStatus where a rolling listing quality bundle is in its life cycle.
type RollingListingQualityBundleStatus string

const (
	RollingListingQualityBundleStatusPlanned    RollingListingQualityBundleStatus = "planned"
	RollingListingQualityBundleStatusScheduled  RollingListingQualityBundleStatus = "scheduled"
	RollingListingQualityBundleStatusInProgress RollingListingQualityBundleStatus = "in_progress"
	RollingListingQualityBundleStatusCompleted  RollingListingQualityBundleStatus = "completed"
	RollingListingQualityBundleStatusCancelled  RollingListingQualityBundleStatus = "cancelled"
)

// RollingListingQualityBundle is one rolling listing quality bundle, with what the planners need to act on
// it.
type RollingListingQualityBundle struct {
	Code       string
	Label      string
	StartsAt   int
	Retries    int
	Attributes map[string]string
	Budget     float64
	Status     RollingListingQualityBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingListingQualityBundle) IsTerminal() bool {
	switch r.Status {
	case RollingListingQualityBundleStatusCancelled:
		return true
	}
	return false
}

func (r *RollingListingQualityBundle) CanMoveTo(next RollingListingQualityBundleStatus) bool {
	switch r.Status {
	case RollingListingQualityBundleStatusPlanned:
		switch next {
		case RollingListingQualityBundleStatusScheduled, RollingListingQualityBundleStatusInProgress:
			return true
		}
		return false
	case RollingListingQualityBundleStatusScheduled:
		switch next {
		case RollingListingQualityBundleStatusCompleted:
			return true
		}
		return false
	case RollingListingQualityBundleStatusInProgress:
		switch next {
		case RollingListingQualityBundleStatusCompleted, RollingListingQualityBundleStatusCancelled:
			return true
		}
		return false
	case RollingListingQualityBundleStatusCompleted:
		switch next {
		case RollingListingQualityBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RollingListingQualityBundle) MoveTo(next RollingListingQualityBundleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling listing quality bundle %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RollingListingQualityBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rolling listing quality bundle", r.Code)
}

func (r *RollingListingQualityBundle) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *RollingListingQualityBundle) AdjustedLoad() float64 {
	return math.Round((float64(r.StartsAt)+r.Budget)*100) / 100
}

func (r *RollingListingQualityBundle) Copy() *RollingListingQualityBundle {
	return &RollingListingQualityBundle{
		Code:       r.Code,
		Label:      r.Label,
		StartsAt:   r.StartsAt,
		Retries:    r.Retries,
		Attributes: r.Attributes,
		Budget:     r.Budget,
		Status:     r.Status,
	}
}

func (r *RollingListingQualityBundle) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRollingListingQualityBundle starts a rolling listing quality bundle in status planned.
func NewRollingListingQualityBundle(code string, label string) *RollingListingQualityBundle {
	return &RollingListingQualityBundle{
		Code:       code,
		Label:      label,
		StartsAt:   0,
		Retries:    0,
		Attributes: map[string]string{},
		Budget:     0.0,
		Status:     RollingListingQualityBundleStatusPlanned,
	}
}

// RollingListingQualityBundleRule is a rule a rolling listing quality bundle must pass. Check returns its
// problems, or none.
type RollingListingQualityBundleRule interface {
	Check(item *RollingListingQualityBundle) []string
}

type RollingListingQualityBundleStartsAtRangeRule struct {
	Min int
	Max int
}

var _ RollingListingQualityBundleRule = (*RollingListingQualityBundleStartsAtRangeRule)(nil)

func (r *RollingListingQualityBundleStartsAtRangeRule) Check(item *RollingListingQualityBundle) []string {
	value := item.StartsAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingListingQualityBundleRequiredCodeRule struct {
	Message string
}

var _ RollingListingQualityBundleRule = (*RollingListingQualityBundleRequiredCodeRule)(nil)

func (r *RollingListingQualityBundleRequiredCodeRule) Check(item *RollingListingQualityBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingListingQualityBundleRequiredLabelRule struct {
	Message string
}

var _ RollingListingQualityBundleRule = (*RollingListingQualityBundleRequiredLabelRule)(nil)

func (r *RollingListingQualityBundleRequiredLabelRule) Check(item *RollingListingQualityBundle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingListingQualityBundleValidator runs every rule of a rolling listing quality bundle.
type RollingListingQualityBundleValidator struct {
	Rules []RollingListingQualityBundleRule
}

func (r *RollingListingQualityBundleValidator) Validate(item *RollingListingQualityBundle) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingListingQualityBundleValidator) RequireValid(item *RollingListingQualityBundle) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingListingQualityBundleValidator) ValidateAll(items []*RollingListingQualityBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingListingQualityBundleValidator() *RollingListingQualityBundleValidator {
	return &RollingListingQualityBundleValidator{
		Rules: []RollingListingQualityBundleRule{
			&RollingListingQualityBundleStartsAtRangeRule{Min: 255, Max: 3600},
			&RollingListingQualityBundleRequiredCodeRule{
				Message: "rolling listing quality bundle needs a value",
			},
			&RollingListingQualityBundleRequiredLabelRule{
				Message: "rolling listing quality bundle needs an entry",
			},
		},
	}
}

// RollingListingQualityBundleStore keeps rolling listing quality bundles by code.
type RollingListingQualityBundleStore interface {
	Find(code string) (*RollingListingQualityBundle, bool)
	Save(item *RollingListingQualityBundle)
	Remove(code string) bool
	List() []*RollingListingQualityBundle
}

// MemoryRollingListingQualityBundleStore keeps records in memory, in the order they were first saved.
type MemoryRollingListingQualityBundleStore struct {
	Items map[string]*RollingListingQualityBundle
	Order []string
}

var _ RollingListingQualityBundleStore = (*MemoryRollingListingQualityBundleStore)(nil)

func (m *MemoryRollingListingQualityBundleStore) Find(code string) (*RollingListingQualityBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingListingQualityBundleStore) Save(item *RollingListingQualityBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingListingQualityBundleStore) Remove(code string) bool {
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

func (m *MemoryRollingListingQualityBundleStore) List() []*RollingListingQualityBundle {
	out := []*RollingListingQualityBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingListingQualityBundleStore() RollingListingQualityBundleStore {
	return &MemoryRollingListingQualityBundleStore{
		Items: map[string]*RollingListingQualityBundle{},
		Order: []string{},
	}
}

// CachedRollingListingQualityBundleStore serves reads from a short-lived cache in front of another store.
type CachedRollingListingQualityBundleStore struct {
	Inner  RollingListingQualityBundleStore
	Cache  *cache.TTLCache[*RollingListingQualityBundle]
	Hits   int
	Misses int
}

var _ RollingListingQualityBundleStore = (*CachedRollingListingQualityBundleStore)(nil)

func (c *CachedRollingListingQualityBundleStore) Find(code string) (*RollingListingQualityBundle, bool) {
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

func (c *CachedRollingListingQualityBundleStore) Save(item *RollingListingQualityBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingListingQualityBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingListingQualityBundleStore) List() []*RollingListingQualityBundle {
	return c.Inner.List()
}

func NewCachedRollingListingQualityBundleStore(inner RollingListingQualityBundleStore, ttl int, clockValue clock.Clock) RollingListingQualityBundleStore {
	return &CachedRollingListingQualityBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingListingQualityBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingListingQualityBundleQuery selects rolling listing quality bundles. Empty fields match all.
type RollingListingQualityBundleQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (r *RollingListingQualityBundleQuery) Matches(item *RollingListingQualityBundle) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Budget < r.MinBudget {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingListingQualityBundleQuery) Apply(items []*RollingListingQualityBundle) []*RollingListingQualityBundle {
	matched := collections.Filter(items, func(candidate *RollingListingQualityBundle) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingListingQualityBundles(store RollingListingQualityBundleStore, query *RollingListingQualityBundleQuery) []*RollingListingQualityBundle {
	return query.Apply(store.List())
}

// RollingListingQualityBundleAdjuster is one step of the rolling listing quality bundle calculation.
type RollingListingQualityBundleAdjuster interface {
	Describe() string
	Adjust(item *RollingListingQualityBundle, value float64) float64
}

type RoundingRollingListingQualityBundleAdjuster struct {
	Step float64
}

var _ RollingListingQualityBundleAdjuster = (*RoundingRollingListingQualityBundleAdjuster)(nil)

func (r *RoundingRollingListingQualityBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingListingQualityBundleAdjuster) Adjust(item *RollingListingQualityBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapRollingListingQualityBundleAdjuster struct {
	Cap float64
}

var _ RollingListingQualityBundleAdjuster = (*CapRollingListingQualityBundleAdjuster)(nil)

func (c *CapRollingListingQualityBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingListingQualityBundleAdjuster) Adjust(item *RollingListingQualityBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredRollingListingQualityBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingListingQualityBundleAdjuster = (*TieredRollingListingQualityBundleAdjuster)(nil)

func (trlqba *TieredRollingListingQualityBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trlqba.Bounds))
}

func (trlqba *TieredRollingListingQualityBundleAdjuster) Adjust(item *RollingListingQualityBundle, value float64) float64 {
	for index := range len(trlqba.Bounds) {
		if value <= trlqba.Bounds[index] && index < len(trlqba.Rates) {
			return value * trlqba.Rates[index]
		}
	}
	return value
}

type RollingListingQualityBundleRetriesOffsetAdjuster struct {
	Weight float64
}

var _ RollingListingQualityBundleAdjuster = (*RollingListingQualityBundleRetriesOffsetAdjuster)(nil)

func (r *RollingListingQualityBundleRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", r.Weight)
}

func (r *RollingListingQualityBundleRetriesOffsetAdjuster) Adjust(item *RollingListingQualityBundle, value float64) float64 {
	return value + float64(item.Retries)*r.Weight
}

type PercentRollingListingQualityBundleAdjuster struct {
	Percent float64
}

var _ RollingListingQualityBundleAdjuster = (*PercentRollingListingQualityBundleAdjuster)(nil)

func (p *PercentRollingListingQualityBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRollingListingQualityBundleAdjuster) Adjust(item *RollingListingQualityBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumRollingListingQualityBundleAdjuster struct {
	Minimum float64
}

var _ RollingListingQualityBundleAdjuster = (*MinimumRollingListingQualityBundleAdjuster)(nil)

func (m *MinimumRollingListingQualityBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingListingQualityBundleAdjuster) Adjust(item *RollingListingQualityBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// RollingListingQualityBundleEngine runs the rolling listing quality bundle steps in order and keeps a trace
// of each.
type RollingListingQualityBundleEngine struct {
	Steps   []RollingListingQualityBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingListingQualityBundleEngine) Price(item *RollingListingQualityBundle) float64 {
	current := item.AdjustedLoad()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingListingQualityBundleEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingListingQualityBundleEngine) EvaluateAll(items []*RollingListingQualityBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingListingQualityBundleEngine() *RollingListingQualityBundleEngine {
	return &RollingListingQualityBundleEngine{
		Steps: []RollingListingQualityBundleAdjuster{
			&RoundingRollingListingQualityBundleAdjuster{Step: 1.0},
			&CapRollingListingQualityBundleAdjuster{Cap: 15755.0},
			&TieredRollingListingQualityBundleAdjuster{
				Bounds: []float64{4707.0, 4877.0, 4906.0},
				Rates:  []float64{0.92, 1.12, 1.12},
			},
			&RollingListingQualityBundleRetriesOffsetAdjuster{Weight: 1.64},
			&PercentRollingListingQualityBundleAdjuster{Percent: 13.9},
			&MinimumRollingListingQualityBundleAdjuster{Minimum: 24.1},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 69989.7,
	}
}

// RollingListingQualityBundleReport totals of rolling listing quality bundles by label.
type RollingListingQualityBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingListingQualityBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingListingQualityBundleReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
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

func BuildRollingListingQualityBundleReport(title string, items []*RollingListingQualityBundle, clockValue clock.Clock) *RollingListingQualityBundleReport {
	groups := collections.GroupBy(items, func(entryValue *RollingListingQualityBundle) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *RollingListingQualityBundle) float64 { return entryValue.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingListingQualityBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingListingQualityBundleService moves rolling listing quality bundles through their life cycle and keeps
// a journal of what it did.
type RollingListingQualityBundleService struct {
	Store     RollingListingQualityBundleStore
	Validator *RollingListingQualityBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingListingQualityBundleEngine
}

func (r *RollingListingQualityBundleService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingListingQualityBundleService) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling listing quality bundle %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingListingQualityBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RollingListingQualityBundleService) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling listing quality bundle %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingListingQualityBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RollingListingQualityBundleService) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling listing quality bundle %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingListingQualityBundleService) Scan(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewRollingListingQualityBundleService(store RollingListingQualityBundleStore, clockValue clock.Clock) *RollingListingQualityBundleService {
	return &RollingListingQualityBundleService{
		Store:     store,
		Validator: DefaultRollingListingQualityBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingListingQualityBundleEngine(),
	}
}

// RollingListingQualityBundleBudgetFit counts how many amounts fit in a budget of 80499.0, in order.
func RollingListingQualityBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80499.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeRollingListingQualityBundle runs the default retry policy against a probe that succeeds late.
func ProbeRollingListingQualityBundle() int {
	policy := retry.DefaultPolicy("rolling-listing-quality-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
