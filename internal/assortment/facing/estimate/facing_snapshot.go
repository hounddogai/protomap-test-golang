package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingSnapshotStatus where a facing snapshot is in its life cycle.
type FacingSnapshotStatus string

const (
	FacingSnapshotStatusOpen     FacingSnapshotStatus = "open"
	FacingSnapshotStatusInReview FacingSnapshotStatus = "in_review"
	FacingSnapshotStatusResolved FacingSnapshotStatus = "resolved"
	FacingSnapshotStatusReopened FacingSnapshotStatus = "reopened"
	FacingSnapshotStatusArchived FacingSnapshotStatus = "archived"
)

// FacingSnapshot is one facing snapshot, with what the planners need to act on it.
type FacingSnapshot struct {
	Code      string
	Name      string
	Tags      []string
	Rate      float64
	ExpiresAt int
	Threshold float64
	SKU       string
	Title     string
	Approved  bool
	Phone     string
	Region    string
	Status    FacingSnapshotStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingSnapshot) IsTerminal() bool {
	switch f.Status {
	case FacingSnapshotStatusArchived:
		return true
	}
	return false
}

func (f *FacingSnapshot) CanMoveTo(next FacingSnapshotStatus) bool {
	switch f.Status {
	case FacingSnapshotStatusOpen:
		switch next {
		case FacingSnapshotStatusReopened, FacingSnapshotStatusArchived:
			return true
		}
		return false
	case FacingSnapshotStatusInReview:
		switch next {
		case FacingSnapshotStatusResolved:
			return true
		}
		return false
	case FacingSnapshotStatusResolved:
		return next == FacingSnapshotStatusReopened || next == FacingSnapshotStatusArchived
	case FacingSnapshotStatusReopened:
		return next == FacingSnapshotStatusArchived
	}
	return false
}

func (f *FacingSnapshot) MoveTo(next FacingSnapshotStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing snapshot %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (f *FacingSnapshot) Label() string {
	return fmt.Sprintf("%v %v", "facing snapshot", f.Code)
}

func (f *FacingSnapshot) HasTag(tag string) bool {
	for _, candidate := range f.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (f *FacingSnapshot) NetValue() float64 {
	return math.Round(f.Threshold*f.Rate*100) / 100
}

func (f *FacingSnapshot) Copy() *FacingSnapshot {
	return &FacingSnapshot{
		Code:      f.Code,
		Name:      f.Name,
		Tags:      f.Tags,
		Rate:      f.Rate,
		ExpiresAt: f.ExpiresAt,
		Threshold: f.Threshold,
		SKU:       f.SKU,
		Title:     f.Title,
		Approved:  f.Approved,
		Phone:     f.Phone,
		Region:    f.Region,
		Status:    f.Status,
	}
}

func (f *FacingSnapshot) GroupKey() string {
	return text.Normalize(f.Region)
}

// NewFacingSnapshot starts a facing snapshot in status open.
func NewFacingSnapshot(code string, name string) *FacingSnapshot {
	return &FacingSnapshot{
		Code:      code,
		Name:      name,
		Tags:      []string{},
		Rate:      0.0,
		ExpiresAt: 0,
		Threshold: 0.0,
		SKU:       "",
		Title:     "",
		Approved:  false,
		Phone:     "",
		Region:    "",
		Status:    FacingSnapshotStatusOpen,
	}
}

// FacingSnapshotRule is a rule a facing snapshot must pass. Check returns its problems, or none.
type FacingSnapshotRule interface {
	Check(item *FacingSnapshot) []string
}

type FacingSnapshotRequiredSKURule struct {
	Message string
}

var _ FacingSnapshotRule = (*FacingSnapshotRequiredSKURule)(nil)

func (f *FacingSnapshotRequiredSKURule) Check(item *FacingSnapshot) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingSnapshotSKULengthRule struct {
	MaxLength int
}

var _ FacingSnapshotRule = (*FacingSnapshotSKULengthRule)(nil)

func (f *FacingSnapshotSKULengthRule) Check(item *FacingSnapshot) []string {
	size := len(item.SKU)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingSnapshotApprovedGuardRule struct {
	Limit float64
}

var _ FacingSnapshotRule = (*FacingSnapshotApprovedGuardRule)(nil)

func (f *FacingSnapshotApprovedGuardRule) Check(item *FacingSnapshot) []string {
	if item.Approved && item.Rate > f.Limit {
		return []string{fmt.Sprintf("rate %v exceeds %v while approved", item.Rate, f.Limit)}
	}
	return []string{}
}

type FacingSnapshotRequiredCodeRule struct {
	Message string
}

var _ FacingSnapshotRule = (*FacingSnapshotRequiredCodeRule)(nil)

func (f *FacingSnapshotRequiredCodeRule) Check(item *FacingSnapshot) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingSnapshotAllowedSKURule struct {
	Allowed []string
}

var _ FacingSnapshotRule = (*FacingSnapshotAllowedSKURule)(nil)

func (f *FacingSnapshotAllowedSKURule) Check(item *FacingSnapshot) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.SKU)) {
		return []string{fmt.Sprintf("sku %v is too long", item.SKU)}
	}
	return []string{}
}

