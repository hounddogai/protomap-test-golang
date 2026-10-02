package agreement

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

// ManualCatalogFeedProfileStatus where a manual catalog feed profile is in its life cycle.
type ManualCatalogFeedProfileStatus string

const (
	ManualCatalogFeedProfileStatusPlanned    ManualCatalogFeedProfileStatus = "planned"
	ManualCatalogFeedProfileStatusScheduled  ManualCatalogFeedProfileStatus = "scheduled"
	ManualCatalogFeedProfileStatusInProgress ManualCatalogFeedProfileStatus = "in_progress"
	ManualCatalogFeedProfileStatusCompleted  ManualCatalogFeedProfileStatus = "completed"
	ManualCatalogFeedProfileStatusCancelled  ManualCatalogFeedProfileStatus = "cancelled"
)

// ManualCatalogFeedProfile is one manual catalog feed profile, with what the planners need to act on it.
type ManualCatalogFeedProfile struct {
	Code         string
	Label        string
	Active       bool
	Threshold    float64
	ExternalRef  string
	CreatedAt    int
	ReorderPoint int
	Archived     bool
	WindowDays   int
	Cost         float64
	LeadTimeDays int
	Status       ManualCatalogFeedProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualCatalogFeedProfile) IsTerminal() bool {
	switch m.Status {
	case ManualCatalogFeedProfileStatusCancelled:
		return true
	}
	return false
}

func (m *ManualCatalogFeedProfile) CanMoveTo(next ManualCatalogFeedProfileStatus) bool {
	switch m.Status {
	case ManualCatalogFeedProfileStatusPlanned:
		return next == ManualCatalogFeedProfileStatusCompleted || next == ManualCatalogFeedProfileStatusCancelled
	case ManualCatalogFeedProfileStatusScheduled:
		switch next {
		case ManualCatalogFeedProfileStatusInProgress, ManualCatalogFeedProfileStatusCompleted:
			return true
		}
		return false
	case ManualCatalogFeedProfileStatusInProgress:
		return next == ManualCatalogFeedProfileStatusCancelled
	case ManualCatalogFeedProfileStatusCompleted:
		return next == ManualCatalogFeedProfileStatusCancelled
	}
	return false
}

func (m *ManualCatalogFeedProfile) MoveTo(next ManualCatalogFeedProfileStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual catalog feed profile %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.CreatedAt = int(time.Now().Unix())
	return nil
}

func (m *ManualCatalogFeedProfile) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Label)
}

func (m *ManualCatalogFeedProfile) WeightedValue() float64 {
	return math.Round(m.Cost*float64(m.WindowDays)*100) / 100
}

func (m *ManualCatalogFeedProfile) Copy() *ManualCatalogFeedProfile {
	return &ManualCatalogFeedProfile{
		Code:         m.Code,
		Label:        m.Label,
		Active:       m.Active,
		Threshold:    m.Threshold,
		ExternalRef:  m.ExternalRef,
		CreatedAt:    m.CreatedAt,
		ReorderPoint: m.ReorderPoint,
		Archived:     m.Archived,
		WindowDays:   m.WindowDays,
		Cost:         m.Cost,
		LeadTimeDays: m.LeadTimeDays,
		Status:       m.Status,
	}
}

func (m *ManualCatalogFeedProfile) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualCatalogFeedProfile starts a manual catalog feed profile in status planned.
func NewManualCatalogFeedProfile(code string, label string) *ManualCatalogFeedProfile {
	return &ManualCatalogFeedProfile{
		Code:         code,
		Label:        label,
		Active:       false,
		Threshold:    0.0,
		ExternalRef:  "",
		CreatedAt:    0,
		ReorderPoint: 0,
		Archived:     false,
		WindowDays:   0,
		Cost:         0.0,
		LeadTimeDays: 0,
		Status:       ManualCatalogFeedProfileStatusPlanned,
	}
}

// ManualCatalogFeedProfileRule is a rule a manual catalog feed profile must pass. Check returns its problems,
// or none.
type ManualCatalogFeedProfileRule interface {
	Check(item *ManualCatalogFeedProfile) []string
}

