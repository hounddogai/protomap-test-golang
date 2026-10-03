package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SeasonalAttributionMilestoneStatus where a seasonal attribution milestone is in its life cycle.
type SeasonalAttributionMilestoneStatus string

const (
	SeasonalAttributionMilestoneStatusRequested SeasonalAttributionMilestoneStatus = "requested"
	SeasonalAttributionMilestoneStatusGranted   SeasonalAttributionMilestoneStatus = "granted"
	SeasonalAttributionMilestoneStatusRevoked   SeasonalAttributionMilestoneStatus = "revoked"
	SeasonalAttributionMilestoneStatusExpired   SeasonalAttributionMilestoneStatus = "expired"
)

// SeasonalAttributionMilestone is one seasonal attribution milestone, with what the planners need to act on
// it.
type SeasonalAttributionMilestone struct {
	Code         string
	Name         string
	VendorID     string
	Phone        string
	Budget       float64
	Unit         string
	ReorderPoint int
	Status       SeasonalAttributionMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SeasonalAttributionMilestone) IsTerminal() bool {
	switch s.Status {
	case SeasonalAttributionMilestoneStatusExpired:
		return true
	}
	return false
}

func (s *SeasonalAttributionMilestone) CanMoveTo(next SeasonalAttributionMilestoneStatus) bool {
	switch s.Status {
	case SeasonalAttributionMilestoneStatusRequested:
		switch next {
		case SeasonalAttributionMilestoneStatusGranted, SeasonalAttributionMilestoneStatusExpired:
			return true
		}
		return false
	case SeasonalAttributionMilestoneStatusGranted:
		switch next {
		case SeasonalAttributionMilestoneStatusRevoked:
			return true
		}
		return false
	case SeasonalAttributionMilestoneStatusRevoked:
		switch next {
		case SeasonalAttributionMilestoneStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SeasonalAttributionMilestone) MoveTo(next SeasonalAttributionMilestoneStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seasonal attribution milestone %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SeasonalAttributionMilestone) Label() string {
	return fmt.Sprintf("%v %v", "seasonal attribution milestone", s.Code)
}

func (s *SeasonalAttributionMilestone) ProjectedExposure() float64 {
	return math.Round((float64(s.ReorderPoint)-s.Budget)*100) / 100
}

func (s *SeasonalAttributionMilestone) Copy() *SeasonalAttributionMilestone {
	return &SeasonalAttributionMilestone{
		Code:         s.Code,
		Name:         s.Name,
		VendorID:     s.VendorID,
		Phone:        s.Phone,
		Budget:       s.Budget,
		Unit:         s.Unit,
		ReorderPoint: s.ReorderPoint,
		Status:       s.Status,
	}
}

func (s *SeasonalAttributionMilestone) GroupKey() string {
	return text.Normalize(s.Unit)
}

// NewSeasonalAttributionMilestone starts a seasonal attribution milestone in status requested.
func NewSeasonalAttributionMilestone(code string, name string) *SeasonalAttributionMilestone {
	return &SeasonalAttributionMilestone{
		Code:         code,
		Name:         name,
		VendorID:     "",
		Phone:        "",
		Budget:       0.0,
		Unit:         "",
		ReorderPoint: 0,
		Status:       SeasonalAttributionMilestoneStatusRequested,
	}
}

// SeasonalAttributionMilestoneRule is a rule a seasonal attribution milestone must pass. Check returns its
// problems, or none.
type SeasonalAttributionMilestoneRule interface {
	Check(item *SeasonalAttributionMilestone) []string
}

type SeasonalAttributionMilestoneRequiredCodeRule struct {
	Message string
}

var _ SeasonalAttributionMilestoneRule = (*SeasonalAttributionMilestoneRequiredCodeRule)(nil)

func (s *SeasonalAttributionMilestoneRequiredCodeRule) Check(item *SeasonalAttributionMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SeasonalAttributionMilestoneBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ SeasonalAttributionMilestoneRule = (*SeasonalAttributionMilestoneBudgetRangeRule)(nil)

func (s *SeasonalAttributionMilestoneBudgetRangeRule) Check(item *SeasonalAttributionMilestone) []string {
	value := item.Budget
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, s.Max))
	}
	return problems
}

