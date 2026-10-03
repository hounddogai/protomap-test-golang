// Package digest holds the reconciliation digest records of ledgerops's reconciliation work, and the rules,
// stores, and calculations around them.
package digest

import (
	"fmt"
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

// ReconciliationDigestStatus where a reconciliation digest is in its life cycle.
type ReconciliationDigestStatus string

const (
	ReconciliationDigestStatusIdle     ReconciliationDigestStatus = "idle"
	ReconciliationDigestStatusWarming  ReconciliationDigestStatus = "warming"
	ReconciliationDigestStatusReady    ReconciliationDigestStatus = "ready"
	ReconciliationDigestStatusDraining ReconciliationDigestStatus = "draining"
	ReconciliationDigestStatusStopped  ReconciliationDigestStatus = "stopped"
)

// ReconciliationDigest is a reconciliation digest. Its code is unique within a tenant.
type ReconciliationDigest struct {
	Code     string
	Label    string
	Priority int
	Summary  string
	Country  string
	Status   ReconciliationDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationDigest) IsTerminal() bool {
	switch r.Status {
	case ReconciliationDigestStatusStopped:
		return true
	}
	return false
}

func (r *ReconciliationDigest) CanMoveTo(next ReconciliationDigestStatus) bool {
	switch r.Status {
	case ReconciliationDigestStatusIdle:
		switch next {
		case ReconciliationDigestStatusStopped:
			return true
		}
		return false
	case ReconciliationDigestStatusWarming:
		return next == ReconciliationDigestStatusReady || next == ReconciliationDigestStatusStopped
	case ReconciliationDigestStatusReady:
		return next == ReconciliationDigestStatusDraining
	case ReconciliationDigestStatusDraining:
		return next == ReconciliationDigestStatusStopped
	}
	return false
}

func (r *ReconciliationDigest) MoveTo(next ReconciliationDigestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation digest %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationDigest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "reconciliation digest", r.Code)
}

func (r *ReconciliationDigest) MeasuredValue() float64 {
	return float64(r.Priority)
}

func (r *ReconciliationDigest) Copy() *ReconciliationDigest {
	return &ReconciliationDigest{
		Code:     r.Code,
		Label:    r.Label,
		Priority: r.Priority,
		Summary:  r.Summary,
		Country:  r.Country,
		Status:   r.Status,
	}
}

func (r *ReconciliationDigest) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewReconciliationDigest starts a reconciliation digest in status idle.
func NewReconciliationDigest(code string, label string) *ReconciliationDigest {
	return &ReconciliationDigest{
		Code:     code,
		Label:    label,
		Priority: 0,
		Summary:  "",
		Country:  "",
		Status:   ReconciliationDigestStatusIdle,
	}
}

// ReconciliationDigestRule is a rule a reconciliation digest must pass. Check returns its problems, or none.
type ReconciliationDigestRule interface {
	Check(item *ReconciliationDigest) []string
}

type ReconciliationDigestRequiredLabelRule struct {
	Message string
}

var _ ReconciliationDigestRule = (*ReconciliationDigestRequiredLabelRule)(nil)

