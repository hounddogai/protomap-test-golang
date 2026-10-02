package tier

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

// FallbackRebateSegmentStatus where a fallback rebate segment is in its life cycle.
type FallbackRebateSegmentStatus string

const (
	FallbackRebateSegmentStatusProposed  FallbackRebateSegmentStatus = "proposed"
	FallbackRebateSegmentStatusApproved  FallbackRebateSegmentStatus = "approved"
	FallbackRebateSegmentStatusRejected  FallbackRebateSegmentStatus = "rejected"
	FallbackRebateSegmentStatusWithdrawn FallbackRebateSegmentStatus = "withdrawn"
)

// FallbackRebateSegment is one fallback rebate segment, with what the planners need to act on it.
type FallbackRebateSegment struct {
	Code        string
	Title       string
	ExternalRef string
	Label       string
	Version     int
	Attributes  map[string]string
	Margin      float64
	Checksum    string
	Status      FallbackRebateSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackRebateSegment) IsTerminal() bool {
	switch f.Status {
	case FallbackRebateSegmentStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackRebateSegment) CanMoveTo(next FallbackRebateSegmentStatus) bool {
	switch f.Status {
	case FallbackRebateSegmentStatusProposed:
		return next == FallbackRebateSegmentStatusRejected || next == FallbackRebateSegmentStatusWithdrawn
	case FallbackRebateSegmentStatusApproved:
		return next == FallbackRebateSegmentStatusRejected || next == FallbackRebateSegmentStatusWithdrawn
	case FallbackRebateSegmentStatusRejected:
		return next == FallbackRebateSegmentStatusWithdrawn
	}
	return false
}

func (f *FallbackRebateSegment) MoveTo(next FallbackRebateSegmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback rebate segment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.Version += 1
	return nil
}

func (f *FallbackRebateSegment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FallbackRebateSegment) Attribute(key string, fallback string) string {
	found, ok := f.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (f *FallbackRebateSegment) WeightedTotal() float64 {
	return math.Round((f.Margin-float64(f.Version))*100) / 100
}

func (f *FallbackRebateSegment) Copy() *FallbackRebateSegment {
	return &FallbackRebateSegment{
		Code:        f.Code,
		Title:       f.Title,
		ExternalRef: f.ExternalRef,
		Label:       f.Label,
		Version:     f.Version,
		Attributes:  f.Attributes,
		Margin:      f.Margin,
		Checksum:    f.Checksum,
		Status:      f.Status,
	}
}

func (f *FallbackRebateSegment) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFallbackRebateSegment starts a fallback rebate segment in status proposed.
func NewFallbackRebateSegment(code string, title string) *FallbackRebateSegment {
	return &FallbackRebateSegment{
		Code:        code,
		Title:       title,
		ExternalRef: "",
		Label:       "",
		Version:     0,
		Attributes:  map[string]string{},
		Margin:      0.0,
		Checksum:    "",
		Status:      FallbackRebateSegmentStatusProposed,
	}
}

// FallbackRebateSegmentRule is a rule a fallback rebate segment must pass. Check returns its problems, or
// none.
type FallbackRebateSegmentRule interface {
	Check(item *FallbackRebateSegment) []string
}

type FallbackRebateSegmentRequiredTitleRule struct {
	Message string
}

var _ FallbackRebateSegmentRule = (*FallbackRebateSegmentRequiredTitleRule)(nil)

func (f *FallbackRebateSegmentRequiredTitleRule) Check(item *FallbackRebateSegment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackRebateSegmentMarginRangeRule struct {
	Min float64
	Max float64
}

var _ FallbackRebateSegmentRule = (*FallbackRebateSegmentMarginRangeRule)(nil)

func (f *FallbackRebateSegmentMarginRangeRule) Check(item *FallbackRebateSegment) []string {
	value := item.Margin
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FallbackRebateSegmentRequiredCodeRule struct {
	Message string
}

var _ FallbackRebateSegmentRule = (*FallbackRebateSegmentRequiredCodeRule)(nil)

func (f *FallbackRebateSegmentRequiredCodeRule) Check(item *FallbackRebateSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackRebateSegmentExternalRefLengthRule struct {
	MaxLength int
}

var _ FallbackRebateSegmentRule = (*FallbackRebateSegmentExternalRefLengthRule)(nil)

func (f *FallbackRebateSegmentExternalRefLengthRule) Check(item *FallbackRebateSegment) []string {
	size := len(item.ExternalRef)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackRebateSegmentValidator runs every rule of a fallback rebate segment.
type FallbackRebateSegmentValidator struct {
	Rules []FallbackRebateSegmentRule
}

func (f *FallbackRebateSegmentValidator) Validate(item *FallbackRebateSegment) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FallbackRebateSegmentValidator) RequireValid(item *FallbackRebateSegment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackRebateSegmentValidator) ValidateAll(items []*FallbackRebateSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackRebateSegmentValidator() *FallbackRebateSegmentValidator {
	return &FallbackRebateSegmentValidator{
		Rules: []FallbackRebateSegmentRule{
			&FallbackRebateSegmentRequiredTitleRule{Message: "fallback rebate segment needs an entry"},
			&FallbackRebateSegmentMarginRangeRule{Min: 6.5, Max: 2020.3},
			&FallbackRebateSegmentRequiredCodeRule{Message: "fallback rebate segment needs a value"},
			&FallbackRebateSegmentExternalRefLengthRule{MaxLength: 64},
		},
	}
}

// FallbackRebateSegmentStore keeps fallback rebate segments by code.
type FallbackRebateSegmentStore interface {
	Find(code string) (*FallbackRebateSegment, bool)
	Save(item *FallbackRebateSegment)
	Remove(code string) bool
	List() []*FallbackRebateSegment
}

// MemoryFallbackRebateSegmentStore keeps records in memory, in the order they were first saved.
type MemoryFallbackRebateSegmentStore struct {
	Items map[string]*FallbackRebateSegment
	Order []string
}

var _ FallbackRebateSegmentStore = (*MemoryFallbackRebateSegmentStore)(nil)

func (m *MemoryFallbackRebateSegmentStore) Find(code string) (*FallbackRebateSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackRebateSegmentStore) Save(item *FallbackRebateSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackRebateSegmentStore) Remove(code string) bool {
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

func (m *MemoryFallbackRebateSegmentStore) List() []*FallbackRebateSegment {
	out := []*FallbackRebateSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackRebateSegmentStore() FallbackRebateSegmentStore {
	return &MemoryFallbackRebateSegmentStore{Items: map[string]*FallbackRebateSegment{}, Order: []string{}}
}

// CachedFallbackRebateSegmentStore serves reads from a short-lived cache in front of another store.
type CachedFallbackRebateSegmentStore struct {
	Inner  FallbackRebateSegmentStore
	Cache  *cache.TTLCache[*FallbackRebateSegment]
	Hits   int
	Misses int
}

var _ FallbackRebateSegmentStore = (*CachedFallbackRebateSegmentStore)(nil)

func (c *CachedFallbackRebateSegmentStore) Find(code string) (*FallbackRebateSegment, bool) {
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

func (c *CachedFallbackRebateSegmentStore) Save(item *FallbackRebateSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackRebateSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackRebateSegmentStore) List() []*FallbackRebateSegment {
	return c.Inner.List()
}

func NewCachedFallbackRebateSegmentStore(inner FallbackRebateSegmentStore, ttl int, clockValue clock.Clock) FallbackRebateSegmentStore {
	return &CachedFallbackRebateSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackRebateSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackRebateSegmentQuery selects fallback rebate segments. Empty fields match all.
type FallbackRebateSegmentQuery struct {
	Title     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (f *FallbackRebateSegmentQuery) Matches(item *FallbackRebateSegment) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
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

func (f *FallbackRebateSegmentQuery) Apply(items []*FallbackRebateSegment) []*FallbackRebateSegment {
	matched := collections.Filter(items, func(candidate *FallbackRebateSegment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackRebateSegments(store FallbackRebateSegmentStore, query *FallbackRebateSegmentQuery) []*FallbackRebateSegment {
	return query.Apply(store.List())
}

// FallbackRebateSegmentModifier is one step of the fallback rebate segment calculation.
type FallbackRebateSegmentModifier interface {
	Describe() string
	Adjust(item *FallbackRebateSegment, value float64) float64
}

type TieredFallbackRebateSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FallbackRebateSegmentModifier = (*TieredFallbackRebateSegmentAdjuster)(nil)

func (tfrsa *TieredFallbackRebateSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfrsa.Bounds))
}

func (tfrsa *TieredFallbackRebateSegmentAdjuster) Adjust(item *FallbackRebateSegment, value float64) float64 {
	for index := range len(tfrsa.Bounds) {
		if value <= tfrsa.Bounds[index] && index < len(tfrsa.Rates) {
			return value * tfrsa.Rates[index]
		}
	}
	return value
}

type FlaggedFallbackRebateSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FallbackRebateSegmentModifier = (*FlaggedFallbackRebateSegmentAdjuster)(nil)

func (f *FlaggedFallbackRebateSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFallbackRebateSegmentAdjuster) Adjust(item *FallbackRebateSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type FallbackRebateSegmentMarginOffsetAdjuster struct {
	Weight float64
}

var _ FallbackRebateSegmentModifier = (*FallbackRebateSegmentMarginOffsetAdjuster)(nil)

func (f *FallbackRebateSegmentMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", f.Weight)
}

func (f *FallbackRebateSegmentMarginOffsetAdjuster) Adjust(item *FallbackRebateSegment, value float64) float64 {
	return value + item.Margin*f.Weight
}

// FallbackRebateSegmentEngine runs the fallback rebate segment steps in order and keeps a trace of each.
type FallbackRebateSegmentEngine struct {
	Steps   []FallbackRebateSegmentModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackRebateSegmentEngine) Price(item *FallbackRebateSegment) float64 {
	current := item.WeightedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FallbackRebateSegmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackRebateSegmentEngine) EvaluateAll(items []*FallbackRebateSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackRebateSegmentEngine(flagsValue *flags.Registry) *FallbackRebateSegmentEngine {
	return &FallbackRebateSegmentEngine{
		Steps: []FallbackRebateSegmentModifier{
			&TieredFallbackRebateSegmentAdjuster{
				Bounds: []float64{2492.0, 3236.0, 3597.0, 5180.0},
				Rates:  []float64{0.97, 0.82, 0.94, 0.82},
			},
			&FlaggedFallbackRebateSegmentAdjuster{
				Flags:   flagsValue,
				Flag:    "fallback-rebate-segment-global",
				Percent: 0.9,
			},
			&FallbackRebateSegmentMarginOffsetAdjuster{Weight: 1.05},
		},
		Trace:   []string{},
		Floor:   0.4,
		Ceiling: 79551.1,
	}
}

// FallbackRebateSegmentView how screens and exports show a fallback rebate segment.
type FallbackRebateSegmentView struct {
	Code            string
	Title           string
	ExternalRefText string
	Label           string
	Version         string
	Margin          string
	ChecksumText    string
	StatusLabel     string
}

func ToFallbackRebateSegmentView(item *FallbackRebateSegment) *FallbackRebateSegmentView {
	return &FallbackRebateSegmentView{
		Code:            item.Code,
		Title:           item.Title,
		ExternalRefText: text.Truncate(item.ExternalRef, 80),
		Label:           text.Truncate(item.Label, 40),
		Version:         strconv.Itoa(item.Version),
		Margin:          strconv.FormatFloat(item.Margin, 'f', 2, 64),
		ChecksumText:    item.Checksum,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackRebateSegmentViews(items []*FallbackRebateSegment) []*FallbackRebateSegmentView {
	views := []*FallbackRebateSegmentView{}
	for _, item := range items {
		views = append(views, ToFallbackRebateSegmentView(item))
	}
	return views
}

func SumFallbackRebateSegmentView(view *FallbackRebateSegmentView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedVersion) + parsedMargin, nil
}

// FallbackRebateSegmentManager moves fallback rebate segments through their life cycle and keeps a journal of
// what it did.
type FallbackRebateSegmentManager struct {
	Store     FallbackRebateSegmentStore
	Validator *FallbackRebateSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackRebateSegmentEngine
}

func (f *FallbackRebateSegmentManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackRebateSegmentManager) Advance(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback rebate segment %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackRebateSegmentStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FallbackRebateSegmentManager) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback rebate segment %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackRebateSegmentStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FallbackRebateSegmentManager) Evaluate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback rebate segment %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackRebateSegmentManager) Sweep(cutoff int) int {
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

func NewFallbackRebateSegmentManager(store FallbackRebateSegmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *FallbackRebateSegmentManager {
	return &FallbackRebateSegmentManager{
		Store:     store,
		Validator: DefaultFallbackRebateSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackRebateSegmentEngine(flagsValue),
	}
}

func MergeFallbackRebateSegmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// FallbackRebateSegmentBudgetFit counts how many amounts fit in a budget of 59958.0, in order.
func FallbackRebateSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 59958.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
