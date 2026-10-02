// Package plan holds the localization plan records of assortment's localization work, and the rules, stores,
// and calculations around them.
package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LocalizationPlanStatus where a localization plan is in its life cycle.
type LocalizationPlanStatus string

const (
	LocalizationPlanStatusRequested LocalizationPlanStatus = "requested"
	LocalizationPlanStatusGranted   LocalizationPlanStatus = "granted"
	LocalizationPlanStatusRevoked   LocalizationPlanStatus = "revoked"
	LocalizationPlanStatusExpired   LocalizationPlanStatus = "expired"
)

// LocalizationPlan is a localization plan as the localization team keeps it.
type LocalizationPlan struct {
	Code    string
	Name    string
	Channel string
	Margin  float64
	Title   string
	Maximum float64
	Status  LocalizationPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationPlan) IsTerminal() bool {
	switch l.Status {
	case LocalizationPlanStatusExpired:
		return true
	}
	return false
}

func (l *LocalizationPlan) CanMoveTo(next LocalizationPlanStatus) bool {
	switch l.Status {
	case LocalizationPlanStatusRequested:
		return next == LocalizationPlanStatusExpired
	case LocalizationPlanStatusGranted:
		return next == LocalizationPlanStatusRevoked || next == LocalizationPlanStatusExpired
	case LocalizationPlanStatusRevoked:
		return next == LocalizationPlanStatusExpired
	}
	return false
}

func (l *LocalizationPlan) MoveTo(next LocalizationPlanStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization plan %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationPlan) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *LocalizationPlan) ProjectedExposure() float64 {
	return math.Round((l.Maximum+l.Margin)*100) / 100
}

func (l *LocalizationPlan) Copy() *LocalizationPlan {
	return &LocalizationPlan{
		Code:    l.Code,
		Name:    l.Name,
		Channel: l.Channel,
		Margin:  l.Margin,
		Title:   l.Title,
		Maximum: l.Maximum,
		Status:  l.Status,
	}
}

func (l *LocalizationPlan) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewLocalizationPlan starts a localization plan in status requested.
func NewLocalizationPlan(code string, name string) *LocalizationPlan {
	return &LocalizationPlan{
		Code:    code,
		Name:    name,
		Channel: "",
		Margin:  0.0,
		Title:   "",
		Maximum: 0.0,
		Status:  LocalizationPlanStatusRequested,
	}
}

// LocalizationPlanRule is a rule a localization plan must pass. Check returns its problems, or none.
type LocalizationPlanRule interface {
	Check(item *LocalizationPlan) []string
}

type LocalizationPlanRequiredTitleRule struct {
	Message string
}

var _ LocalizationPlanRule = (*LocalizationPlanRequiredTitleRule)(nil)

func (l *LocalizationPlanRequiredTitleRule) Check(item *LocalizationPlan) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationPlanRequiredCodeRule struct {
	Message string
}

var _ LocalizationPlanRule = (*LocalizationPlanRequiredCodeRule)(nil)

func (l *LocalizationPlanRequiredCodeRule) Check(item *LocalizationPlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationPlanAllowedNameRule struct {
	Allowed []string
}

var _ LocalizationPlanRule = (*LocalizationPlanAllowedNameRule)(nil)

func (l *LocalizationPlanAllowedNameRule) Check(item *LocalizationPlan) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is too long", item.Name)}
	}
	return []string{}
}

type LocalizationPlanMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ LocalizationPlanRule = (*LocalizationPlanMaximumRangeRule)(nil)