func (r *ReconciliationDigestRequiredLabelRule) Check(item *ReconciliationDigest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationDigestCodePrefixRule struct {
	Prefix string
}

var _ ReconciliationDigestRule = (*ReconciliationDigestCodePrefixRule)(nil)

func (r *ReconciliationDigestCodePrefixRule) Check(item *ReconciliationDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type ReconciliationDigestRequiredSummaryRule struct {
	Message string
}

var _ ReconciliationDigestRule = (*ReconciliationDigestRequiredSummaryRule)(nil)

func (r *ReconciliationDigestRequiredSummaryRule) Check(item *ReconciliationDigest) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationDigestRequiredCountryRule struct {
	Message string
}

var _ ReconciliationDigestRule = (*ReconciliationDigestRequiredCountryRule)(nil)

func (r *ReconciliationDigestRequiredCountryRule) Check(item *ReconciliationDigest) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationDigestLabelLengthRule struct {
	MaxLength int
}

var _ ReconciliationDigestRule = (*ReconciliationDigestLabelLengthRule)(nil)

func (r *ReconciliationDigestLabelLengthRule) Check(item *ReconciliationDigest) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// ReconciliationDigestValidator runs every rule of a reconciliation digest.
type ReconciliationDigestValidator struct {
	Rules []ReconciliationDigestRule
}

func (r *ReconciliationDigestValidator) Validate(item *ReconciliationDigest) []string {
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

func (r *ReconciliationDigestValidator) RequireValid(item *ReconciliationDigest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationDigestValidator) ValidateAll(items []*ReconciliationDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationDigestValidator() *ReconciliationDigestValidator {
	return &ReconciliationDigestValidator{
		Rules: []ReconciliationDigestRule{
			&ReconciliationDigestRequiredLabelRule{Message: "reconciliation digest needs an entry"},
			&ReconciliationDigestCodePrefixRule{Prefix: "ACM"},
			&ReconciliationDigestRequiredSummaryRule{Message: "reconciliation digest needs a value"},
			&ReconciliationDigestRequiredCountryRule{Message: "reconciliation digest needs this field"},
			&ReconciliationDigestLabelLengthRule{MaxLength: 16},
		},
	}
}

// ReconciliationDigestStore keeps reconciliation digests by code.
type ReconciliationDigestStore interface {
	Find(code string) (*ReconciliationDigest, bool)
	Save(item *ReconciliationDigest)
	Remove(code string) bool
	List() []*ReconciliationDigest
}

// MemoryReconciliationDigestStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationDigestStore struct {
	Items map[string]*ReconciliationDigest
	Order []string
}

var _ ReconciliationDigestStore = (*MemoryReconciliationDigestStore)(nil)

func (m *MemoryReconciliationDigestStore) Find(code string) (*ReconciliationDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationDigestStore) Save(item *ReconciliationDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationDigestStore) Remove(code string) bool {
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

func (m *MemoryReconciliationDigestStore) List() []*ReconciliationDigest {
	out := []*ReconciliationDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationDigestStore() ReconciliationDigestStore {
	return &MemoryReconciliationDigestStore{Items: map[string]*ReconciliationDigest{}, Order: []string{}}
}

// CachedReconciliationDigestStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationDigestStore struct {
	Inner  ReconciliationDigestStore
	Cache  *cache.TTLCache[*ReconciliationDigest]
	Hits   int
	Misses int
}

var _ ReconciliationDigestStore = (*CachedReconciliationDigestStore)(nil)

func (c *CachedReconciliationDigestStore) Find(code string) (*ReconciliationDigest, bool) {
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

func (c *CachedReconciliationDigestStore) Save(item *ReconciliationDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationDigestStore) List() []*ReconciliationDigest {
	return c.Inner.List()
}

func NewCachedReconciliationDigestStore(inner ReconciliationDigestStore, ttl int, clockValue clock.Clock) ReconciliationDigestStore {
	return &CachedReconciliationDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationDigestQuery selects reconciliation digests. Empty fields match all.
type ReconciliationDigestQuery struct {
	Country     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (r *ReconciliationDigestQuery) Matches(item *ReconciliationDigest) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.Priority < r.MinPriority {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationDigestQuery) Apply(items []*ReconciliationDigest) []*ReconciliationDigest {
	matched := collections.Filter(items, func(candidate *ReconciliationDigest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationDigests(store ReconciliationDigestStore, query *ReconciliationDigestQuery) []*ReconciliationDigest {
	return query.Apply(store.List())
}

// ReconciliationDigestFactor is one step of the reconciliation digest calculation.
type ReconciliationDigestFactor interface {
	Describe() string
	Adjust(item *ReconciliationDigest, value float64) float64
}

type CapReconciliationDigestAdjuster struct {
	Cap float64
}

var _ ReconciliationDigestFactor = (*CapReconciliationDigestAdjuster)(nil)

func (c *CapReconciliationDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationDigestAdjuster) Adjust(item *ReconciliationDigest, value float64) float64 {
	return min(value, c.Cap)
}

type ReconciliationDigestPriorityOffsetAdjuster struct {
	Weight float64
}

var _ ReconciliationDigestFactor = (*ReconciliationDigestPriorityOffsetAdjuster)(nil)

func (r *ReconciliationDigestPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", r.Weight)
}

func (r *ReconciliationDigestPriorityOffsetAdjuster) Adjust(item *ReconciliationDigest, value float64) float64 {
	return value + float64(item.Priority)*r.Weight
}

type TieredReconciliationDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationDigestFactor = (*TieredReconciliationDigestAdjuster)(nil)

func (trda *TieredReconciliationDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trda.Bounds))
}

func (trda *TieredReconciliationDigestAdjuster) Adjust(item *ReconciliationDigest, value float64) float64 {
	for index := range len(trda.Bounds) {
		if value <= trda.Bounds[index] && index < len(trda.Rates) {
			return value * trda.Rates[index]
		}
	}
	return value
}

type FlaggedReconciliationDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ReconciliationDigestFactor = (*FlaggedReconciliationDigestAdjuster)(nil)

func (f *FlaggedReconciliationDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedReconciliationDigestAdjuster) Adjust(item *ReconciliationDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingReconciliationDigestAdjuster struct {
	Step float64
}

var _ ReconciliationDigestFactor = (*RoundingReconciliationDigestAdjuster)(nil)

func (r *RoundingReconciliationDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationDigestAdjuster) Adjust(item *ReconciliationDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentReconciliationDigestAdjuster struct {
	Percent float64
}

var _ ReconciliationDigestFactor = (*PercentReconciliationDigestAdjuster)(nil)

func (p *PercentReconciliationDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationDigestAdjuster) Adjust(item *ReconciliationDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// ReconciliationDigestEngine runs the reconciliation digest steps in order and keeps a trace of each.
type ReconciliationDigestEngine struct {
	Steps   []ReconciliationDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationDigestEngine) Price(item *ReconciliationDigest) float64 {
	current := item.MeasuredValue()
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

func (r *ReconciliationDigestEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationDigestEngine) EvaluateAll(items []*ReconciliationDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultReconciliationDigestEngine(flagsValue *flags.Registry) *ReconciliationDigestEngine {
	return &ReconciliationDigestEngine{
		Steps: []ReconciliationDigestFactor{
			&CapReconciliationDigestAdjuster{Cap: 35862.0},
			&ReconciliationDigestPriorityOffsetAdjuster{Weight: 0.19},
			&TieredReconciliationDigestAdjuster{Bounds: []float64{4433.0, 5057.0}, Rates: []float64{0.95, 1.12}},
			&FlaggedReconciliationDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "reconciliation-digest-capped",
				Percent: 4.6,
			},
			&RoundingReconciliationDigestAdjuster{Step: 0.25},
			&PercentReconciliationDigestAdjuster{Percent: -13.1},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 66074.8,
	}
}

// ReconciliationDigestView how screens and exports show a reconciliation digest.
type ReconciliationDigestView struct {
	CodeText    string
	Label       string
	Priority    string
	SummaryText string
	Country     string
	StatusLabel string
}

func ToReconciliationDigestView(item *ReconciliationDigest) *ReconciliationDigestView {
	return &ReconciliationDigestView{
		CodeText:    item.Code,
		Label:       item.Label,
		Priority:    strconv.Itoa(item.Priority),
		SummaryText: item.Summary,
		Country:     text.Truncate(item.Country, 80),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationDigestViews(items []*ReconciliationDigest) []*ReconciliationDigestView {
	views := []*ReconciliationDigestView{}
	for _, item := range items {
		views = append(views, ToReconciliationDigestView(item))
	}
	return views
}

func SumReconciliationDigestView(view *ReconciliationDigestView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	return float64(parsedPriority), nil
}

// ReconciliationDigestDesk moves reconciliation digests through their life cycle and keeps a journal of what
// it did.
type ReconciliationDigestDesk struct {
	Store     ReconciliationDigestStore
	Validator *ReconciliationDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationDigestEngine
}

func (r *ReconciliationDigestDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationDigestDesk) Open(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation digest %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationDigestStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *ReconciliationDigestDesk) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation digest %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationDigestStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *ReconciliationDigestDesk) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation digest %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationDigestDesk) Audit(cutoff int) int {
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

func NewReconciliationDigestDesk(store ReconciliationDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *ReconciliationDigestDesk {
	return &ReconciliationDigestDesk{
		Store:     store,
		Validator: DefaultReconciliationDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationDigestEngine(flagsValue),
	}
}

// ProbeReconciliationDigest runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationDigest() int {
	policy := retry.DefaultPolicy("reconciliation-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ReconciliationDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func MergeReconciliationDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ReconciliationDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
