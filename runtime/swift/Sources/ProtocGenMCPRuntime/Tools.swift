import Foundation
import MCP
import SwiftProtobuf

/// Top-level response bytes or repeated bytes field projected as MCP media content.
public struct MediaField: Sendable {
    public enum Kind: String, Sendable {
        case image
        case audio
    }

    public let jsonName: String
    public let kind: Kind
    public let mimeType: String?
    public let mimeTypeJSON: String?
    public let repeated: Bool

    public init(
        jsonName: String,
        kind: Kind,
        mimeType: String? = nil,
        mimeTypeJSON: String? = nil,
        repeated: Bool = false
    ) {
        self.jsonName = jsonName
        self.kind = kind
        self.mimeType = mimeType
        self.mimeTypeJSON = mimeTypeJSON
        self.repeated = repeated
    }
}

struct ToolRunResult: Sendable {
    let structured: Value
    let media: [Tool.Content]
    let toolError: String?
}

/// One generated tool: its listing, schemas, required scopes and handler.
public struct RegisteredTool: Sendable {
    public let name: String
    public let listing: Tool
    public let requiredScopes: [String]
    let inputValidator: SchemaValidator
    let outputValidator: SchemaValidator
    let run: @Sendable (ToolContext, Data) async throws -> ToolRunResult

    /// Builds a tool from generated metadata. descriptorJSON holds the listing
    /// fields except name and schemas (title, description, annotations, icons,
    /// _meta); outputType and shapes complete ProtoJSON defaults of the result.
    public init<Request: SwiftProtobuf.Message, Response: SwiftProtobuf.Message>(
        name: String,
        descriptorJSON: String,
        inputSchemaJSON: String,
        outputSchemaJSON: String,
        requiredScopes: [String] = [],
        mediaFields: [MediaField] = [],
        request: Request.Type,
        outputType: String,
        shapes: ProtoJSONShapes,
        handler: @escaping @Sendable (ToolContext, Request) async throws -> Response
    ) throws {
        guard case .object(var listing) = try jsonValue(descriptorJSON) else {
            throw RuntimeError("mcpruntime: tool descriptor for \(name) must be a JSON object")
        }
        listing["name"] = .string(name)
        listing["inputSchema"] = try jsonValue(inputSchemaJSON)
        listing["outputSchema"] = try jsonValue(outputSchemaJSON)
        self.name = name
        self.listing = try decodeDescriptor(Tool.self, .object(listing))
        self.requiredScopes = requiredScopes
        self.inputValidator = try SchemaValidator(schemaJSON: inputSchemaJSON)
        self.outputValidator = try SchemaValidator(schemaJSON: outputSchemaJSON)
        self.run = { context, arguments in
            let decoded: Request
            do {
                decoded = try Request(jsonUTF8Data: arguments)
            } catch {
                throw ToolInputError(message: errorMessage(error))
            }
            let response = try await handler(context, decoded)
            if mediaFields.isEmpty {
                let structured = try encodeOutput { try protoJSON(response, type: outputType, shapes: shapes) }
                return ToolRunResult(structured: structured, media: [], toolError: nil)
            }
            return try encodeMediaOutput(
                toolName: name,
                response: response,
                outputType: outputType,
                shapes: shapes,
                mediaFields: mediaFields
            )
        }
    }
}

struct ToolInputError: Error {
    let message: String
}

/// Marks errors raised while encoding a handler's result, which are server
/// bugs rather than tool failures.
struct ToolOutputError: Error {
    let message: String
}

@inline(__always)
private func encodeOutput(_ encode: () throws -> Value) throws -> Value {
    do {
        return try encode()
    } catch {
        throw ToolOutputError(message: errorMessage(error))
    }
}

