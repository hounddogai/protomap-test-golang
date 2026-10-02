package slot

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

// ManualReconciliationExceptionStatus where a manual reconciliation exception is in its life cycle.
type ManualReconciliationExceptionStatus string

const (
	ManualReconciliationExceptionStatusNew     ManualReconciliationExceptionStatus = "new"
	ManualReconciliationExceptionStatusQueued  ManualReconciliationExceptionStatus = "queued"
	ManualReconciliationExceptionStatusRunning ManualReconciliationExceptionStatus = "running"
	ManualReconciliationExceptionStatusDone    ManualReconciliationExceptionStatus = "done"
	ManualReconciliationExceptionStatusFailed  ManualReconciliationExceptionStatus = "failed"
)

// ManualReconciliationException is a manual reconciliation exception. Its code is unique within a tenant.
type ManualReconciliationException struct {
	Code         string
	Name         string
	Reviewer     string
	MarginRate   float64
	BasketSize   int
	Sequence     int
	Currency     string
	DiscountRate float64
	GraceDays    int
	Revision     int
	LeadTimeDays int
	Status       ManualReconciliationExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualReconciliationException) IsTerminal() bool {
	switch m.Status {
	case ManualReconciliationExceptionStatusFailed:
		return true
	}
	return false
}

func (m *ManualReconciliationException) CanMoveTo(next ManualReconciliationExceptionStatus) bool {
	switch m.Status {
	case ManualReconciliationExceptionStatusNew:
		switch next {
		case ManualReconciliationExceptionStatusFailed:
			return true
		}
		return false
	case ManualReconciliationExceptionStatusQueued:
		switch next {
		case ManualReconciliationExceptionStatusRunning, ManualReconciliationExceptionStatusFailed:
			return true
		}
		return false
	case ManualReconciliationExceptionStatusRunning:
		switch next {
		case ManualReconciliationExceptionStatusFailed:
			return true
		}
		return false
	case ManualReconciliationExceptionStatusDone:
		return next == ManualReconciliationExceptionStatusFailed
	}
	return false
}

func (m *ManualReconciliationException) MoveTo(next ManualReconciliationExceptionStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual reconciliation exception %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Revision += 1
	return nil
}

func (m *ManualReconciliationException) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Name)
}

func (m *ManualReconciliationException) ProjectedValue() float64 {
	return math.Round(float64(m.GraceDays)*float64(m.Revision)*100) / 100
}

func (m *ManualReconciliationException) Copy() *ManualReconciliationException {
	return &ManualReconciliationException{
		Code:         m.Code,
		Name:         m.Name,
		Reviewer:     m.Reviewer,
		MarginRate:   m.MarginRate,
		BasketSize:   m.BasketSize,
		Sequence:     m.Sequence,
		Currency:     m.Currency,
		DiscountRate: m.DiscountRate,
		GraceDays:    m.GraceDays,
		Revision:     m.Revision,
		LeadTimeDays: m.LeadTimeDays,
		Status:       m.Status,
	}
}

func (m *ManualReconciliationException) GroupKey() string {
	return text.Normalize(m.Name)
}

// NewManualReconciliationException starts a manual reconciliation exception in status new.
func NewManualReconciliationException(code string, name string) *ManualReconciliationException {
	return &ManualReconciliationException{
		Code:         code,
		Name:         name,
		Reviewer:     "",
		MarginRate:   0.0,
		BasketSize:   0,
		Sequence:     0,
		Currency:     "",
		DiscountRate: 0.0,
		GraceDays:    0,
		Revision:     0,
		LeadTimeDays: 0,
		Status:       ManualReconciliationExceptionStatusNew,
	}
}

// ManualReconciliationExceptionRule is a rule a manual reconciliation exception must pass. Check returns its
// problems, or none.
type ManualReconciliationExceptionRule interface {
	Check(item *ManualReconciliationException) []string
}

type ManualReconciliationExceptionMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ ManualReconciliationExceptionRule = (*ManualReconciliationExceptionMarginRateRangeRule)(nil)

func (m *ManualReconciliationExceptionMarginRateRangeRule) Check(item *ManualReconciliationException) []string {
	value := item.MarginRate
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("margin rate %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualReconciliationExceptionAllowedReviewerRule struct {
	Allowed []string
}

var _ ManualReconciliationExceptionRule = (*ManualReconciliationExceptionAllowedReviewerRule)(nil)

func (m *ManualReconciliationExceptionAllowedReviewerRule) Check(item *ManualReconciliationException) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is unknown", item.Reviewer)}
	}
	return []string{}
}

type ManualReconciliationExceptionSequenceRangeRule struct {
	Min int
	Max int
}

var _ ManualReconciliationExceptionRule = (*ManualReconciliationExceptionSequenceRangeRule)(nil)

func (m *ManualReconciliationExceptionSequenceRangeRule) Check(item *ManualReconciliationException) []string {
	value := item.Sequence
	if value < m.Min || value > m.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, m.Min, m.Max)}
	}
	return []string{}
}

type ManualReconciliationExceptionRequiredCurrencyRule struct {
	Message string
}

