package claim

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerManifestStatus where a cash drawer manifest is in its life cycle.
type CashDrawerManifestStatus string

const (
	CashDrawerManifestStatusProposed  CashDrawerManifestStatus = "proposed"
	CashDrawerManifestStatusApproved  CashDrawerManifestStatus = "approved"
	CashDrawerManifestStatusRejected  CashDrawerManifestStatus = "rejected"
	CashDrawerManifestStatusWithdrawn CashDrawerManifestStatus = "withdrawn"
)

// CashDrawerManifest is a cash drawer manifest as the cash drawer team keeps it.
type CashDrawerManifest struct {
	Code            string
	Name            string
	Channel         string
	DurationMinutes int
	Checksum        string
	Approved        bool
	Status          CashDrawerManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerManifest) IsTerminal() bool {
	switch c.Status {
	case CashDrawerManifestStatusWithdrawn:
		return true
	}
	return false
}

func (c *CashDrawerManifest) CanMoveTo(next CashDrawerManifestStatus) bool {
	switch c.Status {
	case CashDrawerManifestStatusProposed:
		return next == CashDrawerManifestStatusApproved
	case CashDrawerManifestStatusApproved:
		switch next {
		case CashDrawerManifestStatusRejected, CashDrawerManifestStatusWithdrawn:
			return true
		}
		return false
	case CashDrawerManifestStatusRejected:
		return next == CashDrawerManifestStatusWithdrawn
	}
	return false
}

func (c *CashDrawerManifest) MoveTo(next CashDrawerManifestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer manifest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerManifest) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Name)
}

func (c *CashDrawerManifest) MeasuredValue() float64 {
	return float64(c.DurationMinutes)
}

func (c *CashDrawerManifest) Copy() *CashDrawerManifest {
	return &CashDrawerManifest{
		Code:            c.Code,
		Name:            c.Name,
		Channel:         c.Channel,
		DurationMinutes: c.DurationMinutes,
		Checksum:        c.Checksum,
		Approved:        c.Approved,
		Status:          c.Status,
	}
}

func (c *CashDrawerManifest) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCashDrawerManifest starts a cash drawer manifest in status proposed.
func NewCashDrawerManifest(code string, name string) *CashDrawerManifest {
	return &CashDrawerManifest{
		Code:            code,
		Name:            name,
		Channel:         "",
		DurationMinutes: 0,
		Checksum:        "",
		Approved:        false,
		Status:          CashDrawerManifestStatusProposed,
	}
}

// CashDrawerManifestStore keeps cash drawer manifests by code.
type CashDrawerManifestStore interface {
	Find(code string) (*CashDrawerManifest, bool)
	Save(item *CashDrawerManifest)
	Remove(code string) bool
	List() []*CashDrawerManifest
}

// MemoryCashDrawerManifestStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerManifestStore struct {
	Items map[string]*CashDrawerManifest
	Order []string
}

var _ CashDrawerManifestStore = (*MemoryCashDrawerManifestStore)(nil)

func (m *MemoryCashDrawerManifestStore) Find(code string) (*CashDrawerManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerManifestStore) Save(item *CashDrawerManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerManifestStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerManifestStore) List() []*CashDrawerManifest {
	out := []*CashDrawerManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerManifestStore() CashDrawerManifestStore {
	return &MemoryCashDrawerManifestStore{Items: map[string]*CashDrawerManifest{}, Order: []string{}}
}

// CachedCashDrawerManifestStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerManifestStore struct {
	Inner  CashDrawerManifestStore
	Cache  *cache.TTLCache[*CashDrawerManifest]
	Hits   int
	Misses int
}

var _ CashDrawerManifestStore = (*CachedCashDrawerManifestStore)(nil)

