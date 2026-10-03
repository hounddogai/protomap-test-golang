package estimate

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

// ListingQualityDigestStatus where a listing quality digest is in its life cycle.
type ListingQualityDigestStatus string

const (
	ListingQualityDigestStatusRequested ListingQualityDigestStatus = "requested"
	ListingQualityDigestStatusGranted   ListingQualityDigestStatus = "granted"
	ListingQualityDigestStatusRevoked   ListingQualityDigestStatus = "revoked"
	ListingQualityDigestStatusExpired   ListingQualityDigestStatus = "expired"
)

// ListingQualityDigest is a listing quality digest. Its code is unique within a tenant.
type ListingQualityDigest struct {
	Code        string
	Label       string
	Channel     string
	EndsAt      int
	Description string
	Title       string
	Retries     int
	Cost        float64
	Status      ListingQualityDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityDigest) IsTerminal() bool {
	switch l.Status {
	case ListingQualityDigestStatusExpired:
		return true
	}
	return false
}

func (l *ListingQualityDigest) CanMoveTo(next ListingQualityDigestStatus) bool {
	switch l.Status {
	case ListingQualityDigestStatusRequested:
		return next == ListingQualityDigestStatusRevoked || next == ListingQualityDigestStatusExpired
	case ListingQualityDigestStatusGranted:
		return next == ListingQualityDigestStatusRevoked
	case ListingQualityDigestStatusRevoked:
		switch next {
		case ListingQualityDigestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityDigest) MoveTo(next ListingQualityDigestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality digest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.EndsAt = int(time.Now().Unix())
	return nil
}

func (l *ListingQualityDigest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Label)
}

func (l *ListingQualityDigest) AdjustedTotal() float64 {
	return math.Round((l.Cost-float64(l.Retries))*100) / 100
}

func (l *ListingQualityDigest) Copy() *ListingQualityDigest {
	return &ListingQualityDigest{
		Code:        l.Code,
		Label:       l.Label,
		Channel:     l.Channel,
		EndsAt:      l.EndsAt,
		Description: l.Description,
		Title:       l.Title,
		Retries:     l.Retries,
		Cost:        l.Cost,
		Status:      l.Status,
	}
}

func (l *ListingQualityDigest) GroupKey() string {
	return text.Normalize(l.Channel)
}

// NewListingQualityDigest starts a listing quality digest in status requested.
func NewListingQualityDigest(code string, label string) *ListingQualityDigest {
	return &ListingQualityDigest{
		Code:        code,
		Label:       label,
		Channel:     "",
		EndsAt:      0,
		Description: "",
		Title:       "",
		Retries:     0,
		Cost:        0.0,
		Status:      ListingQualityDigestStatusRequested,
	}
}

// ListingQualityDigestRule is a rule a listing quality digest must pass. Check returns its problems, or none.
type ListingQualityDigestRule interface {
	Check(item *ListingQualityDigest) []string
}

type ListingQualityDigestRequiredCodeRule struct {
	Message string
}

var _ ListingQualityDigestRule = (*ListingQualityDigestRequiredCodeRule)(nil)

func (l *ListingQualityDigestRequiredCodeRule) Check(item *ListingQualityDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityDigestRequiredChannelRule struct {
	Message string
}

var _ ListingQualityDigestRule = (*ListingQualityDigestRequiredChannelRule)(nil)

func (l *ListingQualityDigestRequiredChannelRule) Check(item *ListingQualityDigest) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityDigestEndsAtRangeRule struct {
	Min int
	Max int
}

var _ ListingQualityDigestRule = (*ListingQualityDigestEndsAtRangeRule)(nil)

func (l *ListingQualityDigestEndsAtRangeRule) Check(item *ListingQualityDigest) []string {
	value := item.EndsAt
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityDigestCodeLengthRule struct {
	MaxLength int
}

var _ ListingQualityDigestRule = (*ListingQualityDigestCodeLengthRule)(nil)

func (l *ListingQualityDigestCodeLengthRule) Check(item *ListingQualityDigest) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type ListingQualityDigestCostRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityDigestRule = (*ListingQualityDigestCostRangeRule)(nil)

func (l *ListingQualityDigestCostRangeRule) Check(item *ListingQualityDigest) []string {
	value := item.Cost
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("cost %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

// ListingQualityDigestValidator runs every rule of a listing quality digest.
type ListingQualityDigestValidator struct {
	Rules []ListingQualityDigestRule
}

func (l *ListingQualityDigestValidator) Validate(item *ListingQualityDigest) []string {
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

func (l *ListingQualityDigestValidator) RequireValid(item *ListingQualityDigest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityDigestValidator) ValidateAll(items []*ListingQualityDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityDigestValidator() *ListingQualityDigestValidator {
	return &ListingQualityDigestValidator{
		Rules: []ListingQualityDigestRule{
			&ListingQualityDigestRequiredCodeRule{Message: "listing quality digest needs an entry"},
			&ListingQualityDigestRequiredChannelRule{Message: "listing quality digest needs this field"},
			&ListingQualityDigestEndsAtRangeRule{Min: 64, Max: 255},
			&ListingQualityDigestCodeLengthRule{MaxLength: 255},
			&ListingQualityDigestCostRangeRule{Min: 6.3, Max: 3756.6},
		},
	}
}

// ListingQualityDigestStore keeps listing quality digests by code.
type ListingQualityDigestStore interface {
	Find(code string) (*ListingQualityDigest, bool)
	Save(item *ListingQualityDigest)
	Remove(code string) bool
	List() []*ListingQualityDigest
}

// MemoryListingQualityDigestStore keeps records in memory, in the order they were first saved.
type MemoryListingQualityDigestStore struct {
	Items map[string]*ListingQualityDigest
	Order []string
}

var _ ListingQualityDigestStore = (*MemoryListingQualityDigestStore)(nil)

func (m *MemoryListingQualityDigestStore) Find(code string) (*ListingQualityDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryListingQualityDigestStore) Save(item *ListingQualityDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryListingQualityDigestStore) Remove(code string) bool {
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

func (m *MemoryListingQualityDigestStore) List() []*ListingQualityDigest {
	out := []*ListingQualityDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryListingQualityDigestStore() ListingQualityDigestStore {
	return &MemoryListingQualityDigestStore{Items: map[string]*ListingQualityDigest{}, Order: []string{}}
}

// CachedListingQualityDigestStore serves reads from a short-lived cache in front of another store.
type CachedListingQualityDigestStore struct {
	Inner  ListingQualityDigestStore
	Cache  *cache.TTLCache[*ListingQualityDigest]
	Hits   int
	Misses int
}

var _ ListingQualityDigestStore = (*CachedListingQualityDigestStore)(nil)

func (c *CachedListingQualityDigestStore) Find(code string) (*ListingQualityDigest, bool) {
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

func (c *CachedListingQualityDigestStore) Save(item *ListingQualityDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedListingQualityDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedListingQualityDigestStore) List() []*ListingQualityDigest {
	return c.Inner.List()
}

func NewCachedListingQualityDigestStore(inner ListingQualityDigestStore, ttl int, clockValue clock.Clock) ListingQualityDigestStore {
	return &CachedListingQualityDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ListingQualityDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ListingQualityDigestQuery selects listing quality digests. Empty fields match all.
type ListingQualityDigestQuery struct {
	Channel   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (l *ListingQualityDigestQuery) Matches(item *ListingQualityDigest) bool {
	if l.Channel != "" && text.Normalize(item.Channel) != text.Normalize(l.Channel) {
		return false
	}
	if item.EndsAt < l.MinEndsAt {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *ListingQualityDigestQuery) Apply(items []*ListingQualityDigest) []*ListingQualityDigest {
	matched := collections.Filter(items, func(candidate *ListingQualityDigest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindListingQualityDigests(store ListingQualityDigestStore, query *ListingQualityDigestQuery) []*ListingQualityDigest {
	return query.Apply(store.List())
}

// ListingQualityDigestView how screens and exports show a listing quality digest.
type ListingQualityDigestView struct {
	CodeText        string
	Label           string
	Channel         string
	EndsAtText      string
	DescriptionText string
	Title           string
	RetriesText     string
	Cost            string
	StatusLabel     string
}

func ToListingQualityDigestView(item *ListingQualityDigest) *ListingQualityDigestView {
	return &ListingQualityDigestView{
		CodeText:        item.Code,
		Label:           item.Label,
		Channel:         text.Truncate(item.Channel, 80),
		EndsAtText:      strconv.Itoa(item.EndsAt),
		DescriptionText: text.Truncate(item.Description, 40),
		Title:           item.Title,
		RetriesText:     strconv.Itoa(item.Retries),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityDigestViews(items []*ListingQualityDigest) []*ListingQualityDigestView {
	views := []*ListingQualityDigestView{}
	for _, item := range items {
		views = append(views, ToListingQualityDigestView(item))
	}
	return views
}

func SumListingQualityDigestView(view *ListingQualityDigestView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedEndsAt) + float64(parsedRetries) + parsedCost, nil
}

// ListingQualityDigestReport totals of listing quality digests by channel.
type ListingQualityDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityDigestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"channel", "count", "total", "share"})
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

func BuildListingQualityDigestReport(title string, items []*ListingQualityDigest, clockValue clock.Clock) *ListingQualityDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.AdjustedTotal()
		counts[key] += 1
	}
	return &ListingQualityDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ListingQualityDigestManager moves listing quality digests through their life cycle and keeps a journal of
// what it did.
type ListingQualityDigestManager struct {
	Store     ListingQualityDigestStore
	Validator *ListingQualityDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (l *ListingQualityDigestManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *ListingQualityDigestManager) Advance(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality digest %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ListingQualityDigestStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (l *ListingQualityDigestManager) Finish(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("listing quality digest %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ListingQualityDigestStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (l *ListingQualityDigestManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewListingQualityDigestManager(store ListingQualityDigestStore, clockValue clock.Clock) *ListingQualityDigestManager {
	return &ListingQualityDigestManager{
		Store:     store,
		Validator: DefaultListingQualityDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyListingQualityDigest names the band a listing quality digest score falls in.
func ClassifyListingQualityDigest(score float64) string {
	if score < 3.8 {
		return "ok"
	}
	if score < 43.6 {
		return "minimal"
	}
	if score < 59.7 {
		return "medium"
	}
	return "elevated"
}

// NormalizeListingQualityDigestCode puts a listing quality digest code in its canonical LQD- form.
func NormalizeListingQualityDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LQD-") {
		return clean
	}
	return fmt.Sprintf("LQD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func ListingQualityDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
