package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayCustomersMessage reads acme.customers.v1.CustomerQueryService/SummarizeCustomers and hands what it keeps to the sink of its kind.
func replayCustomersMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := customersv1.NewCustomerQueryServiceClient(conn)
	found, err := upstream.SummarizeCustomers(ctx, &customersv1.SummarizeCustomersRequest{Reason: "primary-replay-customers-message"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.CustomerQueryService/SummarizeCustomers: %w", err)
	}
	row := replayCustomersMessageRecord{
		Message:     text.Normalize(found.GetResult().GetMessage()),
		DownloadUri: found.GetDownloadUri(),
		Timezone:    found.GetPeriod().GetTimezone(),
	}
	registry := map[string]replayCustomersMessageSink{}
	for _, entry := range []struct {
		kind string
		sink replayCustomersMessageSink
	}{
		{"payout-validation", replayCustomersMessagePayoutValidation{client: paymentsv1.NewPayoutValidationServiceClient(conn)}},
		{"backorder-approval", replayCustomersMessageBackorderApproval{client: ordersv1.NewBackorderApprovalServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["backorder-approval"].Forward(ctx, row)
}

// replayCustomersMessageSink is where replayCustomersMessage hands each record.
type replayCustomersMessageSink interface {
	Forward(ctx context.Context, rec replayCustomersMessageRecord) error
}

// replayCustomersMessageRecord is what replayCustomersMessage keeps of each SummarizeCustomers response.
type replayCustomersMessageRecord struct {
	Message     string
	DownloadUri string
	Timezone    string
}

// replayCustomersMessagePayoutValidation hands records to acme.payments.v1.PayoutValidationService.
type replayCustomersMessagePayoutValidation struct {
	client paymentsv1.PayoutValidationServiceClient
}

func (s replayCustomersMessagePayoutValidation) Forward(ctx context.Context, rec replayCustomersMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ScorePayout, &paymentsv1.ScorePayoutRequest{Payout: &paymentsv1.Payout{Number: rec.DownloadUri, Notes: rec.Timezone}, Details: &paymentsv1.ScorePayoutRequest_Details{CurrencyCode: rec.Message}})
	return err
}

// replayCustomersMessageBackorderApproval writes records to acme.orders.v1.BackorderApprovalService.
type replayCustomersMessageBackorderApproval struct {
	client ordersv1.BackorderApprovalServiceClient
}

func (s replayCustomersMessageBackorderApproval) Forward(ctx context.Context, rec replayCustomersMessageRecord) error {
	_, err := s.client.ApproveBackorder(ctx, &ordersv1.ApproveBackorderRequest{BackorderId: rec.Timezone})
	return err
}
