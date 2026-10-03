package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeAgreementStatus where a fee agreement is in its life cycle.
type FeeAgreementStatus string

const (
	FeeAgreementStatusRequested FeeAgreementStatus = "requested"
	FeeAgreementStatusGranted   FeeAgreementStatus = "granted"
	FeeAgreementStatusRevoked   FeeAgreementStatus = "revoked"
	FeeAgreementStatusExpired   FeeAgreementStatus = "expired"
)

// FeeAgreement is a fee agreement as the fee team keeps it.
type FeeAgreement struct {
	Code        string
	Name        string
	ExternalRef string
	Cost        float64
	Segment     string
	Maximum     float64
	TaxCode     string
	Pinned      bool
	Archived    bool
	Status      FeeAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeAgreement) IsTerminal() bool {
	switch f.Status {
	case FeeAgreementStatusExpired:
		return true
	}
	return false
}

func (f *FeeAgreement) CanMoveTo(next FeeAgreementStatus) bool {
	switch f.Status {
	case FeeAgreementStatusRequested:
		switch next {
		case FeeAgreementStatusExpired:
			return true
		}
		return false
	case FeeAgreementStatusGranted:
		return next == FeeAgreementStatusRevoked
	case FeeAgreementStatusRevoked:
		return next == FeeAgreementStatusExpired
	}
	return false
}

func (f *FeeAgreement) MoveTo(next FeeAgreementStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee agreement %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeAgreement) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FeeAgreement) EffectiveLoad() float64 {
	return math.Round(f.Cost*f.Maximum*100) / 100
}

func (f *FeeAgreement) Copy() *FeeAgreement {
	return &FeeAgreement{
		Code:        f.Code,
		Name:        f.Name,
		ExternalRef: f.ExternalRef,
		Cost:        f.Cost,
		Segment:     f.Segment,
		Maximum:     f.Maximum,
		TaxCode:     f.TaxCode,
		Pinned:      f.Pinned,
		Archived:    f.Archived,
		Status:      f.Status,
	}
}

func (f *FeeAgreement) GroupKey() string {
	return text.Normalize(f.Segment)
}

// NewFeeAgreement starts a fee agreement in status requested.
func NewFeeAgreement(code string, name string) *FeeAgreement {
	return &FeeAgreement{
		Code:        code,
		Name:        name,
		ExternalRef: "",
		Cost:        0.0,
		Segment:     "",
		Maximum:     0.0,
		TaxCode:     "",
		Pinned:      false,
		Archived:    false,
		Status:      FeeAgreementStatusRequested,
	}
}

// FeeAgreementRule is a rule a fee agreement must pass. Check returns its problems, or none.
type FeeAgreementRule interface {
	Check(item *FeeAgreement) []string
}

type FeeAgreementRequiredNameRule struct {
	Message string
}

var _ FeeAgreementRule = (*FeeAgreementRequiredNameRule)(nil)

