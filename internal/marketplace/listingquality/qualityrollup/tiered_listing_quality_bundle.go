package qualityrollup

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

// TieredListingQualityBundleStatus where a tiered listing quality bundle is in its life cycle.
type TieredListingQualityBundleStatus string

const (
	TieredListingQualityBundleStatusPlanned    TieredListingQualityBundleStatus = "planned"
	TieredListingQualityBundleStatusScheduled  TieredListingQualityBundleStatus = "scheduled"
	TieredListingQualityBundleStatusInProgress TieredListingQualityBundleStatus = "in_progress"
	TieredListingQualityBundleStatusCompleted  TieredListingQualityBundleStatus = "completed"
	TieredListingQualityBundleStatusCancelled  TieredListingQualityBundleStatus = "cancelled"
)

// TieredListingQualityBundle is one tiered listing quality bundle, with what the planners need to act on it.
type TieredListingQualityBundle struct {
	Code       string
	Title      string
	ShelfCode  string
	Notes      string
	StartsAt   int
	Sequence   int
	FloorValue float64
	Checksum   string
	Status     TieredListingQualityBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tlqb *TieredListingQualityBundle) IsTerminal() bool {
	switch tlqb.Status {
	case TieredListingQualityBundleStatusCancelled:
		return true
	}
	return false
}

func (tlqb *TieredListingQualityBundle) CanMoveTo(next TieredListingQualityBundleStatus) bool {
	switch tlqb.Status {
	case TieredListingQualityBundleStatusPlanned:
		switch next {
		case TieredListingQualityBundleStatusCompleted:
			return true
		}
		return false
	case TieredListingQualityBundleStatusScheduled:
		return next == TieredListingQualityBundleStatusInProgress
	case TieredListingQualityBundleStatusInProgress:
		switch next {
		case TieredListingQualityBundleStatusCompleted, TieredListingQualityBundleStatusCancelled:
			return true
		}
		return false
	case TieredListingQualityBundleStatusCompleted:
		switch next {
		case TieredListingQualityBundleStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tlqb *TieredListingQualityBundle) MoveTo(next TieredListingQualityBundleStatus) error {
	if !tlqb.CanMoveTo(next) {
		return fmt.Errorf("tiered listing quality bundle %v cannot move from %v to %v", tlqb.Code, tlqb.Status, next)
	}
	tlqb.Status = next
	tlqb.StartsAt = int(time.Now().Unix())
	return nil
}

func (tlqb *TieredListingQualityBundle) Label() string {
	return fmt.Sprintf("%v: %v", tlqb.Code, tlqb.Title)
}

func (tlqb *TieredListingQualityBundle) WeightedVolume() float64 {
	return math.Round(float64(tlqb.StartsAt)*tlqb.FloorValue*100) / 100
}

func (tlqb *TieredListingQualityBundle) Copy() *TieredListingQualityBundle {
	return &TieredListingQualityBundle{
		Code:       tlqb.Code,
		Title:      tlqb.Title,
		ShelfCode:  tlqb.ShelfCode,
		Notes:      tlqb.Notes,
		StartsAt:   tlqb.StartsAt,
		Sequence:   tlqb.Sequence,
		FloorValue: tlqb.FloorValue,
		Checksum:   tlqb.Checksum,
		Status:     tlqb.Status,
	}
}

func (tlqb *TieredListingQualityBundle) GroupKey() string {
	return text.Normalize(tlqb.Title)
}

// NewTieredListingQualityBundle starts a tiered listing quality bundle in status planned.
func NewTieredListingQualityBundle(code string, title string) *TieredListingQualityBundle {
	return &TieredListingQualityBundle{
		Code:       code,
		Title:      title,
		ShelfCode:  "",
		Notes:      "",
		StartsAt:   0,
		Sequence:   0,
		FloorValue: 0.0,
		Checksum:   "",
		Status:     TieredListingQualityBundleStatusPlanned,
	}
}

// TieredListingQualityBundleRule is a rule a tiered listing quality bundle must pass. Check returns its
// problems, or none.
type TieredListingQualityBundleRule interface {
	Check(item *TieredListingQualityBundle) []string
}

type TieredListingQualityBundleRequiredCodeRule struct {
	Message string
}

var _ TieredListingQualityBundleRule = (*TieredListingQualityBundleRequiredCodeRule)(nil)

func (tlqbrcr *TieredListingQualityBundleRequiredCodeRule) Check(item *TieredListingQualityBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tlqbrcr.Message}
	}
	return []string{}
}

type TieredListingQualityBundleRequiredShelfCodeRule struct {
	Message string
}

var _ TieredListingQualityBundleRule = (*TieredListingQualityBundleRequiredShelfCodeRule)(nil)

func (tlqbrscr *TieredListingQualityBundleRequiredShelfCodeRule) Check(item *TieredListingQualityBundle) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{tlqbrscr.Message}
	}
	return []string{}
}

type TieredListingQualityBundleNotesLengthRule struct {
	MaxLength int
}

