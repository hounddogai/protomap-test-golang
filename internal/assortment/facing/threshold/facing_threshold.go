// Package threshold holds the facing threshold records of assortment's facing work, and the rules, stores,
// and calculations around them.
package threshold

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

// FacingThresholdStatus where a facing threshold is in its life cycle.
type FacingThresholdStatus string

const (
	FacingThresholdStatusRequested FacingThresholdStatus = "requested"
	FacingThresholdStatusGranted   FacingThresholdStatus = "granted"
	FacingThresholdStatusRevoked   FacingThresholdStatus = "revoked"
	FacingThresholdStatusExpired   FacingThresholdStatus = "expired"
)

// FacingThreshold is a facing threshold. Its code is unique within a tenant.
type FacingThreshold struct {
	Code      string
	Title     string
	Budget    float64
	BatchSize int
	Cost      float64
	Attempts  int
	Segment   string
	Version   int
	VendorID  string
	PromoCode string
	Status    FacingThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingThreshold) IsTerminal() bool {
	switch f.Status {
	case FacingThresholdStatusExpired:
		return true
	}
	return false
}

func (f *FacingThreshold) CanMoveTo(next FacingThresholdStatus) bool {
	switch f.Status {
	case FacingThresholdStatusRequested:
		return next == FacingThresholdStatusGranted || next == FacingThresholdStatusRevoked
	case FacingThresholdStatusGranted:
		return next == FacingThresholdStatusRevoked || next == FacingThresholdStatusExpired
	case FacingThresholdStatusRevoked:
		switch next {
		case FacingThresholdStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FacingThreshold) MoveTo(next FacingThresholdStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing threshold %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FacingThreshold) Label() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Title)
}

func (f *FacingThreshold) EffectiveTotal() float64 {
	return math.Round((float64(f.BatchSize)-f.Cost)*100) / 100
}

func (f *FacingThreshold) Copy() *FacingThreshold {
	return &FacingThreshold{
		Code:      f.Code,
		Title:     f.Title,
		Budget:    f.Budget,
		BatchSize: f.BatchSize,
		Cost:      f.Cost,
		Attempts:  f.Attempts,
		Segment:   f.Segment,
		Version:   f.Version,
		VendorID:  f.VendorID,
		PromoCode: f.PromoCode,
		Status:    f.Status,
	}
}

func (f *FacingThreshold) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFacingThreshold starts a facing threshold in status requested.
func NewFacingThreshold(code string, title string) *FacingThreshold {
	return &FacingThreshold{
		Code:      code,
		Title:     title,
		Budget:    0.0,
		BatchSize: 0,
		Cost:      0.0,
		Attempts:  0,
		Segment:   "",
		Version:   0,
		VendorID:  "",
		PromoCode: "",
		Status:    FacingThresholdStatusRequested,
	}
}

// FacingThresholdRule is a rule a facing threshold must pass. Check returns its problems, or none.
type FacingThresholdRule interface {
	Check(item *FacingThreshold) []string
}

type FacingThresholdRequiredSegmentRule struct {
	Message string
}

var _ FacingThresholdRule = (*FacingThresholdRequiredSegmentRule)(nil)

func (f *FacingThresholdRequiredSegmentRule) Check(item *FacingThreshold) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingThresholdTitleLengthRule struct {
	MaxLength int
}

var _ FacingThresholdRule = (*FacingThresholdTitleLengthRule)(nil)

func (f *FacingThresholdTitleLengthRule) Check(item *FacingThreshold) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingThresholdBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ FacingThresholdRule = (*FacingThresholdBatchSizeRangeRule)(nil)

func (f *FacingThresholdBatchSizeRangeRule) Check(item *FacingThreshold) []string {
	value := item.BatchSize
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, f.Max))
	}
	return problems
}

type FacingThresholdCostRangeRule struct {
	Min float64
	Max float64
}

var _ FacingThresholdRule = (*FacingThresholdCostRangeRule)(nil)

func (f *FacingThresholdCostRangeRule) Check(item *FacingThreshold) []string {
	value := item.Cost
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, f.Max))
	}
	return problems
}

