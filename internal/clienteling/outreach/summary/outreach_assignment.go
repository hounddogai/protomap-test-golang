package summary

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

// OutreachAssignmentStatus where a outreach assignment is in its life cycle.
type OutreachAssignmentStatus string

const (
	OutreachAssignmentStatusRequested OutreachAssignmentStatus = "requested"
	OutreachAssignmentStatusGranted   OutreachAssignmentStatus = "granted"
	OutreachAssignmentStatusRevoked   OutreachAssignmentStatus = "revoked"
	OutreachAssignmentStatusExpired   OutreachAssignmentStatus = "expired"
)

// OutreachAssignment is a outreach assignment as the outreach team keeps it.
type OutreachAssignment struct {
	Code            string
	Title           string
	StartsAt        int
	Tags            []string
	Segment         string
	DurationMinutes int
	ReorderPoint    int
	Status          OutreachAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachAssignment) IsTerminal() bool {
	switch o.Status {
	case OutreachAssignmentStatusExpired:
		return true
	}
	return false
}

func (o *OutreachAssignment) CanMoveTo(next OutreachAssignmentStatus) bool {
	switch o.Status {
	case OutreachAssignmentStatusRequested:
		switch next {
		case OutreachAssignmentStatusRevoked:
			return true
		}
		return false
	case OutreachAssignmentStatusGranted:
		return next == OutreachAssignmentStatusRevoked || next == OutreachAssignmentStatusExpired
	case OutreachAssignmentStatusRevoked:
		switch next {
		case OutreachAssignmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachAssignment) MoveTo(next OutreachAssignmentStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach assignment %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.StartsAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachAssignment) Label() string {
	return fmt.Sprintf("%v %v", "outreach assignment", o.Code)
}

func (o *OutreachAssignment) HasTag(tag string) bool {
	for _, candidate := range o.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (o *OutreachAssignment) ProjectedLoad() float64 {
	return math.Round(float64(o.DurationMinutes)*float64(o.ReorderPoint)*100) / 100
}

func (o *OutreachAssignment) Copy() *OutreachAssignment {
	return &OutreachAssignment{
		Code:            o.Code,
		Title:           o.Title,
		StartsAt:        o.StartsAt,
		Tags:            o.Tags,
		Segment:         o.Segment,
		DurationMinutes: o.DurationMinutes,
		ReorderPoint:    o.ReorderPoint,
		Status:          o.Status,
	}
}

func (o *OutreachAssignment) GroupKey() string {
	return text.Normalize(o.Segment)
}

// NewOutreachAssignment starts a outreach assignment in status requested.
func NewOutreachAssignment(code string, title string) *OutreachAssignment {
	return &OutreachAssignment{
		Code:            code,
		Title:           title,
		StartsAt:        0,
		Tags:            []string{},
		Segment:         "",
		DurationMinutes: 0,
		ReorderPoint:    0,
		Status:          OutreachAssignmentStatusRequested,
	}
}

// OutreachAssignmentRule is a rule a outreach assignment must pass. Check returns its problems, or none.
type OutreachAssignmentRule interface {
	Check(item *OutreachAssignment) []string
}

type OutreachAssignmentRequiredSegmentRule struct {
	Message string
}

var _ OutreachAssignmentRule = (*OutreachAssignmentRequiredSegmentRule)(nil)

func (o *OutreachAssignmentRequiredSegmentRule) Check(item *OutreachAssignment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachAssignmentReorderPointRangeRule struct {
	Min int
	Max int
}

var _ OutreachAssignmentRule = (*OutreachAssignmentReorderPointRangeRule)(nil)

func (o *OutreachAssignmentReorderPointRangeRule) Check(item *OutreachAssignment) []string {
	value := item.ReorderPoint
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("reorder point %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("reorder point %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachAssignmentAllowedTitleRule struct {
	Allowed []string
}

var _ OutreachAssignmentRule = (*OutreachAssignmentAllowedTitleRule)(nil)

func (o *OutreachAssignmentAllowedTitleRule) Check(item *OutreachAssignment) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

type OutreachAssignmentSegmentLengthRule struct {
	MaxLength int
}

var _ OutreachAssignmentRule = (*OutreachAssignmentSegmentLengthRule)(nil)

func (o *OutreachAssignmentSegmentLengthRule) Check(item *OutreachAssignment) []string {
	size := len(item.Segment)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachAssignmentRequiredCodeRule struct {
	Message string
}

var _ OutreachAssignmentRule = (*OutreachAssignmentRequiredCodeRule)(nil)

func (o *OutreachAssignmentRequiredCodeRule) Check(item *OutreachAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachAssignmentValidator runs every rule of a outreach assignment.
type OutreachAssignmentValidator struct {
	Rules []OutreachAssignmentRule
}

func (o *OutreachAssignmentValidator) Validate(item *OutreachAssignment) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachAssignmentValidator) RequireValid(item *OutreachAssignment) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachAssignmentValidator) ValidateAll(items []*OutreachAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachAssignmentValidator() *OutreachAssignmentValidator {
	return &OutreachAssignmentValidator{
		Rules: []OutreachAssignmentRule{
			&OutreachAssignmentRequiredSegmentRule{Message: "outreach assignment needs an entry"},
			&OutreachAssignmentReorderPointRangeRule{Min: 120, Max: 3600},
			&OutreachAssignmentAllowedTitleRule{Allowed: []string{}},
			&OutreachAssignmentSegmentLengthRule{MaxLength: 32},
			&OutreachAssignmentRequiredCodeRule{Message: "outreach assignment needs an entry"},
		},
	}
}

// OutreachAssignmentStore keeps outreach assignments by code.
type OutreachAssignmentStore interface {
	Find(code string) (*OutreachAssignment, bool)
	Save(item *OutreachAssignment)
	Remove(code string) bool
	List() []*OutreachAssignment
}

// MemoryOutreachAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryOutreachAssignmentStore struct {
	Items map[string]*OutreachAssignment
	Order []string
}

var _ OutreachAssignmentStore = (*MemoryOutreachAssignmentStore)(nil)

func (m *MemoryOutreachAssignmentStore) Find(code string) (*OutreachAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachAssignmentStore) Save(item *OutreachAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachAssignmentStore) Remove(code string) bool {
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

func (m *MemoryOutreachAssignmentStore) List() []*OutreachAssignment {
	out := []*OutreachAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachAssignmentStore() OutreachAssignmentStore {
	return &MemoryOutreachAssignmentStore{Items: map[string]*OutreachAssignment{}, Order: []string{}}
}

// CachedOutreachAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedOutreachAssignmentStore struct {
	Inner  OutreachAssignmentStore
	Cache  *cache.TTLCache[*OutreachAssignment]
	Hits   int
	Misses int
}

var _ OutreachAssignmentStore = (*CachedOutreachAssignmentStore)(nil)

func (c *CachedOutreachAssignmentStore) Find(code string) (*OutreachAssignment, bool) {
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

func (c *CachedOutreachAssignmentStore) Save(item *OutreachAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachAssignmentStore) List() []*OutreachAssignment {
	return c.Inner.List()
}

func NewCachedOutreachAssignmentStore(inner OutreachAssignmentStore, ttl int, clockValue clock.Clock) OutreachAssignmentStore {
	return &CachedOutreachAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachAssignmentQuery selects outreach assignments. Empty fields match all.
type OutreachAssignmentQuery struct {
	Segment     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (o *OutreachAssignmentQuery) Matches(item *OutreachAssignment) bool {
	if o.Segment != "" && text.Normalize(item.Segment) != text.Normalize(o.Segment) {
		return false
	}
	if item.StartsAt < o.MinStartsAt {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachAssignmentQuery) Apply(items []*OutreachAssignment) []*OutreachAssignment {
	matched := collections.Filter(items, func(candidate *OutreachAssignment) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachAssignments(store OutreachAssignmentStore, query *OutreachAssignmentQuery) []*OutreachAssignment {
	return query.Apply(store.List())
}

// OutreachAssignmentFactor is one step of the outreach assignment calculation.
type OutreachAssignmentFactor interface {
	Describe() string
	Adjust(item *OutreachAssignment, value float64) float64
}

type OutreachAssignmentReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ OutreachAssignmentFactor = (*OutreachAssignmentReorderPointOffsetAdjuster)(nil)

func (o *OutreachAssignmentReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", o.Weight)
}

func (o *OutreachAssignmentReorderPointOffsetAdjuster) Adjust(item *OutreachAssignment, value float64) float64 {
	return value + float64(item.ReorderPoint)*o.Weight
}

type RoundingOutreachAssignmentAdjuster struct {
	Step float64
}

var _ OutreachAssignmentFactor = (*RoundingOutreachAssignmentAdjuster)(nil)

func (r *RoundingOutreachAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachAssignmentAdjuster) Adjust(item *OutreachAssignment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumOutreachAssignmentAdjuster struct {
	Minimum float64
}

var _ OutreachAssignmentFactor = (*MinimumOutreachAssignmentAdjuster)(nil)

func (m *MinimumOutreachAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachAssignmentAdjuster) Adjust(item *OutreachAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapOutreachAssignmentAdjuster struct {
	Cap float64
}

var _ OutreachAssignmentFactor = (*CapOutreachAssignmentAdjuster)(nil)

func (c *CapOutreachAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachAssignmentAdjuster) Adjust(item *OutreachAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredOutreachAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachAssignmentFactor = (*TieredOutreachAssignmentAdjuster)(nil)

func (toaa *TieredOutreachAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toaa.Bounds))
}

func (toaa *TieredOutreachAssignmentAdjuster) Adjust(item *OutreachAssignment, value float64) float64 {
	for index := range len(toaa.Bounds) {
		if value <= toaa.Bounds[index] && index < len(toaa.Rates) {
			return value * toaa.Rates[index]
		}
	}
	return value
}

// OutreachAssignmentEngine runs the outreach assignment steps in order and keeps a trace of each.
type OutreachAssignmentEngine struct {
	Steps   []OutreachAssignmentFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachAssignmentEngine) Compute(item *OutreachAssignment) float64 {
	current := item.ProjectedLoad()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OutreachAssignmentEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachAssignmentEngine) EvaluateAll(items []*OutreachAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOutreachAssignmentEngine() *OutreachAssignmentEngine {
	return &OutreachAssignmentEngine{
		Steps: []OutreachAssignmentFactor{
			&OutreachAssignmentReorderPointOffsetAdjuster{Weight: 1.62},
			&RoundingOutreachAssignmentAdjuster{Step: 0.5},
			&MinimumOutreachAssignmentAdjuster{Minimum: 17.9},
			&CapOutreachAssignmentAdjuster{Cap: 47341.0},
			&TieredOutreachAssignmentAdjuster{Bounds: []float64{4513.0, 5888.0}, Rates: []float64{1.09, 0.95}},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 95282.8,
	}
}

// OutreachAssignmentReport totals of outreach assignments by segment.
type OutreachAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachAssignmentReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachAssignmentReport(title string, items []*OutreachAssignment, clockValue clock.Clock) *OutreachAssignmentReport {
	groups := collections.GroupBy(items, func(entry *OutreachAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachAssignment) float64 { return entry.ProjectedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OutreachAssignmentCoordinator moves outreach assignments through their life cycle and keeps a journal of
// what it did.
type OutreachAssignmentCoordinator struct {
	Store     OutreachAssignmentStore
	Validator *OutreachAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachAssignmentEngine
}

func (o *OutreachAssignmentCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachAssignmentCoordinator) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach assignment %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachAssignmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (o *OutreachAssignmentCoordinator) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach assignment %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachAssignmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (o *OutreachAssignmentCoordinator) Evaluate(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach assignment %v not found", code)
	}
	result := o.Engine.Compute(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachAssignmentCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachAssignmentCoordinator(store OutreachAssignmentStore, clockValue clock.Clock) *OutreachAssignmentCoordinator {
	return &OutreachAssignmentCoordinator{
		Store:     store,
		Validator: DefaultOutreachAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachAssignmentEngine(),
	}
}

// OutreachAssignmentBudgetFit counts how many amounts fit in a budget of 83242.0, in order.
func OutreachAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 83242.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOutreachAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
