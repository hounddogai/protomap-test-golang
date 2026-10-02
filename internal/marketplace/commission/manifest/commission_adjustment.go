package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CommissionAdjustmentStatus where a commission adjustment is in its life cycle.
type CommissionAdjustmentStatus string

const (
	CommissionAdjustmentStatusOpen     CommissionAdjustmentStatus = "open"
	CommissionAdjustmentStatusInReview CommissionAdjustmentStatus = "in_review"
	CommissionAdjustmentStatusResolved CommissionAdjustmentStatus = "resolved"
	CommissionAdjustmentStatusReopened CommissionAdjustmentStatus = "reopened"
	CommissionAdjustmentStatusArchived CommissionAdjustmentStatus = "archived"
)

// CommissionAdjustment is one commission adjustment, with what the planners need to act on it.
type CommissionAdjustment struct {
	Code         string
	Label        string
	Rate         float64
	Region       string
	ContactEmail string
	Status       CommissionAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CommissionAdjustment) IsTerminal() bool {
	switch c.Status {
	case CommissionAdjustmentStatusArchived:
		return true
	}
	return false
}

func (c *CommissionAdjustment) CanMoveTo(next CommissionAdjustmentStatus) bool {
	switch c.Status {
	case CommissionAdjustmentStatusOpen:
		return next == CommissionAdjustmentStatusResolved || next == CommissionAdjustmentStatusArchived
	case CommissionAdjustmentStatusInReview:
		switch next {
		case CommissionAdjustmentStatusResolved, CommissionAdjustmentStatusArchived:
			return true
		}
		return false
	case CommissionAdjustmentStatusResolved:
		switch next {
		case CommissionAdjustmentStatusReopened, CommissionAdjustmentStatusArchived:
			return true
		}
		return false
	case CommissionAdjustmentStatusReopened:
		return next == CommissionAdjustmentStatusArchived
	}
	return false
}

