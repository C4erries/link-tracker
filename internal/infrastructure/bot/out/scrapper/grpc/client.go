package scrappergrpc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	grpcHealth "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	scrapperv1 "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/gen/go/grpc/scrapper/v1"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/transporterrors"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
)

const defaultCallTimeout = 5 * time.Second

var (
	ErrTargetRequired        = errors.New("scrapper grpc target is required")
	ErrUnexpectedGRPCError   = errors.New("unexpected grpc error")
	ErrHealthUnexpectedState = errors.New("scrapper grpc health state is not serving")
)

type Gateway struct {
	conn         *grpc.ClientConn
	client       scrapperv1.ScrapperServiceClient
	healthClient grpcHealth.HealthClient
	timeout      time.Duration
}

func NewGateway(target string, timeout time.Duration) (*Gateway, error) {
	normalizedTarget := strings.TrimSpace(target)
	if normalizedTarget == "" {
		return nil, ErrTargetRequired
	}

	if timeout <= 0 {
		timeout = defaultCallTimeout
	}

	conn, err := grpc.NewClient(
		normalizedTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("create scrapper grpc client: %w", err)
	}

	return &Gateway{
		conn:         conn,
		client:       scrapperv1.NewScrapperServiceClient(conn),
		healthClient: grpcHealth.NewHealthClient(conn),
		timeout:      timeout,
	}, nil
}

func (g *Gateway) Close() error {
	if g == nil || g.conn == nil {
		return nil
	}

	if err := g.conn.Close(); err != nil {
		return fmt.Errorf("close scrapper grpc conn: %w", err)
	}

	return nil
}

func (g *Gateway) Check(ctx context.Context) error {
	callCtx, cancel := withTimeout(ctx, g.timeout)
	defer cancel()

	response, err := g.healthClient.Check(callCtx, &grpcHealth.HealthCheckRequest{})
	if err != nil {
		return wrapGRPCError("health check", err)
	}

	if response.GetStatus() != grpcHealth.HealthCheckResponse_SERVING {
		return fmt.Errorf("%w: status=%s", ErrHealthUnexpectedState, response.GetStatus())
	}

	return nil
}

func (g *Gateway) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	callCtx, cancel := withTimeout(ctx, g.timeout)
	defer cancel()

	_, err := g.client.RegisterChat(callCtx, &scrapperv1.RegisterChatRequest{
		ChatId: int64(chatID),
	})
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if ok && st.Code() == codes.AlreadyExists {
		return nil
	}

	return wrapGRPCError("register chat", err)
}

func (g *Gateway) EnsureChatRegistered(ctx context.Context, chatID domain.ChatID) error {
	callCtx, cancel := withTimeout(ctx, g.timeout)
	defer cancel()

	_, err := g.client.ListLinks(callCtx, &scrapperv1.ListLinksRequest{
		ChatId: int64(chatID),
	})
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if ok && st.Code() == codes.NotFound {
		return ports.ErrChatNotFound
	}

	return wrapGRPCError("list links", err)
}

func (g *Gateway) AddLink(
	ctx context.Context,
	chatID domain.ChatID,
	pendingURL string,
	tags []string,
) error {
	callCtx, cancel := withTimeout(ctx, g.timeout)
	defer cancel()

	_, err := g.client.AddLink(callCtx, &scrapperv1.AddLinkRequest{
		ChatId: int64(chatID),
		Link:   strings.TrimSpace(pendingURL),
		Tags:   slicesx.CloneStrings(tags),
	})
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if ok {
		//nolint:exhaustive // we explicitly map only relevant business codes.
		switch st.Code() {
		case codes.AlreadyExists:
			return ports.ErrLinkAlreadyTracked
		case codes.NotFound:
			mappedErr := mapAddLinkNotFoundCode(extractAPIErrorCode(st))
			if errors.Is(mappedErr, ports.ErrChatNotFound) {
				return ports.ErrChatNotFound
			}

			if errors.Is(mappedErr, ports.ErrLinkNotFound) {
				return ports.ErrLinkNotFound
			}
		default:
			return wrapGRPCError("add link", err)
		}
	}

	return wrapGRPCError("add link", err)
}

