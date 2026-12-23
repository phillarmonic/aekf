package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultEmbeddingsURL is OpenAI's embeddings endpoint. Compatible servers
// (Ollama, LM Studio) use the same path on their own host.
const DefaultEmbeddingsURL = "https://api.openai.com/v1/embeddings"

// DefaultModel is a widely available OpenAI embedding model. Local servers
// typically ignore or remap it.
const DefaultModel = "text-embedding-3-small"

// HTTPConfig configures an OpenAI-compatible embeddings client.
type HTTPConfig struct {
	HTTPClient *http.Client
	URL        string
	APIKey     string
}

// HTTP POSTs {model, input} to an OpenAI-compatible /v1/embeddings endpoint.
type HTTP struct {
	client *http.Client
	url    string
	apiKey string
}

// NewHTTP builds a client. Empty URL uses DefaultEmbeddingsURL. A host
// without a path (for example http://127.0.0.1:11434) gets /v1/embeddings
// appended.
func NewHTTP(cfg HTTPConfig) *HTTP {
	url := strings.TrimSpace(cfg.URL)
	if url == "" {
		url = DefaultEmbeddingsURL
	} else {
		url = normalizeEmbeddingsURL(url)
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	return &HTTP{url: url, apiKey: cfg.APIKey, client: client}
}

func normalizeEmbeddingsURL(url string) string {
	url = strings.TrimRight(url, "/")
	if strings.HasSuffix(url, "/embeddings") {
		return url
	}
	if strings.HasSuffix(url, "/v1") {
		return url + "/embeddings"
	}
	return url + "/v1/embeddings"
}

type openaiReq struct {
	EncodingFormat string   `json:"encoding_format"`
	Model          string   `json:"model"`
	Input          []string `json:"input"`
}

type openaiResp struct {
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
	Model string `json:"model"`
	Data  []struct {
		Embedding []float64 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
}

// Embed implements Provider.
func (h *HTTP) Embed(ctx context.Context, req Request) (Response, error) {
	if len(req.Input) == 0 {
		return Response{}, errors.New("embed: empty input")
	}
	model := req.Model
	if model == "" {
		model = DefaultModel
	}
	body, err := json.Marshal(openaiReq{
		Model:          model,
		Input:          req.Input,
		EncodingFormat: "float",
	})
	if err != nil {
		return Response{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if h.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+h.apiKey)
	}
	resp, err := h.client.Do(httpReq)
	if err != nil {
		return Response{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return Response{}, err
	}
	var parsed openaiResp
	if unmarshalErr := json.Unmarshal(raw, &parsed); unmarshalErr != nil {
		return Response{}, fmt.Errorf("embed: decode response: %w", unmarshalErr)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return Response{}, fmt.Errorf("embed: %s", parsed.Error.Message)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Response{}, fmt.Errorf("embed: HTTP %s: %s", resp.Status, truncate(string(raw), 200))
	}
	if len(parsed.Data) != len(req.Input) {
		return Response{}, fmt.Errorf("embed: got %d vectors for %d inputs", len(parsed.Data), len(req.Input))
	}
	vectors := make([][]float32, len(req.Input))
	for _, item := range parsed.Data {
		if item.Index < 0 || item.Index >= len(vectors) {
			return Response{}, fmt.Errorf("embed: out-of-range data index %d", item.Index)
		}
		vec := make([]float32, len(item.Embedding))
		for i, f := range item.Embedding {
			vec[i] = float32(f)
		}
		vectors[item.Index] = vec
	}
	for i, v := range vectors {
		if len(v) == 0 {
			return Response{}, fmt.Errorf("embed: missing vector at index %d", i)
		}
	}
	outModel := parsed.Model
	if outModel == "" {
		outModel = model
	}
	return Response{Model: outModel, Vectors: vectors}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
