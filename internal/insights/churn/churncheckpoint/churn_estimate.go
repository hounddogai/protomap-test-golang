package churncheckpoint

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChurnEstimateStatus where a churn estimate is in its life cycle.
type ChurnEstimateStatus string

const (
	ChurnEstimateStatusCreated   ChurnEstimateStatus = "created"
	ChurnEstimateStatusValidated ChurnEstimateStatus = "validated"
	ChurnEstimateStatusPublished ChurnEstimateStatus = "published"
	ChurnEstimateStatusRetired   ChurnEstimateStatus = "retired"
)

// ChurnEstimate is the record of a churn estimate and its current status.
type ChurnEstimate struct {
	Code      string
	Title     string
	Channel   string
	ShelfCode string
	Sequence  int
	TaxCode   string
	Checksum  string
	StartsAt  int
	Region    string
	Status    ChurnEstimateStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChurnEstimate) IsTerminal() bool {
	switch c.Status {
	case ChurnEstimateStatusRetired:
		return true
	}
	return false
}

func (c *ChurnEstimate) CanMoveTo(next ChurnEstimateStatus) bool {
	switch c.Status {
	case ChurnEstimateStatusCreated:
		return next == ChurnEstimateStatusValidated
	case ChurnEstimateStatusValidated:
		switch next {
		case ChurnEstimateStatusPublished:
			return true
		}
		return false
	case ChurnEstimateStatusPublished:
		switch next {
		case ChurnEstimateStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *ChurnEstimate) MoveTo(next ChurnEstimateStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("churn estimate %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.StartsAt = int(time.Now().Unix())
	return nil
}

func (c *ChurnEstimate) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *ChurnEstimate) EffectiveExposure() float64 {
	return math.Round((float64(c.Sequence)+float64(c.StartsAt))*100) / 100
}

func (c *ChurnEstimate) Copy() *ChurnEstimate {
	return &ChurnEstimate{
		Code:      c.Code,
		Title:     c.Title,
		Channel:   c.Channel,
		ShelfCode: c.ShelfCode,
		Sequence:  c.Sequence,
		TaxCode:   c.TaxCode,
		Checksum:  c.Checksum,
		StartsAt:  c.StartsAt,
		Region:    c.Region,
		Status:    c.Status,
	}
}

func (c *ChurnEstimate) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewChurnEstimate starts a churn estimate in status created.
func NewChurnEstimate(code string, title string) *ChurnEstimate {
	return &ChurnEstimate{
		Code:      code,
		Title:     title,
		Channel:   "",
		ShelfCode: "",
		Sequence:  0,
		TaxCode:   "",
		Checksum:  "",
		StartsAt:  0,
		Region:    "",
		Status:    ChurnEstimateStatusCreated,
	}
}

// ChurnEstimateStore keeps churn estimates by code.
type ChurnEstimateStore interface {
	Find(code string) (*ChurnEstimate, bool)
	Save(item *ChurnEstimate)
	Remove(code string) bool
	List() []*ChurnEstimate
}

// MemoryChurnEstimateStore keeps records in memory, in the order they were first saved.
type MemoryChurnEstimateStore struct {
	Items map[string]*ChurnEstimate
	Order []string
}

var _ ChurnEstimateStore = (*MemoryChurnEstimateStore)(nil)

func (m *MemoryChurnEstimateStore) Find(code string) (*ChurnEstimate, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChurnEstimateStore) Save(item *ChurnEstimate) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChurnEstimateStore) Remove(code string) bool {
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

func (m *MemoryChurnEstimateStore) List() []*ChurnEstimate {
	out := []*ChurnEstimate{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChurnEstimateStore() ChurnEstimateStore {
	return &MemoryChurnEstimateStore{Items: map[string]*ChurnEstimate{}, Order: []string{}}
}

// CachedChurnEstimateStore serves reads from a short-lived cache in front of another store.
type CachedChurnEstimateStore struct {
	Inner  ChurnEstimateStore
	Cache  *cache.TTLCache[*ChurnEstimate]
	Hits   int
	Misses int
}

var _ ChurnEstimateStore = (*CachedChurnEstimateStore)(nil)

func (c *CachedChurnEstimateStore) Find(code string) (*ChurnEstimate, bool) {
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

func (c *CachedChurnEstimateStore) Save(item *ChurnEstimate) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChurnEstimateStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChurnEstimateStore) List() []*ChurnEstimate {
	return c.Inner.List()
}

func NewCachedChurnEstimateStore(inner ChurnEstimateStore, ttl int, clockValue clock.Clock) ChurnEstimateStore {
	return &CachedChurnEstimateStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChurnEstimate](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChurnEstimateQuery selects churn estimates. Empty fields match all.
type ChurnEstimateQuery struct {
	Channel     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (c *ChurnEstimateQuery) Matches(item *ChurnEstimate) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.StartsAt < c.MinStartsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChurnEstimateQuery) Apply(items []*ChurnEstimate) []*ChurnEstimate {
	matched := collections.Filter(items, func(candidate *ChurnEstimate) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChurnEstimates(store ChurnEstimateStore, query *ChurnEstimateQuery) []*ChurnEstimate {
	return query.Apply(store.List())
}

// ChurnEstimateView how screens and exports show a churn estimate.
type ChurnEstimateView struct {
	Code         string
	Title        string
	ChannelText  string
	ShelfCode    string
	SequenceText string
	TaxCodeText  string
	Checksum     string
	StartsAtText string
	Region       string
	StatusLabel  string
}

func ToChurnEstimateView(item *ChurnEstimate) *ChurnEstimateView {
	return &ChurnEstimateView{
		Code:         text.Truncate(item.Code, 80),
		Title:        text.Truncate(item.Title, 40),
		ChannelText:  item.Channel,
		ShelfCode:    item.ShelfCode,
		SequenceText: strconv.Itoa(item.Sequence),
		TaxCodeText:  item.TaxCode,
		Checksum:     item.Checksum,
		StartsAtText: strconv.Itoa(item.StartsAt),
		Region:       item.Region,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToChurnEstimateViews(items []*ChurnEstimate) []*ChurnEstimateView {
	views := []*ChurnEstimateView{}
	for _, item := range items {
		views = append(views, ToChurnEstimateView(item))
	}
	return views
}

func SumChurnEstimateView(view *ChurnEstimateView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedSequence) + float64(parsedStartsAt), nil
}

// ChurnEstimateReport totals of churn estimates by channel.
type ChurnEstimateReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChurnEstimateReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChurnEstimateReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"channel", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildChurnEstimateReport(title string, items []*ChurnEstimate, clockValue clock.Clock) *ChurnEstimateReport {
	groups := collections.GroupBy(items, func(entry *ChurnEstimate) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *ChurnEstimate) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &ChurnEstimateReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func ChurnEstimateBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

// NormalizeChurnEstimateCode puts a churn estimate code in its canonical CE- form.
func NormalizeChurnEstimateCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CE-") {
		return clean
	}
	return fmt.Sprintf("CE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeChurnEstimateLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
