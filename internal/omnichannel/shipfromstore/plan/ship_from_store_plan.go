// Package plan holds the ship from store plan records of omnichannel's ship from store work, and the rules,
// stores, and calculations around them.
package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShipFromStorePlanStatus where a ship from store plan is in its life cycle.
type ShipFromStorePlanStatus string

const (
	ShipFromStorePlanStatusDraft     ShipFromStorePlanStatus = "draft"
	ShipFromStorePlanStatusPending   ShipFromStorePlanStatus = "pending"
	ShipFromStorePlanStatusActive    ShipFromStorePlanStatus = "active"
	ShipFromStorePlanStatusSuspended ShipFromStorePlanStatus = "suspended"
	ShipFromStorePlanStatusClosed    ShipFromStorePlanStatus = "closed"
)

// ShipFromStorePlan is the record of a ship from store plan and its current status.
type ShipFromStorePlan struct {
	Code       string
	Name       string
	Region     string
	WindowDays int
	UpdatedAt  int
	Title      string
	Revision   int
	Capacity   int
	UnitPrice  float64
	Notes      string
	Status     ShipFromStorePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShipFromStorePlan) IsTerminal() bool {
	switch s.Status {
	case ShipFromStorePlanStatusClosed:
		return true
	}
	return false
}

func (s *ShipFromStorePlan) CanMoveTo(next ShipFromStorePlanStatus) bool {
	switch s.Status {
	case ShipFromStorePlanStatusDraft:
		return next == ShipFromStorePlanStatusActive || next == ShipFromStorePlanStatusClosed
	case ShipFromStorePlanStatusPending:
		switch next {
		case ShipFromStorePlanStatusActive, ShipFromStorePlanStatusClosed:
			return true
		}
		return false
	case ShipFromStorePlanStatusActive:
		return next == ShipFromStorePlanStatusSuspended || next == ShipFromStorePlanStatusClosed
	case ShipFromStorePlanStatusSuspended:
		return next == ShipFromStorePlanStatusClosed
	}
	return false
}