// FacingSnapshotValidator runs every rule of a facing snapshot.
type FacingSnapshotValidator struct {
	Rules []FacingSnapshotRule
}

func (f *FacingSnapshotValidator) Validate(item *FacingSnapshot) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FacingSnapshotValidator) RequireValid(item *FacingSnapshot) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingSnapshotValidator) ValidateAll(items []*FacingSnapshot) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingSnapshotValidator() *FacingSnapshotValidator {
	return &FacingSnapshotValidator{
		Rules: []FacingSnapshotRule{
			&FacingSnapshotRequiredSKURule{Message: "facing snapshot needs an entry"},
			&FacingSnapshotSKULengthRule{MaxLength: 255},
			&FacingSnapshotApprovedGuardRule{Limit: 9.8},
			&FacingSnapshotRequiredCodeRule{Message: "facing snapshot needs a value"},
			&FacingSnapshotAllowedSKURule{Allowed: []string{"lenient", "adaptive", "weighted"}},
		},
	}
}

// FacingSnapshotView how screens and exports show a facing snapshot.
type FacingSnapshotView struct {
	Code        string
	Name        string
	Rate        string
	ExpiresAt   string
	Threshold   string
	SKU         string
	TitleText   string
	Approved    string
	PhoneText   string
	Region      string
	StatusLabel string
}

func ToFacingSnapshotView(item *FacingSnapshot) *FacingSnapshotView {
	return &FacingSnapshotView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 64),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		SKU:         item.SKU,
		TitleText:   item.Title,
		Approved:    fmt.Sprintf("%v", item.Approved),
		PhoneText:   item.Phone,
		Region:      text.Truncate(item.Region, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFacingSnapshotViews(items []*FacingSnapshot) []*FacingSnapshotView {
	views := []*FacingSnapshotView{}
	for _, item := range items {
		views = append(views, ToFacingSnapshotView(item))
	}
	return views
}

func SumFacingSnapshotView(view *FacingSnapshotView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return parsedRate + float64(parsedExpiresAt) + parsedThreshold, nil
}

// FacingSnapshotBudgetFit counts how many amounts fit in a budget of 76622.0, in order.
func FacingSnapshotBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 76622.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFacingSnapshot names the band a facing snapshot score falls in.
func ClassifyFacingSnapshot(score float64) string {
	if score < 31.4 {
		return "minimal"
	}
	if score < 32.0 {
		return "high"
	}
	return "watch"
}

// NormalizeFacingSnapshotCode puts a facing snapshot code in its canonical FS- form.
func NormalizeFacingSnapshotCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FS-") {
		return clean
	}
	return fmt.Sprintf("FS-%v", strings.ReplaceAll(clean, " ", "-"))
}

func FacingSnapshotBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
