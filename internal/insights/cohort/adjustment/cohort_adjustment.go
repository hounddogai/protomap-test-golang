// Package adjustment holds the cohort adjustment records of insights's cohort work, and the rules, stores,
// and calculations around them.
package adjustment

import (
	"fmt"
	"maps"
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

// CohortAdjustmentStatus where a cohort adjustment is in its life cycle.
type CohortAdjustmentStatus string

const (
	CohortAdjustmentStatusOpen     CohortAdjustmentStatus = "open"
	CohortAdjustmentStatusInReview CohortAdjustmentStatus = "in_review"
	CohortAdjustmentStatusResolved CohortAdjustmentStatus = "resolved"
	CohortAdjustmentStatusReopened CohortAdjustmentStatus = "reopened"
	CohortAdjustmentStatusArchived CohortAdjustmentStatus = "archived"
)

// CohortAdjustment is one cohort adjustment, with what the planners need to act on it.
type CohortAdjustment struct {
	Code        string
	Title       string
	TaxCode     string
	Brand       string
	Checksum    string
	Category    string
	Name        string
	Description string
	Currency    string
	Notes       string
	Amount      float64
	Status      CohortAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortAdjustment) IsTerminal() bool {
	switch c.Status {
	case CohortAdjustmentStatusArchived:
		return true
	}
	return false
}

func (c *CohortAdjustment) CanMoveTo(next CohortAdjustmentStatus) bool {
	switch c.Status {
	case CohortAdjustmentStatusOpen:
		switch next {
		case CohortAdjustmentStatusInReview:
			return true
		}
		return false
	case CohortAdjustmentStatusInReview:
		switch next {
		case CohortAdjustmentStatusReopened:
			return true
		}
		return false
	case CohortAdjustmentStatusResolved:
		return next == CohortAdjustmentStatusReopened
	case CohortAdjustmentStatusReopened:
		return next == CohortAdjustmentStatusArchived
	}
	return false
}

func (c *CohortAdjustment) MoveTo(next CohortAdjustmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort adjustment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CohortAdjustment) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *CohortAdjustment) MeasuredValue() float64 {
	return c.Amount
}

func (c *CohortAdjustment) Copy() *CohortAdjustment {
	return &CohortAdjustment{
		Code:        c.Code,
		Title:       c.Title,
		TaxCode:     c.TaxCode,
		Brand:       c.Brand,
		Checksum:    c.Checksum,
		Category:    c.Category,
		Name:        c.Name,
		Description: c.Description,
		Currency:    c.Currency,
		Notes:       c.Notes,
		Amount:      c.Amount,
		Status:      c.Status,
	}
}

func (c *CohortAdjustment) GroupKey() string {
	return text.Normalize(c.Category)
}

// NewCohortAdjustment starts a cohort adjustment in status open.
func NewCohortAdjustment(code string, title string) *CohortAdjustment {
	return &CohortAdjustment{
		Code:        code,
		Title:       title,
		TaxCode:     "",
		Brand:       "",
		Checksum:    "",
		Category:    "",
		Name:        "",
		Description: "",
		Currency:    "",
		Notes:       "",
		Amount:      0.0,
		Status:      CohortAdjustmentStatusOpen,
	}
}

// CohortAdjustmentRule is a rule a cohort adjustment must pass. Check returns its problems, or none.
type CohortAdjustmentRule interface {
	Check(item *CohortAdjustment) []string
}

type CohortAdjustmentAmountRangeRule struct {
	Min float64
	Max float64
}

var _ CohortAdjustmentRule = (*CohortAdjustmentAmountRangeRule)(nil)

