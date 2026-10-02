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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalDelistingEstimateStatus where a seasonal delisting estimate is in its life cycle.
type SeasonalDelistingEstimateStatus string

const (
	SeasonalDelistingEstimateStatusDraft     SeasonalDelistingEstimateStatus = "draft"
	SeasonalDelistingEstimateStatusPending   SeasonalDelistingEstimateStatus = "pending"
	SeasonalDelistingEstimateStatusActive    SeasonalDelistingEstimateStatus = "active"
	SeasonalDelistingEstimateStatusSuspended SeasonalDelistingEstimateStatus = "suspended"
	SeasonalDelistingEstimateStatusClosed    SeasonalDelistingEstimateStatus = "closed"
)

// SeasonalDelistingEstimate is one seasonal delisting estimate, with what the planners need to act on it.
type SeasonalDelistingEstimate struct {
	Code         string
	Label        string
	Active       bool
	FloorValue   float64
	TaxCode      string
	PackSize     int
	Weight       float64
	Attempts     int
	Currency     string
	LeadTimeDays int
	Status       SeasonalDelistingEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalDelistingEstimate) IsTerminal() bool {
	switch s.Status {
	case SeasonalDelistingEstimateStatusClosed:
		return true
	}
	return false
}

func (s *SeasonalDelistingEstimate) CanMoveTo(next SeasonalDelistingEstimateStatus) bool {
	switch s.Status {
	case SeasonalDelistingEstimateStatusDraft:
		switch next {
		case SeasonalDelistingEstimateStatusPending:
			return true
		}
		return false
	case SeasonalDelistingEstimateStatusPending:
		return next == SeasonalDelistingEstimateStatusActive || next == SeasonalDelistingEstimateStatusClosed
	case SeasonalDelistingEstimateStatusActive:
		return next == SeasonalDelistingEstimateStatusSuspended
	case SeasonalDelistingEstimateStatusSuspended:
		switch next {
		case SeasonalDelistingEstimateStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalDelistingEstimate) MoveTo(next SeasonalDelistingEstimateStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal delisting estimate %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalDelistingEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SeasonalDelistingEstimate) AdjustedVolume() float64 {
	return math.Round((float64(s.PackSize)-s.Weight)*100) / 100
}

func (s *SeasonalDelistingEstimate) Copy() *SeasonalDelistingEstimate {
	return &SeasonalDelistingEstimate{
		Code:         s.Code,
		Label:        s.Label,
		Active:       s.Active,
		FloorValue:   s.FloorValue,
		TaxCode:      s.TaxCode,
		PackSize:     s.PackSize,
		Weight:       s.Weight,
		Attempts:     s.Attempts,
		Currency:     s.Currency,
		LeadTimeDays: s.LeadTimeDays,
		Status:       s.Status,
	}
}

func (s *SeasonalDelistingEstimate) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSeasonalDelistingEstimate starts a seasonal delisting estimate in status draft.
func NewSeasonalDelistingEstimate(code string, label string) *SeasonalDelistingEstimate {
	return &SeasonalDelistingEstimate{
		Code:         code,
		Label:        label,
		Active:       false,
		FloorValue:   0.0,
		TaxCode:      "",
		PackSize:     0,
		Weight:       0.0,
		Attempts:     0,
		Currency:     "",
		LeadTimeDays: 0,
		Status:       SeasonalDelistingEstimateStatusDraft,
	}
}

// SeasonalDelistingEstimateRule is a rule a seasonal delisting estimate must pass. Check returns its
// problems, or none.
type SeasonalDelistingEstimateRule interface {
	Check(item *SeasonalDelistingEstimate) []string
}

type SeasonalDelistingEstimateWeightRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalDelistingEstimateRule = (*SeasonalDelistingEstimateWeightRangeRule)(nil)

func (s *SeasonalDelistingEstimateWeightRangeRule) Check(item *SeasonalDelistingEstimate) []string {
	value := item.Weight
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("weight %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("weight %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalDelistingEstimateLabelLengthRule struct {
	MaxLength int
}

var _ SeasonalDelistingEstimateRule = (*SeasonalDelistingEstimateLabelLengthRule)(nil)

func (s *SeasonalDelistingEstimateLabelLengthRule) Check(item *SeasonalDelistingEstimate) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SeasonalDelistingEstimateAllowedCodeRule struct {
	Allowed []string
}

var _ SeasonalDelistingEstimateRule = (*SeasonalDelistingEstimateAllowedCodeRule)(nil)

func (s *SeasonalDelistingEstimateAllowedCodeRule) Check(item *SeasonalDelistingEstimate) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// SeasonalDelistingEstimateValidator runs every rule of a seasonal delisting estimate.
type SeasonalDelistingEstimateValidator struct {
	Rules []SeasonalDelistingEstimateRule
}

func (s *SeasonalDelistingEstimateValidator) Validate(item *SeasonalDelistingEstimate) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalDelistingEstimateValidator) RequireValid(item *SeasonalDelistingEstimate) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalDelistingEstimateValidator) ValidateAll(items []*SeasonalDelistingEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalDelistingEstimateValidator() *SeasonalDelistingEstimateValidator {
	return &SeasonalDelistingEstimateValidator{
		Rules: []SeasonalDelistingEstimateRule{
			&SeasonalDelistingEstimateWeightRangeRule{Min: 9.8, Max: 3510.2},
			&SeasonalDelistingEstimateLabelLengthRule{MaxLength: 3600},
			&SeasonalDelistingEstimateAllowedCodeRule{Allowed: []string{"batched", "batched"}},
		},
	}
}

// SeasonalDelistingEstimateStore keeps seasonal delisting estimates by code.
type SeasonalDelistingEstimateStore interface {
	Find(code string) (*SeasonalDelistingEstimate, bool)
	Save(item *SeasonalDelistingEstimate)
	Remove(code string) bool
	List() []*SeasonalDelistingEstimate
}

// MemorySeasonalDelistingEstimateStore keeps records in memory, in the order they were first saved.
type MemorySeasonalDelistingEstimateStore struct {
	Items map[string]*SeasonalDelistingEstimate
	Order []string
}

var _ SeasonalDelistingEstimateStore = (*MemorySeasonalDelistingEstimateStore)(nil)

func (m *MemorySeasonalDelistingEstimateStore) Find(code string) (*SeasonalDelistingEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalDelistingEstimateStore) Save(item *SeasonalDelistingEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalDelistingEstimateStore) Remove(code string) bool {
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

func (m *MemorySeasonalDelistingEstimateStore) List() []*SeasonalDelistingEstimate {
	out := []*SeasonalDelistingEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalDelistingEstimateStore() SeasonalDelistingEstimateStore {
	return &MemorySeasonalDelistingEstimateStore{
		Items: map[string]*SeasonalDelistingEstimate{},
		Order: []string{},
	}
}

// CachedSeasonalDelistingEstimateStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalDelistingEstimateStore struct {
	Inner  SeasonalDelistingEstimateStore
	Cache  *cache.TTLCache[*SeasonalDelistingEstimate]
	Hits   int
	Misses int
}

var _ SeasonalDelistingEstimateStore = (*CachedSeasonalDelistingEstimateStore)(nil)

func (c *CachedSeasonalDelistingEstimateStore) Find(code string) (*SeasonalDelistingEstimate, bool) {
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

func (c *CachedSeasonalDelistingEstimateStore) Save(item *SeasonalDelistingEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalDelistingEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalDelistingEstimateStore) List() []*SeasonalDelistingEstimate {
	return c.Inner.List()
}

func NewCachedSeasonalDelistingEstimateStore(inner SeasonalDelistingEstimateStore, ttl int, clockValue clock.Clock) SeasonalDelistingEstimateStore {
	return &CachedSeasonalDelistingEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalDelistingEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalDelistingEstimateQuery selects seasonal delisting estimates. Empty fields match all.
type SeasonalDelistingEstimateQuery struct {
	Label       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (s *SeasonalDelistingEstimateQuery) Matches(item *SeasonalDelistingEstimate) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Attempts < s.MinAttempts {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalDelistingEstimateQuery) Apply(items []*SeasonalDelistingEstimate) []*SeasonalDelistingEstimate {
	matched := collections.Filter(items, func(candidate *SeasonalDelistingEstimate) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalDelistingEstimates(store SeasonalDelistingEstimateStore, query *SeasonalDelistingEstimateQuery) []*SeasonalDelistingEstimate {
	return query.Apply(store.List())
}

// SeasonalDelistingEstimateAdjuster is one step of the seasonal delisting estimate calculation.
type SeasonalDelistingEstimateAdjuster interface {
	Describe() string
	Adjust(item *SeasonalDelistingEstimate, value float64) float64
}

type LabelSeasonalDelistingEstimateAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalDelistingEstimateAdjuster = (*LabelSeasonalDelistingEstimateAdjuster)(nil)

func (l *LabelSeasonalDelistingEstimateAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSeasonalDelistingEstimateAdjuster) Adjust(item *SeasonalDelistingEstimate, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedSeasonalDelistingEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SeasonalDelistingEstimateAdjuster = (*FlaggedSeasonalDelistingEstimateAdjuster)(nil)

func (f *FlaggedSeasonalDelistingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSeasonalDelistingEstimateAdjuster) Adjust(item *SeasonalDelistingEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapSeasonalDelistingEstimateAdjuster struct {
	Cap float64
}

var _ SeasonalDelistingEstimateAdjuster = (*CapSeasonalDelistingEstimateAdjuster)(nil)

func (c *CapSeasonalDelistingEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalDelistingEstimateAdjuster) Adjust(item *SeasonalDelistingEstimate, value float64) float64 {
	return min(value, c.Cap)
}

// SeasonalDelistingEstimateEngine runs the seasonal delisting estimate steps in order and keeps a trace of
// each.
type SeasonalDelistingEstimateEngine struct {
	Steps   []SeasonalDelistingEstimateAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalDelistingEstimateEngine) Price(item *SeasonalDelistingEstimate) float64 {
	current := item.AdjustedVolume()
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

func (s *SeasonalDelistingEstimateEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalDelistingEstimateEngine) EvaluateAll(items []*SeasonalDelistingEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultSeasonalDelistingEstimateEngine(flagsValue *flags.Registry) *SeasonalDelistingEstimateEngine {
	return &SeasonalDelistingEstimateEngine{
		Steps: []SeasonalDelistingEstimateAdjuster{
			&LabelSeasonalDelistingEstimateAdjuster{Factors: map[string]float64{"west": 0.83, "south": 0.75}},
			&FlaggedSeasonalDelistingEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "seasonal-delisting-estimate-tiered",
				Percent: -9.5,
			},
			&CapSeasonalDelistingEstimateAdjuster{Cap: 21179.0},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 3235.2,
	}
}

// SeasonalDelistingEstimateView how screens and exports show a seasonal delisting estimate.
type SeasonalDelistingEstimateView struct {
	Code             string
	Label            string
	ActiveText       string
	FloorValueText   string
	TaxCode          string
	PackSize         string
	Weight           string
	AttemptsText     string
	Currency         string
	LeadTimeDaysText string
	StatusLabel      string
}

func ToSeasonalDelistingEstimateView(item *SeasonalDelistingEstimate) *SeasonalDelistingEstimateView {
	return &SeasonalDelistingEstimateView{
		Code:             item.Code,
		Label:            item.Label,
		ActiveText:       fmt.Sprintf("%v", item.Active),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		TaxCode:          item.TaxCode,
		PackSize:         strconv.Itoa(item.PackSize),
		Weight:           strconv.FormatFloat(item.Weight, 'f', 2, 64),
		AttemptsText:     strconv.Itoa(item.Attempts),
		Currency:         item.Currency,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalDelistingEstimateViews(items []*SeasonalDelistingEstimate) []*SeasonalDelistingEstimateView {
	views := []*SeasonalDelistingEstimateView{}
	for _, item := range items {
		views = append(views, ToSeasonalDelistingEstimateView(item))
	}
	return views
}

func SumSeasonalDelistingEstimateView(view *SeasonalDelistingEstimateView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedFloorValue + float64(parsedPackSize) + parsedWeight, nil
}

// SeasonalDelistingEstimateReport totals of seasonal delisting estimates by label.
type SeasonalDelistingEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalDelistingEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalDelistingEstimateReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"label", "count", "total", "share"})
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

func BuildSeasonalDelistingEstimateReport(title string, items []*SeasonalDelistingEstimate, clockValue clock.Clock) *SeasonalDelistingEstimateReport {
	groups := collections.GroupBy(items, func(entry *SeasonalDelistingEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalDelistingEstimate) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalDelistingEstimateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalDelistingEstimateWorkflow moves seasonal delisting estimates through their life cycle and keeps a
// journal of what it did.
type SeasonalDelistingEstimateWorkflow struct {
	Store     SeasonalDelistingEstimateStore
	Validator *SeasonalDelistingEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalDelistingEstimateEngine
}

func (s *SeasonalDelistingEstimateWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalDelistingEstimateWorkflow) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal delisting estimate %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalDelistingEstimateStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *SeasonalDelistingEstimateWorkflow) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal delisting estimate %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalDelistingEstimateStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *SeasonalDelistingEstimateWorkflow) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal delisting estimate %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalDelistingEstimateWorkflow) ReviewStale(cutoff int) int {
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

func NewSeasonalDelistingEstimateWorkflow(store SeasonalDelistingEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *SeasonalDelistingEstimateWorkflow {
	return &SeasonalDelistingEstimateWorkflow{
		Store:     store,
		Validator: DefaultSeasonalDelistingEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalDelistingEstimateEngine(flagsValue),
	}
}

func MergeSeasonalDelistingEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func SeasonalDelistingEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.43
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifySeasonalDelistingEstimate names the band a seasonal delisting estimate score falls in.
func ClassifySeasonalDelistingEstimate(score float64) string {
	if score < 8.1 {
		return "elevated"
	}
	if score < 31.9 {
		return "watch"
	}
	return "high"
}
