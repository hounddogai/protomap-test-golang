// Package basketadjustment holds the regional basket adjustment records of insights's basket work, and the
// rules, stores, and calculations around them.
package basketadjustment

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

// RegionalBasketAdjustmentStatus where a regional basket adjustment is in its life cycle.
type RegionalBasketAdjustmentStatus string

const (
	RegionalBasketAdjustmentStatusNew     RegionalBasketAdjustmentStatus = "new"
	RegionalBasketAdjustmentStatusQueued  RegionalBasketAdjustmentStatus = "queued"
	RegionalBasketAdjustmentStatusRunning RegionalBasketAdjustmentStatus = "running"
	RegionalBasketAdjustmentStatusDone    RegionalBasketAdjustmentStatus = "done"
	RegionalBasketAdjustmentStatusFailed  RegionalBasketAdjustmentStatus = "failed"
)

// RegionalBasketAdjustment is a regional basket adjustment as the basket team keeps it.
type RegionalBasketAdjustment struct {
	Code        string
	Label       string
	WindowDays  int
	Pinned      bool
	PackSize    int
	ExternalRef string
	Status      RegionalBasketAdjustmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalBasketAdjustment) IsTerminal() bool {
	switch r.Status {
	case RegionalBasketAdjustmentStatusFailed:
		return true
	}
	return false
}