func (l *LocalizationPlanMaximumRangeRule) Check(item *LocalizationPlan) []string {
	value := item.Maximum
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type LocalizationPlanTitleLengthRule struct {
	MaxLength int
}

var _ LocalizationPlanRule = (*LocalizationPlanTitleLengthRule)(nil)

func (l *LocalizationPlanTitleLengthRule) Check(item *LocalizationPlan) []string {
	size := len(item.Title)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationPlanRequiredChannelRule struct {
	Message string
}

var _ LocalizationPlanRule = (*LocalizationPlanRequiredChannelRule)(nil)

func (l *LocalizationPlanRequiredChannelRule) Check(item *LocalizationPlan) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LocalizationPlanValidator runs every rule of a localization plan.
type LocalizationPlanValidator struct {
	Rules []LocalizationPlanRule
}

func (l *LocalizationPlanValidator) Validate(item *LocalizationPlan) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LocalizationPlanValidator) RequireValid(item *LocalizationPlan) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationPlanValidator) ValidateAll(items []*LocalizationPlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationPlanValidator() *LocalizationPlanValidator {
	return &LocalizationPlanValidator{
		Rules: []LocalizationPlanRule{
			&LocalizationPlanRequiredTitleRule{Message: "localization plan needs a value"},
			&LocalizationPlanRequiredCodeRule{Message: "localization plan needs a value"},
			&LocalizationPlanAllowedNameRule{Allowed: []string{"fallback", "batched"}},
			&LocalizationPlanMaximumRangeRule{Min: 7.6, Max: 2987.8},
			&LocalizationPlanTitleLengthRule{MaxLength: 80},
			&LocalizationPlanRequiredChannelRule{Message: "localization plan needs this field"},
		},
	}
}

// LocalizationPlanStore keeps localization plans by code.
type LocalizationPlanStore interface {
	Find(code string) (*LocalizationPlan, bool)
	Save(item *LocalizationPlan)
	Remove(code string) bool
	List() []*LocalizationPlan
}

// MemoryLocalizationPlanStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationPlanStore struct {
	Items map[string]*LocalizationPlan
	Order []string
}

var _ LocalizationPlanStore = (*MemoryLocalizationPlanStore)(nil)

