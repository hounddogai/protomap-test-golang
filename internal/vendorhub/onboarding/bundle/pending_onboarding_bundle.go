// Package bundle holds the pending onboarding bundle records of vendorhub's onboarding work, and the rules,
// stores, and calculations around them.
package bundle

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

// PendingOnboardingBundleStatus where a pending onboarding bundle is in its life cycle.
type PendingOnboardingBundleStatus string

const (
	PendingOnboardingBundleStatusNew     PendingOnboardingBundleStatus = "new"
	PendingOnboardingBundleStatusQueued  PendingOnboardingBundleStatus = "queued"
	PendingOnboardingBundleStatusRunning PendingOnboardingBundleStatus = "running"
	PendingOnboardingBundleStatusDone    PendingOnboardingBundleStatus = "done"
	PendingOnboardingBundleStatusFailed  PendingOnboardingBundleStatus = "failed"
)

// PendingOnboardingBundle is one pending onboarding bundle, with what the planners need to act on it.
type PendingOnboardingBundle struct {
	Code        string
	Label       string
	Summary     string
	Locale      string
	ExternalRef string
	Weight      float64
	Status      PendingOnboardingBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingOnboardingBundle) IsTerminal() bool {
	switch p.Status {
	case PendingOnboardingBundleStatusFailed:
		return true
	}
	return false
}

func (p *PendingOnboardingBundle) CanMoveTo(next PendingOnboardingBundleStatus) bool {
	switch p.Status {
	case PendingOnboardingBundleStatusNew:
		return next == PendingOnboardingBundleStatusDone || next == PendingOnboardingBundleStatusFailed
	case PendingOnboardingBundleStatusQueued:
		return next == PendingOnboardingBundleStatusRunning || next == PendingOnboardingBundleStatusFailed
	case PendingOnboardingBundleStatusRunning:
		return next == PendingOnboardingBundleStatusDone
	case PendingOnboardingBundleStatusDone:
		switch next {
		case PendingOnboardingBundleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PendingOnboardingBundle) MoveTo(next PendingOnboardingBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending onboarding bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PendingOnboardingBundle) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Label)
}

func (p *PendingOnboardingBundle) MeasuredValue() float64 {
	return p.Weight
}

func (p *PendingOnboardingBundle) Copy() *PendingOnboardingBundle {
	return &PendingOnboardingBundle{
		Code:        p.Code,
		Label:       p.Label,
		Summary:     p.Summary,
		Locale:      p.Locale,
		ExternalRef: p.ExternalRef,
		Weight:      p.Weight,
		Status:      p.Status,
	}
}

func (p *PendingOnboardingBundle) GroupKey() string {
	return text.Normalize(p.Locale)
}

// NewPendingOnboardingBundle starts a pending onboarding bundle in status new.
func NewPendingOnboardingBundle(code string, label string) *PendingOnboardingBundle {
	return &PendingOnboardingBundle{
		Code:        code,
		Label:       label,
		Summary:     "",
		Locale:      "",
		ExternalRef: "",
		Weight:      0.0,
		Status:      PendingOnboardingBundleStatusNew,
	}
}

// PendingOnboardingBundleRule is a rule a pending onboarding bundle must pass. Check returns its problems, or
// none.
type PendingOnboardingBundleRule interface {
	Check(item *PendingOnboardingBundle) []string
}

type PendingOnboardingBundleCodePrefixRule struct {
	Prefix string
}

var _ PendingOnboardingBundleRule = (*PendingOnboardingBundleCodePrefixRule)(nil)

