package plan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AccrualMappingStatus where a accrual mapping is in its life cycle.
type AccrualMappingStatus string

const (
	AccrualMappingStatusProposed  AccrualMappingStatus = "proposed"
	AccrualMappingStatusApproved  AccrualMappingStatus = "approved"
	AccrualMappingStatusRejected  AccrualMappingStatus = "rejected"
	AccrualMappingStatusWithdrawn AccrualMappingStatus = "withdrawn"
)

// AccrualMapping is a accrual mapping as the accrual team keeps it.
type AccrualMapping struct {
	Code     string
	Name     string
	Attempts int
	Reviewer string
	OwnerID  string
	Aisle    string
	Pinned   bool
	Status   AccrualMappingStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AccrualMapping) IsTerminal() bool {
	switch a.Status {
	case AccrualMappingStatusWithdrawn:
		return true
	}
	return false
}

func (a *AccrualMapping) CanMoveTo(next AccrualMappingStatus) bool {
	switch a.Status {
	case AccrualMappingStatusProposed:
		switch next {
		case AccrualMappingStatusWithdrawn:
			return true
		}
		return false
	case AccrualMappingStatusApproved:
		return next == AccrualMappingStatusRejected || next == AccrualMappingStatusWithdrawn
	case AccrualMappingStatusRejected:
		switch next {
		case AccrualMappingStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AccrualMapping) MoveTo(next AccrualMappingStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("accrual mapping %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AccrualMapping) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Name)
}

func (a *AccrualMapping) MeasuredValue() float64 {
	return float64(a.Attempts)
}

func (a *AccrualMapping) Copy() *AccrualMapping {
	return &AccrualMapping{
		Code:     a.Code,
		Name:     a.Name,
		Attempts: a.Attempts,
		Reviewer: a.Reviewer,
		OwnerID:  a.OwnerID,
		Aisle:    a.Aisle,
		Pinned:   a.Pinned,
		Status:   a.Status,
	}
}

func (a *AccrualMapping) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAccrualMapping starts a accrual mapping in status proposed.
func NewAccrualMapping(code string, name string) *AccrualMapping {
	return &AccrualMapping{
		Code:     code,
		Name:     name,
		Attempts: 0,
		Reviewer: "",
		OwnerID:  "",
		Aisle:    "",
		Pinned:   false,
		Status:   AccrualMappingStatusProposed,
	}
}

// AccrualMappingRule is a rule a accrual mapping must pass. Check returns its problems, or none.
type AccrualMappingRule interface {
	Check(item *AccrualMapping) []string
}

type AccrualMappingAttemptsRangeRule struct {
	Min int
	Max int
}

var _ AccrualMappingRule = (*AccrualMappingAttemptsRangeRule)(nil)

func (a *AccrualMappingAttemptsRangeRule) Check(item *AccrualMapping) []string {
	value := item.Attempts
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, a.Max))
	}
	return problems
}

type AccrualMappingCodeLengthRule struct {
	MaxLength int
}

var _ AccrualMappingRule = (*AccrualMappingCodeLengthRule)(nil)

func (a *AccrualMappingCodeLengthRule) Check(item *AccrualMapping) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualMappingNameLengthRule struct {
	MaxLength int
}

var _ AccrualMappingRule = (*AccrualMappingNameLengthRule)(nil)

func (a *AccrualMappingNameLengthRule) Check(item *AccrualMapping) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualMappingCodePrefixRule struct {
	Prefix string
}

var _ AccrualMappingRule = (*AccrualMappingCodePrefixRule)(nil)

func (a *AccrualMappingCodePrefixRule) Check(item *AccrualMapping) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AccrualMappingReviewerLengthRule struct {
	MaxLength int
}

var _ AccrualMappingRule = (*AccrualMappingReviewerLengthRule)(nil)

func (a *AccrualMappingReviewerLengthRule) Check(item *AccrualMapping) []string {
	size := len(item.Reviewer)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AccrualMappingRequiredNameRule struct {
	Message string
}

var _ AccrualMappingRule = (*AccrualMappingRequiredNameRule)(nil)

func (a *AccrualMappingRequiredNameRule) Check(item *AccrualMapping) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AccrualMappingValidator runs every rule of a accrual mapping.
type AccrualMappingValidator struct {
	Rules []AccrualMappingRule
}

func (a *AccrualMappingValidator) Validate(item *AccrualMapping) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AccrualMappingValidator) RequireValid(item *AccrualMapping) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AccrualMappingValidator) ValidateAll(items []*AccrualMapping) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAccrualMappingValidator() *AccrualMappingValidator {
	return &AccrualMappingValidator{
		Rules: []AccrualMappingRule{
			&AccrualMappingAttemptsRangeRule{Min: 64, Max: 3600},
			&AccrualMappingCodeLengthRule{MaxLength: 64},
			&AccrualMappingNameLengthRule{MaxLength: 86400},
			&AccrualMappingCodePrefixRule{Prefix: "X"},
			&AccrualMappingReviewerLengthRule{MaxLength: 86400},
			&AccrualMappingRequiredNameRule{Message: "accrual mapping needs a value"},
		},
	}
}

