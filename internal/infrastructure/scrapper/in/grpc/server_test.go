//nolint:testpackage // tests internal error mapping function directly.
package grpcin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	scrapperv1 "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/gen/go/grpc/scrapper/v1"
	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/transporterrors"
)

func TestMapUseCaseErrorMapsUnsupportedSource(t *testing.T) {
	t.Parallel()

	err := mapUseCaseError(appscrapper.ErrLinkUnsupportedSource)
	st, ok := status.FromError(err)

	require.True(t, ok)
	assert.Equal(t, codes.InvalidArgument, st.Code())

	details := st.Details()
	require.Len(t, details, 1)

	apiErr, ok := details[0].(*scrapperv1.ApiErrorResponse)
	require.True(t, ok)
	assert.Equal(t, transporterrors.ScrapperCodeLinkUnsupported, apiErr.GetCode())
}
