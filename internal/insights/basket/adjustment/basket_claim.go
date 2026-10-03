package adjustment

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

// BasketClaimStatus where a basket claim is in its life cycle.
type BasketClaimStatus string

const (
	BasketClaimStatusRequested BasketClaimStatus = "requested"
	BasketClaimStatusGranted   BasketClaimStatus = "granted"
	BasketClaimStatusRevoked   BasketClaimStatus = "revoked"
	BasketClaimStatusExpired   BasketClaimStatus = "expired"
)

// BasketClaim is the record of a basket claim and its current status.
type BasketClaim struct {
	Code         string
	Label        string
	Pinned       bool
	Reviewer     string
	CreatedAt    int
	Ratio        float64
	SKU          string
	ExpiresAt    int
	ContactEmail string
	Status       BasketClaimStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketClaim) IsTerminal() bool {
	switch b.Status {
	case BasketClaimStatusExpired:
		return true
	}
	return false
}

func (b *BasketClaim) CanMoveTo(next BasketClaimStatus) bool {
	switch b.Status {
	case BasketClaimStatusRequested:
		return next == BasketClaimStatusRevoked
	case BasketClaimStatusGranted:
		return next == BasketClaimStatusRevoked || next == BasketClaimStatusExpired
	case BasketClaimStatusRevoked:
		switch next {
		case BasketClaimStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (b *BasketClaim) MoveTo(next BasketClaimStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket claim %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.CreatedAt = int(time.Now().Unix())
	return nil
}

func (b *BasketClaim) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", b.Code, b.Label)
}

func (b *BasketClaim) AdjustedTotal() float64 {
	return math.Round(b.Ratio*float64(b.ExpiresAt)*100) / 100
}

func (b *BasketClaim) Copy() *BasketClaim {
	return &BasketClaim{
		Code:         b.Code,
		Label:        b.Label,
		Pinned:       b.Pinned,
		Reviewer:     b.Reviewer,
		CreatedAt:    b.CreatedAt,
		Ratio:        b.Ratio,
		SKU:          b.SKU,
		ExpiresAt:    b.ExpiresAt,
		ContactEmail: b.ContactEmail,
		Status:       b.Status,
	}
}

func (b *BasketClaim) GroupKey() string {
	return text.Normalize(b.Label)
}

// NewBasketClaim starts a basket claim in status requested.
func NewBasketClaim(code string, label string) *BasketClaim {
	return &BasketClaim{
		Code:         code,
		Label:        label,
		Pinned:       false,
		Reviewer:     "",
		CreatedAt:    0,
		Ratio:        0.0,
		SKU:          "",
		ExpiresAt:    0,
		ContactEmail: "",
		Status:       BasketClaimStatusRequested,
	}
}

// BasketClaimRule is a rule a basket claim must pass. Check returns its problems, or none.
type BasketClaimRule interface {
	Check(item *BasketClaim) []string
}

type BasketClaimPinnedGuardRule struct {
	Limit int
}

var _ BasketClaimRule = (*BasketClaimPinnedGuardRule)(nil)

func (b *BasketClaimPinnedGuardRule) Check(item *BasketClaim) []string {
	if item.Pinned && item.CreatedAt > b.Limit {
		return []string{fmt.Sprintf("created at %v exceeds %v while pinned", item.CreatedAt, b.Limit)}
	}
	return []string{}
}

type BasketClaimExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ BasketClaimRule = (*BasketClaimExpiresAtRangeRule)(nil)

func (b *BasketClaimExpiresAtRangeRule) Check(item *BasketClaim) []string {
	value := item.ExpiresAt
	problems := []string{}
	if value < b.Min {
		problems = append(problems, fmt.Sprintf("expires at %v is below %v", value, b.Min))
	}
	if value > b.Max {
		problems = append(problems, fmt.Sprintf("expires at %v is above %v", value, b.Max))
	}
	return problems
}

type BasketClaimCodeLengthRule struct {
	MaxLength int
}

var _ BasketClaimRule = (*BasketClaimCodeLengthRule)(nil)

func (b *BasketClaimCodeLengthRule) Check(item *BasketClaim) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketClaimRequiredSKURule struct {
	Message string
}

var _ BasketClaimRule = (*BasketClaimRequiredSKURule)(nil)

func (b *BasketClaimRequiredSKURule) Check(item *BasketClaim) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{b.Message}
	}
	return []string{}
}

type BasketClaimCodePrefixRule struct {
	Prefix string
}

var _ BasketClaimRule = (*BasketClaimCodePrefixRule)(nil)

func (b *BasketClaimCodePrefixRule) Check(item *BasketClaim) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(b.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", b.Prefix)}
	}
	return []string{}
}

type BasketClaimAllowedCodeRule struct {
	Allowed []string
}

var _ BasketClaimRule = (*BasketClaimAllowedCodeRule)(nil)

