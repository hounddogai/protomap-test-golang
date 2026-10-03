// Package agreement holds the facing agreement records of assortment's facing work, and the rules, stores,
// and calculations around them.
package agreement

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

// FacingAgreementStatus where a facing agreement is in its life cycle.
type FacingAgreementStatus string

const (
	FacingAgreementStatusNew     FacingAgreementStatus = "new"
	FacingAgreementStatusQueued  FacingAgreementStatus = "queued"
	FacingAgreementStatusRunning FacingAgreementStatus = "running"
	FacingAgreementStatusDone    FacingAgreementStatus = "done"
	FacingAgreementStatusFailed  FacingAgreementStatus = "failed"
)

// FacingAgreement is a facing agreement as the facing team keeps it.
type FacingAgreement struct {
	Code         string
	Name         string
	BatchSize    int
	Visible      bool
	Maximum      float64
	DiscountRate float64
	Amount       float64
	Threshold    float64
	Status       FacingAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingAgreement) IsTerminal() bool {
	switch f.Status {
	case FacingAgreementStatusFailed:
		return true
	}
	return false
}

func (f *FacingAgreement) CanMoveTo(next FacingAgreementStatus) bool {
	switch f.Status {
	case FacingAgreementStatusNew:
		return next == FacingAgreementStatusQueued || next == FacingAgreementStatusDone
	case FacingAgreementStatusQueued:
		switch next {
		case FacingAgreementStatusRunning:
			return true
		}
		return false
	case FacingAgreementStatusRunning:
		switch next {
		case FacingAgreementStatusFailed:
			return true
		}
		return false
	case FacingAgreementStatusDone:
		return next == FacingAgreementStatusFailed
	}
	return false
}

func (f *FacingAgreement) MoveTo(next FacingAgreementStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing agreement %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingAgreement) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FacingAgreement) ProjectedTotal() float64 {
	return math.Round((f.Threshold-f.Amount)*100) / 100
}

func (f *FacingAgreement) Copy() *FacingAgreement {
	return &FacingAgreement{
		Code:         f.Code,
		Name:         f.Name,
		BatchSize:    f.BatchSize,
		Visible:      f.Visible,
		Maximum:      f.Maximum,
		DiscountRate: f.DiscountRate,
		Amount:       f.Amount,
		Threshold:    f.Threshold,
		Status:       f.Status,
	}
}

func (f *FacingAgreement) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingAgreement starts a facing agreement in status new.
func NewFacingAgreement(code string, name string) *FacingAgreement {
	return &FacingAgreement{
		Code:         code,
		Name:         name,
		BatchSize:    0,
		Visible:      false,
		Maximum:      0.0,
		DiscountRate: 0.0,
		Amount:       0.0,
		Threshold:    0.0,
		Status:       FacingAgreementStatusNew,
	}
}

// FacingAgreementRule is a rule a facing agreement must pass. Check returns its problems, or none.
type FacingAgreementRule interface {
	Check(item *FacingAgreement) []string
}

type FacingAgreementRequiredNameRule struct {
	Message string
}

var _ FacingAgreementRule = (*FacingAgreementRequiredNameRule)(nil)

