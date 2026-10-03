package cappedbasketwindow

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

// BasketTemplateStatus where a basket template is in its life cycle.
type BasketTemplateStatus string

const (
	BasketTemplateStatusCreated   BasketTemplateStatus = "created"
	BasketTemplateStatusValidated BasketTemplateStatus = "validated"
	BasketTemplateStatusPublished BasketTemplateStatus = "published"
	BasketTemplateStatusRetired   BasketTemplateStatus = "retired"
)

// BasketTemplate is one basket template, with what the planners need to act on it.
type BasketTemplate struct {
	Code     string
	Title    string
	Approved bool
	Ceiling  float64
	Rate     float64
	VendorID string
	Timezone string
	Name     string
	Source   string
	Channel  string
	Cost     float64
	Status   BasketTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketTemplate) IsTerminal() bool {
	switch b.Status {
	case BasketTemplateStatusRetired:
		return true
	}
	return false
}

func (b *BasketTemplate) CanMoveTo(next BasketTemplateStatus) bool {
	switch b.Status {
	case BasketTemplateStatusCreated:
		return next == BasketTemplateStatusPublished || next == BasketTemplateStatusRetired
	case BasketTemplateStatusValidated:
		switch next {
		case BasketTemplateStatusPublished, BasketTemplateStatusRetired:
			return true
		}
		return false
	case BasketTemplateStatusPublished:
		switch next {
		case BasketTemplateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (b *BasketTemplate) MoveTo(next BasketTemplateStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket template %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BasketTemplate) Label() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Title)
}

func (b *BasketTemplate) EffectiveVolume() float64 {
	return math.Round(b.Cost*b.Rate*100) / 100
}

func (b *BasketTemplate) Copy() *BasketTemplate {
	return &BasketTemplate{
		Code:     b.Code,
		Title:    b.Title,
		Approved: b.Approved,
		Ceiling:  b.Ceiling,
		Rate:     b.Rate,
		VendorID: b.VendorID,
		Timezone: b.Timezone,
		Name:     b.Name,
		Source:   b.Source,
		Channel:  b.Channel,
		Cost:     b.Cost,
		Status:   b.Status,
	}
}

func (b *BasketTemplate) GroupKey() string {
	return text.Normalize(b.Source)
}

// NewBasketTemplate starts a basket template in status created.
func NewBasketTemplate(code string, title string) *BasketTemplate {
	return &BasketTemplate{
		Code:     code,
		Title:    title,
		Approved: false,
		Ceiling:  0.0,
		Rate:     0.0,
		VendorID: "",
		Timezone: "",
		Name:     "",
		Source:   "",
		Channel:  "",
		Cost:     0.0,
		Status:   BasketTemplateStatusCreated,
	}
}

// BasketTemplateRule is a rule a basket template must pass. Check returns its problems, or none.
type BasketTemplateRule interface {
	Check(item *BasketTemplate) []string
}

type BasketTemplateApprovedGuardRule struct {
	Limit float64
}

var _ BasketTemplateRule = (*BasketTemplateApprovedGuardRule)(nil)

func (b *BasketTemplateApprovedGuardRule) Check(item *BasketTemplate) []string {
	if item.Approved && item.Ceiling > b.Limit {
		return []string{fmt.Sprintf("ceiling %v exceeds %v while approved", item.Ceiling, b.Limit)}
	}
	return []string{}
}

type BasketTemplateCodePrefixRule struct {
	Prefix string
}

var _ BasketTemplateRule = (*BasketTemplateCodePrefixRule)(nil)

func (b *BasketTemplateCodePrefixRule) Check(item *BasketTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketTemplateCostRangeRule struct {
	Min float64
	Max float64
}

var _ BasketTemplateRule = (*BasketTemplateCostRangeRule)(nil)

func (b *BasketTemplateCostRangeRule) Check(item *BasketTemplate) []string {
	value := item.Cost
	if value < b.Min || value > b.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, b.Min, b.Max)}
	}
	return []string{}
}

type BasketTemplateRequiredCodeRule struct {
	Message string
}

var _ BasketTemplateRule = (*BasketTemplateRequiredCodeRule)(nil)

