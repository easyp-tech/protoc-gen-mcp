package tech.easyp.mcp.runtime.kotlin

import com.google.protobuf.ByteString
import com.google.protobuf.DescriptorProtos
import com.google.protobuf.Descriptors
import com.google.protobuf.DynamicMessage
import com.google.protobuf.Struct
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import io.ktor.server.testing.testApplication
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

class McpHttpTest {
    private fun scopedServer() = newConfiguredServer("kotlin-http-test", "v1.0.0", apps = false).also { server ->
        installMcpHandlers(server).addTool(
            RegisteredTool(
                name = "secure",
                title = "secure",
                description = null,
                inputSchemaJson = """{"type":"object"}""",
                outputSchemaJson = """{"type":"object"}""",
                requestBuilder = { Struct.newBuilder() },
                handler = { _, request -> request },
                annotations = null,
                icons = emptyList(),
                execution = null,
                requiredScopes = listOf("reports:write"),
            ),
        )
    }

    @Test
    fun openEndpointDeniesScopedToolsWithoutAToken() = testApplication {
        application { installMcpHttp(null, null) { scopedServer() } }
        val response = client.post("/mcp") {
            contentType(ContentType.Application.Json)
            header(HttpHeaders.Accept, "application/json, text/event-stream")
            setBody("""{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"secure","arguments":{}}}""")
        }
        val body = response.bodyAsText()
        assertEquals(HttpStatusCode.OK, response.status, body)
        val result = Json.parseToJsonElement(body).jsonObject["result"]!!.jsonObject
        assertTrue(result["isError"]!!.jsonPrimitive.boolean)
        assertEquals(
            "permission denied: an authenticated token is required",
            result["content"]!!.jsonArray[0].jsonObject["text"]!!.jsonPrimitive.content,
        )
        assertEquals(HttpStatusCode.NotFound, client.post("/other").status)
    }

    @Test
    fun crossOriginPostsAreRejected() = testApplication {
        application { installMcpHttp(null, null) { scopedServer() } }
        val response = client.post("/mcp") {
            contentType(ContentType.Application.Json)
            header(HttpHeaders.Origin, "https://evil.example.com")
            setBody("{}")
        }
        assertEquals(HttpStatusCode.Forbidden, response.status)
    }

    @Test
    fun gencodeVersionRangeIsEnforced() {
        checkGencodeVersion(MIN_GENCODE_VERSION)
        checkGencodeVersion(GENCODE_VERSION)
        assertFailsWith<IllegalStateException> { checkGencodeVersion(MIN_GENCODE_VERSION - 1) }
        assertFailsWith<IllegalStateException> { checkGencodeVersion(GENCODE_VERSION + 1) }
    }

