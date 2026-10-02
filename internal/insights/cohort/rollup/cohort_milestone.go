package rollup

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

// CohortMilestoneStatus where a cohort milestone is in its life cycle.
type CohortMilestoneStatus string

const (
	CohortMilestoneStatusCreated   CohortMilestoneStatus = "created"
	CohortMilestoneStatusValidated CohortMilestoneStatus = "validated"
	CohortMilestoneStatusPublished CohortMilestoneStatus = "published"
	CohortMilestoneStatusRetired   CohortMilestoneStatus = "retired"
)

// CohortMilestone is a cohort milestone as the cohort team keeps it.
type CohortMilestone struct {
	Code      string
	Label     string
	Maximum   float64
	ExpiresAt int
	Minimum   float64
	Margin    float64
	Status    CohortMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortMilestone) IsTerminal() bool {
	switch c.Status {
	case CohortMilestoneStatusRetired:
		return true
	}
	return false
}

func (c *CohortMilestone) CanMoveTo(next CohortMilestoneStatus) bool {
	switch c.Status {
	case CohortMilestoneStatusCreated:
		return next == CohortMilestoneStatusValidated || next == CohortMilestoneStatusRetired
	case CohortMilestoneStatusValidated:
		return next == CohortMilestoneStatusPublished
	case CohortMilestoneStatusPublished:
		return next == CohortMilestoneStatusRetired
	}
	return false
}

func (c *CohortMilestone) MoveTo(next CohortMilestoneStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort milestone %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *CohortMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cohort milestone", c.Code)
}

func (c *CohortMilestone) AdjustedExposure() float64 {
	return math.Round(float64(c.ExpiresAt)*c.Margin*100) / 100
}

func (c *CohortMilestone) Copy() *CohortMilestone {
	return &CohortMilestone{
		Code:      c.Code,
		Label:     c.Label,
		Maximum:   c.Maximum,
		ExpiresAt: c.ExpiresAt,
		Minimum:   c.Minimum,
		Margin:    c.Margin,
		Status:    c.Status,
	}
}

func (c *CohortMilestone) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortMilestone starts a cohort milestone in status created.
func NewCohortMilestone(code string, label string) *CohortMilestone {
	return &CohortMilestone{
		Code:      code,
		Label:     label,
		Maximum:   0.0,
		ExpiresAt: 0,
		Minimum:   0.0,
		Margin:    0.0,
		Status:    CohortMilestoneStatusCreated,
	}
}

// CohortMilestoneRule is a rule a cohort milestone must pass. Check returns its problems, or none.
type CohortMilestoneRule interface {
	Check(item *CohortMilestone) []string
}

type CohortMilestoneAllowedLabelRule struct {
	Allowed []string
}

var _ CohortMilestoneRule = (*CohortMilestoneAllowedLabelRule)(nil)

func (c *CohortMilestoneAllowedLabelRule) Check(item *CohortMilestone) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is expired", item.Label)}
	}
	return []string{}
}

type CohortMilestoneLabelLengthRule struct {
	MaxLength int
}

var _ CohortMilestoneRule = (*CohortMilestoneLabelLengthRule)(nil)

func (c *CohortMilestoneLabelLengthRule) Check(item *CohortMilestone) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortMilestoneCodePrefixRule struct {
	Prefix string
}

var _ CohortMilestoneRule = (*CohortMilestoneCodePrefixRule)(nil)

