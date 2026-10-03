// Package template holds the facing template records of assortment's facing work, and the rules, stores, and
// calculations around them.
package template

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingTemplateStatus where a facing template is in its life cycle.
type FacingTemplateStatus string

const (
	FacingTemplateStatusPlanned    FacingTemplateStatus = "planned"
	FacingTemplateStatusScheduled  FacingTemplateStatus = "scheduled"
	FacingTemplateStatusInProgress FacingTemplateStatus = "in_progress"
	FacingTemplateStatusCompleted  FacingTemplateStatus = "completed"
	FacingTemplateStatusCancelled  FacingTemplateStatus = "cancelled"
)

// FacingTemplate is a facing template. Its code is unique within a tenant.
type FacingTemplate struct {
	Code      string
	Label     string
	ExpiresAt int
	Reviewer  string
	Notes     string
	Ceiling   float64
	ShelfCode string
	Status    FacingTemplateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingTemplate) IsTerminal() bool {
	switch f.Status {
	case FacingTemplateStatusCancelled:
		return true
	}
	return false
}

func (f *FacingTemplate) CanMoveTo(next FacingTemplateStatus) bool {
	switch f.Status {
	case FacingTemplateStatusPlanned:
		return next == FacingTemplateStatusScheduled || next == FacingTemplateStatusCancelled
	case FacingTemplateStatusScheduled:
		switch next {
		case FacingTemplateStatusCompleted, FacingTemplateStatusCancelled:
			return true
		}
		return false
	case FacingTemplateStatusInProgress:
		return next == FacingTemplateStatusCompleted || next == FacingTemplateStatusCancelled
	case FacingTemplateStatusCompleted:
		return next == FacingTemplateStatusCancelled
	}
	return false
}

func (f *FacingTemplate) MoveTo(next FacingTemplateStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing template %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FacingTemplate) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Label)
}

func (f *FacingTemplate) WeightedTotal() float64 {
	return math.Round((float64(f.ExpiresAt)+f.Ceiling)*100) / 100
}

func (f *FacingTemplate) Copy() *FacingTemplate {
	return &FacingTemplate{
		Code:      f.Code,
		Label:     f.Label,
		ExpiresAt: f.ExpiresAt,
		Reviewer:  f.Reviewer,
		Notes:     f.Notes,
		Ceiling:   f.Ceiling,
		ShelfCode: f.ShelfCode,
		Status:    f.Status,
	}
}

func (f *FacingTemplate) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFacingTemplate starts a facing template in status planned.
func NewFacingTemplate(code string, label string) *FacingTemplate {
	return &FacingTemplate{
		Code:      code,
		Label:     label,
		ExpiresAt: 0,
		Reviewer:  "",
		Notes:     "",
		Ceiling:   0.0,
		ShelfCode: "",
		Status:    FacingTemplateStatusPlanned,
	}
}

// FacingTemplateRule is a rule a facing template must pass. Check returns its problems, or none.
type FacingTemplateRule interface {
	Check(item *FacingTemplate) []string
}

type FacingTemplateRequiredNotesRule struct {
	Message string
}

var _ FacingTemplateRule = (*FacingTemplateRequiredNotesRule)(nil)

func (f *FacingTemplateRequiredNotesRule) Check(item *FacingTemplate) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingTemplateAllowedCodeRule struct {
	Allowed []string
}

var _ FacingTemplateRule = (*FacingTemplateAllowedCodeRule)(nil)

func (f *FacingTemplateAllowedCodeRule) Check(item *FacingTemplate) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is inconsistent", item.Code)}
	}
	return []string{}
}

type FacingTemplateLabelLengthRule struct {
	MaxLength int
}

var _ FacingTemplateRule = (*FacingTemplateLabelLengthRule)(nil)

func (f *FacingTemplateLabelLengthRule) Check(item *FacingTemplate) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FacingTemplateValidator runs every rule of a facing template.
type FacingTemplateValidator struct {
	Rules []FacingTemplateRule
}

func (f *FacingTemplateValidator) Validate(item *FacingTemplate) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingTemplateValidator) RequireValid(item *FacingTemplate) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingTemplateValidator) ValidateAll(items []*FacingTemplate) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingTemplateValidator() *FacingTemplateValidator {
	return &FacingTemplateValidator{
		Rules: []FacingTemplateRule{
			&FacingTemplateRequiredNotesRule{Message: "facing template needs a value"},
			&FacingTemplateAllowedCodeRule{Allowed: []string{"scheduled", "regional"}},
			&FacingTemplateLabelLengthRule{MaxLength: 255},
		},
	}
}

