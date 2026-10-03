// Package request holds the regional listing request records of assortment's listing work, and the rules,
// stores, and calculations around them.
package request

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalListingRequestStatus where a regional listing request is in its life cycle.
type RegionalListingRequestStatus string

const (
	RegionalListingRequestStatusCreated   RegionalListingRequestStatus = "created"
	RegionalListingRequestStatusValidated RegionalListingRequestStatus = "validated"
	RegionalListingRequestStatusPublished RegionalListingRequestStatus = "published"
	RegionalListingRequestStatusRetired   RegionalListingRequestStatus = "retired"
)

// RegionalListingRequest is one regional listing request, with what the planners need to act on it.
type RegionalListingRequest struct {
	Code         string
	Label        string
	Retries      int
	Brand        string
	LeadTimeDays int
	Checksum     string
	Name         string
	Status       RegionalListingRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalListingRequest) IsTerminal() bool {
	switch r.Status {
	case RegionalListingRequestStatusRetired:
		return true
	}
	return false
}

func (r *RegionalListingRequest) CanMoveTo(next RegionalListingRequestStatus) bool {
	switch r.Status {
	case RegionalListingRequestStatusCreated:
		switch next {
		case RegionalListingRequestStatusRetired:
			return true
		}
		return false
	case RegionalListingRequestStatusValidated:
		switch next {
		case RegionalListingRequestStatusPublished, RegionalListingRequestStatusRetired:
			return true
		}
		return false
	case RegionalListingRequestStatusPublished:
		return next == RegionalListingRequestStatusRetired
	}
	return false
}

func (r *RegionalListingRequest) MoveTo(next RegionalListingRequestStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional listing request %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalListingRequest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "regional listing request", r.Code)
}

func (r *RegionalListingRequest) EffectiveExposure() float64 {
	return math.Round(float64(r.LeadTimeDays)*float64(r.Retries)*100) / 100
}

func (r *RegionalListingRequest) Copy() *RegionalListingRequest {
	return &RegionalListingRequest{
		Code:         r.Code,
		Label:        r.Label,
		Retries:      r.Retries,
		Brand:        r.Brand,
		LeadTimeDays: r.LeadTimeDays,
		Checksum:     r.Checksum,
		Name:         r.Name,
		Status:       r.Status,
	}
}

func (r *RegionalListingRequest) GroupKey() string {
	return text.Normalize(r.Label)
}

// NewRegionalListingRequest starts a regional listing request in status created.
func NewRegionalListingRequest(code string, label string) *RegionalListingRequest {
	return &RegionalListingRequest{
		Code:         code,
		Label:        label,
		Retries:      0,
		Brand:        "",
		LeadTimeDays: 0,
		Checksum:     "",
		Name:         "",
		Status:       RegionalListingRequestStatusCreated,
	}
}

// RegionalListingRequestRule is a rule a regional listing request must pass. Check returns its problems, or
// none.
type RegionalListingRequestRule interface {
	Check(item *RegionalListingRequest) []string
}

type RegionalListingRequestLabelLengthRule struct {
	MaxLength int
}

var _ RegionalListingRequestRule = (*RegionalListingRequestLabelLengthRule)(nil)

func (r *RegionalListingRequestLabelLengthRule) Check(item *RegionalListingRequest) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalListingRequestChecksumLengthRule struct {
	MaxLength int
}

var _ RegionalListingRequestRule = (*RegionalListingRequestChecksumLengthRule)(nil)

