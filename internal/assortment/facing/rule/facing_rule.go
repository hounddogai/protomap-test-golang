// Package rule holds the facing rule records of assortment's facing work, and the rules, stores, and
// calculations around them.
package rule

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingRuleStatus where a facing rule is in its life cycle.
type FacingRuleStatus string

const (
	FacingRuleStatusCreated   FacingRuleStatus = "created"
	FacingRuleStatusValidated FacingRuleStatus = "validated"
	FacingRuleStatusPublished FacingRuleStatus = "published"
	FacingRuleStatusRetired   FacingRuleStatus = "retired"
)

// FacingRule is the record of a facing rule and its current status.
type FacingRule struct {
	Code         string
	Name         string
	Retries      int
	LeadTimeDays int
	Margin       float64
	VendorID     string
	Status       FacingRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingRule) IsTerminal() bool {
	switch f.Status {
	case FacingRuleStatusRetired:
		return true
	}
	return false
}

func (f *FacingRule) CanMoveTo(next FacingRuleStatus) bool {
	switch f.Status {
	case FacingRuleStatusCreated:
		return next == FacingRuleStatusValidated
	case FacingRuleStatusValidated:
		return next == FacingRuleStatusPublished || next == FacingRuleStatusRetired
	case FacingRuleStatusPublished:
		return next == FacingRuleStatusRetired
	}
	return false
}

func (f *FacingRule) MoveTo(next FacingRuleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing rule %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingRule) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FacingRule) AdjustedTotal() float64 {
	return math.Round((float64(f.Retries)-f.Margin)*100) / 100
}

func (f *FacingRule) Copy() *FacingRule {
	return &FacingRule{
		Code:         f.Code,
		Name:         f.Name,
		Retries:      f.Retries,
		LeadTimeDays: f.LeadTimeDays,
		Margin:       f.Margin,
		VendorID:     f.VendorID,
		Status:       f.Status,
	}
}

func (f *FacingRule) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingRule starts a facing rule in status created.
func NewFacingRule(code string, name string) *FacingRule {
	return &FacingRule{
		Code:         code,
		Name:         name,
		Retries:      0,
		LeadTimeDays: 0,
		Margin:       0.0,
		VendorID:     "",
		Status:       FacingRuleStatusCreated,
	}
}

// FacingRuleRule is a rule a facing rule must pass. Check returns its problems, or none.
type FacingRuleRule interface {
	Check(item *FacingRule) []string
}

type FacingRuleRetriesRangeRule struct {
	Min int
	Max int
}

var _ FacingRuleRule = (*FacingRuleRetriesRangeRule)(nil)

func (f *FacingRuleRetriesRangeRule) Check(item *FacingRule) []string {
	value := item.Retries
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, f.Max))
	}
	return problems
}

type FacingRuleCodeLengthRule struct {
	MaxLength int
}

var _ FacingRuleRule = (*FacingRuleCodeLengthRule)(nil)

func (f *FacingRuleCodeLengthRule) Check(item *FacingRule) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingRuleRequiredNameRule struct {
	Message string
}

var _ FacingRuleRule = (*FacingRuleRequiredNameRule)(nil)

func (f *FacingRuleRequiredNameRule) Check(item *FacingRule) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingRuleNameLengthRule struct {
	MaxLength int
}

var _ FacingRuleRule = (*FacingRuleNameLengthRule)(nil)

func (f *FacingRuleNameLengthRule) Check(item *FacingRule) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingRuleCodePrefixRule struct {
	Prefix string
}

var _ FacingRuleRule = (*FacingRuleCodePrefixRule)(nil)

