package baseline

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

// JournalAssignmentStatus where a journal assignment is in its life cycle.
type JournalAssignmentStatus string

const (
	JournalAssignmentStatusCreated   JournalAssignmentStatus = "created"
	JournalAssignmentStatusValidated JournalAssignmentStatus = "validated"
	JournalAssignmentStatusPublished JournalAssignmentStatus = "published"
	JournalAssignmentStatusRetired   JournalAssignmentStatus = "retired"
)

// JournalAssignment is a journal assignment as the journal team keeps it.
type JournalAssignment struct {
	Code      string
	Label     string
	ExpiresAt int
	EndsAt    int
	Category  string
	Region    string
	Attempts  int
	TaxCode   string
	Status    JournalAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalAssignment) IsTerminal() bool {
	switch j.Status {
	case JournalAssignmentStatusRetired:
		return true
	}
	return false
}

func (j *JournalAssignment) CanMoveTo(next JournalAssignmentStatus) bool {
	switch j.Status {
	case JournalAssignmentStatusCreated:
		switch next {
		case JournalAssignmentStatusPublished:
			return true
		}
		return false
	case JournalAssignmentStatusValidated:
		return next == JournalAssignmentStatusPublished
	case JournalAssignmentStatusPublished:
		return next == JournalAssignmentStatusRetired
	}
	return false
}

func (j *JournalAssignment) MoveTo(next JournalAssignmentStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal assignment %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (j *JournalAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", j.Code, j.Label)
}

func (j *JournalAssignment) NetTotal() float64 {
	return math.Round((float64(j.Attempts)+float64(j.ExpiresAt))*100) / 100
}

func (j *JournalAssignment) Copy() *JournalAssignment {
	return &JournalAssignment{
		Code:      j.Code,
		Label:     j.Label,
		ExpiresAt: j.ExpiresAt,
		EndsAt:    j.EndsAt,
		Category:  j.Category,
		Region:    j.Region,
		Attempts:  j.Attempts,
		TaxCode:   j.TaxCode,
		Status:    j.Status,
	}
}

func (j *JournalAssignment) GroupKey() string {
	return text.Normalize(j.Category)
}

// NewJournalAssignment starts a journal assignment in status created.
func NewJournalAssignment(code string, label string) *JournalAssignment {
	return &JournalAssignment{
		Code:      code,
		Label:     label,
		ExpiresAt: 0,
		EndsAt:    0,
		Category:  "",
		Region:    "",
		Attempts:  0,
		TaxCode:   "",
		Status:    JournalAssignmentStatusCreated,
	}
}

// JournalAssignmentRule is a rule a journal assignment must pass. Check returns its problems, or none.
type JournalAssignmentRule interface {
	Check(item *JournalAssignment) []string
}

type JournalAssignmentAttemptsRangeRule struct {
	Min int
	Max int
}

var _ JournalAssignmentRule = (*JournalAssignmentAttemptsRangeRule)(nil)

func (j *JournalAssignmentAttemptsRangeRule) Check(item *JournalAssignment) []string {
	value := item.Attempts
	problems := []string{}
	if value < j.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, j.Min))
	}
	if value > j.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, j.Max))
	}
	return problems
}

type JournalAssignmentCodePrefixRule struct {
	Prefix string
}

var _ JournalAssignmentRule = (*JournalAssignmentCodePrefixRule)(nil)

func (j *JournalAssignmentCodePrefixRule) Check(item *JournalAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalAssignmentRequiredRegionRule struct {
	Message string
}

var _ JournalAssignmentRule = (*JournalAssignmentRequiredRegionRule)(nil)

func (j *JournalAssignmentRequiredRegionRule) Check(item *JournalAssignment) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalAssignmentValidator runs every rule of a journal assignment.
type JournalAssignmentValidator struct {
	Rules []JournalAssignmentRule
}

func (j *JournalAssignmentValidator) Validate(item *JournalAssignment) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalAssignmentValidator) RequireValid(item *JournalAssignment) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalAssignmentValidator) ValidateAll(items []*JournalAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalAssignmentValidator() *JournalAssignmentValidator {
	return &JournalAssignmentValidator{
		Rules: []JournalAssignmentRule{
			&JournalAssignmentAttemptsRangeRule{Min: 255, Max: 86400},
			&JournalAssignmentCodePrefixRule{Prefix: "ACM"},
			&JournalAssignmentRequiredRegionRule{Message: "journal assignment needs this field"},
		},
	}
}

// JournalAssignmentStore keeps journal assignments by code.
type JournalAssignmentStore interface {
	Find(code string) (*JournalAssignment, bool)
	Save(item *JournalAssignment)
	Remove(code string) bool
	List() []*JournalAssignment
}

// MemoryJournalAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryJournalAssignmentStore struct {
	Items map[string]*JournalAssignment
	Order []string
}

