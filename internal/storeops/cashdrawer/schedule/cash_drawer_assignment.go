package schedule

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

// CashDrawerAssignmentStatus where a cash drawer assignment is in its life cycle.
type CashDrawerAssignmentStatus string

const (
	CashDrawerAssignmentStatusOpen     CashDrawerAssignmentStatus = "open"
	CashDrawerAssignmentStatusInReview CashDrawerAssignmentStatus = "in_review"
	CashDrawerAssignmentStatusResolved CashDrawerAssignmentStatus = "resolved"
	CashDrawerAssignmentStatusReopened CashDrawerAssignmentStatus = "reopened"
	CashDrawerAssignmentStatusArchived CashDrawerAssignmentStatus = "archived"
)

// CashDrawerAssignment is one cash drawer assignment, with what the planners need to act on it.
type CashDrawerAssignment struct {
	Code        string
	Label       string
	Unit        string
	Title       string
	Retries     int
	Region      string
	Phone       string
	Description string
	Cost        float64
	Status      CashDrawerAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerAssignment) IsTerminal() bool {
	switch c.Status {
	case CashDrawerAssignmentStatusArchived:
		return true
	}
	return false
}

func (c *CashDrawerAssignment) CanMoveTo(next CashDrawerAssignmentStatus) bool {
	switch c.Status {
	case CashDrawerAssignmentStatusOpen:
		return next == CashDrawerAssignmentStatusResolved
	case CashDrawerAssignmentStatusInReview:
		return next == CashDrawerAssignmentStatusReopened
	case CashDrawerAssignmentStatusResolved:
		return next == CashDrawerAssignmentStatusReopened || next == CashDrawerAssignmentStatusArchived
	case CashDrawerAssignmentStatusReopened:
		return next == CashDrawerAssignmentStatusArchived
	}
	return false
}

func (c *CashDrawerAssignment) MoveTo(next CashDrawerAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Label)
}

func (c *CashDrawerAssignment) WeightedValue() float64 {
	return math.Round(float64(c.Retries)*c.Cost*100) / 100
}

func (c *CashDrawerAssignment) Copy() *CashDrawerAssignment {
	return &CashDrawerAssignment{
		Code:        c.Code,
		Label:       c.Label,
		Unit:        c.Unit,
		Title:       c.Title,
		Retries:     c.Retries,
		Region:      c.Region,
		Phone:       c.Phone,
		Description: c.Description,
		Cost:        c.Cost,
		Status:      c.Status,
	}
}

func (c *CashDrawerAssignment) GroupKey() string {
	return text.Normalize(c.Unit)
}

// NewCashDrawerAssignment starts a cash drawer assignment in status open.
func NewCashDrawerAssignment(code string, label string) *CashDrawerAssignment {
	return &CashDrawerAssignment{
		Code:        code,
		Label:       label,
		Unit:        "",
		Title:       "",
		Retries:     0,
		Region:      "",
		Phone:       "",
		Description: "",
		Cost:        0.0,
		Status:      CashDrawerAssignmentStatusOpen,
	}
}

// CashDrawerAssignmentRule is a rule a cash drawer assignment must pass. Check returns its problems, or none.
type CashDrawerAssignmentRule interface {
	Check(item *CashDrawerAssignment) []string
}

type CashDrawerAssignmentUnitLengthRule struct {
	MaxLength int
}

var _ CashDrawerAssignmentRule = (*CashDrawerAssignmentUnitLengthRule)(nil)

func (c *CashDrawerAssignmentUnitLengthRule) Check(item *CashDrawerAssignment) []string {
	size := len(item.Unit)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerAssignmentCostRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerAssignmentRule = (*CashDrawerAssignmentCostRangeRule)(nil)

func (c *CashDrawerAssignmentCostRangeRule) Check(item *CashDrawerAssignment) []string {
	value := item.Cost
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerAssignmentCodePrefixRule struct {
	Prefix string
}

var _ CashDrawerAssignmentRule = (*CashDrawerAssignmentCodePrefixRule)(nil)

func (c *CashDrawerAssignmentCodePrefixRule) Check(item *CashDrawerAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CashDrawerAssignmentRetriesRangeRule struct {
	Min int
	Max int
}

var _ CashDrawerAssignmentRule = (*CashDrawerAssignmentRetriesRangeRule)(nil)

func (c *CashDrawerAssignmentRetriesRangeRule) Check(item *CashDrawerAssignment) []string {
	value := item.Retries
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, c.Max))
	}
	return problems
}

type CashDrawerAssignmentAllowedTitleRule struct {
	Allowed []string
}

var _ CashDrawerAssignmentRule = (*CashDrawerAssignmentAllowedTitleRule)(nil)

func (c *CashDrawerAssignmentAllowedTitleRule) Check(item *CashDrawerAssignment) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is not allowed", item.Title)}
	}
	return []string{}
}

type CashDrawerAssignmentTitleLengthRule struct {
	MaxLength int
}

var _ CashDrawerAssignmentRule = (*CashDrawerAssignmentTitleLengthRule)(nil)

func (c *CashDrawerAssignmentTitleLengthRule) Check(item *CashDrawerAssignment) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerAssignmentValidator runs every rule of a cash drawer assignment.
type CashDrawerAssignmentValidator struct {
	Rules []CashDrawerAssignmentRule
}

