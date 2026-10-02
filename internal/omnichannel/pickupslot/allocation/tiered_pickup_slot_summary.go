package allocation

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

// TieredPickupSlotSummaryStatus where a tiered pickup slot summary is in its life cycle.
type TieredPickupSlotSummaryStatus string

const (
	TieredPickupSlotSummaryStatusCreated   TieredPickupSlotSummaryStatus = "created"
	TieredPickupSlotSummaryStatusValidated TieredPickupSlotSummaryStatus = "validated"
	TieredPickupSlotSummaryStatusPublished TieredPickupSlotSummaryStatus = "published"
	TieredPickupSlotSummaryStatusRetired   TieredPickupSlotSummaryStatus = "retired"
)

// TieredPickupSlotSummary is the record of a tiered pickup slot summary and its current status.
type TieredPickupSlotSummary struct {
	Code         string
	Label        string
	Category     string
	Sequence     int
	Unit         string
	LeadTimeDays int
	PromoCode    string
	Status       TieredPickupSlotSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpss *TieredPickupSlotSummary) IsTerminal() bool {
	switch tpss.Status {
	case TieredPickupSlotSummaryStatusRetired:
		return true
	}
	return false
}

func (tpss *TieredPickupSlotSummary) CanMoveTo(next TieredPickupSlotSummaryStatus) bool {
	switch tpss.Status {
	case TieredPickupSlotSummaryStatusCreated:
		return next == TieredPickupSlotSummaryStatusPublished || next == TieredPickupSlotSummaryStatusRetired
	case TieredPickupSlotSummaryStatusValidated:
		return next == TieredPickupSlotSummaryStatusPublished || next == TieredPickupSlotSummaryStatusRetired
	case TieredPickupSlotSummaryStatusPublished:
		switch next {
		case TieredPickupSlotSummaryStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (tpss *TieredPickupSlotSummary) MoveTo(next TieredPickupSlotSummaryStatus) error {
	if !tpss.CanMoveTo(next) {
		return fmt.Errorf("tiered pickup slot summary %v cannot move from %v to %v", tpss.Code, tpss.Status, next)
	}
	tpss.Status = next
	return nil
}

func (tpss *TieredPickupSlotSummary) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", tpss.Code, tpss.Label)
}

func (tpss *TieredPickupSlotSummary) AdjustedVolume() float64 {
	return math.Round(float64(tpss.Sequence)*float64(tpss.LeadTimeDays)*100) / 100
}

func (tpss *TieredPickupSlotSummary) Copy() *TieredPickupSlotSummary {
	return &TieredPickupSlotSummary{
		Code:         tpss.Code,
		Label:        tpss.Label,
		Category:     tpss.Category,
		Sequence:     tpss.Sequence,
		Unit:         tpss.Unit,
		LeadTimeDays: tpss.LeadTimeDays,
		PromoCode:    tpss.PromoCode,
		Status:       tpss.Status,
	}
}

func (tpss *TieredPickupSlotSummary) GroupKey() string {
	return text.Normalize(tpss.Category)
}

// NewTieredPickupSlotSummary starts a tiered pickup slot summary in status created.
func NewTieredPickupSlotSummary(code string, label string) *TieredPickupSlotSummary {
	return &TieredPickupSlotSummary{
		Code:         code,
		Label:        label,
		Category:     "",
		Sequence:     0,
		Unit:         "",
		LeadTimeDays: 0,
		PromoCode:    "",
		Status:       TieredPickupSlotSummaryStatusCreated,
	}
}

// TieredPickupSlotSummaryRule is a rule a tiered pickup slot summary must pass. Check returns its problems,
// or none.
type TieredPickupSlotSummaryRule interface {
	Check(item *TieredPickupSlotSummary) []string
}

type TieredPickupSlotSummaryRequiredLabelRule struct {
	Message string
}

var _ TieredPickupSlotSummaryRule = (*TieredPickupSlotSummaryRequiredLabelRule)(nil)

func (tpssrlr *TieredPickupSlotSummaryRequiredLabelRule) Check(item *TieredPickupSlotSummary) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{tpssrlr.Message}
	}
	return []string{}
}

