// Package plan holds the shrink plan records of storeops's shrink work, and the rules, stores, and
// calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ShrinkPlanStatus where a shrink plan is in its life cycle.
type ShrinkPlanStatus string

const (
	ShrinkPlanStatusOpen     ShrinkPlanStatus = "open"
	ShrinkPlanStatusInReview ShrinkPlanStatus = "in_review"
	ShrinkPlanStatusResolved ShrinkPlanStatus = "resolved"
	ShrinkPlanStatusReopened ShrinkPlanStatus = "reopened"
	ShrinkPlanStatusArchived ShrinkPlanStatus = "archived"
)

// ShrinkPlan is the record of a shrink plan and its current status.
type ShrinkPlan struct {
	Code      string
	Title     string
	ShelfCode string
	StoreID   string
	OwnerID   string
	Visible   bool
	ListPrice float64
	Checksum  string
	Discount  float64
	CreatedAt int
	Status    ShrinkPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ShrinkPlan) IsTerminal() bool {
	switch s.Status {
	case ShrinkPlanStatusArchived:
		return true
	}
	return false
}

func (s *ShrinkPlan) CanMoveTo(next ShrinkPlanStatus) bool {
	switch s.Status {
	case ShrinkPlanStatusOpen:
		return next == ShrinkPlanStatusResolved
	case ShrinkPlanStatusInReview:
		return next == ShrinkPlanStatusResolved || next == ShrinkPlanStatusArchived
	case ShrinkPlanStatusResolved:
		switch next {
		case ShrinkPlanStatusReopened, ShrinkPlanStatusArchived:
			return true
		}
		return false
	case ShrinkPlanStatusReopened:
		return next == ShrinkPlanStatusArchived
	}
	return false
}

func (s *ShrinkPlan) MoveTo(next ShrinkPlanStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("shrink plan %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *ShrinkPlan) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ShrinkPlan) AdjustedLoad() float64 {
	return math.Round(float64(s.CreatedAt)*s.ListPrice*100) / 100
}

func (s *ShrinkPlan) Copy() *ShrinkPlan {
	return &ShrinkPlan{
		Code:      s.Code,
		Title:     s.Title,
		ShelfCode: s.ShelfCode,
		StoreID:   s.StoreID,
		OwnerID:   s.OwnerID,
		Visible:   s.Visible,
		ListPrice: s.ListPrice,
		Checksum:  s.Checksum,
		Discount:  s.Discount,
		CreatedAt: s.CreatedAt,
		Status:    s.Status,
	}
}

func (s *ShrinkPlan) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewShrinkPlan starts a shrink plan in status open.
func NewShrinkPlan(code string, title string) *ShrinkPlan {
	return &ShrinkPlan{
		Code:      code,
		Title:     title,
		ShelfCode: "",
		StoreID:   "",
		OwnerID:   "",
		Visible:   false,
		ListPrice: 0.0,
		Checksum:  "",
		Discount:  0.0,
		CreatedAt: 0,
		Status:    ShrinkPlanStatusOpen,
	}
}

// ShrinkPlanRule is a rule a shrink plan must pass. Check returns its problems, or none.
type ShrinkPlanRule interface {
	Check(item *ShrinkPlan) []string
}

type ShrinkPlanCodePrefixRule struct {
	Prefix string
}

var _ ShrinkPlanRule = (*ShrinkPlanCodePrefixRule)(nil)

func (s *ShrinkPlanCodePrefixRule) Check(item *ShrinkPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ShrinkPlanAllowedChecksumRule struct {
	Allowed []string
}

var _ ShrinkPlanRule = (*ShrinkPlanAllowedChecksumRule)(nil)

func (s *ShrinkPlanAllowedChecksumRule) Check(item *ShrinkPlan) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Checksum)) {
		return []string{fmt.Sprintf("checksum %v is unknown", item.Checksum)}
	}
	return []string{}
}

type ShrinkPlanRequiredTitleRule struct {
	Message string
}

var _ ShrinkPlanRule = (*ShrinkPlanRequiredTitleRule)(nil)

func (s *ShrinkPlanRequiredTitleRule) Check(item *ShrinkPlan) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type ShrinkPlanListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ShrinkPlanRule = (*ShrinkPlanListPriceRangeRule)(nil)