var _ TieredListingQualityBundleRule = (*TieredListingQualityBundleNotesLengthRule)(nil)

func (tlqbnlr *TieredListingQualityBundleNotesLengthRule) Check(item *TieredListingQualityBundle) []string {
	size := len(item.Notes)
	if size > tlqbnlr.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, tlqbnlr.MaxLength)}
	}
	return []string{}
}

type TieredListingQualityBundleShelfCodeLengthRule struct {
	MaxLength int
}

var _ TieredListingQualityBundleRule = (*TieredListingQualityBundleShelfCodeLengthRule)(nil)

func (tlqbsclr *TieredListingQualityBundleShelfCodeLengthRule) Check(item *TieredListingQualityBundle) []string {
	size := len(item.ShelfCode)
	if size > tlqbsclr.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, tlqbsclr.MaxLength)}
	}
	return []string{}
}

type TieredListingQualityBundleStartsAtRangeRule struct {
	Min int
	Max int
}

var _ TieredListingQualityBundleRule = (*TieredListingQualityBundleStartsAtRangeRule)(nil)

func (tlqbsarr *TieredListingQualityBundleStartsAtRangeRule) Check(item *TieredListingQualityBundle) []string {
	value := item.StartsAt
	problems := []string{}
	if value < tlqbsarr.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, tlqbsarr.Min))
	}
	if value > tlqbsarr.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, tlqbsarr.Max))
	}
	return problems
}

type TieredListingQualityBundleRequiredTitleRule struct {
	Message string
}

var _ TieredListingQualityBundleRule = (*TieredListingQualityBundleRequiredTitleRule)(nil)

func (tlqbrtr *TieredListingQualityBundleRequiredTitleRule) Check(item *TieredListingQualityBundle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{tlqbrtr.Message}
	}
	return []string{}
}

// TieredListingQualityBundleValidator runs every rule of a tiered listing quality bundle.
type TieredListingQualityBundleValidator struct {
	Rules []TieredListingQualityBundleRule
}

