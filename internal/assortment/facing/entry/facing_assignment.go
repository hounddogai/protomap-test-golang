package entry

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

// FacingAssignmentStatus where a facing assignment is in its life cycle.
type FacingAssignmentStatus string

const (
	FacingAssignmentStatusOpen     FacingAssignmentStatus = "open"
	FacingAssignmentStatusInReview FacingAssignmentStatus = "in_review"
	FacingAssignmentStatusResolved FacingAssignmentStatus = "resolved"
	FacingAssignmentStatusReopened FacingAssignmentStatus = "reopened"
	FacingAssignmentStatusArchived FacingAssignmentStatus = "archived"
)

// FacingAssignment is one facing assignment, with what the planners need to act on it.
type FacingAssignment struct {
	Code         string
	Name         string
	Discount     float64
	Archived     bool
	LeadTimeDays int
	Tags         []string
	PackSize     int
	FloorValue   float64
	Status       FacingAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingAssignment) IsTerminal() bool {
	switch f.Status {
	case FacingAssignmentStatusArchived:
		return true
	}
	return false
}

func (f *FacingAssignment) CanMoveTo(next FacingAssignmentStatus) bool {
	switch f.Status {
	case FacingAssignmentStatusOpen:
		switch next {
		case FacingAssignmentStatusArchived:
			return true
		}
		return false
	case FacingAssignmentStatusInReview:
		switch next {
		case FacingAssignmentStatusResolved:
			return true
		}
		return false
	case FacingAssignmentStatusResolved:
		switch next {
		case FacingAssignmentStatusArchived:
			return true
		}
		return false
	case FacingAssignmentStatusReopened:
		switch next {
		case FacingAssignmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FacingAssignment) MoveTo(next FacingAssignmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing assignment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingAssignment) Label() string {
	return fmt.Sprintf("%v %v", "facing assignment", f.Code)
}

func (f *FacingAssignment) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FacingAssignment) NetVolume() float64 {
	return math.Round((f.FloorValue+float64(f.LeadTimeDays))*100) / 100
}

func (f *FacingAssignment) Copy() *FacingAssignment {
	return &FacingAssignment{
		Code:         f.Code,
		Name:         f.Name,
		Discount:     f.Discount,
		Archived:     f.Archived,
		LeadTimeDays: f.LeadTimeDays,
		Tags:         f.Tags,
		PackSize:     f.PackSize,
		FloorValue:   f.FloorValue,
		Status:       f.Status,
	}
}

func (f *FacingAssignment) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingAssignment starts a facing assignment in status open.
func NewFacingAssignment(code string, name string) *FacingAssignment {
	return &FacingAssignment{
		Code:         code,
		Name:         name,
		Discount:     0.0,
		Archived:     false,
		LeadTimeDays: 0,
		Tags:         []string{},
		PackSize:     0,
		FloorValue:   0.0,
		Status:       FacingAssignmentStatusOpen,
	}
}

// FacingAssignmentRule is a rule a facing assignment must pass. Check returns its problems, or none.
type FacingAssignmentRule interface {
	Check(item *FacingAssignment) []string
}

type FacingAssignmentArchivedGuardRule struct {
	Limit float64
}

var _ FacingAssignmentRule = (*FacingAssignmentArchivedGuardRule)(nil)

func (f *FacingAssignmentArchivedGuardRule) Check(item *FacingAssignment) []string {
	if item.Archived && item.Discount > f.Limit {
		return []string{fmt.Sprintf("discount %v exceeds %v while archived", item.Discount, f.Limit)}
	}
	return []string{}
}

type FacingAssignmentDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ FacingAssignmentRule = (*FacingAssignmentDiscountRangeRule)(nil)

func (f *FacingAssignmentDiscountRangeRule) Check(item *FacingAssignment) []string {
	value := item.Discount
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingAssignmentTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ FacingAssignmentRule = (*FacingAssignmentTagsLimitRule)(nil)

func (f *FacingAssignmentTagsLimitRule) Check(item *FacingAssignment) []string {
	problems := []string{}
	if len(item.Tags) > f.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), f.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(f.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type FacingAssignmentPackSizeRangeRule struct {
	Min int
	Max int
}

var _ FacingAssignmentRule = (*FacingAssignmentPackSizeRangeRule)(nil)

func (f *FacingAssignmentPackSizeRangeRule) Check(item *FacingAssignment) []string {
	value := item.PackSize
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, f.Max))
	}
	return problems
}

type FacingAssignmentFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ FacingAssignmentRule = (*FacingAssignmentFloorValueRangeRule)(nil)

