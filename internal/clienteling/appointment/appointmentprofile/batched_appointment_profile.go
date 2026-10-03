// Package appointmentprofile holds the batched appointment profile records of clienteling's appointment work,
// and the rules, stores, and calculations around them.
package appointmentprofile

import (
	"fmt"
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

// BatchedAppointmentProfileStatus where a batched appointment profile is in its life cycle.
type BatchedAppointmentProfileStatus string

const (
	BatchedAppointmentProfileStatusIdle     BatchedAppointmentProfileStatus = "idle"
	BatchedAppointmentProfileStatusWarming  BatchedAppointmentProfileStatus = "warming"
	BatchedAppointmentProfileStatusReady    BatchedAppointmentProfileStatus = "ready"
	BatchedAppointmentProfileStatusDraining BatchedAppointmentProfileStatus = "draining"
	BatchedAppointmentProfileStatusStopped  BatchedAppointmentProfileStatus = "stopped"
)

// BatchedAppointmentProfile is a batched appointment profile as the appointment team keeps it.
type BatchedAppointmentProfile struct {
	Code      string
	Title     string
	Threshold float64
	Category  string
	Active    bool
	Label     string
	Status    BatchedAppointmentProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BatchedAppointmentProfile) IsTerminal() bool {
	switch b.Status {
	case BatchedAppointmentProfileStatusStopped:
		return true
	}
	return false
}

func (b *BatchedAppointmentProfile) CanMoveTo(next BatchedAppointmentProfileStatus) bool {
	switch b.Status {
	case BatchedAppointmentProfileStatusIdle:
		switch next {
		case BatchedAppointmentProfileStatusWarming, BatchedAppointmentProfileStatusDraining:
			return true
		}
		return false
	case BatchedAppointmentProfileStatusWarming:
		return next == BatchedAppointmentProfileStatusDraining || next == BatchedAppointmentProfileStatusStopped
	case BatchedAppointmentProfileStatusReady:
		return next == BatchedAppointmentProfileStatusDraining || next == BatchedAppointmentProfileStatusStopped
	case BatchedAppointmentProfileStatusDraining:
		switch next {
		case BatchedAppointmentProfileStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (b *BatchedAppointmentProfile) MoveTo(next BatchedAppointmentProfileStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("batched appointment profile %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	return nil
}

func (b *BatchedAppointmentProfile) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "batched appointment profile", b.Code)
}

func (b *BatchedAppointmentProfile) MeasuredValue() float64 {
	return b.Threshold
}

func (b *BatchedAppointmentProfile) Copy() *BatchedAppointmentProfile {
	return &BatchedAppointmentProfile{
		Code:      b.Code,
		Title:     b.Title,
		Threshold: b.Threshold,
		Category:  b.Category,
		Active:    b.Active,
		Label:     b.Label,
		Status:    b.Status,
	}
}

func (b *BatchedAppointmentProfile) GroupKey() string {
	return text.Normalize(b.Category)
}

// NewBatchedAppointmentProfile starts a batched appointment profile in status idle.
func NewBatchedAppointmentProfile(code string, title string) *BatchedAppointmentProfile {
	return &BatchedAppointmentProfile{
		Code:      code,
		Title:     title,
		Threshold: 0.0,
		Category:  "",
		Active:    false,
		Label:     "",
		Status:    BatchedAppointmentProfileStatusIdle,
	}
}

// BatchedAppointmentProfileStore keeps batched appointment profiles by code.
type BatchedAppointmentProfileStore interface {
	Find(code string) (*BatchedAppointmentProfile, bool)
	Save(item *BatchedAppointmentProfile)
	Remove(code string) bool
	List() []*BatchedAppointmentProfile
}

// MemoryBatchedAppointmentProfileStore keeps records in memory, in the order they were first saved.
type MemoryBatchedAppointmentProfileStore struct {
	Items map[string]*BatchedAppointmentProfile
	Order []string
}

var _ BatchedAppointmentProfileStore = (*MemoryBatchedAppointmentProfileStore)(nil)

func (m *MemoryBatchedAppointmentProfileStore) Find(code string) (*BatchedAppointmentProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBatchedAppointmentProfileStore) Save(item *BatchedAppointmentProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBatchedAppointmentProfileStore) Remove(code string) bool {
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

func (m *MemoryBatchedAppointmentProfileStore) List() []*BatchedAppointmentProfile {
	out := []*BatchedAppointmentProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBatchedAppointmentProfileStore() BatchedAppointmentProfileStore {
	return &MemoryBatchedAppointmentProfileStore{
		Items: map[string]*BatchedAppointmentProfile{},
		Order: []string{},
	}
}

// CachedBatchedAppointmentProfileStore serves reads from a short-lived cache in front of another store.
type CachedBatchedAppointmentProfileStore struct {
	Inner  BatchedAppointmentProfileStore
	Cache  *cache.TTLCache[*BatchedAppointmentProfile]
	Hits   int
	Misses int
}

var _ BatchedAppointmentProfileStore = (*CachedBatchedAppointmentProfileStore)(nil)

func (c *CachedBatchedAppointmentProfileStore) Find(code string) (*BatchedAppointmentProfile, bool) {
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

func (c *CachedBatchedAppointmentProfileStore) Save(item *BatchedAppointmentProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBatchedAppointmentProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBatchedAppointmentProfileStore) List() []*BatchedAppointmentProfile {
	return c.Inner.List()
}

func NewCachedBatchedAppointmentProfileStore(inner BatchedAppointmentProfileStore, ttl int, clockValue clock.Clock) BatchedAppointmentProfileStore {
	return &CachedBatchedAppointmentProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BatchedAppointmentProfile](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BatchedAppointmentProfileQuery selects batched appointment profiles. Empty fields match all.
type BatchedAppointmentProfileQuery struct {
	Category     string
	MinThreshold float64
	Statuses     []string
	Limit        int
}

func (b *BatchedAppointmentProfileQuery) Matches(item *BatchedAppointmentProfile) bool {
	if b.Category != "" && text.Normalize(item.Category) != text.Normalize(b.Category) {
		return false
	}
	if item.Threshold < b.MinThreshold {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BatchedAppointmentProfileQuery) Apply(items []*BatchedAppointmentProfile) []*BatchedAppointmentProfile {
	matched := collections.Filter(items, func(candidate *BatchedAppointmentProfile) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBatchedAppointmentProfiles(store BatchedAppointmentProfileStore, query *BatchedAppointmentProfileQuery) []*BatchedAppointmentProfile {
	return query.Apply(store.List())
}

// BatchedAppointmentProfileView how screens and exports show a batched appointment profile.
type BatchedAppointmentProfileView struct {
	CodeText      string
	Title         string
	ThresholdText string
	Category      string
	ActiveText    string
	Label         string
	StatusLabel   string
}

func ToBatchedAppointmentProfileView(item *BatchedAppointmentProfile) *BatchedAppointmentProfileView {
	return &BatchedAppointmentProfileView{
		CodeText:      item.Code,
		Title:         item.Title,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Category:      item.Category,
		ActiveText:    fmt.Sprintf("%v", item.Active),
		Label:         item.Label,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBatchedAppointmentProfileViews(items []*BatchedAppointmentProfile) []*BatchedAppointmentProfileView {
	views := []*BatchedAppointmentProfileView{}
	for _, item := range items {
		views = append(views, ToBatchedAppointmentProfileView(item))
	}
	return views
}

func SumBatchedAppointmentProfileView(view *BatchedAppointmentProfileView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedThreshold, nil
}

func BatchedAppointmentProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeBatchedAppointmentProfile runs the default retry policy against a probe that succeeds late.
func ProbeBatchedAppointmentProfile() int {
	policy := retry.DefaultPolicy("batched-appointment-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeBatchedAppointmentProfileLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeBatchedAppointmentProfileCode puts a batched appointment profile code in its canonical BAP- form.
func NormalizeBatchedAppointmentProfileCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BAP-") {
		return clean
	}
	return fmt.Sprintf("BAP-%v", strings.ReplaceAll(clean, " ", "-"))
}
