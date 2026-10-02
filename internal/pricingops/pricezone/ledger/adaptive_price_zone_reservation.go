package ledger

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

// AdaptivePriceZoneReservationStatus where a adaptive price zone reservation is in its life cycle.
type AdaptivePriceZoneReservationStatus string

const (
	AdaptivePriceZoneReservationStatusNew     AdaptivePriceZoneReservationStatus = "new"
	AdaptivePriceZoneReservationStatusQueued  AdaptivePriceZoneReservationStatus = "queued"
	AdaptivePriceZoneReservationStatusRunning AdaptivePriceZoneReservationStatus = "running"
	AdaptivePriceZoneReservationStatusDone    AdaptivePriceZoneReservationStatus = "done"
	AdaptivePriceZoneReservationStatusFailed  AdaptivePriceZoneReservationStatus = "failed"
)

// AdaptivePriceZoneReservation is a adaptive price zone reservation. Its code is unique within a tenant.
type AdaptivePriceZoneReservation struct {
	Code       string
	Name       string
	Threshold  float64
	MarginRate float64
	FloorValue float64
	Status     AdaptivePriceZoneReservationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePriceZoneReservation) IsTerminal() bool {
	switch a.Status {
	case AdaptivePriceZoneReservationStatusFailed:
		return true
	}
	return false
}

func (a *AdaptivePriceZoneReservation) CanMoveTo(next AdaptivePriceZoneReservationStatus) bool {
	switch a.Status {
	case AdaptivePriceZoneReservationStatusNew:
		return next == AdaptivePriceZoneReservationStatusDone
	case AdaptivePriceZoneReservationStatusQueued:
		return next == AdaptivePriceZoneReservationStatusFailed
	case AdaptivePriceZoneReservationStatusRunning:
		switch next {
		case AdaptivePriceZoneReservationStatusDone:
			return true
		}
		return false
	case AdaptivePriceZoneReservationStatusDone:
		return next == AdaptivePriceZoneReservationStatusFailed
	}
	return false
}

func (a *AdaptivePriceZoneReservation) MoveTo(next AdaptivePriceZoneReservationStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive price zone reservation %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptivePriceZoneReservation) Label() string {
	return fmt.Sprintf("%v %v", "adaptive price zone reservation", a.Code)
}

func (a *AdaptivePriceZoneReservation) ProjectedVolume() float64 {
	return math.Round(a.Threshold*a.FloorValue*100) / 100
}

func (a *AdaptivePriceZoneReservation) Copy() *AdaptivePriceZoneReservation {
	return &AdaptivePriceZoneReservation{
		Code:       a.Code,
		Name:       a.Name,
		Threshold:  a.Threshold,
		MarginRate: a.MarginRate,
		FloorValue: a.FloorValue,
		Status:     a.Status,
	}
}

func (a *AdaptivePriceZoneReservation) GroupKey() string {
	return text.Normalize(a.Name)
}

// NewAdaptivePriceZoneReservation starts a adaptive price zone reservation in status new.
func NewAdaptivePriceZoneReservation(code string, name string) *AdaptivePriceZoneReservation {
	return &AdaptivePriceZoneReservation{
		Code:       code,
		Name:       name,
		Threshold:  0.0,
		MarginRate: 0.0,
		FloorValue: 0.0,
		Status:     AdaptivePriceZoneReservationStatusNew,
	}
}

// AdaptivePriceZoneReservationRule is a rule a adaptive price zone reservation must pass. Check returns its
// problems, or none.
type AdaptivePriceZoneReservationRule interface {
	Check(item *AdaptivePriceZoneReservation) []string
}

type AdaptivePriceZoneReservationRequiredNameRule struct {
	Message string
}

var _ AdaptivePriceZoneReservationRule = (*AdaptivePriceZoneReservationRequiredNameRule)(nil)

func (a *AdaptivePriceZoneReservationRequiredNameRule) Check(item *AdaptivePriceZoneReservation) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePriceZoneReservationRequiredCodeRule struct {
	Message string
}

var _ AdaptivePriceZoneReservationRule = (*AdaptivePriceZoneReservationRequiredCodeRule)(nil)

