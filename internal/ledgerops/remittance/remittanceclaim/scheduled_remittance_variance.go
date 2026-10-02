package remittanceclaim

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

// ScheduledRemittanceVarianceStatus where a scheduled remittance variance is in its life cycle.
type ScheduledRemittanceVarianceStatus string

const (
	ScheduledRemittanceVarianceStatusIdle     ScheduledRemittanceVarianceStatus = "idle"
	ScheduledRemittanceVarianceStatusWarming  ScheduledRemittanceVarianceStatus = "warming"
	ScheduledRemittanceVarianceStatusReady    ScheduledRemittanceVarianceStatus = "ready"
	ScheduledRemittanceVarianceStatusDraining ScheduledRemittanceVarianceStatus = "draining"
	ScheduledRemittanceVarianceStatusStopped  ScheduledRemittanceVarianceStatus = "stopped"
)

// ScheduledRemittanceVariance is a scheduled remittance variance as the remittance team keeps it.
type ScheduledRemittanceVariance struct {
	Code            string
	Label           string
	MarginRate      float64
	Approved        bool
	FloorValue      float64
	DurationMinutes int
	StoreID         string
	StartsAt        int
	Version         int
	Description     string
	Status          ScheduledRemittanceVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledRemittanceVariance) IsTerminal() bool {
	switch s.Status {
	case ScheduledRemittanceVarianceStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledRemittanceVariance) CanMoveTo(next ScheduledRemittanceVarianceStatus) bool {
	switch s.Status {
	case ScheduledRemittanceVarianceStatusIdle:
		return next == ScheduledRemittanceVarianceStatusWarming || next == ScheduledRemittanceVarianceStatusDraining
	case ScheduledRemittanceVarianceStatusWarming:
		switch next {
		case ScheduledRemittanceVarianceStatusReady, ScheduledRemittanceVarianceStatusDraining:
			return true
		}
		return false
	case ScheduledRemittanceVarianceStatusReady:
		switch next {
		case ScheduledRemittanceVarianceStatusDraining, ScheduledRemittanceVarianceStatusStopped:
			return true
		}
		return false
	case ScheduledRemittanceVarianceStatusDraining:
		return next == ScheduledRemittanceVarianceStatusStopped
	}
	return false
}

func (s *ScheduledRemittanceVariance) MoveTo(next ScheduledRemittanceVarianceStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled remittance variance %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	s.Version += 1
	return nil
}

func (s *ScheduledRemittanceVariance) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *ScheduledRemittanceVariance) WeightedTotal() float64 {
	return math.Round((float64(s.Version)+float64(s.StartsAt))*100) / 100
}

func (s *ScheduledRemittanceVariance) Copy() *ScheduledRemittanceVariance {
	return &ScheduledRemittanceVariance{
		Code:            s.Code,
		Label:           s.Label,
		MarginRate:      s.MarginRate,
		Approved:        s.Approved,
		FloorValue:      s.FloorValue,
		DurationMinutes: s.DurationMinutes,
		StoreID:         s.StoreID,
		StartsAt:        s.StartsAt,
		Version:         s.Version,
		Description:     s.Description,
		Status:          s.Status,
	}
}

func (s *ScheduledRemittanceVariance) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewScheduledRemittanceVariance starts a scheduled remittance variance in status idle.
func NewScheduledRemittanceVariance(code string, label string) *ScheduledRemittanceVariance {
	return &ScheduledRemittanceVariance{
		Code:            code,
		Label:           label,
		MarginRate:      0.0,
		Approved:        false,
		FloorValue:      0.0,
		DurationMinutes: 0,
		StoreID:         "",
		StartsAt:        0,
		Version:         0,
		Description:     "",
		Status:          ScheduledRemittanceVarianceStatusIdle,
	}
}

// ScheduledRemittanceVarianceRule is a rule a scheduled remittance variance must pass. Check returns its
// problems, or none.
type ScheduledRemittanceVarianceRule interface {
	Check(item *ScheduledRemittanceVariance) []string
}

type ScheduledRemittanceVarianceRequiredDescriptionRule struct {
	Message string
}

var _ ScheduledRemittanceVarianceRule = (*ScheduledRemittanceVarianceRequiredDescriptionRule)(nil)

func (s *ScheduledRemittanceVarianceRequiredDescriptionRule) Check(item *ScheduledRemittanceVariance) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ScheduledRemittanceVarianceCodePrefixRule struct {
	Prefix string
}

