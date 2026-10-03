package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeTemplateStatus where a fee template is in its life cycle.
type FeeTemplateStatus string

const (
	FeeTemplateStatusIdle     FeeTemplateStatus = "idle"
	FeeTemplateStatusWarming  FeeTemplateStatus = "warming"
	FeeTemplateStatusReady    FeeTemplateStatus = "ready"
	FeeTemplateStatusDraining FeeTemplateStatus = "draining"
	FeeTemplateStatusStopped  FeeTemplateStatus = "stopped"
)

// FeeTemplate is the record of a fee template and its current status.
type FeeTemplate struct {
	Code       string
	Label      string
	Locale     string
	ExpiresAt  int
	WindowDays int
	Status     FeeTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeTemplate) IsTerminal() bool {
	switch f.Status {
	case FeeTemplateStatusStopped:
		return true
	}
	return false
}

func (f *FeeTemplate) CanMoveTo(next FeeTemplateStatus) bool {
	switch f.Status {
	case FeeTemplateStatusIdle:
		switch next {
		case FeeTemplateStatusWarming, FeeTemplateStatusStopped:
			return true
		}
		return false
	case FeeTemplateStatusWarming:
		return next == FeeTemplateStatusReady || next == FeeTemplateStatusDraining
	case FeeTemplateStatusReady:
		switch next {
		case FeeTemplateStatusDraining, FeeTemplateStatusStopped:
			return true
		}
		return false
	case FeeTemplateStatusDraining:
		return next == FeeTemplateStatusStopped
	}
	return false
}

func (f *FeeTemplate) MoveTo(next FeeTemplateStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee template %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FeeTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FeeTemplate) WeightedLoad() float64 {
	return math.Round((float64(f.WindowDays)-float64(f.ExpiresAt))*100) / 100
}

func (f *FeeTemplate) Copy() *FeeTemplate {
	return &FeeTemplate{
		Code:       f.Code,
		Label:      f.Label,
		Locale:     f.Locale,
		ExpiresAt:  f.ExpiresAt,
		WindowDays: f.WindowDays,
		Status:     f.Status,
	}
}

func (f *FeeTemplate) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFeeTemplate starts a fee template in status idle.
func NewFeeTemplate(code string, label string) *FeeTemplate {
	return &FeeTemplate{
		Code:       code,
		Label:      label,
		Locale:     "",
		ExpiresAt:  0,
		WindowDays: 0,
		Status:     FeeTemplateStatusIdle,
	}
}

// FeeTemplateRule is a rule a fee template must pass. Check returns its problems, or none.
type FeeTemplateRule interface {
	Check(item *FeeTemplate) []string
}

type FeeTemplateCodePrefixRule struct {
	Prefix string
}

var _ FeeTemplateRule = (*FeeTemplateCodePrefixRule)(nil)