var _ JournalAssignmentStore = (*MemoryJournalAssignmentStore)(nil)

func (m *MemoryJournalAssignmentStore) Find(code string) (*JournalAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalAssignmentStore) Save(item *JournalAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalAssignmentStore) Remove(code string) bool {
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

func (m *MemoryJournalAssignmentStore) List() []*JournalAssignment {
	out := []*JournalAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalAssignmentStore() JournalAssignmentStore {
	return &MemoryJournalAssignmentStore{Items: map[string]*JournalAssignment{}, Order: []string{}}
}

// CachedJournalAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedJournalAssignmentStore struct {
	Inner  JournalAssignmentStore
	Cache  *cache.TTLCache[*JournalAssignment]
	Hits   int
	Misses int
}

var _ JournalAssignmentStore = (*CachedJournalAssignmentStore)(nil)

func (c *CachedJournalAssignmentStore) Find(code string) (*JournalAssignment, bool) {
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

func (c *CachedJournalAssignmentStore) Save(item *JournalAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalAssignmentStore) List() []*JournalAssignment {
	return c.Inner.List()
}

func NewCachedJournalAssignmentStore(inner JournalAssignmentStore, ttl int, clockValue clock.Clock) JournalAssignmentStore {
	return &CachedJournalAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalAssignmentQuery selects journal assignments. Empty fields match all.
type JournalAssignmentQuery struct {
	Category  string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (j *JournalAssignmentQuery) Matches(item *JournalAssignment) bool {
	if j.Category != "" && text.Normalize(item.Category) != text.Normalize(j.Category) {
		return false
	}
	if item.EndsAt < j.MinEndsAt {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalAssignmentQuery) Apply(items []*JournalAssignment) []*JournalAssignment {
	matched := collections.Filter(items, func(candidate *JournalAssignment) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalAssignments(store JournalAssignmentStore, query *JournalAssignmentQuery) []*JournalAssignment {
	return query.Apply(store.List())
}

// JournalAssignmentStep is one step of the journal assignment calculation.
type JournalAssignmentStep interface {
	Describe() string
	Adjust(item *JournalAssignment, value float64) float64
}

type FlaggedJournalAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalAssignmentStep = (*FlaggedJournalAssignmentAdjuster)(nil)

func (f *FlaggedJournalAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalAssignmentAdjuster) Adjust(item *JournalAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapJournalAssignmentAdjuster struct {
	Cap float64
}

var _ JournalAssignmentStep = (*CapJournalAssignmentAdjuster)(nil)

func (c *CapJournalAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalAssignmentAdjuster) Adjust(item *JournalAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type PercentJournalAssignmentAdjuster struct {
	Percent float64
}

var _ JournalAssignmentStep = (*PercentJournalAssignmentAdjuster)(nil)

func (p *PercentJournalAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalAssignmentAdjuster) Adjust(item *JournalAssignment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredJournalAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ JournalAssignmentStep = (*TieredJournalAssignmentAdjuster)(nil)

func (tjaa *TieredJournalAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tjaa.Bounds))
}

func (tjaa *TieredJournalAssignmentAdjuster) Adjust(item *JournalAssignment, value float64) float64 {
	for index := range len(tjaa.Bounds) {
		if value <= tjaa.Bounds[index] && index < len(tjaa.Rates) {
			return value * tjaa.Rates[index]
		}
	}
	return value
}

type MinimumJournalAssignmentAdjuster struct {
	Minimum float64
}

var _ JournalAssignmentStep = (*MinimumJournalAssignmentAdjuster)(nil)

func (m *MinimumJournalAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumJournalAssignmentAdjuster) Adjust(item *JournalAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// JournalAssignmentEngine runs the journal assignment steps in order and keeps a trace of each.
type JournalAssignmentEngine struct {
	Steps   []JournalAssignmentStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalAssignmentEngine) Compute(item *JournalAssignment) float64 {
	current := item.NetTotal()
	j.Trace = []string{}
	for index := range len(j.Steps) {
		step := j.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			j.Trace = append(j.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < j.Floor {
		return j.Floor
	}
	if current > j.Ceiling {
		return j.Ceiling
	}
	return current
}

func (j *JournalAssignmentEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalAssignmentEngine) EvaluateAll(items []*JournalAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Compute(item)
	}
	return results
}

func DefaultJournalAssignmentEngine(flagsValue *flags.Registry) *JournalAssignmentEngine {
	return &JournalAssignmentEngine{
		Steps: []JournalAssignmentStep{
			&FlaggedJournalAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "journal-assignment-default",
				Percent: 1.6,
			},
			&CapJournalAssignmentAdjuster{Cap: 40865.0},
			&PercentJournalAssignmentAdjuster{Percent: -18.8},
			&TieredJournalAssignmentAdjuster{
				Bounds: []float64{1604.0, 3112.0, 4310.0},
				Rates:  []float64{1.0, 1.18, 1.08},
			},
			&MinimumJournalAssignmentAdjuster{Minimum: 4.4},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 37960.2,
	}
}

// JournalAssignmentView how screens and exports show a journal assignment.
type JournalAssignmentView struct {
	Code         string
	Label        string
	ExpiresAt    string
	EndsAt       string
	CategoryText string
	RegionText   string
	Attempts     string
	TaxCode      string
	StatusLabel  string
}

func ToJournalAssignmentView(item *JournalAssignment) *JournalAssignmentView {
	return &JournalAssignmentView{
		Code:         item.Code,
		Label:        item.Label,
		ExpiresAt:    strconv.Itoa(item.ExpiresAt),
		EndsAt:       strconv.Itoa(item.EndsAt),
		CategoryText: item.Category,
		RegionText:   item.Region,
		Attempts:     strconv.Itoa(item.Attempts),
		TaxCode:      item.TaxCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToJournalAssignmentViews(items []*JournalAssignment) []*JournalAssignmentView {
	views := []*JournalAssignmentView{}
	for _, item := range items {
		views = append(views, ToJournalAssignmentView(item))
	}
	return views
}

func SumJournalAssignmentView(view *JournalAssignmentView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedEndsAt) + float64(parsedAttempts), nil
}

// JournalAssignmentReport totals of journal assignments by category.
type JournalAssignmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalAssignmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalAssignmentReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"category", "count", "total", "share"})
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

func BuildJournalAssignmentReport(title string, items []*JournalAssignment, clockValue clock.Clock) *JournalAssignmentReport {
	groups := collections.GroupBy(items, func(entry *JournalAssignment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalAssignment) float64 { return entry.NetTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalAssignmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// JournalAssignmentService moves journal assignments through their life cycle and keeps a journal of what it
// did.
type JournalAssignmentService struct {
	Store     JournalAssignmentStore
	Validator *JournalAssignmentValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalAssignmentEngine
}

func (j *JournalAssignmentService) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalAssignmentService) Open(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal assignment %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalAssignmentStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (j *JournalAssignmentService) Settle(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal assignment %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalAssignmentStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (j *JournalAssignmentService) Quote(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal assignment %v not found", code)
	}
	result := j.Engine.Compute(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalAssignmentService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewJournalAssignmentService(store JournalAssignmentStore, clockValue clock.Clock, flagsValue *flags.Registry) *JournalAssignmentService {
	return &JournalAssignmentService{
		Store:     store,
		Validator: DefaultJournalAssignmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalAssignmentEngine(flagsValue),
	}
}

// JournalAssignmentBudgetFit counts how many amounts fit in a budget of 13543.0, in order.
func JournalAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 13543.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func JournalAssignmentBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func JournalAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeJournalAssignmentLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
