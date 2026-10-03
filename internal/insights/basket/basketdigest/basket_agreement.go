package basketdigest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketAgreementStatus where a basket agreement is in its life cycle.
type BasketAgreementStatus string

const (
	BasketAgreementStatusRequested BasketAgreementStatus = "requested"
	BasketAgreementStatusGranted   BasketAgreementStatus = "granted"
	BasketAgreementStatusRevoked   BasketAgreementStatus = "revoked"
	BasketAgreementStatusExpired   BasketAgreementStatus = "expired"
)

// BasketAgreement is one basket agreement, with what the planners need to act on it.
type BasketAgreement struct {
	Code     string
	Title    string
	Version  int
	Quantity int
	Summary  string
	Retries  int
	Status   BasketAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketAgreement) IsTerminal() bool {
	switch b.Status {
	case BasketAgreementStatusExpired:
		return true
	}
	return false
}

func (b *BasketAgreement) CanMoveTo(next BasketAgreementStatus) bool {
	switch b.Status {
	case BasketAgreementStatusRequested:
		return next == BasketAgreementStatusGranted || next == BasketAgreementStatusExpired
	case BasketAgreementStatusGranted:
		return next == BasketAgreementStatusRevoked
	case BasketAgreementStatusRevoked:
		switch next {
		case BasketAgreementStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BasketAgreement) MoveTo(next BasketAgreementStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket agreement %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.Version += 1
	return nil
}

func (b *BasketAgreement) Label() string {
	return fmt.Sprintf("%v %v", "basket agreement", b.Code)
}

func (b *BasketAgreement) ProjectedTotal() float64 {
	return math.Round((float64(b.Retries)-float64(b.Version))*100) / 100
}

func (b *BasketAgreement) Copy() *BasketAgreement {
	return &BasketAgreement{
		Code:     b.Code,
		Title:    b.Title,
		Version:  b.Version,
		Quantity: b.Quantity,
		Summary:  b.Summary,
		Retries:  b.Retries,
		Status:   b.Status,
	}
}

func (b *BasketAgreement) GroupKey() string {
	return text.Normalize(b.Title)
}

// NewBasketAgreement starts a basket agreement in status requested.
func NewBasketAgreement(code string, title string) *BasketAgreement {
	return &BasketAgreement{
		Code:     code,
		Title:    title,
		Version:  0,
		Quantity: 0,
		Summary:  "",
		Retries:  0,
		Status:   BasketAgreementStatusRequested,
	}
}

// BasketAgreementRule is a rule a basket agreement must pass. Check returns its problems, or none.
type BasketAgreementRule interface {
	Check(item *BasketAgreement) []string
}

type BasketAgreementRequiredTitleRule struct {
	Message string
}

var _ BasketAgreementRule = (*BasketAgreementRequiredTitleRule)(nil)

func (b *BasketAgreementRequiredTitleRule) Check(item *BasketAgreement) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketAgreementRequiredSummaryRule struct {
	Message string
}

var _ BasketAgreementRule = (*BasketAgreementRequiredSummaryRule)(nil)

func (b *BasketAgreementRequiredSummaryRule) Check(item *BasketAgreement) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketAgreementVersionRangeRule struct {
	Min int
	Max int
}

var _ BasketAgreementRule = (*BasketAgreementVersionRangeRule)(nil)

func (b *BasketAgreementVersionRangeRule) Check(item *BasketAgreement) []string {
	value := item.Version
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("version %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("version %v is above %v", value, b.Max))
	}
	return problems
}

// BasketAgreementValidator runs every rule of a basket agreement.
type BasketAgreementValidator struct {
	Rules []BasketAgreementRule
}

func (b *BasketAgreementValidator) Validate(item *BasketAgreement) []string {
	problems := []string{}
	for _, rule := range b.Rules {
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

func (b *BasketAgreementValidator) RequireValid(item *BasketAgreement) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketAgreementValidator) ValidateAll(items []*BasketAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketAgreementValidator() *BasketAgreementValidator {
	return &BasketAgreementValidator{
		Rules: []BasketAgreementRule{
			&BasketAgreementRequiredTitleRule{Message: "basket agreement needs an entry"},
			&BasketAgreementRequiredSummaryRule{Message: "basket agreement needs this field"},
			&BasketAgreementVersionRangeRule{Min: 32, Max: 86400},
		},
	}
}

// BasketAgreementStore keeps basket agreements by code.
type BasketAgreementStore interface {
	Find(code string) (*BasketAgreement, bool)
	Save(item *BasketAgreement)
	Remove(code string) bool
	List() []*BasketAgreement
}

// MemoryBasketAgreementStore keeps records in memory, in the order they were first saved.
type MemoryBasketAgreementStore struct {
	Items map[string]*BasketAgreement
	Order []string
}

var _ BasketAgreementStore = (*MemoryBasketAgreementStore)(nil)

func (m *MemoryBasketAgreementStore) Find(code string) (*BasketAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketAgreementStore) Save(item *BasketAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketAgreementStore) Remove(code string) bool {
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

func (m *MemoryBasketAgreementStore) List() []*BasketAgreement {
	out := []*BasketAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketAgreementStore() BasketAgreementStore {
	return &MemoryBasketAgreementStore{Items: map[string]*BasketAgreement{}, Order: []string{}}
}

// CachedBasketAgreementStore serves reads from a short-lived cache in front of another store.
type CachedBasketAgreementStore struct {
	Inner  BasketAgreementStore
	Cache  *cache.TTLCache[*BasketAgreement]
	Hits   int
	Misses int
}

var _ BasketAgreementStore = (*CachedBasketAgreementStore)(nil)

func (c *CachedBasketAgreementStore) Find(code string) (*BasketAgreement, bool) {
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

func (c *CachedBasketAgreementStore) Save(item *BasketAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketAgreementStore) List() []*BasketAgreement {
	return c.Inner.List()
}

func NewCachedBasketAgreementStore(inner BasketAgreementStore, ttl int, clockValue clock.Clock) BasketAgreementStore {
	return &CachedBasketAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketAgreement](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketAgreementQuery selects basket agreements. Empty fields match all.
type BasketAgreementQuery struct {
	Title      string
	MinRetries int
	Statuses   []string
	Limit      int
}

func (b *BasketAgreementQuery) Matches(item *BasketAgreement) bool {
	if b.Title != "" && text.Normalize(item.Title) != text.Normalize(b.Title) {
		return false
	}
	if item.Retries < b.MinRetries {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketAgreementQuery) Apply(items []*BasketAgreement) []*BasketAgreement {
	matched := collections.Filter(items, func(candidate *BasketAgreement) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketAgreements(store BasketAgreementStore, query *BasketAgreementQuery) []*BasketAgreement {
	return query.Apply(store.List())
}

// BasketAgreementView how screens and exports show a basket agreement.
type BasketAgreementView struct {
	Code        string
	Title       string
	Version     string
	Quantity    string
	Summary     string
	Retries     string
	StatusLabel string
}

func ToBasketAgreementView(item *BasketAgreement) *BasketAgreementView {
	return &BasketAgreementView{
		Code:        text.Truncate(item.Code, 64),
		Title:       item.Title,
		Version:     strconv.Itoa(item.Version),
		Quantity:    strconv.Itoa(item.Quantity),
		Summary:     item.Summary,
		Retries:     strconv.Itoa(item.Retries),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBasketAgreementViews(items []*BasketAgreement) []*BasketAgreementView {
	views := []*BasketAgreementView{}
	for _, item := range items {
		views = append(views, ToBasketAgreementView(item))
	}
	return views
}

func SumBasketAgreementView(view *BasketAgreementView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	return float64(parsedVersion) + float64(parsedQuantity) + float64(parsedRetries), nil
}

// BasketAgreementWorkflow moves basket agreements through their life cycle and keeps a journal of what it
// did.
type BasketAgreementWorkflow struct {
	Store     BasketAgreementStore
	Validator *BasketAgreementValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BasketAgreementWorkflow) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketAgreementWorkflow) Submit(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket agreement %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketAgreementStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (b *BasketAgreementWorkflow) Retire(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket agreement %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketAgreementStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (b *BasketAgreementWorkflow) Scan(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := b.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		b.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewBasketAgreementWorkflow(store BasketAgreementStore, clockValue clock.Clock) *BasketAgreementWorkflow {
	return &BasketAgreementWorkflow{
		Store:     store,
		Validator: DefaultBasketAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func BasketAgreementSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func BasketAgreementBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyBasketAgreement names the band a basket agreement score falls in.
func ClassifyBasketAgreement(score float64) string {
	if score < 39.2 {
		return "minimal"
	}
	if score < 72.4 {
		return "high"
	}
	if score < 76.0 {
		return "ok"
	}
	return "elevated"
}

// NormalizeBasketAgreementCode puts a basket agreement code in its canonical BA- form.
func NormalizeBasketAgreementCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "BA-") {
		return clean
	}
	return fmt.Sprintf("BA-%v", strings.ReplaceAll(clean, " ", "-"))
}
