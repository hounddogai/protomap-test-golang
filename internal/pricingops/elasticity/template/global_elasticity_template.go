// Package template holds the global elasticity template records of pricingops's elasticity work, and the
// rules, stores, and calculations around them.
package template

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

// GlobalElasticityTemplateStatus where a global elasticity template is in its life cycle.
type GlobalElasticityTemplateStatus string

const (
	GlobalElasticityTemplateStatusOpen     GlobalElasticityTemplateStatus = "open"
	GlobalElasticityTemplateStatusInReview GlobalElasticityTemplateStatus = "in_review"
	GlobalElasticityTemplateStatusResolved GlobalElasticityTemplateStatus = "resolved"
	GlobalElasticityTemplateStatusReopened GlobalElasticityTemplateStatus = "reopened"
	GlobalElasticityTemplateStatusArchived GlobalElasticityTemplateStatus = "archived"
)

// GlobalElasticityTemplate is a global elasticity template. Its code is unique within a tenant.
type GlobalElasticityTemplate struct {
	Code      string
	Name      string
	Minimum   float64
	Approved  bool
	Currency  string
	Segment   string
	ShelfCode string
	Status    GlobalElasticityTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalElasticityTemplate) IsTerminal() bool {
	switch g.Status {
	case GlobalElasticityTemplateStatusArchived:
		return true
	}
	return false
}

