package baseline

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

// FeeEstimateStatus where a fee estimate is in its life cycle.
type FeeEstimateStatus string

const (
	FeeEstimateStatusNew     FeeEstimateStatus = "new"
	FeeEstimateStatusQueued  FeeEstimateStatus = "queued"
	FeeEstimateStatusRunning FeeEstimateStatus = "running"
	FeeEstimateStatusDone    FeeEstimateStatus = "done"
	FeeEstimateStatusFailed  FeeEstimateStatus = "failed"
)

// FeeEstimate is a fee estimate. Its code is unique within a tenant.
type FeeEstimate struct {
	Code        string
	Label       string
	Score       float64
	Budget      float64
	ExternalRef string
	Minimum     float64
	FloorValue  float64
	Status      FeeEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeEstimate) IsTerminal() bool {
	switch f.Status {
	case FeeEstimateStatusFailed:
		return true
	}
	return false
}

func (f *FeeEstimate) CanMoveTo(next FeeEstimateStatus) bool {
	switch f.Status {
	case FeeEstimateStatusNew:
		switch next {
		case FeeEstimateStatusRunning:
			return true
		}
		return false
	case FeeEstimateStatusQueued:
		return next == FeeEstimateStatusDone || next == FeeEstimateStatusFailed
	case FeeEstimateStatusRunning:
		return next == FeeEstimateStatusFailed
	case FeeEstimateStatusDone:
		return next == FeeEstimateStatusFailed
	}
	return false
}

func (f *FeeEstimate) MoveTo(next FeeEstimateStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee estimate %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeEstimate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FeeEstimate) AdjustedExposure() float64 {
	return math.Round(f.FloorValue*f.Score*100) / 100
}

func (f *FeeEstimate) Copy() *FeeEstimate {
	return &FeeEstimate{
		Code:        f.Code,
		Label:       f.Label,
		Score:       f.Score,
		Budget:      f.Budget,
		ExternalRef: f.ExternalRef,
		Minimum:     f.Minimum,
		FloorValue:  f.FloorValue,
		Status:      f.Status,
	}
}

func (f *FeeEstimate) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFeeEstimate starts a fee estimate in status new.
func NewFeeEstimate(code string, label string) *FeeEstimate {
	return &FeeEstimate{
		Code:        code,
		Label:       label,
		Score:       0.0,
		Budget:      0.0,
		ExternalRef: "",
		Minimum:     0.0,
		FloorValue:  0.0,
		Status:      FeeEstimateStatusNew,
	}
}

// FeeEstimateRule is a rule a fee estimate must pass. Check returns its problems, or none.
type FeeEstimateRule interface {
	Check(item *FeeEstimate) []string
}

type FeeEstimateRequiredCodeRule struct {
	Message string
}

var _ FeeEstimateRule = (*FeeEstimateRequiredCodeRule)(nil)

