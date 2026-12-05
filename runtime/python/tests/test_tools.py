import asyncio
import base64
import json
import unittest

import mcp.server.lowlevel
import mcp.shared.exceptions
import mcp.types
from google.protobuf import descriptor_pb2, descriptor_pool, message_factory, struct_pb2

import protoc_gen_mcp_runtime as runtime


def _build_media_response_class():
    pool = descriptor_pool.DescriptorPool()
    file_proto = descriptor_pb2.FileDescriptorProto(name="media_test.proto", package="mediatest.v1", syntax="proto3")
    msg = file_proto.message_type.add(name="MediaResponse")
    f1 = msg.field.add(name="record_id", number=1, label=descriptor_pb2.FieldDescriptorProto.LABEL_OPTIONAL, type=descriptor_pb2.FieldDescriptorProto.TYPE_STRING)
    f1.json_name = "recordId"
    f2 = msg.field.add(name="image", number=2, label=descriptor_pb2.FieldDescriptorProto.LABEL_OPTIONAL, type=descriptor_pb2.FieldDescriptorProto.TYPE_BYTES)
    f2.json_name = "image"
    f3 = msg.field.add(name="mime_type", number=3, label=descriptor_pb2.FieldDescriptorProto.LABEL_OPTIONAL, type=descriptor_pb2.FieldDescriptorProto.TYPE_STRING)
    f3.json_name = "mimeType"
    f4 = msg.field.add(name="audio", number=4, label=descriptor_pb2.FieldDescriptorProto.LABEL_OPTIONAL, type=descriptor_pb2.FieldDescriptorProto.TYPE_BYTES)
    f4.json_name = "audio"
    f5 = msg.field.add(name="thumbs", number=5, label=descriptor_pb2.FieldDescriptorProto.LABEL_REPEATED, type=descriptor_pb2.FieldDescriptorProto.TYPE_BYTES)
    f5.json_name = "thumbs"
    pool.Add(file_proto)
    return message_factory.GetMessageClass(pool.FindMessageTypeByName("mediatest.v1.MediaResponse"))


_MEDIA_RESPONSE_CLS = _build_media_response_class()

_OBJECT_SCHEMA = json.dumps({"type": "object"})


def _tool(name, handler, output_schema=_OBJECT_SCHEMA):
    return runtime.RegisteredTool(
        name=name,
        title=name,
        description="",
        input_schema_json=_OBJECT_SCHEMA,
        output_schema_json=output_schema,
        request_type=struct_pb2.Struct,
        response_type=struct_pb2.Struct,
        from_pb=runtime.identity,
        to_pb=runtime.identity,
        handler=handler,
        annotations=None,
        icons=None,
    )


def _echo(_ctx, request):
    return request


def _list(server):
    return asyncio.run(server.request_handlers[mcp.types.ListToolsRequest](mcp.types.ListToolsRequest()))


