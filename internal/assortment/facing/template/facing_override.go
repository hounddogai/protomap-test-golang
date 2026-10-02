package template

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingOverrideStatus where a facing override is in its life cycle.
type FacingOverrideStatus string

const (
	FacingOverrideStatusProposed  FacingOverrideStatus = "proposed"
	FacingOverrideStatusApproved  FacingOverrideStatus = "approved"
	FacingOverrideStatusRejected  FacingOverrideStatus = "rejected"
	FacingOverrideStatusWithdrawn FacingOverrideStatus = "withdrawn"
)

// FacingOverride is a facing override. Its code is unique within a tenant.
type FacingOverride struct {
	Code      string
	Label     string
	TaxCode   string
	StoreID   string
	Margin    float64
	Phone     string
	UnitPrice float64
	Source    string
	Title     string
	Status    FacingOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingOverride) IsTerminal() bool {
	switch f.Status {
	case FacingOverrideStatusWithdrawn:
		return true
	}
	return false
}

func (f *FacingOverride) CanMoveTo(next FacingOverrideStatus) bool {
	switch f.Status {
	case FacingOverrideStatusProposed:
		switch next {
		case FacingOverrideStatusApproved, FacingOverrideStatusRejected:
			return true
		}
		return false
	case FacingOverrideStatusApproved:
		switch next {
		case FacingOverrideStatusRejected, FacingOverrideStatusWithdrawn:
			return true
		}
		return false
	case FacingOverrideStatusRejected:
		return next == FacingOverrideStatusWithdrawn
	}
	return false
}

func (f *FacingOverride) MoveTo(next FacingOverrideStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing override %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingOverride) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "facing override", f.Code)
}

func (f *FacingOverride) AdjustedVolume() float64 {
	return math.Round((f.Margin-f.UnitPrice)*100) / 100
}

func (f *FacingOverride) Copy() *FacingOverride {
	return &FacingOverride{
		Code:      f.Code,
		Label:     f.Label,
		TaxCode:   f.TaxCode,
		StoreID:   f.StoreID,
		Margin:    f.Margin,
		Phone:     f.Phone,
		UnitPrice: f.UnitPrice,
		Source:    f.Source,
		Title:     f.Title,
		Status:    f.Status,
	}
}

func (f *FacingOverride) GroupKey() string {
	return text.Normalize(f.Source)
}

// NewFacingOverride starts a facing override in status proposed.
func NewFacingOverride(code string, label string) *FacingOverride {
	return &FacingOverride{
		Code:      code,
		Label:     label,
		TaxCode:   "",
		StoreID:   "",
		Margin:    0.0,
		Phone:     "",
		UnitPrice: 0.0,
		Source:    "",
		Title:     "",
		Status:    FacingOverrideStatusProposed,
	}
}

// FacingOverrideRule is a rule a facing override must pass. Check returns its problems, or none.
type FacingOverrideRule interface {
	Check(item *FacingOverride) []string
}

type FacingOverrideCodePrefixRule struct {
	Prefix string
}

var _ FacingOverrideRule = (*FacingOverrideCodePrefixRule)(nil)

