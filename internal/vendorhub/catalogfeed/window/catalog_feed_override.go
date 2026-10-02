package window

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedOverrideStatus where a catalog feed override is in its life cycle.
type CatalogFeedOverrideStatus string

const (
	CatalogFeedOverrideStatusOpen     CatalogFeedOverrideStatus = "open"
	CatalogFeedOverrideStatusInReview CatalogFeedOverrideStatus = "in_review"
	CatalogFeedOverrideStatusResolved CatalogFeedOverrideStatus = "resolved"
	CatalogFeedOverrideStatusReopened CatalogFeedOverrideStatus = "reopened"
	CatalogFeedOverrideStatusArchived CatalogFeedOverrideStatus = "archived"
)

// CatalogFeedOverride is a catalog feed override. Its code is unique within a tenant.
type CatalogFeedOverride struct {
	Code         string
	Title        string
	LeadTimeDays int
	Margin       float64
	Active       bool
	UnitPrice    float64
	Quantity     int
	ContactEmail string
	DiscountRate float64
	Summary      string
	Score        float64
	Status       CatalogFeedOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedOverride) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedOverrideStatusArchived:
		return true
	}
	return false
}

func (c *CatalogFeedOverride) CanMoveTo(next CatalogFeedOverrideStatus) bool {
	switch c.Status {
	case CatalogFeedOverrideStatusOpen:
		return next == CatalogFeedOverrideStatusArchived
	case CatalogFeedOverrideStatusInReview:
		switch next {
		case CatalogFeedOverrideStatusReopened, CatalogFeedOverrideStatusArchived:
			return true
		}
		return false
	case CatalogFeedOverrideStatusResolved:
		switch next {
		case CatalogFeedOverrideStatusReopened, CatalogFeedOverrideStatusArchived:
			return true
		}
		return false
	case CatalogFeedOverrideStatusReopened:
		return next == CatalogFeedOverrideStatusArchived
	}
	return false
}

func (c *CatalogFeedOverride) MoveTo(next CatalogFeedOverrideStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed override %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedOverride) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CatalogFeedOverride) NetLoad() float64 {
	return math.Round(c.UnitPrice*c.DiscountRate*100) / 100
}

func (c *CatalogFeedOverride) Copy() *CatalogFeedOverride {
	return &CatalogFeedOverride{
		Code:         c.Code,
		Title:        c.Title,
		LeadTimeDays: c.LeadTimeDays,
		Margin:       c.Margin,
		Active:       c.Active,
		UnitPrice:    c.UnitPrice,
		Quantity:     c.Quantity,
		ContactEmail: c.ContactEmail,
		DiscountRate: c.DiscountRate,
		Summary:      c.Summary,
		Score:        c.Score,
		Status:       c.Status,
	}
}

func (c *CatalogFeedOverride) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCatalogFeedOverride starts a catalog feed override in status open.
func NewCatalogFeedOverride(code string, title string) *CatalogFeedOverride {
	return &CatalogFeedOverride{
		Code:         code,
		Title:        title,
		LeadTimeDays: 0,
		Margin:       0.0,
		Active:       false,
		UnitPrice:    0.0,
		Quantity:     0,
		ContactEmail: "",
		DiscountRate: 0.0,
		Summary:      "",
		Score:        0.0,
		Status:       CatalogFeedOverrideStatusOpen,
	}
}

// CatalogFeedOverrideRule is a rule a catalog feed override must pass. Check returns its problems, or none.
type CatalogFeedOverrideRule interface {
	Check(item *CatalogFeedOverride) []string
}

type CatalogFeedOverrideRequiredSummaryRule struct {
	Message string
}

var _ CatalogFeedOverrideRule = (*CatalogFeedOverrideRequiredSummaryRule)(nil)

func (c *CatalogFeedOverrideRequiredSummaryRule) Check(item *CatalogFeedOverride) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedOverrideActiveGuardRule struct {
	Limit int
}

var _ CatalogFeedOverrideRule = (*CatalogFeedOverrideActiveGuardRule)(nil)

func (c *CatalogFeedOverrideActiveGuardRule) Check(item *CatalogFeedOverride) []string {
	if item.Active && item.LeadTimeDays > c.Limit {
		return []string{fmt.Sprintf("lead time days %v exceeds %v while active", item.LeadTimeDays, c.Limit)}
	}
	return []string{}
}

type CatalogFeedOverrideCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedOverrideRule = (*CatalogFeedOverrideCodeLengthRule)(nil)

func (c *CatalogFeedOverrideCodeLengthRule) Check(item *CatalogFeedOverride) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedOverrideUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedOverrideRule = (*CatalogFeedOverrideUnitPriceRangeRule)(nil)

