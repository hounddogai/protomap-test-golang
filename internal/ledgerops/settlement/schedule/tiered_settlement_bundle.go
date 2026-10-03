package schedule

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredSettlementBundleStatus where a tiered settlement bundle is in its life cycle.
type TieredSettlementBundleStatus string

const (
	TieredSettlementBundleStatusIdle     TieredSettlementBundleStatus = "idle"
	TieredSettlementBundleStatusWarming  TieredSettlementBundleStatus = "warming"
	TieredSettlementBundleStatusReady    TieredSettlementBundleStatus = "ready"
	TieredSettlementBundleStatusDraining TieredSettlementBundleStatus = "draining"
	TieredSettlementBundleStatusStopped  TieredSettlementBundleStatus = "stopped"
)

// TieredSettlementBundle is one tiered settlement bundle, with what the planners need to act on it.
type TieredSettlementBundle struct {
	Code            string
	Label           string
	Reviewer        string
	Ceiling         float64
	Attempts        int
	DurationMinutes int
	Ratio           float64
	PackSize        int
	StartsAt        int
	Source          string
	Status          TieredSettlementBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tsb *TieredSettlementBundle) IsTerminal() bool {
	switch tsb.Status {
	case TieredSettlementBundleStatusStopped:
		return true
	}
	return false
}

func (tsb *TieredSettlementBundle) CanMoveTo(next TieredSettlementBundleStatus) bool {
	switch tsb.Status {
	case TieredSettlementBundleStatusIdle:
		return next == TieredSettlementBundleStatusWarming || next == TieredSettlementBundleStatusDraining
	case TieredSettlementBundleStatusWarming:
		return next == TieredSettlementBundleStatusReady || next == TieredSettlementBundleStatusDraining
	case TieredSettlementBundleStatusReady:
		return next == TieredSettlementBundleStatusDraining || next == TieredSettlementBundleStatusStopped
	case TieredSettlementBundleStatusDraining:
		switch next {
		case TieredSettlementBundleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (tsb *TieredSettlementBundle) MoveTo(next TieredSettlementBundleStatus) error {
	if !tsb.CanMoveTo(next) {
		return fmt.Errorf("tiered settlement bundle %v cannot move from %v to %v", tsb.Code, tsb.Status, next)
	}
	tsb.Status = next
	tsb.StartsAt = int(time.Now().Unix())
	return nil
}

func (tsb *TieredSettlementBundle) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "tiered settlement bundle", tsb.Code)
}

func (tsb *TieredSettlementBundle) NetVolume() float64 {
	return math.Round((float64(tsb.PackSize)-float64(tsb.DurationMinutes))*100) / 100
}

func (tsb *TieredSettlementBundle) Copy() *TieredSettlementBundle {
	return &TieredSettlementBundle{
		Code:            tsb.Code,
		Label:           tsb.Label,
		Reviewer:        tsb.Reviewer,
		Ceiling:         tsb.Ceiling,
		Attempts:        tsb.Attempts,
		DurationMinutes: tsb.DurationMinutes,
		Ratio:           tsb.Ratio,
		PackSize:        tsb.PackSize,
		StartsAt:        tsb.StartsAt,
		Source:          tsb.Source,
		Status:          tsb.Status,
	}
}

func (tsb *TieredSettlementBundle) GroupKey() string {
	return text.Normalize(tsb.Source)
}

// NewTieredSettlementBundle starts a tiered settlement bundle in status idle.
func NewTieredSettlementBundle(code string, label string) *TieredSettlementBundle {
	return &TieredSettlementBundle{
		Code:            code,
		Label:           label,
		Reviewer:        "",
		Ceiling:         0.0,
		Attempts:        0,
		DurationMinutes: 0,
		Ratio:           0.0,
		PackSize:        0,
		StartsAt:        0,
		Source:          "",
		Status:          TieredSettlementBundleStatusIdle,
	}
}

// TieredSettlementBundleRule is a rule a tiered settlement bundle must pass. Check returns its problems, or
// none.
type TieredSettlementBundleRule interface {
	Check(item *TieredSettlementBundle) []string
}

type TieredSettlementBundleDurationMinutesRangeRule struct {
	Min int
	Max int
}

var _ TieredSettlementBundleRule = (*TieredSettlementBundleDurationMinutesRangeRule)(nil)

func (tsbdmrr *TieredSettlementBundleDurationMinutesRangeRule) Check(item *TieredSettlementBundle) []string {
	value := item.DurationMinutes
	problems := []string{}
	if value < tsbdmrr.Min {
		problems = append(problems, fmt.Sprintf("duration minutes %v is below %v", value, tsbdmrr.Min))
	}
	if value > tsbdmrr.Max {
		problems = append(problems, fmt.Sprintf("duration minutes %v is above %v", value, tsbdmrr.Max))
	}
	return problems
}

type TieredSettlementBundleLabelLengthRule struct {
	MaxLength int
}

var _ TieredSettlementBundleRule = (*TieredSettlementBundleLabelLengthRule)(nil)

func (tsbllr *TieredSettlementBundleLabelLengthRule) Check(item *TieredSettlementBundle) []string {
	size := len(item.Label)
	if size > tsbllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, tsbllr.MaxLength)}
	}
	return []string{}
}

