package slot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptiveReconciliationRuleStatus where a adaptive reconciliation rule is in its life cycle.
type AdaptiveReconciliationRuleStatus string

const (
	AdaptiveReconciliationRuleStatusNew     AdaptiveReconciliationRuleStatus = "new"
	AdaptiveReconciliationRuleStatusQueued  AdaptiveReconciliationRuleStatus = "queued"
	AdaptiveReconciliationRuleStatusRunning AdaptiveReconciliationRuleStatus = "running"
	AdaptiveReconciliationRuleStatusDone    AdaptiveReconciliationRuleStatus = "done"
	AdaptiveReconciliationRuleStatusFailed  AdaptiveReconciliationRuleStatus = "failed"
)

// AdaptiveReconciliationRule is the record of a adaptive reconciliation rule and its current status.
type AdaptiveReconciliationRule struct {
	Code       string
	Name       string
	BatchSize  int
	Unit       string
	Limit      int
	CreatedAt  int
	Brand      string
	Budget     float64
	Attributes map[string]string
	Status     AdaptiveReconciliationRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveReconciliationRule) IsTerminal() bool {
	switch a.Status {
	case AdaptiveReconciliationRuleStatusFailed:
		return true
	}
	return false
}

func (a *AdaptiveReconciliationRule) CanMoveTo(next AdaptiveReconciliationRuleStatus) bool {
	switch a.Status {
	case AdaptiveReconciliationRuleStatusNew:
		switch next {
		case AdaptiveReconciliationRuleStatusRunning, AdaptiveReconciliationRuleStatusFailed:
			return true
		}
		return false
	case AdaptiveReconciliationRuleStatusQueued:
		switch next {
		case AdaptiveReconciliationRuleStatusRunning:
			return true
		}
		return false
	case AdaptiveReconciliationRuleStatusRunning:
		switch next {
		case AdaptiveReconciliationRuleStatusDone:
			return true
		}
		return false
	case AdaptiveReconciliationRuleStatusDone:
		switch next {
		case AdaptiveReconciliationRuleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveReconciliationRule) MoveTo(next AdaptiveReconciliationRuleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive reconciliation rule %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.CreatedAt = int(time.Now().Unix())
	return nil
}

func (a *AdaptiveReconciliationRule) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AdaptiveReconciliationRule) Attribute(key string, fallback string) string {
	found, ok := a.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (a *AdaptiveReconciliationRule) NetValue() float64 {
	return math.Round((float64(a.CreatedAt)-float64(a.Limit))*100) / 100
}

func (a *AdaptiveReconciliationRule) Copy() *AdaptiveReconciliationRule {
	return &AdaptiveReconciliationRule{
		Code:       a.Code,
		Name:       a.Name,
		BatchSize:  a.BatchSize,
		Unit:       a.Unit,
		Limit:      a.Limit,
		CreatedAt:  a.CreatedAt,
		Brand:      a.Brand,
		Budget:     a.Budget,
		Attributes: a.Attributes,
		Status:     a.Status,
	}
}

func (a *AdaptiveReconciliationRule) GroupKey() string {
	return text.Normalize(a.Unit)
}

// NewAdaptiveReconciliationRule starts a adaptive reconciliation rule in status new.
func NewAdaptiveReconciliationRule(code string, name string) *AdaptiveReconciliationRule {
	return &AdaptiveReconciliationRule{
		Code:       code,
		Name:       name,
		BatchSize:  0,
		Unit:       "",
		Limit:      0,
		CreatedAt:  0,
		Brand:      "",
		Budget:     0.0,
		Attributes: map[string]string{},
		Status:     AdaptiveReconciliationRuleStatusNew,
	}
}

// AdaptiveReconciliationRuleRule is a rule a adaptive reconciliation rule must pass. Check returns its
// problems, or none.
type AdaptiveReconciliationRuleRule interface {
	Check(item *AdaptiveReconciliationRule) []string
}

type AdaptiveReconciliationRuleRequiredCodeRule struct {
	Message string
}

var _ AdaptiveReconciliationRuleRule = (*AdaptiveReconciliationRuleRequiredCodeRule)(nil)

func (a *AdaptiveReconciliationRuleRequiredCodeRule) Check(item *AdaptiveReconciliationRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptiveReconciliationRuleCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ AdaptiveReconciliationRuleRule = (*AdaptiveReconciliationRuleCreatedAtRangeRule)(nil)

func (a *AdaptiveReconciliationRuleCreatedAtRangeRule) Check(item *AdaptiveReconciliationRule) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptiveReconciliationRuleCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveReconciliationRuleRule = (*AdaptiveReconciliationRuleCodePrefixRule)(nil)

func (a *AdaptiveReconciliationRuleCodePrefixRule) Check(item *AdaptiveReconciliationRule) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptiveReconciliationRuleBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptiveReconciliationRuleRule = (*AdaptiveReconciliationRuleBudgetRangeRule)(nil)

func (a *AdaptiveReconciliationRuleBudgetRangeRule) Check(item *AdaptiveReconciliationRule) []string {
	value := item.Budget
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, a.Max))
	}
	return problems
}