func (g *Gateway) RemoveLink(ctx context.Context, chatID domain.ChatID, linkURL string) error {
	callCtx, cancel := withTimeout(ctx, g.timeout)
	defer cancel()

	_, err := g.client.RemoveLink(callCtx, &scrapperv1.RemoveLinkRequest{
		ChatId: int64(chatID),
		Link:   strings.TrimSpace(linkURL),
	})
	if err == nil {
		return nil
	}

	st, ok := status.FromError(err)
	if ok && st.Code() == codes.NotFound {
		mappedErr := mapRemoveLinkNotFoundCode(extractAPIErrorCode(st))
		if errors.Is(mappedErr, ports.ErrChatNotFound) {
			return ports.ErrChatNotFound
		}

		if errors.Is(mappedErr, ports.ErrLinkNotTracked) {
			return ports.ErrLinkNotTracked
		}
	}

	return wrapGRPCError("remove link", err)
}

func (g *Gateway) ListTrackedLinks(ctx context.Context, chatID domain.ChatID, tag *string) (query.ListTrackedLinksResult, error) {
	callCtx, cancel := withTimeout(ctx, g.timeout)
	defer cancel()

	response, err := g.client.ListLinks(callCtx, &scrapperv1.ListLinksRequest{
		ChatId: int64(chatID),
	})
	if err != nil {
		st, ok := status.FromError(err)
		if ok && st.Code() == codes.NotFound {
			return query.ListTrackedLinksResult{}, ports.ErrChatNotFound
		}

		return query.ListTrackedLinksResult{}, wrapGRPCError("list links", err)
	}

	normalizedTag := ""
	if tag != nil {
		normalizedTag = strings.ToLower(strings.TrimSpace(*tag))
	}

	items := make([]query.TrackedLinkListItem, 0, len(response.GetLinks()))
	for _, link := range response.GetLinks() {
		item := query.TrackedLinkListItem{
			ID:   link.GetId(),
			URL:  link.GetUrl(),
			Tags: slicesx.CloneStrings(link.GetTags()),
		}

		if normalizedTag != "" && !hasTag(item.Tags, normalizedTag) {
			continue
		}

		items = append(items, item)
	}

	return query.ListTrackedLinksResult{
		Links: items,
		Size:  safeInt32Size(len(items)),
	}, nil
}

func withTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}

	return context.WithTimeout(ctx, timeout)
}

func wrapGRPCError(op string, err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return fmt.Errorf("%w: op=%s err=%w", ErrUnexpectedGRPCError, op, err)
	}

	apiCode := extractAPIErrorCode(st)

	description := extractAPIErrorDescription(st)
	if apiCode != "" {
		return fmt.Errorf(
			"%w: op=%s grpc_code=%s code=%s description=%s",
			ErrUnexpectedGRPCError,
			op,
			st.Code(),
			apiCode,
			description,
		)
	}

	return fmt.Errorf("%w: op=%s grpc_code=%s description=%s", ErrUnexpectedGRPCError, op, st.Code(), description)
}

func extractAPIErrorCode(st *status.Status) string {
	detail := extractAPIErrorDetail(st)
	if detail == nil {
		return ""
	}

	return strings.TrimSpace(detail.GetCode())
}

func extractAPIErrorDescription(st *status.Status) string {
	detail := extractAPIErrorDetail(st)
	if detail != nil {
		description := strings.TrimSpace(detail.GetDescription())
		if description != "" {
			return description
		}
	}

	return strings.TrimSpace(st.Message())
}

func extractAPIErrorDetail(st *status.Status) *scrapperv1.ApiErrorResponse {
	if st == nil {
		return nil
	}

	for _, detail := range st.Details() {
		apiErr, ok := detail.(*scrapperv1.ApiErrorResponse)
		if ok {
			return apiErr
		}
	}

	return nil
}

func mapAddLinkNotFoundCode(code string) error {
	normalized := strings.ToLower(strings.TrimSpace(code))
	switch normalized {
	case transporterrors.ScrapperCodeChatNotFound:
		return ports.ErrChatNotFound
	case transporterrors.ScrapperCodeLinkNotFound:
		return ports.ErrLinkNotFound
	default:
		return nil
	}
}

func mapRemoveLinkNotFoundCode(code string) error {
	normalized := strings.ToLower(strings.TrimSpace(code))
	switch normalized {
	case transporterrors.ScrapperCodeChatNotFound:
		return ports.ErrChatNotFound
	case transporterrors.ScrapperCodeLinkNotFound:
		return ports.ErrLinkNotTracked
	default:
		return nil
	}
}

func hasTag(tags []string, tag string) bool {
	for _, rawTag := range tags {
		if strings.EqualFold(strings.TrimSpace(rawTag), tag) {
			return true
		}
	}

	return false
}

//nolint:gosec // bounded conversion to int32.
func safeInt32Size(size int) int32 {
	const maxInt32 = int(^uint32(0) >> 1)
	if size > maxInt32 {
		return int32(maxInt32)
	}

	return int32(size)
}