func (f *FacingRuleCodePrefixRule) Check(item *FacingRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

// FacingRuleValidator runs every rule of a facing rule.
type FacingRuleValidator struct {
	Rules []FacingRuleRule
}

func (f *FacingRuleValidator) Validate(item *FacingRule) []string {
	problems := []string{}
	for _, ruleValue := range f.Rules {
		found := ruleValue.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (f *FacingRuleValidator) RequireValid(item *FacingRule) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingRuleValidator) ValidateAll(items []*FacingRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingRuleValidator() *FacingRuleValidator {
	return &FacingRuleValidator{
		Rules: []FacingRuleRule{
			&FacingRuleRetriesRangeRule{Min: 32, Max: 120},
			&FacingRuleCodeLengthRule{MaxLength: 255},
			&FacingRuleRequiredNameRule{Message: "facing rule needs an entry"},
			&FacingRuleNameLengthRule{MaxLength: 86400},
			&FacingRuleCodePrefixRule{Prefix: "REF"},
		},
	}
}

// FacingRuleStore keeps facing rules by code.
type FacingRuleStore interface {
	Find(code string) (*FacingRule, bool)
	Save(item *FacingRule)
	Remove(code string) bool
	List() []*FacingRule
}

// MemoryFacingRuleStore keeps records in memory, in the order they were first saved.
type MemoryFacingRuleStore struct {
	Items map[string]*FacingRule
	Order []string
}

var _ FacingRuleStore = (*MemoryFacingRuleStore)(nil)

func (m *MemoryFacingRuleStore) Find(code string) (*FacingRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingRuleStore) Save(item *FacingRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingRuleStore) Remove(code string) bool {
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

func (m *MemoryFacingRuleStore) List() []*FacingRule {
	out := []*FacingRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingRuleStore() FacingRuleStore {
	return &MemoryFacingRuleStore{Items: map[string]*FacingRule{}, Order: []string{}}
}

// CachedFacingRuleStore serves reads from a short-lived cache in front of another store.
type CachedFacingRuleStore struct {
	Inner  FacingRuleStore
	Cache  *cache.TTLCache[*FacingRule]
	Hits   int
	Misses int
}

var _ FacingRuleStore = (*CachedFacingRuleStore)(nil)

func (c *CachedFacingRuleStore) Find(code string) (*FacingRule, bool) {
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

func (c *CachedFacingRuleStore) Save(item *FacingRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingRuleStore) List() []*FacingRule {
	return c.Inner.List()
}

func NewCachedFacingRuleStore(inner FacingRuleStore, ttl int, clockValue clock.Clock) FacingRuleStore {
	return &CachedFacingRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingRule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingRuleQuery selects facing rules. Empty fields match all.
type FacingRuleQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (f *FacingRuleQuery) Matches(item *FacingRule) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.Margin < f.MinMargin {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingRuleQuery) Apply(items []*FacingRule) []*FacingRule {
	matched := collections.Filter(items, func(candidate *FacingRule) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingRules(store FacingRuleStore, query *FacingRuleQuery) []*FacingRule {
	return query.Apply(store.List())
}

// FacingRuleFactor is one step of the facing rule calculation.
type FacingRuleFactor interface {
	Describe() string
	Adjust(item *FacingRule, value float64) float64
}

type MinimumFacingRuleAdjuster struct {
	Minimum float64
}

var _ FacingRuleFactor = (*MinimumFacingRuleAdjuster)(nil)

func (m *MinimumFacingRuleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumFacingRuleAdjuster) Adjust(item *FacingRule, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameFacingRuleAdjuster struct {
	Factors map[string]float64
}

var _ FacingRuleFactor = (*NameFacingRuleAdjuster)(nil)

func (n *NameFacingRuleAdjuster) Describe() string {
	return "by name"
}

func (n *NameFacingRuleAdjuster) Adjust(item *FacingRule, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredFacingRuleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FacingRuleFactor = (*TieredFacingRuleAdjuster)(nil)

func (tfra *TieredFacingRuleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfra.Bounds))
}

func (tfra *TieredFacingRuleAdjuster) Adjust(item *FacingRule, value float64) float64 {
	for index := range len(tfra.Bounds) {
		if value <= tfra.Bounds[index] && index < len(tfra.Rates) {
			return value * tfra.Rates[index]
		}
	}
	return value
}

type FacingRuleLeadTimeDaysOffsetAdjuster struct {
	Weight float64
}

var _ FacingRuleFactor = (*FacingRuleLeadTimeDaysOffsetAdjuster)(nil)

func (f *FacingRuleLeadTimeDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus lead time days times %v", f.Weight)
}

func (f *FacingRuleLeadTimeDaysOffsetAdjuster) Adjust(item *FacingRule, value float64) float64 {
	return value + float64(item.LeadTimeDays)*f.Weight
}

type RoundingFacingRuleAdjuster struct {
	Step float64
}

var _ FacingRuleFactor = (*RoundingFacingRuleAdjuster)(nil)

func (r *RoundingFacingRuleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFacingRuleAdjuster) Adjust(item *FacingRule, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// FacingRuleEngine runs the facing rule steps in order and keeps a trace of each.
type FacingRuleEngine struct {
	Steps   []FacingRuleFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FacingRuleEngine) Evaluate(item *FacingRule) float64 {
	current := item.AdjustedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FacingRuleEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FacingRuleEngine) EvaluateAll(items []*FacingRule) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFacingRuleEngine() *FacingRuleEngine {
	return &FacingRuleEngine{
		Steps: []FacingRuleFactor{
			&MinimumFacingRuleAdjuster{Minimum: 1.5},
			&NameFacingRuleAdjuster{Factors: map[string]float64{"west": 1.19, "south": 1.1, "online": 1.39}},
			&TieredFacingRuleAdjuster{
				Bounds: []float64{539.0, 5187.0, 8262.0, 8356.0},
				Rates:  []float64{1.16, 1.02, 1.09, 0.86},
			},
			&FacingRuleLeadTimeDaysOffsetAdjuster{Weight: 0.82},
			&RoundingFacingRuleAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   5.0,
		Ceiling: 80688.9,
	}
}

// FacingRuleView how screens and exports show a facing rule.
type FacingRuleView struct {
	Code             string
	Name             string
	Retries          string
	LeadTimeDaysText string
	MarginText       string
	VendorID         string
	StatusLabel      string
}

func ToFacingRuleView(item *FacingRule) *FacingRuleView {
	return &FacingRuleView{
		Code:             text.Truncate(item.Code, 80),
		Name:             text.Truncate(item.Name, 80),
		Retries:          strconv.Itoa(item.Retries),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		MarginText:       strconv.FormatFloat(item.Margin, 'f', 2, 64),
		VendorID:         item.VendorID,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToFacingRuleViews(items []*FacingRule) []*FacingRuleView {
	views := []*FacingRuleView{}
	for _, item := range items {
		views = append(views, ToFacingRuleView(item))
	}
	return views
}

func SumFacingRuleView(view *FacingRuleView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedRetries) + float64(parsedLeadTimeDays) + parsedMargin, nil
}

// FacingRuleReport totals of facing rules by name.
type FacingRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FacingRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FacingRuleReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFacingRuleReport(title string, items []*FacingRule, clockValue clock.Clock) *FacingRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &FacingRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FacingRuleDesk moves facing rules through their life cycle and keeps a journal of what it did.
type FacingRuleDesk struct {
	Store     FacingRuleStore
	Validator *FacingRuleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *FacingRuleEngine
}

func (f *FacingRuleDesk) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingRuleDesk) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing rule %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingRuleStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (f *FacingRuleDesk) Settle(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing rule %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingRuleStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (f *FacingRuleDesk) Quote(code string) (float64, error) {
	item, ok := f.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("facing rule %v not found", code)
	}
	result := f.Engine.Evaluate(item)
	f.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (f *FacingRuleDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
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

func NewFacingRuleDesk(store FacingRuleStore, clockValue clock.Clock) *FacingRuleDesk {
	return &FacingRuleDesk{
		Store:     store,
		Validator: DefaultFacingRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultFacingRuleEngine(),
	}
}

func MergeFacingRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeFacingRuleCode puts a facing rule code in its canonical FR- form.
func NormalizeFacingRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FR-") {
		return clean
	}
	return fmt.Sprintf("FR-%v", strings.ReplaceAll(clean, " ", "-"))
}