func (f *FeeAgreementRequiredNameRule) Check(item *FeeAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeAgreementRequiredSegmentRule struct {
	Message string
}

var _ FeeAgreementRule = (*FeeAgreementRequiredSegmentRule)(nil)

func (f *FeeAgreementRequiredSegmentRule) Check(item *FeeAgreement) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeAgreementRequiredCodeRule struct {
	Message string
}

var _ FeeAgreementRule = (*FeeAgreementRequiredCodeRule)(nil)

func (f *FeeAgreementRequiredCodeRule) Check(item *FeeAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeAgreementCodePrefixRule struct {
	Prefix string
}

var _ FeeAgreementRule = (*FeeAgreementCodePrefixRule)(nil)

func (f *FeeAgreementCodePrefixRule) Check(item *FeeAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FeeAgreementValidator runs every rule of a fee agreement.
type FeeAgreementValidator struct {
	Rules []FeeAgreementRule
}

func (f *FeeAgreementValidator) Validate(item *FeeAgreement) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeAgreementValidator) RequireValid(item *FeeAgreement) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeAgreementValidator) ValidateAll(items []*FeeAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeAgreementValidator() *FeeAgreementValidator {
	return &FeeAgreementValidator{
		Rules: []FeeAgreementRule{
			&FeeAgreementRequiredNameRule{Message: "fee agreement needs a value"},
			&FeeAgreementRequiredSegmentRule{Message: "fee agreement needs an entry"},
			&FeeAgreementRequiredCodeRule{Message: "fee agreement needs a value"},
			&FeeAgreementCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// FeeAgreementStore keeps fee agreements by code.
type FeeAgreementStore interface {
	Find(code string) (*FeeAgreement, bool)
	Save(item *FeeAgreement)
	Remove(code string) bool
	List() []*FeeAgreement
}

// MemoryFeeAgreementStore keeps records in memory, in the order they were first saved.
type MemoryFeeAgreementStore struct {
	Items map[string]*FeeAgreement
	Order []string
}

var _ FeeAgreementStore = (*MemoryFeeAgreementStore)(nil)

func (m *MemoryFeeAgreementStore) Find(code string) (*FeeAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeAgreementStore) Save(item *FeeAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeAgreementStore) Remove(code string) bool {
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

func (m *MemoryFeeAgreementStore) List() []*FeeAgreement {
	out := []*FeeAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeAgreementStore() FeeAgreementStore {
	return &MemoryFeeAgreementStore{Items: map[string]*FeeAgreement{}, Order: []string{}}
}

// CachedFeeAgreementStore serves reads from a short-lived cache in front of another store.
type CachedFeeAgreementStore struct {
	Inner  FeeAgreementStore
	Cache  *cache.TTLCache[*FeeAgreement]
	Hits   int
	Misses int
}

var _ FeeAgreementStore = (*CachedFeeAgreementStore)(nil)

func (c *CachedFeeAgreementStore) Find(code string) (*FeeAgreement, bool) {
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

func (c *CachedFeeAgreementStore) Save(item *FeeAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeAgreementStore) List() []*FeeAgreement {
	return c.Inner.List()
}

func NewCachedFeeAgreementStore(inner FeeAgreementStore, ttl int, clockValue clock.Clock) FeeAgreementStore {
	return &CachedFeeAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeAgreementQuery selects fee agreements. Empty fields match all.
type FeeAgreementQuery struct {
	Segment  string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (f *FeeAgreementQuery) Matches(item *FeeAgreement) bool {
	if f.Segment != "" && text.Normalize(item.Segment) != text.Normalize(f.Segment) {
		return false
	}
	if item.Cost < f.MinCost {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeAgreementQuery) Apply(items []*FeeAgreement) []*FeeAgreement {
	matched := collections.Filter(items, func(candidate *FeeAgreement) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeAgreements(store FeeAgreementStore, query *FeeAgreementQuery) []*FeeAgreement {
	return query.Apply(store.List())
}

// FeeAgreementAdjuster is one step of the fee agreement calculation.
type FeeAgreementAdjuster interface {
	Describe() string
	Adjust(item *FeeAgreement, value float64) float64
}

type SegmentFeeAgreementAdjuster struct {
	Factors map[string]float64
}

var _ FeeAgreementAdjuster = (*SegmentFeeAgreementAdjuster)(nil)

func (s *SegmentFeeAgreementAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentFeeAgreementAdjuster) Adjust(item *FeeAgreement, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedFeeAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeAgreementAdjuster = (*FlaggedFeeAgreementAdjuster)(nil)

func (f *FlaggedFeeAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeAgreementAdjuster) Adjust(item *FeeAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumFeeAgreementAdjuster struct {
	Minimum float64
}

var _ FeeAgreementAdjuster = (*MinimumFeeAgreementAdjuster)(nil)

func (m *MinimumFeeAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeAgreementAdjuster) Adjust(item *FeeAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredFeeAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeAgreementAdjuster = (*TieredFeeAgreementAdjuster)(nil)

func (tfaa *TieredFeeAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfaa.Bounds))
}

func (tfaa *TieredFeeAgreementAdjuster) Adjust(item *FeeAgreement, value float64) float64 {
	for index := range len(tfaa.Bounds) {
		if value <= tfaa.Bounds[index] && index < len(tfaa.Rates) {
			return value * tfaa.Rates[index]
		}
	}
	return value
}

// FeeAgreementEngine runs the fee agreement steps in order and keeps a trace of each.
type FeeAgreementEngine struct {
	Steps   []FeeAgreementAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeAgreementEngine) Evaluate(item *FeeAgreement) float64 {
	current := item.EffectiveLoad()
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

func (f *FeeAgreementEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeAgreementEngine) EvaluateAll(items []*FeeAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeAgreementEngine(flagsValue *flags.Registry) *FeeAgreementEngine {
	return &FeeAgreementEngine{
		Steps: []FeeAgreementAdjuster{
			&SegmentFeeAgreementAdjuster{
				Factors: map[string]float64{"north": 1.01, "west": 1.0, "retail": 0.98},
			},
			&FlaggedFeeAgreementAdjuster{Flags: flagsValue, Flag: "fee-agreement-pending", Percent: -9.0},
			&MinimumFeeAgreementAdjuster{Minimum: 37.7},
			&TieredFeeAgreementAdjuster{
				Bounds: []float64{197.0, 2285.0, 8866.0},
				Rates:  []float64{1.07, 1.13, 0.8},
			},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 58624.8,
	}
}

// FeeAgreementView how screens and exports show a fee agreement.
type FeeAgreementView struct {
	Code         string
	Name         string
	ExternalRef  string
	Cost         string
	SegmentText  string
	Maximum      string
	TaxCode      string
	Pinned       string
	ArchivedText string
	StatusLabel  string
}

func ToFeeAgreementView(item *FeeAgreement) *FeeAgreementView {
	return &FeeAgreementView{
		Code:         text.Truncate(item.Code, 40),
		Name:         item.Name,
		ExternalRef:  item.ExternalRef,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		SegmentText:  item.Segment,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		TaxCode:      item.TaxCode,
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFeeAgreementViews(items []*FeeAgreement) []*FeeAgreementView {
	views := []*FeeAgreementView{}
	for _, item := range items {
		views = append(views, ToFeeAgreementView(item))
	}
	return views
}

func SumFeeAgreementView(view *FeeAgreementView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedCost + parsedMaximum, nil
}

// FeeAgreementDesk moves fee agreements through their life cycle and keeps a journal of what it did.
type FeeAgreementDesk struct {
	Store     FeeAgreementStore
	Validator *FeeAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeAgreementEngine
}

func (f *FeeAgreementDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeAgreementDesk) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee agreement %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeAgreementStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FeeAgreementDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee agreement %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeAgreementStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FeeAgreementDesk) Score(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee agreement %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeAgreementDesk) ReviewStale(cutoff int) int {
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

func NewFeeAgreementDesk(store FeeAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *FeeAgreementDesk {
	return &FeeAgreementDesk{
		Store:     store,
		Validator: DefaultFeeAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeAgreementEngine(flagsValue),
	}
}

// ProbeFeeAgreement runs the default retry policy against a probe that succeeds late.
func ProbeFeeAgreement() int {
	policy := retry.DefaultPolicy("fee-agreement")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyFeeAgreement names the band a fee agreement score falls in.
func ClassifyFeeAgreement(score float64) string {
	if score < 11.1 {
		return "medium"
	}
	if score < 18.8 {
		return "watch"
	}
	if score < 98.8 {
		return "low"
	}
	return "minimal"
}
