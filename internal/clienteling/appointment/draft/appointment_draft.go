// Package draft holds the appointment draft records of clienteling's appointment work, and the rules, stores,
// and calculations around them.
package draft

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

// AppointmentDraftStatus where a appointment draft is in its life cycle.
type AppointmentDraftStatus string

const (
	AppointmentDraftStatusRequested AppointmentDraftStatus = "requested"
	AppointmentDraftStatusGranted   AppointmentDraftStatus = "granted"
	AppointmentDraftStatusRevoked   AppointmentDraftStatus = "revoked"
	AppointmentDraftStatusExpired   AppointmentDraftStatus = "expired"
)

// AppointmentDraft is the record of a appointment draft and its current status.
type AppointmentDraft struct {
	Code        string
	Label       string
	Version     int
	Currency    string
	Discount    float64
	ExternalRef string
	Notes       string
	Checksum    string
	Tags        []string
	BatchSize   int
	Status      AppointmentDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentDraft) IsTerminal() bool {
	switch a.Status {
	case AppointmentDraftStatusExpired:
		return true
	}
	return false
}

func (a *AppointmentDraft) CanMoveTo(next AppointmentDraftStatus) bool {
	switch a.Status {
	case AppointmentDraftStatusRequested:
		switch next {
		case AppointmentDraftStatusExpired:
			return true
		}
		return false
	case AppointmentDraftStatusGranted:
		switch next {
		case AppointmentDraftStatusExpired:
			return true
		}
		return false
	case AppointmentDraftStatusRevoked:
		return next == AppointmentDraftStatusExpired
	}
	return false
}

func (a *AppointmentDraft) MoveTo(next AppointmentDraftStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment draft %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.Version += 1
	return nil
}

func (a *AppointmentDraft) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Label)
}

