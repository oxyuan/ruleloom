package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/oxyuan/ruleforge/engine"
	"github.com/oxyuan/ruleforge/rule"
)

type errorResponse struct {
	Error      string                   `json:"error"`
	TokenIndex *int                     `json:"tokenIndex,omitempty"`
	Location   *rule.ExpressionLocation `json:"location,omitempty"`
}

func (s *Server) internalError(w http.ResponseWriter, err error) {
	log.Printf("ruleloom: %v", err)
	writeError(w, http.StatusInternalServerError, "服务器内部错误")
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "无效的规则编号")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "请求体过大")
			return false
		}
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func writeRuleError(w http.ResponseWriter, err error, tokens []rule.Token) {
	var validation *engine.ValidationError
	if errors.As(err, &validation) {
		body := errorResponse{Error: validation.Message}
		if validation.TokenIndex >= 0 {
			index := validation.TokenIndex
			body.TokenIndex = &index
			if expressions, parseErr := rule.ParseExpression(tokens); parseErr == nil {
				if location, ok := rule.LocateToken(expressions, validation.TokenIndex); ok {
					body.Location = &location
				}
			}
		}
		writeJSON(w, http.StatusBadRequest, body)
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func writeRawJSON(w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(append(payload, '\n')); err != nil {
		log.Printf("ruleloom: 写入响应失败: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("ruleloom: 写入响应失败: %v", err)
	}
}
