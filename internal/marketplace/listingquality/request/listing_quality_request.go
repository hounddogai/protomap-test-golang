// Package request holds the listing quality request records of marketplace's listing quality work, and the
// rules, stores, and calculations around them.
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

// ListingQualityRequestStatus where a listing quality request is in its life cycle.
type ListingQualityRequestStatus string

const (
	ListingQualityRequestStatusDraft     ListingQualityRequestStatus = "draft"
	ListingQualityRequestStatusPending   ListingQualityRequestStatus = "pending"
	ListingQualityRequestStatusActive    ListingQualityRequestStatus = "active"
	ListingQualityRequestStatusSuspended ListingQualityRequestStatus = "suspended"
	ListingQualityRequestStatusClosed    ListingQualityRequestStatus = "closed"
)

// ListingQualityRequest is the record of a listing quality request and its current status.
type ListingQualityRequest struct {
	Code     string
	Label    string
	Weight   float64
	Sequence int
	Revision int
	Channel  string
	Aisle    string
	Ceiling  float64
	Score    float64
	Status   ListingQualityRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityRequest) IsTerminal() bool {
	switch l.Status {
	case ListingQualityRequestStatusClosed:
		return true
	}
	return false
}

func (l *ListingQualityRequest) CanMoveTo(next ListingQualityRequestStatus) bool {
	switch l.Status {
	case ListingQualityRequestStatusDraft:
		switch next {
		case ListingQualityRequestStatusSuspended:
			return true
		}
		return false
	case ListingQualityRequestStatusPending:
		return next == ListingQualityRequestStatusSuspended
	case ListingQualityRequestStatusActive:
		switch next {
		case ListingQualityRequestStatusClosed:
			return true
		}
		return false
	case ListingQualityRequestStatusSuspended:
		switch next {
		case ListingQualityRequestStatusClosed:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityRequest) MoveTo(next ListingQualityRequestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality request %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.Revision += 1
	return nil
}

func (l *ListingQualityRequest) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Label)
}

func (l *ListingQualityRequest) NetVolume() float64 {
	return math.Round((l.Ceiling+l.Weight)*100) / 100
}

func (l *ListingQualityRequest) Copy() *ListingQualityRequest {
	return &ListingQualityRequest{
		Code:     l.Code,
		Label:    l.Label,
		Weight:   l.Weight,
		Sequence: l.Sequence,
		Revision: l.Revision,
		Channel:  l.Channel,
		Aisle:    l.Aisle,
		Ceiling:  l.Ceiling,
		Score:    l.Score,
		Status:   l.Status,
	}
}

func (l *ListingQualityRequest) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewListingQualityRequest starts a listing quality request in status draft.
func NewListingQualityRequest(code string, label string) *ListingQualityRequest {
	return &ListingQualityRequest{
		Code:     code,
		Label:    label,
		Weight:   0.0,
		Sequence: 0,
		Revision: 0,
		Channel:  "",
		Aisle:    "",
		Ceiling:  0.0,
		Score:    0.0,
		Status:   ListingQualityRequestStatusDraft,
	}
}

// ListingQualityRequestRule is a rule a listing quality request must pass. Check returns its problems, or
// none.
type ListingQualityRequestRule interface {
	Check(item *ListingQualityRequest) []string
}

type ListingQualityRequestRevisionRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityRequestRule = (*ListingQualityRequestRevisionRangeRule)(nil)

