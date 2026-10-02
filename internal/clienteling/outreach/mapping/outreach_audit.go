package mapping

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

// OutreachAuditStatus where a outreach audit is in its life cycle.
type OutreachAuditStatus string

const (
	OutreachAuditStatusCreated   OutreachAuditStatus = "created"
	OutreachAuditStatusValidated OutreachAuditStatus = "validated"
	OutreachAuditStatusPublished OutreachAuditStatus = "published"
	OutreachAuditStatusRetired   OutreachAuditStatus = "retired"
)

// OutreachAudit is a outreach audit. Its code is unique within a tenant.
type OutreachAudit struct {
	Code         string
	Label        string
	Maximum      float64
	LeadTimeDays int
	EndsAt       int
	DiscountRate float64
	Status       OutreachAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachAudit) IsTerminal() bool {
	switch o.Status {
	case OutreachAuditStatusRetired:
		return true
	}
	return false
}

func (o *OutreachAudit) CanMoveTo(next OutreachAuditStatus) bool {
	switch o.Status {
	case OutreachAuditStatusCreated:
		switch next {
		case OutreachAuditStatusRetired:
			return true
		}
		return false
	case OutreachAuditStatusValidated:
		return next == OutreachAuditStatusPublished || next == OutreachAuditStatusRetired
	case OutreachAuditStatusPublished:
		return next == OutreachAuditStatusRetired
	}
	return false
}

func (o *OutreachAudit) MoveTo(next OutreachAuditStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach audit %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.EndsAt = int(time.Now().Unix())
	return nil
}

func (o *OutreachAudit) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Label)
}

func (o *OutreachAudit) WeightedValue() float64 {
	return math.Round(float64(o.LeadTimeDays)*float64(o.EndsAt)*100) / 100
}

func (o *OutreachAudit) Copy() *OutreachAudit {
	return &OutreachAudit{
		Code:         o.Code,
		Label:        o.Label,
		Maximum:      o.Maximum,
		LeadTimeDays: o.LeadTimeDays,
		EndsAt:       o.EndsAt,
		DiscountRate: o.DiscountRate,
		Status:       o.Status,
	}
}

func (o *OutreachAudit) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOutreachAudit starts a outreach audit in status created.
func NewOutreachAudit(code string, label string) *OutreachAudit {
	return &OutreachAudit{
		Code:         code,
		Label:        label,
		Maximum:      0.0,
		LeadTimeDays: 0,
		EndsAt:       0,
		DiscountRate: 0.0,
		Status:       OutreachAuditStatusCreated,
	}
}

// OutreachAuditRule is a rule a outreach audit must pass. Check returns its problems, or none.
type OutreachAuditRule interface {
	Check(item *OutreachAudit) []string
}

type OutreachAuditAllowedCodeRule struct {
	Allowed []string
}

var _ OutreachAuditRule = (*OutreachAuditAllowedCodeRule)(nil)

func (o *OutreachAuditAllowedCodeRule) Check(item *OutreachAudit) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type OutreachAuditLabelLengthRule struct {
	MaxLength int
}

var _ OutreachAuditRule = (*OutreachAuditLabelLengthRule)(nil)

func (o *OutreachAuditLabelLengthRule) Check(item *OutreachAudit) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachAuditRequiredCodeRule struct {
	Message string
}

var _ OutreachAuditRule = (*OutreachAuditRequiredCodeRule)(nil)

