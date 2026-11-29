package fleet

import (
	"bufio"
	"bytes"
	"path"
	"strings"
)

// parseSums reads a SHA256SUMS file (`<sha256>  <path>` lines, sha256sum's text or binary `*`
// marker) into path -> lowercase digest; ok is false when there is no file.
func parseSums(raw []byte) (map[string]string, bool) {
	sums := map[string]string{}
	if raw == nil {
		return sums, false
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 || len(fields[0]) != 64 {
			continue
		}
		sums[path.Clean(strings.TrimPrefix(fields[1], "*"))] = strings.ToLower(fields[0])
	}
	return sums, true
}

// documentHeader reads the spec version (the top-level `openapi:` or `asyncapi:` value) and the
// document version (`info.version`) off a YAML document without decoding it: the ecosystem copies
// weigh megabytes and nothing else of them is needed at import time.
func documentHeader(raw []byte) (specVersion, version string) {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	inInfo, childIndent := false, -1
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if indent == 0 {
			key, value := keyValue(trimmed)
			inInfo = key == "info"
			if key == SpecOpenAPI || key == SpecAsyncAPI {
				specVersion = value
			}
			continue
		}
		if !inInfo {
			continue
		}
		if childIndent < 0 {
			childIndent = indent
		}
		if key, value := keyValue(trimmed); indent == childIndent && key == "version" && version == "" {
			version = value
		}
	}
	return specVersion, version
}

// keyValue splits `key: value`, unquoting the value.
func keyValue(line string) (string, string) {
	key, value, _ := strings.Cut(line, ":")
	value = strings.TrimSpace(value)
	if i := strings.Index(value, " #"); i >= 0 {
		value = strings.TrimSpace(value[:i])
	}
	return strings.TrimSpace(key), strings.Trim(value, `"'`)
}
