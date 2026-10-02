package journalreview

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackJournalMetricStatus where a fallback journal metric is in its life cycle.
type FallbackJournalMetricStatus string

const (
	FallbackJournalMetricStatusPlanned    FallbackJournalMetricStatus = "planned"
	FallbackJournalMetricStatusScheduled  FallbackJournalMetricStatus = "scheduled"
	FallbackJournalMetricStatusInProgress FallbackJournalMetricStatus = "in_progress"
	FallbackJournalMetricStatusCompleted  FallbackJournalMetricStatus = "completed"
	FallbackJournalMetricStatusCancelled  FallbackJournalMetricStatus = "cancelled"
)

// FallbackJournalMetric is one fallback journal metric, with what the planners need to act on it.
type FallbackJournalMetric struct {
	Code         string
	Name         string
	FloorValue   float64
	Channel      string
	LeadTimeDays int
	Notes        string
	Status       FallbackJournalMetricStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackJournalMetric) IsTerminal() bool {
	switch f.Status {
	case FallbackJournalMetricStatusCancelled:
		return true
	}
	return false
}

func (f *FallbackJournalMetric) CanMoveTo(next FallbackJournalMetricStatus) bool {
	switch f.Status {
	case FallbackJournalMetricStatusPlanned:
		switch next {
		case FallbackJournalMetricStatusScheduled, FallbackJournalMetricStatusCancelled:
			return true
		}
		return false
	case FallbackJournalMetricStatusScheduled:
		switch next {
		case FallbackJournalMetricStatusCompleted:
			return true
		}
		return false
	case FallbackJournalMetricStatusInProgress:
		return next == FallbackJournalMetricStatusCancelled
	case FallbackJournalMetricStatusCompleted:
		switch next {
		case FallbackJournalMetricStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackJournalMetric) MoveTo(next FallbackJournalMetricStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback journal metric %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackJournalMetric) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Name)
}

func (f *FallbackJournalMetric) ProjectedVolume() float64 {
	return math.Round((float64(f.LeadTimeDays)-f.FloorValue)*100) / 100
}

func (f *FallbackJournalMetric) Copy() *FallbackJournalMetric {
	return &FallbackJournalMetric{
		Code:         f.Code,
		Name:         f.Name,
		FloorValue:   f.FloorValue,
		Channel:      f.Channel,
		LeadTimeDays: f.LeadTimeDays,
		Notes:        f.Notes,
		Status:       f.Status,
	}
}

func (f *FallbackJournalMetric) GroupKey() string {
	return text.Normalize(f.Channel)
}

// NewFallbackJournalMetric starts a fallback journal metric in status planned.
func NewFallbackJournalMetric(code string, name string) *FallbackJournalMetric {
	return &FallbackJournalMetric{
		Code:         code,
		Name:         name,
		FloorValue:   0.0,
		Channel:      "",
		LeadTimeDays: 0,
		Notes:        "",
		Status:       FallbackJournalMetricStatusPlanned,
	}
}

// FallbackJournalMetricRule is a rule a fallback journal metric must pass. Check returns its problems, or
// none.
type FallbackJournalMetricRule interface {
	Check(item *FallbackJournalMetric) []string
}

type FallbackJournalMetricRequiredCodeRule struct {
	Message string
}

var _ FallbackJournalMetricRule = (*FallbackJournalMetricRequiredCodeRule)(nil)

func (f *FallbackJournalMetricRequiredCodeRule) Check(item *FallbackJournalMetric) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackJournalMetricRequiredNameRule struct {
	Message string
}

var _ FallbackJournalMetricRule = (*FallbackJournalMetricRequiredNameRule)(nil)

func (f *FallbackJournalMetricRequiredNameRule) Check(item *FallbackJournalMetric) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackJournalMetricRequiredNotesRule struct {
	Message string
}

var _ FallbackJournalMetricRule = (*FallbackJournalMetricRequiredNotesRule)(nil)

func (f *FallbackJournalMetricRequiredNotesRule) Check(item *FallbackJournalMetric) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackJournalMetricNameLengthRule struct {
	MaxLength int
}

var _ FallbackJournalMetricRule = (*FallbackJournalMetricNameLengthRule)(nil)

func (f *FallbackJournalMetricNameLengthRule) Check(item *FallbackJournalMetric) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackJournalMetricCodeLengthRule struct {
	MaxLength int
}

var _ FallbackJournalMetricRule = (*FallbackJournalMetricCodeLengthRule)(nil)

func (f *FallbackJournalMetricCodeLengthRule) Check(item *FallbackJournalMetric) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackJournalMetricChannelLengthRule struct {
	MaxLength int
}

