// Package claim holds the pending pickup slot claim records of omnichannel's pickup slot work, and the rules,
// stores, and calculations around them.
package claim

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

// PendingPickupSlotClaimStatus where a pending pickup slot claim is in its life cycle.
type PendingPickupSlotClaimStatus string

const (
	PendingPickupSlotClaimStatusDraft     PendingPickupSlotClaimStatus = "draft"
	PendingPickupSlotClaimStatusPending   PendingPickupSlotClaimStatus = "pending"
	PendingPickupSlotClaimStatusActive    PendingPickupSlotClaimStatus = "active"
	PendingPickupSlotClaimStatusSuspended PendingPickupSlotClaimStatus = "suspended"
	PendingPickupSlotClaimStatusClosed    PendingPickupSlotClaimStatus = "closed"
)

// PendingPickupSlotClaim is the record of a pending pickup slot claim and its current status.
type PendingPickupSlotClaim struct {
	Code       string
	Title      string
	Weight     float64
	WindowDays int
	Score      float64
	Budget     float64
	Locale     string
	VendorID   string
	Status     PendingPickupSlotClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingPickupSlotClaim) IsTerminal() bool {
	switch p.Status {
	case PendingPickupSlotClaimStatusClosed:
		return true
	}
	return false
}

func (p *PendingPickupSlotClaim) CanMoveTo(next PendingPickupSlotClaimStatus) bool {
	switch p.Status {
	case PendingPickupSlotClaimStatusDraft:
		return next == PendingPickupSlotClaimStatusActive || next == PendingPickupSlotClaimStatusSuspended
	case PendingPickupSlotClaimStatusPending:
		return next == PendingPickupSlotClaimStatusActive || next == PendingPickupSlotClaimStatusClosed
	case PendingPickupSlotClaimStatusActive:
		switch next {
		case PendingPickupSlotClaimStatusSuspended:
			return true
		}
		return false
	case PendingPickupSlotClaimStatusSuspended:
		return next == PendingPickupSlotClaimStatusClosed
	}
	return false
}

func (p *PendingPickupSlotClaim) MoveTo(next PendingPickupSlotClaimStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending pickup slot claim %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingPickupSlotClaim) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Title)
}

func (p *PendingPickupSlotClaim) AdjustedExposure() float64 {
	return math.Round((float64(p.WindowDays)+p.Budget)*100) / 100
}

func (p *PendingPickupSlotClaim) Copy() *PendingPickupSlotClaim {
	return &PendingPickupSlotClaim{
		Code:       p.Code,
		Title:      p.Title,
		Weight:     p.Weight,
		WindowDays: p.WindowDays,
		Score:      p.Score,
		Budget:     p.Budget,
		Locale:     p.Locale,
		VendorID:   p.VendorID,
		Status:     p.Status,
	}
}

func (p *PendingPickupSlotClaim) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPendingPickupSlotClaim starts a pending pickup slot claim in status draft.
func NewPendingPickupSlotClaim(code string, title string) *PendingPickupSlotClaim {
	return &PendingPickupSlotClaim{
		Code:       code,
		Title:      title,
		Weight:     0.0,
		WindowDays: 0,
		Score:      0.0,
		Budget:     0.0,
		Locale:     "",
		VendorID:   "",
		Status:     PendingPickupSlotClaimStatusDraft,
	}
}

// PendingPickupSlotClaimRule is a rule a pending pickup slot claim must pass. Check returns its problems, or
// none.
type PendingPickupSlotClaimRule interface {
	Check(item *PendingPickupSlotClaim) []string
}

type PendingPickupSlotClaimBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PendingPickupSlotClaimRule = (*PendingPickupSlotClaimBudgetRangeRule)(nil)

