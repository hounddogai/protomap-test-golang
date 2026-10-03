package profile

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingThresholdStatus where a delisting threshold is in its life cycle.
type DelistingThresholdStatus string

const (
	DelistingThresholdStatusCreated   DelistingThresholdStatus = "created"
	DelistingThresholdStatusValidated DelistingThresholdStatus = "validated"
	DelistingThresholdStatusPublished DelistingThresholdStatus = "published"
	DelistingThresholdStatusRetired   DelistingThresholdStatus = "retired"
)

// DelistingThreshold is the record of a delisting threshold and its current status.
type DelistingThreshold struct {
	Code       string
	Label      string
	Priority   int
	Ratio      float64
	WindowDays int
	Margin     float64
	MarginRate float64
	Capacity   int
	Status     DelistingThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingThreshold) IsTerminal() bool {
	switch d.Status {
	case DelistingThresholdStatusRetired:
		return true
	}
	return false
}

func (d *DelistingThreshold) CanMoveTo(next DelistingThresholdStatus) bool {
	switch d.Status {
	case DelistingThresholdStatusCreated:
		return next == DelistingThresholdStatusValidated
	case DelistingThresholdStatusValidated:
		return next == DelistingThresholdStatusPublished
	case DelistingThresholdStatusPublished:
		return next == DelistingThresholdStatusRetired
	}
	return false
}

func (d *DelistingThreshold) MoveTo(next DelistingThresholdStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting threshold %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", d.Code, d.Label)
}

func (d *DelistingThreshold) ProjectedLoad() float64 {
	return math.Round((d.Margin+d.Ratio)*100) / 100
}

func (d *DelistingThreshold) Copy() *DelistingThreshold {
	return &DelistingThreshold{
		Code:       d.Code,
		Label:      d.Label,
		Priority:   d.Priority,
		Ratio:      d.Ratio,
		WindowDays: d.WindowDays,
		Margin:     d.Margin,
		MarginRate: d.MarginRate,
		Capacity:   d.Capacity,
		Status:     d.Status,
	}
}

func (d *DelistingThreshold) GroupKey() string {
	return text.Normalize(d.Label)
}

// NewDelistingThreshold starts a delisting threshold in status created.
func NewDelistingThreshold(code string, label string) *DelistingThreshold {
	return &DelistingThreshold{
		Code:       code,
		Label:      label,
		Priority:   0,
		Ratio:      0.0,
		WindowDays: 0,
		Margin:     0.0,
		MarginRate: 0.0,
		Capacity:   0,
		Status:     DelistingThresholdStatusCreated,
	}
}

// DelistingThresholdRule is a rule a delisting threshold must pass. Check returns its problems, or none.
type DelistingThresholdRule interface {
	Check(item *DelistingThreshold) []string
}

type DelistingThresholdWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ DelistingThresholdRule = (*DelistingThresholdWindowDaysRangeRule)(nil)

func (d *DelistingThresholdWindowDaysRangeRule) Check(item *DelistingThreshold) []string {
	value := item.WindowDays
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, d.Max))
	}
	return problems
}

type DelistingThresholdPriorityRangeRule struct {
	Min int
	Max int
}

var _ DelistingThresholdRule = (*DelistingThresholdPriorityRangeRule)(nil)

func (d *DelistingThresholdPriorityRangeRule) Check(item *DelistingThreshold) []string {
	value := item.Priority
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("priority %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingThresholdRatioRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingThresholdRule = (*DelistingThresholdRatioRangeRule)(nil)

func (d *DelistingThresholdRatioRangeRule) Check(item *DelistingThreshold) []string {
	value := item.Ratio
	if value < d.Min || value > d.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, d.Min, d.Max)}
	}
	return []string{}
}

type DelistingThresholdCodeLengthRule struct {
	MaxLength int
}

var _ DelistingThresholdRule = (*DelistingThresholdCodeLengthRule)(nil)

func (d *DelistingThresholdCodeLengthRule) Check(item *DelistingThreshold) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingThresholdLabelLengthRule struct {
	MaxLength int
}

var _ DelistingThresholdRule = (*DelistingThresholdLabelLengthRule)(nil)