type TieredSettlementBundleCeilingRangeRule struct {
	Min float64
	Max float64
}

var _ TieredSettlementBundleRule = (*TieredSettlementBundleCeilingRangeRule)(nil)

func (tsbcrr *TieredSettlementBundleCeilingRangeRule) Check(item *TieredSettlementBundle) []string {
	value := item.Ceiling
	problems := []string{}
	if value < tsbcrr.Min {
		problems = append(problems, fmt.Sprintf("ceiling %v is below %v", value, tsbcrr.Min))
	}
	if value > tsbcrr.Max {
		problems = append(problems, fmt.Sprintf("ceiling %v is above %v", value, tsbcrr.Max))
	}
	return problems
}

type TieredSettlementBundleRequiredCodeRule struct {
	Message string
}

var _ TieredSettlementBundleRule = (*TieredSettlementBundleRequiredCodeRule)(nil)

func (tsbrcr *TieredSettlementBundleRequiredCodeRule) Check(item *TieredSettlementBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tsbrcr.Message}
	}
	return []string{}
}

type TieredSettlementBundleReviewerLengthRule struct {
	MaxLength int
}

var _ TieredSettlementBundleRule = (*TieredSettlementBundleReviewerLengthRule)(nil)

func (tsbrlr *TieredSettlementBundleReviewerLengthRule) Check(item *TieredSettlementBundle) []string {
	size := len(item.Reviewer)
	if size > tsbrlr.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, tsbrlr.MaxLength)}
	}
	return []string{}
}

// TieredSettlementBundleValidator runs every rule of a tiered settlement bundle.
type TieredSettlementBundleValidator struct {
	Rules []TieredSettlementBundleRule
}