// AdaptiveReconciliationRuleValidator runs every rule of a adaptive reconciliation rule.
type AdaptiveReconciliationRuleValidator struct {
	Rules []AdaptiveReconciliationRuleRule
}

func (a *AdaptiveReconciliationRuleValidator) Validate(item *AdaptiveReconciliationRule) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveReconciliationRuleValidator) RequireValid(item *AdaptiveReconciliationRule) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveReconciliationRuleValidator) ValidateAll(items []*AdaptiveReconciliationRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveReconciliationRuleValidator() *AdaptiveReconciliationRuleValidator {
	return &AdaptiveReconciliationRuleValidator{
		Rules: []AdaptiveReconciliationRuleRule{
			&AdaptiveReconciliationRuleRequiredCodeRule{Message: "adaptive reconciliation rule needs a value"},
			&AdaptiveReconciliationRuleCreatedAtRangeRule{Min: 80, Max: 86400},
			&AdaptiveReconciliationRuleCodePrefixRule{Prefix: "OPS"},
			&AdaptiveReconciliationRuleBudgetRangeRule{Min: 6.0, Max: 771.3},
		},
	}
}

// AdaptiveReconciliationRuleStore keeps adaptive reconciliation rules by code.
type AdaptiveReconciliationRuleStore interface {
	Find(code string) (*AdaptiveReconciliationRule, bool)
	Save(item *AdaptiveReconciliationRule)
	Remove(code string) bool
	List() []*AdaptiveReconciliationRule
}

// MemoryAdaptiveReconciliationRuleStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveReconciliationRuleStore struct {
	Items map[string]*AdaptiveReconciliationRule
	Order []string
}

var _ AdaptiveReconciliationRuleStore = (*MemoryAdaptiveReconciliationRuleStore)(nil)

func (m *MemoryAdaptiveReconciliationRuleStore) Find(code string) (*AdaptiveReconciliationRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveReconciliationRuleStore) Save(item *AdaptiveReconciliationRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveReconciliationRuleStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveReconciliationRuleStore) List() []*AdaptiveReconciliationRule {
	out := []*AdaptiveReconciliationRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveReconciliationRuleStore() AdaptiveReconciliationRuleStore {
	return &MemoryAdaptiveReconciliationRuleStore{
		Items: map[string]*AdaptiveReconciliationRule{},
		Order: []string{},
	}
}

// CachedAdaptiveReconciliationRuleStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveReconciliationRuleStore struct {
	Inner  AdaptiveReconciliationRuleStore
	Cache  *cache.TTLCache[*AdaptiveReconciliationRule]
	Hits   int
	Misses int
}

var _ AdaptiveReconciliationRuleStore = (*CachedAdaptiveReconciliationRuleStore)(nil)

