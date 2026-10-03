package drawermilestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CashDrawerRecordStatus where a cash drawer record is in its life cycle.
type CashDrawerRecordStatus string

const (
	CashDrawerRecordStatusCreated   CashDrawerRecordStatus = "created"
	CashDrawerRecordStatusValidated CashDrawerRecordStatus = "validated"
	CashDrawerRecordStatusPublished CashDrawerRecordStatus = "published"
	CashDrawerRecordStatusRetired   CashDrawerRecordStatus = "retired"
)

// CashDrawerRecord is the record of a cash drawer record and its current status.
type CashDrawerRecord struct {
	Code         string
	Title        string
	Attributes   map[string]string
	Channel      string
	Source       string
	UpdatedAt    int
	DiscountRate float64
	Attempts     int
	Status       CashDrawerRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerRecord) IsTerminal() bool {
	switch c.Status {
	case CashDrawerRecordStatusRetired:
		return true
	}
	return false
}

func (c *CashDrawerRecord) CanMoveTo(next CashDrawerRecordStatus) bool {
	switch c.Status {
	case CashDrawerRecordStatusCreated:
		return next == CashDrawerRecordStatusValidated
	case CashDrawerRecordStatusValidated:
		return next == CashDrawerRecordStatusPublished || next == CashDrawerRecordStatusRetired
	case CashDrawerRecordStatusPublished:
		switch next {
		case CashDrawerRecordStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerRecord) MoveTo(next CashDrawerRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (c *CashDrawerRecord) Label() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Title)
}

func (c *CashDrawerRecord) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CashDrawerRecord) NetLoad() float64 {
	return math.Round(c.DiscountRate*float64(c.Attempts)*100) / 100
}

func (c *CashDrawerRecord) Copy() *CashDrawerRecord {
	return &CashDrawerRecord{
		Code:         c.Code,
		Title:        c.Title,
		Attributes:   c.Attributes,
		Channel:      c.Channel,
		Source:       c.Source,
		UpdatedAt:    c.UpdatedAt,
		DiscountRate: c.DiscountRate,
		Attempts:     c.Attempts,
		Status:       c.Status,
	}
}

func (c *CashDrawerRecord) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCashDrawerRecord starts a cash drawer record in status created.
func NewCashDrawerRecord(code string, title string) *CashDrawerRecord {
	return &CashDrawerRecord{
		Code:         code,
		Title:        title,
		Attributes:   map[string]string{},
		Channel:      "",
		Source:       "",
		UpdatedAt:    0,
		DiscountRate: 0.0,
		Attempts:     0,
		Status:       CashDrawerRecordStatusCreated,
	}
}

// CashDrawerRecordRule is a rule a cash drawer record must pass. Check returns its problems, or none.
type CashDrawerRecordRule interface {
	Check(item *CashDrawerRecord) []string
}

type CashDrawerRecordDiscountRateRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerRecordRule = (*CashDrawerRecordDiscountRateRangeRule)(nil)

