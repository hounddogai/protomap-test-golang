package exception

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RollingListingQualityPlanStatus where a rolling listing quality plan is in its life cycle.
type RollingListingQualityPlanStatus string

const (
	RollingListingQualityPlanStatusRequested RollingListingQualityPlanStatus = "requested"
	RollingListingQualityPlanStatusGranted   RollingListingQualityPlanStatus = "granted"
	RollingListingQualityPlanStatusRevoked   RollingListingQualityPlanStatus = "revoked"
	RollingListingQualityPlanStatusExpired   RollingListingQualityPlanStatus = "expired"
)

// RollingListingQualityPlan is a rolling listing quality plan. Its code is unique within a tenant.
type RollingListingQualityPlan struct {
	Code     string
	Label    string
	Visible  bool
	Ratio    float64
	Channel  string
	Revision int
	Status   RollingListingQualityPlanStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RollingListingQualityPlan) IsTerminal() bool {
	switch r.Status {
	case RollingListingQualityPlanStatusExpired:
		return true
	}
	return false
}

func (r *RollingListingQualityPlan) CanMoveTo(next RollingListingQualityPlanStatus) bool {
	switch r.Status {
	case RollingListingQualityPlanStatusRequested:
		switch next {
		case RollingListingQualityPlanStatusRevoked, RollingListingQualityPlanStatusExpired:
			return true
		}
		return false
	case RollingListingQualityPlanStatusGranted:
		switch next {
		case RollingListingQualityPlanStatusRevoked, RollingListingQualityPlanStatusExpired:
			return true
		}
		return false
	case RollingListingQualityPlanStatusRevoked:
		switch next {
		case RollingListingQualityPlanStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (r *RollingListingQualityPlan) MoveTo(next RollingListingQualityPlanStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("rolling listing quality plan %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	r.Revision += 1
	return nil
}

func (r *RollingListingQualityPlan) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", r.Code, r.Label)
}

func (r *RollingListingQualityPlan) WeightedLoad() float64 {
	return math.Round(r.Ratio*float64(r.Revision)*100) / 100
}

func (r *RollingListingQualityPlan) Copy() *RollingListingQualityPlan {
	return &RollingListingQualityPlan{
		Code:     r.Code,
		Label:    r.Label,
		Visible:  r.Visible,
		Ratio:    r.Ratio,
		Channel:  r.Channel,
		Revision: r.Revision,
		Status:   r.Status,
	}
}

func (r *RollingListingQualityPlan) GroupKey() string {
	return text.Normalize(r.Channel)
}

// NewRollingListingQualityPlan starts a rolling listing quality plan in status requested.
func NewRollingListingQualityPlan(code string, label string) *RollingListingQualityPlan {
	return &RollingListingQualityPlan{
		Code:     code,
		Label:    label,
		Visible:  false,
		Ratio:    0.0,
		Channel:  "",
		Revision: 0,
		Status:   RollingListingQualityPlanStatusRequested,
	}
}

// RollingListingQualityPlanStore keeps rolling listing quality plans by code.
type RollingListingQualityPlanStore interface {
	Find(code string) (*RollingListingQualityPlan, bool)
	Save(item *RollingListingQualityPlan)
	Remove(code string) bool
	List() []*RollingListingQualityPlan
}

// MemoryRollingListingQualityPlanStore keeps records in memory, in the order they were first saved.
type MemoryRollingListingQualityPlanStore struct {
	Items map[string]*RollingListingQualityPlan
	Order []string
}

var _ RollingListingQualityPlanStore = (*MemoryRollingListingQualityPlanStore)(nil)

func (m *MemoryRollingListingQualityPlanStore) Find(code string) (*RollingListingQualityPlan, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRollingListingQualityPlanStore) Save(item *RollingListingQualityPlan) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRollingListingQualityPlanStore) Remove(code string) bool {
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

func (m *MemoryRollingListingQualityPlanStore) List() []*RollingListingQualityPlan {
	out := []*RollingListingQualityPlan{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRollingListingQualityPlanStore() RollingListingQualityPlanStore {
	return &MemoryRollingListingQualityPlanStore{
		Items: map[string]*RollingListingQualityPlan{},
		Order: []string{},
	}
}

// CachedRollingListingQualityPlanStore serves reads from a short-lived cache in front of another store.
type CachedRollingListingQualityPlanStore struct {
	Inner  RollingListingQualityPlanStore
	Cache  *cache.TTLCache[*RollingListingQualityPlan]
	Hits   int
	Misses int
}

var _ RollingListingQualityPlanStore = (*CachedRollingListingQualityPlanStore)(nil)

func (c *CachedRollingListingQualityPlanStore) Find(code string) (*RollingListingQualityPlan, bool) {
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

func (c *CachedRollingListingQualityPlanStore) Save(item *RollingListingQualityPlan) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRollingListingQualityPlanStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRollingListingQualityPlanStore) List() []*RollingListingQualityPlan {
	return c.Inner.List()
}

func NewCachedRollingListingQualityPlanStore(inner RollingListingQualityPlanStore, ttl int, clockValue clock.Clock) RollingListingQualityPlanStore {
	return &CachedRollingListingQualityPlanStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RollingListingQualityPlan](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RollingListingQualityPlanQuery selects rolling listing quality plans. Empty fields match all.
type RollingListingQualityPlanQuery struct {
	Channel  string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (r *RollingListingQualityPlanQuery) Matches(item *RollingListingQualityPlan) bool {
	if r.Channel != "" && text.Normalize(item.Channel) != text.Normalize(r.Channel) {
		return false
	}
	if item.Ratio < r.MinRatio {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RollingListingQualityPlanQuery) Apply(items []*RollingListingQualityPlan) []*RollingListingQualityPlan {
	matched := collections.Filter(items, func(candidate *RollingListingQualityPlan) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRollingListingQualityPlans(store RollingListingQualityPlanStore, query *RollingListingQualityPlanQuery) []*RollingListingQualityPlan {
	return query.Apply(store.List())
}

// RollingListingQualityPlanView how screens and exports show a rolling listing quality plan.
type RollingListingQualityPlanView struct {
	CodeText    string
	Label       string
	Visible     string
	RatioText   string
	Channel     string
	Revision    string
	StatusLabel string
}

func ToRollingListingQualityPlanView(item *RollingListingQualityPlan) *RollingListingQualityPlanView {
	return &RollingListingQualityPlanView{
		CodeText:    text.Truncate(item.Code, 80),
		Label:       item.Label,
		Visible:     fmt.Sprintf("%v", item.Visible),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Channel:     item.Channel,
		Revision:    strconv.Itoa(item.Revision),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToRollingListingQualityPlanViews(items []*RollingListingQualityPlan) []*RollingListingQualityPlanView {
	views := []*RollingListingQualityPlanView{}
	for _, item := range items {
		views = append(views, ToRollingListingQualityPlanView(item))
	}
	return views
}

func SumRollingListingQualityPlanView(view *RollingListingQualityPlanView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	return parsedRatio + float64(parsedRevision), nil
}

// RollingListingQualityPlanReport totals of rolling listing quality plans by channel.
type RollingListingQualityPlanReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RollingListingQualityPlanReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RollingListingQualityPlanReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRollingListingQualityPlanReport(title string, items []*RollingListingQualityPlan, clockValue clock.Clock) *RollingListingQualityPlanReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &RollingListingQualityPlanReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeRollingListingQualityPlanLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func RollingListingQualityPlanBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyRollingListingQualityPlan names the band a rolling listing quality plan score falls in.
func ClassifyRollingListingQualityPlan(score float64) string {
	if score < 39.4 {
		return "high"
	}
	if score < 91.9 {
		return "minimal"
	}
	return "ok"
}

func RollingListingQualityPlanWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.04
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
