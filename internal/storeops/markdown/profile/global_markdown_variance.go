package profile

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalMarkdownVarianceStatus where a global markdown variance is in its life cycle.
type GlobalMarkdownVarianceStatus string

const (
	GlobalMarkdownVarianceStatusPlanned    GlobalMarkdownVarianceStatus = "planned"
	GlobalMarkdownVarianceStatusScheduled  GlobalMarkdownVarianceStatus = "scheduled"
	GlobalMarkdownVarianceStatusInProgress GlobalMarkdownVarianceStatus = "in_progress"
	GlobalMarkdownVarianceStatusCompleted  GlobalMarkdownVarianceStatus = "completed"
	GlobalMarkdownVarianceStatusCancelled  GlobalMarkdownVarianceStatus = "cancelled"
)

// GlobalMarkdownVariance is a global markdown variance as the markdown team keeps it.
type GlobalMarkdownVariance struct {
	Code    string
	Name    string
	Budget  float64
	Aisle   string
	Margin  float64
	Version int
	TaxCode string
	Status  GlobalMarkdownVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalMarkdownVariance) IsTerminal() bool {
	switch g.Status {
	case GlobalMarkdownVarianceStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalMarkdownVariance) CanMoveTo(next GlobalMarkdownVarianceStatus) bool {
	switch g.Status {
	case GlobalMarkdownVarianceStatusPlanned:
		switch next {
		case GlobalMarkdownVarianceStatusCompleted:
			return true
		}
		return false
	case GlobalMarkdownVarianceStatusScheduled:
		switch next {
		case GlobalMarkdownVarianceStatusCompleted, GlobalMarkdownVarianceStatusCancelled:
			return true
		}
		return false
	case GlobalMarkdownVarianceStatusInProgress:
		return next == GlobalMarkdownVarianceStatusCompleted || next == GlobalMarkdownVarianceStatusCancelled
	case GlobalMarkdownVarianceStatusCompleted:
		switch next {
		case GlobalMarkdownVarianceStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalMarkdownVariance) MoveTo(next GlobalMarkdownVarianceStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global markdown variance %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	g.Version += 1
	return nil
}

func (g *GlobalMarkdownVariance) Label() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Name)
}

func (g *GlobalMarkdownVariance) AdjustedLoad() float64 {
	return math.Round(float64(g.Version)*g.Budget*100) / 100
}

func (g *GlobalMarkdownVariance) Copy() *GlobalMarkdownVariance {
	return &GlobalMarkdownVariance{
		Code:    g.Code,
		Name:    g.Name,
		Budget:  g.Budget,
		Aisle:   g.Aisle,
		Margin:  g.Margin,
		Version: g.Version,
		TaxCode: g.TaxCode,
		Status:  g.Status,
	}
}

func (g *GlobalMarkdownVariance) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalMarkdownVariance starts a global markdown variance in status planned.
func NewGlobalMarkdownVariance(code string, name string) *GlobalMarkdownVariance {
	return &GlobalMarkdownVariance{
		Code:    code,
		Name:    name,
		Budget:  0.0,
		Aisle:   "",
		Margin:  0.0,
		Version: 0,
		TaxCode: "",
		Status:  GlobalMarkdownVarianceStatusPlanned,
	}
}

// GlobalMarkdownVarianceRule is a rule a global markdown variance must pass. Check returns its problems, or
// none.
type GlobalMarkdownVarianceRule interface {
	Check(item *GlobalMarkdownVariance) []string
}

type GlobalMarkdownVarianceRequiredNameRule struct {
	Message string
}

var _ GlobalMarkdownVarianceRule = (*GlobalMarkdownVarianceRequiredNameRule)(nil)

func (g *GlobalMarkdownVarianceRequiredNameRule) Check(item *GlobalMarkdownVariance) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalMarkdownVarianceAllowedTaxCodeRule struct {
	Allowed []string
}

var _ GlobalMarkdownVarianceRule = (*GlobalMarkdownVarianceAllowedTaxCodeRule)(nil)

func (g *GlobalMarkdownVarianceAllowedTaxCodeRule) Check(item *GlobalMarkdownVariance) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.TaxCode)) {
		return []string{fmt.Sprintf("tax code %v is stale", item.TaxCode)}
	}
	return []string{}
}

type GlobalMarkdownVarianceTaxCodeLengthRule struct {
	MaxLength int
}

var _ GlobalMarkdownVarianceRule = (*GlobalMarkdownVarianceTaxCodeLengthRule)(nil)