type SeasonalAttributionMilestoneNameLengthRule struct {
	MaxLength int
}

var _ SeasonalAttributionMilestoneRule = (*SeasonalAttributionMilestoneNameLengthRule)(nil)

func (s *SeasonalAttributionMilestoneNameLengthRule) Check(item *SeasonalAttributionMilestone) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

// SeasonalAttributionMilestoneValidator runs every rule of a seasonal attribution milestone.
type SeasonalAttributionMilestoneValidator struct {
	Rules []SeasonalAttributionMilestoneRule
}

func (s *SeasonalAttributionMilestoneValidator) Validate(item *SeasonalAttributionMilestone) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SeasonalAttributionMilestoneValidator) RequireValid(item *SeasonalAttributionMilestone) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SeasonalAttributionMilestoneValidator) ValidateAll(items []*SeasonalAttributionMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSeasonalAttributionMilestoneValidator() *SeasonalAttributionMilestoneValidator {
	return &SeasonalAttributionMilestoneValidator{
		Rules: []SeasonalAttributionMilestoneRule{
			&SeasonalAttributionMilestoneRequiredCodeRule{
				Message: "seasonal attribution milestone needs this field",
			},
			&SeasonalAttributionMilestoneBudgetRangeRule{Min: 1.3, Max: 4367.7},
			&SeasonalAttributionMilestoneNameLengthRule{MaxLength: 32},
		},
	}
}

// SeasonalAttributionMilestoneStore keeps seasonal attribution milestones by code.
type SeasonalAttributionMilestoneStore interface {
	Find(code string) (*SeasonalAttributionMilestone, bool)
	Save(item *SeasonalAttributionMilestone)
	Remove(code string) bool
	List() []*SeasonalAttributionMilestone
}

// MemorySeasonalAttributionMilestoneStore keeps records in memory, in the order they were first saved.
type MemorySeasonalAttributionMilestoneStore struct {
	Items map[string]*SeasonalAttributionMilestone
	Order []string
}

var _ SeasonalAttributionMilestoneStore = (*MemorySeasonalAttributionMilestoneStore)(nil)

func (m *MemorySeasonalAttributionMilestoneStore) Find(code string) (*SeasonalAttributionMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySeasonalAttributionMilestoneStore) Save(item *SeasonalAttributionMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySeasonalAttributionMilestoneStore) Remove(code string) bool {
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

func (m *MemorySeasonalAttributionMilestoneStore) List() []*SeasonalAttributionMilestone {
	out := []*SeasonalAttributionMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySeasonalAttributionMilestoneStore() SeasonalAttributionMilestoneStore {
	return &MemorySeasonalAttributionMilestoneStore{
		Items: map[string]*SeasonalAttributionMilestone{},
		Order: []string{},
	}
}

// CachedSeasonalAttributionMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedSeasonalAttributionMilestoneStore struct {
	Inner  SeasonalAttributionMilestoneStore
	Cache  *cache.TTLCache[*SeasonalAttributionMilestone]
	Hits   int
	Misses int
}

var _ SeasonalAttributionMilestoneStore = (*CachedSeasonalAttributionMilestoneStore)(nil)

func (c *CachedSeasonalAttributionMilestoneStore) Find(code string) (*SeasonalAttributionMilestone, bool) {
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

func (c *CachedSeasonalAttributionMilestoneStore) Save(item *SeasonalAttributionMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSeasonalAttributionMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSeasonalAttributionMilestoneStore) List() []*SeasonalAttributionMilestone {
	return c.Inner.List()
}

func NewCachedSeasonalAttributionMilestoneStore(inner SeasonalAttributionMilestoneStore, ttl int, clockValue clock.Clock) SeasonalAttributionMilestoneStore {
	return &CachedSeasonalAttributionMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SeasonalAttributionMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SeasonalAttributionMilestoneQuery selects seasonal attribution milestones. Empty fields match all.
type SeasonalAttributionMilestoneQuery struct {
	Unit            string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (s *SeasonalAttributionMilestoneQuery) Matches(item *SeasonalAttributionMilestone) bool {
	if s.Unit != "" && text.Normalize(item.Unit) != text.Normalize(s.Unit) {
		return false
	}
	if item.ReorderPoint < s.MinReorderPoint {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SeasonalAttributionMilestoneQuery) Apply(items []*SeasonalAttributionMilestone) []*SeasonalAttributionMilestone {
	matched := collections.Filter(items, func(candidate *SeasonalAttributionMilestone) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSeasonalAttributionMilestones(store SeasonalAttributionMilestoneStore, query *SeasonalAttributionMilestoneQuery) []*SeasonalAttributionMilestone {
	return query.Apply(store.List())
}

// SeasonalAttributionMilestoneFactor is one step of the seasonal attribution milestone calculation.
type SeasonalAttributionMilestoneFactor interface {
	Describe() string
	Adjust(item *SeasonalAttributionMilestone, value float64) float64
}

type RoundingSeasonalAttributionMilestoneAdjuster struct {
	Step float64
}

var _ SeasonalAttributionMilestoneFactor = (*RoundingSeasonalAttributionMilestoneAdjuster)(nil)

func (r *RoundingSeasonalAttributionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSeasonalAttributionMilestoneAdjuster) Adjust(item *SeasonalAttributionMilestone, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapSeasonalAttributionMilestoneAdjuster struct {
	Cap float64
}

var _ SeasonalAttributionMilestoneFactor = (*CapSeasonalAttributionMilestoneAdjuster)(nil)

func (c *CapSeasonalAttributionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSeasonalAttributionMilestoneAdjuster) Adjust(item *SeasonalAttributionMilestone, value float64) float64 {
	return min(value, c.Cap)
}

type SeasonalAttributionMilestoneBudgetOffsetAdjuster struct {
	Weight float64
}

var _ SeasonalAttributionMilestoneFactor = (*SeasonalAttributionMilestoneBudgetOffsetAdjuster)(nil)

func (s *SeasonalAttributionMilestoneBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", s.Weight)
}

func (s *SeasonalAttributionMilestoneBudgetOffsetAdjuster) Adjust(item *SeasonalAttributionMilestone, value float64) float64 {
	return value + item.Budget*s.Weight
}

type TieredSeasonalAttributionMilestoneAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SeasonalAttributionMilestoneFactor = (*TieredSeasonalAttributionMilestoneAdjuster)(nil)

func (tsama *TieredSeasonalAttributionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tsama.Bounds))
}

func (tsama *TieredSeasonalAttributionMilestoneAdjuster) Adjust(item *SeasonalAttributionMilestone, value float64) float64 {
	for index := range len(tsama.Bounds) {
		if value <= tsama.Bounds[index] && index < len(tsama.Rates) {
			return value * tsama.Rates[index]
		}
	}
	return value
}

type MinimumSeasonalAttributionMilestoneAdjuster struct {
	Minimum float64
}

var _ SeasonalAttributionMilestoneFactor = (*MinimumSeasonalAttributionMilestoneAdjuster)(nil)

func (m *MinimumSeasonalAttributionMilestoneAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumSeasonalAttributionMilestoneAdjuster) Adjust(item *SeasonalAttributionMilestone, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitSeasonalAttributionMilestoneAdjuster struct {
	Factors map[string]float64
}

var _ SeasonalAttributionMilestoneFactor = (*UnitSeasonalAttributionMilestoneAdjuster)(nil)

func (u *UnitSeasonalAttributionMilestoneAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitSeasonalAttributionMilestoneAdjuster) Adjust(item *SeasonalAttributionMilestone, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SeasonalAttributionMilestoneEngine runs the seasonal attribution milestone steps in order and keeps a trace
// of each.
type SeasonalAttributionMilestoneEngine struct {
	Steps   []SeasonalAttributionMilestoneFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SeasonalAttributionMilestoneEngine) Evaluate(item *SeasonalAttributionMilestone) float64 {
	current := item.ProjectedExposure()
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

func (s *SeasonalAttributionMilestoneEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SeasonalAttributionMilestoneEngine) EvaluateAll(items []*SeasonalAttributionMilestone) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSeasonalAttributionMilestoneEngine() *SeasonalAttributionMilestoneEngine {
	return &SeasonalAttributionMilestoneEngine{
		Steps: []SeasonalAttributionMilestoneFactor{
			&RoundingSeasonalAttributionMilestoneAdjuster{Step: 0.05},
			&CapSeasonalAttributionMilestoneAdjuster{Cap: 17610.0},
			&SeasonalAttributionMilestoneBudgetOffsetAdjuster{Weight: 0.61},
			&TieredSeasonalAttributionMilestoneAdjuster{
				Bounds: []float64{1649.0, 2979.0},
				Rates:  []float64{1.03, 0.93},
			},
			&MinimumSeasonalAttributionMilestoneAdjuster{Minimum: 18.1},
			&UnitSeasonalAttributionMilestoneAdjuster{Factors: map[string]float64{"west": 0.74}},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 50399.4,
	}
}

// SeasonalAttributionMilestoneView how screens and exports show a seasonal attribution milestone.
type SeasonalAttributionMilestoneView struct {
	CodeText     string
	NameText     string
	VendorID     string
	PhoneText    string
	Budget       string
	Unit         string
	ReorderPoint string
	StatusLabel  string
}

func ToSeasonalAttributionMilestoneView(item *SeasonalAttributionMilestone) *SeasonalAttributionMilestoneView {
	return &SeasonalAttributionMilestoneView{
		CodeText:     text.Truncate(item.Code, 64),
		NameText:     item.Name,
		VendorID:     item.VendorID,
		PhoneText:    text.Truncate(item.Phone, 40),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Unit:         text.Truncate(item.Unit, 64),
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToSeasonalAttributionMilestoneViews(items []*SeasonalAttributionMilestone) []*SeasonalAttributionMilestoneView {
	views := []*SeasonalAttributionMilestoneView{}
	for _, item := range items {
		views = append(views, ToSeasonalAttributionMilestoneView(item))
	}
	return views
}

func SumSeasonalAttributionMilestoneView(view *SeasonalAttributionMilestoneView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedBudget + float64(parsedReorderPoint), nil
}

// SeasonalAttributionMilestoneReport totals of seasonal attribution milestones by unit.
type SeasonalAttributionMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SeasonalAttributionMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SeasonalAttributionMilestoneReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"unit", "count", "total", "share"})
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

func BuildSeasonalAttributionMilestoneReport(title string, items []*SeasonalAttributionMilestone, clockValue clock.Clock) *SeasonalAttributionMilestoneReport {
	groups := collections.GroupBy(items, func(entry *SeasonalAttributionMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SeasonalAttributionMilestone) float64 { return entry.ProjectedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &SeasonalAttributionMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SeasonalAttributionMilestoneWorkflow moves seasonal attribution milestones through their life cycle and
// keeps a journal of what it did.
type SeasonalAttributionMilestoneWorkflow struct {
	Store     SeasonalAttributionMilestoneStore
	Validator *SeasonalAttributionMilestoneValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SeasonalAttributionMilestoneEngine
}

func (s *SeasonalAttributionMilestoneWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SeasonalAttributionMilestoneWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal attribution milestone %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SeasonalAttributionMilestoneStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SeasonalAttributionMilestoneWorkflow) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seasonal attribution milestone %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SeasonalAttributionMilestoneStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SeasonalAttributionMilestoneWorkflow) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seasonal attribution milestone %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SeasonalAttributionMilestoneWorkflow) Audit(cutoff int) int {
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

func NewSeasonalAttributionMilestoneWorkflow(store SeasonalAttributionMilestoneStore, clockValue clock.Clock) *SeasonalAttributionMilestoneWorkflow {
	return &SeasonalAttributionMilestoneWorkflow{
		Store:     store,
		Validator: DefaultSeasonalAttributionMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSeasonalAttributionMilestoneEngine(),
	}
}

func SeasonalAttributionMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.4
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeSeasonalAttributionMilestoneCode puts a seasonal attribution milestone code in its canonical SAM-
// form.
func NormalizeSeasonalAttributionMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SAM-") {
		return clean
	}
	return fmt.Sprintf("SAM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeSeasonalAttributionMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
