package adaptivetaskwindow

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredTaskBundleStatus where a tiered task bundle is in its life cycle.
type TieredTaskBundleStatus string

const (
	TieredTaskBundleStatusNew     TieredTaskBundleStatus = "new"
	TieredTaskBundleStatusQueued  TieredTaskBundleStatus = "queued"
	TieredTaskBundleStatusRunning TieredTaskBundleStatus = "running"
	TieredTaskBundleStatusDone    TieredTaskBundleStatus = "done"
	TieredTaskBundleStatusFailed  TieredTaskBundleStatus = "failed"
)

// TieredTaskBundle is one tiered task bundle, with what the planners need to act on it.
type TieredTaskBundle struct {
	Code         string
	Label        string
	TaxCode      string
	WindowDays   int
	ContactEmail string
	Score        float64
	Limit        int
	ExternalRef  string
	Status       TieredTaskBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (ttb *TieredTaskBundle) IsTerminal() bool {
	switch ttb.Status {
	case TieredTaskBundleStatusFailed:
		return true
	}
	return false
}

func (ttb *TieredTaskBundle) CanMoveTo(next TieredTaskBundleStatus) bool {
	switch ttb.Status {
	case TieredTaskBundleStatusNew:
		switch next {
		case TieredTaskBundleStatusQueued, TieredTaskBundleStatusRunning:
			return true
		}
		return false
	case TieredTaskBundleStatusQueued:
		return next == TieredTaskBundleStatusRunning || next == TieredTaskBundleStatusDone
	case TieredTaskBundleStatusRunning:
		return next == TieredTaskBundleStatusDone || next == TieredTaskBundleStatusFailed
	case TieredTaskBundleStatusDone:
		switch next {
		case TieredTaskBundleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (ttb *TieredTaskBundle) MoveTo(next TieredTaskBundleStatus) error {
	if !ttb.CanMoveTo(next) {
		return fmt.Errorf("tiered task bundle %v cannot move from %v to %v", ttb.Code, ttb.Status, next)
	}
	ttb.Status = next
	return nil
}

func (ttb *TieredTaskBundle) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", ttb.Code, ttb.Label)
}

func (ttb *TieredTaskBundle) AdjustedVolume() float64 {
	return math.Round((float64(ttb.WindowDays)+float64(ttb.Limit))*100) / 100
}

func (ttb *TieredTaskBundle) Copy() *TieredTaskBundle {
	return &TieredTaskBundle{
		Code:         ttb.Code,
		Label:        ttb.Label,
		TaxCode:      ttb.TaxCode,
		WindowDays:   ttb.WindowDays,
		ContactEmail: ttb.ContactEmail,
		Score:        ttb.Score,
		Limit:        ttb.Limit,
		ExternalRef:  ttb.ExternalRef,
		Status:       ttb.Status,
	}
}

func (ttb *TieredTaskBundle) GroupKey() string {
	return text.Normalize(ttb.Label)
}

// NewTieredTaskBundle starts a tiered task bundle in status new.
func NewTieredTaskBundle(code string, label string) *TieredTaskBundle {
	return &TieredTaskBundle{
		Code:         code,
		Label:        label,
		TaxCode:      "",
		WindowDays:   0,
		ContactEmail: "",
		Score:        0.0,
		Limit:        0,
		ExternalRef:  "",
		Status:       TieredTaskBundleStatusNew,
	}
}

// TieredTaskBundleRule is a rule a tiered task bundle must pass. Check returns its problems, or none.
type TieredTaskBundleRule interface {
	Check(item *TieredTaskBundle) []string
}

type TieredTaskBundleRequiredContactEmailRule struct {
	Message string
}

var _ TieredTaskBundleRule = (*TieredTaskBundleRequiredContactEmailRule)(nil)

func (ttbrcer *TieredTaskBundleRequiredContactEmailRule) Check(item *TieredTaskBundle) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{ttbrcer.Message}
	}
	return []string{}
}

type TieredTaskBundleRequiredCodeRule struct {
	Message string
}

var _ TieredTaskBundleRule = (*TieredTaskBundleRequiredCodeRule)(nil)

func (ttbrcr *TieredTaskBundleRequiredCodeRule) Check(item *TieredTaskBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{ttbrcr.Message}
	}
	return []string{}
}

type TieredTaskBundleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ TieredTaskBundleRule = (*TieredTaskBundleScoreRangeRule)(nil)

func (ttbsrr *TieredTaskBundleScoreRangeRule) Check(item *TieredTaskBundle) []string {
	value := item.Score
	if value < ttbsrr.Min || value > ttbsrr.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, ttbsrr.Min, ttbsrr.Max)}
	}
	return []string{}
}

type TieredTaskBundleWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ TieredTaskBundleRule = (*TieredTaskBundleWindowDaysRangeRule)(nil)

func (ttbwdrr *TieredTaskBundleWindowDaysRangeRule) Check(item *TieredTaskBundle) []string {
	value := item.WindowDays
	if value < ttbwdrr.Min || value > ttbwdrr.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, ttbwdrr.Min, ttbwdrr.Max)}
	}
	return []string{}
}

type TieredTaskBundleCodePrefixRule struct {
	Prefix string
}

var _ TieredTaskBundleRule = (*TieredTaskBundleCodePrefixRule)(nil)

func (ttbcpr *TieredTaskBundleCodePrefixRule) Check(item *TieredTaskBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(ttbcpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", ttbcpr.Prefix)}
	}
	return []string{}
}

type TieredTaskBundleCodeLengthRule struct {
	MaxLength int
}

var _ TieredTaskBundleRule = (*TieredTaskBundleCodeLengthRule)(nil)

func (ttbclr *TieredTaskBundleCodeLengthRule) Check(item *TieredTaskBundle) []string {
	size := len(item.Code)
	if size > ttbclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, ttbclr.MaxLength)}
	}
	return []string{}
}

// TieredTaskBundleValidator runs every rule of a tiered task bundle.
type TieredTaskBundleValidator struct {
	Rules []TieredTaskBundleRule
}

