package template

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationPreferenceStatus where a reconciliation preference is in its life cycle.
type ReconciliationPreferenceStatus string

const (
	ReconciliationPreferenceStatusCreated   ReconciliationPreferenceStatus = "created"
	ReconciliationPreferenceStatusValidated ReconciliationPreferenceStatus = "validated"
	ReconciliationPreferenceStatusPublished ReconciliationPreferenceStatus = "published"
	ReconciliationPreferenceStatusRetired   ReconciliationPreferenceStatus = "retired"
)

// ReconciliationPreference is a reconciliation preference as the reconciliation team keeps it.
type ReconciliationPreference struct {
	Code         string
	Title        string
	Checksum     string
	Description  string
	Country      string
	ShelfCode    string
	SKU          string
	Segment      string
	Attempts     int
	ContactEmail string
	Status       ReconciliationPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationPreference) IsTerminal() bool {
	switch r.Status {
	case ReconciliationPreferenceStatusRetired:
		return true
	}
	return false
}

func (r *ReconciliationPreference) CanMoveTo(next ReconciliationPreferenceStatus) bool {
	switch r.Status {
	case ReconciliationPreferenceStatusCreated:
		return next == ReconciliationPreferenceStatusRetired
	case ReconciliationPreferenceStatusValidated:
		return next == ReconciliationPreferenceStatusPublished || next == ReconciliationPreferenceStatusRetired
	case ReconciliationPreferenceStatusPublished:
		switch next {
		case ReconciliationPreferenceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationPreference) MoveTo(next ReconciliationPreferenceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation preference %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationPreference) Label() string {
	return fmt.Sprintf("%v %v", "reconciliation preference", r.Code)
}

func (r *ReconciliationPreference) MeasuredValue() float64 {
	return float64(r.Attempts)
}

func (r *ReconciliationPreference) Copy() *ReconciliationPreference {
	return &ReconciliationPreference{
		Code:         r.Code,
		Title:        r.Title,
		Checksum:     r.Checksum,
		Description:  r.Description,
		Country:      r.Country,
		ShelfCode:    r.ShelfCode,
		SKU:          r.SKU,
		Segment:      r.Segment,
		Attempts:     r.Attempts,
		ContactEmail: r.ContactEmail,
		Status:       r.Status,
	}
}

func (r *ReconciliationPreference) GroupKey() string {
	return text.Normalize(r.Country)
}

// NewReconciliationPreference starts a reconciliation preference in status created.
func NewReconciliationPreference(code string, title string) *ReconciliationPreference {
	return &ReconciliationPreference{
		Code:         code,
		Title:        title,
		Checksum:     "",
		Description:  "",
		Country:      "",
		ShelfCode:    "",
		SKU:          "",
		Segment:      "",
		Attempts:     0,
		ContactEmail: "",
		Status:       ReconciliationPreferenceStatusCreated,
	}
}

// ReconciliationPreferenceRule is a rule a reconciliation preference must pass. Check returns its problems,
// or none.
type ReconciliationPreferenceRule interface {
	Check(item *ReconciliationPreference) []string
}

type ReconciliationPreferenceRequiredChecksumRule struct {
	Message string
}

var _ ReconciliationPreferenceRule = (*ReconciliationPreferenceRequiredChecksumRule)(nil)

func (r *ReconciliationPreferenceRequiredChecksumRule) Check(item *ReconciliationPreference) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationPreferenceAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ReconciliationPreferenceRule = (*ReconciliationPreferenceAttemptsRangeRule)(nil)

func (r *ReconciliationPreferenceAttemptsRangeRule) Check(item *ReconciliationPreference) []string {
	value := item.Attempts
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type ReconciliationPreferenceTitleLengthRule struct {
	MaxLength int
}

var _ ReconciliationPreferenceRule = (*ReconciliationPreferenceTitleLengthRule)(nil)

func (r *ReconciliationPreferenceTitleLengthRule) Check(item *ReconciliationPreference) []string {
	size := len(item.Title)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationPreferenceChecksumLengthRule struct {
	MaxLength int
}

var _ ReconciliationPreferenceRule = (*ReconciliationPreferenceChecksumLengthRule)(nil)

func (r *ReconciliationPreferenceChecksumLengthRule) Check(item *ReconciliationPreference) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// ReconciliationPreferenceValidator runs every rule of a reconciliation preference.
type ReconciliationPreferenceValidator struct {
	Rules []ReconciliationPreferenceRule
}

func (r *ReconciliationPreferenceValidator) Validate(item *ReconciliationPreference) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *ReconciliationPreferenceValidator) RequireValid(item *ReconciliationPreference) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationPreferenceValidator) ValidateAll(items []*ReconciliationPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationPreferenceValidator() *ReconciliationPreferenceValidator {
	return &ReconciliationPreferenceValidator{
		Rules: []ReconciliationPreferenceRule{
			&ReconciliationPreferenceRequiredChecksumRule{Message: "reconciliation preference needs this field"},
			&ReconciliationPreferenceAttemptsRangeRule{Min: 120, Max: 255},
			&ReconciliationPreferenceTitleLengthRule{MaxLength: 1000},
			&ReconciliationPreferenceChecksumLengthRule{MaxLength: 16},
		},
	}
}

// ReconciliationPreferenceStore keeps reconciliation preferences by code.
type ReconciliationPreferenceStore interface {
	Find(code string) (*ReconciliationPreference, bool)
	Save(item *ReconciliationPreference)
	Remove(code string) bool
	List() []*ReconciliationPreference
}

// MemoryReconciliationPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationPreferenceStore struct {
	Items map[string]*ReconciliationPreference
	Order []string
}

var _ ReconciliationPreferenceStore = (*MemoryReconciliationPreferenceStore)(nil)

func (m *MemoryReconciliationPreferenceStore) Find(code string) (*ReconciliationPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationPreferenceStore) Save(item *ReconciliationPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationPreferenceStore) Remove(code string) bool {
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

func (m *MemoryReconciliationPreferenceStore) List() []*ReconciliationPreference {
	out := []*ReconciliationPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationPreferenceStore() ReconciliationPreferenceStore {
	return &MemoryReconciliationPreferenceStore{
		Items: map[string]*ReconciliationPreference{},
		Order: []string{},
	}
}

// CachedReconciliationPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationPreferenceStore struct {
	Inner  ReconciliationPreferenceStore
	Cache  *cache.TTLCache[*ReconciliationPreference]
	Hits   int
	Misses int
}

var _ ReconciliationPreferenceStore = (*CachedReconciliationPreferenceStore)(nil)

func (c *CachedReconciliationPreferenceStore) Find(code string) (*ReconciliationPreference, bool) {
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

func (c *CachedReconciliationPreferenceStore) Save(item *ReconciliationPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationPreferenceStore) List() []*ReconciliationPreference {
	return c.Inner.List()
}

func NewCachedReconciliationPreferenceStore(inner ReconciliationPreferenceStore, ttl int, clockValue clock.Clock) ReconciliationPreferenceStore {
	return &CachedReconciliationPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationPreferenceQuery selects reconciliation preferences. Empty fields match all.
type ReconciliationPreferenceQuery struct {
	Country     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (r *ReconciliationPreferenceQuery) Matches(item *ReconciliationPreference) bool {
	if r.Country != "" && text.Normalize(item.Country) != text.Normalize(r.Country) {
		return false
	}
	if item.Attempts < r.MinAttempts {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationPreferenceQuery) Apply(items []*ReconciliationPreference) []*ReconciliationPreference {
	matched := collections.Filter(items, func(candidate *ReconciliationPreference) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationPreferences(store ReconciliationPreferenceStore, query *ReconciliationPreferenceQuery) []*ReconciliationPreference {
	return query.Apply(store.List())
}

// ReconciliationPreferenceStep is one step of the reconciliation preference calculation.
type ReconciliationPreferenceStep interface {
	Describe() string
	Adjust(item *ReconciliationPreference, value float64) float64
}

type PercentReconciliationPreferenceAdjuster struct {
	Percent float64
}

var _ ReconciliationPreferenceStep = (*PercentReconciliationPreferenceAdjuster)(nil)

func (p *PercentReconciliationPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentReconciliationPreferenceAdjuster) Adjust(item *ReconciliationPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapReconciliationPreferenceAdjuster struct {
	Cap float64
}

var _ ReconciliationPreferenceStep = (*CapReconciliationPreferenceAdjuster)(nil)

func (c *CapReconciliationPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapReconciliationPreferenceAdjuster) Adjust(item *ReconciliationPreference, value float64) float64 {
	return min(value, c.Cap)
}

type TieredReconciliationPreferenceAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ReconciliationPreferenceStep = (*TieredReconciliationPreferenceAdjuster)(nil)

func (trpa *TieredReconciliationPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(trpa.Bounds))
}

func (trpa *TieredReconciliationPreferenceAdjuster) Adjust(item *ReconciliationPreference, value float64) float64 {
	for index := range len(trpa.Bounds) {
		if value <= trpa.Bounds[index] && index < len(trpa.Rates) {
			return value * trpa.Rates[index]
		}
	}
	return value
}

type RoundingReconciliationPreferenceAdjuster struct {
	Step float64
}

var _ ReconciliationPreferenceStep = (*RoundingReconciliationPreferenceAdjuster)(nil)

func (r *RoundingReconciliationPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingReconciliationPreferenceAdjuster) Adjust(item *ReconciliationPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// ReconciliationPreferenceEngine runs the reconciliation preference steps in order and keeps a trace of each.
type ReconciliationPreferenceEngine struct {
	Steps   []ReconciliationPreferenceStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *ReconciliationPreferenceEngine) Run(item *ReconciliationPreference) float64 {
	current := item.MeasuredValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *ReconciliationPreferenceEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *ReconciliationPreferenceEngine) EvaluateAll(items []*ReconciliationPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultReconciliationPreferenceEngine() *ReconciliationPreferenceEngine {
	return &ReconciliationPreferenceEngine{
		Steps: []ReconciliationPreferenceStep{
			&PercentReconciliationPreferenceAdjuster{Percent: 11.3},
			&CapReconciliationPreferenceAdjuster{Cap: 12221.0},
			&TieredReconciliationPreferenceAdjuster{
				Bounds: []float64{1411.0, 4791.0, 8756.0},
				Rates:  []float64{0.8, 1.07, 1.04},
			},
			&RoundingReconciliationPreferenceAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   3.8,
		Ceiling: 23134.2,
	}
}

// ReconciliationPreferenceView how screens and exports show a reconciliation preference.
type ReconciliationPreferenceView struct {
	Code         string
	TitleText    string
	Checksum     string
	Description  string
	Country      string
	ShelfCode    string
	SKU          string
	Segment      string
	AttemptsText string
	ContactEmail string
	StatusLabel  string
}

func ToReconciliationPreferenceView(item *ReconciliationPreference) *ReconciliationPreferenceView {
	return &ReconciliationPreferenceView{
		Code:         item.Code,
		TitleText:    item.Title,
		Checksum:     item.Checksum,
		Description:  text.Truncate(item.Description, 80),
		Country:      text.Truncate(item.Country, 120),
		ShelfCode:    item.ShelfCode,
		SKU:          item.SKU,
		Segment:      text.Truncate(item.Segment, 80),
		AttemptsText: strconv.Itoa(item.Attempts),
		ContactEmail: item.ContactEmail,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationPreferenceViews(items []*ReconciliationPreference) []*ReconciliationPreferenceView {
	views := []*ReconciliationPreferenceView{}
	for _, item := range items {
		views = append(views, ToReconciliationPreferenceView(item))
	}
	return views
}

func SumReconciliationPreferenceView(view *ReconciliationPreferenceView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedAttempts), nil
}

// ReconciliationPreferenceManager moves reconciliation preferences through their life cycle and keeps a
// journal of what it did.
type ReconciliationPreferenceManager struct {
	Store     ReconciliationPreferenceStore
	Validator *ReconciliationPreferenceValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ReconciliationPreferenceEngine
}

func (r *ReconciliationPreferenceManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationPreferenceManager) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation preference %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationPreferenceStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *ReconciliationPreferenceManager) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation preference %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationPreferenceStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *ReconciliationPreferenceManager) Score(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("reconciliation preference %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *ReconciliationPreferenceManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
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

func NewReconciliationPreferenceManager(store ReconciliationPreferenceStore, clockValue clock.Clock) *ReconciliationPreferenceManager {
	return &ReconciliationPreferenceManager{
		Store:     store,
		Validator: DefaultReconciliationPreferenceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultReconciliationPreferenceEngine(),
	}
}

func ReconciliationPreferenceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeReconciliationPreference runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationPreference() int {
	policy := retry.DefaultPolicy("reconciliation-preference")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeReconciliationPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ReconciliationPreferenceBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}
