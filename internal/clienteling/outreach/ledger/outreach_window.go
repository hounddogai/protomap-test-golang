package ledger

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachWindowStatus where a outreach window is in its life cycle.
type OutreachWindowStatus string

const (
	OutreachWindowStatusOpen     OutreachWindowStatus = "open"
	OutreachWindowStatusInReview OutreachWindowStatus = "in_review"
	OutreachWindowStatusResolved OutreachWindowStatus = "resolved"
	OutreachWindowStatusReopened OutreachWindowStatus = "reopened"
	OutreachWindowStatusArchived OutreachWindowStatus = "archived"
)

// OutreachWindow is one outreach window, with what the planners need to act on it.
type OutreachWindow struct {
	Code        string
	Label       string
	Limit       int
	Version     int
	ExternalRef string
	OwnerID     string
	Threshold   float64
	Status      OutreachWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachWindow) IsTerminal() bool {
	switch o.Status {
	case OutreachWindowStatusArchived:
		return true
	}
	return false
}

func (o *OutreachWindow) CanMoveTo(next OutreachWindowStatus) bool {
	switch o.Status {
	case OutreachWindowStatusOpen:
		switch next {
		case OutreachWindowStatusReopened, OutreachWindowStatusArchived:
			return true
		}
		return false
	case OutreachWindowStatusInReview:
		return next == OutreachWindowStatusResolved || next == OutreachWindowStatusArchived
	case OutreachWindowStatusResolved:
		switch next {
		case OutreachWindowStatusReopened:
			return true
		}
		return false
	case OutreachWindowStatusReopened:
		switch next {
		case OutreachWindowStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachWindow) MoveTo(next OutreachWindowStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach window %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Version += 1
	return nil
}

func (o *OutreachWindow) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", o.Code, o.Label)
}

func (o *OutreachWindow) AdjustedTotal() float64 {
	return math.Round(o.Threshold*float64(o.Limit)*100) / 100
}

func (o *OutreachWindow) Copy() *OutreachWindow {
	return &OutreachWindow{
		Code:        o.Code,
		Label:       o.Label,
		Limit:       o.Limit,
		Version:     o.Version,
		ExternalRef: o.ExternalRef,
		OwnerID:     o.OwnerID,
		Threshold:   o.Threshold,
		Status:      o.Status,
	}
}

func (o *OutreachWindow) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOutreachWindow starts a outreach window in status open.
func NewOutreachWindow(code string, label string) *OutreachWindow {
	return &OutreachWindow{
		Code:        code,
		Label:       label,
		Limit:       0,
		Version:     0,
		ExternalRef: "",
		OwnerID:     "",
		Threshold:   0.0,
		Status:      OutreachWindowStatusOpen,
	}
}

// OutreachWindowRule is a rule a outreach window must pass. Check returns its problems, or none.
type OutreachWindowRule interface {
	Check(item *OutreachWindow) []string
}

type OutreachWindowRequiredOwnerIDRule struct {
	Message string
}

var _ OutreachWindowRule = (*OutreachWindowRequiredOwnerIDRule)(nil)

func (o *OutreachWindowRequiredOwnerIDRule) Check(item *OutreachWindow) []string {
	if strings.TrimSpace(item.OwnerID) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachWindowOwnerIDLengthRule struct {
	MaxLength int
}

var _ OutreachWindowRule = (*OutreachWindowOwnerIDLengthRule)(nil)

func (o *OutreachWindowOwnerIDLengthRule) Check(item *OutreachWindow) []string {
	size := len(item.OwnerID)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachWindowCodeLengthRule struct {
	MaxLength int
}

var _ OutreachWindowRule = (*OutreachWindowCodeLengthRule)(nil)

func (o *OutreachWindowCodeLengthRule) Check(item *OutreachWindow) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachWindowCodePrefixRule struct {
	Prefix string
}

var _ OutreachWindowRule = (*OutreachWindowCodePrefixRule)(nil)

func (o *OutreachWindowCodePrefixRule) Check(item *OutreachWindow) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OutreachWindowLabelLengthRule struct {
	MaxLength int
}

var _ OutreachWindowRule = (*OutreachWindowLabelLengthRule)(nil)

func (o *OutreachWindowLabelLengthRule) Check(item *OutreachWindow) []string {
	size := len(item.Label)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OutreachWindowValidator runs every rule of a outreach window.
type OutreachWindowValidator struct {
	Rules []OutreachWindowRule
}

func (o *OutreachWindowValidator) Validate(item *OutreachWindow) []string {
	problems := []string{}
	for _, rule := range o.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (o *OutreachWindowValidator) RequireValid(item *OutreachWindow) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachWindowValidator) ValidateAll(items []*OutreachWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachWindowValidator() *OutreachWindowValidator {
	return &OutreachWindowValidator{
		Rules: []OutreachWindowRule{
			&OutreachWindowRequiredOwnerIDRule{Message: "outreach window needs this field"},
			&OutreachWindowOwnerIDLengthRule{MaxLength: 255},
			&OutreachWindowCodeLengthRule{MaxLength: 32},
			&OutreachWindowCodePrefixRule{Prefix: "Q"},
			&OutreachWindowLabelLengthRule{MaxLength: 16},
		},
	}
}

// OutreachWindowView how screens and exports show a outreach window.
type OutreachWindowView struct {
	CodeText    string
	LabelText   string
	Limit       string
	Version     string
	ExternalRef string
	OwnerID     string
	Threshold   string
	StatusLabel string
}

func ToOutreachWindowView(item *OutreachWindow) *OutreachWindowView {
	return &OutreachWindowView{
		CodeText:    text.Truncate(item.Code, 120),
		LabelText:   item.Label,
		Limit:       strconv.Itoa(item.Limit),
		Version:     strconv.Itoa(item.Version),
		ExternalRef: item.ExternalRef,
		OwnerID:     text.Truncate(item.OwnerID, 64),
		Threshold:   strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachWindowViews(items []*OutreachWindow) []*OutreachWindowView {
	views := []*OutreachWindowView{}
	for _, item := range items {
		views = append(views, ToOutreachWindowView(item))
	}
	return views
}

func SumOutreachWindowView(view *OutreachWindowView) (float64, error) {
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	parsedVersion, err := strconv.Atoi(view.Version)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	return float64(parsedLimit) + float64(parsedVersion) + parsedThreshold, nil
}

// ProbeOutreachWindow runs the default retry policy against a probe that succeeds late.
func ProbeOutreachWindow() int {
	policy := retry.DefaultPolicy("outreach-window")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeOutreachWindowCode puts a outreach window code in its canonical OW- form.
func NormalizeOutreachWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OW-") {
		return clean
	}
	return fmt.Sprintf("OW-%v", strings.ReplaceAll(clean, " ", "-"))
}
