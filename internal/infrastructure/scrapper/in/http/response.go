package httpin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/transporterrors"
)

func (h *Server) writeUseCaseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, appscrapper.ErrChatAlreadyExists):
		writeAPIError(w, http.StatusConflict, transporterrors.ScrapperCodeChatAlreadyExists, err.Error())
	case errors.Is(err, appscrapper.ErrChatNotFound):
		writeAPIError(w, http.StatusNotFound, transporterrors.ScrapperCodeChatNotFound, err.Error())
	case errors.Is(err, appscrapper.ErrLinkAlreadyExists):
		writeAPIError(w, http.StatusConflict, transporterrors.ScrapperCodeLinkAlreadyTracked, err.Error())
	case errors.Is(err, appscrapper.ErrLinkNotFound):
		writeAPIError(w, http.StatusNotFound, transporterrors.ScrapperCodeLinkNotFound, err.Error())
	case errors.Is(err, appscrapper.ErrLinkUnsupportedSource):
		writeAPIError(w, http.StatusBadRequest, transporterrors.ScrapperCodeLinkUnsupported, err.Error())
	case errors.Is(err, appscrapper.ErrTagAlreadyExists):
		writeAPIError(w, http.StatusConflict, transporterrors.ScrapperCodeTagAlreadyExists, err.Error())
	case errors.Is(err, appscrapper.ErrTagEmpty):
		writeAPIError(w, http.StatusBadRequest, transporterrors.ScrapperCodeTagEmpty, err.Error())
	case errors.Is(err, appscrapper.ErrTagNotFound):
		writeAPIError(w, http.StatusNotFound, transporterrors.ScrapperCodeTagNotFound, err.Error())
	default:
		writeAPIError(w, http.StatusInternalServerError, transporterrors.CodeInternal, err.Error())
	}
}

func (h *Server) handleRouterError(w http.ResponseWriter, _ *http.Request, err error) {
	writeAPIError(
		w,
		http.StatusBadRequest,
		transporterrors.CodeBadRequest,
		fmt.Sprintf("invalid request parameters: %v", err),
	)
}

func decodeJSON(r *http.Request, out any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("decode json body: %w", err)
	}

	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeAPIError(w http.ResponseWriter, status int, code, description string) {
	desc := description
	writeJSON(w, status, ApiErrorResponse{
		Description: &desc,
		Code:        &code,
	})
}

func slicePtr(values []string) *[]string {
	if len(values) == 0 {
		return nil
	}

	out := cloneOptionalStrings(values)

	return &out
}

func sliceValue(values *[]string) []string {
	if values == nil {
		return nil
	}

	return cloneOptionalStrings(*values)
}

func cloneOptionalStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	return slices.Clone(values)
}

func strValue(v *string) string {
	if v == nil {
		return ""
	}

	return *v
}

//nolint:gosec // bounded conversion to int32.
func safeInt32Size(size int) int32 {
	const maxInt32 = int(^uint32(0) >> 1)
	if size > maxInt32 {
		return int32(maxInt32)
	}

	return int32(size)
}
