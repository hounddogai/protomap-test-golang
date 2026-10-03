package agreement

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingAppointmentAgreementStatus where a rolling appointment agreement is in its life cycle.
type RollingAppointmentAgreementStatus string

const (
	RollingAppointmentAgreementStatusNew     RollingAppointmentAgreementStatus = "new"
	RollingAppointmentAgreementStatusQueued  RollingAppointmentAgreementStatus = "queued"
	RollingAppointmentAgreementStatusRunning RollingAppointmentAgreementStatus = "running"
	RollingAppointmentAgreementStatusDone    RollingAppointmentAgreementStatus = "done"
	RollingAppointmentAgreementStatusFailed  RollingAppointmentAgreementStatus = "failed"
)

// RollingAppointmentAgreement is the record of a rolling appointment agreement and its current status.
type RollingAppointmentAgreement struct {
	Code    string
	Label   string
	Notes   string
	Minimum float64
	Retries int
	Source  string
	Status  RollingAppointmentAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingAppointmentAgreement) IsTerminal() bool {
	switch r.Status {
	case RollingAppointmentAgreementStatusFailed:
		return true
	}
	return false
}

func (r *RollingAppointmentAgreement) CanMoveTo(next RollingAppointmentAgreementStatus) bool {
	switch r.Status {
	case RollingAppointmentAgreementStatusNew:
		switch next {
		case RollingAppointmentAgreementStatusRunning:
			return true
		}
		return false
	case RollingAppointmentAgreementStatusQueued:
		return next == RollingAppointmentAgreementStatusRunning || next == RollingAppointmentAgreementStatusFailed
	case RollingAppointmentAgreementStatusRunning:
		return next == RollingAppointmentAgreementStatusDone || next == RollingAppointmentAgreementStatusFailed
	case RollingAppointmentAgreementStatusDone:
		return next == RollingAppointmentAgreementStatusFailed
	}
	return false
}

func (r *RollingAppointmentAgreement) MoveTo(next RollingAppointmentAgreementStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling appointment agreement %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RollingAppointmentAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RollingAppointmentAgreement) NetTotal() float64 {
	return math.Round((float64(r.Retries)-r.Minimum)*100) / 100
}

func (r *RollingAppointmentAgreement) Copy() *RollingAppointmentAgreement {
	return &RollingAppointmentAgreement{
		Code:    r.Code,
		Label:   r.Label,
		Notes:   r.Notes,
		Minimum: r.Minimum,
		Retries: r.Retries,
		Source:  r.Source,
		Status:  r.Status,
	}
}

func (r *RollingAppointmentAgreement) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewRollingAppointmentAgreement starts a rolling appointment agreement in status new.
func NewRollingAppointmentAgreement(code string, label string) *RollingAppointmentAgreement {
	return &RollingAppointmentAgreement{
		Code:    code,
		Label:   label,
		Notes:   "",
		Minimum: 0.0,
		Retries: 0,
		Source:  "",
		Status:  RollingAppointmentAgreementStatusNew,
	}
}

// RollingAppointmentAgreementRule is a rule a rolling appointment agreement must pass. Check returns its
// problems, or none.
type RollingAppointmentAgreementRule interface {
	Check(item *RollingAppointmentAgreement) []string
}

type RollingAppointmentAgreementSourceLengthRule struct {
	MaxLength int
}

var _ RollingAppointmentAgreementRule = (*RollingAppointmentAgreementSourceLengthRule)(nil)