func (c *CachedCashDrawerManifestStore) Find(code string) (*CashDrawerManifest, bool) {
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

func (c *CachedCashDrawerManifestStore) Save(item *CashDrawerManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerManifestStore) List() []*CashDrawerManifest {
	return c.Inner.List()
}

func NewCachedCashDrawerManifestStore(inner CashDrawerManifestStore, ttl int, clockValue clock.Clock) CashDrawerManifestStore {
	return &CachedCashDrawerManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerManifest](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerManifestQuery selects cash drawer manifests. Empty fields match all.
type CashDrawerManifestQuery struct {
	Channel            string
	MinDurationMinutes int
	Statuses           []string
	Limit              int
}

func (c *CashDrawerManifestQuery) Matches(item *CashDrawerManifest) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.DurationMinutes < c.MinDurationMinutes {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerManifestQuery) Apply(items []*CashDrawerManifest) []*CashDrawerManifest {
	matched := collections.Filter(items, func(candidate *CashDrawerManifest) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerManifests(store CashDrawerManifestStore, query *CashDrawerManifestQuery) []*CashDrawerManifest {
	return query.Apply(store.List())
}

// CashDrawerManifestAdjuster is one step of the cash drawer manifest calculation.
type CashDrawerManifestAdjuster interface {
	Describe() string
	Adjust(item *CashDrawerManifest, value float64) float64
}

type CashDrawerManifestDurationMinutesOffsetAdjuster struct {
	Weight float64
}

var _ CashDrawerManifestAdjuster = (*CashDrawerManifestDurationMinutesOffsetAdjuster)(nil)

func (c *CashDrawerManifestDurationMinutesOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus duration minutes times %v", c.Weight)
}

func (c *CashDrawerManifestDurationMinutesOffsetAdjuster) Adjust(item *CashDrawerManifest, value float64) float64 {
	return value + float64(item.DurationMinutes)*c.Weight
}

type CapCashDrawerManifestAdjuster struct {
	Cap float64
}

var _ CashDrawerManifestAdjuster = (*CapCashDrawerManifestAdjuster)(nil)

func (c *CapCashDrawerManifestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCashDrawerManifestAdjuster) Adjust(item *CashDrawerManifest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingCashDrawerManifestAdjuster struct {
	Step float64
}

var _ CashDrawerManifestAdjuster = (*RoundingCashDrawerManifestAdjuster)(nil)

func (r *RoundingCashDrawerManifestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerManifestAdjuster) Adjust(item *CashDrawerManifest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CashDrawerManifestEngine runs the cash drawer manifest steps in order and keeps a trace of each.
type CashDrawerManifestEngine struct {
	Steps   []CashDrawerManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerManifestEngine) Price(item *CashDrawerManifest) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CashDrawerManifestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerManifestEngine) EvaluateAll(items []*CashDrawerManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCashDrawerManifestEngine() *CashDrawerManifestEngine {
	return &CashDrawerManifestEngine{
		Steps: []CashDrawerManifestAdjuster{
			&CashDrawerManifestDurationMinutesOffsetAdjuster{Weight: 1.19},
			&CapCashDrawerManifestAdjuster{Cap: 7450.0},
			&RoundingCashDrawerManifestAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 57228.8,
	}
}

// CashDrawerManifestView how screens and exports show a cash drawer manifest.
type CashDrawerManifestView struct {
	Code                string
	Name                string
	Channel             string
	DurationMinutesText string
	Checksum            string
	Approved            string
	StatusLabel         string
}

func ToCashDrawerManifestView(item *CashDrawerManifest) *CashDrawerManifestView {
	return &CashDrawerManifestView{
		Code:                item.Code,
		Name:                item.Name,
		Channel:             item.Channel,
		DurationMinutesText: strconv.Itoa(item.DurationMinutes),
		Checksum:            item.Checksum,
		Approved:            fmt.Sprintf("%v", item.Approved),
		StatusLabel:         strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerManifestViews(items []*CashDrawerManifest) []*CashDrawerManifestView {
	views := []*CashDrawerManifestView{}
	for _, item := range items {
		views = append(views, ToCashDrawerManifestView(item))
	}
	return views
}

func SumCashDrawerManifestView(view *CashDrawerManifestView) (float64, error) {
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutesText)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	return float64(parsedDurationMinutes), nil
}

func MergeCashDrawerManifestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyCashDrawerManifest names the band a cash drawer manifest score falls in.
func ClassifyCashDrawerManifest(score float64) string {
	if score < 54.4 {
		return "high"
	}
	if score < 67.6 {
		return "critical"
	}
	if score < 73.0 {
		return "minimal"
	}
	if score < 88.2 {
		return "medium"
	}
	return "low"
}
