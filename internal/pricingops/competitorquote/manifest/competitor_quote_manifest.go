// Package manifest holds the competitor quote manifest records of pricingops's competitor quote work, and the
// rules, stores, and calculations around them.
package manifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteManifestStatus where a competitor quote manifest is in its life cycle.
type CompetitorQuoteManifestStatus string

const (
	CompetitorQuoteManifestStatusProposed  CompetitorQuoteManifestStatus = "proposed"
	CompetitorQuoteManifestStatusApproved  CompetitorQuoteManifestStatus = "approved"
	CompetitorQuoteManifestStatusRejected  CompetitorQuoteManifestStatus = "rejected"
	CompetitorQuoteManifestStatusWithdrawn CompetitorQuoteManifestStatus = "withdrawn"
)

// CompetitorQuoteManifest is a competitor quote manifest as the competitor quote team keeps it.
type CompetitorQuoteManifest struct {
	Code      string
	Title     string
	Approved  bool
	GraceDays int
	Visible   bool
	Budget    float64
	UnitPrice float64
	Aisle     string
	Active    bool
	Status    CompetitorQuoteManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteManifest) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteManifestStatusWithdrawn:
		return true
	}
	return false
}

func (c *CompetitorQuoteManifest) CanMoveTo(next CompetitorQuoteManifestStatus) bool {
	switch c.Status {
	case CompetitorQuoteManifestStatusProposed:
		switch next {
		case CompetitorQuoteManifestStatusRejected, CompetitorQuoteManifestStatusWithdrawn:
			return true
		}
		return false
	case CompetitorQuoteManifestStatusApproved:
		switch next {
		case CompetitorQuoteManifestStatusRejected, CompetitorQuoteManifestStatusWithdrawn:
			return true
		}
		return false
	case CompetitorQuoteManifestStatusRejected:
		switch next {
		case CompetitorQuoteManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteManifest) MoveTo(next CompetitorQuoteManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteManifest) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CompetitorQuoteManifest) ProjectedValue() float64 {
	return math.Round(c.Budget*float64(c.GraceDays)*100) / 100
}

func (c *CompetitorQuoteManifest) Copy() *CompetitorQuoteManifest {
	return &CompetitorQuoteManifest{
		Code:      c.Code,
		Title:     c.Title,
		Approved:  c.Approved,
		GraceDays: c.GraceDays,
		Visible:   c.Visible,
		Budget:    c.Budget,
		UnitPrice: c.UnitPrice,
		Aisle:     c.Aisle,
		Active:    c.Active,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteManifest) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCompetitorQuoteManifest starts a competitor quote manifest in status proposed.
func NewCompetitorQuoteManifest(code string, title string) *CompetitorQuoteManifest {
	return &CompetitorQuoteManifest{
		Code:      code,
		Title:     title,
		Approved:  false,
		GraceDays: 0,
		Visible:   false,
		Budget:    0.0,
		UnitPrice: 0.0,
		Aisle:     "",
		Active:    false,
		Status:    CompetitorQuoteManifestStatusProposed,
	}
}

// CompetitorQuoteManifestRule is a rule a competitor quote manifest must pass. Check returns its problems, or
// none.
type CompetitorQuoteManifestRule interface {
	Check(item *CompetitorQuoteManifest) []string
}

type CompetitorQuoteManifestApprovedGuardRule struct {
	Limit int
}

var _ CompetitorQuoteManifestRule = (*CompetitorQuoteManifestApprovedGuardRule)(nil)

func (c *CompetitorQuoteManifestApprovedGuardRule) Check(item *CompetitorQuoteManifest) []string {
	if item.Approved && item.GraceDays > c.Limit {
		return []string{fmt.Sprintf("grace days %v exceeds %v while approved", item.GraceDays, c.Limit)}
	}
	return []string{}
}

type CompetitorQuoteManifestRequiredTitleRule struct {
	Message string
}

var _ CompetitorQuoteManifestRule = (*CompetitorQuoteManifestRequiredTitleRule)(nil)

func (c *CompetitorQuoteManifestRequiredTitleRule) Check(item *CompetitorQuoteManifest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteManifestBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteManifestRule = (*CompetitorQuoteManifestBudgetRangeRule)(nil)

func (c *CompetitorQuoteManifestBudgetRangeRule) Check(item *CompetitorQuoteManifest) []string {
	value := item.Budget
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, c.Max))
	}
	return problems
}

// CompetitorQuoteManifestValidator runs every rule of a competitor quote manifest.
type CompetitorQuoteManifestValidator struct {
	Rules []CompetitorQuoteManifestRule
}

