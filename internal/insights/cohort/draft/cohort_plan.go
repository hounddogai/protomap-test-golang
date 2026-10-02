package draft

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

// CohortPlanStatus where a cohort plan is in its life cycle.
type CohortPlanStatus string

const (
	CohortPlanStatusRequested CohortPlanStatus = "requested"
	CohortPlanStatusGranted   CohortPlanStatus = "granted"
	CohortPlanStatusRevoked   CohortPlanStatus = "revoked"
	CohortPlanStatusExpired   CohortPlanStatus = "expired"
)

// CohortPlan is a cohort plan. Its code is unique within a tenant.
type CohortPlan struct {
	Code       string
	Title      string
	Rate       float64
	PackSize   int
	OwnerID    string
	Margin     float64
	Attempts   int
	BasketSize int
	Status     CohortPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortPlan) IsTerminal() bool {
	switch c.Status {
	case CohortPlanStatusExpired:
		return true
	}
	return false
}

func (c *CohortPlan) CanMoveTo(next CohortPlanStatus) bool {
	switch c.Status {
	case CohortPlanStatusRequested:
		switch next {
		case CohortPlanStatusRevoked:
			return true
		}
		return false
	case CohortPlanStatusGranted:
		return next == CohortPlanStatusExpired
	case CohortPlanStatusRevoked:
		switch next {
		case CohortPlanStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortPlan) MoveTo(next CohortPlanStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort plan %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortPlan) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CohortPlan) AdjustedExposure() float64 {
	return math.Round((c.Rate-float64(c.PackSize))*100) / 100
}

func (c *CohortPlan) Copy() *CohortPlan {
	return &CohortPlan{
		Code:       c.Code,
		Title:      c.Title,
		Rate:       c.Rate,
		PackSize:   c.PackSize,
		OwnerID:    c.OwnerID,
		Margin:     c.Margin,
		Attempts:   c.Attempts,
		BasketSize: c.BasketSize,
		Status:     c.Status,
	}
}

func (c *CohortPlan) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCohortPlan starts a cohort plan in status requested.
func NewCohortPlan(code string, title string) *CohortPlan {
	return &CohortPlan{
		Code:       code,
		Title:      title,
		Rate:       0.0,
		PackSize:   0,
		OwnerID:    "",
		Margin:     0.0,
		Attempts:   0,
		BasketSize: 0,
		Status:     CohortPlanStatusRequested,
	}
}

// CohortPlanRule is a rule a cohort plan must pass. Check returns its problems, or none.
type CohortPlanRule interface {
	Check(item *CohortPlan) []string
}

type CohortPlanAttemptsRangeRule struct {
	Min int
	Max int
}

var _ CohortPlanRule = (*CohortPlanAttemptsRangeRule)(nil)

func (c *CohortPlanAttemptsRangeRule) Check(item *CohortPlan) []string {
	value := item.Attempts
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, c.Max))
	}
	return problems
}

type CohortPlanRequiredTitleRule struct {
	Message string
}

var _ CohortPlanRule = (*CohortPlanRequiredTitleRule)(nil)

func (c *CohortPlanRequiredTitleRule) Check(item *CohortPlan) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortPlanAllowedCodeRule struct {
	Allowed []string
}

var _ CohortPlanRule = (*CohortPlanAllowedCodeRule)(nil)

func (c *CohortPlanAllowedCodeRule) Check(item *CohortPlan) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type CohortPlanTitleLengthRule struct {
	MaxLength int
}

var _ CohortPlanRule = (*CohortPlanTitleLengthRule)(nil)

func (c *CohortPlanTitleLengthRule) Check(item *CohortPlan) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortPlanCodePrefixRule struct {
	Prefix string
}

var _ CohortPlanRule = (*CohortPlanCodePrefixRule)(nil)