func (p *PendingOnboardingBundleCodePrefixRule) Check(item *PendingOnboardingBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingOnboardingBundleWeightRangeRule struct {
	Min float64
	Max float64
}

var _ PendingOnboardingBundleRule = (*PendingOnboardingBundleWeightRangeRule)(nil)

func (p *PendingOnboardingBundleWeightRangeRule) Check(item *PendingOnboardingBundle) []string {
	value := item.Weight
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("weight %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingOnboardingBundleLabelLengthRule struct {
	MaxLength int
}

var _ PendingOnboardingBundleRule = (*PendingOnboardingBundleLabelLengthRule)(nil)

func (p *PendingOnboardingBundleLabelLengthRule) Check(item *PendingOnboardingBundle) []string {
	size := len(item.Label)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingOnboardingBundleRequiredSummaryRule struct {
	Message string
}

var _ PendingOnboardingBundleRule = (*PendingOnboardingBundleRequiredSummaryRule)(nil)

func (p *PendingOnboardingBundleRequiredSummaryRule) Check(item *PendingOnboardingBundle) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingOnboardingBundleRequiredLocaleRule struct {
	Message string
}

var _ PendingOnboardingBundleRule = (*PendingOnboardingBundleRequiredLocaleRule)(nil)

func (p *PendingOnboardingBundleRequiredLocaleRule) Check(item *PendingOnboardingBundle) []string {
	if strings.TrimSpace(item.Locale) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingOnboardingBundleRequiredCodeRule struct {
	Message string
}

var _ PendingOnboardingBundleRule = (*PendingOnboardingBundleRequiredCodeRule)(nil)

func (p *PendingOnboardingBundleRequiredCodeRule) Check(item *PendingOnboardingBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PendingOnboardingBundleValidator runs every rule of a pending onboarding bundle.
type PendingOnboardingBundleValidator struct {
	Rules []PendingOnboardingBundleRule
}

func (p *PendingOnboardingBundleValidator) Validate(item *PendingOnboardingBundle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingOnboardingBundleValidator) RequireValid(item *PendingOnboardingBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingOnboardingBundleValidator) ValidateAll(items []*PendingOnboardingBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingOnboardingBundleValidator() *PendingOnboardingBundleValidator {
	return &PendingOnboardingBundleValidator{
		Rules: []PendingOnboardingBundleRule{
			&PendingOnboardingBundleCodePrefixRule{Prefix: "X"},
			&PendingOnboardingBundleWeightRangeRule{Min: 2.9, Max: 735.1},
			&PendingOnboardingBundleLabelLengthRule{MaxLength: 64},
			&PendingOnboardingBundleRequiredSummaryRule{Message: "pending onboarding bundle needs an entry"},
			&PendingOnboardingBundleRequiredLocaleRule{Message: "pending onboarding bundle needs a value"},
			&PendingOnboardingBundleRequiredCodeRule{Message: "pending onboarding bundle needs an entry"},
		},
	}
}

// PendingOnboardingBundleStore keeps pending onboarding bundles by code.
type PendingOnboardingBundleStore interface {
	Find(code string) (*PendingOnboardingBundle, bool)
	Save(item *PendingOnboardingBundle)
	Remove(code string) bool
	List() []*PendingOnboardingBundle
}

// MemoryPendingOnboardingBundleStore keeps records in memory, in the order they were first saved.
type MemoryPendingOnboardingBundleStore struct {
	Items map[string]*PendingOnboardingBundle
	Order []string
}

var _ PendingOnboardingBundleStore = (*MemoryPendingOnboardingBundleStore)(nil)

func (m *MemoryPendingOnboardingBundleStore) Find(code string) (*PendingOnboardingBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingOnboardingBundleStore) Save(item *PendingOnboardingBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingOnboardingBundleStore) Remove(code string) bool {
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

func (m *MemoryPendingOnboardingBundleStore) List() []*PendingOnboardingBundle {
	out := []*PendingOnboardingBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingOnboardingBundleStore() PendingOnboardingBundleStore {
	return &MemoryPendingOnboardingBundleStore{Items: map[string]*PendingOnboardingBundle{}, Order: []string{}}
}

// CachedPendingOnboardingBundleStore serves reads from a short-lived cache in front of another store.
type CachedPendingOnboardingBundleStore struct {
	Inner  PendingOnboardingBundleStore
	Cache  *cache.TTLCache[*PendingOnboardingBundle]
	Hits   int
	Misses int
}

var _ PendingOnboardingBundleStore = (*CachedPendingOnboardingBundleStore)(nil)

func (c *CachedPendingOnboardingBundleStore) Find(code string) (*PendingOnboardingBundle, bool) {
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

func (c *CachedPendingOnboardingBundleStore) Save(item *PendingOnboardingBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingOnboardingBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingOnboardingBundleStore) List() []*PendingOnboardingBundle {
	return c.Inner.List()
}

func NewCachedPendingOnboardingBundleStore(inner PendingOnboardingBundleStore, ttl int, clockValue clock.Clock) PendingOnboardingBundleStore {
	return &CachedPendingOnboardingBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingOnboardingBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingOnboardingBundleQuery selects pending onboarding bundles. Empty fields match all.
type PendingOnboardingBundleQuery struct {
	Locale    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (p *PendingOnboardingBundleQuery) Matches(item *PendingOnboardingBundle) bool {
	if p.Locale != "" && text.Normalize(item.Locale) != text.Normalize(p.Locale) {
		return false
	}
	if item.Weight < p.MinWeight {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingOnboardingBundleQuery) Apply(items []*PendingOnboardingBundle) []*PendingOnboardingBundle {
	matched := collections.Filter(items, func(candidate *PendingOnboardingBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingOnboardingBundles(store PendingOnboardingBundleStore, query *PendingOnboardingBundleQuery) []*PendingOnboardingBundle {
	return query.Apply(store.List())
}

// PendingOnboardingBundleFactor is one step of the pending onboarding bundle calculation.
type PendingOnboardingBundleFactor interface {
	Describe() string
	Adjust(item *PendingOnboardingBundle, value float64) float64
}

type PercentPendingOnboardingBundleAdjuster struct {
	Percent float64
}

var _ PendingOnboardingBundleFactor = (*PercentPendingOnboardingBundleAdjuster)(nil)

func (p *PercentPendingOnboardingBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingOnboardingBundleAdjuster) Adjust(item *PendingOnboardingBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocalePendingOnboardingBundleAdjuster struct {
	Factors map[string]float64
}

var _ PendingOnboardingBundleFactor = (*LocalePendingOnboardingBundleAdjuster)(nil)

func (l *LocalePendingOnboardingBundleAdjuster) Describe() string {
	return "by locale"
}

func (l *LocalePendingOnboardingBundleAdjuster) Adjust(item *PendingOnboardingBundle, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumPendingOnboardingBundleAdjuster struct {
	Minimum float64
}

var _ PendingOnboardingBundleFactor = (*MinimumPendingOnboardingBundleAdjuster)(nil)

func (m *MinimumPendingOnboardingBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPendingOnboardingBundleAdjuster) Adjust(item *PendingOnboardingBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapPendingOnboardingBundleAdjuster struct {
	Cap float64
}

var _ PendingOnboardingBundleFactor = (*CapPendingOnboardingBundleAdjuster)(nil)

func (c *CapPendingOnboardingBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPendingOnboardingBundleAdjuster) Adjust(item *PendingOnboardingBundle, value float64) float64 {
	return min(value, c.Cap)
}

type PendingOnboardingBundleWeightOffsetAdjuster struct {
	Weight float64
}

var _ PendingOnboardingBundleFactor = (*PendingOnboardingBundleWeightOffsetAdjuster)(nil)

func (p *PendingOnboardingBundleWeightOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus weight times %v", p.Weight)
}

func (p *PendingOnboardingBundleWeightOffsetAdjuster) Adjust(item *PendingOnboardingBundle, value float64) float64 {
	return value + item.Weight*p.Weight
}

type FlaggedPendingOnboardingBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingOnboardingBundleFactor = (*FlaggedPendingOnboardingBundleAdjuster)(nil)

func (f *FlaggedPendingOnboardingBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingOnboardingBundleAdjuster) Adjust(item *PendingOnboardingBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PendingOnboardingBundleEngine runs the pending onboarding bundle steps in order and keeps a trace of each.
type PendingOnboardingBundleEngine struct {
	Steps   []PendingOnboardingBundleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingOnboardingBundleEngine) Price(item *PendingOnboardingBundle) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingOnboardingBundleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingOnboardingBundleEngine) EvaluateAll(items []*PendingOnboardingBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Price(item)
	}
	return results
}

func DefaultPendingOnboardingBundleEngine(flagsValue *flags.Registry) *PendingOnboardingBundleEngine {
	return &PendingOnboardingBundleEngine{
		Steps: []PendingOnboardingBundleFactor{
			&PercentPendingOnboardingBundleAdjuster{Percent: 15.0},
			&LocalePendingOnboardingBundleAdjuster{Factors: map[string]float64{"north": 1.26}},
			&MinimumPendingOnboardingBundleAdjuster{Minimum: 38.5},
			&CapPendingOnboardingBundleAdjuster{Cap: 7056.0},
			&PendingOnboardingBundleWeightOffsetAdjuster{Weight: 0.2},
			&FlaggedPendingOnboardingBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-onboarding-bundle-seasonal",
				Percent: -3.9,
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 96075.9,
	}
}

// PendingOnboardingBundleView how screens and exports show a pending onboarding bundle.
type PendingOnboardingBundleView struct {
	Code        string
	LabelText   string
	Summary     string
	Locale      string
	ExternalRef string
	WeightText  string
	StatusLabel string
}

func ToPendingOnboardingBundleView(item *PendingOnboardingBundle) *PendingOnboardingBundleView {
	return &PendingOnboardingBundleView{
		Code:        item.Code,
		LabelText:   text.Truncate(item.Label, 80),
		Summary:     item.Summary,
		Locale:      text.Truncate(item.Locale, 80),
		ExternalRef: item.ExternalRef,
		WeightText:  strconv.FormatFloat(item.Weight, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPendingOnboardingBundleViews(items []*PendingOnboardingBundle) []*PendingOnboardingBundleView {
	views := []*PendingOnboardingBundleView{}
	for _, item := range items {
		views = append(views, ToPendingOnboardingBundleView(item))
	}
	return views
}

func SumPendingOnboardingBundleView(view *PendingOnboardingBundleView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return parsedWeight, nil
}

// PendingOnboardingBundleReport totals of pending onboarding bundles by locale.
type PendingOnboardingBundleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingOnboardingBundleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingOnboardingBundleReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPendingOnboardingBundleReport(title string, items []*PendingOnboardingBundle, clockValue clock.Clock) *PendingOnboardingBundleReport {
	groups := collections.GroupBy(items, func(entry *PendingOnboardingBundle) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingOnboardingBundle) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingOnboardingBundleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingOnboardingBundleDesk moves pending onboarding bundles through their life cycle and keeps a journal
// of what it did.
type PendingOnboardingBundleDesk struct {
	Store     PendingOnboardingBundleStore
	Validator *PendingOnboardingBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingOnboardingBundleEngine
}

func (p *PendingOnboardingBundleDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingOnboardingBundleDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending onboarding bundle %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingOnboardingBundleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (p *PendingOnboardingBundleDesk) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending onboarding bundle %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingOnboardingBundleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (p *PendingOnboardingBundleDesk) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending onboarding bundle %v not found", code)
	}
	result := p.Engine.Price(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingOnboardingBundleDesk) Scan(cutoff int) int {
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

func NewPendingOnboardingBundleDesk(store PendingOnboardingBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingOnboardingBundleDesk {
	return &PendingOnboardingBundleDesk{
		Store:     store,
		Validator: DefaultPendingOnboardingBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingOnboardingBundleEngine(flagsValue),
	}
}

func PendingOnboardingBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

func PendingOnboardingBundleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
