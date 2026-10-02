package item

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

// RangeReviewMetricStatus where a range review metric is in its life cycle.
type RangeReviewMetricStatus string

const (
	RangeReviewMetricStatusCreated   RangeReviewMetricStatus = "created"
	RangeReviewMetricStatusValidated RangeReviewMetricStatus = "validated"
	RangeReviewMetricStatusPublished RangeReviewMetricStatus = "published"
	RangeReviewMetricStatusRetired   RangeReviewMetricStatus = "retired"
)

// RangeReviewMetric is a range review metric as the range review team keeps it.
type RangeReviewMetric struct {
	Code     string
	Name     string
	Label    string
	Phone    string
	Sequence int
	Ratio    float64
	Channel  string
	Status   RangeReviewMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewMetric) IsTerminal() bool {
	switch r.Status {
	case RangeReviewMetricStatusRetired:
		return true
	}
	return false
}

func (r *RangeReviewMetric) CanMoveTo(next RangeReviewMetricStatus) bool {
	switch r.Status {
	case RangeReviewMetricStatusCreated:
		return next == RangeReviewMetricStatusValidated
	case RangeReviewMetricStatusValidated:
		switch next {
		case RangeReviewMetricStatusPublished:
			return true
		}
		return false
	case RangeReviewMetricStatusPublished:
		return next == RangeReviewMetricStatusRetired
	}
	return false
}

func (r *RangeReviewMetric) MoveTo(next RangeReviewMetricStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review metric %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewMetric) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RangeReviewMetric) NetTotal() float64 {
	return math.Round(r.Ratio*float64(r.Sequence)*100) / 100
}

func (r *RangeReviewMetric) Copy() *RangeReviewMetric {
	return &RangeReviewMetric{
		Code:     r.Code,
		Name:     r.Name,
		Label:    r.Label,
		Phone:    r.Phone,
		Sequence: r.Sequence,
		Ratio:    r.Ratio,
		Channel:  r.Channel,
		Status:   r.Status,
	}
}

func (r *RangeReviewMetric) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRangeReviewMetric starts a range review metric in status created.
func NewRangeReviewMetric(code string, name string) *RangeReviewMetric {
	return &RangeReviewMetric{
		Code:     code,
		Name:     name,
		Label:    "",
		Phone:    "",
		Sequence: 0,
		Ratio:    0.0,
		Channel:  "",
		Status:   RangeReviewMetricStatusCreated,
	}
}

// RangeReviewMetricRule is a rule a range review metric must pass. Check returns its problems, or none.
type RangeReviewMetricRule interface {
	Check(itemValue *RangeReviewMetric) []string
}

type RangeReviewMetricSequenceRangeRule struct {
	Min int
	Max int
}

var _ RangeReviewMetricRule = (*RangeReviewMetricSequenceRangeRule)(nil)

func (r *RangeReviewMetricSequenceRangeRule) Check(itemValue *RangeReviewMetric) []string {
	value := itemValue.Sequence
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, r.Max))
	}
	return problems
}

type RangeReviewMetricRequiredCodeRule struct {
	Message string
}

var _ RangeReviewMetricRule = (*RangeReviewMetricRequiredCodeRule)(nil)

