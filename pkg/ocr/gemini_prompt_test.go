package ocr

import (
	"net/http"
	"testing"
)

func TestGeminiSendsTheReceiptsPrompt(t *testing.T) {
	g, got := geminiStandIn(t, http.StatusOK, okResponse)
	prompt := "Read this builder's invoice."

	if _, err := g.Read(t.Context(), Receipt{Bytes: []byte("x"), MIMEType: "image/jpeg", Prompt: prompt}); err != nil {
		t.Fatal(err)
	}

	if parts := partsOf(t, got.body); parts[0].(map[string]any)["text"] != prompt {
		t.Errorf("parts = %v, want the Receipt's own prompt first", parts)
	}
}
