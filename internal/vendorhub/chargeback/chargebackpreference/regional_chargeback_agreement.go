package chargebackpreference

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalChargebackAgreementStatus where a regional chargeback agreement is in its life cycle.
type RegionalChargebackAgreementStatus string

const (
	RegionalChargebackAgreementStatusIdle     RegionalChargebackAgreementStatus = "idle"
	RegionalChargebackAgreementStatusWarming  RegionalChargebackAgreementStatus = "warming"
	RegionalChargebackAgreementStatusReady    RegionalChargebackAgreementStatus = "ready"
	RegionalChargebackAgreementStatusDraining RegionalChargebackAgreementStatus = "draining"
	RegionalChargebackAgreementStatusStopped  RegionalChargebackAgreementStatus = "stopped"
)

// RegionalChargebackAgreement is the record of a regional chargeback agreement and its current status.
type RegionalChargebackAgreement struct {
	Code       string
	Name       string
	PromoCode  string
	BatchSize  int
	WindowDays int
	StoreID    string
	Unit       string
	MarginRate float64
	Status     RegionalChargebackAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalChargebackAgreement) IsTerminal() bool {
	switch r.Status {
	case RegionalChargebackAgreementStatusStopped:
		return true
	}
	return false
}

func (r *RegionalChargebackAgreement) CanMoveTo(next RegionalChargebackAgreementStatus) bool {
	switch r.Status {
	case RegionalChargebackAgreementStatusIdle:
		switch next {
		case RegionalChargebackAgreementStatusWarming, RegionalChargebackAgreementStatusReady:
			return true
		}
		return false
	case RegionalChargebackAgreementStatusWarming:
		switch next {
		case RegionalChargebackAgreementStatusDraining:
			return true
		}
		return false
	case RegionalChargebackAgreementStatusReady:
		switch next {
		case RegionalChargebackAgreementStatusDraining, RegionalChargebackAgreementStatusStopped:
			return true
		}
		return false
	case RegionalChargebackAgreementStatusDraining:
		switch next {
		case RegionalChargebackAgreementStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalChargebackAgreement) MoveTo(next RegionalChargebackAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional chargeback agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalChargebackAgreement) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *RegionalChargebackAgreement) NetValue() float64 {
	return math.Round(float64(r.BatchSize)*float64(r.WindowDays)*100) / 100
}

func (r *RegionalChargebackAgreement) Copy() *RegionalChargebackAgreement {
	return &RegionalChargebackAgreement{
		Code:       r.Code,
		Name:       r.Name,
		PromoCode:  r.PromoCode,
		BatchSize:  r.BatchSize,
		WindowDays: r.WindowDays,
		StoreID:    r.StoreID,
		Unit:       r.Unit,
		MarginRate: r.MarginRate,
		Status:     r.Status,
	}
}

func (r *RegionalChargebackAgreement) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRegionalChargebackAgreement starts a regional chargeback agreement in status idle.
func NewRegionalChargebackAgreement(code string, name string) *RegionalChargebackAgreement {
	return &RegionalChargebackAgreement{
		Code:       code,
		Name:       name,
		PromoCode:  "",
		BatchSize:  0,
		WindowDays: 0,
		StoreID:    "",
		Unit:       "",
		MarginRate: 0.0,
		Status:     RegionalChargebackAgreementStatusIdle,
	}
}

// RegionalChargebackAgreementRule is a rule a regional chargeback agreement must pass. Check returns its
// problems, or none.
type RegionalChargebackAgreementRule interface {
	Check(item *RegionalChargebackAgreement) []string
}

type RegionalChargebackAgreementRequiredPromoCodeRule struct {
	Message string
}

var _ RegionalChargebackAgreementRule = (*RegionalChargebackAgreementRequiredPromoCodeRule)(nil)

func (r *RegionalChargebackAgreementRequiredPromoCodeRule) Check(item *RegionalChargebackAgreement) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalChargebackAgreementRequiredCodeRule struct {
	Message string
}

var _ RegionalChargebackAgreementRule = (*RegionalChargebackAgreementRequiredCodeRule)(nil)

func (r *RegionalChargebackAgreementRequiredCodeRule) Check(item *RegionalChargebackAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalChargebackAgreementMarginRateRangeRule struct {
	Min float64
	Max float64
}

var _ RegionalChargebackAgreementRule = (*RegionalChargebackAgreementMarginRateRangeRule)(nil)

func (r *RegionalChargebackAgreementMarginRateRangeRule) Check(item *RegionalChargebackAgreement) []string {
	value := item.MarginRate
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("margin rate %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("margin rate %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalChargebackAgreementAllowedUnitRule struct {
	Allowed []string
}

var _ RegionalChargebackAgreementRule = (*RegionalChargebackAgreementAllowedUnitRule)(nil)

func (r *RegionalChargebackAgreementAllowedUnitRule) Check(item *RegionalChargebackAgreement) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Unit)) {
		return []string{fmt.Sprintf("unit %v is stale", item.Unit)}
	}
	return []string{}
}

type RegionalChargebackAgreementCodeLengthRule struct {
	MaxLength int
}

var _ RegionalChargebackAgreementRule = (*RegionalChargebackAgreementCodeLengthRule)(nil)

func (r *RegionalChargebackAgreementCodeLengthRule) Check(item *RegionalChargebackAgreement) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalChargebackAgreementBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ RegionalChargebackAgreementRule = (*RegionalChargebackAgreementBatchSizeRangeRule)(nil)

func (r *RegionalChargebackAgreementBatchSizeRangeRule) Check(item *RegionalChargebackAgreement) []string {
	value := item.BatchSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

// RegionalChargebackAgreementValidator runs every rule of a regional chargeback agreement.
type RegionalChargebackAgreementValidator struct {
	Rules []RegionalChargebackAgreementRule
}

func (r *RegionalChargebackAgreementValidator) Validate(item *RegionalChargebackAgreement) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalChargebackAgreementValidator) RequireValid(item *RegionalChargebackAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalChargebackAgreementValidator) ValidateAll(items []*RegionalChargebackAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalChargebackAgreementValidator() *RegionalChargebackAgreementValidator {
	return &RegionalChargebackAgreementValidator{
		Rules: []RegionalChargebackAgreementRule{
			&RegionalChargebackAgreementRequiredPromoCodeRule{
				Message: "regional chargeback agreement needs this field",
			},
			&RegionalChargebackAgreementRequiredCodeRule{Message: "regional chargeback agreement needs a value"},
			&RegionalChargebackAgreementMarginRateRangeRule{Min: 1.5, Max: 905.1},
			&RegionalChargebackAgreementAllowedUnitRule{Allowed: []string{"pending", "lenient"}},
			&RegionalChargebackAgreementCodeLengthRule{MaxLength: 80},
			&RegionalChargebackAgreementBatchSizeRangeRule{Min: 16, Max: 64},
		},
	}
}

// RegionalChargebackAgreementStore keeps regional chargeback agreements by code.
type RegionalChargebackAgreementStore interface {
	Find(code string) (*RegionalChargebackAgreement, bool)
	Save(item *RegionalChargebackAgreement)
	Remove(code string) bool
	List() []*RegionalChargebackAgreement
}

// MemoryRegionalChargebackAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRegionalChargebackAgreementStore struct {
	Items map[string]*RegionalChargebackAgreement
	Order []string
}

var _ RegionalChargebackAgreementStore = (*MemoryRegionalChargebackAgreementStore)(nil)

func (m *MemoryRegionalChargebackAgreementStore) Find(code string) (*RegionalChargebackAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalChargebackAgreementStore) Save(item *RegionalChargebackAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalChargebackAgreementStore) Remove(code string) bool {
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

func (m *MemoryRegionalChargebackAgreementStore) List() []*RegionalChargebackAgreement {
	out := []*RegionalChargebackAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalChargebackAgreementStore() RegionalChargebackAgreementStore {
	return &MemoryRegionalChargebackAgreementStore{
		Items: map[string]*RegionalChargebackAgreement{},
		Order: []string{},
	}
}

// CachedRegionalChargebackAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRegionalChargebackAgreementStore struct {
	Inner  RegionalChargebackAgreementStore
	Cache  *cache.TTLCache[*RegionalChargebackAgreement]
	Hits   int
	Misses int
}

var _ RegionalChargebackAgreementStore = (*CachedRegionalChargebackAgreementStore)(nil)

func (c *CachedRegionalChargebackAgreementStore) Find(code string) (*RegionalChargebackAgreement, bool) {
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

func (c *CachedRegionalChargebackAgreementStore) Save(item *RegionalChargebackAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalChargebackAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalChargebackAgreementStore) List() []*RegionalChargebackAgreement {
	return c.Inner.List()
}

func NewCachedRegionalChargebackAgreementStore(inner RegionalChargebackAgreementStore, ttl int, clockValue clock.Clock) RegionalChargebackAgreementStore {
	return &CachedRegionalChargebackAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalChargebackAgreement](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalChargebackAgreementQuery selects regional chargeback agreements. Empty fields match all.
type RegionalChargebackAgreementQuery struct {
	Unit          string
	MinMarginRate float64
	Statuses      []string
	Limit         int
}

func (r *RegionalChargebackAgreementQuery) Matches(item *RegionalChargebackAgreement) bool {
	if r.Unit != "" && text.Normalize(item.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if item.MarginRate < r.MinMarginRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalChargebackAgreementQuery) Apply(items []*RegionalChargebackAgreement) []*RegionalChargebackAgreement {
	matched := collections.Filter(items, func(candidate *RegionalChargebackAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalChargebackAgreements(store RegionalChargebackAgreementStore, query *RegionalChargebackAgreementQuery) []*RegionalChargebackAgreement {
	return query.Apply(store.List())
}

// RegionalChargebackAgreementModifier is one step of the regional chargeback agreement calculation.
type RegionalChargebackAgreementModifier interface {
	Describe() string
	Adjust(item *RegionalChargebackAgreement, value float64) float64
}

type MinimumRegionalChargebackAgreementAdjuster struct {
	Minimum float64
}

var _ RegionalChargebackAgreementModifier = (*MinimumRegionalChargebackAgreementAdjuster)(nil)

func (m *MinimumRegionalChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalChargebackAgreementAdjuster) Adjust(item *RegionalChargebackAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type UnitRegionalChargebackAgreementAdjuster struct {
	Factors map[string]float64
}

var _ RegionalChargebackAgreementModifier = (*UnitRegionalChargebackAgreementAdjuster)(nil)

func (u *UnitRegionalChargebackAgreementAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitRegionalChargebackAgreementAdjuster) Adjust(item *RegionalChargebackAgreement, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentRegionalChargebackAgreementAdjuster struct {
	Percent float64
}

var _ RegionalChargebackAgreementModifier = (*PercentRegionalChargebackAgreementAdjuster)(nil)

func (p *PercentRegionalChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalChargebackAgreementAdjuster) Adjust(item *RegionalChargebackAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRegionalChargebackAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalChargebackAgreementModifier = (*FlaggedRegionalChargebackAgreementAdjuster)(nil)

func (f *FlaggedRegionalChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalChargebackAgreementAdjuster) Adjust(item *RegionalChargebackAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalChargebackAgreementEngine runs the regional chargeback agreement steps in order and keeps a trace
// of each.
type RegionalChargebackAgreementEngine struct {
	Steps   []RegionalChargebackAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalChargebackAgreementEngine) Run(item *RegionalChargebackAgreement) float64 {
	current := item.NetValue()
	r.Trace = []string{}
	for index := range len(r.Steps) {
		step := r.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			r.Trace = append(r.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < r.Floor {
		return r.Floor
	}
	if current > r.Ceiling {
		return r.Ceiling
	}
	return current
}

func (r *RegionalChargebackAgreementEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalChargebackAgreementEngine) EvaluateAll(items []*RegionalChargebackAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Run(item)
	}
	return results
}

func DefaultRegionalChargebackAgreementEngine(flagsValue *flags.Registry) *RegionalChargebackAgreementEngine {
	return &RegionalChargebackAgreementEngine{
		Steps: []RegionalChargebackAgreementModifier{
			&MinimumRegionalChargebackAgreementAdjuster{Minimum: 11.1},
			&UnitRegionalChargebackAgreementAdjuster{
				Factors: map[string]float64{"north": 0.71, "west": 0.81, "south": 1.36},
			},
			&PercentRegionalChargebackAgreementAdjuster{Percent: 9.5},
			&FlaggedRegionalChargebackAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-chargeback-agreement-regional",
				Percent: -1.5,
			},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 79057.1,
	}
}

// RegionalChargebackAgreementView how screens and exports show a regional chargeback agreement.
type RegionalChargebackAgreementView struct {
	Code           string
	Name           string
	PromoCodeText  string
	BatchSize      string
	WindowDaysText string
	StoreID        string
	UnitText       string
	MarginRate     string
	StatusLabel    string
}

func ToRegionalChargebackAgreementView(item *RegionalChargebackAgreement) *RegionalChargebackAgreementView {
	return &RegionalChargebackAgreementView{
		Code:           text.Truncate(item.Code, 40),
		Name:           text.Truncate(item.Name, 120),
		PromoCodeText:  text.Truncate(item.PromoCode, 40),
		BatchSize:      strconv.Itoa(item.BatchSize),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		StoreID:        text.Truncate(item.StoreID, 120),
		UnitText:       item.Unit,
		MarginRate:     strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalChargebackAgreementViews(items []*RegionalChargebackAgreement) []*RegionalChargebackAgreementView {
	views := []*RegionalChargebackAgreementView{}
	for _, item := range items {
		views = append(views, ToRegionalChargebackAgreementView(item))
	}
	return views
}

func SumRegionalChargebackAgreementView(view *RegionalChargebackAgreementView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedWindowDays) + parsedMarginRate, nil
}

// RegionalChargebackAgreementCoordinator moves regional chargeback agreements through their life cycle and
// keeps a journal of what it did.
type RegionalChargebackAgreementCoordinator struct {
	Store     RegionalChargebackAgreementStore
	Validator *RegionalChargebackAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalChargebackAgreementEngine
}

func (r *RegionalChargebackAgreementCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalChargebackAgreementCoordinator) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional chargeback agreement %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalChargebackAgreementStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RegionalChargebackAgreementCoordinator) Close(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional chargeback agreement %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalChargebackAgreementStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RegionalChargebackAgreementCoordinator) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional chargeback agreement %v not found", code)
	}
	result := r.Engine.Run(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalChargebackAgreementCoordinator) Sweep(cutoff int) int {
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

func NewRegionalChargebackAgreementCoordinator(store RegionalChargebackAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *RegionalChargebackAgreementCoordinator {
	return &RegionalChargebackAgreementCoordinator{
		Store:     store,
		Validator: DefaultRegionalChargebackAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalChargebackAgreementEngine(flagsValue),
	}
}

func RegionalChargebackAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// NormalizeRegionalChargebackAgreementCode puts a regional chargeback agreement code in its canonical RCA-
// form.
func NormalizeRegionalChargebackAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCA-") {
		return clean
	}
	return fmt.Sprintf("RCA-%v", strings.ReplaceAll(clean, " ", "-"))
}
