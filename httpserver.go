package pdfremap

import (
	"encoding/json"
	"net/http"
	"strings"
)

// NewHTTPHandler mounts the versioned v1 API over a Service.
func NewHTTPHandler(service *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("PUT /v1/documents/{docId}/versions/{versionId}", handlePutVersion(service))
	mux.HandleFunc("GET /v1/documents/{docId}/versions/{versionId}", handleGetVersion(service))
	mux.HandleFunc("POST /v1/documents/{docId}/compare/{fromVersion}/{toVersion}", handleCompare(service))
	mux.HandleFunc("GET /v1/documents/{docId}/reports/{fromVersion}/{toVersion}", handleGetReport(service))
	mux.HandleFunc("GET /v1/reviews", handleListReviews(service))
	mux.HandleFunc("POST /v1/reviews/{reviewId}/confirm", handleConfirmReview(service))
	return mux
}

func handlePutVersion(service *Service) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		var version DocumentVersion
		if err := decodeJSON(request, &version); err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
		version.DocID = request.PathValue("docId")
		version.VersionID = request.PathValue("versionId")
		if err := service.PutVersion(&version); err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(writer, http.StatusCreated, version)
	}
}

func handleGetVersion(service *Service) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		version, err := service.GetVersion(request.PathValue("docId"), request.PathValue("versionId"))
		if err != nil {
			writeServiceError(writer, err)
			return
		}
		writeJSON(writer, http.StatusOK, version)
	}
}

func handleCompare(service *Service) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		report, err := service.Compare(
			request.PathValue("docId"),
			request.PathValue("fromVersion"),
			request.PathValue("toVersion"),
		)
		if err != nil {
			writeServiceError(writer, err)
			return
		}
		writeJSON(writer, http.StatusOK, report)
	}
}

func handleGetReport(service *Service) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		report, err := service.GetReport(
			request.PathValue("docId"),
			request.PathValue("fromVersion"),
			request.PathValue("toVersion"),
		)
		if err != nil {
			writeServiceError(writer, err)
			return
		}
		writeJSON(writer, http.StatusOK, report)
	}
}

func handleListReviews(service *Service) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, service.ListReviews())
	}
}

type confirmRequest struct {
	Decision string `json:"decision"`
	Note     string `json:"note"`
}

func handleConfirmReview(service *Service) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		var payload confirmRequest
		if err := decodeJSON(request, &payload); err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
		payload.Decision = strings.TrimSpace(payload.Decision)
		entry, err := service.ConfirmReview(request.PathValue("reviewId"), payload.Decision, payload.Note)
		if err != nil {
			writeServiceError(writer, err)
			return
		}
		writeJSON(writer, http.StatusOK, entry)
	}
}

func decodeJSON(request *http.Request, target any) error {
	defer request.Body.Close()
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]string{"error": message})
}

func writeServiceError(writer http.ResponseWriter, err error) {
	if err == ErrNotFound {
		writeError(writer, http.StatusNotFound, err.Error())
		return
	}
	if err == ErrInvalidDecision {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	writeError(writer, http.StatusInternalServerError, err.Error())
}
