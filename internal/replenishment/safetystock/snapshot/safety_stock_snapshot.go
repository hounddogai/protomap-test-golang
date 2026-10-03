// Package snapshot holds the safety stock snapshot records of replenishment's safety stock work, and the
// rules, stores, and calculations around them.
package snapshot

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

// SafetyStockSnapshotStatus where a safety stock snapshot is in its life cycle.
type SafetyStockSnapshotStatus string

const (
	SafetyStockSnapshotStatusPlanned    SafetyStockSnapshotStatus = "planned"
	SafetyStockSnapshotStatusScheduled  SafetyStockSnapshotStatus = "scheduled"
	SafetyStockSnapshotStatusInProgress SafetyStockSnapshotStatus = "in_progress"
	SafetyStockSnapshotStatusCompleted  SafetyStockSnapshotStatus = "completed"
	SafetyStockSnapshotStatusCancelled  SafetyStockSnapshotStatus = "cancelled"
)

// SafetyStockSnapshot is a safety stock snapshot. Its code is unique within a tenant.
type SafetyStockSnapshot struct {
	Code       string
	Name       string
	WindowDays int
	Label      string
	Margin     float64
	Status     SafetyStockSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockSnapshot) IsTerminal() bool {
	switch s.Status {
	case SafetyStockSnapshotStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockSnapshot) CanMoveTo(next SafetyStockSnapshotStatus) bool {
	switch s.Status {
	case SafetyStockSnapshotStatusPlanned:
		switch next {
		case SafetyStockSnapshotStatusInProgress, SafetyStockSnapshotStatusCancelled:
			return true
		}
		return false
	case SafetyStockSnapshotStatusScheduled:
		return next == SafetyStockSnapshotStatusInProgress || next == SafetyStockSnapshotStatusCompleted
	case SafetyStockSnapshotStatusInProgress:
		return next == SafetyStockSnapshotStatusCompleted || next == SafetyStockSnapshotStatusCancelled
	case SafetyStockSnapshotStatusCompleted:
		return next == SafetyStockSnapshotStatusCancelled
	}
	return false
}

func (s *SafetyStockSnapshot) MoveTo(next SafetyStockSnapshotStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock snapshot %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *SafetyStockSnapshot) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *SafetyStockSnapshot) AdjustedExposure() float64 {
	return math.Round((float64(s.WindowDays)+s.Margin)*100) / 100
}

func (s *SafetyStockSnapshot) Copy() *SafetyStockSnapshot {
	return &SafetyStockSnapshot{
		Code:       s.Code,
		Name:       s.Name,
		WindowDays: s.WindowDays,
		Label:      s.Label,
		Margin:     s.Margin,
		Status:     s.Status,
	}
}

func (s *SafetyStockSnapshot) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSafetyStockSnapshot starts a safety stock snapshot in status planned.
func NewSafetyStockSnapshot(code string, name string) *SafetyStockSnapshot {
	return &SafetyStockSnapshot{
		Code:       code,
		Name:       name,
		WindowDays: 0,
		Label:      "",
		Margin:     0.0,
		Status:     SafetyStockSnapshotStatusPlanned,
	}
}

// SafetyStockSnapshotRule is a rule a safety stock snapshot must pass. Check returns its problems, or none.
type SafetyStockSnapshotRule interface {
	Check(item *SafetyStockSnapshot) []string
}

type SafetyStockSnapshotLabelLengthRule struct {
	MaxLength int
}

var _ SafetyStockSnapshotRule = (*SafetyStockSnapshotLabelLengthRule)(nil)

func (s *SafetyStockSnapshotLabelLengthRule) Check(item *SafetyStockSnapshot) []string {
	size := len(item.Label)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockSnapshotRequiredLabelRule struct {
	Message string
}

var _ SafetyStockSnapshotRule = (*SafetyStockSnapshotRequiredLabelRule)(nil)

func (s *SafetyStockSnapshotRequiredLabelRule) Check(item *SafetyStockSnapshot) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{s.Message}
	}
	return []string{}
}