// FacingTemplateStore keeps facing templates by code.
type FacingTemplateStore interface {
	Find(code string) (*FacingTemplate, bool)
	Save(item *FacingTemplate)
	Remove(code string) bool
	List() []*FacingTemplate
}

// MemoryFacingTemplateStore keeps records in memory, in the order they were first saved.
type MemoryFacingTemplateStore struct {
	Items map[string]*FacingTemplate
	Order []string
}

var _ FacingTemplateStore = (*MemoryFacingTemplateStore)(nil)

func (m *MemoryFacingTemplateStore) Find(code string) (*FacingTemplate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingTemplateStore) Save(item *FacingTemplate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingTemplateStore) Remove(code string) bool {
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

func (m *MemoryFacingTemplateStore) List() []*FacingTemplate {
	out := []*FacingTemplate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingTemplateStore() FacingTemplateStore {
	return &MemoryFacingTemplateStore{Items: map[string]*FacingTemplate{}, Order: []string{}}
}

// CachedFacingTemplateStore serves reads from a short-lived cache in front of another store.
type CachedFacingTemplateStore struct {
	Inner  FacingTemplateStore
	Cache  *cache.TTLCache[*FacingTemplate]
	Hits   int
	Misses int
}

var _ FacingTemplateStore = (*CachedFacingTemplateStore)(nil)

func (c *CachedFacingTemplateStore) Find(code string) (*FacingTemplate, bool) {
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

func (c *CachedFacingTemplateStore) Save(item *FacingTemplate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingTemplateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingTemplateStore) List() []*FacingTemplate {
	return c.Inner.List()
}

func NewCachedFacingTemplateStore(inner FacingTemplateStore, ttl int, clockValue clock.Clock) FacingTemplateStore {
	return &CachedFacingTemplateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingTemplate](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingTemplateQuery selects facing templates. Empty fields match all.
type FacingTemplateQuery struct {
	Label      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (f *FacingTemplateQuery) Matches(item *FacingTemplate) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Ceiling < f.MinCeiling {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingTemplateQuery) Apply(items []*FacingTemplate) []*FacingTemplate {
	matched := collections.Filter(items, func(candidate *FacingTemplate) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingTemplates(store FacingTemplateStore, query *FacingTemplateQuery) []*FacingTemplate {
	return query.Apply(store.List())
}

// FacingTemplateView how screens and exports show a facing template.
type FacingTemplateView struct {
	Code        string
	Label       string
	ExpiresAt   string
	Reviewer    string
	NotesText   string
	Ceiling     string
	ShelfCode   string
	StatusLabel string
}

func ToFacingTemplateView(item *FacingTemplate) *FacingTemplateView {
	return &FacingTemplateView{
		Code:        item.Code,
		Label:       item.Label,
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Reviewer:    item.Reviewer,
		NotesText:   item.Notes,
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		ShelfCode:   item.ShelfCode,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFacingTemplateViews(items []*FacingTemplate) []*FacingTemplateView {
	views := []*FacingTemplateView{}
	for _, item := range items {
		views = append(views, ToFacingTemplateView(item))
	}
	return views
}

func SumFacingTemplateView(view *FacingTemplateView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	return float64(parsedExpiresAt) + parsedCeiling, nil
}

// FacingTemplateManager moves facing templates through their life cycle and keeps a journal of what it did.
type FacingTemplateManager struct {
	Store     FacingTemplateStore
	Validator *FacingTemplateValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FacingTemplateManager) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingTemplateManager) Open(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing template %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingTemplateStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (f *FacingTemplateManager) Retire(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing template %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingTemplateStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (f *FacingTemplateManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingTemplateManager(store FacingTemplateStore, clockValue clock.Clock) *FacingTemplateManager {
	return &FacingTemplateManager{
		Store:     store,
		Validator: DefaultFacingTemplateValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func FacingTemplateSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeFacingTemplate runs the default retry policy against a probe that succeeds late.
func ProbeFacingTemplate() int {
	policy := retry.DefaultPolicy("facing-template")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
