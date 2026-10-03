package slot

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// BasketScoreStatus where a basket score is in its life cycle.
type BasketScoreStatus string

const (
	BasketScoreStatusNew     BasketScoreStatus = "new"
	BasketScoreStatusQueued  BasketScoreStatus = "queued"
	BasketScoreStatusRunning BasketScoreStatus = "running"
	BasketScoreStatusDone    BasketScoreStatus = "done"
	BasketScoreStatusFailed  BasketScoreStatus = "failed"
)

// BasketScore is a basket score. Its code is unique within a tenant.
type BasketScore struct {
	Code       string
	Name       string
	Limit      int
	StartsAt   int
	Aisle      string
	Title      string
	TaxCode    string
	Ratio      float64
	Attributes map[string]string
	Budget     float64
	Status     BasketScoreStatus
}

// IsTerminal reports whether the record can no longer change status.
func (b *BasketScore) IsTerminal() bool {
	switch b.Status {
	case BasketScoreStatusFailed:
		return true
	}
	return false
}

func (b *BasketScore) CanMoveTo(next BasketScoreStatus) bool {
	switch b.Status {
	case BasketScoreStatusNew:
		return next == BasketScoreStatusFailed
	case BasketScoreStatusQueued:
		switch next {
		case BasketScoreStatusDone, BasketScoreStatusFailed:
			return true
		}
		return false
	case BasketScoreStatusRunning:
		switch next {
		case BasketScoreStatusFailed:
			return true
		}
		return false
	case BasketScoreStatusDone:
		switch next {
		case BasketScoreStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (b *BasketScore) MoveTo(next BasketScoreStatus) error {
	if !b.CanMoveTo(next) {
		return fmt.Errorf("basket score %v cannot move from %v to %v", b.Code, b.Status, next)
	}
	b.Status = next
	b.StartsAt = int(time.Now().Unix())
	return nil
}

func (b *BasketScore) Label() string {
	return fmt.Sprintf("%v [%v]", b.Code, b.Name)
}

func (b *BasketScore) Attribute(key string, fallback string) string {
	found, ok := b.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (b *BasketScore) ProjectedVolume() float64 {
	return math.Round(b.Budget*float64(b.StartsAt)*100) / 100
}

func (b *BasketScore) Copy() *BasketScore {
	return &BasketScore{
		Code:       b.Code,
		Name:       b.Name,
		Limit:      b.Limit,
		StartsAt:   b.StartsAt,
		Aisle:      b.Aisle,
		Title:      b.Title,
		TaxCode:    b.TaxCode,
		Ratio:      b.Ratio,
		Attributes: b.Attributes,
		Budget:     b.Budget,
		Status:     b.Status,
	}
}

func (b *BasketScore) GroupKey() string {
	return text.Normalize(b.Name)
}

// NewBasketScore starts a basket score in status new.
func NewBasketScore(code string, name string) *BasketScore {
	return &BasketScore{
		Code:       code,
		Name:       name,
		Limit:      0,
		StartsAt:   0,
		Aisle:      "",
		Title:      "",
		TaxCode:    "",
		Ratio:      0.0,
		Attributes: map[string]string{},
		Budget:     0.0,
		Status:     BasketScoreStatusNew,
	}
}

// BasketScoreRule is a rule a basket score must pass. Check returns its problems, or none.
type BasketScoreRule interface {
	Check(item *BasketScore) []string
}

type BasketScoreAisleLengthRule struct {
	MaxLength int
}

var _ BasketScoreRule = (*BasketScoreAisleLengthRule)(nil)

func (b *BasketScoreAisleLengthRule) Check(item *BasketScore) []string {
	size := len(item.Aisle)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketScoreCodeLengthRule struct {
	MaxLength int
}

var _ BasketScoreRule = (*BasketScoreCodeLengthRule)(nil)

func (b *BasketScoreCodeLengthRule) Check(item *BasketScore) []string {
	size := len(item.Code)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketScoreNameLengthRule struct {
	MaxLength int
}

var _ BasketScoreRule = (*BasketScoreNameLengthRule)(nil)

func (b *BasketScoreNameLengthRule) Check(item *BasketScore) []string {
	size := len(item.Name)
	if size > b.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, b.MaxLength)}
	}
	return []string{}
}

type BasketScoreRequiredAisleRule struct {
	Message string
}

var _ BasketScoreRule = (*BasketScoreRequiredAisleRule)(nil)

func (b *BasketScoreRequiredAisleRule) Check(item *BasketScore) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{b.Message}
	}
	return []string{}
}

// BasketScoreValidator runs every rule of a basket score.
type BasketScoreValidator struct {
	Rules []BasketScoreRule
}

func (b *BasketScoreValidator) Validate(item *BasketScore) []string {
	problems := []string{}
	for _, rule := range b.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (b *BasketScoreValidator) RequireValid(item *BasketScore) error {
	problems := b.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (b *BasketScoreValidator) ValidateAll(items []*BasketScore) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := b.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultBasketScoreValidator() *BasketScoreValidator {
	return &BasketScoreValidator{
		Rules: []BasketScoreRule{
			&BasketScoreAisleLengthRule{MaxLength: 86400},
			&BasketScoreCodeLengthRule{MaxLength: 64},
			&BasketScoreNameLengthRule{MaxLength: 86400},
			&BasketScoreRequiredAisleRule{Message: "basket score needs a value"},
		},
	}
}

// BasketScoreStore keeps basket scores by code.
type BasketScoreStore interface {
	Find(code string) (*BasketScore, bool)
	Save(item *BasketScore)
	Remove(code string) bool
	List() []*BasketScore
}

// MemoryBasketScoreStore keeps records in memory, in the order they were first saved.
type MemoryBasketScoreStore struct {
	Items map[string]*BasketScore
	Order []string
}

var _ BasketScoreStore = (*MemoryBasketScoreStore)(nil)

func (m *MemoryBasketScoreStore) Find(code string) (*BasketScore, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryBasketScoreStore) Save(item *BasketScore) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryBasketScoreStore) Remove(code string) bool {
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

func (m *MemoryBasketScoreStore) List() []*BasketScore {
	out := []*BasketScore{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryBasketScoreStore() BasketScoreStore {
	return &MemoryBasketScoreStore{Items: map[string]*BasketScore{}, Order: []string{}}
}

// CachedBasketScoreStore serves reads from a short-lived cache in front of another store.
type CachedBasketScoreStore struct {
	Inner  BasketScoreStore
	Cache  *cache.TTLCache[*BasketScore]
	Hits   int
	Misses int
}

var _ BasketScoreStore = (*CachedBasketScoreStore)(nil)

func (c *CachedBasketScoreStore) Find(code string) (*BasketScore, bool) {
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

func (c *CachedBasketScoreStore) Save(item *BasketScore) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedBasketScoreStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedBasketScoreStore) List() []*BasketScore {
	return c.Inner.List()
}

func NewCachedBasketScoreStore(inner BasketScoreStore, ttl int, clockValue clock.Clock) BasketScoreStore {
	return &CachedBasketScoreStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*BasketScore](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// BasketScoreQuery selects basket scores. Empty fields match all.
type BasketScoreQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (b *BasketScoreQuery) Matches(item *BasketScore) bool {
	if b.Name != "" && text.Normalize(item.Name) != text.Normalize(b.Name) {
		return false
	}
	if item.StartsAt < b.MinStartsAt {
		return false
	}
	if len(b.Statuses) > 0 && !slices.Contains(b.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (b *BasketScoreQuery) Apply(items []*BasketScore) []*BasketScore {
	matched := collections.Filter(items, func(candidate *BasketScore) bool { return b.Matches(candidate) })
	if b.Limit > 0 && len(matched) > b.Limit {
		return collections.Take(matched, b.Limit)
	}
	return matched
}

func FindBasketScores(store BasketScoreStore, query *BasketScoreQuery) []*BasketScore {
	return query.Apply(store.List())
}

// BasketScoreView how screens and exports show a basket score.
type BasketScoreView struct {
	CodeText    string
	Name        string
	Limit       string
	StartsAt    string
	AisleText   string
	Title       string
	TaxCode     string
	RatioText   string
	Budget      string
	StatusLabel string
}

func ToBasketScoreView(item *BasketScore) *BasketScoreView {
	return &BasketScoreView{
		CodeText:    item.Code,
		Name:        item.Name,
		Limit:       strconv.Itoa(item.Limit),
		StartsAt:    strconv.Itoa(item.StartsAt),
		AisleText:   item.Aisle,
		Title:       item.Title,
		TaxCode:     item.TaxCode,
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToBasketScoreViews(items []*BasketScore) []*BasketScoreView {
	views := []*BasketScoreView{}
	for _, item := range items {
		views = append(views, ToBasketScoreView(item))
	}
	return views
}

func SumBasketScoreView(view *BasketScoreView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedLimit) + float64(parsedStartsAt) + parsedRatio, nil
}

// ProbeBasketScore runs the default retry policy against a probe that succeeds late.
func ProbeBasketScore() int {
	policy := retry.DefaultPolicy("basket-score")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyBasketScore names the band a basket score score falls in.
func ClassifyBasketScore(score float64) string {
	if score < 8.2 {
		return "watch"
	}
	if score < 61.7 {
		return "high"
	}
	return "critical"
}
