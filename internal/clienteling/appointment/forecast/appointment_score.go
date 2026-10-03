package forecast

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

// AppointmentScoreStatus where a appointment score is in its life cycle.
type AppointmentScoreStatus string

const (
	AppointmentScoreStatusOpen     AppointmentScoreStatus = "open"
	AppointmentScoreStatusInReview AppointmentScoreStatus = "in_review"
	AppointmentScoreStatusResolved AppointmentScoreStatus = "resolved"
	AppointmentScoreStatusReopened AppointmentScoreStatus = "reopened"
	AppointmentScoreStatusArchived AppointmentScoreStatus = "archived"
)

// AppointmentScore is a appointment score as the appointment team keeps it.
type AppointmentScore struct {
	Code         string
	Name         string
	Approved     bool
	ReorderPoint int
	FloorValue   float64
	Checksum     string
	Brand        string
	VendorID     string
	Active       bool
	Reviewer     string
	StoreID      string
	Status       AppointmentScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentScore) IsTerminal() bool {
	switch a.Status {
	case AppointmentScoreStatusArchived:
		return true
	}
	return false
}

func (a *AppointmentScore) CanMoveTo(next AppointmentScoreStatus) bool {
	switch a.Status {
	case AppointmentScoreStatusOpen:
		return next == AppointmentScoreStatusInReview
	case AppointmentScoreStatusInReview:
		switch next {
		case AppointmentScoreStatusResolved, AppointmentScoreStatusReopened:
			return true
		}
		return false
	case AppointmentScoreStatusResolved:
		switch next {
		case AppointmentScoreStatusReopened:
			return true
		}
		return false
	case AppointmentScoreStatusReopened:
		return next == AppointmentScoreStatusArchived
	}
	return false
}

func (a *AppointmentScore) MoveTo(next AppointmentScoreStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment score %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AppointmentScore) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AppointmentScore) ProjectedTotal() float64 {
	return math.Round((a.FloorValue+float64(a.ReorderPoint))*100) / 100
}

func (a *AppointmentScore) Copy() *AppointmentScore {
	return &AppointmentScore{
		Code:         a.Code,
		Name:         a.Name,
		Approved:     a.Approved,
		ReorderPoint: a.ReorderPoint,
		FloorValue:   a.FloorValue,
		Checksum:     a.Checksum,
		Brand:        a.Brand,
		VendorID:     a.VendorID,
		Active:       a.Active,
		Reviewer:     a.Reviewer,
		StoreID:      a.StoreID,
		Status:       a.Status,
	}
}

func (a *AppointmentScore) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAppointmentScore starts a appointment score in status open.
func NewAppointmentScore(code string, name string) *AppointmentScore {
	return &AppointmentScore{
		Code:         code,
		Name:         name,
		Approved:     false,
		ReorderPoint: 0,
		FloorValue:   0.0,
		Checksum:     "",
		Brand:        "",
		VendorID:     "",
		Active:       false,
		Reviewer:     "",
		StoreID:      "",
		Status:       AppointmentScoreStatusOpen,
	}
}

// AppointmentScoreRule is a rule a appointment score must pass. Check returns its problems, or none.
type AppointmentScoreRule interface {
	Check(item *AppointmentScore) []string
}

type AppointmentScoreRequiredBrandRule struct {
	Message string
}

var _ AppointmentScoreRule = (*AppointmentScoreRequiredBrandRule)(nil)

func (a *AppointmentScoreRequiredBrandRule) Check(item *AppointmentScore) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentScoreBrandLengthRule struct {
	MaxLength int
}

var _ AppointmentScoreRule = (*AppointmentScoreBrandLengthRule)(nil)

