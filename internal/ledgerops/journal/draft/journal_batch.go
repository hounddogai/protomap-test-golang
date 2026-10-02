package draft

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// JournalBatchStatus where a journal batch is in its life cycle.
type JournalBatchStatus string

const (
	JournalBatchStatusOpen     JournalBatchStatus = "open"
	JournalBatchStatusInReview JournalBatchStatus = "in_review"
	JournalBatchStatusResolved JournalBatchStatus = "resolved"
	JournalBatchStatusReopened JournalBatchStatus = "reopened"
	JournalBatchStatusArchived JournalBatchStatus = "archived"
)

// JournalBatch is a journal batch. Its code is unique within a tenant.
type JournalBatch struct {
	Code        string
	Label       string
	SKU         string
	EndsAt      int
	ExternalRef string
	Approved    bool
	Rate        float64
	Country     string
	OwnerID     string
	Archived    bool
	Sequence    int
	Status      JournalBatchStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalBatch) IsTerminal() bool {
	switch j.Status {
	case JournalBatchStatusArchived:
		return true
	}
	return false
}

func (j *JournalBatch) CanMoveTo(next JournalBatchStatus) bool {
	switch j.Status {
	case JournalBatchStatusOpen:
		switch next {
		case JournalBatchStatusResolved, JournalBatchStatusReopened:
			return true
		}
		return false
	case JournalBatchStatusInReview:
		switch next {
		case JournalBatchStatusArchived:
			return true
		}
		return false
	case JournalBatchStatusResolved:
		return next == JournalBatchStatusReopened || next == JournalBatchStatusArchived
	case JournalBatchStatusReopened:
		return next == JournalBatchStatusArchived
	}
	return false
}

func (j *JournalBatch) MoveTo(next JournalBatchStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal batch %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	j.EndsAt = int(time.Now().Unix())
	return nil
}

func (j *JournalBatch) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "journal batch", j.Code)
}

func (j *JournalBatch) ProjectedTotal() float64 {
	return math.Round((float64(j.Sequence)+j.Rate)*100) / 100
}

func (j *JournalBatch) Copy() *JournalBatch {
	return &JournalBatch{
		Code:        j.Code,
		Label:       j.Label,
		SKU:         j.SKU,
		EndsAt:      j.EndsAt,
		ExternalRef: j.ExternalRef,
		Approved:    j.Approved,
		Rate:        j.Rate,
		Country:     j.Country,
		OwnerID:     j.OwnerID,
		Archived:    j.Archived,
		Sequence:    j.Sequence,
		Status:      j.Status,
	}
}

func (j *JournalBatch) GroupKey() string {
	return text.Normalize(j.Country)
}

// NewJournalBatch starts a journal batch in status open.
func NewJournalBatch(code string, label string) *JournalBatch {
	return &JournalBatch{
		Code:        code,
		Label:       label,
		SKU:         "",
		EndsAt:      0,
		ExternalRef: "",
		Approved:    false,
		Rate:        0.0,
		Country:     "",
		OwnerID:     "",
		Archived:    false,
		Sequence:    0,
		Status:      JournalBatchStatusOpen,
	}
}

// JournalBatchRule is a rule a journal batch must pass. Check returns its problems, or none.
type JournalBatchRule interface {
	Check(item *JournalBatch) []string
}

type JournalBatchRateRangeRule struct {
	Min float64
	Max float64
}

var _ JournalBatchRule = (*JournalBatchRateRangeRule)(nil)

func (j *JournalBatchRateRangeRule) Check(item *JournalBatch) []string {
	value := item.Rate
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

type JournalBatchRequiredExternalRefRule struct {
	Message string
}

var _ JournalBatchRule = (*JournalBatchRequiredExternalRefRule)(nil)

func (j *JournalBatchRequiredExternalRefRule) Check(item *JournalBatch) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalBatchRequiredCodeRule struct {
	Message string
}

var _ JournalBatchRule = (*JournalBatchRequiredCodeRule)(nil)

func (j *JournalBatchRequiredCodeRule) Check(item *JournalBatch) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{j.Message}
	}
	return []string{}
}

// JournalBatchValidator runs every rule of a journal batch.
type JournalBatchValidator struct {
	Rules []JournalBatchRule
}

