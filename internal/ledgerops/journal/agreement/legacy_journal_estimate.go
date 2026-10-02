package agreement

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyJournalEstimateStatus where a legacy journal estimate is in its life cycle.
type LegacyJournalEstimateStatus string

const (
	LegacyJournalEstimateStatusNew     LegacyJournalEstimateStatus = "new"
	LegacyJournalEstimateStatusQueued  LegacyJournalEstimateStatus = "queued"
	LegacyJournalEstimateStatusRunning LegacyJournalEstimateStatus = "running"
	LegacyJournalEstimateStatusDone    LegacyJournalEstimateStatus = "done"
	LegacyJournalEstimateStatusFailed  LegacyJournalEstimateStatus = "failed"
)

// LegacyJournalEstimate is the record of a legacy journal estimate and its current status.
type LegacyJournalEstimate struct {
	Code        string
	Name        string
	FloorValue  float64
	Priority    int
	TaxCode     string
	OwnerID     string
	UpdatedAt   int
	Revision    int
	ExternalRef string
	Status      LegacyJournalEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyJournalEstimate) IsTerminal() bool {
	switch l.Status {
	case LegacyJournalEstimateStatusFailed:
		return true
	}
	return false
}

func (l *LegacyJournalEstimate) CanMoveTo(next LegacyJournalEstimateStatus) bool {
	switch l.Status {
	case LegacyJournalEstimateStatusNew:
		switch next {
		case LegacyJournalEstimateStatusQueued, LegacyJournalEstimateStatusFailed:
			return true
		}
		return false
	case LegacyJournalEstimateStatusQueued:
		return next == LegacyJournalEstimateStatusDone || next == LegacyJournalEstimateStatusFailed
	case LegacyJournalEstimateStatusRunning:
		switch next {
		case LegacyJournalEstimateStatusFailed:
			return true
		}
		return false
	case LegacyJournalEstimateStatusDone:
		switch next {
		case LegacyJournalEstimateStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyJournalEstimate) MoveTo(next LegacyJournalEstimateStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy journal estimate %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.UpdatedAt = int(time.Now().Unix())
	l.Revision += 1
	return nil
}

func (l *LegacyJournalEstimate) Label() string {
	return fmt.Sprintf("%v %v", "legacy journal estimate", l.Code)
}

func (l *LegacyJournalEstimate) AdjustedValue() float64 {
	return math.Round(float64(l.UpdatedAt)*float64(l.Priority)*100) / 100
}

func (l *LegacyJournalEstimate) Copy() *LegacyJournalEstimate {
	return &LegacyJournalEstimate{
		Code:        l.Code,
		Name:        l.Name,
		FloorValue:  l.FloorValue,
		Priority:    l.Priority,
		TaxCode:     l.TaxCode,
		OwnerID:     l.OwnerID,
		UpdatedAt:   l.UpdatedAt,
		Revision:    l.Revision,
		ExternalRef: l.ExternalRef,
		Status:      l.Status,
	}
}

func (l *LegacyJournalEstimate) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLegacyJournalEstimate starts a legacy journal estimate in status new.
func NewLegacyJournalEstimate(code string, name string) *LegacyJournalEstimate {
	return &LegacyJournalEstimate{
		Code:        code,
		Name:        name,
		FloorValue:  0.0,
		Priority:    0,
		TaxCode:     "",
		OwnerID:     "",
		UpdatedAt:   0,
		Revision:    0,
		ExternalRef: "",
		Status:      LegacyJournalEstimateStatusNew,
	}
}

// LegacyJournalEstimateRule is a rule a legacy journal estimate must pass. Check returns its problems, or
// none.
type LegacyJournalEstimateRule interface {
	Check(item *LegacyJournalEstimate) []string
}

type LegacyJournalEstimateRequiredOwnerIDRule struct {
	Message string
}

var _ LegacyJournalEstimateRule = (*LegacyJournalEstimateRequiredOwnerIDRule)(nil)

func (l *LegacyJournalEstimateRequiredOwnerIDRule) Check(item *LegacyJournalEstimate) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyJournalEstimatePriorityRangeRule struct {
	Min int
	Max int
}

var _ LegacyJournalEstimateRule = (*LegacyJournalEstimatePriorityRangeRule)(nil)

func (l *LegacyJournalEstimatePriorityRangeRule) Check(item *LegacyJournalEstimate) []string {
	value := item.Priority
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyJournalEstimateRequiredNameRule struct {
	Message string
}

var _ LegacyJournalEstimateRule = (*LegacyJournalEstimateRequiredNameRule)(nil)

func (l *LegacyJournalEstimateRequiredNameRule) Check(item *LegacyJournalEstimate) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyJournalEstimateAllowedCodeRule struct {
	Allowed []string
}

var _ LegacyJournalEstimateRule = (*LegacyJournalEstimateAllowedCodeRule)(nil)

func (l *LegacyJournalEstimateAllowedCodeRule) Check(item *LegacyJournalEstimate) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

// LegacyJournalEstimateValidator runs every rule of a legacy journal estimate.
type LegacyJournalEstimateValidator struct {
	Rules []LegacyJournalEstimateRule
}

func (l *LegacyJournalEstimateValidator) Validate(item *LegacyJournalEstimate) []string {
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

func (l *LegacyJournalEstimateValidator) RequireValid(item *LegacyJournalEstimate) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyJournalEstimateValidator) ValidateAll(items []*LegacyJournalEstimate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyJournalEstimateValidator() *LegacyJournalEstimateValidator {
	return &LegacyJournalEstimateValidator{
		Rules: []LegacyJournalEstimateRule{
			&LegacyJournalEstimateRequiredOwnerIDRule{Message: "legacy journal estimate needs this field"},
			&LegacyJournalEstimatePriorityRangeRule{Min: 64, Max: 1000},
			&LegacyJournalEstimateRequiredNameRule{Message: "legacy journal estimate needs a value"},
			&LegacyJournalEstimateAllowedCodeRule{Allowed: []string{"lenient", "primary"}},
		},
	}
}

// LegacyJournalEstimateStore keeps legacy journal estimates by code.
type LegacyJournalEstimateStore interface {
	Find(code string) (*LegacyJournalEstimate, bool)
	Save(item *LegacyJournalEstimate)
	Remove(code string) bool
	List() []*LegacyJournalEstimate
}

// MemoryLegacyJournalEstimateStore keeps records in memory, in the order they were first saved.
type MemoryLegacyJournalEstimateStore struct {
	Items map[string]*LegacyJournalEstimate
	Order []string
}

var _ LegacyJournalEstimateStore = (*MemoryLegacyJournalEstimateStore)(nil)

func (m *MemoryLegacyJournalEstimateStore) Find(code string) (*LegacyJournalEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyJournalEstimateStore) Save(item *LegacyJournalEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyJournalEstimateStore) Remove(code string) bool {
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

func (m *MemoryLegacyJournalEstimateStore) List() []*LegacyJournalEstimate {
	out := []*LegacyJournalEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyJournalEstimateStore() LegacyJournalEstimateStore {
	return &MemoryLegacyJournalEstimateStore{Items: map[string]*LegacyJournalEstimate{}, Order: []string{}}
}

// CachedLegacyJournalEstimateStore serves reads from a short-lived cache in front of another store.
type CachedLegacyJournalEstimateStore struct {
	Inner  LegacyJournalEstimateStore
	Cache  *cache.TTLCache[*LegacyJournalEstimate]
	Hits   int
	Misses int
}

var _ LegacyJournalEstimateStore = (*CachedLegacyJournalEstimateStore)(nil)

func (c *CachedLegacyJournalEstimateStore) Find(code string) (*LegacyJournalEstimate, bool) {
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

func (c *CachedLegacyJournalEstimateStore) Save(item *LegacyJournalEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyJournalEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyJournalEstimateStore) List() []*LegacyJournalEstimate {
	return c.Inner.List()
}

func NewCachedLegacyJournalEstimateStore(inner LegacyJournalEstimateStore, ttl int, clockValue clock.Clock) LegacyJournalEstimateStore {
	return &CachedLegacyJournalEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyJournalEstimate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyJournalEstimateQuery selects legacy journal estimates. Empty fields match all.
type LegacyJournalEstimateQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (l *LegacyJournalEstimateQuery) Matches(item *LegacyJournalEstimate) bool {
	if l.Name != "" && text.Normalize(item.Name) != text.Normalize(l.Name) {
		return false
	}
	if item.UpdatedAt < l.MinUpdatedAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyJournalEstimateQuery) Apply(items []*LegacyJournalEstimate) []*LegacyJournalEstimate {
	matched := collections.Filter(items, func(candidate *LegacyJournalEstimate) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyJournalEstimates(store LegacyJournalEstimateStore, query *LegacyJournalEstimateQuery) []*LegacyJournalEstimate {
	return query.Apply(store.List())
}

// LegacyJournalEstimateModifier is one step of the legacy journal estimate calculation.
type LegacyJournalEstimateModifier interface {
	Describe() string
	Adjust(item *LegacyJournalEstimate, value float64) float64
}

type FlaggedLegacyJournalEstimateAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyJournalEstimateModifier = (*FlaggedLegacyJournalEstimateAdjuster)(nil)

func (f *FlaggedLegacyJournalEstimateAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyJournalEstimateAdjuster) Adjust(item *LegacyJournalEstimate, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type NameLegacyJournalEstimateAdjuster struct {
	Factors map[string]float64
}

var _ LegacyJournalEstimateModifier = (*NameLegacyJournalEstimateAdjuster)(nil)

func (n *NameLegacyJournalEstimateAdjuster) Describe() string {
	return "by name"
}

func (n *NameLegacyJournalEstimateAdjuster) Adjust(item *LegacyJournalEstimate, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapLegacyJournalEstimateAdjuster struct {
	Cap float64
}

var _ LegacyJournalEstimateModifier = (*CapLegacyJournalEstimateAdjuster)(nil)

func (c *CapLegacyJournalEstimateAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyJournalEstimateAdjuster) Adjust(item *LegacyJournalEstimate, value float64) float64 {
	return min(value, c.Cap)
}

// LegacyJournalEstimateEngine runs the legacy journal estimate steps in order and keeps a trace of each.
type LegacyJournalEstimateEngine struct {
	Steps   []LegacyJournalEstimateModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyJournalEstimateEngine) Price(item *LegacyJournalEstimate) float64 {
	current := item.AdjustedValue()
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

func (l *LegacyJournalEstimateEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyJournalEstimateEngine) EvaluateAll(items []*LegacyJournalEstimate) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Price(item)
	}
	return results
}

func DefaultLegacyJournalEstimateEngine(flagsValue *flags.Registry) *LegacyJournalEstimateEngine {
	return &LegacyJournalEstimateEngine{
		Steps: []LegacyJournalEstimateModifier{
			&FlaggedLegacyJournalEstimateAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-journal-estimate-lenient",
				Percent: -1.4,
			},
			&NameLegacyJournalEstimateAdjuster{
				Factors: map[string]float64{"online": 1.07, "north": 1.18, "retail": 1.13},
			},
			&CapLegacyJournalEstimateAdjuster{Cap: 1280.0},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 11922.2,
	}
}

// LegacyJournalEstimateView how screens and exports show a legacy journal estimate.
type LegacyJournalEstimateView struct {
	Code           string
	Name           string
	FloorValueText string
	Priority       string
	TaxCode        string
	OwnerID        string
	UpdatedAtText  string
	Revision       string
	ExternalRef    string
	StatusLabel    string
}

func ToLegacyJournalEstimateView(item *LegacyJournalEstimate) *LegacyJournalEstimateView {
	return &LegacyJournalEstimateView{
		Code:           item.Code,
		Name:           item.Name,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Priority:       strconv.Itoa(item.Priority),
		TaxCode:        item.TaxCode,
		OwnerID:        item.OwnerID,
		UpdatedAtText:  strconv.Itoa(item.UpdatedAt),
		Revision:       strconv.Itoa(item.Revision),
		ExternalRef:    item.ExternalRef,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyJournalEstimateViews(items []*LegacyJournalEstimate) []*LegacyJournalEstimateView {
	views := []*LegacyJournalEstimateView{}
	for _, item := range items {
		views = append(views, ToLegacyJournalEstimateView(item))
	}
	return views
}

func SumLegacyJournalEstimateView(view *LegacyJournalEstimateView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedPriority, err := strconv.Atoi(view.Priority)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedFloorValue + float64(parsedPriority) + float64(parsedUpdatedAt), nil
}

// LegacyJournalEstimateService moves legacy journal estimates through their life cycle and keeps a journal of
// what it did.
type LegacyJournalEstimateService struct {
	Store     LegacyJournalEstimateStore
	Validator *LegacyJournalEstimateValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyJournalEstimateEngine
}

func (l *LegacyJournalEstimateService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyJournalEstimateService) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy journal estimate %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyJournalEstimateStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (l *LegacyJournalEstimateService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy journal estimate %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyJournalEstimateStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (l *LegacyJournalEstimateService) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy journal estimate %v not found", code)
	}
	result := l.Engine.Price(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyJournalEstimateService) Audit(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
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

func NewLegacyJournalEstimateService(store LegacyJournalEstimateStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyJournalEstimateService {
	return &LegacyJournalEstimateService{
		Store:     store,
		Validator: DefaultLegacyJournalEstimateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyJournalEstimateEngine(flagsValue),
	}
}

func LegacyJournalEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ProbeLegacyJournalEstimate runs the default retry policy against a probe that succeeds late.
func ProbeLegacyJournalEstimate() int {
	policy := retry.DefaultPolicy("legacy-journal-estimate")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LegacyJournalEstimateWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func LegacyJournalEstimateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
