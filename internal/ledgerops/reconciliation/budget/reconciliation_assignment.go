package budget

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ReconciliationAssignmentStatus where a reconciliation assignment is in its life cycle.
type ReconciliationAssignmentStatus string

const (
	ReconciliationAssignmentStatusCreated   ReconciliationAssignmentStatus = "created"
	ReconciliationAssignmentStatusValidated ReconciliationAssignmentStatus = "validated"
	ReconciliationAssignmentStatusPublished ReconciliationAssignmentStatus = "published"
	ReconciliationAssignmentStatusRetired   ReconciliationAssignmentStatus = "retired"
)

// ReconciliationAssignment is a reconciliation assignment as the reconciliation team keeps it.
type ReconciliationAssignment struct {
	Code       string
	Title      string
	Minimum    float64
	UnitPrice  float64
	Source     string
	Archived   bool
	EndsAt     int
	Channel    string
	Attributes map[string]string
	VendorID   string
	Rate       float64
	Status     ReconciliationAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *ReconciliationAssignment) IsTerminal() bool {
	switch r.Status {
	case ReconciliationAssignmentStatusRetired:
		return true
	}
	return false
}

func (r *ReconciliationAssignment) CanMoveTo(next ReconciliationAssignmentStatus) bool {
	switch r.Status {
	case ReconciliationAssignmentStatusCreated:
		switch next {
		case ReconciliationAssignmentStatusValidated:
			return true
		}
		return false
	case ReconciliationAssignmentStatusValidated:
		switch next {
		case ReconciliationAssignmentStatusPublished:
			return true
		}
		return false
	case ReconciliationAssignmentStatusPublished:
		switch next {
		case ReconciliationAssignmentStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (r *ReconciliationAssignment) MoveTo(next ReconciliationAssignmentStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("reconciliation assignment %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.EndsAt = int(time.Now().Unix())
	return nil
}

func (r *ReconciliationAssignment) Label() string {
	return fmt.Sprintf("%v %v", "reconciliation assignment", r.Code)
}

func (r *ReconciliationAssignment) Attribute(key string, fallback string) string {
	found, ok := r.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (r *ReconciliationAssignment) AdjustedVolume() float64 {
	return math.Round((r.UnitPrice-r.Rate)*100) / 100
}

func (r *ReconciliationAssignment) Copy() *ReconciliationAssignment {
	return &ReconciliationAssignment{
		Code:       r.Code,
		Title:      r.Title,
		Minimum:    r.Minimum,
		UnitPrice:  r.UnitPrice,
		Source:     r.Source,
		Archived:   r.Archived,
		EndsAt:     r.EndsAt,
		Channel:    r.Channel,
		Attributes: r.Attributes,
		VendorID:   r.VendorID,
		Rate:       r.Rate,
		Status:     r.Status,
	}
}

func (r *ReconciliationAssignment) GroupKey() string {
	return text.Normalize(r.Source)
}

// NewReconciliationAssignment starts a reconciliation assignment in status created.
func NewReconciliationAssignment(code string, title string) *ReconciliationAssignment {
	return &ReconciliationAssignment{
		Code:       code,
		Title:      title,
		Minimum:    0.0,
		UnitPrice:  0.0,
		Source:     "",
		Archived:   false,
		EndsAt:     0,
		Channel:    "",
		Attributes: map[string]string{},
		VendorID:   "",
		Rate:       0.0,
		Status:     ReconciliationAssignmentStatusCreated,
	}
}

// ReconciliationAssignmentStore keeps reconciliation assignments by code.
type ReconciliationAssignmentStore interface {
	Find(code string) (*ReconciliationAssignment, bool)
	Save(item *ReconciliationAssignment)
	Remove(code string) bool
	List() []*ReconciliationAssignment
}

// MemoryReconciliationAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryReconciliationAssignmentStore struct {
	Items map[string]*ReconciliationAssignment
	Order []string
}

var _ ReconciliationAssignmentStore = (*MemoryReconciliationAssignmentStore)(nil)

func (m *MemoryReconciliationAssignmentStore) Find(code string) (*ReconciliationAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryReconciliationAssignmentStore) Save(item *ReconciliationAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryReconciliationAssignmentStore) Remove(code string) bool {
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

func (m *MemoryReconciliationAssignmentStore) List() []*ReconciliationAssignment {
	out := []*ReconciliationAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryReconciliationAssignmentStore() ReconciliationAssignmentStore {
	return &MemoryReconciliationAssignmentStore{
		Items: map[string]*ReconciliationAssignment{},
		Order: []string{},
	}
}

// CachedReconciliationAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedReconciliationAssignmentStore struct {
	Inner  ReconciliationAssignmentStore
	Cache  *cache.TTLCache[*ReconciliationAssignment]
	Hits   int
	Misses int
}

var _ ReconciliationAssignmentStore = (*CachedReconciliationAssignmentStore)(nil)

func (c *CachedReconciliationAssignmentStore) Find(code string) (*ReconciliationAssignment, bool) {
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

func (c *CachedReconciliationAssignmentStore) Save(item *ReconciliationAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedReconciliationAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedReconciliationAssignmentStore) List() []*ReconciliationAssignment {
	return c.Inner.List()
}

func NewCachedReconciliationAssignmentStore(inner ReconciliationAssignmentStore, ttl int, clockValue clock.Clock) ReconciliationAssignmentStore {
	return &CachedReconciliationAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ReconciliationAssignment](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ReconciliationAssignmentQuery selects reconciliation assignments. Empty fields match all.
type ReconciliationAssignmentQuery struct {
	Source   string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (r *ReconciliationAssignmentQuery) Matches(item *ReconciliationAssignment) bool {
	if r.Source != "" && text.Normalize(item.Source) != text.Normalize(r.Source) {
		return false
	}
	if item.Rate < r.MinRate {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *ReconciliationAssignmentQuery) Apply(items []*ReconciliationAssignment) []*ReconciliationAssignment {
	matched := collections.Filter(items, func(candidate *ReconciliationAssignment) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindReconciliationAssignments(store ReconciliationAssignmentStore, query *ReconciliationAssignmentQuery) []*ReconciliationAssignment {
	return query.Apply(store.List())
}

// ReconciliationAssignmentView how screens and exports show a reconciliation assignment.
type ReconciliationAssignmentView struct {
	Code          string
	Title         string
	MinimumText   string
	UnitPriceText string
	SourceText    string
	Archived      string
	EndsAt        string
	Channel       string
	VendorID      string
	Rate          string
	StatusLabel   string
}

func ToReconciliationAssignmentView(item *ReconciliationAssignment) *ReconciliationAssignmentView {
	return &ReconciliationAssignmentView{
		Code:          text.Truncate(item.Code, 120),
		Title:         item.Title,
		MinimumText:   strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		SourceText:    text.Truncate(item.Source, 40),
		Archived:      fmt.Sprintf("%v", item.Archived),
		EndsAt:        strconv.Itoa(item.EndsAt),
		Channel:       text.Truncate(item.Channel, 64),
		VendorID:      text.Truncate(item.VendorID, 120),
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToReconciliationAssignmentViews(items []*ReconciliationAssignment) []*ReconciliationAssignmentView {
	views := []*ReconciliationAssignmentView{}
	for _, item := range items {
		views = append(views, ToReconciliationAssignmentView(item))
	}
	return views
}

func SumReconciliationAssignmentView(view *ReconciliationAssignmentView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return parsedMinimum + parsedUnitPrice + float64(parsedEndsAt), nil
}

// ClassifyReconciliationAssignment names the band a reconciliation assignment score falls in.
func ClassifyReconciliationAssignment(score float64) string {
	if score < 1.0 {
		return "minimal"
	}
	if score < 50.3 {
		return "ok"
	}
	if score < 54.9 {
		return "critical"
	}
	if score < 88.9 {
		return "low"
	}
	return "high"
}

func ReconciliationAssignmentWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.97
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func ReconciliationAssignmentSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}
