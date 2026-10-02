package milestone

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistOverrideStatus where a wishlist override is in its life cycle.
type WishlistOverrideStatus string

const (
	WishlistOverrideStatusPlanned    WishlistOverrideStatus = "planned"
	WishlistOverrideStatusScheduled  WishlistOverrideStatus = "scheduled"
	WishlistOverrideStatusInProgress WishlistOverrideStatus = "in_progress"
	WishlistOverrideStatusCompleted  WishlistOverrideStatus = "completed"
	WishlistOverrideStatusCancelled  WishlistOverrideStatus = "cancelled"
)

// WishlistOverride is the record of a wishlist override and its current status.
type WishlistOverride struct {
	Code        string
	Name        string
	Discount    float64
	Summary     string
	Minimum     float64
	ExternalRef string
	Category    string
	Channel     string
	StartsAt    int
	EndsAt      int
	Status      WishlistOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistOverride) IsTerminal() bool {
	switch w.Status {
	case WishlistOverrideStatusCancelled:
		return true
	}
	return false
}

func (w *WishlistOverride) CanMoveTo(next WishlistOverrideStatus) bool {
	switch w.Status {
	case WishlistOverrideStatusPlanned:
		return next == WishlistOverrideStatusScheduled || next == WishlistOverrideStatusCompleted
	case WishlistOverrideStatusScheduled:
		return next == WishlistOverrideStatusInProgress
	case WishlistOverrideStatusInProgress:
		return next == WishlistOverrideStatusCompleted || next == WishlistOverrideStatusCancelled
	case WishlistOverrideStatusCompleted:
		return next == WishlistOverrideStatusCancelled
	}
	return false
}

func (w *WishlistOverride) MoveTo(next WishlistOverrideStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist override %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	w.StartsAt = int(time.Now().Unix())
	return nil
}

func (w *WishlistOverride) Label() string {
	return fmt.Sprintf("%v: %v", w.Code, w.Name)
}

func (w *WishlistOverride) NetTotal() float64 {
	return math.Round((float64(w.StartsAt)-w.Minimum)*100) / 100
}

func (w *WishlistOverride) Copy() *WishlistOverride {
	return &WishlistOverride{
		Code:        w.Code,
		Name:        w.Name,
		Discount:    w.Discount,
		Summary:     w.Summary,
		Minimum:     w.Minimum,
		ExternalRef: w.ExternalRef,
		Category:    w.Category,
		Channel:     w.Channel,
		StartsAt:    w.StartsAt,
		EndsAt:      w.EndsAt,
		Status:      w.Status,
	}
}

func (w *WishlistOverride) GroupKey() string {
	return text.Normalize(w.Category)
}

// NewWishlistOverride starts a wishlist override in status planned.
func NewWishlistOverride(code string, name string) *WishlistOverride {
	return &WishlistOverride{
		Code:        code,
		Name:        name,
		Discount:    0.0,
		Summary:     "",
		Minimum:     0.0,
		ExternalRef: "",
		Category:    "",
		Channel:     "",
		StartsAt:    0,
		EndsAt:      0,
		Status:      WishlistOverrideStatusPlanned,
	}
}

// WishlistOverrideRule is a rule a wishlist override must pass. Check returns its problems, or none.
type WishlistOverrideRule interface {
	Check(item *WishlistOverride) []string
}

type WishlistOverrideCodePrefixRule struct {
	Prefix string
}

var _ WishlistOverrideRule = (*WishlistOverrideCodePrefixRule)(nil)

func (w *WishlistOverrideCodePrefixRule) Check(item *WishlistOverride) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(w.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", w.Prefix)}
	}
	return []string{}
}

type WishlistOverrideNameLengthRule struct {
	MaxLength int
}

var _ WishlistOverrideRule = (*WishlistOverrideNameLengthRule)(nil)

func (w *WishlistOverrideNameLengthRule) Check(item *WishlistOverride) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistOverrideDiscountRangeRule struct {
	Min float64
	Max float64
}

var _ WishlistOverrideRule = (*WishlistOverrideDiscountRangeRule)(nil)

func (w *WishlistOverrideDiscountRangeRule) Check(item *WishlistOverride) []string {
	value := item.Discount
	problems := []string{}
	if value < w.Min {
		problems = append(problems, fmt.Sprintf("discount %v is below %v", value, w.Min))
	}
	if value > w.Max {
		problems = append(problems, fmt.Sprintf("discount %v is above %v", value, w.Max))
	}
	return problems
}

type WishlistOverrideSummaryLengthRule struct {
	MaxLength int
}

var _ WishlistOverrideRule = (*WishlistOverrideSummaryLengthRule)(nil)