    private fun mediaResponseDescriptor(): Descriptors.Descriptor {
        val fileProto = DescriptorProtos.FileDescriptorProto.newBuilder()
            .setName("media_test.proto")
            .setPackage("mediatest.v1")
            .setSyntax("proto3")
            .addMessageType(
                DescriptorProtos.DescriptorProto.newBuilder()
                    .setName("MediaResponse")
                    .addField(
                        DescriptorProtos.FieldDescriptorProto.newBuilder()
                            .setName("record_id").setJsonName("recordId").setNumber(1)
                            .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                            .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_STRING),
                    )
                    .addField(
                        DescriptorProtos.FieldDescriptorProto.newBuilder()
                            .setName("image").setJsonName("image").setNumber(2)
                            .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                            .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_BYTES),
                    )
                    .addField(
                        DescriptorProtos.FieldDescriptorProto.newBuilder()
                            .setName("mime_type").setJsonName("mimeType").setNumber(3)
                            .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                            .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_STRING),
                    )
                    .addField(
                        DescriptorProtos.FieldDescriptorProto.newBuilder()
                            .setName("audio").setJsonName("audio").setNumber(4)
                            .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                            .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_BYTES),
                    )
                    .addField(
                        DescriptorProtos.FieldDescriptorProto.newBuilder()
                            .setName("thumbs").setJsonName("thumbs").setNumber(5)
                            .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_REPEATED)
                            .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_BYTES),
                    ),
            )
            .build()
        return Descriptors.FileDescriptor.buildFrom(fileProto, emptyArray())
            .findMessageTypeByName("MediaResponse")
    }

    @Test
    fun mediaFieldsTitleAndInstructionsWorkOverHttp() = testApplication {
        val desc = mediaResponseDescriptor()
        val outputSchema = """{"type":"object","properties":{"recordId":{"type":"string"},"mimeType":{"type":"string"}},"required":["recordId","mimeType"],"additionalProperties":false}"""
        val mediaFields = listOf(
            MediaField(protoName = "image", jsonName = "image", kind = "image", mimeTypeField = "mime_type"),
            MediaField(protoName = "audio", jsonName = "audio", kind = "audio", mimeType = "audio/wav"),
            MediaField(protoName = "thumbs", jsonName = "thumbs", kind = "image", mimeType = "image/png"),
        )
        val imgBytes = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47)
        val audioBytes = byteArrayOf(0x52, 0x49, 0x46, 0x46)

        fun buildMediaServer() = newConfiguredServer(
            name = "media-kotlin",
            version = "v1.2.0",
            apps = false,
            title = "Media Kotlin Server",
            instructions = "Inspect scans carefully.",
        ).also { server ->
            val registry = installMcpHandlers(server)
            registry.addTool(
                RegisteredTool(
                    name = "full",
                    title = "full",
                    description = null,
                    inputSchemaJson = """{"type":"object"}""",
                    outputSchemaJson = outputSchema,
                    requestBuilder = { Struct.newBuilder() },
                    handler = { _, _ ->
                        DynamicMessage.newBuilder(desc)
                            .setField(desc.findFieldByName("record_id"), "r-1")
                            .setField(desc.findFieldByName("image"), ByteString.copyFrom(imgBytes))
                            .setField(desc.findFieldByName("mime_type"), "image/jpeg")
                            .setField(desc.findFieldByName("audio"), ByteString.copyFrom(audioBytes))
                            .addRepeatedField(desc.findFieldByName("thumbs"), ByteString.copyFrom(byteArrayOf(1, 2)))
                            .addRepeatedField(desc.findFieldByName("thumbs"), ByteString.EMPTY)
                            .addRepeatedField(desc.findFieldByName("thumbs"), ByteString.copyFrom(byteArrayOf(3, 4)))
                            .build()
                    },
                    annotations = null,
                    icons = emptyList(),
                    execution = null,
                    mediaFields = mediaFields,
                ),
            )
            registry.addTool(
                RegisteredTool(
                    name = "empty_bytes",
                    title = "empty_bytes",
                    description = null,
                    inputSchemaJson = """{"type":"object"}""",
                    outputSchemaJson = outputSchema,
                    requestBuilder = { Struct.newBuilder() },
                    handler = { _, _ ->
                        DynamicMessage.newBuilder(desc)
                            .setField(desc.findFieldByName("record_id"), "r-2")
                            .build()
                    },
                    annotations = null,
                    icons = emptyList(),
                    execution = null,
                    mediaFields = mediaFields,
                ),
            )
            registry.addTool(
                RegisteredTool(
                    name = "missing_mime",
                    title = "missing_mime",
                    description = null,
                    inputSchemaJson = """{"type":"object"}""",
                    outputSchemaJson = outputSchema,
                    requestBuilder = { Struct.newBuilder() },
                    handler = { _, _ ->
                        DynamicMessage.newBuilder(desc)
                            .setField(desc.findFieldByName("record_id"), "r-3")
                            .setField(desc.findFieldByName("image"), ByteString.copyFrom(byteArrayOf(1, 2, 3)))
                            .build()
                    },
                    annotations = null,
                    icons = emptyList(),
                    execution = null,
                    mediaFields = mediaFields,
                ),
            )
        }

        application { installMcpHttp(null, null) { buildMediaServer() } }

        suspend fun postRpc(body: String) = client.post("/mcp") {
            contentType(ContentType.Application.Json)
            header(HttpHeaders.Accept, "application/json, text/event-stream")
            setBody(body)
        }.let { resp ->
            val text = resp.bodyAsText()
            assertEquals(HttpStatusCode.OK, resp.status, text)
            Json.parseToJsonElement(text).jsonObject["result"]!!.jsonObject
        }

        val init = postRpc("""{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}""")
        assertEquals("Media Kotlin Server", init["serverInfo"]!!.jsonObject["title"]!!.jsonPrimitive.content)
        assertEquals("Inspect scans carefully.", init["instructions"]!!.jsonPrimitive.content)

        val full = postRpc("""{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"full","arguments":{}}}""")
        val structured = full["structuredContent"]!!.jsonObject
        assertEquals("r-1", structured["recordId"]!!.jsonPrimitive.content)
        assertEquals("image/jpeg", structured["mimeType"]!!.jsonPrimitive.content)
        assertEquals(setOf("recordId", "mimeType"), structured.keys)
        val content = full["content"]!!.jsonArray
        assertEquals(5, content.size)
        assertEquals("text", content[0].jsonObject["type"]!!.jsonPrimitive.content)
        assertEquals("image", content[1].jsonObject["type"]!!.jsonPrimitive.content)
        assertEquals("image/jpeg", content[1].jsonObject["mimeType"]!!.jsonPrimitive.content)
        assertEquals(Base64.getEncoder().encodeToString(imgBytes), content[1].jsonObject["data"]!!.jsonPrimitive.content)
        assertEquals("audio", content[2].jsonObject["type"]!!.jsonPrimitive.content)
        assertEquals("audio/wav", content[2].jsonObject["mimeType"]!!.jsonPrimitive.content)
        assertEquals("image", content[3].jsonObject["type"]!!.jsonPrimitive.content)
        assertEquals("image/png", content[3].jsonObject["mimeType"]!!.jsonPrimitive.content)
        assertEquals(Base64.getEncoder().encodeToString(byteArrayOf(1, 2)), content[3].jsonObject["data"]!!.jsonPrimitive.content)
        assertEquals(Base64.getEncoder().encodeToString(byteArrayOf(3, 4)), content[4].jsonObject["data"]!!.jsonPrimitive.content)

        val empty = postRpc("""{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"empty_bytes","arguments":{}}}""")
        assertEquals(1, empty["content"]!!.jsonArray.size)
        assertEquals("r-2", empty["structuredContent"]!!.jsonObject["recordId"]!!.jsonPrimitive.content)

        val badMime = postRpc("""{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"missing_mime","arguments":{}}}""")
        assertTrue(badMime["isError"]!!.jsonPrimitive.boolean)
        assertTrue(badMime["content"]!!.jsonArray[0].jsonObject["text"]!!.jsonPrimitive.content.contains("mime_type"))
    }
}
