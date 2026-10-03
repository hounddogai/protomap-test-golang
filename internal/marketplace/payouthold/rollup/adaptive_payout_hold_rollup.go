// Package rollup holds the adaptive payout hold rollup records of marketplace's payout hold work, and the
// rules, stores, and calculations around them.
package rollup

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptivePayoutHoldRollupStatus where a adaptive payout hold rollup is in its life cycle.
type AdaptivePayoutHoldRollupStatus string

const (
	AdaptivePayoutHoldRollupStatusProposed  AdaptivePayoutHoldRollupStatus = "proposed"
	AdaptivePayoutHoldRollupStatusApproved  AdaptivePayoutHoldRollupStatus = "approved"
	AdaptivePayoutHoldRollupStatusRejected  AdaptivePayoutHoldRollupStatus = "rejected"
	AdaptivePayoutHoldRollupStatusWithdrawn AdaptivePayoutHoldRollupStatus = "withdrawn"
)

// AdaptivePayoutHoldRollup is the record of a adaptive payout hold rollup and its current status.
type AdaptivePayoutHoldRollup struct {
	Code      string
	Label     string
	Notes     string
	GraceDays int
	Rate      float64
	Amount    float64
	Visible   bool
	Status    AdaptivePayoutHoldRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePayoutHoldRollup) IsTerminal() bool {
	switch a.Status {
	case AdaptivePayoutHoldRollupStatusWithdrawn:
		return true
	}
	return false
}

func (a *AdaptivePayoutHoldRollup) CanMoveTo(next AdaptivePayoutHoldRollupStatus) bool {
	switch a.Status {
	case AdaptivePayoutHoldRollupStatusProposed:
		return next == AdaptivePayoutHoldRollupStatusWithdrawn
	case AdaptivePayoutHoldRollupStatusApproved:
		return next == AdaptivePayoutHoldRollupStatusRejected || next == AdaptivePayoutHoldRollupStatusWithdrawn
	case AdaptivePayoutHoldRollupStatusRejected:
		switch next {
		case AdaptivePayoutHoldRollupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptivePayoutHoldRollup) MoveTo(next AdaptivePayoutHoldRollupStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive payout hold rollup %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptivePayoutHoldRollup) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "adaptive payout hold rollup", a.Code)
}

func (a *AdaptivePayoutHoldRollup) EffectiveLoad() float64 {
	return math.Round((a.Amount-a.Rate)*100) / 100
}

func (a *AdaptivePayoutHoldRollup) Copy() *AdaptivePayoutHoldRollup {
	return &AdaptivePayoutHoldRollup{
		Code:      a.Code,
		Label:     a.Label,
		Notes:     a.Notes,
		GraceDays: a.GraceDays,
		Rate:      a.Rate,
		Amount:    a.Amount,
		Visible:   a.Visible,
		Status:    a.Status,
	}
}

func (a *AdaptivePayoutHoldRollup) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptivePayoutHoldRollup starts a adaptive payout hold rollup in status proposed.
func NewAdaptivePayoutHoldRollup(code string, label string) *AdaptivePayoutHoldRollup {
	return &AdaptivePayoutHoldRollup{
		Code:      code,
		Label:     label,
		Notes:     "",
		GraceDays: 0,
		Rate:      0.0,
		Amount:    0.0,
		Visible:   false,
		Status:    AdaptivePayoutHoldRollupStatusProposed,
	}
}

// AdaptivePayoutHoldRollupRule is a rule a adaptive payout hold rollup must pass. Check returns its problems,
// or none.
type AdaptivePayoutHoldRollupRule interface {
	Check(item *AdaptivePayoutHoldRollup) []string
}

type AdaptivePayoutHoldRollupLabelLengthRule struct {
	MaxLength int
}

var _ AdaptivePayoutHoldRollupRule = (*AdaptivePayoutHoldRollupLabelLengthRule)(nil)

func (a *AdaptivePayoutHoldRollupLabelLengthRule) Check(item *AdaptivePayoutHoldRollup) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePayoutHoldRollupRequiredCodeRule struct {
	Message string
}

var _ AdaptivePayoutHoldRollupRule = (*AdaptivePayoutHoldRollupRequiredCodeRule)(nil)

func (a *AdaptivePayoutHoldRollupRequiredCodeRule) Check(item *AdaptivePayoutHoldRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePayoutHoldRollupAmountRangeRule struct {
	Min float64
	Max float64
}

var _ AdaptivePayoutHoldRollupRule = (*AdaptivePayoutHoldRollupAmountRangeRule)(nil)

func (a *AdaptivePayoutHoldRollupAmountRangeRule) Check(item *AdaptivePayoutHoldRollup) []string {
	value := item.Amount
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, a.Max))
	}
	return problems
}

