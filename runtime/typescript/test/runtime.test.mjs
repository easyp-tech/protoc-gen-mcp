import assert from "node:assert/strict";
import { test } from "node:test";

import { create, createFileRegistry, createRegistry } from "@bufbuild/protobuf";
import {
  DescriptorProtoSchema,
  FieldDescriptorProto_Label,
  FieldDescriptorProto_Type,
  FieldDescriptorProtoSchema,
  FileDescriptorProtoSchema,
  OneofDescriptorProtoSchema,
} from "@bufbuild/protobuf/wkt";
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { McpError } from "@modelcontextprotocol/sdk/types.js";

import {
  GENCODE_VERSION,
  MIN_GENCODE_VERSION,
  addTools,
  checkGencodeVersion,
  compileSchema,
  compileUriTemplate,
  matchUriTemplate,
  resolveToolName,
} from "../dist/index.js";

function template(uriTemplate, ...names) {
  return { pattern: compileUriTemplate(uriTemplate), names };
}

test("URI templates match and percent-decode like the Go runtime", () => {
  const entry = template("users://{user_id}/profile", "user_id");
  assert.deepEqual(matchUriTemplate(entry, "users://ada%20l/profile"), { user_id: "ada l" });
  assert.deepEqual(matchUriTemplate(entry, "users://a+b/profile"), { user_id: "a+b" });
  assert.equal(matchUriTemplate(entry, "users://ada/settings"), undefined);
  assert.equal(matchUriTemplate(entry, "users://a/b/profile"), undefined);
  assert.throws(() => matchUriTemplate(entry, "users://bad%zz/profile"), McpError);

  const dotted = template("docs://v1.0/{name}", "name");
  assert.equal(matchUriTemplate(dotted, "docs://v1x0/a"), undefined);
});

test("tool names join namespace and method without dots", () => {
  assert.equal(resolveToolName("raw.pb", "Create", "ignored"), "raw_pb_Create");
  assert.equal(resolveToolName(undefined, "Create", "example.default"), "example_default_Create");
  assert.equal(resolveToolName("", "Create", "example"), "Create");
});

test("tool names are unique per server across generated files", () => {
  const tool = { name: "demo_echo", icons: [] };
  const server = new Server({ name: "runtime-test", version: "0.0.0" }, { capabilities: { tools: {} } });
  addTools(server, [tool]);
  assert.throws(() => addTools(server, [tool]), /duplicate tool registration: demo_echo/);
  const other = new Server({ name: "other", version: "0.0.0" }, { capabilities: { tools: {} } });
  addTools(other, [tool]);
});

test("generated code with another runtime API version fails to load", () => {
  checkGencodeVersion(MIN_GENCODE_VERSION);
  checkGencodeVersion(GENCODE_VERSION);
  assert.throws(() => checkGencodeVersion(MIN_GENCODE_VERSION - 1), /regenerate the code/);
  assert.throws(() => checkGencodeVersion(GENCODE_VERSION + 1), /regenerate the code/);
});

test("configured servers carry the proto identity, title, instructions, and Apps extension", async () => {
  const { APP_EXTENSION_ID, APP_HTML_MIME_TYPE, newConfiguredServer } = await import("../dist/index.js");
  const server = newConfiguredServer("demo", "v1.2.3", true, {
    title: "Demo Server Title",
    instructions: "Use scans to answer questions.",
    capabilities: { logging: {} },
  });
  assert.deepEqual(server.getCapabilities?.() ?? server._capabilities, {
    logging: {},
    extensions: { [APP_EXTENSION_ID]: { mimeTypes: [APP_HTML_MIME_TYPE] } },
  });
  assert.equal(server._serverInfo?.title, "Demo Server Title");
  assert.equal(server._instructions, "Use scans to answer questions.");
  assert.throws(() => newConfiguredServer("", "v1", false), /needs a name/);
});