// FacingThresholdValidator runs every rule of a facing threshold.
type FacingThresholdValidator struct {
	Rules []FacingThresholdRule
}

func (f *FacingThresholdValidator) Validate(item *FacingThreshold) []string {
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

func (f *FacingThresholdValidator) RequireValid(item *FacingThreshold) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingThresholdValidator) ValidateAll(items []*FacingThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingThresholdValidator() *FacingThresholdValidator {
	return &FacingThresholdValidator{
		Rules: []FacingThresholdRule{
			&FacingThresholdRequiredSegmentRule{Message: "facing threshold needs an entry"},
			&FacingThresholdTitleLengthRule{MaxLength: 86400},
			&FacingThresholdBatchSizeRangeRule{Min: 16, Max: 1000},
			&FacingThresholdCostRangeRule{Min: 9.5, Max: 2967.8},
		},
	}
}

// FacingThresholdStore keeps facing thresholds by code.
type FacingThresholdStore interface {
	Find(code string) (*FacingThreshold, bool)
	Save(item *FacingThreshold)
	Remove(code string) bool
	List() []*FacingThreshold
}

// MemoryFacingThresholdStore keeps records in memory, in the order they were first saved.
type MemoryFacingThresholdStore struct {
	Items map[string]*FacingThreshold
	Order []string
}

var _ FacingThresholdStore = (*MemoryFacingThresholdStore)(nil)

func (m *MemoryFacingThresholdStore) Find(code string) (*FacingThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingThresholdStore) Save(item *FacingThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingThresholdStore) Remove(code string) bool {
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

func (m *MemoryFacingThresholdStore) List() []*FacingThreshold {
	out := []*FacingThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingThresholdStore() FacingThresholdStore {
	return &MemoryFacingThresholdStore{Items: map[string]*FacingThreshold{}, Order: []string{}}
}

// CachedFacingThresholdStore serves reads from a short-lived cache in front of another store.
type CachedFacingThresholdStore struct {
	Inner  FacingThresholdStore
	Cache  *cache.TTLCache[*FacingThreshold]
	Hits   int
	Misses int
}

var _ FacingThresholdStore = (*CachedFacingThresholdStore)(nil)

func (c *CachedFacingThresholdStore) Find(code string) (*FacingThreshold, bool) {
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

func (c *CachedFacingThresholdStore) Save(item *FacingThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingThresholdStore) List() []*FacingThreshold {
	return c.Inner.List()
}

func NewCachedFacingThresholdStore(inner FacingThresholdStore, ttl int, clockValue clock.Clock) FacingThresholdStore {
	return &CachedFacingThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingThresholdQuery selects facing thresholds. Empty fields match all.
type FacingThresholdQuery struct {
	Segment     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (f *FacingThresholdQuery) Matches(item *FacingThreshold) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Attempts < f.MinAttempts {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingThresholdQuery) Apply(items []*FacingThreshold) []*FacingThreshold {
	matched := collections.Filter(items, func(candidate *FacingThreshold) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingThresholds(store FacingThresholdStore, query *FacingThresholdQuery) []*FacingThreshold {
	return query.Apply(store.List())
}

// FacingThresholdFactor is one step of the facing threshold calculation.
type FacingThresholdFactor interface {
	Describe() string
	Adjust(item *FacingThreshold, value float64) float64
}

type CapFacingThresholdAdjuster struct {
	Cap float64
}

var _ FacingThresholdFactor = (*CapFacingThresholdAdjuster)(nil)

func (c *CapFacingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFacingThresholdAdjuster) Adjust(item *FacingThreshold, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumFacingThresholdAdjuster struct {
	Minimum float64
}

var _ FacingThresholdFactor = (*MinimumFacingThresholdAdjuster)(nil)

func (m *MinimumFacingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingThresholdAdjuster) Adjust(item *FacingThreshold, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingFacingThresholdAdjuster struct {
	Step float64
}

var _ FacingThresholdFactor = (*RoundingFacingThresholdAdjuster)(nil)

func (r *RoundingFacingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingThresholdAdjuster) Adjust(item *FacingThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentFacingThresholdAdjuster struct {
	Percent float64
}

var _ FacingThresholdFactor = (*PercentFacingThresholdAdjuster)(nil)

func (p *PercentFacingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFacingThresholdAdjuster) Adjust(item *FacingThreshold, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedFacingThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FacingThresholdFactor = (*FlaggedFacingThresholdAdjuster)(nil)

func (f *FlaggedFacingThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFacingThresholdAdjuster) Adjust(item *FacingThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentFacingThresholdAdjuster struct {
	Factors map[string]float64
}

var _ FacingThresholdFactor = (*SegmentFacingThresholdAdjuster)(nil)

func (s *SegmentFacingThresholdAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentFacingThresholdAdjuster) Adjust(item *FacingThreshold, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FacingThresholdEngine runs the facing threshold steps in order and keeps a trace of each.
type FacingThresholdEngine struct {
	Steps   []FacingThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingThresholdEngine) Compute(item *FacingThreshold) float64 {
	current := item.EffectiveTotal()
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

func (f *FacingThresholdEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingThresholdEngine) EvaluateAll(items []*FacingThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFacingThresholdEngine(flagsValue *flags.Registry) *FacingThresholdEngine {
	return &FacingThresholdEngine{
		Steps: []FacingThresholdFactor{
			&CapFacingThresholdAdjuster{Cap: 9179.0},
			&MinimumFacingThresholdAdjuster{Minimum: 47.1},
			&RoundingFacingThresholdAdjuster{Step: 0.1},
			&PercentFacingThresholdAdjuster{Percent: 1.8},
			&FlaggedFacingThresholdAdjuster{Flags: flagsValue, Flag: "facing-threshold-default", Percent: -5.2},
			&SegmentFacingThresholdAdjuster{Factors: map[string]float64{"online": 0.81}},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 91725.7,
	}
}

// FacingThresholdView how screens and exports show a facing threshold.
type FacingThresholdView struct {
	Code         string
	Title        string
	Budget       string
	BatchSize    string
	CostText     string
	Attempts     string
	Segment      string
	Version      string
	VendorIDText string
	PromoCode    string
	StatusLabel  string
}

func ToFacingThresholdView(item *FacingThreshold) *FacingThresholdView {
	return &FacingThresholdView{
		Code:         text.Truncate(item.Code, 40),
		Title:        item.Title,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		CostText:     strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		Segment:      text.Truncate(item.Segment, 120),
		Version:      strconv.Itoa(item.Version),
		VendorIDText: item.VendorID,
		PromoCode:    item.PromoCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFacingThresholdViews(items []*FacingThreshold) []*FacingThresholdView {
	views := []*FacingThresholdView{}
	for _, item := range items {
		views = append(views, ToFacingThresholdView(item))
	}
	return views
}

func SumFacingThresholdView(view *FacingThresholdView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedBudget + float64(parsedBatchSize) + parsedCost, nil
}

// FacingThresholdWorkflow moves facing thresholds through their life cycle and keeps a journal of what it
// did.
type FacingThresholdWorkflow struct {
	Store     FacingThresholdStore
	Validator *FacingThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingThresholdEngine
}

func (f *FacingThresholdWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingThresholdWorkflow) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing threshold %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingThresholdStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FacingThresholdWorkflow) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing threshold %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingThresholdStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FacingThresholdWorkflow) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing threshold %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingThresholdWorkflow) Sweep(cutoff int) int {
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

func NewFacingThresholdWorkflow(store FacingThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *FacingThresholdWorkflow {
	return &FacingThresholdWorkflow{
		Store:     store,
		Validator: DefaultFacingThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingThresholdEngine(flagsValue),
	}
}

// NormalizeFacingThresholdCode puts a facing threshold code in its canonical FT- form.
func NormalizeFacingThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FT-") {
		return clean
	}
	return fmt.Sprintf("FT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFacingThreshold runs the default retry policy against a probe that succeeds late.
func ProbeFacingThreshold() int {
	policy := retry.DefaultPolicy("facing-threshold")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
