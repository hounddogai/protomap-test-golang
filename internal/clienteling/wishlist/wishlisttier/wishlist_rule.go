package wishlisttier

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistRuleStatus where a wishlist rule is in its life cycle.
type WishlistRuleStatus string

const (
	WishlistRuleStatusNew     WishlistRuleStatus = "new"
	WishlistRuleStatusQueued  WishlistRuleStatus = "queued"
	WishlistRuleStatusRunning WishlistRuleStatus = "running"
	WishlistRuleStatusDone    WishlistRuleStatus = "done"
	WishlistRuleStatusFailed  WishlistRuleStatus = "failed"
)

// WishlistRule is a wishlist rule. Its code is unique within a tenant.
type WishlistRule struct {
	Code      string
	Name      string
	Active    bool
	PromoCode string
	Archived  bool
	Checksum  string
	Score     float64
	Status    WishlistRuleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistRule) IsTerminal() bool {
	switch w.Status {
	case WishlistRuleStatusFailed:
		return true
	}
	return false
}

func (w *WishlistRule) CanMoveTo(next WishlistRuleStatus) bool {
	switch w.Status {
	case WishlistRuleStatusNew:
		return next == WishlistRuleStatusDone
	case WishlistRuleStatusQueued:
		switch next {
		case WishlistRuleStatusRunning, WishlistRuleStatusDone:
			return true
		}
		return false
	case WishlistRuleStatusRunning:
		switch next {
		case WishlistRuleStatusDone, WishlistRuleStatusFailed:
			return true
		}
		return false
	case WishlistRuleStatusDone:
		switch next {
		case WishlistRuleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (w *WishlistRule) MoveTo(next WishlistRuleStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist rule %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistRule) Label() string {
	return fmt.Sprintf("%v [%v]", w.Code, w.Name)
}

func (w *WishlistRule) MeasuredValue() float64 {
	return w.Score
}

func (w *WishlistRule) Copy() *WishlistRule {
	return &WishlistRule{
		Code:      w.Code,
		Name:      w.Name,
		Active:    w.Active,
		PromoCode: w.PromoCode,
		Archived:  w.Archived,
		Checksum:  w.Checksum,
		Score:     w.Score,
		Status:    w.Status,
	}
}

func (w *WishlistRule) GroupKey() string {
	return text.Normalize(w.Name)
}

// NewWishlistRule starts a wishlist rule in status new.
func NewWishlistRule(code string, name string) *WishlistRule {
	return &WishlistRule{
		Code:      code,
		Name:      name,
		Active:    false,
		PromoCode: "",
		Archived:  false,
		Checksum:  "",
		Score:     0.0,
		Status:    WishlistRuleStatusNew,
	}
}

// WishlistRuleRule is a rule a wishlist rule must pass. Check returns its problems, or none.
type WishlistRuleRule interface {
	Check(item *WishlistRule) []string
}

type WishlistRuleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistRuleRule = (*WishlistRuleScoreRangeRule)(nil)

func (w *WishlistRuleScoreRangeRule) Check(item *WishlistRule) []string {
	value := item.Score
	if value < w.Min || value > w.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, w.Min, w.Max)}
	}
	return []string{}
}

type WishlistRuleRequiredCodeRule struct {
	Message string
}

var _ WishlistRuleRule = (*WishlistRuleRequiredCodeRule)(nil)

func (w *WishlistRuleRequiredCodeRule) Check(item *WishlistRule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistRuleAllowedNameRule struct {
	Allowed []string
}

var _ WishlistRuleRule = (*WishlistRuleAllowedNameRule)(nil)

func (w *WishlistRuleAllowedNameRule) Check(item *WishlistRule) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

// WishlistRuleValidator runs every rule of a wishlist rule.
type WishlistRuleValidator struct {
	Rules []WishlistRuleRule
}

func (w *WishlistRuleValidator) Validate(item *WishlistRule) []string {
	problems := []string{}
	for _, rule := range w.Rules {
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

func (w *WishlistRuleValidator) RequireValid(item *WishlistRule) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistRuleValidator) ValidateAll(items []*WishlistRule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistRuleValidator() *WishlistRuleValidator {
	return &WishlistRuleValidator{
		Rules: []WishlistRuleRule{
			&WishlistRuleScoreRangeRule{Min: 1.1, Max: 3765.3},
			&WishlistRuleRequiredCodeRule{Message: "wishlist rule needs an entry"},
			&WishlistRuleAllowedNameRule{Allowed: []string{"default", "seasonal", "rolling"}},
		},
	}
}

// WishlistRuleView how screens and exports show a wishlist rule.
type WishlistRuleView struct {
	Code        string
	Name        string
	ActiveText  string
	PromoCode   string
	Archived    string
	Checksum    string
	ScoreText   string
	StatusLabel string
}

func ToWishlistRuleView(item *WishlistRule) *WishlistRuleView {
	return &WishlistRuleView{
		Code:        text.Truncate(item.Code, 40),
		Name:        item.Name,
		ActiveText:  fmt.Sprintf("%v", item.Active),
		PromoCode:   text.Truncate(item.PromoCode, 40),
		Archived:    fmt.Sprintf("%v", item.Archived),
		Checksum:    item.Checksum,
		ScoreText:   strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistRuleViews(items []*WishlistRule) []*WishlistRuleView {
	views := []*WishlistRuleView{}
	for _, item := range items {
		views = append(views, ToWishlistRuleView(item))
	}
	return views
}

func SumWishlistRuleView(view *WishlistRuleView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

// WishlistRuleReport totals of wishlist rules by name.
type WishlistRuleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (w *WishlistRuleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(w.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return w.Totals[key] })
	return collections.Take(ranked, count)
}

func (w *WishlistRuleReport) Render() string {
	tableValue := table.NewTable(w.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(w.Totals)) {
		total := w.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(w.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildWishlistRuleReport(title string, items []*WishlistRule, clockValue clock.Clock) *WishlistRuleReport {
	groups := collections.GroupBy(items, func(entry *WishlistRule) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *WishlistRule) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &WishlistRuleReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeWishlistRuleCode puts a wishlist rule code in its canonical WR- form.
func NormalizeWishlistRuleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WR-") {
		return clean
	}
	return fmt.Sprintf("WR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func WishlistRuleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.77
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func WishlistRuleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
