package mock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"multimodal-search/internal/model"
)

func TestLoadFixture(t *testing.T) {
	corpus, err := Load(filepath.Join("..", "..", "testdata", "mock_samples.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(corpus.Assets) != 7 || len(corpus.Associations) != 3 {
		t.Fatalf("unexpected corpus size: %+v", corpus)
	}

	counts := map[model.Modality]int{}
	for _, asset := range corpus.Assets {
		counts[asset.Modality]++
	}
	if counts[model.ModalityImage] != 2 || counts[model.ModalityAudio] != 3 || counts[model.ModalityDocument] != 2 {
		t.Fatalf("unexpected modality counts: %v", counts)
	}
}

func TestLoadRejectsInvalidFixture(t *testing.T) {
	cases := map[string]string{
		"wrong coordinate system": `{
			"assets": [{"id":"a","modality":"audio","name":"a.wav","evidence":[
				{"id":"e1","term":"x","coordinate":{"kind":"spatial"}}]}],
			"associations": []}`,
		"duplicate evidence": `{
			"assets": [{"id":"a","modality":"image","name":"a.jpg","evidence":[
				{"id":"e1","term":"x","coordinate":{"kind":"spatial","width":1,"height":1}},
				{"id":"e1","term":"y","coordinate":{"kind":"spatial","width":1,"height":1}}]}],
			"associations": []}`,
		"single modality association": `{
			"assets": [{"id":"a","modality":"image","name":"a.jpg","evidence":[
				{"id":"e1","term":"x","coordinate":{"kind":"spatial","width":1,"height":1}},
				{"id":"e2","term":"y","coordinate":{"kind":"spatial","width":1,"height":1}}]}],
			"associations": [{"id":"asn1","term":"x","confidence":0.5,"evidence_ids":["e1","e2"]}]}`,
		"dangling association": `{
			"assets": [
			 {"id":"a","modality":"image","name":"a.jpg","evidence":[
				{"id":"e1","term":"x","coordinate":{"kind":"spatial","width":1,"height":1}}]},
			 {"id":"b","modality":"audio","name":"b.wav","evidence":[
				{"id":"e2","term":"x","coordinate":{"kind":"temporal","start_ms":0,"end_ms":1}}]}],
			"associations": [{"id":"asn1","term":"x","confidence":0.5,"evidence_ids":["e1","missing"]}]}`,
		"confidence out of range": `{
			"assets": [
			 {"id":"a","modality":"image","name":"a.jpg","evidence":[
				{"id":"e1","term":"x","coordinate":{"kind":"spatial","width":1,"height":1}}]},
			 {"id":"b","modality":"document","name":"b.md","evidence":[
				{"id":"e2","term":"y","coordinate":{"kind":"document","page":1,"start_offset":0,"end_offset":1}}]}],
			"associations": [{"id":"asn1","term":"x","confidence":1.5,"evidence_ids":["e1","e2"]}]}`,
	}

	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "bad.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatalf("write fixture: %v", err)
			}
			if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "invalid mock fixture") {
				t.Fatalf("expected invalid mock fixture error, got %v", err)
			}
		})
	}
}