func (f *FacingOverrideCodePrefixRule) Check(item *FacingOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingOverrideCodeLengthRule struct {
	MaxLength int
}

var _ FacingOverrideRule = (*FacingOverrideCodeLengthRule)(nil)

func (f *FacingOverrideCodeLengthRule) Check(item *FacingOverride) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingOverrideRequiredCodeRule struct {
	Message string
}

var _ FacingOverrideRule = (*FacingOverrideRequiredCodeRule)(nil)

func (f *FacingOverrideRequiredCodeRule) Check(item *FacingOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingOverrideRequiredTaxCodeRule struct {
	Message string
}

var _ FacingOverrideRule = (*FacingOverrideRequiredTaxCodeRule)(nil)

func (f *FacingOverrideRequiredTaxCodeRule) Check(item *FacingOverride) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingOverrideRequiredLabelRule struct {
	Message string
}

var _ FacingOverrideRule = (*FacingOverrideRequiredLabelRule)(nil)

func (f *FacingOverrideRequiredLabelRule) Check(item *FacingOverride) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingOverrideUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ FacingOverrideRule = (*FacingOverrideUnitPriceRangeRule)(nil)

func (f *FacingOverrideUnitPriceRangeRule) Check(item *FacingOverride) []string {
	value := item.UnitPrice
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("unit price %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("unit price %v is above %v", value, f.Max))
	}
	return problems
}

// FacingOverrideValidator runs every rule of a facing override.
type FacingOverrideValidator struct {
	Rules []FacingOverrideRule
}

func (f *FacingOverrideValidator) Validate(item *FacingOverride) []string {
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

func (f *FacingOverrideValidator) RequireValid(item *FacingOverride) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingOverrideValidator) ValidateAll(items []*FacingOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingOverrideValidator() *FacingOverrideValidator {
	return &FacingOverrideValidator{
		Rules: []FacingOverrideRule{
			&FacingOverrideCodePrefixRule{Prefix: "X"},
			&FacingOverrideCodeLengthRule{MaxLength: 3600},
			&FacingOverrideRequiredCodeRule{Message: "facing override needs this field"},
			&FacingOverrideRequiredTaxCodeRule{Message: "facing override needs an entry"},
			&FacingOverrideRequiredLabelRule{Message: "facing override needs an entry"},
			&FacingOverrideUnitPriceRangeRule{Min: 7.0, Max: 1293.6},
		},
	}
}

// FacingOverrideStore keeps facing overrides by code.
type FacingOverrideStore interface {
	Find(code string) (*FacingOverride, bool)
	Save(item *FacingOverride)
	Remove(code string) bool
	List() []*FacingOverride
}

// MemoryFacingOverrideStore keeps records in memory, in the order they were first saved.
type MemoryFacingOverrideStore struct {
	Items map[string]*FacingOverride
	Order []string
}

var _ FacingOverrideStore = (*MemoryFacingOverrideStore)(nil)

func (m *MemoryFacingOverrideStore) Find(code string) (*FacingOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingOverrideStore) Save(item *FacingOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingOverrideStore) Remove(code string) bool {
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

func (m *MemoryFacingOverrideStore) List() []*FacingOverride {
	out := []*FacingOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingOverrideStore() FacingOverrideStore {
	return &MemoryFacingOverrideStore{Items: map[string]*FacingOverride{}, Order: []string{}}
}

// CachedFacingOverrideStore serves reads from a short-lived cache in front of another store.
type CachedFacingOverrideStore struct {
	Inner  FacingOverrideStore
	Cache  *cache.TTLCache[*FacingOverride]
	Hits   int
	Misses int
}

var _ FacingOverrideStore = (*CachedFacingOverrideStore)(nil)

func (c *CachedFacingOverrideStore) Find(code string) (*FacingOverride, bool) {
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

func (c *CachedFacingOverrideStore) Save(item *FacingOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingOverrideStore) List() []*FacingOverride {
	return c.Inner.List()
}

func NewCachedFacingOverrideStore(inner FacingOverrideStore, ttl int, clockValue clock.Clock) FacingOverrideStore {
	return &CachedFacingOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingOverrideQuery selects facing overrides. Empty fields match all.
type FacingOverrideQuery struct {
	Source       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (f *FacingOverrideQuery) Matches(item *FacingOverride) bool {
	if f.Source != "" && text.Normalize(item.Source) != text.Normalize(f.Source) {
		return false
	}
	if item.UnitPrice < f.MinUnitPrice {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingOverrideQuery) Apply(items []*FacingOverride) []*FacingOverride {
	matched := collections.Filter(items, func(candidate *FacingOverride) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingOverrides(store FacingOverrideStore, query *FacingOverrideQuery) []*FacingOverride {
	return query.Apply(store.List())
}

// FacingOverrideModifier is one step of the facing override calculation.
type FacingOverrideModifier interface {
	Describe() string
	Adjust(item *FacingOverride, value float64) float64
}

type TieredFacingOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingOverrideModifier = (*TieredFacingOverrideAdjuster)(nil)

func (tfoa *TieredFacingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfoa.Bounds))
}

func (tfoa *TieredFacingOverrideAdjuster) Adjust(item *FacingOverride, value float64) float64 {
	for index := range len(tfoa.Bounds) {
		if value <= tfoa.Bounds[index] && index < len(tfoa.Rates) {
			return value * tfoa.Rates[index]
		}
	}
	return value
}

type SourceFacingOverrideAdjuster struct {
	Factors map[string]float64
}

var _ FacingOverrideModifier = (*SourceFacingOverrideAdjuster)(nil)

func (s *SourceFacingOverrideAdjuster) Describe() string {
	return "by source"
}

func (s *SourceFacingOverrideAdjuster) Adjust(item *FacingOverride, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFacingOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingOverrideModifier = (*FlaggedFacingOverrideAdjuster)(nil)

func (f *FlaggedFacingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingOverrideAdjuster) Adjust(item *FacingOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFacingOverrideAdjuster struct {
	Step float64
}

var _ FacingOverrideModifier = (*RoundingFacingOverrideAdjuster)(nil)

func (r *RoundingFacingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingOverrideAdjuster) Adjust(item *FacingOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentFacingOverrideAdjuster struct {
	Percent float64
}

var _ FacingOverrideModifier = (*PercentFacingOverrideAdjuster)(nil)

func (p *PercentFacingOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingOverrideAdjuster) Adjust(item *FacingOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// FacingOverrideEngine runs the facing override steps in order and keeps a trace of each.
type FacingOverrideEngine struct {
	Steps   []FacingOverrideModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingOverrideEngine) Evaluate(item *FacingOverride) float64 {
	current := item.AdjustedVolume()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingOverrideEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingOverrideEngine) EvaluateAll(items []*FacingOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFacingOverrideEngine(flagsValue *flags.Registry) *FacingOverrideEngine {
	return &FacingOverrideEngine{
		Steps: []FacingOverrideModifier{
			&TieredFacingOverrideAdjuster{
				Bounds: []float64{1153.0, 4731.0, 6605.0},
				Rates:  []float64{0.92, 1.08, 0.85},
			},
			&SourceFacingOverrideAdjuster{Factors: map[string]float64{"south": 0.78}},
			&FlaggedFacingOverrideAdjuster{Flags: flagsValue, Flag: "facing-override-capped", Percent: 7.2},
			&RoundingFacingOverrideAdjuster{Step: 0.25},
			&PercentFacingOverrideAdjuster{Percent: -21.1},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 37113.7,
	}
}

// FacingOverrideView how screens and exports show a facing override.
type FacingOverrideView struct {
	Code        string
	LabelText   string
	TaxCode     string
	StoreID     string
	MarginText  string
	Phone       string
	UnitPrice   string
	Source      string
	Title       string
	StatusLabel string
}

func ToFacingOverrideView(item *FacingOverride) *FacingOverrideView {
	return &FacingOverrideView{
		Code:        item.Code,
		LabelText:   item.Label,
		TaxCode:     item.TaxCode,
		StoreID:     text.Truncate(item.StoreID, 80),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Phone:       item.Phone,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Source:      text.Truncate(item.Source, 40),
		Title:       item.Title,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFacingOverrideViews(items []*FacingOverride) []*FacingOverrideView {
	views := []*FacingOverrideView{}
	for _, item := range items {
		views = append(views, ToFacingOverrideView(item))
	}
	return views
}

func SumFacingOverrideView(view *FacingOverrideView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedMargin + parsedUnitPrice, nil
}

// FacingOverrideCoordinator moves facing overrides through their life cycle and keeps a journal of what it
// did.
type FacingOverrideCoordinator struct {
	Store     FacingOverrideStore
	Validator *FacingOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingOverrideEngine
}

func (f *FacingOverrideCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingOverrideCoordinator) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing override %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingOverrideStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FacingOverrideCoordinator) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing override %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingOverrideStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FacingOverrideCoordinator) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing override %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingOverrideCoordinator) Sweep(cutoff int) int {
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

func NewFacingOverrideCoordinator(store FacingOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingOverrideCoordinator {
	return &FacingOverrideCoordinator{
		Store:     store,
		Validator: DefaultFacingOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingOverrideEngine(flagsValue),
	}
}

// ClassifyFacingOverride names the band a facing override score falls in.
func ClassifyFacingOverride(score float64) string {
	if score < 7.7 {
		return "high"
	}
	if score < 15.2 {
		return "minimal"
	}
	if score < 43.2 {
		return "watch"
	}
	if score < 65.3 {
		return "medium"
	}
	return "ok"
}

func FacingOverrideWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeFacingOverride runs the default retry policy against a probe that succeeds late.
func ProbeFacingOverride() int {
	policy := retry.DefaultPolicy("facing-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeFacingOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