func (r *RegionalListingRequestChecksumLengthRule) Check(item *RegionalListingRequest) []string {
	size := len(item.Checksum)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalListingRequestCodePrefixRule struct {
	Prefix string
}

var _ RegionalListingRequestRule = (*RegionalListingRequestCodePrefixRule)(nil)

func (r *RegionalListingRequestCodePrefixRule) Check(item *RegionalListingRequest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RegionalListingRequestValidator runs every rule of a regional listing request.
type RegionalListingRequestValidator struct {
	Rules []RegionalListingRequestRule
}

func (r *RegionalListingRequestValidator) Validate(item *RegionalListingRequest) []string {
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

func (r *RegionalListingRequestValidator) RequireValid(item *RegionalListingRequest) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalListingRequestValidator) ValidateAll(items []*RegionalListingRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalListingRequestValidator() *RegionalListingRequestValidator {
	return &RegionalListingRequestValidator{
		Rules: []RegionalListingRequestRule{
			&RegionalListingRequestLabelLengthRule{MaxLength: 16},
			&RegionalListingRequestChecksumLengthRule{MaxLength: 255},
			&RegionalListingRequestCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// RegionalListingRequestStore keeps regional listing requests by code.
type RegionalListingRequestStore interface {
	Find(code string) (*RegionalListingRequest, bool)
	Save(item *RegionalListingRequest)
	Remove(code string) bool
	List() []*RegionalListingRequest
}

// MemoryRegionalListingRequestStore keeps records in memory, in the order they were first saved.
type MemoryRegionalListingRequestStore struct {
	Items map[string]*RegionalListingRequest
	Order []string
}

var _ RegionalListingRequestStore = (*MemoryRegionalListingRequestStore)(nil)

func (m *MemoryRegionalListingRequestStore) Find(code string) (*RegionalListingRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalListingRequestStore) Save(item *RegionalListingRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalListingRequestStore) Remove(code string) bool {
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

func (m *MemoryRegionalListingRequestStore) List() []*RegionalListingRequest {
	out := []*RegionalListingRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalListingRequestStore() RegionalListingRequestStore {
	return &MemoryRegionalListingRequestStore{Items: map[string]*RegionalListingRequest{}, Order: []string{}}
}

// CachedRegionalListingRequestStore serves reads from a short-lived cache in front of another store.
type CachedRegionalListingRequestStore struct {
	Inner  RegionalListingRequestStore
	Cache  *cache.TTLCache[*RegionalListingRequest]
	Hits   int
	Misses int
}

var _ RegionalListingRequestStore = (*CachedRegionalListingRequestStore)(nil)

func (c *CachedRegionalListingRequestStore) Find(code string) (*RegionalListingRequest, bool) {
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

func (c *CachedRegionalListingRequestStore) Save(item *RegionalListingRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalListingRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalListingRequestStore) List() []*RegionalListingRequest {
	return c.Inner.List()
}

func NewCachedRegionalListingRequestStore(inner RegionalListingRequestStore, ttl int, clockValue clock.Clock) RegionalListingRequestStore {
	return &CachedRegionalListingRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalListingRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalListingRequestQuery selects regional listing requests. Empty fields match all.
type RegionalListingRequestQuery struct {
	Label      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (r *RegionalListingRequestQuery) Matches(item *RegionalListingRequest) bool {
	if r.Label != "" && text.Normalize(item.Label) != text.Normalize(r.Label) {
		return false
	}
	if item.Retries < r.MinRetries {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalListingRequestQuery) Apply(items []*RegionalListingRequest) []*RegionalListingRequest {
	matched := collections.Filter(items, func(candidate *RegionalListingRequest) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalListingRequests(store RegionalListingRequestStore, query *RegionalListingRequestQuery) []*RegionalListingRequest {
	return query.Apply(store.List())
}

// RegionalListingRequestService moves regional listing requests through their life cycle and keeps a journal
// of what it did.
type RegionalListingRequestService struct {
	Store     RegionalListingRequestStore
	Validator *RegionalListingRequestValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalListingRequestService) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalListingRequestService) Start(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional listing request %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalListingRequestStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (r *RegionalListingRequestService) Settle(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional listing request %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalListingRequestStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (r *RegionalListingRequestService) Sweep(cutoff int) int {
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

func NewRegionalListingRequestService(store RegionalListingRequestStore, clockValue clock.Clock) *RegionalListingRequestService {
	return &RegionalListingRequestService{
		Store:     store,
		Validator: DefaultRegionalListingRequestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeRegionalListingRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RegionalListingRequestBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}
