package baseline

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeSegmentStatus where a fee segment is in its life cycle.
type FeeSegmentStatus string

const (
	FeeSegmentStatusRequested FeeSegmentStatus = "requested"
	FeeSegmentStatusGranted   FeeSegmentStatus = "granted"
	FeeSegmentStatusRevoked   FeeSegmentStatus = "revoked"
	FeeSegmentStatusExpired   FeeSegmentStatus = "expired"
)

// FeeSegment is one fee segment, with what the planners need to act on it.
type FeeSegment struct {
	Code         string
	Name         string
	Country      string
	StartsAt     int
	FloorValue   float64
	Limit        int
	ExpiresAt    int
	Retries      int
	Attempts     int
	ContactEmail string
	LeadTimeDays int
	Status       FeeSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeSegment) IsTerminal() bool {
	switch f.Status {
	case FeeSegmentStatusExpired:
		return true
	}
	return false
}

func (f *FeeSegment) CanMoveTo(next FeeSegmentStatus) bool {
	switch f.Status {
	case FeeSegmentStatusRequested:
		return next == FeeSegmentStatusGranted || next == FeeSegmentStatusRevoked
	case FeeSegmentStatusGranted:
		return next == FeeSegmentStatusRevoked
	case FeeSegmentStatusRevoked:
		return next == FeeSegmentStatusExpired
	}
	return false
}

func (f *FeeSegment) MoveTo(next FeeSegmentStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee segment %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.StartsAt = int(time.Now().Unix())
	return nil
}

func (f *FeeSegment) Label() string {
	return fmt.Sprintf("%v %v", "fee segment", f.Code)
}

func (f *FeeSegment) AdjustedTotal() float64 {
	return math.Round((float64(f.Retries)+f.FloorValue)*100) / 100
}

func (f *FeeSegment) Copy() *FeeSegment {
	return &FeeSegment{
		Code:         f.Code,
		Name:         f.Name,
		Country:      f.Country,
		StartsAt:     f.StartsAt,
		FloorValue:   f.FloorValue,
		Limit:        f.Limit,
		ExpiresAt:    f.ExpiresAt,
		Retries:      f.Retries,
		Attempts:     f.Attempts,
		ContactEmail: f.ContactEmail,
		LeadTimeDays: f.LeadTimeDays,
		Status:       f.Status,
	}
}

func (f *FeeSegment) GroupKey() string {
	return text.Normalize(f.Country)
}

// NewFeeSegment starts a fee segment in status requested.
func NewFeeSegment(code string, name string) *FeeSegment {
	return &FeeSegment{
		Code:         code,
		Name:         name,
		Country:      "",
		StartsAt:     0,
		FloorValue:   0.0,
		Limit:        0,
		ExpiresAt:    0,
		Retries:      0,
		Attempts:     0,
		ContactEmail: "",
		LeadTimeDays: 0,
		Status:       FeeSegmentStatusRequested,
	}
}

// FeeSegmentRule is a rule a fee segment must pass. Check returns its problems, or none.
type FeeSegmentRule interface {
	Check(item *FeeSegment) []string
}

type FeeSegmentRequiredNameRule struct {
	Message string
}

var _ FeeSegmentRule = (*FeeSegmentRequiredNameRule)(nil)

func (f *FeeSegmentRequiredNameRule) Check(item *FeeSegment) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeSegmentCodeLengthRule struct {
	MaxLength int
}

var _ FeeSegmentRule = (*FeeSegmentCodeLengthRule)(nil)

func (f *FeeSegmentCodeLengthRule) Check(item *FeeSegment) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeSegmentRequiredCodeRule struct {
	Message string
}

var _ FeeSegmentRule = (*FeeSegmentRequiredCodeRule)(nil)