func (ttbv *TieredTaskBundleValidator) Validate(item *TieredTaskBundle) []string {
	problems := []string{}
	for _, rule := range ttbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (ttbv *TieredTaskBundleValidator) RequireValid(item *TieredTaskBundle) error {
	problems := ttbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (ttbv *TieredTaskBundleValidator) ValidateAll(items []*TieredTaskBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := ttbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredTaskBundleValidator() *TieredTaskBundleValidator {
	return &TieredTaskBundleValidator{
		Rules: []TieredTaskBundleRule{
			&TieredTaskBundleRequiredContactEmailRule{Message: "tiered task bundle needs this field"},
			&TieredTaskBundleRequiredCodeRule{Message: "tiered task bundle needs this field"},
			&TieredTaskBundleScoreRangeRule{Min: 7.4, Max: 3749.8},
			&TieredTaskBundleWindowDaysRangeRule{Min: 120, Max: 120},
			&TieredTaskBundleCodePrefixRule{Prefix: "ACM"},
			&TieredTaskBundleCodeLengthRule{MaxLength: 120},
		},
	}
}

// TieredTaskBundleStore keeps tiered task bundles by code.
type TieredTaskBundleStore interface {
	Find(code string) (*TieredTaskBundle, bool)
	Save(item *TieredTaskBundle)
	Remove(code string) bool
	List() []*TieredTaskBundle
}

// MemoryTieredTaskBundleStore keeps records in memory, in the order they were first saved.
type MemoryTieredTaskBundleStore struct {
	Items map[string]*TieredTaskBundle
	Order []string
}

var _ TieredTaskBundleStore = (*MemoryTieredTaskBundleStore)(nil)

func (m *MemoryTieredTaskBundleStore) Find(code string) (*TieredTaskBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredTaskBundleStore) Save(item *TieredTaskBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredTaskBundleStore) Remove(code string) bool {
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

func (m *MemoryTieredTaskBundleStore) List() []*TieredTaskBundle {
	out := []*TieredTaskBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredTaskBundleStore() TieredTaskBundleStore {
	return &MemoryTieredTaskBundleStore{Items: map[string]*TieredTaskBundle{}, Order: []string{}}
}

// CachedTieredTaskBundleStore serves reads from a short-lived cache in front of another store.
type CachedTieredTaskBundleStore struct {
	Inner  TieredTaskBundleStore
	Cache  *cache.TTLCache[*TieredTaskBundle]
	Hits   int
	Misses int
}

var _ TieredTaskBundleStore = (*CachedTieredTaskBundleStore)(nil)

func (c *CachedTieredTaskBundleStore) Find(code string) (*TieredTaskBundle, bool) {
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

func (c *CachedTieredTaskBundleStore) Save(item *TieredTaskBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredTaskBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredTaskBundleStore) List() []*TieredTaskBundle {
	return c.Inner.List()
}

func NewCachedTieredTaskBundleStore(inner TieredTaskBundleStore, ttl int, clockValue clock.Clock) TieredTaskBundleStore {
	return &CachedTieredTaskBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredTaskBundle](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredTaskBundleQuery selects tiered task bundles. Empty fields match all.
type TieredTaskBundleQuery struct {
	Label    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (ttbq *TieredTaskBundleQuery) Matches(item *TieredTaskBundle) bool {
	if ttbq.Label != "" && text.Normalize(item.Label) != text.Normalize(ttbq.Label) {
		return false
	}
	if item.Score < ttbq.MinScore {
		return false
	}
	if len(ttbq.Statuses) > 0 && !slices.Contains(ttbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (ttbq *TieredTaskBundleQuery) Apply(items []*TieredTaskBundle) []*TieredTaskBundle {
	matched := collections.Filter(items, func(candidate *TieredTaskBundle) bool { return ttbq.Matches(candidate) })
	if ttbq.Limit > 0 && len(matched) > ttbq.Limit {
		return collections.Take(matched, ttbq.Limit)
	}
	return matched
}

func FindTieredTaskBundles(store TieredTaskBundleStore, query *TieredTaskBundleQuery) []*TieredTaskBundle {
	return query.Apply(store.List())
}

// TieredTaskBundleAdjuster is one step of the tiered task bundle calculation.
type TieredTaskBundleAdjuster interface {
	Describe() string
	Adjust(item *TieredTaskBundle, value float64) float64
}

type PercentTieredTaskBundleAdjuster struct {
	Percent float64
}

var _ TieredTaskBundleAdjuster = (*PercentTieredTaskBundleAdjuster)(nil)

func (p *PercentTieredTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredTaskBundleAdjuster) Adjust(item *TieredTaskBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumTieredTaskBundleAdjuster struct {
	Minimum float64
}

var _ TieredTaskBundleAdjuster = (*MinimumTieredTaskBundleAdjuster)(nil)

func (m *MinimumTieredTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumTieredTaskBundleAdjuster) Adjust(item *TieredTaskBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingTieredTaskBundleAdjuster struct {
	Step float64
}

var _ TieredTaskBundleAdjuster = (*RoundingTieredTaskBundleAdjuster)(nil)

func (r *RoundingTieredTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredTaskBundleAdjuster) Adjust(item *TieredTaskBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type LabelTieredTaskBundleAdjuster struct {
	Factors map[string]float64
}

var _ TieredTaskBundleAdjuster = (*LabelTieredTaskBundleAdjuster)(nil)

func (l *LabelTieredTaskBundleAdjuster) Describe() string {
	return "by label"
}

func (l *LabelTieredTaskBundleAdjuster) Adjust(item *TieredTaskBundle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedTieredTaskBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredTaskBundleAdjuster = (*FlaggedTieredTaskBundleAdjuster)(nil)

func (f *FlaggedTieredTaskBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredTaskBundleAdjuster) Adjust(item *TieredTaskBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredTaskBundleWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ TieredTaskBundleAdjuster = (*TieredTaskBundleWindowDaysOffsetAdjuster)(nil)

func (ttbwdoa *TieredTaskBundleWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", ttbwdoa.Weight)
}

func (ttbwdoa *TieredTaskBundleWindowDaysOffsetAdjuster) Adjust(item *TieredTaskBundle, value float64) float64 {
	return value + float64(item.WindowDays)*ttbwdoa.Weight
}

// TieredTaskBundleEngine runs the tiered task bundle steps in order and keeps a trace of each.
type TieredTaskBundleEngine struct {
	Steps   []TieredTaskBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (ttbe *TieredTaskBundleEngine) Price(item *TieredTaskBundle) float64 {
	current := item.AdjustedVolume()
	ttbe.Trace = []string{}
	for _, step := range ttbe.Steps {
		next := step.Adjust(item, current)
		ttbe.Trace = append(ttbe.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, ttbe.Floor, ttbe.Ceiling)
}

func (ttbe *TieredTaskBundleEngine) Explain() string {
	return strings.Join(ttbe.Trace, "\n")
}

func (ttbe *TieredTaskBundleEngine) EvaluateAll(items []*TieredTaskBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = ttbe.Price(item)
	}
	return results
}

func DefaultTieredTaskBundleEngine(flagsValue *flags.Registry) *TieredTaskBundleEngine {
	return &TieredTaskBundleEngine{
		Steps: []TieredTaskBundleAdjuster{
			&PercentTieredTaskBundleAdjuster{Percent: -17.8},
			&MinimumTieredTaskBundleAdjuster{Minimum: 2.2},
			&RoundingTieredTaskBundleAdjuster{Step: 5.0},
			&LabelTieredTaskBundleAdjuster{Factors: map[string]float64{"south": 1.09}},
			&FlaggedTieredTaskBundleAdjuster{Flags: flagsValue, Flag: "tiered-task-bundle-legacy", Percent: 3.5},
			&TieredTaskBundleWindowDaysOffsetAdjuster{Weight: 1.82},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 23875.8,
	}
}

// TieredTaskBundleReport totals of tiered task bundles by label.
type TieredTaskBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (ttbr *TieredTaskBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(ttbr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return ttbr.Totals[key] })
	return collections.Take(ranked, count)
}

func (ttbr *TieredTaskBundleReport) Render() string {
	tableValue := table.NewTable(ttbr.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(ttbr.Totals)) {
		total := ttbr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(ttbr.Totals)) {
		total := ttbr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(ttbr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredTaskBundleReport(title string, items []*TieredTaskBundle, clockValue clock.Clock) *TieredTaskBundleReport {
	groups := collections.GroupBy(items, func(entry *TieredTaskBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredTaskBundle) float64 { return entry.AdjustedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredTaskBundleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// TieredTaskBundleCoordinator moves tiered task bundles through their life cycle and keeps a journal of what
// it did.
type TieredTaskBundleCoordinator struct {
	Store     TieredTaskBundleStore
	Validator *TieredTaskBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredTaskBundleEngine
}

func (ttbc *TieredTaskBundleCoordinator) note(message string) {
	ttbc.Journal = append(ttbc.Journal, fmt.Sprintf("%v %v", ttbc.Clock.Now(), message))
}

func (ttbc *TieredTaskBundleCoordinator) Submit(code string) error {
	item, ok := ttbc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered task bundle %v not found", code)
	}
	if err := ttbc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredTaskBundleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	ttbc.Store.Save(item)
	ttbc.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (ttbc *TieredTaskBundleCoordinator) Finish(code string, reason string) error {
	item, ok := ttbc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered task bundle %v not found", code)
	}
	if item.IsTerminal() {
		ttbc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredTaskBundleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	ttbc.Store.Save(item)
	ttbc.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (ttbc *TieredTaskBundleCoordinator) Quote(code string) (float64, error) {
	item, ok := ttbc.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered task bundle %v not found", code)
	}
	result := ttbc.Engine.Price(item)
	ttbc.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (ttbc *TieredTaskBundleCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range ttbc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := ttbc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		ttbc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredTaskBundleCoordinator(store TieredTaskBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *TieredTaskBundleCoordinator {
	return &TieredTaskBundleCoordinator{
		Store:     store,
		Validator: DefaultTieredTaskBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredTaskBundleEngine(flagsValue),
	}
}

func TieredTaskBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func TieredTaskBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func TieredTaskBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 0.45
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