func (a *AppointmentScoreBrandLengthRule) Check(item *AppointmentScore) []string {
	size := len(item.Brand)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentScoreRequiredChecksumRule struct {
	Message string
}

var _ AppointmentScoreRule = (*AppointmentScoreRequiredChecksumRule)(nil)

func (a *AppointmentScoreRequiredChecksumRule) Check(item *AppointmentScore) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentScoreCodePrefixRule struct {
	Prefix string
}

var _ AppointmentScoreRule = (*AppointmentScoreCodePrefixRule)(nil)

func (a *AppointmentScoreCodePrefixRule) Check(item *AppointmentScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AppointmentScoreValidator runs every rule of a appointment score.
type AppointmentScoreValidator struct {
	Rules []AppointmentScoreRule
}

func (a *AppointmentScoreValidator) Validate(item *AppointmentScore) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentScoreValidator) RequireValid(item *AppointmentScore) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentScoreValidator) ValidateAll(items []*AppointmentScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentScoreValidator() *AppointmentScoreValidator {
	return &AppointmentScoreValidator{
		Rules: []AppointmentScoreRule{
			&AppointmentScoreRequiredBrandRule{Message: "appointment score needs this field"},
			&AppointmentScoreBrandLengthRule{MaxLength: 120},
			&AppointmentScoreRequiredChecksumRule{Message: "appointment score needs a value"},
			&AppointmentScoreCodePrefixRule{Prefix: "REF"},
		},
	}
}

// AppointmentScoreStore keeps appointment scores by code.
type AppointmentScoreStore interface {
	Find(code string) (*AppointmentScore, bool)
	Save(item *AppointmentScore)
	Remove(code string) bool
	List() []*AppointmentScore
}

// MemoryAppointmentScoreStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentScoreStore struct {
	Items map[string]*AppointmentScore
	Order []string
}

var _ AppointmentScoreStore = (*MemoryAppointmentScoreStore)(nil)