func (f *FacingAssignmentFloorValueRangeRule) Check(item *FacingAssignment) []string {
	value := item.FloorValue
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingAssignmentAllowedCodeRule struct {
	Allowed []string
}

var _ FacingAssignmentRule = (*FacingAssignmentAllowedCodeRule)(nil)

func (f *FacingAssignmentAllowedCodeRule) Check(item *FacingAssignment) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

// FacingAssignmentValidator runs every rule of a facing assignment.
type FacingAssignmentValidator struct {
	Rules []FacingAssignmentRule
}

func (f *FacingAssignmentValidator) Validate(item *FacingAssignment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingAssignmentValidator) RequireValid(item *FacingAssignment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingAssignmentValidator) ValidateAll(items []*FacingAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingAssignmentValidator() *FacingAssignmentValidator {
	return &FacingAssignmentValidator{
		Rules: []FacingAssignmentRule{
			&FacingAssignmentArchivedGuardRule{Limit: 1.5},
			&FacingAssignmentDiscountRangeRule{Min: 9.8, Max: 2775.7},
			&FacingAssignmentTagsLimitRule{MaxCount: 120, Banned: []string{}},
			&FacingAssignmentPackSizeRangeRule{Min: 32, Max: 80},
			&FacingAssignmentFloorValueRangeRule{Min: 0.6, Max: 4140.3},
			&FacingAssignmentAllowedCodeRule{Allowed: []string{"global"}},
		},
	}
}

// FacingAssignmentStore keeps facing assignments by code.
type FacingAssignmentStore interface {
	Find(code string) (*FacingAssignment, bool)
	Save(item *FacingAssignment)
	Remove(code string) bool
	List() []*FacingAssignment
}

// MemoryFacingAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryFacingAssignmentStore struct {
	Items map[string]*FacingAssignment
	Order []string
}

var _ FacingAssignmentStore = (*MemoryFacingAssignmentStore)(nil)

func (m *MemoryFacingAssignmentStore) Find(code string) (*FacingAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingAssignmentStore) Save(item *FacingAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingAssignmentStore) Remove(code string) bool {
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

func (m *MemoryFacingAssignmentStore) List() []*FacingAssignment {
	out := []*FacingAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingAssignmentStore() FacingAssignmentStore {
	return &MemoryFacingAssignmentStore{Items: map[string]*FacingAssignment{}, Order: []string{}}
}

// CachedFacingAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedFacingAssignmentStore struct {
	Inner  FacingAssignmentStore
	Cache  *cache.TTLCache[*FacingAssignment]
	Hits   int
	Misses int
}

var _ FacingAssignmentStore = (*CachedFacingAssignmentStore)(nil)

func (c *CachedFacingAssignmentStore) Find(code string) (*FacingAssignment, bool) {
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

func (c *CachedFacingAssignmentStore) Save(item *FacingAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingAssignmentStore) List() []*FacingAssignment {
	return c.Inner.List()
}

func NewCachedFacingAssignmentStore(inner FacingAssignmentStore, ttl int, clockValue clock.Clock) FacingAssignmentStore {
	return &CachedFacingAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingAssignmentQuery selects facing assignments. Empty fields match all.
type FacingAssignmentQuery struct {
	Name            string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (f *FacingAssignmentQuery) Matches(item *FacingAssignment) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.LeadTimeDays < f.MinLeadTimeDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingAssignmentQuery) Apply(items []*FacingAssignment) []*FacingAssignment {
	matched := collections.Filter(items, func(candidate *FacingAssignment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingAssignments(store FacingAssignmentStore, query *FacingAssignmentQuery) []*FacingAssignment {
	return query.Apply(store.List())
}

// FacingAssignmentModifier is one step of the facing assignment calculation.
type FacingAssignmentModifier interface {
	Describe() string
	Adjust(item *FacingAssignment, value float64) float64
}

type PercentFacingAssignmentAdjuster struct {
	Percent float64
}

var _ FacingAssignmentModifier = (*PercentFacingAssignmentAdjuster)(nil)

func (p *PercentFacingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingAssignmentAdjuster) Adjust(item *FacingAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumFacingAssignmentAdjuster struct {
	Minimum float64
}

var _ FacingAssignmentModifier = (*MinimumFacingAssignmentAdjuster)(nil)

func (m *MinimumFacingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingAssignmentAdjuster) Adjust(item *FacingAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFacingAssignmentAdjuster struct {
	Cap float64
}

var _ FacingAssignmentModifier = (*CapFacingAssignmentAdjuster)(nil)

func (c *CapFacingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingAssignmentAdjuster) Adjust(item *FacingAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type TieredFacingAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingAssignmentModifier = (*TieredFacingAssignmentAdjuster)(nil)

func (tfaa *TieredFacingAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfaa.Bounds))
}

func (tfaa *TieredFacingAssignmentAdjuster) Adjust(item *FacingAssignment, value float64) float64 {
	for index := range len(tfaa.Bounds) {
		if value <= tfaa.Bounds[index] && index < len(tfaa.Rates) {
			return value * tfaa.Rates[index]
		}
	}
	return value
}

type FacingAssignmentFloorValueOffsetAdjuster struct {
	Weight float64
}

var _ FacingAssignmentModifier = (*FacingAssignmentFloorValueOffsetAdjuster)(nil)

func (f *FacingAssignmentFloorValueOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus floor value times %v", f.Weight)
}

func (f *FacingAssignmentFloorValueOffsetAdjuster) Adjust(item *FacingAssignment, value float64) float64 {
	return value + item.FloorValue*f.Weight
}

type NameFacingAssignmentAdjuster struct {
	Factors map[string]float64
}

var _ FacingAssignmentModifier = (*NameFacingAssignmentAdjuster)(nil)

func (n *NameFacingAssignmentAdjuster) Describe() string {
	return "by name"
}

func (n *NameFacingAssignmentAdjuster) Adjust(item *FacingAssignment, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FacingAssignmentEngine runs the facing assignment steps in order and keeps a trace of each.
type FacingAssignmentEngine struct {
	Steps   []FacingAssignmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingAssignmentEngine) Run(item *FacingAssignment) float64 {
	current := item.NetVolume()
	f.Trace = []string{}
	for index := range len(f.Steps) {
		step := f.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			f.Trace = append(f.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < f.Floor {
		return f.Floor
	}
	if current > f.Ceiling {
		return f.Ceiling
	}
	return current
}

func (f *FacingAssignmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingAssignmentEngine) EvaluateAll(items []*FacingAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultFacingAssignmentEngine() *FacingAssignmentEngine {
	return &FacingAssignmentEngine{
		Steps: []FacingAssignmentModifier{
			&PercentFacingAssignmentAdjuster{Percent: 23.3},
			&MinimumFacingAssignmentAdjuster{Minimum: 20.6},
			&CapFacingAssignmentAdjuster{Cap: 15321.0},
			&TieredFacingAssignmentAdjuster{Bounds: []float64{2254.0, 2595.0}, Rates: []float64{0.92, 0.88}},
			&FacingAssignmentFloorValueOffsetAdjuster{Weight: 1.47},
			&NameFacingAssignmentAdjuster{Factors: map[string]float64{"west": 1.07}},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 61681.7,
	}
}

// FacingAssignmentView how screens and exports show a facing assignment.
type FacingAssignmentView struct {
	Code             string
	NameText         string
	Discount         string
	Archived         string
	LeadTimeDaysText string
	PackSize         string
	FloorValueText   string
	StatusLabel      string
}

func ToFacingAssignmentView(item *FacingAssignment) *FacingAssignmentView {
	return &FacingAssignmentView{
		Code:             text.Truncate(item.Code, 120),
		NameText:         item.Name,
		Discount:         strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Archived:         fmt.Sprintf("%v", item.Archived),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		PackSize:         strconv.Itoa(item.PackSize),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFacingAssignmentViews(items []*FacingAssignment) []*FacingAssignmentView {
	views := []*FacingAssignmentView{}
	for _, item := range items {
		views = append(views, ToFacingAssignmentView(item))
	}
	return views
}

func SumFacingAssignmentView(view *FacingAssignmentView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedDiscount + float64(parsedLeadTimeDays) + float64(parsedPackSize), nil
}

// FacingAssignmentReport totals of facing assignments by name.
type FacingAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingAssignmentReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingAssignmentReport(title string, items []*FacingAssignment, clockValue clock.Clock) *FacingAssignmentReport {
	groups := collections.GroupBy(items, func(entryValue *FacingAssignment) string { return entryValue.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entryValue *FacingAssignment) float64 { return entryValue.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingAssignmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingAssignmentManager moves facing assignments through their life cycle and keeps a journal of what it
// did.
type FacingAssignmentManager struct {
	Store     FacingAssignmentStore
	Validator *FacingAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingAssignmentEngine
}

func (f *FacingAssignmentManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingAssignmentManager) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing assignment %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingAssignmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FacingAssignmentManager) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing assignment %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingAssignmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FacingAssignmentManager) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing assignment %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingAssignmentManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingAssignmentManager(store FacingAssignmentStore, clockValue clock.Clock) *FacingAssignmentManager {
	return &FacingAssignmentManager{
		Store:     store,
		Validator: DefaultFacingAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingAssignmentEngine(),
	}
}

// ProbeFacingAssignment runs the default retry policy against a probe that succeeds late.
func ProbeFacingAssignment() int {
	policy := retry.DefaultPolicy("facing-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyFacingAssignment names the band a facing assignment score falls in.
func ClassifyFacingAssignment(score float64) string {
	if score < 18.8 {
		return "watch"
	}
	if score < 55.6 {
		return "medium"
	}
	if score < 63.2 {
		return "low"
	}
	if score < 86.7 {
		return "minimal"
	}
	return "ok"
}

func FacingAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
