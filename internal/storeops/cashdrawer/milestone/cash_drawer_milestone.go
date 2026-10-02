// Package milestone holds the cash drawer milestone records of storeops's cash drawer work, and the rules,
// stores, and calculations around them.
package milestone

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

// CashDrawerMilestoneStatus where a cash drawer milestone is in its life cycle.
type CashDrawerMilestoneStatus string

const (
	CashDrawerMilestoneStatusOpen     CashDrawerMilestoneStatus = "open"
	CashDrawerMilestoneStatusInReview CashDrawerMilestoneStatus = "in_review"
	CashDrawerMilestoneStatusResolved CashDrawerMilestoneStatus = "resolved"
	CashDrawerMilestoneStatusReopened CashDrawerMilestoneStatus = "reopened"
	CashDrawerMilestoneStatusArchived CashDrawerMilestoneStatus = "archived"
)

// CashDrawerMilestone is one cash drawer milestone, with what the planners need to act on it.
type CashDrawerMilestone struct {
	Code         string
	Name         string
	OwnerID      string
	Cost         float64
	Threshold    float64
	Notes        string
	ContactEmail string
	Status       CashDrawerMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerMilestone) IsTerminal() bool {
	switch c.Status {
	case CashDrawerMilestoneStatusArchived:
		return true
	}
	return false
}

func (c *CashDrawerMilestone) CanMoveTo(next CashDrawerMilestoneStatus) bool {
	switch c.Status {
	case CashDrawerMilestoneStatusOpen:
		switch next {
		case CashDrawerMilestoneStatusResolved:
			return true
		}
		return false
	case CashDrawerMilestoneStatusInReview:
		switch next {
		case CashDrawerMilestoneStatusResolved, CashDrawerMilestoneStatusArchived:
			return true
		}
		return false
	case CashDrawerMilestoneStatusResolved:
		switch next {
		case CashDrawerMilestoneStatusArchived:
			return true
		}
		return false
	case CashDrawerMilestoneStatusReopened:
		return next == CashDrawerMilestoneStatusArchived
	}
	return false
}

func (c *CashDrawerMilestone) MoveTo(next CashDrawerMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CashDrawerMilestone) WeightedExposure() float64 {
	return math.Round((c.Threshold-c.Cost)*100) / 100
}

func (c *CashDrawerMilestone) Copy() *CashDrawerMilestone {
	return &CashDrawerMilestone{
		Code:         c.Code,
		Name:         c.Name,
		OwnerID:      c.OwnerID,
		Cost:         c.Cost,
		Threshold:    c.Threshold,
		Notes:        c.Notes,
		ContactEmail: c.ContactEmail,
		Status:       c.Status,
	}
}

func (c *CashDrawerMilestone) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewCashDrawerMilestone starts a cash drawer milestone in status open.
func NewCashDrawerMilestone(code string, name string) *CashDrawerMilestone {
	return &CashDrawerMilestone{
		Code:         code,
		Name:         name,
		OwnerID:      "",
		Cost:         0.0,
		Threshold:    0.0,
		Notes:        "",
		ContactEmail: "",
		Status:       CashDrawerMilestoneStatusOpen,
	}
}

// CashDrawerMilestoneRule is a rule a cash drawer milestone must pass. Check returns its problems, or none.
type CashDrawerMilestoneRule interface {
	Check(item *CashDrawerMilestone) []string
}

type CashDrawerMilestoneRequiredCodeRule struct {
	Message string
}

var _ CashDrawerMilestoneRule = (*CashDrawerMilestoneRequiredCodeRule)(nil)

func (c *CashDrawerMilestoneRequiredCodeRule) Check(item *CashDrawerMilestone) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerMilestoneNotesLengthRule struct {
	MaxLength int
}

var _ CashDrawerMilestoneRule = (*CashDrawerMilestoneNotesLengthRule)(nil)

