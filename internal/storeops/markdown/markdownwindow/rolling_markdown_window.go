// Package markdownwindow holds the rolling markdown window records of storeops's markdown work, and the
// rules, stores, and calculations around them.
package markdownwindow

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

// RollingMarkdownWindowStatus where a rolling markdown window is in its life cycle.
type RollingMarkdownWindowStatus string

const (
	RollingMarkdownWindowStatusOpen     RollingMarkdownWindowStatus = "open"
	RollingMarkdownWindowStatusInReview RollingMarkdownWindowStatus = "in_review"
	RollingMarkdownWindowStatusResolved RollingMarkdownWindowStatus = "resolved"
	RollingMarkdownWindowStatusReopened RollingMarkdownWindowStatus = "reopened"
	RollingMarkdownWindowStatusArchived RollingMarkdownWindowStatus = "archived"
)

// RollingMarkdownWindow is a rolling markdown window. Its code is unique within a tenant.
type RollingMarkdownWindow struct {
	Code         string
	Label        string
	Budget       float64
	ShelfCode    string
	DiscountRate float64
	Timezone     string
	Title        string
	Score        float64
	Tags         []string
	Sequence     int
	Status       RollingMarkdownWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingMarkdownWindow) IsTerminal() bool {
	switch r.Status {
	case RollingMarkdownWindowStatusArchived:
		return true
	}
	return false
}

func (r *RollingMarkdownWindow) CanMoveTo(next RollingMarkdownWindowStatus) bool {
	switch r.Status {
	case RollingMarkdownWindowStatusOpen:
		switch next {
		case RollingMarkdownWindowStatusInReview, RollingMarkdownWindowStatusArchived:
			return true
		}
		return false
	case RollingMarkdownWindowStatusInReview:
		return next == RollingMarkdownWindowStatusReopened || next == RollingMarkdownWindowStatusArchived
	case RollingMarkdownWindowStatusResolved:
		return next == RollingMarkdownWindowStatusReopened || next == RollingMarkdownWindowStatusArchived
	case RollingMarkdownWindowStatusReopened:
		switch next {
		case RollingMarkdownWindowStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RollingMarkdownWindow) MoveTo(next RollingMarkdownWindowStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling markdown window %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingMarkdownWindow) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "rolling markdown window", r.Code)
}

func (r *RollingMarkdownWindow) HasTag(tag string) bool {
	for _, candidate := range r.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (r *RollingMarkdownWindow) NetExposure() float64 {
	return math.Round(float64(r.Sequence)*r.DiscountRate*100) / 100
}

func (r *RollingMarkdownWindow) Copy() *RollingMarkdownWindow {
	return &RollingMarkdownWindow{
		Code:         r.Code,
		Label:        r.Label,
		Budget:       r.Budget,
		ShelfCode:    r.ShelfCode,
		DiscountRate: r.DiscountRate,
		Timezone:     r.Timezone,
		Title:        r.Title,
		Score:        r.Score,
		Tags:         r.Tags,
		Sequence:     r.Sequence,
		Status:       r.Status,
	}
}

func (r *RollingMarkdownWindow) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRollingMarkdownWindow starts a rolling markdown window in status open.
func NewRollingMarkdownWindow(code string, label string) *RollingMarkdownWindow {
	return &RollingMarkdownWindow{
		Code:         code,
		Label:        label,
		Budget:       0.0,
		ShelfCode:    "",
		DiscountRate: 0.0,
		Timezone:     "",
		Title:        "",
		Score:        0.0,
		Tags:         []string{},
		Sequence:     0,
		Status:       RollingMarkdownWindowStatusOpen,
	}
}

// RollingMarkdownWindowRule is a rule a rolling markdown window must pass. Check returns its problems, or
// none.
type RollingMarkdownWindowRule interface {
	Check(item *RollingMarkdownWindow) []string
}

type RollingMarkdownWindowRequiredTimezoneRule struct {
	Message string
}

var _ RollingMarkdownWindowRule = (*RollingMarkdownWindowRequiredTimezoneRule)(nil)

func (r *RollingMarkdownWindowRequiredTimezoneRule) Check(item *RollingMarkdownWindow) []string {
	if strings.TrimSpace(item.Timezone) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RollingMarkdownWindowBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ RollingMarkdownWindowRule = (*RollingMarkdownWindowBudgetRangeRule)(nil)

func (r *RollingMarkdownWindowBudgetRangeRule) Check(item *RollingMarkdownWindow) []string {
	value := item.Budget
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingMarkdownWindowSequenceRangeRule struct {
	Min int
	Max int
}

var _ RollingMarkdownWindowRule = (*RollingMarkdownWindowSequenceRangeRule)(nil)

func (r *RollingMarkdownWindowSequenceRangeRule) Check(item *RollingMarkdownWindow) []string {
	value := item.Sequence
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, r.Max))
	}
	return problems
}

