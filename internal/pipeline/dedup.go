package pipeline

import "voicetask/internal/domain"

// dedupAudioRanges 去掉完全相同的音频区间。
func dedupAudioRanges(in []domain.AudioRange) []domain.AudioRange {
	seen := make(map[domain.AudioRange]bool, len(in))
	out := make([]domain.AudioRange, 0, len(in))
	for _, r := range in {
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// dedupTranscriptVersions 按版本号与文本去重（合并重复留言可能产生重复版本）。
func dedupTranscriptVersions(in []domain.TranscriptVersion) []domain.TranscriptVersion {
	type key struct {
		version int
		text    string
	}
	seen := make(map[key]bool, len(in))
	out := make([]domain.TranscriptVersion, 0, len(in))
	for _, tv := range in {
		k := key{tv.Version, tv.Text}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, tv)
	}
	return out
}

// dedupRevisions 去掉内容完全一致的修改记录。
func dedupRevisions(in []domain.Revision) []domain.Revision {
	seen := make(map[domain.Revision]bool, len(in))
	out := make([]domain.Revision, 0, len(in))
	for _, rv := range in {
		if seen[rv] {
			continue
		}
		seen[rv] = true
		out = append(out, rv)
	}
	return out
}
