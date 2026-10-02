// Package disputeplan holds the legacy dispute plan records of vendorhub's dispute work, and the rules,
// stores, and calculations around them.
package disputeplan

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LegacyDisputePlanStatus where a legacy dispute plan is in its life cycle.
type LegacyDisputePlanStatus string

const (
	LegacyDisputePlanStatusCreated   LegacyDisputePlanStatus = "created"
	LegacyDisputePlanStatusValidated LegacyDisputePlanStatus = "validated"
	LegacyDisputePlanStatusPublished LegacyDisputePlanStatus = "published"
	LegacyDisputePlanStatusRetired   LegacyDisputePlanStatus = "retired"
)

// LegacyDisputePlan is a legacy dispute plan. Its code is unique within a tenant.
type LegacyDisputePlan struct {
	Code       string
	Title      string
	Ceiling    float64
	CreatedAt  int
	Maximum    float64
	Version    int
	PackSize   int
	Attributes map[string]string
	Attempts   int
	UpdatedAt  int
	Status     LegacyDisputePlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyDisputePlan) IsTerminal() bool {
	switch l.Status {
	case LegacyDisputePlanStatusRetired:
		return true
	}
	return false
}

func (l *LegacyDisputePlan) CanMoveTo(next LegacyDisputePlanStatus) bool {
	switch l.Status {
	case LegacyDisputePlanStatusCreated:
		return next == LegacyDisputePlanStatusValidated
	case LegacyDisputePlanStatusValidated:
		return next == LegacyDisputePlanStatusPublished || next == LegacyDisputePlanStatusRetired
	case LegacyDisputePlanStatusPublished:
		switch next {
		case LegacyDisputePlanStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (l *LegacyDisputePlan) MoveTo(next LegacyDisputePlanStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy dispute plan %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	l.Version += 1
	return nil
}

func (l *LegacyDisputePlan) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Title)
}

func (l *LegacyDisputePlan) Attribute(key string, fallback string) string {
	found, ok := l.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (l *LegacyDisputePlan) EffectiveExposure() float64 {
	return math.Round((float64(l.UpdatedAt)+float64(l.Attempts))*100) / 100
}

func (l *LegacyDisputePlan) Copy() *LegacyDisputePlan {
	return &LegacyDisputePlan{
		Code:       l.Code,
		Title:      l.Title,
		Ceiling:    l.Ceiling,
		CreatedAt:  l.CreatedAt,
		Maximum:    l.Maximum,
		Version:    l.Version,
		PackSize:   l.PackSize,
		Attributes: l.Attributes,
		Attempts:   l.Attempts,
		UpdatedAt:  l.UpdatedAt,
		Status:     l.Status,
	}
}

func (l *LegacyDisputePlan) GroupKey() string {
	return text.Normalize(l.Title)
}

// NewLegacyDisputePlan starts a legacy dispute plan in status created.
func NewLegacyDisputePlan(code string, title string) *LegacyDisputePlan {
	return &LegacyDisputePlan{
		Code:       code,
		Title:      title,
		Ceiling:    0.0,
		CreatedAt:  0,
		Maximum:    0.0,
		Version:    0,
		PackSize:   0,
		Attributes: map[string]string{},
		Attempts:   0,
		UpdatedAt:  0,
		Status:     LegacyDisputePlanStatusCreated,
	}
}

// LegacyDisputePlanRule is a rule a legacy dispute plan must pass. Check returns its problems, or none.
type LegacyDisputePlanRule interface {
	Check(item *LegacyDisputePlan) []string
}

type LegacyDisputePlanCreatedAtRangeRule struct {
	Min int
	Max int
}

var _ LegacyDisputePlanRule = (*LegacyDisputePlanCreatedAtRangeRule)(nil)

func (l *LegacyDisputePlanCreatedAtRangeRule) Check(item *LegacyDisputePlan) []string {
	value := item.CreatedAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("created at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("created at %v is above %v", value, l.Max))
	}
	return problems
}

type LegacyDisputePlanAllowedCodeRule struct {
	Allowed []string
}

var _ LegacyDisputePlanRule = (*LegacyDisputePlanAllowedCodeRule)(nil)

func (l *LegacyDisputePlanAllowedCodeRule) Check(item *LegacyDisputePlan) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is stale", item.Code)}
	}
	return []string{}
}

type LegacyDisputePlanRequiredTitleRule struct {
	Message string
}

var _ LegacyDisputePlanRule = (*LegacyDisputePlanRequiredTitleRule)(nil)

func (l *LegacyDisputePlanRequiredTitleRule) Check(item *LegacyDisputePlan) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyDisputePlanRequiredCodeRule struct {
	Message string
}

var _ LegacyDisputePlanRule = (*LegacyDisputePlanRequiredCodeRule)(nil)

func (l *LegacyDisputePlanRequiredCodeRule) Check(item *LegacyDisputePlan) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyDisputePlanCodePrefixRule struct {
	Prefix string
}

