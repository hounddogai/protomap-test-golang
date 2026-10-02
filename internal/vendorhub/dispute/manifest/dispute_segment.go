package manifest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeSegmentStatus where a dispute segment is in its life cycle.
type DisputeSegmentStatus string

const (
	DisputeSegmentStatusPlanned    DisputeSegmentStatus = "planned"
	DisputeSegmentStatusScheduled  DisputeSegmentStatus = "scheduled"
	DisputeSegmentStatusInProgress DisputeSegmentStatus = "in_progress"
	DisputeSegmentStatusCompleted  DisputeSegmentStatus = "completed"
	DisputeSegmentStatusCancelled  DisputeSegmentStatus = "cancelled"
)

// DisputeSegment is one dispute segment, with what the planners need to act on it.
type DisputeSegment struct {
	Code       string
	Label      string
	MarginRate float64
	Segment    string
	Pinned     bool
	Tags       []string
	Archived   bool
	Status     DisputeSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeSegment) IsTerminal() bool {
	switch d.Status {
	case DisputeSegmentStatusCancelled:
		return true
	}
	return false
}

func (d *DisputeSegment) CanMoveTo(next DisputeSegmentStatus) bool {
	switch d.Status {
	case DisputeSegmentStatusPlanned:
		switch next {
		case DisputeSegmentStatusCancelled:
			return true
		}
		return false
	case DisputeSegmentStatusScheduled:
		switch next {
		case DisputeSegmentStatusCancelled:
			return true
		}
		return false
	case DisputeSegmentStatusInProgress:
		switch next {
		case DisputeSegmentStatusCompleted, DisputeSegmentStatusCancelled:
			return true
		}
		return false
	case DisputeSegmentStatusCompleted:
		switch next {
		case DisputeSegmentStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeSegment) MoveTo(next DisputeSegmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute segment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeSegment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DisputeSegment) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DisputeSegment) MeasuredValue() float64 {
	return d.MarginRate
}

func (d *DisputeSegment) Copy() *DisputeSegment {
	return &DisputeSegment{
		Code:       d.Code,
		Label:      d.Label,
		MarginRate: d.MarginRate,
		Segment:    d.Segment,
		Pinned:     d.Pinned,
		Tags:       d.Tags,
		Archived:   d.Archived,
		Status:     d.Status,
	}
}

func (d *DisputeSegment) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDisputeSegment starts a dispute segment in status planned.
func NewDisputeSegment(code string, label string) *DisputeSegment {
	return &DisputeSegment{
		Code:       code,
		Label:      label,
		MarginRate: 0.0,
		Segment:    "",
		Pinned:     false,
		Tags:       []string{},
		Archived:   false,
		Status:     DisputeSegmentStatusPlanned,
	}
}

// DisputeSegmentRule is a rule a dispute segment must pass. Check returns its problems, or none.
type DisputeSegmentRule interface {
	Check(item *DisputeSegment) []string
}

type DisputeSegmentRequiredSegmentRule struct {
	Message string
}

var _ DisputeSegmentRule = (*DisputeSegmentRequiredSegmentRule)(nil)

func (d *DisputeSegmentRequiredSegmentRule) Check(item *DisputeSegment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeSegmentCodePrefixRule struct {
	Prefix string
}

var _ DisputeSegmentRule = (*DisputeSegmentCodePrefixRule)(nil)

func (d *DisputeSegmentCodePrefixRule) Check(item *DisputeSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(d.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", d.Prefix)}
	}
	return []string{}
}

type DisputeSegmentRequiredLabelRule struct {
	Message string
}

var _ DisputeSegmentRule = (*DisputeSegmentRequiredLabelRule)(nil)

func (d *DisputeSegmentRequiredLabelRule) Check(item *DisputeSegment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeSegmentAllowedSegmentRule struct {
	Allowed []string
}

var _ DisputeSegmentRule = (*DisputeSegmentAllowedSegmentRule)(nil)

func (d *DisputeSegmentAllowedSegmentRule) Check(item *DisputeSegment) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Segment)) {
		return []string{fmt.Sprintf("segment %v is above maximum", item.Segment)}
	}
	return []string{}
}

type DisputeSegmentTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ DisputeSegmentRule = (*DisputeSegmentTagsLimitRule)(nil)

func (d *DisputeSegmentTagsLimitRule) Check(item *DisputeSegment) []string {
	problems := []string{}
	if len(item.Tags) > d.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), d.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(d.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type DisputeSegmentMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ DisputeSegmentRule = (*DisputeSegmentMarginRateRangeRule)(nil)

func (d *DisputeSegmentMarginRateRangeRule) Check(item *DisputeSegment) []string {
	value := item.MarginRate
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

// DisputeSegmentValidator runs every rule of a dispute segment.
type DisputeSegmentValidator struct {
	Rules []DisputeSegmentRule
}

func (d *DisputeSegmentValidator) Validate(item *DisputeSegment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeSegmentValidator) RequireValid(item *DisputeSegment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeSegmentValidator) ValidateAll(items []*DisputeSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeSegmentValidator() *DisputeSegmentValidator {
	return &DisputeSegmentValidator{
		Rules: []DisputeSegmentRule{
			&DisputeSegmentRequiredSegmentRule{Message: "dispute segment needs a value"},
			&DisputeSegmentCodePrefixRule{Prefix: "X"},
			&DisputeSegmentRequiredLabelRule{Message: "dispute segment needs this field"},
			&DisputeSegmentAllowedSegmentRule{Allowed: []string{}},
			&DisputeSegmentTagsLimitRule{MaxCount: 1000, Banned: []string{}},
			&DisputeSegmentMarginRateRangeRule{Min: 2.5, Max: 1810.7},
		},
	}
}

// DisputeSegmentStore keeps dispute segments by code.
type DisputeSegmentStore interface {
	Find(code string) (*DisputeSegment, bool)
	Save(item *DisputeSegment)
	Remove(code string) bool
	List() []*DisputeSegment
}

// MemoryDisputeSegmentStore keeps records in memory, in the order they were first saved.
type MemoryDisputeSegmentStore struct {
	Items map[string]*DisputeSegment
	Order []string
}

var _ DisputeSegmentStore = (*MemoryDisputeSegmentStore)(nil)

func (m *MemoryDisputeSegmentStore) Find(code string) (*DisputeSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeSegmentStore) Save(item *DisputeSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeSegmentStore) Remove(code string) bool {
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

func (m *MemoryDisputeSegmentStore) List() []*DisputeSegment {
	out := []*DisputeSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeSegmentStore() DisputeSegmentStore {
	return &MemoryDisputeSegmentStore{Items: map[string]*DisputeSegment{}, Order: []string{}}
}

// CachedDisputeSegmentStore serves reads from a short-lived cache in front of another store.
type CachedDisputeSegmentStore struct {
	Inner  DisputeSegmentStore
	Cache  *cache.TTLCache[*DisputeSegment]
	Hits   int
	Misses int
}

var _ DisputeSegmentStore = (*CachedDisputeSegmentStore)(nil)

func (c *CachedDisputeSegmentStore) Find(code string) (*DisputeSegment, bool) {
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

func (c *CachedDisputeSegmentStore) Save(item *DisputeSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeSegmentStore) List() []*DisputeSegment {
	return c.Inner.List()
}

func NewCachedDisputeSegmentStore(inner DisputeSegmentStore, ttl int, clockValue clock.Clock) DisputeSegmentStore {
	return &CachedDisputeSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeSegment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeSegmentQuery selects dispute segments. Empty fields match all.
type DisputeSegmentQuery struct {
	Segment       string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (d *DisputeSegmentQuery) Matches(item *DisputeSegment) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.MarginRate < d.MinMarginRate {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeSegmentQuery) Apply(items []*DisputeSegment) []*DisputeSegment {
	matched := collections.Filter(items, func(candidate *DisputeSegment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeSegments(store DisputeSegmentStore, query *DisputeSegmentQuery) []*DisputeSegment {
	return query.Apply(store.List())
}

// DisputeSegmentAdjuster is one step of the dispute segment calculation.
type DisputeSegmentAdjuster interface {
	Describe() string
	Adjust(item *DisputeSegment, value float64) float64
}

type DisputeSegmentMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ DisputeSegmentAdjuster = (*DisputeSegmentMarginRateOffsetAdjuster)(nil)

func (d *DisputeSegmentMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", d.Weight)
}

func (d *DisputeSegmentMarginRateOffsetAdjuster) Adjust(item *DisputeSegment, value float64) float64 {
	return value + item.MarginRate*d.Weight
}

type PercentDisputeSegmentAdjuster struct {
	Percent float64
}

var _ DisputeSegmentAdjuster = (*PercentDisputeSegmentAdjuster)(nil)

func (p *PercentDisputeSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeSegmentAdjuster) Adjust(item *DisputeSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedDisputeSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeSegmentAdjuster = (*FlaggedDisputeSegmentAdjuster)(nil)

func (f *FlaggedDisputeSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeSegmentAdjuster) Adjust(item *DisputeSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredDisputeSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeSegmentAdjuster = (*TieredDisputeSegmentAdjuster)(nil)

func (tdsa *TieredDisputeSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdsa.Bounds))
}

func (tdsa *TieredDisputeSegmentAdjuster) Adjust(item *DisputeSegment, value float64) float64 {
	for index := range len(tdsa.Bounds) {
		if value <= tdsa.Bounds[index] && index < len(tdsa.Rates) {
			return value * tdsa.Rates[index]
		}
	}
	return value
}

// DisputeSegmentEngine runs the dispute segment steps in order and keeps a trace of each.
type DisputeSegmentEngine struct {
	Steps   []DisputeSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeSegmentEngine) Compute(item *DisputeSegment) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DisputeSegmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeSegmentEngine) EvaluateAll(items []*DisputeSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDisputeSegmentEngine(flagsValue *flags.Registry) *DisputeSegmentEngine {
	return &DisputeSegmentEngine{
		Steps: []DisputeSegmentAdjuster{
			&DisputeSegmentMarginRateOffsetAdjuster{Weight: 0.66},
			&PercentDisputeSegmentAdjuster{Percent: -23.3},
			&FlaggedDisputeSegmentAdjuster{Flags: flagsValue, Flag: "dispute-segment-rolling", Percent: 5.9},
			&TieredDisputeSegmentAdjuster{
				Bounds: []float64{909.0, 1845.0, 6176.0, 9651.0},
				Rates:  []float64{0.85, 1.15, 0.89, 1.02},
			},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 28368.9,
	}
}

// DisputeSegmentView how screens and exports show a dispute segment.
type DisputeSegmentView struct {
	CodeText     string
	LabelText    string
	MarginRate   string
	SegmentText  string
	Pinned       string
	ArchivedText string
	StatusLabel  string
}

func ToDisputeSegmentView(item *DisputeSegment) *DisputeSegmentView {
	return &DisputeSegmentView{
		CodeText:     item.Code,
		LabelText:    item.Label,
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		SegmentText:  item.Segment,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeSegmentViews(items []*DisputeSegment) []*DisputeSegmentView {
	views := []*DisputeSegmentView{}
	for _, item := range items {
		views = append(views, ToDisputeSegmentView(item))
	}
	return views
}

func SumDisputeSegmentView(view *DisputeSegmentView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return parsedMarginRate, nil
}

// DisputeSegmentService moves dispute segments through their life cycle and keeps a journal of what it did.
type DisputeSegmentService struct {
	Store     DisputeSegmentStore
	Validator *DisputeSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeSegmentEngine
}

func (d *DisputeSegmentService) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeSegmentService) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute segment %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeSegmentStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (d *DisputeSegmentService) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute segment %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeSegmentStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (d *DisputeSegmentService) Estimate(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute segment %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeSegmentService) ReviewStale(cutoff int) int {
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

func NewDisputeSegmentService(store DisputeSegmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *DisputeSegmentService {
	return &DisputeSegmentService{
		Store:     store,
		Validator: DefaultDisputeSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeSegmentEngine(flagsValue),
	}
}

func DisputeSegmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// ProbeDisputeSegment runs the default retry policy against a probe that succeeds late.
func ProbeDisputeSegment() int {
	policy := retry.DefaultPolicy("dispute-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// DisputeSegmentBudgetFit counts how many amounts fit in a budget of 67909.0, in order.
func DisputeSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 67909.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
