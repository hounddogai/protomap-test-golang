package manualvariancebaseline

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceReservationStatus where a variance reservation is in its life cycle.
type VarianceReservationStatus string

const (
	VarianceReservationStatusDraft     VarianceReservationStatus = "draft"
	VarianceReservationStatusPending   VarianceReservationStatus = "pending"
	VarianceReservationStatusActive    VarianceReservationStatus = "active"
	VarianceReservationStatusSuspended VarianceReservationStatus = "suspended"
	VarianceReservationStatusClosed    VarianceReservationStatus = "closed"
)

// VarianceReservation is the record of a variance reservation and its current status.
type VarianceReservation struct {
	Code        string
	Title       string
	Attributes  map[string]string
	VendorID    string
	Description string
	Currency    string
	ShelfCode   string
	Score       float64
	MarginRate  float64
	Status      VarianceReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceReservation) IsTerminal() bool {
	switch v.Status {
	case VarianceReservationStatusClosed:
		return true
	}
	return false
}

func (v *VarianceReservation) CanMoveTo(next VarianceReservationStatus) bool {
	switch v.Status {
	case VarianceReservationStatusDraft:
		return next == VarianceReservationStatusPending || next == VarianceReservationStatusActive
	case VarianceReservationStatusPending:
		return next == VarianceReservationStatusClosed
	case VarianceReservationStatusActive:
		switch next {
		case VarianceReservationStatusClosed:
			return true
		}
		return false
	case VarianceReservationStatusSuspended:
		return next == VarianceReservationStatusClosed
	}
	return false
}

func (v *VarianceReservation) MoveTo(next VarianceReservationStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance reservation %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	return nil
}

func (v *VarianceReservation) Label() string {
	return fmt.Sprintf("%v %v", "variance reservation", v.Code)
}

func (v *VarianceReservation) Attribute(key string, fallback string) string {
	found, ok := v.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (v *VarianceReservation) EffectiveValue() float64 {
	return math.Round(v.MarginRate*v.Score*100) / 100
}

func (v *VarianceReservation) Copy() *VarianceReservation {
	return &VarianceReservation{
		Code:        v.Code,
		Title:       v.Title,
		Attributes:  v.Attributes,
		VendorID:    v.VendorID,
		Description: v.Description,
		Currency:    v.Currency,
		ShelfCode:   v.ShelfCode,
		Score:       v.Score,
		MarginRate:  v.MarginRate,
		Status:      v.Status,
	}
}

func (v *VarianceReservation) GroupKey() string {
	return text.Normalize(v.Title)
}

// NewVarianceReservation starts a variance reservation in status draft.
func NewVarianceReservation(code string, title string) *VarianceReservation {
	return &VarianceReservation{
		Code:        code,
		Title:       title,
		Attributes:  map[string]string{},
		VendorID:    "",
		Description: "",
		Currency:    "",
		ShelfCode:   "",
		Score:       0.0,
		MarginRate:  0.0,
		Status:      VarianceReservationStatusDraft,
	}
}

// VarianceReservationRule is a rule a variance reservation must pass. Check returns its problems, or none.
type VarianceReservationRule interface {
	Check(item *VarianceReservation) []string
}

type VarianceReservationVendorIDLengthRule struct {
	MaxLength int
}

var _ VarianceReservationRule = (*VarianceReservationVendorIDLengthRule)(nil)

func (v *VarianceReservationVendorIDLengthRule) Check(item *VarianceReservation) []string {
	size := len(item.VendorID)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceReservationAllowedTitleRule struct {
	Allowed []string
}

var _ VarianceReservationRule = (*VarianceReservationAllowedTitleRule)(nil)

func (v *VarianceReservationAllowedTitleRule) Check(item *VarianceReservation) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is expired", item.Title)}
	}
	return []string{}
}

type VarianceReservationRequiredVendorIDRule struct {
	Message string
}

var _ VarianceReservationRule = (*VarianceReservationRequiredVendorIDRule)(nil)

