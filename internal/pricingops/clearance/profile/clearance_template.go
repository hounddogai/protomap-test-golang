package profile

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

// ClearanceTemplateStatus where a clearance template is in its life cycle.
type ClearanceTemplateStatus string

const (
	ClearanceTemplateStatusProposed  ClearanceTemplateStatus = "proposed"
	ClearanceTemplateStatusApproved  ClearanceTemplateStatus = "approved"
	ClearanceTemplateStatusRejected  ClearanceTemplateStatus = "rejected"
	ClearanceTemplateStatusWithdrawn ClearanceTemplateStatus = "withdrawn"
)

// ClearanceTemplate is the record of a clearance template and its current status.
type ClearanceTemplate struct {
	Code         string
	Label        string
	ContactEmail string
	Budget       float64
	GraceDays    int
	Country      string
	Version      int
	Status       ClearanceTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceTemplate) IsTerminal() bool {
	switch c.Status {
	case ClearanceTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (c *ClearanceTemplate) CanMoveTo(next ClearanceTemplateStatus) bool {
	switch c.Status {
	case ClearanceTemplateStatusProposed:
		return next == ClearanceTemplateStatusWithdrawn
	case ClearanceTemplateStatusApproved:
		return next == ClearanceTemplateStatusRejected
	case ClearanceTemplateStatusRejected:
		return next == ClearanceTemplateStatusWithdrawn
	}
	return false
}

func (c *ClearanceTemplate) MoveTo(next ClearanceTemplateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance template %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *ClearanceTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "clearance template", c.Code)
}

func (c *ClearanceTemplate) AdjustedValue() float64 {
	return math.Round(c.Budget*float64(c.GraceDays)*100) / 100
}

func (c *ClearanceTemplate) Copy() *ClearanceTemplate {
	return &ClearanceTemplate{
		Code:         c.Code,
		Label:        c.Label,
		ContactEmail: c.ContactEmail,
		Budget:       c.Budget,
		GraceDays:    c.GraceDays,
		Country:      c.Country,
		Version:      c.Version,
		Status:       c.Status,
	}
}

func (c *ClearanceTemplate) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewClearanceTemplate starts a clearance template in status proposed.
func NewClearanceTemplate(code string, label string) *ClearanceTemplate {
	return &ClearanceTemplate{
		Code:         code,
		Label:        label,
		ContactEmail: "",
		Budget:       0.0,
		GraceDays:    0,
		Country:      "",
		Version:      0,
		Status:       ClearanceTemplateStatusProposed,
	}
}

// ClearanceTemplateRule is a rule a clearance template must pass. Check returns its problems, or none.
type ClearanceTemplateRule interface {
	Check(item *ClearanceTemplate) []string
}

type ClearanceTemplateRequiredCountryRule struct {
	Message string
}

var _ ClearanceTemplateRule = (*ClearanceTemplateRequiredCountryRule)(nil)

func (c *ClearanceTemplateRequiredCountryRule) Check(item *ClearanceTemplate) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceTemplateBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ ClearanceTemplateRule = (*ClearanceTemplateBudgetRangeRule)(nil)

func (c *ClearanceTemplateBudgetRangeRule) Check(item *ClearanceTemplate) []string {
	value := item.Budget
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ClearanceTemplateContactEmailLengthRule struct {
	MaxLength int
}

var _ ClearanceTemplateRule = (*ClearanceTemplateContactEmailLengthRule)(nil)

func (c *ClearanceTemplateContactEmailLengthRule) Check(item *ClearanceTemplate) []string {
	size := len(item.ContactEmail)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// ClearanceTemplateValidator runs every rule of a clearance template.
type ClearanceTemplateValidator struct {
	Rules []ClearanceTemplateRule
}

func (c *ClearanceTemplateValidator) Validate(item *ClearanceTemplate) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceTemplateValidator) RequireValid(item *ClearanceTemplate) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceTemplateValidator) ValidateAll(items []*ClearanceTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceTemplateValidator() *ClearanceTemplateValidator {
	return &ClearanceTemplateValidator{
		Rules: []ClearanceTemplateRule{
			&ClearanceTemplateRequiredCountryRule{Message: "clearance template needs an entry"},
			&ClearanceTemplateBudgetRangeRule{Min: 2.2, Max: 4751.0},
			&ClearanceTemplateContactEmailLengthRule{MaxLength: 16},
		},
	}
}

// ClearanceTemplateStore keeps clearance templates by code.
type ClearanceTemplateStore interface {
	Find(code string) (*ClearanceTemplate, bool)
	Save(item *ClearanceTemplate)
	Remove(code string) bool
	List() []*ClearanceTemplate
}

// MemoryClearanceTemplateStore keeps records in memory, in the order they were first saved.
type MemoryClearanceTemplateStore struct {
	Items map[string]*ClearanceTemplate
	Order []string
}

var _ ClearanceTemplateStore = (*MemoryClearanceTemplateStore)(nil)

func (m *MemoryClearanceTemplateStore) Find(code string) (*ClearanceTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceTemplateStore) Save(item *ClearanceTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceTemplateStore) Remove(code string) bool {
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

func (m *MemoryClearanceTemplateStore) List() []*ClearanceTemplate {
	out := []*ClearanceTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceTemplateStore() ClearanceTemplateStore {
	return &MemoryClearanceTemplateStore{Items: map[string]*ClearanceTemplate{}, Order: []string{}}
}

// CachedClearanceTemplateStore serves reads from a short-lived cache in front of another store.
type CachedClearanceTemplateStore struct {
	Inner  ClearanceTemplateStore
	Cache  *cache.TTLCache[*ClearanceTemplate]
	Hits   int
	Misses int
}

var _ ClearanceTemplateStore = (*CachedClearanceTemplateStore)(nil)

func (c *CachedClearanceTemplateStore) Find(code string) (*ClearanceTemplate, bool) {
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

func (c *CachedClearanceTemplateStore) Save(item *ClearanceTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceTemplateStore) List() []*ClearanceTemplate {
	return c.Inner.List()
}

func NewCachedClearanceTemplateStore(inner ClearanceTemplateStore, ttl int, clockValue clock.Clock) ClearanceTemplateStore {
	return &CachedClearanceTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceTemplate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceTemplateQuery selects clearance templates. Empty fields match all.
type ClearanceTemplateQuery struct {
	Country    string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (c *ClearanceTemplateQuery) Matches(item *ClearanceTemplate) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.Version < c.MinVersion {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceTemplateQuery) Apply(items []*ClearanceTemplate) []*ClearanceTemplate {
	matched := collections.Filter(items, func(candidate *ClearanceTemplate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceTemplates(store ClearanceTemplateStore, query *ClearanceTemplateQuery) []*ClearanceTemplate {
	return query.Apply(store.List())
}

// ClearanceTemplateStep is one step of the clearance template calculation.
type ClearanceTemplateStep interface {
	Describe() string
	Adjust(item *ClearanceTemplate, value float64) float64
}

type PercentClearanceTemplateAdjuster struct {
	Percent float64
}

var _ ClearanceTemplateStep = (*PercentClearanceTemplateAdjuster)(nil)

func (p *PercentClearanceTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentClearanceTemplateAdjuster) Adjust(item *ClearanceTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingClearanceTemplateAdjuster struct {
	Step float64
}

var _ ClearanceTemplateStep = (*RoundingClearanceTemplateAdjuster)(nil)

func (r *RoundingClearanceTemplateAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingClearanceTemplateAdjuster) Adjust(item *ClearanceTemplate, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedClearanceTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ClearanceTemplateStep = (*FlaggedClearanceTemplateAdjuster)(nil)

func (f *FlaggedClearanceTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedClearanceTemplateAdjuster) Adjust(item *ClearanceTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CountryClearanceTemplateAdjuster struct {
	Factors map[string]float64
}

var _ ClearanceTemplateStep = (*CountryClearanceTemplateAdjuster)(nil)

func (c *CountryClearanceTemplateAdjuster) Describe() string {
	return "by country"
}

func (c *CountryClearanceTemplateAdjuster) Adjust(item *ClearanceTemplate, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredClearanceTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ClearanceTemplateStep = (*TieredClearanceTemplateAdjuster)(nil)

func (tcta *TieredClearanceTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcta.Bounds))
}

func (tcta *TieredClearanceTemplateAdjuster) Adjust(item *ClearanceTemplate, value float64) float64 {
	for index := range len(tcta.Bounds) {
		if value <= tcta.Bounds[index] && index < len(tcta.Rates) {
			return value * tcta.Rates[index]
		}
	}
	return value
}

type CapClearanceTemplateAdjuster struct {
	Cap float64
}

var _ ClearanceTemplateStep = (*CapClearanceTemplateAdjuster)(nil)

func (c *CapClearanceTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapClearanceTemplateAdjuster) Adjust(item *ClearanceTemplate, value float64) float64 {
	return min(value, c.Cap)
}

// ClearanceTemplateEngine runs the clearance template steps in order and keeps a trace of each.
type ClearanceTemplateEngine struct {
	Steps   []ClearanceTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ClearanceTemplateEngine) Price(item *ClearanceTemplate) float64 {
	current := item.AdjustedValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *ClearanceTemplateEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ClearanceTemplateEngine) EvaluateAll(items []*ClearanceTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultClearanceTemplateEngine(flagsValue *flags.Registry) *ClearanceTemplateEngine {
	return &ClearanceTemplateEngine{
		Steps: []ClearanceTemplateStep{
			&PercentClearanceTemplateAdjuster{Percent: -6.2},
			&RoundingClearanceTemplateAdjuster{Step: 0.5},
			&FlaggedClearanceTemplateAdjuster{
				Flags:   flagsValue,
				Flag:    "clearance-template-strict",
				Percent: -7.5,
			},
			&CountryClearanceTemplateAdjuster{Factors: map[string]float64{"online": 1.28}},
			&TieredClearanceTemplateAdjuster{
				Bounds: []float64{705.0, 4504.0, 6585.0},
				Rates:  []float64{0.83, 1.12, 0.9},
			},
			&CapClearanceTemplateAdjuster{Cap: 18352.0},
		},
		Trace:   []string{},
		Floor:   3.0,
		Ceiling: 73745.8,
	}
}

// ClearanceTemplateView how screens and exports show a clearance template.
type ClearanceTemplateView struct {
	CodeText      string
	LabelText     string
	ContactEmail  string
	Budget        string
	GraceDaysText string
	Country       string
	Version       string
	StatusLabel   string
}

func ToClearanceTemplateView(item *ClearanceTemplate) *ClearanceTemplateView {
	return &ClearanceTemplateView{
		CodeText:      item.Code,
		LabelText:     text.Truncate(item.Label, 80),
		ContactEmail:  item.ContactEmail,
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Country:       item.Country,
		Version:       strconv.Itoa(item.Version),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceTemplateViews(items []*ClearanceTemplate) []*ClearanceTemplateView {
	views := []*ClearanceTemplateView{}
	for _, item := range items {
		views = append(views, ToClearanceTemplateView(item))
	}
	return views
}

func SumClearanceTemplateView(view *ClearanceTemplateView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	return parsedBudget + float64(parsedGraceDays) + float64(parsedVersion), nil
}

// ClearanceTemplateDesk moves clearance templates through their life cycle and keeps a journal of what it
// did.
type ClearanceTemplateDesk struct {
	Store     ClearanceTemplateStore
	Validator *ClearanceTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ClearanceTemplateEngine
}

func (c *ClearanceTemplateDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearanceTemplateDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance template %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearanceTemplateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *ClearanceTemplateDesk) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance template %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearanceTemplateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *ClearanceTemplateDesk) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("clearance template %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ClearanceTemplateDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewClearanceTemplateDesk(store ClearanceTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *ClearanceTemplateDesk {
	return &ClearanceTemplateDesk{
		Store:     store,
		Validator: DefaultClearanceTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultClearanceTemplateEngine(flagsValue),
	}
}

func ClearanceTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeClearanceTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyClearanceTemplate names the band a clearance template score falls in.
func ClassifyClearanceTemplate(score float64) string {
	if score < 31.2 {
		return "elevated"
	}
	if score < 37.6 {
		return "ok"
	}
	if score < 75.6 {
		return "medium"
	}
	return "watch"
}

// ProbeClearanceTemplate runs the default retry policy against a probe that succeeds late.
func ProbeClearanceTemplate() int {
	policy := retry.DefaultPolicy("clearance-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