func (c *CohortAdjustmentAmountRangeRule) Check(item *CohortAdjustment) []string {
	value := item.Amount
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("amount %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CohortAdjustmentRequiredTitleRule struct {
	Message string
}

var _ CohortAdjustmentRule = (*CohortAdjustmentRequiredTitleRule)(nil)

func (c *CohortAdjustmentRequiredTitleRule) Check(item *CohortAdjustment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortAdjustmentRequiredCodeRule struct {
	Message string
}

var _ CohortAdjustmentRule = (*CohortAdjustmentRequiredCodeRule)(nil)

func (c *CohortAdjustmentRequiredCodeRule) Check(item *CohortAdjustment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortAdjustmentRequiredTaxCodeRule struct {
	Message string
}

var _ CohortAdjustmentRule = (*CohortAdjustmentRequiredTaxCodeRule)(nil)

func (c *CohortAdjustmentRequiredTaxCodeRule) Check(item *CohortAdjustment) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortAdjustmentAllowedDescriptionRule struct {
	Allowed []string
}

var _ CohortAdjustmentRule = (*CohortAdjustmentAllowedDescriptionRule)(nil)

func (c *CohortAdjustmentAllowedDescriptionRule) Check(item *CohortAdjustment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is expired", item.Description)}
	}
	return []string{}
}

type CohortAdjustmentTaxCodeLengthRule struct {
	MaxLength int
}

var _ CohortAdjustmentRule = (*CohortAdjustmentTaxCodeLengthRule)(nil)

func (c *CohortAdjustmentTaxCodeLengthRule) Check(item *CohortAdjustment) []string {
	size := len(item.TaxCode)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CohortAdjustmentValidator runs every rule of a cohort adjustment.
type CohortAdjustmentValidator struct {
	Rules []CohortAdjustmentRule
}

func (c *CohortAdjustmentValidator) Validate(item *CohortAdjustment) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortAdjustmentValidator) RequireValid(item *CohortAdjustment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortAdjustmentValidator) ValidateAll(items []*CohortAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortAdjustmentValidator() *CohortAdjustmentValidator {
	return &CohortAdjustmentValidator{
		Rules: []CohortAdjustmentRule{
			&CohortAdjustmentAmountRangeRule{Min: 2.5, Max: 2886.9},
			&CohortAdjustmentRequiredTitleRule{Message: "cohort adjustment needs an entry"},
			&CohortAdjustmentRequiredCodeRule{Message: "cohort adjustment needs a value"},
			&CohortAdjustmentRequiredTaxCodeRule{Message: "cohort adjustment needs an entry"},
			&CohortAdjustmentAllowedDescriptionRule{Allowed: []string{}},
			&CohortAdjustmentTaxCodeLengthRule{MaxLength: 64},
		},
	}
}

// CohortAdjustmentStore keeps cohort adjustments by code.
type CohortAdjustmentStore interface {
	Find(code string) (*CohortAdjustment, bool)
	Save(item *CohortAdjustment)
	Remove(code string) bool
	List() []*CohortAdjustment
}

// MemoryCohortAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryCohortAdjustmentStore struct {
	Items map[string]*CohortAdjustment
	Order []string
}

var _ CohortAdjustmentStore = (*MemoryCohortAdjustmentStore)(nil)

func (m *MemoryCohortAdjustmentStore) Find(code string) (*CohortAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortAdjustmentStore) Save(item *CohortAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryCohortAdjustmentStore) List() []*CohortAdjustment {
	out := []*CohortAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortAdjustmentStore() CohortAdjustmentStore {
	return &MemoryCohortAdjustmentStore{Items: map[string]*CohortAdjustment{}, Order: []string{}}
}

// CachedCohortAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedCohortAdjustmentStore struct {
	Inner  CohortAdjustmentStore
	Cache  *cache.TTLCache[*CohortAdjustment]
	Hits   int
	Misses int
}

var _ CohortAdjustmentStore = (*CachedCohortAdjustmentStore)(nil)

func (c *CachedCohortAdjustmentStore) Find(code string) (*CohortAdjustment, bool) {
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

func (c *CachedCohortAdjustmentStore) Save(item *CohortAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortAdjustmentStore) List() []*CohortAdjustment {
	return c.Inner.List()
}

func NewCachedCohortAdjustmentStore(inner CohortAdjustmentStore, ttl int, clockValue clock.Clock) CohortAdjustmentStore {
	return &CachedCohortAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortAdjustmentQuery selects cohort adjustments. Empty fields match all.
type CohortAdjustmentQuery struct {
	Category  string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CohortAdjustmentQuery) Matches(item *CohortAdjustment) bool {
	if c.Category != "" && text.Normalize(item.Category) != text.Normalize(c.Category) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortAdjustmentQuery) Apply(items []*CohortAdjustment) []*CohortAdjustment {
	matched := collections.Filter(items, func(candidate *CohortAdjustment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortAdjustments(store CohortAdjustmentStore, query *CohortAdjustmentQuery) []*CohortAdjustment {
	return query.Apply(store.List())
}

// CohortAdjustmentView how screens and exports show a cohort adjustment.
type CohortAdjustmentView struct {
	CodeText        string
	TitleText       string
	TaxCodeText     string
	Brand           string
	Checksum        string
	CategoryText    string
	Name            string
	DescriptionText string
	Currency        string
	Notes           string
	AmountText      string
	StatusLabel     string
}

func ToCohortAdjustmentView(item *CohortAdjustment) *CohortAdjustmentView {
	return &CohortAdjustmentView{
		CodeText:        item.Code,
		TitleText:       item.Title,
		TaxCodeText:     item.TaxCode,
		Brand:           item.Brand,
		Checksum:        item.Checksum,
		CategoryText:    text.Truncate(item.Category, 64),
		Name:            item.Name,
		DescriptionText: item.Description,
		Currency:        item.Currency,
		Notes:           item.Notes,
		AmountText:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToCohortAdjustmentViews(items []*CohortAdjustment) []*CohortAdjustmentView {
	views := []*CohortAdjustmentView{}
	for _, item := range items {
		views = append(views, ToCohortAdjustmentView(item))
	}
	return views
}

func SumCohortAdjustmentView(view *CohortAdjustmentView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// CohortAdjustmentReport totals of cohort adjustments by category.
type CohortAdjustmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortAdjustmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortAdjustmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCohortAdjustmentReport(title string, items []*CohortAdjustment, clockValue clock.Clock) *CohortAdjustmentReport {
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
	return &CohortAdjustmentReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CohortAdjustmentCoordinator moves cohort adjustments through their life cycle and keeps a journal of what
// it did.
type CohortAdjustmentCoordinator struct {
	Store     CohortAdjustmentStore
	Validator *CohortAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CohortAdjustmentCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortAdjustmentCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort adjustment %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortAdjustmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CohortAdjustmentCoordinator) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort adjustment %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortAdjustmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CohortAdjustmentCoordinator) Audit(cutoff int) int {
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

func NewCohortAdjustmentCoordinator(store CohortAdjustmentStore, clockValue clock.Clock) *CohortAdjustmentCoordinator {
	return &CohortAdjustmentCoordinator{
		Store:     store,
		Validator: DefaultCohortAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeCohortAdjustmentCode puts a cohort adjustment code in its canonical CA- form.
func NormalizeCohortAdjustmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CA-") {
		return clean
	}
	return fmt.Sprintf("CA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CohortAdjustmentBudgetFit counts how many amounts fit in a budget of 97403.0, in order.
func CohortAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97403.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyCohortAdjustment names the band a cohort adjustment score falls in.
func ClassifyCohortAdjustment(score float64) string {
	if score < 14.3 {
		return "critical"
	}
	if score < 65.0 {
		return "watch"
	}
	if score < 98.3 {
		return "minimal"
	}
	return "medium"
}
