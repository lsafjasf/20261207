package httpsvc

import (
	"io"
	"net/http"
	"strings"

	"imagerebind/internal/imaging"
)

func (s *Service) registerImage(w http.ResponseWriter, r *http.Request) {
	id, decoded, ok := readImage(w, r)
	if !ok {
		return
	}
	version, err := s.engine.RegisterImage(id, decoded)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, version)
}

func (s *Service) addVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	raw, err := imageBytes(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, err)
		return
	}
	decoded, err := imaging.Decode(raw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, err)
		return
	}
	report, err := s.engine.AddVersion(id, decoded)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, report)
}

func readImage(w http.ResponseWriter, r *http.Request) (string, *imaging.DecodedImage, bool) {
	raw, err := imageBytes(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, err)
		return "", nil, false
	}
	decoded, err := imaging.Decode(raw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, err)
		return "", nil, false
	}
	return r.URL.Query().Get("id"), decoded, true
}

func imageBytes(r *http.Request) ([]byte, error) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			return nil, err
		}
		file, _, err := r.FormFile("image")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return io.ReadAll(file)
	}
	return io.ReadAll(r.Body)
}
