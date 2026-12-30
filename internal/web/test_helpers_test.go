package web_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testProblemBaseURL = "https://platform.example"

type testProblemResponse struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	Instance  string `json:"instance"`
	Code      string `json:"code"`
	RequestID string `json:"request_id"`
	Errors    []struct {
		Code      string `json:"code"`
		Detail    string `json:"detail"`
		Pointer   string `json:"pointer"`
		Parameter string `json:"parameter"`
		Header    string `json:"header"`
	} `json:"errors"`
}

func requireProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code, path string) testProblemResponse {
	t.Helper()

	require.Equal(t, status, rec.Code)
	assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var body testProblemResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, testProblemBaseURL+"/problems/"+code, body.Type)
	assert.Equal(t, code, body.Code)
	assert.Equal(t, status, body.Status)
	assert.NotEmpty(t, body.Title)
	assert.NotEmpty(t, body.Detail)
	assert.Equal(t, path, body.Instance)
	assert.NotEmpty(t, body.RequestID)
	assert.Equal(t, rec.Header().Get("X-Request-ID"), body.RequestID)

	return body
}