func (v *VarianceReservationRequiredVendorIDRule) Check(item *VarianceReservation) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{v.Message}
	}
	return []string{}
}

type VarianceReservationDescriptionLengthRule struct {
	MaxLength int
}

var _ VarianceReservationRule = (*VarianceReservationDescriptionLengthRule)(nil)

func (v *VarianceReservationDescriptionLengthRule) Check(item *VarianceReservation) []string {
	size := len(item.Description)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceReservationCodeLengthRule struct {
	MaxLength int
}

var _ VarianceReservationRule = (*VarianceReservationCodeLengthRule)(nil)

func (v *VarianceReservationCodeLengthRule) Check(item *VarianceReservation) []string {
	size := len(item.Code)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceReservationTitleLengthRule struct {
	MaxLength int
}

var _ VarianceReservationRule = (*VarianceReservationTitleLengthRule)(nil)

func (v *VarianceReservationTitleLengthRule) Check(item *VarianceReservation) []string {
	size := len(item.Title)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceReservationValidator runs every rule of a variance reservation.
type VarianceReservationValidator struct {
	Rules []VarianceReservationRule
}

func (v *VarianceReservationValidator) Validate(item *VarianceReservation) []string {
	problems := []string{}
	for _, rule := range v.Rules {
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

func (v *VarianceReservationValidator) RequireValid(item *VarianceReservation) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceReservationValidator) ValidateAll(items []*VarianceReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceReservationValidator() *VarianceReservationValidator {
	return &VarianceReservationValidator{
		Rules: []VarianceReservationRule{
			&VarianceReservationVendorIDLengthRule{MaxLength: 86400},
			&VarianceReservationAllowedTitleRule{Allowed: []string{"manual"}},
			&VarianceReservationRequiredVendorIDRule{Message: "variance reservation needs this field"},
			&VarianceReservationDescriptionLengthRule{MaxLength: 120},
			&VarianceReservationCodeLengthRule{MaxLength: 86400},
			&VarianceReservationTitleLengthRule{MaxLength: 86400},
		},
	}
}

// VarianceReservationStore keeps variance reservations by code.
type VarianceReservationStore interface {
	Find(code string) (*VarianceReservation, bool)
	Save(item *VarianceReservation)
	Remove(code string) bool
	List() []*VarianceReservation
}

// MemoryVarianceReservationStore keeps records in memory, in the order they were first saved.
type MemoryVarianceReservationStore struct {
	Items map[string]*VarianceReservation
	Order []string
}

var _ VarianceReservationStore = (*MemoryVarianceReservationStore)(nil)

func (m *MemoryVarianceReservationStore) Find(code string) (*VarianceReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceReservationStore) Save(item *VarianceReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceReservationStore) Remove(code string) bool {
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

func (m *MemoryVarianceReservationStore) List() []*VarianceReservation {
	out := []*VarianceReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceReservationStore() VarianceReservationStore {
	return &MemoryVarianceReservationStore{Items: map[string]*VarianceReservation{}, Order: []string{}}
}

// CachedVarianceReservationStore serves reads from a short-lived cache in front of another store.
type CachedVarianceReservationStore struct {
	Inner  VarianceReservationStore
	Cache  *cache.TTLCache[*VarianceReservation]
	Hits   int
	Misses int
}

var _ VarianceReservationStore = (*CachedVarianceReservationStore)(nil)

func (c *CachedVarianceReservationStore) Find(code string) (*VarianceReservation, bool) {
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

func (c *CachedVarianceReservationStore) Save(item *VarianceReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceReservationStore) List() []*VarianceReservation {
	return c.Inner.List()
}

func NewCachedVarianceReservationStore(inner VarianceReservationStore, ttl int, clockValue clock.Clock) VarianceReservationStore {
	return &CachedVarianceReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceReservation](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceReservationQuery selects variance reservations. Empty fields match all.
type VarianceReservationQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (v *VarianceReservationQuery) Matches(item *VarianceReservation) bool {
	if v.Title != "" && text.Normalize(item.Title) != text.Normalize(v.Title) {
		return false
	}
	if item.Score < v.MinScore {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceReservationQuery) Apply(items []*VarianceReservation) []*VarianceReservation {
	matched := collections.Filter(items, func(candidate *VarianceReservation) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceReservations(store VarianceReservationStore, query *VarianceReservationQuery) []*VarianceReservation {
	return query.Apply(store.List())
}

// VarianceReservationFactor is one step of the variance reservation calculation.
type VarianceReservationFactor interface {
	Describe() string
	Adjust(item *VarianceReservation, value float64) float64
}

type PercentVarianceReservationAdjuster struct {
	Percent float64
}

var _ VarianceReservationFactor = (*PercentVarianceReservationAdjuster)(nil)

func (p *PercentVarianceReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentVarianceReservationAdjuster) Adjust(item *VarianceReservation, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapVarianceReservationAdjuster struct {
	Cap float64
}

var _ VarianceReservationFactor = (*CapVarianceReservationAdjuster)(nil)

func (c *CapVarianceReservationAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapVarianceReservationAdjuster) Adjust(item *VarianceReservation, value float64) float64 {
	return min(value, c.Cap)
}

type VarianceReservationMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ VarianceReservationFactor = (*VarianceReservationMarginRateOffsetAdjuster)(nil)

func (v *VarianceReservationMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", v.Weight)
}

func (v *VarianceReservationMarginRateOffsetAdjuster) Adjust(item *VarianceReservation, value float64) float64 {
	return value + item.MarginRate*v.Weight
}

// VarianceReservationEngine runs the variance reservation steps in order and keeps a trace of each.
type VarianceReservationEngine struct {
	Steps   []VarianceReservationFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (v *VarianceReservationEngine) Run(item *VarianceReservation) float64 {
	current := item.EffectiveValue()
	v.Trace = []string{}
	for _, step := range v.Steps {
		next := step.Adjust(item, current)
		v.Trace = append(v.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, v.Floor, v.Ceiling)
}

func (v *VarianceReservationEngine) Explain() string {
	return strings.Join(v.Trace, "\n")
}

func (v *VarianceReservationEngine) EvaluateAll(items []*VarianceReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = v.Run(item)
	}
	return results
}

func DefaultVarianceReservationEngine() *VarianceReservationEngine {
	return &VarianceReservationEngine{
		Steps: []VarianceReservationFactor{
			&PercentVarianceReservationAdjuster{Percent: -4.3},
			&CapVarianceReservationAdjuster{Cap: 5246.0},
			&VarianceReservationMarginRateOffsetAdjuster{Weight: 1.55},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 64684.1,
	}
}

// VarianceReservationService moves variance reservations through their life cycle and keeps a journal of what
// it did.
type VarianceReservationService struct {
	Store     VarianceReservationStore
	Validator *VarianceReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *VarianceReservationEngine
}

func (v *VarianceReservationService) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceReservationService) Advance(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance reservation %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceReservationStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (v *VarianceReservationService) Settle(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance reservation %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceReservationStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (v *VarianceReservationService) Evaluate(code string) (float64, error) {
	item, ok := v.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("variance reservation %v not found", code)
	}
	result := v.Engine.Run(item)
	v.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (v *VarianceReservationService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := v.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		v.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewVarianceReservationService(store VarianceReservationStore, clockValue clock.Clock) *VarianceReservationService {
	return &VarianceReservationService{
		Store:     store,
		Validator: DefaultVarianceReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultVarianceReservationEngine(),
	}
}

// NormalizeVarianceReservationCode puts a variance reservation code in its canonical VR- form.
func NormalizeVarianceReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "VR-") {
		return clean
	}
	return fmt.Sprintf("VR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeVarianceReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeVarianceReservation runs the default retry policy against a probe that succeeds late.
func ProbeVarianceReservation() int {
	policy := retry.DefaultPolicy("variance-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