func (s *ShrinkPlanListPriceRangeRule) Check(item *ShrinkPlan) []string {
	value := item.ListPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("list price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

// ShrinkPlanValidator runs every rule of a shrink plan.
type ShrinkPlanValidator struct {
	Rules []ShrinkPlanRule
}

func (s *ShrinkPlanValidator) Validate(item *ShrinkPlan) []string {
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

func (s *ShrinkPlanValidator) RequireValid(item *ShrinkPlan) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ShrinkPlanValidator) ValidateAll(items []*ShrinkPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultShrinkPlanValidator() *ShrinkPlanValidator {
	return &ShrinkPlanValidator{
		Rules: []ShrinkPlanRule{
			&ShrinkPlanCodePrefixRule{Prefix: "OPS"},
			&ShrinkPlanAllowedChecksumRule{Allowed: []string{"regional", "global", "weighted"}},
			&ShrinkPlanRequiredTitleRule{Message: "shrink plan needs this field"},
			&ShrinkPlanListPriceRangeRule{Min: 2.3, Max: 4328.8},
		},
	}
}

// ShrinkPlanStore keeps shrink plans by code.
type ShrinkPlanStore interface {
	Find(code string) (*ShrinkPlan, bool)
	Save(item *ShrinkPlan)
	Remove(code string) bool
	List() []*ShrinkPlan
}

// MemoryShrinkPlanStore keeps records in memory, in the order they were first saved.
type MemoryShrinkPlanStore struct {
	Items map[string]*ShrinkPlan
	Order []string
}

var _ ShrinkPlanStore = (*MemoryShrinkPlanStore)(nil)

func (m *MemoryShrinkPlanStore) Find(code string) (*ShrinkPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryShrinkPlanStore) Save(item *ShrinkPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryShrinkPlanStore) Remove(code string) bool {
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

func (m *MemoryShrinkPlanStore) List() []*ShrinkPlan {
	out := []*ShrinkPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryShrinkPlanStore() ShrinkPlanStore {
	return &MemoryShrinkPlanStore{Items: map[string]*ShrinkPlan{}, Order: []string{}}
}

// CachedShrinkPlanStore serves reads from a short-lived cache in front of another store.
type CachedShrinkPlanStore struct {
	Inner  ShrinkPlanStore
	Cache  *cache.TTLCache[*ShrinkPlan]
	Hits   int
	Misses int
}

var _ ShrinkPlanStore = (*CachedShrinkPlanStore)(nil)

func (c *CachedShrinkPlanStore) Find(code string) (*ShrinkPlan, bool) {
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

func (c *CachedShrinkPlanStore) Save(item *ShrinkPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedShrinkPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedShrinkPlanStore) List() []*ShrinkPlan {
	return c.Inner.List()
}

func NewCachedShrinkPlanStore(inner ShrinkPlanStore, ttl int, clockValue clock.Clock) ShrinkPlanStore {
	return &CachedShrinkPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ShrinkPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ShrinkPlanQuery selects shrink plans. Empty fields match all.
type ShrinkPlanQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (s *ShrinkPlanQuery) Matches(item *ShrinkPlan) bool {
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

func (s *ShrinkPlanQuery) Apply(items []*ShrinkPlan) []*ShrinkPlan {
	matched := collections.Filter(items, func(candidate *ShrinkPlan) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindShrinkPlans(store ShrinkPlanStore, query *ShrinkPlanQuery) []*ShrinkPlan {
	return query.Apply(store.List())
}

// ShrinkPlanModifier is one step of the shrink plan calculation.
type ShrinkPlanModifier interface {
	Describe() string
	Adjust(item *ShrinkPlan, value float64) float64
}

type TitleShrinkPlanAdjuster struct {
	Factors map[string]float64
}

var _ ShrinkPlanModifier = (*TitleShrinkPlanAdjuster)(nil)

func (tspa *TitleShrinkPlanAdjuster) Describe() string {
	return "by title"
}

func (tspa *TitleShrinkPlanAdjuster) Adjust(item *ShrinkPlan, value float64) float64 {
	factor, ok := tspa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentShrinkPlanAdjuster struct {
	Percent float64
}

var _ ShrinkPlanModifier = (*PercentShrinkPlanAdjuster)(nil)

func (p *PercentShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentShrinkPlanAdjuster) Adjust(item *ShrinkPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingShrinkPlanAdjuster struct {
	Step float64
}

var _ ShrinkPlanModifier = (*RoundingShrinkPlanAdjuster)(nil)

func (r *RoundingShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingShrinkPlanAdjuster) Adjust(item *ShrinkPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapShrinkPlanAdjuster struct {
	Cap float64
}

var _ ShrinkPlanModifier = (*CapShrinkPlanAdjuster)(nil)

func (c *CapShrinkPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapShrinkPlanAdjuster) Adjust(item *ShrinkPlan, value float64) float64 {
	return min(value, c.Cap)
}

// ShrinkPlanEngine runs the shrink plan steps in order and keeps a trace of each.
type ShrinkPlanEngine struct {
	Steps   []ShrinkPlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ShrinkPlanEngine) Price(item *ShrinkPlan) float64 {
	current := item.AdjustedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ShrinkPlanEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ShrinkPlanEngine) EvaluateAll(items []*ShrinkPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultShrinkPlanEngine() *ShrinkPlanEngine {
	return &ShrinkPlanEngine{
		Steps: []ShrinkPlanModifier{
			&TitleShrinkPlanAdjuster{Factors: map[string]float64{"online": 0.96, "east": 0.75, "central": 1.08}},
			&PercentShrinkPlanAdjuster{Percent: 14.2},
			&RoundingShrinkPlanAdjuster{Step: 0.05},
			&CapShrinkPlanAdjuster{Cap: 49511.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 63011.5,
	}
}

// ShrinkPlanView how screens and exports show a shrink plan.
type ShrinkPlanView struct {
	CodeText      string
	Title         string
	ShelfCodeText string
	StoreIDText   string
	OwnerIDText   string
	Visible       string
	ListPriceText string
	Checksum      string
	Discount      string
	CreatedAt     string
	StatusLabel   string
}

func ToShrinkPlanView(item *ShrinkPlan) *ShrinkPlanView {
	return &ShrinkPlanView{
		CodeText:      item.Code,
		Title:         item.Title,
		ShelfCodeText: item.ShelfCode,
		StoreIDText:   text.Truncate(item.StoreID, 80),
		OwnerIDText:   text.Truncate(item.OwnerID, 64),
		Visible:       fmt.Sprintf("%v", item.Visible),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Checksum:      text.Truncate(item.Checksum, 64),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToShrinkPlanViews(items []*ShrinkPlan) []*ShrinkPlanView {
	views := []*ShrinkPlanView{}
	for _, item := range items {
		views = append(views, ToShrinkPlanView(item))
	}
	return views
}

func SumShrinkPlanView(view *ShrinkPlanView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedListPrice + parsedDiscount + float64(parsedCreatedAt), nil
}

// ShrinkPlanReport totals of shrink plans by title.
type ShrinkPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *ShrinkPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *ShrinkPlanReport) Render() string {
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

func BuildShrinkPlanReport(title string, items []*ShrinkPlan, clockValue clock.Clock) *ShrinkPlanReport {
	groups := collections.GroupBy(items, func(entry *ShrinkPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ShrinkPlan) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &ShrinkPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ShrinkPlanWorkflow moves shrink plans through their life cycle and keeps a journal of what it did.
type ShrinkPlanWorkflow struct {
	Store     ShrinkPlanStore
	Validator *ShrinkPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ShrinkPlanEngine
}

func (s *ShrinkPlanWorkflow) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *ShrinkPlanWorkflow) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink plan %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ShrinkPlanStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (s *ShrinkPlanWorkflow) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("shrink plan %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ShrinkPlanStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (s *ShrinkPlanWorkflow) Score(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("shrink plan %v not found", code)
	}
	result := s.Engine.Price(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *ShrinkPlanWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewShrinkPlanWorkflow(store ShrinkPlanStore, clockValue clock.Clock) *ShrinkPlanWorkflow {
	return &ShrinkPlanWorkflow{
		Store:     store,
		Validator: DefaultShrinkPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultShrinkPlanEngine(),
	}
}

func ShrinkPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeShrinkPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ShrinkPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
