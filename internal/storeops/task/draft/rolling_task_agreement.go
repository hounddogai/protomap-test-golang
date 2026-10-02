package draft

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

// RollingTaskAgreementStatus where a rolling task agreement is in its life cycle.
type RollingTaskAgreementStatus string

const (
	RollingTaskAgreementStatusNew     RollingTaskAgreementStatus = "new"
	RollingTaskAgreementStatusQueued  RollingTaskAgreementStatus = "queued"
	RollingTaskAgreementStatusRunning RollingTaskAgreementStatus = "running"
	RollingTaskAgreementStatusDone    RollingTaskAgreementStatus = "done"
	RollingTaskAgreementStatusFailed  RollingTaskAgreementStatus = "failed"
)

// RollingTaskAgreement is the record of a rolling task agreement and its current status.
type RollingTaskAgreement struct {
	Code       string
	Title      string
	Score      float64
	WindowDays int
	Quantity   int
	StartsAt   int
	Status     RollingTaskAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingTaskAgreement) IsTerminal() bool {
	switch r.Status {
	case RollingTaskAgreementStatusFailed:
		return true
	}
	return false
}

func (r *RollingTaskAgreement) CanMoveTo(next RollingTaskAgreementStatus) bool {
	switch r.Status {
	case RollingTaskAgreementStatusNew:
		switch next {
		case RollingTaskAgreementStatusQueued, RollingTaskAgreementStatusDone:
			return true
		}
		return false
	case RollingTaskAgreementStatusQueued:
		return next == RollingTaskAgreementStatusRunning || next == RollingTaskAgreementStatusDone
	case RollingTaskAgreementStatusRunning:
		return next == RollingTaskAgreementStatusDone
	case RollingTaskAgreementStatusDone:
		switch next {
		case RollingTaskAgreementStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RollingTaskAgreement) MoveTo(next RollingTaskAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling task agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.StartsAt = int(time.Now().Unix())
	return nil
}

func (r *RollingTaskAgreement) Label() string {
	return fmt.Sprintf("%v %v", "rolling task agreement", r.Code)
}

func (r *RollingTaskAgreement) ProjectedValue() float64 {
	return math.Round((float64(r.WindowDays)+r.Score)*100) / 100
}

func (r *RollingTaskAgreement) Copy() *RollingTaskAgreement {
	return &RollingTaskAgreement{
		Code:       r.Code,
		Title:      r.Title,
		Score:      r.Score,
		WindowDays: r.WindowDays,
		Quantity:   r.Quantity,
		StartsAt:   r.StartsAt,
		Status:     r.Status,
	}
}

func (r *RollingTaskAgreement) GroupKey() string {
	return text.Normalize(r.Title)
}

// NewRollingTaskAgreement starts a rolling task agreement in status new.
func NewRollingTaskAgreement(code string, title string) *RollingTaskAgreement {
	return &RollingTaskAgreement{
		Code:       code,
		Title:      title,
		Score:      0.0,
		WindowDays: 0,
		Quantity:   0,
		StartsAt:   0,
		Status:     RollingTaskAgreementStatusNew,
	}
}

// RollingTaskAgreementRule is a rule a rolling task agreement must pass. Check returns its problems, or none.
type RollingTaskAgreementRule interface {
	Check(item *RollingTaskAgreement) []string
}

type RollingTaskAgreementStartsAtRangeRule struct {
	Min int
	Max int
}

var _ RollingTaskAgreementRule = (*RollingTaskAgreementStartsAtRangeRule)(nil)

func (r *RollingTaskAgreementStartsAtRangeRule) Check(item *RollingTaskAgreement) []string {
	value := item.StartsAt
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingTaskAgreementWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ RollingTaskAgreementRule = (*RollingTaskAgreementWindowDaysRangeRule)(nil)

func (r *RollingTaskAgreementWindowDaysRangeRule) Check(item *RollingTaskAgreement) []string {
	value := item.WindowDays
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("window days %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("window days %v is above %v", value, r.Max))
	}
	return problems
}

type RollingTaskAgreementCodePrefixRule struct {
	Prefix string
}

var _ RollingTaskAgreementRule = (*RollingTaskAgreementCodePrefixRule)(nil)

func (r *RollingTaskAgreementCodePrefixRule) Check(item *RollingTaskAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RollingTaskAgreementAllowedCodeRule struct {
	Allowed []string
}

var _ RollingTaskAgreementRule = (*RollingTaskAgreementAllowedCodeRule)(nil)

func (r *RollingTaskAgreementAllowedCodeRule) Check(item *RollingTaskAgreement) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type RollingTaskAgreementRequiredCodeRule struct {
	Message string
}

var _ RollingTaskAgreementRule = (*RollingTaskAgreementRequiredCodeRule)(nil)

func (r *RollingTaskAgreementRequiredCodeRule) Check(item *RollingTaskAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RollingTaskAgreementValidator runs every rule of a rolling task agreement.
type RollingTaskAgreementValidator struct {
	Rules []RollingTaskAgreementRule
}

func (r *RollingTaskAgreementValidator) Validate(item *RollingTaskAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RollingTaskAgreementValidator) RequireValid(item *RollingTaskAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingTaskAgreementValidator) ValidateAll(items []*RollingTaskAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingTaskAgreementValidator() *RollingTaskAgreementValidator {
	return &RollingTaskAgreementValidator{
		Rules: []RollingTaskAgreementRule{
			&RollingTaskAgreementStartsAtRangeRule{Min: 255, Max: 86400},
			&RollingTaskAgreementWindowDaysRangeRule{Min: 64, Max: 3600},
			&RollingTaskAgreementCodePrefixRule{Prefix: "REF"},
			&RollingTaskAgreementAllowedCodeRule{Allowed: []string{"regional", "default"}},
			&RollingTaskAgreementRequiredCodeRule{Message: "rolling task agreement needs an entry"},
		},
	}
}

// RollingTaskAgreementStore keeps rolling task agreements by code.
type RollingTaskAgreementStore interface {
	Find(code string) (*RollingTaskAgreement, bool)
	Save(item *RollingTaskAgreement)
	Remove(code string) bool
	List() []*RollingTaskAgreement
}

// MemoryRollingTaskAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRollingTaskAgreementStore struct {
	Items map[string]*RollingTaskAgreement
	Order []string
}

var _ RollingTaskAgreementStore = (*MemoryRollingTaskAgreementStore)(nil)

func (m *MemoryRollingTaskAgreementStore) Find(code string) (*RollingTaskAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingTaskAgreementStore) Save(item *RollingTaskAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingTaskAgreementStore) Remove(code string) bool {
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

func (m *MemoryRollingTaskAgreementStore) List() []*RollingTaskAgreement {
	out := []*RollingTaskAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingTaskAgreementStore() RollingTaskAgreementStore {
	return &MemoryRollingTaskAgreementStore{Items: map[string]*RollingTaskAgreement{}, Order: []string{}}
}

// CachedRollingTaskAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRollingTaskAgreementStore struct {
	Inner  RollingTaskAgreementStore
	Cache  *cache.TTLCache[*RollingTaskAgreement]
	Hits   int
	Misses int
}

var _ RollingTaskAgreementStore = (*CachedRollingTaskAgreementStore)(nil)

func (c *CachedRollingTaskAgreementStore) Find(code string) (*RollingTaskAgreement, bool) {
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

func (c *CachedRollingTaskAgreementStore) Save(item *RollingTaskAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingTaskAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingTaskAgreementStore) List() []*RollingTaskAgreement {
	return c.Inner.List()
}

func NewCachedRollingTaskAgreementStore(inner RollingTaskAgreementStore, ttl int, clockValue clock.Clock) RollingTaskAgreementStore {
	return &CachedRollingTaskAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingTaskAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingTaskAgreementQuery selects rolling task agreements. Empty fields match all.
type RollingTaskAgreementQuery struct {
	Title         string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (r *RollingTaskAgreementQuery) Matches(item *RollingTaskAgreement) bool {
	if r.Title != "" && text.Normalize(item.Title) != text.Normalize(r.Title) {
		return false
	}
	if item.WindowDays < r.MinWindowDays {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingTaskAgreementQuery) Apply(items []*RollingTaskAgreement) []*RollingTaskAgreement {
	matched := collections.Filter(items, func(candidate *RollingTaskAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingTaskAgreements(store RollingTaskAgreementStore, query *RollingTaskAgreementQuery) []*RollingTaskAgreement {
	return query.Apply(store.List())
}

// RollingTaskAgreementStep is one step of the rolling task agreement calculation.
type RollingTaskAgreementStep interface {
	Describe() string
	Adjust(item *RollingTaskAgreement, value float64) float64
}

type MinimumRollingTaskAgreementAdjuster struct {
	Minimum float64
}

var _ RollingTaskAgreementStep = (*MinimumRollingTaskAgreementAdjuster)(nil)

func (m *MinimumRollingTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRollingTaskAgreementAdjuster) Adjust(item *RollingTaskAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapRollingTaskAgreementAdjuster struct {
	Cap float64
}

var _ RollingTaskAgreementStep = (*CapRollingTaskAgreementAdjuster)(nil)

func (c *CapRollingTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRollingTaskAgreementAdjuster) Adjust(item *RollingTaskAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRollingTaskAgreementAdjuster struct {
	Step float64
}

var _ RollingTaskAgreementStep = (*RoundingRollingTaskAgreementAdjuster)(nil)

func (r *RoundingRollingTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRollingTaskAgreementAdjuster) Adjust(item *RollingTaskAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleRollingTaskAgreementAdjuster struct {
	Factors map[string]float64
}

var _ RollingTaskAgreementStep = (*TitleRollingTaskAgreementAdjuster)(nil)

func (trtaa *TitleRollingTaskAgreementAdjuster) Describe() string {
	return "by title"
}

func (trtaa *TitleRollingTaskAgreementAdjuster) Adjust(item *RollingTaskAgreement, value float64) float64 {
	factor, ok := trtaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredRollingTaskAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ RollingTaskAgreementStep = (*TieredRollingTaskAgreementAdjuster)(nil)

func (trtaa *TieredRollingTaskAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trtaa.Bounds))
}

func (trtaa *TieredRollingTaskAgreementAdjuster) Adjust(item *RollingTaskAgreement, value float64) float64 {
	for index := range len(trtaa.Bounds) {
		if value <= trtaa.Bounds[index] && index < len(trtaa.Rates) {
			return value * trtaa.Rates[index]
		}
	}
	return value
}

// RollingTaskAgreementEngine runs the rolling task agreement steps in order and keeps a trace of each.
type RollingTaskAgreementEngine struct {
	Steps   []RollingTaskAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RollingTaskAgreementEngine) Price(item *RollingTaskAgreement) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RollingTaskAgreementEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RollingTaskAgreementEngine) EvaluateAll(items []*RollingTaskAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRollingTaskAgreementEngine() *RollingTaskAgreementEngine {
	return &RollingTaskAgreementEngine{
		Steps: []RollingTaskAgreementStep{
			&MinimumRollingTaskAgreementAdjuster{Minimum: 40.8},
			&CapRollingTaskAgreementAdjuster{Cap: 1828.0},
			&RoundingRollingTaskAgreementAdjuster{Step: 0.05},
			&TitleRollingTaskAgreementAdjuster{Factors: map[string]float64{"south": 0.89}},
			&TieredRollingTaskAgreementAdjuster{Bounds: []float64{2196.0, 3436.0}, Rates: []float64{1.0, 1.07}},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 39648.0,
	}
}

// RollingTaskAgreementView how screens and exports show a rolling task agreement.
type RollingTaskAgreementView struct {
	Code        string
	Title       string
	Score       string
	WindowDays  string
	Quantity    string
	StartsAt    string
	StatusLabel string
}

func ToRollingTaskAgreementView(item *RollingTaskAgreement) *RollingTaskAgreementView {
	return &RollingTaskAgreementView{
		Code:        item.Code,
		Title:       item.Title,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		WindowDays:  strconv.Itoa(item.WindowDays),
		Quantity:    strconv.Itoa(item.Quantity),
		StartsAt:    strconv.Itoa(item.StartsAt),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingTaskAgreementViews(items []*RollingTaskAgreement) []*RollingTaskAgreementView {
	views := []*RollingTaskAgreementView{}
	for _, item := range items {
		views = append(views, ToRollingTaskAgreementView(item))
	}
	return views
}

func SumRollingTaskAgreementView(view *RollingTaskAgreementView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedScore + float64(parsedWindowDays) + float64(parsedQuantity), nil
}

// RollingTaskAgreementCoordinator moves rolling task agreements through their life cycle and keeps a journal
// of what it did.
type RollingTaskAgreementCoordinator struct {
	Store     RollingTaskAgreementStore
	Validator *RollingTaskAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RollingTaskAgreementEngine
}

func (r *RollingTaskAgreementCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingTaskAgreementCoordinator) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling task agreement %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingTaskAgreementStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingTaskAgreementCoordinator) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling task agreement %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingTaskAgreementStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingTaskAgreementCoordinator) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("rolling task agreement %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RollingTaskAgreementCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRollingTaskAgreementCoordinator(store RollingTaskAgreementStore, clockValue clock.Clock) *RollingTaskAgreementCoordinator {
	return &RollingTaskAgreementCoordinator{
		Store:     store,
		Validator: DefaultRollingTaskAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRollingTaskAgreementEngine(),
	}
}

// NormalizeRollingTaskAgreementCode puts a rolling task agreement code in its canonical RTA- form.
func NormalizeRollingTaskAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RTA-") {
		return clean
	}
	return fmt.Sprintf("RTA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRollingTaskAgreement names the band a rolling task agreement score falls in.
func ClassifyRollingTaskAgreement(score float64) string {
	if score < 37.3 {
		return "watch"
	}
	if score < 74.3 {
		return "minimal"
	}
	return "high"
}