func (tsbv *TieredSettlementBundleValidator) Validate(item *TieredSettlementBundle) []string {
	problems := []string{}
	for _, rule := range tsbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tsbv *TieredSettlementBundleValidator) RequireValid(item *TieredSettlementBundle) error {
	problems := tsbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tsbv *TieredSettlementBundleValidator) ValidateAll(items []*TieredSettlementBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tsbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredSettlementBundleValidator() *TieredSettlementBundleValidator {
	return &TieredSettlementBundleValidator{
		Rules: []TieredSettlementBundleRule{
			&TieredSettlementBundleDurationMinutesRangeRule{Min: 16, Max: 3600},
			&TieredSettlementBundleLabelLengthRule{MaxLength: 16},
			&TieredSettlementBundleCeilingRangeRule{Min: 2.9, Max: 2134.9},
			&TieredSettlementBundleRequiredCodeRule{Message: "tiered settlement bundle needs a value"},
			&TieredSettlementBundleReviewerLengthRule{MaxLength: 120},
		},
	}
}

// TieredSettlementBundleStore keeps tiered settlement bundles by code.
type TieredSettlementBundleStore interface {
	Find(code string) (*TieredSettlementBundle, bool)
	Save(item *TieredSettlementBundle)
	Remove(code string) bool
	List() []*TieredSettlementBundle
}

// MemoryTieredSettlementBundleStore keeps records in memory, in the order they were first saved.
type MemoryTieredSettlementBundleStore struct {
	Items map[string]*TieredSettlementBundle
	Order []string
}

var _ TieredSettlementBundleStore = (*MemoryTieredSettlementBundleStore)(nil)

func (m *MemoryTieredSettlementBundleStore) Find(code string) (*TieredSettlementBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredSettlementBundleStore) Save(item *TieredSettlementBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredSettlementBundleStore) Remove(code string) bool {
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

func (m *MemoryTieredSettlementBundleStore) List() []*TieredSettlementBundle {
	out := []*TieredSettlementBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredSettlementBundleStore() TieredSettlementBundleStore {
	return &MemoryTieredSettlementBundleStore{Items: map[string]*TieredSettlementBundle{}, Order: []string{}}
}

// CachedTieredSettlementBundleStore serves reads from a short-lived cache in front of another store.
type CachedTieredSettlementBundleStore struct {
	Inner  TieredSettlementBundleStore
	Cache  *cache.TTLCache[*TieredSettlementBundle]
	Hits   int
	Misses int
}

var _ TieredSettlementBundleStore = (*CachedTieredSettlementBundleStore)(nil)

func (c *CachedTieredSettlementBundleStore) Find(code string) (*TieredSettlementBundle, bool) {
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

func (c *CachedTieredSettlementBundleStore) Save(item *TieredSettlementBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredSettlementBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredSettlementBundleStore) List() []*TieredSettlementBundle {
	return c.Inner.List()
}

func NewCachedTieredSettlementBundleStore(inner TieredSettlementBundleStore, ttl int, clockValue clock.Clock) TieredSettlementBundleStore {
	return &CachedTieredSettlementBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredSettlementBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredSettlementBundleQuery selects tiered settlement bundles. Empty fields match all.
type TieredSettlementBundleQuery struct {
	Source      string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (tsbq *TieredSettlementBundleQuery) Matches(item *TieredSettlementBundle) bool {
	if tsbq.Source != "" && text.Normalize(item.Source) != text.Normalize(tsbq.Source) {
		return false
	}
	if item.Attempts < tsbq.MinAttempts {
		return false
	}
	if len(tsbq.Statuses) > 0 && !slices.Contains(tsbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tsbq *TieredSettlementBundleQuery) Apply(items []*TieredSettlementBundle) []*TieredSettlementBundle {
	matched := collections.Filter(items, func(candidate *TieredSettlementBundle) bool { return tsbq.Matches(candidate) })
	if tsbq.Limit > 0 && len(matched) > tsbq.Limit {
		return collections.Take(matched, tsbq.Limit)
	}
	return matched
}

func FindTieredSettlementBundles(store TieredSettlementBundleStore, query *TieredSettlementBundleQuery) []*TieredSettlementBundle {
	return query.Apply(store.List())
}

// TieredSettlementBundleAdjuster is one step of the tiered settlement bundle calculation.
type TieredSettlementBundleAdjuster interface {
	Describe() string
	Adjust(item *TieredSettlementBundle, value float64) float64
}

type CapTieredSettlementBundleAdjuster struct {
	Cap float64
}

var _ TieredSettlementBundleAdjuster = (*CapTieredSettlementBundleAdjuster)(nil)

func (c *CapTieredSettlementBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredSettlementBundleAdjuster) Adjust(item *TieredSettlementBundle, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSettlementBundleRatioOffsetAdjuster struct {
	Weight float64
}

var _ TieredSettlementBundleAdjuster = (*TieredSettlementBundleRatioOffsetAdjuster)(nil)

func (tsbroa *TieredSettlementBundleRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", tsbroa.Weight)
}

func (tsbroa *TieredSettlementBundleRatioOffsetAdjuster) Adjust(item *TieredSettlementBundle, value float64) float64 {
	return value + item.Ratio*tsbroa.Weight
}

type PercentTieredSettlementBundleAdjuster struct {
	Percent float64
}

var _ TieredSettlementBundleAdjuster = (*PercentTieredSettlementBundleAdjuster)(nil)

func (p *PercentTieredSettlementBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredSettlementBundleAdjuster) Adjust(item *TieredSettlementBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// TieredSettlementBundleEngine runs the tiered settlement bundle steps in order and keeps a trace of each.
type TieredSettlementBundleEngine struct {
	Steps   []TieredSettlementBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tsbe *TieredSettlementBundleEngine) Run(item *TieredSettlementBundle) float64 {
	current := item.NetVolume()
	tsbe.Trace = []string{}
	for index := range len(tsbe.Steps) {
		step := tsbe.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			tsbe.Trace = append(tsbe.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < tsbe.Floor {
		return tsbe.Floor
	}
	if current > tsbe.Ceiling {
		return tsbe.Ceiling
	}
	return current
}

func (tsbe *TieredSettlementBundleEngine) Explain() string {
	return strings.Join(tsbe.Trace, "\n")
}

func (tsbe *TieredSettlementBundleEngine) EvaluateAll(items []*TieredSettlementBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tsbe.Run(item)
	}
	return results
}

func DefaultTieredSettlementBundleEngine() *TieredSettlementBundleEngine {
	return &TieredSettlementBundleEngine{
		Steps: []TieredSettlementBundleAdjuster{
			&CapTieredSettlementBundleAdjuster{Cap: 27587.0},
			&TieredSettlementBundleRatioOffsetAdjuster{Weight: 0.1},
			&PercentTieredSettlementBundleAdjuster{Percent: -24.8},
		},
		Trace:   []string{},
		Floor:   0.2,
		Ceiling: 51676.4,
	}
}

// TieredSettlementBundleView how screens and exports show a tiered settlement bundle.
type TieredSettlementBundleView struct {
	Code            string
	Label           string
	Reviewer        string
	CeilingText     string
	AttemptsText    string
	DurationMinutes string
	Ratio           string
	PackSize        string
	StartsAt        string
	Source          string
	StatusLabel     string
}

func ToTieredSettlementBundleView(item *TieredSettlementBundle) *TieredSettlementBundleView {
	return &TieredSettlementBundleView{
		Code:            item.Code,
		Label:           item.Label,
		Reviewer:        text.Truncate(item.Reviewer, 40),
		CeilingText:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		AttemptsText:    strconv.Itoa(item.Attempts),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		PackSize:        strconv.Itoa(item.PackSize),
		StartsAt:        strconv.Itoa(item.StartsAt),
		Source:          item.Source,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredSettlementBundleViews(items []*TieredSettlementBundle) []*TieredSettlementBundleView {
	views := []*TieredSettlementBundleView{}
	for _, item := range items {
		views = append(views, ToTieredSettlementBundleView(item))
	}
	return views
}

func SumTieredSettlementBundleView(view *TieredSettlementBundleView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return parsedCeiling + float64(parsedAttempts) + float64(parsedDurationMinutes), nil
}

// TieredSettlementBundleReport totals of tiered settlement bundles by source.
type TieredSettlementBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tsbr *TieredSettlementBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tsbr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tsbr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tsbr *TieredSettlementBundleReport) Render() string {
	tableValue := table.NewTable(tsbr.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tsbr.Totals)) {
		total := tsbr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tsbr.Totals)) {
		total := tsbr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tsbr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredSettlementBundleReport(title string, items []*TieredSettlementBundle, clockValue clock.Clock) *TieredSettlementBundleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &TieredSettlementBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredSettlementBundleService moves tiered settlement bundles through their life cycle and keeps a journal
// of what it did.
type TieredSettlementBundleService struct {
	Store     TieredSettlementBundleStore
	Validator *TieredSettlementBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *TieredSettlementBundleEngine
}

func (tsbs *TieredSettlementBundleService) note(message string) {
	tsbs.Journal = append(tsbs.Journal, fmt.Sprintf("%v %v", tsbs.Clock.Now(), message))
}

func (tsbs *TieredSettlementBundleService) Submit(code string) error {
	item, ok := tsbs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered settlement bundle %v not found", code)
	}
	if err := tsbs.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredSettlementBundleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tsbs.Store.Save(item)
	tsbs.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tsbs *TieredSettlementBundleService) Finish(code string, reason string) error {
	item, ok := tsbs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered settlement bundle %v not found", code)
	}
	if item.IsTerminal() {
		tsbs.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredSettlementBundleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tsbs.Store.Save(item)
	tsbs.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tsbs *TieredSettlementBundleService) Evaluate(code string) (float64, error) {
	item, ok := tsbs.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("tiered settlement bundle %v not found", code)
	}
	result := tsbs.Engine.Run(item)
	tsbs.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (tsbs *TieredSettlementBundleService) Audit(cutoff int) int {
	changed := 0
	for _, item := range tsbs.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := tsbs.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tsbs.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredSettlementBundleService(store TieredSettlementBundleStore, clockValue clock.Clock) *TieredSettlementBundleService {
	return &TieredSettlementBundleService{
		Store:     store,
		Validator: DefaultTieredSettlementBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultTieredSettlementBundleEngine(),
	}
}

func MergeTieredSettlementBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func TieredSettlementBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.81
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TieredSettlementBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func TieredSettlementBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
