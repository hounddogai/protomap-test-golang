package rule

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

// RollingChargebackMilestoneStatus where a rolling chargeback milestone is in its life cycle.
type RollingChargebackMilestoneStatus string

const (
	RollingChargebackMilestoneStatusDraft     RollingChargebackMilestoneStatus = "draft"
	RollingChargebackMilestoneStatusPending   RollingChargebackMilestoneStatus = "pending"
	RollingChargebackMilestoneStatusActive    RollingChargebackMilestoneStatus = "active"
	RollingChargebackMilestoneStatusSuspended RollingChargebackMilestoneStatus = "suspended"
	RollingChargebackMilestoneStatusClosed    RollingChargebackMilestoneStatus = "closed"
)

// RollingChargebackMilestone is the record of a rolling chargeback milestone and its current status.
type RollingChargebackMilestone struct {
	Code         string
	Name         string
	Notes        string
	Timezone     string
	Attempts     int
	ExpiresAt    int
	Limit        int
	Budget       float64
	LeadTimeDays int
	Checksum     string
	Status       RollingChargebackMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingChargebackMilestone) IsTerminal() bool {
	switch r.Status {
	case RollingChargebackMilestoneStatusClosed:
		return true
	}
	return false
}

func (r *RollingChargebackMilestone) CanMoveTo(next RollingChargebackMilestoneStatus) bool {
	switch r.Status {
	case RollingChargebackMilestoneStatusDraft:
		return next == RollingChargebackMilestoneStatusActive || next == RollingChargebackMilestoneStatusSuspended
	case RollingChargebackMilestoneStatusPending:
		return next == RollingChargebackMilestoneStatusActive || next == RollingChargebackMilestoneStatusSuspended
	case RollingChargebackMilestoneStatusActive:
		return next == RollingChargebackMilestoneStatusSuspended || next == RollingChargebackMilestoneStatusClosed
	case RollingChargebackMilestoneStatusSuspended:
		return next == RollingChargebackMilestoneStatusClosed
	}
	return false
}

func (r *RollingChargebackMilestone) MoveTo(next RollingChargebackMilestoneStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling chargeback milestone %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (r *RollingChargebackMilestone) Label() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Name)
}

func (r *RollingChargebackMilestone) NetValue() float64 {
	return math.Round(r.Budget*float64(r.Limit)*100) / 100
}

func (r *RollingChargebackMilestone) Copy() *RollingChargebackMilestone {
	return &RollingChargebackMilestone{
		Code:         r.Code,
		Name:         r.Name,
		Notes:        r.Notes,
		Timezone:     r.Timezone,
		Attempts:     r.Attempts,
		ExpiresAt:    r.ExpiresAt,
		Limit:        r.Limit,
		Budget:       r.Budget,
		LeadTimeDays: r.LeadTimeDays,
		Checksum:     r.Checksum,
		Status:       r.Status,
	}
}

func (r *RollingChargebackMilestone) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewRollingChargebackMilestone starts a rolling chargeback milestone in status draft.
func NewRollingChargebackMilestone(code string, name string) *RollingChargebackMilestone {
	return &RollingChargebackMilestone{
		Code:         code,
		Name:         name,
		Notes:        "",
		Timezone:     "",
		Attempts:     0,
		ExpiresAt:    0,
		Limit:        0,
		Budget:       0.0,
		LeadTimeDays: 0,
		Checksum:     "",
		Status:       RollingChargebackMilestoneStatusDraft,
	}
}

// RollingChargebackMilestoneRule is a rule a rolling chargeback milestone must pass. Check returns its
// problems, or none.
type RollingChargebackMilestoneRule interface {
	Check(item *RollingChargebackMilestone) []string
}

type RollingChargebackMilestoneLimitRangeRule struct {
	Min int
	Max int
}

var _ RollingChargebackMilestoneRule = (*RollingChargebackMilestoneLimitRangeRule)(nil)