type AdaptivePayoutHoldRollupCodeLengthRule struct {
	MaxLength int
}

var _ AdaptivePayoutHoldRollupRule = (*AdaptivePayoutHoldRollupCodeLengthRule)(nil)

func (a *AdaptivePayoutHoldRollupCodeLengthRule) Check(item *AdaptivePayoutHoldRollup) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePayoutHoldRollupGraceDaysRangeRule struct {
	Min int
	Max int
}

var _ AdaptivePayoutHoldRollupRule = (*AdaptivePayoutHoldRollupGraceDaysRangeRule)(nil)

func (a *AdaptivePayoutHoldRollupGraceDaysRangeRule) Check(item *AdaptivePayoutHoldRollup) []string {
	value := item.GraceDays
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("grace days %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AdaptivePayoutHoldRollupVisibleGuardRule struct {
	Limit int
}

var _ AdaptivePayoutHoldRollupRule = (*AdaptivePayoutHoldRollupVisibleGuardRule)(nil)

func (a *AdaptivePayoutHoldRollupVisibleGuardRule) Check(item *AdaptivePayoutHoldRollup) []string {
	if item.Visible && item.GraceDays > a.Limit {
		return []string{fmt.Sprintf("grace days %v exceeds %v while visible", item.GraceDays, a.Limit)}
	}
	return []string{}
}

// AdaptivePayoutHoldRollupValidator runs every rule of a adaptive payout hold rollup.
type AdaptivePayoutHoldRollupValidator struct {
	Rules []AdaptivePayoutHoldRollupRule
}

func (a *AdaptivePayoutHoldRollupValidator) Validate(item *AdaptivePayoutHoldRollup) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AdaptivePayoutHoldRollupValidator) RequireValid(item *AdaptivePayoutHoldRollup) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptivePayoutHoldRollupValidator) ValidateAll(items []*AdaptivePayoutHoldRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptivePayoutHoldRollupValidator() *AdaptivePayoutHoldRollupValidator {
	return &AdaptivePayoutHoldRollupValidator{
		Rules: []AdaptivePayoutHoldRollupRule{
			&AdaptivePayoutHoldRollupLabelLengthRule{MaxLength: 3600},
			&AdaptivePayoutHoldRollupRequiredCodeRule{Message: "adaptive payout hold rollup needs an entry"},
			&AdaptivePayoutHoldRollupAmountRangeRule{Min: 0.6, Max: 520.7},
			&AdaptivePayoutHoldRollupCodeLengthRule{MaxLength: 80},
			&AdaptivePayoutHoldRollupGraceDaysRangeRule{Min: 16, Max: 255},
			&AdaptivePayoutHoldRollupVisibleGuardRule{Limit: 80},
		},
	}
}

// AdaptivePayoutHoldRollupStore keeps adaptive payout hold rollups by code.
type AdaptivePayoutHoldRollupStore interface {
	Find(code string) (*AdaptivePayoutHoldRollup, bool)
	Save(item *AdaptivePayoutHoldRollup)
	Remove(code string) bool
	List() []*AdaptivePayoutHoldRollup
}

// MemoryAdaptivePayoutHoldRollupStore keeps records in memory, in the order they were first saved.
type MemoryAdaptivePayoutHoldRollupStore struct {
	Items map[string]*AdaptivePayoutHoldRollup
	Order []string
}

var _ AdaptivePayoutHoldRollupStore = (*MemoryAdaptivePayoutHoldRollupStore)(nil)

func (m *MemoryAdaptivePayoutHoldRollupStore) Find(code string) (*AdaptivePayoutHoldRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptivePayoutHoldRollupStore) Save(item *AdaptivePayoutHoldRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptivePayoutHoldRollupStore) Remove(code string) bool {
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

func (m *MemoryAdaptivePayoutHoldRollupStore) List() []*AdaptivePayoutHoldRollup {
	out := []*AdaptivePayoutHoldRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptivePayoutHoldRollupStore() AdaptivePayoutHoldRollupStore {
	return &MemoryAdaptivePayoutHoldRollupStore{
		Items: map[string]*AdaptivePayoutHoldRollup{},
		Order: []string{},
	}
}

// CachedAdaptivePayoutHoldRollupStore serves reads from a short-lived cache in front of another store.
type CachedAdaptivePayoutHoldRollupStore struct {
	Inner  AdaptivePayoutHoldRollupStore
	Cache  *cache.TTLCache[*AdaptivePayoutHoldRollup]
	Hits   int
	Misses int
}

var _ AdaptivePayoutHoldRollupStore = (*CachedAdaptivePayoutHoldRollupStore)(nil)

func (c *CachedAdaptivePayoutHoldRollupStore) Find(code string) (*AdaptivePayoutHoldRollup, bool) {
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

func (c *CachedAdaptivePayoutHoldRollupStore) Save(item *AdaptivePayoutHoldRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptivePayoutHoldRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptivePayoutHoldRollupStore) List() []*AdaptivePayoutHoldRollup {
	return c.Inner.List()
}

func NewCachedAdaptivePayoutHoldRollupStore(inner AdaptivePayoutHoldRollupStore, ttl int, clockValue clock.Clock) AdaptivePayoutHoldRollupStore {
	return &CachedAdaptivePayoutHoldRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptivePayoutHoldRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptivePayoutHoldRollupQuery selects adaptive payout hold rollups. Empty fields match all.
type AdaptivePayoutHoldRollupQuery struct {
	Label    string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (a *AdaptivePayoutHoldRollupQuery) Matches(item *AdaptivePayoutHoldRollup) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Rate < a.MinRate {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptivePayoutHoldRollupQuery) Apply(items []*AdaptivePayoutHoldRollup) []*AdaptivePayoutHoldRollup {
	matched := collections.Filter(items, func(candidate *AdaptivePayoutHoldRollup) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptivePayoutHoldRollups(store AdaptivePayoutHoldRollupStore, query *AdaptivePayoutHoldRollupQuery) []*AdaptivePayoutHoldRollup {
	return query.Apply(store.List())
}

// AdaptivePayoutHoldRollupView how screens and exports show a adaptive payout hold rollup.
type AdaptivePayoutHoldRollupView struct {
	Code        string
	LabelText   string
	Notes       string
	GraceDays   string
	RateText    string
	AmountText  string
	VisibleText string
	StatusLabel string
}

func ToAdaptivePayoutHoldRollupView(item *AdaptivePayoutHoldRollup) *AdaptivePayoutHoldRollupView {
	return &AdaptivePayoutHoldRollupView{
		Code:        text.Truncate(item.Code, 40),
		LabelText:   item.Label,
		Notes:       item.Notes,
		GraceDays:   strconv.Itoa(item.GraceDays),
		RateText:    strconv.FormatFloat(item.Rate, 'f', 2, 64),
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		VisibleText: fmt.Sprintf("%v", item.Visible),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptivePayoutHoldRollupViews(items []*AdaptivePayoutHoldRollup) []*AdaptivePayoutHoldRollupView {
	views := []*AdaptivePayoutHoldRollupView{}
	for _, item := range items {
		views = append(views, ToAdaptivePayoutHoldRollupView(item))
	}
	return views
}

func SumAdaptivePayoutHoldRollupView(view *AdaptivePayoutHoldRollupView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return float64(parsedGraceDays) + parsedRate + parsedAmount, nil
}

// AdaptivePayoutHoldRollupDesk moves adaptive payout hold rollups through their life cycle and keeps a
// journal of what it did.
type AdaptivePayoutHoldRollupDesk struct {
	Store     AdaptivePayoutHoldRollupStore
	Validator *AdaptivePayoutHoldRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptivePayoutHoldRollupDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptivePayoutHoldRollupDesk) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive payout hold rollup %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptivePayoutHoldRollupStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (a *AdaptivePayoutHoldRollupDesk) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive payout hold rollup %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptivePayoutHoldRollupStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (a *AdaptivePayoutHoldRollupDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptivePayoutHoldRollupDesk(store AdaptivePayoutHoldRollupStore, clockValue clock.Clock) *AdaptivePayoutHoldRollupDesk {
	return &AdaptivePayoutHoldRollupDesk{
		Store:     store,
		Validator: DefaultAdaptivePayoutHoldRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyAdaptivePayoutHoldRollup names the band a adaptive payout hold rollup score falls in.
func ClassifyAdaptivePayoutHoldRollup(score float64) string {
	if score < 41.0 {
		return "elevated"
	}
	if score < 54.1 {
		return "high"
	}
	if score < 67.7 {
		return "medium"
	}
	return "minimal"
}

func AdaptivePayoutHoldRollupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.69
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeAdaptivePayoutHoldRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeAdaptivePayoutHoldRollupCode puts a adaptive payout hold rollup code in its canonical APHR- form.
func NormalizeAdaptivePayoutHoldRollupCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "APHR-") {
		return clean
	}
	return fmt.Sprintf("APHR-%v", strings.ReplaceAll(clean, " ", "-"))
}
