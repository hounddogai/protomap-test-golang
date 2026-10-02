// Package proposal holds the weighted onboarding proposal records of vendorhub's onboarding work, and the
// rules, stores, and calculations around them.
package proposal

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedOnboardingProposalStatus where a weighted onboarding proposal is in its life cycle.
type WeightedOnboardingProposalStatus string

const (
	WeightedOnboardingProposalStatusRequested WeightedOnboardingProposalStatus = "requested"
	WeightedOnboardingProposalStatusGranted   WeightedOnboardingProposalStatus = "granted"
	WeightedOnboardingProposalStatusRevoked   WeightedOnboardingProposalStatus = "revoked"
	WeightedOnboardingProposalStatusExpired   WeightedOnboardingProposalStatus = "expired"
)

// WeightedOnboardingProposal is a weighted onboarding proposal as the onboarding team keeps it.
type WeightedOnboardingProposal struct {
	Code     string
	Label    string
	Unit     string
	PackSize int
	VendorID string
	Status   WeightedOnboardingProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedOnboardingProposal) IsTerminal() bool {
	switch w.Status {
	case WeightedOnboardingProposalStatusExpired:
		return true
	}
	return false
}

func (w *WeightedOnboardingProposal) CanMoveTo(next WeightedOnboardingProposalStatus) bool {
	switch w.Status {
	case WeightedOnboardingProposalStatusRequested:
		return next == WeightedOnboardingProposalStatusRevoked || next == WeightedOnboardingProposalStatusExpired
	case WeightedOnboardingProposalStatusGranted:
		return next == WeightedOnboardingProposalStatusRevoked
	case WeightedOnboardingProposalStatusRevoked:
		switch next {
		case WeightedOnboardingProposalStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (w *WeightedOnboardingProposal) MoveTo(next WeightedOnboardingProposalStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted onboarding proposal %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedOnboardingProposal) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Label)
}

func (w *WeightedOnboardingProposal) MeasuredValue() float64 {
	return float64(w.PackSize)
}

func (w *WeightedOnboardingProposal) Copy() *WeightedOnboardingProposal {
	return &WeightedOnboardingProposal{
		Code:     w.Code,
		Label:    w.Label,
		Unit:     w.Unit,
		PackSize: w.PackSize,
		VendorID: w.VendorID,
		Status:   w.Status,
	}
}

func (w *WeightedOnboardingProposal) GroupKey() string {
	return text.Normalize(w.Unit)
}

// NewWeightedOnboardingProposal starts a weighted onboarding proposal in status requested.
func NewWeightedOnboardingProposal(code string, label string) *WeightedOnboardingProposal {
	return &WeightedOnboardingProposal{
		Code:     code,
		Label:    label,
		Unit:     "",
		PackSize: 0,
		VendorID: "",
		Status:   WeightedOnboardingProposalStatusRequested,
	}
}

// WeightedOnboardingProposalRule is a rule a weighted onboarding proposal must pass. Check returns its
// problems, or none.
type WeightedOnboardingProposalRule interface {
	Check(item *WeightedOnboardingProposal) []string
}

type WeightedOnboardingProposalAllowedVendorIDRule struct {
	Allowed []string
}

var _ WeightedOnboardingProposalRule = (*WeightedOnboardingProposalAllowedVendorIDRule)(nil)

func (w *WeightedOnboardingProposalAllowedVendorIDRule) Check(item *WeightedOnboardingProposal) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.VendorID)) {
		return []string{fmt.Sprintf("vendor id %v is below minimum", item.VendorID)}
	}
	return []string{}
}

type WeightedOnboardingProposalRequiredLabelRule struct {
	Message string
}

var _ WeightedOnboardingProposalRule = (*WeightedOnboardingProposalRequiredLabelRule)(nil)

func (w *WeightedOnboardingProposalRequiredLabelRule) Check(item *WeightedOnboardingProposal) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WeightedOnboardingProposalPackSizeRangeRule struct {
	Min int
	Max int
}

