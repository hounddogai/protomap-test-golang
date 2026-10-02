// Package template holds the uplift template records of insights's uplift work, and the rules, stores, and
// calculations around them.
package template

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// UpliftTemplateStatus where a uplift template is in its life cycle.
type UpliftTemplateStatus string

const (
	UpliftTemplateStatusProposed  UpliftTemplateStatus = "proposed"
	UpliftTemplateStatusApproved  UpliftTemplateStatus = "approved"
	UpliftTemplateStatusRejected  UpliftTemplateStatus = "rejected"
	UpliftTemplateStatusWithdrawn UpliftTemplateStatus = "withdrawn"
)

// UpliftTemplate is a uplift template as the uplift team keeps it.
type UpliftTemplate struct {
	Code      string
	Label     string
	Country   string
	Active    bool
	UnitPrice float64
	Status    UpliftTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (u *UpliftTemplate) IsTerminal() bool {
	switch u.Status {
	case UpliftTemplateStatusWithdrawn:
		return true
	}
	return false
}

func (u *UpliftTemplate) CanMoveTo(next UpliftTemplateStatus) bool {
	switch u.Status {
	case UpliftTemplateStatusProposed:
		return next == UpliftTemplateStatusRejected
	case UpliftTemplateStatusApproved:
		return next == UpliftTemplateStatusRejected || next == UpliftTemplateStatusWithdrawn
	case UpliftTemplateStatusRejected:
		switch next {
		case UpliftTemplateStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (u *UpliftTemplate) MoveTo(next UpliftTemplateStatus) error {
	if !u.CanMoveTo(next) {
		return fmt.Errorf("uplift template %v cannot move from %v to %v", u.Code, u.Status, next)
	}
	u.Status = next
	return nil
}

func (u *UpliftTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", u.Code, u.Label)
}

func (u *UpliftTemplate) MeasuredValue() float64 {
	return u.UnitPrice
}

func (u *UpliftTemplate) Copy() *UpliftTemplate {
	return &UpliftTemplate{
		Code:      u.Code,
		Label:     u.Label,
		Country:   u.Country,
		Active:    u.Active,
		UnitPrice: u.UnitPrice,
		Status:    u.Status,
	}
}

func (u *UpliftTemplate) GroupKey() string {
	return text.Normalize(u.Country)
}

// NewUpliftTemplate starts a uplift template in status proposed.
func NewUpliftTemplate(code string, label string) *UpliftTemplate {
	return &UpliftTemplate{
		Code:      code,
		Label:     label,
		Country:   "",
		Active:    false,
		UnitPrice: 0.0,
		Status:    UpliftTemplateStatusProposed,
	}
}

// UpliftTemplateRule is a rule a uplift template must pass. Check returns its problems, or none.
type UpliftTemplateRule interface {
	Check(item *UpliftTemplate) []string
}

type UpliftTemplateRequiredCodeRule struct {
	Message string
}

var _ UpliftTemplateRule = (*UpliftTemplateRequiredCodeRule)(nil)

func (u *UpliftTemplateRequiredCodeRule) Check(item *UpliftTemplate) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{u.Message}
	}
	return []string{}
}

type UpliftTemplateCodeLengthRule struct {
	MaxLength int
}

var _ UpliftTemplateRule = (*UpliftTemplateCodeLengthRule)(nil)

func (u *UpliftTemplateCodeLengthRule) Check(item *UpliftTemplate) []string {
	size := len(item.Code)
	if size > u.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, u.MaxLength)}
	}
	return []string{}
}

type UpliftTemplateCodePrefixRule struct {
	Prefix string
}

var _ UpliftTemplateRule = (*UpliftTemplateCodePrefixRule)(nil)

func (u *UpliftTemplateCodePrefixRule) Check(item *UpliftTemplate) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(u.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", u.Prefix)}
	}
	return []string{}
}

// UpliftTemplateValidator runs every rule of a uplift template.
type UpliftTemplateValidator struct {
	Rules []UpliftTemplateRule
}