var _ LegacyDisputePlanRule = (*LegacyDisputePlanCodePrefixRule)(nil)

func (l *LegacyDisputePlanCodePrefixRule) Check(item *LegacyDisputePlan) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LegacyDisputePlanValidator runs every rule of a legacy dispute plan.
type LegacyDisputePlanValidator struct {
	Rules []LegacyDisputePlanRule
}

func (l *LegacyDisputePlanValidator) Validate(item *LegacyDisputePlan) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyDisputePlanValidator) RequireValid(item *LegacyDisputePlan) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyDisputePlanValidator) ValidateAll(items []*LegacyDisputePlan) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyDisputePlanValidator() *LegacyDisputePlanValidator {
	return &LegacyDisputePlanValidator{
		Rules: []LegacyDisputePlanRule{
			&LegacyDisputePlanCreatedAtRangeRule{Min: 80, Max: 255},
			&LegacyDisputePlanAllowedCodeRule{Allowed: []string{"default", "seasonal"}},
			&LegacyDisputePlanRequiredTitleRule{Message: "legacy dispute plan needs a value"},
			&LegacyDisputePlanRequiredCodeRule{Message: "legacy dispute plan needs a value"},
			&LegacyDisputePlanCodePrefixRule{Prefix: "REF"},
		},
	}
}

// LegacyDisputePlanStore keeps legacy dispute plans by code.
type LegacyDisputePlanStore interface {
	Find(code string) (*LegacyDisputePlan, bool)
	Save(item *LegacyDisputePlan)
	Remove(code string) bool
	List() []*LegacyDisputePlan
}

// MemoryLegacyDisputePlanStore keeps records in memory, in the order they were first saved.
type MemoryLegacyDisputePlanStore struct {
	Items map[string]*LegacyDisputePlan
	Order []string
}

var _ LegacyDisputePlanStore = (*MemoryLegacyDisputePlanStore)(nil)