func (c *CommissionAdjustment) MoveTo(next CommissionAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("commission adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CommissionAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CommissionAdjustment) MeasuredValue() float64 {
	return c.Rate
}

func (c *CommissionAdjustment) Copy() *CommissionAdjustment {
	return &CommissionAdjustment{
		Code:         c.Code,
		Label:        c.Label,
		Rate:         c.Rate,
		Region:       c.Region,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *CommissionAdjustment) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCommissionAdjustment starts a commission adjustment in status open.
func NewCommissionAdjustment(code string, label string) *CommissionAdjustment {
	return &CommissionAdjustment{
		Code:         code,
		Label:        label,
		Rate:         0.0,
		Region:       "",
		ContactEmail: "",
		Status:       CommissionAdjustmentStatusOpen,
	}
}

// CommissionAdjustmentRule is a rule a commission adjustment must pass. Check returns its problems, or none.
type CommissionAdjustmentRule interface {
	Check(item *CommissionAdjustment) []string
}

type CommissionAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ CommissionAdjustmentRule = (*CommissionAdjustmentCodePrefixRule)(nil)

func (c *CommissionAdjustmentCodePrefixRule) Check(item *CommissionAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CommissionAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ CommissionAdjustmentRule = (*CommissionAdjustmentLabelLengthRule)(nil)

func (c *CommissionAdjustmentLabelLengthRule) Check(item *CommissionAdjustment) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionAdjustmentContactEmailLengthRule struct {
	MaxLength int
}

var _ CommissionAdjustmentRule = (*CommissionAdjustmentContactEmailLengthRule)(nil)

func (c *CommissionAdjustmentContactEmailLengthRule) Check(item *CommissionAdjustment) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CommissionAdjustmentRateRangeRule struct {
	Min float64
	Max float64
}

var _ CommissionAdjustmentRule = (*CommissionAdjustmentRateRangeRule)(nil)

func (c *CommissionAdjustmentRateRangeRule) Check(item *CommissionAdjustment) []string {
	value := item.Rate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CommissionAdjustmentRequiredLabelRule struct {
	Message string
}

var _ CommissionAdjustmentRule = (*CommissionAdjustmentRequiredLabelRule)(nil)

func (c *CommissionAdjustmentRequiredLabelRule) Check(item *CommissionAdjustment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CommissionAdjustmentRequiredCodeRule struct {
	Message string
}

var _ CommissionAdjustmentRule = (*CommissionAdjustmentRequiredCodeRule)(nil)

func (c *CommissionAdjustmentRequiredCodeRule) Check(item *CommissionAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CommissionAdjustmentValidator runs every rule of a commission adjustment.
type CommissionAdjustmentValidator struct {
	Rules []CommissionAdjustmentRule
}

func (c *CommissionAdjustmentValidator) Validate(item *CommissionAdjustment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CommissionAdjustmentValidator) RequireValid(item *CommissionAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CommissionAdjustmentValidator) ValidateAll(items []*CommissionAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCommissionAdjustmentValidator() *CommissionAdjustmentValidator {
	return &CommissionAdjustmentValidator{
		Rules: []CommissionAdjustmentRule{
			&CommissionAdjustmentCodePrefixRule{Prefix: "REF"},
			&CommissionAdjustmentLabelLengthRule{MaxLength: 32},
			&CommissionAdjustmentContactEmailLengthRule{MaxLength: 32},
			&CommissionAdjustmentRateRangeRule{Min: 2.8, Max: 1940.4},
			&CommissionAdjustmentRequiredLabelRule{Message: "commission adjustment needs this field"},
			&CommissionAdjustmentRequiredCodeRule{Message: "commission adjustment needs this field"},
		},
	}
}

// CommissionAdjustmentStore keeps commission adjustments by code.
type CommissionAdjustmentStore interface {
	Find(code string) (*CommissionAdjustment, bool)
	Save(item *CommissionAdjustment)
	Remove(code string) bool
	List() []*CommissionAdjustment
}

// MemoryCommissionAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryCommissionAdjustmentStore struct {
	Items map[string]*CommissionAdjustment
	Order []string
}

var _ CommissionAdjustmentStore = (*MemoryCommissionAdjustmentStore)(nil)

func (m *MemoryCommissionAdjustmentStore) Find(code string) (*CommissionAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCommissionAdjustmentStore) Save(item *CommissionAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCommissionAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryCommissionAdjustmentStore) List() []*CommissionAdjustment {
	out := []*CommissionAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCommissionAdjustmentStore() CommissionAdjustmentStore {
	return &MemoryCommissionAdjustmentStore{Items: map[string]*CommissionAdjustment{}, Order: []string{}}
}

// CachedCommissionAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedCommissionAdjustmentStore struct {
	Inner  CommissionAdjustmentStore
	Cache  *cache.TTLCache[*CommissionAdjustment]
	Hits   int
	Misses int
}

var _ CommissionAdjustmentStore = (*CachedCommissionAdjustmentStore)(nil)

func (c *CachedCommissionAdjustmentStore) Find(code string) (*CommissionAdjustment, bool) {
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

func (c *CachedCommissionAdjustmentStore) Save(item *CommissionAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCommissionAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCommissionAdjustmentStore) List() []*CommissionAdjustment {
	return c.Inner.List()
}

func NewCachedCommissionAdjustmentStore(inner CommissionAdjustmentStore, ttl int, clockValue clock.Clock) CommissionAdjustmentStore {
	return &CachedCommissionAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CommissionAdjustment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CommissionAdjustmentQuery selects commission adjustments. Empty fields match all.
type CommissionAdjustmentQuery struct {
	Region   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (c *CommissionAdjustmentQuery) Matches(item *CommissionAdjustment) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Rate < c.MinRate {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CommissionAdjustmentQuery) Apply(items []*CommissionAdjustment) []*CommissionAdjustment {
	matched := collections.Filter(items, func(candidate *CommissionAdjustment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCommissionAdjustments(store CommissionAdjustmentStore, query *CommissionAdjustmentQuery) []*CommissionAdjustment {
	return query.Apply(store.List())
}

// CommissionAdjustmentAdjuster is one step of the commission adjustment calculation.
type CommissionAdjustmentAdjuster interface {
	Describe() string
	Adjust(item *CommissionAdjustment, value float64) float64
}

type FlaggedCommissionAdjustmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CommissionAdjustmentAdjuster = (*FlaggedCommissionAdjustmentAdjuster)(nil)

func (f *FlaggedCommissionAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCommissionAdjustmentAdjuster) Adjust(item *CommissionAdjustment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCommissionAdjustmentAdjuster struct {
	Cap float64
}

var _ CommissionAdjustmentAdjuster = (*CapCommissionAdjustmentAdjuster)(nil)

func (c *CapCommissionAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCommissionAdjustmentAdjuster) Adjust(item *CommissionAdjustment, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumCommissionAdjustmentAdjuster struct {
	Minimum float64
}

var _ CommissionAdjustmentAdjuster = (*MinimumCommissionAdjustmentAdjuster)(nil)

func (m *MinimumCommissionAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCommissionAdjustmentAdjuster) Adjust(item *CommissionAdjustment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentCommissionAdjustmentAdjuster struct {
	Percent float64
}

var _ CommissionAdjustmentAdjuster = (*PercentCommissionAdjustmentAdjuster)(nil)

func (p *PercentCommissionAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCommissionAdjustmentAdjuster) Adjust(item *CommissionAdjustment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCommissionAdjustmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CommissionAdjustmentAdjuster = (*TieredCommissionAdjustmentAdjuster)(nil)

func (tcaa *TieredCommissionAdjustmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredCommissionAdjustmentAdjuster) Adjust(item *CommissionAdjustment, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

// CommissionAdjustmentEngine runs the commission adjustment steps in order and keeps a trace of each.
type CommissionAdjustmentEngine struct {
	Steps   []CommissionAdjustmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CommissionAdjustmentEngine) Evaluate(item *CommissionAdjustment) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CommissionAdjustmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CommissionAdjustmentEngine) EvaluateAll(items []*CommissionAdjustment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCommissionAdjustmentEngine(flagsValue *flags.Registry) *CommissionAdjustmentEngine {
	return &CommissionAdjustmentEngine{
		Steps: []CommissionAdjustmentAdjuster{
			&FlaggedCommissionAdjustmentAdjuster{
				Flags:   flagsValue,
				Flag:    "commission-adjustment-legacy",
				Percent: 2.9,
			},
			&CapCommissionAdjustmentAdjuster{Cap: 21562.0},
			&MinimumCommissionAdjustmentAdjuster{Minimum: 17.9},
			&PercentCommissionAdjustmentAdjuster{Percent: 7.2},
			&TieredCommissionAdjustmentAdjuster{
				Bounds: []float64{3209.0, 3909.0, 7201.0, 7701.0},
				Rates:  []float64{1.1, 1.04, 1.16, 0.91},
			},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 76997.4,
	}
}

// CommissionAdjustmentView how screens and exports show a commission adjustment.
type CommissionAdjustmentView struct {
	Code         string
	Label        string
	RateText     string
	RegionText   string
	ContactEmail string
	StatusLabel  string
}

func ToCommissionAdjustmentView(item *CommissionAdjustment) *CommissionAdjustmentView {
	return &CommissionAdjustmentView{
		Code:         item.Code,
		Label:        item.Label,
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		RegionText:   item.Region,
		ContactEmail: item.ContactEmail,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCommissionAdjustmentViews(items []*CommissionAdjustment) []*CommissionAdjustmentView {
	views := []*CommissionAdjustmentView{}
	for _, item := range items {
		views = append(views, ToCommissionAdjustmentView(item))
	}
	return views
}

func SumCommissionAdjustmentView(view *CommissionAdjustmentView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedRate, nil
}

// CommissionAdjustmentReport totals of commission adjustments by region.
type CommissionAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CommissionAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CommissionAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCommissionAdjustmentReport(title string, items []*CommissionAdjustment, clockValue clock.Clock) *CommissionAdjustmentReport {
	groups := collections.GroupBy(items, func(entry *CommissionAdjustment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CommissionAdjustment) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CommissionAdjustmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CommissionAdjustmentService moves commission adjustments through their life cycle and keeps a journal of
// what it did.
type CommissionAdjustmentService struct {
	Store     CommissionAdjustmentStore
	Validator *CommissionAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CommissionAdjustmentEngine
}

func (c *CommissionAdjustmentService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CommissionAdjustmentService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission adjustment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CommissionAdjustmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CommissionAdjustmentService) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("commission adjustment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CommissionAdjustmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CommissionAdjustmentService) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("commission adjustment %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CommissionAdjustmentService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCommissionAdjustmentService(store CommissionAdjustmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *CommissionAdjustmentService {
	return &CommissionAdjustmentService{
		Store:     store,
		Validator: DefaultCommissionAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCommissionAdjustmentEngine(flagsValue),
	}
}

func CommissionAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func CommissionAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func CommissionAdjustmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.82
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
