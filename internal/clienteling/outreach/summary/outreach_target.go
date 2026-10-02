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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachTargetStatus where a outreach target is in its life cycle.
type OutreachTargetStatus string

const (
	OutreachTargetStatusCreated   OutreachTargetStatus = "created"
	OutreachTargetStatusValidated OutreachTargetStatus = "validated"
	OutreachTargetStatusPublished OutreachTargetStatus = "published"
	OutreachTargetStatusRetired   OutreachTargetStatus = "retired"
)

// OutreachTarget is the record of a outreach target and its current status.
type OutreachTarget struct {
	Code      string
	Title     string
	Rate      float64
	Weight    float64
	Maximum   float64
	Aisle     string
	CreatedAt int
	Budget    float64
	Cost      float64
	Threshold float64
	Status    OutreachTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachTarget) IsTerminal() bool {
	switch o.Status {
	case OutreachTargetStatusRetired:
		return true
	}
	return false
}

func (o *OutreachTarget) CanMoveTo(next OutreachTargetStatus) bool {
	switch o.Status {
	case OutreachTargetStatusCreated:
		switch next {
		case OutreachTargetStatusRetired:
			return true
		}
		return false
	case OutreachTargetStatusValidated:
		return next == OutreachTargetStatusRetired
	case OutreachTargetStatusPublished:
		return next == OutreachTargetStatusRetired
	}
	return false
}

func (o *OutreachTarget) MoveTo(next OutreachTargetStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach target %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachTarget) Label() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Title)
}

func (o *OutreachTarget) NetExposure() float64 {
	return math.Round(float64(o.CreatedAt)*o.Rate*100) / 100
}

func (o *OutreachTarget) Copy() *OutreachTarget {
	return &OutreachTarget{
		Code:      o.Code,
		Title:     o.Title,
		Rate:      o.Rate,
		Weight:    o.Weight,
		Maximum:   o.Maximum,
		Aisle:     o.Aisle,
		CreatedAt: o.CreatedAt,
		Budget:    o.Budget,
		Cost:      o.Cost,
		Threshold: o.Threshold,
		Status:    o.Status,
	}
}

func (o *OutreachTarget) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOutreachTarget starts a outreach target in status created.
func NewOutreachTarget(code string, title string) *OutreachTarget {
	return &OutreachTarget{
		Code:      code,
		Title:     title,
		Rate:      0.0,
		Weight:    0.0,
		Maximum:   0.0,
		Aisle:     "",
		CreatedAt: 0,
		Budget:    0.0,
		Cost:      0.0,
		Threshold: 0.0,
		Status:    OutreachTargetStatusCreated,
	}
}

// OutreachTargetRule is a rule a outreach target must pass. Check returns its problems, or none.
type OutreachTargetRule interface {
	Check(item *OutreachTarget) []string
}

type OutreachTargetTitleLengthRule struct {
	MaxLength int
}

var _ OutreachTargetRule = (*OutreachTargetTitleLengthRule)(nil)

func (o *OutreachTargetTitleLengthRule) Check(item *OutreachTarget) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachTargetRequiredTitleRule struct {
	Message string
}

var _ OutreachTargetRule = (*OutreachTargetRequiredTitleRule)(nil)

func (o *OutreachTargetRequiredTitleRule) Check(item *OutreachTarget) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachTargetCodeLengthRule struct {
	MaxLength int
}

var _ OutreachTargetRule = (*OutreachTargetCodeLengthRule)(nil)

func (o *OutreachTargetCodeLengthRule) Check(item *OutreachTarget) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachTargetCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ OutreachTargetRule = (*OutreachTargetCreatedAtRangeRule)(nil)