func (c *CohortMilestoneCodePrefixRule) Check(item *CohortMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CohortMilestoneRequiredLabelRule struct {
	Message string
}

var _ CohortMilestoneRule = (*CohortMilestoneRequiredLabelRule)(nil)

func (c *CohortMilestoneRequiredLabelRule) Check(item *CohortMilestone) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortMilestoneValidator runs every rule of a cohort milestone.
type CohortMilestoneValidator struct {
	Rules []CohortMilestoneRule
}

func (c *CohortMilestoneValidator) Validate(item *CohortMilestone) []string {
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

func (c *CohortMilestoneValidator) RequireValid(item *CohortMilestone) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortMilestoneValidator) ValidateAll(items []*CohortMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortMilestoneValidator() *CohortMilestoneValidator {
	return &CohortMilestoneValidator{
		Rules: []CohortMilestoneRule{
			&CohortMilestoneAllowedLabelRule{Allowed: []string{"batched", "primary"}},
			&CohortMilestoneLabelLengthRule{MaxLength: 3600},
			&CohortMilestoneCodePrefixRule{Prefix: "OPS"},
			&CohortMilestoneRequiredLabelRule{Message: "cohort milestone needs this field"},
		},
	}
}

// CohortMilestoneStore keeps cohort milestones by code.
type CohortMilestoneStore interface {
	Find(code string) (*CohortMilestone, bool)
	Save(item *CohortMilestone)
	Remove(code string) bool
	List() []*CohortMilestone
}

// MemoryCohortMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryCohortMilestoneStore struct {
	Items map[string]*CohortMilestone
	Order []string
}

var _ CohortMilestoneStore = (*MemoryCohortMilestoneStore)(nil)

func (m *MemoryCohortMilestoneStore) Find(code string) (*CohortMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortMilestoneStore) Save(item *CohortMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortMilestoneStore) Remove(code string) bool {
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

func (m *MemoryCohortMilestoneStore) List() []*CohortMilestone {
	out := []*CohortMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortMilestoneStore() CohortMilestoneStore {
	return &MemoryCohortMilestoneStore{Items: map[string]*CohortMilestone{}, Order: []string{}}
}

// CachedCohortMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedCohortMilestoneStore struct {
	Inner  CohortMilestoneStore
	Cache  *cache.TTLCache[*CohortMilestone]
	Hits   int
	Misses int
}

var _ CohortMilestoneStore = (*CachedCohortMilestoneStore)(nil)

func (c *CachedCohortMilestoneStore) Find(code string) (*CohortMilestone, bool) {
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

func (c *CachedCohortMilestoneStore) Save(item *CohortMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortMilestoneStore) List() []*CohortMilestone {
	return c.Inner.List()
}

func NewCachedCohortMilestoneStore(inner CohortMilestoneStore, ttl int, clockValue clock.Clock) CohortMilestoneStore {
	return &CachedCohortMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortMilestone](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortMilestoneQuery selects cohort milestones. Empty fields match all.
type CohortMilestoneQuery struct {
	Label        string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (c *CohortMilestoneQuery) Matches(item *CohortMilestone) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.ExpiresAt < c.MinExpiresAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortMilestoneQuery) Apply(items []*CohortMilestone) []*CohortMilestone {
	matched := collections.Filter(items, func(candidate *CohortMilestone) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortMilestones(store CohortMilestoneStore, query *CohortMilestoneQuery) []*CohortMilestone {
	return query.Apply(store.List())
}

// CohortMilestoneView how screens and exports show a cohort milestone.
type CohortMilestoneView struct {
	Code        string
	Label       string
	Maximum     string
	ExpiresAt   string
	MinimumText string
	MarginText  string
	StatusLabel string
}

func ToCohortMilestoneView(item *CohortMilestone) *CohortMilestoneView {
	return &CohortMilestoneView{
		Code:        item.Code,
		Label:       item.Label,
		Maximum:     strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		MarginText:  strconv.FormatFloat(item.Margin, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCohortMilestoneViews(items []*CohortMilestone) []*CohortMilestoneView {
	views := []*CohortMilestoneView{}
	for _, item := range items {
		views = append(views, ToCohortMilestoneView(item))
	}
	return views
}

func SumCohortMilestoneView(view *CohortMilestoneView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedMaximum + float64(parsedExpiresAt) + parsedMinimum, nil
}

// CohortMilestoneDesk moves cohort milestones through their life cycle and keeps a journal of what it did.
type CohortMilestoneDesk struct {
	Store     CohortMilestoneStore
	Validator *CohortMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CohortMilestoneDesk) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortMilestoneDesk) Submit(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort milestone %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortMilestoneStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CohortMilestoneDesk) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort milestone %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortMilestoneStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CohortMilestoneDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewCohortMilestoneDesk(store CohortMilestoneStore, clockValue clock.Clock) *CohortMilestoneDesk {
	return &CohortMilestoneDesk{
		Store:     store,
		Validator: DefaultCohortMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeCohortMilestoneCode puts a cohort milestone code in its canonical CM- form.
func NormalizeCohortMilestoneCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CM-") {
		return clean
	}
	return fmt.Sprintf("CM-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeCohortMilestone runs the default retry policy against a probe that succeeds late.
func ProbeCohortMilestone() int {
	policy := retry.DefaultPolicy("cohort-milestone")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