func (f *FeeSegmentRequiredCodeRule) Check(item *FeeSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeSegmentContactEmailLengthRule struct {
	MaxLength int
}

var _ FeeSegmentRule = (*FeeSegmentContactEmailLengthRule)(nil)

func (f *FeeSegmentContactEmailLengthRule) Check(item *FeeSegment) []string {
	size := len(item.ContactEmail)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeSegmentRequiredContactEmailRule struct {
	Message string
}

var _ FeeSegmentRule = (*FeeSegmentRequiredContactEmailRule)(nil)

func (f *FeeSegmentRequiredContactEmailRule) Check(item *FeeSegment) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeSegmentCodePrefixRule struct {
	Prefix string
}

var _ FeeSegmentRule = (*FeeSegmentCodePrefixRule)(nil)

func (f *FeeSegmentCodePrefixRule) Check(item *FeeSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FeeSegmentValidator runs every rule of a fee segment.
type FeeSegmentValidator struct {
	Rules []FeeSegmentRule
}

func (f *FeeSegmentValidator) Validate(item *FeeSegment) []string {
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

func (f *FeeSegmentValidator) RequireValid(item *FeeSegment) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeSegmentValidator) ValidateAll(items []*FeeSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeSegmentValidator() *FeeSegmentValidator {
	return &FeeSegmentValidator{
		Rules: []FeeSegmentRule{
			&FeeSegmentRequiredNameRule{Message: "fee segment needs this field"},
			&FeeSegmentCodeLengthRule{MaxLength: 32},
			&FeeSegmentRequiredCodeRule{Message: "fee segment needs an entry"},
			&FeeSegmentContactEmailLengthRule{MaxLength: 120},
			&FeeSegmentRequiredContactEmailRule{Message: "fee segment needs an entry"},
			&FeeSegmentCodePrefixRule{Prefix: "Q"},
		},
	}
}

// FeeSegmentStore keeps fee segments by code.
type FeeSegmentStore interface {
	Find(code string) (*FeeSegment, bool)
	Save(item *FeeSegment)
	Remove(code string) bool
	List() []*FeeSegment
}

// MemoryFeeSegmentStore keeps records in memory, in the order they were first saved.
type MemoryFeeSegmentStore struct {
	Items map[string]*FeeSegment
	Order []string
}

var _ FeeSegmentStore = (*MemoryFeeSegmentStore)(nil)

func (m *MemoryFeeSegmentStore) Find(code string) (*FeeSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeSegmentStore) Save(item *FeeSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeSegmentStore) Remove(code string) bool {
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

func (m *MemoryFeeSegmentStore) List() []*FeeSegment {
	out := []*FeeSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeSegmentStore() FeeSegmentStore {
	return &MemoryFeeSegmentStore{Items: map[string]*FeeSegment{}, Order: []string{}}
}

// CachedFeeSegmentStore serves reads from a short-lived cache in front of another store.
type CachedFeeSegmentStore struct {
	Inner  FeeSegmentStore
	Cache  *cache.TTLCache[*FeeSegment]
	Hits   int
	Misses int
}

var _ FeeSegmentStore = (*CachedFeeSegmentStore)(nil)

func (c *CachedFeeSegmentStore) Find(code string) (*FeeSegment, bool) {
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

func (c *CachedFeeSegmentStore) Save(item *FeeSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeSegmentStore) List() []*FeeSegment {
	return c.Inner.List()
}

func NewCachedFeeSegmentStore(inner FeeSegmentStore, ttl int, clockValue clock.Clock) FeeSegmentStore {
	return &CachedFeeSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeSegment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeSegmentQuery selects fee segments. Empty fields match all.
type FeeSegmentQuery struct {
	Country     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (f *FeeSegmentQuery) Matches(item *FeeSegment) bool {
	if f.Country != "" && text.Normalize(item.Country) != text.Normalize(f.Country) {
		return false
	}
	if item.StartsAt < f.MinStartsAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeSegmentQuery) Apply(items []*FeeSegment) []*FeeSegment {
	matched := collections.Filter(items, func(candidate *FeeSegment) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeSegments(store FeeSegmentStore, query *FeeSegmentQuery) []*FeeSegment {
	return query.Apply(store.List())
}

// FeeSegmentStep is one step of the fee segment calculation.
type FeeSegmentStep interface {
	Describe() string
	Adjust(item *FeeSegment, value float64) float64
}

type TieredFeeSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeSegmentStep = (*TieredFeeSegmentAdjuster)(nil)

func (tfsa *TieredFeeSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfsa.Bounds))
}

func (tfsa *TieredFeeSegmentAdjuster) Adjust(item *FeeSegment, value float64) float64 {
	for index := range len(tfsa.Bounds) {
		if value <= tfsa.Bounds[index] && index < len(tfsa.Rates) {
			return value * tfsa.Rates[index]
		}
	}
	return value
}

type MinimumFeeSegmentAdjuster struct {
	Minimum float64
}

var _ FeeSegmentStep = (*MinimumFeeSegmentAdjuster)(nil)

func (m *MinimumFeeSegmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeSegmentAdjuster) Adjust(item *FeeSegment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FeeSegmentLimitOffsetAdjuster struct {
	Weight float64
}

var _ FeeSegmentStep = (*FeeSegmentLimitOffsetAdjuster)(nil)

func (f *FeeSegmentLimitOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus limit times %v", f.Weight)
}

func (f *FeeSegmentLimitOffsetAdjuster) Adjust(item *FeeSegment, value float64) float64 {
	return value + float64(item.Limit)*f.Weight
}

type FlaggedFeeSegmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeSegmentStep = (*FlaggedFeeSegmentAdjuster)(nil)

func (f *FlaggedFeeSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeSegmentAdjuster) Adjust(item *FeeSegment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFeeSegmentAdjuster struct {
	Step float64
}

var _ FeeSegmentStep = (*RoundingFeeSegmentAdjuster)(nil)

func (r *RoundingFeeSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeSegmentAdjuster) Adjust(item *FeeSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FeeSegmentEngine runs the fee segment steps in order and keeps a trace of each.
type FeeSegmentEngine struct {
	Steps   []FeeSegmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeSegmentEngine) Price(item *FeeSegment) float64 {
	current := item.AdjustedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeSegmentEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeSegmentEngine) EvaluateAll(items []*FeeSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFeeSegmentEngine(flagsValue *flags.Registry) *FeeSegmentEngine {
	return &FeeSegmentEngine{
		Steps: []FeeSegmentStep{
			&TieredFeeSegmentAdjuster{
				Bounds: []float64{701.0, 4941.0, 5962.0},
				Rates:  []float64{1.0, 1.1, 0.91},
			},
			&MinimumFeeSegmentAdjuster{Minimum: 22.4},
			&FeeSegmentLimitOffsetAdjuster{Weight: 1.64},
			&FlaggedFeeSegmentAdjuster{Flags: flagsValue, Flag: "fee-segment-regional", Percent: -4.5},
			&RoundingFeeSegmentAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 32612.2,
	}
}

// FeeSegmentView how screens and exports show a fee segment.
type FeeSegmentView struct {
	CodeText         string
	Name             string
	CountryText      string
	StartsAt         string
	FloorValueText   string
	LimitText        string
	ExpiresAtText    string
	Retries          string
	AttemptsText     string
	ContactEmailText string
	LeadTimeDays     string
	StatusLabel      string
}

func ToFeeSegmentView(item *FeeSegment) *FeeSegmentView {
	return &FeeSegmentView{
		CodeText:         item.Code,
		Name:             text.Truncate(item.Name, 64),
		CountryText:      item.Country,
		StartsAt:         strconv.Itoa(item.StartsAt),
		FloorValueText:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		LimitText:        strconv.Itoa(item.Limit),
		ExpiresAtText:    strconv.Itoa(item.ExpiresAt),
		Retries:          strconv.Itoa(item.Retries),
		AttemptsText:     strconv.Itoa(item.Attempts),
		ContactEmailText: text.Truncate(item.ContactEmail, 120),
		LeadTimeDays:     strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFeeSegmentViews(items []*FeeSegment) []*FeeSegmentView {
	views := []*FeeSegmentView{}
	for _, item := range items {
		views = append(views, ToFeeSegmentView(item))
	}
	return views
}

func SumFeeSegmentView(view *FeeSegmentView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedStartsAt) + parsedFloorValue + float64(parsedLimit), nil
}

// FeeSegmentWorkflow moves fee segments through their life cycle and keeps a journal of what it did.
type FeeSegmentWorkflow struct {
	Store     FeeSegmentStore
	Validator *FeeSegmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeSegmentEngine
}

func (f *FeeSegmentWorkflow) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeSegmentWorkflow) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee segment %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeSegmentStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FeeSegmentWorkflow) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee segment %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeSegmentStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FeeSegmentWorkflow) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee segment %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeSegmentWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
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

func NewFeeSegmentWorkflow(store FeeSegmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *FeeSegmentWorkflow {
	return &FeeSegmentWorkflow{
		Store:     store,
		Validator: DefaultFeeSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeSegmentEngine(flagsValue),
	}
}

// FeeSegmentBudgetFit counts how many amounts fit in a budget of 15824.0, in order.
func FeeSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15824.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeFeeSegmentCode puts a fee segment code in its canonical FS- form.
func NormalizeFeeSegmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeFeeSegment runs the default retry policy against a probe that succeeds late.
func ProbeFeeSegment() int {
	policy := retry.DefaultPolicy("fee-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
