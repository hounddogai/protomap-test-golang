package manifest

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

// OnboardingMilestoneStatus where a onboarding milestone is in its life cycle.
type OnboardingMilestoneStatus string

const (
	OnboardingMilestoneStatusCreated   OnboardingMilestoneStatus = "created"
	OnboardingMilestoneStatusValidated OnboardingMilestoneStatus = "validated"
	OnboardingMilestoneStatusPublished OnboardingMilestoneStatus = "published"
	OnboardingMilestoneStatusRetired   OnboardingMilestoneStatus = "retired"
)

// OnboardingMilestone is one onboarding milestone, with what the planners need to act on it.
type OnboardingMilestone struct {
	Code         string
	Name         string
	GraceDays    int
	Weight       float64
	Notes        string
	UpdatedAt    int
	ReorderPoint int
	Region       string
	Attempts     int
	Label        string
	Description  string
	Status       OnboardingMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingMilestone) IsTerminal() bool {
	switch o.Status {
	case OnboardingMilestoneStatusRetired:
		return true
	}
	return false
}

func (o *OnboardingMilestone) CanMoveTo(next OnboardingMilestoneStatus) bool {
	switch o.Status {
	case OnboardingMilestoneStatusCreated:
		switch next {
		case OnboardingMilestoneStatusValidated, OnboardingMilestoneStatusPublished:
			return true
		}
		return false
	case OnboardingMilestoneStatusValidated:
		switch next {
		case OnboardingMilestoneStatusPublished, OnboardingMilestoneStatusRetired:
			return true
		}
		return false
	case OnboardingMilestoneStatusPublished:
		switch next {
		case OnboardingMilestoneStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingMilestone) MoveTo(next OnboardingMilestoneStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding milestone %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "onboarding milestone", o.Code)
}

func (o *OnboardingMilestone) NetExposure() float64 {
	return math.Round(float64(o.GraceDays)*float64(o.Attempts)*100) / 100
}

func (o *OnboardingMilestone) Copy() *OnboardingMilestone {
	return &OnboardingMilestone{
		Code:         o.Code,
		Name:         o.Name,
		GraceDays:    o.GraceDays,
		Weight:       o.Weight,
		Notes:        o.Notes,
		UpdatedAt:    o.UpdatedAt,
		ReorderPoint: o.ReorderPoint,
		Region:       o.Region,
		Attempts:     o.Attempts,
		Label:        o.Label,
		Description:  o.Description,
		Status:       o.Status,
	}
}

func (o *OnboardingMilestone) GroupKey() string {
	return text.Normalize(o.Region)
}

// NewOnboardingMilestone starts a onboarding milestone in status created.
func NewOnboardingMilestone(code string, name string) *OnboardingMilestone {
	return &OnboardingMilestone{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		Weight:       0.0,
		Notes:        "",
		UpdatedAt:    0,
		ReorderPoint: 0,
		Region:       "",
		Attempts:     0,
		Label:        "",
		Description:  "",
		Status:       OnboardingMilestoneStatusCreated,
	}
}

// OnboardingMilestoneRule is a rule a onboarding milestone must pass. Check returns its problems, or none.
type OnboardingMilestoneRule interface {
	Check(item *OnboardingMilestone) []string
}

type OnboardingMilestoneNameLengthRule struct {
	MaxLength int
}

var _ OnboardingMilestoneRule = (*OnboardingMilestoneNameLengthRule)(nil)

func (o *OnboardingMilestoneNameLengthRule) Check(item *OnboardingMilestone) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ OnboardingMilestoneRule = (*OnboardingMilestoneCodeLengthRule)(nil)

func (o *OnboardingMilestoneCodeLengthRule) Check(item *OnboardingMilestone) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingMilestoneUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ OnboardingMilestoneRule = (*OnboardingMilestoneUpdatedAtRangeRule)(nil)

func (o *OnboardingMilestoneUpdatedAtRangeRule) Check(item *OnboardingMilestone) []string {
	value := item.UpdatedAt
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("updated at %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingMilestoneRequiredNameRule struct {
	Message string
}

var _ OnboardingMilestoneRule = (*OnboardingMilestoneRequiredNameRule)(nil)

func (o *OnboardingMilestoneRequiredNameRule) Check(item *OnboardingMilestone) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OnboardingMilestoneValidator runs every rule of a onboarding milestone.
type OnboardingMilestoneValidator struct {
	Rules []OnboardingMilestoneRule
}

func (o *OnboardingMilestoneValidator) Validate(item *OnboardingMilestone) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingMilestoneValidator) RequireValid(item *OnboardingMilestone) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingMilestoneValidator) ValidateAll(items []*OnboardingMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingMilestoneValidator() *OnboardingMilestoneValidator {
	return &OnboardingMilestoneValidator{
		Rules: []OnboardingMilestoneRule{
			&OnboardingMilestoneNameLengthRule{MaxLength: 16},
			&OnboardingMilestoneCodeLengthRule{MaxLength: 255},
			&OnboardingMilestoneUpdatedAtRangeRule{Min: 1000, Max: 3600},
			&OnboardingMilestoneRequiredNameRule{Message: "onboarding milestone needs a value"},
		},
	}
}

// OnboardingMilestoneStore keeps onboarding milestones by code.
type OnboardingMilestoneStore interface {
	Find(code string) (*OnboardingMilestone, bool)
	Save(item *OnboardingMilestone)
	Remove(code string) bool
	List() []*OnboardingMilestone
}

// MemoryOnboardingMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingMilestoneStore struct {
	Items map[string]*OnboardingMilestone
	Order []string
}

