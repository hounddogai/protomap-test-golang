package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TransferRequestStatus where a transfer request is in its life cycle.
type TransferRequestStatus string

const (
	TransferRequestStatusRequested TransferRequestStatus = "requested"
	TransferRequestStatusGranted   TransferRequestStatus = "granted"
	TransferRequestStatusRevoked   TransferRequestStatus = "revoked"
	TransferRequestStatusExpired   TransferRequestStatus = "expired"
)

// TransferRequest is the record of a transfer request and its current status.
type TransferRequest struct {
	Code         string
	Name         string
	Label        string
	Checksum     string
	Version      int
	Quantity     int
	LeadTimeDays int
	Unit         string
	Brand        string
	Visible      bool
	Country      string
	Status       TransferRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tr *TransferRequest) IsTerminal() bool {
	switch tr.Status {
	case TransferRequestStatusExpired:
		return true
	}
	return false
}

func (tr *TransferRequest) CanMoveTo(next TransferRequestStatus) bool {
	switch tr.Status {
	case TransferRequestStatusRequested:
		switch next {
		case TransferRequestStatusGranted, TransferRequestStatusRevoked:
			return true
		}
		return false
	case TransferRequestStatusGranted:
		switch next {
		case TransferRequestStatusRevoked, TransferRequestStatusExpired:
			return true
		}
		return false
	case TransferRequestStatusRevoked:
		switch next {
		case TransferRequestStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (tr *TransferRequest) MoveTo(next TransferRequestStatus) error {
	if !tr.CanMoveTo(next) {
		return fmt.Errorf("transfer request %v cannot move from %v to %v", tr.Code, tr.Status, next)
	}
	tr.Status = next
	tr.Version += 1
	return nil
}

func (tr *TransferRequest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", tr.Code, tr.Name)
}

func (tr *TransferRequest) WeightedVolume() float64 {
	return math.Round((float64(tr.LeadTimeDays)-float64(tr.Version))*100) / 100
}

func (tr *TransferRequest) Copy() *TransferRequest {
	return &TransferRequest{
		Code:         tr.Code,
		Name:         tr.Name,
		Label:        tr.Label,
		Checksum:     tr.Checksum,
		Version:      tr.Version,
		Quantity:     tr.Quantity,
		LeadTimeDays: tr.LeadTimeDays,
		Unit:         tr.Unit,
		Brand:        tr.Brand,
		Visible:      tr.Visible,
		Country:      tr.Country,
		Status:       tr.Status,
	}
}

func (tr *TransferRequest) GroupKey() string {
	return text.Normalize(tr.Unit)
}

// NewTransferRequest starts a transfer request in status requested.
func NewTransferRequest(code string, name string) *TransferRequest {
	return &TransferRequest{
		Code:         code,
		Name:         name,
		Label:        "",
		Checksum:     "",
		Version:      0,
		Quantity:     0,
		LeadTimeDays: 0,
		Unit:         "",
		Brand:        "",
		Visible:      false,
		Country:      "",
		Status:       TransferRequestStatusRequested,
	}
}

// TransferRequestRule is a rule a transfer request must pass. Check returns its problems, or none.
type TransferRequestRule interface {
	Check(item *TransferRequest) []string
}

type TransferRequestRequiredLabelRule struct {
	Message string
}

var _ TransferRequestRule = (*TransferRequestRequiredLabelRule)(nil)

func (trrlr *TransferRequestRequiredLabelRule) Check(item *TransferRequest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{trrlr.Message}
	}
	return []string{}
}

type TransferRequestRequiredCodeRule struct {
	Message string
}

var _ TransferRequestRule = (*TransferRequestRequiredCodeRule)(nil)

func (trrcr *TransferRequestRequiredCodeRule) Check(item *TransferRequest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{trrcr.Message}
	}
	return []string{}
}

type TransferRequestNameLengthRule struct {
	MaxLength int
}

var _ TransferRequestRule = (*TransferRequestNameLengthRule)(nil)

func (trnlr *TransferRequestNameLengthRule) Check(item *TransferRequest) []string {
	size := len(item.Name)
	if size > trnlr.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, trnlr.MaxLength)}
	}
	return []string{}
}

