package segment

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

// LocalizationAssignmentStatus where a localization assignment is in its life cycle.
type LocalizationAssignmentStatus string

const (
	LocalizationAssignmentStatusOpen     LocalizationAssignmentStatus = "open"
	LocalizationAssignmentStatusInReview LocalizationAssignmentStatus = "in_review"
	LocalizationAssignmentStatusResolved LocalizationAssignmentStatus = "resolved"
	LocalizationAssignmentStatusReopened LocalizationAssignmentStatus = "reopened"
	LocalizationAssignmentStatusArchived LocalizationAssignmentStatus = "archived"
)

// LocalizationAssignment is one localization assignment, with what the planners need to act on it.
type LocalizationAssignment struct {
	Code        string
	Title       string
	Approved    bool
	ExternalRef string
	Locale      string
	Quantity    int
	Status      LocalizationAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LocalizationAssignment) IsTerminal() bool {
	switch l.Status {
	case LocalizationAssignmentStatusArchived:
		return true
	}
	return false
}

func (l *LocalizationAssignment) CanMoveTo(next LocalizationAssignmentStatus) bool {
	switch l.Status {
	case LocalizationAssignmentStatusOpen:
		return next == LocalizationAssignmentStatusInReview || next == LocalizationAssignmentStatusArchived
	case LocalizationAssignmentStatusInReview:
		switch next {
		case LocalizationAssignmentStatusReopened, LocalizationAssignmentStatusArchived:
			return true
		}
		return false
	case LocalizationAssignmentStatusResolved:
		return next == LocalizationAssignmentStatusArchived
	case LocalizationAssignmentStatusReopened:
		return next == LocalizationAssignmentStatusArchived
	}
	return false
}

func (l *LocalizationAssignment) MoveTo(next LocalizationAssignmentStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("localization assignment %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LocalizationAssignment) Label() string {
	return fmt.Sprintf("%v %v", "localization assignment", l.Code)
}

func (l *LocalizationAssignment) MeasuredValue() float64 {
	return float64(l.Quantity)
}

func (l *LocalizationAssignment) Copy() *LocalizationAssignment {
	return &LocalizationAssignment{
		Code:        l.Code,
		Title:       l.Title,
		Approved:    l.Approved,
		ExternalRef: l.ExternalRef,
		Locale:      l.Locale,
		Quantity:    l.Quantity,
		Status:      l.Status,
	}
}

func (l *LocalizationAssignment) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewLocalizationAssignment starts a localization assignment in status open.
func NewLocalizationAssignment(code string, title string) *LocalizationAssignment {
	return &LocalizationAssignment{
		Code:        code,
		Title:       title,
		Approved:    false,
		ExternalRef: "",
		Locale:      "",
		Quantity:    0,
		Status:      LocalizationAssignmentStatusOpen,
	}
}

// LocalizationAssignmentRule is a rule a localization assignment must pass. Check returns its problems, or
// none.
type LocalizationAssignmentRule interface {
	Check(item *LocalizationAssignment) []string
}

type LocalizationAssignmentRequiredExternalRefRule struct {
	Message string
}

var _ LocalizationAssignmentRule = (*LocalizationAssignmentRequiredExternalRefRule)(nil)

func (l *LocalizationAssignmentRequiredExternalRefRule) Check(item *LocalizationAssignment) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationAssignmentApprovedGuardRule struct {
	Limit int
}

var _ LocalizationAssignmentRule = (*LocalizationAssignmentApprovedGuardRule)(nil)

func (l *LocalizationAssignmentApprovedGuardRule) Check(item *LocalizationAssignment) []string {
	if item.Approved && item.Quantity > l.Limit {
		return []string{fmt.Sprintf("quantity %v exceeds %v while approved", item.Quantity, l.Limit)}
	}
	return []string{}
}

type LocalizationAssignmentRequiredTitleRule struct {
	Message string
}

var _ LocalizationAssignmentRule = (*LocalizationAssignmentRequiredTitleRule)(nil)

func (l *LocalizationAssignmentRequiredTitleRule) Check(item *LocalizationAssignment) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LocalizationAssignmentCodeLengthRule struct {
	MaxLength int
}

var _ LocalizationAssignmentRule = (*LocalizationAssignmentCodeLengthRule)(nil)

func (l *LocalizationAssignmentCodeLengthRule) Check(item *LocalizationAssignment) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LocalizationAssignmentRequiredCodeRule struct {
	Message string
}

var _ LocalizationAssignmentRule = (*LocalizationAssignmentRequiredCodeRule)(nil)

func (l *LocalizationAssignmentRequiredCodeRule) Check(item *LocalizationAssignment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LocalizationAssignmentValidator runs every rule of a localization assignment.
type LocalizationAssignmentValidator struct {
	Rules []LocalizationAssignmentRule
}

func (l *LocalizationAssignmentValidator) Validate(item *LocalizationAssignment) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LocalizationAssignmentValidator) RequireValid(item *LocalizationAssignment) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LocalizationAssignmentValidator) ValidateAll(items []*LocalizationAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLocalizationAssignmentValidator() *LocalizationAssignmentValidator {
	return &LocalizationAssignmentValidator{
		Rules: []LocalizationAssignmentRule{
			&LocalizationAssignmentRequiredExternalRefRule{Message: "localization assignment needs a value"},
			&LocalizationAssignmentApprovedGuardRule{Limit: 120},
			&LocalizationAssignmentRequiredTitleRule{Message: "localization assignment needs a value"},
			&LocalizationAssignmentCodeLengthRule{MaxLength: 120},
			&LocalizationAssignmentRequiredCodeRule{Message: "localization assignment needs an entry"},
		},
	}
}

// LocalizationAssignmentStore keeps localization assignments by code.
type LocalizationAssignmentStore interface {
	Find(code string) (*LocalizationAssignment, bool)
	Save(item *LocalizationAssignment)
	Remove(code string) bool
	List() []*LocalizationAssignment
}

// MemoryLocalizationAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryLocalizationAssignmentStore struct {
	Items map[string]*LocalizationAssignment
	Order []string
}

