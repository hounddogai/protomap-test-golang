package review

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PayoutHoldSummaryStatus where a payout hold summary is in its life cycle.
type PayoutHoldSummaryStatus string

const (
	PayoutHoldSummaryStatusCreated   PayoutHoldSummaryStatus = "created"
	PayoutHoldSummaryStatusValidated PayoutHoldSummaryStatus = "validated"
	PayoutHoldSummaryStatusPublished PayoutHoldSummaryStatus = "published"
	PayoutHoldSummaryStatusRetired   PayoutHoldSummaryStatus = "retired"
)

// PayoutHoldSummary is the record of a payout hold summary and its current status.
type PayoutHoldSummary struct {
	Code     string
	Name     string
	Title    string
	Region   string
	Channel  string
	Quantity int
	Status   PayoutHoldSummaryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldSummary) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldSummaryStatusRetired:
		return true
	}
	return false
}

func (p *PayoutHoldSummary) CanMoveTo(next PayoutHoldSummaryStatus) bool {
	switch p.Status {
	case PayoutHoldSummaryStatusCreated:
		switch next {
		case PayoutHoldSummaryStatusValidated, PayoutHoldSummaryStatusRetired:
			return true
		}
		return false
	case PayoutHoldSummaryStatusValidated:
		return next == PayoutHoldSummaryStatusPublished || next == PayoutHoldSummaryStatusRetired
	case PayoutHoldSummaryStatusPublished:
		return next == PayoutHoldSummaryStatusRetired
	}
	return false
}

func (p *PayoutHoldSummary) MoveTo(next PayoutHoldSummaryStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold summary %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldSummary) Label() string {
	return fmt.Sprintf("%v %v", "payout hold summary", p.Code)
}

func (p *PayoutHoldSummary) MeasuredValue() float64 {
	return float64(p.Quantity)
}

func (p *PayoutHoldSummary) Copy() *PayoutHoldSummary {
	return &PayoutHoldSummary{
		Code:     p.Code,
		Name:     p.Name,
		Title:    p.Title,
		Region:   p.Region,
		Channel:  p.Channel,
		Quantity: p.Quantity,
		Status:   p.Status,
	}
}

func (p *PayoutHoldSummary) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPayoutHoldSummary starts a payout hold summary in status created.
func NewPayoutHoldSummary(code string, name string) *PayoutHoldSummary {
	return &PayoutHoldSummary{
		Code:     code,
		Name:     name,
		Title:    "",
		Region:   "",
		Channel:  "",
		Quantity: 0,
		Status:   PayoutHoldSummaryStatusCreated,
	}
}

// PayoutHoldSummaryRule is a rule a payout hold summary must pass. Check returns its problems, or none.
type PayoutHoldSummaryRule interface {
	Check(item *PayoutHoldSummary) []string
}

type PayoutHoldSummaryNameLengthRule struct {
	MaxLength int
}

var _ PayoutHoldSummaryRule = (*PayoutHoldSummaryNameLengthRule)(nil)

func (p *PayoutHoldSummaryNameLengthRule) Check(item *PayoutHoldSummary) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldSummaryQuantityRangeRule struct {
	Min int
	Max int
}

var _ PayoutHoldSummaryRule = (*PayoutHoldSummaryQuantityRangeRule)(nil)

func (p *PayoutHoldSummaryQuantityRangeRule) Check(item *PayoutHoldSummary) []string {
	value := item.Quantity
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("quantity %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PayoutHoldSummaryRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldSummaryRule = (*PayoutHoldSummaryRequiredCodeRule)(nil)

func (p *PayoutHoldSummaryRequiredCodeRule) Check(item *PayoutHoldSummary) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldSummaryTitleLengthRule struct {
	MaxLength int
}

var _ PayoutHoldSummaryRule = (*PayoutHoldSummaryTitleLengthRule)(nil)

func (p *PayoutHoldSummaryTitleLengthRule) Check(item *PayoutHoldSummary) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PayoutHoldSummaryRequiredRegionRule struct {
	Message string
}

var _ PayoutHoldSummaryRule = (*PayoutHoldSummaryRequiredRegionRule)(nil)

func (p *PayoutHoldSummaryRequiredRegionRule) Check(item *PayoutHoldSummary) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldSummaryCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldSummaryRule = (*PayoutHoldSummaryCodeLengthRule)(nil)

func (p *PayoutHoldSummaryCodeLengthRule) Check(item *PayoutHoldSummary) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldSummaryValidator runs every rule of a payout hold summary.
type PayoutHoldSummaryValidator struct {
	Rules []PayoutHoldSummaryRule
}

func (p *PayoutHoldSummaryValidator) Validate(item *PayoutHoldSummary) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PayoutHoldSummaryValidator) RequireValid(item *PayoutHoldSummary) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldSummaryValidator) ValidateAll(items []*PayoutHoldSummary) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldSummaryValidator() *PayoutHoldSummaryValidator {
	return &PayoutHoldSummaryValidator{
		Rules: []PayoutHoldSummaryRule{
			&PayoutHoldSummaryNameLengthRule{MaxLength: 80},
			&PayoutHoldSummaryQuantityRangeRule{Min: 120, Max: 1000},
			&PayoutHoldSummaryRequiredCodeRule{Message: "payout hold summary needs this field"},
			&PayoutHoldSummaryTitleLengthRule{MaxLength: 80},
			&PayoutHoldSummaryRequiredRegionRule{Message: "payout hold summary needs this field"},
			&PayoutHoldSummaryCodeLengthRule{MaxLength: 255},
		},
	}
}

