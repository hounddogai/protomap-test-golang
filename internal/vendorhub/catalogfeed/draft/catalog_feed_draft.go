// Package draft holds the catalog feed draft records of vendorhub's catalog feed work, and the rules, stores,
// and calculations around them.
package draft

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedDraftStatus where a catalog feed draft is in its life cycle.
type CatalogFeedDraftStatus string

const (
	CatalogFeedDraftStatusRequested CatalogFeedDraftStatus = "requested"
	CatalogFeedDraftStatusGranted   CatalogFeedDraftStatus = "granted"
	CatalogFeedDraftStatusRevoked   CatalogFeedDraftStatus = "revoked"
	CatalogFeedDraftStatusExpired   CatalogFeedDraftStatus = "expired"
)

// CatalogFeedDraft is one catalog feed draft, with what the planners need to act on it.
type CatalogFeedDraft struct {
	Code         string
	Title        string
	Ratio        float64
	Channel      string
	ShelfCode    string
	OwnerID      string
	EndsAt       int
	LeadTimeDays int
	Status       CatalogFeedDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedDraft) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedDraftStatusExpired:
		return true
	}
	return false
}

func (c *CatalogFeedDraft) CanMoveTo(next CatalogFeedDraftStatus) bool {
	switch c.Status {
	case CatalogFeedDraftStatusRequested:
		switch next {
		case CatalogFeedDraftStatusRevoked, CatalogFeedDraftStatusExpired:
			return true
		}
		return false
	case CatalogFeedDraftStatusGranted:
		return next == CatalogFeedDraftStatusRevoked || next == CatalogFeedDraftStatusExpired
	case CatalogFeedDraftStatusRevoked:
		switch next {
		case CatalogFeedDraftStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedDraft) MoveTo(next CatalogFeedDraftStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed draft %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.EndsAt = int(time.Now().Unix())
	return nil
}

func (c *CatalogFeedDraft) Label() string {
	return fmt.Sprintf("%v %v", "catalog feed draft", c.Code)
}

func (c *CatalogFeedDraft) AdjustedExposure() float64 {
	return math.Round((float64(c.EndsAt)-float64(c.LeadTimeDays))*100) / 100
}

func (c *CatalogFeedDraft) Copy() *CatalogFeedDraft {
	return &CatalogFeedDraft{
		Code:         c.Code,
		Title:        c.Title,
		Ratio:        c.Ratio,
		Channel:      c.Channel,
		ShelfCode:    c.ShelfCode,
		OwnerID:      c.OwnerID,
		EndsAt:       c.EndsAt,
		LeadTimeDays: c.LeadTimeDays,
		Status:       c.Status,
	}
}

func (c *CatalogFeedDraft) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCatalogFeedDraft starts a catalog feed draft in status requested.
func NewCatalogFeedDraft(code string, title string) *CatalogFeedDraft {
	return &CatalogFeedDraft{
		Code:         code,
		Title:        title,
		Ratio:        0.0,
		Channel:      "",
		ShelfCode:    "",
		OwnerID:      "",
		EndsAt:       0,
		LeadTimeDays: 0,
		Status:       CatalogFeedDraftStatusRequested,
	}
}

// CatalogFeedDraftStore keeps catalog feed drafts by code.
type CatalogFeedDraftStore interface {
	Find(code string) (*CatalogFeedDraft, bool)
	Save(item *CatalogFeedDraft)
	Remove(code string) bool
	List() []*CatalogFeedDraft
}

// MemoryCatalogFeedDraftStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedDraftStore struct {
	Items map[string]*CatalogFeedDraft
	Order []string
}

var _ CatalogFeedDraftStore = (*MemoryCatalogFeedDraftStore)(nil)

func (m *MemoryCatalogFeedDraftStore) Find(code string) (*CatalogFeedDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedDraftStore) Save(item *CatalogFeedDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedDraftStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedDraftStore) List() []*CatalogFeedDraft {
	out := []*CatalogFeedDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedDraftStore() CatalogFeedDraftStore {
	return &MemoryCatalogFeedDraftStore{Items: map[string]*CatalogFeedDraft{}, Order: []string{}}
}

// CachedCatalogFeedDraftStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedDraftStore struct {
	Inner  CatalogFeedDraftStore
	Cache  *cache.TTLCache[*CatalogFeedDraft]
	Hits   int
	Misses int
}

var _ CatalogFeedDraftStore = (*CachedCatalogFeedDraftStore)(nil)

func (c *CachedCatalogFeedDraftStore) Find(code string) (*CatalogFeedDraft, bool) {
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

func (c *CachedCatalogFeedDraftStore) Save(item *CatalogFeedDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedDraftStore) List() []*CatalogFeedDraft {
	return c.Inner.List()
}

func NewCachedCatalogFeedDraftStore(inner CatalogFeedDraftStore, ttl int, clockValue clock.Clock) CatalogFeedDraftStore {
	return &CachedCatalogFeedDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedDraft](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedDraftQuery selects catalog feed drafts. Empty fields match all.
type CatalogFeedDraftQuery struct {
	Channel         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (c *CatalogFeedDraftQuery) Matches(item *CatalogFeedDraft) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.LeadTimeDays < c.MinLeadTimeDays {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedDraftQuery) Apply(items []*CatalogFeedDraft) []*CatalogFeedDraft {
	matched := collections.Filter(items, func(candidate *CatalogFeedDraft) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedDrafts(store CatalogFeedDraftStore, query *CatalogFeedDraftQuery) []*CatalogFeedDraft {
	return query.Apply(store.List())
}

// CatalogFeedDraftFactor is one step of the catalog feed draft calculation.
type CatalogFeedDraftFactor interface {
	Describe() string
	Adjust(item *CatalogFeedDraft, value float64) float64
}

type RoundingCatalogFeedDraftAdjuster struct {
	Step float64
}

var _ CatalogFeedDraftFactor = (*RoundingCatalogFeedDraftAdjuster)(nil)

func (r *RoundingCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedDraftAdjuster) Adjust(item *CatalogFeedDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedCatalogFeedDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedDraftFactor = (*FlaggedCatalogFeedDraftAdjuster)(nil)

func (f *FlaggedCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedDraftAdjuster) Adjust(item *CatalogFeedDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ChannelCatalogFeedDraftAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedDraftFactor = (*ChannelCatalogFeedDraftAdjuster)(nil)

func (c *ChannelCatalogFeedDraftAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelCatalogFeedDraftAdjuster) Adjust(item *CatalogFeedDraft, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumCatalogFeedDraftAdjuster struct {
	Minimum float64
}

var _ CatalogFeedDraftFactor = (*MinimumCatalogFeedDraftAdjuster)(nil)

func (m *MinimumCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCatalogFeedDraftAdjuster) Adjust(item *CatalogFeedDraft, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CatalogFeedDraftEngine runs the catalog feed draft steps in order and keeps a trace of each.
type CatalogFeedDraftEngine struct {
	Steps   []CatalogFeedDraftFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedDraftEngine) Price(item *CatalogFeedDraft) float64 {
	current := item.AdjustedExposure()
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

func (c *CatalogFeedDraftEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedDraftEngine) EvaluateAll(items []*CatalogFeedDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCatalogFeedDraftEngine(flagsValue *flags.Registry) *CatalogFeedDraftEngine {
	return &CatalogFeedDraftEngine{
		Steps: []CatalogFeedDraftFactor{
			&RoundingCatalogFeedDraftAdjuster{Step: 0.1},
			&FlaggedCatalogFeedDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-draft-adaptive",
				Percent: -9.7,
			},
			&ChannelCatalogFeedDraftAdjuster{
				Factors: map[string]float64{"west": 0.98, "east": 1.2, "online": 1.05},
			},
			&MinimumCatalogFeedDraftAdjuster{Minimum: 25.8},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 8053.1,
	}
}

// CatalogFeedDraftView how screens and exports show a catalog feed draft.
type CatalogFeedDraftView struct {
	Code         string
	Title        string
	RatioText    string
	ChannelText  string
	ShelfCode    string
	OwnerID      string
	EndsAt       string
	LeadTimeDays string
	StatusLabel  string
}

func ToCatalogFeedDraftView(item *CatalogFeedDraft) *CatalogFeedDraftView {
	return &CatalogFeedDraftView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 40),
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		ChannelText:  item.Channel,
		ShelfCode:    item.ShelfCode,
		OwnerID:      text.Truncate(item.OwnerID, 40),
		EndsAt:       strconv.Itoa(item.EndsAt),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCatalogFeedDraftViews(items []*CatalogFeedDraft) []*CatalogFeedDraftView {
	views := []*CatalogFeedDraftView{}
	for _, item := range items {
		views = append(views, ToCatalogFeedDraftView(item))
	}
	return views
}

func SumCatalogFeedDraftView(view *CatalogFeedDraftView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedRatio + float64(parsedEndsAt) + float64(parsedLeadTimeDays), nil
}

// CatalogFeedDraftBudgetFit counts how many amounts fit in a budget of 63330.0, in order.
func CatalogFeedDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63330.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeCatalogFeedDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
