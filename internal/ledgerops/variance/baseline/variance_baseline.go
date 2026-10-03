// Package baseline holds the variance baseline records of ledgerops's variance work, and the rules, stores,
// and calculations around them.
package baseline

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// VarianceBaselineStatus where a variance baseline is in its life cycle.
type VarianceBaselineStatus string

const (
	VarianceBaselineStatusDraft     VarianceBaselineStatus = "draft"
	VarianceBaselineStatusPending   VarianceBaselineStatus = "pending"
	VarianceBaselineStatusActive    VarianceBaselineStatus = "active"
	VarianceBaselineStatusSuspended VarianceBaselineStatus = "suspended"
	VarianceBaselineStatusClosed    VarianceBaselineStatus = "closed"
)

// VarianceBaseline is a variance baseline as the variance team keeps it.
type VarianceBaseline struct {
	Code         string
	Name         string
	ExternalRef  string
	Revision     int
	Timezone     string
	Limit        int
	ExpiresAt    int
	Margin       float64
	Archived     bool
	LeadTimeDays int
	Status       VarianceBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (v *VarianceBaseline) IsTerminal() bool {
	switch v.Status {
	case VarianceBaselineStatusClosed:
		return true
	}
	return false
}

func (v *VarianceBaseline) CanMoveTo(next VarianceBaselineStatus) bool {
	switch v.Status {
	case VarianceBaselineStatusDraft:
		switch next {
		case VarianceBaselineStatusClosed:
			return true
		}
		return false
	case VarianceBaselineStatusPending:
		return next == VarianceBaselineStatusActive || next == VarianceBaselineStatusClosed
	case VarianceBaselineStatusActive:
		return next == VarianceBaselineStatusSuspended || next == VarianceBaselineStatusClosed
	case VarianceBaselineStatusSuspended:
		switch next {
		case VarianceBaselineStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (v *VarianceBaseline) MoveTo(next VarianceBaselineStatus) error {
	if !v.CanMoveTo(next) {
		return fmt.Errorf("variance baseline %v cannot move from %v to %v", v.Code, v.Status, next)
	}
	v.Status = next
	v.ExpiresAt = int(time.Now().Unix())
	v.Revision += 1
	return nil
}

func (v *VarianceBaseline) Label() string {
	return fmt.Sprintf("%v (%v)", v.Code, v.Name)
}

func (v *VarianceBaseline) WeightedTotal() float64 {
	return math.Round(float64(v.Revision)*v.Margin*100) / 100
}

func (v *VarianceBaseline) Copy() *VarianceBaseline {
	return &VarianceBaseline{
		Code:         v.Code,
		Name:         v.Name,
		ExternalRef:  v.ExternalRef,
		Revision:     v.Revision,
		Timezone:     v.Timezone,
		Limit:        v.Limit,
		ExpiresAt:    v.ExpiresAt,
		Margin:       v.Margin,
		Archived:     v.Archived,
		LeadTimeDays: v.LeadTimeDays,
		Status:       v.Status,
	}
}

func (v *VarianceBaseline) GroupKey() string {
	return text.Normalize(v.Name)
}

// NewVarianceBaseline starts a variance baseline in status draft.
func NewVarianceBaseline(code string, name string) *VarianceBaseline {
	return &VarianceBaseline{
		Code:         code,
		Name:         name,
		ExternalRef:  "",
		Revision:     0,
		Timezone:     "",
		Limit:        0,
		ExpiresAt:    0,
		Margin:       0.0,
		Archived:     false,
		LeadTimeDays: 0,
		Status:       VarianceBaselineStatusDraft,
	}
}

// VarianceBaselineRule is a rule a variance baseline must pass. Check returns its problems, or none.
type VarianceBaselineRule interface {
	Check(item *VarianceBaseline) []string
}

type VarianceBaselineExternalRefLengthRule struct {
	MaxLength int
}

var _ VarianceBaselineRule = (*VarianceBaselineExternalRefLengthRule)(nil)

func (v *VarianceBaselineExternalRefLengthRule) Check(item *VarianceBaseline) []string {
	size := len(item.ExternalRef)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceBaselineAllowedExternalRefRule struct {
	Allowed []string
}

var _ VarianceBaselineRule = (*VarianceBaselineAllowedExternalRefRule)(nil)

func (v *VarianceBaselineAllowedExternalRefRule) Check(item *VarianceBaseline) []string {
	if len(v.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(v.Allowed, text.Normalize(item.ExternalRef)) {
		return []string{fmt.Sprintf("external ref %v is out of range", item.ExternalRef)}
	}
	return []string{}
}

type VarianceBaselineNameLengthRule struct {
	MaxLength int
}

var _ VarianceBaselineRule = (*VarianceBaselineNameLengthRule)(nil)

func (v *VarianceBaselineNameLengthRule) Check(item *VarianceBaseline) []string {
	size := len(item.Name)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

type VarianceBaselineTimezoneLengthRule struct {
	MaxLength int
}

var _ VarianceBaselineRule = (*VarianceBaselineTimezoneLengthRule)(nil)

func (v *VarianceBaselineTimezoneLengthRule) Check(item *VarianceBaseline) []string {
	size := len(item.Timezone)
	if size > v.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, v.MaxLength)}
	}
	return []string{}
}

// VarianceBaselineValidator runs every rule of a variance baseline.
type VarianceBaselineValidator struct {
	Rules []VarianceBaselineRule
}

func (v *VarianceBaselineValidator) Validate(item *VarianceBaseline) []string {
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

func (v *VarianceBaselineValidator) RequireValid(item *VarianceBaseline) error {
	problems := v.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (v *VarianceBaselineValidator) ValidateAll(items []*VarianceBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := v.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultVarianceBaselineValidator() *VarianceBaselineValidator {
	return &VarianceBaselineValidator{
		Rules: []VarianceBaselineRule{
			&VarianceBaselineExternalRefLengthRule{MaxLength: 86400},
			&VarianceBaselineAllowedExternalRefRule{Allowed: []string{"fallback", "regional", "capped"}},
			&VarianceBaselineNameLengthRule{MaxLength: 64},
			&VarianceBaselineTimezoneLengthRule{MaxLength: 120},
		},
	}
}

// VarianceBaselineStore keeps variance baselines by code.
type VarianceBaselineStore interface {
	Find(code string) (*VarianceBaseline, bool)
	Save(item *VarianceBaseline)
	Remove(code string) bool
	List() []*VarianceBaseline
}

// MemoryVarianceBaselineStore keeps records in memory, in the order they were first saved.
type MemoryVarianceBaselineStore struct {
	Items map[string]*VarianceBaseline
	Order []string
}

var _ VarianceBaselineStore = (*MemoryVarianceBaselineStore)(nil)

func (m *MemoryVarianceBaselineStore) Find(code string) (*VarianceBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryVarianceBaselineStore) Save(item *VarianceBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryVarianceBaselineStore) Remove(code string) bool {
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

func (m *MemoryVarianceBaselineStore) List() []*VarianceBaseline {
	out := []*VarianceBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryVarianceBaselineStore() VarianceBaselineStore {
	return &MemoryVarianceBaselineStore{Items: map[string]*VarianceBaseline{}, Order: []string{}}
}

// CachedVarianceBaselineStore serves reads from a short-lived cache in front of another store.
type CachedVarianceBaselineStore struct {
	Inner  VarianceBaselineStore
	Cache  *cache.TTLCache[*VarianceBaseline]
	Hits   int
	Misses int
}

var _ VarianceBaselineStore = (*CachedVarianceBaselineStore)(nil)

func (c *CachedVarianceBaselineStore) Find(code string) (*VarianceBaseline, bool) {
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

func (c *CachedVarianceBaselineStore) Save(item *VarianceBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedVarianceBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedVarianceBaselineStore) List() []*VarianceBaseline {
	return c.Inner.List()
}

func NewCachedVarianceBaselineStore(inner VarianceBaselineStore, ttl int, clockValue clock.Clock) VarianceBaselineStore {
	return &CachedVarianceBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*VarianceBaseline](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// VarianceBaselineQuery selects variance baselines. Empty fields match all.
type VarianceBaselineQuery struct {
	Name      string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (v *VarianceBaselineQuery) Matches(item *VarianceBaseline) bool {
	if v.Name != "" && text.Normalize(item.Name) != text.Normalize(v.Name) {
		return false
	}
	if item.Margin < v.MinMargin {
		return false
	}
	if len(v.Statuses) > 0 && !slices.Contains(v.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (v *VarianceBaselineQuery) Apply(items []*VarianceBaseline) []*VarianceBaseline {
	matched := collections.Filter(items, func(candidate *VarianceBaseline) bool { return v.Matches(candidate) })
	if v.Limit > 0 && len(matched) > v.Limit {
		return collections.Take(matched, v.Limit)
	}
	return matched
}

func FindVarianceBaselines(store VarianceBaselineStore, query *VarianceBaselineQuery) []*VarianceBaseline {
	return query.Apply(store.List())
}

// VarianceBaselineView how screens and exports show a variance baseline.
type VarianceBaselineView struct {
	CodeText      string
	Name          string
	ExternalRef   string
	RevisionText  string
	Timezone      string
	Limit         string
	ExpiresAtText string
	Margin        string
	Archived      string
	LeadTimeDays  string
	StatusLabel   string
}

func ToVarianceBaselineView(item *VarianceBaseline) *VarianceBaselineView {
	return &VarianceBaselineView{
		CodeText:      item.Code,
		Name:          item.Name,
		ExternalRef:   item.ExternalRef,
		RevisionText:  strconv.Itoa(item.Revision),
		Timezone:      text.Truncate(item.Timezone, 64),
		Limit:         strconv.Itoa(item.Limit),
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		Margin:        strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Archived:      fmt.Sprintf("%v", item.Archived),
		LeadTimeDays:  strconv.Itoa(item.LeadTimeDays),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToVarianceBaselineViews(items []*VarianceBaseline) []*VarianceBaselineView {
	views := []*VarianceBaselineView{}
	for _, item := range items {
		views = append(views, ToVarianceBaselineView(item))
	}
	return views
}

func SumVarianceBaselineView(view *VarianceBaselineView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedRevision) + float64(parsedLimit) + float64(parsedExpiresAt), nil
}

// VarianceBaselineWorkflow moves variance baselines through their life cycle and keeps a journal of what it
// did.
type VarianceBaselineWorkflow struct {
	Store     VarianceBaselineStore
	Validator *VarianceBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (v *VarianceBaselineWorkflow) note(message string) {
	v.Journal = append(v.Journal, fmt.Sprintf("%v %v", v.Clock.Now(), message))
}

func (v *VarianceBaselineWorkflow) Advance(code string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance baseline %v not found", code)
	}
	if err := v.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(VarianceBaselineStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (v *VarianceBaselineWorkflow) Close(code string, reason string) error {
	item, ok := v.Store.Find(code)
	if !ok {
		return fmt.Errorf("variance baseline %v not found", code)
	}
	if item.IsTerminal() {
		v.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(VarianceBaselineStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	v.Store.Save(item)
	v.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (v *VarianceBaselineWorkflow) Sweep(cutoff int) int {
	changed := 0
	for _, item := range v.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewVarianceBaselineWorkflow(store VarianceBaselineStore, clockValue clock.Clock) *VarianceBaselineWorkflow {
	return &VarianceBaselineWorkflow{
		Store:     store,
		Validator: DefaultVarianceBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyVarianceBaseline names the band a variance baseline score falls in.
func ClassifyVarianceBaseline(score float64) string {
	if score < 8.2 {
		return "minimal"
	}
	if score < 96.4 {
		return "ok"
	}
	if score < 98.0 {
		return "critical"
	}
	return "low"
}

func MergeVarianceBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
