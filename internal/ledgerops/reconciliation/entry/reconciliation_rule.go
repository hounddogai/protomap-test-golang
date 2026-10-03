package entry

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

// ReconciliationRuleStatus where a reconciliation rule is in its life cycle.
type ReconciliationRuleStatus string

const (
	ReconciliationRuleStatusDraft     ReconciliationRuleStatus = "draft"
	ReconciliationRuleStatusPending   ReconciliationRuleStatus = "pending"
	ReconciliationRuleStatusActive    ReconciliationRuleStatus = "active"
	ReconciliationRuleStatusSuspended ReconciliationRuleStatus = "suspended"
	ReconciliationRuleStatusClosed    ReconciliationRuleStatus = "closed"
)

// ReconciliationRule is a reconciliation rule. Its code is unique within a tenant.
type ReconciliationRule struct {
	Code      string
	Name      string
	Score     float64
	Approved  bool
	GraceDays int
	Checksum  string
	BatchSize int
	Archived  bool
	Status    ReconciliationRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationRule) IsTerminal() bool {
	switch r.Status {
	case ReconciliationRuleStatusClosed:
		return true
	}
	return false
}

func (r *ReconciliationRule) CanMoveTo(next ReconciliationRuleStatus) bool {
	switch r.Status {
	case ReconciliationRuleStatusDraft:
		switch next {
		case ReconciliationRuleStatusSuspended, ReconciliationRuleStatusClosed:
			return true
		}
		return false
	case ReconciliationRuleStatusPending:
		return next == ReconciliationRuleStatusClosed
	case ReconciliationRuleStatusActive:
		return next == ReconciliationRuleStatusClosed
	case ReconciliationRuleStatusSuspended:
		return next == ReconciliationRuleStatusClosed
	}
	return false
}

func (r *ReconciliationRule) MoveTo(next ReconciliationRuleStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation rule %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *ReconciliationRule) Label() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Name)
}

func (r *ReconciliationRule) AdjustedLoad() float64 {
	return math.Round((float64(r.BatchSize)+r.Score)*100) / 100
}

func (r *ReconciliationRule) Copy() *ReconciliationRule {
	return &ReconciliationRule{
		Code:      r.Code,
		Name:      r.Name,
		Score:     r.Score,
		Approved:  r.Approved,
		GraceDays: r.GraceDays,
		Checksum:  r.Checksum,
		BatchSize: r.BatchSize,
		Archived:  r.Archived,
		Status:    r.Status,
	}
}

func (r *ReconciliationRule) GroupKey() string {
	return text.Normalize(r.Name)
}

// NewReconciliationRule starts a reconciliation rule in status draft.
func NewReconciliationRule(code string, name string) *ReconciliationRule {
	return &ReconciliationRule{
		Code:      code,
		Name:      name,
		Score:     0.0,
		Approved:  false,
		GraceDays: 0,
		Checksum:  "",
		BatchSize: 0,
		Archived:  false,
		Status:    ReconciliationRuleStatusDraft,
	}
}

// ReconciliationRuleRule is a rule a reconciliation rule must pass. Check returns its problems, or none.
type ReconciliationRuleRule interface {
	Check(item *ReconciliationRule) []string
}

type ReconciliationRuleCodeLengthRule struct {
	MaxLength int
}

var _ ReconciliationRuleRule = (*ReconciliationRuleCodeLengthRule)(nil)

func (r *ReconciliationRuleCodeLengthRule) Check(item *ReconciliationRule) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationRuleRequiredCodeRule struct {
	Message string
}

var _ ReconciliationRuleRule = (*ReconciliationRuleRequiredCodeRule)(nil)