func (p *PendingPickupSlotClaimBudgetRangeRule) Check(item *PendingPickupSlotClaim) []string {
	value := item.Budget
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingPickupSlotClaimRequiredCodeRule struct {
	Message string
}

var _ PendingPickupSlotClaimRule = (*PendingPickupSlotClaimRequiredCodeRule)(nil)

func (p *PendingPickupSlotClaimRequiredCodeRule) Check(item *PendingPickupSlotClaim) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingPickupSlotClaimVendorIDLengthRule struct {
	MaxLength int
}

var _ PendingPickupSlotClaimRule = (*PendingPickupSlotClaimVendorIDLengthRule)(nil)

func (p *PendingPickupSlotClaimVendorIDLengthRule) Check(item *PendingPickupSlotClaim) []string {
	size := len(item.VendorID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingPickupSlotClaimCodePrefixRule struct {
	Prefix string
}

var _ PendingPickupSlotClaimRule = (*PendingPickupSlotClaimCodePrefixRule)(nil)

func (p *PendingPickupSlotClaimCodePrefixRule) Check(item *PendingPickupSlotClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingPickupSlotClaimScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PendingPickupSlotClaimRule = (*PendingPickupSlotClaimScoreRangeRule)(nil)

func (p *PendingPickupSlotClaimScoreRangeRule) Check(item *PendingPickupSlotClaim) []string {
	value := item.Score
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, p.Max))
	}
	return problems
}

type PendingPickupSlotClaimRequiredVendorIDRule struct {
	Message string
}

var _ PendingPickupSlotClaimRule = (*PendingPickupSlotClaimRequiredVendorIDRule)(nil)

func (p *PendingPickupSlotClaimRequiredVendorIDRule) Check(item *PendingPickupSlotClaim) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingPickupSlotClaimValidator runs every rule of a pending pickup slot claim.
type PendingPickupSlotClaimValidator struct {
	Rules []PendingPickupSlotClaimRule
}

func (p *PendingPickupSlotClaimValidator) Validate(item *PendingPickupSlotClaim) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingPickupSlotClaimValidator) RequireValid(item *PendingPickupSlotClaim) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingPickupSlotClaimValidator) ValidateAll(items []*PendingPickupSlotClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingPickupSlotClaimValidator() *PendingPickupSlotClaimValidator {
	return &PendingPickupSlotClaimValidator{
		Rules: []PendingPickupSlotClaimRule{
			&PendingPickupSlotClaimBudgetRangeRule{Min: 6.4, Max: 399.4},
			&PendingPickupSlotClaimRequiredCodeRule{Message: "pending pickup slot claim needs a value"},
			&PendingPickupSlotClaimVendorIDLengthRule{MaxLength: 120},
			&PendingPickupSlotClaimCodePrefixRule{Prefix: "OPS"},
			&PendingPickupSlotClaimScoreRangeRule{Min: 6.2, Max: 1452.1},
			&PendingPickupSlotClaimRequiredVendorIDRule{Message: "pending pickup slot claim needs this field"},
		},
	}
}

// PendingPickupSlotClaimStore keeps pending pickup slot claims by code.
type PendingPickupSlotClaimStore interface {
	Find(code string) (*PendingPickupSlotClaim, bool)
	Save(item *PendingPickupSlotClaim)
	Remove(code string) bool
	List() []*PendingPickupSlotClaim
}

// MemoryPendingPickupSlotClaimStore keeps records in memory, in the order they were first saved.
type MemoryPendingPickupSlotClaimStore struct {
	Items map[string]*PendingPickupSlotClaim
	Order []string
}

var _ PendingPickupSlotClaimStore = (*MemoryPendingPickupSlotClaimStore)(nil)

func (m *MemoryPendingPickupSlotClaimStore) Find(code string) (*PendingPickupSlotClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingPickupSlotClaimStore) Save(item *PendingPickupSlotClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingPickupSlotClaimStore) Remove(code string) bool {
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

func (m *MemoryPendingPickupSlotClaimStore) List() []*PendingPickupSlotClaim {
	out := []*PendingPickupSlotClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingPickupSlotClaimStore() PendingPickupSlotClaimStore {
	return &MemoryPendingPickupSlotClaimStore{Items: map[string]*PendingPickupSlotClaim{}, Order: []string{}}
}

// CachedPendingPickupSlotClaimStore serves reads from a short-lived cache in front of another store.
type CachedPendingPickupSlotClaimStore struct {
	Inner  PendingPickupSlotClaimStore
	Cache  *cache.TTLCache[*PendingPickupSlotClaim]
	Hits   int
	Misses int
}

var _ PendingPickupSlotClaimStore = (*CachedPendingPickupSlotClaimStore)(nil)

func (c *CachedPendingPickupSlotClaimStore) Find(code string) (*PendingPickupSlotClaim, bool) {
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

func (c *CachedPendingPickupSlotClaimStore) Save(item *PendingPickupSlotClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingPickupSlotClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingPickupSlotClaimStore) List() []*PendingPickupSlotClaim {
	return c.Inner.List()
}

func NewCachedPendingPickupSlotClaimStore(inner PendingPickupSlotClaimStore, ttl int, clockValue clock.Clock) PendingPickupSlotClaimStore {
	return &CachedPendingPickupSlotClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingPickupSlotClaim](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingPickupSlotClaimQuery selects pending pickup slot claims. Empty fields match all.
type PendingPickupSlotClaimQuery struct {
	Locale    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (p *PendingPickupSlotClaimQuery) Matches(item *PendingPickupSlotClaim) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.Budget < p.MinBudget {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingPickupSlotClaimQuery) Apply(items []*PendingPickupSlotClaim) []*PendingPickupSlotClaim {
	matched := collections.Filter(items, func(candidate *PendingPickupSlotClaim) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingPickupSlotClaims(store PendingPickupSlotClaimStore, query *PendingPickupSlotClaimQuery) []*PendingPickupSlotClaim {
	return query.Apply(store.List())
}

// PendingPickupSlotClaimFactor is one step of the pending pickup slot claim calculation.
type PendingPickupSlotClaimFactor interface {
	Describe() string
	Adjust(item *PendingPickupSlotClaim, value float64) float64
}

type RoundingPendingPickupSlotClaimAdjuster struct {
	Step float64
}

var _ PendingPickupSlotClaimFactor = (*RoundingPendingPickupSlotClaimAdjuster)(nil)

func (r *RoundingPendingPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingPickupSlotClaimAdjuster) Adjust(item *PendingPickupSlotClaim, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPendingPickupSlotClaimAdjuster struct {
	Cap float64
}

var _ PendingPickupSlotClaimFactor = (*CapPendingPickupSlotClaimAdjuster)(nil)

func (c *CapPendingPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingPickupSlotClaimAdjuster) Adjust(item *PendingPickupSlotClaim, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPendingPickupSlotClaimAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingPickupSlotClaimFactor = (*FlaggedPendingPickupSlotClaimAdjuster)(nil)

func (f *FlaggedPendingPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingPickupSlotClaimAdjuster) Adjust(item *PendingPickupSlotClaim, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumPendingPickupSlotClaimAdjuster struct {
	Minimum float64
}

var _ PendingPickupSlotClaimFactor = (*MinimumPendingPickupSlotClaimAdjuster)(nil)

func (m *MinimumPendingPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingPickupSlotClaimAdjuster) Adjust(item *PendingPickupSlotClaim, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredPendingPickupSlotClaimAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingPickupSlotClaimFactor = (*TieredPendingPickupSlotClaimAdjuster)(nil)

func (tppsca *TieredPendingPickupSlotClaimAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tppsca.Bounds))
}

func (tppsca *TieredPendingPickupSlotClaimAdjuster) Adjust(item *PendingPickupSlotClaim, value float64) float64 {
	for index := range len(tppsca.Bounds) {
		if value <= tppsca.Bounds[index] && index < len(tppsca.Rates) {
			return value * tppsca.Rates[index]
		}
	}
	return value
}

// PendingPickupSlotClaimEngine runs the pending pickup slot claim steps in order and keeps a trace of each.
type PendingPickupSlotClaimEngine struct {
	Steps   []PendingPickupSlotClaimFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingPickupSlotClaimEngine) Evaluate(item *PendingPickupSlotClaim) float64 {
	current := item.AdjustedExposure()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingPickupSlotClaimEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingPickupSlotClaimEngine) EvaluateAll(items []*PendingPickupSlotClaim) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Evaluate(item)
	}
	return results
}

func DefaultPendingPickupSlotClaimEngine(flagsValue *flags.Registry) *PendingPickupSlotClaimEngine {
	return &PendingPickupSlotClaimEngine{
		Steps: []PendingPickupSlotClaimFactor{
			&RoundingPendingPickupSlotClaimAdjuster{Step: 0.1},
			&CapPendingPickupSlotClaimAdjuster{Cap: 44933.0},
			&FlaggedPendingPickupSlotClaimAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-pickup-slot-claim-regional",
				Percent: 3.5,
			},
			&MinimumPendingPickupSlotClaimAdjuster{Minimum: 12.5},
			&TieredPendingPickupSlotClaimAdjuster{
				Bounds: []float64{694.0, 2885.0, 8619.0, 8769.0},
				Rates:  []float64{0.81, 0.87, 1.02, 1.12},
			},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 13170.5,
	}
}

// PendingPickupSlotClaimView how screens and exports show a pending pickup slot claim.
type PendingPickupSlotClaimView struct {
	Code        string
	Title       string
	Weight      string
	WindowDays  string
	ScoreText   string
	Budget      string
	LocaleText  string
	VendorID    string
	StatusLabel string
}

func ToPendingPickupSlotClaimView(item *PendingPickupSlotClaim) *PendingPickupSlotClaimView {
	return &PendingPickupSlotClaimView{
		Code:        item.Code,
		Title:       item.Title,
		Weight:      strconv.FormatFloat(item.Weight, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		LocaleText:  item.Locale,
		VendorID:    item.VendorID,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingPickupSlotClaimViews(items []*PendingPickupSlotClaim) []*PendingPickupSlotClaimView {
	views := []*PendingPickupSlotClaimView{}
	for _, item := range items {
		views = append(views, ToPendingPickupSlotClaimView(item))
	}
	return views
}

func SumPendingPickupSlotClaimView(view *PendingPickupSlotClaimView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedWeight + float64(parsedWindowDays) + parsedScore, nil
}

// PendingPickupSlotClaimWorkflow moves pending pickup slot claims through their life cycle and keeps a
// journal of what it did.
type PendingPickupSlotClaimWorkflow struct {
	Store     PendingPickupSlotClaimStore
	Validator *PendingPickupSlotClaimValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingPickupSlotClaimEngine
}

func (p *PendingPickupSlotClaimWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingPickupSlotClaimWorkflow) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending pickup slot claim %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingPickupSlotClaimStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (p *PendingPickupSlotClaimWorkflow) Close(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending pickup slot claim %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingPickupSlotClaimStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (p *PendingPickupSlotClaimWorkflow) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending pickup slot claim %v not found", code)
	}
	result := p.Engine.Evaluate(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingPickupSlotClaimWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingPickupSlotClaimWorkflow(store PendingPickupSlotClaimStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingPickupSlotClaimWorkflow {
	return &PendingPickupSlotClaimWorkflow{
		Store:     store,
		Validator: DefaultPendingPickupSlotClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingPickupSlotClaimEngine(flagsValue),
	}
}

func PendingPickupSlotClaimWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.96
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergePendingPickupSlotClaimLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PendingPickupSlotClaimSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

func PendingPickupSlotClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