func (r *RegionalBasketAdjustment) CanMoveTo(next RegionalBasketAdjustmentStatus) bool {
	switch r.Status {
	case RegionalBasketAdjustmentStatusNew:
		switch next {
		case RegionalBasketAdjustmentStatusFailed:
			return true
		}
		return false
	case RegionalBasketAdjustmentStatusQueued:
		return next == RegionalBasketAdjustmentStatusRunning
	case RegionalBasketAdjustmentStatusRunning:
		return next == RegionalBasketAdjustmentStatusDone || next == RegionalBasketAdjustmentStatusFailed
	case RegionalBasketAdjustmentStatusDone:
		switch next {
		case RegionalBasketAdjustmentStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalBasketAdjustment) MoveTo(next RegionalBasketAdjustmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional basket adjustment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalBasketAdjustment) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RegionalBasketAdjustment) WeightedExposure() float64 {
	return math.Round(float64(r.PackSize)*float64(r.WindowDays)*100) / 100
}

func (r *RegionalBasketAdjustment) Copy() *RegionalBasketAdjustment {
	return &RegionalBasketAdjustment{
		Code:        r.Code,
		Label:       r.Label,
		WindowDays:  r.WindowDays,
		Pinned:      r.Pinned,
		PackSize:    r.PackSize,
		ExternalRef: r.ExternalRef,
		Status:      r.Status,
	}
}

func (r *RegionalBasketAdjustment) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalBasketAdjustment starts a regional basket adjustment in status new.
func NewRegionalBasketAdjustment(code string, label string) *RegionalBasketAdjustment {
	return &RegionalBasketAdjustment{
		Code:        code,
		Label:       label,
		WindowDays:  0,
		Pinned:      false,
		PackSize:    0,
		ExternalRef: "",
		Status:      RegionalBasketAdjustmentStatusNew,
	}
}

// RegionalBasketAdjustmentRule is a rule a regional basket adjustment must pass. Check returns its problems,
// or none.
type RegionalBasketAdjustmentRule interface {
	Check(item *RegionalBasketAdjustment) []string
}

type RegionalBasketAdjustmentPinnedGuardRule struct {
	Limit int
}

var _ RegionalBasketAdjustmentRule = (*RegionalBasketAdjustmentPinnedGuardRule)(nil)

func (r *RegionalBasketAdjustmentPinnedGuardRule) Check(item *RegionalBasketAdjustment) []string {
	if item.Pinned && item.WindowDays > r.Limit {
		return []string{fmt.Sprintf("window days %v exceeds %v while pinned", item.WindowDays, r.Limit)}
	}
	return []string{}
}

type RegionalBasketAdjustmentCodePrefixRule struct {
	Prefix string
}

var _ RegionalBasketAdjustmentRule = (*RegionalBasketAdjustmentCodePrefixRule)(nil)

func (r *RegionalBasketAdjustmentCodePrefixRule) Check(item *RegionalBasketAdjustment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RegionalBasketAdjustmentWindowDaysRangeRule struct {
	Min int
	Max int
}

var _ RegionalBasketAdjustmentRule = (*RegionalBasketAdjustmentWindowDaysRangeRule)(nil)

func (r *RegionalBasketAdjustmentWindowDaysRangeRule) Check(item *RegionalBasketAdjustment) []string {
	value := item.WindowDays
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("window days %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RegionalBasketAdjustmentExternalRefLengthRule struct {
	MaxLength int
}

var _ RegionalBasketAdjustmentRule = (*RegionalBasketAdjustmentExternalRefLengthRule)(nil)

func (r *RegionalBasketAdjustmentExternalRefLengthRule) Check(item *RegionalBasketAdjustment) []string {
	size := len(item.ExternalRef)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalBasketAdjustmentAllowedExternalRefRule struct {
	Allowed []string
}

var _ RegionalBasketAdjustmentRule = (*RegionalBasketAdjustmentAllowedExternalRefRule)(nil)

func (r *RegionalBasketAdjustmentAllowedExternalRefRule) Check(item *RegionalBasketAdjustment) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is too long", item.ExternalRef)}
	}
	return []string{}
}

type RegionalBasketAdjustmentLabelLengthRule struct {
	MaxLength int
}

var _ RegionalBasketAdjustmentRule = (*RegionalBasketAdjustmentLabelLengthRule)(nil)

func (r *RegionalBasketAdjustmentLabelLengthRule) Check(item *RegionalBasketAdjustment) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RegionalBasketAdjustmentValidator runs every rule of a regional basket adjustment.
type RegionalBasketAdjustmentValidator struct {
	Rules []RegionalBasketAdjustmentRule
}

func (r *RegionalBasketAdjustmentValidator) Validate(item *RegionalBasketAdjustment) []string {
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

func (r *RegionalBasketAdjustmentValidator) RequireValid(item *RegionalBasketAdjustment) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalBasketAdjustmentValidator) ValidateAll(items []*RegionalBasketAdjustment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalBasketAdjustmentValidator() *RegionalBasketAdjustmentValidator {
	return &RegionalBasketAdjustmentValidator{
		Rules: []RegionalBasketAdjustmentRule{
			&RegionalBasketAdjustmentPinnedGuardRule{Limit: 16},
			&RegionalBasketAdjustmentCodePrefixRule{Prefix: "OPS"},
			&RegionalBasketAdjustmentWindowDaysRangeRule{Min: 255, Max: 3600},
			&RegionalBasketAdjustmentExternalRefLengthRule{MaxLength: 32},
			&RegionalBasketAdjustmentAllowedExternalRefRule{Allowed: []string{"strict", "default"}},
			&RegionalBasketAdjustmentLabelLengthRule{MaxLength: 3600},
		},
	}
}

// RegionalBasketAdjustmentStore keeps regional basket adjustments by code.
type RegionalBasketAdjustmentStore interface {
	Find(code string) (*RegionalBasketAdjustment, bool)
	Save(item *RegionalBasketAdjustment)
	Remove(code string) bool
	List() []*RegionalBasketAdjustment
}

// MemoryRegionalBasketAdjustmentStore keeps records in memory, in the order they were first saved.
type MemoryRegionalBasketAdjustmentStore struct {
	Items map[string]*RegionalBasketAdjustment
	Order []string
}

var _ RegionalBasketAdjustmentStore = (*MemoryRegionalBasketAdjustmentStore)(nil)

func (m *MemoryRegionalBasketAdjustmentStore) Find(code string) (*RegionalBasketAdjustment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalBasketAdjustmentStore) Save(item *RegionalBasketAdjustment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalBasketAdjustmentStore) Remove(code string) bool {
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

func (m *MemoryRegionalBasketAdjustmentStore) List() []*RegionalBasketAdjustment {
	out := []*RegionalBasketAdjustment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalBasketAdjustmentStore() RegionalBasketAdjustmentStore {
	return &MemoryRegionalBasketAdjustmentStore{
		Items: map[string]*RegionalBasketAdjustment{},
		Order: []string{},
	}
}

// CachedRegionalBasketAdjustmentStore serves reads from a short-lived cache in front of another store.
type CachedRegionalBasketAdjustmentStore struct {
	Inner  RegionalBasketAdjustmentStore
	Cache  *cache.TTLCache[*RegionalBasketAdjustment]
	Hits   int
	Misses int
}

var _ RegionalBasketAdjustmentStore = (*CachedRegionalBasketAdjustmentStore)(nil)

func (c *CachedRegionalBasketAdjustmentStore) Find(code string) (*RegionalBasketAdjustment, bool) {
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

func (c *CachedRegionalBasketAdjustmentStore) Save(item *RegionalBasketAdjustment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalBasketAdjustmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalBasketAdjustmentStore) List() []*RegionalBasketAdjustment {
	return c.Inner.List()
}

func NewCachedRegionalBasketAdjustmentStore(inner RegionalBasketAdjustmentStore, ttl int, clockValue clock.Clock) RegionalBasketAdjustmentStore {
	return &CachedRegionalBasketAdjustmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalBasketAdjustment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalBasketAdjustmentQuery selects regional basket adjustments. Empty fields match all.
type RegionalBasketAdjustmentQuery struct {
	Label       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RegionalBasketAdjustmentQuery) Matches(item *RegionalBasketAdjustment) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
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

func (r *RegionalBasketAdjustmentQuery) Apply(items []*RegionalBasketAdjustment) []*RegionalBasketAdjustment {
	matched := collections.Filter(items, func(candidate *RegionalBasketAdjustment) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalBasketAdjustments(store RegionalBasketAdjustmentStore, query *RegionalBasketAdjustmentQuery) []*RegionalBasketAdjustment {
	return query.Apply(store.List())
}

// RegionalBasketAdjustmentView how screens and exports show a regional basket adjustment.
type RegionalBasketAdjustmentView struct {
	CodeText       string
	Label          string
	WindowDaysText string
	Pinned         string
	PackSize       string
	ExternalRef    string
	StatusLabel    string
}

func ToRegionalBasketAdjustmentView(item *RegionalBasketAdjustment) *RegionalBasketAdjustmentView {
	return &RegionalBasketAdjustmentView{
		CodeText:       item.Code,
		Label:          text.Truncate(item.Label, 120),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		Pinned:         fmt.Sprintf("%v", item.Pinned),
		PackSize:       strconv.Itoa(item.PackSize),
		ExternalRef:    text.Truncate(item.ExternalRef, 40),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToRegionalBasketAdjustmentViews(items []*RegionalBasketAdjustment) []*RegionalBasketAdjustmentView {
	views := []*RegionalBasketAdjustmentView{}
	for _, item := range items {
		views = append(views, ToRegionalBasketAdjustmentView(item))
	}
	return views
}

func SumRegionalBasketAdjustmentView(view *RegionalBasketAdjustmentView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedPackSize), nil
}

// RegionalBasketAdjustmentWorkflow moves regional basket adjustments through their life cycle and keeps a
// journal of what it did.
type RegionalBasketAdjustmentWorkflow struct {
	Store     RegionalBasketAdjustmentStore
	Validator *RegionalBasketAdjustmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalBasketAdjustmentWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalBasketAdjustmentWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional basket adjustment %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalBasketAdjustmentStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RegionalBasketAdjustmentWorkflow) Complete(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional basket adjustment %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalBasketAdjustmentStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RegionalBasketAdjustmentWorkflow) ReviewStale(cutoff int) int {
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

func NewRegionalBasketAdjustmentWorkflow(store RegionalBasketAdjustmentStore, clockValue clock.Clock) *RegionalBasketAdjustmentWorkflow {
	return &RegionalBasketAdjustmentWorkflow{
		Store:     store,
		Validator: DefaultRegionalBasketAdjustmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func RegionalBasketAdjustmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

// RegionalBasketAdjustmentBudgetFit counts how many amounts fit in a budget of 97868.0, in order.
func RegionalBasketAdjustmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 97868.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func RegionalBasketAdjustmentBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
