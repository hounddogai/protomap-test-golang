// Package audit holds the listing quality audit records of marketplace's listing quality work, and the rules,
// stores, and calculations around them.
package audit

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

// ListingQualityAuditStatus where a listing quality audit is in its life cycle.
type ListingQualityAuditStatus string

const (
	ListingQualityAuditStatusDraft     ListingQualityAuditStatus = "draft"
	ListingQualityAuditStatusPending   ListingQualityAuditStatus = "pending"
	ListingQualityAuditStatusActive    ListingQualityAuditStatus = "active"
	ListingQualityAuditStatusSuspended ListingQualityAuditStatus = "suspended"
	ListingQualityAuditStatusClosed    ListingQualityAuditStatus = "closed"
)

// ListingQualityAudit is a listing quality audit as the listing quality team keeps it.
type ListingQualityAudit struct {
	Code       string
	Name       string
	Ceiling    float64
	Pinned     bool
	Archived   bool
	FloorValue float64
	Ratio      float64
	Country    string
	Summary    string
	OwnerID    string
	Status     ListingQualityAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityAudit) IsTerminal() bool {
	switch l.Status {
	case ListingQualityAuditStatusClosed:
		return true
	}
	return false
}

func (l *ListingQualityAudit) CanMoveTo(next ListingQualityAuditStatus) bool {
	switch l.Status {
	case ListingQualityAuditStatusDraft:
		switch next {
		case ListingQualityAuditStatusPending:
			return true
		}
		return false
	case ListingQualityAuditStatusPending:
		switch next {
		case ListingQualityAuditStatusActive:
			return true
		}
		return false
	case ListingQualityAuditStatusActive:
		switch next {
		case ListingQualityAuditStatusSuspended:
			return true
		}
		return false
	case ListingQualityAuditStatusSuspended:
		return next == ListingQualityAuditStatusClosed
	}
	return false
}

func (l *ListingQualityAudit) MoveTo(next ListingQualityAuditStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality audit %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityAudit) Label() string {
	return fmt.Sprintf("%v [%v]", l.Code, l.Name)
}

func (l *ListingQualityAudit) AdjustedTotal() float64 {
	return math.Round(l.Ratio*l.FloorValue*100) / 100
}

func (l *ListingQualityAudit) Copy() *ListingQualityAudit {
	return &ListingQualityAudit{
		Code:       l.Code,
		Name:       l.Name,
		Ceiling:    l.Ceiling,
		Pinned:     l.Pinned,
		Archived:   l.Archived,
		FloorValue: l.FloorValue,
		Ratio:      l.Ratio,
		Country:    l.Country,
		Summary:    l.Summary,
		OwnerID:    l.OwnerID,
		Status:     l.Status,
	}
}

func (l *ListingQualityAudit) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewListingQualityAudit starts a listing quality audit in status draft.
func NewListingQualityAudit(code string, name string) *ListingQualityAudit {
	return &ListingQualityAudit{
		Code:       code,
		Name:       name,
		Ceiling:    0.0,
		Pinned:     false,
		Archived:   false,
		FloorValue: 0.0,
		Ratio:      0.0,
		Country:    "",
		Summary:    "",
		OwnerID:    "",
		Status:     ListingQualityAuditStatusDraft,
	}
}

// ListingQualityAuditRule is a rule a listing quality audit must pass. Check returns its problems, or none.
type ListingQualityAuditRule interface {
	Check(item *ListingQualityAudit) []string
}

type ListingQualityAuditRequiredCountryRule struct {
	Message string
}

var _ ListingQualityAuditRule = (*ListingQualityAuditRequiredCountryRule)(nil)

func (l *ListingQualityAuditRequiredCountryRule) Check(item *ListingQualityAudit) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityAuditRequiredSummaryRule struct {
	Message string
}

var _ ListingQualityAuditRule = (*ListingQualityAuditRequiredSummaryRule)(nil)

func (l *ListingQualityAuditRequiredSummaryRule) Check(item *ListingQualityAudit) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityAuditPinnedGuardRule struct {
	Limit float64
}

var _ ListingQualityAuditRule = (*ListingQualityAuditPinnedGuardRule)(nil)

func (l *ListingQualityAuditPinnedGuardRule) Check(item *ListingQualityAudit) []string {
	if item.Pinned && item.Ceiling > l.Limit {
		return []string{fmt.Sprintf("ceiling %v exceeds %v while pinned", item.Ceiling, l.Limit)}
	}
	return []string{}
}

type ListingQualityAuditNameLengthRule struct {
	MaxLength int
}

var _ ListingQualityAuditRule = (*ListingQualityAuditNameLengthRule)(nil)

func (l *ListingQualityAuditNameLengthRule) Check(item *ListingQualityAudit) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityAuditAllowedNameRule struct {
	Allowed []string
}

var _ ListingQualityAuditRule = (*ListingQualityAuditAllowedNameRule)(nil)

func (l *ListingQualityAuditAllowedNameRule) Check(item *ListingQualityAudit) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

type ListingQualityAuditFloorValueRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityAuditRule = (*ListingQualityAuditFloorValueRangeRule)(nil)

