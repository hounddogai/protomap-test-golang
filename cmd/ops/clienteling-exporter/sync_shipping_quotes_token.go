package main

import (
	"context"
	"fmt"

	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncShippingQuotesToken reads acme.checkout.v1.ShippingQuoteQueryService/SuggestShippingQuotes and hands what it keeps to the sink of its kind.
func syncShippingQuotesToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := checkoutv1.NewShippingQuoteQueryServiceClient(conn)
	found, err := upstream.SuggestShippingQuotes(ctx, &checkoutv1.SuggestShippingQuotesRequest{OrderBy: "primary-sync-shipping-quotes-token"})
	if err != nil {
		return fmt.Errorf("acme.checkout.v1.ShippingQuoteQueryService/SuggestShippingQuotes: %w", err)
	}
	entry := syncShippingQuotesTokenRecord{
		NextPageToken: found.GetPageInfo().GetNextPageToken(),
		Message:       text.Normalize(found.GetResult().GetMessage()),
	}
	return actOnSyncShippingQuotesToken(ctx, "return-label-lifecycle", entry, conn)
}

// syncShippingQuotesTokenTarget is where syncShippingQuotesToken hands each record.
type syncShippingQuotesTokenTarget interface {
	Write(ctx context.Context, rec syncShippingQuotesTokenRecord) error
}

// syncShippingQuotesTokenRecord is what syncShippingQuotesToken keeps of each SuggestShippingQuotes response.
type syncShippingQuotesTokenRecord struct {
	NextPageToken string
	Message       string
}

// syncShippingQuotesTokenReturnLabelLifecycle writes records to acme.returns.v1.ReturnLabelLifecycleService.
type syncShippingQuotesTokenReturnLabelLifecycle struct {
	client returnsv1.ReturnLabelLifecycleServiceClient
}

func (s syncShippingQuotesTokenReturnLabelLifecycle) Write(ctx context.Context, rec syncShippingQuotesTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.TerminateReturnLabel, &returnsv1.TerminateReturnLabelRequest{Details: &returnsv1.TerminateReturnLabelRequest_Details{ReasonCode: rec.NextPageToken}, Reason: rec.Message})
	return err
}

// syncShippingQuotesTokenAudienceQuery sends records to acme.audiences.v1.AudienceQueryService.
type syncShippingQuotesTokenAudienceQuery struct {
	client audiencesv1.AudienceQueryServiceClient
}

func (s syncShippingQuotesTokenAudienceQuery) Write(ctx context.Context, rec syncShippingQuotesTokenRecord) error {
	_, err := s.client.CountAudiences(ctx, &audiencesv1.CountAudiencesRequest{Filter: &audiencesv1.CountAudiencesRequest_Filter{Region: rec.NextPageToken}})
	return err
}

// actOnSyncShippingQuotesToken runs the action registered for kind.
func actOnSyncShippingQuotesToken(ctx context.Context, kind string, rec syncShippingQuotesTokenRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"return-label-lifecycle": func(ctx context.Context) error {
			return syncShippingQuotesTokenReturnLabelLifecycle{client: returnsv1.NewReturnLabelLifecycleServiceClient(conn)}.Write(ctx, rec)
		},
		"audience-query": func(ctx context.Context) error {
			return syncShippingQuotesTokenAudienceQuery{client: audiencesv1.NewAudienceQueryServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
