package preference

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

// RebateRecordStatus where a rebate record is in its life cycle.
type RebateRecordStatus string

const (
	RebateRecordStatusCreated   RebateRecordStatus = "created"
	RebateRecordStatusValidated RebateRecordStatus = "validated"
	RebateRecordStatusPublished RebateRecordStatus = "published"
	RebateRecordStatusRetired   RebateRecordStatus = "retired"
)

// RebateRecord is a rebate record as the rebate team keeps it.
type RebateRecord struct {
	Code         string
	Label        string
	LeadTimeDays int
	ContactEmail string
	Brand        string
	Category     string
	Rate         float64
	Timezone     string
	Status       RebateRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RebateRecord) IsTerminal() bool {
	switch r.Status {
	case RebateRecordStatusRetired:
		return true
	}
	return false
}

func (r *RebateRecord) CanMoveTo(next RebateRecordStatus) bool {
	switch r.Status {
	case RebateRecordStatusCreated:
		return next == RebateRecordStatusPublished
	case RebateRecordStatusValidated:
		switch next {
		case RebateRecordStatusPublished, RebateRecordStatusRetired:
			return true
		}
		return false
	case RebateRecordStatusPublished:
		return next == RebateRecordStatusRetired
	}
	return false
}

func (r *RebateRecord) MoveTo(next RebateRecordStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rebate record %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RebateRecord) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rebate record", r.Code)
}

func (r *RebateRecord) NetVolume() float64 {
	return math.Round((float64(r.LeadTimeDays)-r.Rate)*100) / 100
}

func (r *RebateRecord) Copy() *RebateRecord {
	return &RebateRecord{
		Code:         r.Code,
		Label:        r.Label,
		LeadTimeDays: r.LeadTimeDays,
		ContactEmail: r.ContactEmail,
		Brand:        r.Brand,
		Category:     r.Category,
		Rate:         r.Rate,
		Timezone:     r.Timezone,
		Status:       r.Status,
	}
}

func (r *RebateRecord) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRebateRecord starts a rebate record in status created.
func NewRebateRecord(code string, label string) *RebateRecord {
	return &RebateRecord{
		Code:         code,
		Label:        label,
		LeadTimeDays: 0,
		ContactEmail: "",
		Brand:        "",
		Category:     "",
		Rate:         0.0,
		Timezone:     "",
		Status:       RebateRecordStatusCreated,
	}
}

// RebateRecordRule is a rule a rebate record must pass. Check returns its problems, or none.
type RebateRecordRule interface {
	Check(item *RebateRecord) []string
}

type RebateRecordRequiredContactEmailRule struct {
	Message string
}

var _ RebateRecordRule = (*RebateRecordRequiredContactEmailRule)(nil)

func (r *RebateRecordRequiredContactEmailRule) Check(item *RebateRecord) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateRecordRequiredBrandRule struct {
	Message string
}

var _ RebateRecordRule = (*RebateRecordRequiredBrandRule)(nil)

func (r *RebateRecordRequiredBrandRule) Check(item *RebateRecord) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RebateRecordCodePrefixRule struct {
	Prefix string
}

var _ RebateRecordRule = (*RebateRecordCodePrefixRule)(nil)

