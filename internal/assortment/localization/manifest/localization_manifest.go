// Package manifest holds the localization manifest records of assortment's localization work, and the rules,
// stores, and calculations around them.
package manifest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationManifestStatus where a localization manifest is in its life cycle.
type LocalizationManifestStatus string

const (
	LocalizationManifestStatusProposed  LocalizationManifestStatus = "proposed"
	LocalizationManifestStatusApproved  LocalizationManifestStatus = "approved"
	LocalizationManifestStatusRejected  LocalizationManifestStatus = "rejected"
	LocalizationManifestStatusWithdrawn LocalizationManifestStatus = "withdrawn"
)

// LocalizationManifest is a localization manifest as the localization team keeps it.
type LocalizationManifest struct {
	Code         string
	Title        string
	Score        float64
	LeadTimeDays int
	DiscountRate float64
	CreatedAt    int
	Brand        string
	Currency     string
	Notes        string
	UnitPrice    float64
	Status       LocalizationManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationManifest) IsTerminal() bool {
	switch l.Status {
	case LocalizationManifestStatusWithdrawn:
		return true
	}
	return false
}

func (l *LocalizationManifest) CanMoveTo(next LocalizationManifestStatus) bool {
	switch l.Status {
	case LocalizationManifestStatusProposed:
		switch next {
		case LocalizationManifestStatusRejected:
			return true
		}
		return false
	case LocalizationManifestStatusApproved:
		switch next {
		case LocalizationManifestStatusRejected, LocalizationManifestStatusWithdrawn:
			return true
		}
		return false
	case LocalizationManifestStatusRejected:
		switch next {
		case LocalizationManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (l *LocalizationManifest) MoveTo(next LocalizationManifestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization manifest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LocalizationManifest) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Title)
}

func (l *LocalizationManifest) NetTotal() float64 {
	return math.Round(l.DiscountRate*float64(l.LeadTimeDays)*100) / 100
}

func (l *LocalizationManifest) Copy() *LocalizationManifest {
	return &LocalizationManifest{
		Code:         l.Code,
		Title:        l.Title,
		Score:        l.Score,
		LeadTimeDays: l.LeadTimeDays,
		DiscountRate: l.DiscountRate,
		CreatedAt:    l.CreatedAt,
		Brand:        l.Brand,
		Currency:     l.Currency,
		Notes:        l.Notes,
		UnitPrice:    l.UnitPrice,
		Status:       l.Status,
	}
}

func (l *LocalizationManifest) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLocalizationManifest starts a localization manifest in status proposed.
func NewLocalizationManifest(code string, title string) *LocalizationManifest {
	return &LocalizationManifest{
		Code:         code,
		Title:        title,
		Score:        0.0,
		LeadTimeDays: 0,
		DiscountRate: 0.0,
		CreatedAt:    0,
		Brand:        "",
		Currency:     "",
		Notes:        "",
		UnitPrice:    0.0,
		Status:       LocalizationManifestStatusProposed,
	}
}

// LocalizationManifestRule is a rule a localization manifest must pass. Check returns its problems, or none.
type LocalizationManifestRule interface {
	Check(item *LocalizationManifest) []string
}

type LocalizationManifestBrandLengthRule struct {
	MaxLength int
}

var _ LocalizationManifestRule = (*LocalizationManifestBrandLengthRule)(nil)

func (l *LocalizationManifestBrandLengthRule) Check(item *LocalizationManifest) []string {
	size := len(item.Brand)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("brand is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationManifestDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationManifestRule = (*LocalizationManifestDiscountRateRangeRule)(nil)

func (l *LocalizationManifestDiscountRateRangeRule) Check(item *LocalizationManifest) []string {
	value := item.DiscountRate
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("discount rate %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("discount rate %v is above %v", value, l.Max))
	}
	return problems
}

type LocalizationManifestCodePrefixRule struct {
	Prefix string
}

var _ LocalizationManifestRule = (*LocalizationManifestCodePrefixRule)(nil)

func (l *LocalizationManifestCodePrefixRule) Check(item *LocalizationManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LocalizationManifestValidator runs every rule of a localization manifest.
type LocalizationManifestValidator struct {
	Rules []LocalizationManifestRule
}

func (l *LocalizationManifestValidator) Validate(item *LocalizationManifest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationManifestValidator) RequireValid(item *LocalizationManifest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationManifestValidator) ValidateAll(items []*LocalizationManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationManifestValidator() *LocalizationManifestValidator {
	return &LocalizationManifestValidator{
		Rules: []LocalizationManifestRule{
			&LocalizationManifestBrandLengthRule{MaxLength: 80},
			&LocalizationManifestDiscountRateRangeRule{Min: 2.7, Max: 3773.9},
			&LocalizationManifestCodePrefixRule{Prefix: "Q"},
		},
	}
}

// LocalizationManifestStore keeps localization manifests by code.
type LocalizationManifestStore interface {
	Find(code string) (*LocalizationManifest, bool)
	Save(item *LocalizationManifest)
	Remove(code string) bool
	List() []*LocalizationManifest
}

// MemoryLocalizationManifestStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationManifestStore struct {
	Items map[string]*LocalizationManifest
	Order []string
}

var _ LocalizationManifestStore = (*MemoryLocalizationManifestStore)(nil)

func (m *MemoryLocalizationManifestStore) Find(code string) (*LocalizationManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationManifestStore) Save(item *LocalizationManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationManifestStore) Remove(code string) bool {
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

func (m *MemoryLocalizationManifestStore) List() []*LocalizationManifest {
	out := []*LocalizationManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationManifestStore() LocalizationManifestStore {
	return &MemoryLocalizationManifestStore{Items: map[string]*LocalizationManifest{}, Order: []string{}}
}

// CachedLocalizationManifestStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationManifestStore struct {
	Inner  LocalizationManifestStore
	Cache  *cache.TTLCache[*LocalizationManifest]
	Hits   int
	Misses int
}

var _ LocalizationManifestStore = (*CachedLocalizationManifestStore)(nil)

func (c *CachedLocalizationManifestStore) Find(code string) (*LocalizationManifest, bool) {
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

func (c *CachedLocalizationManifestStore) Save(item *LocalizationManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationManifestStore) List() []*LocalizationManifest {
	return c.Inner.List()
}

func NewCachedLocalizationManifestStore(inner LocalizationManifestStore, ttl int, clockValue clock.Clock) LocalizationManifestStore {
	return &CachedLocalizationManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationManifest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationManifestQuery selects localization manifests. Empty fields match all.
type LocalizationManifestQuery struct {
	Title           string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (l *LocalizationManifestQuery) Matches(item *LocalizationManifest) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.LeadTimeDays < l.MinLeadTimeDays {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationManifestQuery) Apply(items []*LocalizationManifest) []*LocalizationManifest {
	matched := collections.Filter(items, func(candidate *LocalizationManifest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationManifests(store LocalizationManifestStore, query *LocalizationManifestQuery) []*LocalizationManifest {
	return query.Apply(store.List())
}

// LocalizationManifestAdjuster is one step of the localization manifest calculation.
type LocalizationManifestAdjuster interface {
	Describe() string
	Adjust(item *LocalizationManifest, value float64) float64
}

type TieredLocalizationManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LocalizationManifestAdjuster = (*TieredLocalizationManifestAdjuster)(nil)

func (tlma *TieredLocalizationManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlma.Bounds))
}

func (tlma *TieredLocalizationManifestAdjuster) Adjust(item *LocalizationManifest, value float64) float64 {
	for index := range len(tlma.Bounds) {
		if value <= tlma.Bounds[index] && index < len(tlma.Rates) {
			return value * tlma.Rates[index]
		}
	}
	return value
}

type PercentLocalizationManifestAdjuster struct {
	Percent float64
}

var _ LocalizationManifestAdjuster = (*PercentLocalizationManifestAdjuster)(nil)

func (p *PercentLocalizationManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationManifestAdjuster) Adjust(item *LocalizationManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LocalizationManifestScoreOffsetAdjuster struct {
	Weight float64
}

var _ LocalizationManifestAdjuster = (*LocalizationManifestScoreOffsetAdjuster)(nil)

func (l *LocalizationManifestScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", l.Weight)
}

func (l *LocalizationManifestScoreOffsetAdjuster) Adjust(item *LocalizationManifest, value float64) float64 {
	return value + item.Score*l.Weight
}

// LocalizationManifestEngine runs the localization manifest steps in order and keeps a trace of each.
type LocalizationManifestEngine struct {
	Steps   []LocalizationManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationManifestEngine) Evaluate(item *LocalizationManifest) float64 {
	current := item.NetTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationManifestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationManifestEngine) EvaluateAll(items []*LocalizationManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLocalizationManifestEngine() *LocalizationManifestEngine {
	return &LocalizationManifestEngine{
		Steps: []LocalizationManifestAdjuster{
			&TieredLocalizationManifestAdjuster{Bounds: []float64{6962.0, 7615.0}, Rates: []float64{0.9, 0.92}},
			&PercentLocalizationManifestAdjuster{Percent: 18.4},
			&LocalizationManifestScoreOffsetAdjuster{Weight: 1.84},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 24814.4,
	}
}

// LocalizationManifestView how screens and exports show a localization manifest.
type LocalizationManifestView struct {
	Code          string
	Title         string
	Score         string
	LeadTimeDays  string
	DiscountRate  string
	CreatedAt     string
	Brand         string
	Currency      string
	Notes         string
	UnitPriceText string
	StatusLabel   string
}

func ToLocalizationManifestView(item *LocalizationManifest) *LocalizationManifestView {
	return &LocalizationManifestView{
		Code:          item.Code,
		Title:         item.Title,
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		Brand:         item.Brand,
		Currency:      item.Currency,
		Notes:         item.Notes,
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationManifestViews(items []*LocalizationManifest) []*LocalizationManifestView {
	views := []*LocalizationManifestView{}
	for _, item := range items {
		views = append(views, ToLocalizationManifestView(item))
	}
	return views
}

func SumLocalizationManifestView(view *LocalizationManifestView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return parsedScore + float64(parsedLeadTimeDays) + parsedDiscountRate, nil
}

// LocalizationManifestWorkflow moves localization manifests through their life cycle and keeps a journal of
// what it did.
type LocalizationManifestWorkflow struct {
	Store     LocalizationManifestStore
	Validator *LocalizationManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationManifestEngine
}

func (l *LocalizationManifestWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationManifestWorkflow) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization manifest %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationManifestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LocalizationManifestWorkflow) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization manifest %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationManifestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LocalizationManifestWorkflow) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization manifest %v not found", code)
	}
	result := l.Engine.Evaluate(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationManifestWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLocalizationManifestWorkflow(store LocalizationManifestStore, clockValue clock.Clock) *LocalizationManifestWorkflow {
	return &LocalizationManifestWorkflow{
		Store:     store,
		Validator: DefaultLocalizationManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationManifestEngine(),
	}
}

// ProbeLocalizationManifest runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationManifest() int {
	policy := retry.DefaultPolicy("localization-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeLocalizationManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func LocalizationManifestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// LocalizationManifestBudgetFit counts how many amounts fit in a budget of 90306.0, in order.
func LocalizationManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90306.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
