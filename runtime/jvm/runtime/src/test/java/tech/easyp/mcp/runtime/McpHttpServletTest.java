package tech.easyp.mcp.runtime;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.google.protobuf.ByteString;
import com.google.protobuf.DescriptorProtos;
import com.google.protobuf.Descriptors;
import com.google.protobuf.DynamicMessage;
import com.google.protobuf.Struct;
import com.google.protobuf.Value;
import io.modelcontextprotocol.json.McpJsonDefaults;
import io.modelcontextprotocol.json.TypeRef;
import jakarta.servlet.http.HttpServlet;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Instant;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import org.eclipse.jetty.ee10.servlet.ServletContextHandler;
import org.eclipse.jetty.ee10.servlet.ServletHolder;
import org.eclipse.jetty.server.Server;
import org.eclipse.jetty.server.ServerConnector;
import org.junit.jupiter.api.Test;
import tech.easyp.mcp.runtime.oauth.AccessToken;
import tech.easyp.mcp.runtime.oauth.OAuthResourceServer;

class McpHttpServletTest {
  private static final HttpClient CLIENT = HttpClient.newHttpClient();

  private static McpHttpServer server(boolean apps) {
    McpHttpServer server = new McpHttpServer();
    McpRuntime.ServerToolRegistry registry = McpRuntime.registryFor(server);
    registry.configureServer("servlet-test", "v1.2.3", apps);
    registry.registerTool(new McpRuntime.RegisteredTool(
        "whoami", "whoami", "", "{\"type\":\"object\"}", "{\"type\":\"object\"}",
        Struct::newBuilder, Struct::newBuilder,
        (exchange, request) -> {
          AccessToken token = McpRuntime.currentAccessToken();
          return Struct.newBuilder()
              .putFields("token", Value.newBuilder().setStringValue(token == null ? "" : token.token()).build())
              .build();
        },
        null, null, null, null, List.of("reports:write")));
    McpRuntime.installSessionFactory(server, registry);
    return server;
  }

  private static Server start(HttpServlet servlet) throws Exception {
    Server jetty = new Server();
    ServerConnector connector = new ServerConnector(jetty);
    connector.setHost("127.0.0.1");
    connector.setPort(0);
    jetty.addConnector(connector);
    ServletContextHandler context = new ServletContextHandler();
    context.addServlet(new ServletHolder(servlet), "/*");
    jetty.setHandler(context);
    jetty.start();
    return jetty;
  }

  private static String base(Server jetty) {
    return "http://127.0.0.1:" + ((ServerConnector) jetty.getConnectors()[0]).getLocalPort();
  }

  private static HttpResponse<String> post(Server jetty, String token, String body) throws Exception {
    HttpRequest.Builder request = HttpRequest.newBuilder(URI.create(base(jetty) + "/mcp"))
        .header("Content-Type", "application/json")
        .header("Accept", "application/json, text/event-stream")
        .POST(HttpRequest.BodyPublishers.ofString(body));
    if (token != null) {
      request.header("Authorization", "Bearer " + token);
    }
    return CLIENT.send(request.build(), HttpResponse.BodyHandlers.ofString());
  }

  private static Map<String, Object> result(HttpResponse<String> response) throws Exception {
    assertEquals(200, response.statusCode(), response.body());
    Map<String, Object> envelope = McpJsonDefaults.getMapper().readValue(response.body(), new TypeRef<Map<String, Object>>() {
    });
    @SuppressWarnings("unchecked")
    Map<String, Object> result = (Map<String, Object>) envelope.get("result");
    return result;
  }

  private static final String INITIALIZE = "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":"
      + "{\"protocolVersion\":\"2099-01-01\",\"capabilities\":{},\"clientInfo\":{\"name\":\"t\",\"version\":\"0\"}}}";
  private static final String CALL = "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"whoami\",\"arguments\":{}}}";

  @Test
  void protectedServerAdvertisesAppsAndPassesTheToken() throws Exception {
    OAuthResourceServer oauth = new OAuthResourceServer(
        "https://mcp.example.com/mcp", List.of("https://auth.example.com"), List.of(), "", "", "", "");
    HttpServlet servlet = McpHttpServlet.protect(server(true), oauth,
        token -> AccessToken.of(token, List.of("reports:write"), Instant.now().plusSeconds(60)));
    Server jetty = start(servlet);
    try {
      Map<String, Object> initialize = result(post(jetty, "writer", INITIALIZE));
      assertEquals("2025-11-25", initialize.get("protocolVersion"));
      assertEquals(Map.of("name", "servlet-test", "title", "servlet-test", "version", "v1.2.3"), initialize.get("serverInfo"));
      @SuppressWarnings("unchecked")
      Map<String, Object> capabilities = (Map<String, Object>) initialize.get("capabilities");
      assertEquals(Map.of(McpRuntime.APP_EXTENSION_ID, Map.of("mimeTypes", List.of(McpRuntime.APP_HTML_MIME_TYPE))), capabilities.get("extensions"));
      assertTrue(capabilities.containsKey("tools"));

      Map<String, Object> call = result(post(jetty, "writer", CALL));
      assertEquals(Map.of("token", "writer"), call.get("structuredContent"));

      HttpResponse<String> expired = post(jetty, null, CALL);
      assertEquals(401, expired.statusCode());
    }
    finally {
      jetty.stop();
    }
  }

