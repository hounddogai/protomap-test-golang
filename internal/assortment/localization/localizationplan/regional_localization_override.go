package localizationplan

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

// RegionalLocalizationOverrideStatus where a regional localization override is in its life cycle.
type RegionalLocalizationOverrideStatus string

const (
	RegionalLocalizationOverrideStatusIdle     RegionalLocalizationOverrideStatus = "idle"
	RegionalLocalizationOverrideStatusWarming  RegionalLocalizationOverrideStatus = "warming"
	RegionalLocalizationOverrideStatusReady    RegionalLocalizationOverrideStatus = "ready"
	RegionalLocalizationOverrideStatusDraining RegionalLocalizationOverrideStatus = "draining"
	RegionalLocalizationOverrideStatusStopped  RegionalLocalizationOverrideStatus = "stopped"
)

// RegionalLocalizationOverride is a regional localization override as the localization team keeps it.
type RegionalLocalizationOverride struct {
	Code      string
	Label     string
	Budget    float64
	ListPrice float64
	Weight    float64
	Status    RegionalLocalizationOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalLocalizationOverride) IsTerminal() bool {
	switch r.Status {
	case RegionalLocalizationOverrideStatusStopped:
		return true
	}
	return false
}

func (r *RegionalLocalizationOverride) CanMoveTo(next RegionalLocalizationOverrideStatus) bool {
	switch r.Status {
	case RegionalLocalizationOverrideStatusIdle:
		switch next {
		case RegionalLocalizationOverrideStatusWarming, RegionalLocalizationOverrideStatusReady:
			return true
		}
		return false
	case RegionalLocalizationOverrideStatusWarming:
		return next == RegionalLocalizationOverrideStatusDraining || next == RegionalLocalizationOverrideStatusStopped
	case RegionalLocalizationOverrideStatusReady:
		switch next {
		case RegionalLocalizationOverrideStatusDraining, RegionalLocalizationOverrideStatusStopped:
			return true
		}
		return false
	case RegionalLocalizationOverrideStatusDraining:
		switch next {
		case RegionalLocalizationOverrideStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalLocalizationOverride) MoveTo(next RegionalLocalizationOverrideStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional localization override %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalLocalizationOverride) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", r.Code, r.Label)
}

func (r *RegionalLocalizationOverride) AdjustedValue() float64 {
	return math.Round((r.Weight+r.ListPrice)*100) / 100
}

func (r *RegionalLocalizationOverride) Copy() *RegionalLocalizationOverride {
	return &RegionalLocalizationOverride{
		Code:      r.Code,
		Label:     r.Label,
		Budget:    r.Budget,
		ListPrice: r.ListPrice,
		Weight:    r.Weight,
		Status:    r.Status,
	}
}

func (r *RegionalLocalizationOverride) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalLocalizationOverride starts a regional localization override in status idle.
func NewRegionalLocalizationOverride(code string, label string) *RegionalLocalizationOverride {
	return &RegionalLocalizationOverride{
		Code:      code,
		Label:     label,
		Budget:    0.0,
		ListPrice: 0.0,
		Weight:    0.0,
		Status:    RegionalLocalizationOverrideStatusIdle,
	}
}

// RegionalLocalizationOverrideRule is a rule a regional localization override must pass. Check returns its
// problems, or none.
type RegionalLocalizationOverrideRule interface {
	Check(item *RegionalLocalizationOverride) []string
}

type RegionalLocalizationOverrideRequiredCodeRule struct {
	Message string
}

var _ RegionalLocalizationOverrideRule = (*RegionalLocalizationOverrideRequiredCodeRule)(nil)

func (r *RegionalLocalizationOverrideRequiredCodeRule) Check(item *RegionalLocalizationOverride) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalLocalizationOverrideWeightRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalLocalizationOverrideRule = (*RegionalLocalizationOverrideWeightRangeRule)(nil)

func (r *RegionalLocalizationOverrideWeightRangeRule) Check(item *RegionalLocalizationOverride) []string {
	value := item.Weight
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalLocalizationOverrideBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalLocalizationOverrideRule = (*RegionalLocalizationOverrideBudgetRangeRule)(nil)

func (r *RegionalLocalizationOverrideBudgetRangeRule) Check(item *RegionalLocalizationOverride) []string {
	value := item.Budget
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalLocalizationOverrideCodeLengthRule struct {
	MaxLength int
}

var _ RegionalLocalizationOverrideRule = (*RegionalLocalizationOverrideCodeLengthRule)(nil)

func (r *RegionalLocalizationOverrideCodeLengthRule) Check(item *RegionalLocalizationOverride) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalLocalizationOverrideListPriceRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalLocalizationOverrideRule = (*RegionalLocalizationOverrideListPriceRangeRule)(nil)

func (r *RegionalLocalizationOverrideListPriceRangeRule) Check(item *RegionalLocalizationOverride) []string {
	value := item.ListPrice
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("list price %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("list price %v is above %v", value, r.Max))
	}
	return problems
}

// RegionalLocalizationOverrideValidator runs every rule of a regional localization override.
type RegionalLocalizationOverrideValidator struct {
	Rules []RegionalLocalizationOverrideRule
}

func (r *RegionalLocalizationOverrideValidator) Validate(item *RegionalLocalizationOverride) []string {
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

func (r *RegionalLocalizationOverrideValidator) RequireValid(item *RegionalLocalizationOverride) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalLocalizationOverrideValidator) ValidateAll(items []*RegionalLocalizationOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalLocalizationOverrideValidator() *RegionalLocalizationOverrideValidator {
	return &RegionalLocalizationOverrideValidator{
		Rules: []RegionalLocalizationOverrideRule{
			&RegionalLocalizationOverrideRequiredCodeRule{
				Message: "regional localization override needs this field",
			},
			&RegionalLocalizationOverrideWeightRangeRule{Min: 1.1, Max: 4611.2},
			&RegionalLocalizationOverrideBudgetRangeRule{Min: 6.2, Max: 2061.0},
			&RegionalLocalizationOverrideCodeLengthRule{MaxLength: 16},
			&RegionalLocalizationOverrideListPriceRangeRule{Min: 9.2, Max: 4243.9},
		},
	}
}

// RegionalLocalizationOverrideStore keeps regional localization overrides by code.
type RegionalLocalizationOverrideStore interface {
	Find(code string) (*RegionalLocalizationOverride, bool)
	Save(item *RegionalLocalizationOverride)
	Remove(code string) bool
	List() []*RegionalLocalizationOverride
}

// MemoryRegionalLocalizationOverrideStore keeps records in memory, in the order they were first saved.
type MemoryRegionalLocalizationOverrideStore struct {
	Items map[string]*RegionalLocalizationOverride
	Order []string
}

var _ RegionalLocalizationOverrideStore = (*MemoryRegionalLocalizationOverrideStore)(nil)

func (m *MemoryRegionalLocalizationOverrideStore) Find(code string) (*RegionalLocalizationOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalLocalizationOverrideStore) Save(item *RegionalLocalizationOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalLocalizationOverrideStore) Remove(code string) bool {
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

func (m *MemoryRegionalLocalizationOverrideStore) List() []*RegionalLocalizationOverride {
	out := []*RegionalLocalizationOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalLocalizationOverrideStore() RegionalLocalizationOverrideStore {
	return &MemoryRegionalLocalizationOverrideStore{
		Items: map[string]*RegionalLocalizationOverride{},
		Order: []string{},
	}
}

// CachedRegionalLocalizationOverrideStore serves reads from a short-lived cache in front of another store.
type CachedRegionalLocalizationOverrideStore struct {
	Inner  RegionalLocalizationOverrideStore
	Cache  *cache.TTLCache[*RegionalLocalizationOverride]
	Hits   int
	Misses int
}

var _ RegionalLocalizationOverrideStore = (*CachedRegionalLocalizationOverrideStore)(nil)

func (c *CachedRegionalLocalizationOverrideStore) Find(code string) (*RegionalLocalizationOverride, bool) {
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

func (c *CachedRegionalLocalizationOverrideStore) Save(item *RegionalLocalizationOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalLocalizationOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalLocalizationOverrideStore) List() []*RegionalLocalizationOverride {
	return c.Inner.List()
}

func NewCachedRegionalLocalizationOverrideStore(inner RegionalLocalizationOverrideStore, ttl int, clockValue clock.Clock) RegionalLocalizationOverrideStore {
	return &CachedRegionalLocalizationOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalLocalizationOverride](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalLocalizationOverrideQuery selects regional localization overrides. Empty fields match all.
type RegionalLocalizationOverrideQuery struct {
	Label     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (r *RegionalLocalizationOverrideQuery) Matches(item *RegionalLocalizationOverride) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Weight < r.MinWeight {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalLocalizationOverrideQuery) Apply(items []*RegionalLocalizationOverride) []*RegionalLocalizationOverride {
	matched := collections.Filter(items, func(candidate *RegionalLocalizationOverride) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalLocalizationOverrides(store RegionalLocalizationOverrideStore, query *RegionalLocalizationOverrideQuery) []*RegionalLocalizationOverride {
	return query.Apply(store.List())
}

// RegionalLocalizationOverrideFactor is one step of the regional localization override calculation.
type RegionalLocalizationOverrideFactor interface {
	Describe() string
	Adjust(item *RegionalLocalizationOverride, value float64) float64
}

type LabelRegionalLocalizationOverrideAdjuster struct {
	Factors map[string]float64
}

var _ RegionalLocalizationOverrideFactor = (*LabelRegionalLocalizationOverrideAdjuster)(nil)

func (l *LabelRegionalLocalizationOverrideAdjuster) Describe() string {
	return "by label"
}

func (l *LabelRegionalLocalizationOverrideAdjuster) Adjust(item *RegionalLocalizationOverride, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapRegionalLocalizationOverrideAdjuster struct {
	Cap float64
}

var _ RegionalLocalizationOverrideFactor = (*CapRegionalLocalizationOverrideAdjuster)(nil)

func (c *CapRegionalLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalLocalizationOverrideAdjuster) Adjust(item *RegionalLocalizationOverride, value float64) float64 {
	return min(value, c.Cap)
}

type PercentRegionalLocalizationOverrideAdjuster struct {
	Percent float64
}

var _ RegionalLocalizationOverrideFactor = (*PercentRegionalLocalizationOverrideAdjuster)(nil)

func (p *PercentRegionalLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalLocalizationOverrideAdjuster) Adjust(item *RegionalLocalizationOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RegionalLocalizationOverrideListPriceOffsetAdjuster struct {
	Weight float64
}

var _ RegionalLocalizationOverrideFactor = (*RegionalLocalizationOverrideListPriceOffsetAdjuster)(nil)

func (r *RegionalLocalizationOverrideListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", r.Weight)
}

func (r *RegionalLocalizationOverrideListPriceOffsetAdjuster) Adjust(item *RegionalLocalizationOverride, value float64) float64 {
	return value + item.ListPrice*r.Weight
}

type FlaggedRegionalLocalizationOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalLocalizationOverrideFactor = (*FlaggedRegionalLocalizationOverrideAdjuster)(nil)

func (f *FlaggedRegionalLocalizationOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalLocalizationOverrideAdjuster) Adjust(item *RegionalLocalizationOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalLocalizationOverrideEngine runs the regional localization override steps in order and keeps a trace
// of each.
type RegionalLocalizationOverrideEngine struct {
	Steps   []RegionalLocalizationOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalLocalizationOverrideEngine) Run(item *RegionalLocalizationOverride) float64 {
	current := item.AdjustedValue()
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

func (r *RegionalLocalizationOverrideEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalLocalizationOverrideEngine) EvaluateAll(items []*RegionalLocalizationOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalLocalizationOverrideEngine(flagsValue *flags.Registry) *RegionalLocalizationOverrideEngine {
	return &RegionalLocalizationOverrideEngine{
		Steps: []RegionalLocalizationOverrideFactor{
			&LabelRegionalLocalizationOverrideAdjuster{
				Factors: map[string]float64{"online": 1.22, "north": 1.15},
			},
			&CapRegionalLocalizationOverrideAdjuster{Cap: 12187.0},
			&PercentRegionalLocalizationOverrideAdjuster{Percent: 4.9},
			&RegionalLocalizationOverrideListPriceOffsetAdjuster{Weight: 1.45},
			&FlaggedRegionalLocalizationOverrideAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-localization-override-rolling",
				Percent: 2.5,
			},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 43626.9,
	}
}

// RegionalLocalizationOverrideView how screens and exports show a regional localization override.
type RegionalLocalizationOverrideView struct {
	CodeText      string
	LabelText     string
	BudgetText    string
	ListPriceText string
	Weight        string
	StatusLabel   string
}

func ToRegionalLocalizationOverrideView(item *RegionalLocalizationOverride) *RegionalLocalizationOverrideView {
	return &RegionalLocalizationOverrideView{
		CodeText:      item.Code,
		LabelText:     item.Label,
		BudgetText:    strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ListPriceText: strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		Weight:        strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalLocalizationOverrideViews(items []*RegionalLocalizationOverride) []*RegionalLocalizationOverrideView {
	views := []*RegionalLocalizationOverrideView{}
	for _, item := range items {
		views = append(views, ToRegionalLocalizationOverrideView(item))
	}
	return views
}

func SumRegionalLocalizationOverrideView(view *RegionalLocalizationOverrideView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.BudgetText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedListPrice, err := strconv.ParseFloat(view.ListPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedBudget + parsedListPrice + parsedWeight, nil
}

// RegionalLocalizationOverrideManager moves regional localization overrides through their life cycle and
// keeps a journal of what it did.
type RegionalLocalizationOverrideManager struct {
	Store     RegionalLocalizationOverrideStore
	Validator *RegionalLocalizationOverrideValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalLocalizationOverrideEngine
}

func (r *RegionalLocalizationOverrideManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalLocalizationOverrideManager) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional localization override %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalLocalizationOverrideStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RegionalLocalizationOverrideManager) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional localization override %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalLocalizationOverrideStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RegionalLocalizationOverrideManager) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional localization override %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalLocalizationOverrideManager) Scan(cutoff int) int {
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

func NewRegionalLocalizationOverrideManager(store RegionalLocalizationOverrideStore, clockValue clock.Clock, flagsValue *flags.Registry) *RegionalLocalizationOverrideManager {
	return &RegionalLocalizationOverrideManager{
		Store:     store,
		Validator: DefaultRegionalLocalizationOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalLocalizationOverrideEngine(flagsValue),
	}
}

func RegionalLocalizationOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// RegionalLocalizationOverrideBudgetFit counts how many amounts fit in a budget of 47112.0, in order.
func RegionalLocalizationOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 47112.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalLocalizationOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeRegionalLocalizationOverride runs the default retry policy against a probe that succeeds late.
func ProbeRegionalLocalizationOverride() int {
	policy := retry.DefaultPolicy("regional-localization-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
