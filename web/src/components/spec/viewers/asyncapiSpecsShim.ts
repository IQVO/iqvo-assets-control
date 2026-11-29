// @asyncapi/specs for the viewer bundle (vite.config.ts aliases it here): the parser's constants
// module imports the package only to list the known AsyncAPI versions, which pulls in the JSON
// Schema of every version (~1 MB) that only the validator (not shipped, ADR 0008) reads.
const VERSIONS = ["2.0.0", "2.1.0", "2.2.0", "2.3.0", "2.4.0", "2.5.0", "2.6.0", "3.0.0", "3.1.0"];

export default { schemas: Object.fromEntries(VERSIONS.map((v) => [v, {}])), schemasWithoutId: {} };
