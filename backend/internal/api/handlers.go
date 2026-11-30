package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"gklb_intm126/backend/internal/auth"
	"gklb_intm126/backend/internal/db"
	"gklb_intm126/backend/internal/fabric"
)

type ctxKey string

const ctxUsernameKey ctxKey = "username"

type ServerInfo struct {
	OrgName       string `json:"orgName"`
	OrgMSP        string `json:"orgMsp"`
	PeerOrgMSP    string `json:"peerOrgMsp"`
	ChannelName   string `json:"channel"`
	ChaincodeName string `json:"chaincode"`
}

type Server struct {
	info      ServerInfo
	users     *db.Store
	authMgr   *auth.Manager
	parts     fabric.PartService
	staticDir string
	mux       *http.ServeMux
}

func NewServer(info ServerInfo, users *db.Store, authMgr *auth.Manager, parts fabric.PartService, staticDir string) *Server {
	s := &Server{
		info:      info,
		users:     users,
		authMgr:   authMgr,
		parts:     parts,
		staticDir: staticDir,
		mux:       http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return corsMiddleware(s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /api/info", s.handleInfo)

	// Public auth endpoints (strictly scoped to THIS organization's SQLite DB)
	s.mux.HandleFunc("POST /api/auth/register", func(w http.ResponseWriter, r *http.Request) {
		s.handleAuth(w, r, http.StatusCreated, s.users.CreateFirstUser)
	})
	s.mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		s.handleAuth(w, r, http.StatusOK, s.users.Authenticate)
	})

	// Protected local organization user management
	s.mux.Handle("GET /api/users", s.requireAuth(s.handleListUsers))
	s.mux.Handle("POST /api/users", s.requireAuth(s.handleCreateUser))
	s.mux.Handle("DELETE /api/users/{username}", s.requireAuth(s.handleDeleteUser))

	// Protected Hyperledger Fabric auto parts endpoints
	s.mux.Handle("GET /api/parts", s.requireAuth(s.handleListParts))
	s.mux.Handle("POST /api/parts", s.requireAuth(s.handleRegisterPart))
	s.mux.Handle("GET /api/parts/{typeId}/{elementId}", s.requireAuth(s.handleGetPart))
	s.mux.Handle("GET /api/parts/{typeId}/{elementId}/history", s.requireAuth(s.handleGetPartHistory))
	s.mux.Handle("POST /api/parts/{typeId}/{elementId}/repairs", s.requireAuth(s.handleRecordRepair))
	s.mux.Handle("POST /api/parts/{typeId}/{elementId}/transfer", s.requireAuth(s.handleTransferPart))

	// Optional static SPA handler (used once React frontend is added in Phase 2)
	if s.staticDir != "" {
		if info, err := os.Stat(s.staticDir); err == nil && info.IsDir() {
			s.mux.Handle("/", spaFileServer(s.staticDir))
		}
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"orgMsp": s.info.OrgMSP,
	})
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	hasUsers, err := s.users.HasUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read user store")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		ServerInfo
		HasUsers bool `json:"hasUsers"`
	}{s.info, hasUsers})
}

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleAuth(
	w http.ResponseWriter,
	r *http.Request,
	statusCode int,
	authFn func(username, password string) (*db.User, error),
) {
	var req credentialsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := authFn(req.Username, req.Password)
	if err != nil {
		writeDBError(w, err)
		return
	}
	token, err := s.authMgr.IssueToken(user.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}
	writeJSON(w, statusCode, map[string]any{
		"token":  token,
		"user":   user,
		"orgMsp": s.info.OrgMSP,
	})
}

func (s *Server) handleListUsers(w http.ResponseWriter, _ *http.Request) {
	users, err := s.users.ListUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := s.users.CreateUser(req.Username, req.Password)
	if err != nil {
		writeDBError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.PathValue("username"))
	currentUser := usernameFromCtx(r.Context())
	if target == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return
	}
	if target == currentUser {
		writeError(w, http.StatusBadRequest, "cannot delete the currently authenticated user")
		return
	}
	if err := s.users.DeleteUser(target); err != nil {
		writeDBError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"deleted": target,
		"orgMsp":  s.info.OrgMSP,
	})
}

func (s *Server) handleListParts(w http.ResponseWriter, r *http.Request) {
	typeID := strings.TrimSpace(r.URL.Query().Get("typeId"))
	parts, err := s.parts.ListParts(r.Context(), typeID)
	if err != nil {
		writeFabricError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, parts)
}

func (s *Server) handleRegisterPart(w http.ResponseWriter, r *http.Request) {
	var req fabric.RegisterPartInput
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.PerformedBy = usernameFromCtx(r.Context())
	part, err := s.parts.RegisterPart(r.Context(), req)
	if err != nil {
		writeFabricError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, part)
}

func (s *Server) handleGetPart(w http.ResponseWriter, r *http.Request) {
	part, err := s.parts.GetPart(r.Context(), r.PathValue("typeId"), r.PathValue("elementId"))
	if err != nil {
		writeFabricError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, part)
}

func (s *Server) handleGetPartHistory(w http.ResponseWriter, r *http.Request) {
	records, err := s.parts.GetPartHistory(r.Context(), r.PathValue("typeId"), r.PathValue("elementId"))
	if err != nil {
		writeFabricError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, records)
}

func (s *Server) handleRecordRepair(w http.ResponseWriter, r *http.Request) {
	var req fabric.RecordRepairInput
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.TypeID = r.PathValue("typeId")
	req.ElementID = r.PathValue("elementId")
	req.PerformedBy = usernameFromCtx(r.Context())

	part, err := s.parts.RecordRepair(r.Context(), req)
	if err != nil {
		writeFabricError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, part)
}

func (s *Server) handleTransferPart(w http.ResponseWriter, r *http.Request) {
	var req fabric.TransferPartInput
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.TypeID = r.PathValue("typeId")
	req.ElementID = r.PathValue("elementId")
	req.PerformedBy = usernameFromCtx(r.Context())

	part, err := s.parts.TransferPart(r.Context(), req)
	if err != nil {
		writeFabricError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, part)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(header, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "missing Bearer token")
			return
		}
		tokenStr := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := s.authMgr.VerifyToken(tokenStr)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		// Immediately invalidate JWTs of users deleted from this organization's local DB.
		exists, err := s.users.UserExists(claims.Subject)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to validate user")
			return
		}
		if !exists {
			writeError(w, http.StatusUnauthorized, "user no longer exists in this organization")
			return
		}
		ctx := context.WithValue(r.Context(), ctxUsernameKey, claims.Subject)
		next(w, r.WithContext(ctx))
	})
}

func usernameFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxUsernameKey).(string)
	return v
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON request body")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeDBError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, db.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, db.ErrOrgAlreadyInitialized):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, db.ErrUserExists):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, db.ErrUserNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeFabricError(w http.ResponseWriter, err error) {
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "permission denied"):
		writeError(w, http.StatusForbidden, msg)
	case strings.Contains(low, "not found"):
		writeError(w, http.StatusNotFound, msg)
	case strings.Contains(low, "already exists"):
		writeError(w, http.StatusConflict, msg)
	case strings.Contains(low, "invalid input"):
		writeError(w, http.StatusBadRequest, msg)
	default:
		writeError(w, http.StatusBadGateway, msg)
	}
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func spaFileServer(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		clean := filepath.Clean(r.URL.Path)
		full := filepath.Join(dir, clean)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