func (c *CatalogFeedOverrideUnitPriceRangeRule) Check(item *CatalogFeedOverride) []string {
	value := item.UnitPrice
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CatalogFeedOverrideSummaryLengthRule struct {
	MaxLength int
}

var _ CatalogFeedOverrideRule = (*CatalogFeedOverrideSummaryLengthRule)(nil)

func (c *CatalogFeedOverrideSummaryLengthRule) Check(item *CatalogFeedOverride) []string {
	size := len(item.Summary)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedOverrideRequiredContactEmailRule struct {
	Message string
}

var _ CatalogFeedOverrideRule = (*CatalogFeedOverrideRequiredContactEmailRule)(nil)

func (c *CatalogFeedOverrideRequiredContactEmailRule) Check(item *CatalogFeedOverride) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CatalogFeedOverrideValidator runs every rule of a catalog feed override.
type CatalogFeedOverrideValidator struct {
	Rules []CatalogFeedOverrideRule
}

func (c *CatalogFeedOverrideValidator) Validate(item *CatalogFeedOverride) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedOverrideValidator) RequireValid(item *CatalogFeedOverride) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedOverrideValidator) ValidateAll(items []*CatalogFeedOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedOverrideValidator() *CatalogFeedOverrideValidator {
	return &CatalogFeedOverrideValidator{
		Rules: []CatalogFeedOverrideRule{
			&CatalogFeedOverrideRequiredSummaryRule{Message: "catalog feed override needs an entry"},
			&CatalogFeedOverrideActiveGuardRule{Limit: 86400},
			&CatalogFeedOverrideCodeLengthRule{MaxLength: 120},
			&CatalogFeedOverrideUnitPriceRangeRule{Min: 8.8, Max: 1921.3},
			&CatalogFeedOverrideSummaryLengthRule{MaxLength: 86400},
			&CatalogFeedOverrideRequiredContactEmailRule{Message: "catalog feed override needs a value"},
		},
	}
}

// CatalogFeedOverrideStore keeps catalog feed overrides by code.
type CatalogFeedOverrideStore interface {
	Find(code string) (*CatalogFeedOverride, bool)
	Save(item *CatalogFeedOverride)
	Remove(code string) bool
	List() []*CatalogFeedOverride
}

// MemoryCatalogFeedOverrideStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedOverrideStore struct {
	Items map[string]*CatalogFeedOverride
	Order []string
}

var _ CatalogFeedOverrideStore = (*MemoryCatalogFeedOverrideStore)(nil)

func (m *MemoryCatalogFeedOverrideStore) Find(code string) (*CatalogFeedOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedOverrideStore) Save(item *CatalogFeedOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedOverrideStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedOverrideStore) List() []*CatalogFeedOverride {
	out := []*CatalogFeedOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedOverrideStore() CatalogFeedOverrideStore {
	return &MemoryCatalogFeedOverrideStore{Items: map[string]*CatalogFeedOverride{}, Order: []string{}}
}

// CachedCatalogFeedOverrideStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedOverrideStore struct {
	Inner  CatalogFeedOverrideStore
	Cache  *cache.TTLCache[*CatalogFeedOverride]
	Hits   int
	Misses int
}

var _ CatalogFeedOverrideStore = (*CachedCatalogFeedOverrideStore)(nil)

