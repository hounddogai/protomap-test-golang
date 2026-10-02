package elasticityassignment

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

// ElasticityRuleStatus where a elasticity rule is in its life cycle.
type ElasticityRuleStatus string

const (
	ElasticityRuleStatusOpen     ElasticityRuleStatus = "open"
	ElasticityRuleStatusInReview ElasticityRuleStatus = "in_review"
	ElasticityRuleStatusResolved ElasticityRuleStatus = "resolved"
	ElasticityRuleStatusReopened ElasticityRuleStatus = "reopened"
	ElasticityRuleStatusArchived ElasticityRuleStatus = "archived"
)

// ElasticityRule is a elasticity rule as the elasticity team keeps it.
type ElasticityRule struct {
	Code      string
	Name      string
	Maximum   float64
	GraceDays int
	Phone     string
	Summary   string
	Status    ElasticityRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *ElasticityRule) IsTerminal() bool {
	switch e.Status {
	case ElasticityRuleStatusArchived:
		return true
	}
	return false
}

func (e *ElasticityRule) CanMoveTo(next ElasticityRuleStatus) bool {
	switch e.Status {
	case ElasticityRuleStatusOpen:
		return next == ElasticityRuleStatusArchived
	case ElasticityRuleStatusInReview:
		switch next {
		case ElasticityRuleStatusResolved:
			return true
		}
		return false
	case ElasticityRuleStatusResolved:
		return next == ElasticityRuleStatusReopened
	case ElasticityRuleStatusReopened:
		switch next {
		case ElasticityRuleStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (e *ElasticityRule) MoveTo(next ElasticityRuleStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("elasticity rule %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *ElasticityRule) Label() string {
	return fmt.Sprintf("%v [%v]", e.Code, e.Name)
}

func (e *ElasticityRule) WeightedValue() float64 {
	return math.Round(float64(e.GraceDays)*e.Maximum*100) / 100
}

func (e *ElasticityRule) Copy() *ElasticityRule {
	return &ElasticityRule{
		Code:      e.Code,
		Name:      e.Name,
		Maximum:   e.Maximum,
		GraceDays: e.GraceDays,
		Phone:     e.Phone,
		Summary:   e.Summary,
		Status:    e.Status,
	}
}

func (e *ElasticityRule) GroupKey() string {
	return text.Normalize(e.Name)
}

// NewElasticityRule starts a elasticity rule in status open.
func NewElasticityRule(code string, name string) *ElasticityRule {
	return &ElasticityRule{
		Code:      code,
		Name:      name,
		Maximum:   0.0,
		GraceDays: 0,
		Phone:     "",
		Summary:   "",
		Status:    ElasticityRuleStatusOpen,
	}
}

// ElasticityRuleRule is a rule a elasticity rule must pass. Check returns its problems, or none.
type ElasticityRuleRule interface {
	Check(item *ElasticityRule) []string
}

type ElasticityRuleRequiredSummaryRule struct {
	Message string
}

var _ ElasticityRuleRule = (*ElasticityRuleRequiredSummaryRule)(nil)

func (e *ElasticityRuleRequiredSummaryRule) Check(item *ElasticityRule) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type ElasticityRulePhoneLengthRule struct {
	MaxLength int
}

var _ ElasticityRuleRule = (*ElasticityRulePhoneLengthRule)(nil)

func (e *ElasticityRulePhoneLengthRule) Check(item *ElasticityRule) []string {
	size := len(item.Phone)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityRuleMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ ElasticityRuleRule = (*ElasticityRuleMaximumRangeRule)(nil)

func (e *ElasticityRuleMaximumRangeRule) Check(item *ElasticityRule) []string {
	value := item.Maximum
	if value < e.Min || value > e.Max {
		return []string{fmt.Sprintf("maximum %v is outside %v to %v", value, e.Min, e.Max)}
	}
	return []string{}
}

type ElasticityRuleNameLengthRule struct {
	MaxLength int
}

var _ ElasticityRuleRule = (*ElasticityRuleNameLengthRule)(nil)

func (e *ElasticityRuleNameLengthRule) Check(item *ElasticityRule) []string {
	size := len(item.Name)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type ElasticityRuleRequiredPhoneRule struct {
	Message string
}

var _ ElasticityRuleRule = (*ElasticityRuleRequiredPhoneRule)(nil)

func (e *ElasticityRuleRequiredPhoneRule) Check(item *ElasticityRule) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{e.Message}
	}
	return []string{}
}

// ElasticityRuleValidator runs every rule of a elasticity rule.
type ElasticityRuleValidator struct {
	Rules []ElasticityRuleRule
}

func (e *ElasticityRuleValidator) Validate(item *ElasticityRule) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *ElasticityRuleValidator) RequireValid(item *ElasticityRule) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *ElasticityRuleValidator) ValidateAll(items []*ElasticityRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultElasticityRuleValidator() *ElasticityRuleValidator {
	return &ElasticityRuleValidator{
		Rules: []ElasticityRuleRule{
			&ElasticityRuleRequiredSummaryRule{Message: "elasticity rule needs this field"},
			&ElasticityRulePhoneLengthRule{MaxLength: 1000},
			&ElasticityRuleMaximumRangeRule{Min: 6.5, Max: 2906.8},
			&ElasticityRuleNameLengthRule{MaxLength: 80},
			&ElasticityRuleRequiredPhoneRule{Message: "elasticity rule needs an entry"},
		},
	}
}

// ElasticityRuleStore keeps elasticity rules by code.
type ElasticityRuleStore interface {
	Find(code string) (*ElasticityRule, bool)
	Save(item *ElasticityRule)
	Remove(code string) bool
	List() []*ElasticityRule
}

// MemoryElasticityRuleStore keeps records in memory, in the order they were first saved.
type MemoryElasticityRuleStore struct {
	Items map[string]*ElasticityRule
	Order []string
}

var _ ElasticityRuleStore = (*MemoryElasticityRuleStore)(nil)

func (m *MemoryElasticityRuleStore) Find(code string) (*ElasticityRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryElasticityRuleStore) Save(item *ElasticityRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryElasticityRuleStore) Remove(code string) bool {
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

func (m *MemoryElasticityRuleStore) List() []*ElasticityRule {
	out := []*ElasticityRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryElasticityRuleStore() ElasticityRuleStore {
	return &MemoryElasticityRuleStore{Items: map[string]*ElasticityRule{}, Order: []string{}}
}

// CachedElasticityRuleStore serves reads from a short-lived cache in front of another store.
type CachedElasticityRuleStore struct {
	Inner  ElasticityRuleStore
	Cache  *cache.TTLCache[*ElasticityRule]
	Hits   int
	Misses int
}

var _ ElasticityRuleStore = (*CachedElasticityRuleStore)(nil)

func (c *CachedElasticityRuleStore) Find(code string) (*ElasticityRule, bool) {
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

func (c *CachedElasticityRuleStore) Save(item *ElasticityRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedElasticityRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedElasticityRuleStore) List() []*ElasticityRule {
	return c.Inner.List()
}

func NewCachedElasticityRuleStore(inner ElasticityRuleStore, ttl int, clockValue clock.Clock) ElasticityRuleStore {
	return &CachedElasticityRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ElasticityRule](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ElasticityRuleQuery selects elasticity rules. Empty fields match all.
type ElasticityRuleQuery struct {
	Name         string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (e *ElasticityRuleQuery) Matches(item *ElasticityRule) bool {
	if e.Name != "" && text.Normalize(item.Name) != text.Normalize(e.Name) {
		return false
	}
	if item.GraceDays < e.MinGraceDays {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *ElasticityRuleQuery) Apply(items []*ElasticityRule) []*ElasticityRule {
	matched := collections.Filter(items, func(candidate *ElasticityRule) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindElasticityRules(store ElasticityRuleStore, query *ElasticityRuleQuery) []*ElasticityRule {
	return query.Apply(store.List())
}

// ElasticityRuleView how screens and exports show a elasticity rule.
type ElasticityRuleView struct {
	CodeText    string
	Name        string
	Maximum     string
	GraceDays   string
	PhoneText   string
	SummaryText string
	StatusLabel string
}

func ToElasticityRuleView(item *ElasticityRule) *ElasticityRuleView {
	return &ElasticityRuleView{
		CodeText:    text.Truncate(item.Code, 120),
		Name:        item.Name,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		GraceDays:   strconv.Itoa(item.GraceDays),
		PhoneText:   item.Phone,
		SummaryText: item.Summary,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToElasticityRuleViews(items []*ElasticityRule) []*ElasticityRuleView {
	views := []*ElasticityRuleView{}
	for _, item := range items {
		views = append(views, ToElasticityRuleView(item))
	}
	return views
}

func SumElasticityRuleView(view *ElasticityRuleView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return parsedMaximum + float64(parsedGraceDays), nil
}

// ElasticityRuleReport totals of elasticity rules by name.
type ElasticityRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *ElasticityRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *ElasticityRuleReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildElasticityRuleReport(title string, items []*ElasticityRule, clockValue clock.Clock) *ElasticityRuleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &ElasticityRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ElasticityRuleWorkflow moves elasticity rules through their life cycle and keeps a journal of what it did.
type ElasticityRuleWorkflow struct {
	Store     ElasticityRuleStore
	Validator *ElasticityRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *ElasticityRuleWorkflow) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *ElasticityRuleWorkflow) Advance(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity rule %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ElasticityRuleStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (e *ElasticityRuleWorkflow) Finish(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("elasticity rule %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ElasticityRuleStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (e *ElasticityRuleWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewElasticityRuleWorkflow(store ElasticityRuleStore, clockValue clock.Clock) *ElasticityRuleWorkflow {
	return &ElasticityRuleWorkflow{
		Store:     store,
		Validator: DefaultElasticityRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeElasticityRuleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyElasticityRule names the band a elasticity rule score falls in.
func ClassifyElasticityRule(score float64) string {
	if score < 24.5 {
		return "high"
	}
	if score < 28.4 {
		return "low"
	}
	if score < 54.0 {
		return "critical"
	}
	if score < 90.7 {
		return "medium"
	}
	return "elevated"
}