func (c *CashDrawerAssignmentValidator) Validate(item *CashDrawerAssignment) []string {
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

func (c *CashDrawerAssignmentValidator) RequireValid(item *CashDrawerAssignment) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerAssignmentValidator) ValidateAll(items []*CashDrawerAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerAssignmentValidator() *CashDrawerAssignmentValidator {
	return &CashDrawerAssignmentValidator{
		Rules: []CashDrawerAssignmentRule{
			&CashDrawerAssignmentUnitLengthRule{MaxLength: 16},
			&CashDrawerAssignmentCostRangeRule{Min: 6.4, Max: 1931.7},
			&CashDrawerAssignmentCodePrefixRule{Prefix: "OPS"},
			&CashDrawerAssignmentRetriesRangeRule{Min: 64, Max: 64},
			&CashDrawerAssignmentAllowedTitleRule{Allowed: []string{}},
			&CashDrawerAssignmentTitleLengthRule{MaxLength: 255},
		},
	}
}

// CashDrawerAssignmentStore keeps cash drawer assignments by code.
type CashDrawerAssignmentStore interface {
	Find(code string) (*CashDrawerAssignment, bool)
	Save(item *CashDrawerAssignment)
	Remove(code string) bool
	List() []*CashDrawerAssignment
}

// MemoryCashDrawerAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerAssignmentStore struct {
	Items map[string]*CashDrawerAssignment
	Order []string
}

var _ CashDrawerAssignmentStore = (*MemoryCashDrawerAssignmentStore)(nil)

func (m *MemoryCashDrawerAssignmentStore) Find(code string) (*CashDrawerAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerAssignmentStore) Save(item *CashDrawerAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerAssignmentStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerAssignmentStore) List() []*CashDrawerAssignment {
	out := []*CashDrawerAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerAssignmentStore() CashDrawerAssignmentStore {
	return &MemoryCashDrawerAssignmentStore{Items: map[string]*CashDrawerAssignment{}, Order: []string{}}
}

// CachedCashDrawerAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerAssignmentStore struct {
	Inner  CashDrawerAssignmentStore
	Cache  *cache.TTLCache[*CashDrawerAssignment]
	Hits   int
	Misses int
}

var _ CashDrawerAssignmentStore = (*CachedCashDrawerAssignmentStore)(nil)

func (c *CachedCashDrawerAssignmentStore) Find(code string) (*CashDrawerAssignment, bool) {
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

func (c *CachedCashDrawerAssignmentStore) Save(item *CashDrawerAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerAssignmentStore) List() []*CashDrawerAssignment {
	return c.Inner.List()
}

func NewCachedCashDrawerAssignmentStore(inner CashDrawerAssignmentStore, ttl int, clockValue clock.Clock) CashDrawerAssignmentStore {
	return &CachedCashDrawerAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerAssignment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerAssignmentQuery selects cash drawer assignments. Empty fields match all.
type CashDrawerAssignmentQuery struct {
	Unit     string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *CashDrawerAssignmentQuery) Matches(item *CashDrawerAssignment) bool {
	if c.Unit != "" && text.Normalize(item.Unit) != text.Normalize(c.Unit) {
		return false
	}
	if item.Cost < c.MinCost {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerAssignmentQuery) Apply(items []*CashDrawerAssignment) []*CashDrawerAssignment {
	matched := collections.Filter(items, func(candidate *CashDrawerAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerAssignments(store CashDrawerAssignmentStore, query *CashDrawerAssignmentQuery) []*CashDrawerAssignment {
	return query.Apply(store.List())
}

// CashDrawerAssignmentView how screens and exports show a cash drawer assignment.
type CashDrawerAssignmentView struct {
	Code        string
	Label       string
	Unit        string
	Title       string
	Retries     string
	Region      string
	Phone       string
	Description string
	Cost        string
	StatusLabel string
}

func ToCashDrawerAssignmentView(item *CashDrawerAssignment) *CashDrawerAssignmentView {
	return &CashDrawerAssignmentView{
		Code:        item.Code,
		Label:       item.Label,
		Unit:        item.Unit,
		Title:       text.Truncate(item.Title, 64),
		Retries:     strconv.Itoa(item.Retries),
		Region:      item.Region,
		Phone:       text.Truncate(item.Phone, 80),
		Description: item.Description,
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerAssignmentViews(items []*CashDrawerAssignment) []*CashDrawerAssignmentView {
	views := []*CashDrawerAssignmentView{}
	for _, item := range items {
		views = append(views, ToCashDrawerAssignmentView(item))
	}
	return views
}

func SumCashDrawerAssignmentView(view *CashDrawerAssignmentView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedRetries) + parsedCost, nil
}

// CashDrawerAssignmentReport totals of cash drawer assignments by unit.
type CashDrawerAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerAssignmentReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"unit", "count", "total", "share"})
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

func BuildCashDrawerAssignmentReport(title string, items []*CashDrawerAssignment, clockValue clock.Clock) *CashDrawerAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &CashDrawerAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyCashDrawerAssignment names the band a cash drawer assignment score falls in.
func ClassifyCashDrawerAssignment(score float64) string {
	if score < 32.1 {
		return "critical"
	}
	if score < 67.1 {
		return "minimal"
	}
	if score < 77.1 {
		return "watch"
	}
	return "high"
}

// NormalizeCashDrawerAssignmentCode puts a cash drawer assignment code in its canonical CDA- form.
func NormalizeCashDrawerAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDA-") {
		return clean
	}
	return fmt.Sprintf("CDA-%v", strings.ReplaceAll(clean, " ", "-"))
}
