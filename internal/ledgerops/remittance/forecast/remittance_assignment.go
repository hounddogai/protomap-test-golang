package forecast

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceAssignmentStatus where a remittance assignment is in its life cycle.
type RemittanceAssignmentStatus string

const (
	RemittanceAssignmentStatusOpen     RemittanceAssignmentStatus = "open"
	RemittanceAssignmentStatusInReview RemittanceAssignmentStatus = "in_review"
	RemittanceAssignmentStatusResolved RemittanceAssignmentStatus = "resolved"
	RemittanceAssignmentStatusReopened RemittanceAssignmentStatus = "reopened"
	RemittanceAssignmentStatusArchived RemittanceAssignmentStatus = "archived"
)

// RemittanceAssignment is a remittance assignment as the remittance team keeps it.
type RemittanceAssignment struct {
	Code     string
	Label    string
	Notes    string
	Segment  string
	Revision int
	Status   RemittanceAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceAssignment) IsTerminal() bool {
	switch r.Status {
	case RemittanceAssignmentStatusArchived:
		return true
	}
	return false
}

func (r *RemittanceAssignment) CanMoveTo(next RemittanceAssignmentStatus) bool {
	switch r.Status {
	case RemittanceAssignmentStatusOpen:
		switch next {
		case RemittanceAssignmentStatusInReview:
			return true
		}
		return false
	case RemittanceAssignmentStatusInReview:
		switch next {
		case RemittanceAssignmentStatusResolved, RemittanceAssignmentStatusArchived:
			return true
		}
		return false
	case RemittanceAssignmentStatusResolved:
		return next == RemittanceAssignmentStatusReopened || next == RemittanceAssignmentStatusArchived
	case RemittanceAssignmentStatusReopened:
		switch next {
		case RemittanceAssignmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceAssignment) MoveTo(next RemittanceAssignmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance assignment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RemittanceAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Label)
}

func (r *RemittanceAssignment) MeasuredValue() float64 {
	return float64(r.Revision)
}

func (r *RemittanceAssignment) Copy() *RemittanceAssignment {
	return &RemittanceAssignment{
		Code:     r.Code,
		Label:    r.Label,
		Notes:    r.Notes,
		Segment:  r.Segment,
		Revision: r.Revision,
		Status:   r.Status,
	}
}

func (r *RemittanceAssignment) GroupKey() string {
	return text.Normalize(r.Segment)
}

// NewRemittanceAssignment starts a remittance assignment in status open.
func NewRemittanceAssignment(code string, label string) *RemittanceAssignment {
	return &RemittanceAssignment{
		Code:     code,
		Label:    label,
		Notes:    "",
		Segment:  "",
		Revision: 0,
		Status:   RemittanceAssignmentStatusOpen,
	}
}

// RemittanceAssignmentRule is a rule a remittance assignment must pass. Check returns its problems, or none.
type RemittanceAssignmentRule interface {
	Check(item *RemittanceAssignment) []string
}

type RemittanceAssignmentSegmentLengthRule struct {
	MaxLength int
}

var _ RemittanceAssignmentRule = (*RemittanceAssignmentSegmentLengthRule)(nil)

func (r *RemittanceAssignmentSegmentLengthRule) Check(item *RemittanceAssignment) []string {
	size := len(item.Segment)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceAssignmentRequiredSegmentRule struct {
	Message string
}

var _ RemittanceAssignmentRule = (*RemittanceAssignmentRequiredSegmentRule)(nil)

func (r *RemittanceAssignmentRequiredSegmentRule) Check(item *RemittanceAssignment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceAssignmentCodePrefixRule struct {
	Prefix string
}

var _ RemittanceAssignmentRule = (*RemittanceAssignmentCodePrefixRule)(nil)

func (r *RemittanceAssignmentCodePrefixRule) Check(item *RemittanceAssignment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

type RemittanceAssignmentNotesLengthRule struct {
	MaxLength int
}

var _ RemittanceAssignmentRule = (*RemittanceAssignmentNotesLengthRule)(nil)

func (r *RemittanceAssignmentNotesLengthRule) Check(item *RemittanceAssignment) []string {
	size := len(item.Notes)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceAssignmentAllowedCodeRule struct {
	Allowed []string
}

var _ RemittanceAssignmentRule = (*RemittanceAssignmentAllowedCodeRule)(nil)

func (r *RemittanceAssignmentAllowedCodeRule) Check(item *RemittanceAssignment) []string {
	if len(r.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(r.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is too long", item.Code)}
	}
	return []string{}
}

type RemittanceAssignmentRequiredLabelRule struct {
	Message string
}

var _ RemittanceAssignmentRule = (*RemittanceAssignmentRequiredLabelRule)(nil)

func (r *RemittanceAssignmentRequiredLabelRule) Check(item *RemittanceAssignment) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceAssignmentValidator runs every rule of a remittance assignment.
type RemittanceAssignmentValidator struct {
	Rules []RemittanceAssignmentRule
}

func (r *RemittanceAssignmentValidator) Validate(item *RemittanceAssignment) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RemittanceAssignmentValidator) RequireValid(item *RemittanceAssignment) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceAssignmentValidator) ValidateAll(items []*RemittanceAssignment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceAssignmentValidator() *RemittanceAssignmentValidator {
	return &RemittanceAssignmentValidator{
		Rules: []RemittanceAssignmentRule{
			&RemittanceAssignmentSegmentLengthRule{MaxLength: 1000},
			&RemittanceAssignmentRequiredSegmentRule{Message: "remittance assignment needs an entry"},
			&RemittanceAssignmentCodePrefixRule{Prefix: "REF"},
			&RemittanceAssignmentNotesLengthRule{MaxLength: 1000},
			&RemittanceAssignmentAllowedCodeRule{Allowed: []string{"manual", "capped", "lenient"}},
			&RemittanceAssignmentRequiredLabelRule{Message: "remittance assignment needs a value"},
		},
	}
}

// RemittanceAssignmentStore keeps remittance assignments by code.
type RemittanceAssignmentStore interface {
	Find(code string) (*RemittanceAssignment, bool)
	Save(item *RemittanceAssignment)
	Remove(code string) bool
	List() []*RemittanceAssignment
}

// MemoryRemittanceAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceAssignmentStore struct {
	Items map[string]*RemittanceAssignment
	Order []string
}

var _ RemittanceAssignmentStore = (*MemoryRemittanceAssignmentStore)(nil)

func (m *MemoryRemittanceAssignmentStore) Find(code string) (*RemittanceAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceAssignmentStore) Save(item *RemittanceAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceAssignmentStore) Remove(code string) bool {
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

func (m *MemoryRemittanceAssignmentStore) List() []*RemittanceAssignment {
	out := []*RemittanceAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceAssignmentStore() RemittanceAssignmentStore {
	return &MemoryRemittanceAssignmentStore{Items: map[string]*RemittanceAssignment{}, Order: []string{}}
}

// CachedRemittanceAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceAssignmentStore struct {
	Inner  RemittanceAssignmentStore
	Cache  *cache.TTLCache[*RemittanceAssignment]
	Hits   int
	Misses int
}

var _ RemittanceAssignmentStore = (*CachedRemittanceAssignmentStore)(nil)

func (c *CachedRemittanceAssignmentStore) Find(code string) (*RemittanceAssignment, bool) {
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

func (c *CachedRemittanceAssignmentStore) Save(item *RemittanceAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceAssignmentStore) List() []*RemittanceAssignment {
	return c.Inner.List()
}

func NewCachedRemittanceAssignmentStore(inner RemittanceAssignmentStore, ttl int, clockValue clock.Clock) RemittanceAssignmentStore {
	return &CachedRemittanceAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceAssignment](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceAssignmentQuery selects remittance assignments. Empty fields match all.
type RemittanceAssignmentQuery struct {
	Segment     string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (r *RemittanceAssignmentQuery) Matches(item *RemittanceAssignment) bool {
	if r.Segment != "" && text.Normalize(item.Segment) != text.Normalize(r.Segment) {
		return false
	}
	if item.Revision < r.MinRevision {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceAssignmentQuery) Apply(items []*RemittanceAssignment) []*RemittanceAssignment {
	matched := collections.Filter(items, func(candidate *RemittanceAssignment) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceAssignments(store RemittanceAssignmentStore, query *RemittanceAssignmentQuery) []*RemittanceAssignment {
	return query.Apply(store.List())
}

// RemittanceAssignmentView how screens and exports show a remittance assignment.
type RemittanceAssignmentView struct {
	Code        string
	Label       string
	Notes       string
	SegmentText string
	Revision    string
	StatusLabel string
}

func ToRemittanceAssignmentView(item *RemittanceAssignment) *RemittanceAssignmentView {
	return &RemittanceAssignmentView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 80),
		Notes:       text.Truncate(item.Notes, 40),
		SegmentText: item.Segment,
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRemittanceAssignmentViews(items []*RemittanceAssignment) []*RemittanceAssignmentView {
	views := []*RemittanceAssignmentView{}
	for _, item := range items {
		views = append(views, ToRemittanceAssignmentView(item))
	}
	return views
}

func SumRemittanceAssignmentView(view *RemittanceAssignmentView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return float64(parsedRevision), nil
}

func RemittanceAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ProbeRemittanceAssignment runs the default retry policy against a probe that succeeds late.
func ProbeRemittanceAssignment() int {
	policy := retry.DefaultPolicy("remittance-assignment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