type SafetyStockSnapshotAllowedCodeRule struct {
	Allowed []string
}

var _ SafetyStockSnapshotRule = (*SafetyStockSnapshotAllowedCodeRule)(nil)

func (s *SafetyStockSnapshotAllowedCodeRule) Check(item *SafetyStockSnapshot) []string {
	if len(s.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(s.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

type SafetyStockSnapshotCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockSnapshotRule = (*SafetyStockSnapshotCodeLengthRule)(nil)

func (s *SafetyStockSnapshotCodeLengthRule) Check(item *SafetyStockSnapshot) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockSnapshotNameLengthRule struct {
	MaxLength int
}

var _ SafetyStockSnapshotRule = (*SafetyStockSnapshotNameLengthRule)(nil)

func (s *SafetyStockSnapshotNameLengthRule) Check(item *SafetyStockSnapshot) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockSnapshotRequiredCodeRule struct {
	Message string
}

var _ SafetyStockSnapshotRule = (*SafetyStockSnapshotRequiredCodeRule)(nil)

func (s *SafetyStockSnapshotRequiredCodeRule) Check(item *SafetyStockSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockSnapshotValidator runs every rule of a safety stock snapshot.
type SafetyStockSnapshotValidator struct {
	Rules []SafetyStockSnapshotRule
}

func (s *SafetyStockSnapshotValidator) Validate(item *SafetyStockSnapshot) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SafetyStockSnapshotValidator) RequireValid(item *SafetyStockSnapshot) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockSnapshotValidator) ValidateAll(items []*SafetyStockSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockSnapshotValidator() *SafetyStockSnapshotValidator {
	return &SafetyStockSnapshotValidator{
		Rules: []SafetyStockSnapshotRule{
			&SafetyStockSnapshotLabelLengthRule{MaxLength: 64},
			&SafetyStockSnapshotRequiredLabelRule{Message: "safety stock snapshot needs a value"},
			&SafetyStockSnapshotAllowedCodeRule{Allowed: []string{"weighted", "lenient"}},
			&SafetyStockSnapshotCodeLengthRule{MaxLength: 86400},
			&SafetyStockSnapshotNameLengthRule{MaxLength: 16},
			&SafetyStockSnapshotRequiredCodeRule{Message: "safety stock snapshot needs a value"},
		},
	}
}

// SafetyStockSnapshotStore keeps safety stock snapshots by code.
type SafetyStockSnapshotStore interface {
	Find(code string) (*SafetyStockSnapshot, bool)
	Save(item *SafetyStockSnapshot)
	Remove(code string) bool
	List() []*SafetyStockSnapshot
}

// MemorySafetyStockSnapshotStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockSnapshotStore struct {
	Items map[string]*SafetyStockSnapshot
	Order []string
}

var _ SafetyStockSnapshotStore = (*MemorySafetyStockSnapshotStore)(nil)

func (m *MemorySafetyStockSnapshotStore) Find(code string) (*SafetyStockSnapshot, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockSnapshotStore) Save(item *SafetyStockSnapshot) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockSnapshotStore) Remove(code string) bool {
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

func (m *MemorySafetyStockSnapshotStore) List() []*SafetyStockSnapshot {
	out := []*SafetyStockSnapshot{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockSnapshotStore() SafetyStockSnapshotStore {
	return &MemorySafetyStockSnapshotStore{Items: map[string]*SafetyStockSnapshot{}, Order: []string{}}
}

// CachedSafetyStockSnapshotStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockSnapshotStore struct {
	Inner  SafetyStockSnapshotStore
	Cache  *cache.TTLCache[*SafetyStockSnapshot]
	Hits   int
	Misses int
}

var _ SafetyStockSnapshotStore = (*CachedSafetyStockSnapshotStore)(nil)

func (c *CachedSafetyStockSnapshotStore) Find(code string) (*SafetyStockSnapshot, bool) {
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

func (c *CachedSafetyStockSnapshotStore) Save(item *SafetyStockSnapshot) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockSnapshotStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockSnapshotStore) List() []*SafetyStockSnapshot {
	return c.Inner.List()
}

func NewCachedSafetyStockSnapshotStore(inner SafetyStockSnapshotStore, ttl int, clockValue clock.Clock) SafetyStockSnapshotStore {
	return &CachedSafetyStockSnapshotStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockSnapshot](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockSnapshotQuery selects safety stock snapshots. Empty fields match all.
type SafetyStockSnapshotQuery struct {
	Name          string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (s *SafetyStockSnapshotQuery) Matches(item *SafetyStockSnapshot) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.WindowDays < s.MinWindowDays {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockSnapshotQuery) Apply(items []*SafetyStockSnapshot) []*SafetyStockSnapshot {
	matched := collections.Filter(items, func(candidate *SafetyStockSnapshot) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockSnapshots(store SafetyStockSnapshotStore, query *SafetyStockSnapshotQuery) []*SafetyStockSnapshot {
	return query.Apply(store.List())
}

// SafetyStockSnapshotView how screens and exports show a safety stock snapshot.
type SafetyStockSnapshotView struct {
	CodeText       string
	Name           string
	WindowDaysText string
	Label          string
	MarginText     string
	StatusLabel    string
}

func ToSafetyStockSnapshotView(item *SafetyStockSnapshot) *SafetyStockSnapshotView {
	return &SafetyStockSnapshotView{
		CodeText:       text.Truncate(item.Code, 64),
		Name:           text.Truncate(item.Name, 80),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Label:          item.Label,
		MarginText:     strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockSnapshotViews(items []*SafetyStockSnapshot) []*SafetyStockSnapshotView {
	views := []*SafetyStockSnapshotView{}
	for _, item := range items {
		views = append(views, ToSafetyStockSnapshotView(item))
	}
	return views
}

func SumSafetyStockSnapshotView(view *SafetyStockSnapshotView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.MarginText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	return float64(parsedWindowDays) + parsedMargin, nil
}

// SafetyStockSnapshotReport totals of safety stock snapshots by name.
type SafetyStockSnapshotReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (s *SafetyStockSnapshotReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(s.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return s.Totals[key] })
	return collections.Take(ranked, count)
}

func (s *SafetyStockSnapshotReport) Render() string {
	tableValue := table.NewTable(s.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(s.Totals)) {
		total := s.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(s.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildSafetyStockSnapshotReport(title string, items []*SafetyStockSnapshot, clockValue clock.Clock) *SafetyStockSnapshotReport {
	groups := collections.GroupBy(items, func(entry *SafetyStockSnapshot) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *SafetyStockSnapshot) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &SafetyStockSnapshotReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// SafetyStockSnapshotManager moves safety stock snapshots through their life cycle and keeps a journal of
// what it did.
type SafetyStockSnapshotManager struct {
	Store     SafetyStockSnapshotStore
	Validator *SafetyStockSnapshotValidator
	Clock     clock.Clock
	Journal   []string
}

func (s *SafetyStockSnapshotManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SafetyStockSnapshotManager) Advance(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock snapshot %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SafetyStockSnapshotStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (s *SafetyStockSnapshotManager) Complete(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("safety stock snapshot %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SafetyStockSnapshotStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (s *SafetyStockSnapshotManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSafetyStockSnapshotManager(store SafetyStockSnapshotStore, clockValue clock.Clock) *SafetyStockSnapshotManager {
	return &SafetyStockSnapshotManager{
		Store:     store,
		Validator: DefaultSafetyStockSnapshotValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func SafetyStockSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeSafetyStockSnapshotLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeSafetyStockSnapshotCode puts a safety stock snapshot code in its canonical SSS- form.
func NormalizeSafetyStockSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSS-") {
		return clean
	}
	return fmt.Sprintf("SSS-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeSafetyStockSnapshot runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockSnapshot() int {
	policy := retry.DefaultPolicy("safety-stock-snapshot")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
