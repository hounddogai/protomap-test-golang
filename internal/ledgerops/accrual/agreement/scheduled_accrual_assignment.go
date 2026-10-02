package agreement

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

// ScheduledAccrualAssignmentStatus where a scheduled accrual assignment is in its life cycle.
type ScheduledAccrualAssignmentStatus string

const (
	ScheduledAccrualAssignmentStatusCreated   ScheduledAccrualAssignmentStatus = "created"
	ScheduledAccrualAssignmentStatusValidated ScheduledAccrualAssignmentStatus = "validated"
	ScheduledAccrualAssignmentStatusPublished ScheduledAccrualAssignmentStatus = "published"
	ScheduledAccrualAssignmentStatusRetired   ScheduledAccrualAssignmentStatus = "retired"
)

// ScheduledAccrualAssignment is a scheduled accrual assignment as the accrual team keeps it.
type ScheduledAccrualAssignment struct {
	Code         string
	Label        string
	Category     string
	DiscountRate float64
	Attempts     int
	Rate         float64
	TaxCode      string
	Score        float64
	Brand        string
	Checksum     string
	Status       ScheduledAccrualAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledAccrualAssignment) IsTerminal() bool {
	switch s.Status {
	case ScheduledAccrualAssignmentStatusRetired:
		return true
	}
	return false
}

func (s *ScheduledAccrualAssignment) CanMoveTo(next ScheduledAccrualAssignmentStatus) bool {
	switch s.Status {
	case ScheduledAccrualAssignmentStatusCreated:
		switch next {
		case ScheduledAccrualAssignmentStatusPublished, ScheduledAccrualAssignmentStatusRetired:
			return true
		}
		return false
	case ScheduledAccrualAssignmentStatusValidated:
		return next == ScheduledAccrualAssignmentStatusPublished || next == ScheduledAccrualAssignmentStatusRetired
	case ScheduledAccrualAssignmentStatusPublished:
		return next == ScheduledAccrualAssignmentStatusRetired
	}
	return false
}

func (s *ScheduledAccrualAssignment) MoveTo(next ScheduledAccrualAssignmentStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled accrual assignment %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledAccrualAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Label)
}

func (s *ScheduledAccrualAssignment) NetTotal() float64 {
	return math.Round((s.Score-s.Rate)*100) / 100
}

func (s *ScheduledAccrualAssignment) Copy() *ScheduledAccrualAssignment {
	return &ScheduledAccrualAssignment{
		Code:         s.Code,
		Label:        s.Label,
		Category:     s.Category,
		DiscountRate: s.DiscountRate,
		Attempts:     s.Attempts,
		Rate:         s.Rate,
		TaxCode:      s.TaxCode,
		Score:        s.Score,
		Brand:        s.Brand,
		Checksum:     s.Checksum,
		Status:       s.Status,
	}
}

func (s *ScheduledAccrualAssignment) GroupKey() string {
	return text.Normalize(s.Category)
}

// NewScheduledAccrualAssignment starts a scheduled accrual assignment in status created.
func NewScheduledAccrualAssignment(code string, label string) *ScheduledAccrualAssignment {
	return &ScheduledAccrualAssignment{
		Code:         code,
		Label:        label,
		Category:     "",
		DiscountRate: 0.0,
		Attempts:     0,
		Rate:         0.0,
		TaxCode:      "",
		Score:        0.0,
		Brand:        "",
		Checksum:     "",
		Status:       ScheduledAccrualAssignmentStatusCreated,
	}
}

// ScheduledAccrualAssignmentRule is a rule a scheduled accrual assignment must pass. Check returns its
// problems, or none.
type ScheduledAccrualAssignmentRule interface {
	Check(item *ScheduledAccrualAssignment) []string
}

type ScheduledAccrualAssignmentAllowedBrandRule struct {
	Allowed []string
}

var _ ScheduledAccrualAssignmentRule = (*ScheduledAccrualAssignmentAllowedBrandRule)(nil)

func (s *ScheduledAccrualAssignmentAllowedBrandRule) Check(item *ScheduledAccrualAssignment) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Brand)) {
		return []string{fmt.Sprintf("brand %v is blocked", item.Brand)}
	}
	return []string{}
}

type ScheduledAccrualAssignmentScoreRangeRule struct {
	Min float64
	Max float64
}

var _ ScheduledAccrualAssignmentRule = (*ScheduledAccrualAssignmentScoreRangeRule)(nil)

