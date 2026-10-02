package request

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

// WeightedCompetitorQuoteAuditStatus where a weighted competitor quote audit is in its life cycle.
type WeightedCompetitorQuoteAuditStatus string

const (
	WeightedCompetitorQuoteAuditStatusOpen     WeightedCompetitorQuoteAuditStatus = "open"
	WeightedCompetitorQuoteAuditStatusInReview WeightedCompetitorQuoteAuditStatus = "in_review"
	WeightedCompetitorQuoteAuditStatusResolved WeightedCompetitorQuoteAuditStatus = "resolved"
	WeightedCompetitorQuoteAuditStatusReopened WeightedCompetitorQuoteAuditStatus = "reopened"
	WeightedCompetitorQuoteAuditStatusArchived WeightedCompetitorQuoteAuditStatus = "archived"
)

// WeightedCompetitorQuoteAudit is the record of a weighted competitor quote audit and its current status.
type WeightedCompetitorQuoteAudit struct {
	Code         string
	Name         string
	VendorID     string
	UnitPrice    float64
	DiscountRate float64
	Status       WeightedCompetitorQuoteAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedCompetitorQuoteAudit) IsTerminal() bool {
	switch w.Status {
	case WeightedCompetitorQuoteAuditStatusArchived:
		return true
	}
	return false
}

func (w *WeightedCompetitorQuoteAudit) CanMoveTo(next WeightedCompetitorQuoteAuditStatus) bool {
	switch w.Status {
	case WeightedCompetitorQuoteAuditStatusOpen:
		return next == WeightedCompetitorQuoteAuditStatusReopened || next == WeightedCompetitorQuoteAuditStatusArchived
	case WeightedCompetitorQuoteAuditStatusInReview:
		switch next {
		case WeightedCompetitorQuoteAuditStatusResolved:
			return true
		}
		return false
	case WeightedCompetitorQuoteAuditStatusResolved:
		return next == WeightedCompetitorQuoteAuditStatusReopened || next == WeightedCompetitorQuoteAuditStatusArchived
	case WeightedCompetitorQuoteAuditStatusReopened:
		switch next {
		case WeightedCompetitorQuoteAuditStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedCompetitorQuoteAudit) MoveTo(next WeightedCompetitorQuoteAuditStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted competitor quote audit %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedCompetitorQuoteAudit) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Name)
}

func (w *WeightedCompetitorQuoteAudit) AdjustedValue() float64 {
	return math.Round((w.DiscountRate-w.UnitPrice)*100) / 100
}

func (w *WeightedCompetitorQuoteAudit) Copy() *WeightedCompetitorQuoteAudit {
	return &WeightedCompetitorQuoteAudit{
		Code:         w.Code,
		Name:         w.Name,
		VendorID:     w.VendorID,
		UnitPrice:    w.UnitPrice,
		DiscountRate: w.DiscountRate,
		Status:       w.Status,
	}
}

func (w *WeightedCompetitorQuoteAudit) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWeightedCompetitorQuoteAudit starts a weighted competitor quote audit in status open.
func NewWeightedCompetitorQuoteAudit(code string, name string) *WeightedCompetitorQuoteAudit {
	return &WeightedCompetitorQuoteAudit{
		Code:         code,
		Name:         name,
		VendorID:     "",
		UnitPrice:    0.0,
		DiscountRate: 0.0,
		Status:       WeightedCompetitorQuoteAuditStatusOpen,
	}
}

// WeightedCompetitorQuoteAuditRule is a rule a weighted competitor quote audit must pass. Check returns its
// problems, or none.
type WeightedCompetitorQuoteAuditRule interface {
	Check(item *WeightedCompetitorQuoteAudit) []string
}

type WeightedCompetitorQuoteAuditRequiredCodeRule struct {
	Message string
}

var _ WeightedCompetitorQuoteAuditRule = (*WeightedCompetitorQuoteAuditRequiredCodeRule)(nil)