func (f *FeeEstimateRequiredCodeRule) Check(item *FeeEstimate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeEstimateRequiredExternalRefRule struct {
	Message string
}

var _ FeeEstimateRule = (*FeeEstimateRequiredExternalRefRule)(nil)

func (f *FeeEstimateRequiredExternalRefRule) Check(item *FeeEstimate) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeEstimateExternalRefLengthRule struct {
	MaxLength int
}

var _ FeeEstimateRule = (*FeeEstimateExternalRefLengthRule)(nil)

func (f *FeeEstimateExternalRefLengthRule) Check(item *FeeEstimate) []string {
	size := len(item.ExternalRef)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeEstimateFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ FeeEstimateRule = (*FeeEstimateFloorValueRangeRule)(nil)

func (f *FeeEstimateFloorValueRangeRule) Check(item *FeeEstimate) []string {
	value := item.FloorValue
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("floor value %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("floor value %v is above %v", value, f.Max))
	}
	return problems
}

// FeeEstimateValidator runs every rule of a fee estimate.
type FeeEstimateValidator struct {
	Rules []FeeEstimateRule
}

func (f *FeeEstimateValidator) Validate(item *FeeEstimate) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeEstimateValidator) RequireValid(item *FeeEstimate) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeEstimateValidator) ValidateAll(items []*FeeEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeEstimateValidator() *FeeEstimateValidator {
	return &FeeEstimateValidator{
		Rules: []FeeEstimateRule{
			&FeeEstimateRequiredCodeRule{Message: "fee estimate needs a value"},
			&FeeEstimateRequiredExternalRefRule{Message: "fee estimate needs an entry"},
			&FeeEstimateExternalRefLengthRule{MaxLength: 16},
			&FeeEstimateFloorValueRangeRule{Min: 7.6, Max: 803.9},
		},
	}
}

// FeeEstimateStore keeps fee estimates by code.
type FeeEstimateStore interface {
	Find(code string) (*FeeEstimate, bool)
	Save(item *FeeEstimate)
	Remove(code string) bool
	List() []*FeeEstimate
}

// MemoryFeeEstimateStore keeps records in memory, in the order they were first saved.
type MemoryFeeEstimateStore struct {
	Items map[string]*FeeEstimate
	Order []string
}

var _ FeeEstimateStore = (*MemoryFeeEstimateStore)(nil)

func (m *MemoryFeeEstimateStore) Find(code string) (*FeeEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeEstimateStore) Save(item *FeeEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeEstimateStore) Remove(code string) bool {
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

func (m *MemoryFeeEstimateStore) List() []*FeeEstimate {
	out := []*FeeEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeEstimateStore() FeeEstimateStore {
	return &MemoryFeeEstimateStore{Items: map[string]*FeeEstimate{}, Order: []string{}}
}

// CachedFeeEstimateStore serves reads from a short-lived cache in front of another store.
type CachedFeeEstimateStore struct {
	Inner  FeeEstimateStore
	Cache  *cache.TTLCache[*FeeEstimate]
	Hits   int
	Misses int
}

var _ FeeEstimateStore = (*CachedFeeEstimateStore)(nil)

func (c *CachedFeeEstimateStore) Find(code string) (*FeeEstimate, bool) {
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

func (c *CachedFeeEstimateStore) Save(item *FeeEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeEstimateStore) List() []*FeeEstimate {
	return c.Inner.List()
}

func NewCachedFeeEstimateStore(inner FeeEstimateStore, ttl int, clockValue clock.Clock) FeeEstimateStore {
	return &CachedFeeEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeEstimateQuery selects fee estimates. Empty fields match all.
type FeeEstimateQuery struct {
	Label      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (f *FeeEstimateQuery) Matches(item *FeeEstimate) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Minimum < f.MinMinimum {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeEstimateQuery) Apply(items []*FeeEstimate) []*FeeEstimate {
	matched := collections.Filter(items, func(candidate *FeeEstimate) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeEstimates(store FeeEstimateStore, query *FeeEstimateQuery) []*FeeEstimate {
	return query.Apply(store.List())
}

// FeeEstimateView how screens and exports show a fee estimate.
type FeeEstimateView struct {
	Code        string
	Label       string
	Score       string
	Budget      string
	ExternalRef string
	MinimumText string
	FloorValue  string
	StatusLabel string
}

func ToFeeEstimateView(item *FeeEstimate) *FeeEstimateView {
	return &FeeEstimateView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 80),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ExternalRef: text.Truncate(item.ExternalRef, 40),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeEstimateViews(items []*FeeEstimate) []*FeeEstimateView {
	views := []*FeeEstimateView{}
	for _, item := range items {
		views = append(views, ToFeeEstimateView(item))
	}
	return views
}

func SumFeeEstimateView(view *FeeEstimateView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedScore + parsedBudget + parsedMinimum, nil
}

// FeeEstimateReport totals of fee estimates by label.
type FeeEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeEstimateReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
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

func BuildFeeEstimateReport(title string, items []*FeeEstimate, clockValue clock.Clock) *FeeEstimateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &FeeEstimateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeEstimateManager moves fee estimates through their life cycle and keeps a journal of what it did.
type FeeEstimateManager struct {
	Store     FeeEstimateStore
	Validator *FeeEstimateValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FeeEstimateManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeEstimateManager) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee estimate %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeEstimateStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FeeEstimateManager) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee estimate %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeEstimateStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FeeEstimateManager) Sweep(cutoff int) int {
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

func NewFeeEstimateManager(store FeeEstimateStore, clockValue clock.Clock) *FeeEstimateManager {
	return &FeeEstimateManager{
		Store:     store,
		Validator: DefaultFeeEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeFeeEstimate runs the default retry policy against a probe that succeeds late.
func ProbeFeeEstimate() int {
	policy := retry.DefaultPolicy("fee-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func FeeEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.9
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func FeeEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