func (g *GlobalElasticityTemplate) CanMoveTo(next GlobalElasticityTemplateStatus) bool {
	switch g.Status {
	case GlobalElasticityTemplateStatusOpen:
		return next == GlobalElasticityTemplateStatusResolved || next == GlobalElasticityTemplateStatusArchived
	case GlobalElasticityTemplateStatusInReview:
		switch next {
		case GlobalElasticityTemplateStatusReopened, GlobalElasticityTemplateStatusArchived:
			return true
		}
		return false
	case GlobalElasticityTemplateStatusResolved:
		switch next {
		case GlobalElasticityTemplateStatusArchived:
			return true
		}
		return false
	case GlobalElasticityTemplateStatusReopened:
		switch next {
		case GlobalElasticityTemplateStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalElasticityTemplate) MoveTo(next GlobalElasticityTemplateStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global elasticity template %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalElasticityTemplate) Label() string {
	return fmt.Sprintf("%v %v", "global elasticity template", g.Code)
}

func (g *GlobalElasticityTemplate) MeasuredValue() float64 {
	return g.Minimum
}

func (g *GlobalElasticityTemplate) Copy() *GlobalElasticityTemplate {
	return &GlobalElasticityTemplate{
		Code:      g.Code,
		Name:      g.Name,
		Minimum:   g.Minimum,
		Approved:  g.Approved,
		Currency:  g.Currency,
		Segment:   g.Segment,
		ShelfCode: g.ShelfCode,
		Status:    g.Status,
	}
}

func (g *GlobalElasticityTemplate) GroupKey() string {
	return text.Normalize(g.Segment)
}

// NewGlobalElasticityTemplate starts a global elasticity template in status open.
func NewGlobalElasticityTemplate(code string, name string) *GlobalElasticityTemplate {
	return &GlobalElasticityTemplate{
		Code:      code,
		Name:      name,
		Minimum:   0.0,
		Approved:  false,
		Currency:  "",
		Segment:   "",
		ShelfCode: "",
		Status:    GlobalElasticityTemplateStatusOpen,
	}
}

// GlobalElasticityTemplateRule is a rule a global elasticity template must pass. Check returns its problems,
// or none.
type GlobalElasticityTemplateRule interface {
	Check(item *GlobalElasticityTemplate) []string
}

type GlobalElasticityTemplateRequiredNameRule struct {
	Message string
}

var _ GlobalElasticityTemplateRule = (*GlobalElasticityTemplateRequiredNameRule)(nil)

func (g *GlobalElasticityTemplateRequiredNameRule) Check(item *GlobalElasticityTemplate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalElasticityTemplateCodeLengthRule struct {
	MaxLength int
}

var _ GlobalElasticityTemplateRule = (*GlobalElasticityTemplateCodeLengthRule)(nil)

func (g *GlobalElasticityTemplateCodeLengthRule) Check(item *GlobalElasticityTemplate) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalElasticityTemplateRequiredCurrencyRule struct {
	Message string
}

var _ GlobalElasticityTemplateRule = (*GlobalElasticityTemplateRequiredCurrencyRule)(nil)

func (g *GlobalElasticityTemplateRequiredCurrencyRule) Check(item *GlobalElasticityTemplate) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalElasticityTemplateValidator runs every rule of a global elasticity template.
type GlobalElasticityTemplateValidator struct {
	Rules []GlobalElasticityTemplateRule
}

func (g *GlobalElasticityTemplateValidator) Validate(item *GlobalElasticityTemplate) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalElasticityTemplateValidator) RequireValid(item *GlobalElasticityTemplate) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalElasticityTemplateValidator) ValidateAll(items []*GlobalElasticityTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalElasticityTemplateValidator() *GlobalElasticityTemplateValidator {
	return &GlobalElasticityTemplateValidator{
		Rules: []GlobalElasticityTemplateRule{
			&GlobalElasticityTemplateRequiredNameRule{Message: "global elasticity template needs a value"},
			&GlobalElasticityTemplateCodeLengthRule{MaxLength: 80},
			&GlobalElasticityTemplateRequiredCurrencyRule{
				Message: "global elasticity template needs this field",
			},
		},
	}
}

// GlobalElasticityTemplateStore keeps global elasticity templates by code.
type GlobalElasticityTemplateStore interface {
	Find(code string) (*GlobalElasticityTemplate, bool)
	Save(item *GlobalElasticityTemplate)
	Remove(code string) bool
	List() []*GlobalElasticityTemplate
}

// MemoryGlobalElasticityTemplateStore keeps records in memory, in the order they were first saved.
type MemoryGlobalElasticityTemplateStore struct {
	Items map[string]*GlobalElasticityTemplate
	Order []string
}

var _ GlobalElasticityTemplateStore = (*MemoryGlobalElasticityTemplateStore)(nil)

func (m *MemoryGlobalElasticityTemplateStore) Find(code string) (*GlobalElasticityTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalElasticityTemplateStore) Save(item *GlobalElasticityTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalElasticityTemplateStore) Remove(code string) bool {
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

func (m *MemoryGlobalElasticityTemplateStore) List() []*GlobalElasticityTemplate {
	out := []*GlobalElasticityTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalElasticityTemplateStore() GlobalElasticityTemplateStore {
	return &MemoryGlobalElasticityTemplateStore{
		Items: map[string]*GlobalElasticityTemplate{},
		Order: []string{},
	}
}

// CachedGlobalElasticityTemplateStore serves reads from a short-lived cache in front of another store.
type CachedGlobalElasticityTemplateStore struct {
	Inner  GlobalElasticityTemplateStore
	Cache  *cache.TTLCache[*GlobalElasticityTemplate]
	Hits   int
	Misses int
}

var _ GlobalElasticityTemplateStore = (*CachedGlobalElasticityTemplateStore)(nil)

func (c *CachedGlobalElasticityTemplateStore) Find(code string) (*GlobalElasticityTemplate, bool) {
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

func (c *CachedGlobalElasticityTemplateStore) Save(item *GlobalElasticityTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalElasticityTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalElasticityTemplateStore) List() []*GlobalElasticityTemplate {
	return c.Inner.List()
}

func NewCachedGlobalElasticityTemplateStore(inner GlobalElasticityTemplateStore, ttl int, clockValue clock.Clock) GlobalElasticityTemplateStore {
	return &CachedGlobalElasticityTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalElasticityTemplate](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalElasticityTemplateQuery selects global elasticity templates. Empty fields match all.
type GlobalElasticityTemplateQuery struct {
	Segment    string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (g *GlobalElasticityTemplateQuery) Matches(item *GlobalElasticityTemplate) bool {
	if g.Segment != "" && text.Normalize(item.Segment) != text.Normalize(g.Segment) {
		return false
	}
	if item.Minimum < g.MinMinimum {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalElasticityTemplateQuery) Apply(items []*GlobalElasticityTemplate) []*GlobalElasticityTemplate {
	matched := collections.Filter(items, func(candidate *GlobalElasticityTemplate) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalElasticityTemplates(store GlobalElasticityTemplateStore, query *GlobalElasticityTemplateQuery) []*GlobalElasticityTemplate {
	return query.Apply(store.List())
}

// GlobalElasticityTemplateReport totals of global elasticity templates by segment.
type GlobalElasticityTemplateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalElasticityTemplateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalElasticityTemplateReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalElasticityTemplateReport(title string, items []*GlobalElasticityTemplate, clockValue clock.Clock) *GlobalElasticityTemplateReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &GlobalElasticityTemplateReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func GlobalElasticityTemplateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func GlobalElasticityTemplateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