func (o *OutreachTargetCreatedAtRangeRule) Check(item *OutreachTarget) []string {
	value := item.CreatedAt
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("created at %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachTargetRequiredCodeRule struct {
	Message string
}

var _ OutreachTargetRule = (*OutreachTargetRequiredCodeRule)(nil)

func (o *OutreachTargetRequiredCodeRule) Check(item *OutreachTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachTargetRequiredAisleRule struct {
	Message string
}

var _ OutreachTargetRule = (*OutreachTargetRequiredAisleRule)(nil)

func (o *OutreachTargetRequiredAisleRule) Check(item *OutreachTarget) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachTargetValidator runs every rule of a outreach target.
type OutreachTargetValidator struct {
	Rules []OutreachTargetRule
}

func (o *OutreachTargetValidator) Validate(item *OutreachTarget) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachTargetValidator) RequireValid(item *OutreachTarget) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachTargetValidator) ValidateAll(items []*OutreachTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachTargetValidator() *OutreachTargetValidator {
	return &OutreachTargetValidator{
		Rules: []OutreachTargetRule{
			&OutreachTargetTitleLengthRule{MaxLength: 16},
			&OutreachTargetRequiredTitleRule{Message: "outreach target needs this field"},
			&OutreachTargetCodeLengthRule{MaxLength: 64},
			&OutreachTargetCreatedAtRangeRule{Min: 255, Max: 255},
			&OutreachTargetRequiredCodeRule{Message: "outreach target needs a value"},
			&OutreachTargetRequiredAisleRule{Message: "outreach target needs this field"},
		},
	}
}

// OutreachTargetStore keeps outreach targets by code.
type OutreachTargetStore interface {
	Find(code string) (*OutreachTarget, bool)
	Save(item *OutreachTarget)
	Remove(code string) bool
	List() []*OutreachTarget
}

// MemoryOutreachTargetStore keeps records in memory, in the order they were first saved.
type MemoryOutreachTargetStore struct {
	Items map[string]*OutreachTarget
	Order []string
}

var _ OutreachTargetStore = (*MemoryOutreachTargetStore)(nil)

func (m *MemoryOutreachTargetStore) Find(code string) (*OutreachTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachTargetStore) Save(item *OutreachTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachTargetStore) Remove(code string) bool {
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

func (m *MemoryOutreachTargetStore) List() []*OutreachTarget {
	out := []*OutreachTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachTargetStore() OutreachTargetStore {
	return &MemoryOutreachTargetStore{Items: map[string]*OutreachTarget{}, Order: []string{}}
}

// CachedOutreachTargetStore serves reads from a short-lived cache in front of another store.
type CachedOutreachTargetStore struct {
	Inner  OutreachTargetStore
	Cache  *cache.TTLCache[*OutreachTarget]
	Hits   int
	Misses int
}

var _ OutreachTargetStore = (*CachedOutreachTargetStore)(nil)

func (c *CachedOutreachTargetStore) Find(code string) (*OutreachTarget, bool) {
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

func (c *CachedOutreachTargetStore) Save(item *OutreachTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachTargetStore) List() []*OutreachTarget {
	return c.Inner.List()
}

func NewCachedOutreachTargetStore(inner OutreachTargetStore, ttl int, clockValue clock.Clock) OutreachTargetStore {
	return &CachedOutreachTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachTarget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachTargetQuery selects outreach targets. Empty fields match all.
type OutreachTargetQuery struct {
	Title        string
	MinCreatedAt int
	Statuses     []string
	Limit        int
}

func (o *OutreachTargetQuery) Matches(item *OutreachTarget) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.CreatedAt < o.MinCreatedAt {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachTargetQuery) Apply(items []*OutreachTarget) []*OutreachTarget {
	matched := collections.Filter(items, func(candidate *OutreachTarget) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachTargets(store OutreachTargetStore, query *OutreachTargetQuery) []*OutreachTarget {
	return query.Apply(store.List())
}

// OutreachTargetStep is one step of the outreach target calculation.
type OutreachTargetStep interface {
	Describe() string
	Adjust(item *OutreachTarget, value float64) float64
}

type FlaggedOutreachTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachTargetStep = (*FlaggedOutreachTargetAdjuster)(nil)

func (f *FlaggedOutreachTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachTargetAdjuster) Adjust(item *OutreachTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapOutreachTargetAdjuster struct {
	Cap float64
}

var _ OutreachTargetStep = (*CapOutreachTargetAdjuster)(nil)

func (c *CapOutreachTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachTargetAdjuster) Adjust(item *OutreachTarget, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumOutreachTargetAdjuster struct {
	Minimum float64
}

var _ OutreachTargetStep = (*MinimumOutreachTargetAdjuster)(nil)

func (m *MinimumOutreachTargetAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachTargetAdjuster) Adjust(item *OutreachTarget, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type OutreachTargetMaximumOffsetAdjuster struct {
	Weight float64
}

var _ OutreachTargetStep = (*OutreachTargetMaximumOffsetAdjuster)(nil)

func (o *OutreachTargetMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", o.Weight)
}

func (o *OutreachTargetMaximumOffsetAdjuster) Adjust(item *OutreachTarget, value float64) float64 {
	return value + item.Maximum*o.Weight
}

type RoundingOutreachTargetAdjuster struct {
	Step float64
}

var _ OutreachTargetStep = (*RoundingOutreachTargetAdjuster)(nil)

func (r *RoundingOutreachTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOutreachTargetAdjuster) Adjust(item *OutreachTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleOutreachTargetAdjuster struct {
	Factors map[string]float64
}

var _ OutreachTargetStep = (*TitleOutreachTargetAdjuster)(nil)

func (tota *TitleOutreachTargetAdjuster) Describe() string {
	return "by title"
}

func (tota *TitleOutreachTargetAdjuster) Adjust(item *OutreachTarget, value float64) float64 {
	factor, ok := tota.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OutreachTargetEngine runs the outreach target steps in order and keeps a trace of each.
type OutreachTargetEngine struct {
	Steps   []OutreachTargetStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachTargetEngine) Price(item *OutreachTarget) float64 {
	current := item.NetExposure()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OutreachTargetEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachTargetEngine) EvaluateAll(items []*OutreachTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOutreachTargetEngine(flagsValue *flags.Registry) *OutreachTargetEngine {
	return &OutreachTargetEngine{
		Steps: []OutreachTargetStep{
			&FlaggedOutreachTargetAdjuster{Flags: flagsValue, Flag: "outreach-target-global", Percent: -8.0},
			&CapOutreachTargetAdjuster{Cap: 10190.0},
			&MinimumOutreachTargetAdjuster{Minimum: 4.9},
			&OutreachTargetMaximumOffsetAdjuster{Weight: 1.38},
			&RoundingOutreachTargetAdjuster{Step: 0.25},
			&TitleOutreachTargetAdjuster{
				Factors: map[string]float64{"retail": 1.16, "north": 1.33, "east": 1.27},
			},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 83388.4,
	}
}

// OutreachTargetView how screens and exports show a outreach target.
type OutreachTargetView struct {
	Code        string
	Title       string
	Rate        string
	Weight      string
	Maximum     string
	Aisle       string
	CreatedAt   string
	Budget      string
	Cost        string
	Threshold   string
	StatusLabel string
}

func ToOutreachTargetView(item *OutreachTarget) *OutreachTargetView {
	return &OutreachTargetView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 80),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Aisle:       text.Truncate(item.Aisle, 120),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachTargetViews(items []*OutreachTarget) []*OutreachTargetView {
	views := []*OutreachTargetView{}
	for _, item := range items {
		views = append(views, ToOutreachTargetView(item))
	}
	return views
}

func SumOutreachTargetView(view *OutreachTargetView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedRate + parsedWeight + parsedMaximum, nil
}

// OutreachTargetReport totals of outreach targets by title.
type OutreachTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachTargetReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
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

func BuildOutreachTargetReport(title string, items []*OutreachTarget, clockValue clock.Clock) *OutreachTargetReport {
	groups := collections.GroupBy(items, func(entry *OutreachTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachTarget) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OutreachTargetService moves outreach targets through their life cycle and keeps a journal of what it did.
type OutreachTargetService struct {
	Store     OutreachTargetStore
	Validator *OutreachTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachTargetEngine
}

func (o *OutreachTargetService) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachTargetService) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach target %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachTargetStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OutreachTargetService) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach target %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachTargetStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OutreachTargetService) Quote(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach target %v not found", code)
	}
	result := o.Engine.Price(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachTargetService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewOutreachTargetService(store OutreachTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *OutreachTargetService {
	return &OutreachTargetService{
		Store:     store,
		Validator: DefaultOutreachTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachTargetEngine(flagsValue),
	}
}

func OutreachTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OutreachTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// ProbeOutreachTarget runs the default retry policy against a probe that succeeds late.
func ProbeOutreachTarget() int {
	policy := retry.DefaultPolicy("outreach-target")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
