package tier

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceAgreementStatus where a remittance agreement is in its life cycle.
type RemittanceAgreementStatus string

const (
	RemittanceAgreementStatusOpen     RemittanceAgreementStatus = "open"
	RemittanceAgreementStatusInReview RemittanceAgreementStatus = "in_review"
	RemittanceAgreementStatusResolved RemittanceAgreementStatus = "resolved"
	RemittanceAgreementStatusReopened RemittanceAgreementStatus = "reopened"
	RemittanceAgreementStatusArchived RemittanceAgreementStatus = "archived"
)

// RemittanceAgreement is a remittance agreement as the remittance team keeps it.
type RemittanceAgreement struct {
	Code         string
	Name         string
	WindowDays   int
	UnitPrice    float64
	Attempts     int
	Category     string
	ReorderPoint int
	VendorID     string
	Threshold    float64
	Reviewer     string
	Status       RemittanceAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceAgreement) IsTerminal() bool {
	switch r.Status {
	case RemittanceAgreementStatusArchived:
		return true
	}
	return false
}

func (r *RemittanceAgreement) CanMoveTo(next RemittanceAgreementStatus) bool {
	switch r.Status {
	case RemittanceAgreementStatusOpen:
		switch next {
		case RemittanceAgreementStatusResolved, RemittanceAgreementStatusReopened:
			return true
		}
		return false
	case RemittanceAgreementStatusInReview:
		return next == RemittanceAgreementStatusResolved
	case RemittanceAgreementStatusResolved:
		switch next {
		case RemittanceAgreementStatusArchived:
			return true
		}
		return false
	case RemittanceAgreementStatusReopened:
		switch next {
		case RemittanceAgreementStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceAgreement) MoveTo(next RemittanceAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceAgreement) Label() string {
	return fmt.Sprintf("%v %v", "remittance agreement", r.Code)
}

func (r *RemittanceAgreement) ProjectedValue() float64 {
	return math.Round((float64(r.ReorderPoint)+r.UnitPrice)*100) / 100
}

func (r *RemittanceAgreement) Copy() *RemittanceAgreement {
	return &RemittanceAgreement{
		Code:         r.Code,
		Name:         r.Name,
		WindowDays:   r.WindowDays,
		UnitPrice:    r.UnitPrice,
		Attempts:     r.Attempts,
		Category:     r.Category,
		ReorderPoint: r.ReorderPoint,
		VendorID:     r.VendorID,
		Threshold:    r.Threshold,
		Reviewer:     r.Reviewer,
		Status:       r.Status,
	}
}

func (r *RemittanceAgreement) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRemittanceAgreement starts a remittance agreement in status open.
func NewRemittanceAgreement(code string, name string) *RemittanceAgreement {
	return &RemittanceAgreement{
		Code:         code,
		Name:         name,
		WindowDays:   0,
		UnitPrice:    0.0,
		Attempts:     0,
		Category:     "",
		ReorderPoint: 0,
		VendorID:     "",
		Threshold:    0.0,
		Reviewer:     "",
		Status:       RemittanceAgreementStatusOpen,
	}
}

// RemittanceAgreementRule is a rule a remittance agreement must pass. Check returns its problems, or none.
type RemittanceAgreementRule interface {
	Check(item *RemittanceAgreement) []string
}

type RemittanceAgreementNameLengthRule struct {
	MaxLength int
}

var _ RemittanceAgreementRule = (*RemittanceAgreementNameLengthRule)(nil)

func (r *RemittanceAgreementNameLengthRule) Check(item *RemittanceAgreement) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceAgreementRequiredNameRule struct {
	Message string
}

var _ RemittanceAgreementRule = (*RemittanceAgreementRequiredNameRule)(nil)

func (r *RemittanceAgreementRequiredNameRule) Check(item *RemittanceAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceAgreementAttemptsRangeRule struct {
	Min int
	Max int
}

var _ RemittanceAgreementRule = (*RemittanceAgreementAttemptsRangeRule)(nil)

func (r *RemittanceAgreementAttemptsRangeRule) Check(item *RemittanceAgreement) []string {
	value := item.Attempts
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, r.Max))
	}
	return problems
}

type RemittanceAgreementUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ RemittanceAgreementRule = (*RemittanceAgreementUnitPriceRangeRule)(nil)

func (r *RemittanceAgreementUnitPriceRangeRule) Check(item *RemittanceAgreement) []string {
	value := item.UnitPrice
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RemittanceAgreementValidator runs every rule of a remittance agreement.
type RemittanceAgreementValidator struct {
	Rules []RemittanceAgreementRule
}

func (r *RemittanceAgreementValidator) Validate(item *RemittanceAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceAgreementValidator) RequireValid(item *RemittanceAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceAgreementValidator) ValidateAll(items []*RemittanceAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceAgreementValidator() *RemittanceAgreementValidator {
	return &RemittanceAgreementValidator{
		Rules: []RemittanceAgreementRule{
			&RemittanceAgreementNameLengthRule{MaxLength: 86400},
			&RemittanceAgreementRequiredNameRule{Message: "remittance agreement needs this field"},
			&RemittanceAgreementAttemptsRangeRule{Min: 120, Max: 3600},
			&RemittanceAgreementUnitPriceRangeRule{Min: 5.5, Max: 4232.2},
		},
	}
}

// RemittanceAgreementStore keeps remittance agreements by code.
type RemittanceAgreementStore interface {
	Find(code string) (*RemittanceAgreement, bool)
	Save(item *RemittanceAgreement)
	Remove(code string) bool
	List() []*RemittanceAgreement
}

// MemoryRemittanceAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceAgreementStore struct {
	Items map[string]*RemittanceAgreement
	Order []string
}

var _ RemittanceAgreementStore = (*MemoryRemittanceAgreementStore)(nil)

func (m *MemoryRemittanceAgreementStore) Find(code string) (*RemittanceAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceAgreementStore) Save(item *RemittanceAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceAgreementStore) Remove(code string) bool {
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

func (m *MemoryRemittanceAgreementStore) List() []*RemittanceAgreement {
	out := []*RemittanceAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceAgreementStore() RemittanceAgreementStore {
	return &MemoryRemittanceAgreementStore{Items: map[string]*RemittanceAgreement{}, Order: []string{}}
}

// CachedRemittanceAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceAgreementStore struct {
	Inner  RemittanceAgreementStore
	Cache  *cache.TTLCache[*RemittanceAgreement]
	Hits   int
	Misses int
}

var _ RemittanceAgreementStore = (*CachedRemittanceAgreementStore)(nil)

func (c *CachedRemittanceAgreementStore) Find(code string) (*RemittanceAgreement, bool) {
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

func (c *CachedRemittanceAgreementStore) Save(item *RemittanceAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceAgreementStore) List() []*RemittanceAgreement {
	return c.Inner.List()
}

func NewCachedRemittanceAgreementStore(inner RemittanceAgreementStore, ttl int, clockValue clock.Clock) RemittanceAgreementStore {
	return &CachedRemittanceAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceAgreementQuery selects remittance agreements. Empty fields match all.
type RemittanceAgreementQuery struct {
	Category     string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (r *RemittanceAgreementQuery) Matches(item *RemittanceAgreement) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.UnitPrice < r.MinUnitPrice {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceAgreementQuery) Apply(items []*RemittanceAgreement) []*RemittanceAgreement {
	matched := collections.Filter(items, func(candidate *RemittanceAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceAgreements(store RemittanceAgreementStore, query *RemittanceAgreementQuery) []*RemittanceAgreement {
	return query.Apply(store.List())
}

// RemittanceAgreementFactor is one step of the remittance agreement calculation.
type RemittanceAgreementFactor interface {
	Describe() string
	Adjust(item *RemittanceAgreement, value float64) float64
}

type RemittanceAgreementAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ RemittanceAgreementFactor = (*RemittanceAgreementAttemptsOffsetAdjuster)(nil)

func (r *RemittanceAgreementAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", r.Weight)
}

func (r *RemittanceAgreementAttemptsOffsetAdjuster) Adjust(item *RemittanceAgreement, value float64) float64 {
	return value + float64(item.Attempts)*r.Weight
}

type CategoryRemittanceAgreementAdjuster struct {
	Factors map[string]float64
}

var _ RemittanceAgreementFactor = (*CategoryRemittanceAgreementAdjuster)(nil)

func (c *CategoryRemittanceAgreementAdjuster) Describe() string {
	return "by category"
}

func (c *CategoryRemittanceAgreementAdjuster) Adjust(item *RemittanceAgreement, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedRemittanceAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RemittanceAgreementFactor = (*FlaggedRemittanceAgreementAdjuster)(nil)

func (f *FlaggedRemittanceAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRemittanceAgreementAdjuster) Adjust(item *RemittanceAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RemittanceAgreementEngine runs the remittance agreement steps in order and keeps a trace of each.
type RemittanceAgreementEngine struct {
	Steps   []RemittanceAgreementFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RemittanceAgreementEngine) Evaluate(item *RemittanceAgreement) float64 {
	current := item.ProjectedValue()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RemittanceAgreementEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RemittanceAgreementEngine) EvaluateAll(items []*RemittanceAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Evaluate(item)
	}
	return results
}

func DefaultRemittanceAgreementEngine(flagsValue *flags.Registry) *RemittanceAgreementEngine {
	return &RemittanceAgreementEngine{
		Steps: []RemittanceAgreementFactor{
			&RemittanceAgreementAttemptsOffsetAdjuster{Weight: 0.82},
			&CategoryRemittanceAgreementAdjuster{Factors: map[string]float64{"online": 0.75, "central": 0.82}},
			&FlaggedRemittanceAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "remittance-agreement-global",
				Percent: -7.9,
			},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 98185.7,
	}
}

// RemittanceAgreementView how screens and exports show a remittance agreement.
type RemittanceAgreementView struct {
	Code             string
	Name             string
	WindowDays       string
	UnitPriceText    string
	Attempts         string
	Category         string
	ReorderPointText string
	VendorIDText     string
	Threshold        string
	Reviewer         string
	StatusLabel      string
}

func ToRemittanceAgreementView(item *RemittanceAgreement) *RemittanceAgreementView {
	return &RemittanceAgreementView{
		Code:             text.Truncate(item.Code, 64),
		Name:             item.Name,
		WindowDays:       strconv.Itoa(item.WindowDays),
		UnitPriceText:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Attempts:         strconv.Itoa(item.Attempts),
		Category:         item.Category,
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		VendorIDText:     item.VendorID,
		Threshold:        strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Reviewer:         item.Reviewer,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceAgreementViews(items []*RemittanceAgreement) []*RemittanceAgreementView {
	views := []*RemittanceAgreementView{}
	for _, item := range items {
		views = append(views, ToRemittanceAgreementView(item))
	}
	return views
}

func SumRemittanceAgreementView(view *RemittanceAgreementView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedWindowDays) + parsedUnitPrice + float64(parsedAttempts), nil
}

// RemittanceAgreementWorkflow moves remittance agreements through their life cycle and keeps a journal of
// what it did.
type RemittanceAgreementWorkflow struct {
	Store     RemittanceAgreementStore
	Validator *RemittanceAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RemittanceAgreementEngine
}

func (r *RemittanceAgreementWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceAgreementWorkflow) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance agreement %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceAgreementStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (r *RemittanceAgreementWorkflow) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance agreement %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceAgreementStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (r *RemittanceAgreementWorkflow) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("remittance agreement %v not found", code)
	}
	result := r.Engine.Evaluate(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RemittanceAgreementWorkflow) Sweep(cutoff int) int {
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

func NewRemittanceAgreementWorkflow(store RemittanceAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *RemittanceAgreementWorkflow {
	return &RemittanceAgreementWorkflow{
		Store:     store,
		Validator: DefaultRemittanceAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRemittanceAgreementEngine(flagsValue),
	}
}

func MergeRemittanceAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RemittanceAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func RemittanceAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.35
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyRemittanceAgreement names the band a remittance agreement score falls in.
func ClassifyRemittanceAgreement(score float64) string {
	if score < 8.0 {
		return "high"
	}
	if score < 24.7 {
		return "low"
	}
	if score < 33.3 {
		return "critical"
	}
	if score < 76.1 {
		return "minimal"
	}
	return "ok"
}
