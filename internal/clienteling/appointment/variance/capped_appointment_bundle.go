package variance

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

// CappedAppointmentBundleStatus where a capped appointment bundle is in its life cycle.
type CappedAppointmentBundleStatus string

const (
	CappedAppointmentBundleStatusProposed  CappedAppointmentBundleStatus = "proposed"
	CappedAppointmentBundleStatusApproved  CappedAppointmentBundleStatus = "approved"
	CappedAppointmentBundleStatusRejected  CappedAppointmentBundleStatus = "rejected"
	CappedAppointmentBundleStatusWithdrawn CappedAppointmentBundleStatus = "withdrawn"
)

// CappedAppointmentBundle is a capped appointment bundle as the appointment team keeps it.
type CappedAppointmentBundle struct {
	Code       string
	Label      string
	Reviewer   string
	Threshold  float64
	FloorValue float64
	StartsAt   int
	Active     bool
	Visible    bool
	Status     CappedAppointmentBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedAppointmentBundle) IsTerminal() bool {
	switch c.Status {
	case CappedAppointmentBundleStatusWithdrawn:
		return true
	}
	return false
}

func (c *CappedAppointmentBundle) CanMoveTo(next CappedAppointmentBundleStatus) bool {
	switch c.Status {
	case CappedAppointmentBundleStatusProposed:
		switch next {
		case CappedAppointmentBundleStatusApproved, CappedAppointmentBundleStatusWithdrawn:
			return true
		}
		return false
	case CappedAppointmentBundleStatusApproved:
		return next == CappedAppointmentBundleStatusWithdrawn
	case CappedAppointmentBundleStatusRejected:
		switch next {
		case CappedAppointmentBundleStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (c *CappedAppointmentBundle) MoveTo(next CappedAppointmentBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped appointment bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *CappedAppointmentBundle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CappedAppointmentBundle) EffectiveTotal() float64 {
	return math.Round(c.Threshold*float64(c.StartsAt)*100) / 100
}

func (c *CappedAppointmentBundle) Copy() *CappedAppointmentBundle {
	return &CappedAppointmentBundle{
		Code:       c.Code,
		Label:      c.Label,
		Reviewer:   c.Reviewer,
		Threshold:  c.Threshold,
		FloorValue: c.FloorValue,
		StartsAt:   c.StartsAt,
		Active:     c.Active,
		Visible:    c.Visible,
		Status:     c.Status,
	}
}

func (c *CappedAppointmentBundle) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedAppointmentBundle starts a capped appointment bundle in status proposed.
func NewCappedAppointmentBundle(code string, label string) *CappedAppointmentBundle {
	return &CappedAppointmentBundle{
		Code:       code,
		Label:      label,
		Reviewer:   "",
		Threshold:  0.0,
		FloorValue: 0.0,
		StartsAt:   0,
		Active:     false,
		Visible:    false,
		Status:     CappedAppointmentBundleStatusProposed,
	}
}

// CappedAppointmentBundleRule is a rule a capped appointment bundle must pass. Check returns its problems, or
// none.
type CappedAppointmentBundleRule interface {
	Check(item *CappedAppointmentBundle) []string
}

type CappedAppointmentBundleLabelLengthRule struct {
	MaxLength int
}

var _ CappedAppointmentBundleRule = (*CappedAppointmentBundleLabelLengthRule)(nil)

func (c *CappedAppointmentBundleLabelLengthRule) Check(item *CappedAppointmentBundle) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedAppointmentBundleStartsAtRangeRule struct {
	Min int
	Max int
}

var _ CappedAppointmentBundleRule = (*CappedAppointmentBundleStartsAtRangeRule)(nil)

func (c *CappedAppointmentBundleStartsAtRangeRule) Check(item *CappedAppointmentBundle) []string {
	value := item.StartsAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CappedAppointmentBundleReviewerLengthRule struct {
	MaxLength int
}

var _ CappedAppointmentBundleRule = (*CappedAppointmentBundleReviewerLengthRule)(nil)

func (c *CappedAppointmentBundleReviewerLengthRule) Check(item *CappedAppointmentBundle) []string {
	size := len(item.Reviewer)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("reviewer is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CappedAppointmentBundleRequiredLabelRule struct {
	Message string
}

var _ CappedAppointmentBundleRule = (*CappedAppointmentBundleRequiredLabelRule)(nil)

func (c *CappedAppointmentBundleRequiredLabelRule) Check(item *CappedAppointmentBundle) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CappedAppointmentBundleAllowedReviewerRule struct {
	Allowed []string
}

var _ CappedAppointmentBundleRule = (*CappedAppointmentBundleAllowedReviewerRule)(nil)

func (c *CappedAppointmentBundleAllowedReviewerRule) Check(item *CappedAppointmentBundle) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Reviewer)) {
		return []string{fmt.Sprintf("reviewer %v is too long", item.Reviewer)}
	}
	return []string{}
}

type CappedAppointmentBundleCodeLengthRule struct {
	MaxLength int
}

var _ CappedAppointmentBundleRule = (*CappedAppointmentBundleCodeLengthRule)(nil)

func (c *CappedAppointmentBundleCodeLengthRule) Check(item *CappedAppointmentBundle) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CappedAppointmentBundleValidator runs every rule of a capped appointment bundle.
type CappedAppointmentBundleValidator struct {
	Rules []CappedAppointmentBundleRule
}

func (c *CappedAppointmentBundleValidator) Validate(item *CappedAppointmentBundle) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CappedAppointmentBundleValidator) RequireValid(item *CappedAppointmentBundle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CappedAppointmentBundleValidator) ValidateAll(items []*CappedAppointmentBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCappedAppointmentBundleValidator() *CappedAppointmentBundleValidator {
	return &CappedAppointmentBundleValidator{
		Rules: []CappedAppointmentBundleRule{
			&CappedAppointmentBundleLabelLengthRule{MaxLength: 3600},
			&CappedAppointmentBundleStartsAtRangeRule{Min: 64, Max: 80},
			&CappedAppointmentBundleReviewerLengthRule{MaxLength: 64},
			&CappedAppointmentBundleRequiredLabelRule{Message: "capped appointment bundle needs this field"},
			&CappedAppointmentBundleAllowedReviewerRule{Allowed: []string{"strict", "capped", "manual"}},
			&CappedAppointmentBundleCodeLengthRule{MaxLength: 80},
		},
	}
}

// CappedAppointmentBundleStore keeps capped appointment bundles by code.
type CappedAppointmentBundleStore interface {
	Find(code string) (*CappedAppointmentBundle, bool)
	Save(item *CappedAppointmentBundle)
	Remove(code string) bool
	List() []*CappedAppointmentBundle
}

// MemoryCappedAppointmentBundleStore keeps records in memory, in the order they were first saved.
type MemoryCappedAppointmentBundleStore struct {
	Items map[string]*CappedAppointmentBundle
	Order []string
}

var _ CappedAppointmentBundleStore = (*MemoryCappedAppointmentBundleStore)(nil)

func (m *MemoryCappedAppointmentBundleStore) Find(code string) (*CappedAppointmentBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedAppointmentBundleStore) Save(item *CappedAppointmentBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedAppointmentBundleStore) Remove(code string) bool {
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

func (m *MemoryCappedAppointmentBundleStore) List() []*CappedAppointmentBundle {
	out := []*CappedAppointmentBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedAppointmentBundleStore() CappedAppointmentBundleStore {
	return &MemoryCappedAppointmentBundleStore{Items: map[string]*CappedAppointmentBundle{}, Order: []string{}}
}

// CachedCappedAppointmentBundleStore serves reads from a short-lived cache in front of another store.
type CachedCappedAppointmentBundleStore struct {
	Inner  CappedAppointmentBundleStore
	Cache  *cache.TTLCache[*CappedAppointmentBundle]
	Hits   int
	Misses int
}

var _ CappedAppointmentBundleStore = (*CachedCappedAppointmentBundleStore)(nil)

func (c *CachedCappedAppointmentBundleStore) Find(code string) (*CappedAppointmentBundle, bool) {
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

func (c *CachedCappedAppointmentBundleStore) Save(item *CappedAppointmentBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedAppointmentBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedAppointmentBundleStore) List() []*CappedAppointmentBundle {
	return c.Inner.List()
}

func NewCachedCappedAppointmentBundleStore(inner CappedAppointmentBundleStore, ttl int, clockValue clock.Clock) CappedAppointmentBundleStore {
	return &CachedCappedAppointmentBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedAppointmentBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedAppointmentBundleQuery selects capped appointment bundles. Empty fields match all.
type CappedAppointmentBundleQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (c *CappedAppointmentBundleQuery) Matches(item *CappedAppointmentBundle) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.FloorValue < c.MinFloorValue {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedAppointmentBundleQuery) Apply(items []*CappedAppointmentBundle) []*CappedAppointmentBundle {
	matched := collections.Filter(items, func(candidate *CappedAppointmentBundle) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedAppointmentBundles(store CappedAppointmentBundleStore, query *CappedAppointmentBundleQuery) []*CappedAppointmentBundle {
	return query.Apply(store.List())
}

// CappedAppointmentBundleView how screens and exports show a capped appointment bundle.
type CappedAppointmentBundleView struct {
	Code        string
	Label       string
	Reviewer    string
	Threshold   string
	FloorValue  string
	StartsAt    string
	ActiveText  string
	Visible     string
	StatusLabel string
}

func ToCappedAppointmentBundleView(item *CappedAppointmentBundle) *CappedAppointmentBundleView {
	return &CappedAppointmentBundleView{
		Code:        text.Truncate(item.Code, 64),
		Label:       item.Label,
		Reviewer:    item.Reviewer,
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		FloorValue:  strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StartsAt:    strconv.Itoa(item.StartsAt),
		ActiveText:  fmt.Sprintf("%v", item.Active),
		Visible:     fmt.Sprintf("%v", item.Visible),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCappedAppointmentBundleViews(items []*CappedAppointmentBundle) []*CappedAppointmentBundleView {
	views := []*CappedAppointmentBundleView{}
	for _, item := range items {
		views = append(views, ToCappedAppointmentBundleView(item))
	}
	return views
}

func SumCappedAppointmentBundleView(view *CappedAppointmentBundleView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedThreshold + parsedFloorValue + float64(parsedStartsAt), nil
}

// CappedAppointmentBundleService moves capped appointment bundles through their life cycle and keeps a
// journal of what it did.
type CappedAppointmentBundleService struct {
	Store     CappedAppointmentBundleStore
	Validator *CappedAppointmentBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CappedAppointmentBundleService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CappedAppointmentBundleService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped appointment bundle %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CappedAppointmentBundleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (c *CappedAppointmentBundleService) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("capped appointment bundle %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CappedAppointmentBundleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (c *CappedAppointmentBundleService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCappedAppointmentBundleService(store CappedAppointmentBundleStore, clockValue clock.Clock) *CappedAppointmentBundleService {
	return &CappedAppointmentBundleService{
		Store:     store,
		Validator: DefaultCappedAppointmentBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// CappedAppointmentBundleBudgetFit counts how many amounts fit in a budget of 35324.0, in order.
func CappedAppointmentBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 35324.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCappedAppointmentBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func CappedAppointmentBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