func (c *CohortPlanCodePrefixRule) Check(item *CohortPlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

// CohortPlanValidator runs every rule of a cohort plan.
type CohortPlanValidator struct {
	Rules []CohortPlanRule
}

func (c *CohortPlanValidator) Validate(item *CohortPlan) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortPlanValidator) RequireValid(item *CohortPlan) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortPlanValidator) ValidateAll(items []*CohortPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortPlanValidator() *CohortPlanValidator {
	return &CohortPlanValidator{
		Rules: []CohortPlanRule{
			&CohortPlanAttemptsRangeRule{Min: 32, Max: 80},
			&CohortPlanRequiredTitleRule{Message: "cohort plan needs an entry"},
			&CohortPlanAllowedCodeRule{Allowed: []string{"adaptive"}},
			&CohortPlanTitleLengthRule{MaxLength: 32},
			&CohortPlanCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// CohortPlanStore keeps cohort plans by code.
type CohortPlanStore interface {
	Find(code string) (*CohortPlan, bool)
	Save(item *CohortPlan)
	Remove(code string) bool
	List() []*CohortPlan
}

// MemoryCohortPlanStore keeps records in memory, in the order they were first saved.
type MemoryCohortPlanStore struct {
	Items map[string]*CohortPlan
	Order []string
}

var _ CohortPlanStore = (*MemoryCohortPlanStore)(nil)

func (m *MemoryCohortPlanStore) Find(code string) (*CohortPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortPlanStore) Save(item *CohortPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortPlanStore) Remove(code string) bool {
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

func (m *MemoryCohortPlanStore) List() []*CohortPlan {
	out := []*CohortPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortPlanStore() CohortPlanStore {
	return &MemoryCohortPlanStore{Items: map[string]*CohortPlan{}, Order: []string{}}
}

// CachedCohortPlanStore serves reads from a short-lived cache in front of another store.
type CachedCohortPlanStore struct {
	Inner  CohortPlanStore
	Cache  *cache.TTLCache[*CohortPlan]
	Hits   int
	Misses int
}

var _ CohortPlanStore = (*CachedCohortPlanStore)(nil)

func (c *CachedCohortPlanStore) Find(code string) (*CohortPlan, bool) {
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

func (c *CachedCohortPlanStore) Save(item *CohortPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortPlanStore) List() []*CohortPlan {
	return c.Inner.List()
}

func NewCachedCohortPlanStore(inner CohortPlanStore, ttl int, clockValue clock.Clock) CohortPlanStore {
	return &CachedCohortPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortPlan](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortPlanQuery selects cohort plans. Empty fields match all.
type CohortPlanQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (c *CohortPlanQuery) Matches(item *CohortPlan) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.PackSize < c.MinPackSize {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortPlanQuery) Apply(items []*CohortPlan) []*CohortPlan {
	matched := collections.Filter(items, func(candidate *CohortPlan) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortPlans(store CohortPlanStore, query *CohortPlanQuery) []*CohortPlan {
	return query.Apply(store.List())
}

// CohortPlanAdjuster is one step of the cohort plan calculation.
type CohortPlanAdjuster interface {
	Describe() string
	Adjust(item *CohortPlan, value float64) float64
}

type TitleCohortPlanAdjuster struct {
	Factors map[string]float64
}

var _ CohortPlanAdjuster = (*TitleCohortPlanAdjuster)(nil)

func (tcpa *TitleCohortPlanAdjuster) Describe() string {
	return "by title"
}

func (tcpa *TitleCohortPlanAdjuster) Adjust(item *CohortPlan, value float64) float64 {
	factor, ok := tcpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CohortPlanPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ CohortPlanAdjuster = (*CohortPlanPackSizeOffsetAdjuster)(nil)

func (c *CohortPlanPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", c.Weight)
}

func (c *CohortPlanPackSizeOffsetAdjuster) Adjust(item *CohortPlan, value float64) float64 {
	return value + float64(item.PackSize)*c.Weight
}

type MinimumCohortPlanAdjuster struct {
	Minimum float64
}

var _ CohortPlanAdjuster = (*MinimumCohortPlanAdjuster)(nil)

func (m *MinimumCohortPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCohortPlanAdjuster) Adjust(item *CohortPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentCohortPlanAdjuster struct {
	Percent float64
}

var _ CohortPlanAdjuster = (*PercentCohortPlanAdjuster)(nil)

func (p *PercentCohortPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCohortPlanAdjuster) Adjust(item *CohortPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredCohortPlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CohortPlanAdjuster = (*TieredCohortPlanAdjuster)(nil)

func (tcpa *TieredCohortPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredCohortPlanAdjuster) Adjust(item *CohortPlan, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type RoundingCohortPlanAdjuster struct {
	Step float64
}

var _ CohortPlanAdjuster = (*RoundingCohortPlanAdjuster)(nil)

func (r *RoundingCohortPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCohortPlanAdjuster) Adjust(item *CohortPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CohortPlanEngine runs the cohort plan steps in order and keeps a trace of each.
type CohortPlanEngine struct {
	Steps   []CohortPlanAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortPlanEngine) Price(item *CohortPlan) float64 {
	current := item.AdjustedExposure()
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

func (c *CohortPlanEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortPlanEngine) EvaluateAll(items []*CohortPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCohortPlanEngine() *CohortPlanEngine {
	return &CohortPlanEngine{
		Steps: []CohortPlanAdjuster{
			&TitleCohortPlanAdjuster{Factors: map[string]float64{"retail": 1.03, "west": 0.85}},
			&CohortPlanPackSizeOffsetAdjuster{Weight: 1.4},
			&MinimumCohortPlanAdjuster{Minimum: 6.4},
			&PercentCohortPlanAdjuster{Percent: -9.5},
			&TieredCohortPlanAdjuster{
				Bounds: []float64{7785.0, 8243.0, 9655.0},
				Rates:  []float64{0.97, 0.94, 1.05},
			},
			&RoundingCohortPlanAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.1,
		Ceiling: 38299.1,
	}
}

// CohortPlanView how screens and exports show a cohort plan.
type CohortPlanView struct {
	Code        string
	Title       string
	Rate        string
	PackSize    string
	OwnerIDText string
	MarginText  string
	Attempts    string
	BasketSize  string
	StatusLabel string
}

func ToCohortPlanView(item *CohortPlan) *CohortPlanView {
	return &CohortPlanView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 40),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		PackSize:    strconv.Itoa(item.PackSize),
		OwnerIDText: text.Truncate(item.OwnerID, 40),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		BasketSize:  strconv.Itoa(item.BasketSize),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCohortPlanViews(items []*CohortPlan) []*CohortPlanView {
	views := []*CohortPlanView{}
	for _, item := range items {
		views = append(views, ToCohortPlanView(item))
	}
	return views
}

func SumCohortPlanView(view *CohortPlanView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedRate + float64(parsedPackSize) + parsedMargin, nil
}

// CohortPlanReport totals of cohort plans by title.
type CohortPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortPlanReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"title", "count", "total", "share"})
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

func BuildCohortPlanReport(title string, items []*CohortPlan, clockValue clock.Clock) *CohortPlanReport {
	groups := collections.GroupBy(items, func(entry *CohortPlan) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CohortPlan) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CohortPlanReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CohortPlanCoordinator moves cohort plans through their life cycle and keeps a journal of what it did.
type CohortPlanCoordinator struct {
	Store     CohortPlanStore
	Validator *CohortPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortPlanEngine
}

func (c *CohortPlanCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortPlanCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort plan %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortPlanStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (c *CohortPlanCoordinator) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort plan %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortPlanStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (c *CohortPlanCoordinator) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort plan %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortPlanCoordinator) ReviewStale(cutoff int) int {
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

func NewCohortPlanCoordinator(store CohortPlanStore, clockValue clock.Clock) *CohortPlanCoordinator {
	return &CohortPlanCoordinator{
		Store:     store,
		Validator: DefaultCohortPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortPlanEngine(),
	}
}

func CohortPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyCohortPlan names the band a cohort plan score falls in.
func ClassifyCohortPlan(score float64) string {
	if score < 12.6 {
		return "critical"
	}
	if score < 67.7 {
		return "low"
	}
	if score < 70.5 {
		return "watch"
	}
	if score < 71.9 {
		return "medium"
	}
	return "minimal"
}

func CohortPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
