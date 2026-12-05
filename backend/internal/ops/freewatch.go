package ops

// freewatch.go defines performance observations for the installed Freewatch
// plugin's current probes. Gateway usage supplies original token counts and
// output timestamps; plugin estimates never supply a token count. Each response
// identifies its probe so concurrent collection cannot attach another round's
// speed to a displayed result.

// FreewatchPerformance describes measured transport, with generation speed unavailable.
type FreewatchPerformance struct {
	Model           string   `json:"model"`             // exact probe model
	ProbeTS         int64    `json:"probe_ts"`          // probe start Unix seconds
	ProbeDurationMS int64    `json:"probe_duration_ms"` // client request duration milliseconds
	OutputTokens    int64    `json:"output_tokens"`     // gateway recorded output tokens
	OutputEvents    *int64   `json:"output_events"`     // useful upstream output events
	Mode            string   `json:"mode"`              // buffered, streaming, or unknown
	RequestTPS      *float64 `json:"request_tps"`       // tokens per whole client request second
	DeliveryTPS     *float64 `json:"delivery_tps"`      // tokens per observed output interval second
	// GenerationTPS stays nil because gateway arrival timestamps cannot establish
	// the upstream model's internal generation interval, including for streamed output.
	GenerationTPS *float64 `json:"generation_tps"`
}