func (r *RangeReviewMetricRequiredCodeRule) Check(itemValue *RangeReviewMetric) []string {
	if strings.TrimSpace(itemValue.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewMetricCodeLengthRule struct {
	MaxLength int
}

var _ RangeReviewMetricRule = (*RangeReviewMetricCodeLengthRule)(nil)

func (r *RangeReviewMetricCodeLengthRule) Check(itemValue *RangeReviewMetric) []string {
	size := len(itemValue.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RangeReviewMetricValidator runs every rule of a range review metric.
type RangeReviewMetricValidator struct {
	Rules []RangeReviewMetricRule
}

func (r *RangeReviewMetricValidator) Validate(itemValue *RangeReviewMetric) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		found := rule.Check(itemValue)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", itemValue.Code, problem))
		}
	}
	return problems
}

func (r *RangeReviewMetricValidator) RequireValid(itemValue *RangeReviewMetric) error {
	problems := r.Validate(itemValue)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", itemValue.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewMetricValidator) ValidateAll(items []*RangeReviewMetric) map[string][]string {
	report := map[string][]string{}
	for _, itemValue := range items {
		problems := r.Validate(itemValue)
		if len(problems) > 0 {
			report[itemValue.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewMetricValidator() *RangeReviewMetricValidator {
	return &RangeReviewMetricValidator{
		Rules: []RangeReviewMetricRule{
			&RangeReviewMetricSequenceRangeRule{Min: 120, Max: 1000},
			&RangeReviewMetricRequiredCodeRule{Message: "range review metric needs an entry"},
			&RangeReviewMetricCodeLengthRule{MaxLength: 80},
		},
	}
}

// RangeReviewMetricStore keeps range review metrics by code.
type RangeReviewMetricStore interface {
	Find(code string) (*RangeReviewMetric, bool)
	Save(itemValue *RangeReviewMetric)
	Remove(code string) bool
	List() []*RangeReviewMetric
}

// MemoryRangeReviewMetricStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewMetricStore struct {
	Items map[string]*RangeReviewMetric
	Order []string
}

var _ RangeReviewMetricStore = (*MemoryRangeReviewMetricStore)(nil)

func (m *MemoryRangeReviewMetricStore) Find(code string) (*RangeReviewMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewMetricStore) Save(itemValue *RangeReviewMetric) {
	if _, ok := m.Items[itemValue.Code]; !ok {
		m.Order = append(m.Order, itemValue.Code)
	}
	m.Items[itemValue.Code] = itemValue
}

func (m *MemoryRangeReviewMetricStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewMetricStore) List() []*RangeReviewMetric {
	out := []*RangeReviewMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewMetricStore() RangeReviewMetricStore {
	return &MemoryRangeReviewMetricStore{Items: map[string]*RangeReviewMetric{}, Order: []string{}}
}

// CachedRangeReviewMetricStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewMetricStore struct {
	Inner  RangeReviewMetricStore
	Cache  *cache.TTLCache[*RangeReviewMetric]
	Hits   int
	Misses int
}

var _ RangeReviewMetricStore = (*CachedRangeReviewMetricStore)(nil)

func (c *CachedRangeReviewMetricStore) Find(code string) (*RangeReviewMetric, bool) {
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

func (c *CachedRangeReviewMetricStore) Save(itemValue *RangeReviewMetric) {
	c.Inner.Save(itemValue)
	c.Cache.Put(itemValue.Code, itemValue)
}

func (c *CachedRangeReviewMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewMetricStore) List() []*RangeReviewMetric {
	return c.Inner.List()
}

func NewCachedRangeReviewMetricStore(inner RangeReviewMetricStore, ttl int, clockValue clock.Clock) RangeReviewMetricStore {
	return &CachedRangeReviewMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewMetric](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewMetricQuery selects range review metrics. Empty fields match all.
type RangeReviewMetricQuery struct {
	Channel     string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (r *RangeReviewMetricQuery) Matches(itemValue *RangeReviewMetric) bool {
	if r.Channel != "" && text.Normalize(itemValue.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if itemValue.Sequence < r.MinSequence {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(itemValue.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewMetricQuery) Apply(items []*RangeReviewMetric) []*RangeReviewMetric {
	matched := collections.Filter(items, func(candidate *RangeReviewMetric) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewMetrics(store RangeReviewMetricStore, query *RangeReviewMetricQuery) []*RangeReviewMetric {
	return query.Apply(store.List())
}

// RangeReviewMetricStep is one step of the range review metric calculation.
type RangeReviewMetricStep interface {
	Describe() string
	Adjust(itemValue *RangeReviewMetric, value float64) float64
}

type RoundingRangeReviewMetricAdjuster struct {
	Step float64
}

var _ RangeReviewMetricStep = (*RoundingRangeReviewMetricAdjuster)(nil)

func (r *RoundingRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRangeReviewMetricAdjuster) Adjust(itemValue *RangeReviewMetric, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRangeReviewMetricAdjuster struct {
	Percent float64
}

var _ RangeReviewMetricStep = (*PercentRangeReviewMetricAdjuster)(nil)

func (p *PercentRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRangeReviewMetricAdjuster) Adjust(itemValue *RangeReviewMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ChannelRangeReviewMetricAdjuster struct {
	Factors map[string]float64
}

var _ RangeReviewMetricStep = (*ChannelRangeReviewMetricAdjuster)(nil)

func (c *ChannelRangeReviewMetricAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelRangeReviewMetricAdjuster) Adjust(itemValue *RangeReviewMetric, value float64) float64 {
	factor, ok := c.Factors[itemValue.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRangeReviewMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RangeReviewMetricStep = (*FlaggedRangeReviewMetricAdjuster)(nil)

func (f *FlaggedRangeReviewMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRangeReviewMetricAdjuster) Adjust(itemValue *RangeReviewMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, itemValue.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RangeReviewMetricEngine runs the range review metric steps in order and keeps a trace of each.
type RangeReviewMetricEngine struct {
	Steps   []RangeReviewMetricStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RangeReviewMetricEngine) Compute(itemValue *RangeReviewMetric) float64 {
	current := itemValue.NetTotal()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(itemValue, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RangeReviewMetricEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RangeReviewMetricEngine) EvaluateAll(items []*RangeReviewMetric) map[string]float64 {
	results := map[string]float64{}
	for _, itemValue := range items {
		results[itemValue.Code] = r.Compute(itemValue)
	}
	return results
}

func DefaultRangeReviewMetricEngine(flagsValue *flags.Registry) *RangeReviewMetricEngine {
	return &RangeReviewMetricEngine{
		Steps: []RangeReviewMetricStep{
			&RoundingRangeReviewMetricAdjuster{Step: 1.0},
			&PercentRangeReviewMetricAdjuster{Percent: 10.1},
			&ChannelRangeReviewMetricAdjuster{
				Factors: map[string]float64{"west": 0.76, "south": 0.91, "east": 1.15},
			},
			&FlaggedRangeReviewMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "range-review-metric-scheduled",
				Percent: -6.8,
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 72569.4,
	}
}

// RangeReviewMetricView how screens and exports show a range review metric.
type RangeReviewMetricView struct {
	CodeText    string
	Name        string
	Label       string
	Phone       string
	Sequence    string
	RatioText   string
	Channel     string
	StatusLabel string
}

func ToRangeReviewMetricView(itemValue *RangeReviewMetric) *RangeReviewMetricView {
	return &RangeReviewMetricView{
		CodeText:    itemValue.Code,
		Name:        text.Truncate(itemValue.Name, 120),
		Label:       itemValue.Label,
		Phone:       text.Truncate(itemValue.Phone, 40),
		Sequence:    strconv.Itoa(itemValue.Sequence),
		RatioText:   strconv.FormatFloat(itemValue.Ratio, 'f', 2, 64),
		Channel:     text.Truncate(itemValue.Channel, 80),
		StatusLabel: strings.ToUpper(string(itemValue.Status)),
	}
}

func ToRangeReviewMetricViews(items []*RangeReviewMetric) []*RangeReviewMetricView {
	views := []*RangeReviewMetricView{}
	for _, itemValue := range items {
		views = append(views, ToRangeReviewMetricView(itemValue))
	}
	return views
}

func SumRangeReviewMetricView(view *RangeReviewMetricView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedSequence) + parsedRatio, nil
}

// RangeReviewMetricDesk moves range review metrics through their life cycle and keeps a journal of what it
// did.
type RangeReviewMetricDesk struct {
	Store     RangeReviewMetricStore
	Validator *RangeReviewMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RangeReviewMetricEngine
}

func (r *RangeReviewMetricDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewMetricDesk) Start(code string) error {
	itemValue, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review metric %v not found", code)
	}
	if err := r.Validator.RequireValid(itemValue); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := itemValue.MoveTo(RangeReviewMetricStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(itemValue)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RangeReviewMetricDesk) Finish(code string, reason string) error {
	itemValue, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review metric %v not found", code)
	}
	if itemValue.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := itemValue.MoveTo(RangeReviewMetricStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(itemValue)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RangeReviewMetricDesk) Quote(code string) (float64, error) {
	itemValue, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("range review metric %v not found", code)
	}
	result := r.Engine.Compute(itemValue)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RangeReviewMetricDesk) Scan(cutoff int) int {
	changed := 0
	for _, itemValue := range r.Store.List() {
		if itemValue.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(itemValue)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", itemValue.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRangeReviewMetricDesk(store RangeReviewMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *RangeReviewMetricDesk {
	return &RangeReviewMetricDesk{
		Store:     store,
		Validator: DefaultRangeReviewMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRangeReviewMetricEngine(flagsValue),
	}
}

func RangeReviewMetricSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// RangeReviewMetricBudgetFit counts how many amounts fit in a budget of 57842.0, in order.
func RangeReviewMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 57842.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