private func encodeMediaOutput<Response: SwiftProtobuf.Message>(
    toolName: String,
    response: Response,
    outputType: String,
    shapes: ProtoJSONShapes,
    mediaFields: [MediaField]
) throws -> ToolRunResult {
    let raw = try encodeOutput { try jsonValue(try response.jsonUTF8Data()) }
    guard case .object(var obj) = raw else {
        throw ToolOutputError(message: "generated output must be a JSON object")
    }

    var pending: [(MediaField, [String])] = []
    for mf in mediaFields {
        let removed = obj.removeValue(forKey: mf.jsonName)
        var blobs: [String] = []
        if mf.repeated {
            if case .array(let items)? = removed {
                for item in items {
                    if case .string(let encoded) = item, !encoded.isEmpty {
                        blobs.append(encoded)
                    }
                }
            }
        } else if case .string(let encoded)? = removed, !encoded.isEmpty {
            blobs.append(encoded)
        }
        pending.append((mf, blobs))
    }

    let completed = shapes.complete(.object(obj), type: outputType)
    guard case .object(let completedObj) = completed else {
        throw ToolOutputError(message: "generated output must be a JSON object")
    }

    var media: [Tool.Content] = []
    for (mf, blobs) in pending where !blobs.isEmpty {
        var mimeType = (mf.mimeType ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        if let mimeKey = mf.mimeTypeJSON, !mimeKey.isEmpty {
            if case .string(let value)? = completedObj[mimeKey] {
                mimeType = value.trimmingCharacters(in: .whitespacesAndNewlines)
            } else {
                mimeType = ""
            }
            if mimeType.isEmpty {
                return ToolRunResult(
                    structured: completed,
                    media: [],
                    toolError: "tool '\(toolName)': media field '\(mf.jsonName)' has non-empty data but '\(mimeKey)' is empty"
                )
            }
        }
        for encoded in blobs {
            switch mf.kind {
            case .image:
                media.append(.image(data: encoded, mimeType: mimeType, annotations: nil, _meta: nil))
            case .audio:
                media.append(.audio(data: encoded, mimeType: mimeType, annotations: nil, _meta: nil))
            }
        }
    }

    return ToolRunResult(structured: completed, media: media, toolError: nil)
}

/// Registers generated tools on server. The first call installs tools/list
/// and tools/call and enables the tools capability; later calls from other
/// generated files share the same registry.
public func addTools(_ server: Server, _ tools: [RegisteredTool]) async throws {
    let registry = registry(for: server)
    for tool in tools {
        try registry.add(tool: tool)
    }
    guard registry.markInstalled("tools") else { return }
    await server.protocGenMCPEnable(tools: true)
    await server.withMethodHandler(ListTools.self) { _ in
        ListTools.Result(tools: registry.tools.map(\.listing))
    }
    await server.withMethodHandler(CallTool.self) { params in
        try await dispatchToolCall(registry, params)
    }
}

/// Required scopes of every tool registered on server, by tool name.
public func toolScopes(_ server: Server) -> [String: [String]] {
    var scopes: [String: [String]] = [:]
    for tool in registry(for: server).tools {
        scopes[tool.name] = tool.requiredScopes
    }
    return scopes
}

/// Checks scopes, validates, decodes and runs one tool call, then validates its output.
func dispatchToolCall(_ registry: ServerRegistry, _ params: CallTool.Parameters) async throws -> CallTool.Result {
    guard let tool = registry.tool(named: params.name) else {
        throw MCPError.invalidParams("unknown tool '\(params.name)'")
    }
    let token = registry.accessToken
    // Defence in depth behind the HTTP scope check; stdio has no token.
    if let denied = toolGuardError(requiredScopes: tool.requiredScopes, token: token) {
        return CallTool.Result(content: [.text(text: denied, annotations: nil, _meta: nil)], isError: true)
    }
    let arguments = Value.object(params.arguments ?? [:])
    if let violation = tool.inputValidator.validate(arguments) {
        throw invalidParams(tool.name, violation)
    }
    let runResult: ToolRunResult
    do {
        runResult = try await tool.run(ToolContext(accessToken: token), try jsonData(arguments))
    } catch let error as ToolInputError {
        throw invalidParams(tool.name, error.message)
    } catch let error as ToolOutputError {
        throw MCPError.internalError("mcpruntime: marshal output for tool '\(tool.name)': \(error.message)")
    } catch {
        return CallTool.Result(content: [.text(text: errorMessage(error), annotations: nil, _meta: nil)], isError: true)
    }
    if let mediaError = runResult.toolError {
        return CallTool.Result(content: [.text(text: mediaError, annotations: nil, _meta: nil)], isError: true)
    }
    let structured = runResult.structured
    guard case .object = structured else {
        throw MCPError.internalError("mcpruntime: marshal output for tool '\(tool.name)': generated output must be a JSON object")
    }
    if let violation = tool.outputValidator.validate(structured) {
        throw MCPError.internalError("mcpruntime: validate output for tool '\(tool.name)': \(violation)")
    }
    var content: [Tool.Content] = [.text(text: try jsonString(structured), annotations: nil, _meta: nil)]
    content.append(contentsOf: runResult.media)
    return CallTool.Result(
        content: content,
        structuredContent: Optional(structured)
    )
}

private func invalidParams(_ tool: String, _ reason: String) -> MCPError {
    MCPError.invalidParams("invalid arguments for tool '\(tool)': \(reason)")
}

/// Joins a namespace and a method name into an MCP tool name without dots.
public func toolName(_ namespace: String?, _ name: String, defaultNamespace: String) -> String {
    let resolvedNamespace = normalizeToolSegment(namespace ?? defaultNamespace)
    let resolvedName = normalizeToolSegment(name)
    if resolvedNamespace.isEmpty {
        return resolvedName
    }
    if resolvedName.isEmpty {
        return resolvedNamespace
    }
    return "\(resolvedNamespace)_\(resolvedName)"
}

public func normalizeToolSegment(_ segment: String?) -> String {
    guard let segment else { return "" }
    return segment.trimmingCharacters(in: .whitespacesAndNewlines)
        .replacingOccurrences(of: ".", with: "_")
        .split(separator: "_", omittingEmptySubsequences: true)
        .joined(separator: "_")
}