func (c *CachedAdaptiveReconciliationRuleStore) Find(code string) (*AdaptiveReconciliationRule, bool) {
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

func (c *CachedAdaptiveReconciliationRuleStore) Save(item *AdaptiveReconciliationRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveReconciliationRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveReconciliationRuleStore) List() []*AdaptiveReconciliationRule {
	return c.Inner.List()
}

func NewCachedAdaptiveReconciliationRuleStore(inner AdaptiveReconciliationRuleStore, ttl int, clockValue clock.Clock) AdaptiveReconciliationRuleStore {
	return &CachedAdaptiveReconciliationRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveReconciliationRule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveReconciliationRuleQuery selects adaptive reconciliation rules. Empty fields match all.
type AdaptiveReconciliationRuleQuery struct {
	Unit         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (a *AdaptiveReconciliationRuleQuery) Matches(item *AdaptiveReconciliationRule) bool {
	if a.Unit != "" && text.Normalize(item.Unit) != text.Normalize(a.Unit) {
		return false
	}
	if item.BatchSize < a.MinBatchSize {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveReconciliationRuleQuery) Apply(items []*AdaptiveReconciliationRule) []*AdaptiveReconciliationRule {
	matched := collections.Filter(items, func(candidate *AdaptiveReconciliationRule) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveReconciliationRules(store AdaptiveReconciliationRuleStore, query *AdaptiveReconciliationRuleQuery) []*AdaptiveReconciliationRule {
	return query.Apply(store.List())
}

// AdaptiveReconciliationRuleView how screens and exports show a adaptive reconciliation rule.
type AdaptiveReconciliationRuleView struct {
	Code        string
	Name        string
	BatchSize   string
	UnitText    string
	LimitText   string
	CreatedAt   string
	BrandText   string
	BudgetText  string
	StatusLabel string
}

func ToAdaptiveReconciliationRuleView(item *AdaptiveReconciliationRule) *AdaptiveReconciliationRuleView {
	return &AdaptiveReconciliationRuleView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 120),
		BatchSize:   strconv.Itoa(item.BatchSize),
		UnitText:    item.Unit,
		LimitText:   strconv.Itoa(item.Limit),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		BrandText:   text.Truncate(item.Brand, 40),
		BudgetText:  strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveReconciliationRuleViews(items []*AdaptiveReconciliationRule) []*AdaptiveReconciliationRuleView {
	views := []*AdaptiveReconciliationRuleView{}
	for _, item := range items {
		views = append(views, ToAdaptiveReconciliationRuleView(item))
	}
	return views
}

func SumAdaptiveReconciliationRuleView(view *AdaptiveReconciliationRuleView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.LimitText)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedLimit) + float64(parsedCreatedAt), nil
}

// AdaptiveReconciliationRuleCoordinator moves adaptive reconciliation rules through their life cycle and
// keeps a journal of what it did.
type AdaptiveReconciliationRuleCoordinator struct {
	Store     AdaptiveReconciliationRuleStore
	Validator *AdaptiveReconciliationRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptiveReconciliationRuleCoordinator) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveReconciliationRuleCoordinator) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive reconciliation rule %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveReconciliationRuleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AdaptiveReconciliationRuleCoordinator) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive reconciliation rule %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveReconciliationRuleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AdaptiveReconciliationRuleCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewAdaptiveReconciliationRuleCoordinator(store AdaptiveReconciliationRuleStore, clockValue clock.Clock) *AdaptiveReconciliationRuleCoordinator {
	return &AdaptiveReconciliationRuleCoordinator{
		Store:     store,
		Validator: DefaultAdaptiveReconciliationRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeAdaptiveReconciliationRuleCode puts a adaptive reconciliation rule code in its canonical ARR-
// form.
func NormalizeAdaptiveReconciliationRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ARR-") {
		return clean
	}
	return fmt.Sprintf("ARR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// AdaptiveReconciliationRuleBudgetFit counts how many amounts fit in a budget of 3231.0, in order.
func AdaptiveReconciliationRuleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 3231.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func AdaptiveReconciliationRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}
