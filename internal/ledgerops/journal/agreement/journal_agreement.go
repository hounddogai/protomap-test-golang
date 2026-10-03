// Package agreement holds the journal agreement records of ledgerops's journal work, and the rules, stores,
// and calculations around them.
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalAgreementStatus where a journal agreement is in its life cycle.
type JournalAgreementStatus string

const (
	JournalAgreementStatusProposed  JournalAgreementStatus = "proposed"
	JournalAgreementStatusApproved  JournalAgreementStatus = "approved"
	JournalAgreementStatusRejected  JournalAgreementStatus = "rejected"
	JournalAgreementStatusWithdrawn JournalAgreementStatus = "withdrawn"
)

// JournalAgreement is a journal agreement as the journal team keeps it.
type JournalAgreement struct {
	Code        string
	Title       string
	UpdatedAt   int
	Minimum     float64
	Notes       string
	Visible     bool
	Threshold   float64
	SKU         string
	Revision    int
	Description string
	Pinned      bool
	Status      JournalAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalAgreement) IsTerminal() bool {
	switch j.Status {
	case JournalAgreementStatusWithdrawn:
		return true
	}
	return false
}

func (j *JournalAgreement) CanMoveTo(next JournalAgreementStatus) bool {
	switch j.Status {
	case JournalAgreementStatusProposed:
		switch next {
		case JournalAgreementStatusRejected, JournalAgreementStatusWithdrawn:
			return true
		}
		return false
	case JournalAgreementStatusApproved:
		return next == JournalAgreementStatusRejected || next == JournalAgreementStatusWithdrawn
	case JournalAgreementStatusRejected:
		switch next {
		case JournalAgreementStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (j *JournalAgreement) MoveTo(next JournalAgreementStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal agreement %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.UpdatedAt = int(time.Now().Unix())
	j.Revision += 1
	return nil
}

func (j *JournalAgreement) Label() string {
	return fmt.Sprintf("%v: %v", j.Code, j.Title)
}

func (j *JournalAgreement) NetVolume() float64 {
	return math.Round((float64(j.Revision)+float64(j.UpdatedAt))*100) / 100
}

func (j *JournalAgreement) Copy() *JournalAgreement {
	return &JournalAgreement{
		Code:        j.Code,
		Title:       j.Title,
		UpdatedAt:   j.UpdatedAt,
		Minimum:     j.Minimum,
		Notes:       j.Notes,
		Visible:     j.Visible,
		Threshold:   j.Threshold,
		SKU:         j.SKU,
		Revision:    j.Revision,
		Description: j.Description,
		Pinned:      j.Pinned,
		Status:      j.Status,
	}
}

func (j *JournalAgreement) GroupKey() string {
	return text.Normalize(j.Title)
}

// NewJournalAgreement starts a journal agreement in status proposed.
func NewJournalAgreement(code string, title string) *JournalAgreement {
	return &JournalAgreement{
		Code:        code,
		Title:       title,
		UpdatedAt:   0,
		Minimum:     0.0,
		Notes:       "",
		Visible:     false,
		Threshold:   0.0,
		SKU:         "",
		Revision:    0,
		Description: "",
		Pinned:      false,
		Status:      JournalAgreementStatusProposed,
	}
}

// JournalAgreementRule is a rule a journal agreement must pass. Check returns its problems, or none.
type JournalAgreementRule interface {
	Check(item *JournalAgreement) []string
}

type JournalAgreementTitleLengthRule struct {
	MaxLength int
}

var _ JournalAgreementRule = (*JournalAgreementTitleLengthRule)(nil)

func (j *JournalAgreementTitleLengthRule) Check(item *JournalAgreement) []string {
	size := len(item.Title)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalAgreementRequiredCodeRule struct {
	Message string
}

var _ JournalAgreementRule = (*JournalAgreementRequiredCodeRule)(nil)

func (j *JournalAgreementRequiredCodeRule) Check(item *JournalAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalAgreementSKULengthRule struct {
	MaxLength int
}

var _ JournalAgreementRule = (*JournalAgreementSKULengthRule)(nil)

func (j *JournalAgreementSKULengthRule) Check(item *JournalAgreement) []string {
	size := len(item.SKU)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalAgreementVisibleGuardRule struct {
	Limit int
}

var _ JournalAgreementRule = (*JournalAgreementVisibleGuardRule)(nil)

func (j *JournalAgreementVisibleGuardRule) Check(item *JournalAgreement) []string {
	if item.Visible && item.UpdatedAt > j.Limit {
		return []string{fmt.Sprintf("updated at %v exceeds %v while visible", item.UpdatedAt, j.Limit)}
	}
	return []string{}
}

type JournalAgreementUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ JournalAgreementRule = (*JournalAgreementUpdatedAtRangeRule)(nil)

func (j *JournalAgreementUpdatedAtRangeRule) Check(item *JournalAgreement) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, j.Max))
	}
	return problems
}

// JournalAgreementValidator runs every rule of a journal agreement.
type JournalAgreementValidator struct {
	Rules []JournalAgreementRule
}

func (j *JournalAgreementValidator) Validate(item *JournalAgreement) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalAgreementValidator) RequireValid(item *JournalAgreement) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalAgreementValidator) ValidateAll(items []*JournalAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalAgreementValidator() *JournalAgreementValidator {
	return &JournalAgreementValidator{
		Rules: []JournalAgreementRule{
			&JournalAgreementTitleLengthRule{MaxLength: 16},
			&JournalAgreementRequiredCodeRule{Message: "journal agreement needs this field"},
			&JournalAgreementSKULengthRule{MaxLength: 80},
			&JournalAgreementVisibleGuardRule{Limit: 120},
			&JournalAgreementUpdatedAtRangeRule{Min: 32, Max: 86400},
		},
	}
}

// JournalAgreementStore keeps journal agreements by code.
type JournalAgreementStore interface {
	Find(code string) (*JournalAgreement, bool)
	Save(item *JournalAgreement)
	Remove(code string) bool
	List() []*JournalAgreement
}

// MemoryJournalAgreementStore keeps records in memory, in the order they were first saved.
type MemoryJournalAgreementStore struct {
	Items map[string]*JournalAgreement
	Order []string
}

var _ JournalAgreementStore = (*MemoryJournalAgreementStore)(nil)

func (m *MemoryJournalAgreementStore) Find(code string) (*JournalAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalAgreementStore) Save(item *JournalAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalAgreementStore) Remove(code string) bool {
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

func (m *MemoryJournalAgreementStore) List() []*JournalAgreement {
	out := []*JournalAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalAgreementStore() JournalAgreementStore {
	return &MemoryJournalAgreementStore{Items: map[string]*JournalAgreement{}, Order: []string{}}
}

// CachedJournalAgreementStore serves reads from a short-lived cache in front of another store.
type CachedJournalAgreementStore struct {
	Inner  JournalAgreementStore
	Cache  *cache.TTLCache[*JournalAgreement]
	Hits   int
	Misses int
}

var _ JournalAgreementStore = (*CachedJournalAgreementStore)(nil)

func (c *CachedJournalAgreementStore) Find(code string) (*JournalAgreement, bool) {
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

func (c *CachedJournalAgreementStore) Save(item *JournalAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalAgreementStore) List() []*JournalAgreement {
	return c.Inner.List()
}

func NewCachedJournalAgreementStore(inner JournalAgreementStore, ttl int, clockValue clock.Clock) JournalAgreementStore {
	return &CachedJournalAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalAgreement](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalAgreementQuery selects journal agreements. Empty fields match all.
type JournalAgreementQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (j *JournalAgreementQuery) Matches(item *JournalAgreement) bool {
	if j.Title != "" && text.Normalize(item.Title) != text.Normalize(j.Title) {
		return false
	}
	if item.Revision < j.MinRevision {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalAgreementQuery) Apply(items []*JournalAgreement) []*JournalAgreement {
	matched := collections.Filter(items, func(candidate *JournalAgreement) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalAgreements(store JournalAgreementStore, query *JournalAgreementQuery) []*JournalAgreement {
	return query.Apply(store.List())
}

// JournalAgreementModifier is one step of the journal agreement calculation.
type JournalAgreementModifier interface {
	Describe() string
	Adjust(item *JournalAgreement, value float64) float64
}

type JournalAgreementThresholdOffsetAdjuster struct {
	Weight float64
}

var _ JournalAgreementModifier = (*JournalAgreementThresholdOffsetAdjuster)(nil)

func (j *JournalAgreementThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", j.Weight)
}

func (j *JournalAgreementThresholdOffsetAdjuster) Adjust(item *JournalAgreement, value float64) float64 {
	return value + item.Threshold*j.Weight
}

type PercentJournalAgreementAdjuster struct {
	Percent float64
}

var _ JournalAgreementModifier = (*PercentJournalAgreementAdjuster)(nil)

func (p *PercentJournalAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalAgreementAdjuster) Adjust(item *JournalAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingJournalAgreementAdjuster struct {
	Step float64
}

var _ JournalAgreementModifier = (*RoundingJournalAgreementAdjuster)(nil)

func (r *RoundingJournalAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalAgreementAdjuster) Adjust(item *JournalAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedJournalAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalAgreementModifier = (*FlaggedJournalAgreementAdjuster)(nil)

func (f *FlaggedJournalAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalAgreementAdjuster) Adjust(item *JournalAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// JournalAgreementEngine runs the journal agreement steps in order and keeps a trace of each.
type JournalAgreementEngine struct {
	Steps   []JournalAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalAgreementEngine) Compute(item *JournalAgreement) float64 {
	current := item.NetVolume()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalAgreementEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalAgreementEngine) EvaluateAll(items []*JournalAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalAgreementEngine(flagsValue *flags.Registry) *JournalAgreementEngine {
	return &JournalAgreementEngine{
		Steps: []JournalAgreementModifier{
			&JournalAgreementThresholdOffsetAdjuster{Weight: 1.54},
			&PercentJournalAgreementAdjuster{Percent: 3.5},
			&RoundingJournalAgreementAdjuster{Step: 0.5},
			&FlaggedJournalAgreementAdjuster{Flags: flagsValue, Flag: "journal-agreement-tiered", Percent: 8.8},
		},
		Trace:   []string{},
		Floor:   1.3,
		Ceiling: 27209.0,
	}
}

// JournalAgreementView how screens and exports show a journal agreement.
type JournalAgreementView struct {
	CodeText      string
	Title         string
	UpdatedAtText string
	Minimum       string
	Notes         string
	VisibleText   string
	ThresholdText string
	SKU           string
	Revision      string
	Description   string
	PinnedText    string
	StatusLabel   string
}

func ToJournalAgreementView(item *JournalAgreement) *JournalAgreementView {
	return &JournalAgreementView{
		CodeText:      text.Truncate(item.Code, 40),
		Title:         item.Title,
		UpdatedAtText: strconv.Itoa(item.UpdatedAt),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Notes:         item.Notes,
		VisibleText:   fmt.Sprintf("%v", item.Visible),
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		SKU:           item.SKU,
		Revision:      strconv.Itoa(item.Revision),
		Description:   item.Description,
		PinnedText:    fmt.Sprintf("%v", item.Pinned),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToJournalAgreementViews(items []*JournalAgreement) []*JournalAgreementView {
	views := []*JournalAgreementView{}
	for _, item := range items {
		views = append(views, ToJournalAgreementView(item))
	}
	return views
}

func SumJournalAgreementView(view *JournalAgreementView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedMinimum + parsedThreshold, nil
}

// JournalAgreementReport totals of journal agreements by title.
type JournalAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalAgreementReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalAgreementReport(title string, items []*JournalAgreement, clockValue clock.Clock) *JournalAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &JournalAgreementReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// JournalAgreementCoordinator moves journal agreements through their life cycle and keeps a journal of what
// it did.
type JournalAgreementCoordinator struct {
	Store     JournalAgreementStore
	Validator *JournalAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalAgreementEngine
}

func (j *JournalAgreementCoordinator) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalAgreementCoordinator) Advance(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal agreement %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalAgreementStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (j *JournalAgreementCoordinator) Retire(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal agreement %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalAgreementStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (j *JournalAgreementCoordinator) Estimate(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal agreement %v not found", code)
	}
	result := j.Engine.Compute(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalAgreementCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalAgreementCoordinator(store JournalAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *JournalAgreementCoordinator {
	return &JournalAgreementCoordinator{
		Store:     store,
		Validator: DefaultJournalAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalAgreementEngine(flagsValue),
	}
}

func JournalAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// JournalAgreementBudgetFit counts how many amounts fit in a budget of 79868.0, in order.
func JournalAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 79868.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeJournalAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
