package segment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FallbackVarianceClaimStatus where a fallback variance claim is in its life cycle.
type FallbackVarianceClaimStatus string

const (
	FallbackVarianceClaimStatusProposed  FallbackVarianceClaimStatus = "proposed"
	FallbackVarianceClaimStatusApproved  FallbackVarianceClaimStatus = "approved"
	FallbackVarianceClaimStatusRejected  FallbackVarianceClaimStatus = "rejected"
	FallbackVarianceClaimStatusWithdrawn FallbackVarianceClaimStatus = "withdrawn"
)

// FallbackVarianceClaim is one fallback variance claim, with what the planners need to act on it.
type FallbackVarianceClaim struct {
	Code      string
	Label     string
	UpdatedAt int
	Discount  float64
	Summary   string
	Status    FallbackVarianceClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FallbackVarianceClaim) IsTerminal() bool {
	switch f.Status {
	case FallbackVarianceClaimStatusWithdrawn:
		return true
	}
	return false
}

func (f *FallbackVarianceClaim) CanMoveTo(next FallbackVarianceClaimStatus) bool {
	switch f.Status {
	case FallbackVarianceClaimStatusProposed:
		switch next {
		case FallbackVarianceClaimStatusApproved, FallbackVarianceClaimStatusWithdrawn:
			return true
		}
		return false
	case FallbackVarianceClaimStatusApproved:
		return next == FallbackVarianceClaimStatusRejected || next == FallbackVarianceClaimStatusWithdrawn
	case FallbackVarianceClaimStatusRejected:
		return next == FallbackVarianceClaimStatusWithdrawn
	}
	return false
}

func (f *FallbackVarianceClaim) MoveTo(next FallbackVarianceClaimStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fallback variance claim %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (f *FallbackVarianceClaim) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FallbackVarianceClaim) NetTotal() float64 {
	return math.Round((f.Discount-float64(f.UpdatedAt))*100) / 100
}

func (f *FallbackVarianceClaim) Copy() *FallbackVarianceClaim {
	return &FallbackVarianceClaim{
		Code:      f.Code,
		Label:     f.Label,
		UpdatedAt: f.UpdatedAt,
		Discount:  f.Discount,
		Summary:   f.Summary,
		Status:    f.Status,
	}
}

func (f *FallbackVarianceClaim) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFallbackVarianceClaim starts a fallback variance claim in status proposed.
func NewFallbackVarianceClaim(code string, label string) *FallbackVarianceClaim {
	return &FallbackVarianceClaim{
		Code:      code,
		Label:     label,
		UpdatedAt: 0,
		Discount:  0.0,
		Summary:   "",
		Status:    FallbackVarianceClaimStatusProposed,
	}
}

// FallbackVarianceClaimRule is a rule a fallback variance claim must pass. Check returns its problems, or
// none.
type FallbackVarianceClaimRule interface {
	Check(item *FallbackVarianceClaim) []string
}

type FallbackVarianceClaimCodePrefixRule struct {
	Prefix string
}

var _ FallbackVarianceClaimRule = (*FallbackVarianceClaimCodePrefixRule)(nil)

func (f *FallbackVarianceClaimCodePrefixRule) Check(item *FallbackVarianceClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FallbackVarianceClaimSummaryLengthRule struct {
	MaxLength int
}

var _ FallbackVarianceClaimRule = (*FallbackVarianceClaimSummaryLengthRule)(nil)

func (f *FallbackVarianceClaimSummaryLengthRule) Check(item *FallbackVarianceClaim) []string {
	size := len(item.Summary)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FallbackVarianceClaimRequiredLabelRule struct {
	Message string
}

var _ FallbackVarianceClaimRule = (*FallbackVarianceClaimRequiredLabelRule)(nil)

func (f *FallbackVarianceClaimRequiredLabelRule) Check(item *FallbackVarianceClaim) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackVarianceClaimRequiredSummaryRule struct {
	Message string
}

var _ FallbackVarianceClaimRule = (*FallbackVarianceClaimRequiredSummaryRule)(nil)

func (f *FallbackVarianceClaimRequiredSummaryRule) Check(item *FallbackVarianceClaim) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FallbackVarianceClaimAllowedSummaryRule struct {
	Allowed []string
}

var _ FallbackVarianceClaimRule = (*FallbackVarianceClaimAllowedSummaryRule)(nil)

func (f *FallbackVarianceClaimAllowedSummaryRule) Check(item *FallbackVarianceClaim) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Summary)) {
		return []string{fmt.Sprintf("summary %v is not allowed", item.Summary)}
	}
	return []string{}
}