class ToolRegistryTest(unittest.TestCase):
    def test_names_are_unique_per_server_across_modules(self):
        server = mcp.server.lowlevel.Server("tools")
        runtime.install_tool_registry(server).add_tool(_tool("a_echo", _echo))
        with self.assertRaisesRegex(ValueError, "duplicate tool registration: a_echo"):
            runtime.install_tool_registry(server).add_tool(_tool("a_echo", _echo))
        other = mcp.server.lowlevel.Server("other")
        runtime.install_tool_registry(other).add_tool(_tool("a_echo", _echo))

    def test_composes_with_existing_low_level_handlers(self):
        server = mcp.server.lowlevel.Server("tools")

        @server.list_tools()
        async def _list_tools():
            return [mcp.types.Tool(name="manual", inputSchema={"type": "object"})]

        runtime.install_tool_registry(server).add_tool(_tool("generated", _echo))
        names = [tool.name for tool in _list(server).root.tools]
        self.assertEqual(names, ["manual", "generated"])

    def test_merged_duplicate_with_existing_handler_fails(self):
        server = mcp.server.lowlevel.Server("tools")

        @server.list_tools()
        async def _list_tools():
            return [mcp.types.Tool(name="clash", inputSchema={"type": "object"})]

        runtime.install_tool_registry(server).add_tool(_tool("clash", _echo))
        with self.assertRaisesRegex(ValueError, "duplicate tool registration: clash"):
            _list(server)

    def test_dispatch_validates_and_wraps_output(self):
        server = mcp.server.lowlevel.Server("tools")
        registry = runtime.install_tool_registry(server)
        registry.add_tool(_tool("echo", _echo))
        registry.add_tool(_tool("strict", _echo, output_schema=json.dumps({"type": "object", "required": ["id"]})))
        registry.add_tool(_tool("boom", lambda _ctx, _req: (_ for _ in ()).throw(RuntimeError("business failure"))))

        result = asyncio.run(runtime.dispatch_call(registry, "echo", {"a": 1}, None))
        self.assertEqual(result.structuredContent, {"a": 1})
        self.assertEqual(json.loads(result.content[0].text), {"a": 1})

        with self.assertRaisesRegex(RuntimeError, "mcpruntime: validate output for tool 'strict'"):
            asyncio.run(runtime.dispatch_call(registry, "strict", {}, None))

        failed = asyncio.run(runtime.dispatch_call(registry, "boom", {}, None))
        self.assertTrue(failed.isError)
        self.assertEqual(failed.content[0].text, "business failure")

        with self.assertRaises(mcp.shared.exceptions.McpError) as unknown:
            asyncio.run(runtime.dispatch_call(registry, "missing", {}, None))
        self.assertEqual(unknown.exception.error.code, mcp.types.INVALID_PARAMS)

    def test_tool_names_normalize_namespaces(self):
        self.assertEqual(runtime.tool_name("raw.pb", "Create"), "raw_pb_Create")
        self.assertEqual(runtime.tool_name("", "Create"), "Create")
        self.assertEqual(runtime.normalize_namespace(None, "default.ns"), "default_ns")


    def test_media_fields_extract_and_strip_output(self):
        schema = json.dumps(
            {
                "type": "object",
                "properties": {
                    "recordId": {"type": "string"},
                    "mimeType": {"type": "string"},
                },
                "required": ["recordId", "mimeType"],
                "additionalProperties": False,
            }
        )
        media_fields = (
            runtime.MediaField(proto_name="image", json_name="image", kind="image", mime_type_field="mime_type"),
            runtime.MediaField(proto_name="audio", json_name="audio", kind="audio", mime_type="audio/wav"),
            runtime.MediaField(proto_name="thumbs", json_name="thumbs", kind="image", mime_type="image/png"),
        )

        def _make_tool(name, handler):
            return runtime.RegisteredTool(
                name=name,
                title=name,
                description="",
                input_schema_json=_OBJECT_SCHEMA,
                output_schema_json=schema,
                request_type=struct_pb2.Struct,
                response_type=_MEDIA_RESPONSE_CLS,
                from_pb=runtime.identity,
                to_pb=runtime.identity,
                handler=handler,
                annotations=None,
                icons=None,
                media_fields=media_fields,
            )

        server = mcp.server.lowlevel.Server("media")
        registry = runtime.install_tool_registry(server)
        registry.add_tool(
            _make_tool(
                "full",
                lambda _c, _r: _MEDIA_RESPONSE_CLS(
                    record_id="r-1",
                    image=b"\x89PNG",
                    mime_type="image/jpeg",
                    audio=b"RIFF",
                    thumbs=[b"t1", b"", b"t2"],
                ),
            )
        )
        registry.add_tool(
            _make_tool(
                "empty_bytes",
                lambda _c, _r: _MEDIA_RESPONSE_CLS(record_id="r-2", mime_type=""),
            )
        )
        registry.add_tool(
            _make_tool(
                "missing_mime",
                lambda _c, _r: _MEDIA_RESPONSE_CLS(record_id="r-3", image=b"abc", mime_type=""),
            )
        )

        res = asyncio.run(runtime.dispatch_call(registry, "full", {}, None))
        self.assertFalse(res.isError)
        self.assertEqual(res.structuredContent, {"recordId": "r-1", "mimeType": "image/jpeg"})
        self.assertEqual(json.loads(res.content[0].text), {"recordId": "r-1", "mimeType": "image/jpeg"})
        self.assertEqual(len(res.content), 5)
        self.assertEqual(res.content[1].type, "image")
        self.assertEqual(res.content[1].mimeType, "image/jpeg")
        self.assertEqual(base64.b64decode(res.content[1].data), b"\x89PNG")
        self.assertEqual(res.content[2].type, "audio")
        self.assertEqual(res.content[2].mimeType, "audio/wav")
        self.assertEqual(base64.b64decode(res.content[2].data), b"RIFF")
        self.assertEqual(res.content[3].type, "image")
        self.assertEqual(res.content[3].mimeType, "image/png")
        self.assertEqual(base64.b64decode(res.content[3].data), b"t1")
        self.assertEqual(base64.b64decode(res.content[4].data), b"t2")

        empty = asyncio.run(runtime.dispatch_call(registry, "empty_bytes", {}, None))
        self.assertFalse(empty.isError)
        self.assertEqual(len(empty.content), 1)
        self.assertEqual(empty.structuredContent, {"recordId": "r-2", "mimeType": ""})

        bad_mime = asyncio.run(runtime.dispatch_call(registry, "missing_mime", {}, None))
        self.assertTrue(bad_mime.isError)
        self.assertIn("mime_type", bad_mime.content[0].text)


class GencodeVersionTest(unittest.TestCase):
    def test_mismatch_fails_import(self):
        runtime.check_gencode_version(runtime.MIN_GENCODE_VERSION)
        runtime.check_gencode_version(runtime.GENCODE_VERSION)
        with self.assertRaisesRegex(ImportError, "regenerate the code"):
            runtime.check_gencode_version(runtime.MIN_GENCODE_VERSION - 1)
        with self.assertRaisesRegex(ImportError, "regenerate the code"):
            runtime.check_gencode_version(runtime.GENCODE_VERSION + 1)


if __name__ == "__main__":
    unittest.main()
