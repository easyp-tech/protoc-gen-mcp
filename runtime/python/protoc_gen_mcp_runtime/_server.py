"""Configured low-level servers built by generated server factories."""

from __future__ import annotations

from typing import Any

import mcp.server.lowlevel
import mcp.types

APP_EXTENSION_ID = "io.modelcontextprotocol/ui"
APP_HTML_MIME_TYPE = "text/html;profile=mcp-app"


class _TitleInjectingWriteStream:
    """Injects serverInfo.title into InitializeResult responses when the SDK omits it."""

    def __init__(self, inner: Any, title: str) -> None:
        self._inner = inner
        self._title = title

    def _patch(self, item: Any) -> Any:
        message = getattr(item, "message", None)
        root = getattr(message, "root", None)
        if isinstance(root, mcp.types.JSONRPCResponse) and isinstance(root.result, dict):
            result = root.result
            server_info = result.get("serverInfo")
            if "protocolVersion" in result and isinstance(server_info, dict) and not server_info.get("title"):
                server_info["title"] = self._title
        return item

    async def send(self, item: Any) -> None:
        await self._inner.send(self._patch(item))

    def send_nowait(self, item: Any) -> None:
        self._inner.send_nowait(self._patch(item))

    async def aclose(self) -> None:
        await self._inner.aclose()

    def close(self) -> None:
        self._inner.close()

    async def __aenter__(self) -> _TitleInjectingWriteStream:
        await self._inner.__aenter__()
        return self

    async def __aexit__(self, exc_type: Any, exc: Any, tb: Any) -> Any:
        return await self._inner.__aexit__(exc_type, exc, tb)

    def __getattr__(self, name: str) -> Any:
        return getattr(self._inner, name)


class ConfiguredServer(mcp.server.lowlevel.Server):
    """A low-level server that supports MCP Apps, display title, and instructions.

    The SDK infers tools, prompts and resources capabilities from registered
    handlers; this subclass adds ``capabilities.extensions`` when MCP Apps is
    enabled and ensures ``serverInfo.title`` is included during initialization.
    """

    def __init__(
        self,
        name: str,
        version: str,
        *,
        apps: bool,
        title: str = "",
        instructions: str = "",
    ) -> None:
        super().__init__(name, version=version, instructions=instructions or None)
        self.apps = apps
        self.title = title

    def get_capabilities(self, notification_options: Any, experimental_capabilities: dict[str, dict[str, Any]]) -> Any:
        capabilities = super().get_capabilities(notification_options, experimental_capabilities)
        if not self.apps:
            return capabilities
        extensions = dict(getattr(capabilities, "extensions", None) or {})
        extensions[APP_EXTENSION_ID] = {"mimeTypes": [APP_HTML_MIME_TYPE]}
        return capabilities.model_copy(update={"extensions": extensions})

    async def run(
        self,
        read_stream: Any,
        write_stream: Any,
        initialization_options: Any,
        raise_exceptions: bool = False,
        stateless: bool = False,
    ) -> None:
        if self.title:
            write_stream = _TitleInjectingWriteStream(write_stream, self.title)
        await super().run(
            read_stream,
            write_stream,
            initialization_options,
            raise_exceptions=raise_exceptions,
            stateless=stateless,
        )


def new_configured_server(
    name: str,
    version: str,
    *,
    apps: bool,
    title: str = "",
    instructions: str = "",
) -> ConfiguredServer:
    """Mirrors mcpruntime.NewConfiguredServer for generated factories."""
    if not name:
        raise ValueError("mcpruntime: configured server needs a name")
    return ConfiguredServer(
        name,
        version or "v0.0.1",
        apps=apps,
        title=title,
        instructions=instructions,
    )
