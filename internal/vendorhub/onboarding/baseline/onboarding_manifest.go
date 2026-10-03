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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingManifestStatus where a onboarding manifest is in its life cycle.
type OnboardingManifestStatus string

const (
	OnboardingManifestStatusPlanned    OnboardingManifestStatus = "planned"
	OnboardingManifestStatusScheduled  OnboardingManifestStatus = "scheduled"
	OnboardingManifestStatusInProgress OnboardingManifestStatus = "in_progress"
	OnboardingManifestStatusCompleted  OnboardingManifestStatus = "completed"
	OnboardingManifestStatusCancelled  OnboardingManifestStatus = "cancelled"
)

// OnboardingManifest is a onboarding manifest as the onboarding team keeps it.
type OnboardingManifest struct {
	Code       string
	Title      string
	ExpiresAt  int
	Retries    int
	Attributes map[string]string
	Quantity   int
	Budget     float64
	Minimum    float64
	Threshold  float64
	CreatedAt  int
	Status     OnboardingManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingManifest) IsTerminal() bool {
	switch o.Status {
	case OnboardingManifestStatusCancelled:
		return true
	}
	return false
}

func (o *OnboardingManifest) CanMoveTo(next OnboardingManifestStatus) bool {
	switch o.Status {
	case OnboardingManifestStatusPlanned:
		return next == OnboardingManifestStatusInProgress || next == OnboardingManifestStatusCancelled
	case OnboardingManifestStatusScheduled:
		return next == OnboardingManifestStatusCompleted || next == OnboardingManifestStatusCancelled
	case OnboardingManifestStatusInProgress:
		switch next {
		case OnboardingManifestStatusCompleted:
			return true
		}
		return false
	case OnboardingManifestStatusCompleted:
		return next == OnboardingManifestStatusCancelled
	}
	return false
}

