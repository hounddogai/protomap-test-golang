package request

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ClearanceScoreStatus where a clearance score is in its life cycle.
type ClearanceScoreStatus string

const (
	ClearanceScoreStatusIdle     ClearanceScoreStatus = "idle"
	ClearanceScoreStatusWarming  ClearanceScoreStatus = "warming"
	ClearanceScoreStatusReady    ClearanceScoreStatus = "ready"
	ClearanceScoreStatusDraining ClearanceScoreStatus = "draining"
	ClearanceScoreStatusStopped  ClearanceScoreStatus = "stopped"
)

// ClearanceScore is a clearance score. Its code is unique within a tenant.
type ClearanceScore struct {
	Code        string
	Title       string
	Description string
	Country     string
	Checksum    string
	Notes       string
	ListPrice   float64
	Approved    bool
	Active      bool
	Status      ClearanceScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ClearanceScore) IsTerminal() bool {
	switch c.Status {
	case ClearanceScoreStatusStopped:
		return true
	}
	return false
}

func (c *ClearanceScore) CanMoveTo(next ClearanceScoreStatus) bool {
	switch c.Status {
	case ClearanceScoreStatusIdle:
		return next == ClearanceScoreStatusWarming
	case ClearanceScoreStatusWarming:
		return next == ClearanceScoreStatusReady
	case ClearanceScoreStatusReady:
		return next == ClearanceScoreStatusDraining || next == ClearanceScoreStatusStopped
	case ClearanceScoreStatusDraining:
		switch next {
		case ClearanceScoreStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *ClearanceScore) MoveTo(next ClearanceScoreStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("clearance score %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *ClearanceScore) Label() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Title)
}

func (c *ClearanceScore) MeasuredValue() float64 {
	return c.ListPrice
}

func (c *ClearanceScore) Copy() *ClearanceScore {
	return &ClearanceScore{
		Code:        c.Code,
		Title:       c.Title,
		Description: c.Description,
		Country:     c.Country,
		Checksum:    c.Checksum,
		Notes:       c.Notes,
		ListPrice:   c.ListPrice,
		Approved:    c.Approved,
		Active:      c.Active,
		Status:      c.Status,
	}
}

func (c *ClearanceScore) GroupKey() string {
	return text.Normalize(c.Country)
}

// NewClearanceScore starts a clearance score in status idle.
func NewClearanceScore(code string, title string) *ClearanceScore {
	return &ClearanceScore{
		Code:        code,
		Title:       title,
		Description: "",
		Country:     "",
		Checksum:    "",
		Notes:       "",
		ListPrice:   0.0,
		Approved:    false,
		Active:      false,
		Status:      ClearanceScoreStatusIdle,
	}
}

// ClearanceScoreRule is a rule a clearance score must pass. Check returns its problems, or none.
type ClearanceScoreRule interface {
	Check(item *ClearanceScore) []string
}

type ClearanceScoreDescriptionLengthRule struct {
	MaxLength int
}

var _ ClearanceScoreRule = (*ClearanceScoreDescriptionLengthRule)(nil)

func (c *ClearanceScoreDescriptionLengthRule) Check(item *ClearanceScore) []string {
	size := len(item.Description)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceScoreTitleLengthRule struct {
	MaxLength int
}

var _ ClearanceScoreRule = (*ClearanceScoreTitleLengthRule)(nil)

func (c *ClearanceScoreTitleLengthRule) Check(item *ClearanceScore) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ClearanceScoreRequiredCountryRule struct {
	Message string
}

var _ ClearanceScoreRule = (*ClearanceScoreRequiredCountryRule)(nil)

func (c *ClearanceScoreRequiredCountryRule) Check(item *ClearanceScore) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ClearanceScoreAllowedDescriptionRule struct {
	Allowed []string
}

var _ ClearanceScoreRule = (*ClearanceScoreAllowedDescriptionRule)(nil)

func (c *ClearanceScoreAllowedDescriptionRule) Check(item *ClearanceScore) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Description)) {
		return []string{fmt.Sprintf("description %v is above maximum", item.Description)}
	}
	return []string{}
}

// ClearanceScoreValidator runs every rule of a clearance score.
type ClearanceScoreValidator struct {
	Rules []ClearanceScoreRule
}

func (c *ClearanceScoreValidator) Validate(item *ClearanceScore) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *ClearanceScoreValidator) RequireValid(item *ClearanceScore) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ClearanceScoreValidator) ValidateAll(items []*ClearanceScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultClearanceScoreValidator() *ClearanceScoreValidator {
	return &ClearanceScoreValidator{
		Rules: []ClearanceScoreRule{
			&ClearanceScoreDescriptionLengthRule{MaxLength: 80},
			&ClearanceScoreTitleLengthRule{MaxLength: 120},
			&ClearanceScoreRequiredCountryRule{Message: "clearance score needs a value"},
			&ClearanceScoreAllowedDescriptionRule{Allowed: []string{"tiered"}},
		},
	}
}

// ClearanceScoreStore keeps clearance scores by code.
type ClearanceScoreStore interface {
	Find(code string) (*ClearanceScore, bool)
	Save(item *ClearanceScore)
	Remove(code string) bool
	List() []*ClearanceScore
}

// MemoryClearanceScoreStore keeps records in memory, in the order they were first saved.
type MemoryClearanceScoreStore struct {
	Items map[string]*ClearanceScore
	Order []string
}

var _ ClearanceScoreStore = (*MemoryClearanceScoreStore)(nil)

func (m *MemoryClearanceScoreStore) Find(code string) (*ClearanceScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryClearanceScoreStore) Save(item *ClearanceScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryClearanceScoreStore) Remove(code string) bool {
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

func (m *MemoryClearanceScoreStore) List() []*ClearanceScore {
	out := []*ClearanceScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryClearanceScoreStore() ClearanceScoreStore {
	return &MemoryClearanceScoreStore{Items: map[string]*ClearanceScore{}, Order: []string{}}
}

// CachedClearanceScoreStore serves reads from a short-lived cache in front of another store.
type CachedClearanceScoreStore struct {
	Inner  ClearanceScoreStore
	Cache  *cache.TTLCache[*ClearanceScore]
	Hits   int
	Misses int
}

var _ ClearanceScoreStore = (*CachedClearanceScoreStore)(nil)

func (c *CachedClearanceScoreStore) Find(code string) (*ClearanceScore, bool) {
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

func (c *CachedClearanceScoreStore) Save(item *ClearanceScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedClearanceScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedClearanceScoreStore) List() []*ClearanceScore {
	return c.Inner.List()
}

func NewCachedClearanceScoreStore(inner ClearanceScoreStore, ttl int, clockValue clock.Clock) ClearanceScoreStore {
	return &CachedClearanceScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ClearanceScore](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ClearanceScoreQuery selects clearance scores. Empty fields match all.
type ClearanceScoreQuery struct {
	Country      string
	MinListPrice float64
	Statuses     []string
	Limit        int
}

func (c *ClearanceScoreQuery) Matches(item *ClearanceScore) bool {
	if c.Country != "" && text.Normalize(item.Country) != text.Normalize(c.Country) {
		return false
	}
	if item.ListPrice < c.MinListPrice {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ClearanceScoreQuery) Apply(items []*ClearanceScore) []*ClearanceScore {
	matched := collections.Filter(items, func(candidate *ClearanceScore) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindClearanceScores(store ClearanceScoreStore, query *ClearanceScoreQuery) []*ClearanceScore {
	return query.Apply(store.List())
}

// ClearanceScoreView how screens and exports show a clearance score.
type ClearanceScoreView struct {
	Code         string
	Title        string
	Description  string
	Country      string
	Checksum     string
	Notes        string
	ListPrice    string
	ApprovedText string
	ActiveText   string
	StatusLabel  string
}

func ToClearanceScoreView(item *ClearanceScore) *ClearanceScoreView {
	return &ClearanceScoreView{
		Code:         text.Truncate(item.Code, 120),
		Title:        item.Title,
		Description:  text.Truncate(item.Description, 80),
		Country:      item.Country,
		Checksum:     text.Truncate(item.Checksum, 120),
		Notes:        item.Notes,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToClearanceScoreViews(items []*ClearanceScore) []*ClearanceScoreView {
	views := []*ClearanceScoreView{}
	for _, item := range items {
		views = append(views, ToClearanceScoreView(item))
	}
	return views
}

func SumClearanceScoreView(view *ClearanceScoreView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	return parsedListPrice, nil
}

// ClearanceScoreReport totals of clearance scores by country.
type ClearanceScoreReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ClearanceScoreReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ClearanceScoreReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"country", "count", "total", "share"})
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

func BuildClearanceScoreReport(title string, items []*ClearanceScore, clockValue clock.Clock) *ClearanceScoreReport {
	groups := collections.GroupBy(items, func(entry *ClearanceScore) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ClearanceScore) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &ClearanceScoreReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ClearanceScoreService moves clearance scores through their life cycle and keeps a journal of what it did.
type ClearanceScoreService struct {
	Store     ClearanceScoreStore
	Validator *ClearanceScoreValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *ClearanceScoreService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ClearanceScoreService) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance score %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ClearanceScoreStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (c *ClearanceScoreService) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("clearance score %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ClearanceScoreStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (c *ClearanceScoreService) Sweep(cutoff int) int {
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

func NewClearanceScoreService(store ClearanceScoreStore, clockValue clock.Clock) *ClearanceScoreService {
	return &ClearanceScoreService{
		Store:     store,
		Validator: DefaultClearanceScoreValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeClearanceScoreLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ClearanceScoreBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClearanceScoreBudgetFit counts how many amounts fit in a budget of 40957.0, in order.
func ClearanceScoreBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 40957.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeClearanceScore runs the default retry policy against a probe that succeeds late.
func ProbeClearanceScore() int {
	policy := retry.DefaultPolicy("clearance-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