func (a *AppointmentDraft) HasTag(tag string) bool {
	for _, candidate := range a.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (a *AppointmentDraft) WeightedLoad() float64 {
	return math.Round((float64(a.Version)-float64(a.BatchSize))*100) / 100
}

func (a *AppointmentDraft) Copy() *AppointmentDraft {
	return &AppointmentDraft{
		Code:        a.Code,
		Label:       a.Label,
		Version:     a.Version,
		Currency:    a.Currency,
		Discount:    a.Discount,
		ExternalRef: a.ExternalRef,
		Notes:       a.Notes,
		Checksum:    a.Checksum,
		Tags:        a.Tags,
		BatchSize:   a.BatchSize,
		Status:      a.Status,
	}
}

func (a *AppointmentDraft) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAppointmentDraft starts a appointment draft in status requested.
func NewAppointmentDraft(code string, label string) *AppointmentDraft {
	return &AppointmentDraft{
		Code:        code,
		Label:       label,
		Version:     0,
		Currency:    "",
		Discount:    0.0,
		ExternalRef: "",
		Notes:       "",
		Checksum:    "",
		Tags:        []string{},
		BatchSize:   0,
		Status:      AppointmentDraftStatusRequested,
	}
}

// AppointmentDraftRule is a rule a appointment draft must pass. Check returns its problems, or none.
type AppointmentDraftRule interface {
	Check(item *AppointmentDraft) []string
}

type AppointmentDraftCurrencyLengthRule struct {
	MaxLength int
}

var _ AppointmentDraftRule = (*AppointmentDraftCurrencyLengthRule)(nil)

func (a *AppointmentDraftCurrencyLengthRule) Check(item *AppointmentDraft) []string {
	size := len(item.Currency)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentDraftLabelLengthRule struct {
	MaxLength int
}

var _ AppointmentDraftRule = (*AppointmentDraftLabelLengthRule)(nil)

func (a *AppointmentDraftLabelLengthRule) Check(item *AppointmentDraft) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentDraftBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ AppointmentDraftRule = (*AppointmentDraftBatchSizeRangeRule)(nil)

func (a *AppointmentDraftBatchSizeRangeRule) Check(item *AppointmentDraft) []string {
	value := item.BatchSize
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentDraftRequiredCodeRule struct {
	Message string
}

var _ AppointmentDraftRule = (*AppointmentDraftRequiredCodeRule)(nil)

func (a *AppointmentDraftRequiredCodeRule) Check(item *AppointmentDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentDraftVersionRangeRule struct {
	Min int
	Max int
}

var _ AppointmentDraftRule = (*AppointmentDraftVersionRangeRule)(nil)

func (a *AppointmentDraftVersionRangeRule) Check(item *AppointmentDraft) []string {
	value := item.Version
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("version %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

type AppointmentDraftDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ AppointmentDraftRule = (*AppointmentDraftDiscountRangeRule)(nil)

func (a *AppointmentDraftDiscountRangeRule) Check(item *AppointmentDraft) []string {
	value := item.Discount
	if value < a.Min || value > a.Max {
		return []string{fmt.Sprintf("discount %v is outside %v to %v", value, a.Min, a.Max)}
	}
	return []string{}
}

// AppointmentDraftValidator runs every rule of a appointment draft.
type AppointmentDraftValidator struct {
	Rules []AppointmentDraftRule
}

func (a *AppointmentDraftValidator) Validate(item *AppointmentDraft) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentDraftValidator) RequireValid(item *AppointmentDraft) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentDraftValidator) ValidateAll(items []*AppointmentDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentDraftValidator() *AppointmentDraftValidator {
	return &AppointmentDraftValidator{
		Rules: []AppointmentDraftRule{
			&AppointmentDraftCurrencyLengthRule{MaxLength: 64},
			&AppointmentDraftLabelLengthRule{MaxLength: 80},
			&AppointmentDraftBatchSizeRangeRule{Min: 64, Max: 3600},
			&AppointmentDraftRequiredCodeRule{Message: "appointment draft needs an entry"},
			&AppointmentDraftVersionRangeRule{Min: 80, Max: 1000},
			&AppointmentDraftDiscountRangeRule{Min: 0.5, Max: 610.1},
		},
	}
}

// AppointmentDraftStore keeps appointment drafts by code.
type AppointmentDraftStore interface {
	Find(code string) (*AppointmentDraft, bool)
	Save(item *AppointmentDraft)
	Remove(code string) bool
	List() []*AppointmentDraft
}

// MemoryAppointmentDraftStore keeps records in memory, in the order they were first saved.
type MemoryAppointmentDraftStore struct {
	Items map[string]*AppointmentDraft
	Order []string
}

var _ AppointmentDraftStore = (*MemoryAppointmentDraftStore)(nil)

func (m *MemoryAppointmentDraftStore) Find(code string) (*AppointmentDraft, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAppointmentDraftStore) Save(item *AppointmentDraft) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAppointmentDraftStore) Remove(code string) bool {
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

func (m *MemoryAppointmentDraftStore) List() []*AppointmentDraft {
	out := []*AppointmentDraft{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAppointmentDraftStore() AppointmentDraftStore {
	return &MemoryAppointmentDraftStore{Items: map[string]*AppointmentDraft{}, Order: []string{}}
}

// CachedAppointmentDraftStore serves reads from a short-lived cache in front of another store.
type CachedAppointmentDraftStore struct {
	Inner  AppointmentDraftStore
	Cache  *cache.TTLCache[*AppointmentDraft]
	Hits   int
	Misses int
}

var _ AppointmentDraftStore = (*CachedAppointmentDraftStore)(nil)

func (c *CachedAppointmentDraftStore) Find(code string) (*AppointmentDraft, bool) {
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

func (c *CachedAppointmentDraftStore) Save(item *AppointmentDraft) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAppointmentDraftStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAppointmentDraftStore) List() []*AppointmentDraft {
	return c.Inner.List()
}

func NewCachedAppointmentDraftStore(inner AppointmentDraftStore, ttl int, clockValue clock.Clock) AppointmentDraftStore {
	return &CachedAppointmentDraftStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AppointmentDraft](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AppointmentDraftQuery selects appointment drafts. Empty fields match all.
type AppointmentDraftQuery struct {
	Label      string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (a *AppointmentDraftQuery) Matches(item *AppointmentDraft) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Version < a.MinVersion {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AppointmentDraftQuery) Apply(items []*AppointmentDraft) []*AppointmentDraft {
	matched := collections.Filter(items, func(candidate *AppointmentDraft) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAppointmentDrafts(store AppointmentDraftStore, query *AppointmentDraftQuery) []*AppointmentDraft {
	return query.Apply(store.List())
}

// AppointmentDraftReport totals of appointment drafts by label.
type AppointmentDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AppointmentDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AppointmentDraftReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAppointmentDraftReport(title string, items []*AppointmentDraft, clockValue clock.Clock) *AppointmentDraftReport {
	groups := collections.GroupBy(items, func(entry *AppointmentDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *AppointmentDraft) float64 { return entry.WeightedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &AppointmentDraftReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func MergeAppointmentDraftLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyAppointmentDraft names the band a appointment draft score falls in.
func ClassifyAppointmentDraft(score float64) string {
	if score < 6.6 {
		return "minimal"
	}
	if score < 19.5 {
		return "elevated"
	}
	if score < 78.9 {
		return "low"
	}
	if score < 86.2 {
		return "critical"
	}
	return "watch"
}

// NormalizeAppointmentDraftCode puts a appointment draft code in its canonical AD- form.
func NormalizeAppointmentDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AD-") {
		return clean
	}
	return fmt.Sprintf("AD-%v", strings.ReplaceAll(clean, " ", "-"))
}

func AppointmentDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.66
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
