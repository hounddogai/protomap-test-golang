package reservation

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

// RebateManifestStatus where a rebate manifest is in its life cycle.
type RebateManifestStatus string

const (
	RebateManifestStatusDraft     RebateManifestStatus = "draft"
	RebateManifestStatusPending   RebateManifestStatus = "pending"
	RebateManifestStatusActive    RebateManifestStatus = "active"
	RebateManifestStatusSuspended RebateManifestStatus = "suspended"
	RebateManifestStatusClosed    RebateManifestStatus = "closed"
)

// RebateManifest is one rebate manifest, with what the planners need to act on it.
type RebateManifest struct {
	Code      string
	Name      string
	UnitPrice float64
	Cost      float64
	Ratio     float64
	Notes     string
	Rate      float64
	Weight    float64
	Status    RebateManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateManifest) IsTerminal() bool {
	switch r.Status {
	case RebateManifestStatusClosed:
		return true
	}
	return false
}

func (r *RebateManifest) CanMoveTo(next RebateManifestStatus) bool {
	switch r.Status {
	case RebateManifestStatusDraft:
		return next == RebateManifestStatusSuspended || next == RebateManifestStatusClosed
	case RebateManifestStatusPending:
		return next == RebateManifestStatusActive || next == RebateManifestStatusSuspended
	case RebateManifestStatusActive:
		switch next {
		case RebateManifestStatusClosed:
			return true
		}
		return false
	case RebateManifestStatusSuspended:
		switch next {
		case RebateManifestStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (r *RebateManifest) MoveTo(next RebateManifestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate manifest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateManifest) Label() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Name)
}

func (r *RebateManifest) NetValue() float64 {
	return math.Round((r.Ratio+r.Weight)*100) / 100
}

func (r *RebateManifest) Copy() *RebateManifest {
	return &RebateManifest{
		Code:      r.Code,
		Name:      r.Name,
		UnitPrice: r.UnitPrice,
		Cost:      r.Cost,
		Ratio:     r.Ratio,
		Notes:     r.Notes,
		Rate:      r.Rate,
		Weight:    r.Weight,
		Status:    r.Status,
	}
}

func (r *RebateManifest) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRebateManifest starts a rebate manifest in status draft.
func NewRebateManifest(code string, name string) *RebateManifest {
	return &RebateManifest{
		Code:      code,
		Name:      name,
		UnitPrice: 0.0,
		Cost:      0.0,
		Ratio:     0.0,
		Notes:     "",
		Rate:      0.0,
		Weight:    0.0,
		Status:    RebateManifestStatusDraft,
	}
}

// RebateManifestRule is a rule a rebate manifest must pass. Check returns its problems, or none.
type RebateManifestRule interface {
	Check(item *RebateManifest) []string
}

type RebateManifestRequiredNameRule struct {
	Message string
}

var _ RebateManifestRule = (*RebateManifestRequiredNameRule)(nil)

func (r *RebateManifestRequiredNameRule) Check(item *RebateManifest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateManifestRequiredNotesRule struct {
	Message string
}

var _ RebateManifestRule = (*RebateManifestRequiredNotesRule)(nil)

func (r *RebateManifestRequiredNotesRule) Check(item *RebateManifest) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateManifestCodePrefixRule struct {
	Prefix string
}

var _ RebateManifestRule = (*RebateManifestCodePrefixRule)(nil)

func (r *RebateManifestCodePrefixRule) Check(item *RebateManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateManifestAllowedNameRule struct {
	Allowed []string
}

var _ RebateManifestRule = (*RebateManifestAllowedNameRule)(nil)

func (r *RebateManifestAllowedNameRule) Check(item *RebateManifest) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

// RebateManifestValidator runs every rule of a rebate manifest.
type RebateManifestValidator struct {
	Rules []RebateManifestRule
}

func (r *RebateManifestValidator) Validate(item *RebateManifest) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RebateManifestValidator) RequireValid(item *RebateManifest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateManifestValidator) ValidateAll(items []*RebateManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateManifestValidator() *RebateManifestValidator {
	return &RebateManifestValidator{
		Rules: []RebateManifestRule{
			&RebateManifestRequiredNameRule{Message: "rebate manifest needs this field"},
			&RebateManifestRequiredNotesRule{Message: "rebate manifest needs this field"},
			&RebateManifestCodePrefixRule{Prefix: "X"},
			&RebateManifestAllowedNameRule{Allowed: []string{}},
		},
	}
}

// RebateManifestStore keeps rebate manifests by code.
type RebateManifestStore interface {
	Find(code string) (*RebateManifest, bool)
	Save(item *RebateManifest)
	Remove(code string) bool
	List() []*RebateManifest
}

// MemoryRebateManifestStore keeps records in memory, in the order they were first saved.
type MemoryRebateManifestStore struct {
	Items map[string]*RebateManifest
	Order []string
}

var _ RebateManifestStore = (*MemoryRebateManifestStore)(nil)

func (m *MemoryRebateManifestStore) Find(code string) (*RebateManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateManifestStore) Save(item *RebateManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateManifestStore) Remove(code string) bool {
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

func (m *MemoryRebateManifestStore) List() []*RebateManifest {
	out := []*RebateManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateManifestStore() RebateManifestStore {
	return &MemoryRebateManifestStore{Items: map[string]*RebateManifest{}, Order: []string{}}
}

// CachedRebateManifestStore serves reads from a short-lived cache in front of another store.
type CachedRebateManifestStore struct {
	Inner  RebateManifestStore
	Cache  *cache.TTLCache[*RebateManifest]
	Hits   int
	Misses int
}

var _ RebateManifestStore = (*CachedRebateManifestStore)(nil)

func (c *CachedRebateManifestStore) Find(code string) (*RebateManifest, bool) {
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

func (c *CachedRebateManifestStore) Save(item *RebateManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateManifestStore) List() []*RebateManifest {
	return c.Inner.List()
}

func NewCachedRebateManifestStore(inner RebateManifestStore, ttl int, clockValue clock.Clock) RebateManifestStore {
	return &CachedRebateManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateManifestQuery selects rebate manifests. Empty fields match all.
type RebateManifestQuery struct {
	Name      string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (r *RebateManifestQuery) Matches(item *RebateManifest) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Weight < r.MinWeight {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateManifestQuery) Apply(items []*RebateManifest) []*RebateManifest {
	matched := collections.Filter(items, func(candidate *RebateManifest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateManifests(store RebateManifestStore, query *RebateManifestQuery) []*RebateManifest {
	return query.Apply(store.List())
}

// RebateManifestStep is one step of the rebate manifest calculation.
type RebateManifestStep interface {
	Describe() string
	Adjust(item *RebateManifest, value float64) float64
}

type RebateManifestUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ RebateManifestStep = (*RebateManifestUnitPriceOffsetAdjuster)(nil)

func (r *RebateManifestUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", r.Weight)
}

func (r *RebateManifestUnitPriceOffsetAdjuster) Adjust(item *RebateManifest, value float64) float64 {
	return value + item.UnitPrice*r.Weight
}

type TieredRebateManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateManifestStep = (*TieredRebateManifestAdjuster)(nil)

func (trma *TieredRebateManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trma.Bounds))
}

func (trma *TieredRebateManifestAdjuster) Adjust(item *RebateManifest, value float64) float64 {
	for index := range len(trma.Bounds) {
		if value <= trma.Bounds[index] && index < len(trma.Rates) {
			return value * trma.Rates[index]
		}
	}
	return value
}

type RoundingRebateManifestAdjuster struct {
	Step float64
}

var _ RebateManifestStep = (*RoundingRebateManifestAdjuster)(nil)

func (r *RoundingRebateManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRebateManifestAdjuster) Adjust(item *RebateManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// RebateManifestEngine runs the rebate manifest steps in order and keeps a trace of each.
type RebateManifestEngine struct {
	Steps   []RebateManifestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateManifestEngine) Compute(item *RebateManifest) float64 {
	current := item.NetValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RebateManifestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateManifestEngine) EvaluateAll(items []*RebateManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRebateManifestEngine() *RebateManifestEngine {
	return &RebateManifestEngine{
		Steps: []RebateManifestStep{
			&RebateManifestUnitPriceOffsetAdjuster{Weight: 0.61},
			&TieredRebateManifestAdjuster{
				Bounds: []float64{872.0, 1630.0, 7799.0},
				Rates:  []float64{0.97, 0.88, 1.0},
			},
			&RoundingRebateManifestAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 31747.7,
	}
}

// RebateManifestReport totals of rebate manifests by name.
type RebateManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateManifestReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRebateManifestReport(title string, items []*RebateManifest, clockValue clock.Clock) *RebateManifestReport {
	groups := collections.GroupBy(items, func(entry *RebateManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateManifest) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateManifestService moves rebate manifests through their life cycle and keeps a journal of what it did.
type RebateManifestService struct {
	Store     RebateManifestStore
	Validator *RebateManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateManifestEngine
}

func (r *RebateManifestService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateManifestService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate manifest %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateManifestStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RebateManifestService) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate manifest %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateManifestStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RebateManifestService) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate manifest %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateManifestService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRebateManifestService(store RebateManifestStore, clockValue clock.Clock) *RebateManifestService {
	return &RebateManifestService{
		Store:     store,
		Validator: DefaultRebateManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateManifestEngine(),
	}
}

// NormalizeRebateManifestCode puts a rebate manifest code in its canonical RM- form.
func NormalizeRebateManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RM-") {
		return clean
	}
	return fmt.Sprintf("RM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RebateManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.63
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