var _ LocalizationAssignmentStore = (*MemoryLocalizationAssignmentStore)(nil)

func (m *MemoryLocalizationAssignmentStore) Find(code string) (*LocalizationAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLocalizationAssignmentStore) Save(item *LocalizationAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLocalizationAssignmentStore) Remove(code string) bool {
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

func (m *MemoryLocalizationAssignmentStore) List() []*LocalizationAssignment {
	out := []*LocalizationAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLocalizationAssignmentStore() LocalizationAssignmentStore {
	return &MemoryLocalizationAssignmentStore{Items: map[string]*LocalizationAssignment{}, Order: []string{}}
}

// CachedLocalizationAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedLocalizationAssignmentStore struct {
	Inner  LocalizationAssignmentStore
	Cache  *cache.TTLCache[*LocalizationAssignment]
	Hits   int
	Misses int
}

var _ LocalizationAssignmentStore = (*CachedLocalizationAssignmentStore)(nil)

func (c *CachedLocalizationAssignmentStore) Find(code string) (*LocalizationAssignment, bool) {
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

func (c *CachedLocalizationAssignmentStore) Save(item *LocalizationAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLocalizationAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLocalizationAssignmentStore) List() []*LocalizationAssignment {
	return c.Inner.List()
}

func NewCachedLocalizationAssignmentStore(inner LocalizationAssignmentStore, ttl int, clockValue clock.Clock) LocalizationAssignmentStore {
	return &CachedLocalizationAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LocalizationAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LocalizationAssignmentQuery selects localization assignments. Empty fields match all.
type LocalizationAssignmentQuery struct {
	Locale      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (l *LocalizationAssignmentQuery) Matches(item *LocalizationAssignment) bool {
	if l.Locale != "" && text.Normalize(item.Locale) != text.Normalize(l.Locale) {
		return false
	}
	if item.Quantity < l.MinQuantity {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LocalizationAssignmentQuery) Apply(items []*LocalizationAssignment) []*LocalizationAssignment {
	matched := collections.Filter(items, func(candidate *LocalizationAssignment) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLocalizationAssignments(store LocalizationAssignmentStore, query *LocalizationAssignmentQuery) []*LocalizationAssignment {
	return query.Apply(store.List())
}

// LocalizationAssignmentView how screens and exports show a localization assignment.
type LocalizationAssignmentView struct {
	Code            string
	Title           string
	Approved        string
	ExternalRefText string
	Locale          string
	QuantityText    string
	StatusLabel     string
}

func ToLocalizationAssignmentView(item *LocalizationAssignment) *LocalizationAssignmentView {
	return &LocalizationAssignmentView{
		Code:            text.Truncate(item.Code, 80),
		Title:           item.Title,
		Approved:        fmt.Sprintf("%v", item.Approved),
		ExternalRefText: item.ExternalRef,
		Locale:          item.Locale,
		QuantityText:    strconv.Itoa(item.Quantity),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToLocalizationAssignmentViews(items []*LocalizationAssignment) []*LocalizationAssignmentView {
	views := []*LocalizationAssignmentView{}
	for _, item := range items {
		views = append(views, ToLocalizationAssignmentView(item))
	}
	return views
}

func SumLocalizationAssignmentView(view *LocalizationAssignmentView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedQuantity), nil
}

// LocalizationAssignmentReport totals of localization assignments by locale.
type LocalizationAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LocalizationAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LocalizationAssignmentReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"locale", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildLocalizationAssignmentReport(title string, items []*LocalizationAssignment, clockValue clock.Clock) *LocalizationAssignmentReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &LocalizationAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LocalizationAssignmentWorkflow moves localization assignments through their life cycle and keeps a journal
// of what it did.
type LocalizationAssignmentWorkflow struct {
	Store     LocalizationAssignmentStore
	Validator *LocalizationAssignmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *LocalizationAssignmentWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LocalizationAssignmentWorkflow) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization assignment %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LocalizationAssignmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LocalizationAssignmentWorkflow) Retire(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("localization assignment %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LocalizationAssignmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LocalizationAssignmentWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLocalizationAssignmentWorkflow(store LocalizationAssignmentStore, clockValue clock.Clock) *LocalizationAssignmentWorkflow {
	return &LocalizationAssignmentWorkflow{
		Store:     store,
		Validator: DefaultLocalizationAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeLocalizationAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeLocalizationAssignmentCode puts a localization assignment code in its canonical LA- form.
func NormalizeLocalizationAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LA-") {
		return clean
	}
	return fmt.Sprintf("LA-%v", strings.ReplaceAll(clean, " ", "-"))
}