func (r *RollingAppointmentAgreementSourceLengthRule) Check(item *RollingAppointmentAgreement) []string {
	size := len(item.Source)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingAppointmentAgreementMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ RollingAppointmentAgreementRule = (*RollingAppointmentAgreementMinimumRangeRule)(nil)

func (r *RollingAppointmentAgreementMinimumRangeRule) Check(item *RollingAppointmentAgreement) []string {
	value := item.Minimum
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RollingAppointmentAgreementCodeLengthRule struct {
	MaxLength int
}

var _ RollingAppointmentAgreementRule = (*RollingAppointmentAgreementCodeLengthRule)(nil)

func (r *RollingAppointmentAgreementCodeLengthRule) Check(item *RollingAppointmentAgreement) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RollingAppointmentAgreementNotesLengthRule struct {
	MaxLength int
}

var _ RollingAppointmentAgreementRule = (*RollingAppointmentAgreementNotesLengthRule)(nil)

func (r *RollingAppointmentAgreementNotesLengthRule) Check(item *RollingAppointmentAgreement) []string {
	size := len(item.Notes)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

// RollingAppointmentAgreementValidator runs every rule of a rolling appointment agreement.
type RollingAppointmentAgreementValidator struct {
	Rules []RollingAppointmentAgreementRule
}

func (r *RollingAppointmentAgreementValidator) Validate(item *RollingAppointmentAgreement) []string {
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

func (r *RollingAppointmentAgreementValidator) RequireValid(item *RollingAppointmentAgreement) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RollingAppointmentAgreementValidator) ValidateAll(items []*RollingAppointmentAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRollingAppointmentAgreementValidator() *RollingAppointmentAgreementValidator {
	return &RollingAppointmentAgreementValidator{
		Rules: []RollingAppointmentAgreementRule{
			&RollingAppointmentAgreementSourceLengthRule{MaxLength: 64},
			&RollingAppointmentAgreementMinimumRangeRule{Min: 8.4, Max: 780.4},
			&RollingAppointmentAgreementCodeLengthRule{MaxLength: 86400},
			&RollingAppointmentAgreementNotesLengthRule{MaxLength: 255},
		},
	}
}

// RollingAppointmentAgreementStore keeps rolling appointment agreements by code.
type RollingAppointmentAgreementStore interface {
	Find(code string) (*RollingAppointmentAgreement, bool)
	Save(item *RollingAppointmentAgreement)
	Remove(code string) bool
	List() []*RollingAppointmentAgreement
}

// MemoryRollingAppointmentAgreementStore keeps records in memory, in the order they were first saved.
type MemoryRollingAppointmentAgreementStore struct {
	Items map[string]*RollingAppointmentAgreement
	Order []string
}

var _ RollingAppointmentAgreementStore = (*MemoryRollingAppointmentAgreementStore)(nil)

func (m *MemoryRollingAppointmentAgreementStore) Find(code string) (*RollingAppointmentAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingAppointmentAgreementStore) Save(item *RollingAppointmentAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingAppointmentAgreementStore) Remove(code string) bool {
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

func (m *MemoryRollingAppointmentAgreementStore) List() []*RollingAppointmentAgreement {
	out := []*RollingAppointmentAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingAppointmentAgreementStore() RollingAppointmentAgreementStore {
	return &MemoryRollingAppointmentAgreementStore{
		Items: map[string]*RollingAppointmentAgreement{},
		Order: []string{},
	}
}

// CachedRollingAppointmentAgreementStore serves reads from a short-lived cache in front of another store.
type CachedRollingAppointmentAgreementStore struct {
	Inner  RollingAppointmentAgreementStore
	Cache  *cache.TTLCache[*RollingAppointmentAgreement]
	Hits   int
	Misses int
}

var _ RollingAppointmentAgreementStore = (*CachedRollingAppointmentAgreementStore)(nil)

func (c *CachedRollingAppointmentAgreementStore) Find(code string) (*RollingAppointmentAgreement, bool) {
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

func (c *CachedRollingAppointmentAgreementStore) Save(item *RollingAppointmentAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingAppointmentAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingAppointmentAgreementStore) List() []*RollingAppointmentAgreement {
	return c.Inner.List()
}

func NewCachedRollingAppointmentAgreementStore(inner RollingAppointmentAgreementStore, ttl int, clockValue clock.Clock) RollingAppointmentAgreementStore {
	return &CachedRollingAppointmentAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingAppointmentAgreement](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingAppointmentAgreementQuery selects rolling appointment agreements. Empty fields match all.
type RollingAppointmentAgreementQuery struct {
	Source     string
	MinMinimum float64
	Statuses   []string
	Limit      int
}

func (r *RollingAppointmentAgreementQuery) Matches(item *RollingAppointmentAgreement) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Minimum < r.MinMinimum {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingAppointmentAgreementQuery) Apply(items []*RollingAppointmentAgreement) []*RollingAppointmentAgreement {
	matched := collections.Filter(items, func(candidate *RollingAppointmentAgreement) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingAppointmentAgreements(store RollingAppointmentAgreementStore, query *RollingAppointmentAgreementQuery) []*RollingAppointmentAgreement {
	return query.Apply(store.List())
}

// RollingAppointmentAgreementManager moves rolling appointment agreements through their life cycle and keeps
// a journal of what it did.
type RollingAppointmentAgreementManager struct {
	Store     RollingAppointmentAgreementStore
	Validator *RollingAppointmentAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RollingAppointmentAgreementManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RollingAppointmentAgreementManager) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling appointment agreement %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RollingAppointmentAgreementStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (r *RollingAppointmentAgreementManager) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("rolling appointment agreement %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RollingAppointmentAgreementStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (r *RollingAppointmentAgreementManager) Audit(cutoff int) int {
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

func NewRollingAppointmentAgreementManager(store RollingAppointmentAgreementStore, clockValue clock.Clock) *RollingAppointmentAgreementManager {
	return &RollingAppointmentAgreementManager{
		Store:     store,
		Validator: DefaultRollingAppointmentAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRollingAppointmentAgreementLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingAppointmentAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