type TieredPickupSlotSummaryRequiredCategoryRule struct {
	Message string
}

var _ TieredPickupSlotSummaryRule = (*TieredPickupSlotSummaryRequiredCategoryRule)(nil)

func (tpssrcr *TieredPickupSlotSummaryRequiredCategoryRule) Check(item *TieredPickupSlotSummary) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{tpssrcr.Message}
	}
	return []string{}
}

type TieredPickupSlotSummaryLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ TieredPickupSlotSummaryRule = (*TieredPickupSlotSummaryLeadTimeDaysRangeRule)(nil)

func (tpssltdrr *TieredPickupSlotSummaryLeadTimeDaysRangeRule) Check(item *TieredPickupSlotSummary) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < tpssltdrr.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, tpssltdrr.Min))
	}
	if value > tpssltdrr.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, tpssltdrr.Max))
	}
	return problems
}

type TieredPickupSlotSummaryUnitLengthRule struct {
	MaxLength int
}

var _ TieredPickupSlotSummaryRule = (*TieredPickupSlotSummaryUnitLengthRule)(nil)

func (tpssulr *TieredPickupSlotSummaryUnitLengthRule) Check(item *TieredPickupSlotSummary) []string {
	size := len(item.Unit)
	if size > tpssulr.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, tpssulr.MaxLength)}
	}
	return []string{}
}

type TieredPickupSlotSummaryLabelLengthRule struct {
	MaxLength int
}

var _ TieredPickupSlotSummaryRule = (*TieredPickupSlotSummaryLabelLengthRule)(nil)

func (tpssllr *TieredPickupSlotSummaryLabelLengthRule) Check(item *TieredPickupSlotSummary) []string {
	size := len(item.Label)
	if size > tpssllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tpssllr.MaxLength)}
	}
	return []string{}
}

// TieredPickupSlotSummaryValidator runs every rule of a tiered pickup slot summary.
type TieredPickupSlotSummaryValidator struct {
	Rules []TieredPickupSlotSummaryRule
}

