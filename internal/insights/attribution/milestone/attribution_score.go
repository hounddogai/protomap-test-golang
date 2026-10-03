package milestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionScoreStatus where a attribution score is in its life cycle.
type AttributionScoreStatus string

const (
	AttributionScoreStatusIdle     AttributionScoreStatus = "idle"
	AttributionScoreStatusWarming  AttributionScoreStatus = "warming"
	AttributionScoreStatusReady    AttributionScoreStatus = "ready"
	AttributionScoreStatusDraining AttributionScoreStatus = "draining"
	AttributionScoreStatusStopped  AttributionScoreStatus = "stopped"
)

// AttributionScore is a attribution score as the attribution team keeps it.
type AttributionScore struct {
	Code     string
	Label    string
	PackSize int
	Category string
	Region   string
	Weight   float64
	Score    float64
	Status   AttributionScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionScore) IsTerminal() bool {
	switch a.Status {
	case AttributionScoreStatusStopped:
		return true
	}
	return false
}

func (a *AttributionScore) CanMoveTo(next AttributionScoreStatus) bool {
	switch a.Status {
	case AttributionScoreStatusIdle:
		return next == AttributionScoreStatusDraining
	case AttributionScoreStatusWarming:
		switch next {
		case AttributionScoreStatusDraining:
			return true
		}
		return false
	case AttributionScoreStatusReady:
		return next == AttributionScoreStatusDraining
	case AttributionScoreStatusDraining:
		switch next {
		case AttributionScoreStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionScore) MoveTo(next AttributionScoreStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution score %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionScore) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "attribution score", a.Code)
}

func (a *AttributionScore) ProjectedExposure() float64 {
	return math.Round((a.Weight+a.Score)*100) / 100
}

func (a *AttributionScore) Copy() *AttributionScore {
	return &AttributionScore{
		Code:     a.Code,
		Label:    a.Label,
		PackSize: a.PackSize,
		Category: a.Category,
		Region:   a.Region,
		Weight:   a.Weight,
		Score:    a.Score,
		Status:   a.Status,
	}
}

func (a *AttributionScore) GroupKey() string {
	return text.Normalize(a.Category)
}

// NewAttributionScore starts a attribution score in status idle.
func NewAttributionScore(code string, label string) *AttributionScore {
	return &AttributionScore{
		Code:     code,
		Label:    label,
		PackSize: 0,
		Category: "",
		Region:   "",
		Weight:   0.0,
		Score:    0.0,
		Status:   AttributionScoreStatusIdle,
	}
}

// AttributionScoreRule is a rule a attribution score must pass. Check returns its problems, or none.
type AttributionScoreRule interface {
	Check(item *AttributionScore) []string
}

type AttributionScoreCodePrefixRule struct {
	Prefix string
}

var _ AttributionScoreRule = (*AttributionScoreCodePrefixRule)(nil)

func (a *AttributionScoreCodePrefixRule) Check(item *AttributionScore) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AttributionScoreLabelLengthRule struct {
	MaxLength int
}

var _ AttributionScoreRule = (*AttributionScoreLabelLengthRule)(nil)

func (a *AttributionScoreLabelLengthRule) Check(item *AttributionScore) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionScoreAllowedLabelRule struct {
	Allowed []string
}

var _ AttributionScoreRule = (*AttributionScoreAllowedLabelRule)(nil)

func (a *AttributionScoreAllowedLabelRule) Check(item *AttributionScore) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is blocked", item.Label)}
	}
	return []string{}
}

type AttributionScorePackSizeRangeRule struct {
	Min int
	Max int
}

var _ AttributionScoreRule = (*AttributionScorePackSizeRangeRule)(nil)

