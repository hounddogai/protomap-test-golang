package score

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalCompetitorQuoteReservationStatus where a regional competitor quote reservation is in its life
// cycle.
type RegionalCompetitorQuoteReservationStatus string

const (
	RegionalCompetitorQuoteReservationStatusProposed  RegionalCompetitorQuoteReservationStatus = "proposed"
	RegionalCompetitorQuoteReservationStatusApproved  RegionalCompetitorQuoteReservationStatus = "approved"
	RegionalCompetitorQuoteReservationStatusRejected  RegionalCompetitorQuoteReservationStatus = "rejected"
	RegionalCompetitorQuoteReservationStatusWithdrawn RegionalCompetitorQuoteReservationStatus = "withdrawn"
)

// RegionalCompetitorQuoteReservation is a regional competitor quote reservation as the competitor quote team
// keeps it.
type RegionalCompetitorQuoteReservation struct {
	Code            string
	Label           string
	Locale          string
	PackSize        int
	Timezone        string
	DurationMinutes int
	Name            string
	FloorValue      float64
	Summary         string
	Status          RegionalCompetitorQuoteReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCompetitorQuoteReservation) IsTerminal() bool {
	switch r.Status {
	case RegionalCompetitorQuoteReservationStatusWithdrawn:
		return true
	}
	return false
}

