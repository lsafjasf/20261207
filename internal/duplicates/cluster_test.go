package duplicates

import (
	"testing"

	"datasetreview/internal/domain"
)

func sample(id, hash, license, status string) domain.Sample {
	return domain.Sample{ID: id, ContentHash: hash, License: license, Status: status}
}

func TestAssignGroupsAndPreservesLicenses(t *testing.T) {
	samples := []domain.Sample{
		sample("a", "h1", "CC-BY-4.0", domain.StatusApproved),
		sample("b", "h1", "Proprietary-A", domain.StatusApproved),
		sample("c", "h2", "CC0-1.0", domain.StatusApproved),
	}

	clusters := Assign(samples)
	if len(clusters) != 2 {
		t.Fatalf("expected 2 clusters, got %d", len(clusters))
	}

	var conflict *Cluster
	for i := range clusters {
		if clusters[i].ID == "dup-001" {
			conflict = &clusters[i]
		}
	}
	if conflict == nil {
		t.Fatal("dup-001 cluster missing")
	}
	if !conflict.LicenseConflict {
		t.Error("expected license conflict for mixed-license duplicate group")
	}
	if len(conflict.Licenses) != 2 {
		t.Errorf("expected both licenses retained, got %v", conflict.Licenses)
	}

	if samples[0].ClusterID != "dup-001" || samples[1].ClusterID != "dup-001" {
		t.Error("cluster id not written back onto both duplicate samples")
	}
}

func TestAssignLeavesEmptyHashUnclustered(t *testing.T) {
	samples := []domain.Sample{sample("a", "", "CC-BY-4.0", domain.StatusApproved)}
	clusters := Assign(samples)
	if len(clusters) != 0 {
		t.Fatalf("expected no clusters, got %d", len(clusters))
	}
	if samples[0].ClusterID != "" {
		t.Errorf("empty-hash sample should stay unassigned, got %q", samples[0].ClusterID)
	}
}

func TestQuarantinedCount(t *testing.T) {
	samples := []domain.Sample{
		sample("a", "h1", "CC-BY-4.0", domain.StatusQuarantined),
		sample("b", "h1", "CC-BY-4.0", domain.StatusApproved),
	}
	clusters := Assign(samples)
	if clusters[0].QuarantinedCount != 1 {
		t.Errorf("expected 1 quarantined member, got %d", clusters[0].QuarantinedCount)
	}
}
