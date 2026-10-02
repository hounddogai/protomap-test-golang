// Package schedule holds the facing schedule records of assortment's facing work, and the rules, stores, and
// calculations around them.
package schedule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingScheduleStatus where a facing schedule is in its life cycle.
type FacingScheduleStatus string

const (
	FacingScheduleStatusRequested FacingScheduleStatus = "requested"
	FacingScheduleStatusGranted   FacingScheduleStatus = "granted"
	FacingScheduleStatusRevoked   FacingScheduleStatus = "revoked"
	FacingScheduleStatusExpired   FacingScheduleStatus = "expired"
)

// FacingSchedule is the record of a facing schedule and its current status.
type FacingSchedule struct {
	Code            string
	Title           string
	Reviewer        string
	Name            string
	Timezone        string
	MarginRate      float64
	Weight          float64
	DurationMinutes int
	PromoCode       string
	UnitPrice       float64
	Maximum         float64
	Status          FacingScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingSchedule) IsTerminal() bool {
	switch f.Status {
	case FacingScheduleStatusExpired:
		return true
	}
	return false
}

func (f *FacingSchedule) CanMoveTo(next FacingScheduleStatus) bool {
	switch f.Status {
	case FacingScheduleStatusRequested:
		switch next {
		case FacingScheduleStatusExpired:
			return true
		}
		return false
	case FacingScheduleStatusGranted:
		return next == FacingScheduleStatusExpired
	case FacingScheduleStatusRevoked:
		switch next {
		case FacingScheduleStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FacingSchedule) MoveTo(next FacingScheduleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing schedule %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingSchedule) Label() string {
	return fmt.Sprintf("%v %v", "facing schedule", f.Code)
}

func (f *FacingSchedule) NetLoad() float64 {
	return math.Round(f.MarginRate*f.Weight*100) / 100
}

func (f *FacingSchedule) Copy() *FacingSchedule {
	return &FacingSchedule{
		Code:            f.Code,
		Title:           f.Title,
		Reviewer:        f.Reviewer,
		Name:            f.Name,
		Timezone:        f.Timezone,
		MarginRate:      f.MarginRate,
		Weight:          f.Weight,
		DurationMinutes: f.DurationMinutes,
		PromoCode:       f.PromoCode,
		UnitPrice:       f.UnitPrice,
		Maximum:         f.Maximum,
		Status:          f.Status,
	}
}

func (f *FacingSchedule) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFacingSchedule starts a facing schedule in status requested.
func NewFacingSchedule(code string, title string) *FacingSchedule {
	return &FacingSchedule{
		Code:            code,
		Title:           title,
		Reviewer:        "",
		Name:            "",
		Timezone:        "",
		MarginRate:      0.0,
		Weight:          0.0,
		DurationMinutes: 0,
		PromoCode:       "",
		UnitPrice:       0.0,
		Maximum:         0.0,
		Status:          FacingScheduleStatusRequested,
	}
}

// FacingScheduleRule is a rule a facing schedule must pass. Check returns its problems, or none.
type FacingScheduleRule interface {
	Check(item *FacingSchedule) []string
}

type FacingScheduleRequiredNameRule struct {
	Message string
}

var _ FacingScheduleRule = (*FacingScheduleRequiredNameRule)(nil)

func (f *FacingScheduleRequiredNameRule) Check(item *FacingSchedule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingScheduleTitleLengthRule struct {
	MaxLength int
}

var _ FacingScheduleRule = (*FacingScheduleTitleLengthRule)(nil)

func (f *FacingScheduleTitleLengthRule) Check(item *FacingSchedule) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingScheduleCodePrefixRule struct {
	Prefix string
}

var _ FacingScheduleRule = (*FacingScheduleCodePrefixRule)(nil)

func (f *FacingScheduleCodePrefixRule) Check(item *FacingSchedule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FacingScheduleValidator runs every rule of a facing schedule.
type FacingScheduleValidator struct {
	Rules []FacingScheduleRule
}

func (f *FacingScheduleValidator) Validate(item *FacingSchedule) []string {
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

func (f *FacingScheduleValidator) RequireValid(item *FacingSchedule) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingScheduleValidator) ValidateAll(items []*FacingSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingScheduleValidator() *FacingScheduleValidator {
	return &FacingScheduleValidator{
		Rules: []FacingScheduleRule{
			&FacingScheduleRequiredNameRule{Message: "facing schedule needs this field"},
			&FacingScheduleTitleLengthRule{MaxLength: 64},
			&FacingScheduleCodePrefixRule{Prefix: "Q"},
		},
	}
}

// FacingScheduleStore keeps facing schedules by code.
type FacingScheduleStore interface {
	Find(code string) (*FacingSchedule, bool)
	Save(item *FacingSchedule)
	Remove(code string) bool
	List() []*FacingSchedule
}

// MemoryFacingScheduleStore keeps records in memory, in the order they were first saved.
type MemoryFacingScheduleStore struct {
	Items map[string]*FacingSchedule
	Order []string
}

var _ FacingScheduleStore = (*MemoryFacingScheduleStore)(nil)

func (m *MemoryFacingScheduleStore) Find(code string) (*FacingSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingScheduleStore) Save(item *FacingSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingScheduleStore) Remove(code string) bool {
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

func (m *MemoryFacingScheduleStore) List() []*FacingSchedule {
	out := []*FacingSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingScheduleStore() FacingScheduleStore {
	return &MemoryFacingScheduleStore{Items: map[string]*FacingSchedule{}, Order: []string{}}
}

// CachedFacingScheduleStore serves reads from a short-lived cache in front of another store.
type CachedFacingScheduleStore struct {
	Inner  FacingScheduleStore
	Cache  *cache.TTLCache[*FacingSchedule]
	Hits   int
	Misses int
}

var _ FacingScheduleStore = (*CachedFacingScheduleStore)(nil)

func (c *CachedFacingScheduleStore) Find(code string) (*FacingSchedule, bool) {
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

func (c *CachedFacingScheduleStore) Save(item *FacingSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingScheduleStore) List() []*FacingSchedule {
	return c.Inner.List()
}

func NewCachedFacingScheduleStore(inner FacingScheduleStore, ttl int, clockValue clock.Clock) FacingScheduleStore {
	return &CachedFacingScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingSchedule](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingScheduleQuery selects facing schedules. Empty fields match all.
type FacingScheduleQuery struct {
	Title     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (f *FacingScheduleQuery) Matches(item *FacingSchedule) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Weight < f.MinWeight {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingScheduleQuery) Apply(items []*FacingSchedule) []*FacingSchedule {
	matched := collections.Filter(items, func(candidate *FacingSchedule) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingSchedules(store FacingScheduleStore, query *FacingScheduleQuery) []*FacingSchedule {
	return query.Apply(store.List())
}

// FacingScheduleStep is one step of the facing schedule calculation.
type FacingScheduleStep interface {
	Describe() string
	Adjust(item *FacingSchedule, value float64) float64
}

type MinimumFacingScheduleAdjuster struct {
	Minimum float64
}

var _ FacingScheduleStep = (*MinimumFacingScheduleAdjuster)(nil)

func (m *MinimumFacingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingScheduleAdjuster) Adjust(item *FacingSchedule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapFacingScheduleAdjuster struct {
	Cap float64
}

var _ FacingScheduleStep = (*CapFacingScheduleAdjuster)(nil)

func (c *CapFacingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingScheduleAdjuster) Adjust(item *FacingSchedule, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedFacingScheduleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingScheduleStep = (*FlaggedFacingScheduleAdjuster)(nil)

func (f *FlaggedFacingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingScheduleAdjuster) Adjust(item *FacingSchedule, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FacingScheduleDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ FacingScheduleStep = (*FacingScheduleDurationMinutesOffsetAdjuster)(nil)

func (f *FacingScheduleDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", f.Weight)
}

func (f *FacingScheduleDurationMinutesOffsetAdjuster) Adjust(item *FacingSchedule, value float64) float64 {
	return value + float64(item.DurationMinutes)*f.Weight
}

type TieredFacingScheduleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingScheduleStep = (*TieredFacingScheduleAdjuster)(nil)

func (tfsa *TieredFacingScheduleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfsa.Bounds))
}

func (tfsa *TieredFacingScheduleAdjuster) Adjust(item *FacingSchedule, value float64) float64 {
	for index := range len(tfsa.Bounds) {
		if value <= tfsa.Bounds[index] && index < len(tfsa.Rates) {
			return value * tfsa.Rates[index]
		}
	}
	return value
}

// FacingScheduleEngine runs the facing schedule steps in order and keeps a trace of each.
type FacingScheduleEngine struct {
	Steps   []FacingScheduleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingScheduleEngine) Compute(item *FacingSchedule) float64 {
	current := item.NetLoad()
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

func (f *FacingScheduleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingScheduleEngine) EvaluateAll(items []*FacingSchedule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFacingScheduleEngine(flagsValue *flags.Registry) *FacingScheduleEngine {
	return &FacingScheduleEngine{
		Steps: []FacingScheduleStep{
			&MinimumFacingScheduleAdjuster{Minimum: 36.0},
			&CapFacingScheduleAdjuster{Cap: 28232.0},
			&FlaggedFacingScheduleAdjuster{Flags: flagsValue, Flag: "facing-schedule-weighted", Percent: 5.5},
			&FacingScheduleDurationMinutesOffsetAdjuster{Weight: 0.02},
			&TieredFacingScheduleAdjuster{Bounds: []float64{3196.0, 8041.0}, Rates: []float64{0.92, 1.15}},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 49524.1,
	}
}

// FacingScheduleView how screens and exports show a facing schedule.
type FacingScheduleView struct {
	CodeText        string
	Title           string
	Reviewer        string
	Name            string
	Timezone        string
	MarginRate      string
	Weight          string
	DurationMinutes string
	PromoCodeText   string
	UnitPrice       string
	Maximum         string
	StatusLabel     string
}

func ToFacingScheduleView(item *FacingSchedule) *FacingScheduleView {
	return &FacingScheduleView{
		CodeText:        text.Truncate(item.Code, 80),
		Title:           item.Title,
		Reviewer:        item.Reviewer,
		Name:            item.Name,
		Timezone:        item.Timezone,
		MarginRate:      strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		Weight:          strconv.FormatFloat(item.Weight, 'f', 2, 64),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		PromoCodeText:   item.PromoCode,
		UnitPrice:       strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Maximum:         strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFacingScheduleViews(items []*FacingSchedule) []*FacingScheduleView {
	views := []*FacingScheduleView{}
	for _, item := range items {
		views = append(views, ToFacingScheduleView(item))
	}
	return views
}

func SumFacingScheduleView(view *FacingScheduleView) (float64, error) {
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedMarginRate + parsedWeight + float64(parsedDurationMinutes), nil
}

// FacingScheduleReport totals of facing schedules by title.
type FacingScheduleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingScheduleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingScheduleReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"title", "count", "total", "share"})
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

func BuildFacingScheduleReport(title string, items []*FacingSchedule, clockValue clock.Clock) *FacingScheduleReport {
	groups := collections.GroupBy(items, func(entry *FacingSchedule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingSchedule) float64 { return entry.NetLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingScheduleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingScheduleWorkflow moves facing schedules through their life cycle and keeps a journal of what it did.
type FacingScheduleWorkflow struct {
	Store     FacingScheduleStore
	Validator *FacingScheduleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingScheduleEngine
}

func (f *FacingScheduleWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingScheduleWorkflow) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing schedule %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingScheduleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FacingScheduleWorkflow) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing schedule %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingScheduleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FacingScheduleWorkflow) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing schedule %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingScheduleWorkflow) Audit(cutoff int) int {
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

func NewFacingScheduleWorkflow(store FacingScheduleStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingScheduleWorkflow {
	return &FacingScheduleWorkflow{
		Store:     store,
		Validator: DefaultFacingScheduleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingScheduleEngine(flagsValue),
	}
}

// ProbeFacingSchedule runs the default retry policy against a probe that succeeds late.
func ProbeFacingSchedule() int {
	policy := retry.DefaultPolicy("facing-schedule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeFacingScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFacingScheduleCode puts a facing schedule code in its canonical FS- form.
func NormalizeFacingScheduleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}