func (l *ListingQualityAuditFloorValueRangeRule) Check(item *ListingQualityAudit) []string {
	value := item.FloorValue
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("floor value %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// ListingQualityAuditValidator runs every rule of a listing quality audit.
type ListingQualityAuditValidator struct {
	Rules []ListingQualityAuditRule
}

func (l *ListingQualityAuditValidator) Validate(item *ListingQualityAudit) []string {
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

func (l *ListingQualityAuditValidator) RequireValid(item *ListingQualityAudit) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityAuditValidator) ValidateAll(items []*ListingQualityAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityAuditValidator() *ListingQualityAuditValidator {
	return &ListingQualityAuditValidator{
		Rules: []ListingQualityAuditRule{
			&ListingQualityAuditRequiredCountryRule{Message: "listing quality audit needs this field"},
			&ListingQualityAuditRequiredSummaryRule{Message: "listing quality audit needs an entry"},
			&ListingQualityAuditPinnedGuardRule{Limit: 2.9},
			&ListingQualityAuditNameLengthRule{MaxLength: 3600},
			&ListingQualityAuditAllowedNameRule{Allowed: []string{"weighted", "lenient"}},
			&ListingQualityAuditFloorValueRangeRule{Min: 0.4, Max: 2904.2},
		},
	}
}

// ListingQualityAuditStore keeps listing quality audits by code.
type ListingQualityAuditStore interface {
	Find(code string) (*ListingQualityAudit, bool)
	Save(item *ListingQualityAudit)
	Remove(code string) bool
	List() []*ListingQualityAudit
}

// MemoryListingQualityAuditStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityAuditStore struct {
	Items map[string]*ListingQualityAudit
	Order []string
}

var _ ListingQualityAuditStore = (*MemoryListingQualityAuditStore)(nil)

func (m *MemoryListingQualityAuditStore) Find(code string) (*ListingQualityAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityAuditStore) Save(item *ListingQualityAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityAuditStore) Remove(code string) bool {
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

func (m *MemoryListingQualityAuditStore) List() []*ListingQualityAudit {
	out := []*ListingQualityAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityAuditStore() ListingQualityAuditStore {
	return &MemoryListingQualityAuditStore{Items: map[string]*ListingQualityAudit{}, Order: []string{}}
}

// CachedListingQualityAuditStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityAuditStore struct {
	Inner  ListingQualityAuditStore
	Cache  *cache.TTLCache[*ListingQualityAudit]
	Hits   int
	Misses int
}

var _ ListingQualityAuditStore = (*CachedListingQualityAuditStore)(nil)

func (c *CachedListingQualityAuditStore) Find(code string) (*ListingQualityAudit, bool) {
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

func (c *CachedListingQualityAuditStore) Save(item *ListingQualityAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityAuditStore) List() []*ListingQualityAudit {
	return c.Inner.List()
}

func NewCachedListingQualityAuditStore(inner ListingQualityAuditStore, ttl int, clockValue clock.Clock) ListingQualityAuditStore {
	return &CachedListingQualityAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityAuditQuery selects listing quality audits. Empty fields match all.
type ListingQualityAuditQuery struct {
	Country  string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (l *ListingQualityAuditQuery) Matches(item *ListingQualityAudit) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Ratio < l.MinRatio {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityAuditQuery) Apply(items []*ListingQualityAudit) []*ListingQualityAudit {
	matched := collections.Filter(items, func(candidate *ListingQualityAudit) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityAudits(store ListingQualityAuditStore, query *ListingQualityAuditQuery) []*ListingQualityAudit {
	return query.Apply(store.List())
}

// ListingQualityAuditView how screens and exports show a listing quality audit.
type ListingQualityAuditView struct {
	Code         string
	Name         string
	CeilingText  string
	PinnedText   string
	ArchivedText string
	FloorValue   string
	Ratio        string
	Country      string
	SummaryText  string
	OwnerID      string
	StatusLabel  string
}

func ToListingQualityAuditView(item *ListingQualityAudit) *ListingQualityAuditView {
	return &ListingQualityAuditView{
		Code:         item.Code,
		Name:         text.Truncate(item.Name, 40),
		CeilingText:  strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Country:      item.Country,
		SummaryText:  text.Truncate(item.Summary, 80),
		OwnerID:      item.OwnerID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityAuditViews(items []*ListingQualityAudit) []*ListingQualityAuditView {
	views := []*ListingQualityAuditView{}
	for _, item := range items {
		views = append(views, ToListingQualityAuditView(item))
	}
	return views
}

func SumListingQualityAuditView(view *ListingQualityAuditView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.CeilingText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return parsedCeiling + parsedFloorValue + parsedRatio, nil
}

// ListingQualityAuditReport totals of listing quality audits by country.
type ListingQualityAuditReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityAuditReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityAuditReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingQualityAuditReport(title string, items []*ListingQualityAudit, clockValue clock.Clock) *ListingQualityAuditReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &ListingQualityAuditReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeListingQualityAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingQualityAuditWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.68
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
