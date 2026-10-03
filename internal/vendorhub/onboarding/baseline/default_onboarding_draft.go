package baseline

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

// DefaultOnboardingDraftStatus where a default onboarding draft is in its life cycle.
type DefaultOnboardingDraftStatus string

const (
	DefaultOnboardingDraftStatusOpen     DefaultOnboardingDraftStatus = "open"
	DefaultOnboardingDraftStatusInReview DefaultOnboardingDraftStatus = "in_review"
	DefaultOnboardingDraftStatusResolved DefaultOnboardingDraftStatus = "resolved"
	DefaultOnboardingDraftStatusReopened DefaultOnboardingDraftStatus = "reopened"
	DefaultOnboardingDraftStatusArchived DefaultOnboardingDraftStatus = "archived"
)

// DefaultOnboardingDraft is a default onboarding draft. Its code is unique within a tenant.
type DefaultOnboardingDraft struct {
	Code        string
	Name        string
	Attempts    int
	Timezone    string
	MarginRate  float64
	ExternalRef string
	BatchSize   int
	Quantity    int
	Sequence    int
	Phone       string
	Status      DefaultOnboardingDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultOnboardingDraft) IsTerminal() bool {
	switch d.Status {
	case DefaultOnboardingDraftStatusArchived:
		return true
	}
	return false
}

func (d *DefaultOnboardingDraft) CanMoveTo(next DefaultOnboardingDraftStatus) bool {
	switch d.Status {
	case DefaultOnboardingDraftStatusOpen:
		switch next {
		case DefaultOnboardingDraftStatusInReview:
			return true
		}
		return false
	case DefaultOnboardingDraftStatusInReview:
		return next == DefaultOnboardingDraftStatusArchived
	case DefaultOnboardingDraftStatusResolved:
		return next == DefaultOnboardingDraftStatusReopened
	case DefaultOnboardingDraftStatusReopened:
		switch next {
		case DefaultOnboardingDraftStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (d *DefaultOnboardingDraft) MoveTo(next DefaultOnboardingDraftStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default onboarding draft %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DefaultOnboardingDraft) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DefaultOnboardingDraft) AdjustedValue() float64 {
	return math.Round((float64(d.Quantity)-float64(d.BatchSize))*100) / 100
}

func (d *DefaultOnboardingDraft) Copy() *DefaultOnboardingDraft {
	return &DefaultOnboardingDraft{
		Code:        d.Code,
		Name:        d.Name,
		Attempts:    d.Attempts,
		Timezone:    d.Timezone,
		MarginRate:  d.MarginRate,
		ExternalRef: d.ExternalRef,
		BatchSize:   d.BatchSize,
		Quantity:    d.Quantity,
		Sequence:    d.Sequence,
		Phone:       d.Phone,
		Status:      d.Status,
	}
}

func (d *DefaultOnboardingDraft) GroupKey() string {
	return text.Normalize(d.Name)
}

// NewDefaultOnboardingDraft starts a default onboarding draft in status open.
func NewDefaultOnboardingDraft(code string, name string) *DefaultOnboardingDraft {
	return &DefaultOnboardingDraft{
		Code:        code,
		Name:        name,
		Attempts:    0,
		Timezone:    "",
		MarginRate:  0.0,
		ExternalRef: "",
		BatchSize:   0,
		Quantity:    0,
		Sequence:    0,
		Phone:       "",
		Status:      DefaultOnboardingDraftStatusOpen,
	}
}

// DefaultOnboardingDraftRule is a rule a default onboarding draft must pass. Check returns its problems, or
// none.
type DefaultOnboardingDraftRule interface {
	Check(item *DefaultOnboardingDraft) []string
}

type DefaultOnboardingDraftQuantityRangeRule struct {
	Min int
	Max int
}

var _ DefaultOnboardingDraftRule = (*DefaultOnboardingDraftQuantityRangeRule)(nil)

func (d *DefaultOnboardingDraftQuantityRangeRule) Check(item *DefaultOnboardingDraft) []string {
	value := item.Quantity
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, d.Max))
	}
	return problems
}

type DefaultOnboardingDraftTimezoneLengthRule struct {
	MaxLength int
}

var _ DefaultOnboardingDraftRule = (*DefaultOnboardingDraftTimezoneLengthRule)(nil)