func (m *MemoryLocalizationPlanStore) Find(code string) (*LocalizationPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationPlanStore) Save(item *LocalizationPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationPlanStore) Remove(code string) bool {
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

func (m *MemoryLocalizationPlanStore) List() []*LocalizationPlan {
	out := []*LocalizationPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationPlanStore() LocalizationPlanStore {
	return &MemoryLocalizationPlanStore{Items: map[string]*LocalizationPlan{}, Order: []string{}}
}

// CachedLocalizationPlanStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationPlanStore struct {
	Inner  LocalizationPlanStore
	Cache  *cache.TTLCache[*LocalizationPlan]
	Hits   int
	Misses int
}

var _ LocalizationPlanStore = (*CachedLocalizationPlanStore)(nil)

func (c *CachedLocalizationPlanStore) Find(code string) (*LocalizationPlan, bool) {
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

func (c *CachedLocalizationPlanStore) Save(item *LocalizationPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationPlanStore) List() []*LocalizationPlan {
	return c.Inner.List()
}

func NewCachedLocalizationPlanStore(inner LocalizationPlanStore, ttl int, clockValue clock.Clock) LocalizationPlanStore {
	return &CachedLocalizationPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationPlan](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationPlanQuery selects localization plans. Empty fields match all.
type LocalizationPlanQuery struct {
	Channel    string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (l *LocalizationPlanQuery) Matches(item *LocalizationPlan) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Maximum < l.MinMaximum {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationPlanQuery) Apply(items []*LocalizationPlan) []*LocalizationPlan {
	matched := collections.Filter(items, func(candidate *LocalizationPlan) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationPlans(store LocalizationPlanStore, query *LocalizationPlanQuery) []*LocalizationPlan {
	return query.Apply(store.List())
}

// LocalizationPlanModifier is one step of the localization plan calculation.
type LocalizationPlanModifier interface {
	Describe() string
	Adjust(item *LocalizationPlan, value float64) float64
}

type RoundingLocalizationPlanAdjuster struct {
	Step float64
}

var _ LocalizationPlanModifier = (*RoundingLocalizationPlanAdjuster)(nil)

func (r *RoundingLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLocalizationPlanAdjuster) Adjust(item *LocalizationPlan, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapLocalizationPlanAdjuster struct {
	Cap float64
}

var _ LocalizationPlanModifier = (*CapLocalizationPlanAdjuster)(nil)

func (c *CapLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLocalizationPlanAdjuster) Adjust(item *LocalizationPlan, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumLocalizationPlanAdjuster struct {
	Minimum float64
}

var _ LocalizationPlanModifier = (*MinimumLocalizationPlanAdjuster)(nil)

func (m *MinimumLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLocalizationPlanAdjuster) Adjust(item *LocalizationPlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLocalizationPlanAdjuster struct {
	Percent float64
}

var _ LocalizationPlanModifier = (*PercentLocalizationPlanAdjuster)(nil)

func (p *PercentLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLocalizationPlanAdjuster) Adjust(item *LocalizationPlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedLocalizationPlanAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LocalizationPlanModifier = (*FlaggedLocalizationPlanAdjuster)(nil)

func (f *FlaggedLocalizationPlanAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLocalizationPlanAdjuster) Adjust(item *LocalizationPlan, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelLocalizationPlanAdjuster struct {
	Factors map[string]float64
}

var _ LocalizationPlanModifier = (*ChannelLocalizationPlanAdjuster)(nil)

func (c *ChannelLocalizationPlanAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelLocalizationPlanAdjuster) Adjust(item *LocalizationPlan, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LocalizationPlanEngine runs the localization plan steps in order and keeps a trace of each.
type LocalizationPlanEngine struct {
	Steps   []LocalizationPlanModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LocalizationPlanEngine) Price(item *LocalizationPlan) float64 {
	current := item.ProjectedExposure()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LocalizationPlanEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LocalizationPlanEngine) EvaluateAll(items []*LocalizationPlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLocalizationPlanEngine(flagsValue *flags.Registry) *LocalizationPlanEngine {
	return &LocalizationPlanEngine{
		Steps: []LocalizationPlanModifier{
			&RoundingLocalizationPlanAdjuster{Step: 0.5},
			&CapLocalizationPlanAdjuster{Cap: 9170.0},
			&MinimumLocalizationPlanAdjuster{Minimum: 1.1},
			&PercentLocalizationPlanAdjuster{Percent: -22.4},
			&FlaggedLocalizationPlanAdjuster{
				Flags:   flagsValue,
				Flag:    "localization-plan-weighted",
				Percent: 6.5,
			},
			&ChannelLocalizationPlanAdjuster{Factors: map[string]float64{"east": 0.75, "retail": 0.97}},
		},
		Trace:   []string{},
		Floor:   2.2,
		Ceiling: 34662.7,
	}
}

// LocalizationPlanView how screens and exports show a localization plan.
type LocalizationPlanView struct {
	Code        string
	NameText    string
	ChannelText string
	Margin      string
	TitleText   string
	Maximum     string
	StatusLabel string
}

func ToLocalizationPlanView(item *LocalizationPlan) *LocalizationPlanView {
	return &LocalizationPlanView{
		Code:        item.Code,
		NameText:    item.Name,
		ChannelText: item.Channel,
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		TitleText:   item.Title,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationPlanViews(items []*LocalizationPlan) []*LocalizationPlanView {
	views := []*LocalizationPlanView{}
	for _, item := range items {
		views = append(views, ToLocalizationPlanView(item))
	}
	return views
}

func SumLocalizationPlanView(view *LocalizationPlanView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedMargin + parsedMaximum, nil
}

// LocalizationPlanCoordinator moves localization plans through their life cycle and keeps a journal of what
// it did.
type LocalizationPlanCoordinator struct {
	Store     LocalizationPlanStore
	Validator *LocalizationPlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LocalizationPlanEngine
}

func (l *LocalizationPlanCoordinator) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationPlanCoordinator) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization plan %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationPlanStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *LocalizationPlanCoordinator) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization plan %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationPlanStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *LocalizationPlanCoordinator) Estimate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("localization plan %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LocalizationPlanCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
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

func NewLocalizationPlanCoordinator(store LocalizationPlanStore, clockValue clock.Clock, flagsValue *flags.Registry) *LocalizationPlanCoordinator {
	return &LocalizationPlanCoordinator{
		Store:     store,
		Validator: DefaultLocalizationPlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLocalizationPlanEngine(flagsValue),
	}
}

// ProbeLocalizationPlan runs the default retry policy against a probe that succeeds late.
func ProbeLocalizationPlan() int {
	policy := retry.DefaultPolicy("localization-plan")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LocalizationPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.21
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeLocalizationPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLocalizationPlanCode puts a localization plan code in its canonical LP- form.
func NormalizeLocalizationPlanCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LP-") {
		return clean
	}
	return fmt.Sprintf("LP-%v", strings.ReplaceAll(clean, " ", "-"))
}
