// Package tiertemplate holds the scheduled seller tier template records of marketplace's seller tier work,
// and the rules, stores, and calculations around them.
package tiertemplate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledSellerTierTemplateStatus where a scheduled seller tier template is in its life cycle.
type ScheduledSellerTierTemplateStatus string

const (
	ScheduledSellerTierTemplateStatusProposed  ScheduledSellerTierTemplateStatus = "proposed"
	ScheduledSellerTierTemplateStatusApproved  ScheduledSellerTierTemplateStatus = "approved"
	ScheduledSellerTierTemplateStatusRejected  ScheduledSellerTierTemplateStatus = "rejected"
	ScheduledSellerTierTemplateStatusWithdrawn ScheduledSellerTierTemplateStatus = "withdrawn"
)

// ScheduledSellerTierTemplate is one scheduled seller tier template, with what the planners need to act on
// it.
type ScheduledSellerTierTemplate struct {
	Code     string
	Label    string
	Retries  int
	Segment  string
	PackSize int
	Reviewer string
	Status   ScheduledSellerTierTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledSellerTierTemplate) IsTerminal() bool {
	switch s.Status {
	case ScheduledSellerTierTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (s *ScheduledSellerTierTemplate) CanMoveTo(next ScheduledSellerTierTemplateStatus) bool {
	switch s.Status {
	case ScheduledSellerTierTemplateStatusProposed:
		switch next {
		case ScheduledSellerTierTemplateStatusRejected:
			return true
		}
		return false
	case ScheduledSellerTierTemplateStatusApproved:
		switch next {
		case ScheduledSellerTierTemplateStatusRejected, ScheduledSellerTierTemplateStatusWithdrawn:
			return true
		}
		return false
	case ScheduledSellerTierTemplateStatusRejected:
		return next == ScheduledSellerTierTemplateStatusWithdrawn
	}
	return false
}

func (s *ScheduledSellerTierTemplate) MoveTo(next ScheduledSellerTierTemplateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled seller tier template %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledSellerTierTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Label)
}

func (s *ScheduledSellerTierTemplate) ProjectedVolume() float64 {
	return math.Round(float64(s.PackSize)*float64(s.Retries)*100) / 100
}

func (s *ScheduledSellerTierTemplate) Copy() *ScheduledSellerTierTemplate {
	return &ScheduledSellerTierTemplate{
		Code:     s.Code,
		Label:    s.Label,
		Retries:  s.Retries,
		Segment:  s.Segment,
		PackSize: s.PackSize,
		Reviewer: s.Reviewer,
		Status:   s.Status,
	}
}

func (s *ScheduledSellerTierTemplate) GroupKey() string {
	return text.Normalize(s.Segment)
}

// NewScheduledSellerTierTemplate starts a scheduled seller tier template in status proposed.
func NewScheduledSellerTierTemplate(code string, label string) *ScheduledSellerTierTemplate {
	return &ScheduledSellerTierTemplate{
		Code:     code,
		Label:    label,
		Retries:  0,
		Segment:  "",
		PackSize: 0,
		Reviewer: "",
		Status:   ScheduledSellerTierTemplateStatusProposed,
	}
}

// ScheduledSellerTierTemplateRule is a rule a scheduled seller tier template must pass. Check returns its
// problems, or none.
type ScheduledSellerTierTemplateRule interface {
	Check(item *ScheduledSellerTierTemplate) []string
}

type ScheduledSellerTierTemplateSegmentLengthRule struct {
	MaxLength int
}

var _ ScheduledSellerTierTemplateRule = (*ScheduledSellerTierTemplateSegmentLengthRule)(nil)

func (s *ScheduledSellerTierTemplateSegmentLengthRule) Check(item *ScheduledSellerTierTemplate) []string {
	size := len(item.Segment)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledSellerTierTemplateRequiredCodeRule struct {
	Message string
}

var _ ScheduledSellerTierTemplateRule = (*ScheduledSellerTierTemplateRequiredCodeRule)(nil)

func (s *ScheduledSellerTierTemplateRequiredCodeRule) Check(item *ScheduledSellerTierTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledSellerTierTemplateRetriesRangeRule struct {
	Min int
	Max int
}

var _ ScheduledSellerTierTemplateRule = (*ScheduledSellerTierTemplateRetriesRangeRule)(nil)

func (s *ScheduledSellerTierTemplateRetriesRangeRule) Check(item *ScheduledSellerTierTemplate) []string {
	value := item.Retries
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ScheduledSellerTierTemplateValidator runs every rule of a scheduled seller tier template.
type ScheduledSellerTierTemplateValidator struct {
	Rules []ScheduledSellerTierTemplateRule
}

func (s *ScheduledSellerTierTemplateValidator) Validate(item *ScheduledSellerTierTemplate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *ScheduledSellerTierTemplateValidator) RequireValid(item *ScheduledSellerTierTemplate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledSellerTierTemplateValidator) ValidateAll(items []*ScheduledSellerTierTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledSellerTierTemplateValidator() *ScheduledSellerTierTemplateValidator {
	return &ScheduledSellerTierTemplateValidator{
		Rules: []ScheduledSellerTierTemplateRule{
			&ScheduledSellerTierTemplateSegmentLengthRule{MaxLength: 86400},
			&ScheduledSellerTierTemplateRequiredCodeRule{
				Message: "scheduled seller tier template needs an entry",
			},
			&ScheduledSellerTierTemplateRetriesRangeRule{Min: 32, Max: 255},
		},
	}
}

// ScheduledSellerTierTemplateStore keeps scheduled seller tier templates by code.
type ScheduledSellerTierTemplateStore interface {
	Find(code string) (*ScheduledSellerTierTemplate, bool)
	Save(item *ScheduledSellerTierTemplate)
	Remove(code string) bool
	List() []*ScheduledSellerTierTemplate
}

// MemoryScheduledSellerTierTemplateStore keeps records in memory, in the order they were first saved.
type MemoryScheduledSellerTierTemplateStore struct {
	Items map[string]*ScheduledSellerTierTemplate
	Order []string
}

var _ ScheduledSellerTierTemplateStore = (*MemoryScheduledSellerTierTemplateStore)(nil)

func (m *MemoryScheduledSellerTierTemplateStore) Find(code string) (*ScheduledSellerTierTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledSellerTierTemplateStore) Save(item *ScheduledSellerTierTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledSellerTierTemplateStore) Remove(code string) bool {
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

func (m *MemoryScheduledSellerTierTemplateStore) List() []*ScheduledSellerTierTemplate {
	out := []*ScheduledSellerTierTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledSellerTierTemplateStore() ScheduledSellerTierTemplateStore {
	return &MemoryScheduledSellerTierTemplateStore{
		Items: map[string]*ScheduledSellerTierTemplate{},
		Order: []string{},
	}
}

// CachedScheduledSellerTierTemplateStore serves reads from a short-lived cache in front of another store.
type CachedScheduledSellerTierTemplateStore struct {
	Inner  ScheduledSellerTierTemplateStore
	Cache  *cache.TTLCache[*ScheduledSellerTierTemplate]
	Hits   int
	Misses int
}

var _ ScheduledSellerTierTemplateStore = (*CachedScheduledSellerTierTemplateStore)(nil)

func (c *CachedScheduledSellerTierTemplateStore) Find(code string) (*ScheduledSellerTierTemplate, bool) {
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

func (c *CachedScheduledSellerTierTemplateStore) Save(item *ScheduledSellerTierTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledSellerTierTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledSellerTierTemplateStore) List() []*ScheduledSellerTierTemplate {
	return c.Inner.List()
}

func NewCachedScheduledSellerTierTemplateStore(inner ScheduledSellerTierTemplateStore, ttl int, clockValue clock.Clock) ScheduledSellerTierTemplateStore {
	return &CachedScheduledSellerTierTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledSellerTierTemplate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledSellerTierTemplateQuery selects scheduled seller tier templates. Empty fields match all.
type ScheduledSellerTierTemplateQuery struct {
	Segment     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (s *ScheduledSellerTierTemplateQuery) Matches(item *ScheduledSellerTierTemplate) bool {
	if s.Segment != "" && text.Normalize(item.Segment) != text.Normalize(s.Segment) {
		return false
	}
	if item.PackSize < s.MinPackSize {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledSellerTierTemplateQuery) Apply(items []*ScheduledSellerTierTemplate) []*ScheduledSellerTierTemplate {
	matched := collections.Filter(items, func(candidate *ScheduledSellerTierTemplate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledSellerTierTemplates(store ScheduledSellerTierTemplateStore, query *ScheduledSellerTierTemplateQuery) []*ScheduledSellerTierTemplate {
	return query.Apply(store.List())
}

// ScheduledSellerTierTemplateStep is one step of the scheduled seller tier template calculation.
type ScheduledSellerTierTemplateStep interface {
	Describe() string
	Adjust(item *ScheduledSellerTierTemplate, value float64) float64
}

type SegmentScheduledSellerTierTemplateAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledSellerTierTemplateStep = (*SegmentScheduledSellerTierTemplateAdjuster)(nil)

func (s *SegmentScheduledSellerTierTemplateAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentScheduledSellerTierTemplateAdjuster) Adjust(item *ScheduledSellerTierTemplate, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedScheduledSellerTierTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledSellerTierTemplateStep = (*FlaggedScheduledSellerTierTemplateAdjuster)(nil)

func (f *FlaggedScheduledSellerTierTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledSellerTierTemplateAdjuster) Adjust(item *ScheduledSellerTierTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ScheduledSellerTierTemplateRetriesOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledSellerTierTemplateStep = (*ScheduledSellerTierTemplateRetriesOffsetAdjuster)(nil)

func (s *ScheduledSellerTierTemplateRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", s.Weight)
}

func (s *ScheduledSellerTierTemplateRetriesOffsetAdjuster) Adjust(item *ScheduledSellerTierTemplate, value float64) float64 {
	return value + float64(item.Retries)*s.Weight
}

type CapScheduledSellerTierTemplateAdjuster struct {
	Cap float64
}

var _ ScheduledSellerTierTemplateStep = (*CapScheduledSellerTierTemplateAdjuster)(nil)

func (c *CapScheduledSellerTierTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledSellerTierTemplateAdjuster) Adjust(item *ScheduledSellerTierTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentScheduledSellerTierTemplateAdjuster struct {
	Percent float64
}

var _ ScheduledSellerTierTemplateStep = (*PercentScheduledSellerTierTemplateAdjuster)(nil)

func (p *PercentScheduledSellerTierTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledSellerTierTemplateAdjuster) Adjust(item *ScheduledSellerTierTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingScheduledSellerTierTemplateAdjuster struct {
	Step float64
}

var _ ScheduledSellerTierTemplateStep = (*RoundingScheduledSellerTierTemplateAdjuster)(nil)

func (r *RoundingScheduledSellerTierTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledSellerTierTemplateAdjuster) Adjust(item *ScheduledSellerTierTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ScheduledSellerTierTemplateEngine runs the scheduled seller tier template steps in order and keeps a trace
// of each.
type ScheduledSellerTierTemplateEngine struct {
	Steps   []ScheduledSellerTierTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledSellerTierTemplateEngine) Compute(item *ScheduledSellerTierTemplate) float64 {
	current := item.ProjectedVolume()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScheduledSellerTierTemplateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledSellerTierTemplateEngine) EvaluateAll(items []*ScheduledSellerTierTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultScheduledSellerTierTemplateEngine(flagsValue *flags.Registry) *ScheduledSellerTierTemplateEngine {
	return &ScheduledSellerTierTemplateEngine{
		Steps: []ScheduledSellerTierTemplateStep{
			&SegmentScheduledSellerTierTemplateAdjuster{
				Factors: map[string]float64{"west": 1.15, "south": 1.15, "north": 1.31},
			},
			&FlaggedScheduledSellerTierTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-seller-tier-template-global",
				Percent: 9.5,
			},
			&ScheduledSellerTierTemplateRetriesOffsetAdjuster{Weight: 1.15},
			&CapScheduledSellerTierTemplateAdjuster{Cap: 41691.0},
			&PercentScheduledSellerTierTemplateAdjuster{Percent: -23.1},
			&RoundingScheduledSellerTierTemplateAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 55368.3,
	}
}

// ScheduledSellerTierTemplateView how screens and exports show a scheduled seller tier template.
type ScheduledSellerTierTemplateView struct {
	CodeText     string
	LabelText    string
	Retries      string
	Segment      string
	PackSizeText string
	ReviewerText string
	StatusLabel  string
}

func ToScheduledSellerTierTemplateView(item *ScheduledSellerTierTemplate) *ScheduledSellerTierTemplateView {
	return &ScheduledSellerTierTemplateView{
		CodeText:     text.Truncate(item.Code, 120),
		LabelText:    item.Label,
		Retries:      strconv.Itoa(item.Retries),
		Segment:      item.Segment,
		PackSizeText: strconv.Itoa(item.PackSize),
		ReviewerText: item.Reviewer,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledSellerTierTemplateViews(items []*ScheduledSellerTierTemplate) []*ScheduledSellerTierTemplateView {
	views := []*ScheduledSellerTierTemplateView{}
	for _, item := range items {
		views = append(views, ToScheduledSellerTierTemplateView(item))
	}
	return views
}

func SumScheduledSellerTierTemplateView(view *ScheduledSellerTierTemplateView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedRetries) + float64(parsedPackSize), nil
}

// ScheduledSellerTierTemplateReport totals of scheduled seller tier templates by segment.
type ScheduledSellerTierTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledSellerTierTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledSellerTierTemplateReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildScheduledSellerTierTemplateReport(title string, items []*ScheduledSellerTierTemplate, clockValue clock.Clock) *ScheduledSellerTierTemplateReport {
	groups := collections.GroupBy(items, func(entry *ScheduledSellerTierTemplate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledSellerTierTemplate) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledSellerTierTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledSellerTierTemplateManager moves scheduled seller tier templates through their life cycle and keeps
// a journal of what it did.
type ScheduledSellerTierTemplateManager struct {
	Store     ScheduledSellerTierTemplateStore
	Validator *ScheduledSellerTierTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledSellerTierTemplateEngine
}

func (s *ScheduledSellerTierTemplateManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledSellerTierTemplateManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled seller tier template %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledSellerTierTemplateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (s *ScheduledSellerTierTemplateManager) Settle(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled seller tier template %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledSellerTierTemplateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (s *ScheduledSellerTierTemplateManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled seller tier template %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledSellerTierTemplateManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewScheduledSellerTierTemplateManager(store ScheduledSellerTierTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledSellerTierTemplateManager {
	return &ScheduledSellerTierTemplateManager{
		Store:     store,
		Validator: DefaultScheduledSellerTierTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledSellerTierTemplateEngine(flagsValue),
	}
}

// ClassifyScheduledSellerTierTemplate names the band a scheduled seller tier template score falls in.
func ClassifyScheduledSellerTierTemplate(score float64) string {
	if score < 39.3 {
		return "elevated"
	}
	if score < 93.6 {
		return "minimal"
	}
	return "watch"
}

// ProbeScheduledSellerTierTemplate runs the default retry policy against a probe that succeeds late.
func ProbeScheduledSellerTierTemplate() int {
	policy := retry.DefaultPolicy("scheduled-seller-tier-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
