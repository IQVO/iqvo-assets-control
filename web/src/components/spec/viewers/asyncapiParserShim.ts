// What the AsyncAPI React component's parser-less build imports from `@asyncapi/parser` and the
// schema-format parsers, without the parser itself (vite.config.ts aliases those imports here).
// The component's helpers module constructs a full Parser (Spectral, Ajv, the Avro, OpenAPI and
// Protobuf schema parsers) when it loads, even when only the parser-less build is used: about
// 1.5 MB that would never run, and a validator that compiles code with `new Function`, which the
// CSP refuses (ADR 0008). The viewer is always given a ready document (asyncapiDocument.ts), so the
// parse entry points here only fail loudly.
export { isAsyncAPIDocument, isOldAsyncAPIDocument, toAsyncAPIDocument } from "@asyncapi/parser/esm/document";
export { unstringify } from "@asyncapi/parser/esm/stringify";
export { SchemaV2 } from "@asyncapi/parser/esm/models/v2";

const unsupported = () => {
  throw new Error("parsing in the browser is not supported: give the viewer a ready AsyncAPI document");
};

export class Parser {
  registerSchemaParser(): void {}
  parse(): never {
    return unsupported();
  }
}

export const fromURL = unsupported;

/** The schema-format parsers (@asyncapi/avro|openapi|protobuf-schema-parser): never registered. */
const schemaParser = () => ({});
export const AvroSchemaParser = schemaParser;
export const OpenAPISchemaParser = schemaParser;
export const ProtoBuffSchemaParser = schemaParser;