func (b *BasketTemplateRequiredCodeRule) Check(item *BasketTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketTemplateAllowedNameRule struct {
	Allowed []string
}

var _ BasketTemplateRule = (*BasketTemplateAllowedNameRule)(nil)

func (b *BasketTemplateAllowedNameRule) Check(item *BasketTemplate) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

// BasketTemplateValidator runs every rule of a basket template.
type BasketTemplateValidator struct {
	Rules []BasketTemplateRule
}

func (b *BasketTemplateValidator) Validate(item *BasketTemplate) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketTemplateValidator) RequireValid(item *BasketTemplate) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketTemplateValidator) ValidateAll(items []*BasketTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketTemplateValidator() *BasketTemplateValidator {
	return &BasketTemplateValidator{
		Rules: []BasketTemplateRule{
			&BasketTemplateApprovedGuardRule{Limit: 7.3},
			&BasketTemplateCodePrefixRule{Prefix: "ACM"},
			&BasketTemplateCostRangeRule{Min: 1.5, Max: 2068.2},
			&BasketTemplateRequiredCodeRule{Message: "basket template needs an entry"},
			&BasketTemplateAllowedNameRule{Allowed: []string{}},
		},
	}
}

// BasketTemplateStore keeps basket templates by code.
type BasketTemplateStore interface {
	Find(code string) (*BasketTemplate, bool)
	Save(item *BasketTemplate)
	Remove(code string) bool
	List() []*BasketTemplate
}

// MemoryBasketTemplateStore keeps records in memory, in the order they were first saved.
type MemoryBasketTemplateStore struct {
	Items map[string]*BasketTemplate
	Order []string
}

var _ BasketTemplateStore = (*MemoryBasketTemplateStore)(nil)

func (m *MemoryBasketTemplateStore) Find(code string) (*BasketTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketTemplateStore) Save(item *BasketTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketTemplateStore) Remove(code string) bool {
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

func (m *MemoryBasketTemplateStore) List() []*BasketTemplate {
	out := []*BasketTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketTemplateStore() BasketTemplateStore {
	return &MemoryBasketTemplateStore{Items: map[string]*BasketTemplate{}, Order: []string{}}
}

// CachedBasketTemplateStore serves reads from a short-lived cache in front of another store.
type CachedBasketTemplateStore struct {
	Inner  BasketTemplateStore
	Cache  *cache.TTLCache[*BasketTemplate]
	Hits   int
	Misses int
}

var _ BasketTemplateStore = (*CachedBasketTemplateStore)(nil)

func (c *CachedBasketTemplateStore) Find(code string) (*BasketTemplate, bool) {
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

func (c *CachedBasketTemplateStore) Save(item *BasketTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketTemplateStore) List() []*BasketTemplate {
	return c.Inner.List()
}

func NewCachedBasketTemplateStore(inner BasketTemplateStore, ttl int, clockValue clock.Clock) BasketTemplateStore {
	return &CachedBasketTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketTemplateQuery selects basket templates. Empty fields match all.
type BasketTemplateQuery struct {
	Source     string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (b *BasketTemplateQuery) Matches(item *BasketTemplate) bool {
	if b.Source != "" && text.Normalize(item.Source) != text.Normalize(b.Source) {
		return false
	}
	if item.Ceiling < b.MinCeiling {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketTemplateQuery) Apply(items []*BasketTemplate) []*BasketTemplate {
	matched := collections.Filter(items, func(candidate *BasketTemplate) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketTemplates(store BasketTemplateStore, query *BasketTemplateQuery) []*BasketTemplate {
	return query.Apply(store.List())
}

// BasketTemplateFactor is one step of the basket template calculation.
type BasketTemplateFactor interface {
	Describe() string
	Adjust(item *BasketTemplate, value float64) float64
}

type FlaggedBasketTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ BasketTemplateFactor = (*FlaggedBasketTemplateAdjuster)(nil)

func (f *FlaggedBasketTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedBasketTemplateAdjuster) Adjust(item *BasketTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumBasketTemplateAdjuster struct {
	Minimum float64
}

var _ BasketTemplateFactor = (*MinimumBasketTemplateAdjuster)(nil)

func (m *MinimumBasketTemplateAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumBasketTemplateAdjuster) Adjust(item *BasketTemplate, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentBasketTemplateAdjuster struct {
	Percent float64
}

var _ BasketTemplateFactor = (*PercentBasketTemplateAdjuster)(nil)

func (p *PercentBasketTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentBasketTemplateAdjuster) Adjust(item *BasketTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type BasketTemplateRateOffsetAdjuster struct {
	Weight float64
}

var _ BasketTemplateFactor = (*BasketTemplateRateOffsetAdjuster)(nil)

func (b *BasketTemplateRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus rate times %v", b.Weight)
}

func (b *BasketTemplateRateOffsetAdjuster) Adjust(item *BasketTemplate, value float64) float64 {
	return value + item.Rate*b.Weight
}

// BasketTemplateEngine runs the basket template steps in order and keeps a trace of each.
type BasketTemplateEngine struct {
	Steps   []BasketTemplateFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (b *BasketTemplateEngine) Run(item *BasketTemplate) float64 {
	current := item.EffectiveVolume()
	b.Trace = []string{}
	for index := range len(b.Steps) {
		step := b.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			b.Trace = append(b.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < b.Floor {
		return b.Floor
	}
	if current > b.Ceiling {
		return b.Ceiling
	}
	return current
}

func (b *BasketTemplateEngine) Explain() string {
	return strings.Join(b.Trace, "\n")
}

func (b *BasketTemplateEngine) EvaluateAll(items []*BasketTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = b.Run(item)
	}
	return results
}

func DefaultBasketTemplateEngine(flagsValue *flags.Registry) *BasketTemplateEngine {
	return &BasketTemplateEngine{
		Steps: []BasketTemplateFactor{
			&FlaggedBasketTemplateAdjuster{Flags: flagsValue, Flag: "basket-template-legacy", Percent: 5.2},
			&MinimumBasketTemplateAdjuster{Minimum: 11.5},
			&PercentBasketTemplateAdjuster{Percent: -0.5},
			&BasketTemplateRateOffsetAdjuster{Weight: 1.4},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 39960.9,
	}
}

// BasketTemplateView how screens and exports show a basket template.
type BasketTemplateView struct {
	Code         string
	Title        string
	ApprovedText string
	Ceiling      string
	Rate         string
	VendorID     string
	Timezone     string
	NameText     string
	SourceText   string
	Channel      string
	Cost         string
	StatusLabel  string
}

func ToBasketTemplateView(item *BasketTemplate) *BasketTemplateView {
	return &BasketTemplateView{
		Code:         item.Code,
		Title:        item.Title,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		VendorID:     text.Truncate(item.VendorID, 80),
		Timezone:     text.Truncate(item.Timezone, 80),
		NameText:     item.Name,
		SourceText:   text.Truncate(item.Source, 40),
		Channel:      item.Channel,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToBasketTemplateViews(items []*BasketTemplate) []*BasketTemplateView {
	views := []*BasketTemplateView{}
	for _, item := range items {
		views = append(views, ToBasketTemplateView(item))
	}
	return views
}

func SumBasketTemplateView(view *BasketTemplateView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCeiling + parsedRate + parsedCost, nil
}

// BasketTemplateCoordinator moves basket templates through their life cycle and keeps a journal of what it
// did.
type BasketTemplateCoordinator struct {
	Store     BasketTemplateStore
	Validator *BasketTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *BasketTemplateEngine
}

func (b *BasketTemplateCoordinator) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketTemplateCoordinator) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket template %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketTemplateStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (b *BasketTemplateCoordinator) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket template %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketTemplateStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (b *BasketTemplateCoordinator) Estimate(code string) (float64, error) {
	item, ok := b.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("basket template %v not found", code)
	}
	result := b.Engine.Run(item)
	b.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (b *BasketTemplateCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketTemplateCoordinator(store BasketTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *BasketTemplateCoordinator {
	return &BasketTemplateCoordinator{
		Store:     store,
		Validator: DefaultBasketTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultBasketTemplateEngine(flagsValue),
	}
}

func BasketTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.06
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func BasketTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