var _ ScheduledRemittanceVarianceRule = (*ScheduledRemittanceVarianceCodePrefixRule)(nil)

func (s *ScheduledRemittanceVarianceCodePrefixRule) Check(item *ScheduledRemittanceVariance) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledRemittanceVarianceStoreIDLengthRule struct {
	MaxLength int
}

var _ ScheduledRemittanceVarianceRule = (*ScheduledRemittanceVarianceStoreIDLengthRule)(nil)

func (s *ScheduledRemittanceVarianceStoreIDLengthRule) Check(item *ScheduledRemittanceVariance) []string {
	size := len(item.StoreID)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledRemittanceVarianceStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ScheduledRemittanceVarianceRule = (*ScheduledRemittanceVarianceStartsAtRangeRule)(nil)

func (s *ScheduledRemittanceVarianceStartsAtRangeRule) Check(item *ScheduledRemittanceVariance) []string {
	value := item.StartsAt
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, s.Max))
	}
	return problems
}

// ScheduledRemittanceVarianceValidator runs every rule of a scheduled remittance variance.
type ScheduledRemittanceVarianceValidator struct {
	Rules []ScheduledRemittanceVarianceRule
}

func (s *ScheduledRemittanceVarianceValidator) Validate(item *ScheduledRemittanceVariance) []string {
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

func (s *ScheduledRemittanceVarianceValidator) RequireValid(item *ScheduledRemittanceVariance) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledRemittanceVarianceValidator) ValidateAll(items []*ScheduledRemittanceVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledRemittanceVarianceValidator() *ScheduledRemittanceVarianceValidator {
	return &ScheduledRemittanceVarianceValidator{
		Rules: []ScheduledRemittanceVarianceRule{
			&ScheduledRemittanceVarianceRequiredDescriptionRule{
				Message: "scheduled remittance variance needs a value",
			},
			&ScheduledRemittanceVarianceCodePrefixRule{Prefix: "Q"},
			&ScheduledRemittanceVarianceStoreIDLengthRule{MaxLength: 255},
			&ScheduledRemittanceVarianceStartsAtRangeRule{Min: 16, Max: 86400},
		},
	}
}

// ScheduledRemittanceVarianceStore keeps scheduled remittance variances by code.
type ScheduledRemittanceVarianceStore interface {
	Find(code string) (*ScheduledRemittanceVariance, bool)
	Save(item *ScheduledRemittanceVariance)
	Remove(code string) bool
	List() []*ScheduledRemittanceVariance
}

// MemoryScheduledRemittanceVarianceStore keeps records in memory, in the order they were first saved.
type MemoryScheduledRemittanceVarianceStore struct {
	Items map[string]*ScheduledRemittanceVariance
	Order []string
}

var _ ScheduledRemittanceVarianceStore = (*MemoryScheduledRemittanceVarianceStore)(nil)

func (m *MemoryScheduledRemittanceVarianceStore) Find(code string) (*ScheduledRemittanceVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledRemittanceVarianceStore) Save(item *ScheduledRemittanceVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledRemittanceVarianceStore) Remove(code string) bool {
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

func (m *MemoryScheduledRemittanceVarianceStore) List() []*ScheduledRemittanceVariance {
	out := []*ScheduledRemittanceVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledRemittanceVarianceStore() ScheduledRemittanceVarianceStore {
	return &MemoryScheduledRemittanceVarianceStore{
		Items: map[string]*ScheduledRemittanceVariance{},
		Order: []string{},
	}
}

// CachedScheduledRemittanceVarianceStore serves reads from a short-lived cache in front of another store.
type CachedScheduledRemittanceVarianceStore struct {
	Inner  ScheduledRemittanceVarianceStore
	Cache  *cache.TTLCache[*ScheduledRemittanceVariance]
	Hits   int
	Misses int
}

var _ ScheduledRemittanceVarianceStore = (*CachedScheduledRemittanceVarianceStore)(nil)

func (c *CachedScheduledRemittanceVarianceStore) Find(code string) (*ScheduledRemittanceVariance, bool) {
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

func (c *CachedScheduledRemittanceVarianceStore) Save(item *ScheduledRemittanceVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledRemittanceVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledRemittanceVarianceStore) List() []*ScheduledRemittanceVariance {
	return c.Inner.List()
}

func NewCachedScheduledRemittanceVarianceStore(inner ScheduledRemittanceVarianceStore, ttl int, clockValue clock.Clock) ScheduledRemittanceVarianceStore {
	return &CachedScheduledRemittanceVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledRemittanceVariance](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledRemittanceVarianceQuery selects scheduled remittance variances. Empty fields match all.
type ScheduledRemittanceVarianceQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (s *ScheduledRemittanceVarianceQuery) Matches(item *ScheduledRemittanceVariance) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.Version < s.MinVersion {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledRemittanceVarianceQuery) Apply(items []*ScheduledRemittanceVariance) []*ScheduledRemittanceVariance {
	matched := collections.Filter(items, func(candidate *ScheduledRemittanceVariance) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledRemittanceVariances(store ScheduledRemittanceVarianceStore, query *ScheduledRemittanceVarianceQuery) []*ScheduledRemittanceVariance {
	return query.Apply(store.List())
}

// ScheduledRemittanceVarianceAdjuster is one step of the scheduled remittance variance calculation.
type ScheduledRemittanceVarianceAdjuster interface {
	Describe() string
	Adjust(item *ScheduledRemittanceVariance, value float64) float64
}

type CapScheduledRemittanceVarianceAdjuster struct {
	Cap float64
}

var _ ScheduledRemittanceVarianceAdjuster = (*CapScheduledRemittanceVarianceAdjuster)(nil)

func (c *CapScheduledRemittanceVarianceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledRemittanceVarianceAdjuster) Adjust(item *ScheduledRemittanceVariance, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingScheduledRemittanceVarianceAdjuster struct {
	Step float64
}

var _ ScheduledRemittanceVarianceAdjuster = (*RoundingScheduledRemittanceVarianceAdjuster)(nil)

func (r *RoundingScheduledRemittanceVarianceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledRemittanceVarianceAdjuster) Adjust(item *ScheduledRemittanceVariance, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ScheduledRemittanceVarianceFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledRemittanceVarianceAdjuster = (*ScheduledRemittanceVarianceFloorValueOffsetAdjuster)(nil)

func (s *ScheduledRemittanceVarianceFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", s.Weight)
}

func (s *ScheduledRemittanceVarianceFloorValueOffsetAdjuster) Adjust(item *ScheduledRemittanceVariance, value float64) float64 {
	return value + item.FloorValue*s.Weight
}

type MinimumScheduledRemittanceVarianceAdjuster struct {
	Minimum float64
}

var _ ScheduledRemittanceVarianceAdjuster = (*MinimumScheduledRemittanceVarianceAdjuster)(nil)

func (m *MinimumScheduledRemittanceVarianceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledRemittanceVarianceAdjuster) Adjust(item *ScheduledRemittanceVariance, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type LabelScheduledRemittanceVarianceAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledRemittanceVarianceAdjuster = (*LabelScheduledRemittanceVarianceAdjuster)(nil)

func (l *LabelScheduledRemittanceVarianceAdjuster) Describe() string {
	return "by label"
}

func (l *LabelScheduledRemittanceVarianceAdjuster) Adjust(item *ScheduledRemittanceVariance, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentScheduledRemittanceVarianceAdjuster struct {
	Percent float64
}

var _ ScheduledRemittanceVarianceAdjuster = (*PercentScheduledRemittanceVarianceAdjuster)(nil)

func (p *PercentScheduledRemittanceVarianceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledRemittanceVarianceAdjuster) Adjust(item *ScheduledRemittanceVariance, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ScheduledRemittanceVarianceEngine runs the scheduled remittance variance steps in order and keeps a trace
// of each.
type ScheduledRemittanceVarianceEngine struct {
	Steps   []ScheduledRemittanceVarianceAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledRemittanceVarianceEngine) Run(item *ScheduledRemittanceVariance) float64 {
	current := item.WeightedTotal()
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

func (s *ScheduledRemittanceVarianceEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledRemittanceVarianceEngine) EvaluateAll(items []*ScheduledRemittanceVariance) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Run(item)
	}
	return results
}

func DefaultScheduledRemittanceVarianceEngine() *ScheduledRemittanceVarianceEngine {
	return &ScheduledRemittanceVarianceEngine{
		Steps: []ScheduledRemittanceVarianceAdjuster{
			&CapScheduledRemittanceVarianceAdjuster{Cap: 27855.0},
			&RoundingScheduledRemittanceVarianceAdjuster{Step: 0.1},
			&ScheduledRemittanceVarianceFloorValueOffsetAdjuster{Weight: 1.1},
			&MinimumScheduledRemittanceVarianceAdjuster{Minimum: 2.4},
			&LabelScheduledRemittanceVarianceAdjuster{
				Factors: map[string]float64{"north": 0.9, "east": 1.02, "south": 1.21},
			},
			&PercentScheduledRemittanceVarianceAdjuster{Percent: -8.0},
		},
		Trace:   []string{},
		Floor:   3.4,
		Ceiling: 6755.9,
	}
}

// ScheduledRemittanceVarianceView how screens and exports show a scheduled remittance variance.
type ScheduledRemittanceVarianceView struct {
	CodeText        string
	LabelText       string
	MarginRate      string
	Approved        string
	FloorValueText  string
	DurationMinutes string
	StoreID         string
	StartsAt        string
	Version         string
	DescriptionText string
	StatusLabel     string
}

func ToScheduledRemittanceVarianceView(item *ScheduledRemittanceVariance) *ScheduledRemittanceVarianceView {
	return &ScheduledRemittanceVarianceView{
		CodeText:        item.Code,
		LabelText:       item.Label,
		MarginRate:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Approved:        fmt.Sprintf("%v", item.Approved),
		FloorValueText:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StoreID:         text.Truncate(item.StoreID, 64),
		StartsAt:        strconv.Itoa(item.StartsAt),
		Version:         strconv.Itoa(item.Version),
		DescriptionText: item.Description,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledRemittanceVarianceViews(items []*ScheduledRemittanceVariance) []*ScheduledRemittanceVarianceView {
	views := []*ScheduledRemittanceVarianceView{}
	for _, item := range items {
		views = append(views, ToScheduledRemittanceVarianceView(item))
	}
	return views
}

func SumScheduledRemittanceVarianceView(view *ScheduledRemittanceVarianceView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedMarginRate + parsedFloorValue + float64(parsedDurationMinutes), nil
}

// ScheduledRemittanceVarianceReport totals of scheduled remittance variances by label.
type ScheduledRemittanceVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledRemittanceVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledRemittanceVarianceReport) Render() string {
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

func BuildScheduledRemittanceVarianceReport(title string, items []*ScheduledRemittanceVariance, clockValue clock.Clock) *ScheduledRemittanceVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedTotal()
		counts[key] += 1
	}
	return &ScheduledRemittanceVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledRemittanceVarianceDesk moves scheduled remittance variances through their life cycle and keeps a
// journal of what it did.
type ScheduledRemittanceVarianceDesk struct {
	Store     ScheduledRemittanceVarianceStore
	Validator *ScheduledRemittanceVarianceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledRemittanceVarianceEngine
}

func (s *ScheduledRemittanceVarianceDesk) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledRemittanceVarianceDesk) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled remittance variance %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledRemittanceVarianceStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (s *ScheduledRemittanceVarianceDesk) Finish(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled remittance variance %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledRemittanceVarianceStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (s *ScheduledRemittanceVarianceDesk) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled remittance variance %v not found", code)
	}
	result := s.Engine.Run(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledRemittanceVarianceDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewScheduledRemittanceVarianceDesk(store ScheduledRemittanceVarianceStore, clockValue clock.Clock) *ScheduledRemittanceVarianceDesk {
	return &ScheduledRemittanceVarianceDesk{
		Store:     store,
		Validator: DefaultScheduledRemittanceVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledRemittanceVarianceEngine(),
	}
}

// ClassifyScheduledRemittanceVariance names the band a scheduled remittance variance score falls in.
func ClassifyScheduledRemittanceVariance(score float64) string {
	if score < 2.7 {
		return "critical"
	}
	if score < 29.4 {
		return "watch"
	}
	if score < 43.0 {
		return "low"
	}
	if score < 53.2 {
		return "minimal"
	}
	return "high"
}

func ScheduledRemittanceVarianceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeScheduledRemittanceVarianceCode puts a scheduled remittance variance code in its canonical SRV-
// form.
func NormalizeScheduledRemittanceVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SRV-") {
		return clean
	}
	return fmt.Sprintf("SRV-%v", strings.ReplaceAll(clean, " ", "-"))
}