var _ WeightedOnboardingProposalRule = (*WeightedOnboardingProposalPackSizeRangeRule)(nil)

func (w *WeightedOnboardingProposalPackSizeRangeRule) Check(item *WeightedOnboardingProposal) []string {
	value := item.PackSize
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, w.Max))
	}
	return problems
}

// WeightedOnboardingProposalValidator runs every rule of a weighted onboarding proposal.
type WeightedOnboardingProposalValidator struct {
	Rules []WeightedOnboardingProposalRule
}

func (w *WeightedOnboardingProposalValidator) Validate(item *WeightedOnboardingProposal) []string {
	problems := []string{}
	for _, rule := range w.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (w *WeightedOnboardingProposalValidator) RequireValid(item *WeightedOnboardingProposal) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WeightedOnboardingProposalValidator) ValidateAll(items []*WeightedOnboardingProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWeightedOnboardingProposalValidator() *WeightedOnboardingProposalValidator {
	return &WeightedOnboardingProposalValidator{
		Rules: []WeightedOnboardingProposalRule{
			&WeightedOnboardingProposalAllowedVendorIDRule{Allowed: []string{"global", "fallback"}},
			&WeightedOnboardingProposalRequiredLabelRule{Message: "weighted onboarding proposal needs a value"},
			&WeightedOnboardingProposalPackSizeRangeRule{Min: 32, Max: 86400},
		},
	}
}

// WeightedOnboardingProposalStore keeps weighted onboarding proposals by code.
type WeightedOnboardingProposalStore interface {
	Find(code string) (*WeightedOnboardingProposal, bool)
	Save(item *WeightedOnboardingProposal)
	Remove(code string) bool
	List() []*WeightedOnboardingProposal
}

// MemoryWeightedOnboardingProposalStore keeps records in memory, in the order they were first saved.
type MemoryWeightedOnboardingProposalStore struct {
	Items map[string]*WeightedOnboardingProposal
	Order []string
}

var _ WeightedOnboardingProposalStore = (*MemoryWeightedOnboardingProposalStore)(nil)

func (m *MemoryWeightedOnboardingProposalStore) Find(code string) (*WeightedOnboardingProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedOnboardingProposalStore) Save(item *WeightedOnboardingProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedOnboardingProposalStore) Remove(code string) bool {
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

func (m *MemoryWeightedOnboardingProposalStore) List() []*WeightedOnboardingProposal {
	out := []*WeightedOnboardingProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedOnboardingProposalStore() WeightedOnboardingProposalStore {
	return &MemoryWeightedOnboardingProposalStore{
		Items: map[string]*WeightedOnboardingProposal{},
		Order: []string{},
	}
}

// CachedWeightedOnboardingProposalStore serves reads from a short-lived cache in front of another store.
type CachedWeightedOnboardingProposalStore struct {
	Inner  WeightedOnboardingProposalStore
	Cache  *cache.TTLCache[*WeightedOnboardingProposal]
	Hits   int
	Misses int
}

var _ WeightedOnboardingProposalStore = (*CachedWeightedOnboardingProposalStore)(nil)

func (c *CachedWeightedOnboardingProposalStore) Find(code string) (*WeightedOnboardingProposal, bool) {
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

func (c *CachedWeightedOnboardingProposalStore) Save(item *WeightedOnboardingProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedOnboardingProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedOnboardingProposalStore) List() []*WeightedOnboardingProposal {
	return c.Inner.List()
}

func NewCachedWeightedOnboardingProposalStore(inner WeightedOnboardingProposalStore, ttl int, clockValue clock.Clock) WeightedOnboardingProposalStore {
	return &CachedWeightedOnboardingProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedOnboardingProposal](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedOnboardingProposalQuery selects weighted onboarding proposals. Empty fields match all.
type WeightedOnboardingProposalQuery struct {
	Unit        string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (w *WeightedOnboardingProposalQuery) Matches(item *WeightedOnboardingProposal) bool {
	if w.Unit != "" && text.Normalize(item.Unit) != text.Normalize(w.Unit) {
		return false
	}
	if item.PackSize < w.MinPackSize {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedOnboardingProposalQuery) Apply(items []*WeightedOnboardingProposal) []*WeightedOnboardingProposal {
	matched := collections.Filter(items, func(candidate *WeightedOnboardingProposal) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedOnboardingProposals(store WeightedOnboardingProposalStore, query *WeightedOnboardingProposalQuery) []*WeightedOnboardingProposal {
	return query.Apply(store.List())
}

// WeightedOnboardingProposalStep is one step of the weighted onboarding proposal calculation.
type WeightedOnboardingProposalStep interface {
	Describe() string
	Adjust(item *WeightedOnboardingProposal, value float64) float64
}

type MinimumWeightedOnboardingProposalAdjuster struct {
	Minimum float64
}

var _ WeightedOnboardingProposalStep = (*MinimumWeightedOnboardingProposalAdjuster)(nil)

func (m *MinimumWeightedOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedOnboardingProposalAdjuster) Adjust(item *WeightedOnboardingProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentWeightedOnboardingProposalAdjuster struct {
	Percent float64
}

var _ WeightedOnboardingProposalStep = (*PercentWeightedOnboardingProposalAdjuster)(nil)

func (p *PercentWeightedOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedOnboardingProposalAdjuster) Adjust(item *WeightedOnboardingProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapWeightedOnboardingProposalAdjuster struct {
	Cap float64
}

var _ WeightedOnboardingProposalStep = (*CapWeightedOnboardingProposalAdjuster)(nil)

func (c *CapWeightedOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWeightedOnboardingProposalAdjuster) Adjust(item *WeightedOnboardingProposal, value float64) float64 {
	return min(value, c.Cap)
}

type WeightedOnboardingProposalPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ WeightedOnboardingProposalStep = (*WeightedOnboardingProposalPackSizeOffsetAdjuster)(nil)

func (w *WeightedOnboardingProposalPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", w.Weight)
}

func (w *WeightedOnboardingProposalPackSizeOffsetAdjuster) Adjust(item *WeightedOnboardingProposal, value float64) float64 {
	return value + float64(item.PackSize)*w.Weight
}

type TieredWeightedOnboardingProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ WeightedOnboardingProposalStep = (*TieredWeightedOnboardingProposalAdjuster)(nil)

func (twopa *TieredWeightedOnboardingProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(twopa.Bounds))
}

func (twopa *TieredWeightedOnboardingProposalAdjuster) Adjust(item *WeightedOnboardingProposal, value float64) float64 {
	for index := range len(twopa.Bounds) {
		if value <= twopa.Bounds[index] && index < len(twopa.Rates) {
			return value * twopa.Rates[index]
		}
	}
	return value
}

type UnitWeightedOnboardingProposalAdjuster struct {
	Factors map[string]float64
}

var _ WeightedOnboardingProposalStep = (*UnitWeightedOnboardingProposalAdjuster)(nil)

func (u *UnitWeightedOnboardingProposalAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitWeightedOnboardingProposalAdjuster) Adjust(item *WeightedOnboardingProposal, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedOnboardingProposalEngine runs the weighted onboarding proposal steps in order and keeps a trace of
// each.
type WeightedOnboardingProposalEngine struct {
	Steps   []WeightedOnboardingProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedOnboardingProposalEngine) Evaluate(item *WeightedOnboardingProposal) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WeightedOnboardingProposalEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedOnboardingProposalEngine) EvaluateAll(items []*WeightedOnboardingProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Evaluate(item)
	}
	return results
}

func DefaultWeightedOnboardingProposalEngine() *WeightedOnboardingProposalEngine {
	return &WeightedOnboardingProposalEngine{
		Steps: []WeightedOnboardingProposalStep{
			&MinimumWeightedOnboardingProposalAdjuster{Minimum: 42.6},
			&PercentWeightedOnboardingProposalAdjuster{Percent: 13.0},
			&CapWeightedOnboardingProposalAdjuster{Cap: 19404.0},
			&WeightedOnboardingProposalPackSizeOffsetAdjuster{Weight: 0.19},
			&TieredWeightedOnboardingProposalAdjuster{
				Bounds: []float64{2765.0, 3258.0, 4403.0, 7921.0},
				Rates:  []float64{1.11, 0.91, 1.04, 1.12},
			},
			&UnitWeightedOnboardingProposalAdjuster{Factors: map[string]float64{"north": 1.07}},
		},
		Trace:   []string{},
		Floor:   2.8,
		Ceiling: 79225.7,
	}
}

// WeightedOnboardingProposalReport totals of weighted onboarding proposals by unit.
type WeightedOnboardingProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WeightedOnboardingProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WeightedOnboardingProposalReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWeightedOnboardingProposalReport(title string, items []*WeightedOnboardingProposal, clockValue clock.Clock) *WeightedOnboardingProposalReport {
	groups := collections.GroupBy(items, func(entry *WeightedOnboardingProposal) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WeightedOnboardingProposal) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WeightedOnboardingProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// WeightedOnboardingProposalService moves weighted onboarding proposals through their life cycle and keeps a
// journal of what it did.
type WeightedOnboardingProposalService struct {
	Store     WeightedOnboardingProposalStore
	Validator *WeightedOnboardingProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *WeightedOnboardingProposalEngine
}

func (w *WeightedOnboardingProposalService) note(message string) {
	w.Journal = append(w.Journal, fmt.Sprintf("%v %v", w.Clock.Now(), message))
}

func (w *WeightedOnboardingProposalService) Open(code string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted onboarding proposal %v not found", code)
	}
	if err := w.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(WeightedOnboardingProposalStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (w *WeightedOnboardingProposalService) Finish(code string, reason string) error {
	item, ok := w.Store.Find(code)
	if !ok {
		return fmt.Errorf("weighted onboarding proposal %v not found", code)
	}
	if item.IsTerminal() {
		w.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(WeightedOnboardingProposalStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	w.Store.Save(item)
	w.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (w *WeightedOnboardingProposalService) Score(code string) (float64, error) {
	item, ok := w.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("weighted onboarding proposal %v not found", code)
	}
	result := w.Engine.Evaluate(item)
	w.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (w *WeightedOnboardingProposalService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range w.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := w.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		w.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewWeightedOnboardingProposalService(store WeightedOnboardingProposalStore, clockValue clock.Clock) *WeightedOnboardingProposalService {
	return &WeightedOnboardingProposalService{
		Store:     store,
		Validator: DefaultWeightedOnboardingProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultWeightedOnboardingProposalEngine(),
	}
}

// ClassifyWeightedOnboardingProposal names the band a weighted onboarding proposal score falls in.
func ClassifyWeightedOnboardingProposal(score float64) string {
	if score < 5.0 {
		return "medium"
	}
	if score < 11.0 {
		return "critical"
	}
	if score < 23.4 {
		return "low"
	}
	if score < 82.5 {
		return "high"
	}
	return "elevated"
}

// ProbeWeightedOnboardingProposal runs the default retry policy against a probe that succeeds late.
func ProbeWeightedOnboardingProposal() int {
	policy := retry.DefaultPolicy("weighted-onboarding-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWeightedOnboardingProposalCode puts a weighted onboarding proposal code in its canonical WOP-
// form.
func NormalizeWeightedOnboardingProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WOP-") {
		return clean
	}
	return fmt.Sprintf("WOP-%v", strings.ReplaceAll(clean, " ", "-"))
}
