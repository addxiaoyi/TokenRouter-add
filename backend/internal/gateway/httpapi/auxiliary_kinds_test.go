package httpapi

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

func TestAuxiliaryMultipartModelRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("model", "nova-3")
	fw, _ := w.CreateFormFile("file", "a.mp3")
	_, _ = fw.Write([]byte("fake-audio-bytes"))
	_ = w.WriteField("language", "en")
	_ = w.Close()

	model, err := AuxiliaryMultipartModel(buf.Bytes(), w.FormDataContentType())
	if err != nil || model != "nova-3" {
		t.Fatalf("model=%q err=%v", model, err)
	}
	rewritten, ct, err := RewriteAuxiliaryMultipartModel(buf.Bytes(), w.FormDataContentType(), "deepgram/nova-3")
	if err != nil {
		t.Fatal(err)
	}
	model, err = AuxiliaryMultipartModel(rewritten, ct)
	if err != nil || model != "deepgram/nova-3" {
		t.Fatalf("rewritten model=%q err=%v", model, err)
	}
	if !bytes.Contains(rewritten, []byte("fake-audio-bytes")) || !bytes.Contains(rewritten, []byte("en")) {
		t.Fatal("parts not preserved")
	}
}

func TestAuxiliaryProtocolRoutes(t *testing.T) {
	for path, want := range map[string]ProtocolID{
		"/rerank":               ProtocolRerank,
		"/audio/speech":         ProtocolAudioSpeech,
		"/audio/transcriptions": ProtocolAudioTranscriptions,
	} {
		got, ok := ProtocolForRoute(http.MethodPost, path)
		if !ok || got != want {
			t.Fatalf("%s: got %q ok=%v want %q", path, got, ok, want)
		}
		if !strings.HasPrefix(AuxiliaryUpstreamPath(map[ProtocolID]string{
			ProtocolRerank: AuxiliaryRerank, ProtocolAudioSpeech: AuxiliaryAudioSpeech,
			ProtocolAudioTranscriptions: AuxiliaryAudioTranscriptions,
		}[want]), "/v1/") {
			t.Fatalf("%s upstream path", path)
		}
	}
}