func (m *MemoryAppointmentScoreStore) Find(code string) (*AppointmentScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentScoreStore) Save(item *AppointmentScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentScoreStore) Remove(code string) bool {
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

func (m *MemoryAppointmentScoreStore) List() []*AppointmentScore {
	out := []*AppointmentScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentScoreStore() AppointmentScoreStore {
	return &MemoryAppointmentScoreStore{Items: map[string]*AppointmentScore{}, Order: []string{}}
}

// CachedAppointmentScoreStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentScoreStore struct {
	Inner  AppointmentScoreStore
	Cache  *cache.TTLCache[*AppointmentScore]
	Hits   int
	Misses int
}

var _ AppointmentScoreStore = (*CachedAppointmentScoreStore)(nil)

func (c *CachedAppointmentScoreStore) Find(code string) (*AppointmentScore, bool) {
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

func (c *CachedAppointmentScoreStore) Save(item *AppointmentScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentScoreStore) List() []*AppointmentScore {
	return c.Inner.List()
}

func NewCachedAppointmentScoreStore(inner AppointmentScoreStore, ttl int, clockValue clock.Clock) AppointmentScoreStore {
	return &CachedAppointmentScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentScore](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentScoreQuery selects appointment scores. Empty fields match all.
type AppointmentScoreQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (a *AppointmentScoreQuery) Matches(item *AppointmentScore) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.FloorValue < a.MinFloorValue {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentScoreQuery) Apply(items []*AppointmentScore) []*AppointmentScore {
	matched := collections.Filter(items, func(candidate *AppointmentScore) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentScores(store AppointmentScoreStore, query *AppointmentScoreQuery) []*AppointmentScore {
	return query.Apply(store.List())
}

// AppointmentScoreModifier is one step of the appointment score calculation.
type AppointmentScoreModifier interface {
	Describe() string
	Adjust(item *AppointmentScore, value float64) float64
}

type AppointmentScoreReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentScoreModifier = (*AppointmentScoreReorderPointOffsetAdjuster)(nil)

func (a *AppointmentScoreReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", a.Weight)
}

func (a *AppointmentScoreReorderPointOffsetAdjuster) Adjust(item *AppointmentScore, value float64) float64 {
	return value + float64(item.ReorderPoint)*a.Weight
}

type PercentAppointmentScoreAdjuster struct {
	Percent float64
}

var _ AppointmentScoreModifier = (*PercentAppointmentScoreAdjuster)(nil)

func (p *PercentAppointmentScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAppointmentScoreAdjuster) Adjust(item *AppointmentScore, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapAppointmentScoreAdjuster struct {
	Cap float64
}

var _ AppointmentScoreModifier = (*CapAppointmentScoreAdjuster)(nil)

func (c *CapAppointmentScoreAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentScoreAdjuster) Adjust(item *AppointmentScore, value float64) float64 {
	return min(value, c.Cap)
}

type NameAppointmentScoreAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentScoreModifier = (*NameAppointmentScoreAdjuster)(nil)

func (n *NameAppointmentScoreAdjuster) Describe() string {
	return "by name"
}

func (n *NameAppointmentScoreAdjuster) Adjust(item *AppointmentScore, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredAppointmentScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AppointmentScoreModifier = (*TieredAppointmentScoreAdjuster)(nil)

func (tasa *TieredAppointmentScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAppointmentScoreAdjuster) Adjust(item *AppointmentScore, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

type FlaggedAppointmentScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AppointmentScoreModifier = (*FlaggedAppointmentScoreAdjuster)(nil)

func (f *FlaggedAppointmentScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAppointmentScoreAdjuster) Adjust(item *AppointmentScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// AppointmentScoreEngine runs the appointment score steps in order and keeps a trace of each.
type AppointmentScoreEngine struct {
	Steps   []AppointmentScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentScoreEngine) Evaluate(item *AppointmentScore) float64 {
	current := item.ProjectedTotal()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentScoreEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentScoreEngine) EvaluateAll(items []*AppointmentScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAppointmentScoreEngine(flagsValue *flags.Registry) *AppointmentScoreEngine {
	return &AppointmentScoreEngine{
		Steps: []AppointmentScoreModifier{
			&AppointmentScoreReorderPointOffsetAdjuster{Weight: 1.71},
			&PercentAppointmentScoreAdjuster{Percent: -8.5},
			&CapAppointmentScoreAdjuster{Cap: 3643.0},
			&NameAppointmentScoreAdjuster{
				Factors: map[string]float64{"retail": 1.0, "north": 1.01, "online": 1.37},
			},
			&TieredAppointmentScoreAdjuster{
				Bounds: []float64{4324.0, 8303.0, 9109.0, 9704.0},
				Rates:  []float64{1.12, 0.96, 1.03, 1.1},
			},
			&FlaggedAppointmentScoreAdjuster{Flags: flagsValue, Flag: "appointment-score-legacy", Percent: 4.2},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 64699.7,
	}
}

// AppointmentScoreView how screens and exports show a appointment score.
type AppointmentScoreView struct {
	Code             string
	NameText         string
	ApprovedText     string
	ReorderPointText string
	FloorValue       string
	ChecksumText     string
	Brand            string
	VendorID         string
	ActiveText       string
	Reviewer         string
	StoreID          string
	StatusLabel      string
}

func ToAppointmentScoreView(item *AppointmentScore) *AppointmentScoreView {
	return &AppointmentScoreView{
		Code:             item.Code,
		NameText:         item.Name,
		ApprovedText:     fmt.Sprintf("%v", item.Approved),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		FloorValue:       strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		ChecksumText:     text.Truncate(item.Checksum, 64),
		Brand:            text.Truncate(item.Brand, 64),
		VendorID:         item.VendorID,
		ActiveText:       fmt.Sprintf("%v", item.Active),
		Reviewer:         item.Reviewer,
		StoreID:          item.StoreID,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentScoreViews(items []*AppointmentScore) []*AppointmentScoreView {
	views := []*AppointmentScoreView{}
	for _, item := range items {
		views = append(views, ToAppointmentScoreView(item))
	}
	return views
}

func SumAppointmentScoreView(view *AppointmentScoreView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedReorderPoint) + parsedFloorValue, nil
}

// AppointmentScoreReport totals of appointment scores by name.
type AppointmentScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentScoreReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentScoreReport(title string, items []*AppointmentScore, clockValue clock.Clock) *AppointmentScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedTotal()
		counts[key] += 1
	}
	return &AppointmentScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AppointmentScoreManager moves appointment scores through their life cycle and keeps a journal of what it
// did.
type AppointmentScoreManager struct {
	Store     AppointmentScoreStore
	Validator *AppointmentScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AppointmentScoreEngine
}

func (a *AppointmentScoreManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AppointmentScoreManager) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment score %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AppointmentScoreStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (a *AppointmentScoreManager) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("appointment score %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AppointmentScoreStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (a *AppointmentScoreManager) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("appointment score %v not found", code)
	}
	result := a.Engine.Evaluate(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AppointmentScoreManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAppointmentScoreManager(store AppointmentScoreStore, clockValue clock.Clock, flagsValue *flags.Registry) *AppointmentScoreManager {
	return &AppointmentScoreManager{
		Store:     store,
		Validator: DefaultAppointmentScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAppointmentScoreEngine(flagsValue),
	}
}

func AppointmentScoreSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// AppointmentScoreBudgetFit counts how many amounts fit in a budget of 2379.0, in order.
func AppointmentScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 2379.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AppointmentScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
