//nolint:testpackage // tests internal error mapping function directly.
package httpin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/transporterrors"
)

func TestServerWriteUseCaseErrorMapsUnsupportedSource(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	server := &Server{}

	server.writeUseCaseError(recorder, appscrapper.ErrLinkUnsupportedSource)

	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Contains(t, recorder.Body.String(), transporterrors.ScrapperCodeLinkUnsupported)
}

func TestServerWriteUseCaseErrorMapsTagErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "empty tag",
			err:        appscrapper.ErrTagEmpty,
			wantStatus: http.StatusBadRequest,
			wantCode:   transporterrors.ScrapperCodeTagEmpty,
		},
		{
			name:       "tag already exists",
			err:        appscrapper.ErrTagAlreadyExists,
			wantStatus: http.StatusConflict,
			wantCode:   transporterrors.ScrapperCodeTagAlreadyExists,
		},
		{
			name:       "tag not found",
			err:        appscrapper.ErrTagNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   transporterrors.ScrapperCodeTagNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			server := &Server{}

			server.writeUseCaseError(recorder, tt.err)

			assert.Equal(t, tt.wantStatus, recorder.Code)
			assert.Contains(t, recorder.Body.String(), tt.wantCode)
		})
	}
}

func TestServerWriteUseCaseErrorMapsUnknownErrorToInternal(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	server := &Server{}

	server.writeUseCaseError(recorder, errors.New("boom"))

	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
	assert.Contains(t, recorder.Body.String(), transporterrors.CodeInternal)
}