func (l *ListingQualityRequestRevisionRangeRule) Check(item *ListingQualityRequest) []string {
	value := item.Revision
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("revision %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("revision %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityRequestAisleLengthRule struct {
	MaxLength int
}

var _ ListingQualityRequestRule = (*ListingQualityRequestAisleLengthRule)(nil)

func (l *ListingQualityRequestAisleLengthRule) Check(item *ListingQualityRequest) []string {
	size := len(item.Aisle)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityRequestRequiredAisleRule struct {
	Message string
}

var _ ListingQualityRequestRule = (*ListingQualityRequestRequiredAisleRule)(nil)

func (l *ListingQualityRequestRequiredAisleRule) Check(item *ListingQualityRequest) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityRequestValidator runs every rule of a listing quality request.
type ListingQualityRequestValidator struct {
	Rules []ListingQualityRequestRule
}

func (l *ListingQualityRequestValidator) Validate(item *ListingQualityRequest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *ListingQualityRequestValidator) RequireValid(item *ListingQualityRequest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityRequestValidator) ValidateAll(items []*ListingQualityRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityRequestValidator() *ListingQualityRequestValidator {
	return &ListingQualityRequestValidator{
		Rules: []ListingQualityRequestRule{
			&ListingQualityRequestRevisionRangeRule{Min: 255, Max: 3600},
			&ListingQualityRequestAisleLengthRule{MaxLength: 1000},
			&ListingQualityRequestRequiredAisleRule{Message: "listing quality request needs this field"},
		},
	}
}

// ListingQualityRequestStore keeps listing quality requests by code.
type ListingQualityRequestStore interface {
	Find(code string) (*ListingQualityRequest, bool)
	Save(item *ListingQualityRequest)
	Remove(code string) bool
	List() []*ListingQualityRequest
}

// MemoryListingQualityRequestStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityRequestStore struct {
	Items map[string]*ListingQualityRequest
	Order []string
}

var _ ListingQualityRequestStore = (*MemoryListingQualityRequestStore)(nil)

func (m *MemoryListingQualityRequestStore) Find(code string) (*ListingQualityRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityRequestStore) Save(item *ListingQualityRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityRequestStore) Remove(code string) bool {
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

func (m *MemoryListingQualityRequestStore) List() []*ListingQualityRequest {
	out := []*ListingQualityRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityRequestStore() ListingQualityRequestStore {
	return &MemoryListingQualityRequestStore{Items: map[string]*ListingQualityRequest{}, Order: []string{}}
}

// CachedListingQualityRequestStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityRequestStore struct {
	Inner  ListingQualityRequestStore
	Cache  *cache.TTLCache[*ListingQualityRequest]
	Hits   int
	Misses int
}

var _ ListingQualityRequestStore = (*CachedListingQualityRequestStore)(nil)

func (c *CachedListingQualityRequestStore) Find(code string) (*ListingQualityRequest, bool) {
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

func (c *CachedListingQualityRequestStore) Save(item *ListingQualityRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityRequestStore) List() []*ListingQualityRequest {
	return c.Inner.List()
}

func NewCachedListingQualityRequestStore(inner ListingQualityRequestStore, ttl int, clockValue clock.Clock) ListingQualityRequestStore {
	return &CachedListingQualityRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityRequest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityRequestQuery selects listing quality requests. Empty fields match all.
type ListingQualityRequestQuery struct {
	Channel  string
	MinScore float64
	Statuses []string
	Limit    int
}

func (l *ListingQualityRequestQuery) Matches(item *ListingQualityRequest) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.Score < l.MinScore {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityRequestQuery) Apply(items []*ListingQualityRequest) []*ListingQualityRequest {
	matched := collections.Filter(items, func(candidate *ListingQualityRequest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityRequests(store ListingQualityRequestStore, query *ListingQualityRequestQuery) []*ListingQualityRequest {
	return query.Apply(store.List())
}

func ListingQualityRequestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyListingQualityRequest names the band a listing quality request score falls in.
func ClassifyListingQualityRequest(score float64) string {
	if score < 59.4 {
		return "watch"
	}
	if score < 95.7 {
		return "ok"
	}
	return "low"
}

func MergeListingQualityRequestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeListingQualityRequestCode puts a listing quality request code in its canonical LQR- form.
func NormalizeListingQualityRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQR-") {
		return clean
	}
	return fmt.Sprintf("LQR-%v", strings.ReplaceAll(clean, " ", "-"))
}