func (u *UpliftTemplateValidator) Validate(item *UpliftTemplate) []string {
	problems := []string{}
	for _, rule := range u.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (u *UpliftTemplateValidator) RequireValid(item *UpliftTemplate) error {
	problems := u.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (u *UpliftTemplateValidator) ValidateAll(items []*UpliftTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := u.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultUpliftTemplateValidator() *UpliftTemplateValidator {
	return &UpliftTemplateValidator{
		Rules: []UpliftTemplateRule{
			&UpliftTemplateRequiredCodeRule{Message: "uplift template needs this field"},
			&UpliftTemplateCodeLengthRule{MaxLength: 86400},
			&UpliftTemplateCodePrefixRule{Prefix: "Q"},
		},
	}
}

// UpliftTemplateStore keeps uplift templates by code.
type UpliftTemplateStore interface {
	Find(code string) (*UpliftTemplate, bool)
	Save(item *UpliftTemplate)
	Remove(code string) bool
	List() []*UpliftTemplate
}

// MemoryUpliftTemplateStore keeps records in memory, in the order they were first saved.
type MemoryUpliftTemplateStore struct {
	Items map[string]*UpliftTemplate
	Order []string
}

var _ UpliftTemplateStore = (*MemoryUpliftTemplateStore)(nil)

func (m *MemoryUpliftTemplateStore) Find(code string) (*UpliftTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryUpliftTemplateStore) Save(item *UpliftTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryUpliftTemplateStore) Remove(code string) bool {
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

func (m *MemoryUpliftTemplateStore) List() []*UpliftTemplate {
	out := []*UpliftTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryUpliftTemplateStore() UpliftTemplateStore {
	return &MemoryUpliftTemplateStore{Items: map[string]*UpliftTemplate{}, Order: []string{}}
}

// CachedUpliftTemplateStore serves reads from a short-lived cache in front of another store.
type CachedUpliftTemplateStore struct {
	Inner  UpliftTemplateStore
	Cache  *cache.TTLCache[*UpliftTemplate]
	Hits   int
	Misses int
}

var _ UpliftTemplateStore = (*CachedUpliftTemplateStore)(nil)

func (c *CachedUpliftTemplateStore) Find(code string) (*UpliftTemplate, bool) {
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

func (c *CachedUpliftTemplateStore) Save(item *UpliftTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedUpliftTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedUpliftTemplateStore) List() []*UpliftTemplate {
	return c.Inner.List()
}

func NewCachedUpliftTemplateStore(inner UpliftTemplateStore, ttl int, clockValue clock.Clock) UpliftTemplateStore {
	return &CachedUpliftTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*UpliftTemplate](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// UpliftTemplateQuery selects uplift templates. Empty fields match all.
type UpliftTemplateQuery struct {
	Country      string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (u *UpliftTemplateQuery) Matches(item *UpliftTemplate) bool {
	if u.Country != "" && text.Normalize(item.Country) != text.Normalize(u.Country) {
		return false
	}
	if item.UnitPrice < u.MinUnitPrice {
		return false
	}
	if len(u.Statuses) > 0 && !slices.Contains(u.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (u *UpliftTemplateQuery) Apply(items []*UpliftTemplate) []*UpliftTemplate {
	matched := collections.Filter(items, func(candidate *UpliftTemplate) bool { return u.Matches(candidate) })
	if u.Limit > 0 && len(matched) > u.Limit {
		return collections.Take(matched, u.Limit)
	}
	return matched
}

func FindUpliftTemplates(store UpliftTemplateStore, query *UpliftTemplateQuery) []*UpliftTemplate {
	return query.Apply(store.List())
}

// UpliftTemplateStep is one step of the uplift template calculation.
type UpliftTemplateStep interface {
	Describe() string
	Adjust(item *UpliftTemplate, value float64) float64
}

type CapUpliftTemplateAdjuster struct {
	Cap float64
}

var _ UpliftTemplateStep = (*CapUpliftTemplateAdjuster)(nil)

func (c *CapUpliftTemplateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapUpliftTemplateAdjuster) Adjust(item *UpliftTemplate, value float64) float64 {
	return min(value, c.Cap)
}

type PercentUpliftTemplateAdjuster struct {
	Percent float64
}

var _ UpliftTemplateStep = (*PercentUpliftTemplateAdjuster)(nil)

func (p *PercentUpliftTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentUpliftTemplateAdjuster) Adjust(item *UpliftTemplate, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredUpliftTemplateAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ UpliftTemplateStep = (*TieredUpliftTemplateAdjuster)(nil)

func (tuta *TieredUpliftTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tuta.Bounds))
}

func (tuta *TieredUpliftTemplateAdjuster) Adjust(item *UpliftTemplate, value float64) float64 {
	for index := range len(tuta.Bounds) {
		if value <= tuta.Bounds[index] && index < len(tuta.Rates) {
			return value * tuta.Rates[index]
		}
	}
	return value
}

type FlaggedUpliftTemplateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ UpliftTemplateStep = (*FlaggedUpliftTemplateAdjuster)(nil)

func (f *FlaggedUpliftTemplateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedUpliftTemplateAdjuster) Adjust(item *UpliftTemplate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// UpliftTemplateEngine runs the uplift template steps in order and keeps a trace of each.
type UpliftTemplateEngine struct {
	Steps   []UpliftTemplateStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (u *UpliftTemplateEngine) Evaluate(item *UpliftTemplate) float64 {
	current := item.MeasuredValue()
	u.Trace = []string{}
	for index := range len(u.Steps) {
		step := u.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			u.Trace = append(u.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < u.Floor {
		return u.Floor
	}
	if current > u.Ceiling {
		return u.Ceiling
	}
	return current
}

func (u *UpliftTemplateEngine) Explain() string {
	return strings.Join(u.Trace, "\n")
}

func (u *UpliftTemplateEngine) EvaluateAll(items []*UpliftTemplate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = u.Evaluate(item)
	}
	return results
}

func DefaultUpliftTemplateEngine(flagsValue *flags.Registry) *UpliftTemplateEngine {
	return &UpliftTemplateEngine{
		Steps: []UpliftTemplateStep{
			&CapUpliftTemplateAdjuster{Cap: 20457.0},
			&PercentUpliftTemplateAdjuster{Percent: 14.1},
			&TieredUpliftTemplateAdjuster{Bounds: []float64{350.0, 2182.0}, Rates: []float64{0.84, 0.9}},
			&FlaggedUpliftTemplateAdjuster{Flags: flagsValue, Flag: "uplift-template-capped", Percent: 1.0},
		},
		Trace:   []string{},
		Floor:   2.0,
		Ceiling: 29005.5,
	}
}

// UpliftTemplateView how screens and exports show a uplift template.
type UpliftTemplateView struct {
	CodeText      string
	Label         string
	Country       string
	ActiveText    string
	UnitPriceText string
	StatusLabel   string
}

func ToUpliftTemplateView(item *UpliftTemplate) *UpliftTemplateView {
	return &UpliftTemplateView{
		CodeText:      item.Code,
		Label:         item.Label,
		Country:       item.Country,
		ActiveText:    fmt.Sprintf("%v", item.Active),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToUpliftTemplateViews(items []*UpliftTemplate) []*UpliftTemplateView {
	views := []*UpliftTemplateView{}
	for _, item := range items {
		views = append(views, ToUpliftTemplateView(item))
	}
	return views
}

func SumUpliftTemplateView(view *UpliftTemplateView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// UpliftTemplateCoordinator moves uplift templates through their life cycle and keeps a journal of what it
// did.
type UpliftTemplateCoordinator struct {
	Store     UpliftTemplateStore
	Validator *UpliftTemplateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *UpliftTemplateEngine
}

func (u *UpliftTemplateCoordinator) note(message string) {
	u.Journal = append(u.Journal, fmt.Sprintf("%v %v", u.Clock.Now(), message))
}

func (u *UpliftTemplateCoordinator) Advance(code string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift template %v not found", code)
	}
	if err := u.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(UpliftTemplateStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (u *UpliftTemplateCoordinator) Close(code string, reason string) error {
	item, ok := u.Store.Find(code)
	if !ok {
		return fmt.Errorf("uplift template %v not found", code)
	}
	if item.IsTerminal() {
		u.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(UpliftTemplateStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	u.Store.Save(item)
	u.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (u *UpliftTemplateCoordinator) Evaluate(code string) (float64, error) {
	item, ok := u.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("uplift template %v not found", code)
	}
	result := u.Engine.Evaluate(item)
	u.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (u *UpliftTemplateCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range u.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := u.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		u.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewUpliftTemplateCoordinator(store UpliftTemplateStore, clockValue clock.Clock, flagsValue *flags.Registry) *UpliftTemplateCoordinator {
	return &UpliftTemplateCoordinator{
		Store:     store,
		Validator: DefaultUpliftTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultUpliftTemplateEngine(flagsValue),
	}
}

// ProbeUpliftTemplate runs the default retry policy against a probe that succeeds late.
func ProbeUpliftTemplate() int {
	policy := retry.DefaultPolicy("uplift-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeUpliftTemplateCode puts a uplift template code in its canonical UT- form.
func NormalizeUpliftTemplateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "UT-") {
		return clean
	}
	return fmt.Sprintf("UT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeUpliftTemplateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
