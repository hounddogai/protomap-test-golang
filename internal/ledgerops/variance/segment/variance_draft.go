package segment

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

// VarianceDraftStatus where a variance draft is in its life cycle.
type VarianceDraftStatus string

const (
	VarianceDraftStatusPlanned    VarianceDraftStatus = "planned"
	VarianceDraftStatusScheduled  VarianceDraftStatus = "scheduled"
	VarianceDraftStatusInProgress VarianceDraftStatus = "in_progress"
	VarianceDraftStatusCompleted  VarianceDraftStatus = "completed"
	VarianceDraftStatusCancelled  VarianceDraftStatus = "cancelled"
)

// VarianceDraft is a variance draft. Its code is unique within a tenant.
type VarianceDraft struct {
	Code         string
	Name         string
	Category     string
	OwnerID      string
	Reviewer     string
	ListPrice    float64
	SKU          string
	Ratio        float64
	Discount     float64
	DiscountRate float64
	PackSize     int
	Status       VarianceDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceDraft) IsTerminal() bool {
	switch v.Status {
	case VarianceDraftStatusCancelled:
		return true
	}
	return false
}

func (v *VarianceDraft) CanMoveTo(next VarianceDraftStatus) bool {
	switch v.Status {
	case VarianceDraftStatusPlanned:
		return next == VarianceDraftStatusScheduled || next == VarianceDraftStatusCancelled
	case VarianceDraftStatusScheduled:
		switch next {
		case VarianceDraftStatusCancelled:
			return true
		}
		return false
	case VarianceDraftStatusInProgress:
		switch next {
		case VarianceDraftStatusCancelled:
			return true
		}
		return false
	case VarianceDraftStatusCompleted:
		switch next {
		case VarianceDraftStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceDraft) MoveTo(next VarianceDraftStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance draft %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceDraft) Label() string {
	return fmt.Sprintf("%v (%v)", v.Code, v.Name)
}

func (v *VarianceDraft) WeightedExposure() float64 {
	return math.Round(v.DiscountRate*float64(v.PackSize)*100) / 100
}

func (v *VarianceDraft) Copy() *VarianceDraft {
	return &VarianceDraft{
		Code:         v.Code,
		Name:         v.Name,
		Category:     v.Category,
		OwnerID:      v.OwnerID,
		Reviewer:     v.Reviewer,
		ListPrice:    v.ListPrice,
		SKU:          v.SKU,
		Ratio:        v.Ratio,
		Discount:     v.Discount,
		DiscountRate: v.DiscountRate,
		PackSize:     v.PackSize,
		Status:       v.Status,
	}
}

func (v *VarianceDraft) GroupKey() string {
	return text.Normalize(v.Category)
}

// NewVarianceDraft starts a variance draft in status planned.
func NewVarianceDraft(code string, name string) *VarianceDraft {
	return &VarianceDraft{
		Code:         code,
		Name:         name,
		Category:     "",
		OwnerID:      "",
		Reviewer:     "",
		ListPrice:    0.0,
		SKU:          "",
		Ratio:        0.0,
		Discount:     0.0,
		DiscountRate: 0.0,
		PackSize:     0,
		Status:       VarianceDraftStatusPlanned,
	}
}

// VarianceDraftRule is a rule a variance draft must pass. Check returns its problems, or none.
type VarianceDraftRule interface {
	Check(item *VarianceDraft) []string
}

type VarianceDraftDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceDraftRule = (*VarianceDraftDiscountRangeRule)(nil)

func (v *VarianceDraftDiscountRangeRule) Check(item *VarianceDraft) []string {
	value := item.Discount
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceDraftRatioRangeRule struct {
	Min float64
	Max float64
}

var _ VarianceDraftRule = (*VarianceDraftRatioRangeRule)(nil)

func (v *VarianceDraftRatioRangeRule) Check(item *VarianceDraft) []string {
	value := item.Ratio
	problems := []string{}
	if value < v.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, v.Min))
	}
	if value > v.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, v.Max))
	}
	return problems
}

type VarianceDraftAllowedCodeRule struct {
	Allowed []string
}

var _ VarianceDraftRule = (*VarianceDraftAllowedCodeRule)(nil)

func (v *VarianceDraftAllowedCodeRule) Check(item *VarianceDraft) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// VarianceDraftValidator runs every rule of a variance draft.
type VarianceDraftValidator struct {
	Rules []VarianceDraftRule
}