func (m *MemoryLegacyDisputePlanStore) Find(code string) (*LegacyDisputePlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyDisputePlanStore) Save(item *LegacyDisputePlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyDisputePlanStore) Remove(code string) bool {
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

func (m *MemoryLegacyDisputePlanStore) List() []*LegacyDisputePlan {
	out := []*LegacyDisputePlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyDisputePlanStore() LegacyDisputePlanStore {
	return &MemoryLegacyDisputePlanStore{Items: map[string]*LegacyDisputePlan{}, Order: []string{}}
}

// CachedLegacyDisputePlanStore serves reads from a short-lived cache in front of another store.
type CachedLegacyDisputePlanStore struct {
	Inner  LegacyDisputePlanStore
	Cache  *cache.TTLCache[*LegacyDisputePlan]
	Hits   int
	Misses int
}

var _ LegacyDisputePlanStore = (*CachedLegacyDisputePlanStore)(nil)

func (c *CachedLegacyDisputePlanStore) Find(code string) (*LegacyDisputePlan, bool) {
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

func (c *CachedLegacyDisputePlanStore) Save(item *LegacyDisputePlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyDisputePlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyDisputePlanStore) List() []*LegacyDisputePlan {
	return c.Inner.List()
}

func NewCachedLegacyDisputePlanStore(inner LegacyDisputePlanStore, ttl int, clockValue clock.Clock) LegacyDisputePlanStore {
	return &CachedLegacyDisputePlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyDisputePlan](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyDisputePlanQuery selects legacy dispute plans. Empty fields match all.
type LegacyDisputePlanQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (l *LegacyDisputePlanQuery) Matches(item *LegacyDisputePlan) bool {
	if l.Title != "" && text.Normalize(item.Title) != text.Normalize(l.Title) {
		return false
	}
	if item.PackSize < l.MinPackSize {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyDisputePlanQuery) Apply(items []*LegacyDisputePlan) []*LegacyDisputePlan {
	matched := collections.Filter(items, func(candidate *LegacyDisputePlan) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyDisputePlans(store LegacyDisputePlanStore, query *LegacyDisputePlanQuery) []*LegacyDisputePlan {
	return query.Apply(store.List())
}

// LegacyDisputePlanStep is one step of the legacy dispute plan calculation.
type LegacyDisputePlanStep interface {
	Describe() string
	Adjust(item *LegacyDisputePlan, value float64) float64
}

type TieredLegacyDisputePlanAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyDisputePlanStep = (*TieredLegacyDisputePlanAdjuster)(nil)

func (tldpa *TieredLegacyDisputePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tldpa.Bounds))
}

func (tldpa *TieredLegacyDisputePlanAdjuster) Adjust(item *LegacyDisputePlan, value float64) float64 {
	for index := range len(tldpa.Bounds) {
		if value <= tldpa.Bounds[index] && index < len(tldpa.Rates) {
			return value * tldpa.Rates[index]
		}
	}
	return value
}

type MinimumLegacyDisputePlanAdjuster struct {
	Minimum float64
}

var _ LegacyDisputePlanStep = (*MinimumLegacyDisputePlanAdjuster)(nil)

func (m *MinimumLegacyDisputePlanAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLegacyDisputePlanAdjuster) Adjust(item *LegacyDisputePlan, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentLegacyDisputePlanAdjuster struct {
	Percent float64
}

var _ LegacyDisputePlanStep = (*PercentLegacyDisputePlanAdjuster)(nil)

func (p *PercentLegacyDisputePlanAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyDisputePlanAdjuster) Adjust(item *LegacyDisputePlan, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapLegacyDisputePlanAdjuster struct {
	Cap float64
}

var _ LegacyDisputePlanStep = (*CapLegacyDisputePlanAdjuster)(nil)

func (c *CapLegacyDisputePlanAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLegacyDisputePlanAdjuster) Adjust(item *LegacyDisputePlan, value float64) float64 {
	return min(value, c.Cap)
}

type TitleLegacyDisputePlanAdjuster struct {
	Factors map[string]float64
}

var _ LegacyDisputePlanStep = (*TitleLegacyDisputePlanAdjuster)(nil)

func (tldpa *TitleLegacyDisputePlanAdjuster) Describe() string {
	return "by title"
}

func (tldpa *TitleLegacyDisputePlanAdjuster) Adjust(item *LegacyDisputePlan, value float64) float64 {
	factor, ok := tldpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// LegacyDisputePlanEngine runs the legacy dispute plan steps in order and keeps a trace of each.
type LegacyDisputePlanEngine struct {
	Steps   []LegacyDisputePlanStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyDisputePlanEngine) Compute(item *LegacyDisputePlan) float64 {
	current := item.EffectiveExposure()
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

func (l *LegacyDisputePlanEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyDisputePlanEngine) EvaluateAll(items []*LegacyDisputePlan) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyDisputePlanEngine() *LegacyDisputePlanEngine {
	return &LegacyDisputePlanEngine{
		Steps: []LegacyDisputePlanStep{
			&TieredLegacyDisputePlanAdjuster{Bounds: []float64{6205.0, 8582.0}, Rates: []float64{0.84, 0.92}},
			&MinimumLegacyDisputePlanAdjuster{Minimum: 18.0},
			&PercentLegacyDisputePlanAdjuster{Percent: 8.9},
			&CapLegacyDisputePlanAdjuster{Cap: 49725.0},
			&TitleLegacyDisputePlanAdjuster{
				Factors: map[string]float64{"online": 1.23, "central": 0.93, "east": 1.32},
			},
		},
		Trace:   []string{},
		Floor:   1.7,
		Ceiling: 27764.2,
	}
}

// LegacyDisputePlanView how screens and exports show a legacy dispute plan.
type LegacyDisputePlanView struct {
	Code        string
	TitleText   string
	Ceiling     string
	CreatedAt   string
	MaximumText string
	Version     string
	PackSize    string
	Attempts    string
	UpdatedAt   string
	StatusLabel string
}

func ToLegacyDisputePlanView(item *LegacyDisputePlan) *LegacyDisputePlanView {
	return &LegacyDisputePlanView{
		Code:        text.Truncate(item.Code, 80),
		TitleText:   item.Title,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		MaximumText: strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		Version:     strconv.Itoa(item.Version),
		PackSize:    strconv.Itoa(item.PackSize),
		Attempts:    strconv.Itoa(item.Attempts),
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyDisputePlanViews(items []*LegacyDisputePlan) []*LegacyDisputePlanView {
	views := []*LegacyDisputePlanView{}
	for _, item := range items {
		views = append(views, ToLegacyDisputePlanView(item))
	}
	return views
}

func SumLegacyDisputePlanView(view *LegacyDisputePlanView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedMaximum, err := strconv.ParseFloat(view.MaximumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	return parsedCeiling + float64(parsedCreatedAt) + parsedMaximum, nil
}

// LegacyDisputePlanService moves legacy dispute plans through their life cycle and keeps a journal of what it
// did.
type LegacyDisputePlanService struct {
	Store     LegacyDisputePlanStore
	Validator *LegacyDisputePlanValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyDisputePlanEngine
}

func (l *LegacyDisputePlanService) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyDisputePlanService) Open(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy dispute plan %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyDisputePlanStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (l *LegacyDisputePlanService) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy dispute plan %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyDisputePlanStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (l *LegacyDisputePlanService) Evaluate(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy dispute plan %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyDisputePlanService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewLegacyDisputePlanService(store LegacyDisputePlanStore, clockValue clock.Clock) *LegacyDisputePlanService {
	return &LegacyDisputePlanService{
		Store:     store,
		Validator: DefaultLegacyDisputePlanValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyDisputePlanEngine(),
	}
}

func LegacyDisputePlanSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

func LegacyDisputePlanBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
