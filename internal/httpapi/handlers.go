package httpapi

import (
	"net/http"
	"strconv"

	"ocrfix/internal/engine"
)

func (s *Server) createDocument(w http.ResponseWriter, r *http.Request) {
	var in engine.CreateDocumentInput
	if !decodeBody(w, r, &in) {
		return
	}
	doc, err := s.eng.CreateDocument(in)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) listDocuments(w http.ResponseWriter, _ *http.Request) {
	ids, err := s.eng.ListDocuments()
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document_ids": ids})
}

func (s *Server) getDocument(w http.ResponseWriter, r *http.Request) {
	doc, err := s.eng.GetDocument(r.PathValue("docID"))
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) addFragment(w http.ResponseWriter, r *http.Request) {
	var in engine.FragmentInput
	if !decodeBody(w, r, &in) {
		return
	}
	frag, err := s.eng.AddFragment(r.PathValue("docID"), in)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, frag)
}

func (s *Server) applyCorrection(w http.ResponseWriter, r *http.Request) {
	var in engine.CorrectionInput
	if !decodeBody(w, r, &in) {
		return
	}
	result, err := s.eng.ApplyCorrection(r.PathValue("docID"), in)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) applyBatch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Corrections []engine.CorrectionInput `json:"corrections"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	result, err := s.eng.ApplyBatch(r.PathValue("docID"), in.Corrections)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	// 207 Multi-Status mirrors per-item outcomes; successes stay committed even
	// when some items failed, and no rollback is performed.
	status := http.StatusOK
	if result.Failed > 0 {
		status = http.StatusMultiStatus
	}
	writeJSON(w, status, result)
}

func (s *Server) createLock(w http.ResponseWriter, r *http.Request) {
	var in engine.LockInput
	if !decodeBody(w, r, &in) {
		return
	}
	lock, err := s.eng.CreateLock(r.PathValue("docID"), in)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, lock)
}

func (s *Server) listLocks(w http.ResponseWriter, r *http.Request) {
	locks, err := s.eng.ListLocks(r.PathValue("docID"))
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"locks": locks})
}

func (s *Server) deleteLock(w http.ResponseWriter, r *http.Request) {
	offset, err := strconv.Atoi(r.PathValue("offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "offset must be an integer")
		return
	}
	if err := s.eng.DeleteLock(r.PathValue("docID"), r.PathValue("fragmentID"), offset); err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) registerDerived(w http.ResponseWriter, r *http.Request) {
	var in engine.RegisterDerivedInput
	if !decodeBody(w, r, &in) {
		return
	}
	view, err := s.eng.RegisterDerived(r.PathValue("docID"), in)
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (s *Server) listDerived(w http.ResponseWriter, r *http.Request) {
	views, err := s.eng.ListDerived(r.PathValue("docID"))
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"derived": views})
}

func (s *Server) getDerived(w http.ResponseWriter, r *http.Request) {
	view, err := s.eng.GetDerived(r.PathValue("docID"), r.PathValue("derivedID"))
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) recomputeOne(w http.ResponseWriter, r *http.Request) {
	view, err := s.eng.RecomputeOne(r.PathValue("docID"), r.PathValue("derivedID"))
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) recomputeAll(w http.ResponseWriter, r *http.Request) {
	result, err := s.eng.RecomputeAll(r.PathValue("docID"))
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) history(w http.ResponseWriter, _ *http.Request) {
	records, err := s.eng.History()
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"records": records})
}

func (s *Server) retries(w http.ResponseWriter, _ *http.Request) {
	records, err := s.eng.Retries()
	if err != nil {
		writeError(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"records": records})
}

func (s *Server) confusable(w http.ResponseWriter, r *http.Request) {
	char := r.PathValue("char")
	candidates := s.eng.ConfusableCandidates(char)
	writeJSON(w, http.StatusOK, map[string]any{
		"char":       char,
		"candidates": candidates,
	})
}
