package httpapi

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"
)

// Auxiliary operation kinds sharing the embeddings selection/failover/billing
// loop. The kind travels in AuxiliaryHTTPInput.Endpoint.
const (
	AuxiliaryEmbeddings          = "embeddings"
	AuxiliaryRerank              = "rerank"
	AuxiliaryAudioSpeech         = "audio_speech"
	AuxiliaryAudioTranscriptions = "audio_transcriptions"
)

// AuxiliaryUpstreamPath returns the OpenAI-compatible upstream path for a kind.
func AuxiliaryUpstreamPath(kind string) string {
	switch kind {
	case AuxiliaryRerank:
		return "/v1/rerank"
	case AuxiliaryAudioSpeech:
		return "/v1/audio/speech"
	case AuxiliaryAudioTranscriptions:
		return "/v1/audio/transcriptions"
	default:
		return "/v1/embeddings"
	}
}

// AuxiliaryMultipartModel extracts the model form field from a multipart body.
func AuxiliaryMultipartModel(body []byte, contentType string) (string, error) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", fmt.Errorf("invalid content type: %w", err)
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if part.FormName() == "model" && part.FileName() == "" {
			value, err := io.ReadAll(io.LimitReader(part, 4096))
			if err != nil {
				return "", err
			}
			return strings.TrimSpace(string(value)), nil
		}
		_, _ = io.Copy(io.Discard, part)
	}
}

// RewriteAuxiliaryMultipartModel rebuilds a multipart body with the model field
// replaced (inserted when absent), preserving every other part verbatim.
func RewriteAuxiliaryMultipartModel(body []byte, contentType, model string) ([]byte, string, error) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, "", fmt.Errorf("invalid content type: %w", err)
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	var out bytes.Buffer
	writer := multipart.NewWriter(&out)
	found := false
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", err
		}
		header := make(textproto.MIMEHeader, len(part.Header))
		for key, values := range part.Header {
			header[key] = append([]string(nil), values...)
		}
		target, err := writer.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if part.FormName() == "model" && part.FileName() == "" {
			found = true
			_, _ = io.Copy(io.Discard, part)
			if _, err := io.WriteString(target, model); err != nil {
				return nil, "", err
			}
			continue
		}
		if _, err := io.Copy(target, part); err != nil {
			return nil, "", err
		}
	}
	if !found {
		if err := writer.WriteField("model", model); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return out.Bytes(), writer.FormDataContentType(), nil
}
