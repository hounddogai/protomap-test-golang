package recorditem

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

// RangeReviewCheckpointStatus where a range review checkpoint is in its life cycle.
type RangeReviewCheckpointStatus string

const (
	RangeReviewCheckpointStatusOpen     RangeReviewCheckpointStatus = "open"
	RangeReviewCheckpointStatusInReview RangeReviewCheckpointStatus = "in_review"
	RangeReviewCheckpointStatusResolved RangeReviewCheckpointStatus = "resolved"
	RangeReviewCheckpointStatusReopened RangeReviewCheckpointStatus = "reopened"
	RangeReviewCheckpointStatusArchived RangeReviewCheckpointStatus = "archived"
)

// RangeReviewCheckpoint is the record of a range review checkpoint and its current status.
type RangeReviewCheckpoint struct {
	Code   string
	Label  string
	Cost   float64
	Weight float64
	Budget float64
	Status RangeReviewCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewCheckpoint) IsTerminal() bool {
	switch r.Status {
	case RangeReviewCheckpointStatusArchived:
		return true
	}
	return false
}

func (r *RangeReviewCheckpoint) CanMoveTo(next RangeReviewCheckpointStatus) bool {
	switch r.Status {
	case RangeReviewCheckpointStatusOpen:
		switch next {
		case RangeReviewCheckpointStatusReopened:
			return true
		}
		return false
	case RangeReviewCheckpointStatusInReview:
		switch next {
		case RangeReviewCheckpointStatusReopened, RangeReviewCheckpointStatusArchived:
			return true
		}
		return false
	case RangeReviewCheckpointStatusResolved:
		return next == RangeReviewCheckpointStatusReopened || next == RangeReviewCheckpointStatusArchived
	case RangeReviewCheckpointStatusReopened:
		return next == RangeReviewCheckpointStatusArchived
	}
	return false
}

func (r *RangeReviewCheckpoint) MoveTo(next RangeReviewCheckpointStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review checkpoint %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RangeReviewCheckpoint) AdjustedExposure() float64 {
	return math.Round((r.Weight+r.Budget)*100) / 100
}

func (r *RangeReviewCheckpoint) Copy() *RangeReviewCheckpoint {
	return &RangeReviewCheckpoint{
		Code:   r.Code,
		Label:  r.Label,
		Cost:   r.Cost,
		Weight: r.Weight,
		Budget: r.Budget,
		Status: r.Status,
	}
}

func (r *RangeReviewCheckpoint) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRangeReviewCheckpoint starts a range review checkpoint in status open.
func NewRangeReviewCheckpoint(code string, label string) *RangeReviewCheckpoint {
	return &RangeReviewCheckpoint{
		Code:   code,
		Label:  label,
		Cost:   0.0,
		Weight: 0.0,
		Budget: 0.0,
		Status: RangeReviewCheckpointStatusOpen,
	}
}

// RangeReviewCheckpointRule is a rule a range review checkpoint must pass. Check returns its problems, or
// none.
type RangeReviewCheckpointRule interface {
	Check(item *RangeReviewCheckpoint) []string
}

type RangeReviewCheckpointAllowedLabelRule struct {
	Allowed []string
}

var _ RangeReviewCheckpointRule = (*RangeReviewCheckpointAllowedLabelRule)(nil)

func (r *RangeReviewCheckpointAllowedLabelRule) Check(item *RangeReviewCheckpoint) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type RangeReviewCheckpointCodePrefixRule struct {
	Prefix string
}

var _ RangeReviewCheckpointRule = (*RangeReviewCheckpointCodePrefixRule)(nil)

func (r *RangeReviewCheckpointCodePrefixRule) Check(item *RangeReviewCheckpoint) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RangeReviewCheckpointRequiredCodeRule struct {
	Message string
}

var _ RangeReviewCheckpointRule = (*RangeReviewCheckpointRequiredCodeRule)(nil)

func (r *RangeReviewCheckpointRequiredCodeRule) Check(item *RangeReviewCheckpoint) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewCheckpointValidator runs every rule of a range review checkpoint.
type RangeReviewCheckpointValidator struct {
	Rules []RangeReviewCheckpointRule
}

func (r *RangeReviewCheckpointValidator) Validate(item *RangeReviewCheckpoint) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RangeReviewCheckpointValidator) RequireValid(item *RangeReviewCheckpoint) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewCheckpointValidator) ValidateAll(items []*RangeReviewCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewCheckpointValidator() *RangeReviewCheckpointValidator {
	return &RangeReviewCheckpointValidator{
		Rules: []RangeReviewCheckpointRule{
			&RangeReviewCheckpointAllowedLabelRule{Allowed: []string{"legacy"}},
			&RangeReviewCheckpointCodePrefixRule{Prefix: "Q"},
			&RangeReviewCheckpointRequiredCodeRule{Message: "range review checkpoint needs this field"},
		},
	}
}

// RangeReviewCheckpointStore keeps range review checkpoints by code.
type RangeReviewCheckpointStore interface {
	Find(code string) (*RangeReviewCheckpoint, bool)
	Save(item *RangeReviewCheckpoint)
	Remove(code string) bool
	List() []*RangeReviewCheckpoint
}

// MemoryRangeReviewCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewCheckpointStore struct {
	Items map[string]*RangeReviewCheckpoint
	Order []string
}

var _ RangeReviewCheckpointStore = (*MemoryRangeReviewCheckpointStore)(nil)

