package checkpoint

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

// StrictFunnelProfileStatus where a strict funnel profile is in its life cycle.
type StrictFunnelProfileStatus string

const (
	StrictFunnelProfileStatusPlanned    StrictFunnelProfileStatus = "planned"
	StrictFunnelProfileStatusScheduled  StrictFunnelProfileStatus = "scheduled"
	StrictFunnelProfileStatusInProgress StrictFunnelProfileStatus = "in_progress"
	StrictFunnelProfileStatusCompleted  StrictFunnelProfileStatus = "completed"
	StrictFunnelProfileStatusCancelled  StrictFunnelProfileStatus = "cancelled"
)

// StrictFunnelProfile is one strict funnel profile, with what the planners need to act on it.
type StrictFunnelProfile struct {
	Code      string
	Title     string
	Discount  float64
	ListPrice float64
	Active    bool
	Amount    float64
	Rate      float64
	Ratio     float64
	Name      string
	SKU       string
	Status    StrictFunnelProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StrictFunnelProfile) IsTerminal() bool {
	switch s.Status {
	case StrictFunnelProfileStatusCancelled:
		return true
	}
	return false
}

func (s *StrictFunnelProfile) CanMoveTo(next StrictFunnelProfileStatus) bool {
	switch s.Status {
	case StrictFunnelProfileStatusPlanned:
		return next == StrictFunnelProfileStatusInProgress || next == StrictFunnelProfileStatusCompleted
	case StrictFunnelProfileStatusScheduled:
		switch next {
		case StrictFunnelProfileStatusInProgress, StrictFunnelProfileStatusCancelled:
			return true
		}
		return false
	case StrictFunnelProfileStatusInProgress:
		return next == StrictFunnelProfileStatusCompleted || next == StrictFunnelProfileStatusCancelled
	case StrictFunnelProfileStatusCompleted:
		return next == StrictFunnelProfileStatusCancelled
	}
	return false
}

