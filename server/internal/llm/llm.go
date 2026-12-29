// Package llm abstracts ASR / LLM / TTS providers behind small interfaces.
// Implementations are OpenAI-compatible HTTP clients; when no provider is
// configured the server falls back to an offline echo pipeline so the whole
// system is runnable out of the box.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ASR transcribes one utterance of Opus audio.
type ASR interface {
	Transcribe(ctx context.Context, opusFrames [][]byte, lang string) (string, error)
}

// LLM streams a chat completion; onToken is invoked per streamed delta.
type LLM interface {
	ChatStream(ctx context.Context, model string, messages []Message, onToken func(string)) (string, error)
}

// TTS synthesizes speech; returns encoded audio (mp3/opus wav) bytes.
type TTS interface {
	Synthesize(ctx context.Context, voice, text, lang string) ([]byte, error)
}

// ---------- OpenAI-compatible Chat ----------

type OpenAIChat struct {
	BaseURL string
	APIKey  string
	client  *http.Client
}

func NewOpenAIChat(baseURL, apiKey string) *OpenAIChat {
	return &OpenAIChat{
		BaseURL: strings.TrimSuffix(baseURL, "/"), APIKey: apiKey,
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

type chatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

func (o *OpenAIChat) ChatStream(ctx context.Context, model string, messages []Message, onToken func(string)) (string, error) {
	if o.APIKey == "" {
		// Offline demo mode: echo the last user message.
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i].Role == "user" {
				reply := "VoxMate 离线模式：收到你的消息「" + messages[i].Content + "」。配置 VOXMATE_LLM_API_KEY 后我会真正变聪明。"
				for _, r := range splitRunes(reply, 4) {
					onToken(r)
				}
				return reply, nil
			}
		}
		return "", fmt.Errorf("no user message")
	}

	body, _ := json.Marshal(chatRequest{Model: model, Messages: messages, Stream: true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.APIKey)

	resp, err := o.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("llm %s: %s", resp.Status, string(b))
	}

	var full strings.Builder
	scanner := newSSEScanner(resp.Body)
	for scanner.Next() {
		line := scanner.Line()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var chunk streamChunk
		if json.Unmarshal([]byte(payload), &chunk) == nil && len(chunk.Choices) > 0 {
			delta := chunk.Choices[0].Delta.Content
			if delta != "" {
				full.WriteString(delta)
				onToken(delta)
			}
		}
	}
	return full.String(), scanner.Err()
}

func splitRunes(s string, n int) []string {
	r := []rune(s)
	var out []string
	for i := 0; i < len(r); i += n {
		end := i + n
		if end > len(r) {
			end = len(r)
		}
		out = append(out, string(r[i:end]))
	}
	return out
}

// ---------- minimal SSE line scanner ----------

type sseScanner struct {
	r   io.Reader
	buf []byte
	cur string
	err error
}

func newSSEScanner(r io.Reader) *sseScanner { return &sseScanner{r: r} }

func (s *sseScanner) Next() bool {
	for {
		if i := bytes.IndexByte(s.buf, '\n'); i >= 0 {
			s.cur = strings.TrimRight(string(s.buf[:i]), "\r")
			s.buf = s.buf[i+1:]
			if s.cur == "" {
				continue
			}
			return true
		}
		if s.err != nil {
			if s.err == io.EOF && len(s.buf) > 0 {
				s.cur = string(s.buf)
				s.buf = nil
				return true
			}
			return false
		}
		tmp := make([]byte, 4096)
		n, err := s.r.Read(tmp)
		s.buf = append(s.buf, tmp[:n]...)
		s.err = err
	}
}

func (s *sseScanner) Line() string { return s.cur }
func (s *sseScanner) Err() error {
	if s.err == io.EOF {
		return nil
	}
	return s.err
}

// ---------- HTTP ASR (OpenAI whisper-compatible) ----------

type HTTPASR struct {
	URL string
	Key string
}

func (a *HTTPASR) Transcribe(ctx context.Context, opusFrames [][]byte, lang string) (string, error) {
	if a.URL == "" {
		return "", fmt.Errorf("asr not configured")
	}
	// NOTE: production deployment should decode Opus->wav first (e.g. via a
	// sidecar). VoxMate ships the pipeline hook; plug in your own ASR here.
	var body bytes.Buffer
	for _, f := range opusFrames {
		body.Write(f)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.URL, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	if a.Key != "" {
		req.Header.Set("Authorization", "Bearer "+a.Key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(b, &out) == nil && out.Text != "" {
		return out.Text, nil
	}
	return string(b), nil
}

// ---------- HTTP TTS ----------

type HTTPTTS struct {
	URL string
	Key string
}

func (t *HTTPTTS) Synthesize(ctx context.Context, voice, text, lang string) ([]byte, error) {
	if t.URL == "" {
		return nil, fmt.Errorf("tts not configured")
	}
	payload, _ := json.Marshal(map[string]string{"voice": voice, "text": text, "lang": lang})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.URL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if t.Key != "" {
		req.Header.Set("Authorization", "Bearer "+t.Key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}