func (c *CachedCatalogFeedOverrideStore) Find(code string) (*CatalogFeedOverride, bool) {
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

func (c *CachedCatalogFeedOverrideStore) Save(item *CatalogFeedOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedOverrideStore) List() []*CatalogFeedOverride {
	return c.Inner.List()
}

func NewCachedCatalogFeedOverrideStore(inner CatalogFeedOverrideStore, ttl int, clockValue clock.Clock) CatalogFeedOverrideStore {
	return &CachedCatalogFeedOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedOverrideQuery selects catalog feed overrides. Empty fields match all.
type CatalogFeedOverrideQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (c *CatalogFeedOverrideQuery) Matches(item *CatalogFeedOverride) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.UnitPrice < c.MinUnitPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedOverrideQuery) Apply(items []*CatalogFeedOverride) []*CatalogFeedOverride {
	matched := collections.Filter(items, func(candidate *CatalogFeedOverride) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedOverrides(store CatalogFeedOverrideStore, query *CatalogFeedOverrideQuery) []*CatalogFeedOverride {
	return query.Apply(store.List())
}

// CatalogFeedOverrideFactor is one step of the catalog feed override calculation.
type CatalogFeedOverrideFactor interface {
	Describe() string
	Adjust(item *CatalogFeedOverride, value float64) float64
}

type CapCatalogFeedOverrideAdjuster struct {
	Cap float64
}

var _ CatalogFeedOverrideFactor = (*CapCatalogFeedOverrideAdjuster)(nil)

func (c *CapCatalogFeedOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedOverrideAdjuster) Adjust(item *CatalogFeedOverride, value float64) float64 {
	return min(value, c.Cap)
}

type CatalogFeedOverrideQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedOverrideFactor = (*CatalogFeedOverrideQuantityOffsetAdjuster)(nil)

func (c *CatalogFeedOverrideQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CatalogFeedOverrideQuantityOffsetAdjuster) Adjust(item *CatalogFeedOverride, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type RoundingCatalogFeedOverrideAdjuster struct {
	Step float64
}

var _ CatalogFeedOverrideFactor = (*RoundingCatalogFeedOverrideAdjuster)(nil)

func (r *RoundingCatalogFeedOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedOverrideAdjuster) Adjust(item *CatalogFeedOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredCatalogFeedOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedOverrideFactor = (*TieredCatalogFeedOverrideAdjuster)(nil)

func (tcfoa *TieredCatalogFeedOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfoa.Bounds))
}

func (tcfoa *TieredCatalogFeedOverrideAdjuster) Adjust(item *CatalogFeedOverride, value float64) float64 {
	for index := range len(tcfoa.Bounds) {
		if value <= tcfoa.Bounds[index] && index < len(tcfoa.Rates) {
			return value * tcfoa.Rates[index]
		}
	}
	return value
}

// CatalogFeedOverrideEngine runs the catalog feed override steps in order and keeps a trace of each.
type CatalogFeedOverrideEngine struct {
	Steps   []CatalogFeedOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedOverrideEngine) Evaluate(item *CatalogFeedOverride) float64 {
	current := item.NetLoad()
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

func (c *CatalogFeedOverrideEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedOverrideEngine) EvaluateAll(items []*CatalogFeedOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCatalogFeedOverrideEngine() *CatalogFeedOverrideEngine {
	return &CatalogFeedOverrideEngine{
		Steps: []CatalogFeedOverrideFactor{
			&CapCatalogFeedOverrideAdjuster{Cap: 23127.0},
			&CatalogFeedOverrideQuantityOffsetAdjuster{Weight: 1.67},
			&RoundingCatalogFeedOverrideAdjuster{Step: 0.5},
			&TieredCatalogFeedOverrideAdjuster{
				Bounds: []float64{1536.0, 2842.0, 6632.0, 6679.0},
				Rates:  []float64{0.82, 1.06, 1.06, 1.17},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 90365.1,
	}
}

// CatalogFeedOverrideView how screens and exports show a catalog feed override.
type CatalogFeedOverrideView struct {
	Code             string
	TitleText        string
	LeadTimeDaysText string
	MarginText       string
	Active           string
	UnitPrice        string
	Quantity         string
	ContactEmail     string
	DiscountRate     string
	SummaryText      string
	Score            string
	StatusLabel      string
}

func ToCatalogFeedOverrideView(item *CatalogFeedOverride) *CatalogFeedOverrideView {
	return &CatalogFeedOverrideView{
		Code:             item.Code,
		TitleText:        item.Title,
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		MarginText:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Active:           fmt.Sprintf("%v", item.Active),
		UnitPrice:        strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Quantity:         strconv.Itoa(item.Quantity),
		ContactEmail:     item.ContactEmail,
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		SummaryText:      text.Truncate(item.Summary, 80),
		Score:            strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedOverrideViews(items []*CatalogFeedOverride) []*CatalogFeedOverrideView {
	views := []*CatalogFeedOverrideView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedOverrideView(item))
	}
	return views
}

func SumCatalogFeedOverrideView(view *CatalogFeedOverrideView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedMargin + parsedUnitPrice, nil
}

// CatalogFeedOverrideReport totals of catalog feed overrides by title.
type CatalogFeedOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedOverrideReport) Render() string {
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

func BuildCatalogFeedOverrideReport(title string, items []*CatalogFeedOverride, clockValue clock.Clock) *CatalogFeedOverrideReport {
	groups := collections.GroupBy(items, func(entry *CatalogFeedOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CatalogFeedOverride) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &CatalogFeedOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedOverrideWorkflow moves catalog feed overrides through their life cycle and keeps a journal of
// what it did.
type CatalogFeedOverrideWorkflow struct {
	Store     CatalogFeedOverrideStore
	Validator *CatalogFeedOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedOverrideEngine
}

func (c *CatalogFeedOverrideWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedOverrideWorkflow) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed override %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedOverrideStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CatalogFeedOverrideWorkflow) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed override %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedOverrideStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CatalogFeedOverrideWorkflow) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed override %v not found", code)
	}
	result := c.Engine.Evaluate(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedOverrideWorkflow) Scan(cutoff int) int {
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

func NewCatalogFeedOverrideWorkflow(store CatalogFeedOverrideStore, clockValue clock.Clock) *CatalogFeedOverrideWorkflow {
	return &CatalogFeedOverrideWorkflow{
		Store:     store,
		Validator: DefaultCatalogFeedOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedOverrideEngine(),
	}
}

func CatalogFeedOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ProbeCatalogFeedOverride runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedOverride() int {
	policy := retry.DefaultPolicy("catalog-feed-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeCatalogFeedOverrideCode puts a catalog feed override code in its canonical CFO- form.
func NormalizeCatalogFeedOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CFO-") {
		return clean
	}
	return fmt.Sprintf("CFO-%v", strings.ReplaceAll(clean, " ", "-"))
}