func (s *ShipFromStorePlan) MoveTo(next ShipFromStorePlanStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("ship from store plan %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.UpdatedAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *ShipFromStorePlan) Label() string {
	return fmt.Sprintf("%v (%v)", s.Code, s.Name)
}

func (s *ShipFromStorePlan) AdjustedLoad() float64 {
	return math.Round((float64(s.WindowDays)+float64(s.Revision))*100) / 100
}

func (s *ShipFromStorePlan) Copy() *ShipFromStorePlan {
	return &ShipFromStorePlan{
		Code:       s.Code,
		Name:       s.Name,
		Region:     s.Region,
		WindowDays: s.WindowDays,
		UpdatedAt:  s.UpdatedAt,
		Title:      s.Title,
		Revision:   s.Revision,
		Capacity:   s.Capacity,
		UnitPrice:  s.UnitPrice,
		Notes:      s.Notes,
		Status:     s.Status,
	}
}

func (s *ShipFromStorePlan) GroupKey() string {
	return text.Normalize(s.Region)
}

// NewShipFromStorePlan starts a ship from store plan in status draft.
func NewShipFromStorePlan(code string, name string) *ShipFromStorePlan {
	return &ShipFromStorePlan{
		Code:       code,
		Name:       name,
		Region:     "",
		WindowDays: 0,
		UpdatedAt:  0,
		Title:      "",
		Revision:   0,
		Capacity:   0,
		UnitPrice:  0.0,
		Notes:      "",
		Status:     ShipFromStorePlanStatusDraft,
	}
}

// ShipFromStorePlanRule is a rule a ship from store plan must pass. Check returns its problems, or none.
type ShipFromStorePlanRule interface {
	Check(item *ShipFromStorePlan) []string
}

type ShipFromStorePlanNameLengthRule struct {
	MaxLength int
}

var _ ShipFromStorePlanRule = (*ShipFromStorePlanNameLengthRule)(nil)

func (s *ShipFromStorePlanNameLengthRule) Check(item *ShipFromStorePlan) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ShipFromStorePlanCodePrefixRule struct {
	Prefix string
}

var _ ShipFromStorePlanRule = (*ShipFromStorePlanCodePrefixRule)(nil)

func (s *ShipFromStorePlanCodePrefixRule) Check(item *ShipFromStorePlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShipFromStorePlanRequiredNameRule struct {
	Message string
}

var _ ShipFromStorePlanRule = (*ShipFromStorePlanRequiredNameRule)(nil)

func (s *ShipFromStorePlanRequiredNameRule) Check(item *ShipFromStorePlan) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ShipFromStorePlanValidator runs every rule of a ship from store plan.
type ShipFromStorePlanValidator struct {
	Rules []ShipFromStorePlanRule
}

func (s *ShipFromStorePlanValidator) Validate(item *ShipFromStorePlan) []string {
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

func (s *ShipFromStorePlanValidator) RequireValid(item *ShipFromStorePlan) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShipFromStorePlanValidator) ValidateAll(items []*ShipFromStorePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShipFromStorePlanValidator() *ShipFromStorePlanValidator {
	return &ShipFromStorePlanValidator{
		Rules: []ShipFromStorePlanRule{
			&ShipFromStorePlanNameLengthRule{MaxLength: 86400},
			&ShipFromStorePlanCodePrefixRule{Prefix: "ACM"},
			&ShipFromStorePlanRequiredNameRule{Message: "ship from store plan needs this field"},
		},
	}
}

// ShipFromStorePlanStore keeps ship from store plans by code.
type ShipFromStorePlanStore interface {
	Find(code string) (*ShipFromStorePlan, bool)
	Save(item *ShipFromStorePlan)
	Remove(code string) bool
	List() []*ShipFromStorePlan
}

// MemoryShipFromStorePlanStore keeps records in memory, in the order they were first saved.
type MemoryShipFromStorePlanStore struct {
	Items map[string]*ShipFromStorePlan
	Order []string
}

var _ ShipFromStorePlanStore = (*MemoryShipFromStorePlanStore)(nil)

func (m *MemoryShipFromStorePlanStore) Find(code string) (*ShipFromStorePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShipFromStorePlanStore) Save(item *ShipFromStorePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShipFromStorePlanStore) Remove(code string) bool {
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

func (m *MemoryShipFromStorePlanStore) List() []*ShipFromStorePlan {
	out := []*ShipFromStorePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShipFromStorePlanStore() ShipFromStorePlanStore {
	return &MemoryShipFromStorePlanStore{Items: map[string]*ShipFromStorePlan{}, Order: []string{}}
}

// CachedShipFromStorePlanStore serves reads from a short-lived cache in front of another store.
type CachedShipFromStorePlanStore struct {
	Inner  ShipFromStorePlanStore
	Cache  *cache.TTLCache[*ShipFromStorePlan]
	Hits   int
	Misses int
}

var _ ShipFromStorePlanStore = (*CachedShipFromStorePlanStore)(nil)

func (c *CachedShipFromStorePlanStore) Find(code string) (*ShipFromStorePlan, bool) {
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

func (c *CachedShipFromStorePlanStore) Save(item *ShipFromStorePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShipFromStorePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShipFromStorePlanStore) List() []*ShipFromStorePlan {
	return c.Inner.List()
}

func NewCachedShipFromStorePlanStore(inner ShipFromStorePlanStore, ttl int, clockValue clock.Clock) ShipFromStorePlanStore {
	return &CachedShipFromStorePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShipFromStorePlan](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShipFromStorePlanQuery selects ship from store plans. Empty fields match all.
type ShipFromStorePlanQuery struct {
	Region       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (s *ShipFromStorePlanQuery) Matches(item *ShipFromStorePlan) bool {
	if s.Region != "" && text.Normalize(item.Region) != text.Normalize(s.Region) {
		return false
	}
	if item.UnitPrice < s.MinUnitPrice {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ShipFromStorePlanQuery) Apply(items []*ShipFromStorePlan) []*ShipFromStorePlan {
	matched := collections.Filter(items, func(candidate *ShipFromStorePlan) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShipFromStorePlans(store ShipFromStorePlanStore, query *ShipFromStorePlanQuery) []*ShipFromStorePlan {
	return query.Apply(store.List())
}

// ShipFromStorePlanAdjuster is one step of the ship from store plan calculation.
type ShipFromStorePlanAdjuster interface {
	Describe() string
	Adjust(item *ShipFromStorePlan, value float64) float64
}

type MinimumShipFromStorePlanAdjuster struct {
	Minimum float64
}

var _ ShipFromStorePlanAdjuster = (*MinimumShipFromStorePlanAdjuster)(nil)

func (m *MinimumShipFromStorePlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumShipFromStorePlanAdjuster) Adjust(item *ShipFromStorePlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapShipFromStorePlanAdjuster struct {
	Cap float64
}

var _ ShipFromStorePlanAdjuster = (*CapShipFromStorePlanAdjuster)(nil)

func (c *CapShipFromStorePlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShipFromStorePlanAdjuster) Adjust(item *ShipFromStorePlan, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingShipFromStorePlanAdjuster struct {
	Step float64
}

var _ ShipFromStorePlanAdjuster = (*RoundingShipFromStorePlanAdjuster)(nil)

func (r *RoundingShipFromStorePlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShipFromStorePlanAdjuster) Adjust(item *ShipFromStorePlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentShipFromStorePlanAdjuster struct {
	Percent float64
}

var _ ShipFromStorePlanAdjuster = (*PercentShipFromStorePlanAdjuster)(nil)

func (p *PercentShipFromStorePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShipFromStorePlanAdjuster) Adjust(item *ShipFromStorePlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type ShipFromStorePlanWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ ShipFromStorePlanAdjuster = (*ShipFromStorePlanWindowDaysOffsetAdjuster)(nil)

func (s *ShipFromStorePlanWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", s.Weight)
}

func (s *ShipFromStorePlanWindowDaysOffsetAdjuster) Adjust(item *ShipFromStorePlan, value float64) float64 {
	return value + float64(item.WindowDays)*s.Weight
}

type RegionShipFromStorePlanAdjuster struct {
	Factors map[string]float64
}

var _ ShipFromStorePlanAdjuster = (*RegionShipFromStorePlanAdjuster)(nil)

func (r *RegionShipFromStorePlanAdjuster) Describe() string {
	return "by region"
}

func (r *RegionShipFromStorePlanAdjuster) Adjust(item *ShipFromStorePlan, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ShipFromStorePlanEngine runs the ship from store plan steps in order and keeps a trace of each.
type ShipFromStorePlanEngine struct {
	Steps   []ShipFromStorePlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShipFromStorePlanEngine) Compute(item *ShipFromStorePlan) float64 {
	current := item.AdjustedLoad()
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

func (s *ShipFromStorePlanEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShipFromStorePlanEngine) EvaluateAll(items []*ShipFromStorePlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Compute(item)
	}
	return results
}

func DefaultShipFromStorePlanEngine() *ShipFromStorePlanEngine {
	return &ShipFromStorePlanEngine{
		Steps: []ShipFromStorePlanAdjuster{
			&MinimumShipFromStorePlanAdjuster{Minimum: 47.4},
			&CapShipFromStorePlanAdjuster{Cap: 11762.0},
			&RoundingShipFromStorePlanAdjuster{Step: 5.0},
			&PercentShipFromStorePlanAdjuster{Percent: -7.0},
			&ShipFromStorePlanWindowDaysOffsetAdjuster{Weight: 0.85},
			&RegionShipFromStorePlanAdjuster{Factors: map[string]float64{"online": 1.09}},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 55559.9,
	}
}

// ShipFromStorePlanView how screens and exports show a ship from store plan.
type ShipFromStorePlanView struct {
	CodeText     string
	Name         string
	RegionText   string
	WindowDays   string
	UpdatedAt    string
	TitleText    string
	RevisionText string
	Capacity     string
	UnitPrice    string
	Notes        string
	StatusLabel  string
}

func ToShipFromStorePlanView(item *ShipFromStorePlan) *ShipFromStorePlanView {
	return &ShipFromStorePlanView{
		CodeText:     item.Code,
		Name:         text.Truncate(item.Name, 120),
		RegionText:   text.Truncate(item.Region, 120),
		WindowDays:   strconv.Itoa(item.WindowDays),
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		TitleText:    text.Truncate(item.Title, 120),
		RevisionText: strconv.Itoa(item.Revision),
		Capacity:     strconv.Itoa(item.Capacity),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Notes:        text.Truncate(item.Notes, 120),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToShipFromStorePlanViews(items []*ShipFromStorePlan) []*ShipFromStorePlanView {
	views := []*ShipFromStorePlanView{}
	for _, item := range items {
		views = append(views, ToShipFromStorePlanView(item))
	}
	return views
}

func SumShipFromStorePlanView(view *ShipFromStorePlanView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedUpdatedAt) + float64(parsedRevision), nil
}

// ShipFromStorePlanReport totals of ship from store plans by region.
type ShipFromStorePlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShipFromStorePlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShipFromStorePlanReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"region", "count", "total", "share"})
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

func BuildShipFromStorePlanReport(title string, items []*ShipFromStorePlan, clockValue clock.Clock) *ShipFromStorePlanReport {
	groups := collections.GroupBy(items, func(entry *ShipFromStorePlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShipFromStorePlan) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ShipFromStorePlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ShipFromStorePlanCoordinator moves ship from store plans through their life cycle and keeps a journal of
// what it did.
type ShipFromStorePlanCoordinator struct {
	Store     ShipFromStorePlanStore
	Validator *ShipFromStorePlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShipFromStorePlanEngine
}

func (s *ShipFromStorePlanCoordinator) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShipFromStorePlanCoordinator) Start(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store plan %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShipFromStorePlanStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (s *ShipFromStorePlanCoordinator) Close(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("ship from store plan %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShipFromStorePlanStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (s *ShipFromStorePlanCoordinator) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("ship from store plan %v not found", code)
	}
	result := s.Engine.Compute(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShipFromStorePlanCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewShipFromStorePlanCoordinator(store ShipFromStorePlanStore, clockValue clock.Clock) *ShipFromStorePlanCoordinator {
	return &ShipFromStorePlanCoordinator{
		Store:     store,
		Validator: DefaultShipFromStorePlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShipFromStorePlanEngine(),
	}
}

// ClassifyShipFromStorePlan names the band a ship from store plan score falls in.
func ClassifyShipFromStorePlan(score float64) string {
	if score < 27.2 {
		return "low"
	}
	if score < 33.6 {
		return "medium"
	}
	if score < 81.5 {
		return "critical"
	}
	if score < 88.5 {
		return "watch"
	}
	return "minimal"
}

// ProbeShipFromStorePlan runs the default retry policy against a probe that succeeds late.
func ProbeShipFromStorePlan() int {
	policy := retry.DefaultPolicy("ship-from-store-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