func (s *StrictFunnelProfile) MoveTo(next StrictFunnelProfileStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("strict funnel profile %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *StrictFunnelProfile) Label() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *StrictFunnelProfile) AdjustedTotal() float64 {
	return math.Round((s.Amount-s.Ratio)*100) / 100
}

func (s *StrictFunnelProfile) Copy() *StrictFunnelProfile {
	return &StrictFunnelProfile{
		Code:      s.Code,
		Title:     s.Title,
		Discount:  s.Discount,
		ListPrice: s.ListPrice,
		Active:    s.Active,
		Amount:    s.Amount,
		Rate:      s.Rate,
		Ratio:     s.Ratio,
		Name:      s.Name,
		SKU:       s.SKU,
		Status:    s.Status,
	}
}

func (s *StrictFunnelProfile) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewStrictFunnelProfile starts a strict funnel profile in status planned.
func NewStrictFunnelProfile(code string, title string) *StrictFunnelProfile {
	return &StrictFunnelProfile{
		Code:      code,
		Title:     title,
		Discount:  0.0,
		ListPrice: 0.0,
		Active:    false,
		Amount:    0.0,
		Rate:      0.0,
		Ratio:     0.0,
		Name:      "",
		SKU:       "",
		Status:    StrictFunnelProfileStatusPlanned,
	}
}

// StrictFunnelProfileRule is a rule a strict funnel profile must pass. Check returns its problems, or none.
type StrictFunnelProfileRule interface {
	Check(item *StrictFunnelProfile) []string
}

type StrictFunnelProfileTitleLengthRule struct {
	MaxLength int
}

var _ StrictFunnelProfileRule = (*StrictFunnelProfileTitleLengthRule)(nil)

func (s *StrictFunnelProfileTitleLengthRule) Check(item *StrictFunnelProfile) []string {
	size := len(item.Title)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictFunnelProfileNameLengthRule struct {
	MaxLength int
}

var _ StrictFunnelProfileRule = (*StrictFunnelProfileNameLengthRule)(nil)

func (s *StrictFunnelProfileNameLengthRule) Check(item *StrictFunnelProfile) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictFunnelProfileSKULengthRule struct {
	MaxLength int
}

var _ StrictFunnelProfileRule = (*StrictFunnelProfileSKULengthRule)(nil)

func (s *StrictFunnelProfileSKULengthRule) Check(item *StrictFunnelProfile) []string {
	size := len(item.SKU)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type StrictFunnelProfileRequiredCodeRule struct {
	Message string
}

var _ StrictFunnelProfileRule = (*StrictFunnelProfileRequiredCodeRule)(nil)

func (s *StrictFunnelProfileRequiredCodeRule) Check(item *StrictFunnelProfile) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type StrictFunnelProfileActiveGuardRule struct {
	Limit float64
}

var _ StrictFunnelProfileRule = (*StrictFunnelProfileActiveGuardRule)(nil)

func (s *StrictFunnelProfileActiveGuardRule) Check(item *StrictFunnelProfile) []string {
	if item.Active && item.Discount > s.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while active", item.Discount, s.Limit)}
	}
	return []string{}
}

type StrictFunnelProfileCodeLengthRule struct {
	MaxLength int
}

var _ StrictFunnelProfileRule = (*StrictFunnelProfileCodeLengthRule)(nil)

func (s *StrictFunnelProfileCodeLengthRule) Check(item *StrictFunnelProfile) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// StrictFunnelProfileValidator runs every rule of a strict funnel profile.
type StrictFunnelProfileValidator struct {
	Rules []StrictFunnelProfileRule
}

func (s *StrictFunnelProfileValidator) Validate(item *StrictFunnelProfile) []string {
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

func (s *StrictFunnelProfileValidator) RequireValid(item *StrictFunnelProfile) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *StrictFunnelProfileValidator) ValidateAll(items []*StrictFunnelProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultStrictFunnelProfileValidator() *StrictFunnelProfileValidator {
	return &StrictFunnelProfileValidator{
		Rules: []StrictFunnelProfileRule{
			&StrictFunnelProfileTitleLengthRule{MaxLength: 64},
			&StrictFunnelProfileNameLengthRule{MaxLength: 1000},
			&StrictFunnelProfileSKULengthRule{MaxLength: 3600},
			&StrictFunnelProfileRequiredCodeRule{Message: "strict funnel profile needs a value"},
			&StrictFunnelProfileActiveGuardRule{Limit: 7.0},
			&StrictFunnelProfileCodeLengthRule{MaxLength: 80},
		},
	}
}

// StrictFunnelProfileStore keeps strict funnel profiles by code.
type StrictFunnelProfileStore interface {
	Find(code string) (*StrictFunnelProfile, bool)
	Save(item *StrictFunnelProfile)
	Remove(code string) bool
	List() []*StrictFunnelProfile
}

// MemoryStrictFunnelProfileStore keeps records in memory, in the order they were first saved.
type MemoryStrictFunnelProfileStore struct {
	Items map[string]*StrictFunnelProfile
	Order []string
}

var _ StrictFunnelProfileStore = (*MemoryStrictFunnelProfileStore)(nil)

func (m *MemoryStrictFunnelProfileStore) Find(code string) (*StrictFunnelProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStrictFunnelProfileStore) Save(item *StrictFunnelProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStrictFunnelProfileStore) Remove(code string) bool {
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

func (m *MemoryStrictFunnelProfileStore) List() []*StrictFunnelProfile {
	out := []*StrictFunnelProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStrictFunnelProfileStore() StrictFunnelProfileStore {
	return &MemoryStrictFunnelProfileStore{Items: map[string]*StrictFunnelProfile{}, Order: []string{}}
}

// CachedStrictFunnelProfileStore serves reads from a short-lived cache in front of another store.
type CachedStrictFunnelProfileStore struct {
	Inner  StrictFunnelProfileStore
	Cache  *cache.TTLCache[*StrictFunnelProfile]
	Hits   int
	Misses int
}

var _ StrictFunnelProfileStore = (*CachedStrictFunnelProfileStore)(nil)

func (c *CachedStrictFunnelProfileStore) Find(code string) (*StrictFunnelProfile, bool) {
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

func (c *CachedStrictFunnelProfileStore) Save(item *StrictFunnelProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStrictFunnelProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStrictFunnelProfileStore) List() []*StrictFunnelProfile {
	return c.Inner.List()
}

func NewCachedStrictFunnelProfileStore(inner StrictFunnelProfileStore, ttl int, clockValue clock.Clock) StrictFunnelProfileStore {
	return &CachedStrictFunnelProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StrictFunnelProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StrictFunnelProfileQuery selects strict funnel profiles. Empty fields match all.
type StrictFunnelProfileQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *StrictFunnelProfileQuery) Matches(item *StrictFunnelProfile) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Discount < s.MinDiscount {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *StrictFunnelProfileQuery) Apply(items []*StrictFunnelProfile) []*StrictFunnelProfile {
	matched := collections.Filter(items, func(candidate *StrictFunnelProfile) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStrictFunnelProfiles(store StrictFunnelProfileStore, query *StrictFunnelProfileQuery) []*StrictFunnelProfile {
	return query.Apply(store.List())
}

// StrictFunnelProfileStep is one step of the strict funnel profile calculation.
type StrictFunnelProfileStep interface {
	Describe() string
	Adjust(item *StrictFunnelProfile, value float64) float64
}

type FlaggedStrictFunnelProfileAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StrictFunnelProfileStep = (*FlaggedStrictFunnelProfileAdjuster)(nil)

func (f *FlaggedStrictFunnelProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStrictFunnelProfileAdjuster) Adjust(item *StrictFunnelProfile, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingStrictFunnelProfileAdjuster struct {
	Step float64
}

var _ StrictFunnelProfileStep = (*RoundingStrictFunnelProfileAdjuster)(nil)

func (r *RoundingStrictFunnelProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingStrictFunnelProfileAdjuster) Adjust(item *StrictFunnelProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredStrictFunnelProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ StrictFunnelProfileStep = (*TieredStrictFunnelProfileAdjuster)(nil)

func (tsfpa *TieredStrictFunnelProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsfpa.Bounds))
}

func (tsfpa *TieredStrictFunnelProfileAdjuster) Adjust(item *StrictFunnelProfile, value float64) float64 {
	for index := range len(tsfpa.Bounds) {
		if value <= tsfpa.Bounds[index] && index < len(tsfpa.Rates) {
			return value * tsfpa.Rates[index]
		}
	}
	return value
}

type TitleStrictFunnelProfileAdjuster struct {
	Factors map[string]float64
}

var _ StrictFunnelProfileStep = (*TitleStrictFunnelProfileAdjuster)(nil)

func (tsfpa *TitleStrictFunnelProfileAdjuster) Describe() string {
	return "by title"
}

func (tsfpa *TitleStrictFunnelProfileAdjuster) Adjust(item *StrictFunnelProfile, value float64) float64 {
	factor, ok := tsfpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumStrictFunnelProfileAdjuster struct {
	Minimum float64
}

var _ StrictFunnelProfileStep = (*MinimumStrictFunnelProfileAdjuster)(nil)

func (m *MinimumStrictFunnelProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStrictFunnelProfileAdjuster) Adjust(item *StrictFunnelProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapStrictFunnelProfileAdjuster struct {
	Cap float64
}

var _ StrictFunnelProfileStep = (*CapStrictFunnelProfileAdjuster)(nil)

func (c *CapStrictFunnelProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStrictFunnelProfileAdjuster) Adjust(item *StrictFunnelProfile, value float64) float64 {
	return min(value, c.Cap)
}

// StrictFunnelProfileEngine runs the strict funnel profile steps in order and keeps a trace of each.
type StrictFunnelProfileEngine struct {
	Steps   []StrictFunnelProfileStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StrictFunnelProfileEngine) Price(item *StrictFunnelProfile) float64 {
	current := item.AdjustedTotal()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *StrictFunnelProfileEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StrictFunnelProfileEngine) EvaluateAll(items []*StrictFunnelProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStrictFunnelProfileEngine(flagsValue *flags.Registry) *StrictFunnelProfileEngine {
	return &StrictFunnelProfileEngine{
		Steps: []StrictFunnelProfileStep{
			&FlaggedStrictFunnelProfileAdjuster{
				Flags:   flagsValue,
				Flag:    "strict-funnel-profile-primary",
				Percent: 7.1,
			},
			&RoundingStrictFunnelProfileAdjuster{Step: 0.25},
			&TieredStrictFunnelProfileAdjuster{
				Bounds: []float64{3809.0, 5075.0, 5446.0, 7434.0},
				Rates:  []float64{0.96, 0.88, 0.94, 1.19},
			},
			&TitleStrictFunnelProfileAdjuster{Factors: map[string]float64{"online": 1.35, "central": 1.11}},
			&MinimumStrictFunnelProfileAdjuster{Minimum: 9.9},
			&CapStrictFunnelProfileAdjuster{Cap: 7588.0},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 58656.8,
	}
}

// StrictFunnelProfileReport totals of strict funnel profiles by title.
type StrictFunnelProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *StrictFunnelProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *StrictFunnelProfileReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"title", "count", "total", "share"})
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

func BuildStrictFunnelProfileReport(title string, items []*StrictFunnelProfile, clockValue clock.Clock) *StrictFunnelProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &StrictFunnelProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// StrictFunnelProfileWorkflow moves strict funnel profiles through their life cycle and keeps a journal of
// what it did.
type StrictFunnelProfileWorkflow struct {
	Store     StrictFunnelProfileStore
	Validator *StrictFunnelProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *StrictFunnelProfileEngine
}

func (s *StrictFunnelProfileWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *StrictFunnelProfileWorkflow) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict funnel profile %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(StrictFunnelProfileStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *StrictFunnelProfileWorkflow) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("strict funnel profile %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(StrictFunnelProfileStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *StrictFunnelProfileWorkflow) Estimate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("strict funnel profile %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *StrictFunnelProfileWorkflow) Scan(cutoff int) int {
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

func NewStrictFunnelProfileWorkflow(store StrictFunnelProfileStore, clockValue clock.Clock, flagsValue *flags.Registry) *StrictFunnelProfileWorkflow {
	return &StrictFunnelProfileWorkflow{
		Store:     store,
		Validator: DefaultStrictFunnelProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultStrictFunnelProfileEngine(flagsValue),
	}
}

// NormalizeStrictFunnelProfileCode puts a strict funnel profile code in its canonical SFP- form.
func NormalizeStrictFunnelProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SFP-") {
		return clean
	}
	return fmt.Sprintf("SFP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyStrictFunnelProfile names the band a strict funnel profile score falls in.
func ClassifyStrictFunnelProfile(score float64) string {
	if score < 52.7 {
		return "low"
	}
	if score < 85.0 {
		return "ok"
	}
	return "high"
}

func MergeStrictFunnelProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