func (r *RegionalCompetitorQuoteReservation) CanMoveTo(next RegionalCompetitorQuoteReservationStatus) bool {
	switch r.Status {
	case RegionalCompetitorQuoteReservationStatusProposed:
		switch next {
		case RegionalCompetitorQuoteReservationStatusWithdrawn:
			return true
		}
		return false
	case RegionalCompetitorQuoteReservationStatusApproved:
		return next == RegionalCompetitorQuoteReservationStatusRejected || next == RegionalCompetitorQuoteReservationStatusWithdrawn
	case RegionalCompetitorQuoteReservationStatusRejected:
		switch next {
		case RegionalCompetitorQuoteReservationStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCompetitorQuoteReservation) MoveTo(next RegionalCompetitorQuoteReservationStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional competitor quote reservation %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalCompetitorQuoteReservation) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RegionalCompetitorQuoteReservation) ProjectedExposure() float64 {
	return math.Round((float64(r.DurationMinutes)-r.FloorValue)*100) / 100
}

func (r *RegionalCompetitorQuoteReservation) Copy() *RegionalCompetitorQuoteReservation {
	return &RegionalCompetitorQuoteReservation{
		Code:            r.Code,
		Label:           r.Label,
		Locale:          r.Locale,
		PackSize:        r.PackSize,
		Timezone:        r.Timezone,
		DurationMinutes: r.DurationMinutes,
		Name:            r.Name,
		FloorValue:      r.FloorValue,
		Summary:         r.Summary,
		Status:          r.Status,
	}
}

func (r *RegionalCompetitorQuoteReservation) GroupKey() string {
	return text.Normalize(r.Locale)
}

// NewRegionalCompetitorQuoteReservation starts a regional competitor quote reservation in status proposed.
func NewRegionalCompetitorQuoteReservation(code string, label string) *RegionalCompetitorQuoteReservation {
	return &RegionalCompetitorQuoteReservation{
		Code:            code,
		Label:           label,
		Locale:          "",
		PackSize:        0,
		Timezone:        "",
		DurationMinutes: 0,
		Name:            "",
		FloorValue:      0.0,
		Summary:         "",
		Status:          RegionalCompetitorQuoteReservationStatusProposed,
	}
}

// RegionalCompetitorQuoteReservationRule is a rule a regional competitor quote reservation must pass. Check
// returns its problems, or none.
type RegionalCompetitorQuoteReservationRule interface {
	Check(item *RegionalCompetitorQuoteReservation) []string
}

type RegionalCompetitorQuoteReservationFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalCompetitorQuoteReservationRule = (*RegionalCompetitorQuoteReservationFloorValueRangeRule)(nil)

func (r *RegionalCompetitorQuoteReservationFloorValueRangeRule) Check(item *RegionalCompetitorQuoteReservation) []string {
	value := item.FloorValue
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalCompetitorQuoteReservationCodePrefixRule struct {
	Prefix string
}

var _ RegionalCompetitorQuoteReservationRule = (*RegionalCompetitorQuoteReservationCodePrefixRule)(nil)

func (r *RegionalCompetitorQuoteReservationCodePrefixRule) Check(item *RegionalCompetitorQuoteReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalCompetitorQuoteReservationAllowedCodeRule struct {
	Allowed []string
}

var _ RegionalCompetitorQuoteReservationRule = (*RegionalCompetitorQuoteReservationAllowedCodeRule)(nil)

func (r *RegionalCompetitorQuoteReservationAllowedCodeRule) Check(item *RegionalCompetitorQuoteReservation) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is out of range", item.Code)}
	}
	return []string{}
}

type RegionalCompetitorQuoteReservationRequiredCodeRule struct {
	Message string
}

var _ RegionalCompetitorQuoteReservationRule = (*RegionalCompetitorQuoteReservationRequiredCodeRule)(nil)

func (r *RegionalCompetitorQuoteReservationRequiredCodeRule) Check(item *RegionalCompetitorQuoteReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCompetitorQuoteReservationPackSizeRangeRule struct {
	Min int
	Max int
}

var _ RegionalCompetitorQuoteReservationRule = (*RegionalCompetitorQuoteReservationPackSizeRangeRule)(nil)

func (r *RegionalCompetitorQuoteReservationPackSizeRangeRule) Check(item *RegionalCompetitorQuoteReservation) []string {
	value := item.PackSize
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalCompetitorQuoteReservationTimezoneLengthRule struct {
	MaxLength int
}

var _ RegionalCompetitorQuoteReservationRule = (*RegionalCompetitorQuoteReservationTimezoneLengthRule)(nil)

func (r *RegionalCompetitorQuoteReservationTimezoneLengthRule) Check(item *RegionalCompetitorQuoteReservation) []string {
	size := len(item.Timezone)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalCompetitorQuoteReservationValidator runs every rule of a regional competitor quote reservation.
type RegionalCompetitorQuoteReservationValidator struct {
	Rules []RegionalCompetitorQuoteReservationRule
}

func (r *RegionalCompetitorQuoteReservationValidator) Validate(item *RegionalCompetitorQuoteReservation) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RegionalCompetitorQuoteReservationValidator) RequireValid(item *RegionalCompetitorQuoteReservation) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCompetitorQuoteReservationValidator) ValidateAll(items []*RegionalCompetitorQuoteReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCompetitorQuoteReservationValidator() *RegionalCompetitorQuoteReservationValidator {
	return &RegionalCompetitorQuoteReservationValidator{
		Rules: []RegionalCompetitorQuoteReservationRule{
			&RegionalCompetitorQuoteReservationFloorValueRangeRule{Min: 6.6, Max: 903.5},
			&RegionalCompetitorQuoteReservationCodePrefixRule{Prefix: "ACM"},
			&RegionalCompetitorQuoteReservationAllowedCodeRule{
				Allowed: []string{"lenient", "rolling", "weighted"},
			},
			&RegionalCompetitorQuoteReservationRequiredCodeRule{
				Message: "regional competitor quote reservation needs a value",
			},
			&RegionalCompetitorQuoteReservationPackSizeRangeRule{Min: 64, Max: 3600},
			&RegionalCompetitorQuoteReservationTimezoneLengthRule{MaxLength: 80},
		},
	}
}

// RegionalCompetitorQuoteReservationStore keeps regional competitor quote reservations by code.
type RegionalCompetitorQuoteReservationStore interface {
	Find(code string) (*RegionalCompetitorQuoteReservation, bool)
	Save(item *RegionalCompetitorQuoteReservation)
	Remove(code string) bool
	List() []*RegionalCompetitorQuoteReservation
}

// MemoryRegionalCompetitorQuoteReservationStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCompetitorQuoteReservationStore struct {
	Items map[string]*RegionalCompetitorQuoteReservation
	Order []string
}

var _ RegionalCompetitorQuoteReservationStore = (*MemoryRegionalCompetitorQuoteReservationStore)(nil)

func (m *MemoryRegionalCompetitorQuoteReservationStore) Find(code string) (*RegionalCompetitorQuoteReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCompetitorQuoteReservationStore) Save(item *RegionalCompetitorQuoteReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCompetitorQuoteReservationStore) Remove(code string) bool {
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

func (m *MemoryRegionalCompetitorQuoteReservationStore) List() []*RegionalCompetitorQuoteReservation {
	out := []*RegionalCompetitorQuoteReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCompetitorQuoteReservationStore() RegionalCompetitorQuoteReservationStore {
	return &MemoryRegionalCompetitorQuoteReservationStore{
		Items: map[string]*RegionalCompetitorQuoteReservation{},
		Order: []string{},
	}
}

// CachedRegionalCompetitorQuoteReservationStore serves reads from a short-lived cache in front of another
// store.
type CachedRegionalCompetitorQuoteReservationStore struct {
	Inner  RegionalCompetitorQuoteReservationStore
	Cache  *cache.TTLCache[*RegionalCompetitorQuoteReservation]
	Hits   int
	Misses int
}

var _ RegionalCompetitorQuoteReservationStore = (*CachedRegionalCompetitorQuoteReservationStore)(nil)

func (c *CachedRegionalCompetitorQuoteReservationStore) Find(code string) (*RegionalCompetitorQuoteReservation, bool) {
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

func (c *CachedRegionalCompetitorQuoteReservationStore) Save(item *RegionalCompetitorQuoteReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCompetitorQuoteReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCompetitorQuoteReservationStore) List() []*RegionalCompetitorQuoteReservation {
	return c.Inner.List()
}

func NewCachedRegionalCompetitorQuoteReservationStore(inner RegionalCompetitorQuoteReservationStore, ttl int, clockValue clock.Clock) RegionalCompetitorQuoteReservationStore {
	return &CachedRegionalCompetitorQuoteReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCompetitorQuoteReservation](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCompetitorQuoteReservationQuery selects regional competitor quote reservations. Empty fields match
// all.
type RegionalCompetitorQuoteReservationQuery struct {
	Locale      string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RegionalCompetitorQuoteReservationQuery) Matches(item *RegionalCompetitorQuoteReservation) bool {
	if r.Locale != "" && text.Normalize(item.Locale) != text.Normalize(r.Locale) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCompetitorQuoteReservationQuery) Apply(items []*RegionalCompetitorQuoteReservation) []*RegionalCompetitorQuoteReservation {
	matched := collections.Filter(items, func(candidate *RegionalCompetitorQuoteReservation) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCompetitorQuoteReservations(store RegionalCompetitorQuoteReservationStore, query *RegionalCompetitorQuoteReservationQuery) []*RegionalCompetitorQuoteReservation {
	return query.Apply(store.List())
}

// RegionalCompetitorQuoteReservationModifier is one step of the regional competitor quote reservation
// calculation.
type RegionalCompetitorQuoteReservationModifier interface {
	Describe() string
	Adjust(item *RegionalCompetitorQuoteReservation, value float64) float64
}

type RoundingRegionalCompetitorQuoteReservationAdjuster struct {
	Step float64
}

var _ RegionalCompetitorQuoteReservationModifier = (*RoundingRegionalCompetitorQuoteReservationAdjuster)(nil)

func (r *RoundingRegionalCompetitorQuoteReservationAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalCompetitorQuoteReservationAdjuster) Adjust(item *RegionalCompetitorQuoteReservation, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedRegionalCompetitorQuoteReservationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalCompetitorQuoteReservationModifier = (*FlaggedRegionalCompetitorQuoteReservationAdjuster)(nil)

func (f *FlaggedRegionalCompetitorQuoteReservationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalCompetitorQuoteReservationAdjuster) Adjust(item *RegionalCompetitorQuoteReservation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionalCompetitorQuoteReservationPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ RegionalCompetitorQuoteReservationModifier = (*RegionalCompetitorQuoteReservationPackSizeOffsetAdjuster)(nil)

func (r *RegionalCompetitorQuoteReservationPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", r.Weight)
}

func (r *RegionalCompetitorQuoteReservationPackSizeOffsetAdjuster) Adjust(item *RegionalCompetitorQuoteReservation, value float64) float64 {
	return value + float64(item.PackSize)*r.Weight
}

type LocaleRegionalCompetitorQuoteReservationAdjuster struct {
	Factors map[string]float64
}

var _ RegionalCompetitorQuoteReservationModifier = (*LocaleRegionalCompetitorQuoteReservationAdjuster)(nil)

func (l *LocaleRegionalCompetitorQuoteReservationAdjuster) Describe() string {
	return "by locale"
}

func (l *LocaleRegionalCompetitorQuoteReservationAdjuster) Adjust(item *RegionalCompetitorQuoteReservation, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// RegionalCompetitorQuoteReservationEngine runs the regional competitor quote reservation steps in order and
// keeps a trace of each.
type RegionalCompetitorQuoteReservationEngine struct {
	Steps   []RegionalCompetitorQuoteReservationModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCompetitorQuoteReservationEngine) Price(item *RegionalCompetitorQuoteReservation) float64 {
	current := item.ProjectedExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalCompetitorQuoteReservationEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCompetitorQuoteReservationEngine) EvaluateAll(items []*RegionalCompetitorQuoteReservation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Price(item)
	}
	return results
}

func DefaultRegionalCompetitorQuoteReservationEngine(flagsValue *flags.Registry) *RegionalCompetitorQuoteReservationEngine {
	return &RegionalCompetitorQuoteReservationEngine{
		Steps: []RegionalCompetitorQuoteReservationModifier{
			&RoundingRegionalCompetitorQuoteReservationAdjuster{Step: 0.05},
			&FlaggedRegionalCompetitorQuoteReservationAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-competitor-quote-reservation-lenient",
				Percent: -6.0,
			},
			&RegionalCompetitorQuoteReservationPackSizeOffsetAdjuster{Weight: 1.92},
			&LocaleRegionalCompetitorQuoteReservationAdjuster{Factors: map[string]float64{"retail": 1.13}},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 6654.8,
	}
}

// RegionalCompetitorQuoteReservationView how screens and exports show a regional competitor quote
// reservation.
type RegionalCompetitorQuoteReservationView struct {
	Code                string
	LabelText           string
	Locale              string
	PackSize            string
	TimezoneText        string
	DurationMinutesText string
	NameText            string
	FloorValue          string
	Summary             string
	StatusLabel         string
}

func ToRegionalCompetitorQuoteReservationView(item *RegionalCompetitorQuoteReservation) *RegionalCompetitorQuoteReservationView {
	return &RegionalCompetitorQuoteReservationView{
		Code:                item.Code,
		LabelText:           item.Label,
		Locale:              item.Locale,
		PackSize:            strconv.Itoa(item.PackSize),
		TimezoneText:        item.Timezone,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		NameText:            item.Name,
		FloorValue:          strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Summary:             item.Summary,
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalCompetitorQuoteReservationViews(items []*RegionalCompetitorQuoteReservation) []*RegionalCompetitorQuoteReservationView {
	views := []*RegionalCompetitorQuoteReservationView{}
	for _, item := range items {
		views = append(views, ToRegionalCompetitorQuoteReservationView(item))
	}
	return views
}

func SumRegionalCompetitorQuoteReservationView(view *RegionalCompetitorQuoteReservationView) (float64, error) {
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedPackSize) + float64(parsedDurationMinutes) + parsedFloorValue, nil
}

// RegionalCompetitorQuoteReservationManager moves regional competitor quote reservations through their life
// cycle and keeps a journal of what it did.
type RegionalCompetitorQuoteReservationManager struct {
	Store     RegionalCompetitorQuoteReservationStore
	Validator *RegionalCompetitorQuoteReservationValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalCompetitorQuoteReservationEngine
}

func (r *RegionalCompetitorQuoteReservationManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalCompetitorQuoteReservationManager) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional competitor quote reservation %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalCompetitorQuoteReservationStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (r *RegionalCompetitorQuoteReservationManager) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional competitor quote reservation %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalCompetitorQuoteReservationStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (r *RegionalCompetitorQuoteReservationManager) Evaluate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional competitor quote reservation %v not found", code)
	}
	result := r.Engine.Price(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalCompetitorQuoteReservationManager) Scan(cutoff int) int {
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

func NewRegionalCompetitorQuoteReservationManager(store RegionalCompetitorQuoteReservationStore, clockValue clock.Clock, flagsValue *flags.Registry) *RegionalCompetitorQuoteReservationManager {
	return &RegionalCompetitorQuoteReservationManager{
		Store:     store,
		Validator: DefaultRegionalCompetitorQuoteReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalCompetitorQuoteReservationEngine(flagsValue),
	}
}

// NormalizeRegionalCompetitorQuoteReservationCode puts a regional competitor quote reservation code in its
// canonical RCQR- form.
func NormalizeRegionalCompetitorQuoteReservationCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCQR-") {
		return clean
	}
	return fmt.Sprintf("RCQR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeRegionalCompetitorQuoteReservation runs the default retry policy against a probe that succeeds late.
func ProbeRegionalCompetitorQuoteReservation() int {
	policy := retry.DefaultPolicy("regional-competitor-quote-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func RegionalCompetitorQuoteReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