func (w *WeightedCompetitorQuoteAuditRequiredCodeRule) Check(item *WeightedCompetitorQuoteAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedCompetitorQuoteAuditAllowedCodeRule struct {
	Allowed []string
}

var _ WeightedCompetitorQuoteAuditRule = (*WeightedCompetitorQuoteAuditAllowedCodeRule)(nil)

func (w *WeightedCompetitorQuoteAuditAllowedCodeRule) Check(item *WeightedCompetitorQuoteAudit) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type WeightedCompetitorQuoteAuditRequiredNameRule struct {
	Message string
}

var _ WeightedCompetitorQuoteAuditRule = (*WeightedCompetitorQuoteAuditRequiredNameRule)(nil)

func (w *WeightedCompetitorQuoteAuditRequiredNameRule) Check(item *WeightedCompetitorQuoteAudit) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedCompetitorQuoteAuditUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ WeightedCompetitorQuoteAuditRule = (*WeightedCompetitorQuoteAuditUnitPriceRangeRule)(nil)

func (w *WeightedCompetitorQuoteAuditUnitPriceRangeRule) Check(item *WeightedCompetitorQuoteAudit) []string {
	value := item.UnitPrice
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

// WeightedCompetitorQuoteAuditValidator runs every rule of a weighted competitor quote audit.
type WeightedCompetitorQuoteAuditValidator struct {
	Rules []WeightedCompetitorQuoteAuditRule
}

func (w *WeightedCompetitorQuoteAuditValidator) Validate(item *WeightedCompetitorQuoteAudit) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WeightedCompetitorQuoteAuditValidator) RequireValid(item *WeightedCompetitorQuoteAudit) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedCompetitorQuoteAuditValidator) ValidateAll(items []*WeightedCompetitorQuoteAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedCompetitorQuoteAuditValidator() *WeightedCompetitorQuoteAuditValidator {
	return &WeightedCompetitorQuoteAuditValidator{
		Rules: []WeightedCompetitorQuoteAuditRule{
			&WeightedCompetitorQuoteAuditRequiredCodeRule{
				Message: "weighted competitor quote audit needs a value",
			},
			&WeightedCompetitorQuoteAuditAllowedCodeRule{Allowed: []string{"scheduled", "manual"}},
			&WeightedCompetitorQuoteAuditRequiredNameRule{
				Message: "weighted competitor quote audit needs a value",
			},
			&WeightedCompetitorQuoteAuditUnitPriceRangeRule{Min: 1.7, Max: 3064.7},
		},
	}
}

// WeightedCompetitorQuoteAuditStore keeps weighted competitor quote audits by code.
type WeightedCompetitorQuoteAuditStore interface {
	Find(code string) (*WeightedCompetitorQuoteAudit, bool)
	Save(item *WeightedCompetitorQuoteAudit)
	Remove(code string) bool
	List() []*WeightedCompetitorQuoteAudit
}

// MemoryWeightedCompetitorQuoteAuditStore keeps records in memory, in the order they were first saved.
type MemoryWeightedCompetitorQuoteAuditStore struct {
	Items map[string]*WeightedCompetitorQuoteAudit
	Order []string
}

var _ WeightedCompetitorQuoteAuditStore = (*MemoryWeightedCompetitorQuoteAuditStore)(nil)

func (m *MemoryWeightedCompetitorQuoteAuditStore) Find(code string) (*WeightedCompetitorQuoteAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedCompetitorQuoteAuditStore) Save(item *WeightedCompetitorQuoteAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedCompetitorQuoteAuditStore) Remove(code string) bool {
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

func (m *MemoryWeightedCompetitorQuoteAuditStore) List() []*WeightedCompetitorQuoteAudit {
	out := []*WeightedCompetitorQuoteAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedCompetitorQuoteAuditStore() WeightedCompetitorQuoteAuditStore {
	return &MemoryWeightedCompetitorQuoteAuditStore{
		Items: map[string]*WeightedCompetitorQuoteAudit{},
		Order: []string{},
	}
}

// CachedWeightedCompetitorQuoteAuditStore serves reads from a short-lived cache in front of another store.
type CachedWeightedCompetitorQuoteAuditStore struct {
	Inner  WeightedCompetitorQuoteAuditStore
	Cache  *cache.TTLCache[*WeightedCompetitorQuoteAudit]
	Hits   int
	Misses int
}

var _ WeightedCompetitorQuoteAuditStore = (*CachedWeightedCompetitorQuoteAuditStore)(nil)

func (c *CachedWeightedCompetitorQuoteAuditStore) Find(code string) (*WeightedCompetitorQuoteAudit, bool) {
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

func (c *CachedWeightedCompetitorQuoteAuditStore) Save(item *WeightedCompetitorQuoteAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedCompetitorQuoteAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedCompetitorQuoteAuditStore) List() []*WeightedCompetitorQuoteAudit {
	return c.Inner.List()
}

func NewCachedWeightedCompetitorQuoteAuditStore(inner WeightedCompetitorQuoteAuditStore, ttl int, clockValue clock.Clock) WeightedCompetitorQuoteAuditStore {
	return &CachedWeightedCompetitorQuoteAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedCompetitorQuoteAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedCompetitorQuoteAuditQuery selects weighted competitor quote audits. Empty fields match all.
type WeightedCompetitorQuoteAuditQuery struct {
	Name         string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (w *WeightedCompetitorQuoteAuditQuery) Matches(item *WeightedCompetitorQuoteAudit) bool {
	if w.Name != "" && text.Normalize(item.Name) != text.Normalize(w.Name) {
		return false
	}
	if item.UnitPrice < w.MinUnitPrice {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedCompetitorQuoteAuditQuery) Apply(items []*WeightedCompetitorQuoteAudit) []*WeightedCompetitorQuoteAudit {
	matched := collections.Filter(items, func(candidate *WeightedCompetitorQuoteAudit) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedCompetitorQuoteAudits(store WeightedCompetitorQuoteAuditStore, query *WeightedCompetitorQuoteAuditQuery) []*WeightedCompetitorQuoteAudit {
	return query.Apply(store.List())
}

// WeightedCompetitorQuoteAuditFactor is one step of the weighted competitor quote audit calculation.
type WeightedCompetitorQuoteAuditFactor interface {
	Describe() string
	Adjust(item *WeightedCompetitorQuoteAudit, value float64) float64
}

type PercentWeightedCompetitorQuoteAuditAdjuster struct {
	Percent float64
}

var _ WeightedCompetitorQuoteAuditFactor = (*PercentWeightedCompetitorQuoteAuditAdjuster)(nil)

func (p *PercentWeightedCompetitorQuoteAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedCompetitorQuoteAuditAdjuster) Adjust(item *WeightedCompetitorQuoteAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumWeightedCompetitorQuoteAuditAdjuster struct {
	Minimum float64
}

var _ WeightedCompetitorQuoteAuditFactor = (*MinimumWeightedCompetitorQuoteAuditAdjuster)(nil)

func (m *MinimumWeightedCompetitorQuoteAuditAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedCompetitorQuoteAuditAdjuster) Adjust(item *WeightedCompetitorQuoteAudit, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingWeightedCompetitorQuoteAuditAdjuster struct {
	Step float64
}

var _ WeightedCompetitorQuoteAuditFactor = (*RoundingWeightedCompetitorQuoteAuditAdjuster)(nil)

func (r *RoundingWeightedCompetitorQuoteAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWeightedCompetitorQuoteAuditAdjuster) Adjust(item *WeightedCompetitorQuoteAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type WeightedCompetitorQuoteAuditUnitPriceOffsetAdjuster struct {
	Weight float64
}

var _ WeightedCompetitorQuoteAuditFactor = (*WeightedCompetitorQuoteAuditUnitPriceOffsetAdjuster)(nil)

func (w *WeightedCompetitorQuoteAuditUnitPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus unit price times %v", w.Weight)
}

func (w *WeightedCompetitorQuoteAuditUnitPriceOffsetAdjuster) Adjust(item *WeightedCompetitorQuoteAudit, value float64) float64 {
	return value + item.UnitPrice*w.Weight
}

type TieredWeightedCompetitorQuoteAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedCompetitorQuoteAuditFactor = (*TieredWeightedCompetitorQuoteAuditAdjuster)(nil)

func (twcqaa *TieredWeightedCompetitorQuoteAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twcqaa.Bounds))
}

func (twcqaa *TieredWeightedCompetitorQuoteAuditAdjuster) Adjust(item *WeightedCompetitorQuoteAudit, value float64) float64 {
	for index := range len(twcqaa.Bounds) {
		if value <= twcqaa.Bounds[index] && index < len(twcqaa.Rates) {
			return value * twcqaa.Rates[index]
		}
	}
	return value
}

type NameWeightedCompetitorQuoteAuditAdjuster struct {
	Factors map[string]float64
}

var _ WeightedCompetitorQuoteAuditFactor = (*NameWeightedCompetitorQuoteAuditAdjuster)(nil)

func (n *NameWeightedCompetitorQuoteAuditAdjuster) Describe() string {
	return "by name"
}

func (n *NameWeightedCompetitorQuoteAuditAdjuster) Adjust(item *WeightedCompetitorQuoteAudit, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedCompetitorQuoteAuditEngine runs the weighted competitor quote audit steps in order and keeps a
// trace of each.
type WeightedCompetitorQuoteAuditEngine struct {
	Steps   []WeightedCompetitorQuoteAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedCompetitorQuoteAuditEngine) Price(item *WeightedCompetitorQuoteAudit) float64 {
	current := item.AdjustedValue()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedCompetitorQuoteAuditEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedCompetitorQuoteAuditEngine) EvaluateAll(items []*WeightedCompetitorQuoteAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Price(item)
	}
	return results
}

func DefaultWeightedCompetitorQuoteAuditEngine() *WeightedCompetitorQuoteAuditEngine {
	return &WeightedCompetitorQuoteAuditEngine{
		Steps: []WeightedCompetitorQuoteAuditFactor{
			&PercentWeightedCompetitorQuoteAuditAdjuster{Percent: -9.2},
			&MinimumWeightedCompetitorQuoteAuditAdjuster{Minimum: 2.8},
			&RoundingWeightedCompetitorQuoteAuditAdjuster{Step: 0.1},
			&WeightedCompetitorQuoteAuditUnitPriceOffsetAdjuster{Weight: 1.83},
			&TieredWeightedCompetitorQuoteAuditAdjuster{
				Bounds: []float64{22.0, 649.0, 3252.0},
				Rates:  []float64{0.96, 0.84, 1.15},
			},
			&NameWeightedCompetitorQuoteAuditAdjuster{Factors: map[string]float64{"east": 1.08}},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 9261.4,
	}
}

// WeightedCompetitorQuoteAuditView how screens and exports show a weighted competitor quote audit.
type WeightedCompetitorQuoteAuditView struct {
	CodeText      string
	Name          string
	VendorID      string
	UnitPriceText string
	DiscountRate  string
	StatusLabel   string
}

func ToWeightedCompetitorQuoteAuditView(item *WeightedCompetitorQuoteAudit) *WeightedCompetitorQuoteAuditView {
	return &WeightedCompetitorQuoteAuditView{
		CodeText:      item.Code,
		Name:          text.Truncate(item.Name, 64),
		VendorID:      text.Truncate(item.VendorID, 80),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWeightedCompetitorQuoteAuditViews(items []*WeightedCompetitorQuoteAudit) []*WeightedCompetitorQuoteAuditView {
	views := []*WeightedCompetitorQuoteAuditView{}
	for _, item := range items {
		views = append(views, ToWeightedCompetitorQuoteAuditView(item))
	}
	return views
}

func SumWeightedCompetitorQuoteAuditView(view *WeightedCompetitorQuoteAuditView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedUnitPrice + parsedDiscountRate, nil
}

// WeightedCompetitorQuoteAuditReport totals of weighted competitor quote audits by name.
type WeightedCompetitorQuoteAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedCompetitorQuoteAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedCompetitorQuoteAuditReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedCompetitorQuoteAuditReport(title string, items []*WeightedCompetitorQuoteAudit, clockValue clock.Clock) *WeightedCompetitorQuoteAuditReport {
	groups := collections.GroupBy(items, func(entry *WeightedCompetitorQuoteAudit) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedCompetitorQuoteAudit) float64 { return entry.AdjustedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedCompetitorQuoteAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedCompetitorQuoteAuditCoordinator moves weighted competitor quote audits through their life cycle and
// keeps a journal of what it did.
type WeightedCompetitorQuoteAuditCoordinator struct {
	Store     WeightedCompetitorQuoteAuditStore
	Validator *WeightedCompetitorQuoteAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedCompetitorQuoteAuditEngine
}

func (w *WeightedCompetitorQuoteAuditCoordinator) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedCompetitorQuoteAuditCoordinator) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted competitor quote audit %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedCompetitorQuoteAuditStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (w *WeightedCompetitorQuoteAuditCoordinator) Retire(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted competitor quote audit %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedCompetitorQuoteAuditStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (w *WeightedCompetitorQuoteAuditCoordinator) Estimate(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted competitor quote audit %v not found", code)
	}
	result := w.Engine.Price(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedCompetitorQuoteAuditCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedCompetitorQuoteAuditCoordinator(store WeightedCompetitorQuoteAuditStore, clockValue clock.Clock) *WeightedCompetitorQuoteAuditCoordinator {
	return &WeightedCompetitorQuoteAuditCoordinator{
		Store:     store,
		Validator: DefaultWeightedCompetitorQuoteAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedCompetitorQuoteAuditEngine(),
	}
}

func WeightedCompetitorQuoteAuditSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func MergeWeightedCompetitorQuoteAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// WeightedCompetitorQuoteAuditBudgetFit counts how many amounts fit in a budget of 20921.0, in order.
func WeightedCompetitorQuoteAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 20921.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