func (s *ScheduledAccrualAssignmentScoreRangeRule) Check(item *ScheduledAccrualAssignment) []string {
	value := item.Score
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type ScheduledAccrualAssignmentRequiredCategoryRule struct {
	Message string
}

var _ ScheduledAccrualAssignmentRule = (*ScheduledAccrualAssignmentRequiredCategoryRule)(nil)

func (s *ScheduledAccrualAssignmentRequiredCategoryRule) Check(item *ScheduledAccrualAssignment) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledAccrualAssignmentValidator runs every rule of a scheduled accrual assignment.
type ScheduledAccrualAssignmentValidator struct {
	Rules []ScheduledAccrualAssignmentRule
}

func (s *ScheduledAccrualAssignmentValidator) Validate(item *ScheduledAccrualAssignment) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledAccrualAssignmentValidator) RequireValid(item *ScheduledAccrualAssignment) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledAccrualAssignmentValidator) ValidateAll(items []*ScheduledAccrualAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledAccrualAssignmentValidator() *ScheduledAccrualAssignmentValidator {
	return &ScheduledAccrualAssignmentValidator{
		Rules: []ScheduledAccrualAssignmentRule{
			&ScheduledAccrualAssignmentAllowedBrandRule{Allowed: []string{}},
			&ScheduledAccrualAssignmentScoreRangeRule{Min: 5.0, Max: 3189.8},
			&ScheduledAccrualAssignmentRequiredCategoryRule{
				Message: "scheduled accrual assignment needs this field",
			},
		},
	}
}

// ScheduledAccrualAssignmentStore keeps scheduled accrual assignments by code.
type ScheduledAccrualAssignmentStore interface {
	Find(code string) (*ScheduledAccrualAssignment, bool)
	Save(item *ScheduledAccrualAssignment)
	Remove(code string) bool
	List() []*ScheduledAccrualAssignment
}

// MemoryScheduledAccrualAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryScheduledAccrualAssignmentStore struct {
	Items map[string]*ScheduledAccrualAssignment
	Order []string
}

var _ ScheduledAccrualAssignmentStore = (*MemoryScheduledAccrualAssignmentStore)(nil)