func (m *MemoryRangeReviewCheckpointStore) Find(code string) (*RangeReviewCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewCheckpointStore) Save(item *RangeReviewCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewCheckpointStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewCheckpointStore) List() []*RangeReviewCheckpoint {
	out := []*RangeReviewCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewCheckpointStore() RangeReviewCheckpointStore {
	return &MemoryRangeReviewCheckpointStore{Items: map[string]*RangeReviewCheckpoint{}, Order: []string{}}
}

// CachedRangeReviewCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewCheckpointStore struct {
	Inner  RangeReviewCheckpointStore
	Cache  *cache.TTLCache[*RangeReviewCheckpoint]
	Hits   int
	Misses int
}

var _ RangeReviewCheckpointStore = (*CachedRangeReviewCheckpointStore)(nil)

func (c *CachedRangeReviewCheckpointStore) Find(code string) (*RangeReviewCheckpoint, bool) {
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

func (c *CachedRangeReviewCheckpointStore) Save(item *RangeReviewCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewCheckpointStore) List() []*RangeReviewCheckpoint {
	return c.Inner.List()
}

func NewCachedRangeReviewCheckpointStore(inner RangeReviewCheckpointStore, ttl int, clockValue clock.Clock) RangeReviewCheckpointStore {
	return &CachedRangeReviewCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewCheckpoint](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewCheckpointQuery selects range review checkpoints. Empty fields match all.
type RangeReviewCheckpointQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (r *RangeReviewCheckpointQuery) Matches(item *RangeReviewCheckpoint) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Cost < r.MinCost {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewCheckpointQuery) Apply(items []*RangeReviewCheckpoint) []*RangeReviewCheckpoint {
	matched := collections.Filter(items, func(candidate *RangeReviewCheckpoint) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewCheckpoints(store RangeReviewCheckpointStore, query *RangeReviewCheckpointQuery) []*RangeReviewCheckpoint {
	return query.Apply(store.List())
}

// RangeReviewCheckpointStep is one step of the range review checkpoint calculation.
type RangeReviewCheckpointStep interface {
	Describe() string
	Adjust(item *RangeReviewCheckpoint, value float64) float64
}

type TieredRangeReviewCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RangeReviewCheckpointStep = (*TieredRangeReviewCheckpointAdjuster)(nil)

func (trrca *TieredRangeReviewCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trrca.Bounds))
}

func (trrca *TieredRangeReviewCheckpointAdjuster) Adjust(item *RangeReviewCheckpoint, value float64) float64 {
	for index := range len(trrca.Bounds) {
		if value <= trrca.Bounds[index] && index < len(trrca.Rates) {
			return value * trrca.Rates[index]
		}
	}
	return value
}

type RoundingRangeReviewCheckpointAdjuster struct {
	Step float64
}

var _ RangeReviewCheckpointStep = (*RoundingRangeReviewCheckpointAdjuster)(nil)

func (r *RoundingRangeReviewCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewCheckpointAdjuster) Adjust(item *RangeReviewCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type RangeReviewCheckpointCostOffsetAdjuster struct {
	Weight float64
}

var _ RangeReviewCheckpointStep = (*RangeReviewCheckpointCostOffsetAdjuster)(nil)

func (r *RangeReviewCheckpointCostOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus cost times %v", r.Weight)
}

func (r *RangeReviewCheckpointCostOffsetAdjuster) Adjust(item *RangeReviewCheckpoint, value float64) float64 {
	return value + item.Cost*r.Weight
}

// RangeReviewCheckpointEngine runs the range review checkpoint steps in order and keeps a trace of each.
type RangeReviewCheckpointEngine struct {
	Steps   []RangeReviewCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewCheckpointEngine) Price(item *RangeReviewCheckpoint) float64 {
	current := item.AdjustedExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RangeReviewCheckpointEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewCheckpointEngine) EvaluateAll(items []*RangeReviewCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRangeReviewCheckpointEngine() *RangeReviewCheckpointEngine {
	return &RangeReviewCheckpointEngine{
		Steps: []RangeReviewCheckpointStep{
			&TieredRangeReviewCheckpointAdjuster{
				Bounds: []float64{1209.0, 8061.0},
				Rates:  []float64{0.99, 1.06},
			},
			&RoundingRangeReviewCheckpointAdjuster{Step: 0.05},
			&RangeReviewCheckpointCostOffsetAdjuster{Weight: 1.11},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 76345.7,
	}
}

// RangeReviewCheckpointView how screens and exports show a range review checkpoint.
type RangeReviewCheckpointView struct {
	CodeText    string
	Label       string
	Cost        string
	Weight      string
	Budget      string
	StatusLabel string
}

func ToRangeReviewCheckpointView(item *RangeReviewCheckpoint) *RangeReviewCheckpointView {
	return &RangeReviewCheckpointView{
		CodeText:    text.Truncate(item.Code, 80),
		Label:       item.Label,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewCheckpointViews(items []*RangeReviewCheckpoint) []*RangeReviewCheckpointView {
	views := []*RangeReviewCheckpointView{}
	for _, item := range items {
		views = append(views, ToRangeReviewCheckpointView(item))
	}
	return views
}

func SumRangeReviewCheckpointView(view *RangeReviewCheckpointView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedCost + parsedWeight + parsedBudget, nil
}

// RangeReviewCheckpointReport totals of range review checkpoints by label.
type RangeReviewCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewCheckpointReport) Render() string {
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

func BuildRangeReviewCheckpointReport(title string, items []*RangeReviewCheckpoint, clockValue clock.Clock) *RangeReviewCheckpointReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &RangeReviewCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func RangeReviewCheckpointWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.95
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RangeReviewCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
