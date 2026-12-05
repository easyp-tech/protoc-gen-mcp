import asyncio
import unittest

import mcp.server.lowlevel
import mcp.shared.message
import mcp.types

import protoc_gen_mcp_runtime as runtime
from protoc_gen_mcp_runtime._server import _TitleInjectingWriteStream


class _CaptureStream:
    def __init__(self) -> None:
        self.items: list = []

    async def send(self, item) -> None:
        self.items.append(item)

    def send_nowait(self, item) -> None:
        self.items.append(item)


class ConfiguredServerTest(unittest.TestCase):
    def _capabilities(self, server):
        options = server.create_initialization_options()
        return options.capabilities.model_dump(by_alias=True, exclude_none=True, mode="json")

    def test_apps_adds_the_extension(self):
        server = runtime.new_configured_server("demo", "v1.2.3", apps=True)
        self.assertEqual(server.name, "demo")
        self.assertEqual(server.version, "v1.2.3")
        self.assertEqual(
            self._capabilities(server)["extensions"],
            {runtime.APP_EXTENSION_ID: {"mimeTypes": [runtime.APP_HTML_MIME_TYPE]}},
        )

    def test_without_apps_capabilities_stay_sdk_defaults(self):
        server = runtime.new_configured_server("demo", "", apps=False)
        self.assertEqual(server.version, "v0.0.1")
        self.assertNotIn("extensions", self._capabilities(server))
        self.assertEqual(
            self._capabilities(server),
            mcp.server.lowlevel.Server("plain").create_initialization_options().capabilities.model_dump(
                by_alias=True, exclude_none=True, mode="json"
            ),
        )

    def test_title_and_instructions_are_configured(self):
        server = runtime.new_configured_server(
            "demo",
            "v1.2.0",
            apps=False,
            title="Demo Server Title",
            instructions="Read scans before answering.",
        )
        self.assertEqual(server.title, "Demo Server Title")
        self.assertEqual(server.instructions, "Read scans before answering.")
        self.assertEqual(server.create_initialization_options().instructions, "Read scans before answering.")

        capture = _CaptureStream()
        wrapped = _TitleInjectingWriteStream(capture, "Demo Server Title")
        init_msg = mcp.shared.message.SessionMessage(
            message=mcp.types.JSONRPCMessage(
                mcp.types.JSONRPCResponse(
                    jsonrpc="2.0",
                    id=1,
                    result={
                        "protocolVersion": "2025-06-18",
                        "capabilities": {},
                        "serverInfo": {"name": "demo", "version": "v1.2.0"},
                        "instructions": "Read scans before answering.",
                    },
                )
            )
        )
        other_msg = mcp.shared.message.SessionMessage(
            message=mcp.types.JSONRPCMessage(
                mcp.types.JSONRPCResponse(jsonrpc="2.0", id=2, result={"tools": []})
            )
        )
        asyncio.run(wrapped.send(init_msg))
        asyncio.run(wrapped.send(other_msg))
        self.assertEqual(capture.items[0].message.root.result["serverInfo"]["title"], "Demo Server Title")
        self.assertEqual(capture.items[1].message.root.result, {"tools": []})

    def test_name_is_required(self):
        with self.assertRaisesRegex(ValueError, "needs a name"):
            runtime.new_configured_server("", "v1", apps=False)


if __name__ == "__main__":
    unittest.main()
