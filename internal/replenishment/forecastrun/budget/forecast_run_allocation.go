package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ForecastRunAllocationStatus where a forecast run allocation is in its life cycle.
type ForecastRunAllocationStatus string

const (
	ForecastRunAllocationStatusDraft     ForecastRunAllocationStatus = "draft"
	ForecastRunAllocationStatusPending   ForecastRunAllocationStatus = "pending"
	ForecastRunAllocationStatusActive    ForecastRunAllocationStatus = "active"
	ForecastRunAllocationStatusSuspended ForecastRunAllocationStatus = "suspended"
	ForecastRunAllocationStatusClosed    ForecastRunAllocationStatus = "closed"
)

// ForecastRunAllocation is a forecast run allocation as the forecast run team keeps it.
type ForecastRunAllocation struct {
	Code        string
	Name        string
	Retries     int
	ShelfCode   string
	Attempts    int
	ExternalRef string
	UnitPrice   float64
	Locale      string
	Status      ForecastRunAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *ForecastRunAllocation) IsTerminal() bool {
	switch f.Status {
	case ForecastRunAllocationStatusClosed:
		return true
	}
	return false
}

func (f *ForecastRunAllocation) CanMoveTo(next ForecastRunAllocationStatus) bool {
	switch f.Status {
	case ForecastRunAllocationStatusDraft:
		switch next {
		case ForecastRunAllocationStatusActive:
			return true
		}
		return false
	case ForecastRunAllocationStatusPending:
		switch next {
		case ForecastRunAllocationStatusActive, ForecastRunAllocationStatusClosed:
			return true
		}
		return false
	case ForecastRunAllocationStatusActive:
		return next == ForecastRunAllocationStatusSuspended
	case ForecastRunAllocationStatusSuspended:
		switch next {
		case ForecastRunAllocationStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (f *ForecastRunAllocation) MoveTo(next ForecastRunAllocationStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("forecast run allocation %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *ForecastRunAllocation) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Name)
}

func (f *ForecastRunAllocation) WeightedLoad() float64 {
	return math.Round((f.UnitPrice-float64(f.Attempts))*100) / 100
}

func (f *ForecastRunAllocation) Copy() *ForecastRunAllocation {
	return &ForecastRunAllocation{
		Code:        f.Code,
		Name:        f.Name,
		Retries:     f.Retries,
		ShelfCode:   f.ShelfCode,
		Attempts:    f.Attempts,
		ExternalRef: f.ExternalRef,
		UnitPrice:   f.UnitPrice,
		Locale:      f.Locale,
		Status:      f.Status,
	}
}

func (f *ForecastRunAllocation) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewForecastRunAllocation starts a forecast run allocation in status draft.
func NewForecastRunAllocation(code string, name string) *ForecastRunAllocation {
	return &ForecastRunAllocation{
		Code:        code,
		Name:        name,
		Retries:     0,
		ShelfCode:   "",
		Attempts:    0,
		ExternalRef: "",
		UnitPrice:   0.0,
		Locale:      "",
		Status:      ForecastRunAllocationStatusDraft,
	}
}

// ForecastRunAllocationRule is a rule a forecast run allocation must pass. Check returns its problems, or
// none.
type ForecastRunAllocationRule interface {
	Check(item *ForecastRunAllocation) []string
}

type ForecastRunAllocationCodeLengthRule struct {
	MaxLength int
}

var _ ForecastRunAllocationRule = (*ForecastRunAllocationCodeLengthRule)(nil)

func (f *ForecastRunAllocationCodeLengthRule) Check(item *ForecastRunAllocation) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type ForecastRunAllocationUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ ForecastRunAllocationRule = (*ForecastRunAllocationUnitPriceRangeRule)(nil)

func (f *ForecastRunAllocationUnitPriceRangeRule) Check(item *ForecastRunAllocation) []string {
	value := item.UnitPrice
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type ForecastRunAllocationCodePrefixRule struct {
	Prefix string
}

var _ ForecastRunAllocationRule = (*ForecastRunAllocationCodePrefixRule)(nil)

func (f *ForecastRunAllocationCodePrefixRule) Check(item *ForecastRunAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type ForecastRunAllocationAllowedShelfCodeRule struct {
	Allowed []string
}

var _ ForecastRunAllocationRule = (*ForecastRunAllocationAllowedShelfCodeRule)(nil)

func (f *ForecastRunAllocationAllowedShelfCodeRule) Check(item *ForecastRunAllocation) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is duplicated", item.ShelfCode)}
	}
	return []string{}
}

// ForecastRunAllocationValidator runs every rule of a forecast run allocation.
type ForecastRunAllocationValidator struct {
	Rules []ForecastRunAllocationRule
}

func (f *ForecastRunAllocationValidator) Validate(item *ForecastRunAllocation) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *ForecastRunAllocationValidator) RequireValid(item *ForecastRunAllocation) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *ForecastRunAllocationValidator) ValidateAll(items []*ForecastRunAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultForecastRunAllocationValidator() *ForecastRunAllocationValidator {
	return &ForecastRunAllocationValidator{
		Rules: []ForecastRunAllocationRule{
			&ForecastRunAllocationCodeLengthRule{MaxLength: 255},
			&ForecastRunAllocationUnitPriceRangeRule{Min: 2.7, Max: 2627.9},
			&ForecastRunAllocationCodePrefixRule{Prefix: "ACM"},
			&ForecastRunAllocationAllowedShelfCodeRule{Allowed: []string{"seasonal", "weighted"}},
		},
	}
}

// ForecastRunAllocationStore keeps forecast run allocations by code.
type ForecastRunAllocationStore interface {
	Find(code string) (*ForecastRunAllocation, bool)
	Save(item *ForecastRunAllocation)
	Remove(code string) bool
	List() []*ForecastRunAllocation
}

// MemoryForecastRunAllocationStore keeps records in memory, in the order they were first saved.
type MemoryForecastRunAllocationStore struct {
	Items map[string]*ForecastRunAllocation
	Order []string
}

var _ ForecastRunAllocationStore = (*MemoryForecastRunAllocationStore)(nil)

func (m *MemoryForecastRunAllocationStore) Find(code string) (*ForecastRunAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryForecastRunAllocationStore) Save(item *ForecastRunAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryForecastRunAllocationStore) Remove(code string) bool {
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

func (m *MemoryForecastRunAllocationStore) List() []*ForecastRunAllocation {
	out := []*ForecastRunAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryForecastRunAllocationStore() ForecastRunAllocationStore {
	return &MemoryForecastRunAllocationStore{Items: map[string]*ForecastRunAllocation{}, Order: []string{}}
}

// CachedForecastRunAllocationStore serves reads from a short-lived cache in front of another store.
type CachedForecastRunAllocationStore struct {
	Inner  ForecastRunAllocationStore
	Cache  *cache.TTLCache[*ForecastRunAllocation]
	Hits   int
	Misses int
}

var _ ForecastRunAllocationStore = (*CachedForecastRunAllocationStore)(nil)

func (c *CachedForecastRunAllocationStore) Find(code string) (*ForecastRunAllocation, bool) {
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

func (c *CachedForecastRunAllocationStore) Save(item *ForecastRunAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedForecastRunAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedForecastRunAllocationStore) List() []*ForecastRunAllocation {
	return c.Inner.List()
}

func NewCachedForecastRunAllocationStore(inner ForecastRunAllocationStore, ttl int, clockValue clock.Clock) ForecastRunAllocationStore {
	return &CachedForecastRunAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ForecastRunAllocation](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ForecastRunAllocationQuery selects forecast run allocations. Empty fields match all.
type ForecastRunAllocationQuery struct {
	Locale       string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (f *ForecastRunAllocationQuery) Matches(item *ForecastRunAllocation) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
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

func (f *ForecastRunAllocationQuery) Apply(items []*ForecastRunAllocation) []*ForecastRunAllocation {
	matched := collections.Filter(items, func(candidate *ForecastRunAllocation) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindForecastRunAllocations(store ForecastRunAllocationStore, query *ForecastRunAllocationQuery) []*ForecastRunAllocation {
	return query.Apply(store.List())
}

// ForecastRunAllocationFactor is one step of the forecast run allocation calculation.
type ForecastRunAllocationFactor interface {
	Describe() string
	Adjust(item *ForecastRunAllocation, value float64) float64
}

type ForecastRunAllocationRetriesOffsetAdjuster struct {
	Weight float64
}

var _ ForecastRunAllocationFactor = (*ForecastRunAllocationRetriesOffsetAdjuster)(nil)

func (f *ForecastRunAllocationRetriesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus retries times %v", f.Weight)
}

func (f *ForecastRunAllocationRetriesOffsetAdjuster) Adjust(item *ForecastRunAllocation, value float64) float64 {
	return value + float64(item.Retries)*f.Weight
}

type FlaggedForecastRunAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ForecastRunAllocationFactor = (*FlaggedForecastRunAllocationAdjuster)(nil)

func (f *FlaggedForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedForecastRunAllocationAdjuster) Adjust(item *ForecastRunAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentForecastRunAllocationAdjuster struct {
	Percent float64
}

var _ ForecastRunAllocationFactor = (*PercentForecastRunAllocationAdjuster)(nil)

func (p *PercentForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentForecastRunAllocationAdjuster) Adjust(item *ForecastRunAllocation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumForecastRunAllocationAdjuster struct {
	Minimum float64
}

var _ ForecastRunAllocationFactor = (*MinimumForecastRunAllocationAdjuster)(nil)

func (m *MinimumForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumForecastRunAllocationAdjuster) Adjust(item *ForecastRunAllocation, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredForecastRunAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ForecastRunAllocationFactor = (*TieredForecastRunAllocationAdjuster)(nil)

func (tfraa *TieredForecastRunAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfraa.Bounds))
}

func (tfraa *TieredForecastRunAllocationAdjuster) Adjust(item *ForecastRunAllocation, value float64) float64 {
	for index := range len(tfraa.Bounds) {
		if value <= tfraa.Bounds[index] && index < len(tfraa.Rates) {
			return value * tfraa.Rates[index]
		}
	}
	return value
}

// ForecastRunAllocationEngine runs the forecast run allocation steps in order and keeps a trace of each.
type ForecastRunAllocationEngine struct {
	Steps   []ForecastRunAllocationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *ForecastRunAllocationEngine) Run(item *ForecastRunAllocation) float64 {
	current := item.WeightedLoad()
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

func (f *ForecastRunAllocationEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *ForecastRunAllocationEngine) EvaluateAll(items []*ForecastRunAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Run(item)
	}
	return results
}

func DefaultForecastRunAllocationEngine(flagsValue *flags.Registry) *ForecastRunAllocationEngine {
	return &ForecastRunAllocationEngine{
		Steps: []ForecastRunAllocationFactor{
			&ForecastRunAllocationRetriesOffsetAdjuster{Weight: 1.6},
			&FlaggedForecastRunAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "forecast-run-allocation-seasonal",
				Percent: 2.7,
			},
			&PercentForecastRunAllocationAdjuster{Percent: 12.3},
			&MinimumForecastRunAllocationAdjuster{Minimum: 14.9},
			&TieredForecastRunAllocationAdjuster{Bounds: []float64{464.0, 2331.0}, Rates: []float64{0.9, 1.14}},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 57529.5,
	}
}

// ForecastRunAllocationView how screens and exports show a forecast run allocation.
type ForecastRunAllocationView struct {
	Code        string
	NameText    string
	Retries     string
	ShelfCode   string
	Attempts    string
	ExternalRef string
	UnitPrice   string
	Locale      string
	StatusLabel string
}

func ToForecastRunAllocationView(item *ForecastRunAllocation) *ForecastRunAllocationView {
	return &ForecastRunAllocationView{
		Code:        item.Code,
		NameText:    item.Name,
		Retries:     strconv.Itoa(item.Retries),
		ShelfCode:   item.ShelfCode,
		Attempts:    strconv.Itoa(item.Attempts),
		ExternalRef: item.ExternalRef,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Locale:      item.Locale,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToForecastRunAllocationViews(items []*ForecastRunAllocation) []*ForecastRunAllocationView {
	views := []*ForecastRunAllocationView{}
	for _, item := range items {
		views = append(views, ToForecastRunAllocationView(item))
	}
	return views
}

func SumForecastRunAllocationView(view *ForecastRunAllocationView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedRetries) + float64(parsedAttempts) + parsedUnitPrice, nil
}

// ForecastRunAllocationService moves forecast run allocations through their life cycle and keeps a journal of
// what it did.
type ForecastRunAllocationService struct {
	Store     ForecastRunAllocationStore
	Validator *ForecastRunAllocationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ForecastRunAllocationEngine
}

func (f *ForecastRunAllocationService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *ForecastRunAllocationService) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run allocation %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ForecastRunAllocationStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (f *ForecastRunAllocationService) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("forecast run allocation %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ForecastRunAllocationStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (f *ForecastRunAllocationService) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("forecast run allocation %v not found", code)
	}
	result := f.Engine.Run(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *ForecastRunAllocationService) Scan(cutoff int) int {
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

func NewForecastRunAllocationService(store ForecastRunAllocationStore, clockValue clock.Clock, flagsValue *flags.Registry) *ForecastRunAllocationService {
	return &ForecastRunAllocationService{
		Store:     store,
		Validator: DefaultForecastRunAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultForecastRunAllocationEngine(flagsValue),
	}
}

// NormalizeForecastRunAllocationCode puts a forecast run allocation code in its canonical FRA- form.
func NormalizeForecastRunAllocationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FRA-") {
		return clean
	}
	return fmt.Sprintf("FRA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyForecastRunAllocation names the band a forecast run allocation score falls in.
func ClassifyForecastRunAllocation(score float64) string {
	if score < 8.8 {
		return "low"
	}
	if score < 26.0 {
		return "critical"
	}
	if score < 64.9 {
		return "ok"
	}
	if score < 72.6 {
		return "high"
	}
	return "medium"
}

func ForecastRunAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.87
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