func (r *ReconciliationRuleRequiredCodeRule) Check(item *ReconciliationRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type ReconciliationRuleNameLengthRule struct {
	MaxLength int
}

var _ ReconciliationRuleRule = (*ReconciliationRuleNameLengthRule)(nil)

func (r *ReconciliationRuleNameLengthRule) Check(item *ReconciliationRule) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type ReconciliationRuleApprovedGuardRule struct {
	Limit float64
}

var _ ReconciliationRuleRule = (*ReconciliationRuleApprovedGuardRule)(nil)

func (r *ReconciliationRuleApprovedGuardRule) Check(item *ReconciliationRule) []string {
	if item.Approved && item.Score > r.Limit {
		return []string{fmt.Sprintf("score %v exceeds %v while approved", item.Score, r.Limit)}
	}
	return []string{}
}

// ReconciliationRuleValidator runs every rule of a reconciliation rule.
type ReconciliationRuleValidator struct {
	Rules []ReconciliationRuleRule
}

func (r *ReconciliationRuleValidator) Validate(item *ReconciliationRule) []string {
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

func (r *ReconciliationRuleValidator) RequireValid(item *ReconciliationRule) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *ReconciliationRuleValidator) ValidateAll(items []*ReconciliationRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultReconciliationRuleValidator() *ReconciliationRuleValidator {
	return &ReconciliationRuleValidator{
		Rules: []ReconciliationRuleRule{
			&ReconciliationRuleCodeLengthRule{MaxLength: 120},
			&ReconciliationRuleRequiredCodeRule{Message: "reconciliation rule needs an entry"},
			&ReconciliationRuleNameLengthRule{MaxLength: 16},
			&ReconciliationRuleApprovedGuardRule{Limit: 8.1},
		},
	}
}

// ReconciliationRuleStore keeps reconciliation rules by code.
type ReconciliationRuleStore interface {
	Find(code string) (*ReconciliationRule, bool)
	Save(item *ReconciliationRule)
	Remove(code string) bool
	List() []*ReconciliationRule
}

// MemoryReconciliationRuleStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationRuleStore struct {
	Items map[string]*ReconciliationRule
	Order []string
}

var _ ReconciliationRuleStore = (*MemoryReconciliationRuleStore)(nil)

func (m *MemoryReconciliationRuleStore) Find(code string) (*ReconciliationRule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationRuleStore) Save(item *ReconciliationRule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationRuleStore) Remove(code string) bool {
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

func (m *MemoryReconciliationRuleStore) List() []*ReconciliationRule {
	out := []*ReconciliationRule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationRuleStore() ReconciliationRuleStore {
	return &MemoryReconciliationRuleStore{Items: map[string]*ReconciliationRule{}, Order: []string{}}
}

// CachedReconciliationRuleStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationRuleStore struct {
	Inner  ReconciliationRuleStore
	Cache  *cache.TTLCache[*ReconciliationRule]
	Hits   int
	Misses int
}

var _ ReconciliationRuleStore = (*CachedReconciliationRuleStore)(nil)

func (c *CachedReconciliationRuleStore) Find(code string) (*ReconciliationRule, bool) {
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

func (c *CachedReconciliationRuleStore) Save(item *ReconciliationRule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationRuleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationRuleStore) List() []*ReconciliationRule {
	return c.Inner.List()
}

func NewCachedReconciliationRuleStore(inner ReconciliationRuleStore, ttl int, clockValue clock.Clock) ReconciliationRuleStore {
	return &CachedReconciliationRuleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationRule](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationRuleQuery selects reconciliation rules. Empty fields match all.
type ReconciliationRuleQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (r *ReconciliationRuleQuery) Matches(item *ReconciliationRule) bool {
	if r.Name != "" && text.Normalize(item.Name) != text.Normalize(r.Name) {
		return false
	}
	if item.BatchSize < r.MinBatchSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationRuleQuery) Apply(items []*ReconciliationRule) []*ReconciliationRule {
	matched := collections.Filter(items, func(candidate *ReconciliationRule) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationRules(store ReconciliationRuleStore, query *ReconciliationRuleQuery) []*ReconciliationRule {
	return query.Apply(store.List())
}

// ReconciliationRuleView how screens and exports show a reconciliation rule.
type ReconciliationRuleView struct {
	Code         string
	Name         string
	ScoreText    string
	Approved     string
	GraceDays    string
	ChecksumText string
	BatchSize    string
	Archived     string
	StatusLabel  string
}

func ToReconciliationRuleView(item *ReconciliationRule) *ReconciliationRuleView {
	return &ReconciliationRuleView{
		Code:         item.Code,
		Name:         item.Name,
		ScoreText:    strconv.FormatFloat(item.Score, 'f', 2, 64),
		Approved:     fmt.Sprintf("%v", item.Approved),
		GraceDays:    strconv.Itoa(item.GraceDays),
		ChecksumText: item.Checksum,
		BatchSize:    strconv.Itoa(item.BatchSize),
		Archived:     fmt.Sprintf("%v", item.Archived),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationRuleViews(items []*ReconciliationRule) []*ReconciliationRuleView {
	views := []*ReconciliationRuleView{}
	for _, item := range items {
		views = append(views, ToReconciliationRuleView(item))
	}
	return views
}

func SumReconciliationRuleView(view *ReconciliationRuleView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return parsedScore + float64(parsedGraceDays) + float64(parsedBatchSize), nil
}

// ReconciliationRuleWorkflow moves reconciliation rules through their life cycle and keeps a journal of what
// it did.
type ReconciliationRuleWorkflow struct {
	Store     ReconciliationRuleStore
	Validator *ReconciliationRuleValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *ReconciliationRuleWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *ReconciliationRuleWorkflow) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation rule %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ReconciliationRuleStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (r *ReconciliationRuleWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("reconciliation rule %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ReconciliationRuleStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (r *ReconciliationRuleWorkflow) Scan(cutoff int) int {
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

func NewReconciliationRuleWorkflow(store ReconciliationRuleStore, clockValue clock.Clock) *ReconciliationRuleWorkflow {
	return &ReconciliationRuleWorkflow{
		Store:     store,
		Validator: DefaultReconciliationRuleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func ReconciliationRuleBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeReconciliationRule runs the default retry policy against a probe that succeeds late.
func ProbeReconciliationRule() int {
	policy := retry.DefaultPolicy("reconciliation-rule")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeReconciliationRuleCode puts a reconciliation rule code in its canonical RR- form.
func NormalizeReconciliationRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RR-") {
		return clean
	}
	return fmt.Sprintf("RR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ReconciliationRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
