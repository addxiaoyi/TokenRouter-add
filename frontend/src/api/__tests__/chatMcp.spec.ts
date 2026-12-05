import { beforeEach, describe, expect, it, vi } from 'vitest'
import { streamMcpChat, type McpConnection } from '../chatMcp'

// chatMcp.spec.ts exercises external tool continuations with local model and
// panel fixtures. The cases protect credential separation, call identity, usage
// aggregation, cancellation, and explicit connection boundaries without sending
// provider traffic or producing billable model requests.

// Model and panel doubles expose only this suite's individual invocation effects.
const api = vi.hoisted(() => ({ stream: vi.fn(), post: vi.fn() }))
vi.mock('../chat', () => ({ streamChat: api.stream }))
vi.mock('../client', () => ({ apiClient: { post: api.post } }))
const connection: McpConnection = {
  server: {
    id: 'deepwiki',
    name: 'DeepWiki',
    endpoint: 'https://mcp.deepwiki.com/mcp',
    docs_url: 'https://docs.devin.ai',
    auth: 'none',
    allowed_tools: ['ask_wiki_question'],
  },
  accessToken: 'private-service-token',
  tools: [
    {
      name: 'ask_wiki_question',
      description: 'Ask about a repository',
      input_schema: { type: 'object' },
    },
  ],
}
const call = {
  id: 'call-1',
  type: 'function',
  function: {
    name: 'mcp_deepwiki_ask_wiki_question',
    arguments: '{"repoName":"example/project","question":"Explain streaming"}',
  },
}

beforeEach(() => vi.resetAllMocks())

describe('external MCP chat continuation', () => {
  // The first model turn chooses an approved tool and the second answers with its output.
  // Credentials stay on the panel call while call identity and aggregate usage reach their consumers.
  it('returns matching tool output to the model without sending service credentials', async () => {
    api.stream
      .mockImplementationOnce(async (_key, _model, _messages, _signal, emit) => {
        emit({ content: '', reasoning: '', tokens: 10 })
        return { content: '', reasoning: 'Inspect docs', toolCalls: [call] }
      })
      .mockImplementationOnce(async (_key, _model, _messages, _signal, emit) => {
        emit({ content: 'Answer', reasoning: '', tokens: 7 })
        return { content: 'Answer', reasoning: '', toolCalls: [] }
      })
    api.post.mockResolvedValue({
      data: { content: 'Source text', is_error: false, truncated: false },
    })
    const emit = vi.fn()
    await streamMcpChat(
      'gateway-key',
      'model',
      [{ role: 'user', content: 'Question' }],
      [connection],
      new AbortController().signal,
      emit,
      vi.fn(),
    )
    expect(api.post).toHaveBeenCalledWith(
      '/user/chat/mcp/servers/deepwiki/call',
      {
        access_token: 'private-service-token',
        name: 'ask_wiki_question',
        arguments: { repoName: 'example/project', question: 'Explain streaming' },
      },
      expect.objectContaining({ timeout: 60000 }),
    )
    const messages = api.stream.mock.calls[1][2]
    expect(messages.at(-1)).toEqual({
      role: 'tool',
      tool_call_id: 'call-1',
      content: JSON.stringify({ content: 'Source text', is_error: false, truncated: false }),
    })
    expect(messages.at(-2).reasoning_content).toBe('Inspect docs')
    expect(JSON.stringify(messages)).not.toContain('private-service-token')
    expect(JSON.stringify(api.stream.mock.calls[0][5])).not.toContain('private-service-token')
    expect(emit).toHaveBeenLastCalledWith({ content: 'Answer', reasoning: '', tokens: 17 })
  })

  // A model invents a function that was never connected by this user.
  // The continuation fails before the panel receives any tool execution request.
  it('rejects an unconnected function before tool execution', async () => {
    api.stream.mockResolvedValue({
      content: '',
      reasoning: '',
      toolCalls: [{ ...call, function: { ...call.function, name: 'unconnected_write' } }],
    })
    await expect(
      streamMcpChat(
        'key',
        'model',
        [],
        [connection],
        new AbortController().signal,
        vi.fn(),
        vi.fn(),
      ),
    ).rejects.toThrow('unconnected')
    expect(api.post).not.toHaveBeenCalled()
    expect(api.stream).toHaveBeenCalledTimes(1)
  })

  // Cancellation occurs after model selection and before the first external request.
  // The caller's abort signal stops tool execution instead of completing stale account work.
  it('honors cancellation before executing a selected tool', async () => {
    const controller = new AbortController()
    api.stream.mockImplementation(async () => {
      controller.abort()
      return { content: '', reasoning: '', toolCalls: [call] }
    })
    await expect(
      streamMcpChat('key', 'model', [], [connection], controller.signal, vi.fn(), vi.fn()),
    ).rejects.toThrow()
    expect(api.post).not.toHaveBeenCalled()
  })

  // A tool transport fails after the model has already produced a billable turn.
  // The error propagates and neither the model request nor the tool request repeats.
  it('propagates tool transport failure without replaying requests', async () => {
    api.stream.mockResolvedValue({ content: '', reasoning: '', toolCalls: [call] })
    api.post.mockRejectedValue(new Error('Service unavailable'))
    await expect(
      streamMcpChat(
        'key',
        'model',
        [],
        [connection],
        new AbortController().signal,
        vi.fn(),
        vi.fn(),
      ),
    ).rejects.toThrow('Service unavailable')
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(api.stream).toHaveBeenCalledTimes(1)
  })

  // Some providers omit JSON braces and stream an empty string for parameterless tool calls.
  // The workspace normalizes empty argument strings into an empty object before invoking the server.
  it('treats empty argument strings as an empty object for parameterless tools', async () => {
    api.stream
      .mockResolvedValueOnce({
        content: '',
        reasoning: '',
        toolCalls: [
          {
            ...call,
            function: { ...call.function, arguments: '' },
          },
        ],
      })
      .mockResolvedValueOnce({ content: 'Done', reasoning: '', toolCalls: [] })
    api.post.mockResolvedValue({
      data: { content: 'List output', is_error: false, truncated: false },
    })
    await streamMcpChat(
      'key',
      'model',
      [],
      [connection],
      new AbortController().signal,
      vi.fn(),
      vi.fn(),
    )
    expect(api.post).toHaveBeenCalledWith(
      '/user/chat/mcp/servers/deepwiki/call',
      expect.objectContaining({ arguments: {} }),
      expect.objectContaining({ timeout: 60000 }),
    )
  })
})
