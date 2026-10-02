// Package overrideitem holds the range review override records of assortment's range review work, and the
// rules, stores, and calculations around them.
package overrideitem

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

// RangeReviewOverrideStatus where a range review override is in its life cycle.
type RangeReviewOverrideStatus string

const (
	RangeReviewOverrideStatusProposed  RangeReviewOverrideStatus = "proposed"
	RangeReviewOverrideStatusApproved  RangeReviewOverrideStatus = "approved"
	RangeReviewOverrideStatusRejected  RangeReviewOverrideStatus = "rejected"
	RangeReviewOverrideStatusWithdrawn RangeReviewOverrideStatus = "withdrawn"
)

// RangeReviewOverride is one range review override, with what the planners need to act on it.
type RangeReviewOverride struct {
	Code         string
	Title        string
	ContactEmail string
	Visible      bool
	Brand        string
	Margin       float64
	Locale       string
	Status       RangeReviewOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RangeReviewOverride) IsTerminal() bool {
	switch r.Status {
	case RangeReviewOverrideStatusWithdrawn:
		return true
	}
	return false
}

func (r *RangeReviewOverride) CanMoveTo(next RangeReviewOverrideStatus) bool {
	switch r.Status {
	case RangeReviewOverrideStatusProposed:
		return next == RangeReviewOverrideStatusRejected || next == RangeReviewOverrideStatusWithdrawn
	case RangeReviewOverrideStatusApproved:
		switch next {
		case RangeReviewOverrideStatusWithdrawn:
			return true
		}
		return false
	case RangeReviewOverrideStatusRejected:
		return next == RangeReviewOverrideStatusWithdrawn
	}
	return false
}

func (r *RangeReviewOverride) MoveTo(next RangeReviewOverrideStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("range review override %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RangeReviewOverride) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RangeReviewOverride) MeasuredValue() float64 {
	return r.Margin
}

func (r *RangeReviewOverride) Copy() *RangeReviewOverride {
	return &RangeReviewOverride{
		Code:         r.Code,
		Title:        r.Title,
		ContactEmail: r.ContactEmail,
		Visible:      r.Visible,
		Brand:        r.Brand,
		Margin:       r.Margin,
		Locale:       r.Locale,
		Status:       r.Status,
	}
}

func (r *RangeReviewOverride) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRangeReviewOverride starts a range review override in status proposed.
func NewRangeReviewOverride(code string, title string) *RangeReviewOverride {
	return &RangeReviewOverride{
		Code:         code,
		Title:        title,
		ContactEmail: "",
		Visible:      false,
		Brand:        "",
		Margin:       0.0,
		Locale:       "",
		Status:       RangeReviewOverrideStatusProposed,
	}
}

// RangeReviewOverrideRule is a rule a range review override must pass. Check returns its problems, or none.
type RangeReviewOverrideRule interface {
	Check(item *RangeReviewOverride) []string
}

type RangeReviewOverrideAllowedLocaleRule struct {
	Allowed []string
}

var _ RangeReviewOverrideRule = (*RangeReviewOverrideAllowedLocaleRule)(nil)

func (r *RangeReviewOverrideAllowedLocaleRule) Check(item *RangeReviewOverride) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is blocked", item.Locale)}
	}
	return []string{}
}

type RangeReviewOverrideTitleLengthRule struct {
	MaxLength int
}

var _ RangeReviewOverrideRule = (*RangeReviewOverrideTitleLengthRule)(nil)

func (r *RangeReviewOverrideTitleLengthRule) Check(item *RangeReviewOverride) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RangeReviewOverrideMarginRangeRule struct {
	Min float64
	Max float64
}

var _ RangeReviewOverrideRule = (*RangeReviewOverrideMarginRangeRule)(nil)

