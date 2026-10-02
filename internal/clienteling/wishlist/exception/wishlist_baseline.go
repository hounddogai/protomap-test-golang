package exception

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WishlistBaselineStatus where a wishlist baseline is in its life cycle.
type WishlistBaselineStatus string

const (
	WishlistBaselineStatusCreated   WishlistBaselineStatus = "created"
	WishlistBaselineStatusValidated WishlistBaselineStatus = "validated"
	WishlistBaselineStatusPublished WishlistBaselineStatus = "published"
	WishlistBaselineStatusRetired   WishlistBaselineStatus = "retired"
)

// WishlistBaseline is a wishlist baseline. Its code is unique within a tenant.
type WishlistBaseline struct {
	Code      string
	Name      string
	Active    bool
	Weight    float64
	ShelfCode string
	PackSize  int
	Approved  bool
	Segment   string
	Status    WishlistBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WishlistBaseline) IsTerminal() bool {
	switch w.Status {
	case WishlistBaselineStatusRetired:
		return true
	}
	return false
}

func (w *WishlistBaseline) CanMoveTo(next WishlistBaselineStatus) bool {
	switch w.Status {
	case WishlistBaselineStatusCreated:
		switch next {
		case WishlistBaselineStatusPublished, WishlistBaselineStatusRetired:
			return true
		}
		return false
	case WishlistBaselineStatusValidated:
		switch next {
		case WishlistBaselineStatusPublished, WishlistBaselineStatusRetired:
			return true
		}
		return false
	case WishlistBaselineStatusPublished:
		return next == WishlistBaselineStatusRetired
	}
	return false
}

func (w *WishlistBaseline) MoveTo(next WishlistBaselineStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("wishlist baseline %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WishlistBaseline) Label() string {
	return fmt.Sprintf("%v (%v)", w.Code, w.Name)
}

func (w *WishlistBaseline) EffectiveExposure() float64 {
	return math.Round((float64(w.PackSize)-w.Weight)*100) / 100
}

func (w *WishlistBaseline) Copy() *WishlistBaseline {
	return &WishlistBaseline{
		Code:      w.Code,
		Name:      w.Name,
		Active:    w.Active,
		Weight:    w.Weight,
		ShelfCode: w.ShelfCode,
		PackSize:  w.PackSize,
		Approved:  w.Approved,
		Segment:   w.Segment,
		Status:    w.Status,
	}
}

func (w *WishlistBaseline) GroupKey() string {
	return text.Normalize(w.Segment)
}

// NewWishlistBaseline starts a wishlist baseline in status created.
func NewWishlistBaseline(code string, name string) *WishlistBaseline {
	return &WishlistBaseline{
		Code:      code,
		Name:      name,
		Active:    false,
		Weight:    0.0,
		ShelfCode: "",
		PackSize:  0,
		Approved:  false,
		Segment:   "",
		Status:    WishlistBaselineStatusCreated,
	}
}

// WishlistBaselineRule is a rule a wishlist baseline must pass. Check returns its problems, or none.
type WishlistBaselineRule interface {
	Check(item *WishlistBaseline) []string
}

type WishlistBaselineRequiredSegmentRule struct {
	Message string
}

var _ WishlistBaselineRule = (*WishlistBaselineRequiredSegmentRule)(nil)

func (w *WishlistBaselineRequiredSegmentRule) Check(item *WishlistBaseline) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{w.Message}
	}
	return []string{}
}

type WishlistBaselineNameLengthRule struct {
	MaxLength int
}

var _ WishlistBaselineRule = (*WishlistBaselineNameLengthRule)(nil)

func (w *WishlistBaselineNameLengthRule) Check(item *WishlistBaseline) []string {
	size := len(item.Name)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistBaselineShelfCodeLengthRule struct {
	MaxLength int
}

var _ WishlistBaselineRule = (*WishlistBaselineShelfCodeLengthRule)(nil)

func (w *WishlistBaselineShelfCodeLengthRule) Check(item *WishlistBaseline) []string {
	size := len(item.ShelfCode)
	if size > w.MaxLength {
		return []string{fmt.Sprintf("shelf code is %v characters, more than %v", size, w.MaxLength)}
	}
	return []string{}
}

type WishlistBaselineRequiredCodeRule struct {
	Message string
}

var _ WishlistBaselineRule = (*WishlistBaselineRequiredCodeRule)(nil)

func (w *WishlistBaselineRequiredCodeRule) Check(item *WishlistBaseline) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{w.Message}
	}
	return []string{}
}

// WishlistBaselineValidator runs every rule of a wishlist baseline.
type WishlistBaselineValidator struct {
	Rules []WishlistBaselineRule
}

func (w *WishlistBaselineValidator) Validate(item *WishlistBaseline) []string {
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

func (w *WishlistBaselineValidator) RequireValid(item *WishlistBaseline) error {
	problems := w.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (w *WishlistBaselineValidator) ValidateAll(items []*WishlistBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := w.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultWishlistBaselineValidator() *WishlistBaselineValidator {
	return &WishlistBaselineValidator{
		Rules: []WishlistBaselineRule{
			&WishlistBaselineRequiredSegmentRule{Message: "wishlist baseline needs an entry"},
			&WishlistBaselineNameLengthRule{MaxLength: 1000},
			&WishlistBaselineShelfCodeLengthRule{MaxLength: 32},
			&WishlistBaselineRequiredCodeRule{Message: "wishlist baseline needs this field"},
		},
	}
}

// WishlistBaselineView how screens and exports show a wishlist baseline.
type WishlistBaselineView struct {
	Code          string
	Name          string
	Active        string
	WeightText    string
	ShelfCodeText string
	PackSizeText  string
	Approved      string
	Segment       string
	StatusLabel   string
}

func ToWishlistBaselineView(item *WishlistBaseline) *WishlistBaselineView {
	return &WishlistBaselineView{
		Code:          item.Code,
		Name:          item.Name,
		Active:        fmt.Sprintf("%v", item.Active),
		WeightText:    strconv.FormatFloat(item.Weight, 'f', 2, 64),
		ShelfCodeText: item.ShelfCode,
		PackSizeText:  strconv.Itoa(item.PackSize),
		Approved:      fmt.Sprintf("%v", item.Approved),
		Segment:       text.Truncate(item.Segment, 80),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToWishlistBaselineViews(items []*WishlistBaseline) []*WishlistBaselineView {
	views := []*WishlistBaselineView{}
	for _, item := range items {
		views = append(views, ToWishlistBaselineView(item))
	}
	return views
}

func SumWishlistBaselineView(view *WishlistBaselineView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return parsedWeight + float64(parsedPackSize), nil
}

// ProbeWishlistBaseline runs the default retry policy against a probe that succeeds late.
func ProbeWishlistBaseline() int {
	policy := retry.DefaultPolicy("wishlist-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func WishlistBaselineBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func MergeWishlistBaselineLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
