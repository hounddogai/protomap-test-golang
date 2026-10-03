package rule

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

// ForecastRunRollupStatus where a forecast run rollup is in its life cycle.
type ForecastRunRollupStatus string

const (
	ForecastRunRollupStatusProposed  ForecastRunRollupStatus = "proposed"
	ForecastRunRollupStatusApproved  ForecastRunRollupStatus = "approved"
	ForecastRunRollupStatusRejected  ForecastRunRollupStatus = "rejected"
	ForecastRunRollupStatusWithdrawn ForecastRunRollupStatus = "withdrawn"
)

// ForecastRunRollup is a forecast run rollup. Its code is unique within a tenant.
type ForecastRunRollup struct {
	Code     string
	Title    string
	Checksum string
	Locale   string
	Margin   float64
	Status   ForecastRunRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunRollup) IsTerminal() bool {
	switch f.Status {
	case ForecastRunRollupStatusWithdrawn:
		return true
	}
	return false
}

func (f *ForecastRunRollup) CanMoveTo(next ForecastRunRollupStatus) bool {
	switch f.Status {
	case ForecastRunRollupStatusProposed:
		switch next {
		case ForecastRunRollupStatusApproved, ForecastRunRollupStatusWithdrawn:
			return true
		}
		return false
	case ForecastRunRollupStatusApproved:
		return next == ForecastRunRollupStatusRejected || next == ForecastRunRollupStatusWithdrawn
	case ForecastRunRollupStatusRejected:
		switch next {
		case ForecastRunRollupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunRollup) MoveTo(next ForecastRunRollupStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run rollup %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunRollup) Label() string {
	return fmt.Sprintf("%v (%v)", f.Code, f.Title)
}

func (f *ForecastRunRollup) MeasuredValue() float64 {
	return f.Margin
}

func (f *ForecastRunRollup) Copy() *ForecastRunRollup {
	return &ForecastRunRollup{
		Code:     f.Code,
		Title:    f.Title,
		Checksum: f.Checksum,
		Locale:   f.Locale,
		Margin:   f.Margin,
		Status:   f.Status,
	}
}

func (f *ForecastRunRollup) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewForecastRunRollup starts a forecast run rollup in status proposed.
func NewForecastRunRollup(code string, title string) *ForecastRunRollup {
	return &ForecastRunRollup{
		Code:     code,
		Title:    title,
		Checksum: "",
		Locale:   "",
		Margin:   0.0,
		Status:   ForecastRunRollupStatusProposed,
	}
}

// ForecastRunRollupRule is a rule a forecast run rollup must pass. Check returns its problems, or none.
type ForecastRunRollupRule interface {
	Check(item *ForecastRunRollup) []string
}

type ForecastRunRollupCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunRollupRule = (*ForecastRunRollupCodePrefixRule)(nil)

func (f *ForecastRunRollupCodePrefixRule) Check(item *ForecastRunRollup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunRollupRequiredCodeRule struct {
	Message string
}

var _ ForecastRunRollupRule = (*ForecastRunRollupRequiredCodeRule)(nil)

func (f *ForecastRunRollupRequiredCodeRule) Check(item *ForecastRunRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type ForecastRunRollupTitleLengthRule struct {
	MaxLength int
}

var _ ForecastRunRollupRule = (*ForecastRunRollupTitleLengthRule)(nil)

func (f *ForecastRunRollupTitleLengthRule) Check(item *ForecastRunRollup) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunRollupChecksumLengthRule struct {
	MaxLength int
}

var _ ForecastRunRollupRule = (*ForecastRunRollupChecksumLengthRule)(nil)

func (f *ForecastRunRollupChecksumLengthRule) Check(item *ForecastRunRollup) []string {
	size := len(item.Checksum)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunRollupRequiredChecksumRule struct {
	Message string
}

var _ ForecastRunRollupRule = (*ForecastRunRollupRequiredChecksumRule)(nil)

func (f *ForecastRunRollupRequiredChecksumRule) Check(item *ForecastRunRollup) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// ForecastRunRollupValidator runs every rule of a forecast run rollup.
type ForecastRunRollupValidator struct {
	Rules []ForecastRunRollupRule
}

func (f *ForecastRunRollupValidator) Validate(item *ForecastRunRollup) []string {
	problems := []string{}
	for _, ruleValue := range f.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunRollupValidator) RequireValid(item *ForecastRunRollup) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunRollupValidator) ValidateAll(items []*ForecastRunRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunRollupValidator() *ForecastRunRollupValidator {
	return &ForecastRunRollupValidator{
		Rules: []ForecastRunRollupRule{
			&ForecastRunRollupCodePrefixRule{Prefix: "ACM"},
			&ForecastRunRollupRequiredCodeRule{Message: "forecast run rollup needs this field"},
			&ForecastRunRollupTitleLengthRule{MaxLength: 86400},
			&ForecastRunRollupChecksumLengthRule{MaxLength: 80},
			&ForecastRunRollupRequiredChecksumRule{Message: "forecast run rollup needs this field"},
		},
	}
}

// ForecastRunRollupStore keeps forecast run rollups by code.
type ForecastRunRollupStore interface {
	Find(code string) (*ForecastRunRollup, bool)
	Save(item *ForecastRunRollup)
	Remove(code string) bool
	List() []*ForecastRunRollup
}

// MemoryForecastRunRollupStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunRollupStore struct {
	Items map[string]*ForecastRunRollup
	Order []string
}

var _ ForecastRunRollupStore = (*MemoryForecastRunRollupStore)(nil)

func (m *MemoryForecastRunRollupStore) Find(code string) (*ForecastRunRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunRollupStore) Save(item *ForecastRunRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunRollupStore) Remove(code string) bool {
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

func (m *MemoryForecastRunRollupStore) List() []*ForecastRunRollup {
	out := []*ForecastRunRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunRollupStore() ForecastRunRollupStore {
	return &MemoryForecastRunRollupStore{Items: map[string]*ForecastRunRollup{}, Order: []string{}}
}

// CachedForecastRunRollupStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunRollupStore struct {
	Inner  ForecastRunRollupStore
	Cache  *cache.TTLCache[*ForecastRunRollup]
	Hits   int
	Misses int
}

var _ ForecastRunRollupStore = (*CachedForecastRunRollupStore)(nil)

func (c *CachedForecastRunRollupStore) Find(code string) (*ForecastRunRollup, bool) {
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

func (c *CachedForecastRunRollupStore) Save(item *ForecastRunRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunRollupStore) List() []*ForecastRunRollup {
	return c.Inner.List()
}

func NewCachedForecastRunRollupStore(inner ForecastRunRollupStore, ttl int, clockValue clock.Clock) ForecastRunRollupStore {
	return &CachedForecastRunRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunRollup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunRollupQuery selects forecast run rollups. Empty fields match all.
type ForecastRunRollupQuery struct {
	Locale    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (f *ForecastRunRollupQuery) Matches(item *ForecastRunRollup) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.Margin < f.MinMargin {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *ForecastRunRollupQuery) Apply(items []*ForecastRunRollup) []*ForecastRunRollup {
	matched := collections.Filter(items, func(candidate *ForecastRunRollup) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunRollups(store ForecastRunRollupStore, query *ForecastRunRollupQuery) []*ForecastRunRollup {
	return query.Apply(store.List())
}

// ForecastRunRollupFactor is one step of the forecast run rollup calculation.
type ForecastRunRollupFactor interface {
	Describe() string
	Adjust(item *ForecastRunRollup, value float64) float64
}

type FlaggedForecastRunRollupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunRollupFactor = (*FlaggedForecastRunRollupAdjuster)(nil)

func (f *FlaggedForecastRunRollupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunRollupAdjuster) Adjust(item *ForecastRunRollup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingForecastRunRollupAdjuster struct {
	Step float64
}

var _ ForecastRunRollupFactor = (*RoundingForecastRunRollupAdjuster)(nil)

func (r *RoundingForecastRunRollupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingForecastRunRollupAdjuster) Adjust(item *ForecastRunRollup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ForecastRunRollupMarginOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunRollupFactor = (*ForecastRunRollupMarginOffsetAdjuster)(nil)

func (f *ForecastRunRollupMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", f.Weight)
}

func (f *ForecastRunRollupMarginOffsetAdjuster) Adjust(item *ForecastRunRollup, value float64) float64 {
	return value + item.Margin*f.Weight
}

// ForecastRunRollupEngine runs the forecast run rollup steps in order and keeps a trace of each.
type ForecastRunRollupEngine struct {
	Steps   []ForecastRunRollupFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunRollupEngine) Evaluate(item *ForecastRunRollup) float64 {
	current := item.MeasuredValue()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *ForecastRunRollupEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunRollupEngine) EvaluateAll(items []*ForecastRunRollup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultForecastRunRollupEngine(flagsValue *flags.Registry) *ForecastRunRollupEngine {
	return &ForecastRunRollupEngine{
		Steps: []ForecastRunRollupFactor{
			&FlaggedForecastRunRollupAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-rollup-capped",
				Percent: 3.2,
			},
			&RoundingForecastRunRollupAdjuster{Step: 0.25},
			&ForecastRunRollupMarginOffsetAdjuster{Weight: 1.09},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 58274.4,
	}
}

// ForecastRunRollupView how screens and exports show a forecast run rollup.
type ForecastRunRollupView struct {
	Code        string
	TitleText   string
	Checksum    string
	Locale      string
	Margin      string
	StatusLabel string
}

func ToForecastRunRollupView(item *ForecastRunRollup) *ForecastRunRollupView {
	return &ForecastRunRollupView{
		Code:        item.Code,
		TitleText:   item.Title,
		Checksum:    text.Truncate(item.Checksum, 64),
		Locale:      text.Truncate(item.Locale, 40),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunRollupViews(items []*ForecastRunRollup) []*ForecastRunRollupView {
	views := []*ForecastRunRollupView{}
	for _, item := range items {
		views = append(views, ToForecastRunRollupView(item))
	}
	return views
}

func SumForecastRunRollupView(view *ForecastRunRollupView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

// ForecastRunRollupReport totals of forecast run rollups by locale.
type ForecastRunRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *ForecastRunRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *ForecastRunRollupReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"locale", "count", "total", "share"})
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

func BuildForecastRunRollupReport(title string, items []*ForecastRunRollup, clockValue clock.Clock) *ForecastRunRollupReport {
	groups := collections.GroupBy(items, func(entry *ForecastRunRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ForecastRunRollup) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ForecastRunRollupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ForecastRunRollupService moves forecast run rollups through their life cycle and keeps a journal of what it
// did.
type ForecastRunRollupService struct {
	Store     ForecastRunRollupStore
	Validator *ForecastRunRollupValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ForecastRunRollupEngine
}

func (f *ForecastRunRollupService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunRollupService) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run rollup %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunRollupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *ForecastRunRollupService) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run rollup %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunRollupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *ForecastRunRollupService) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("forecast run rollup %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *ForecastRunRollupService) ReviewStale(cutoff int) int {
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

func NewForecastRunRollupService(store ForecastRunRollupStore, clockValue clock.Clock, flagsValue *flags.Registry) *ForecastRunRollupService {
	return &ForecastRunRollupService{
		Store:     store,
		Validator: DefaultForecastRunRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultForecastRunRollupEngine(flagsValue),
	}
}

func ForecastRunRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeForecastRunRollup runs the default retry policy against a probe that succeeds late.
func ProbeForecastRunRollup() int {
	policy := retry.DefaultPolicy("forecast-run-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ForecastRunRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.91
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