func (c *CashDrawerMilestoneNotesLengthRule) Check(item *CashDrawerMilestone) []string {
	size := len(item.Notes)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerMilestoneCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerMilestoneRule = (*CashDrawerMilestoneCodePrefixRule)(nil)

func (c *CashDrawerMilestoneCodePrefixRule) Check(item *CashDrawerMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerMilestoneRequiredOwnerIDRule struct {
	Message string
}

var _ CashDrawerMilestoneRule = (*CashDrawerMilestoneRequiredOwnerIDRule)(nil)

func (c *CashDrawerMilestoneRequiredOwnerIDRule) Check(item *CashDrawerMilestone) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerMilestoneThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerMilestoneRule = (*CashDrawerMilestoneThresholdRangeRule)(nil)

func (c *CashDrawerMilestoneThresholdRangeRule) Check(item *CashDrawerMilestone) []string {
	value := item.Threshold
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerMilestoneNameLengthRule struct {
	MaxLength int
}

var _ CashDrawerMilestoneRule = (*CashDrawerMilestoneNameLengthRule)(nil)

func (c *CashDrawerMilestoneNameLengthRule) Check(item *CashDrawerMilestone) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerMilestoneValidator runs every rule of a cash drawer milestone.
type CashDrawerMilestoneValidator struct {
	Rules []CashDrawerMilestoneRule
}

func (c *CashDrawerMilestoneValidator) Validate(item *CashDrawerMilestone) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CashDrawerMilestoneValidator) RequireValid(item *CashDrawerMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerMilestoneValidator) ValidateAll(items []*CashDrawerMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerMilestoneValidator() *CashDrawerMilestoneValidator {
	return &CashDrawerMilestoneValidator{
		Rules: []CashDrawerMilestoneRule{
			&CashDrawerMilestoneRequiredCodeRule{Message: "cash drawer milestone needs this field"},
			&CashDrawerMilestoneNotesLengthRule{MaxLength: 86400},
			&CashDrawerMilestoneCodePrefixRule{Prefix: "ACM"},
			&CashDrawerMilestoneRequiredOwnerIDRule{Message: "cash drawer milestone needs a value"},
			&CashDrawerMilestoneThresholdRangeRule{Min: 6.3, Max: 1585.6},
			&CashDrawerMilestoneNameLengthRule{MaxLength: 16},
		},
	}
}

// CashDrawerMilestoneStore keeps cash drawer milestones by code.
type CashDrawerMilestoneStore interface {
	Find(code string) (*CashDrawerMilestone, bool)
	Save(item *CashDrawerMilestone)
	Remove(code string) bool
	List() []*CashDrawerMilestone
}

// MemoryCashDrawerMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerMilestoneStore struct {
	Items map[string]*CashDrawerMilestone
	Order []string
}

var _ CashDrawerMilestoneStore = (*MemoryCashDrawerMilestoneStore)(nil)

func (m *MemoryCashDrawerMilestoneStore) Find(code string) (*CashDrawerMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerMilestoneStore) Save(item *CashDrawerMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerMilestoneStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerMilestoneStore) List() []*CashDrawerMilestone {
	out := []*CashDrawerMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerMilestoneStore() CashDrawerMilestoneStore {
	return &MemoryCashDrawerMilestoneStore{Items: map[string]*CashDrawerMilestone{}, Order: []string{}}
}

// CachedCashDrawerMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerMilestoneStore struct {
	Inner  CashDrawerMilestoneStore
	Cache  *cache.TTLCache[*CashDrawerMilestone]
	Hits   int
	Misses int
}

var _ CashDrawerMilestoneStore = (*CachedCashDrawerMilestoneStore)(nil)

func (c *CachedCashDrawerMilestoneStore) Find(code string) (*CashDrawerMilestone, bool) {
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

func (c *CachedCashDrawerMilestoneStore) Save(item *CashDrawerMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerMilestoneStore) List() []*CashDrawerMilestone {
	return c.Inner.List()
}

func NewCachedCashDrawerMilestoneStore(inner CashDrawerMilestoneStore, ttl int, clockValue clock.Clock) CashDrawerMilestoneStore {
	return &CachedCashDrawerMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerMilestoneQuery selects cash drawer milestones. Empty fields match all.
type CashDrawerMilestoneQuery struct {
	Name         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (c *CashDrawerMilestoneQuery) Matches(item *CashDrawerMilestone) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.Threshold < c.MinThreshold {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerMilestoneQuery) Apply(items []*CashDrawerMilestone) []*CashDrawerMilestone {
	matched := collections.Filter(items, func(candidate *CashDrawerMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerMilestones(store CashDrawerMilestoneStore, query *CashDrawerMilestoneQuery) []*CashDrawerMilestone {
	return query.Apply(store.List())
}

// CashDrawerMilestoneView how screens and exports show a cash drawer milestone.
type CashDrawerMilestoneView struct {
	CodeText      string
	Name          string
	OwnerID       string
	CostText      string
	ThresholdText string
	Notes         string
	ContactEmail  string
	StatusLabel   string
}

func ToCashDrawerMilestoneView(item *CashDrawerMilestone) *CashDrawerMilestoneView {
	return &CashDrawerMilestoneView{
		CodeText:      item.Code,
		Name:          text.Truncate(item.Name, 120),
		OwnerID:       item.OwnerID,
		CostText:      strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Notes:         text.Truncate(item.Notes, 80),
		ContactEmail:  item.ContactEmail,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerMilestoneViews(items []*CashDrawerMilestone) []*CashDrawerMilestoneView {
	views := []*CashDrawerMilestoneView{}
	for _, item := range items {
		views = append(views, ToCashDrawerMilestoneView(item))
	}
	return views
}

func SumCashDrawerMilestoneView(view *CashDrawerMilestoneView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedCost + parsedThreshold, nil
}

// CashDrawerMilestoneReport totals of cash drawer milestones by name.
type CashDrawerMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerMilestoneReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildCashDrawerMilestoneReport(title string, items []*CashDrawerMilestone, clockValue clock.Clock) *CashDrawerMilestoneReport {
	groups := collections.GroupBy(items, func(entry *CashDrawerMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CashDrawerMilestone) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &CashDrawerMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CashDrawerMilestoneDesk moves cash drawer milestones through their life cycle and keeps a journal of what
// it did.
type CashDrawerMilestoneDesk struct {
	Store     CashDrawerMilestoneStore
	Validator *CashDrawerMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CashDrawerMilestoneDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerMilestoneDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer milestone %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerMilestoneStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (c *CashDrawerMilestoneDesk) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer milestone %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerMilestoneStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (c *CashDrawerMilestoneDesk) Scan(cutoff int) int {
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

func NewCashDrawerMilestoneDesk(store CashDrawerMilestoneStore, clockValue clock.Clock) *CashDrawerMilestoneDesk {
	return &CashDrawerMilestoneDesk{
		Store:     store,
		Validator: DefaultCashDrawerMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func CashDrawerMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

func CashDrawerMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func CashDrawerMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.42
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