func (c *CashDrawerRecordDiscountRateRangeRule) Check(item *CashDrawerRecord) []string {
	value := item.DiscountRate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("discount rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerRecordRequiredSourceRule struct {
	Message string
}

var _ CashDrawerRecordRule = (*CashDrawerRecordRequiredSourceRule)(nil)

func (c *CashDrawerRecordRequiredSourceRule) Check(item *CashDrawerRecord) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerRecordTitleLengthRule struct {
	MaxLength int
}

var _ CashDrawerRecordRule = (*CashDrawerRecordTitleLengthRule)(nil)

func (c *CashDrawerRecordTitleLengthRule) Check(item *CashDrawerRecord) []string {
	size := len(item.Title)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerRecordValidator runs every rule of a cash drawer record.
type CashDrawerRecordValidator struct {
	Rules []CashDrawerRecordRule
}

func (c *CashDrawerRecordValidator) Validate(item *CashDrawerRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CashDrawerRecordValidator) RequireValid(item *CashDrawerRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerRecordValidator) ValidateAll(items []*CashDrawerRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerRecordValidator() *CashDrawerRecordValidator {
	return &CashDrawerRecordValidator{
		Rules: []CashDrawerRecordRule{
			&CashDrawerRecordDiscountRateRangeRule{Min: 2.1, Max: 1059.7},
			&CashDrawerRecordRequiredSourceRule{Message: "cash drawer record needs a value"},
			&CashDrawerRecordTitleLengthRule{MaxLength: 120},
		},
	}
}

// CashDrawerRecordStore keeps cash drawer records by code.
type CashDrawerRecordStore interface {
	Find(code string) (*CashDrawerRecord, bool)
	Save(item *CashDrawerRecord)
	Remove(code string) bool
	List() []*CashDrawerRecord
}

// MemoryCashDrawerRecordStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerRecordStore struct {
	Items map[string]*CashDrawerRecord
	Order []string
}

var _ CashDrawerRecordStore = (*MemoryCashDrawerRecordStore)(nil)

func (m *MemoryCashDrawerRecordStore) Find(code string) (*CashDrawerRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerRecordStore) Save(item *CashDrawerRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerRecordStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerRecordStore) List() []*CashDrawerRecord {
	out := []*CashDrawerRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerRecordStore() CashDrawerRecordStore {
	return &MemoryCashDrawerRecordStore{Items: map[string]*CashDrawerRecord{}, Order: []string{}}
}

// CachedCashDrawerRecordStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerRecordStore struct {
	Inner  CashDrawerRecordStore
	Cache  *cache.TTLCache[*CashDrawerRecord]
	Hits   int
	Misses int
}

var _ CashDrawerRecordStore = (*CachedCashDrawerRecordStore)(nil)

func (c *CachedCashDrawerRecordStore) Find(code string) (*CashDrawerRecord, bool) {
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

func (c *CachedCashDrawerRecordStore) Save(item *CashDrawerRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerRecordStore) List() []*CashDrawerRecord {
	return c.Inner.List()
}

func NewCachedCashDrawerRecordStore(inner CashDrawerRecordStore, ttl int, clockValue clock.Clock) CashDrawerRecordStore {
	return &CachedCashDrawerRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerRecord](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerRecordQuery selects cash drawer records. Empty fields match all.
type CashDrawerRecordQuery struct {
	Channel      string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (c *CashDrawerRecordQuery) Matches(item *CashDrawerRecord) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.UpdatedAt < c.MinUpdatedAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerRecordQuery) Apply(items []*CashDrawerRecord) []*CashDrawerRecord {
	matched := collections.Filter(items, func(candidate *CashDrawerRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerRecords(store CashDrawerRecordStore, query *CashDrawerRecordQuery) []*CashDrawerRecord {
	return query.Apply(store.List())
}

// CashDrawerRecordModifier is one step of the cash drawer record calculation.
type CashDrawerRecordModifier interface {
	Describe() string
	Adjust(item *CashDrawerRecord, value float64) float64
}

type ChannelCashDrawerRecordAdjuster struct {
	Factors map[string]float64
}

var _ CashDrawerRecordModifier = (*ChannelCashDrawerRecordAdjuster)(nil)

func (c *ChannelCashDrawerRecordAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelCashDrawerRecordAdjuster) Adjust(item *CashDrawerRecord, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCashDrawerRecordAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CashDrawerRecordModifier = (*TieredCashDrawerRecordAdjuster)(nil)

func (tcdra *TieredCashDrawerRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdra.Bounds))
}

func (tcdra *TieredCashDrawerRecordAdjuster) Adjust(item *CashDrawerRecord, value float64) float64 {
	for index := range len(tcdra.Bounds) {
		if value <= tcdra.Bounds[index] && index < len(tcdra.Rates) {
			return value * tcdra.Rates[index]
		}
	}
	return value
}

type RoundingCashDrawerRecordAdjuster struct {
	Step float64
}

var _ CashDrawerRecordModifier = (*RoundingCashDrawerRecordAdjuster)(nil)

func (r *RoundingCashDrawerRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCashDrawerRecordAdjuster) Adjust(item *CashDrawerRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CashDrawerRecordEngine runs the cash drawer record steps in order and keeps a trace of each.
type CashDrawerRecordEngine struct {
	Steps   []CashDrawerRecordModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CashDrawerRecordEngine) Run(item *CashDrawerRecord) float64 {
	current := item.NetLoad()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CashDrawerRecordEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CashDrawerRecordEngine) EvaluateAll(items []*CashDrawerRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCashDrawerRecordEngine() *CashDrawerRecordEngine {
	return &CashDrawerRecordEngine{
		Steps: []CashDrawerRecordModifier{
			&ChannelCashDrawerRecordAdjuster{Factors: map[string]float64{"west": 0.98}},
			&TieredCashDrawerRecordAdjuster{
				Bounds: []float64{2236.0, 2492.0, 5244.0, 6167.0},
				Rates:  []float64{1.09, 0.89, 0.97, 1.02},
			},
			&RoundingCashDrawerRecordAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 40093.9,
	}
}

// CashDrawerRecordView how screens and exports show a cash drawer record.
type CashDrawerRecordView struct {
	CodeText     string
	Title        string
	ChannelText  string
	Source       string
	UpdatedAt    string
	DiscountRate string
	Attempts     string
	StatusLabel  string
}

func ToCashDrawerRecordView(item *CashDrawerRecord) *CashDrawerRecordView {
	return &CashDrawerRecordView{
		CodeText:     item.Code,
		Title:        item.Title,
		ChannelText:  text.Truncate(item.Channel, 120),
		Source:       item.Source,
		UpdatedAt:    strconv.Itoa(item.UpdatedAt),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerRecordViews(items []*CashDrawerRecord) []*CashDrawerRecordView {
	views := []*CashDrawerRecordView{}
	for _, item := range items {
		views = append(views, ToCashDrawerRecordView(item))
	}
	return views
}

func SumCashDrawerRecordView(view *CashDrawerRecordView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedDiscountRate + float64(parsedAttempts), nil
}

// NormalizeCashDrawerRecordCode puts a cash drawer record code in its canonical CDR- form.
func NormalizeCashDrawerRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDR-") {
		return clean
	}
	return fmt.Sprintf("CDR-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyCashDrawerRecord names the band a cash drawer record score falls in.
func ClassifyCashDrawerRecord(score float64) string {
	if score < 9.5 {
		return "ok"
	}
	if score < 36.2 {
		return "watch"
	}
	if score < 78.0 {
		return "high"
	}
	return "critical"
}