func (b *BasketClaimAllowedCodeRule) Check(item *BasketClaim) []string {
	if len(b.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(b.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is duplicated", item.Code)}
	}
	return []string{}
}

// BasketClaimValidator runs every rule of a basket claim.
type BasketClaimValidator struct {
	Rules []BasketClaimRule
}

func (b *BasketClaimValidator) Validate(item *BasketClaim) []string {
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

func (b *BasketClaimValidator) RequireValid(item *BasketClaim) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketClaimValidator) ValidateAll(items []*BasketClaim) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketClaimValidator() *BasketClaimValidator {
	return &BasketClaimValidator{
		Rules: []BasketClaimRule{
			&BasketClaimPinnedGuardRule{Limit: 255},
			&BasketClaimExpiresAtRangeRule{Min: 80, Max: 1000},
			&BasketClaimCodeLengthRule{MaxLength: 16},
			&BasketClaimRequiredSKURule{Message: "basket claim needs an entry"},
			&BasketClaimCodePrefixRule{Prefix: "OPS"},
			&BasketClaimAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// BasketClaimStore keeps basket claims by code.
type BasketClaimStore interface {
	Find(code string) (*BasketClaim, bool)
	Save(item *BasketClaim)
	Remove(code string) bool
	List() []*BasketClaim
}

// MemoryBasketClaimStore keeps records in memory, in the order they were first saved.
type MemoryBasketClaimStore struct {
	Items map[string]*BasketClaim
	Order []string
}

var _ BasketClaimStore = (*MemoryBasketClaimStore)(nil)

func (m *MemoryBasketClaimStore) Find(code string) (*BasketClaim, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketClaimStore) Save(item *BasketClaim) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketClaimStore) Remove(code string) bool {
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

func (m *MemoryBasketClaimStore) List() []*BasketClaim {
	out := []*BasketClaim{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketClaimStore() BasketClaimStore {
	return &MemoryBasketClaimStore{Items: map[string]*BasketClaim{}, Order: []string{}}
}

// CachedBasketClaimStore serves reads from a short-lived cache in front of another store.
type CachedBasketClaimStore struct {
	Inner  BasketClaimStore
	Cache  *cache.TTLCache[*BasketClaim]
	Hits   int
	Misses int
}

var _ BasketClaimStore = (*CachedBasketClaimStore)(nil)

func (c *CachedBasketClaimStore) Find(code string) (*BasketClaim, bool) {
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

func (c *CachedBasketClaimStore) Save(item *BasketClaim) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketClaimStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketClaimStore) List() []*BasketClaim {
	return c.Inner.List()
}

func NewCachedBasketClaimStore(inner BasketClaimStore, ttl int, clockValue clock.Clock) BasketClaimStore {
	return &CachedBasketClaimStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketClaim](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketClaimQuery selects basket claims. Empty fields match all.
type BasketClaimQuery struct {
	Label    string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (b *BasketClaimQuery) Matches(item *BasketClaim) bool {
	if b.Label != "" && text.Normalize(item.Label) != text.Normalize(b.Label) {
		return false
	}
	if item.Ratio < b.MinRatio {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketClaimQuery) Apply(items []*BasketClaim) []*BasketClaim {
	matched := collections.Filter(items, func(candidate *BasketClaim) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketClaims(store BasketClaimStore, query *BasketClaimQuery) []*BasketClaim {
	return query.Apply(store.List())
}

// BasketClaimView how screens and exports show a basket claim.
type BasketClaimView struct {
	CodeText      string
	Label         string
	Pinned        string
	Reviewer      string
	CreatedAtText string
	Ratio         string
	SKU           string
	ExpiresAt     string
	ContactEmail  string
	StatusLabel   string
}

func ToBasketClaimView(item *BasketClaim) *BasketClaimView {
	return &BasketClaimView{
		CodeText:      item.Code,
		Label:         text.Truncate(item.Label, 120),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		Reviewer:      item.Reviewer,
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		SKU:           text.Truncate(item.SKU, 80),
		ExpiresAt:     strconv.Itoa(item.ExpiresAt),
		ContactEmail:  item.ContactEmail,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToBasketClaimViews(items []*BasketClaim) []*BasketClaimView {
	views := []*BasketClaimView{}
	for _, item := range items {
		views = append(views, ToBasketClaimView(item))
	}
	return views
}

func SumBasketClaimView(view *BasketClaimView) (float64, error) {
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedCreatedAt) + parsedRatio + float64(parsedExpiresAt), nil
}

// BasketClaimReport totals of basket claims by label.
type BasketClaimReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (b *BasketClaimReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(b.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return b.Totals[key] })
	return collections.Take(ranked, count)
}

func (b *BasketClaimReport) Render() string {
	tableValue := table.NewTable(b.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(b.Totals)) {
		total := b.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(b.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildBasketClaimReport(title string, items []*BasketClaim, clockValue clock.Clock) *BasketClaimReport {
	groups := collections.GroupBy(items, func(entry *BasketClaim) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *BasketClaim) float64 { return entry.AdjustedTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &BasketClaimReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// BasketClaimService moves basket claims through their life cycle and keeps a journal of what it did.
type BasketClaimService struct {
	Store     BasketClaimStore
	Validator *BasketClaimValidator
	Clock     clock.Clock
	Journal   []string
}

func (b *BasketClaimService) note(message string) {
	b.Journal = append(b.Journal, fmt.Sprintf("%v %v", b.Clock.Now(), message))
}

func (b *BasketClaimService) Advance(code string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket claim %v not found", code)
	}
	if err := b.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(BasketClaimStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (b *BasketClaimService) Settle(code string, reason string) error {
	item, ok := b.Store.Find(code)
	if !ok {
		return fmt.Errorf("basket claim %v not found", code)
	}
	if item.IsTerminal() {
		b.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(BasketClaimStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	b.Store.Save(item)
	b.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (b *BasketClaimService) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range b.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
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

func NewBasketClaimService(store BasketClaimStore, clockValue clock.Clock) *BasketClaimService {
	return &BasketClaimService{
		Store:     store,
		Validator: DefaultBasketClaimValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// BasketClaimBudgetFit counts how many amounts fit in a budget of 32627.0, in order.
func BasketClaimBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 32627.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func BasketClaimBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyBasketClaim names the band a basket claim score falls in.
func ClassifyBasketClaim(score float64) string {
	if score < 1.2 {
		return "ok"
	}
	if score < 25.4 {
		return "high"
	}
	if score < 65.4 {
		return "low"
	}
	if score < 89.5 {
		return "minimal"
	}
	return "elevated"
}
