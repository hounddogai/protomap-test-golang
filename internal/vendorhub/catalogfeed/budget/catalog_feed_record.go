package budget

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedRecordStatus where a catalog feed record is in its life cycle.
type CatalogFeedRecordStatus string

const (
	CatalogFeedRecordStatusNew     CatalogFeedRecordStatus = "new"
	CatalogFeedRecordStatusQueued  CatalogFeedRecordStatus = "queued"
	CatalogFeedRecordStatusRunning CatalogFeedRecordStatus = "running"
	CatalogFeedRecordStatusDone    CatalogFeedRecordStatus = "done"
	CatalogFeedRecordStatusFailed  CatalogFeedRecordStatus = "failed"
)

// CatalogFeedRecord is one catalog feed record, with what the planners need to act on it.
type CatalogFeedRecord struct {
	Code         string
	Title        string
	Reviewer     string
	Retries      int
	ContactEmail string
	Quantity     int
	Active       bool
	ExternalRef  string
	BasketSize   int
	ShelfCode    string
	Status       CatalogFeedRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedRecord) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedRecordStatusFailed:
		return true
	}
	return false
}

func (c *CatalogFeedRecord) CanMoveTo(next CatalogFeedRecordStatus) bool {
	switch c.Status {
	case CatalogFeedRecordStatusNew:
		switch next {
		case CatalogFeedRecordStatusDone, CatalogFeedRecordStatusFailed:
			return true
		}
		return false
	case CatalogFeedRecordStatusQueued:
		return next == CatalogFeedRecordStatusDone || next == CatalogFeedRecordStatusFailed
	case CatalogFeedRecordStatusRunning:
		switch next {
		case CatalogFeedRecordStatusDone, CatalogFeedRecordStatusFailed:
			return true
		}
		return false
	case CatalogFeedRecordStatusDone:
		switch next {
		case CatalogFeedRecordStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedRecord) MoveTo(next CatalogFeedRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedRecord) Label() string {
	return fmt.Sprintf("%v %v", "catalog feed record", c.Code)
}

func (c *CatalogFeedRecord) NetLoad() float64 {
	return math.Round(float64(c.Retries)*float64(c.Quantity)*100) / 100
}

func (c *CatalogFeedRecord) Copy() *CatalogFeedRecord {
	return &CatalogFeedRecord{
		Code:         c.Code,
		Title:        c.Title,
		Reviewer:     c.Reviewer,
		Retries:      c.Retries,
		ContactEmail: c.ContactEmail,
		Quantity:     c.Quantity,
		Active:       c.Active,
		ExternalRef:  c.ExternalRef,
		BasketSize:   c.BasketSize,
		ShelfCode:    c.ShelfCode,
		Status:       c.Status,
	}
}

func (c *CatalogFeedRecord) GroupKey() string {
	return text.Normalize(c.Title)
}

// NewCatalogFeedRecord starts a catalog feed record in status new.
func NewCatalogFeedRecord(code string, title string) *CatalogFeedRecord {
	return &CatalogFeedRecord{
		Code:         code,
		Title:        title,
		Reviewer:     "",
		Retries:      0,
		ContactEmail: "",
		Quantity:     0,
		Active:       false,
		ExternalRef:  "",
		BasketSize:   0,
		ShelfCode:    "",
		Status:       CatalogFeedRecordStatusNew,
	}
}

// CatalogFeedRecordRule is a rule a catalog feed record must pass. Check returns its problems, or none.
type CatalogFeedRecordRule interface {
	Check(item *CatalogFeedRecord) []string
}

type CatalogFeedRecordCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedRecordRule = (*CatalogFeedRecordCodeLengthRule)(nil)

func (c *CatalogFeedRecordCodeLengthRule) Check(item *CatalogFeedRecord) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedRecordCodePrefixRule struct {
	Prefix string
}

var _ CatalogFeedRecordRule = (*CatalogFeedRecordCodePrefixRule)(nil)

func (c *CatalogFeedRecordCodePrefixRule) Check(item *CatalogFeedRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CatalogFeedRecordQuantityRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedRecordRule = (*CatalogFeedRecordQuantityRangeRule)(nil)

func (c *CatalogFeedRecordQuantityRangeRule) Check(item *CatalogFeedRecord) []string {
	value := item.Quantity
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedRecordBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedRecordRule = (*CatalogFeedRecordBasketSizeRangeRule)(nil)

func (c *CatalogFeedRecordBasketSizeRangeRule) Check(item *CatalogFeedRecord) []string {
	value := item.BasketSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedRecordRetriesRangeRule struct {
	Min int
	Max int
}

var _ CatalogFeedRecordRule = (*CatalogFeedRecordRetriesRangeRule)(nil)

func (c *CatalogFeedRecordRetriesRangeRule) Check(item *CatalogFeedRecord) []string {
	value := item.Retries
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedRecordTitleLengthRule struct {
	MaxLength int
}

var _ CatalogFeedRecordRule = (*CatalogFeedRecordTitleLengthRule)(nil)

func (c *CatalogFeedRecordTitleLengthRule) Check(item *CatalogFeedRecord) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CatalogFeedRecordValidator runs every rule of a catalog feed record.
type CatalogFeedRecordValidator struct {
	Rules []CatalogFeedRecordRule
}

func (c *CatalogFeedRecordValidator) Validate(item *CatalogFeedRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedRecordValidator) RequireValid(item *CatalogFeedRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedRecordValidator) ValidateAll(items []*CatalogFeedRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedRecordValidator() *CatalogFeedRecordValidator {
	return &CatalogFeedRecordValidator{
		Rules: []CatalogFeedRecordRule{
			&CatalogFeedRecordCodeLengthRule{MaxLength: 3600},
			&CatalogFeedRecordCodePrefixRule{Prefix: "ACM"},
			&CatalogFeedRecordQuantityRangeRule{Min: 64, Max: 3600},
			&CatalogFeedRecordBasketSizeRangeRule{Min: 32, Max: 255},
			&CatalogFeedRecordRetriesRangeRule{Min: 3600, Max: 86400},
			&CatalogFeedRecordTitleLengthRule{MaxLength: 16},
		},
	}
}

// CatalogFeedRecordStore keeps catalog feed records by code.
type CatalogFeedRecordStore interface {
	Find(code string) (*CatalogFeedRecord, bool)
	Save(item *CatalogFeedRecord)
	Remove(code string) bool
	List() []*CatalogFeedRecord
}

// MemoryCatalogFeedRecordStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedRecordStore struct {
	Items map[string]*CatalogFeedRecord
	Order []string
}

var _ CatalogFeedRecordStore = (*MemoryCatalogFeedRecordStore)(nil)

func (m *MemoryCatalogFeedRecordStore) Find(code string) (*CatalogFeedRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedRecordStore) Save(item *CatalogFeedRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedRecordStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedRecordStore) List() []*CatalogFeedRecord {
	out := []*CatalogFeedRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedRecordStore() CatalogFeedRecordStore {
	return &MemoryCatalogFeedRecordStore{Items: map[string]*CatalogFeedRecord{}, Order: []string{}}
}

// CachedCatalogFeedRecordStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedRecordStore struct {
	Inner  CatalogFeedRecordStore
	Cache  *cache.TTLCache[*CatalogFeedRecord]
	Hits   int
	Misses int
}

var _ CatalogFeedRecordStore = (*CachedCatalogFeedRecordStore)(nil)

func (c *CachedCatalogFeedRecordStore) Find(code string) (*CatalogFeedRecord, bool) {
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

func (c *CachedCatalogFeedRecordStore) Save(item *CatalogFeedRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedRecordStore) List() []*CatalogFeedRecord {
	return c.Inner.List()
}

func NewCachedCatalogFeedRecordStore(inner CatalogFeedRecordStore, ttl int, clockValue clock.Clock) CatalogFeedRecordStore {
	return &CachedCatalogFeedRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedRecordQuery selects catalog feed records. Empty fields match all.
type CatalogFeedRecordQuery struct {
	Title       string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (c *CatalogFeedRecordQuery) Matches(item *CatalogFeedRecord) bool {
	if c.Title != "" && text.Normalize(item.Title) != text.Normalize(c.Title) {
		return false
	}
	if item.Quantity < c.MinQuantity {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedRecordQuery) Apply(items []*CatalogFeedRecord) []*CatalogFeedRecord {
	matched := collections.Filter(items, func(candidate *CatalogFeedRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedRecords(store CatalogFeedRecordStore, query *CatalogFeedRecordQuery) []*CatalogFeedRecord {
	return query.Apply(store.List())
}

// CatalogFeedRecordModifier is one step of the catalog feed record calculation.
type CatalogFeedRecordModifier interface {
	Describe() string
	Adjust(item *CatalogFeedRecord, value float64) float64
}

type CapCatalogFeedRecordAdjuster struct {
	Cap float64
}

var _ CatalogFeedRecordModifier = (*CapCatalogFeedRecordAdjuster)(nil)

func (c *CapCatalogFeedRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCatalogFeedRecordAdjuster) Adjust(item *CatalogFeedRecord, value float64) float64 {
	return min(value, c.Cap)
}

type CatalogFeedRecordQuantityOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedRecordModifier = (*CatalogFeedRecordQuantityOffsetAdjuster)(nil)

func (c *CatalogFeedRecordQuantityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus quantity times %v", c.Weight)
}

func (c *CatalogFeedRecordQuantityOffsetAdjuster) Adjust(item *CatalogFeedRecord, value float64) float64 {
	return value + float64(item.Quantity)*c.Weight
}

type FlaggedCatalogFeedRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CatalogFeedRecordModifier = (*FlaggedCatalogFeedRecordAdjuster)(nil)

func (f *FlaggedCatalogFeedRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCatalogFeedRecordAdjuster) Adjust(item *CatalogFeedRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// CatalogFeedRecordEngine runs the catalog feed record steps in order and keeps a trace of each.
type CatalogFeedRecordEngine struct {
	Steps   []CatalogFeedRecordModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedRecordEngine) Run(item *CatalogFeedRecord) float64 {
	current := item.NetLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedRecordEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedRecordEngine) EvaluateAll(items []*CatalogFeedRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCatalogFeedRecordEngine(flagsValue *flags.Registry) *CatalogFeedRecordEngine {
	return &CatalogFeedRecordEngine{
		Steps: []CatalogFeedRecordModifier{
			&CapCatalogFeedRecordAdjuster{Cap: 9172.0},
			&CatalogFeedRecordQuantityOffsetAdjuster{Weight: 0.38},
			&FlaggedCatalogFeedRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "catalog-feed-record-pending",
				Percent: -7.9,
			},
		},
		Trace:   []string{},
		Floor:   3.1,
		Ceiling: 76736.2,
	}
}

// CatalogFeedRecordBudgetFit counts how many amounts fit in a budget of 45105.0, in order.
func CatalogFeedRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 45105.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeCatalogFeedRecord runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedRecord() int {
	policy := retry.DefaultPolicy("catalog-feed-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
