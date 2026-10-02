package draft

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

// OnboardingNoticeStatus where a onboarding notice is in its life cycle.
type OnboardingNoticeStatus string

const (
	OnboardingNoticeStatusDraft     OnboardingNoticeStatus = "draft"
	OnboardingNoticeStatusPending   OnboardingNoticeStatus = "pending"
	OnboardingNoticeStatusActive    OnboardingNoticeStatus = "active"
	OnboardingNoticeStatusSuspended OnboardingNoticeStatus = "suspended"
	OnboardingNoticeStatusClosed    OnboardingNoticeStatus = "closed"
)

// OnboardingNotice is the record of a onboarding notice and its current status.
type OnboardingNotice struct {
	Code         string
	Label        string
	Limit        int
	Attempts     int
	Capacity     int
	Amount       float64
	VendorID     string
	ContactEmail string
	Approved     bool
	MarginRate   float64
	Status       OnboardingNoticeStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingNotice) IsTerminal() bool {
	switch o.Status {
	case OnboardingNoticeStatusClosed:
		return true
	}
	return false
}

func (o *OnboardingNotice) CanMoveTo(next OnboardingNoticeStatus) bool {
	switch o.Status {
	case OnboardingNoticeStatusDraft:
		return next == OnboardingNoticeStatusSuspended
	case OnboardingNoticeStatusPending:
		return next == OnboardingNoticeStatusSuspended || next == OnboardingNoticeStatusClosed
	case OnboardingNoticeStatusActive:
		switch next {
		case OnboardingNoticeStatusSuspended, OnboardingNoticeStatusClosed:
			return true
		}
		return false
	case OnboardingNoticeStatusSuspended:
		switch next {
		case OnboardingNoticeStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingNotice) MoveTo(next OnboardingNoticeStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding notice %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingNotice) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Label)
}

func (o *OnboardingNotice) WeightedExposure() float64 {
	return math.Round((float64(o.Capacity)+o.Amount)*100) / 100
}

func (o *OnboardingNotice) Copy() *OnboardingNotice {
	return &OnboardingNotice{
		Code:         o.Code,
		Label:        o.Label,
		Limit:        o.Limit,
		Attempts:     o.Attempts,
		Capacity:     o.Capacity,
		Amount:       o.Amount,
		VendorID:     o.VendorID,
		ContactEmail: o.ContactEmail,
		Approved:     o.Approved,
		MarginRate:   o.MarginRate,
		Status:       o.Status,
	}
}

func (o *OnboardingNotice) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOnboardingNotice starts a onboarding notice in status draft.
func NewOnboardingNotice(code string, label string) *OnboardingNotice {
	return &OnboardingNotice{
		Code:         code,
		Label:        label,
		Limit:        0,
		Attempts:     0,
		Capacity:     0,
		Amount:       0.0,
		VendorID:     "",
		ContactEmail: "",
		Approved:     false,
		MarginRate:   0.0,
		Status:       OnboardingNoticeStatusDraft,
	}
}

// OnboardingNoticeRule is a rule a onboarding notice must pass. Check returns its problems, or none.
type OnboardingNoticeRule interface {
	Check(item *OnboardingNotice) []string
}

type OnboardingNoticeRequiredContactEmailRule struct {
	Message string
}

var _ OnboardingNoticeRule = (*OnboardingNoticeRequiredContactEmailRule)(nil)

func (o *OnboardingNoticeRequiredContactEmailRule) Check(item *OnboardingNotice) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingNoticeCodePrefixRule struct {
	Prefix string
}

var _ OnboardingNoticeRule = (*OnboardingNoticeCodePrefixRule)(nil)

func (o *OnboardingNoticeCodePrefixRule) Check(item *OnboardingNotice) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OnboardingNoticeLabelLengthRule struct {
	MaxLength int
}

var _ OnboardingNoticeRule = (*OnboardingNoticeLabelLengthRule)(nil)

func (o *OnboardingNoticeLabelLengthRule) Check(item *OnboardingNotice) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingNoticeAllowedCodeRule struct {
	Allowed []string
}

var _ OnboardingNoticeRule = (*OnboardingNoticeAllowedCodeRule)(nil)

func (o *OnboardingNoticeAllowedCodeRule) Check(item *OnboardingNotice) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type OnboardingNoticeContactEmailLengthRule struct {
	MaxLength int
}

var _ OnboardingNoticeRule = (*OnboardingNoticeContactEmailLengthRule)(nil)