var _ FallbackJournalMetricRule = (*FallbackJournalMetricChannelLengthRule)(nil)

func (f *FallbackJournalMetricChannelLengthRule) Check(item *FallbackJournalMetric) []string {
	size := len(item.Channel)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackJournalMetricValidator runs every rule of a fallback journal metric.
type FallbackJournalMetricValidator struct {
	Rules []FallbackJournalMetricRule
}

func (f *FallbackJournalMetricValidator) Validate(item *FallbackJournalMetric) []string {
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

func (f *FallbackJournalMetricValidator) RequireValid(item *FallbackJournalMetric) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackJournalMetricValidator) ValidateAll(items []*FallbackJournalMetric) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackJournalMetricValidator() *FallbackJournalMetricValidator {
	return &FallbackJournalMetricValidator{
		Rules: []FallbackJournalMetricRule{
			&FallbackJournalMetricRequiredCodeRule{Message: "fallback journal metric needs an entry"},
			&FallbackJournalMetricRequiredNameRule{Message: "fallback journal metric needs a value"},
			&FallbackJournalMetricRequiredNotesRule{Message: "fallback journal metric needs this field"},
			&FallbackJournalMetricNameLengthRule{MaxLength: 80},
			&FallbackJournalMetricCodeLengthRule{MaxLength: 86400},
			&FallbackJournalMetricChannelLengthRule{MaxLength: 16},
		},
	}
}

// FallbackJournalMetricStore keeps fallback journal metrics by code.
type FallbackJournalMetricStore interface {
	Find(code string) (*FallbackJournalMetric, bool)
	Save(item *FallbackJournalMetric)
	Remove(code string) bool
	List() []*FallbackJournalMetric
}

// MemoryFallbackJournalMetricStore keeps records in memory, in the order they were first saved.
type MemoryFallbackJournalMetricStore struct {
	Items map[string]*FallbackJournalMetric
	Order []string
}

var _ FallbackJournalMetricStore = (*MemoryFallbackJournalMetricStore)(nil)

func (m *MemoryFallbackJournalMetricStore) Find(code string) (*FallbackJournalMetric, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackJournalMetricStore) Save(item *FallbackJournalMetric) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackJournalMetricStore) Remove(code string) bool {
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

func (m *MemoryFallbackJournalMetricStore) List() []*FallbackJournalMetric {
	out := []*FallbackJournalMetric{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackJournalMetricStore() FallbackJournalMetricStore {
	return &MemoryFallbackJournalMetricStore{Items: map[string]*FallbackJournalMetric{}, Order: []string{}}
}

// CachedFallbackJournalMetricStore serves reads from a short-lived cache in front of another store.
type CachedFallbackJournalMetricStore struct {
	Inner  FallbackJournalMetricStore
	Cache  *cache.TTLCache[*FallbackJournalMetric]
	Hits   int
	Misses int
}

var _ FallbackJournalMetricStore = (*CachedFallbackJournalMetricStore)(nil)

func (c *CachedFallbackJournalMetricStore) Find(code string) (*FallbackJournalMetric, bool) {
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

func (c *CachedFallbackJournalMetricStore) Save(item *FallbackJournalMetric) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackJournalMetricStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackJournalMetricStore) List() []*FallbackJournalMetric {
	return c.Inner.List()
}

func NewCachedFallbackJournalMetricStore(inner FallbackJournalMetricStore, ttl int, clockValue clock.Clock) FallbackJournalMetricStore {
	return &CachedFallbackJournalMetricStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackJournalMetric](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackJournalMetricQuery selects fallback journal metrics. Empty fields match all.
type FallbackJournalMetricQuery struct {
	Channel       string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (f *FallbackJournalMetricQuery) Matches(item *FallbackJournalMetric) bool {
	if f.Channel != "" && text.Normalize(item.Channel) != text.Normalize(f.Channel) {
		return false
	}
	if item.FloorValue < f.MinFloorValue {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackJournalMetricQuery) Apply(items []*FallbackJournalMetric) []*FallbackJournalMetric {
	matched := collections.Filter(items, func(candidate *FallbackJournalMetric) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackJournalMetrics(store FallbackJournalMetricStore, query *FallbackJournalMetricQuery) []*FallbackJournalMetric {
	return query.Apply(store.List())
}

// FallbackJournalMetricAdjuster is one step of the fallback journal metric calculation.
type FallbackJournalMetricAdjuster interface {
	Describe() string
	Adjust(item *FallbackJournalMetric, value float64) float64
}

type PercentFallbackJournalMetricAdjuster struct {
	Percent float64
}

var _ FallbackJournalMetricAdjuster = (*PercentFallbackJournalMetricAdjuster)(nil)

func (p *PercentFallbackJournalMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFallbackJournalMetricAdjuster) Adjust(item *FallbackJournalMetric, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedFallbackJournalMetricAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackJournalMetricAdjuster = (*FlaggedFallbackJournalMetricAdjuster)(nil)

func (f *FlaggedFallbackJournalMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackJournalMetricAdjuster) Adjust(item *FallbackJournalMetric, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredFallbackJournalMetricAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackJournalMetricAdjuster = (*TieredFallbackJournalMetricAdjuster)(nil)

func (tfjma *TieredFallbackJournalMetricAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfjma.Bounds))
}

func (tfjma *TieredFallbackJournalMetricAdjuster) Adjust(item *FallbackJournalMetric, value float64) float64 {
	for index := range len(tfjma.Bounds) {
		if value <= tfjma.Bounds[index] && index < len(tfjma.Rates) {
			return value * tfjma.Rates[index]
		}
	}
	return value
}

type CapFallbackJournalMetricAdjuster struct {
	Cap float64
}

var _ FallbackJournalMetricAdjuster = (*CapFallbackJournalMetricAdjuster)(nil)

func (c *CapFallbackJournalMetricAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackJournalMetricAdjuster) Adjust(item *FallbackJournalMetric, value float64) float64 {
	return min(value, c.Cap)
}

// FallbackJournalMetricEngine runs the fallback journal metric steps in order and keeps a trace of each.
type FallbackJournalMetricEngine struct {
	Steps   []FallbackJournalMetricAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackJournalMetricEngine) Price(item *FallbackJournalMetric) float64 {
	current := item.ProjectedVolume()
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

func (f *FallbackJournalMetricEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackJournalMetricEngine) EvaluateAll(items []*FallbackJournalMetric) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackJournalMetricEngine(flagsValue *flags.Registry) *FallbackJournalMetricEngine {
	return &FallbackJournalMetricEngine{
		Steps: []FallbackJournalMetricAdjuster{
			&PercentFallbackJournalMetricAdjuster{Percent: 12.4},
			&FlaggedFallbackJournalMetricAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-journal-metric-lenient",
				Percent: 3.5,
			},
			&TieredFallbackJournalMetricAdjuster{
				Bounds: []float64{2893.0, 5909.0, 9579.0},
				Rates:  []float64{0.91, 1.15, 0.97},
			},
			&CapFallbackJournalMetricAdjuster{Cap: 30057.0},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 30132.5,
	}
}

// FallbackJournalMetricView how screens and exports show a fallback journal metric.
type FallbackJournalMetricView struct {
	Code             string
	Name             string
	FloorValue       string
	Channel          string
	LeadTimeDaysText string
	Notes            string
	StatusLabel      string
}

func ToFallbackJournalMetricView(item *FallbackJournalMetric) *FallbackJournalMetricView {
	return &FallbackJournalMetricView{
		Code:             item.Code,
		Name:             item.Name,
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Channel:          item.Channel,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Notes:            text.Truncate(item.Notes, 40),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackJournalMetricViews(items []*FallbackJournalMetric) []*FallbackJournalMetricView {
	views := []*FallbackJournalMetricView{}
	for _, item := range items {
		views = append(views, ToFallbackJournalMetricView(item))
	}
	return views
}

func SumFallbackJournalMetricView(view *FallbackJournalMetricView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedFloorValue + float64(parsedLeadTimeDays), nil
}

// FallbackJournalMetricService moves fallback journal metrics through their life cycle and keeps a journal of
// what it did.
type FallbackJournalMetricService struct {
	Store     FallbackJournalMetricStore
	Validator *FallbackJournalMetricValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackJournalMetricEngine
}

func (f *FallbackJournalMetricService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackJournalMetricService) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback journal metric %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackJournalMetricStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *FallbackJournalMetricService) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback journal metric %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackJournalMetricStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *FallbackJournalMetricService) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback journal metric %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackJournalMetricService) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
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

func NewFallbackJournalMetricService(store FallbackJournalMetricStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackJournalMetricService {
	return &FallbackJournalMetricService{
		Store:     store,
		Validator: DefaultFallbackJournalMetricValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackJournalMetricEngine(flagsValue),
	}
}

// ProbeFallbackJournalMetric runs the default retry policy against a probe that succeeds late.
func ProbeFallbackJournalMetric() int {
	policy := retry.DefaultPolicy("fallback-journal-metric")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// FallbackJournalMetricBudgetFit counts how many amounts fit in a budget of 34913.0, in order.
func FallbackJournalMetricBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34913.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
