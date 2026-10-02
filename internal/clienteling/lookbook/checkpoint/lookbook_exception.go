package checkpoint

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

// LookbookExceptionStatus where a lookbook exception is in its life cycle.
type LookbookExceptionStatus string

const (
	LookbookExceptionStatusOpen     LookbookExceptionStatus = "open"
	LookbookExceptionStatusInReview LookbookExceptionStatus = "in_review"
	LookbookExceptionStatusResolved LookbookExceptionStatus = "resolved"
	LookbookExceptionStatusReopened LookbookExceptionStatus = "reopened"
	LookbookExceptionStatusArchived LookbookExceptionStatus = "archived"
)

// LookbookException is a lookbook exception. Its code is unique within a tenant.
type LookbookException struct {
	Code       string
	Name       string
	ExpiresAt  int
	Aisle      string
	Discount   float64
	Threshold  float64
	Unit       string
	Attributes map[string]string
	Limit      int
	Approved   bool
	Status     LookbookExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LookbookException) IsTerminal() bool {
	switch l.Status {
	case LookbookExceptionStatusArchived:
		return true
	}
	return false
}

func (l *LookbookException) CanMoveTo(next LookbookExceptionStatus) bool {
	switch l.Status {
	case LookbookExceptionStatusOpen:
		switch next {
		case LookbookExceptionStatusInReview, LookbookExceptionStatusArchived:
			return true
		}
		return false
	case LookbookExceptionStatusInReview:
		switch next {
		case LookbookExceptionStatusReopened, LookbookExceptionStatusArchived:
			return true
		}
		return false
	case LookbookExceptionStatusResolved:
		switch next {
		case LookbookExceptionStatusReopened, LookbookExceptionStatusArchived:
			return true
		}
		return false
	case LookbookExceptionStatusReopened:
		switch next {
		case LookbookExceptionStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (l *LookbookException) MoveTo(next LookbookExceptionStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lookbook exception %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LookbookException) Label() string {
	return fmt.Sprintf("%v %v", "lookbook exception", l.Code)
}

func (l *LookbookException) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LookbookException) ProjectedVolume() float64 {
	return math.Round(float64(l.ExpiresAt)*float64(l.Limit)*100) / 100
}

func (l *LookbookException) Copy() *LookbookException {
	return &LookbookException{
		Code:       l.Code,
		Name:       l.Name,
		ExpiresAt:  l.ExpiresAt,
		Aisle:      l.Aisle,
		Discount:   l.Discount,
		Threshold:  l.Threshold,
		Unit:       l.Unit,
		Attributes: l.Attributes,
		Limit:      l.Limit,
		Approved:   l.Approved,
		Status:     l.Status,
	}
}

func (l *LookbookException) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLookbookException starts a lookbook exception in status open.
func NewLookbookException(code string, name string) *LookbookException {
	return &LookbookException{
		Code:       code,
		Name:       name,
		ExpiresAt:  0,
		Aisle:      "",
		Discount:   0.0,
		Threshold:  0.0,
		Unit:       "",
		Attributes: map[string]string{},
		Limit:      0,
		Approved:   false,
		Status:     LookbookExceptionStatusOpen,
	}
}

// LookbookExceptionRule is a rule a lookbook exception must pass. Check returns its problems, or none.
type LookbookExceptionRule interface {
	Check(item *LookbookException) []string
}

type LookbookExceptionNameLengthRule struct {
	MaxLength int
}

var _ LookbookExceptionRule = (*LookbookExceptionNameLengthRule)(nil)

func (l *LookbookExceptionNameLengthRule) Check(item *LookbookException) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LookbookExceptionRequiredAisleRule struct {
	Message string
}

var _ LookbookExceptionRule = (*LookbookExceptionRequiredAisleRule)(nil)

func (l *LookbookExceptionRequiredAisleRule) Check(item *LookbookException) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LookbookExceptionRequiredUnitRule struct {
	Message string
}

var _ LookbookExceptionRule = (*LookbookExceptionRequiredUnitRule)(nil)

func (l *LookbookExceptionRequiredUnitRule) Check(item *LookbookException) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LookbookExceptionValidator runs every rule of a lookbook exception.
type LookbookExceptionValidator struct {
	Rules []LookbookExceptionRule
}

func (l *LookbookExceptionValidator) Validate(item *LookbookException) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LookbookExceptionValidator) RequireValid(item *LookbookException) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LookbookExceptionValidator) ValidateAll(items []*LookbookException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLookbookExceptionValidator() *LookbookExceptionValidator {
	return &LookbookExceptionValidator{
		Rules: []LookbookExceptionRule{
			&LookbookExceptionNameLengthRule{MaxLength: 1000},
			&LookbookExceptionRequiredAisleRule{Message: "lookbook exception needs this field"},
			&LookbookExceptionRequiredUnitRule{Message: "lookbook exception needs a value"},
		},
	}
}

// LookbookExceptionStore keeps lookbook exceptions by code.
type LookbookExceptionStore interface {
	Find(code string) (*LookbookException, bool)
	Save(item *LookbookException)
	Remove(code string) bool
	List() []*LookbookException
}

// MemoryLookbookExceptionStore keeps records in memory, in the order they were first saved.
type MemoryLookbookExceptionStore struct {
	Items map[string]*LookbookException
	Order []string
}

var _ LookbookExceptionStore = (*MemoryLookbookExceptionStore)(nil)

func (m *MemoryLookbookExceptionStore) Find(code string) (*LookbookException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLookbookExceptionStore) Save(item *LookbookException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLookbookExceptionStore) Remove(code string) bool {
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

func (m *MemoryLookbookExceptionStore) List() []*LookbookException {
	out := []*LookbookException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLookbookExceptionStore() LookbookExceptionStore {
	return &MemoryLookbookExceptionStore{Items: map[string]*LookbookException{}, Order: []string{}}
}

// CachedLookbookExceptionStore serves reads from a short-lived cache in front of another store.
type CachedLookbookExceptionStore struct {
	Inner  LookbookExceptionStore
	Cache  *cache.TTLCache[*LookbookException]
	Hits   int
	Misses int
}

var _ LookbookExceptionStore = (*CachedLookbookExceptionStore)(nil)

func (c *CachedLookbookExceptionStore) Find(code string) (*LookbookException, bool) {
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

func (c *CachedLookbookExceptionStore) Save(item *LookbookException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLookbookExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLookbookExceptionStore) List() []*LookbookException {
	return c.Inner.List()
}

func NewCachedLookbookExceptionStore(inner LookbookExceptionStore, ttl int, clockValue clock.Clock) LookbookExceptionStore {
	return &CachedLookbookExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LookbookException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LookbookExceptionQuery selects lookbook exceptions. Empty fields match all.
type LookbookExceptionQuery struct {
	Unit         string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (l *LookbookExceptionQuery) Matches(item *LookbookException) bool {
	if l.Unit != "" && text.Normalize(item.Unit) != text.Normalize(l.Unit) {
		return false
	}
	if item.Threshold < l.MinThreshold {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LookbookExceptionQuery) Apply(items []*LookbookException) []*LookbookException {
	matched := collections.Filter(items, func(candidate *LookbookException) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLookbookExceptions(store LookbookExceptionStore, query *LookbookExceptionQuery) []*LookbookException {
	return query.Apply(store.List())
}

// LookbookExceptionAdjuster is one step of the lookbook exception calculation.
type LookbookExceptionAdjuster interface {
	Describe() string
	Adjust(item *LookbookException, value float64) float64
}

type MinimumLookbookExceptionAdjuster struct {
	Minimum float64
}

var _ LookbookExceptionAdjuster = (*MinimumLookbookExceptionAdjuster)(nil)

func (m *MinimumLookbookExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLookbookExceptionAdjuster) Adjust(item *LookbookException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapLookbookExceptionAdjuster struct {
	Cap float64
}

var _ LookbookExceptionAdjuster = (*CapLookbookExceptionAdjuster)(nil)

func (c *CapLookbookExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLookbookExceptionAdjuster) Adjust(item *LookbookException, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedLookbookExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LookbookExceptionAdjuster = (*FlaggedLookbookExceptionAdjuster)(nil)

func (f *FlaggedLookbookExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLookbookExceptionAdjuster) Adjust(item *LookbookException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingLookbookExceptionAdjuster struct {
	Step float64
}

var _ LookbookExceptionAdjuster = (*RoundingLookbookExceptionAdjuster)(nil)

func (r *RoundingLookbookExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLookbookExceptionAdjuster) Adjust(item *LookbookException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LookbookExceptionEngine runs the lookbook exception steps in order and keeps a trace of each.
type LookbookExceptionEngine struct {
	Steps   []LookbookExceptionAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LookbookExceptionEngine) Compute(item *LookbookException) float64 {
	current := item.ProjectedVolume()
	l.Trace = []string{}
	for index := range len(l.Steps) {
		step := l.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			l.Trace = append(l.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < l.Floor {
		return l.Floor
	}
	if current > l.Ceiling {
		return l.Ceiling
	}
	return current
}

func (l *LookbookExceptionEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LookbookExceptionEngine) EvaluateAll(items []*LookbookException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLookbookExceptionEngine(flagsValue *flags.Registry) *LookbookExceptionEngine {
	return &LookbookExceptionEngine{
		Steps: []LookbookExceptionAdjuster{
			&MinimumLookbookExceptionAdjuster{Minimum: 32.3},
			&CapLookbookExceptionAdjuster{Cap: 32221.0},
			&FlaggedLookbookExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "lookbook-exception-primary",
				Percent: -8.4,
			},
			&RoundingLookbookExceptionAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 66004.0,
	}
}

// LookbookExceptionReport totals of lookbook exceptions by unit.
type LookbookExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LookbookExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LookbookExceptionReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"unit", "count", "total", "share"})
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

func BuildLookbookExceptionReport(title string, items []*LookbookException, clockValue clock.Clock) *LookbookExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &LookbookExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LookbookExceptionWorkflow moves lookbook exceptions through their life cycle and keeps a journal of what it
// did.
type LookbookExceptionWorkflow struct {
	Store     LookbookExceptionStore
	Validator *LookbookExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LookbookExceptionEngine
}

func (l *LookbookExceptionWorkflow) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LookbookExceptionWorkflow) Submit(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook exception %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LookbookExceptionStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (l *LookbookExceptionWorkflow) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("lookbook exception %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LookbookExceptionStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (l *LookbookExceptionWorkflow) Score(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("lookbook exception %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LookbookExceptionWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewLookbookExceptionWorkflow(store LookbookExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *LookbookExceptionWorkflow {
	return &LookbookExceptionWorkflow{
		Store:     store,
		Validator: DefaultLookbookExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLookbookExceptionEngine(flagsValue),
	}
}

func LookbookExceptionSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ClassifyLookbookException names the band a lookbook exception score falls in.
func ClassifyLookbookException(score float64) string {
	if score < 19.0 {
		return "critical"
	}
	if score < 57.2 {
		return "low"
	}
	if score < 81.6 {
		return "medium"
	}
	if score < 96.5 {
		return "elevated"
	}
	return "ok"
}

func MergeLookbookExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
