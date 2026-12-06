// Package duplicates groups visually identical images by content hash.
// Clustering never merges records: every image keeps its own license, and a
// cluster whose members carry different licenses is explicitly flagged so the
// difference cannot be silently erased.
package duplicates

import (
	"fmt"
	"sort"

	"datasetreview/internal/domain"
)

// Cluster is one group of images with identical content.
type Cluster struct {
	ID               string   `json:"id"`
	ContentHash      string   `json:"contentHash"`
	SampleIDs        []string `json:"sampleIds"`
	Licenses         []string `json:"licenses"`
	LicenseConflict  bool     `json:"licenseConflict"`
	QuarantinedCount int      `json:"quarantinedCount"`
}

// Assign groups samples by ContentHash and writes a stable cluster id back
// onto every sample. Samples with empty hashes stay unassigned ("") so bad
// data is never clustered by accident.
func Assign(samples []domain.Sample) []Cluster {
	groups := map[string][]string{}
	for _, smp := range samples {
		if smp.ContentHash == "" {
			continue
		}
		groups[smp.ContentHash] = append(groups[smp.ContentHash], smp.ID)
	}

	hashes := make([]string, 0, len(groups))
	for hash := range groups {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)

	clusterByHash := map[string]string{}
	clusters := []Cluster{}
	for i, hash := range hashes {
		ids := groups[hash]
		sort.Strings(ids)
		clusterID := fmt.Sprintf("dup-%03d", i+1)
		clusterByHash[hash] = clusterID
		clusters = append(clusters, buildCluster(clusterID, hash, ids, samples))
	}

	for i := range samples {
		if id, ok := clusterByHash[samples[i].ContentHash]; ok {
			samples[i].ClusterID = id
		}
	}
	return clusters
}

func buildCluster(id, hash string, ids []string, samples []domain.Sample) Cluster {
	licenseSet := map[string]struct{}{}
	quarantined := 0
	for _, smp := range samples {
		if !contains(ids, smp.ID) {
			continue
		}
		licenseSet[smp.License] = struct{}{}
		if smp.Status == domain.StatusQuarantined {
			quarantined++
		}
	}

	licenses := make([]string, 0, len(licenseSet))
	for lic := range licenseSet {
		licenses = append(licenses, lic)
	}
	sort.Strings(licenses)

	return Cluster{
		ID:               id,
		ContentHash:      hash,
		SampleIDs:        append([]string(nil), ids...),
		Licenses:         licenses,
		LicenseConflict:  len(licenses) > 1,
		QuarantinedCount: quarantined,
	}
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