func (d *DefaultOnboardingDraftTimezoneLengthRule) Check(item *DefaultOnboardingDraft) []string {
	size := len(item.Timezone)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultOnboardingDraftNameLengthRule struct {
	MaxLength int
}

var _ DefaultOnboardingDraftRule = (*DefaultOnboardingDraftNameLengthRule)(nil)

func (d *DefaultOnboardingDraftNameLengthRule) Check(item *DefaultOnboardingDraft) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultOnboardingDraftCodeLengthRule struct {
	MaxLength int
}

var _ DefaultOnboardingDraftRule = (*DefaultOnboardingDraftCodeLengthRule)(nil)

func (d *DefaultOnboardingDraftCodeLengthRule) Check(item *DefaultOnboardingDraft) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DefaultOnboardingDraftRequiredNameRule struct {
	Message string
}

var _ DefaultOnboardingDraftRule = (*DefaultOnboardingDraftRequiredNameRule)(nil)

func (d *DefaultOnboardingDraftRequiredNameRule) Check(item *DefaultOnboardingDraft) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DefaultOnboardingDraftValidator runs every rule of a default onboarding draft.
type DefaultOnboardingDraftValidator struct {
	Rules []DefaultOnboardingDraftRule
}

func (d *DefaultOnboardingDraftValidator) Validate(item *DefaultOnboardingDraft) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DefaultOnboardingDraftValidator) RequireValid(item *DefaultOnboardingDraft) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DefaultOnboardingDraftValidator) ValidateAll(items []*DefaultOnboardingDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDefaultOnboardingDraftValidator() *DefaultOnboardingDraftValidator {
	return &DefaultOnboardingDraftValidator{
		Rules: []DefaultOnboardingDraftRule{
			&DefaultOnboardingDraftQuantityRangeRule{Min: 80, Max: 3600},
			&DefaultOnboardingDraftTimezoneLengthRule{MaxLength: 3600},
			&DefaultOnboardingDraftNameLengthRule{MaxLength: 32},
			&DefaultOnboardingDraftCodeLengthRule{MaxLength: 16},
			&DefaultOnboardingDraftRequiredNameRule{Message: "default onboarding draft needs an entry"},
		},
	}
}

// DefaultOnboardingDraftStore keeps default onboarding drafts by code.
type DefaultOnboardingDraftStore interface {
	Find(code string) (*DefaultOnboardingDraft, bool)
	Save(item *DefaultOnboardingDraft)
	Remove(code string) bool
	List() []*DefaultOnboardingDraft
}

// MemoryDefaultOnboardingDraftStore keeps records in memory, in the order they were first saved.
type MemoryDefaultOnboardingDraftStore struct {
	Items map[string]*DefaultOnboardingDraft
	Order []string
}

var _ DefaultOnboardingDraftStore = (*MemoryDefaultOnboardingDraftStore)(nil)

func (m *MemoryDefaultOnboardingDraftStore) Find(code string) (*DefaultOnboardingDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDefaultOnboardingDraftStore) Save(item *DefaultOnboardingDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDefaultOnboardingDraftStore) Remove(code string) bool {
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

func (m *MemoryDefaultOnboardingDraftStore) List() []*DefaultOnboardingDraft {
	out := []*DefaultOnboardingDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDefaultOnboardingDraftStore() DefaultOnboardingDraftStore {
	return &MemoryDefaultOnboardingDraftStore{Items: map[string]*DefaultOnboardingDraft{}, Order: []string{}}
}

// CachedDefaultOnboardingDraftStore serves reads from a short-lived cache in front of another store.
type CachedDefaultOnboardingDraftStore struct {
	Inner  DefaultOnboardingDraftStore
	Cache  *cache.TTLCache[*DefaultOnboardingDraft]
	Hits   int
	Misses int
}

var _ DefaultOnboardingDraftStore = (*CachedDefaultOnboardingDraftStore)(nil)

func (c *CachedDefaultOnboardingDraftStore) Find(code string) (*DefaultOnboardingDraft, bool) {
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

func (c *CachedDefaultOnboardingDraftStore) Save(item *DefaultOnboardingDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDefaultOnboardingDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDefaultOnboardingDraftStore) List() []*DefaultOnboardingDraft {
	return c.Inner.List()
}

func NewCachedDefaultOnboardingDraftStore(inner DefaultOnboardingDraftStore, ttl int, clockValue clock.Clock) DefaultOnboardingDraftStore {
	return &CachedDefaultOnboardingDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DefaultOnboardingDraft](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DefaultOnboardingDraftQuery selects default onboarding drafts. Empty fields match all.
type DefaultOnboardingDraftQuery struct {
	Name        string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (d *DefaultOnboardingDraftQuery) Matches(item *DefaultOnboardingDraft) bool {
	if d.Name != "" && text.Normalize(item.Name) != text.Normalize(d.Name) {
		return false
	}
	if item.Sequence < d.MinSequence {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DefaultOnboardingDraftQuery) Apply(items []*DefaultOnboardingDraft) []*DefaultOnboardingDraft {
	matched := collections.Filter(items, func(candidate *DefaultOnboardingDraft) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDefaultOnboardingDrafts(store DefaultOnboardingDraftStore, query *DefaultOnboardingDraftQuery) []*DefaultOnboardingDraft {
	return query.Apply(store.List())
}

// DefaultOnboardingDraftView how screens and exports show a default onboarding draft.
type DefaultOnboardingDraftView struct {
	CodeText     string
	Name         string
	Attempts     string
	Timezone     string
	MarginRate   string
	ExternalRef  string
	BatchSize    string
	Quantity     string
	SequenceText string
	PhoneText    string
	StatusLabel  string
}

func ToDefaultOnboardingDraftView(item *DefaultOnboardingDraft) *DefaultOnboardingDraftView {
	return &DefaultOnboardingDraftView{
		CodeText:     item.Code,
		Name:         item.Name,
		Attempts:     strconv.Itoa(item.Attempts),
		Timezone:     text.Truncate(item.Timezone, 120),
		MarginRate:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		ExternalRef:  item.ExternalRef,
		BatchSize:    strconv.Itoa(item.BatchSize),
		Quantity:     strconv.Itoa(item.Quantity),
		SequenceText: strconv.Itoa(item.Sequence),
		PhoneText:    item.Phone,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToDefaultOnboardingDraftViews(items []*DefaultOnboardingDraft) []*DefaultOnboardingDraftView {
	views := []*DefaultOnboardingDraftView{}
	for _, item := range items {
		views = append(views, ToDefaultOnboardingDraftView(item))
	}
	return views
}

func SumDefaultOnboardingDraftView(view *DefaultOnboardingDraftView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedAttempts) + parsedMarginRate + float64(parsedBatchSize), nil
}

// DefaultOnboardingDraftReport totals of default onboarding drafts by name.
type DefaultOnboardingDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DefaultOnboardingDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DefaultOnboardingDraftReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDefaultOnboardingDraftReport(title string, items []*DefaultOnboardingDraft, clockValue clock.Clock) *DefaultOnboardingDraftReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &DefaultOnboardingDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// DefaultOnboardingDraftCoordinator moves default onboarding drafts through their life cycle and keeps a
// journal of what it did.
type DefaultOnboardingDraftCoordinator struct {
	Store     DefaultOnboardingDraftStore
	Validator *DefaultOnboardingDraftValidator
	Clock     clock.Clock
	Journal   []string
}

func (d *DefaultOnboardingDraftCoordinator) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DefaultOnboardingDraftCoordinator) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default onboarding draft %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DefaultOnboardingDraftStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (d *DefaultOnboardingDraftCoordinator) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("default onboarding draft %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DefaultOnboardingDraftStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (d *DefaultOnboardingDraftCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDefaultOnboardingDraftCoordinator(store DefaultOnboardingDraftStore, clockValue clock.Clock) *DefaultOnboardingDraftCoordinator {
	return &DefaultOnboardingDraftCoordinator{
		Store:     store,
		Validator: DefaultDefaultOnboardingDraftValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func DefaultOnboardingDraftSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func DefaultOnboardingDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeDefaultOnboardingDraftCode puts a default onboarding draft code in its canonical DOD- form.
func NormalizeDefaultOnboardingDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DOD-") {
		return clean
	}
	return fmt.Sprintf("DOD-%v", strings.ReplaceAll(clean, " ", "-"))
}