func (a *AdaptivePriceZoneReservationRequiredCodeRule) Check(item *AdaptivePriceZoneReservation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePriceZoneReservationCodeLengthRule struct {
	MaxLength int
}

var _ AdaptivePriceZoneReservationRule = (*AdaptivePriceZoneReservationCodeLengthRule)(nil)

func (a *AdaptivePriceZoneReservationCodeLengthRule) Check(item *AdaptivePriceZoneReservation) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePriceZoneReservationNameLengthRule struct {
	MaxLength int
}

var _ AdaptivePriceZoneReservationRule = (*AdaptivePriceZoneReservationNameLengthRule)(nil)

func (a *AdaptivePriceZoneReservationNameLengthRule) Check(item *AdaptivePriceZoneReservation) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptivePriceZoneReservationAllowedCodeRule struct {
	Allowed []string
}

var _ AdaptivePriceZoneReservationRule = (*AdaptivePriceZoneReservationAllowedCodeRule)(nil)

func (a *AdaptivePriceZoneReservationAllowedCodeRule) Check(item *AdaptivePriceZoneReservation) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

type AdaptivePriceZoneReservationCodePrefixRule struct {
	Prefix string
}

var _ AdaptivePriceZoneReservationRule = (*AdaptivePriceZoneReservationCodePrefixRule)(nil)

func (a *AdaptivePriceZoneReservationCodePrefixRule) Check(item *AdaptivePriceZoneReservation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AdaptivePriceZoneReservationValidator runs every rule of a adaptive price zone reservation.
type AdaptivePriceZoneReservationValidator struct {
	Rules []AdaptivePriceZoneReservationRule
}

func (a *AdaptivePriceZoneReservationValidator) Validate(item *AdaptivePriceZoneReservation) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptivePriceZoneReservationValidator) RequireValid(item *AdaptivePriceZoneReservation) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptivePriceZoneReservationValidator) ValidateAll(items []*AdaptivePriceZoneReservation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptivePriceZoneReservationValidator() *AdaptivePriceZoneReservationValidator {
	return &AdaptivePriceZoneReservationValidator{
		Rules: []AdaptivePriceZoneReservationRule{
			&AdaptivePriceZoneReservationRequiredNameRule{
				Message: "adaptive price zone reservation needs an entry",
			},
			&AdaptivePriceZoneReservationRequiredCodeRule{
				Message: "adaptive price zone reservation needs a value",
			},
			&AdaptivePriceZoneReservationCodeLengthRule{MaxLength: 80},
			&AdaptivePriceZoneReservationNameLengthRule{MaxLength: 16},
			&AdaptivePriceZoneReservationAllowedCodeRule{Allowed: []string{"strict"}},
			&AdaptivePriceZoneReservationCodePrefixRule{Prefix: "Q"},
		},
	}
}

// AdaptivePriceZoneReservationStore keeps adaptive price zone reservations by code.
type AdaptivePriceZoneReservationStore interface {
	Find(code string) (*AdaptivePriceZoneReservation, bool)
	Save(item *AdaptivePriceZoneReservation)
	Remove(code string) bool
	List() []*AdaptivePriceZoneReservation
}

// MemoryAdaptivePriceZoneReservationStore keeps records in memory, in the order they were first saved.
type MemoryAdaptivePriceZoneReservationStore struct {
	Items map[string]*AdaptivePriceZoneReservation
	Order []string
}

var _ AdaptivePriceZoneReservationStore = (*MemoryAdaptivePriceZoneReservationStore)(nil)

func (m *MemoryAdaptivePriceZoneReservationStore) Find(code string) (*AdaptivePriceZoneReservation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptivePriceZoneReservationStore) Save(item *AdaptivePriceZoneReservation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptivePriceZoneReservationStore) Remove(code string) bool {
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

func (m *MemoryAdaptivePriceZoneReservationStore) List() []*AdaptivePriceZoneReservation {
	out := []*AdaptivePriceZoneReservation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptivePriceZoneReservationStore() AdaptivePriceZoneReservationStore {
	return &MemoryAdaptivePriceZoneReservationStore{
		Items: map[string]*AdaptivePriceZoneReservation{},
		Order: []string{},
	}
}

// CachedAdaptivePriceZoneReservationStore serves reads from a short-lived cache in front of another store.
type CachedAdaptivePriceZoneReservationStore struct {
	Inner  AdaptivePriceZoneReservationStore
	Cache  *cache.TTLCache[*AdaptivePriceZoneReservation]
	Hits   int
	Misses int
}

var _ AdaptivePriceZoneReservationStore = (*CachedAdaptivePriceZoneReservationStore)(nil)

func (c *CachedAdaptivePriceZoneReservationStore) Find(code string) (*AdaptivePriceZoneReservation, bool) {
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

func (c *CachedAdaptivePriceZoneReservationStore) Save(item *AdaptivePriceZoneReservation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptivePriceZoneReservationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptivePriceZoneReservationStore) List() []*AdaptivePriceZoneReservation {
	return c.Inner.List()
}

func NewCachedAdaptivePriceZoneReservationStore(inner AdaptivePriceZoneReservationStore, ttl int, clockValue clock.Clock) AdaptivePriceZoneReservationStore {
	return &CachedAdaptivePriceZoneReservationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptivePriceZoneReservation](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptivePriceZoneReservationQuery selects adaptive price zone reservations. Empty fields match all.
type AdaptivePriceZoneReservationQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (a *AdaptivePriceZoneReservationQuery) Matches(item *AdaptivePriceZoneReservation) bool {
	if a.Name != "" && text.Normalize(item.Name) != text.Normalize(a.Name) {
		return false
	}
	if item.FloorValue < a.MinFloorValue {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptivePriceZoneReservationQuery) Apply(items []*AdaptivePriceZoneReservation) []*AdaptivePriceZoneReservation {
	matched := collections.Filter(items, func(candidate *AdaptivePriceZoneReservation) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptivePriceZoneReservations(store AdaptivePriceZoneReservationStore, query *AdaptivePriceZoneReservationQuery) []*AdaptivePriceZoneReservation {
	return query.Apply(store.List())
}

// AdaptivePriceZoneReservationView how screens and exports show a adaptive price zone reservation.
type AdaptivePriceZoneReservationView struct {
	Code          string
	NameText      string
	ThresholdText string
	MarginRate    string
	FloorValue    string
	StatusLabel   string
}

func ToAdaptivePriceZoneReservationView(item *AdaptivePriceZoneReservation) *AdaptivePriceZoneReservationView {
	return &AdaptivePriceZoneReservationView{
		Code:          item.Code,
		NameText:      item.Name,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		MarginRate:    strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		FloorValue:    strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptivePriceZoneReservationViews(items []*AdaptivePriceZoneReservation) []*AdaptivePriceZoneReservationView {
	views := []*AdaptivePriceZoneReservationView{}
	for _, item := range items {
		views = append(views, ToAdaptivePriceZoneReservationView(item))
	}
	return views
}

func SumAdaptivePriceZoneReservationView(view *AdaptivePriceZoneReservationView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedMarginRate, err := strconv.ParseFloat(view.MarginRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin rate: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return parsedThreshold + parsedMarginRate + parsedFloorValue, nil
}

// AdaptivePriceZoneReservationManager moves adaptive price zone reservations through their life cycle and
// keeps a journal of what it did.
type AdaptivePriceZoneReservationManager struct {
	Store     AdaptivePriceZoneReservationStore
	Validator *AdaptivePriceZoneReservationValidator
	Clock     clock.Clock
	Journal   []string
}

func (a *AdaptivePriceZoneReservationManager) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptivePriceZoneReservationManager) Start(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive price zone reservation %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptivePriceZoneReservationStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (a *AdaptivePriceZoneReservationManager) Finish(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive price zone reservation %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptivePriceZoneReservationStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (a *AdaptivePriceZoneReservationManager) Sweep(cutoff int) int {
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

func NewAdaptivePriceZoneReservationManager(store AdaptivePriceZoneReservationStore, clockValue clock.Clock) *AdaptivePriceZoneReservationManager {
	return &AdaptivePriceZoneReservationManager{
		Store:     store,
		Validator: DefaultAdaptivePriceZoneReservationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeAdaptivePriceZoneReservationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeAdaptivePriceZoneReservation runs the default retry policy against a probe that succeeds late.
func ProbeAdaptivePriceZoneReservation() int {
	policy := retry.DefaultPolicy("adaptive-price-zone-reservation")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func AdaptivePriceZoneReservationSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func AdaptivePriceZoneReservationBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
