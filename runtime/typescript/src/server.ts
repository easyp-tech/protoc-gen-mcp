import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import type { ServerOptions } from "@modelcontextprotocol/sdk/server/index.js";
import type { Implementation, ServerCapabilities } from "@modelcontextprotocol/sdk/types.js";

export const APP_EXTENSION_ID = "io.modelcontextprotocol/ui";
export const APP_HTML_MIME_TYPE = "text/html;profile=mcp-app";

/** Additional options accepted by newConfiguredServer and generated server factories. */
export type ConfiguredServerOptions = ServerOptions & {
  title?: string;
};

/**
 * Mirrors mcpruntime.NewConfiguredServer: a server with the proto-declared
 * implementation info (including optional title), instructions, and, when Apps
 * is enabled, the MCP Apps extension.
 * Generated registrations add the tools, prompts and resources capabilities.
 */
export function newConfiguredServer(
  name: string,
  version: string,
  apps: boolean,
  options?: ConfiguredServerOptions,
): Server {
  if (name === "") {
    throw new Error("mcpruntime: configured server needs a name");
  }
  const { title, capabilities: extraCapabilities, ...restOptions } = options ?? {};
  const implementation: Implementation = {
    name,
    version: version || "v0.0.1",
  };
  if (title !== undefined && title !== "") {
    implementation.title = title;
  }

  let capabilities: ServerCapabilities = extraCapabilities ? { ...extraCapabilities } : {};
  if (apps) {
    const existingExtensions =
      (capabilities as { extensions?: Record<string, unknown> }).extensions ?? {};
    capabilities = {
      ...capabilities,
      extensions: {
        ...existingExtensions,
        [APP_EXTENSION_ID]: { mimeTypes: [APP_HTML_MIME_TYPE] },
      },
    } as ServerCapabilities;
  }

  return new Server(implementation, {
    ...restOptions,
    capabilities,
  });
}