func (f *FeeTemplateCodePrefixRule) Check(item *FeeTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FeeTemplateLabelLengthRule struct {
	MaxLength int
}

var _ FeeTemplateRule = (*FeeTemplateLabelLengthRule)(nil)

func (f *FeeTemplateLabelLengthRule) Check(item *FeeTemplate) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeTemplateCodeLengthRule struct {
	MaxLength int
}

var _ FeeTemplateRule = (*FeeTemplateCodeLengthRule)(nil)

func (f *FeeTemplateCodeLengthRule) Check(item *FeeTemplate) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeTemplateRequiredLabelRule struct {
	Message string
}

var _ FeeTemplateRule = (*FeeTemplateRequiredLabelRule)(nil)

func (f *FeeTemplateRequiredLabelRule) Check(item *FeeTemplate) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FeeTemplateValidator runs every rule of a fee template.
type FeeTemplateValidator struct {
	Rules []FeeTemplateRule
}

func (f *FeeTemplateValidator) Validate(item *FeeTemplate) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeTemplateValidator) RequireValid(item *FeeTemplate) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeTemplateValidator) ValidateAll(items []*FeeTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeTemplateValidator() *FeeTemplateValidator {
	return &FeeTemplateValidator{
		Rules: []FeeTemplateRule{
			&FeeTemplateCodePrefixRule{Prefix: "Q"},
			&FeeTemplateLabelLengthRule{MaxLength: 32},
			&FeeTemplateCodeLengthRule{MaxLength: 80},
			&FeeTemplateRequiredLabelRule{Message: "fee template needs an entry"},
		},
	}
}

// FeeTemplateStore keeps fee templates by code.
type FeeTemplateStore interface {
	Find(code string) (*FeeTemplate, bool)
	Save(item *FeeTemplate)
	Remove(code string) bool
	List() []*FeeTemplate
}

// MemoryFeeTemplateStore keeps records in memory, in the order they were first saved.
type MemoryFeeTemplateStore struct {
	Items map[string]*FeeTemplate
	Order []string
}

var _ FeeTemplateStore = (*MemoryFeeTemplateStore)(nil)

func (m *MemoryFeeTemplateStore) Find(code string) (*FeeTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeTemplateStore) Save(item *FeeTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeTemplateStore) Remove(code string) bool {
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

func (m *MemoryFeeTemplateStore) List() []*FeeTemplate {
	out := []*FeeTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeTemplateStore() FeeTemplateStore {
	return &MemoryFeeTemplateStore{Items: map[string]*FeeTemplate{}, Order: []string{}}
}

// CachedFeeTemplateStore serves reads from a short-lived cache in front of another store.
type CachedFeeTemplateStore struct {
	Inner  FeeTemplateStore
	Cache  *cache.TTLCache[*FeeTemplate]
	Hits   int
	Misses int
}

var _ FeeTemplateStore = (*CachedFeeTemplateStore)(nil)

func (c *CachedFeeTemplateStore) Find(code string) (*FeeTemplate, bool) {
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

func (c *CachedFeeTemplateStore) Save(item *FeeTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeTemplateStore) List() []*FeeTemplate {
	return c.Inner.List()
}

func NewCachedFeeTemplateStore(inner FeeTemplateStore, ttl int, clockValue clock.Clock) FeeTemplateStore {
	return &CachedFeeTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeTemplate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeTemplateQuery selects fee templates. Empty fields match all.
type FeeTemplateQuery struct {
	Locale        string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (f *FeeTemplateQuery) Matches(item *FeeTemplate) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.WindowDays < f.MinWindowDays {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeTemplateQuery) Apply(items []*FeeTemplate) []*FeeTemplate {
	matched := collections.Filter(items, func(candidate *FeeTemplate) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeTemplates(store FeeTemplateStore, query *FeeTemplateQuery) []*FeeTemplate {
	return query.Apply(store.List())
}

// FeeTemplateStep is one step of the fee template calculation.
type FeeTemplateStep interface {
	Describe() string
	Adjust(item *FeeTemplate, value float64) float64
}

type PercentFeeTemplateAdjuster struct {
	Percent float64
}

var _ FeeTemplateStep = (*PercentFeeTemplateAdjuster)(nil)

func (p *PercentFeeTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeTemplateAdjuster) Adjust(item *FeeTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FeeTemplateWindowDaysOffsetAdjuster struct {
	Weight float64
}

var _ FeeTemplateStep = (*FeeTemplateWindowDaysOffsetAdjuster)(nil)

func (f *FeeTemplateWindowDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus window days times %v", f.Weight)
}

func (f *FeeTemplateWindowDaysOffsetAdjuster) Adjust(item *FeeTemplate, value float64) float64 {
	return value + float64(item.WindowDays)*f.Weight
}

type CapFeeTemplateAdjuster struct {
	Cap float64
}

var _ FeeTemplateStep = (*CapFeeTemplateAdjuster)(nil)

func (c *CapFeeTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapFeeTemplateAdjuster) Adjust(item *FeeTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type LocaleFeeTemplateAdjuster struct {
	Factors map[string]float64
}

var _ FeeTemplateStep = (*LocaleFeeTemplateAdjuster)(nil)

func (l *LocaleFeeTemplateAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleFeeTemplateAdjuster) Adjust(item *FeeTemplate, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type RoundingFeeTemplateAdjuster struct {
	Step float64
}

var _ FeeTemplateStep = (*RoundingFeeTemplateAdjuster)(nil)

func (r *RoundingFeeTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeTemplateAdjuster) Adjust(item *FeeTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumFeeTemplateAdjuster struct {
	Minimum float64
}

var _ FeeTemplateStep = (*MinimumFeeTemplateAdjuster)(nil)

func (m *MinimumFeeTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFeeTemplateAdjuster) Adjust(item *FeeTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// FeeTemplateEngine runs the fee template steps in order and keeps a trace of each.
type FeeTemplateEngine struct {
	Steps   []FeeTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeTemplateEngine) Price(item *FeeTemplate) float64 {
	current := item.WeightedLoad()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeTemplateEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeTemplateEngine) EvaluateAll(items []*FeeTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Price(item)
	}
	return results
}

func DefaultFeeTemplateEngine() *FeeTemplateEngine {
	return &FeeTemplateEngine{
		Steps: []FeeTemplateStep{
			&PercentFeeTemplateAdjuster{Percent: 12.5},
			&FeeTemplateWindowDaysOffsetAdjuster{Weight: 0.03},
			&CapFeeTemplateAdjuster{Cap: 19041.0},
			&LocaleFeeTemplateAdjuster{Factors: map[string]float64{"central": 0.82, "south": 1.13}},
			&RoundingFeeTemplateAdjuster{Step: 1.0},
			&MinimumFeeTemplateAdjuster{Minimum: 32.3},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 89336.8,
	}
}

// FeeTemplateView how screens and exports show a fee template.
type FeeTemplateView struct {
	Code          string
	Label         string
	Locale        string
	ExpiresAtText string
	WindowDays    string
	StatusLabel   string
}

func ToFeeTemplateView(item *FeeTemplate) *FeeTemplateView {
	return &FeeTemplateView{
		Code:          text.Truncate(item.Code, 120),
		Label:         item.Label,
		Locale:        item.Locale,
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		WindowDays:    strconv.Itoa(item.WindowDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFeeTemplateViews(items []*FeeTemplate) []*FeeTemplateView {
	views := []*FeeTemplateView{}
	for _, item := range items {
		views = append(views, ToFeeTemplateView(item))
	}
	return views
}

func SumFeeTemplateView(view *FeeTemplateView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedWindowDays), nil
}

// FeeTemplateDesk moves fee templates through their life cycle and keeps a journal of what it did.
type FeeTemplateDesk struct {
	Store     FeeTemplateStore
	Validator *FeeTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FeeTemplateEngine
}

func (f *FeeTemplateDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FeeTemplateDesk) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee template %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FeeTemplateStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (f *FeeTemplateDesk) Complete(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("fee template %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FeeTemplateStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (f *FeeTemplateDesk) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("fee template %v not found", code)
	}
	result := f.Engine.Price(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FeeTemplateDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFeeTemplateDesk(store FeeTemplateStore, clockValue clock.Clock) *FeeTemplateDesk {
	return &FeeTemplateDesk{
		Store:     store,
		Validator: DefaultFeeTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFeeTemplateEngine(),
	}
}

// ClassifyFeeTemplate names the band a fee template score falls in.
func ClassifyFeeTemplate(score float64) string {
	if score < 35.9 {
		return "ok"
	}
	if score < 63.2 {
		return "low"
	}
	if score < 69.7 {
		return "medium"
	}
	if score < 90.6 {
		return "watch"
	}
	return "minimal"
}

func FeeTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// FeeTemplateBudgetFit counts how many amounts fit in a budget of 84058.0, in order.
func FeeTemplateBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 84058.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
