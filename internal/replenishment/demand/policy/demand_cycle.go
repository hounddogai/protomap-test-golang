package policy

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DemandCycleStatus where a demand cycle is in its life cycle.
type DemandCycleStatus string

const (
	DemandCycleStatusIdle     DemandCycleStatus = "idle"
	DemandCycleStatusWarming  DemandCycleStatus = "warming"
	DemandCycleStatusReady    DemandCycleStatus = "ready"
	DemandCycleStatusDraining DemandCycleStatus = "draining"
	DemandCycleStatusStopped  DemandCycleStatus = "stopped"
)

// DemandCycle is a demand cycle. Its code is unique within a tenant.
type DemandCycle struct {
	Code         string
	Title        string
	Region       string
	Tags         []string
	FloorValue   float64
	LeadTimeDays int
	ExternalRef  string
	UnitPrice    float64
	Checksum     string
	Status       DemandCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DemandCycle) IsTerminal() bool {
	switch d.Status {
	case DemandCycleStatusStopped:
		return true
	}
	return false
}

func (d *DemandCycle) CanMoveTo(next DemandCycleStatus) bool {
	switch d.Status {
	case DemandCycleStatusIdle:
		return next == DemandCycleStatusDraining
	case DemandCycleStatusWarming:
		return next == DemandCycleStatusReady
	case DemandCycleStatusReady:
		switch next {
		case DemandCycleStatusDraining, DemandCycleStatusStopped:
			return true
		}
		return false
	case DemandCycleStatusDraining:
		switch next {
		case DemandCycleStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (d *DemandCycle) MoveTo(next DemandCycleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("demand cycle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DemandCycle) Label() string {
	return fmt.Sprintf("%v / %v", d.Code, d.Title)
}

func (d *DemandCycle) HasTag(tag string) bool {
	for _, candidate := range d.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (d *DemandCycle) NetExposure() float64 {
	return math.Round((d.FloorValue+float64(d.LeadTimeDays))*100) / 100
}

func (d *DemandCycle) Copy() *DemandCycle {
	return &DemandCycle{
		Code:         d.Code,
		Title:        d.Title,
		Region:       d.Region,
		Tags:         d.Tags,
		FloorValue:   d.FloorValue,
		LeadTimeDays: d.LeadTimeDays,
		ExternalRef:  d.ExternalRef,
		UnitPrice:    d.UnitPrice,
		Checksum:     d.Checksum,
		Status:       d.Status,
	}
}

func (d *DemandCycle) GroupKey() string {
	return text.Normalize(d.Region)
}

// NewDemandCycle starts a demand cycle in status idle.
func NewDemandCycle(code string, title string) *DemandCycle {
	return &DemandCycle{
		Code:         code,
		Title:        title,
		Region:       "",
		Tags:         []string{},
		FloorValue:   0.0,
		LeadTimeDays: 0,
		ExternalRef:  "",
		UnitPrice:    0.0,
		Checksum:     "",
		Status:       DemandCycleStatusIdle,
	}
}

// DemandCycleStore keeps demand cycles by code.
type DemandCycleStore interface {
	Find(code string) (*DemandCycle, bool)
	Save(item *DemandCycle)
	Remove(code string) bool
	List() []*DemandCycle
}

// MemoryDemandCycleStore keeps records in memory, in the order they were first saved.
type MemoryDemandCycleStore struct {
	Items map[string]*DemandCycle
	Order []string
}

var _ DemandCycleStore = (*MemoryDemandCycleStore)(nil)

func (m *MemoryDemandCycleStore) Find(code string) (*DemandCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDemandCycleStore) Save(item *DemandCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDemandCycleStore) Remove(code string) bool {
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

func (m *MemoryDemandCycleStore) List() []*DemandCycle {
	out := []*DemandCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDemandCycleStore() DemandCycleStore {
	return &MemoryDemandCycleStore{Items: map[string]*DemandCycle{}, Order: []string{}}
}

// CachedDemandCycleStore serves reads from a short-lived cache in front of another store.
type CachedDemandCycleStore struct {
	Inner  DemandCycleStore
	Cache  *cache.TTLCache[*DemandCycle]
	Hits   int
	Misses int
}

var _ DemandCycleStore = (*CachedDemandCycleStore)(nil)

func (c *CachedDemandCycleStore) Find(code string) (*DemandCycle, bool) {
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

func (c *CachedDemandCycleStore) Save(item *DemandCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDemandCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDemandCycleStore) List() []*DemandCycle {
	return c.Inner.List()
}

func NewCachedDemandCycleStore(inner DemandCycleStore, ttl int, clockValue clock.Clock) DemandCycleStore {
	return &CachedDemandCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DemandCycle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DemandCycleQuery selects demand cycles. Empty fields match all.
type DemandCycleQuery struct {
	Region          string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DemandCycleQuery) Matches(item *DemandCycle) bool {
	if d.Region != "" && text.Normalize(item.Region) != text.Normalize(d.Region) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DemandCycleQuery) Apply(items []*DemandCycle) []*DemandCycle {
	matched := collections.Filter(items, func(candidate *DemandCycle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDemandCycles(store DemandCycleStore, query *DemandCycleQuery) []*DemandCycle {
	return query.Apply(store.List())
}

// DemandCycleView how screens and exports show a demand cycle.
type DemandCycleView struct {
	Code           string
	TitleText      string
	RegionText     string
	FloorValueText string
	LeadTimeDays   string
	ExternalRef    string
	UnitPriceText  string
	ChecksumText   string
	StatusLabel    string
}

func ToDemandCycleView(item *DemandCycle) *DemandCycleView {
	return &DemandCycleView{
		Code:           item.Code,
		TitleText:      item.Title,
		RegionText:     item.Region,
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		LeadTimeDays:   strconv.Itoa(item.LeadTimeDays),
		ExternalRef:    item.ExternalRef,
		UnitPriceText:  strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		ChecksumText:   text.Truncate(item.Checksum, 40),
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToDemandCycleViews(items []*DemandCycle) []*DemandCycleView {
	views := []*DemandCycleView{}
	for _, item := range items {
		views = append(views, ToDemandCycleView(item))
	}
	return views
}

func SumDemandCycleView(view *DemandCycleView) (float64, error) {
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedFloorValue + float64(parsedLeadTimeDays) + parsedUnitPrice, nil
}

func DemandCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeDemandCycle runs the default retry policy against a probe that succeeds late.
func ProbeDemandCycle() int {
	policyValue := retry.DefaultPolicy("demand-cycle")
	calls := 0
	used, err := policyValue.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeDemandCycleCode puts a demand cycle code in its canonical DC- form.
func NormalizeDemandCycleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DC-") {
		return clean
	}
	return fmt.Sprintf("DC-%v", strings.ReplaceAll(clean, " ", "-"))
}