func (m *MemoryScheduledAccrualAssignmentStore) Find(code string) (*ScheduledAccrualAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledAccrualAssignmentStore) Save(item *ScheduledAccrualAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledAccrualAssignmentStore) Remove(code string) bool {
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

func (m *MemoryScheduledAccrualAssignmentStore) List() []*ScheduledAccrualAssignment {
	out := []*ScheduledAccrualAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledAccrualAssignmentStore() ScheduledAccrualAssignmentStore {
	return &MemoryScheduledAccrualAssignmentStore{
		Items: map[string]*ScheduledAccrualAssignment{},
		Order: []string{},
	}
}

// CachedScheduledAccrualAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedScheduledAccrualAssignmentStore struct {
	Inner  ScheduledAccrualAssignmentStore
	Cache  *cache.TTLCache[*ScheduledAccrualAssignment]
	Hits   int
	Misses int
}

var _ ScheduledAccrualAssignmentStore = (*CachedScheduledAccrualAssignmentStore)(nil)

func (c *CachedScheduledAccrualAssignmentStore) Find(code string) (*ScheduledAccrualAssignment, bool) {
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

func (c *CachedScheduledAccrualAssignmentStore) Save(item *ScheduledAccrualAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledAccrualAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledAccrualAssignmentStore) List() []*ScheduledAccrualAssignment {
	return c.Inner.List()
}

func NewCachedScheduledAccrualAssignmentStore(inner ScheduledAccrualAssignmentStore, ttl int, clockValue clock.Clock) ScheduledAccrualAssignmentStore {
	return &CachedScheduledAccrualAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledAccrualAssignment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledAccrualAssignmentQuery selects scheduled accrual assignments. Empty fields match all.
type ScheduledAccrualAssignmentQuery struct {
	Category string
	MinScore float64
	Statuses []string
	Limit    int
}

func (s *ScheduledAccrualAssignmentQuery) Matches(item *ScheduledAccrualAssignment) bool {
	if s.Category != "" && text.Normalize(item.Category) != text.Normalize(s.Category) {
		return false
	}
	if item.Score < s.MinScore {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledAccrualAssignmentQuery) Apply(items []*ScheduledAccrualAssignment) []*ScheduledAccrualAssignment {
	matched := collections.Filter(items, func(candidate *ScheduledAccrualAssignment) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledAccrualAssignments(store ScheduledAccrualAssignmentStore, query *ScheduledAccrualAssignmentQuery) []*ScheduledAccrualAssignment {
	return query.Apply(store.List())
}

// ScheduledAccrualAssignmentStep is one step of the scheduled accrual assignment calculation.
type ScheduledAccrualAssignmentStep interface {
	Describe() string
	Adjust(item *ScheduledAccrualAssignment, value float64) float64
}

type FlaggedScheduledAccrualAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledAccrualAssignmentStep = (*FlaggedScheduledAccrualAssignmentAdjuster)(nil)

func (f *FlaggedScheduledAccrualAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledAccrualAssignmentAdjuster) Adjust(item *ScheduledAccrualAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapScheduledAccrualAssignmentAdjuster struct {
	Cap float64
}

var _ ScheduledAccrualAssignmentStep = (*CapScheduledAccrualAssignmentAdjuster)(nil)

func (c *CapScheduledAccrualAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledAccrualAssignmentAdjuster) Adjust(item *ScheduledAccrualAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumScheduledAccrualAssignmentAdjuster struct {
	Minimum float64
}

var _ ScheduledAccrualAssignmentStep = (*MinimumScheduledAccrualAssignmentAdjuster)(nil)

func (m *MinimumScheduledAccrualAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumScheduledAccrualAssignmentAdjuster) Adjust(item *ScheduledAccrualAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// ScheduledAccrualAssignmentEngine runs the scheduled accrual assignment steps in order and keeps a trace of
// each.
type ScheduledAccrualAssignmentEngine struct {
	Steps   []ScheduledAccrualAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledAccrualAssignmentEngine) Price(item *ScheduledAccrualAssignment) float64 {
	current := item.NetTotal()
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

func (s *ScheduledAccrualAssignmentEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledAccrualAssignmentEngine) EvaluateAll(items []*ScheduledAccrualAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledAccrualAssignmentEngine(flagsValue *flags.Registry) *ScheduledAccrualAssignmentEngine {
	return &ScheduledAccrualAssignmentEngine{
		Steps: []ScheduledAccrualAssignmentStep{
			&FlaggedScheduledAccrualAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-accrual-assignment-legacy",
				Percent: 8.0,
			},
			&CapScheduledAccrualAssignmentAdjuster{Cap: 18340.0},
			&MinimumScheduledAccrualAssignmentAdjuster{Minimum: 26.8},
		},
		Trace:   []string{},
		Floor:   3.6,
		Ceiling: 7355.7,
	}
}

// ScheduledAccrualAssignmentView how screens and exports show a scheduled accrual assignment.
type ScheduledAccrualAssignmentView struct {
	Code         string
	Label        string
	CategoryText string
	DiscountRate string
	AttemptsText string
	Rate         string
	TaxCode      string
	Score        string
	BrandText    string
	Checksum     string
	StatusLabel  string
}

func ToScheduledAccrualAssignmentView(item *ScheduledAccrualAssignment) *ScheduledAccrualAssignmentView {
	return &ScheduledAccrualAssignmentView{
		Code:         item.Code,
		Label:        item.Label,
		CategoryText: text.Truncate(item.Category, 40),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		AttemptsText: strconv.Itoa(item.Attempts),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		TaxCode:      text.Truncate(item.TaxCode, 80),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		BrandText:    item.Brand,
		Checksum:     item.Checksum,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledAccrualAssignmentViews(items []*ScheduledAccrualAssignment) []*ScheduledAccrualAssignmentView {
	views := []*ScheduledAccrualAssignmentView{}
	for _, item := range items {
		views = append(views, ToScheduledAccrualAssignmentView(item))
	}
	return views
}

func SumScheduledAccrualAssignmentView(view *ScheduledAccrualAssignmentView) (float64, error) {
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return parsedDiscountRate + float64(parsedAttempts) + parsedRate, nil
}

// ScheduledAccrualAssignmentReport totals of scheduled accrual assignments by category.
type ScheduledAccrualAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ScheduledAccrualAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ScheduledAccrualAssignmentReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"category", "count", "total", "share"})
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

func BuildScheduledAccrualAssignmentReport(title string, items []*ScheduledAccrualAssignment, clockValue clock.Clock) *ScheduledAccrualAssignmentReport {
	groups := collections.GroupBy(items, func(entry *ScheduledAccrualAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ScheduledAccrualAssignment) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &ScheduledAccrualAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ScheduledAccrualAssignmentManager moves scheduled accrual assignments through their life cycle and keeps a
// journal of what it did.
type ScheduledAccrualAssignmentManager struct {
	Store     ScheduledAccrualAssignmentStore
	Validator *ScheduledAccrualAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ScheduledAccrualAssignmentEngine
}

func (s *ScheduledAccrualAssignmentManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ScheduledAccrualAssignmentManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled accrual assignment %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ScheduledAccrualAssignmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (s *ScheduledAccrualAssignmentManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("scheduled accrual assignment %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ScheduledAccrualAssignmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (s *ScheduledAccrualAssignmentManager) Evaluate(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("scheduled accrual assignment %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ScheduledAccrualAssignmentManager) Sweep(cutoff int) int {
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

func NewScheduledAccrualAssignmentManager(store ScheduledAccrualAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *ScheduledAccrualAssignmentManager {
	return &ScheduledAccrualAssignmentManager{
		Store:     store,
		Validator: DefaultScheduledAccrualAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultScheduledAccrualAssignmentEngine(flagsValue),
	}
}

func MergeScheduledAccrualAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ScheduledAccrualAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.75
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeScheduledAccrualAssignmentCode puts a scheduled accrual assignment code in its canonical SAA-
// form.
func NormalizeScheduledAccrualAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SAA-") {
		return clean
	}
	return fmt.Sprintf("SAA-%v", strings.ReplaceAll(clean, " ", "-"))
}