func (d *DelistingThresholdLabelLengthRule) Check(item *DelistingThreshold) []string {
	size := len(item.Label)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DelistingThresholdValidator runs every rule of a delisting threshold.
type DelistingThresholdValidator struct {
	Rules []DelistingThresholdRule
}

func (d *DelistingThresholdValidator) Validate(item *DelistingThreshold) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DelistingThresholdValidator) RequireValid(item *DelistingThreshold) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingThresholdValidator) ValidateAll(items []*DelistingThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingThresholdValidator() *DelistingThresholdValidator {
	return &DelistingThresholdValidator{
		Rules: []DelistingThresholdRule{
			&DelistingThresholdWindowDaysRangeRule{Min: 16, Max: 120},
			&DelistingThresholdPriorityRangeRule{Min: 16, Max: 32},
			&DelistingThresholdRatioRangeRule{Min: 8.4, Max: 1153.9},
			&DelistingThresholdCodeLengthRule{MaxLength: 80},
			&DelistingThresholdLabelLengthRule{MaxLength: 16},
		},
	}
}

// DelistingThresholdStore keeps delisting thresholds by code.
type DelistingThresholdStore interface {
	Find(code string) (*DelistingThreshold, bool)
	Save(item *DelistingThreshold)
	Remove(code string) bool
	List() []*DelistingThreshold
}

// MemoryDelistingThresholdStore keeps records in memory, in the order they were first saved.
type MemoryDelistingThresholdStore struct {
	Items map[string]*DelistingThreshold
	Order []string
}

var _ DelistingThresholdStore = (*MemoryDelistingThresholdStore)(nil)

func (m *MemoryDelistingThresholdStore) Find(code string) (*DelistingThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingThresholdStore) Save(item *DelistingThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingThresholdStore) Remove(code string) bool {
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

func (m *MemoryDelistingThresholdStore) List() []*DelistingThreshold {
	out := []*DelistingThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingThresholdStore() DelistingThresholdStore {
	return &MemoryDelistingThresholdStore{Items: map[string]*DelistingThreshold{}, Order: []string{}}
}

// CachedDelistingThresholdStore serves reads from a short-lived cache in front of another store.
type CachedDelistingThresholdStore struct {
	Inner  DelistingThresholdStore
	Cache  *cache.TTLCache[*DelistingThreshold]
	Hits   int
	Misses int
}

var _ DelistingThresholdStore = (*CachedDelistingThresholdStore)(nil)

func (c *CachedDelistingThresholdStore) Find(code string) (*DelistingThreshold, bool) {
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

func (c *CachedDelistingThresholdStore) Save(item *DelistingThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingThresholdStore) List() []*DelistingThreshold {
	return c.Inner.List()
}

func NewCachedDelistingThresholdStore(inner DelistingThresholdStore, ttl int, clockValue clock.Clock) DelistingThresholdStore {
	return &CachedDelistingThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingThreshold](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingThresholdQuery selects delisting thresholds. Empty fields match all.
type DelistingThresholdQuery struct {
	Label         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (d *DelistingThresholdQuery) Matches(item *DelistingThreshold) bool {
	if d.Label != "" && text.Normalize(item.Label) != text.Normalize(d.Label) {
		return false
	}
	if item.WindowDays < d.MinWindowDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingThresholdQuery) Apply(items []*DelistingThreshold) []*DelistingThreshold {
	matched := collections.Filter(items, func(candidate *DelistingThreshold) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingThresholds(store DelistingThresholdStore, query *DelistingThresholdQuery) []*DelistingThreshold {
	return query.Apply(store.List())
}

// DelistingThresholdModifier is one step of the delisting threshold calculation.
type DelistingThresholdModifier interface {
	Describe() string
	Adjust(item *DelistingThreshold, value float64) float64
}

type FlaggedDelistingThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DelistingThresholdModifier = (*FlaggedDelistingThresholdAdjuster)(nil)

func (f *FlaggedDelistingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDelistingThresholdAdjuster) Adjust(item *DelistingThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingDelistingThresholdAdjuster struct {
	Step float64
}

var _ DelistingThresholdModifier = (*RoundingDelistingThresholdAdjuster)(nil)

func (r *RoundingDelistingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingThresholdAdjuster) Adjust(item *DelistingThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelDelistingThresholdAdjuster struct {
	Factors map[string]float64
}

var _ DelistingThresholdModifier = (*LabelDelistingThresholdAdjuster)(nil)

func (l *LabelDelistingThresholdAdjuster) Describe() string {
	return "by label"
}

func (l *LabelDelistingThresholdAdjuster) Adjust(item *DelistingThreshold, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumDelistingThresholdAdjuster struct {
	Minimum float64
}

var _ DelistingThresholdModifier = (*MinimumDelistingThresholdAdjuster)(nil)

func (m *MinimumDelistingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingThresholdAdjuster) Adjust(item *DelistingThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredDelistingThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingThresholdModifier = (*TieredDelistingThresholdAdjuster)(nil)

func (tdta *TieredDelistingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdta.Bounds))
}

func (tdta *TieredDelistingThresholdAdjuster) Adjust(item *DelistingThreshold, value float64) float64 {
	for index := range len(tdta.Bounds) {
		if value <= tdta.Bounds[index] && index < len(tdta.Rates) {
			return value * tdta.Rates[index]
		}
	}
	return value
}

type DelistingThresholdPriorityOffsetAdjuster struct {
	Weight float64
}

var _ DelistingThresholdModifier = (*DelistingThresholdPriorityOffsetAdjuster)(nil)

func (d *DelistingThresholdPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", d.Weight)
}

func (d *DelistingThresholdPriorityOffsetAdjuster) Adjust(item *DelistingThreshold, value float64) float64 {
	return value + float64(item.Priority)*d.Weight
}

// DelistingThresholdEngine runs the delisting threshold steps in order and keeps a trace of each.
type DelistingThresholdEngine struct {
	Steps   []DelistingThresholdModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingThresholdEngine) Compute(item *DelistingThreshold) float64 {
	current := item.ProjectedLoad()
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

func (d *DelistingThresholdEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingThresholdEngine) EvaluateAll(items []*DelistingThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingThresholdEngine(flagsValue *flags.Registry) *DelistingThresholdEngine {
	return &DelistingThresholdEngine{
		Steps: []DelistingThresholdModifier{
			&FlaggedDelistingThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "delisting-threshold-lenient",
				Percent: -6.8,
			},
			&RoundingDelistingThresholdAdjuster{Step: 0.05},
			&LabelDelistingThresholdAdjuster{
				Factors: map[string]float64{"retail": 1.27, "north": 1.04, "online": 1.2},
			},
			&MinimumDelistingThresholdAdjuster{Minimum: 45.0},
			&TieredDelistingThresholdAdjuster{Bounds: []float64{1342.0, 4976.0}, Rates: []float64{0.93, 0.86}},
			&DelistingThresholdPriorityOffsetAdjuster{Weight: 0.89},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 51913.0,
	}
}

// DelistingThresholdView how screens and exports show a delisting threshold.
type DelistingThresholdView struct {
	CodeText    string
	Label       string
	Priority    string
	Ratio       string
	WindowDays  string
	Margin      string
	MarginRate  string
	Capacity    string
	StatusLabel string
}

func ToDelistingThresholdView(item *DelistingThreshold) *DelistingThresholdView {
	return &DelistingThresholdView{
		CodeText:    item.Code,
		Label:       item.Label,
		Priority:    strconv.Itoa(item.Priority),
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		MarginRate:  strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Capacity:    strconv.Itoa(item.Capacity),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingThresholdViews(items []*DelistingThreshold) []*DelistingThresholdView {
	views := []*DelistingThresholdView{}
	for _, item := range items {
		views = append(views, ToDelistingThresholdView(item))
	}
	return views
}

func SumDelistingThresholdView(view *DelistingThresholdView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedPriority) + parsedRatio + float64(parsedWindowDays), nil
}

// DelistingThresholdDesk moves delisting thresholds through their life cycle and keeps a journal of what it
// did.
type DelistingThresholdDesk struct {
	Store     DelistingThresholdStore
	Validator *DelistingThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingThresholdEngine
}

func (d *DelistingThresholdDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingThresholdDesk) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting threshold %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingThresholdStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (d *DelistingThresholdDesk) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting threshold %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingThresholdStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (d *DelistingThresholdDesk) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting threshold %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingThresholdDesk) ReviewStale(cutoff int) int {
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

func NewDelistingThresholdDesk(store DelistingThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *DelistingThresholdDesk {
	return &DelistingThresholdDesk{
		Store:     store,
		Validator: DefaultDelistingThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingThresholdEngine(flagsValue),
	}
}

func DelistingThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyDelistingThreshold names the band a delisting threshold score falls in.
func ClassifyDelistingThreshold(score float64) string {
	if score < 15.4 {
		return "critical"
	}
	if score < 28.4 {
		return "high"
	}
	return "ok"
}