  @Test
  void openServerStillDeniesScopedToolsWithoutAToken() throws Exception {
    Server jetty = start(McpHttpServlet.open(server(false)));
    try {
      Map<String, Object> call = result(post(jetty, null, CALL));
      assertEquals(Boolean.TRUE, call.get("isError"));
      assertEquals(List.of(Map.of("type", "text", "text", "permission denied: an authenticated token is required")), call.get("content"));

      HttpResponse<String> metadata = CLIENT.send(
          HttpRequest.newBuilder(URI.create(base(jetty) + OAuthResourceServer.METADATA_PATH)).build(),
          HttpResponse.BodyHandlers.ofString());
      assertEquals(404, metadata.statusCode());
      HttpResponse<String> unknownMethod = post(jetty, null, "{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"nope\"}");
      assertTrue(unknownMethod.body().contains("-32601"), unknownMethod.body());
    }
    finally {
      jetty.stop();
    }
  }

  private static Descriptors.Descriptor mediaResponseDescriptor() throws Exception {
    DescriptorProtos.FileDescriptorProto fileProto = DescriptorProtos.FileDescriptorProto.newBuilder()
        .setName("media_test.proto")
        .setPackage("mediatest.v1")
        .setSyntax("proto3")
        .addMessageType(DescriptorProtos.DescriptorProto.newBuilder()
            .setName("MediaResponse")
            .addField(DescriptorProtos.FieldDescriptorProto.newBuilder()
                .setName("record_id").setJsonName("recordId").setNumber(1)
                .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_STRING))
            .addField(DescriptorProtos.FieldDescriptorProto.newBuilder()
                .setName("image").setJsonName("image").setNumber(2)
                .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_BYTES))
            .addField(DescriptorProtos.FieldDescriptorProto.newBuilder()
                .setName("mime_type").setJsonName("mimeType").setNumber(3)
                .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_STRING))
            .addField(DescriptorProtos.FieldDescriptorProto.newBuilder()
                .setName("audio").setJsonName("audio").setNumber(4)
                .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_OPTIONAL)
                .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_BYTES))
            .addField(DescriptorProtos.FieldDescriptorProto.newBuilder()
                .setName("thumbs").setJsonName("thumbs").setNumber(5)
                .setLabel(DescriptorProtos.FieldDescriptorProto.Label.LABEL_REPEATED)
                .setType(DescriptorProtos.FieldDescriptorProto.Type.TYPE_BYTES)))
        .build();
    return Descriptors.FileDescriptor.buildFrom(fileProto, new Descriptors.FileDescriptor[0])
        .findMessageTypeByName("MediaResponse");
  }

  @Test
  void mediaFieldsAndServerMetadataWorkOverHttp() throws Exception {
    Descriptors.Descriptor desc = mediaResponseDescriptor();
    String outputSchema = "{\"type\":\"object\",\"properties\":{\"recordId\":{\"type\":\"string\"},\"mimeType\":{\"type\":\"string\"}},\"required\":[\"recordId\",\"mimeType\"],\"additionalProperties\":false}";
    List<McpRuntime.MediaField> mediaFields = List.of(
        new McpRuntime.MediaField("image", "image", "image", null, "mime_type"),
        new McpRuntime.MediaField("audio", "audio", "audio", "audio/wav", null),
        new McpRuntime.MediaField("thumbs", "thumbs", "image", "image/png", null));

    McpHttpServer server = new McpHttpServer();
    McpRuntime.ServerToolRegistry registry = McpRuntime.registryFor(server);
    registry.configureServer("media-java", "v1.2.0", false, "Media Java Server", "Inspect page scans.");
    registry.registerTool(new McpRuntime.RegisteredTool(
        "full", "full", "", "{\"type\":\"object\"}", outputSchema,
        Struct::newBuilder, () -> DynamicMessage.newBuilder(desc),
        (exchange, req) -> DynamicMessage.newBuilder(desc)
            .setField(desc.findFieldByName("record_id"), "r-1")
            .setField(desc.findFieldByName("image"), ByteString.copyFrom(new byte[] {(byte) 0x89, 0x50, 0x4E, 0x47}))
            .setField(desc.findFieldByName("mime_type"), "image/jpeg")
            .setField(desc.findFieldByName("audio"), ByteString.copyFrom(new byte[] {0x52, 0x49, 0x46, 0x46}))
            .addRepeatedField(desc.findFieldByName("thumbs"), ByteString.copyFrom(new byte[] {1, 2}))
            .addRepeatedField(desc.findFieldByName("thumbs"), ByteString.EMPTY)
            .addRepeatedField(desc.findFieldByName("thumbs"), ByteString.copyFrom(new byte[] {3, 4}))
            .build(),
        null, null, null, null, List.of(), mediaFields));
    registry.registerTool(new McpRuntime.RegisteredTool(
        "empty_bytes", "empty_bytes", "", "{\"type\":\"object\"}", outputSchema,
        Struct::newBuilder, () -> DynamicMessage.newBuilder(desc),
        (exchange, req) -> DynamicMessage.newBuilder(desc)
            .setField(desc.findFieldByName("record_id"), "r-2")
            .build(),
        null, null, null, null, List.of(), mediaFields));
    registry.registerTool(new McpRuntime.RegisteredTool(
        "missing_mime", "missing_mime", "", "{\"type\":\"object\"}", outputSchema,
        Struct::newBuilder, () -> DynamicMessage.newBuilder(desc),
        (exchange, req) -> DynamicMessage.newBuilder(desc)
            .setField(desc.findFieldByName("record_id"), "r-3")
            .setField(desc.findFieldByName("image"), ByteString.copyFrom(new byte[] {1, 2, 3}))
            .build(),
        null, null, null, null, List.of(), mediaFields));
    McpRuntime.installSessionFactory(server, registry);

    Server jetty = start(McpHttpServlet.open(server));
    try {
      Map<String, Object> init = result(post(jetty, null, INITIALIZE));
      assertEquals(Map.of("name", "media-java", "title", "Media Java Server", "version", "v1.2.0"), init.get("serverInfo"));
      assertEquals("Inspect page scans.", init.get("instructions"));

      Map<String, Object> full = result(post(jetty, null, "{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/call\",\"params\":{\"name\":\"full\",\"arguments\":{}}}"));
      assertEquals(Map.of("recordId", "r-1", "mimeType", "image/jpeg"), full.get("structuredContent"));
      @SuppressWarnings("unchecked")
      List<Map<String, Object>> content = (List<Map<String, Object>>) full.get("content");
      assertEquals(5, content.size());
      assertEquals("text", content.get(0).get("type"));
      assertEquals("image", content.get(1).get("type"));
      assertEquals("image/jpeg", content.get(1).get("mimeType"));
      assertEquals(Base64.getEncoder().encodeToString(new byte[] {(byte) 0x89, 0x50, 0x4E, 0x47}), content.get(1).get("data"));
      assertEquals("audio", content.get(2).get("type"));
      assertEquals("audio/wav", content.get(2).get("mimeType"));
      assertEquals("image", content.get(3).get("type"));
      assertEquals("image/png", content.get(3).get("mimeType"));
      assertEquals(Base64.getEncoder().encodeToString(new byte[] {1, 2}), content.get(3).get("data"));
      assertEquals(Base64.getEncoder().encodeToString(new byte[] {3, 4}), content.get(4).get("data"));

      Map<String, Object> empty = result(post(jetty, null, "{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{\"name\":\"empty_bytes\",\"arguments\":{}}}"));
      @SuppressWarnings("unchecked")
      List<Map<String, Object>> emptyContent = (List<Map<String, Object>>) empty.get("content");
      assertEquals(1, emptyContent.size());
      assertEquals(Map.of("recordId", "r-2", "mimeType", ""), empty.get("structuredContent"));

      Map<String, Object> badMime = result(post(jetty, null, "{\"jsonrpc\":\"2.0\",\"id\":4,\"method\":\"tools/call\",\"params\":{\"name\":\"missing_mime\",\"arguments\":{}}}"));
      assertEquals(Boolean.TRUE, badMime.get("isError"));
      @SuppressWarnings("unchecked")
      List<Map<String, Object>> badContent = (List<Map<String, Object>>) badMime.get("content");
      assertTrue(String.valueOf(badContent.get(0).get("text")).contains("mime_type"));
    }
    finally {
      jetty.stop();
    }
  }
}