func (a *AttributionScorePackSizeRangeRule) Check(item *AttributionScore) []string {
	value := item.PackSize
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AttributionScoreRegionLengthRule struct {
	MaxLength int
}

var _ AttributionScoreRule = (*AttributionScoreRegionLengthRule)(nil)

func (a *AttributionScoreRegionLengthRule) Check(item *AttributionScore) []string {
	size := len(item.Region)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionScoreRequiredCategoryRule struct {
	Message string
}

var _ AttributionScoreRule = (*AttributionScoreRequiredCategoryRule)(nil)

func (a *AttributionScoreRequiredCategoryRule) Check(item *AttributionScore) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionScoreValidator runs every rule of a attribution score.
type AttributionScoreValidator struct {
	Rules []AttributionScoreRule
}

func (a *AttributionScoreValidator) Validate(item *AttributionScore) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AttributionScoreValidator) RequireValid(item *AttributionScore) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionScoreValidator) ValidateAll(items []*AttributionScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionScoreValidator() *AttributionScoreValidator {
	return &AttributionScoreValidator{
		Rules: []AttributionScoreRule{
			&AttributionScoreCodePrefixRule{Prefix: "X"},
			&AttributionScoreLabelLengthRule{MaxLength: 64},
			&AttributionScoreAllowedLabelRule{Allowed: []string{"batched", "tiered"}},
			&AttributionScorePackSizeRangeRule{Min: 32, Max: 64},
			&AttributionScoreRegionLengthRule{MaxLength: 120},
			&AttributionScoreRequiredCategoryRule{Message: "attribution score needs an entry"},
		},
	}
}

// AttributionScoreStore keeps attribution scores by code.
type AttributionScoreStore interface {
	Find(code string) (*AttributionScore, bool)
	Save(item *AttributionScore)
	Remove(code string) bool
	List() []*AttributionScore
}

// MemoryAttributionScoreStore keeps records in memory, in the order they were first saved.
type MemoryAttributionScoreStore struct {
	Items map[string]*AttributionScore
	Order []string
}

var _ AttributionScoreStore = (*MemoryAttributionScoreStore)(nil)

func (m *MemoryAttributionScoreStore) Find(code string) (*AttributionScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionScoreStore) Save(item *AttributionScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionScoreStore) Remove(code string) bool {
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

func (m *MemoryAttributionScoreStore) List() []*AttributionScore {
	out := []*AttributionScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionScoreStore() AttributionScoreStore {
	return &MemoryAttributionScoreStore{Items: map[string]*AttributionScore{}, Order: []string{}}
}

// CachedAttributionScoreStore serves reads from a short-lived cache in front of another store.
type CachedAttributionScoreStore struct {
	Inner  AttributionScoreStore
	Cache  *cache.TTLCache[*AttributionScore]
	Hits   int
	Misses int
}

var _ AttributionScoreStore = (*CachedAttributionScoreStore)(nil)

func (c *CachedAttributionScoreStore) Find(code string) (*AttributionScore, bool) {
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

func (c *CachedAttributionScoreStore) Save(item *AttributionScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionScoreStore) List() []*AttributionScore {
	return c.Inner.List()
}

func NewCachedAttributionScoreStore(inner AttributionScoreStore, ttl int, clockValue clock.Clock) AttributionScoreStore {
	return &CachedAttributionScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionScoreQuery selects attribution scores. Empty fields match all.
type AttributionScoreQuery struct {
	Category    string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (a *AttributionScoreQuery) Matches(item *AttributionScore) bool {
	if a.Category != "" && text.Normalize(item.Category) != text.Normalize(a.Category) {
		return false
	}
	if item.PackSize < a.MinPackSize {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionScoreQuery) Apply(items []*AttributionScore) []*AttributionScore {
	matched := collections.Filter(items, func(candidate *AttributionScore) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionScores(store AttributionScoreStore, query *AttributionScoreQuery) []*AttributionScore {
	return query.Apply(store.List())
}

// AttributionScoreModifier is one step of the attribution score calculation.
type AttributionScoreModifier interface {
	Describe() string
	Adjust(item *AttributionScore, value float64) float64
}

type MinimumAttributionScoreAdjuster struct {
	Minimum float64
}

var _ AttributionScoreModifier = (*MinimumAttributionScoreAdjuster)(nil)

func (m *MinimumAttributionScoreAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionScoreAdjuster) Adjust(item *AttributionScore, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedAttributionScoreAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionScoreModifier = (*FlaggedAttributionScoreAdjuster)(nil)

func (f *FlaggedAttributionScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionScoreAdjuster) Adjust(item *AttributionScore, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredAttributionScoreAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AttributionScoreModifier = (*TieredAttributionScoreAdjuster)(nil)

func (tasa *TieredAttributionScoreAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tasa.Bounds))
}

func (tasa *TieredAttributionScoreAdjuster) Adjust(item *AttributionScore, value float64) float64 {
	for index := range len(tasa.Bounds) {
		if value <= tasa.Bounds[index] && index < len(tasa.Rates) {
			return value * tasa.Rates[index]
		}
	}
	return value
}

// AttributionScoreEngine runs the attribution score steps in order and keeps a trace of each.
type AttributionScoreEngine struct {
	Steps   []AttributionScoreModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionScoreEngine) Price(item *AttributionScore) float64 {
	current := item.ProjectedExposure()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AttributionScoreEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionScoreEngine) EvaluateAll(items []*AttributionScore) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAttributionScoreEngine(flagsValue *flags.Registry) *AttributionScoreEngine {
	return &AttributionScoreEngine{
		Steps: []AttributionScoreModifier{
			&MinimumAttributionScoreAdjuster{Minimum: 38.7},
			&FlaggedAttributionScoreAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-score-default",
				Percent: -2.5,
			},
			&TieredAttributionScoreAdjuster{
				Bounds: []float64{2444.0, 6686.0, 8024.0},
				Rates:  []float64{0.82, 0.85, 0.92},
			},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 86486.7,
	}
}

// AttributionScoreView how screens and exports show a attribution score.
type AttributionScoreView struct {
	CodeText     string
	Label        string
	PackSize     string
	CategoryText string
	RegionText   string
	Weight       string
	Score        string
	StatusLabel  string
}

func ToAttributionScoreView(item *AttributionScore) *AttributionScoreView {
	return &AttributionScoreView{
		CodeText:     text.Truncate(item.Code, 80),
		Label:        text.Truncate(item.Label, 120),
		PackSize:     strconv.Itoa(item.PackSize),
		CategoryText: text.Truncate(item.Category, 120),
		RegionText:   item.Region,
		Weight:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Score:        strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAttributionScoreViews(items []*AttributionScore) []*AttributionScoreView {
	views := []*AttributionScoreView{}
	for _, item := range items {
		views = append(views, ToAttributionScoreView(item))
	}
	return views
}

func SumAttributionScoreView(view *AttributionScoreView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return float64(parsedPackSize) + parsedWeight + parsedScore, nil
}

// AttributionScoreReport totals of attribution scores by category.
type AttributionScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionScoreReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAttributionScoreReport(title string, items []*AttributionScore, clockValue clock.Clock) *AttributionScoreReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedExposure()
		counts[key] += 1
	}
	return &AttributionScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AttributionScoreManager moves attribution scores through their life cycle and keeps a journal of what it
// did.
type AttributionScoreManager struct {
	Store     AttributionScoreStore
	Validator *AttributionScoreValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AttributionScoreEngine
}

func (a *AttributionScoreManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AttributionScoreManager) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution score %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AttributionScoreStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (a *AttributionScoreManager) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("attribution score %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AttributionScoreStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (a *AttributionScoreManager) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("attribution score %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AttributionScoreManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAttributionScoreManager(store AttributionScoreStore, clockValue clock.Clock, flagsValue *flags.Registry) *AttributionScoreManager {
	return &AttributionScoreManager{
		Store:     store,
		Validator: DefaultAttributionScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAttributionScoreEngine(flagsValue),
	}
}

func MergeAttributionScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAttributionScoreCode puts a attribution score code in its canonical AS- form.
func NormalizeAttributionScoreCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AS-") {
		return clean
	}
	return fmt.Sprintf("AS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyAttributionScore names the band a attribution score score falls in.
func ClassifyAttributionScore(score float64) string {
	if score < 62.3 {
		return "ok"
	}
	if score < 71.7 {
		return "minimal"
	}
	return "low"
}

// ProbeAttributionScore runs the default retry policy against a probe that succeeds late.
func ProbeAttributionScore() int {
	policy := retry.DefaultPolicy("attribution-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