var _ ManualReconciliationExceptionRule = (*ManualReconciliationExceptionRequiredCurrencyRule)(nil)

func (m *ManualReconciliationExceptionRequiredCurrencyRule) Check(item *ManualReconciliationException) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// ManualReconciliationExceptionValidator runs every rule of a manual reconciliation exception.
type ManualReconciliationExceptionValidator struct {
	Rules []ManualReconciliationExceptionRule
}

func (m *ManualReconciliationExceptionValidator) Validate(item *ManualReconciliationException) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualReconciliationExceptionValidator) RequireValid(item *ManualReconciliationException) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualReconciliationExceptionValidator) ValidateAll(items []*ManualReconciliationException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualReconciliationExceptionValidator() *ManualReconciliationExceptionValidator {
	return &ManualReconciliationExceptionValidator{
		Rules: []ManualReconciliationExceptionRule{
			&ManualReconciliationExceptionMarginRateRangeRule{Min: 9.5, Max: 1157.1},
			&ManualReconciliationExceptionAllowedReviewerRule{Allowed: []string{"manual", "legacy", "adaptive"}},
			&ManualReconciliationExceptionSequenceRangeRule{Min: 32, Max: 80},
			&ManualReconciliationExceptionRequiredCurrencyRule{
				Message: "manual reconciliation exception needs this field",
			},
		},
	}
}

// ManualReconciliationExceptionStore keeps manual reconciliation exceptions by code.
type ManualReconciliationExceptionStore interface {
	Find(code string) (*ManualReconciliationException, bool)
	Save(item *ManualReconciliationException)
	Remove(code string) bool
	List() []*ManualReconciliationException
}

// MemoryManualReconciliationExceptionStore keeps records in memory, in the order they were first saved.
type MemoryManualReconciliationExceptionStore struct {
	Items map[string]*ManualReconciliationException
	Order []string
}

var _ ManualReconciliationExceptionStore = (*MemoryManualReconciliationExceptionStore)(nil)

func (m *MemoryManualReconciliationExceptionStore) Find(code string) (*ManualReconciliationException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualReconciliationExceptionStore) Save(item *ManualReconciliationException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualReconciliationExceptionStore) Remove(code string) bool {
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

func (m *MemoryManualReconciliationExceptionStore) List() []*ManualReconciliationException {
	out := []*ManualReconciliationException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualReconciliationExceptionStore() ManualReconciliationExceptionStore {
	return &MemoryManualReconciliationExceptionStore{
		Items: map[string]*ManualReconciliationException{},
		Order: []string{},
	}
}

// CachedManualReconciliationExceptionStore serves reads from a short-lived cache in front of another store.
type CachedManualReconciliationExceptionStore struct {
	Inner  ManualReconciliationExceptionStore
	Cache  *cache.TTLCache[*ManualReconciliationException]
	Hits   int
	Misses int
}

var _ ManualReconciliationExceptionStore = (*CachedManualReconciliationExceptionStore)(nil)

func (c *CachedManualReconciliationExceptionStore) Find(code string) (*ManualReconciliationException, bool) {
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

func (c *CachedManualReconciliationExceptionStore) Save(item *ManualReconciliationException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualReconciliationExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualReconciliationExceptionStore) List() []*ManualReconciliationException {
	return c.Inner.List()
}

func NewCachedManualReconciliationExceptionStore(inner ManualReconciliationExceptionStore, ttl int, clockValue clock.Clock) ManualReconciliationExceptionStore {
	return &CachedManualReconciliationExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualReconciliationException](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualReconciliationExceptionQuery selects manual reconciliation exceptions. Empty fields match all.
type ManualReconciliationExceptionQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (m *ManualReconciliationExceptionQuery) Matches(item *ManualReconciliationException) bool {
	if m.Name != "" && text.Normalize(item.Name) != text.Normalize(m.Name) {
		return false
	}
	if item.DiscountRate < m.MinDiscountRate {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualReconciliationExceptionQuery) Apply(items []*ManualReconciliationException) []*ManualReconciliationException {
	matched := collections.Filter(items, func(candidate *ManualReconciliationException) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualReconciliationExceptions(store ManualReconciliationExceptionStore, query *ManualReconciliationExceptionQuery) []*ManualReconciliationException {
	return query.Apply(store.List())
}

// ManualReconciliationExceptionAdjuster is one step of the manual reconciliation exception calculation.
type ManualReconciliationExceptionAdjuster interface {
	Describe() string
	Adjust(item *ManualReconciliationException, value float64) float64
}

type CapManualReconciliationExceptionAdjuster struct {
	Cap float64
}

var _ ManualReconciliationExceptionAdjuster = (*CapManualReconciliationExceptionAdjuster)(nil)

func (c *CapManualReconciliationExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualReconciliationExceptionAdjuster) Adjust(item *ManualReconciliationException, value float64) float64 {
	return min(value, c.Cap)
}

type ManualReconciliationExceptionMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ ManualReconciliationExceptionAdjuster = (*ManualReconciliationExceptionMarginRateOffsetAdjuster)(nil)

func (m *ManualReconciliationExceptionMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", m.Weight)
}

func (m *ManualReconciliationExceptionMarginRateOffsetAdjuster) Adjust(item *ManualReconciliationException, value float64) float64 {
	return value + item.MarginRate*m.Weight
}

type NameManualReconciliationExceptionAdjuster struct {
	Factors map[string]float64
}

var _ ManualReconciliationExceptionAdjuster = (*NameManualReconciliationExceptionAdjuster)(nil)

func (n *NameManualReconciliationExceptionAdjuster) Describe() string {
	return "by name"
}

func (n *NameManualReconciliationExceptionAdjuster) Adjust(item *ManualReconciliationException, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// ManualReconciliationExceptionEngine runs the manual reconciliation exception steps in order and keeps a
// trace of each.
type ManualReconciliationExceptionEngine struct {
	Steps   []ManualReconciliationExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualReconciliationExceptionEngine) Run(item *ManualReconciliationException) float64 {
	current := item.ProjectedValue()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualReconciliationExceptionEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualReconciliationExceptionEngine) EvaluateAll(items []*ManualReconciliationException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualReconciliationExceptionEngine() *ManualReconciliationExceptionEngine {
	return &ManualReconciliationExceptionEngine{
		Steps: []ManualReconciliationExceptionAdjuster{
			&CapManualReconciliationExceptionAdjuster{Cap: 28346.0},
			&ManualReconciliationExceptionMarginRateOffsetAdjuster{Weight: 1.07},
			&NameManualReconciliationExceptionAdjuster{
				Factors: map[string]float64{"north": 1.05, "east": 0.78, "central": 0.72},
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 75497.9,
	}
}

// ManualReconciliationExceptionView how screens and exports show a manual reconciliation exception.
type ManualReconciliationExceptionView struct {
	CodeText         string
	Name             string
	Reviewer         string
	MarginRate       string
	BasketSize       string
	Sequence         string
	CurrencyText     string
	DiscountRateText string
	GraceDaysText    string
	Revision         string
	LeadTimeDaysText string
	StatusLabel      string
}

func ToManualReconciliationExceptionView(item *ManualReconciliationException) *ManualReconciliationExceptionView {
	return &ManualReconciliationExceptionView{
		CodeText:         text.Truncate(item.Code, 120),
		Name:             text.Truncate(item.Name, 40),
		Reviewer:         item.Reviewer,
		MarginRate:       strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		BasketSize:       strconv.Itoa(item.BasketSize),
		Sequence:         strconv.Itoa(item.Sequence),
		CurrencyText:     text.Truncate(item.Currency, 120),
		DiscountRateText: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		GraceDaysText:    strconv.Itoa(item.GraceDays),
		Revision:         strconv.Itoa(item.Revision),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToManualReconciliationExceptionViews(items []*ManualReconciliationException) []*ManualReconciliationExceptionView {
	views := []*ManualReconciliationExceptionView{}
	for _, item := range items {
		views = append(views, ToManualReconciliationExceptionView(item))
	}
	return views
}

func SumManualReconciliationExceptionView(view *ManualReconciliationExceptionView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return parsedMarginRate + float64(parsedBasketSize) + float64(parsedSequence), nil
}

// ManualReconciliationExceptionReport totals of manual reconciliation exceptions by name.
type ManualReconciliationExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualReconciliationExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualReconciliationExceptionReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualReconciliationExceptionReport(title string, items []*ManualReconciliationException, clockValue clock.Clock) *ManualReconciliationExceptionReport {
	groups := collections.GroupBy(items, func(entry *ManualReconciliationException) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ManualReconciliationException) float64 { return entry.ProjectedValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ManualReconciliationExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualReconciliationExceptionCoordinator moves manual reconciliation exceptions through their life cycle
// and keeps a journal of what it did.
type ManualReconciliationExceptionCoordinator struct {
	Store     ManualReconciliationExceptionStore
	Validator *ManualReconciliationExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualReconciliationExceptionEngine
}

func (m *ManualReconciliationExceptionCoordinator) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualReconciliationExceptionCoordinator) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual reconciliation exception %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualReconciliationExceptionStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (m *ManualReconciliationExceptionCoordinator) Close(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual reconciliation exception %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualReconciliationExceptionStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (m *ManualReconciliationExceptionCoordinator) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual reconciliation exception %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualReconciliationExceptionCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualReconciliationExceptionCoordinator(store ManualReconciliationExceptionStore, clockValue clock.Clock) *ManualReconciliationExceptionCoordinator {
	return &ManualReconciliationExceptionCoordinator{
		Store:     store,
		Validator: DefaultManualReconciliationExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualReconciliationExceptionEngine(),
	}
}

func MergeManualReconciliationExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ManualReconciliationExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// ManualReconciliationExceptionBudgetFit counts how many amounts fit in a budget of 48144.0, in order.
func ManualReconciliationExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 48144.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