type TransferRequestCodeLengthRule struct {
	MaxLength int
}

var _ TransferRequestRule = (*TransferRequestCodeLengthRule)(nil)

func (trclr *TransferRequestCodeLengthRule) Check(item *TransferRequest) []string {
	size := len(item.Code)
	if size > trclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, trclr.MaxLength)}
	}
	return []string{}
}

type TransferRequestLabelLengthRule struct {
	MaxLength int
}

var _ TransferRequestRule = (*TransferRequestLabelLengthRule)(nil)

func (trllr *TransferRequestLabelLengthRule) Check(item *TransferRequest) []string {
	size := len(item.Label)
	if size > trllr.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, trllr.MaxLength)}
	}
	return []string{}
}

// TransferRequestValidator runs every rule of a transfer request.
type TransferRequestValidator struct {
	Rules []TransferRequestRule
}

func (trv *TransferRequestValidator) Validate(item *TransferRequest) []string {
	problems := []string{}
	for _, rule := range trv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (trv *TransferRequestValidator) RequireValid(item *TransferRequest) error {
	problems := trv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (trv *TransferRequestValidator) ValidateAll(items []*TransferRequest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := trv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTransferRequestValidator() *TransferRequestValidator {
	return &TransferRequestValidator{
		Rules: []TransferRequestRule{
			&TransferRequestRequiredLabelRule{Message: "transfer request needs a value"},
			&TransferRequestRequiredCodeRule{Message: "transfer request needs an entry"},
			&TransferRequestNameLengthRule{MaxLength: 32},
			&TransferRequestCodeLengthRule{MaxLength: 32},
			&TransferRequestLabelLengthRule{MaxLength: 1000},
		},
	}
}

// TransferRequestView how screens and exports show a transfer request.
type TransferRequestView struct {
	Code         string
	Name         string
	Label        string
	Checksum     string
	VersionText  string
	Quantity     string
	LeadTimeDays string
	UnitText     string
	Brand        string
	VisibleText  string
	Country      string
	StatusLabel  string
}

func ToTransferRequestView(item *TransferRequest) *TransferRequestView {
	return &TransferRequestView{
		Code:         text.Truncate(item.Code, 120),
		Name:         item.Name,
		Label:        text.Truncate(item.Label, 64),
		Checksum:     item.Checksum,
		VersionText:  strconv.Itoa(item.Version),
		Quantity:     strconv.Itoa(item.Quantity),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		UnitText:     item.Unit,
		Brand:        text.Truncate(item.Brand, 64),
		VisibleText:  fmt.Sprintf("%v", item.Visible),
		Country:      item.Country,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTransferRequestViews(items []*TransferRequest) []*TransferRequestView {
	views := []*TransferRequestView{}
	for _, item := range items {
		views = append(views, ToTransferRequestView(item))
	}
	return views
}

func SumTransferRequestView(view *TransferRequestView) (float64, error) {
	parsedVersion, err := strconv.Atoi(view.VersionText)
	if err != nil {
		return 0, fmt.Errorf("parse version: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedVersion) + float64(parsedQuantity) + float64(parsedLeadTimeDays), nil
}

// TransferRequestReport totals of transfer requests by unit.
type TransferRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (trr *TransferRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(trr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return trr.Totals[key] })
	return collections.Take(ranked, count)
}

func (trr *TransferRequestReport) Render() string {
	tableValue := table.NewTable(trr.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(trr.Totals)) {
		total := trr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(trr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTransferRequestReport(title string, items []*TransferRequest, clockValue clock.Clock) *TransferRequestReport {
	groups := collections.GroupBy(items, func(entry *TransferRequest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TransferRequest) float64 { return entry.WeightedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &TransferRequestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeTransferRequest runs the default retry policy against a probe that succeeds late.
func ProbeTransferRequest() int {
	policy := retry.DefaultPolicy("transfer-request")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// TransferRequestBudgetFit counts how many amounts fit in a budget of 14098.0, in order.
func TransferRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 14098.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeTransferRequestCode puts a transfer request code in its canonical TR- form.
func NormalizeTransferRequestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TR-") {
		return clean
	}
	return fmt.Sprintf("TR-%v", strings.ReplaceAll(clean, " ", "-"))
}