func (r *RangeReviewOverrideMarginRangeRule) Check(item *RangeReviewOverride) []string {
	value := item.Margin
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RangeReviewOverrideRequiredBrandRule struct {
	Message string
}

var _ RangeReviewOverrideRule = (*RangeReviewOverrideRequiredBrandRule)(nil)

func (r *RangeReviewOverrideRequiredBrandRule) Check(item *RangeReviewOverride) []string {
	if strings.TrimSpace(item.Brand) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RangeReviewOverrideRequiredContactEmailRule struct {
	Message string
}

var _ RangeReviewOverrideRule = (*RangeReviewOverrideRequiredContactEmailRule)(nil)

func (r *RangeReviewOverrideRequiredContactEmailRule) Check(item *RangeReviewOverride) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RangeReviewOverrideValidator runs every rule of a range review override.
type RangeReviewOverrideValidator struct {
	Rules []RangeReviewOverrideRule
}

func (r *RangeReviewOverrideValidator) Validate(item *RangeReviewOverride) []string {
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

func (r *RangeReviewOverrideValidator) RequireValid(item *RangeReviewOverride) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RangeReviewOverrideValidator) ValidateAll(items []*RangeReviewOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRangeReviewOverrideValidator() *RangeReviewOverrideValidator {
	return &RangeReviewOverrideValidator{
		Rules: []RangeReviewOverrideRule{
			&RangeReviewOverrideAllowedLocaleRule{Allowed: []string{"seasonal"}},
			&RangeReviewOverrideTitleLengthRule{MaxLength: 120},
			&RangeReviewOverrideMarginRangeRule{Min: 4.2, Max: 341.0},
			&RangeReviewOverrideRequiredBrandRule{Message: "range review override needs a value"},
			&RangeReviewOverrideRequiredContactEmailRule{Message: "range review override needs this field"},
		},
	}
}

// RangeReviewOverrideStore keeps range review overrides by code.
type RangeReviewOverrideStore interface {
	Find(code string) (*RangeReviewOverride, bool)
	Save(item *RangeReviewOverride)
	Remove(code string) bool
	List() []*RangeReviewOverride
}

// MemoryRangeReviewOverrideStore keeps records in memory, in the order they were first saved.
type MemoryRangeReviewOverrideStore struct {
	Items map[string]*RangeReviewOverride
	Order []string
}

var _ RangeReviewOverrideStore = (*MemoryRangeReviewOverrideStore)(nil)

func (m *MemoryRangeReviewOverrideStore) Find(code string) (*RangeReviewOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRangeReviewOverrideStore) Save(item *RangeReviewOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRangeReviewOverrideStore) Remove(code string) bool {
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

func (m *MemoryRangeReviewOverrideStore) List() []*RangeReviewOverride {
	out := []*RangeReviewOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRangeReviewOverrideStore() RangeReviewOverrideStore {
	return &MemoryRangeReviewOverrideStore{Items: map[string]*RangeReviewOverride{}, Order: []string{}}
}

// CachedRangeReviewOverrideStore serves reads from a short-lived cache in front of another store.
type CachedRangeReviewOverrideStore struct {
	Inner  RangeReviewOverrideStore
	Cache  *cache.TTLCache[*RangeReviewOverride]
	Hits   int
	Misses int
}

var _ RangeReviewOverrideStore = (*CachedRangeReviewOverrideStore)(nil)

func (c *CachedRangeReviewOverrideStore) Find(code string) (*RangeReviewOverride, bool) {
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

func (c *CachedRangeReviewOverrideStore) Save(item *RangeReviewOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRangeReviewOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRangeReviewOverrideStore) List() []*RangeReviewOverride {
	return c.Inner.List()
}

func NewCachedRangeReviewOverrideStore(inner RangeReviewOverrideStore, ttl int, clockValue clock.Clock) RangeReviewOverrideStore {
	return &CachedRangeReviewOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RangeReviewOverride](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RangeReviewOverrideQuery selects range review overrides. Empty fields match all.
type RangeReviewOverrideQuery struct {
	Locale    string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (r *RangeReviewOverrideQuery) Matches(item *RangeReviewOverride) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.Margin < r.MinMargin {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RangeReviewOverrideQuery) Apply(items []*RangeReviewOverride) []*RangeReviewOverride {
	matched := collections.Filter(items, func(candidate *RangeReviewOverride) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRangeReviewOverrides(store RangeReviewOverrideStore, query *RangeReviewOverrideQuery) []*RangeReviewOverride {
	return query.Apply(store.List())
}

// RangeReviewOverrideView how screens and exports show a range review override.
type RangeReviewOverrideView struct {
	Code             string
	Title            string
	ContactEmailText string
	VisibleText      string
	Brand            string
	Margin           string
	LocaleText       string
	StatusLabel      string
}

func ToRangeReviewOverrideView(item *RangeReviewOverride) *RangeReviewOverrideView {
	return &RangeReviewOverrideView{
		Code:             item.Code,
		Title:            item.Title,
		ContactEmailText: text.Truncate(item.ContactEmail, 64),
		VisibleText:      fmt.Sprintf("%v", item.Visible),
		Brand:            text.Truncate(item.Brand, 64),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		LocaleText:       text.Truncate(item.Locale, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRangeReviewOverrideViews(items []*RangeReviewOverride) []*RangeReviewOverrideView {
	views := []*RangeReviewOverrideView{}
	for _, item := range items {
		views = append(views, ToRangeReviewOverrideView(item))
	}
	return views
}

func SumRangeReviewOverrideView(view *RangeReviewOverrideView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return parsedMargin, nil
}

// RangeReviewOverrideReport totals of range review overrides by locale.
type RangeReviewOverrideReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RangeReviewOverrideReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RangeReviewOverrideReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"locale", "count", "total", "share"})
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

func BuildRangeReviewOverrideReport(title string, items []*RangeReviewOverride, clockValue clock.Clock) *RangeReviewOverrideReport {
	groups := collections.GroupBy(items, func(entry *RangeReviewOverride) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RangeReviewOverride) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &RangeReviewOverrideReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RangeReviewOverrideWorkflow moves range review overrides through their life cycle and keeps a journal of
// what it did.
type RangeReviewOverrideWorkflow struct {
	Store     RangeReviewOverrideStore
	Validator *RangeReviewOverrideValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RangeReviewOverrideWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RangeReviewOverrideWorkflow) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review override %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RangeReviewOverrideStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RangeReviewOverrideWorkflow) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("range review override %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RangeReviewOverrideStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RangeReviewOverrideWorkflow) Scan(cutoff int) int {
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

func NewRangeReviewOverrideWorkflow(store RangeReviewOverrideStore, clockValue clock.Clock) *RangeReviewOverrideWorkflow {
	return &RangeReviewOverrideWorkflow{
		Store:     store,
		Validator: DefaultRangeReviewOverrideValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeRangeReviewOverride runs the default retry policy against a probe that succeeds late.
func ProbeRangeReviewOverride() int {
	policy := retry.DefaultPolicy("range-review-override")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeRangeReviewOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