func (o *OnboardingManifest) MoveTo(next OnboardingManifestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding manifest %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingManifest) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OnboardingManifest) Attribute(key string, fallback string) string {
	found, ok := o.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (o *OnboardingManifest) AdjustedExposure() float64 {
	return math.Round((o.Threshold-float64(o.Retries))*100) / 100
}

func (o *OnboardingManifest) Copy() *OnboardingManifest {
	return &OnboardingManifest{
		Code:       o.Code,
		Title:      o.Title,
		ExpiresAt:  o.ExpiresAt,
		Retries:    o.Retries,
		Attributes: o.Attributes,
		Quantity:   o.Quantity,
		Budget:     o.Budget,
		Minimum:    o.Minimum,
		Threshold:  o.Threshold,
		CreatedAt:  o.CreatedAt,
		Status:     o.Status,
	}
}

func (o *OnboardingManifest) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOnboardingManifest starts a onboarding manifest in status planned.
func NewOnboardingManifest(code string, title string) *OnboardingManifest {
	return &OnboardingManifest{
		Code:       code,
		Title:      title,
		ExpiresAt:  0,
		Retries:    0,
		Attributes: map[string]string{},
		Quantity:   0,
		Budget:     0.0,
		Minimum:    0.0,
		Threshold:  0.0,
		CreatedAt:  0,
		Status:     OnboardingManifestStatusPlanned,
	}
}

// OnboardingManifestRule is a rule a onboarding manifest must pass. Check returns its problems, or none.
type OnboardingManifestRule interface {
	Check(item *OnboardingManifest) []string
}

type OnboardingManifestExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ OnboardingManifestRule = (*OnboardingManifestExpiresAtRangeRule)(nil)

func (o *OnboardingManifestExpiresAtRangeRule) Check(item *OnboardingManifest) []string {
	value := item.ExpiresAt
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OnboardingManifestRequiredCodeRule struct {
	Message string
}

var _ OnboardingManifestRule = (*OnboardingManifestRequiredCodeRule)(nil)

func (o *OnboardingManifestRequiredCodeRule) Check(item *OnboardingManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingManifestRetriesRangeRule struct {
	Min int
	Max int
}

var _ OnboardingManifestRule = (*OnboardingManifestRetriesRangeRule)(nil)

func (o *OnboardingManifestRetriesRangeRule) Check(item *OnboardingManifest) []string {
	value := item.Retries
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OnboardingManifestValidator runs every rule of a onboarding manifest.
type OnboardingManifestValidator struct {
	Rules []OnboardingManifestRule
}

func (o *OnboardingManifestValidator) Validate(item *OnboardingManifest) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingManifestValidator) RequireValid(item *OnboardingManifest) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingManifestValidator) ValidateAll(items []*OnboardingManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingManifestValidator() *OnboardingManifestValidator {
	return &OnboardingManifestValidator{
		Rules: []OnboardingManifestRule{
			&OnboardingManifestExpiresAtRangeRule{Min: 16, Max: 86400},
			&OnboardingManifestRequiredCodeRule{Message: "onboarding manifest needs this field"},
			&OnboardingManifestRetriesRangeRule{Min: 80, Max: 3600},
		},
	}
}

// OnboardingManifestStore keeps onboarding manifests by code.
type OnboardingManifestStore interface {
	Find(code string) (*OnboardingManifest, bool)
	Save(item *OnboardingManifest)
	Remove(code string) bool
	List() []*OnboardingManifest
}

// MemoryOnboardingManifestStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingManifestStore struct {
	Items map[string]*OnboardingManifest
	Order []string
}

var _ OnboardingManifestStore = (*MemoryOnboardingManifestStore)(nil)

func (m *MemoryOnboardingManifestStore) Find(code string) (*OnboardingManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingManifestStore) Save(item *OnboardingManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingManifestStore) Remove(code string) bool {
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

func (m *MemoryOnboardingManifestStore) List() []*OnboardingManifest {
	out := []*OnboardingManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingManifestStore() OnboardingManifestStore {
	return &MemoryOnboardingManifestStore{Items: map[string]*OnboardingManifest{}, Order: []string{}}
}

// CachedOnboardingManifestStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingManifestStore struct {
	Inner  OnboardingManifestStore
	Cache  *cache.TTLCache[*OnboardingManifest]
	Hits   int
	Misses int
}

var _ OnboardingManifestStore = (*CachedOnboardingManifestStore)(nil)

func (c *CachedOnboardingManifestStore) Find(code string) (*OnboardingManifest, bool) {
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

func (c *CachedOnboardingManifestStore) Save(item *OnboardingManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingManifestStore) List() []*OnboardingManifest {
	return c.Inner.List()
}

func NewCachedOnboardingManifestStore(inner OnboardingManifestStore, ttl int, clockValue clock.Clock) OnboardingManifestStore {
	return &CachedOnboardingManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingManifestQuery selects onboarding manifests. Empty fields match all.
type OnboardingManifestQuery struct {
	Title      string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (o *OnboardingManifestQuery) Matches(item *OnboardingManifest) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Minimum < o.MinMinimum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingManifestQuery) Apply(items []*OnboardingManifest) []*OnboardingManifest {
	matched := collections.Filter(items, func(candidate *OnboardingManifest) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingManifests(store OnboardingManifestStore, query *OnboardingManifestQuery) []*OnboardingManifest {
	return query.Apply(store.List())
}

// OnboardingManifestFactor is one step of the onboarding manifest calculation.
type OnboardingManifestFactor interface {
	Describe() string
	Adjust(item *OnboardingManifest, value float64) float64
}

type MinimumOnboardingManifestAdjuster struct {
	Minimum float64
}

var _ OnboardingManifestFactor = (*MinimumOnboardingManifestAdjuster)(nil)

func (m *MinimumOnboardingManifestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingManifestAdjuster) Adjust(item *OnboardingManifest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingOnboardingManifestAdjuster struct {
	Step float64
}

var _ OnboardingManifestFactor = (*RoundingOnboardingManifestAdjuster)(nil)

func (r *RoundingOnboardingManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingManifestAdjuster) Adjust(item *OnboardingManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleOnboardingManifestAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingManifestFactor = (*TitleOnboardingManifestAdjuster)(nil)

func (toma *TitleOnboardingManifestAdjuster) Describe() string {
	return "by title"
}

func (toma *TitleOnboardingManifestAdjuster) Adjust(item *OnboardingManifest, value float64) float64 {
	factor, ok := toma.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// OnboardingManifestEngine runs the onboarding manifest steps in order and keeps a trace of each.
type OnboardingManifestEngine struct {
	Steps   []OnboardingManifestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingManifestEngine) Price(item *OnboardingManifest) float64 {
	current := item.AdjustedExposure()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OnboardingManifestEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingManifestEngine) EvaluateAll(items []*OnboardingManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOnboardingManifestEngine() *OnboardingManifestEngine {
	return &OnboardingManifestEngine{
		Steps: []OnboardingManifestFactor{
			&MinimumOnboardingManifestAdjuster{Minimum: 43.0},
			&RoundingOnboardingManifestAdjuster{Step: 0.1},
			&TitleOnboardingManifestAdjuster{
				Factors: map[string]float64{"north": 0.95, "retail": 0.78, "central": 1.4},
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 88261.9,
	}
}

// OnboardingManifestView how screens and exports show a onboarding manifest.
type OnboardingManifestView struct {
	Code          string
	Title         string
	ExpiresAtText string
	Retries       string
	QuantityText  string
	Budget        string
	Minimum       string
	Threshold     string
	CreatedAt     string
	StatusLabel   string
}

func ToOnboardingManifestView(item *OnboardingManifest) *OnboardingManifestView {
	return &OnboardingManifestView{
		Code:          item.Code,
		Title:         text.Truncate(item.Title, 40),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Retries:       strconv.Itoa(item.Retries),
		QuantityText:  strconv.Itoa(item.Quantity),
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Minimum:       strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Threshold:     strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		CreatedAt:     strconv.Itoa(item.CreatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingManifestViews(items []*OnboardingManifest) []*OnboardingManifestView {
	views := []*OnboardingManifestView{}
	for _, item := range items {
		views = append(views, ToOnboardingManifestView(item))
	}
	return views
}

func SumOnboardingManifestView(view *OnboardingManifestView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedRetries) + float64(parsedQuantity), nil
}

// OnboardingManifestReport totals of onboarding manifests by title.
type OnboardingManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingManifestReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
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

func BuildOnboardingManifestReport(title string, items []*OnboardingManifest, clockValue clock.Clock) *OnboardingManifestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &OnboardingManifestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OnboardingManifestDesk moves onboarding manifests through their life cycle and keeps a journal of what it
// did.
type OnboardingManifestDesk struct {
	Store     OnboardingManifestStore
	Validator *OnboardingManifestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingManifestEngine
}

func (o *OnboardingManifestDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingManifestDesk) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding manifest %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingManifestStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (o *OnboardingManifestDesk) Finish(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding manifest %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingManifestStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (o *OnboardingManifestDesk) Quote(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding manifest %v not found", code)
	}
	result := o.Engine.Price(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingManifestDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewOnboardingManifestDesk(store OnboardingManifestStore, clockValue clock.Clock) *OnboardingManifestDesk {
	return &OnboardingManifestDesk{
		Store:     store,
		Validator: DefaultOnboardingManifestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingManifestEngine(),
	}
}

func MergeOnboardingManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OnboardingManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

func OnboardingManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.85
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