type FallbackVarianceClaimCodeLengthRule struct {
	MaxLength int
}

var _ FallbackVarianceClaimRule = (*FallbackVarianceClaimCodeLengthRule)(nil)

func (f *FallbackVarianceClaimCodeLengthRule) Check(item *FallbackVarianceClaim) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FallbackVarianceClaimValidator runs every rule of a fallback variance claim.
type FallbackVarianceClaimValidator struct {
	Rules []FallbackVarianceClaimRule
}

func (f *FallbackVarianceClaimValidator) Validate(item *FallbackVarianceClaim) []string {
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

func (f *FallbackVarianceClaimValidator) RequireValid(item *FallbackVarianceClaim) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FallbackVarianceClaimValidator) ValidateAll(items []*FallbackVarianceClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFallbackVarianceClaimValidator() *FallbackVarianceClaimValidator {
	return &FallbackVarianceClaimValidator{
		Rules: []FallbackVarianceClaimRule{
			&FallbackVarianceClaimCodePrefixRule{Prefix: "REF"},
			&FallbackVarianceClaimSummaryLengthRule{MaxLength: 86400},
			&FallbackVarianceClaimRequiredLabelRule{Message: "fallback variance claim needs a value"},
			&FallbackVarianceClaimRequiredSummaryRule{Message: "fallback variance claim needs a value"},
			&FallbackVarianceClaimAllowedSummaryRule{Allowed: []string{"tiered", "strict", "pending"}},
			&FallbackVarianceClaimCodeLengthRule{MaxLength: 80},
		},
	}
}

// FallbackVarianceClaimStore keeps fallback variance claims by code.
type FallbackVarianceClaimStore interface {
	Find(code string) (*FallbackVarianceClaim, bool)
	Save(item *FallbackVarianceClaim)
	Remove(code string) bool
	List() []*FallbackVarianceClaim
}

// MemoryFallbackVarianceClaimStore keeps records in memory, in the order they were first saved.
type MemoryFallbackVarianceClaimStore struct {
	Items map[string]*FallbackVarianceClaim
	Order []string
}

var _ FallbackVarianceClaimStore = (*MemoryFallbackVarianceClaimStore)(nil)

func (m *MemoryFallbackVarianceClaimStore) Find(code string) (*FallbackVarianceClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFallbackVarianceClaimStore) Save(item *FallbackVarianceClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFallbackVarianceClaimStore) Remove(code string) bool {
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

func (m *MemoryFallbackVarianceClaimStore) List() []*FallbackVarianceClaim {
	out := []*FallbackVarianceClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFallbackVarianceClaimStore() FallbackVarianceClaimStore {
	return &MemoryFallbackVarianceClaimStore{Items: map[string]*FallbackVarianceClaim{}, Order: []string{}}
}

// CachedFallbackVarianceClaimStore serves reads from a short-lived cache in front of another store.
type CachedFallbackVarianceClaimStore struct {
	Inner  FallbackVarianceClaimStore
	Cache  *cache.TTLCache[*FallbackVarianceClaim]
	Hits   int
	Misses int
}

var _ FallbackVarianceClaimStore = (*CachedFallbackVarianceClaimStore)(nil)

func (c *CachedFallbackVarianceClaimStore) Find(code string) (*FallbackVarianceClaim, bool) {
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

func (c *CachedFallbackVarianceClaimStore) Save(item *FallbackVarianceClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFallbackVarianceClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFallbackVarianceClaimStore) List() []*FallbackVarianceClaim {
	return c.Inner.List()
}

func NewCachedFallbackVarianceClaimStore(inner FallbackVarianceClaimStore, ttl int, clockValue clock.Clock) FallbackVarianceClaimStore {
	return &CachedFallbackVarianceClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FallbackVarianceClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FallbackVarianceClaimQuery selects fallback variance claims. Empty fields match all.
type FallbackVarianceClaimQuery struct {
	Label        string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (f *FallbackVarianceClaimQuery) Matches(item *FallbackVarianceClaim) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.UpdatedAt < f.MinUpdatedAt {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FallbackVarianceClaimQuery) Apply(items []*FallbackVarianceClaim) []*FallbackVarianceClaim {
	matched := collections.Filter(items, func(candidate *FallbackVarianceClaim) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFallbackVarianceClaims(store FallbackVarianceClaimStore, query *FallbackVarianceClaimQuery) []*FallbackVarianceClaim {
	return query.Apply(store.List())
}

// FallbackVarianceClaimAdjuster is one step of the fallback variance claim calculation.
type FallbackVarianceClaimAdjuster interface {
	Describe() string
	Adjust(item *FallbackVarianceClaim, value float64) float64
}

type RoundingFallbackVarianceClaimAdjuster struct {
	Step float64
}

var _ FallbackVarianceClaimAdjuster = (*RoundingFallbackVarianceClaimAdjuster)(nil)

func (r *RoundingFallbackVarianceClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFallbackVarianceClaimAdjuster) Adjust(item *FallbackVarianceClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFallbackVarianceClaimAdjuster struct {
	Minimum float64
}

var _ FallbackVarianceClaimAdjuster = (*MinimumFallbackVarianceClaimAdjuster)(nil)

func (m *MinimumFallbackVarianceClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFallbackVarianceClaimAdjuster) Adjust(item *FallbackVarianceClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FallbackVarianceClaimDiscountOffsetAdjuster struct {
	Weight float64
}

var _ FallbackVarianceClaimAdjuster = (*FallbackVarianceClaimDiscountOffsetAdjuster)(nil)

func (f *FallbackVarianceClaimDiscountOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount times %v", f.Weight)
}

func (f *FallbackVarianceClaimDiscountOffsetAdjuster) Adjust(item *FallbackVarianceClaim, value float64) float64 {
	return value + item.Discount*f.Weight
}

// FallbackVarianceClaimEngine runs the fallback variance claim steps in order and keeps a trace of each.
type FallbackVarianceClaimEngine struct {
	Steps   []FallbackVarianceClaimAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FallbackVarianceClaimEngine) Price(item *FallbackVarianceClaim) float64 {
	current := item.NetTotal()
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

func (f *FallbackVarianceClaimEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FallbackVarianceClaimEngine) EvaluateAll(items []*FallbackVarianceClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFallbackVarianceClaimEngine() *FallbackVarianceClaimEngine {
	return &FallbackVarianceClaimEngine{
		Steps: []FallbackVarianceClaimAdjuster{
			&RoundingFallbackVarianceClaimAdjuster{Step: 0.1},
			&MinimumFallbackVarianceClaimAdjuster{Minimum: 43.6},
			&FallbackVarianceClaimDiscountOffsetAdjuster{Weight: 1.81},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 53192.7,
	}
}

// FallbackVarianceClaimView how screens and exports show a fallback variance claim.
type FallbackVarianceClaimView struct {
	Code          string
	Label         string
	UpdatedAtText string
	Discount      string
	Summary       string
	StatusLabel   string
}

func ToFallbackVarianceClaimView(item *FallbackVarianceClaim) *FallbackVarianceClaimView {
	return &FallbackVarianceClaimView{
		Code:          item.Code,
		Label:         text.Truncate(item.Label, 40),
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		Summary:       item.Summary,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFallbackVarianceClaimViews(items []*FallbackVarianceClaim) []*FallbackVarianceClaimView {
	views := []*FallbackVarianceClaimView{}
	for _, item := range items {
		views = append(views, ToFallbackVarianceClaimView(item))
	}
	return views
}

func SumFallbackVarianceClaimView(view *FallbackVarianceClaimView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedDiscount, nil
}

// FallbackVarianceClaimCoordinator moves fallback variance claims through their life cycle and keeps a
// journal of what it did.
type FallbackVarianceClaimCoordinator struct {
	Store     FallbackVarianceClaimStore
	Validator *FallbackVarianceClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FallbackVarianceClaimEngine
}

func (f *FallbackVarianceClaimCoordinator) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FallbackVarianceClaimCoordinator) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback variance claim %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FallbackVarianceClaimStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (f *FallbackVarianceClaimCoordinator) Close(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fallback variance claim %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FallbackVarianceClaimStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (f *FallbackVarianceClaimCoordinator) Estimate(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fallback variance claim %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FallbackVarianceClaimCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewFallbackVarianceClaimCoordinator(store FallbackVarianceClaimStore, clockValue clock.Clock) *FallbackVarianceClaimCoordinator {
	return &FallbackVarianceClaimCoordinator{
		Store:     store,
		Validator: DefaultFallbackVarianceClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFallbackVarianceClaimEngine(),
	}
}

// ClassifyFallbackVarianceClaim names the band a fallback variance claim score falls in.
func ClassifyFallbackVarianceClaim(score float64) string {
	if score < 11.6 {
		return "ok"
	}
	if score < 90.4 {
		return "minimal"
	}
	return "elevated"
}

func MergeFallbackVarianceClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFallbackVarianceClaimCode puts a fallback variance claim code in its canonical FVC- form.
func NormalizeFallbackVarianceClaimCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FVC-") {
		return clean
	}
	return fmt.Sprintf("FVC-%v", strings.ReplaceAll(clean, " ", "-"))
}
