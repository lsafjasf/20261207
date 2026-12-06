package registry

func cloneImage(in *Image) *Image {
	out := &Image{
		ID:       in.ID,
		Versions: make(map[int]*Version, len(in.Versions)),
		Regions:  make(map[string]*Region, len(in.Regions)),
		NextVer:  in.NextVer,
	}
	for n, v := range in.Versions {
		cp := *v
		out.Versions[n] = &cp
	}
	for id, r := range in.Regions {
		out.Regions[id] = cloneRegion(r)
	}
	return out
}

func cloneRegion(in *Region) *Region {
	out := *in
	out.History = make([]Snapshot, len(in.History))
	copy(out.History, in.History)
	return &out
}