func (j *JournalBatchValidator) Validate(item *JournalBatch) []string {
	problems := []string{}
	for _, rule := range j.Rules {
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

func (j *JournalBatchValidator) RequireValid(item *JournalBatch) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalBatchValidator) ValidateAll(items []*JournalBatch) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalBatchValidator() *JournalBatchValidator {
	return &JournalBatchValidator{
		Rules: []JournalBatchRule{
			&JournalBatchRateRangeRule{Min: 1.3, Max: 2282.9},
			&JournalBatchRequiredExternalRefRule{Message: "journal batch needs this field"},
			&JournalBatchRequiredCodeRule{Message: "journal batch needs an entry"},
		},
	}
}

// JournalBatchStore keeps journal batches by code.
type JournalBatchStore interface {
	Find(code string) (*JournalBatch, bool)
	Save(item *JournalBatch)
	Remove(code string) bool
	List() []*JournalBatch
}

// MemoryJournalBatchStore keeps records in memory, in the order they were first saved.
type MemoryJournalBatchStore struct {
	Items map[string]*JournalBatch
	Order []string
}

var _ JournalBatchStore = (*MemoryJournalBatchStore)(nil)

func (m *MemoryJournalBatchStore) Find(code string) (*JournalBatch, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalBatchStore) Save(item *JournalBatch) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalBatchStore) Remove(code string) bool {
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

func (m *MemoryJournalBatchStore) List() []*JournalBatch {
	out := []*JournalBatch{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalBatchStore() JournalBatchStore {
	return &MemoryJournalBatchStore{Items: map[string]*JournalBatch{}, Order: []string{}}
}

// CachedJournalBatchStore serves reads from a short-lived cache in front of another store.
type CachedJournalBatchStore struct {
	Inner  JournalBatchStore
	Cache  *cache.TTLCache[*JournalBatch]
	Hits   int
	Misses int
}

var _ JournalBatchStore = (*CachedJournalBatchStore)(nil)

func (c *CachedJournalBatchStore) Find(code string) (*JournalBatch, bool) {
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

func (c *CachedJournalBatchStore) Save(item *JournalBatch) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalBatchStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalBatchStore) List() []*JournalBatch {
	return c.Inner.List()
}

func NewCachedJournalBatchStore(inner JournalBatchStore, ttl int, clockValue clock.Clock) JournalBatchStore {
	return &CachedJournalBatchStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalBatch](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalBatchQuery selects journal batches. Empty fields match all.
type JournalBatchQuery struct {
	Country  string
	MinRate  float64
	Statuses []string
	Limit    int
}

func (j *JournalBatchQuery) Matches(item *JournalBatch) bool {
	if j.Country != "" && text.Normalize(item.Country) != text.Normalize(j.Country) {
		return false
	}
	if item.Rate < j.MinRate {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalBatchQuery) Apply(items []*JournalBatch) []*JournalBatch {
	matched := collections.Filter(items, func(candidate *JournalBatch) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalBatches(store JournalBatchStore, query *JournalBatchQuery) []*JournalBatch {
	return query.Apply(store.List())
}

// JournalBatchView how screens and exports show a journal batch.
type JournalBatchView struct {
	Code         string
	Label        string
	SKU          string
	EndsAtText   string
	ExternalRef  string
	ApprovedText string
	RateText     string
	Country      string
	OwnerID      string
	ArchivedText string
	Sequence     string
	StatusLabel  string
}

func ToJournalBatchView(item *JournalBatch) *JournalBatchView {
	return &JournalBatchView{
		Code:         text.Truncate(item.Code, 40),
		Label:        item.Label,
		SKU:          item.SKU,
		EndsAtText:   strconv.Itoa(item.EndsAt),
		ExternalRef:  item.ExternalRef,
		ApprovedText: fmt.Sprintf("%v", item.Approved),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Country:      item.Country,
		OwnerID:      item.OwnerID,
		ArchivedText: fmt.Sprintf("%v", item.Archived),
		Sequence:     strconv.Itoa(item.Sequence),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToJournalBatchViews(items []*JournalBatch) []*JournalBatchView {
	views := []*JournalBatchView{}
	for _, item := range items {
		views = append(views, ToJournalBatchView(item))
	}
	return views
}

func SumJournalBatchView(view *JournalBatchView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedEndsAt) + parsedRate + float64(parsedSequence), nil
}

// JournalBatchReport totals of journal batches by country.
type JournalBatchReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalBatchReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalBatchReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"country", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalBatchReport(title string, items []*JournalBatch, clockValue clock.Clock) *JournalBatchReport {
	groups := collections.GroupBy(items, func(entry *JournalBatch) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalBatch) float64 { return entry.ProjectedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalBatchReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

func JournalBatchSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// ProbeJournalBatch runs the default retry policy against a probe that succeeds late.
func ProbeJournalBatch() int {
	policy := retry.DefaultPolicy("journal-batch")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
