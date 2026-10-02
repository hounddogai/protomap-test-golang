package checkpoint

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingJournalGroupStatus where a rolling journal group is in its life cycle.
type RollingJournalGroupStatus string

const (
	RollingJournalGroupStatusOpen     RollingJournalGroupStatus = "open"
	RollingJournalGroupStatusInReview RollingJournalGroupStatus = "in_review"
	RollingJournalGroupStatusResolved RollingJournalGroupStatus = "resolved"
	RollingJournalGroupStatusReopened RollingJournalGroupStatus = "reopened"
	RollingJournalGroupStatusArchived RollingJournalGroupStatus = "archived"
)

// RollingJournalGroup is one rolling journal group, with what the planners need to act on it.
type RollingJournalGroup struct {
	Code         string
	Label        string
	Maximum      float64
	LeadTimeDays int
	Reviewer     string
	Currency     string
	BasketSize   int
	Ceiling      float64
	Region       string
	ExpiresAt    int
	Cost         float64
	Status       RollingJournalGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingJournalGroup) IsTerminal() bool {
	switch r.Status {
	case RollingJournalGroupStatusArchived:
		return true
	}
	return false
}

func (r *RollingJournalGroup) CanMoveTo(next RollingJournalGroupStatus) bool {
	switch r.Status {
	case RollingJournalGroupStatusOpen:
		return next == RollingJournalGroupStatusInReview
	case RollingJournalGroupStatusInReview:
		switch next {
		case RollingJournalGroupStatusReopened, RollingJournalGroupStatusArchived:
			return true
		}
		return false
	case RollingJournalGroupStatusResolved:
		return next == RollingJournalGroupStatusReopened
	case RollingJournalGroupStatusReopened:
		switch next {
		case RollingJournalGroupStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RollingJournalGroup) MoveTo(next RollingJournalGroupStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling journal group %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RollingJournalGroup) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RollingJournalGroup) AdjustedVolume() float64 {
	return math.Round((float64(r.ExpiresAt)+r.Ceiling)*100) / 100
}

func (r *RollingJournalGroup) Copy() *RollingJournalGroup {
	return &RollingJournalGroup{
		Code:         r.Code,
		Label:        r.Label,
		Maximum:      r.Maximum,
		LeadTimeDays: r.LeadTimeDays,
		Reviewer:     r.Reviewer,
		Currency:     r.Currency,
		BasketSize:   r.BasketSize,
		Ceiling:      r.Ceiling,
		Region:       r.Region,
		ExpiresAt:    r.ExpiresAt,
		Cost:         r.Cost,
		Status:       r.Status,
	}
}

func (r *RollingJournalGroup) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRollingJournalGroup starts a rolling journal group in status open.
func NewRollingJournalGroup(code string, label string) *RollingJournalGroup {
	return &RollingJournalGroup{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		LeadTimeDays: 0,
		Reviewer:     "",
		Currency:     "",
		BasketSize:   0,
		Ceiling:      0.0,
		Region:       "",
		ExpiresAt:    0,
		Cost:         0.0,
		Status:       RollingJournalGroupStatusOpen,
	}
}

// RollingJournalGroupRule is a rule a rolling journal group must pass. Check returns its problems, or none.
type RollingJournalGroupRule interface {
	Check(item *RollingJournalGroup) []string
}

type RollingJournalGroupCodePrefixRule struct {
	Prefix string
}

var _ RollingJournalGroupRule = (*RollingJournalGroupCodePrefixRule)(nil)

func (r *RollingJournalGroupCodePrefixRule) Check(item *RollingJournalGroup) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingJournalGroupLabelLengthRule struct {
	MaxLength int
}

var _ RollingJournalGroupRule = (*RollingJournalGroupLabelLengthRule)(nil)

func (r *RollingJournalGroupLabelLengthRule) Check(item *RollingJournalGroup) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingJournalGroupRequiredLabelRule struct {
	Message string
}

var _ RollingJournalGroupRule = (*RollingJournalGroupRequiredLabelRule)(nil)

func (r *RollingJournalGroupRequiredLabelRule) Check(item *RollingJournalGroup) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingJournalGroupRequiredCodeRule struct {
	Message string
}

var _ RollingJournalGroupRule = (*RollingJournalGroupRequiredCodeRule)(nil)

func (r *RollingJournalGroupRequiredCodeRule) Check(item *RollingJournalGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingJournalGroupRequiredReviewerRule struct {
	Message string
}

var _ RollingJournalGroupRule = (*RollingJournalGroupRequiredReviewerRule)(nil)

func (r *RollingJournalGroupRequiredReviewerRule) Check(item *RollingJournalGroup) []string {
	if strings.TrimSpace(item.Reviewer) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingJournalGroupValidator runs every rule of a rolling journal group.
type RollingJournalGroupValidator struct {
	Rules []RollingJournalGroupRule
}

func (r *RollingJournalGroupValidator) Validate(item *RollingJournalGroup) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingJournalGroupValidator) RequireValid(item *RollingJournalGroup) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingJournalGroupValidator) ValidateAll(items []*RollingJournalGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingJournalGroupValidator() *RollingJournalGroupValidator {
	return &RollingJournalGroupValidator{
		Rules: []RollingJournalGroupRule{
			&RollingJournalGroupCodePrefixRule{Prefix: "ACM"},
			&RollingJournalGroupLabelLengthRule{MaxLength: 86400},
			&RollingJournalGroupRequiredLabelRule{Message: "rolling journal group needs a value"},
			&RollingJournalGroupRequiredCodeRule{Message: "rolling journal group needs this field"},
			&RollingJournalGroupRequiredReviewerRule{Message: "rolling journal group needs an entry"},
		},
	}
}

// RollingJournalGroupStore keeps rolling journal groups by code.
type RollingJournalGroupStore interface {
	Find(code string) (*RollingJournalGroup, bool)
	Save(item *RollingJournalGroup)
	Remove(code string) bool
	List() []*RollingJournalGroup
}

// MemoryRollingJournalGroupStore keeps records in memory, in the order they were first saved.
type MemoryRollingJournalGroupStore struct {
	Items map[string]*RollingJournalGroup
	Order []string
}

var _ RollingJournalGroupStore = (*MemoryRollingJournalGroupStore)(nil)

func (m *MemoryRollingJournalGroupStore) Find(code string) (*RollingJournalGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingJournalGroupStore) Save(item *RollingJournalGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingJournalGroupStore) Remove(code string) bool {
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

func (m *MemoryRollingJournalGroupStore) List() []*RollingJournalGroup {
	out := []*RollingJournalGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingJournalGroupStore() RollingJournalGroupStore {
	return &MemoryRollingJournalGroupStore{Items: map[string]*RollingJournalGroup{}, Order: []string{}}
}

// CachedRollingJournalGroupStore serves reads from a short-lived cache in front of another store.
type CachedRollingJournalGroupStore struct {
	Inner  RollingJournalGroupStore
	Cache  *cache.TTLCache[*RollingJournalGroup]
	Hits   int
	Misses int
}

var _ RollingJournalGroupStore = (*CachedRollingJournalGroupStore)(nil)

func (c *CachedRollingJournalGroupStore) Find(code string) (*RollingJournalGroup, bool) {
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

func (c *CachedRollingJournalGroupStore) Save(item *RollingJournalGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingJournalGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingJournalGroupStore) List() []*RollingJournalGroup {
	return c.Inner.List()
}

func NewCachedRollingJournalGroupStore(inner RollingJournalGroupStore, ttl int, clockValue clock.Clock) RollingJournalGroupStore {
	return &CachedRollingJournalGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingJournalGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingJournalGroupQuery selects rolling journal groups. Empty fields match all.
type RollingJournalGroupQuery struct {
	Region          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (r *RollingJournalGroupQuery) Matches(item *RollingJournalGroup) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.LeadTimeDays < r.MinLeadTimeDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingJournalGroupQuery) Apply(items []*RollingJournalGroup) []*RollingJournalGroup {
	matched := collections.Filter(items, func(candidate *RollingJournalGroup) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingJournalGroups(store RollingJournalGroupStore, query *RollingJournalGroupQuery) []*RollingJournalGroup {
	return query.Apply(store.List())
}

// RollingJournalGroupView how screens and exports show a rolling journal group.
type RollingJournalGroupView struct {
	CodeText     string
	Label        string
	Maximum      string
	LeadTimeDays string
	Reviewer     string
	Currency     string
	BasketSize   string
	Ceiling      string
	Region       string
	ExpiresAt    string
	Cost         string
	StatusLabel  string
}

func ToRollingJournalGroupView(item *RollingJournalGroup) *RollingJournalGroupView {
	return &RollingJournalGroupView{
		CodeText:     text.Truncate(item.Code, 40),
		Label:        text.Truncate(item.Label, 80),
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Reviewer:     text.Truncate(item.Reviewer, 64),
		Currency:     item.Currency,
		BasketSize:   strconv.Itoa(item.BasketSize),
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Region:       item.Region,
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToRollingJournalGroupViews(items []*RollingJournalGroup) []*RollingJournalGroupView {
	views := []*RollingJournalGroupView{}
	for _, item := range items {
		views = append(views, ToRollingJournalGroupView(item))
	}
	return views
}

func SumRollingJournalGroupView(view *RollingJournalGroupView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	return parsedMaximum + float64(parsedLeadTimeDays) + float64(parsedBasketSize), nil
}

// RollingJournalGroupReport totals of rolling journal groups by region.
type RollingJournalGroupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingJournalGroupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingJournalGroupReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingJournalGroupReport(title string, items []*RollingJournalGroup, clockValue clock.Clock) *RollingJournalGroupReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedVolume()
		counts[key] += 1
	}
	return &RollingJournalGroupReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingJournalGroupBudgetFit counts how many amounts fit in a budget of 69169.0, in order.
func RollingJournalGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69169.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RollingJournalGroupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func RollingJournalGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.94
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeRollingJournalGroupCode puts a rolling journal group code in its canonical RJG- form.
func NormalizeRollingJournalGroupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RJG-") {
		return clean
	}
	return fmt.Sprintf("RJG-%v", strings.ReplaceAll(clean, " ", "-"))
}