func (v *VarianceDraftValidator) Validate(item *VarianceDraft) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceDraftValidator) RequireValid(item *VarianceDraft) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceDraftValidator) ValidateAll(items []*VarianceDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceDraftValidator() *VarianceDraftValidator {
	return &VarianceDraftValidator{
		Rules: []VarianceDraftRule{
			&VarianceDraftDiscountRangeRule{Min: 8.6, Max: 3348.0},
			&VarianceDraftRatioRangeRule{Min: 3.1, Max: 3857.1},
			&VarianceDraftAllowedCodeRule{Allowed: []string{"legacy"}},
		},
	}
}

// VarianceDraftStore keeps variance drafts by code.
type VarianceDraftStore interface {
	Find(code string) (*VarianceDraft, bool)
	Save(item *VarianceDraft)
	Remove(code string) bool
	List() []*VarianceDraft
}

// MemoryVarianceDraftStore keeps records in memory, in the order they were first saved.
type MemoryVarianceDraftStore struct {
	Items map[string]*VarianceDraft
	Order []string
}

var _ VarianceDraftStore = (*MemoryVarianceDraftStore)(nil)

func (m *MemoryVarianceDraftStore) Find(code string) (*VarianceDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceDraftStore) Save(item *VarianceDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceDraftStore) Remove(code string) bool {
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

func (m *MemoryVarianceDraftStore) List() []*VarianceDraft {
	out := []*VarianceDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceDraftStore() VarianceDraftStore {
	return &MemoryVarianceDraftStore{Items: map[string]*VarianceDraft{}, Order: []string{}}
}

// CachedVarianceDraftStore serves reads from a short-lived cache in front of another store.
type CachedVarianceDraftStore struct {
	Inner  VarianceDraftStore
	Cache  *cache.TTLCache[*VarianceDraft]
	Hits   int
	Misses int
}

var _ VarianceDraftStore = (*CachedVarianceDraftStore)(nil)

func (c *CachedVarianceDraftStore) Find(code string) (*VarianceDraft, bool) {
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

func (c *CachedVarianceDraftStore) Save(item *VarianceDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceDraftStore) List() []*VarianceDraft {
	return c.Inner.List()
}

func NewCachedVarianceDraftStore(inner VarianceDraftStore, ttl int, clockValue clock.Clock) VarianceDraftStore {
	return &CachedVarianceDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceDraft](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceDraftQuery selects variance drafts. Empty fields match all.
type VarianceDraftQuery struct {
	Category        string
	MinDiscountRate float64
	Statuses        []string
	Limit           int
}

func (v *VarianceDraftQuery) Matches(item *VarianceDraft) bool {
	if v.Category != "" && text.Normalize(item.Category) != text.Normalize(v.Category) {
		return false
	}
	if item.DiscountRate < v.MinDiscountRate {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceDraftQuery) Apply(items []*VarianceDraft) []*VarianceDraft {
	matched := collections.Filter(items, func(candidate *VarianceDraft) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceDrafts(store VarianceDraftStore, query *VarianceDraftQuery) []*VarianceDraft {
	return query.Apply(store.List())
}

// VarianceDraftView how screens and exports show a variance draft.
type VarianceDraftView struct {
	Code         string
	Name         string
	Category     string
	OwnerIDText  string
	Reviewer     string
	ListPrice    string
	SKU          string
	Ratio        string
	Discount     string
	DiscountRate string
	PackSize     string
	StatusLabel  string
}

func ToVarianceDraftView(item *VarianceDraft) *VarianceDraftView {
	return &VarianceDraftView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		Category:     item.Category,
		OwnerIDText:  item.OwnerID,
		Reviewer:     item.Reviewer,
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		SKU:          item.SKU,
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		PackSize:     strconv.Itoa(item.PackSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceDraftViews(items []*VarianceDraft) []*VarianceDraftView {
	views := []*VarianceDraftView{}
	for _, item := range items {
		views = append(views, ToVarianceDraftView(item))
	}
	return views
}

func SumVarianceDraftView(view *VarianceDraftView) (float64, error) {
	parsedListPrice, err := strconv.ParseFloat(view.ListPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse list price: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedListPrice + parsedRatio + parsedDiscount, nil
}

// VarianceDraftReport totals of variance drafts by category.
type VarianceDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (v *VarianceDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(v.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return v.Totals[key] })
	return collections.Take(ranked, count)
}

func (v *VarianceDraftReport) Render() string {
	tableValue := table.NewTable(v.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(v.Totals)) {
		total := v.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(v.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildVarianceDraftReport(title string, items []*VarianceDraft, clockValue clock.Clock) *VarianceDraftReport {
	groups := collections.GroupBy(items, func(entry *VarianceDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *VarianceDraft) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &VarianceDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func VarianceDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.48
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeVarianceDraftCode puts a variance draft code in its canonical VD- form.
func NormalizeVarianceDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VD-") {
		return clean
	}
	return fmt.Sprintf("VD-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyVarianceDraft names the band a variance draft score falls in.
func ClassifyVarianceDraft(score float64) string {
	if score < 15.5 {
		return "ok"
	}
	if score < 39.1 {
		return "watch"
	}
	if score < 42.8 {
		return "medium"
	}
	return "minimal"
}

// VarianceDraftBudgetFit counts how many amounts fit in a budget of 81028.0, in order.
func VarianceDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81028.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