func (o *OutreachAuditRequiredCodeRule) Check(item *OutreachAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachAuditDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachAuditRule = (*OutreachAuditDiscountRateRangeRule)(nil)

func (o *OutreachAuditDiscountRateRangeRule) Check(item *OutreachAudit) []string {
	value := item.DiscountRate
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

type OutreachAuditEndsAtRangeRule struct {
	Min int
	Max int
}

var _ OutreachAuditRule = (*OutreachAuditEndsAtRangeRule)(nil)

func (o *OutreachAuditEndsAtRangeRule) Check(item *OutreachAudit) []string {
	value := item.EndsAt
	if value < o.Min || value > o.Max {
		return []string{fmt.Sprintf("ends at %v is outside %v to %v", value, o.Min, o.Max)}
	}
	return []string{}
}

// OutreachAuditValidator runs every rule of a outreach audit.
type OutreachAuditValidator struct {
	Rules []OutreachAuditRule
}

func (o *OutreachAuditValidator) Validate(item *OutreachAudit) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachAuditValidator) RequireValid(item *OutreachAudit) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachAuditValidator) ValidateAll(items []*OutreachAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachAuditValidator() *OutreachAuditValidator {
	return &OutreachAuditValidator{
		Rules: []OutreachAuditRule{
			&OutreachAuditAllowedCodeRule{Allowed: []string{}},
			&OutreachAuditLabelLengthRule{MaxLength: 3600},
			&OutreachAuditRequiredCodeRule{Message: "outreach audit needs this field"},
			&OutreachAuditDiscountRateRangeRule{Min: 4.3, Max: 4074.6},
			&OutreachAuditEndsAtRangeRule{Min: 255, Max: 86400},
		},
	}
}

// OutreachAuditStore keeps outreach audits by code.
type OutreachAuditStore interface {
	Find(code string) (*OutreachAudit, bool)
	Save(item *OutreachAudit)
	Remove(code string) bool
	List() []*OutreachAudit
}

// MemoryOutreachAuditStore keeps records in memory, in the order they were first saved.
type MemoryOutreachAuditStore struct {
	Items map[string]*OutreachAudit
	Order []string
}

var _ OutreachAuditStore = (*MemoryOutreachAuditStore)(nil)

func (m *MemoryOutreachAuditStore) Find(code string) (*OutreachAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachAuditStore) Save(item *OutreachAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachAuditStore) Remove(code string) bool {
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

func (m *MemoryOutreachAuditStore) List() []*OutreachAudit {
	out := []*OutreachAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachAuditStore() OutreachAuditStore {
	return &MemoryOutreachAuditStore{Items: map[string]*OutreachAudit{}, Order: []string{}}
}

// CachedOutreachAuditStore serves reads from a short-lived cache in front of another store.
type CachedOutreachAuditStore struct {
	Inner  OutreachAuditStore
	Cache  *cache.TTLCache[*OutreachAudit]
	Hits   int
	Misses int
}

var _ OutreachAuditStore = (*CachedOutreachAuditStore)(nil)

func (c *CachedOutreachAuditStore) Find(code string) (*OutreachAudit, bool) {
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

func (c *CachedOutreachAuditStore) Save(item *OutreachAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachAuditStore) List() []*OutreachAudit {
	return c.Inner.List()
}

func NewCachedOutreachAuditStore(inner OutreachAuditStore, ttl int, clockValue clock.Clock) OutreachAuditStore {
	return &CachedOutreachAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachAudit](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachAuditQuery selects outreach audits. Empty fields match all.
type OutreachAuditQuery struct {
	Label      string
	MinMaximum float64
	Statuses   []string
	Limit      int
}

func (o *OutreachAuditQuery) Matches(item *OutreachAudit) bool {
	if o.Label != "" && text.Normalize(item.Label) != text.Normalize(o.Label) {
		return false
	}
	if item.Maximum < o.MinMaximum {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachAuditQuery) Apply(items []*OutreachAudit) []*OutreachAudit {
	matched := collections.Filter(items, func(candidate *OutreachAudit) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachAudits(store OutreachAuditStore, query *OutreachAuditQuery) []*OutreachAudit {
	return query.Apply(store.List())
}

// OutreachAuditView how screens and exports show a outreach audit.
type OutreachAuditView struct {
	Code             string
	Label            string
	Maximum          string
	LeadTimeDaysText string
	EndsAt           string
	DiscountRate     string
	StatusLabel      string
}

func ToOutreachAuditView(item *OutreachAudit) *OutreachAuditView {
	return &OutreachAuditView{
		Code:             item.Code,
		Label:            item.Label,
		Maximum:          strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		EndsAt:           strconv.Itoa(item.EndsAt),
		DiscountRate:     strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachAuditViews(items []*OutreachAudit) []*OutreachAuditView {
	views := []*OutreachAuditView{}
	for _, item := range items {
		views = append(views, ToOutreachAuditView(item))
	}
	return views
}

func SumOutreachAuditView(view *OutreachAuditView) (float64, error) {
	parsedMaximum, err := strconv.ParseFloat(view.Maximum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse maximum: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedMaximum + float64(parsedLeadTimeDays) + float64(parsedEndsAt), nil
}

// OutreachAuditCoordinator moves outreach audits through their life cycle and keeps a journal of what it did.
type OutreachAuditCoordinator struct {
	Store     OutreachAuditStore
	Validator *OutreachAuditValidator
	Clock     clock.Clock
	Journal   []string
}

func (o *OutreachAuditCoordinator) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachAuditCoordinator) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach audit %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachAuditStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (o *OutreachAuditCoordinator) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach audit %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachAuditStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (o *OutreachAuditCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewOutreachAuditCoordinator(store OutreachAuditStore, clockValue clock.Clock) *OutreachAuditCoordinator {
	return &OutreachAuditCoordinator{
		Store:     store,
		Validator: DefaultOutreachAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeOutreachAudit runs the default retry policy against a probe that succeeds late.
func ProbeOutreachAudit() int {
	policy := retry.DefaultPolicy("outreach-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeOutreachAuditCode puts a outreach audit code in its canonical OA- form.
func NormalizeOutreachAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OA-") {
		return clean
	}
	return fmt.Sprintf("OA-%v", strings.ReplaceAll(clean, " ", "-"))
}