func (tlqbv *TieredListingQualityBundleValidator) Validate(item *TieredListingQualityBundle) []string {
	problems := []string{}
	for _, rule := range tlqbv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tlqbv *TieredListingQualityBundleValidator) RequireValid(item *TieredListingQualityBundle) error {
	problems := tlqbv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tlqbv *TieredListingQualityBundleValidator) ValidateAll(items []*TieredListingQualityBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tlqbv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredListingQualityBundleValidator() *TieredListingQualityBundleValidator {
	return &TieredListingQualityBundleValidator{
		Rules: []TieredListingQualityBundleRule{
			&TieredListingQualityBundleRequiredCodeRule{Message: "tiered listing quality bundle needs an entry"},
			&TieredListingQualityBundleRequiredShelfCodeRule{
				Message: "tiered listing quality bundle needs a value",
			},
			&TieredListingQualityBundleNotesLengthRule{MaxLength: 1000},
			&TieredListingQualityBundleShelfCodeLengthRule{MaxLength: 32},
			&TieredListingQualityBundleStartsAtRangeRule{Min: 32, Max: 1000},
			&TieredListingQualityBundleRequiredTitleRule{
				Message: "tiered listing quality bundle needs this field",
			},
		},
	}
}

// TieredListingQualityBundleStore keeps tiered listing quality bundles by code.
type TieredListingQualityBundleStore interface {
	Find(code string) (*TieredListingQualityBundle, bool)
	Save(item *TieredListingQualityBundle)
	Remove(code string) bool
	List() []*TieredListingQualityBundle
}

// MemoryTieredListingQualityBundleStore keeps records in memory, in the order they were first saved.
type MemoryTieredListingQualityBundleStore struct {
	Items map[string]*TieredListingQualityBundle
	Order []string
}

var _ TieredListingQualityBundleStore = (*MemoryTieredListingQualityBundleStore)(nil)

func (m *MemoryTieredListingQualityBundleStore) Find(code string) (*TieredListingQualityBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredListingQualityBundleStore) Save(item *TieredListingQualityBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredListingQualityBundleStore) Remove(code string) bool {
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

func (m *MemoryTieredListingQualityBundleStore) List() []*TieredListingQualityBundle {
	out := []*TieredListingQualityBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredListingQualityBundleStore() TieredListingQualityBundleStore {
	return &MemoryTieredListingQualityBundleStore{
		Items: map[string]*TieredListingQualityBundle{},
		Order: []string{},
	}
}

// CachedTieredListingQualityBundleStore serves reads from a short-lived cache in front of another store.
type CachedTieredListingQualityBundleStore struct {
	Inner  TieredListingQualityBundleStore
	Cache  *cache.TTLCache[*TieredListingQualityBundle]
	Hits   int
	Misses int
}

var _ TieredListingQualityBundleStore = (*CachedTieredListingQualityBundleStore)(nil)

func (c *CachedTieredListingQualityBundleStore) Find(code string) (*TieredListingQualityBundle, bool) {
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

func (c *CachedTieredListingQualityBundleStore) Save(item *TieredListingQualityBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredListingQualityBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredListingQualityBundleStore) List() []*TieredListingQualityBundle {
	return c.Inner.List()
}

func NewCachedTieredListingQualityBundleStore(inner TieredListingQualityBundleStore, ttl int, clockValue clock.Clock) TieredListingQualityBundleStore {
	return &CachedTieredListingQualityBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredListingQualityBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredListingQualityBundleQuery selects tiered listing quality bundles. Empty fields match all.
type TieredListingQualityBundleQuery struct {
	Title       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (tlqbq *TieredListingQualityBundleQuery) Matches(item *TieredListingQualityBundle) bool {
	if tlqbq.Title != "" && text.Normalize(item.Title) != text.Normalize(tlqbq.Title) {
		return false
	}
	if item.StartsAt < tlqbq.MinStartsAt {
		return false
	}
	if len(tlqbq.Statuses) > 0 && !slices.Contains(tlqbq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tlqbq *TieredListingQualityBundleQuery) Apply(items []*TieredListingQualityBundle) []*TieredListingQualityBundle {
	matched := collections.Filter(items, func(candidate *TieredListingQualityBundle) bool { return tlqbq.Matches(candidate) })
	if tlqbq.Limit > 0 && len(matched) > tlqbq.Limit {
		return collections.Take(matched, tlqbq.Limit)
	}
	return matched
}

func FindTieredListingQualityBundles(store TieredListingQualityBundleStore, query *TieredListingQualityBundleQuery) []*TieredListingQualityBundle {
	return query.Apply(store.List())
}

// TieredListingQualityBundleView how screens and exports show a tiered listing quality bundle.
type TieredListingQualityBundleView struct {
	Code           string
	Title          string
	ShelfCodeText  string
	NotesText      string
	StartsAtText   string
	Sequence       string
	FloorValueText string
	Checksum       string
	StatusLabel    string
}

func ToTieredListingQualityBundleView(item *TieredListingQualityBundle) *TieredListingQualityBundleView {
	return &TieredListingQualityBundleView{
		Code:           item.Code,
		Title:          item.Title,
		ShelfCodeText:  text.Truncate(item.ShelfCode, 64),
		NotesText:      text.Truncate(item.Notes, 80),
		StartsAtText:   strconv.Itoa(item.StartsAt),
		Sequence:       strconv.Itoa(item.Sequence),
		FloorValueText: strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		Checksum:       item.Checksum,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToTieredListingQualityBundleViews(items []*TieredListingQualityBundle) []*TieredListingQualityBundleView {
	views := []*TieredListingQualityBundleView{}
	for _, item := range items {
		views = append(views, ToTieredListingQualityBundleView(item))
	}
	return views
}

func SumTieredListingQualityBundleView(view *TieredListingQualityBundleView) (float64, error) {
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValueText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedStartsAt) + float64(parsedSequence) + parsedFloorValue, nil
}

// TieredListingQualityBundleDesk moves tiered listing quality bundles through their life cycle and keeps a
// journal of what it did.
type TieredListingQualityBundleDesk struct {
	Store     TieredListingQualityBundleStore
	Validator *TieredListingQualityBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (tlqbd *TieredListingQualityBundleDesk) note(message string) {
	tlqbd.Journal = append(tlqbd.Journal, fmt.Sprintf("%v %v", tlqbd.Clock.Now(), message))
}

func (tlqbd *TieredListingQualityBundleDesk) Advance(code string) error {
	item, ok := tlqbd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered listing quality bundle %v not found", code)
	}
	if err := tlqbd.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredListingQualityBundleStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tlqbd.Store.Save(item)
	tlqbd.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (tlqbd *TieredListingQualityBundleDesk) Close(code string, reason string) error {
	item, ok := tlqbd.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered listing quality bundle %v not found", code)
	}
	if item.IsTerminal() {
		tlqbd.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredListingQualityBundleStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tlqbd.Store.Save(item)
	tlqbd.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (tlqbd *TieredListingQualityBundleDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tlqbd.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := tlqbd.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tlqbd.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredListingQualityBundleDesk(store TieredListingQualityBundleStore, clockValue clock.Clock) *TieredListingQualityBundleDesk {
	return &TieredListingQualityBundleDesk{
		Store:     store,
		Validator: DefaultTieredListingQualityBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeTieredListingQualityBundleCode puts a tiered listing quality bundle code in its canonical TLQB-
// form.
func NormalizeTieredListingQualityBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TLQB-") {
		return clean
	}
	return fmt.Sprintf("TLQB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TieredListingQualityBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.62
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func TieredListingQualityBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

// ClassifyTieredListingQualityBundle names the band a tiered listing quality bundle score falls in.
func ClassifyTieredListingQualityBundle(score float64) string {
	if score < 1.7 {
		return "watch"
	}
	if score < 13.6 {
		return "low"
	}
	return "critical"
}
