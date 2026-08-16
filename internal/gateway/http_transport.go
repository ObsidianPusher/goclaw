package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

const httpTransportIDHeader = "X-GoClaw-Transport-Id"

type httpRPCRequest struct {
	Method string         `json:"method"`
	Params map[string]any `json:"params,omitempty"`
}

type rpcError struct {
	Code    string
	Message string
	Status  int
}

func (e *rpcError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (s *Server) handleHTTPRPC(w http.ResponseWriter, r *http.Request) {
	var req httpRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Method) == "" {
		writeRPCError(w, http.StatusBadRequest, protocol.ErrInvalidRequest, "method is required")
		return
	}

	client := s.httpClientFromRequest(r)
	if req.Method != protocol.MethodConnect {
		if err := s.authenticateHTTPClient(r.Context(), client, r); err != nil {
			writeRPCError(w, err.Status, err.Code, err.Message)
			return
		}
	}

	resp, err := s.invokeHTTPRPC(r.Context(), client, req.Method, req.Params)
	if err != nil {
		writeRPCError(w, err.Status, err.Code, err.Message)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp.Payload)
}

func (s *Server) handleHTTPEventStream(w http.ResponseWriter, r *http.Request) {
	client := s.httpClientFromRequest(r)
	if err := s.authenticateHTTPClient(r.Context(), client, r); err != nil {
		writeRPCError(w, err.Status, err.Code, err.Message)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeRPCError(w, http.StatusInternalServerError, protocol.ErrInternal, "streaming unsupported")
		return
	}

	s.registerClient(client)
	defer s.unregisterClientIfCurrent(client)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-client.send:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", msg); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := w.Write([]byte(": keepalive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) httpClientFromRequest(r *http.Request) *Client {
	transportID := strings.TrimSpace(r.Header.Get(httpTransportIDHeader))
	if transportID != "" {
		s.mu.RLock()
		existing := s.clients[transportID]
		s.mu.RUnlock()
		if existing != nil {
			existing.remoteAddr = clientIP(r)
			return existing
		}
	}
	if transportID == "" {
		transportID = uuid.NewString()
	}
	return &Client{
		id:            transportID,
		server:        s,
		send:          make(chan []byte, 256),
		connectedAt:   time.Now(),
		remoteAddr:    clientIP(r),
		httpResponses: make(map[string]chan *protocol.ResponseFrame),
	}
}

func (s *Server) authenticateHTTPClient(ctx context.Context, client *Client, r *http.Request) *rpcError {
	params := map[string]any{
		"token":           bearerToken(r.Header.Get("Authorization")),
		"user_id":         r.Header.Get("X-GoClaw-User-Id"),
		"sender_id":       r.Header.Get("X-GoClaw-Sender-Id"),
		"locale":          normalizeLocaleHeader(r.Header.Get("Accept-Language")),
		"tenant_id":       r.Header.Get("X-GoClaw-Tenant-Id"),
		"protocolVersion": protocol.ProtocolVersion,
	}
	resp, err := s.invokeHTTPRPC(ctx, client, protocol.MethodConnect, params)
	if err != nil {
		return err
	}
	if !resp.OK {
		return responseToRPCError(resp)
	}
	return nil
}

func (s *Server) invokeHTTPRPC(ctx context.Context, client *Client, method string, params map[string]any) (*protocol.ResponseFrame, *rpcError) {
	reqID := uuid.NewString()
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return nil, &rpcError{Code: protocol.ErrInvalidRequest, Message: "invalid params", Status: http.StatusBadRequest}
	}

	req := &protocol.RequestFrame{
		Type:   protocol.FrameTypeRequest,
		ID:     reqID,
		Method: method,
		Params: paramsJSON,
	}

	respCh := client.BeginHTTPResponse(reqID)
	defer client.EndHTTPResponse(reqID)

	s.router.Handle(ctx, client, req)

	select {
	case resp := <-respCh:
		if !resp.OK {
			return nil, responseToRPCError(resp)
		}
		return resp, nil
	case <-time.After(30 * time.Second):
		return nil, &rpcError{Code: protocol.ErrUnavailable, Message: "request timed out", Status: http.StatusGatewayTimeout}
	case <-ctx.Done():
		return nil, &rpcError{Code: protocol.ErrUnavailable, Message: "request cancelled", Status: http.StatusRequestTimeout}
	}
}

func responseToRPCError(resp *protocol.ResponseFrame) *rpcError {
	if resp == nil || resp.Error == nil {
		return &rpcError{Code: protocol.ErrInternal, Message: "empty error response", Status: http.StatusInternalServerError}
	}
	status := http.StatusBadRequest
	switch resp.Error.Code {
	case protocol.ErrUnauthorized, protocol.ErrTenantAccessRevoked:
		status = http.StatusUnauthorized
	case protocol.ErrNotFound:
		status = http.StatusNotFound
	case protocol.ErrResourceExhausted:
		status = http.StatusTooManyRequests
	case protocol.ErrInternal:
		status = http.StatusInternalServerError
	}
	return &rpcError{Code: resp.Error.Code, Message: resp.Error.Message, Status: status}
}

func writeRPCError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

func bearerToken(value string) string {
	parts := strings.SplitN(value, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func normalizeLocaleHeader(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "en"
	}
	if idx := strings.Index(value, ","); idx >= 0 {
		value = value[:idx]
	}
	if idx := strings.Index(value, ";"); idx >= 0 {
		value = value[:idx]
	}
	if value == "" {
		return "en"
	}
	return value
}

func (s *Server) unregisterClientIfCurrent(c *Client) {
	s.mu.RLock()
	current := s.clients[c.id]
	s.mu.RUnlock()
	if current == c {
		s.unregisterClient(c)
		return
	}
	if s.logTee != nil {
		s.logTee.Unsubscribe(c.id)
	}
}