func (r *RollingChargebackMilestoneLimitRangeRule) Check(item *RollingChargebackMilestone) []string {
	value := item.Limit
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("limit %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingChargebackMilestoneRequiredNotesRule struct {
	Message string
}

var _ RollingChargebackMilestoneRule = (*RollingChargebackMilestoneRequiredNotesRule)(nil)

func (r *RollingChargebackMilestoneRequiredNotesRule) Check(item *RollingChargebackMilestone) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingChargebackMilestoneExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ RollingChargebackMilestoneRule = (*RollingChargebackMilestoneExpiresAtRangeRule)(nil)

func (r *RollingChargebackMilestoneExpiresAtRangeRule) Check(item *RollingChargebackMilestone) []string {
	value := item.ExpiresAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingChargebackMilestoneAttemptsRangeRule struct {
	Min int
	Max int
}

var _ RollingChargebackMilestoneRule = (*RollingChargebackMilestoneAttemptsRangeRule)(nil)

func (r *RollingChargebackMilestoneAttemptsRangeRule) Check(item *RollingChargebackMilestone) []string {
	value := item.Attempts
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingChargebackMilestoneRequiredTimezoneRule struct {
	Message string
}

var _ RollingChargebackMilestoneRule = (*RollingChargebackMilestoneRequiredTimezoneRule)(nil)

func (r *RollingChargebackMilestoneRequiredTimezoneRule) Check(item *RollingChargebackMilestone) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingChargebackMilestoneAllowedNameRule struct {
	Allowed []string
}

var _ RollingChargebackMilestoneRule = (*RollingChargebackMilestoneAllowedNameRule)(nil)

func (r *RollingChargebackMilestoneAllowedNameRule) Check(item *RollingChargebackMilestone) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is out of range", item.Name)}
	}
	return []string{}
}

// RollingChargebackMilestoneValidator runs every rule of a rolling chargeback milestone.
type RollingChargebackMilestoneValidator struct {
	Rules []RollingChargebackMilestoneRule
}

func (r *RollingChargebackMilestoneValidator) Validate(item *RollingChargebackMilestone) []string {
	problems := []string{}
	for _, ruleValue := range r.Rules {
		for _, problem := range ruleValue.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingChargebackMilestoneValidator) RequireValid(item *RollingChargebackMilestone) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingChargebackMilestoneValidator) ValidateAll(items []*RollingChargebackMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingChargebackMilestoneValidator() *RollingChargebackMilestoneValidator {
	return &RollingChargebackMilestoneValidator{
		Rules: []RollingChargebackMilestoneRule{
			&RollingChargebackMilestoneLimitRangeRule{Min: 120, Max: 86400},
			&RollingChargebackMilestoneRequiredNotesRule{Message: "rolling chargeback milestone needs a value"},
			&RollingChargebackMilestoneExpiresAtRangeRule{Min: 16, Max: 32},
			&RollingChargebackMilestoneAttemptsRangeRule{Min: 32, Max: 32},
			&RollingChargebackMilestoneRequiredTimezoneRule{
				Message: "rolling chargeback milestone needs a value",
			},
			&RollingChargebackMilestoneAllowedNameRule{Allowed: []string{"weighted", "capped"}},
		},
	}
}

// RollingChargebackMilestoneStore keeps rolling chargeback milestones by code.
type RollingChargebackMilestoneStore interface {
	Find(code string) (*RollingChargebackMilestone, bool)
	Save(item *RollingChargebackMilestone)
	Remove(code string) bool
	List() []*RollingChargebackMilestone
}

// MemoryRollingChargebackMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryRollingChargebackMilestoneStore struct {
	Items map[string]*RollingChargebackMilestone
	Order []string
}

var _ RollingChargebackMilestoneStore = (*MemoryRollingChargebackMilestoneStore)(nil)

func (m *MemoryRollingChargebackMilestoneStore) Find(code string) (*RollingChargebackMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingChargebackMilestoneStore) Save(item *RollingChargebackMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingChargebackMilestoneStore) Remove(code string) bool {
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

func (m *MemoryRollingChargebackMilestoneStore) List() []*RollingChargebackMilestone {
	out := []*RollingChargebackMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingChargebackMilestoneStore() RollingChargebackMilestoneStore {
	return &MemoryRollingChargebackMilestoneStore{
		Items: map[string]*RollingChargebackMilestone{},
		Order: []string{},
	}
}

// CachedRollingChargebackMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedRollingChargebackMilestoneStore struct {
	Inner  RollingChargebackMilestoneStore
	Cache  *cache.TTLCache[*RollingChargebackMilestone]
	Hits   int
	Misses int
}

var _ RollingChargebackMilestoneStore = (*CachedRollingChargebackMilestoneStore)(nil)

func (c *CachedRollingChargebackMilestoneStore) Find(code string) (*RollingChargebackMilestone, bool) {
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

func (c *CachedRollingChargebackMilestoneStore) Save(item *RollingChargebackMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingChargebackMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingChargebackMilestoneStore) List() []*RollingChargebackMilestone {
	return c.Inner.List()
}

func NewCachedRollingChargebackMilestoneStore(inner RollingChargebackMilestoneStore, ttl int, clockValue clock.Clock) RollingChargebackMilestoneStore {
	return &CachedRollingChargebackMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingChargebackMilestone](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingChargebackMilestoneQuery selects rolling chargeback milestones. Empty fields match all.
type RollingChargebackMilestoneQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (r *RollingChargebackMilestoneQuery) Matches(item *RollingChargebackMilestone) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.Attempts < r.MinAttempts {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingChargebackMilestoneQuery) Apply(items []*RollingChargebackMilestone) []*RollingChargebackMilestone {
	matched := collections.Filter(items, func(candidate *RollingChargebackMilestone) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingChargebackMilestones(store RollingChargebackMilestoneStore, query *RollingChargebackMilestoneQuery) []*RollingChargebackMilestone {
	return query.Apply(store.List())
}

// RollingChargebackMilestoneView how screens and exports show a rolling chargeback milestone.
type RollingChargebackMilestoneView struct {
	Code             string
	Name             string
	Notes            string
	Timezone         string
	AttemptsText     string
	ExpiresAt        string
	Limit            string
	Budget           string
	LeadTimeDaysText string
	Checksum         string
	StatusLabel      string
}

func ToRollingChargebackMilestoneView(item *RollingChargebackMilestone) *RollingChargebackMilestoneView {
	return &RollingChargebackMilestoneView{
		Code:             item.Code,
		Name:             item.Name,
		Notes:            item.Notes,
		Timezone:         text.Truncate(item.Timezone, 80),
		AttemptsText:     strconv.Itoa(item.Attempts),
		ExpiresAt:        strconv.Itoa(item.ExpiresAt),
		Limit:            strconv.Itoa(item.Limit),
		Budget:           strconv.FormatFloat(item.Budget, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Checksum:         item.Checksum,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRollingChargebackMilestoneViews(items []*RollingChargebackMilestone) []*RollingChargebackMilestoneView {
	views := []*RollingChargebackMilestoneView{}
	for _, item := range items {
		views = append(views, ToRollingChargebackMilestoneView(item))
	}
	return views
}

func SumRollingChargebackMilestoneView(view *RollingChargebackMilestoneView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return float64(parsedAttempts) + float64(parsedExpiresAt) + float64(parsedLimit), nil
}

// RollingChargebackMilestoneReport totals of rolling chargeback milestones by name.
type RollingChargebackMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingChargebackMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingChargebackMilestoneReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"name", "count", "total", "share"})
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

func BuildRollingChargebackMilestoneReport(title string, items []*RollingChargebackMilestone, clockValue clock.Clock) *RollingChargebackMilestoneReport {
	groups := collections.GroupBy(items, func(entry *RollingChargebackMilestone) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingChargebackMilestone) float64 { return entry.NetValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingChargebackMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingChargebackMilestoneDesk moves rolling chargeback milestones through their life cycle and keeps a
// journal of what it did.
type RollingChargebackMilestoneDesk struct {
	Store     RollingChargebackMilestoneStore
	Validator *RollingChargebackMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingChargebackMilestoneDesk) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingChargebackMilestoneDesk) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling chargeback milestone %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingChargebackMilestoneStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *RollingChargebackMilestoneDesk) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling chargeback milestone %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingChargebackMilestoneStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *RollingChargebackMilestoneDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingChargebackMilestoneDesk(store RollingChargebackMilestoneStore, clockValue clock.Clock) *RollingChargebackMilestoneDesk {
	return &RollingChargebackMilestoneDesk{
		Store:     store,
		Validator: DefaultRollingChargebackMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RollingChargebackMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func RollingChargebackMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RollingChargebackMilestoneBudgetFit counts how many amounts fit in a budget of 38671.0, in order.
func RollingChargebackMilestoneBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38671.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyRollingChargebackMilestone names the band a rolling chargeback milestone score falls in.
func ClassifyRollingChargebackMilestone(score float64) string {
	if score < 21.3 {
		return "critical"
	}
	if score < 49.2 {
		return "elevated"
	}
	if score < 54.4 {
		return "high"
	}
	if score < 96.9 {
		return "low"
	}
	return "watch"
}
