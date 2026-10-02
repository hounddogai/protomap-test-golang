package notice

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackListingBundleStatus where a fallback listing bundle is in its life cycle.
type FallbackListingBundleStatus string

const (
	FallbackListingBundleStatusOpen     FallbackListingBundleStatus = "open"
	FallbackListingBundleStatusInReview FallbackListingBundleStatus = "in_review"
	FallbackListingBundleStatusResolved FallbackListingBundleStatus = "resolved"
	FallbackListingBundleStatusReopened FallbackListingBundleStatus = "reopened"
	FallbackListingBundleStatusArchived FallbackListingBundleStatus = "archived"
)

// FallbackListingBundle is a fallback listing bundle as the listing team keeps it.
type FallbackListingBundle struct {
	Code         string
	Label        string
	FloorValue   float64
	Title        string
	BasketSize   int
	Priority     int
	Budget       float64
	Notes        string
	ListPrice    float64
	ReorderPoint int
	Status       FallbackListingBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackListingBundle) IsTerminal() bool {
	switch f.Status {
	case FallbackListingBundleStatusArchived:
		return true
	}
	return false
}

func (f *FallbackListingBundle) CanMoveTo(next FallbackListingBundleStatus) bool {
	switch f.Status {
	case FallbackListingBundleStatusOpen:
		return next == FallbackListingBundleStatusReopened
	case FallbackListingBundleStatusInReview:
		switch next {
		case FallbackListingBundleStatusResolved, FallbackListingBundleStatusReopened:
			return true
		}
		return false
	case FallbackListingBundleStatusResolved:
		return next == FallbackListingBundleStatusReopened || next == FallbackListingBundleStatusArchived
	case FallbackListingBundleStatusReopened:
		switch next {
		case FallbackListingBundleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (f *FallbackListingBundle) MoveTo(next FallbackListingBundleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback listing bundle %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FallbackListingBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "fallback listing bundle", f.Code)
}

func (f *FallbackListingBundle) ProjectedVolume() float64 {
	return math.Round(f.Budget*float64(f.Priority)*100) / 100
}

func (f *FallbackListingBundle) Copy() *FallbackListingBundle {
	return &FallbackListingBundle{
		Code:         f.Code,
		Label:        f.Label,
		FloorValue:   f.FloorValue,
		Title:        f.Title,
		BasketSize:   f.BasketSize,
		Priority:     f.Priority,
		Budget:       f.Budget,
		Notes:        f.Notes,
		ListPrice:    f.ListPrice,
		ReorderPoint: f.ReorderPoint,
		Status:       f.Status,
	}
}

func (f *FallbackListingBundle) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackListingBundle starts a fallback listing bundle in status open.
func NewFallbackListingBundle(code string, label string) *FallbackListingBundle {
	return &FallbackListingBundle{
		Code:         code,
		Label:        label,
		FloorValue:   0.0,
		Title:        "",
		BasketSize:   0,
		Priority:     0,
		Budget:       0.0,
		Notes:        "",
		ListPrice:    0.0,
		ReorderPoint: 0,
		Status:       FallbackListingBundleStatusOpen,
	}
}

// FallbackListingBundleRule is a rule a fallback listing bundle must pass. Check returns its problems, or
// none.
type FallbackListingBundleRule interface {
	Check(item *FallbackListingBundle) []string
}

type FallbackListingBundleRequiredCodeRule struct {
	Message string
}

var _ FallbackListingBundleRule = (*FallbackListingBundleRequiredCodeRule)(nil)

func (f *FallbackListingBundleRequiredCodeRule) Check(item *FallbackListingBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackListingBundleRequiredNotesRule struct {
	Message string
}

var _ FallbackListingBundleRule = (*FallbackListingBundleRequiredNotesRule)(nil)

func (f *FallbackListingBundleRequiredNotesRule) Check(item *FallbackListingBundle) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackListingBundleCodeLengthRule struct {
	MaxLength int
}

var _ FallbackListingBundleRule = (*FallbackListingBundleCodeLengthRule)(nil)

func (f *FallbackListingBundleCodeLengthRule) Check(item *FallbackListingBundle) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackListingBundleNotesLengthRule struct {
	MaxLength int
}

var _ FallbackListingBundleRule = (*FallbackListingBundleNotesLengthRule)(nil)

func (f *FallbackListingBundleNotesLengthRule) Check(item *FallbackListingBundle) []string {
	size := len(item.Notes)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackListingBundleLabelLengthRule struct {
	MaxLength int
}

var _ FallbackListingBundleRule = (*FallbackListingBundleLabelLengthRule)(nil)

func (f *FallbackListingBundleLabelLengthRule) Check(item *FallbackListingBundle) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackListingBundleValidator runs every rule of a fallback listing bundle.
type FallbackListingBundleValidator struct {
	Rules []FallbackListingBundleRule
}

func (f *FallbackListingBundleValidator) Validate(item *FallbackListingBundle) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackListingBundleValidator) RequireValid(item *FallbackListingBundle) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackListingBundleValidator) ValidateAll(items []*FallbackListingBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackListingBundleValidator() *FallbackListingBundleValidator {
	return &FallbackListingBundleValidator{
		Rules: []FallbackListingBundleRule{
			&FallbackListingBundleRequiredCodeRule{Message: "fallback listing bundle needs a value"},
			&FallbackListingBundleRequiredNotesRule{Message: "fallback listing bundle needs an entry"},
			&FallbackListingBundleCodeLengthRule{MaxLength: 64},
			&FallbackListingBundleNotesLengthRule{MaxLength: 1000},
			&FallbackListingBundleLabelLengthRule{MaxLength: 80},
		},
	}
}

// FallbackListingBundleStore keeps fallback listing bundles by code.
type FallbackListingBundleStore interface {
	Find(code string) (*FallbackListingBundle, bool)
	Save(item *FallbackListingBundle)
	Remove(code string) bool
	List() []*FallbackListingBundle
}

// MemoryFallbackListingBundleStore keeps records in memory, in the order they were first saved.
type MemoryFallbackListingBundleStore struct {
	Items map[string]*FallbackListingBundle
	Order []string
}

var _ FallbackListingBundleStore = (*MemoryFallbackListingBundleStore)(nil)

func (m *MemoryFallbackListingBundleStore) Find(code string) (*FallbackListingBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackListingBundleStore) Save(item *FallbackListingBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackListingBundleStore) Remove(code string) bool {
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

func (m *MemoryFallbackListingBundleStore) List() []*FallbackListingBundle {
	out := []*FallbackListingBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackListingBundleStore() FallbackListingBundleStore {
	return &MemoryFallbackListingBundleStore{Items: map[string]*FallbackListingBundle{}, Order: []string{}}
}

// CachedFallbackListingBundleStore serves reads from a short-lived cache in front of another store.
type CachedFallbackListingBundleStore struct {
	Inner  FallbackListingBundleStore
	Cache  *cache.TTLCache[*FallbackListingBundle]
	Hits   int
	Misses int
}

var _ FallbackListingBundleStore = (*CachedFallbackListingBundleStore)(nil)

func (c *CachedFallbackListingBundleStore) Find(code string) (*FallbackListingBundle, bool) {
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

func (c *CachedFallbackListingBundleStore) Save(item *FallbackListingBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackListingBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackListingBundleStore) List() []*FallbackListingBundle {
	return c.Inner.List()
}

func NewCachedFallbackListingBundleStore(inner FallbackListingBundleStore, ttl int, clockValue clock.Clock) FallbackListingBundleStore {
	return &CachedFallbackListingBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackListingBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackListingBundleQuery selects fallback listing bundles. Empty fields match all.
type FallbackListingBundleQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (f *FallbackListingBundleQuery) Matches(item *FallbackListingBundle) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Budget < f.MinBudget {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackListingBundleQuery) Apply(items []*FallbackListingBundle) []*FallbackListingBundle {
	matched := collections.Filter(items, func(candidate *FallbackListingBundle) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackListingBundles(store FallbackListingBundleStore, query *FallbackListingBundleQuery) []*FallbackListingBundle {
	return query.Apply(store.List())
}

// FallbackListingBundleAdjuster is one step of the fallback listing bundle calculation.
type FallbackListingBundleAdjuster interface {
	Describe() string
	Adjust(item *FallbackListingBundle, value float64) float64
}

type LabelFallbackListingBundleAdjuster struct {
	Factors map[string]float64
}

var _ FallbackListingBundleAdjuster = (*LabelFallbackListingBundleAdjuster)(nil)

func (l *LabelFallbackListingBundleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelFallbackListingBundleAdjuster) Adjust(item *FallbackListingBundle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingFallbackListingBundleAdjuster struct {
	Step float64
}

var _ FallbackListingBundleAdjuster = (*RoundingFallbackListingBundleAdjuster)(nil)

func (r *RoundingFallbackListingBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackListingBundleAdjuster) Adjust(item *FallbackListingBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedFallbackListingBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackListingBundleAdjuster = (*FlaggedFallbackListingBundleAdjuster)(nil)

func (f *FlaggedFallbackListingBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackListingBundleAdjuster) Adjust(item *FallbackListingBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FallbackListingBundleBasketSizeOffsetAdjuster struct {
	Weight float64
}

var _ FallbackListingBundleAdjuster = (*FallbackListingBundleBasketSizeOffsetAdjuster)(nil)

func (f *FallbackListingBundleBasketSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus basket size times %v", f.Weight)
}

func (f *FallbackListingBundleBasketSizeOffsetAdjuster) Adjust(item *FallbackListingBundle, value float64) float64 {
	return value + float64(item.BasketSize)*f.Weight
}

type CapFallbackListingBundleAdjuster struct {
	Cap float64
}

var _ FallbackListingBundleAdjuster = (*CapFallbackListingBundleAdjuster)(nil)

func (c *CapFallbackListingBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFallbackListingBundleAdjuster) Adjust(item *FallbackListingBundle, value float64) float64 {
	return min(value, c.Cap)
}

// FallbackListingBundleEngine runs the fallback listing bundle steps in order and keeps a trace of each.
type FallbackListingBundleEngine struct {
	Steps   []FallbackListingBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackListingBundleEngine) Compute(item *FallbackListingBundle) float64 {
	current := item.ProjectedVolume()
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

func (f *FallbackListingBundleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackListingBundleEngine) EvaluateAll(items []*FallbackListingBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Compute(item)
	}
	return results
}

func DefaultFallbackListingBundleEngine(flagsValue *flags.Registry) *FallbackListingBundleEngine {
	return &FallbackListingBundleEngine{
		Steps: []FallbackListingBundleAdjuster{
			&LabelFallbackListingBundleAdjuster{Factors: map[string]float64{"retail": 0.91, "west": 0.8}},
			&RoundingFallbackListingBundleAdjuster{Step: 0.5},
			&FlaggedFallbackListingBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-listing-bundle-global",
				Percent: -1.7,
			},
			&FallbackListingBundleBasketSizeOffsetAdjuster{Weight: 0.51},
			&CapFallbackListingBundleAdjuster{Cap: 14238.0},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 46317.2,
	}
}

// FallbackListingBundleDesk moves fallback listing bundles through their life cycle and keeps a journal of
// what it did.
type FallbackListingBundleDesk struct {
	Store     FallbackListingBundleStore
	Validator *FallbackListingBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackListingBundleEngine
}

func (f *FallbackListingBundleDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackListingBundleDesk) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback listing bundle %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackListingBundleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (f *FallbackListingBundleDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback listing bundle %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackListingBundleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (f *FallbackListingBundleDesk) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback listing bundle %v not found", code)
	}
	result := f.Engine.Compute(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackListingBundleDesk) Scan(cutoff int) int {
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

func NewFallbackListingBundleDesk(store FallbackListingBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackListingBundleDesk {
	return &FallbackListingBundleDesk{
		Store:     store,
		Validator: DefaultFallbackListingBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackListingBundleEngine(flagsValue),
	}
}

func MergeFallbackListingBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFallbackListingBundleCode puts a fallback listing bundle code in its canonical FLB- form.
func NormalizeFallbackListingBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FLB-") {
		return clean
	}
	return fmt.Sprintf("FLB-%v", strings.ReplaceAll(clean, " ", "-"))
}