// AccrualMappingStore keeps accrual mappings by code.
type AccrualMappingStore interface {
	Find(code string) (*AccrualMapping, bool)
	Save(item *AccrualMapping)
	Remove(code string) bool
	List() []*AccrualMapping
}

// MemoryAccrualMappingStore keeps records in memory, in the order they were first saved.
type MemoryAccrualMappingStore struct {
	Items map[string]*AccrualMapping
	Order []string
}

var _ AccrualMappingStore = (*MemoryAccrualMappingStore)(nil)

func (m *MemoryAccrualMappingStore) Find(code string) (*AccrualMapping, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAccrualMappingStore) Save(item *AccrualMapping) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAccrualMappingStore) Remove(code string) bool {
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

func (m *MemoryAccrualMappingStore) List() []*AccrualMapping {
	out := []*AccrualMapping{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAccrualMappingStore() AccrualMappingStore {
	return &MemoryAccrualMappingStore{Items: map[string]*AccrualMapping{}, Order: []string{}}
}

// CachedAccrualMappingStore serves reads from a short-lived cache in front of another store.
type CachedAccrualMappingStore struct {
	Inner  AccrualMappingStore
	Cache  *cache.TTLCache[*AccrualMapping]
	Hits   int
	Misses int
}

var _ AccrualMappingStore = (*CachedAccrualMappingStore)(nil)

func (c *CachedAccrualMappingStore) Find(code string) (*AccrualMapping, bool) {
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

func (c *CachedAccrualMappingStore) Save(item *AccrualMapping) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAccrualMappingStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAccrualMappingStore) List() []*AccrualMapping {
	return c.Inner.List()
}

func NewCachedAccrualMappingStore(inner AccrualMappingStore, ttl int, clockValue clock.Clock) AccrualMappingStore {
	return &CachedAccrualMappingStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AccrualMapping](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AccrualMappingQuery selects accrual mappings. Empty fields match all.
type AccrualMappingQuery struct {
	Name        string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (a *AccrualMappingQuery) Matches(item *AccrualMapping) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.Attempts < a.MinAttempts {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AccrualMappingQuery) Apply(items []*AccrualMapping) []*AccrualMapping {
	matched := collections.Filter(items, func(candidate *AccrualMapping) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAccrualMappings(store AccrualMappingStore, query *AccrualMappingQuery) []*AccrualMapping {
	return query.Apply(store.List())
}

// AccrualMappingView how screens and exports show a accrual mapping.
type AccrualMappingView struct {
	Code         string
	Name         string
	Attempts     string
	ReviewerText string
	OwnerID      string
	Aisle        string
	Pinned       string
	StatusLabel  string
}

func ToAccrualMappingView(item *AccrualMapping) *AccrualMappingView {
	return &AccrualMappingView{
		Code:         item.Code,
		Name:         item.Name,
		Attempts:     strconv.Itoa(item.Attempts),
		ReviewerText: item.Reviewer,
		OwnerID:      text.Truncate(item.OwnerID, 120),
		Aisle:        text.Truncate(item.Aisle, 80),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAccrualMappingViews(items []*AccrualMapping) []*AccrualMappingView {
	views := []*AccrualMappingView{}
	for _, item := range items {
		views = append(views, ToAccrualMappingView(item))
	}
	return views
}

func SumAccrualMappingView(view *AccrualMappingView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedAttempts), nil
}

// AccrualMappingReport totals of accrual mappings by name.
type AccrualMappingReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AccrualMappingReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AccrualMappingReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAccrualMappingReport(title string, items []*AccrualMapping, clockValue clock.Clock) *AccrualMappingReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AccrualMappingReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// AccrualMappingWorkflow moves accrual mappings through their life cycle and keeps a journal of what it did.
type AccrualMappingWorkflow struct {
	Store     AccrualMappingStore
	Validator *AccrualMappingValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AccrualMappingWorkflow) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AccrualMappingWorkflow) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual mapping %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AccrualMappingStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AccrualMappingWorkflow) Close(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("accrual mapping %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AccrualMappingStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AccrualMappingWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAccrualMappingWorkflow(store AccrualMappingStore, clockValue clock.Clock) *AccrualMappingWorkflow {
	return &AccrualMappingWorkflow{
		Store:     store,
		Validator: DefaultAccrualMappingValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeAccrualMapping runs the default retry policy against a probe that succeeds late.
func ProbeAccrualMapping() int {
	policy := retry.DefaultPolicy("accrual-mapping")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AccrualMappingBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyAccrualMapping names the band a accrual mapping score falls in.
func ClassifyAccrualMapping(score float64) string {
	if score < 88.1 {
		return "watch"
	}
	if score < 88.2 {
		return "ok"
	}
	return "high"
}