func (tpssv *TieredPickupSlotSummaryValidator) Validate(item *TieredPickupSlotSummary) []string {
	problems := []string{}
	for _, rule := range tpssv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tpssv *TieredPickupSlotSummaryValidator) RequireValid(item *TieredPickupSlotSummary) error {
	problems := tpssv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpssv *TieredPickupSlotSummaryValidator) ValidateAll(items []*TieredPickupSlotSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpssv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPickupSlotSummaryValidator() *TieredPickupSlotSummaryValidator {
	return &TieredPickupSlotSummaryValidator{
		Rules: []TieredPickupSlotSummaryRule{
			&TieredPickupSlotSummaryRequiredLabelRule{Message: "tiered pickup slot summary needs an entry"},
			&TieredPickupSlotSummaryRequiredCategoryRule{Message: "tiered pickup slot summary needs this field"},
			&TieredPickupSlotSummaryLeadTimeDaysRangeRule{Min: 16, Max: 80},
			&TieredPickupSlotSummaryUnitLengthRule{MaxLength: 1000},
			&TieredPickupSlotSummaryLabelLengthRule{MaxLength: 32},
		},
	}
}

// TieredPickupSlotSummaryStore keeps tiered pickup slot summaries by code.
type TieredPickupSlotSummaryStore interface {
	Find(code string) (*TieredPickupSlotSummary, bool)
	Save(item *TieredPickupSlotSummary)
	Remove(code string) bool
	List() []*TieredPickupSlotSummary
}

// MemoryTieredPickupSlotSummaryStore keeps records in memory, in the order they were first saved.
type MemoryTieredPickupSlotSummaryStore struct {
	Items map[string]*TieredPickupSlotSummary
	Order []string
}

var _ TieredPickupSlotSummaryStore = (*MemoryTieredPickupSlotSummaryStore)(nil)

func (m *MemoryTieredPickupSlotSummaryStore) Find(code string) (*TieredPickupSlotSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPickupSlotSummaryStore) Save(item *TieredPickupSlotSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPickupSlotSummaryStore) Remove(code string) bool {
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

func (m *MemoryTieredPickupSlotSummaryStore) List() []*TieredPickupSlotSummary {
	out := []*TieredPickupSlotSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPickupSlotSummaryStore() TieredPickupSlotSummaryStore {
	return &MemoryTieredPickupSlotSummaryStore{Items: map[string]*TieredPickupSlotSummary{}, Order: []string{}}
}

// CachedTieredPickupSlotSummaryStore serves reads from a short-lived cache in front of another store.
type CachedTieredPickupSlotSummaryStore struct {
	Inner  TieredPickupSlotSummaryStore
	Cache  *cache.TTLCache[*TieredPickupSlotSummary]
	Hits   int
	Misses int
}

var _ TieredPickupSlotSummaryStore = (*CachedTieredPickupSlotSummaryStore)(nil)

func (c *CachedTieredPickupSlotSummaryStore) Find(code string) (*TieredPickupSlotSummary, bool) {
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

func (c *CachedTieredPickupSlotSummaryStore) Save(item *TieredPickupSlotSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPickupSlotSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPickupSlotSummaryStore) List() []*TieredPickupSlotSummary {
	return c.Inner.List()
}

func NewCachedTieredPickupSlotSummaryStore(inner TieredPickupSlotSummaryStore, ttl int, clockValue clock.Clock) TieredPickupSlotSummaryStore {
	return &CachedTieredPickupSlotSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPickupSlotSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPickupSlotSummaryQuery selects tiered pickup slot summaries. Empty fields match all.
type TieredPickupSlotSummaryQuery struct {
	Category    string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (tpssq *TieredPickupSlotSummaryQuery) Matches(item *TieredPickupSlotSummary) bool {
	if tpssq.Category != "" && text.Normalize(item.Category) != text.Normalize(tpssq.Category) {
		return false
	}
	if item.Sequence < tpssq.MinSequence {
		return false
	}
	if len(tpssq.Statuses) > 0 && !slices.Contains(tpssq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpssq *TieredPickupSlotSummaryQuery) Apply(items []*TieredPickupSlotSummary) []*TieredPickupSlotSummary {
	matched := collections.Filter(items, func(candidate *TieredPickupSlotSummary) bool { return tpssq.Matches(candidate) })
	if tpssq.Limit > 0 && len(matched) > tpssq.Limit {
		return collections.Take(matched, tpssq.Limit)
	}
	return matched
}

func FindTieredPickupSlotSummaries(store TieredPickupSlotSummaryStore, query *TieredPickupSlotSummaryQuery) []*TieredPickupSlotSummary {
	return query.Apply(store.List())
}

// TieredPickupSlotSummaryAdjusterExtra is one step of the tiered pickup slot summary calculation.
type TieredPickupSlotSummaryAdjusterExtra interface {
	Describe() string
	Adjust(item *TieredPickupSlotSummary, value float64) float64
}

type MinimumTieredPickupSlotSummaryAdjuster struct {
	Minimum float64
}

var _ TieredPickupSlotSummaryAdjusterExtra = (*MinimumTieredPickupSlotSummaryAdjuster)(nil)

func (m *MinimumTieredPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredPickupSlotSummaryAdjuster) Adjust(item *TieredPickupSlotSummary, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedTieredPickupSlotSummaryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredPickupSlotSummaryAdjusterExtra = (*FlaggedTieredPickupSlotSummaryAdjuster)(nil)

func (f *FlaggedTieredPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredPickupSlotSummaryAdjuster) Adjust(item *TieredPickupSlotSummary, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingTieredPickupSlotSummaryAdjuster struct {
	Step float64
}

var _ TieredPickupSlotSummaryAdjusterExtra = (*RoundingTieredPickupSlotSummaryAdjuster)(nil)

func (r *RoundingTieredPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredPickupSlotSummaryAdjuster) Adjust(item *TieredPickupSlotSummary, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentTieredPickupSlotSummaryAdjuster struct {
	Percent float64
}

var _ TieredPickupSlotSummaryAdjusterExtra = (*PercentTieredPickupSlotSummaryAdjuster)(nil)

func (p *PercentTieredPickupSlotSummaryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredPickupSlotSummaryAdjuster) Adjust(item *TieredPickupSlotSummary, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TieredPickupSlotSummaryEngine runs the tiered pickup slot summary steps in order and keeps a trace of each.
type TieredPickupSlotSummaryEngine struct {
	Steps   []TieredPickupSlotSummaryAdjusterExtra
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpsse *TieredPickupSlotSummaryEngine) Run(item *TieredPickupSlotSummary) float64 {
	current := item.AdjustedVolume()
	tpsse.Trace = []string{}
	for index := range len(tpsse.Steps) {
		step := tpsse.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tpsse.Trace = append(tpsse.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tpsse.Floor {
		return tpsse.Floor
	}
	if current > tpsse.Ceiling {
		return tpsse.Ceiling
	}
	return current
}

func (tpsse *TieredPickupSlotSummaryEngine) Explain() string {
	return strings.Join(tpsse.Trace, "\n")
}

func (tpsse *TieredPickupSlotSummaryEngine) EvaluateAll(items []*TieredPickupSlotSummary) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpsse.Run(item)
	}
	return results
}

func DefaultTieredPickupSlotSummaryEngine(flagsValue *flags.Registry) *TieredPickupSlotSummaryEngine {
	return &TieredPickupSlotSummaryEngine{
		Steps: []TieredPickupSlotSummaryAdjusterExtra{
			&MinimumTieredPickupSlotSummaryAdjuster{Minimum: 36.8},
			&FlaggedTieredPickupSlotSummaryAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-pickup-slot-summary-regional",
				Percent: -1.2,
			},
			&RoundingTieredPickupSlotSummaryAdjuster{Step: 0.5},
			&PercentTieredPickupSlotSummaryAdjuster{Percent: -16.1},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 7435.4,
	}
}

// TieredPickupSlotSummaryCoordinator moves tiered pickup slot summaries through their life cycle and keeps a
// journal of what it did.
type TieredPickupSlotSummaryCoordinator struct {
	Store     TieredPickupSlotSummaryStore
	Validator *TieredPickupSlotSummaryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredPickupSlotSummaryEngine
}

func (tpssc *TieredPickupSlotSummaryCoordinator) note(message string) {
	tpssc.Journal = append(tpssc.Journal, fmt.Sprintf("%v %v", tpssc.Clock.Now(), message))
}

func (tpssc *TieredPickupSlotSummaryCoordinator) Open(code string) error {
	item, ok := tpssc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered pickup slot summary %v not found", code)
	}
	if err := tpssc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredPickupSlotSummaryStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tpssc.Store.Save(item)
	tpssc.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (tpssc *TieredPickupSlotSummaryCoordinator) Close(code string, reason string) error {
	item, ok := tpssc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered pickup slot summary %v not found", code)
	}
	if item.IsTerminal() {
		tpssc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredPickupSlotSummaryStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tpssc.Store.Save(item)
	tpssc.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (tpssc *TieredPickupSlotSummaryCoordinator) Evaluate(code string) (float64, error) {
	item, ok := tpssc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered pickup slot summary %v not found", code)
	}
	result := tpssc.Engine.Run(item)
	tpssc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tpssc *TieredPickupSlotSummaryCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tpssc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := tpssc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tpssc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredPickupSlotSummaryCoordinator(store TieredPickupSlotSummaryStore, clockValue clock.Clock, flagsValue *flags.Registry) *TieredPickupSlotSummaryCoordinator {
	return &TieredPickupSlotSummaryCoordinator{
		Store:     store,
		Validator: DefaultTieredPickupSlotSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredPickupSlotSummaryEngine(flagsValue),
	}
}

// ClassifyTieredPickupSlotSummary names the band a tiered pickup slot summary score falls in.
func ClassifyTieredPickupSlotSummary(score float64) string {
	if score < 22.4 {
		return "elevated"
	}
	if score < 53.9 {
		return "watch"
	}
	if score < 63.9 {
		return "high"
	}
	return "critical"
}

func MergeTieredPickupSlotSummaryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TieredPickupSlotSummaryBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