func (c *CompetitorQuoteManifestValidator) Validate(item *CompetitorQuoteManifest) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CompetitorQuoteManifestValidator) RequireValid(item *CompetitorQuoteManifest) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteManifestValidator) ValidateAll(items []*CompetitorQuoteManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteManifestValidator() *CompetitorQuoteManifestValidator {
	return &CompetitorQuoteManifestValidator{
		Rules: []CompetitorQuoteManifestRule{
			&CompetitorQuoteManifestApprovedGuardRule{Limit: 3600},
			&CompetitorQuoteManifestRequiredTitleRule{Message: "competitor quote manifest needs a value"},
			&CompetitorQuoteManifestBudgetRangeRule{Min: 1.1, Max: 192.7},
		},
	}
}

// CompetitorQuoteManifestStore keeps competitor quote manifests by code.
type CompetitorQuoteManifestStore interface {
	Find(code string) (*CompetitorQuoteManifest, bool)
	Save(item *CompetitorQuoteManifest)
	Remove(code string) bool
	List() []*CompetitorQuoteManifest
}

// MemoryCompetitorQuoteManifestStore keeps records in memory, in the order they were first saved.
type MemoryCompetitorQuoteManifestStore struct {
	Items map[string]*CompetitorQuoteManifest
	Order []string
}

var _ CompetitorQuoteManifestStore = (*MemoryCompetitorQuoteManifestStore)(nil)

func (m *MemoryCompetitorQuoteManifestStore) Find(code string) (*CompetitorQuoteManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCompetitorQuoteManifestStore) Save(item *CompetitorQuoteManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCompetitorQuoteManifestStore) Remove(code string) bool {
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

func (m *MemoryCompetitorQuoteManifestStore) List() []*CompetitorQuoteManifest {
	out := []*CompetitorQuoteManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCompetitorQuoteManifestStore() CompetitorQuoteManifestStore {
	return &MemoryCompetitorQuoteManifestStore{Items: map[string]*CompetitorQuoteManifest{}, Order: []string{}}
}

// CachedCompetitorQuoteManifestStore serves reads from a short-lived cache in front of another store.
type CachedCompetitorQuoteManifestStore struct {
	Inner  CompetitorQuoteManifestStore
	Cache  *cache.TTLCache[*CompetitorQuoteManifest]
	Hits   int
	Misses int
}

var _ CompetitorQuoteManifestStore = (*CachedCompetitorQuoteManifestStore)(nil)

func (c *CachedCompetitorQuoteManifestStore) Find(code string) (*CompetitorQuoteManifest, bool) {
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

func (c *CachedCompetitorQuoteManifestStore) Save(item *CompetitorQuoteManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCompetitorQuoteManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCompetitorQuoteManifestStore) List() []*CompetitorQuoteManifest {
	return c.Inner.List()
}

func NewCachedCompetitorQuoteManifestStore(inner CompetitorQuoteManifestStore, ttl int, clockValue clock.Clock) CompetitorQuoteManifestStore {
	return &CachedCompetitorQuoteManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CompetitorQuoteManifest](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CompetitorQuoteManifestQuery selects competitor quote manifests. Empty fields match all.
type CompetitorQuoteManifestQuery struct {
	Title     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (c *CompetitorQuoteManifestQuery) Matches(item *CompetitorQuoteManifest) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Budget < c.MinBudget {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CompetitorQuoteManifestQuery) Apply(items []*CompetitorQuoteManifest) []*CompetitorQuoteManifest {
	matched := collections.Filter(items, func(candidate *CompetitorQuoteManifest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCompetitorQuoteManifests(store CompetitorQuoteManifestStore, query *CompetitorQuoteManifestQuery) []*CompetitorQuoteManifest {
	return query.Apply(store.List())
}

// CompetitorQuoteManifestView how screens and exports show a competitor quote manifest.
type CompetitorQuoteManifestView struct {
	Code          string
	TitleText     string
	Approved      string
	GraceDaysText string
	Visible       string
	Budget        string
	UnitPriceText string
	Aisle         string
	ActiveText    string
	StatusLabel   string
}

func ToCompetitorQuoteManifestView(item *CompetitorQuoteManifest) *CompetitorQuoteManifestView {
	return &CompetitorQuoteManifestView{
		Code:          item.Code,
		TitleText:     text.Truncate(item.Title, 120),
		Approved:      fmt.Sprintf("%v", item.Approved),
		GraceDaysText: strconv.Itoa(item.GraceDays),
		Visible:       fmt.Sprintf("%v", item.Visible),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Aisle:         item.Aisle,
		ActiveText:    fmt.Sprintf("%v", item.Active),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCompetitorQuoteManifestViews(items []*CompetitorQuoteManifest) []*CompetitorQuoteManifestView {
	views := []*CompetitorQuoteManifestView{}
	for _, item := range items {
		views = append(views, ToCompetitorQuoteManifestView(item))
	}
	return views
}

func SumCompetitorQuoteManifestView(view *CompetitorQuoteManifestView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedGraceDays) + parsedBudget + parsedUnitPrice, nil
}

// CompetitorQuoteManifestWorkflow moves competitor quote manifests through their life cycle and keeps a
// journal of what it did.
type CompetitorQuoteManifestWorkflow struct {
	Store     CompetitorQuoteManifestStore
	Validator *CompetitorQuoteManifestValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CompetitorQuoteManifestWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CompetitorQuoteManifestWorkflow) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote manifest %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CompetitorQuoteManifestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CompetitorQuoteManifestWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("competitor quote manifest %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CompetitorQuoteManifestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CompetitorQuoteManifestWorkflow) Sweep(cutoff int) int {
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

func NewCompetitorQuoteManifestWorkflow(store CompetitorQuoteManifestStore, clockValue clock.Clock) *CompetitorQuoteManifestWorkflow {
	return &CompetitorQuoteManifestWorkflow{
		Store:     store,
		Validator: DefaultCompetitorQuoteManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeCompetitorQuoteManifestCode puts a competitor quote manifest code in its canonical CQM- form.
func NormalizeCompetitorQuoteManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQM-") {
		return clean
	}
	return fmt.Sprintf("CQM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CompetitorQuoteManifestBudgetFit counts how many amounts fit in a budget of 64188.0, in order.
func CompetitorQuoteManifestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 64188.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