type ManualCatalogFeedProfileRequiredLabelRule struct {
	Message string
}

var _ ManualCatalogFeedProfileRule = (*ManualCatalogFeedProfileRequiredLabelRule)(nil)

func (m *ManualCatalogFeedProfileRequiredLabelRule) Check(item *ManualCatalogFeedProfile) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualCatalogFeedProfileRequiredExternalRefRule struct {
	Message string
}

var _ ManualCatalogFeedProfileRule = (*ManualCatalogFeedProfileRequiredExternalRefRule)(nil)

func (m *ManualCatalogFeedProfileRequiredExternalRefRule) Check(item *ManualCatalogFeedProfile) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualCatalogFeedProfileExternalRefLengthRule struct {
	MaxLength int
}

var _ ManualCatalogFeedProfileRule = (*ManualCatalogFeedProfileExternalRefLengthRule)(nil)

func (m *ManualCatalogFeedProfileExternalRefLengthRule) Check(item *ManualCatalogFeedProfile) []string {
	size := len(item.ExternalRef)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualCatalogFeedProfileValidator runs every rule of a manual catalog feed profile.
type ManualCatalogFeedProfileValidator struct {
	Rules []ManualCatalogFeedProfileRule
}

func (m *ManualCatalogFeedProfileValidator) Validate(item *ManualCatalogFeedProfile) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualCatalogFeedProfileValidator) RequireValid(item *ManualCatalogFeedProfile) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualCatalogFeedProfileValidator) ValidateAll(items []*ManualCatalogFeedProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualCatalogFeedProfileValidator() *ManualCatalogFeedProfileValidator {
	return &ManualCatalogFeedProfileValidator{
		Rules: []ManualCatalogFeedProfileRule{
			&ManualCatalogFeedProfileRequiredLabelRule{Message: "manual catalog feed profile needs a value"},
			&ManualCatalogFeedProfileRequiredExternalRefRule{
				Message: "manual catalog feed profile needs an entry",
			},
			&ManualCatalogFeedProfileExternalRefLengthRule{MaxLength: 16},
		},
	}
}

// ManualCatalogFeedProfileStore keeps manual catalog feed profiles by code.
type ManualCatalogFeedProfileStore interface {
	Find(code string) (*ManualCatalogFeedProfile, bool)
	Save(item *ManualCatalogFeedProfile)
	Remove(code string) bool
	List() []*ManualCatalogFeedProfile
}

// MemoryManualCatalogFeedProfileStore keeps records in memory, in the order they were first saved.
type MemoryManualCatalogFeedProfileStore struct {
	Items map[string]*ManualCatalogFeedProfile
	Order []string
}

var _ ManualCatalogFeedProfileStore = (*MemoryManualCatalogFeedProfileStore)(nil)

func (m *MemoryManualCatalogFeedProfileStore) Find(code string) (*ManualCatalogFeedProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualCatalogFeedProfileStore) Save(item *ManualCatalogFeedProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualCatalogFeedProfileStore) Remove(code string) bool {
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

func (m *MemoryManualCatalogFeedProfileStore) List() []*ManualCatalogFeedProfile {
	out := []*ManualCatalogFeedProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualCatalogFeedProfileStore() ManualCatalogFeedProfileStore {
	return &MemoryManualCatalogFeedProfileStore{
		Items: map[string]*ManualCatalogFeedProfile{},
		Order: []string{},
	}
}

// CachedManualCatalogFeedProfileStore serves reads from a short-lived cache in front of another store.
type CachedManualCatalogFeedProfileStore struct {
	Inner  ManualCatalogFeedProfileStore
	Cache  *cache.TTLCache[*ManualCatalogFeedProfile]
	Hits   int
	Misses int
}

var _ ManualCatalogFeedProfileStore = (*CachedManualCatalogFeedProfileStore)(nil)

func (c *CachedManualCatalogFeedProfileStore) Find(code string) (*ManualCatalogFeedProfile, bool) {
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

func (c *CachedManualCatalogFeedProfileStore) Save(item *ManualCatalogFeedProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualCatalogFeedProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualCatalogFeedProfileStore) List() []*ManualCatalogFeedProfile {
	return c.Inner.List()
}

func NewCachedManualCatalogFeedProfileStore(inner ManualCatalogFeedProfileStore, ttl int, clockValue clock.Clock) ManualCatalogFeedProfileStore {
	return &CachedManualCatalogFeedProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualCatalogFeedProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualCatalogFeedProfileQuery selects manual catalog feed profiles. Empty fields match all.
type ManualCatalogFeedProfileQuery struct {
	Label        string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (m *ManualCatalogFeedProfileQuery) Matches(item *ManualCatalogFeedProfile) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.Threshold < m.MinThreshold {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualCatalogFeedProfileQuery) Apply(items []*ManualCatalogFeedProfile) []*ManualCatalogFeedProfile {
	matched := collections.Filter(items, func(candidate *ManualCatalogFeedProfile) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualCatalogFeedProfiles(store ManualCatalogFeedProfileStore, query *ManualCatalogFeedProfileQuery) []*ManualCatalogFeedProfile {
	return query.Apply(store.List())
}

// ManualCatalogFeedProfileView how screens and exports show a manual catalog feed profile.
type ManualCatalogFeedProfileView struct {
	CodeText         string
	LabelText        string
	Active           string
	Threshold        string
	ExternalRefText  string
	CreatedAtText    string
	ReorderPoint     string
	Archived         string
	WindowDays       string
	Cost             string
	LeadTimeDaysText string
	StatusLabel      string
}

func ToManualCatalogFeedProfileView(item *ManualCatalogFeedProfile) *ManualCatalogFeedProfileView {
	return &ManualCatalogFeedProfileView{
		CodeText:         item.Code,
		LabelText:        item.Label,
		Active:           fmt.Sprintf("%v", item.Active),
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		ExternalRefText:  text.Truncate(item.ExternalRef, 40),
		CreatedAtText:    strconv.Itoa(item.CreatedAt),
		ReorderPoint:     strconv.Itoa(item.ReorderPoint),
		Archived:         fmt.Sprintf("%v", item.Archived),
		WindowDays:       strconv.Itoa(item.WindowDays),
		Cost:             strconv.FormatFloat(item.Cost, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToManualCatalogFeedProfileViews(items []*ManualCatalogFeedProfile) []*ManualCatalogFeedProfileView {
	views := []*ManualCatalogFeedProfileView{}
	for _, item := range items {
		views = append(views, ToManualCatalogFeedProfileView(item))
	}
	return views
}

func SumManualCatalogFeedProfileView(view *ManualCatalogFeedProfileView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return parsedThreshold + float64(parsedCreatedAt) + float64(parsedReorderPoint), nil
}

// ManualCatalogFeedProfileReport totals of manual catalog feed profiles by label.
type ManualCatalogFeedProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualCatalogFeedProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualCatalogFeedProfileReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualCatalogFeedProfileReport(title string, items []*ManualCatalogFeedProfile, clockValue clock.Clock) *ManualCatalogFeedProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &ManualCatalogFeedProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualCatalogFeedProfileManager moves manual catalog feed profiles through their life cycle and keeps a
// journal of what it did.
type ManualCatalogFeedProfileManager struct {
	Store     ManualCatalogFeedProfileStore
	Validator *ManualCatalogFeedProfileValidator
	Clock     clock.Clock
	Journal   []string
}

func (m *ManualCatalogFeedProfileManager) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualCatalogFeedProfileManager) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual catalog feed profile %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualCatalogFeedProfileStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (m *ManualCatalogFeedProfileManager) Finish(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual catalog feed profile %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualCatalogFeedProfileStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (m *ManualCatalogFeedProfileManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualCatalogFeedProfileManager(store ManualCatalogFeedProfileStore, clockValue clock.Clock) *ManualCatalogFeedProfileManager {
	return &ManualCatalogFeedProfileManager{
		Store:     store,
		Validator: DefaultManualCatalogFeedProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ManualCatalogFeedProfileBudgetFit counts how many amounts fit in a budget of 91351.0, in order.
func ManualCatalogFeedProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 91351.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualCatalogFeedProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.56
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