func (f *FacingAgreementRequiredNameRule) Check(item *FacingAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingAgreementVisibleGuardRule struct {
	Limit int
}

var _ FacingAgreementRule = (*FacingAgreementVisibleGuardRule)(nil)

func (f *FacingAgreementVisibleGuardRule) Check(item *FacingAgreement) []string {
	if item.Visible && item.BatchSize > f.Limit {
		return []string{fmt.Sprintf("batch size %v exceeds %v while visible", item.BatchSize, f.Limit)}
	}
	return []string{}
}

type FacingAgreementCodePrefixRule struct {
	Prefix string
}

var _ FacingAgreementRule = (*FacingAgreementCodePrefixRule)(nil)

func (f *FacingAgreementCodePrefixRule) Check(item *FacingAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FacingAgreementValidator runs every rule of a facing agreement.
type FacingAgreementValidator struct {
	Rules []FacingAgreementRule
}

func (f *FacingAgreementValidator) Validate(item *FacingAgreement) []string {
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

func (f *FacingAgreementValidator) RequireValid(item *FacingAgreement) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingAgreementValidator) ValidateAll(items []*FacingAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingAgreementValidator() *FacingAgreementValidator {
	return &FacingAgreementValidator{
		Rules: []FacingAgreementRule{
			&FacingAgreementRequiredNameRule{Message: "facing agreement needs this field"},
			&FacingAgreementVisibleGuardRule{Limit: 255},
			&FacingAgreementCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// FacingAgreementStore keeps facing agreements by code.
type FacingAgreementStore interface {
	Find(code string) (*FacingAgreement, bool)
	Save(item *FacingAgreement)
	Remove(code string) bool
	List() []*FacingAgreement
}

// MemoryFacingAgreementStore keeps records in memory, in the order they were first saved.
type MemoryFacingAgreementStore struct {
	Items map[string]*FacingAgreement
	Order []string
}

var _ FacingAgreementStore = (*MemoryFacingAgreementStore)(nil)

func (m *MemoryFacingAgreementStore) Find(code string) (*FacingAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingAgreementStore) Save(item *FacingAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingAgreementStore) Remove(code string) bool {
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

func (m *MemoryFacingAgreementStore) List() []*FacingAgreement {
	out := []*FacingAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingAgreementStore() FacingAgreementStore {
	return &MemoryFacingAgreementStore{Items: map[string]*FacingAgreement{}, Order: []string{}}
}

// CachedFacingAgreementStore serves reads from a short-lived cache in front of another store.
type CachedFacingAgreementStore struct {
	Inner  FacingAgreementStore
	Cache  *cache.TTLCache[*FacingAgreement]
	Hits   int
	Misses int
}

var _ FacingAgreementStore = (*CachedFacingAgreementStore)(nil)

func (c *CachedFacingAgreementStore) Find(code string) (*FacingAgreement, bool) {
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

func (c *CachedFacingAgreementStore) Save(item *FacingAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingAgreementStore) List() []*FacingAgreement {
	return c.Inner.List()
}

func NewCachedFacingAgreementStore(inner FacingAgreementStore, ttl int, clockValue clock.Clock) FacingAgreementStore {
	return &CachedFacingAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingAgreementQuery selects facing agreements. Empty fields match all.
type FacingAgreementQuery struct {
	Name            string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (f *FacingAgreementQuery) Matches(item *FacingAgreement) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.DiscountRate < f.MinDiscountRate {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingAgreementQuery) Apply(items []*FacingAgreement) []*FacingAgreement {
	matched := collections.Filter(items, func(candidate *FacingAgreement) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingAgreements(store FacingAgreementStore, query *FacingAgreementQuery) []*FacingAgreement {
	return query.Apply(store.List())
}

// FacingAgreementFactor is one step of the facing agreement calculation.
type FacingAgreementFactor interface {
	Describe() string
	Adjust(item *FacingAgreement, value float64) float64
}

type RoundingFacingAgreementAdjuster struct {
	Step float64
}

var _ FacingAgreementFactor = (*RoundingFacingAgreementAdjuster)(nil)

func (r *RoundingFacingAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingAgreementAdjuster) Adjust(item *FacingAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedFacingAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingAgreementFactor = (*FlaggedFacingAgreementAdjuster)(nil)

func (f *FlaggedFacingAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingAgreementAdjuster) Adjust(item *FacingAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FacingAgreementDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ FacingAgreementFactor = (*FacingAgreementDiscountRateOffsetAdjuster)(nil)

func (f *FacingAgreementDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", f.Weight)
}

func (f *FacingAgreementDiscountRateOffsetAdjuster) Adjust(item *FacingAgreement, value float64) float64 {
	return value + item.DiscountRate*f.Weight
}

// FacingAgreementEngine runs the facing agreement steps in order and keeps a trace of each.
type FacingAgreementEngine struct {
	Steps   []FacingAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingAgreementEngine) Evaluate(item *FacingAgreement) float64 {
	current := item.ProjectedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingAgreementEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingAgreementEngine) EvaluateAll(items []*FacingAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFacingAgreementEngine(flagsValue *flags.Registry) *FacingAgreementEngine {
	return &FacingAgreementEngine{
		Steps: []FacingAgreementFactor{
			&RoundingFacingAgreementAdjuster{Step: 0.5},
			&FlaggedFacingAgreementAdjuster{Flags: flagsValue, Flag: "facing-agreement-weighted", Percent: -3.9},
			&FacingAgreementDiscountRateOffsetAdjuster{Weight: 0.68},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 76547.3,
	}
}

// FacingAgreementView how screens and exports show a facing agreement.
type FacingAgreementView struct {
	Code         string
	Name         string
	BatchSize    string
	VisibleText  string
	Maximum      string
	DiscountRate string
	Amount       string
	Threshold    string
	StatusLabel  string
}

func ToFacingAgreementView(item *FacingAgreement) *FacingAgreementView {
	return &FacingAgreementView{
		Code:         text.Truncate(item.Code, 80),
		Name:         item.Name,
		BatchSize:    strconv.Itoa(item.BatchSize),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Amount:       strconv.FormatFloat(item.Amount, 'f', 2, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingAgreementViews(items []*FacingAgreement) []*FacingAgreementView {
	views := []*FacingAgreementView{}
	for _, item := range items {
		views = append(views, ToFacingAgreementView(item))
	}
	return views
}

func SumFacingAgreementView(view *FacingAgreementView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedBatchSize) + parsedMaximum + parsedDiscountRate, nil
}

// FacingAgreementReport totals of facing agreements by name.
type FacingAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingAgreementReport) Render() string {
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

func BuildFacingAgreementReport(title string, items []*FacingAgreement, clockValue clock.Clock) *FacingAgreementReport {
	groups := collections.GroupBy(items, func(entry *FacingAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FacingAgreement) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FacingAgreementReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingAgreementManager moves facing agreements through their life cycle and keeps a journal of what it did.
type FacingAgreementManager struct {
	Store     FacingAgreementStore
	Validator *FacingAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingAgreementEngine
}

func (f *FacingAgreementManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingAgreementManager) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing agreement %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingAgreementStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FacingAgreementManager) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing agreement %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingAgreementStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FacingAgreementManager) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing agreement %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingAgreementManager) Sweep(cutoff int) int {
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

func NewFacingAgreementManager(store FacingAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingAgreementManager {
	return &FacingAgreementManager{
		Store:     store,
		Validator: DefaultFacingAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingAgreementEngine(flagsValue),
	}
}

// NormalizeFacingAgreementCode puts a facing agreement code in its canonical FA- form.
func NormalizeFacingAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FA-") {
		return clean
	}
	return fmt.Sprintf("FA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFacingAgreement runs the default retry policy against a probe that succeeds late.
func ProbeFacingAgreement() int {
	policy := retry.DefaultPolicy("facing-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeFacingAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