func (r *RebateRecordCodePrefixRule) Check(item *RebateRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RebateRecordRateRangeRule struct {
	Min float64
	Max float64
}

var _ RebateRecordRule = (*RebateRecordRateRangeRule)(nil)

func (r *RebateRecordRateRangeRule) Check(item *RebateRecord) []string {
	value := item.Rate
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RebateRecordValidator runs every rule of a rebate record.
type RebateRecordValidator struct {
	Rules []RebateRecordRule
}

func (r *RebateRecordValidator) Validate(item *RebateRecord) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RebateRecordValidator) RequireValid(item *RebateRecord) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RebateRecordValidator) ValidateAll(items []*RebateRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRebateRecordValidator() *RebateRecordValidator {
	return &RebateRecordValidator{
		Rules: []RebateRecordRule{
			&RebateRecordRequiredContactEmailRule{Message: "rebate record needs a value"},
			&RebateRecordRequiredBrandRule{Message: "rebate record needs this field"},
			&RebateRecordCodePrefixRule{Prefix: "Q"},
			&RebateRecordRateRangeRule{Min: 7.3, Max: 3740.4},
		},
	}
}

// RebateRecordStore keeps rebate records by code.
type RebateRecordStore interface {
	Find(code string) (*RebateRecord, bool)
	Save(item *RebateRecord)
	Remove(code string) bool
	List() []*RebateRecord
}

// MemoryRebateRecordStore keeps records in memory, in the order they were first saved.
type MemoryRebateRecordStore struct {
	Items map[string]*RebateRecord
	Order []string
}

var _ RebateRecordStore = (*MemoryRebateRecordStore)(nil)

func (m *MemoryRebateRecordStore) Find(code string) (*RebateRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRebateRecordStore) Save(item *RebateRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRebateRecordStore) Remove(code string) bool {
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

func (m *MemoryRebateRecordStore) List() []*RebateRecord {
	out := []*RebateRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRebateRecordStore() RebateRecordStore {
	return &MemoryRebateRecordStore{Items: map[string]*RebateRecord{}, Order: []string{}}
}

// CachedRebateRecordStore serves reads from a short-lived cache in front of another store.
type CachedRebateRecordStore struct {
	Inner  RebateRecordStore
	Cache  *cache.TTLCache[*RebateRecord]
	Hits   int
	Misses int
}

var _ RebateRecordStore = (*CachedRebateRecordStore)(nil)

func (c *CachedRebateRecordStore) Find(code string) (*RebateRecord, bool) {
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

func (c *CachedRebateRecordStore) Save(item *RebateRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRebateRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRebateRecordStore) List() []*RebateRecord {
	return c.Inner.List()
}

func NewCachedRebateRecordStore(inner RebateRecordStore, ttl int, clockValue clock.Clock) RebateRecordStore {
	return &CachedRebateRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RebateRecord](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RebateRecordQuery selects rebate records. Empty fields match all.
type RebateRecordQuery struct {
	Category string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (r *RebateRecordQuery) Matches(item *RebateRecord) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.Rate < r.MinRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RebateRecordQuery) Apply(items []*RebateRecord) []*RebateRecord {
	matched := collections.Filter(items, func(candidate *RebateRecord) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRebateRecords(store RebateRecordStore, query *RebateRecordQuery) []*RebateRecord {
	return query.Apply(store.List())
}

// RebateRecordStep is one step of the rebate record calculation.
type RebateRecordStep interface {
	Describe() string
	Adjust(item *RebateRecord, value float64) float64
}

type PercentRebateRecordAdjuster struct {
	Percent float64
}

var _ RebateRecordStep = (*PercentRebateRecordAdjuster)(nil)

func (p *PercentRebateRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRebateRecordAdjuster) Adjust(item *RebateRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RebateRecordLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ RebateRecordStep = (*RebateRecordLeadTimeDaysOffsetAdjuster)(nil)

func (r *RebateRecordLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", r.Weight)
}

func (r *RebateRecordLeadTimeDaysOffsetAdjuster) Adjust(item *RebateRecord, value float64) float64 {
	return value + float64(item.LeadTimeDays)*r.Weight
}

type TieredRebateRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RebateRecordStep = (*TieredRebateRecordAdjuster)(nil)

func (trra *TieredRebateRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trra.Bounds))
}

func (trra *TieredRebateRecordAdjuster) Adjust(item *RebateRecord, value float64) float64 {
	for index := range len(trra.Bounds) {
		if value <= trra.Bounds[index] && index < len(trra.Rates) {
			return value * trra.Rates[index]
		}
	}
	return value
}

type MinimumRebateRecordAdjuster struct {
	Minimum float64
}

var _ RebateRecordStep = (*MinimumRebateRecordAdjuster)(nil)

func (m *MinimumRebateRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRebateRecordAdjuster) Adjust(item *RebateRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedRebateRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RebateRecordStep = (*FlaggedRebateRecordAdjuster)(nil)

func (f *FlaggedRebateRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRebateRecordAdjuster) Adjust(item *RebateRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RebateRecordEngine runs the rebate record steps in order and keeps a trace of each.
type RebateRecordEngine struct {
	Steps   []RebateRecordStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RebateRecordEngine) Run(item *RebateRecord) float64 {
	current := item.NetVolume()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RebateRecordEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RebateRecordEngine) EvaluateAll(items []*RebateRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRebateRecordEngine(flagsValue *flags.Registry) *RebateRecordEngine {
	return &RebateRecordEngine{
		Steps: []RebateRecordStep{
			&PercentRebateRecordAdjuster{Percent: -22.5},
			&RebateRecordLeadTimeDaysOffsetAdjuster{Weight: 0.1},
			&TieredRebateRecordAdjuster{
				Bounds: []float64{186.0, 3860.0, 3984.0, 5701.0},
				Rates:  []float64{1.08, 1.0, 0.9, 1.17},
			},
			&MinimumRebateRecordAdjuster{Minimum: 25.0},
			&FlaggedRebateRecordAdjuster{Flags: flagsValue, Flag: "rebate-record-regional", Percent: 9.8},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 54247.9,
	}
}

// RebateRecordView how screens and exports show a rebate record.
type RebateRecordView struct {
	CodeText         string
	Label            string
	LeadTimeDays     string
	ContactEmailText string
	Brand            string
	Category         string
	Rate             string
	Timezone         string
	StatusLabel      string
}

func ToRebateRecordView(item *RebateRecord) *RebateRecordView {
	return &RebateRecordView{
		CodeText:         item.Code,
		Label:            text.Truncate(item.Label, 64),
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		ContactEmailText: item.ContactEmail,
		Brand:            item.Brand,
		Category:         item.Category,
		Rate:             strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Timezone:         text.Truncate(item.Timezone, 120),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRebateRecordViews(items []*RebateRecord) []*RebateRecordView {
	views := []*RebateRecordView{}
	for _, item := range items {
		views = append(views, ToRebateRecordView(item))
	}
	return views
}

func SumRebateRecordView(view *RebateRecordView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	return float64(parsedLeadTimeDays) + parsedRate, nil
}

// RebateRecordReport totals of rebate records by category.
type RebateRecordReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RebateRecordReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RebateRecordReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRebateRecordReport(title string, items []*RebateRecord, clockValue clock.Clock) *RebateRecordReport {
	groups := collections.GroupBy(items, func(entry *RebateRecord) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RebateRecord) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &RebateRecordReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// RebateRecordWorkflow moves rebate records through their life cycle and keeps a journal of what it did.
type RebateRecordWorkflow struct {
	Store     RebateRecordStore
	Validator *RebateRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RebateRecordEngine
}

func (r *RebateRecordWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RebateRecordWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate record %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RebateRecordStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RebateRecordWorkflow) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rebate record %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RebateRecordStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RebateRecordWorkflow) Quote(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rebate record %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RebateRecordWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRebateRecordWorkflow(store RebateRecordStore, clockValue clock.Clock, flagsValue *flags.Registry) *RebateRecordWorkflow {
	return &RebateRecordWorkflow{
		Store:     store,
		Validator: DefaultRebateRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRebateRecordEngine(flagsValue),
	}
}

func MergeRebateRecordLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// RebateRecordBudgetFit counts how many amounts fit in a budget of 38829.0, in order.
func RebateRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38829.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