test("media fields extract ImageContent/AudioContent and strip media keys from output", async () => {
  const { dispatchToolCall } = await import("../dist/index.js");
  const fileProto = create(FileDescriptorProtoSchema, {
    name: "media_test.proto",
    package: "mediatest.v1",
    syntax: "proto3",
    messageType: [
      create(DescriptorProtoSchema, {
        name: "MediaResponse",
        field: [
          create(FieldDescriptorProtoSchema, {
            name: "record_id",
            jsonName: "recordId",
            number: 1,
            label: FieldDescriptorProto_Label.OPTIONAL,
            type: FieldDescriptorProto_Type.STRING,
          }),
          create(FieldDescriptorProtoSchema, {
            name: "image",
            jsonName: "image",
            number: 2,
            label: FieldDescriptorProto_Label.OPTIONAL,
            type: FieldDescriptorProto_Type.BYTES,
          }),
          create(FieldDescriptorProtoSchema, {
            name: "mime_type",
            jsonName: "mimeType",
            number: 3,
            label: FieldDescriptorProto_Label.OPTIONAL,
            type: FieldDescriptorProto_Type.STRING,
          }),
          create(FieldDescriptorProtoSchema, {
            name: "audio",
            jsonName: "audio",
            number: 4,
            label: FieldDescriptorProto_Label.OPTIONAL,
            type: FieldDescriptorProto_Type.BYTES,
          }),
          create(FieldDescriptorProtoSchema, {
            name: "thumbs",
            jsonName: "thumbs",
            number: 5,
            label: FieldDescriptorProto_Label.REPEATED,
            type: FieldDescriptorProto_Type.BYTES,
          }),
        ],
      }),
    ],
  });
  const fileReg = createFileRegistry(fileProto);
  const desc = fileReg.getMessage("mediatest.v1.MediaResponse");
  assert.ok(desc);
  const registry = createRegistry(fileReg);
  const inputSchemaJson = JSON.stringify({ type: "object" });
  const outputSchemaJson = JSON.stringify({
    type: "object",
    properties: { recordId: { type: "string" }, mimeType: { type: "string" } },
    required: ["recordId", "mimeType"],
    additionalProperties: false,
  });
  const mediaFields = [
    { protoName: "image", jsonName: "image", kind: "image", mimeTypeField: "mime_type" },
    { protoName: "audio", jsonName: "audio", kind: "audio", mimeType: "audio/wav" },
    { protoName: "thumbs", jsonName: "thumbs", kind: "image", mimeType: "image/png" },
  ];
  const makeTool = (name, handler) => ({
    name,
    handler,
    inputSchemaJson,
    outputSchemaJson,
    inputSchema: desc,
    outputSchema: desc,
    registry,
    validateInput: compileSchema(inputSchemaJson),
    validateOutput: compileSchema(outputSchemaJson),
    icons: [],
    mediaFields,
  });

  const tools = [
    makeTool("full", () =>
      create(desc, {
        recordId: "r-1",
        image: new Uint8Array([0x89, 0x50, 0x4e, 0x47]),
        mimeType: "image/jpeg",
        audio: new Uint8Array([0x52, 0x49, 0x46, 0x46]),
        thumbs: [new Uint8Array([1, 2]), new Uint8Array([]), new Uint8Array([3, 4])],
      }),
    ),
    makeTool("empty_bytes", () => create(desc, { recordId: "r-2", mimeType: "" })),
    makeTool("missing_mime", () =>
      create(desc, { recordId: "r-3", image: new Uint8Array([1, 2, 3]), mimeType: "" }),
    ),
  ];

  const full = await dispatchToolCall(tools, { params: { name: "full", arguments: {} } }, {});
  assert.equal(full.isError, undefined);
  assert.deepEqual(full.structuredContent, { recordId: "r-1", mimeType: "image/jpeg" });
  assert.deepEqual(JSON.parse(full.content[0].text), { recordId: "r-1", mimeType: "image/jpeg" });
  assert.equal(full.content.length, 5);
  assert.equal(full.content[1].type, "image");
  assert.equal(full.content[1].mimeType, "image/jpeg");
  assert.deepEqual(Buffer.from(full.content[1].data, "base64"), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
  assert.equal(full.content[2].type, "audio");
  assert.equal(full.content[2].mimeType, "audio/wav");
  assert.equal(full.content[3].type, "image");
  assert.equal(full.content[3].mimeType, "image/png");
  assert.deepEqual(Buffer.from(full.content[3].data, "base64"), Buffer.from([1, 2]));
  assert.deepEqual(Buffer.from(full.content[4].data, "base64"), Buffer.from([3, 4]));

  const empty = await dispatchToolCall(tools, { params: { name: "empty_bytes", arguments: {} } }, {});
  assert.equal(empty.isError, undefined);
  assert.equal(empty.content.length, 1);
  assert.deepEqual(empty.structuredContent, { recordId: "r-2", mimeType: "" });

  const badMime = await dispatchToolCall(tools, { params: { name: "missing_mime", arguments: {} } }, {});
  assert.equal(badMime.isError, true);
  assert.match(badMime.content[0].text, /mime_type/);

  // Exercise proto3 optional bytes and optional string mime_type_field (explicit presence).
  const optFile = create(FileDescriptorProtoSchema, {
    name: "opt_media.proto",
    package: "mediatest.v1",
    syntax: "proto3",
    messageType: [
      create(DescriptorProtoSchema, {
        name: "OptionalMediaResponse",
        oneofDecl: [
          create(OneofDescriptorProtoSchema, { name: "_image" }),
          create(OneofDescriptorProtoSchema, { name: "_mime_type" }),
        ],
        field: [
          create(FieldDescriptorProtoSchema, {
            name: "image",
            jsonName: "image",
            number: 1,
            label: FieldDescriptorProto_Label.OPTIONAL,
            type: FieldDescriptorProto_Type.BYTES,
            oneofIndex: 0,
            proto3Optional: true,
          }),
          create(FieldDescriptorProtoSchema, {
            name: "mime_type",
            jsonName: "mimeType",
            number: 2,
            label: FieldDescriptorProto_Label.OPTIONAL,
            type: FieldDescriptorProto_Type.STRING,
            oneofIndex: 1,
            proto3Optional: true,
          }),
        ],
      }),
    ],
  });
  const optReg = createFileRegistry(optFile);
  const optDesc = optReg.getMessage("mediatest.v1.OptionalMediaResponse");
  assert.ok(optDesc);
  const optOutSchema = JSON.stringify({
    type: "object",
    properties: { mimeType: { type: ["string", "null"] } },
    additionalProperties: false,
  });
  const optTools = [
    {
      name: "opt_set",
      handler: () => create(optDesc, { image: new Uint8Array([9, 8]), mimeType: "image/webp" }),
      inputSchemaJson,
      outputSchemaJson: optOutSchema,
      inputSchema: optDesc,
      outputSchema: optDesc,
      registry: createRegistry(optReg),
      validateInput: compileSchema(inputSchemaJson),
      validateOutput: compileSchema(optOutSchema),
      icons: [],
      mediaFields: [{ protoName: "image", jsonName: "image", kind: "image", mimeTypeField: "mime_type" }],
    },
    {
      name: "opt_unset_mime",
      handler: () => create(optDesc, { image: new Uint8Array([9, 8]) }),
      inputSchemaJson,
      outputSchemaJson: optOutSchema,
      inputSchema: optDesc,
      outputSchema: optDesc,
      registry: createRegistry(optReg),
      validateInput: compileSchema(inputSchemaJson),
      validateOutput: compileSchema(optOutSchema),
      icons: [],
      mediaFields: [{ protoName: "image", jsonName: "image", kind: "image", mimeTypeField: "mime_type" }],
    },
  ];
  const optSet = await dispatchToolCall(optTools, { params: { name: "opt_set", arguments: {} } }, {});
  assert.equal(optSet.isError, undefined);
  assert.equal(optSet.content.length, 2);
  assert.equal(optSet.content[1].mimeType, "image/webp");
  assert.deepEqual(optSet.structuredContent, { mimeType: "image/webp" });

  const optMissing = await dispatchToolCall(optTools, { params: { name: "opt_unset_mime", arguments: {} } }, {});
  assert.equal(optMissing.isError, true);
  assert.match(optMissing.content[0].text, /mime_type/);
});

test("scoped tools need a token with every required scope", async () => {
  const { dispatchToolCall } = await import("../dist/index.js");
  const tool = { name: "secure", icons: [], requiredScopes: ["reports:write"] };
  const request = { params: { name: "secure", arguments: {} } };
  const denied = await dispatchToolCall([tool], request, {});
  assert.equal(denied.content[0].text, "permission denied: an authenticated token is required");
  const missing = await dispatchToolCall([tool], request, { authInfo: { scopes: ["reports:read"] } });
  assert.equal(missing.content[0].text, 'permission denied: missing required scope "reports:write"');
});