var _ OnboardingMilestoneStore = (*MemoryOnboardingMilestoneStore)(nil)

func (m *MemoryOnboardingMilestoneStore) Find(code string) (*OnboardingMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingMilestoneStore) Save(item *OnboardingMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingMilestoneStore) Remove(code string) bool {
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

func (m *MemoryOnboardingMilestoneStore) List() []*OnboardingMilestone {
	out := []*OnboardingMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingMilestoneStore() OnboardingMilestoneStore {
	return &MemoryOnboardingMilestoneStore{Items: map[string]*OnboardingMilestone{}, Order: []string{}}
}

// CachedOnboardingMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingMilestoneStore struct {
	Inner  OnboardingMilestoneStore
	Cache  *cache.TTLCache[*OnboardingMilestone]
	Hits   int
	Misses int
}

var _ OnboardingMilestoneStore = (*CachedOnboardingMilestoneStore)(nil)

func (c *CachedOnboardingMilestoneStore) Find(code string) (*OnboardingMilestone, bool) {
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

func (c *CachedOnboardingMilestoneStore) Save(item *OnboardingMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingMilestoneStore) List() []*OnboardingMilestone {
	return c.Inner.List()
}

func NewCachedOnboardingMilestoneStore(inner OnboardingMilestoneStore, ttl int, clockValue clock.Clock) OnboardingMilestoneStore {
	return &CachedOnboardingMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingMilestoneQuery selects onboarding milestones. Empty fields match all.
type OnboardingMilestoneQuery struct {
	Region       string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (o *OnboardingMilestoneQuery) Matches(item *OnboardingMilestone) bool {
	if o.Region != "" && text.Normalize(item.Region) != text.Normalize(o.Region) {
		return false
	}
	if item.GraceDays < o.MinGraceDays {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingMilestoneQuery) Apply(items []*OnboardingMilestone) []*OnboardingMilestone {
	matched := collections.Filter(items, func(candidate *OnboardingMilestone) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingMilestones(store OnboardingMilestoneStore, query *OnboardingMilestoneQuery) []*OnboardingMilestone {
	return query.Apply(store.List())
}

// OnboardingMilestoneView how screens and exports show a onboarding milestone.
type OnboardingMilestoneView struct {
	Code             string
	NameText         string
	GraceDaysText    string
	WeightText       string
	Notes            string
	UpdatedAt        string
	ReorderPointText string
	RegionText       string
	Attempts         string
	Label            string
	DescriptionText  string
	StatusLabel      string
}

func ToOnboardingMilestoneView(item *OnboardingMilestone) *OnboardingMilestoneView {
	return &OnboardingMilestoneView{
		Code:             text.Truncate(item.Code, 40),
		NameText:         item.Name,
		GraceDaysText:    strconv.Itoa(item.GraceDays),
		WeightText:       strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Notes:            item.Notes,
		UpdatedAt:        strconv.Itoa(item.UpdatedAt),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		RegionText:       item.Region,
		Attempts:         strconv.Itoa(item.Attempts),
		Label:            item.Label,
		DescriptionText:  item.Description,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingMilestoneViews(items []*OnboardingMilestone) []*OnboardingMilestoneView {
	views := []*OnboardingMilestoneView{}
	for _, item := range items {
		views = append(views, ToOnboardingMilestoneView(item))
	}
	return views
}

func SumOnboardingMilestoneView(view *OnboardingMilestoneView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return float64(parsedGraceDays) + parsedWeight + float64(parsedUpdatedAt), nil
}

// OnboardingMilestoneReport totals of onboarding milestones by region.
type OnboardingMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingMilestoneReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOnboardingMilestoneReport(title string, items []*OnboardingMilestone, clockValue clock.Clock) *OnboardingMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &OnboardingMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OnboardingMilestoneCoordinator moves onboarding milestones through their life cycle and keeps a journal of
// what it did.
type OnboardingMilestoneCoordinator struct {
	Store     OnboardingMilestoneStore
	Validator *OnboardingMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OnboardingMilestoneCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingMilestoneCoordinator) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding milestone %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingMilestoneStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OnboardingMilestoneCoordinator) Finish(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding milestone %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingMilestoneStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OnboardingMilestoneCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOnboardingMilestoneCoordinator(store OnboardingMilestoneStore, clockValue clock.Clock) *OnboardingMilestoneCoordinator {
	return &OnboardingMilestoneCoordinator{
		Store:     store,
		Validator: DefaultOnboardingMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeOnboardingMilestoneCode puts a onboarding milestone code in its canonical OM- form.
func NormalizeOnboardingMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OM-") {
		return clean
	}
	return fmt.Sprintf("OM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func OnboardingMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.72
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeOnboardingMilestoneLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyOnboardingMilestone names the band a onboarding milestone score falls in.
func ClassifyOnboardingMilestone(score float64) string {
	if score < 1.3 {
		return "elevated"
	}
	if score < 54.4 {
		return "medium"
	}
	if score < 69.5 {
		return "critical"
	}
	if score < 87.5 {
		return "low"
	}
	return "ok"
}