func (w *WishlistOverrideSummaryLengthRule) Check(item *WishlistOverride) []string {
	size := len(item.Summary)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistOverrideAllowedNameRule struct {
	Allowed []string
}

var _ WishlistOverrideRule = (*WishlistOverrideAllowedNameRule)(nil)

func (w *WishlistOverrideAllowedNameRule) Check(item *WishlistOverride) []string {
	if len(w.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(w.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is inconsistent", item.Name)}
	}
	return []string{}
}

// WishlistOverrideValidator runs every rule of a wishlist override.
type WishlistOverrideValidator struct {
	Rules []WishlistOverrideRule
}

func (w *WishlistOverrideValidator) Validate(item *WishlistOverride) []string {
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

func (w *WishlistOverrideValidator) RequireValid(item *WishlistOverride) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistOverrideValidator) ValidateAll(items []*WishlistOverride) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistOverrideValidator() *WishlistOverrideValidator {
	return &WishlistOverrideValidator{
		Rules: []WishlistOverrideRule{
			&WishlistOverrideCodePrefixRule{Prefix: "ACM"},
			&WishlistOverrideNameLengthRule{MaxLength: 86400},
			&WishlistOverrideDiscountRangeRule{Min: 5.6, Max: 4216.7},
			&WishlistOverrideSummaryLengthRule{MaxLength: 16},
			&WishlistOverrideAllowedNameRule{Allowed: []string{}},
		},
	}
}

// WishlistOverrideFactor is one step of the wishlist override calculation.
type WishlistOverrideFactor interface {
	Describe() string
	Adjust(item *WishlistOverride, value float64) float64
}

type CapWishlistOverrideAdjuster struct {
	Cap float64
}

var _ WishlistOverrideFactor = (*CapWishlistOverrideAdjuster)(nil)

func (c *CapWishlistOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapWishlistOverrideAdjuster) Adjust(item *WishlistOverride, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedWishlistOverrideAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WishlistOverrideFactor = (*FlaggedWishlistOverrideAdjuster)(nil)

func (f *FlaggedWishlistOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWishlistOverrideAdjuster) Adjust(item *WishlistOverride, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingWishlistOverrideAdjuster struct {
	Step float64
}

var _ WishlistOverrideFactor = (*RoundingWishlistOverrideAdjuster)(nil)

func (r *RoundingWishlistOverrideAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingWishlistOverrideAdjuster) Adjust(item *WishlistOverride, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// WishlistOverrideEngine runs the wishlist override steps in order and keeps a trace of each.
type WishlistOverrideEngine struct {
	Steps   []WishlistOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WishlistOverrideEngine) Compute(item *WishlistOverride) float64 {
	current := item.NetTotal()
	w.Trace = []string{}
	for _, step := range w.Steps {
		next := step.Adjust(item, current)
		w.Trace = append(w.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, w.Floor, w.Ceiling)
}

func (w *WishlistOverrideEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WishlistOverrideEngine) EvaluateAll(items []*WishlistOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWishlistOverrideEngine(flagsValue *flags.Registry) *WishlistOverrideEngine {
	return &WishlistOverrideEngine{
		Steps: []WishlistOverrideFactor{
			&CapWishlistOverrideAdjuster{Cap: 19647.0},
			&FlaggedWishlistOverrideAdjuster{Flags: flagsValue, Flag: "wishlist-override-strict", Percent: 4.3},
			&RoundingWishlistOverrideAdjuster{Step: 0.1},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 38188.3,
	}
}

// WishlistOverrideView how screens and exports show a wishlist override.
type WishlistOverrideView struct {
	Code            string
	Name            string
	Discount        string
	SummaryText     string
	MinimumText     string
	ExternalRefText string
	Category        string
	Channel         string
	StartsAt        string
	EndsAt          string
	StatusLabel     string
}

func ToWishlistOverrideView(item *WishlistOverride) *WishlistOverrideView {
	return &WishlistOverrideView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 80),
		Discount:        strconv.FormatFloat(item.Discount, 'f', 2, 64),
		SummaryText:     text.Truncate(item.Summary, 64),
		MinimumText:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		ExternalRefText: item.ExternalRef,
		Category:        text.Truncate(item.Category, 40),
		Channel:         item.Channel,
		StartsAt:        strconv.Itoa(item.StartsAt),
		EndsAt:          strconv.Itoa(item.EndsAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistOverrideViews(items []*WishlistOverride) []*WishlistOverrideView {
	views := []*WishlistOverrideView{}
	for _, item := range items {
		views = append(views, ToWishlistOverrideView(item))
	}
	return views
}

func SumWishlistOverrideView(view *WishlistOverrideView) (float64, error) {
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedDiscount + parsedMinimum + float64(parsedStartsAt), nil
}

func WishlistOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

func WishlistOverrideBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// ClassifyWishlistOverride names the band a wishlist override score falls in.
func ClassifyWishlistOverride(score float64) string {
	if score < 38.2 {
		return "critical"
	}
	if score < 69.7 {
		return "high"
	}
	return "ok"
}

// NormalizeWishlistOverrideCode puts a wishlist override code in its canonical WO- form.
func NormalizeWishlistOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WO-") {
		return clean
	}
	return fmt.Sprintf("WO-%v", strings.ReplaceAll(clean, " ", "-"))
}