func (o *OnboardingNoticeContactEmailLengthRule) Check(item *OnboardingNotice) []string {
	size := len(item.ContactEmail)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingNoticeRequiredLabelRule struct {
	Message string
}

var _ OnboardingNoticeRule = (*OnboardingNoticeRequiredLabelRule)(nil)

func (o *OnboardingNoticeRequiredLabelRule) Check(item *OnboardingNotice) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OnboardingNoticeValidator runs every rule of a onboarding notice.
type OnboardingNoticeValidator struct {
	Rules []OnboardingNoticeRule
}

func (o *OnboardingNoticeValidator) Validate(item *OnboardingNotice) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OnboardingNoticeValidator) RequireValid(item *OnboardingNotice) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingNoticeValidator) ValidateAll(items []*OnboardingNotice) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingNoticeValidator() *OnboardingNoticeValidator {
	return &OnboardingNoticeValidator{
		Rules: []OnboardingNoticeRule{
			&OnboardingNoticeRequiredContactEmailRule{Message: "onboarding notice needs this field"},
			&OnboardingNoticeCodePrefixRule{Prefix: "ACM"},
			&OnboardingNoticeLabelLengthRule{MaxLength: 86400},
			&OnboardingNoticeAllowedCodeRule{Allowed: []string{"default", "seasonal", "adaptive"}},
			&OnboardingNoticeContactEmailLengthRule{MaxLength: 255},
			&OnboardingNoticeRequiredLabelRule{Message: "onboarding notice needs a value"},
		},
	}
}

// OnboardingNoticeStore keeps onboarding notices by code.
type OnboardingNoticeStore interface {
	Find(code string) (*OnboardingNotice, bool)
	Save(item *OnboardingNotice)
	Remove(code string) bool
	List() []*OnboardingNotice
}

// MemoryOnboardingNoticeStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingNoticeStore struct {
	Items map[string]*OnboardingNotice
	Order []string
}

var _ OnboardingNoticeStore = (*MemoryOnboardingNoticeStore)(nil)