// PayoutHoldSummaryStore keeps payout hold summaries by code.
type PayoutHoldSummaryStore interface {
	Find(code string) (*PayoutHoldSummary, bool)
	Save(item *PayoutHoldSummary)
	Remove(code string) bool
	List() []*PayoutHoldSummary
}

// MemoryPayoutHoldSummaryStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldSummaryStore struct {
	Items map[string]*PayoutHoldSummary
	Order []string
}

var _ PayoutHoldSummaryStore = (*MemoryPayoutHoldSummaryStore)(nil)

func (m *MemoryPayoutHoldSummaryStore) Find(code string) (*PayoutHoldSummary, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldSummaryStore) Save(item *PayoutHoldSummary) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldSummaryStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldSummaryStore) List() []*PayoutHoldSummary {
	out := []*PayoutHoldSummary{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldSummaryStore() PayoutHoldSummaryStore {
	return &MemoryPayoutHoldSummaryStore{Items: map[string]*PayoutHoldSummary{}, Order: []string{}}
}

// CachedPayoutHoldSummaryStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldSummaryStore struct {
	Inner  PayoutHoldSummaryStore
	Cache  *cache.TTLCache[*PayoutHoldSummary]
	Hits   int
	Misses int
}

var _ PayoutHoldSummaryStore = (*CachedPayoutHoldSummaryStore)(nil)

func (c *CachedPayoutHoldSummaryStore) Find(code string) (*PayoutHoldSummary, bool) {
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

func (c *CachedPayoutHoldSummaryStore) Save(item *PayoutHoldSummary) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldSummaryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldSummaryStore) List() []*PayoutHoldSummary {
	return c.Inner.List()
}

func NewCachedPayoutHoldSummaryStore(inner PayoutHoldSummaryStore, ttl int, clockValue clock.Clock) PayoutHoldSummaryStore {
	return &CachedPayoutHoldSummaryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldSummary](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldSummaryQuery selects payout hold summaries. Empty fields match all.
type PayoutHoldSummaryQuery struct {
	Region      string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (p *PayoutHoldSummaryQuery) Matches(item *PayoutHoldSummary) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Quantity < p.MinQuantity {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldSummaryQuery) Apply(items []*PayoutHoldSummary) []*PayoutHoldSummary {
	matched := collections.Filter(items, func(candidate *PayoutHoldSummary) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldSummaries(store PayoutHoldSummaryStore, query *PayoutHoldSummaryQuery) []*PayoutHoldSummary {
	return query.Apply(store.List())
}

// PayoutHoldSummaryService moves payout hold summaries through their life cycle and keeps a journal of what
// it did.
type PayoutHoldSummaryService struct {
	Store     PayoutHoldSummaryStore
	Validator *PayoutHoldSummaryValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PayoutHoldSummaryService) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldSummaryService) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold summary %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldSummaryStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PayoutHoldSummaryService) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold summary %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldSummaryStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PayoutHoldSummaryService) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPayoutHoldSummaryService(store PayoutHoldSummaryStore, clockValue clock.Clock) *PayoutHoldSummaryService {
	return &PayoutHoldSummaryService{
		Store:     store,
		Validator: DefaultPayoutHoldSummaryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPayoutHoldSummary names the band a payout hold summary score falls in.
func ClassifyPayoutHoldSummary(score float64) string {
	if score < 33.9 {
		return "watch"
	}
	if score < 44.9 {
		return "minimal"
	}
	if score < 76.9 {
		return "elevated"
	}
	return "medium"
}

// ProbePayoutHoldSummary runs the default retry policy against a probe that succeeds late.
func ProbePayoutHoldSummary() int {
	policy := retry.DefaultPolicy("payout-hold-summary")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