func (g *GlobalMarkdownVarianceTaxCodeLengthRule) Check(item *GlobalMarkdownVariance) []string {
	size := len(item.TaxCode)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalMarkdownVarianceValidator runs every rule of a global markdown variance.
type GlobalMarkdownVarianceValidator struct {
	Rules []GlobalMarkdownVarianceRule
}

func (g *GlobalMarkdownVarianceValidator) Validate(item *GlobalMarkdownVariance) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalMarkdownVarianceValidator) RequireValid(item *GlobalMarkdownVariance) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalMarkdownVarianceValidator) ValidateAll(items []*GlobalMarkdownVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalMarkdownVarianceValidator() *GlobalMarkdownVarianceValidator {
	return &GlobalMarkdownVarianceValidator{
		Rules: []GlobalMarkdownVarianceRule{
			&GlobalMarkdownVarianceRequiredNameRule{Message: "global markdown variance needs a value"},
			&GlobalMarkdownVarianceAllowedTaxCodeRule{Allowed: []string{}},
			&GlobalMarkdownVarianceTaxCodeLengthRule{MaxLength: 32},
		},
	}
}

// GlobalMarkdownVarianceStore keeps global markdown variances by code.
type GlobalMarkdownVarianceStore interface {
	Find(code string) (*GlobalMarkdownVariance, bool)
	Save(item *GlobalMarkdownVariance)
	Remove(code string) bool
	List() []*GlobalMarkdownVariance
}

// MemoryGlobalMarkdownVarianceStore keeps records in memory, in the order they were first saved.
type MemoryGlobalMarkdownVarianceStore struct {
	Items map[string]*GlobalMarkdownVariance
	Order []string
}

var _ GlobalMarkdownVarianceStore = (*MemoryGlobalMarkdownVarianceStore)(nil)

func (m *MemoryGlobalMarkdownVarianceStore) Find(code string) (*GlobalMarkdownVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalMarkdownVarianceStore) Save(item *GlobalMarkdownVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalMarkdownVarianceStore) Remove(code string) bool {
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

func (m *MemoryGlobalMarkdownVarianceStore) List() []*GlobalMarkdownVariance {
	out := []*GlobalMarkdownVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalMarkdownVarianceStore() GlobalMarkdownVarianceStore {
	return &MemoryGlobalMarkdownVarianceStore{Items: map[string]*GlobalMarkdownVariance{}, Order: []string{}}
}

// CachedGlobalMarkdownVarianceStore serves reads from a short-lived cache in front of another store.
type CachedGlobalMarkdownVarianceStore struct {
	Inner  GlobalMarkdownVarianceStore
	Cache  *cache.TTLCache[*GlobalMarkdownVariance]
	Hits   int
	Misses int
}

var _ GlobalMarkdownVarianceStore = (*CachedGlobalMarkdownVarianceStore)(nil)

func (c *CachedGlobalMarkdownVarianceStore) Find(code string) (*GlobalMarkdownVariance, bool) {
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

func (c *CachedGlobalMarkdownVarianceStore) Save(item *GlobalMarkdownVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalMarkdownVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalMarkdownVarianceStore) List() []*GlobalMarkdownVariance {
	return c.Inner.List()
}

func NewCachedGlobalMarkdownVarianceStore(inner GlobalMarkdownVarianceStore, ttl int, clockValue clock.Clock) GlobalMarkdownVarianceStore {
	return &CachedGlobalMarkdownVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalMarkdownVariance](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalMarkdownVarianceQuery selects global markdown variances. Empty fields match all.
type GlobalMarkdownVarianceQuery struct {
	Name       string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (g *GlobalMarkdownVarianceQuery) Matches(item *GlobalMarkdownVariance) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Version < g.MinVersion {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalMarkdownVarianceQuery) Apply(items []*GlobalMarkdownVariance) []*GlobalMarkdownVariance {
	matched := collections.Filter(items, func(candidate *GlobalMarkdownVariance) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalMarkdownVariances(store GlobalMarkdownVarianceStore, query *GlobalMarkdownVarianceQuery) []*GlobalMarkdownVariance {
	return query.Apply(store.List())
}

// GlobalMarkdownVarianceDesk moves global markdown variances through their life cycle and keeps a journal of
// what it did.
type GlobalMarkdownVarianceDesk struct {
	Store     GlobalMarkdownVarianceStore
	Validator *GlobalMarkdownVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalMarkdownVarianceDesk) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalMarkdownVarianceDesk) Submit(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global markdown variance %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalMarkdownVarianceStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (g *GlobalMarkdownVarianceDesk) Settle(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global markdown variance %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalMarkdownVarianceStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (g *GlobalMarkdownVarianceDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalMarkdownVarianceDesk(store GlobalMarkdownVarianceStore, clockValue clock.Clock) *GlobalMarkdownVarianceDesk {
	return &GlobalMarkdownVarianceDesk{
		Store:     store,
		Validator: DefaultGlobalMarkdownVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeGlobalMarkdownVarianceCode puts a global markdown variance code in its canonical GMV- form.
func NormalizeGlobalMarkdownVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GMV-") {
		return clean
	}
	return fmt.Sprintf("GMV-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalMarkdownVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func GlobalMarkdownVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func MergeGlobalMarkdownVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