func (m *MemoryOnboardingNoticeStore) Find(code string) (*OnboardingNotice, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingNoticeStore) Save(item *OnboardingNotice) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingNoticeStore) Remove(code string) bool {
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

func (m *MemoryOnboardingNoticeStore) List() []*OnboardingNotice {
	out := []*OnboardingNotice{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingNoticeStore() OnboardingNoticeStore {
	return &MemoryOnboardingNoticeStore{Items: map[string]*OnboardingNotice{}, Order: []string{}}
}

// CachedOnboardingNoticeStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingNoticeStore struct {
	Inner  OnboardingNoticeStore
	Cache  *cache.TTLCache[*OnboardingNotice]
	Hits   int
	Misses int
}

var _ OnboardingNoticeStore = (*CachedOnboardingNoticeStore)(nil)

func (c *CachedOnboardingNoticeStore) Find(code string) (*OnboardingNotice, bool) {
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

func (c *CachedOnboardingNoticeStore) Save(item *OnboardingNotice) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingNoticeStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingNoticeStore) List() []*OnboardingNotice {
	return c.Inner.List()
}

func NewCachedOnboardingNoticeStore(inner OnboardingNoticeStore, ttl int, clockValue clock.Clock) OnboardingNoticeStore {
	return &CachedOnboardingNoticeStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingNotice](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingNoticeQuery selects onboarding notices. Empty fields match all.
type OnboardingNoticeQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (o *OnboardingNoticeQuery) Matches(item *OnboardingNotice) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Limit < o.MinLimit {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingNoticeQuery) Apply(items []*OnboardingNotice) []*OnboardingNotice {
	matched := collections.Filter(items, func(candidate *OnboardingNotice) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingNotices(store OnboardingNoticeStore, query *OnboardingNoticeQuery) []*OnboardingNotice {
	return query.Apply(store.List())
}

// OnboardingNoticeStep is one step of the onboarding notice calculation.
type OnboardingNoticeStep interface {
	Describe() string
	Adjust(item *OnboardingNotice, value float64) float64
}

type MinimumOnboardingNoticeAdjuster struct {
	Minimum float64
}

var _ OnboardingNoticeStep = (*MinimumOnboardingNoticeAdjuster)(nil)

func (m *MinimumOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingNoticeAdjuster) Adjust(item *OnboardingNotice, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RoundingOnboardingNoticeAdjuster struct {
	Step float64
}

var _ OnboardingNoticeStep = (*RoundingOnboardingNoticeAdjuster)(nil)

func (r *RoundingOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingNoticeAdjuster) Adjust(item *OnboardingNotice, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedOnboardingNoticeAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingNoticeStep = (*FlaggedOnboardingNoticeAdjuster)(nil)

func (f *FlaggedOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingNoticeAdjuster) Adjust(item *OnboardingNotice, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapOnboardingNoticeAdjuster struct {
	Cap float64
}

var _ OnboardingNoticeStep = (*CapOnboardingNoticeAdjuster)(nil)

func (c *CapOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingNoticeAdjuster) Adjust(item *OnboardingNotice, value float64) float64 {
	return min(value, c.Cap)
}

type LabelOnboardingNoticeAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingNoticeStep = (*LabelOnboardingNoticeAdjuster)(nil)

func (l *LabelOnboardingNoticeAdjuster) Describe() string {
	return "by label"
}

func (l *LabelOnboardingNoticeAdjuster) Adjust(item *OnboardingNotice, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredOnboardingNoticeAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingNoticeStep = (*TieredOnboardingNoticeAdjuster)(nil)

func (tona *TieredOnboardingNoticeAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tona.Bounds))
}

func (tona *TieredOnboardingNoticeAdjuster) Adjust(item *OnboardingNotice, value float64) float64 {
	for index := range len(tona.Bounds) {
		if value <= tona.Bounds[index] && index < len(tona.Rates) {
			return value * tona.Rates[index]
		}
	}
	return value
}

// OnboardingNoticeEngine runs the onboarding notice steps in order and keeps a trace of each.
type OnboardingNoticeEngine struct {
	Steps   []OnboardingNoticeStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingNoticeEngine) Price(item *OnboardingNotice) float64 {
	current := item.WeightedExposure()
	o.Trace = []string{}
	for _, step := range o.Steps {
		next := step.Adjust(item, current)
		o.Trace = append(o.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, o.Floor, o.Ceiling)
}

func (o *OnboardingNoticeEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingNoticeEngine) EvaluateAll(items []*OnboardingNotice) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOnboardingNoticeEngine(flagsValue *flags.Registry) *OnboardingNoticeEngine {
	return &OnboardingNoticeEngine{
		Steps: []OnboardingNoticeStep{
			&MinimumOnboardingNoticeAdjuster{Minimum: 14.9},
			&RoundingOnboardingNoticeAdjuster{Step: 0.05},
			&FlaggedOnboardingNoticeAdjuster{Flags: flagsValue, Flag: "onboarding-notice-capped", Percent: -5.7},
			&CapOnboardingNoticeAdjuster{Cap: 33584.0},
			&LabelOnboardingNoticeAdjuster{
				Factors: map[string]float64{"west": 1.03, "central": 0.88, "east": 1.33},
			},
			&TieredOnboardingNoticeAdjuster{Bounds: []float64{1788.0, 5635.0}, Rates: []float64{0.92, 1.12}},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 23064.7,
	}
}

// OnboardingNoticeView how screens and exports show a onboarding notice.
type OnboardingNoticeView struct {
	CodeText       string
	LabelText      string
	Limit          string
	Attempts       string
	Capacity       string
	AmountText     string
	VendorID       string
	ContactEmail   string
	Approved       string
	MarginRateText string
	StatusLabel    string
}

func ToOnboardingNoticeView(item *OnboardingNotice) *OnboardingNoticeView {
	return &OnboardingNoticeView{
		CodeText:       item.Code,
		LabelText:      text.Truncate(item.Label, 40),
		Limit:          strconv.Itoa(item.Limit),
		Attempts:       strconv.Itoa(item.Attempts),
		Capacity:       strconv.Itoa(item.Capacity),
		AmountText:     strconv.FormatFloat(item.Amount, 'f', 2, 64),
		VendorID:       item.VendorID,
		ContactEmail:   item.ContactEmail,
		Approved:       fmt.Sprintf("%v", item.Approved),
		MarginRateText: strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingNoticeViews(items []*OnboardingNotice) []*OnboardingNoticeView {
	views := []*OnboardingNoticeView{}
	for _, item := range items {
		views = append(views, ToOnboardingNoticeView(item))
	}
	return views
}

func SumOnboardingNoticeView(view *OnboardingNoticeView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return float64(parsedLimit) + float64(parsedAttempts) + float64(parsedCapacity), nil
}

// OnboardingNoticeDesk moves onboarding notices through their life cycle and keeps a journal of what it did.
type OnboardingNoticeDesk struct {
	Store     OnboardingNoticeStore
	Validator *OnboardingNoticeValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OnboardingNoticeEngine
}

func (o *OnboardingNoticeDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OnboardingNoticeDesk) Advance(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding notice %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OnboardingNoticeStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (o *OnboardingNoticeDesk) Settle(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("onboarding notice %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OnboardingNoticeStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (o *OnboardingNoticeDesk) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("onboarding notice %v not found", code)
	}
	result := o.Engine.Price(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OnboardingNoticeDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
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

func NewOnboardingNoticeDesk(store OnboardingNoticeStore, clockValue clock.Clock, flagsValue *flags.Registry) *OnboardingNoticeDesk {
	return &OnboardingNoticeDesk{
		Store:     store,
		Validator: DefaultOnboardingNoticeValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOnboardingNoticeEngine(flagsValue),
	}
}

func OnboardingNoticeBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func OnboardingNoticeWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.83
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OnboardingNoticeSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

func MergeOnboardingNoticeLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
