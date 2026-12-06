package main

// MockFile is one file in the local cross-language sample corpus.
type MockFile struct {
	Repo    string
	Path    string
	Content string
}

// MockCorpus returns cross-language samples where Go, Python and JS
// files define and call related symbols, so cross-language hits are
// exercised locally without any external service.
func MockCorpus() []MockFile {
	goTokenizer := "package tokenize\n\n" +
		"// Tokenize splits source into terms for ranking.\n" +
		"func Tokenize(src string) []string {\n" +
		"\tfields := strings.Fields(src)\n" +
		"\treturn fields\n" +
		"}\n\n" +
		"func Normalize(tok string) string {\n" +
		"\treturn strings.ToLower(tok)\n" +
		"}\n"
	goPipeline := "package tokenize\n\n" +
		"func RunPipeline(src string) []string {\n" +
		"\ttoks := Tokenize(src)\n" +
		"\tfor i, t := range toks {\n" +
		"\t\ttoks[i] = Normalize(t)\n" +
		"\t}\n" +
		"\treturn toks\n" +
		"}\n"
	pyTokenizer := "def tokenize(src):\n" +
		"    return src.split()\n\n" +
		"def normalize(tok):\n" +
		"    return tok.lower()\n\n" +
		"def run_pipeline(src):\n" +
		"    toks = tokenize(src)\n" +
		"    return [normalize(t) for t in toks]\n"
	jsRanker := "export function cosineScore(query, doc) {\n" +
		"  let dot = 0;\n" +
		"  for (const t of query) {\n" +
		"    if (doc.has(t)) dot += 1;\n" +
		"  }\n" +
		"  return dot;\n" +
		"}\n\n" +
		"export function rankResults(query, docs) {\n" +
		"  return docs\n" +
		"    .map((d) => ({ doc: d, score: cosineScore(query, d) }))\n" +
		"    .sort((a, b) => b.score - a.score);\n" +
		"}\n"
	jsApp := "import { rankResults } from \"./ranker.js\";\n\n" +
		"export function searchAll(query, docs) {\n" +
		"  return rankResults(query, docs);\n" +
		"}\n"
	return []MockFile{
		{Repo: "mock/stdlib-samples", Path: "go/tokenizer.go", Content: goTokenizer},
		{Repo: "mock/stdlib-samples", Path: "go/pipeline.go", Content: goPipeline},
		{Repo: "mock/stdlib-samples", Path: "py/tokenizer.py", Content: pyTokenizer},
		{Repo: "mock/stdlib-samples", Path: "js/ranker.js", Content: jsRanker},
		{Repo: "mock/web-client", Path: "js/app.js", Content: jsApp},
	}
}