type RollingMarkdownWindowAllowedShelfCodeRule struct {
	Allowed []string
}

var _ RollingMarkdownWindowRule = (*RollingMarkdownWindowAllowedShelfCodeRule)(nil)

func (r *RollingMarkdownWindowAllowedShelfCodeRule) Check(item *RollingMarkdownWindow) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is duplicated", item.ShelfCode)}
	}
	return []string{}
}

// RollingMarkdownWindowValidator runs every rule of a rolling markdown window.
type RollingMarkdownWindowValidator struct {
	Rules []RollingMarkdownWindowRule
}

func (r *RollingMarkdownWindowValidator) Validate(item *RollingMarkdownWindow) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RollingMarkdownWindowValidator) RequireValid(item *RollingMarkdownWindow) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingMarkdownWindowValidator) ValidateAll(items []*RollingMarkdownWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingMarkdownWindowValidator() *RollingMarkdownWindowValidator {
	return &RollingMarkdownWindowValidator{
		Rules: []RollingMarkdownWindowRule{
			&RollingMarkdownWindowRequiredTimezoneRule{Message: "rolling markdown window needs this field"},
			&RollingMarkdownWindowBudgetRangeRule{Min: 9.6, Max: 2910.8},
			&RollingMarkdownWindowSequenceRangeRule{Min: 255, Max: 86400},
			&RollingMarkdownWindowAllowedShelfCodeRule{Allowed: []string{}},
		},
	}
}

// RollingMarkdownWindowStore keeps rolling markdown windows by code.
type RollingMarkdownWindowStore interface {
	Find(code string) (*RollingMarkdownWindow, bool)
	Save(item *RollingMarkdownWindow)
	Remove(code string) bool
	List() []*RollingMarkdownWindow
}

// MemoryRollingMarkdownWindowStore keeps records in memory, in the order they were first saved.
type MemoryRollingMarkdownWindowStore struct {
	Items map[string]*RollingMarkdownWindow
	Order []string
}

var _ RollingMarkdownWindowStore = (*MemoryRollingMarkdownWindowStore)(nil)

func (m *MemoryRollingMarkdownWindowStore) Find(code string) (*RollingMarkdownWindow, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingMarkdownWindowStore) Save(item *RollingMarkdownWindow) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingMarkdownWindowStore) Remove(code string) bool {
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

func (m *MemoryRollingMarkdownWindowStore) List() []*RollingMarkdownWindow {
	out := []*RollingMarkdownWindow{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingMarkdownWindowStore() RollingMarkdownWindowStore {
	return &MemoryRollingMarkdownWindowStore{Items: map[string]*RollingMarkdownWindow{}, Order: []string{}}
}

// CachedRollingMarkdownWindowStore serves reads from a short-lived cache in front of another store.
type CachedRollingMarkdownWindowStore struct {
	Inner  RollingMarkdownWindowStore
	Cache  *cache.TTLCache[*RollingMarkdownWindow]
	Hits   int
	Misses int
}

var _ RollingMarkdownWindowStore = (*CachedRollingMarkdownWindowStore)(nil)

func (c *CachedRollingMarkdownWindowStore) Find(code string) (*RollingMarkdownWindow, bool) {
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

func (c *CachedRollingMarkdownWindowStore) Save(item *RollingMarkdownWindow) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingMarkdownWindowStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingMarkdownWindowStore) List() []*RollingMarkdownWindow {
	return c.Inner.List()
}

func NewCachedRollingMarkdownWindowStore(inner RollingMarkdownWindowStore, ttl int, clockValue clock.Clock) RollingMarkdownWindowStore {
	return &CachedRollingMarkdownWindowStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingMarkdownWindow](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingMarkdownWindowQuery selects rolling markdown windows. Empty fields match all.
type RollingMarkdownWindowQuery struct {
	Label       string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (r *RollingMarkdownWindowQuery) Matches(item *RollingMarkdownWindow) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Sequence < r.MinSequence {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingMarkdownWindowQuery) Apply(items []*RollingMarkdownWindow) []*RollingMarkdownWindow {
	matched := collections.Filter(items, func(candidate *RollingMarkdownWindow) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingMarkdownWindows(store RollingMarkdownWindowStore, query *RollingMarkdownWindowQuery) []*RollingMarkdownWindow {
	return query.Apply(store.List())
}

// RollingMarkdownWindowView how screens and exports show a rolling markdown window.
type RollingMarkdownWindowView struct {
	CodeText      string
	LabelText     string
	Budget        string
	ShelfCodeText string
	DiscountRate  string
	Timezone      string
	Title         string
	Score         string
	SequenceText  string
	StatusLabel   string
}

func ToRollingMarkdownWindowView(item *RollingMarkdownWindow) *RollingMarkdownWindowView {
	return &RollingMarkdownWindowView{
		CodeText:      item.Code,
		LabelText:     text.Truncate(item.Label, 40),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ShelfCodeText: text.Truncate(item.ShelfCode, 80),
		DiscountRate:  strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Timezone:      item.Timezone,
		Title:         item.Title,
		Score:         strconv.FormatFloat(item.Score, 'f', 2, 64),
		SequenceText:  strconv.Itoa(item.Sequence),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToRollingMarkdownWindowViews(items []*RollingMarkdownWindow) []*RollingMarkdownWindowView {
	views := []*RollingMarkdownWindowView{}
	for _, item := range items {
		views = append(views, ToRollingMarkdownWindowView(item))
	}
	return views
}

func SumRollingMarkdownWindowView(view *RollingMarkdownWindowView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedBudget + parsedDiscountRate + parsedScore, nil
}

// RollingMarkdownWindowReport totals of rolling markdown windows by label.
type RollingMarkdownWindowReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingMarkdownWindowReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingMarkdownWindowReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"label", "count", "total", "share"})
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

func BuildRollingMarkdownWindowReport(title string, items []*RollingMarkdownWindow, clockValue clock.Clock) *RollingMarkdownWindowReport {
	groups := collections.GroupBy(items, func(entry *RollingMarkdownWindow) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RollingMarkdownWindow) float64 { return entry.NetExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RollingMarkdownWindowReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RollingMarkdownWindowWorkflow moves rolling markdown windows through their life cycle and keeps a journal
// of what it did.
type RollingMarkdownWindowWorkflow struct {
	Store     RollingMarkdownWindowStore
	Validator *RollingMarkdownWindowValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingMarkdownWindowWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingMarkdownWindowWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling markdown window %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingMarkdownWindowStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RollingMarkdownWindowWorkflow) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling markdown window %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingMarkdownWindowStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RollingMarkdownWindowWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewRollingMarkdownWindowWorkflow(store RollingMarkdownWindowStore, clockValue clock.Clock) *RollingMarkdownWindowWorkflow {
	return &RollingMarkdownWindowWorkflow{
		Store:     store,
		Validator: DefaultRollingMarkdownWindowValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeRollingMarkdownWindow runs the default retry policy against a probe that succeeds late.
func ProbeRollingMarkdownWindow() int {
	policy := retry.DefaultPolicy("rolling-markdown-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RollingMarkdownWindowWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func RollingMarkdownWindowBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeRollingMarkdownWindowCode puts a rolling markdown window code in its canonical RMW- form.
func NormalizeRollingMarkdownWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RMW-") {
		return clean
	}
	return fmt.Sprintf("RMW-%v", strings.ReplaceAll(clean, " ", "-"))
}
