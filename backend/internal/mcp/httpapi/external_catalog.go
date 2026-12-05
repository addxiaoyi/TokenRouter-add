package httpapi

// external_catalog.go defines the external services available to the chat
// workspace. Every entry pins an official HTTPS endpoint and an explicit set of
// reading tools. Administrator access to this site's own MCP remains a separate
// authorization surface with its existing grants and confirmation rules.

// externalServer describes a pinned service and the tools the workspace permits.
type externalServer struct {
	ID           string   `json:"id"`            // Stable public service identifier.
	Name         string   `json:"name"`          // Official service display name.
	Endpoint     string   `json:"endpoint"`      // Fixed HTTPS transport address.
	DocsURL      string   `json:"docs_url"`      // Official setup reference address.
	Auth         string   `json:"auth"`          // none, optional, or required.
	AllowedTools []string `json:"allowed_tools"` // Permitted upstream reading tools.
}

// externalServers supplies the same approved catalog to discovery and execution.
// Endpoints and tool names are maintained together; callers cannot replace a
// service URL or use a discovered name outside its explicit reading allowlist.
func externalServers() []externalServer {
	return []externalServer{
		{
			ID: "openai", Name: "OpenAI Docs", Auth: "none",
			Endpoint: "https://developers.openai.com/mcp",
			DocsURL:  "https://developers.openai.com/learn/docs-mcp",
			AllowedTools: []string{
				"search_openai_docs", "list_openai_docs", "fetch_openai_doc",
				"list_api_endpoints", "get_openapi_spec",
			},
		},
		{
			ID: "deepwiki", Name: "DeepWiki", Auth: "none",
			Endpoint: "https://mcp.deepwiki.com/mcp",
			DocsURL:  "https://docs.devin.ai/work-with-devin/deepwiki-mcp",
			AllowedTools: []string{
				"ask_wiki_question", "read_wiki_contents", "read_wiki_structure",
			},
		},
		{
			ID: "context7", Name: "Context7", Auth: "optional",
			Endpoint:     "https://mcp.context7.com/mcp",
			DocsURL:      "https://github.com/upstash/context7",
			AllowedTools: []string{"resolve-library-id", "query-docs"},
		},
		{
			ID: "exa", Name: "Exa Search", Auth: "optional",
			Endpoint:     "https://mcp.exa.ai/mcp?tools=web_search_exa",
			DocsURL:      "https://github.com/exa-labs/exa-mcp-server",
			AllowedTools: []string{"web_search_exa"},
		},
		{
			ID: "cloudflare", Name: "Cloudflare Docs", Auth: "none",
			Endpoint: "https://docs.mcp.cloudflare.com/mcp",
			DocsURL:  "https://developers.cloudflare.com/agents/model-context-protocol/cloudflare/servers-for-cloudflare/",
			AllowedTools: []string{
				"search_cloudflare_documentation", "migrate_pages_to_workers_guide",
			},
		},
		{
			ID: "microsoft", Name: "Microsoft Learn", Auth: "none",
			Endpoint: "https://learn.microsoft.com/api/mcp",
			DocsURL:  "https://github.com/MicrosoftDocs/mcp",
			AllowedTools: []string{
				"microsoft_docs_search", "microsoft_docs_fetch", "microsoft_code_sample_search",
			},
		},
		{
			ID: "huggingface", Name: "Hugging Face", Auth: "optional",
			Endpoint: "https://huggingface.co/mcp",
			DocsURL:  "https://huggingface.co/docs/hub/agents-mcp",
			AllowedTools: []string{
				"hub_repo_details", "model_search", "dataset_search", "paper_search",
				"repo_search", "hf_doc_search", "hf_doc_fetch",
			},
		},
		{
			ID: "github", Name: "GitHub", Auth: "required",
			Endpoint: "https://api.githubcopilot.com/mcp/readonly",
			DocsURL:  "https://github.com/github/github-mcp-server",
			AllowedTools: []string{
				"search_repositories", "search_code", "get_file_contents",
				"list_issues", "issue_read", "search_issues", "pull_request_read",
				"list_pull_requests", "search_pull_requests", "list_commits", "get_commit",
			},
		},
		{
			ID: "tavily", Name: "Tavily", Auth: "required",
			Endpoint:     "https://mcp.tavily.com/mcp/",
			DocsURL:      "https://github.com/tavily-ai/tavily-mcp",
			AllowedTools: []string{"tavily_search", "tavily_extract"},
		},
	}
}
